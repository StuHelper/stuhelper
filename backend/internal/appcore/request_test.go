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
