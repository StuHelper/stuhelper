package media

import (
	"context"
	"sync"
	"time"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"
)

// One active listener per extension, independent of pool capacity. A session lives
// from the first subscription through the last unsubscribe, even without Fx.
type blobHub struct {
	mu      sync.Mutex
	session *blobSession
	stopped bool
}
type blobSession struct {
	mu        sync.Mutex
	waiters   map[chan struct{}]string
	listening bool
	cancel    context.CancelFunc
	done      chan struct{}
}

func (e *Extension) Lifecycle(lc fx.Lifecycle) {
	lc.Append(fx.Hook{OnStop: e.hub.stop})
}

func (h *blobHub) stop(ctx context.Context) error {
	h.mu.Lock()
	h.stopped = true
	s := h.session
	h.mu.Unlock()
	if s == nil {
		return nil
	}
	s.cancel()
	select {
	case <-s.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

type blobWait struct {
	hub    *blobHub
	ctx    context.Context
	cancel context.CancelFunc
	wake   chan struct{}
	done   <-chan struct{}
	closed bool // guarded by hub.mu
}

func (h *blobHub) subscribe(parent context.Context, p *pgxpool.Pool, key string) (*blobWait, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stopped {
		return nil, context.Canceled
	}
	if h.session == nil {
		ctx, cancel := context.WithCancel(context.Background())
		h.session = &blobSession{waiters: make(map[chan struct{}]string), cancel: cancel, done: make(chan struct{})}
		go h.session.listen(ctx, p.Config().ConnConfig)
	}
	s := h.session
	s.mu.Lock()
	defer s.mu.Unlock()
	ch := make(chan struct{}, 1)
	s.waiters[ch] = key
	if s.listening {
		ch <- struct{}{}
	}
	ctx, cancel := context.WithTimeout(parent, time.Minute)
	return &blobWait{hub: h, ctx: ctx, cancel: cancel, wake: ch, done: s.done}, nil
}

func (w *blobWait) close() {
	w.cancel()
	h := w.hub
	h.mu.Lock()
	s := h.session
	if w.closed || s == nil {
		h.mu.Unlock()
		return
	}
	w.closed = true
	s.mu.Lock()
	delete(s.waiters, w.wake)
	empty := len(s.waiters) == 0
	s.mu.Unlock()
	if empty {
		// Detach before waiting so subscribe and stop never wait on socket I/O.
		h.session = nil
		s.cancel()
	}
	h.mu.Unlock()
	if empty {
		<-s.done
	}
}

// An empty key announces LISTEN readiness, including after reconnection.
// Coalescing is safe because every signal leads to a fresh database check.
func (s *blobSession) wake(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listening = true
	for ch, want := range s.waiters {
		if key == "" || want == key {
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}
}

func (s *blobSession) listen(ctx context.Context, cfg *pgx.ConnConfig) {
	defer close(s.done)
	cfg.RuntimeParams["application_name"] = "stuhelper_media_blob"
	delay := 50 * time.Millisecond
	for ctx.Err() == nil {
		conn, err := pgx.ConnectConfig(ctx, cfg)
		if err == nil {
			if err = app.Listen(ctx, conn, "stuhelper_media_blob"); err == nil {
				s.wake("")
				delay = 50 * time.Millisecond
				for {
					n, err := conn.WaitForNotification(ctx)
					if err != nil {
						break
					}
					s.wake(n.Payload)
				}
			}
			s.mu.Lock()
			s.listening = false
			s.mu.Unlock()
			closeCtx, closeCancel := context.WithTimeout(context.Background(), 2*time.Second)
			_ = conn.Close(closeCtx)
			closeCancel()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
			delay = min(delay*2, 2*time.Second)
		}
	}
}
