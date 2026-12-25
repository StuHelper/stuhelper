package media

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/domains/storage"
	"github.com/jackc/pgx/v5/pgxpool"
)

type pausedPut struct {
	storage.Driver
	calls            atomic.Int32
	started, release chan struct{}
	fail             bool
}

func (d *pausedPut) Put(ctx context.Context, key string, f *os.File) error {
	if d.calls.Add(1) == 1 {
		close(d.started)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-d.release:
		}
		if d.fail {
			return storage.ErrStorage
		}
	}
	return d.Driver.Put(ctx, key, f)
}

func listenerCount(t *testing.T, p *pgxpool.Pool, want int) {
	t.Helper()
	until := time.Now().Add(3 * time.Second)
	for {
		var n int
		if err := p.QueryRow(t.Context(), `SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND application_name='stuhelper_media_blob'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == want {
			return
		}
		if time.Now().After(until) {
			t.Fatalf("listeners: %d, want %d", n, want)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestBlobHandoff(t *testing.T) {
	for _, abort := range []bool{false, true} {
		t.Run(map[bool]string{false: "reuse", true: "takeover"}[abort], func(t *testing.T) {
			m, p := mediaFixture(t)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			s := m.Storage.(*storage.Extension)
			d := &pausedPut{Driver: s.Driver, started: make(chan struct{}), release: make(chan struct{}), fail: abort}
			s.Driver = d
			start := func(name string) <-chan error {
				t.Helper()
				var uid string
				u := Upload{Filename: "same.txt", Size: 6, MIME: "text/plain", SHA: strings.Repeat("b", 64)}
				err := p.QueryRow(ctx, `WITH u AS (INSERT INTO identity.users(username,display_name) VALUES($1,$1) RETURNING id), k AS (SELECT uuidv7() id)
 INSERT INTO core.media_uploads(id,owner_id,purpose,filename,declared_size,staging_key,state)
 SELECT k.id,u.id,'resource_file','same.txt',6,k.id::text,'completing' FROM u,k RETURNING id::text,owner_id::text`, name).Scan(&u.ID, &uid)
				if err != nil {
					t.Fatal(err)
				}
				f, err := os.CreateTemp(t.TempDir(), "part")
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = f.Close() })
				if _, err = f.WriteString("abcdef"); err != nil {
					t.Fatal(err)
				}
				done := make(chan error, 1)
				go func() { done <- m.complete(ctx, p, &u, f, uid, "resource_file") }()
				return done
			}
			a := start("first")
			select {
			case <-d.started:
			case err := <-a:
				t.Fatal(err)
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
			listenerCount(t, p, 0)
			b := start("second")
			// Wait for the readiness signal to be consumed before releasing Put.
			for {
				m.hub.mu.Lock()
				ready := false
				if sess := m.hub.session; sess != nil {
					sess.mu.Lock()
					for ch := range sess.waiters {
						ready = sess.listening && len(ch) == 0
					}
					sess.mu.Unlock()
				}
				m.hub.mu.Unlock()
				if ready {
					break
				}
				select {
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				case <-time.After(time.Millisecond):
				}
			}
			listenerCount(t, p, 1)
			since := time.Now()
			close(d.release)
			if err := <-a; errors.Is(err, storage.ErrStorage) != abort || !abort && err != nil {
				t.Fatal(err)
			}
			if err := <-b; err != nil {
				t.Fatal(err)
			}
			if elapsed := time.Since(since); elapsed >= 250*time.Millisecond {
				t.Fatal(elapsed)
			}
			listenerCount(t, p, 0)
			want, calls := 2, int32(1)
			if abort {
				want, calls = 1, 2
			}
			var refs, assets int
			err := p.QueryRow(ctx, `SELECT b.ref_count,count(a.id) FROM core.media_blobs b JOIN core.media_assets a ON a.blob_id=b.id WHERE b.state='ready' GROUP BY b.id`).Scan(&refs, &assets)
			if err != nil || refs != want || assets != want || d.calls.Load() != calls {
				t.Fatal(refs, assets, d.calls.Load(), err)
			}
		})
	}
}

func TestBlobReconnectAndStop(t *testing.T) {
	m, p := mediaFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	subscribe := func(key string) *blobWait {
		w, err := m.hub.subscribe(ctx, p, key)
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	signal := func(w *blobWait) {
		t.Helper()
		select {
		case <-w.wake:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	a, b := subscribe("local:a"), subscribe("local:b")
	signal(a)
	signal(b)
	listenerCount(t, p, 1)
	if _, err := p.Exec(ctx, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname=current_database() AND application_name='stuhelper_media_blob'`); err != nil {
		t.Fatal(err)
	}
	signal(a)
	signal(b)
	a.close()
	listenerCount(t, p, 1)
	if err := m.hub.stop(ctx); err != nil {
		t.Fatal(err)
	}
	b.close()
	listenerCount(t, p, 0)
}

func TestBlobExpiryWakesOnlyPrimaryWaiters(t *testing.T) {
	m, p := mediaFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := p.Exec(ctx, `WITH k AS (SELECT uuidv7() id,driver FROM unnest(ARRAY['local','s3']) driver)
 INSERT INTO core.media_blobs(id,storage_driver,object_key,sha256,size_bytes,stored_size_bytes,mime_type,state,updated_at)
 SELECT id,driver,'blobs/aa/'||id::text,repeat('a',64),6,6,'text/plain','uploading',now()-interval '3 hours' FROM k`); err != nil {
		t.Fatal(err)
	}
	wait := func(driver string) *blobWait {
		w, err := m.hub.subscribe(ctx, p, driver+":standard:"+strings.Repeat("a", 64))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(w.close)
		select {
		case <-w.wake:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		return w
	}
	local, secondary := wait("local"), wait("s3")
	if err := m.gc(ctx, p); err != nil {
		t.Fatal(err)
	}
	select {
	case <-local.wake:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	select {
	case <-secondary.wake:
		t.Fatal("unrelated driver woken")
	default:
	}
	var n int
	if err := p.QueryRow(ctx, `SELECT count(*) FROM core.media_blobs WHERE storage_driver='s3' AND state='uploading'`).Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

func TestBlobWaitDoubleClose(t *testing.T) {
	m, p := mediaFixture(t)
	w, err := m.hub.subscribe(t.Context(), p, "local:a")
	if err != nil {
		t.Fatal(err)
	}
	closed := make(chan struct{})
	go func() {
		w.close()
		close(closed)
	}()
	w.close()
	<-closed
	w.close()
	listenerCount(t, p, 0)
}

func TestBlobStopDuringListenerTeardown(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	// Hold the listener between cancellation and completion of socket close.
	listener, detach := context.WithCancel(ctx)
	defer detach()
	done := make(chan struct{})
	h := blobHub{session: &blobSession{waiters: make(map[chan struct{}]string), cancel: detach, done: done}}
	w, err := h.subscribe(ctx, nil, "local:a")
	if err != nil {
		t.Fatal(err)
	}
	closed := make(chan struct{})
	go func() {
		w.close()
		close(closed)
	}()
	defer func() {
		close(done)
		<-closed
	}()
	<-listener.Done()
	stopped := make(chan error, 1)
	go func() { stopped <- h.stop(ctx) }()
	select {
	case err := <-stopped:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("stop blocked behind listener teardown")
	}
}
