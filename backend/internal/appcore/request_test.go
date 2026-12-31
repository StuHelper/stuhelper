package appcore

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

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
	mu       sync.Mutex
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
	Register(a, op("GET", "/obs/ready-cancel", "obsReadyCancel"), policy, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		return nil, TransientError(ctx, "readiness", errors.New("failed to verify signature: fetching keys context canceled"))
	})
	Register(a, op("GET", "/obs/ready-timeout", "obsReadyTimeout"), policy, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		return nil, TransientError(ctx, "readiness", context.DeadlineExceeded)
	})
	Register(a, op("GET", "/obs/double-error", "obsDoubleError"), policy, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		LogFailure(ctx, "obsDoubleError", 500, errors.New("first-boom"))
		panic("second-boom")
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
	Register(a, op("GET", "/obs/stream-fail", "obsStreamFail"), policy, func(context.Context, *struct{}) (*huma.StreamResponse, error) {
		return &huma.StreamResponse{Body: func(ctx huma.Context) {
			ctx.SetStatus(http.StatusPartialContent)
			_, _ = ctx.BodyWriter().Write([]byte("chunk"))
			LogFailure(ctx.Context(), "obsStreamFail", 500, errors.New("storage-read-err"))
			panic(http.ErrAbortHandler)
		}}, nil
	})
	Register(a, op("GET", "/obs/stream-disconnect", "obsStreamDisconnect"), policy, func(context.Context, *struct{}) (*huma.StreamResponse, error) {
		return &huma.StreamResponse{Body: func(ctx huma.Context) {
			ctx.SetStatus(http.StatusOK)
			_, _ = ctx.BodyWriter().Write([]byte("chunk"))
			RecordStreamAbort(ctx.Context(), 499)
			panic(http.ErrAbortHandler)
		}}, nil
	})
}

func (e *testObserverExt) ObserveRequest(_ context.Context, obs RequestObservation) {
	e.mu.Lock()
	e.requests = append(e.requests, obs)
	e.mu.Unlock()
}

