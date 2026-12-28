package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
)

const localOrigin = "http://localhost:5173"

type checks struct{}

func (*checks) Capability() string { return "checks" }

func (*checks) Check(_ context.Context, in GuardInput) *Problem {
	if in.Request != nil && in.Request.URL.Path == "/api/v1/auth/login" {
		return nil
	}
	if in.Request == nil || in.Request.URL.Path != "/api/v1/check" || in.Class != Protected || in.Principal.ID == "" {
		return appcore.NewError(403, "forbidden", "bad input")
	}
	switch in.Request.Header.Get("X-Test") {
	case "limit":
		p := appcore.NewError(429, "rate_limited", "Wait")
		p.Headers = http.Header{"Retry-After": {"12"}}
		return p
	case "challenge":
		p := appcore.NewError(403, "guard_challenge", "Confirm")
		p.Headers = http.Header{"X-Guard-Challenge": {"opaque"}}
		return p
	}
	return nil
}

func echo(context.Context, *struct{}) (*output[string], error) { return &output[string]{"ok"}, nil }

func (*checks) Register(a *API) {
	Register(a, op("POST", "/api/v1/check", "check"), RoutePolicy{Auth: Member, Cache: CacheNoStore, Guard: Protected, Consent: Required}, echo)
}

type extraGuard struct{ name string }

func (g extraGuard) Capability() string { return g.name }
func (extraGuard) Register(*API)        {}
func (extraGuard) Check(_ context.Context, in GuardInput) *Problem {
	if in.Request.Header.Get("X-Second-Guard") == "block" {
		return appcore.NewError(429, "rate_limited", "Second guard blocked")
	}
	return nil
}

func guardClient(t *testing.T, guards ...Extension) client {
	t.Helper()
	api, _ := testAPI(t, Config{DevSeed: true, LocalAuth: true}, guards...)
	c := client{t: t, api: api}
	c.login("member")
	return c
}

func TestExtensionHookSafetyAndStreaming(t *testing.T) {
	t.Parallel()
	cfg := Config{Origins: localOrigin}
	if _, err := New(&checks{}, &checks{}).Build(cfg, nil); err == nil {
		t.Fatal("duplicate capability accepted")
	}
	c := guardClient(t, &checks{}, extraGuard{"second-guard"})
	c.headers = map[string]string{"X-Test": "challenge"}
	if w := c.do("POST", "check", "", 403); w.Header().Get("X-Guard-Challenge") != "opaque" {
		t.Fatal("first guard overwritten", w.Body.String())
	}
	c.headers = map[string]string{"X-Second-Guard": "block"}
	c.do("POST", "check", "", 429)

	// CacheNoStore streams chunks directly and supports Flush() without buffering full body.
	streamAPI := appcore.NewAPI(cfg)
	flushed := false
	Register(streamAPI, op("GET", "/api/stream", "stream"), RoutePolicy{Auth: Public, Cache: CacheNoStore, Guard: None, Consent: Exempt}, func(_ context.Context, _ *struct{}) (*huma.StreamResponse, error) {
		return &huma.StreamResponse{
			Body: func(ctx huma.Context) {
				_, hw := humachi.Unwrap(ctx)
				_, _ = hw.Write([]byte("chunk-1\n"))
				if f, ok := hw.(http.Flusher); ok {
					f.Flush()
					flushed = true
				}
				_, _ = hw.Write([]byte("chunk-2\n"))
			},
		}, nil
	})
	rec := httptest.NewRecorder()
	streamAPI.ServeHTTP(rec, httptest.NewRequest("GET", "/api/stream", nil))
	if !flushed || rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" || rec.Body.String() != "chunk-1\nchunk-2\n" {
		t.Fatal(flushed, rec.Code, rec.Header(), rec.Body.String())
	}
}

func TestRequestChecks(t *testing.T) {
	t.Parallel()
	c := guardClient(t, &checks{})
	call := func(mode string, status int) *httptest.ResponseRecorder {
		t.Helper()
		c.headers = map[string]string{"X-Test": mode}
		w := c.do("POST", "check", "", status)
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Header())
		}
		return w
	}
	for _, tc := range []struct {
		mode                string
		status              int
		header, value, code string
	}{
		{"limit", 429, "Retry-After", "12", "rate_limited"},
		{"challenge", 403, "X-Guard-Challenge", "opaque", "guard_challenge"},
	} {
		w := call(tc.mode, tc.status)
		if w.Header().Get(tc.header) != tc.value || w.Header().Get("Content-Type") != "application/problem+json" || !strings.Contains(w.Body.String(), tc.code) {
			t.Fatal(w.Header(), w.Body.String())
		}
	}
	if w := call("", 403); !strings.Contains(w.Body.String(), "consent_required") {
		t.Fatal(w.Body.String())
	}
	c.headers = nil
	c.do("POST", "auth/consents", defaultConsentsBody, 200)
	call("", 200)
}

func TestAdminPolicy(t *testing.T) {
	t.Parallel()
	for _, policy := range []RoutePolicy{
		appcore.AdminPolicy("", ScopeGlobal), appcore.AdminPolicy(" ", appcore.ScopeScoped),
		appcore.AdminPolicy("platform.roles.read", appcore.ScopeNone), appcore.AdminPolicy("platform.roles.manage", 99),
		{Auth: Public, Cache: CacheNoStore, Guard: None, Consent: Required},
	} {
		a := appcore.NewAPI(Config{})
		Register(a, op("GET", "/admin", "admin"), policy, echo)
		if a.VerifyRoutes() == nil {
			t.Fatal("invalid route accepted", policy)
		}
	}
	scopedMissing := appcore.NewAPI(Config{})
	Register(scopedMissing, op("GET", "/scoped", "scoped"), appcore.AdminPolicy("platform.policies.read", appcore.ScopeScoped), echo)
	if err := scopedMissing.VerifyRoutes(); err == nil || !strings.Contains(err.Error(), "ScopedInput") {
		t.Fatalf("expected missing ScopedInput rejection, got %v", err)
	}
}

