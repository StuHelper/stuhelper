package appcore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestLoginRateLimited(t *testing.T) {
	a := NewAPI(Config{LocalAuth: true, Origins: "https://example.test"})
	(&LocalAuthExtension{}).Register(a)
	for range 2 {
		release, ok := a.loginLimits.Acquire("192.0.2.1", "another")
		if !ok {
			t.Fatal("unexpected limit")
		}
		defer release()
	}
	req := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"username":"user","password":"wrong"}`))
	req.Header.Set("Origin", a.cfg.Origins)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Forwarded-For", "192.0.2.2")
	req.RemoteAddr = "192.0.2.1:8080"
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req)
	var body Problem
	if w.Code != 429 || w.Header().Get("Retry-After") == "" || json.Unmarshal(w.Body.Bytes(), &body) != nil || body.Code != "rate_limited" {
		t.Fatal(w.Code, w.Header(), w.Body)
	}
}

func TestRecovererAndDiagnostics(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	defer slog.SetDefault(previous)
	ConfigureLogging(&logs)
	a := NewAPI(Config{})
	const secret = "postgres://user:PRIVATE@host/db"
	policy := RoutePolicy{Auth: Public, Cache: CacheNoStore, Guard: None, Consent: Exempt}
	Register(a, op("GET", "/panic/{username}", "panicHandler"), policy, func(context.Context, *struct{}) (*struct{}, error) { panic(secret) })
	Register(a, op("GET", "/failed", "failedHandler"), policy, func(context.Context, *struct{}) (*struct{}, error) {
		return nil, fmt.Errorf("wrapped: %w", &pgconn.PgError{Code: "23505", TableName: "users", ConstraintName: "test_key", Message: secret, Detail: secret})
	})
	var previousID string
	for _, path := range []string{"/panic/PRIVATE", "/failed"} {
		logs.Reset()
		req := httptest.NewRequest(http.MethodGet, path+"?password=PRIVATE", nil)
		req.Header.Set("X-Request-Id", "PRIVATE")
		w := httptest.NewRecorder()
		if path == "/panic/PRIVATE" {
			w.Header().Set("Set-Cookie", "session=PRIVATE")
			w.Header().Set("ETag", "stale")
			w.Header().Set("Content-Length", "1")
		}
		a.ServeHTTP(w, req)
		var fields map[string]any
		var body Problem
		id := w.Header().Get("X-Request-Id")
		if w.Code != 500 || w.Header().Get("Content-Type") != "application/problem+json" || json.Unmarshal(w.Body.Bytes(), &body) != nil || body.Code != "internal" || body.Status != 500 {
			t.Fatal(w.Code, w.Body)
		}
		if strings.Contains(logs.String()+w.Body.String(), "PRIVATE") || json.Unmarshal(logs.Bytes(), &fields) != nil || id == "" || id == previousID || fields["request_id"] != id {
			t.Fatal(logs.String(), id)
		}
		previousID = id
		if path == "/panic/PRIVATE" {
			if h := w.Header(); len(h) != 4 || h.Get("Cache-Control") != "no-store" || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Set-Cookie") != "" || h.Get("ETag") != "" {
				t.Fatal(h)
			}
			if fields["method"] != "GET" || fields["path"] != "/panic/{username}" || fields["panic_type"] != "string" {
				t.Fatal(fields)
			}
		} else if fields["sqlstate"] != "23505" || fields["pg_table"] != "users" || fields["pg_constraint"] != "test_key" || fields["operation"] != "failedHandler" || fields["status"] != float64(500) {
			t.Fatal(fields)
		}
	}
}

func TestPanicOutsideRouterOmitsPath(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	defer slog.SetDefault(previous)
	ConfigureLogging(&logs)
	handler := requestMiddleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("PRIVATE")
	}))
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/@PRIVATE", nil))
	var fields map[string]any
	if w.Code != 500 || strings.Contains(logs.String(), "PRIVATE") || json.Unmarshal(logs.Bytes(), &fields) != nil || fields["path"] != "unmatched" {
		t.Fatal(w.Code, logs.String())
	}
}

type testObserverExt struct {
	requests []RequestObservation
	errors   []ErrorObservation
}

func (*testObserverExt) Capability() string { return "test.observer" }

func (*testObserverExt) Register(a *API) {
	policy := RoutePolicy{Auth: Public, Cache: CacheNoStore, Guard: None, Consent: Exempt}
	Register(a, op("GET", "/obs/ok", "obsOK"), policy, func(context.Context, *struct{}) (*struct{}, error) {
		return &struct{}{}, nil
	})
	Register(a, op("GET", "/obs/fail", "obsFail"), policy, func(context.Context, *struct{}) (*struct{}, error) {
		return nil, fmt.Errorf("wrapped: %w", &pgconn.PgError{Code: "23505", TableName: "users", ConstraintName: "users_pkey", Message: "PRIVATE", Detail: "PRIVATE"})
	})
	Register(a, op("GET", "/obs/cancel", "obsCancel"), policy, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		return nil, ctx.Err()
	})
	Register(a, op("GET", "/obs/panic", "obsPanic"), policy, func(context.Context, *struct{}) (*struct{}, error) {
		panic("PRIVATE-PANIC")
	})
	Register(a, op("GET", "/obs/stream-panic", "obsStreamPanic"), policy, func(context.Context, *struct{}) (*huma.StreamResponse, error) {
		return &huma.StreamResponse{Body: func(ctx huma.Context) {
			ctx.SetStatus(http.StatusOK)
			_, _ = ctx.BodyWriter().Write([]byte("partial"))
			panic("PRIVATE-STREAM")
		}}, nil
	})
}

func (e *testObserverExt) ObserveRequest(_ context.Context, obs RequestObservation) {
	e.requests = append(e.requests, obs)
}

func (e *testObserverExt) ObserveError(_ context.Context, obs ErrorObservation) {
	e.errors = append(e.errors, obs)
}

type panickingObserverExt struct{}

func (*panickingObserverExt) Capability() string { return "test.panic.observer" }
func (*panickingObserverExt) Register(*API)      {}
func (*panickingObserverExt) ObserveRequest(context.Context, RequestObservation) {
	panic("observer-boom")
}
func (*panickingObserverExt) ObserveError(context.Context, ErrorObservation) {
	panic("error-observer-boom")
}

func TestRequestAndErrorObservers(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	defer slog.SetDefault(previous)
	ConfigureLogging(&logs)

	obs := &testObserverExt{}
	b := New(nil, obs, &panickingObserverExt{})
	a, err := b.Build(Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}

	// 1. Matched 204
	w := httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/obs/ok", nil))
	if w.Code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", w.Code)
	}

	// 2. Unmatched 404 must not leak raw path
	w = httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/secret-user-token/12345", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", w.Code)
	}

	// 3. 500 DB error: reported once, sanitized
	w = httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/obs/fail", nil))
	failID := w.Header().Get("X-Request-Id")
	if w.Code != http.StatusInternalServerError || failID == "" {
		t.Fatalf("expected 500 with request id, got %d %q", w.Code, failID)
	}

	// 4. Client canceled (499): request observed, error observer skipped
	cancelCtx, cancel := context.WithCancel(t.Context())
	cancel()
	w = httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/obs/cancel", nil).WithContext(cancelCtx))
	if w.Code != 499 {
		t.Fatalf("expected 499, got %d", w.Code)
	}

	// 5. Recovered panic before response start: reported once, sanitized
	w = httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/obs/panic", nil))
	panicID := w.Header().Get("X-Request-Id")
	if w.Code != http.StatusInternalServerError || panicID == "" {
		t.Fatalf("expected 500 on panic, got %d", w.Code)
	}

	// 6. Panic after streaming started: aborts handler, still observes error & request
	func() {
		defer func() {
			if v := recover(); v != http.ErrAbortHandler {
				t.Fatalf("expected ErrAbortHandler, got %v", v)
			}
		}()
		w = httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/obs/stream-panic", nil))
	}()

	if len(obs.requests) != 6 {
		t.Fatalf("expected 6 request observations, got %d: %+v", len(obs.requests), obs.requests)
	}
	wantReq := []struct {
		op     string
		status int
	}{
		{"obsOK", http.StatusNoContent},
		{"unmatched", http.StatusNotFound},
		{"obsFail", http.StatusInternalServerError},
		{"obsCancel", 499},
		{"obsPanic", http.StatusInternalServerError},
		{"obsStreamPanic", http.StatusInternalServerError},
	}
	for i, want := range wantReq {
		got := obs.requests[i]
		if got.Operation != want.op || got.Method != http.MethodGet || got.Status != want.status || got.Duration < 0 {
			t.Fatalf("req[%d] = %+v, want op=%q status=%d", i, got, want.op, want.status)
		}
	}

	if len(obs.errors) != 3 {
		t.Fatalf("expected 3 error observations, got %d: %+v", len(obs.errors), obs.errors)
	}
	if got := obs.errors[0]; got.RequestID != failID || got.Operation != "obsFail" || got.Status != 500 || got.SQLState != "23505" || got.Table != "users" || got.Constraint != "users_pkey" || got.Panic {
		t.Fatalf("unexpected db error observation: %+v", got)
	}
	if got := obs.errors[1]; got.RequestID != panicID || got.Operation != "obsPanic" || got.Status != 500 || got.CauseType != "string" || !got.Panic {
		t.Fatalf("unexpected panic observation: %+v", got)
	}
	if got := obs.errors[2]; got.Operation != "obsStreamPanic" || got.Status != 500 || got.CauseType != "string" || !got.Panic {
		t.Fatalf("unexpected stream panic observation: %+v", got)
	}
	if strings.Contains(fmt.Sprintf("%+v", obs.errors)+fmt.Sprintf("%+v", obs.requests)+logs.String(), "PRIVATE") {
		t.Fatalf("sensitive payload leaked into observations or logs")
	}
}