func (e *testObserverExt) ObserveError(_ context.Context, obs ErrorObservation) {
	e.mu.Lock()
	e.errors = append(e.errors, obs)
	e.mu.Unlock()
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

	// 7. Real attachment stream server failure (206 wire -> logical 500, 1 error observation)
	func() {
		defer func() {
			if v := recover(); v != http.ErrAbortHandler {
				t.Fatalf("expected ErrAbortHandler, got %v", v)
			}
		}()
		w = httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/obs/stream-fail", nil))
	}()

	// 8. Real attachment stream client disconnect (200 wire -> logical 499, 0 error observations)
	func() {
		defer func() {
			if v := recover(); v != http.ErrAbortHandler {
				t.Fatalf("expected ErrAbortHandler, got %v", v)
			}
		}()
		w = httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/obs/stream-disconnect", nil))
	}()

	// 9. Direct 503 path with canceled context (even flattened without %w) -> 499, 0 error observations
	w = httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/obs/ready-cancel", nil).WithContext(cancelCtx))
	if w.Code != 499 {
		t.Fatalf("expected 499 on ready-cancel, got %d", w.Code)
	}

	// 9b. Upstream deadline exceeded while client is still connected -> 503, 1 error observation
	w = httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/obs/ready-timeout", nil))
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on ready-timeout, got %d", w.Code)
	}

	// 10. LogFailure followed by panic -> at most 1 error observation per request
	w = httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/obs/double-error", nil))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 on double-error, got %d", w.Code)
	}

	// 11. Custom arbitrary HTTP method normalized to OTHER at SPI boundary
	w = httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest("BREW", "/unknown-custom-verb", nil))

	if len(obs.requests) != 12 {
		t.Fatalf("expected 12 request observations, got %d: %+v", len(obs.requests), obs.requests)
	}
	wantReq := []struct {
		op     string
		method string
		status int
	}{
		{"obsOK", http.MethodGet, http.StatusNoContent},
		{"unmatched", http.MethodGet, http.StatusNotFound},
		{"obsFail", http.MethodGet, http.StatusInternalServerError},
		{"obsCancel", http.MethodGet, 499},
		{"obsPanic", http.MethodGet, http.StatusInternalServerError},
		{"obsStreamPanic", http.MethodGet, http.StatusInternalServerError},
		{"obsStreamFail", http.MethodGet, http.StatusInternalServerError},
		{"obsStreamDisconnect", http.MethodGet, 499},
		{"obsReadyCancel", http.MethodGet, 499},
		{"obsReadyTimeout", http.MethodGet, http.StatusServiceUnavailable},
		{"obsDoubleError", http.MethodGet, http.StatusInternalServerError},
		{"unmatched", "OTHER", http.StatusMethodNotAllowed},
	}
	for i, want := range wantReq {
		got := obs.requests[i]
		if got.Operation != want.op || got.Method != want.method || got.Status != want.status || got.Duration < 0 {
			t.Fatalf("req[%d] = %+v, want op=%q method=%q status=%d", i, got, want.op, want.method, want.status)
		}
	}

	if len(obs.errors) != 6 {
		t.Fatalf("expected 6 error observations, got %d: %+v", len(obs.errors), obs.errors)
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
	if got := obs.errors[3]; got.Operation != "obsStreamFail" || got.Status != 500 || got.Panic {
		t.Fatalf("unexpected stream fail observation: %+v", got)
	}
	if got := obs.errors[4]; got.Operation != "readiness" || got.Status != 503 || got.Panic {
		t.Fatalf("unexpected ready-timeout error observation: %+v", got)
	}
	if got := obs.errors[5]; got.Operation != "obsDoubleError" || got.Status != 500 || !got.Panic || got.CauseType != "string" {
		t.Fatalf("expected panic to take precedence over earlier LogFailure, got: %+v", got)
	}
	if strings.Contains(fmt.Sprintf("%+v", obs.errors)+fmt.Sprintf("%+v", obs.requests)+logs.String(), "PRIVATE") {
		t.Fatalf("sensitive payload leaked into observations or logs")
	}

	// Concurrent race verification
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rw := httptest.NewRecorder()
			a.ServeHTTP(rw, httptest.NewRequest(http.MethodGet, "/obs/ok", nil))
		}()
	}
	wg.Wait()
}

type guardSpyExt struct {
	mu     sync.Mutex
	inputs []GuardInput
}

func (*guardSpyExt) Capability() string { return "test.guard.spy" }
func (*guardSpyExt) Register(a *API) {
	Register(a, op("GET", "/guard/probe", "guardProbeOp"), RoutePolicy{
		Auth: Public, Cache: CacheNoStore, Guard: Protected, Consent: Exempt,
	}, func(ctx context.Context, _ *struct{}) (*output[string], error) {
		return &output[string]{Body: ClientIP(ctx)}, nil
	})
}
func (g *guardSpyExt) Check(_ context.Context, in GuardInput) *Problem {
	g.mu.Lock()
	g.inputs = append(g.inputs, in)
	g.mu.Unlock()
	return nil
}

