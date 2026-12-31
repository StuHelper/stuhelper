package resources

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgconn"
)

type canceledTransfer struct {
	*bytes.Reader
	closed   int
	finished chan app.FileTransferOutcome
}

func (h *canceledTransfer) Close() error { h.closed++; return nil }

func (h *canceledTransfer) TransformFile(_ context.Context, in app.FileTransferInput, _ func() (io.ReadCloser, error)) (*app.FileTransferResult, bool, error) {
	in.CancelTransfer()
	return &app.FileTransferResult{Body: h, Size: h.Size(), OnFinish: func(_ context.Context, out app.FileTransferOutcome) { h.finished <- out }}, true, nil
}

func TestHookCancellationHTTPAndOutcome(t *testing.T) {
	for _, in := range []app.FileTransferInput{{}, {InPackage: true}} {
		t.Run(fmt.Sprintf("package%t", in.InPackage), func(t *testing.T) {
			h := &canceledTransfer{Reader: bytes.NewReader([]byte("data")), finished: make(chan app.FileTransferOutcome, 2)}
			api := app.NewAPI(app.Config{})
			api.RegisterFileTransferHook(h)
			policy := app.RoutePolicy{Auth: app.Public, Cache: app.CacheNoStore, Guard: app.None, Consent: app.Exempt}
			app.Register(api, op("GET", "/transfer", "cancelTransfer"), policy, func(ctx context.Context, _ *struct{}) (*out[bool], error) {
				sub, cancel := context.WithCancel(ctx)
				defer cancel()
				var res *app.FileTransferResult
				var err error
				e := &Extension{}
				if in.InPackage {
					res, err = e.prepare(sub, cancel, api, object{}, in)
				} else {
					res, err = e.prepareMember(sub, cancel, api, object{})
				}
				finish(sub, res, 0, err)
				if ctx.Err() != nil {
					t.Fatal("parent was canceled")
				}
				return nil, err
			})
			w := httptest.NewRecorder()
			api.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), "GET", "/transfer", nil))
			if w.Code != 499 || len(h.finished) != 1 || h.closed != 1 {
				t.Fatal(w.Code, w.Body, len(h.finished), h.closed)
			}
			if got := <-h.finished; got != (app.FileTransferOutcome{Aborted: true, Status: w.Code}) {
				t.Fatal(got)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	denied := app.NewError(429, "rate_limited", "denied")
	if transferError(ctx, denied) != denied {
		t.Fatal("lost explicit hook status")
	}
}

type finalErrorReader struct {
	*bytes.Reader
	panicRead bool
}

func (r finalErrorReader) Close() error { return nil }
func (r finalErrorReader) Read(p []byte) (int, error) {
	if r.panicRead {
		panic(http.ErrAbortHandler)
	}
	n, _ := r.Reader.Read(p)
	return n, io.ErrClosedPipe
}

type finalErrorWriter struct{}

func (finalErrorWriter) Write(p []byte) (int, error) { return len(p), io.ErrClosedPipe }
func TestFinalTransferFailure(t *testing.T) {
	for _, panics := range []bool{false, true} {
		var outcomes []app.FileTransferOutcome
		res := &app.FileTransferResult{Body: finalErrorReader{bytes.NewReader([]byte("abc")), panics}, Size: 3, OnFinish: func(_ context.Context, o app.FileTransferOutcome) { outcomes = append(outcomes, o) }}
		func() {
			defer func() {
				if r := recover(); (r != nil) != panics {
					t.Fatal(r)
				}
			}()
			if err := writeTransformed(t.Context(), io.Discard, res); !errors.Is(err, io.ErrClosedPipe) {
				t.Fatal(err)
			}
		}()
		if len(outcomes) != 1 || outcomes[0].Completed || outcomes[0].Status != 500 {
			t.Fatal(outcomes)
		}
	}
	if n, err := copyExact(finalErrorWriter{}, bytes.NewReader([]byte("abc")), 3); n != 3 || !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(n, err)
	}
}

type blockedPDF struct{ ready, closed chan struct{} }

func (b blockedPDF) Read([]byte) (int, error) { close(b.ready); <-b.closed; return 0, io.ErrClosedPipe }
func (b blockedPDF) Seek(_ int64, whence int) (int64, error) {
	if whence == io.SeekEnd {
		return 0, io.ErrUnexpectedEOF
	}
	return 0, nil
}
func (b blockedPDF) Close() error { close(b.closed); return nil }
func TestCanceledPDFUnblocksSource(t *testing.T) {
	b := blockedPDF{make(chan struct{}), make(chan struct{})}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := renderPDFPage(ctx, b, 4, 1)
		done <- err
	}()
	select {
	case <-b.ready:
		cancel()
	case <-time.After(time.Second):
		t.Fatal("read never started")
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("read not unblocked")
	}
}

func TestLockedDirectoryReferenceIsConflict(t *testing.T) {
	err := fmt.Errorf("delete: %w", &pgconn.PgError{Code: "23503"})
	var status huma.StatusError
	if !errors.As(directoryDeleteError(err), &status) || status.GetStatus() != 409 {
		t.Fatal(status)
	}
	other := &pgconn.PgError{Code: "23505"}
	if directoryDeleteError(other) != other || directoryDeleteError(nil) != nil {
		t.Fatal("unrelated result changed")
	}
}