func TestWritePolicy(t *testing.T) {
	t.Parallel()
	for _, method := range []string{"POST", "PUT", "DELETE", "PATCH"} {
		for _, p := range []RoutePolicy{
			{Auth: Public, Cache: appcore.CachePublicETag, Guard: None, Consent: Exempt},
			{Auth: Admin, Permission: "platform.roles.read", Scope: ScopeGlobal, Cache: appcore.CachePrivateETag, Guard: None, Consent: Exempt},
		} {
			a := appcore.NewAPI(Config{Origins: localOrigin})
			Register(a, op(method, "/api/v1/check", "bad-cache"), p, echo)
			if a.VerifyRoutes() == nil {
				t.Fatal("cacheable write", method)
			}
			if p.Auth != Public {
				continue
			}
			r := httptest.NewRequest(method, "/api/v1/check", nil)
			r.Header.Set("Origin", localOrigin)
			r.Header.Set("If-None-Match", "*")
			w := httptest.NewRecorder()
			a.ServeHTTP(w, r)
			if w.Code != 200 || w.Header().Get("ETag") != "" || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal(w.Code, w.Header())
			}
		}
	}
}

func TestAdminAlternativePermissionsRequireResourceRead(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		method string
		scope  appcore.ScopeMode
		other  string
	}{
		{"GET", appcore.ScopeGlobal, "wiki.manage"},
		{"GET", appcore.ScopeResource, " "},
		{"POST", appcore.ScopeResource, "wiki.manage"},
	} {
		a := appcore.NewAPI(Config{})
		p := appcore.AdminPolicy("moderation.decide", tc.scope)
		p.AlternativePermissions = []string{tc.other}
		Register(a, op(tc.method, "/admin", "admin"), p, echo)
		if a.VerifyRoutes() == nil {
			t.Fatal("invalid alternative permission policy accepted", tc)
		}
	}
}

func TestConfigSecurity(t *testing.T) {
	t.Parallel()
	cfg := Config{DatabaseURL: "postgres://localhost/test", RuntimeRole: "runtime", CursorKey: strings.Repeat("x", 32)}
	const remote = "https://app.example.org"
	for _, origins := range []string{remote + "," + localOrigin, localOrigin + "," + remote, "http://app.example.org", "https://*.example.org"} {
		cfg.Origins = origins
		if New().ValidateConfig(cfg) == nil {
			t.Fatal(origins)
		}
	}
	for _, origin := range []string{remote, localOrigin, "https://localhost"} {
		cfg.Origins = origin
		if err := New().ValidateConfig(cfg); err != nil {
			t.Fatal(err)
		}
		for _, c := range appcore.NewAPI(cfg).Cookies("session", "csrf").SetCookie {
			if c.Secure != (origin != localOrigin) {
				t.Fatal(origin, c.Name)
			}
		}
	}
	cfg.Origins = remote
	cfg.DevSeed = true
	if New().ValidateConfig(cfg) == nil {
		t.Fatal("remote seeds")
	}
	if err := New().Migrate(t.Context(), cfg); err == nil || !strings.Contains(err.Error(), "development seeds") {
		t.Fatal(err)
	}
	cfg.Origins = localOrigin
	if err := New().ValidateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if err := New().Serve(cfg); err == nil || !strings.Contains(err.Error(), "development seeds") {
		t.Fatal(err)
	}
}

func TestServerProblem(t *testing.T) {
	var logs bytes.Buffer
	before := slog.Default()
	defer slog.SetDefault(before)
	ConfigureLogging(&logs)
	a := appcore.NewAPI(Config{})
	Register(a, op("GET", "/api/problem", "fail"), RoutePolicy{Auth: Public, Cache: CacheNoStore, Guard: None, Consent: Exempt}, func(context.Context, *struct{}) (*struct{}, error) { return nil, errors.New("sensitive-credential") })
	w := httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest("GET", "/api/problem", nil))
	if w.Code != 500 || !json.Valid(logs.Bytes()) || !strings.Contains(w.Body.String(), "internal") || !strings.Contains(logs.String(), "cause_type") || !strings.Contains(logs.String(), `"operation":"fail"`) || strings.Contains(w.Body.String()+logs.String(), "sensitive-credential") {
		t.Fatal(w.Code, logs.String(), w.Body.String())
	}

	logs.Reset()
	cancelAPI := appcore.NewAPI(Config{})
	Register(cancelAPI, op("GET", "/api/cancel", "cancel"), RoutePolicy{Auth: Public, Cache: CacheNoStore, Guard: None, Consent: Exempt}, func(context.Context, *struct{}) (*struct{}, error) { return nil, context.Canceled })

	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	cw := httptest.NewRecorder()
	cancelAPI.ServeHTTP(cw, httptest.NewRequest("GET", "/api/cancel", nil).WithContext(canceledCtx))
	if cw.Code != 499 || logs.Len() != 0 {
		t.Fatalf("client-canceled request: status=%d logs=%q", cw.Code, logs.String())
	}

	aw := httptest.NewRecorder()
	cancelAPI.ServeHTTP(aw, httptest.NewRequest("GET", "/api/cancel", nil))
	if aw.Code != 500 || !json.Valid(logs.Bytes()) || !strings.Contains(logs.String(), `"operation":"cancel"`) || !strings.Contains(logs.String(), `"cause_type"`) {
		t.Fatalf("internal canceled error: status=%d logs=%q", aw.Code, logs.String())
	}
}