func TestTrustedProxyClientIPAndGuardInput(t *testing.T) {
	if _, err := (Config{TrustedProxies: "not-a-cidr"}).ParseTrustedProxies(); err == nil {
		t.Fatal("expected invalid CIDR error")
	}
	if _, err := (Config{TrustedProxies: "127.0.0.1/32, "}).ParseTrustedProxies(); err == nil {
		t.Fatal("expected trailing comma empty entry error")
	}

	spy := &guardSpyExt{}
	a, err := New(nil, spy).Build(Config{TrustedProxies: "172.18.0.0/16,10.0.0.1"}, nil)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name       string
		remoteAddr string
		xff        string
		xRealIP    string
		wantIP     string
	}{
		{
			name:       "untrusted peer cannot spoof xff",
			remoteAddr: "198.51.100.7:44321",
			xff:        "203.0.113.99",
			xRealIP:    "203.0.113.88",
			wantIP:     "198.51.100.7",
		},
		{
			name:       "trusted proxy peels right-to-left ignoring attacker prefix",
			remoteAddr: "172.18.0.5:51234",
			xff:        "spoofed.invalid, 1.1.1.1, 203.0.113.42, 10.0.0.1",
			wantIP:     "203.0.113.42",
		},
		{
			name:       "trusted proxy ipv4-mapped ipv6 normalized",
			remoteAddr: "[::ffff:172.18.0.6]:51234",
			xff:        "::ffff:203.0.113.10",
			wantIP:     "203.0.113.10",
		},
		{
			name:       "trusted proxy falls back to X-Real-IP when XFF empty",
			remoteAddr: "10.0.0.1:12345",
			xRealIP:    "2001:db8::5",
			wantIP:     "2001:db8::5",
		},
		{
			name:       "trusted proxy rejects malformed right hop and falls back without trusting X-Real-IP",
			remoteAddr: "172.18.0.5:12345",
			xff:        "203.0.113.7, garbage",
			xRealIP:    "203.0.113.9",
			wantIP:     "172.18.0.5",
		},
		{
			name:       "trusted proxy all-trusted XFF chain does not fall back to X-Real-IP",
			remoteAddr: "172.18.0.5:12345",
			xff:        "10.0.0.1, 172.18.0.9",
			xRealIP:    "203.0.113.9",
			wantIP:     "172.18.0.5",
		},
	}

	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/guard/probe", nil)
		req.RemoteAddr = tc.remoteAddr
		if tc.xff != "" {
			req.Header.Set("X-Forwarded-For", tc.xff)
		}
		if tc.xRealIP != "" {
			req.Header.Set("X-Real-IP", tc.xRealIP)
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d %s", tc.name, w.Code, w.Body.String())
		}
		var got string
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || got != tc.wantIP {
			t.Fatalf("%s: handler ClientIP=%q want=%q (err=%v)", tc.name, got, tc.wantIP, err)
		}
		last := spy.inputs[len(spy.inputs)-1]
		if last.Operation != "guardProbeOp" || last.ClientIP != tc.wantIP {
			t.Fatalf("%s: guard input=%+v want op=guardProbeOp ip=%q", tc.name, last, tc.wantIP)
		}
	}
}

type nopSeekCloser struct{ *bytes.Reader }

func (nopSeekCloser) Close() error { return nil }

type transformHookA struct{}

func (*transformHookA) Capability() string { return "test.transform.a" }
func (*transformHookA) Register(*API)      {}
func (*transformHookA) TransformFile(_ context.Context, _ FileTransferInput, _ func() (io.ReadCloser, error)) (*FileTransferResult, bool, error) {
	data := []byte("hello")
	return &FileTransferResult{Body: nopSeekCloser{bytes.NewReader(data)}, Size: int64(len(data))}, true, nil
}

type transformHookB struct{}

func (*transformHookB) Capability() string { return "test.transform.b" }
func (*transformHookB) Register(*API)      {}
func (*transformHookB) TransformFile(_ context.Context, _ FileTransferInput, open func() (io.ReadCloser, error)) (*FileTransferResult, bool, error) {
	rc, err := open()
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = rc.Close() }()
	_, _ = io.ReadAll(rc) // exhaust previous body, then decline transform
	return nil, false, nil
}

func TestTransformFileRewindsAfterNonTransformingHook(t *testing.T) {
	a, err := New(nil, &transformHookA{}, &transformHookB{}).Build(Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, ok, err := a.TransformFile(t.Context(), FileTransferInput{FileName: "a.txt", MimeType: "text/plain", Size: 1}, func() (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader("x")), nil
	})
	if err != nil || !ok || res == nil {
		t.Fatalf("expected transformed result, ok=%v err=%v", ok, err)
	}
	defer func() { _ = res.Body.Close() }()
	got, err := io.ReadAll(res.Body)
	if err != nil || string(got) != "hello" || res.Size != 5 {
		t.Fatalf("expected rewound 5-byte body 'hello', got %q (size=%d err=%v)", string(got), res.Size, err)
	}
}

type downloadHook func(FileTransferInput) *FileTransferResult

func (h downloadHook) TransformFile(_ context.Context, in FileTransferInput, _ func() (io.ReadCloser, error)) (*FileTransferResult, bool, error) {
	return h(in), true, nil
}

func TestDownloadHooksPreserveOrder(t *testing.T) {
	api := NewAPI(Config{})
	var finished string
	for _, tag := range []string{"a", "b"} {
		api.RegisterFileTransferHook(downloadHook(func(in FileTransferInput) *FileTransferResult {
			if in.DeliveryPurpose != DeliveryExplicitExport {
				t.Fatal(in.DeliveryPurpose)
			}
			return &FileTransferResult{
				Body: nopSeekCloser{bytes.NewReader([]byte(tag))}, Size: int64(len(tag)),
				OnFinish: func(context.Context, FileTransferOutcome) { finished += tag },
			}
		}))
	}
	res, ok, err := api.TransformFile(t.Context(), FileTransferInput{}, nil)
	if err != nil || !ok || res.Body == nil {
		t.Fatal(res, err)
	}
	defer func() { _ = res.Body.Close() }()
	if data, err := io.ReadAll(res.Body); err != nil || string(data) != "b" {
		t.Fatal(string(data), err)
	}
	res.OnFinish(t.Context(), FileTransferOutcome{Status: 200})
	if finished != "ab" {
		t.Fatal(finished)
	}
}

func TestDownloadHookRequiresBody(t *testing.T) {
	api := NewAPI(Config{})
	var statuses []int
	api.RegisterFileTransferHook(downloadHook(func(FileTransferInput) *FileTransferResult {
		return &FileTransferResult{OnFinish: func(_ context.Context, out FileTransferOutcome) {
			statuses = append(statuses, out.Status)
		}}
	}))
	for _, in := range []FileTransferInput{{}, {InPackage: true}} {
		if res, ok, err := api.TransformFile(t.Context(), in, nil); err == nil || ok || res != nil {
			t.Fatal("accepted missing body on a full transfer")
		}
	}
	if len(statuses) != 2 || statuses[0] != 500 || statuses[1] != 500 {
		t.Fatal(statuses)
	}
}

func TestProblemHeadersPropagatedByHumaHandlerAndDownloadTickets(t *testing.T) {
	a := NewAPI(Config{CursorKey: strings.Repeat("k", 32)})
	Register(a, op("GET", "/rate-limit-hdr", "rateLimitHdrOp"), RoutePolicy{
		Auth: Public, Cache: CacheNoStore, Guard: None, Consent: Exempt,
	}, func(context.Context, *struct{}) (*struct{}, error) {
		p := NewError(http.StatusTooManyRequests, "rate_limited", "slow down")
		p.Headers = http.Header{"Retry-After": {"42"}}
		return nil, p
	})

	w := httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/rate-limit-hdr", nil))
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "42" {
		t.Fatalf("expected 429 with Retry-After=42, got %d hdr=%v", w.Code, w.Header())
	}

	tok, err := a.MintDownloadTicket("u1", "/api/v1/resources/abc/files/f1/download", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	goodReq := httptest.NewRequest(http.MethodGet, "/api/v1/resources/abc/files/f1/download?ticket="+tok, nil)
	if !a.verifyDownloadTicket(goodReq, "u1") {
		t.Fatal("expected valid download ticket for matching user and path")
	}
	if a.verifyDownloadTicket(goodReq, "u2") {
		t.Fatal("ticket must not validate for different user")
	}
	wrongPath := httptest.NewRequest(http.MethodGet, "/api/v1/resources/abc/files/f2/download?ticket="+tok, nil)
	if a.verifyDownloadTicket(wrongPath, "u1") {
		t.Fatal("ticket must not validate for different path")
	}
}

type schoolGuardFunc func(context.Context, GuardInput) *Problem

func (f schoolGuardFunc) Check(ctx context.Context, in GuardInput) *Problem { return f(ctx, in) }

func TestSchoolPathNormalizationAndPerAPIHooks(t *testing.T) {
	type schoolProbeInput struct {
		School string `path:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
	}

	buildAPI := func(tag string, seen *[]string) *API {
		a := NewAPI(Config{CursorKey: strings.Repeat("k", 32)})
		a.RegisterGuardHook(schoolGuardFunc(func(_ context.Context, in GuardInput) *Problem {
			*seen = append(*seen, tag+":"+in.School)
			return nil
		}))
		Register(a, op("GET", "/api/v1/schools/{school}/probe", "probeSchool"), RoutePolicy{
			Auth: Public, Cache: CacheNoStore, Guard: Protected, Consent: Exempt,
		}, func(_ context.Context, in *schoolProbeInput) (*output[string], error) {
			return &output[string]{Body: in.School}, nil
		})
		return a
	}

	var seenA, seenB []string
	apiA := buildAPI("A", &seenA)
	apiB := buildAPI("B", &seenB)

	// 1. Plain and percent-encoded equivalents MUST normalize identically for GuardHook and Huma.
	for _, rawURL := range []string{"/api/v1/schools/buaa/probe", "/api/v1/schools/%62uaa/probe"} {
		w := httptest.NewRecorder()
		apiA.ServeHTTP(w, httptest.NewRequest(http.MethodGet, rawURL, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("%s: expected 200, got %d %s", rawURL, w.Code, w.Body.String())
		}
		var body string
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body != "buaa" {
			t.Fatalf("%s: handler school=%q err=%v", rawURL, body, err)
		}
	}
	if len(seenA) != 2 || seenA[0] != "A:buaa" || seenA[1] != "A:buaa" {
		t.Fatalf("expected identical normalized guard school 'A:buaa', got %v", seenA)
	}

	// 2. Double-encoded, invalid slug, and malformed escape MUST be rejected with 422 BEFORE GuardHook.
	for _, bad := range []struct {
		path    string
		rawPath string
	}{
		{"/api/v1/schools/%62uaa/probe", "/api/v1/schools/%2562uaa/probe"},
		{"/api/v1/schools/BUAA/probe", ""},
		{"/api/v1/schools/a/probe", ""},
		{"/api/v1/schools/%ZZ/probe", "/api/v1/schools/%ZZ/probe"},
	} {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/schools/placeholder/probe", nil)
		req.URL.Path = bad.path
		req.URL.RawPath = bad.rawPath
		w := httptest.NewRecorder()
		apiA.ServeHTTP(w, req)
		if w.Code != http.StatusUnprocessableEntity {
			t.Fatalf("bad school path %q (raw=%q): expected 422, got %d %s", bad.path, bad.rawPath, w.Code, w.Body.String())
		}
	}
	if len(seenA) != 2 {
		t.Fatalf("invalid school paths must be rejected before GuardHook; got %v", seenA)
	}

	// 3. Per-API hooks remain completely isolated between two API instances.
	wB := httptest.NewRecorder()
	apiB.ServeHTTP(wB, httptest.NewRequest(http.MethodGet, "/api/v1/schools/east/probe", nil))
	if wB.Code != http.StatusOK {
		t.Fatalf("apiB expected 200, got %d", wB.Code)
	}
	if len(seenA) != 2 || len(seenB) != 1 || seenB[0] != "B:east" {
		t.Fatalf("cross-API hook bleed: seenA=%v seenB=%v", seenA, seenB)
	}

	// 4. GuardHook 503 and 499 problems pass through unchanged; unexpected statuses map to 500.
	for _, tc := range []struct {
		name   string
		prob   *Problem
		expect int
	}{
		{"unavailable", ServerError(t.Context(), http.StatusServiceUnavailable, "guard.rules", errors.New("db down")), http.StatusServiceUnavailable},
		{"canceled", canceled(), 499},
		{"unregistered_status", NewError(http.StatusTeapot, "invalid", "teapot"), http.StatusInternalServerError},
	} {
		a := NewAPI(Config{CursorKey: strings.Repeat("k", 32)})
		a.RegisterGuardHook(schoolGuardFunc(func(_ context.Context, _ GuardInput) *Problem {
			return tc.prob
		}))
		Register(a, op("GET", "/api/v1/schools/{school}/probe", "probeSchool"), RoutePolicy{
			Auth: Public, Cache: CacheNoStore, Guard: Protected, Consent: Exempt,
		}, func(_ context.Context, in *schoolProbeInput) (*output[string], error) {
			return &output[string]{Body: in.School}, nil
		})
		w := httptest.NewRecorder()
		a.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/schools/east/probe", nil))
		if w.Code != tc.expect {
			t.Fatalf("%s: expected %d, got %d %s", tc.name, tc.expect, w.Code, w.Body.String())
		}
	}
}

func TestRecusalErrorAndEligibilityBypass(t *testing.T) {
	prob := RecusalRequired()
	if prob.Status != http.StatusForbidden || prob.Code != "moderation_recusal_required" {
		t.Fatalf("unexpected recusal problem: %+v", prob)
	}
	validPolicy := RoutePolicy{
		Auth:              Member,
		Cache:             CachePrivateETag,
		Guard:             Protected,
		Consent:           Required,
		EligibilityAction: "content.enter",
		EligibilityBypass: &EligibilityBypass{Module: "wiki", Permissions: []string{"wiki.moderate", "wiki.manage"}},
	}
	if !validPolicy.valid() {
		t.Fatal("expected valid policy with EligibilityBypass")
	}
	for _, bad := range []RoutePolicy{
		{Auth: Member, Cache: CacheNoStore, Guard: Protected, Consent: Required, EligibilityBypass: &EligibilityBypass{Permissions: []string{"wiki.moderate"}}},
		{Auth: Member, Cache: CacheNoStore, Guard: Protected, Consent: Required, EligibilityAction: "content.enter", EligibilityBypass: &EligibilityBypass{}},
		{Auth: Member, Cache: CacheNoStore, Guard: Protected, Consent: Required, EligibilityAction: "content.enter", EligibilityBypass: &EligibilityBypass{Permissions: []string{" "}}},
	} {
		if bad.valid() {
			t.Fatalf("expected invalid policy: %+v", bad)
		}
	}
	bypass := validPolicy.EligibilityBypass
	cases := []struct {
		name   string
		grants []Grant
		school string
		want   bool
	}{
		{"regular_student", nil, "east", false},
		{"super_admin_global", []Grant{{Permission: "wiki.moderate", Scope: GlobalScope}}, "east", true},
		{"east_moderator_on_east", []Grant{{Permission: "wiki.moderate", Scope: Scope{School: "east", Campus: "north", Module: "wiki", GroupID: "wiki.1"}}}, "east", true},
		{"east_moderator_on_west", []Grant{{Permission: "wiki.moderate", Scope: Scope{School: "east", Campus: "*", Module: "wiki", GroupID: "*"}}}, "west", false},
		{"east_manager_on_east", []Grant{{Permission: "wiki.manage", Scope: Scope{School: "east", Campus: "*", Module: "wiki", GroupID: "*"}}}, "east", true},
		{"wrong_permission", []Grant{{Permission: "catalog.manage", Scope: GlobalScope}}, "east", false},
		{"wrong_module", []Grant{{Permission: "wiki.moderate", Scope: Scope{School: "east", Campus: "*", Module: "groups", GroupID: "*"}}}, "east", false},
	}
	for _, tc := range cases {
		if got := grantsAllowEligibilityBypass(tc.grants, bypass, tc.school); got != tc.want {
			t.Fatalf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
