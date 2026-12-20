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

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
)

const localOrigin = "http://localhost:5173"

type checks struct{ consent, verified bool }

func (*checks) Capability() string { return "checks" }

func (c *checks) CheckConsent(context.Context, Principal) error {
	if !c.consent {
		return ErrConsentRequired
	}
	return nil
}

func (c *checks) Verify(context.Context, Principal) error {
	if !c.verified {
		return errors.New("not verified")
	}
	return nil
}

func (*checks) Check(_ context.Context, in GuardInput) *Problem {
	if in.Request == nil || in.Request.URL.Path != "/api/check" || in.Class != Protected || in.Principal.ID == "" {
		return NewError(403, "forbidden", "bad input")
	}
	switch in.Request.Header.Get("X-Test") {
	case "limit":
		p := NewError(429, "rate_limited", "Wait")
		p.Headers = http.Header{"Retry-After": {"12"}}
		return p
	case "challenge":
		p := NewError(403, "guard_challenge", "Confirm")
		p.Headers = http.Header{"X-Guard-Challenge": {"opaque"}}
		return p
	}
	return nil
}

func (*checks) Authenticate(r *http.Request) (Principal, string, error) {
	if r.Header.Get("X-Auth") == "member" {
		return Principal{ID: "u-1", Username: "member", DisplayName: "Member", Permissions: []string{}, Grants: []Grant{}}, "csrf", nil
	}
	return Principal{}, "", nil
}

func echo(context.Context, *struct{}) (*output[string], error) { return &output[string]{"ok"}, nil }

func (*checks) Register(a *API) {
	Register(a, op("POST", "/api/check", "check"), RoutePolicy{Auth: Member, Cache: CacheNoStore, Guard: Protected, Consent: Required, RequireVerification: true}, echo)
}

type extraGuard struct{ name string }

func (g extraGuard) Capability() string { return g.name }
func (extraGuard) Register(*API)        {}
func (extraGuard) Check(_ context.Context, in GuardInput) *Problem {
	if in.Request.Header.Get("X-Second-Guard") == "block" {
		return NewError(429, "rate_limited", "Second guard blocked")
	}
	return nil
}

type dupAuth struct{ name string }

func (d dupAuth) Capability() string { return d.name }
func (dupAuth) Register(*API)        {}
func (dupAuth) Authenticate(*http.Request) (Principal, string, error) {
	return Principal{}, "", nil
}

type onlyConsent struct{ name string }

func (c onlyConsent) Capability() string                          { return c.name }
func (onlyConsent) Register(*API)                                 {}
func (onlyConsent) CheckConsent(context.Context, Principal) error { return nil }

type onlyVerify struct{ name string }

func (v onlyVerify) Capability() string                    { return v.name }
func (onlyVerify) Register(*API)                           {}
func (onlyVerify) Verify(context.Context, Principal) error { return nil }

func TestExtensionHookSafetyAndStreaming(t *testing.T) {
	cfg := Config{Origins: localOrigin}
	c1 := &checks{consent: true, verified: true}
	c2 := &checks{consent: true, verified: true}
	if _, err := New(c1, c2).Build(cfg, nil); err == nil {
		t.Fatal("duplicate capability accepted")
	}
	if _, err := New(dupAuth{"auth1"}, dupAuth{"auth2"}).Build(cfg, nil); err == nil || !strings.Contains(err.Error(), "duplicate AuthProvider") {
		t.Fatal("duplicate AuthProvider accepted")
	}
	if _, err := New(onlyConsent{"c1"}, onlyConsent{"c2"}).Build(cfg, nil); err == nil || !strings.Contains(err.Error(), "duplicate ConsentHook") {
		t.Fatal("duplicate ConsentHook accepted")
	}
	if _, err := New(onlyVerify{"v1"}, onlyVerify{"v2"}).Build(cfg, nil); err == nil || !strings.Contains(err.Error(), "duplicate VerificationHook") {
		t.Fatal("duplicate VerificationHook accepted")
	}

	// Multiple GuardHooks compose in Registration order instead of overwriting earlier hooks.
	chained, err := New(c1, extraGuard{"second-guard"}).Build(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	r1 := httptest.NewRequest("POST", "/api/check", nil)
	r1.Header.Set("Origin", localOrigin)
	r1.Header.Set("X-Auth", "member")
	r1.Header.Set("X-CSRF-Token", "csrf")
	r1.AddCookie(&http.Cookie{Name: "stuhelper_csrf", Value: "csrf"})
	r1.Header.Set("X-Test", "challenge")
	w1 := httptest.NewRecorder()
	chained.ServeHTTP(w1, r1)
	if w1.Code != 403 || w1.Header().Get("X-Guard-Challenge") != "opaque" {
		t.Fatal("first guard overwritten:", w1.Code, w1.Body.String())
	}
	r2 := httptest.NewRequest("POST", "/api/check", nil)
	r2.Header.Set("Origin", localOrigin)
	r2.Header.Set("X-Auth", "member")
	r2.Header.Set("X-CSRF-Token", "csrf")
	r2.AddCookie(&http.Cookie{Name: "stuhelper_csrf", Value: "csrf"})
	r2.Header.Set("X-Second-Guard", "block")
	w2 := httptest.NewRecorder()
	chained.ServeHTTP(w2, r2)
	if w2.Code != 429 {
		t.Fatal("second guard did not execute:", w2.Code)
	}

	// CacheNoStore streams chunks directly and supports Flush() without buffering full body.
	streamAPI := NewAPI(cfg)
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
	cfg := Config{Origins: localOrigin}
	checks := &checks{}
	a, err := New(checks).Build(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	call := func(api *API, mode string, status int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/check", nil)
		r.Header.Set("Origin", localOrigin)
		r.Header.Set("X-Auth", "member")
		r.Header.Set("X-CSRF-Token", "csrf")
		r.AddCookie(&http.Cookie{Name: "stuhelper_csrf", Value: "csrf"})
		r.Header.Set("X-Test", mode)
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Code, w.Body.String())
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
		w := call(a, tc.mode, tc.status)
		if w.Header().Get(tc.header) != tc.value || w.Header().Get("Content-Type") != "application/problem+json" || !strings.Contains(w.Body.String(), tc.code) {
			t.Fatal(w.Header(), w.Body.String())
		}
	}
	checks.verified = true
	if w := call(a, "", 403); !strings.Contains(w.Body.String(), "consent_required") {
		t.Fatal(w.Body.String())
	}
	checks.verified, checks.consent = false, true
	call(a, "", 403)
	checks.verified = true
	call(a, "", 200)

	// Unexpected errors from custom ConsentHook must surface as 503 internal, not 403 consent_required.
	broken := &consentErrHook{err: errors.New("upstream db down")}
	brokenAPI, err := New(memberAuth{}, broken).Build(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	Register(brokenAPI, op("POST", "/api/check", "consentErr"), RoutePolicy{Auth: Member, Cache: CacheNoStore, Guard: None, Consent: Required}, echo)
	if w := call(brokenAPI, "", 503); !strings.Contains(w.Body.String(), `"code":"internal"`) {
		t.Fatal(w.Body.String())
	}
}

type memberAuth struct{}

func (memberAuth) Capability() string { return "member-auth" }
func (memberAuth) Register(*API)      {}
func (memberAuth) Authenticate(r *http.Request) (Principal, string, error) {
	if r.Header.Get("X-Auth") == "member" {
		return Principal{ID: "u-1", Username: "member", DisplayName: "Member", Permissions: []string{}, Grants: []Grant{}}, "csrf", nil
	}
	return Principal{}, "", nil
}

type consentErrHook struct{ err error }

func (*consentErrHook) Capability() string                              { return "consent-err" }
func (*consentErrHook) Register(*API)                                   {}
func (h *consentErrHook) CheckConsent(context.Context, Principal) error { return h.err }

func TestAdminPolicy(t *testing.T) {
	for _, policy := range []RoutePolicy{
		AdminPolicy("", ScopeGlobal), AdminPolicy(" ", ScopeScoped),
		AdminPolicy("platform.roles.read", ScopeNone), AdminPolicy("platform.roles.manage", 99),
		{Auth: Public, Cache: CacheNoStore, Guard: None, Consent: Required},
		{Auth: Public, Cache: CacheNoStore, Guard: None, Consent: Exempt, RequireVerification: true},
	} {
		a := NewAPI(Config{})
		Register(a, op("GET", "/admin", "admin"), policy, echo)
		if a.VerifyRoutes() == nil {
			t.Fatal("invalid route accepted", policy)
		}
	}
	scopedMissing := NewAPI(Config{})
	Register(scopedMissing, op("GET", "/scoped", "scoped"), AdminPolicy("platform.policies.read", ScopeScoped), echo)
	if err := scopedMissing.VerifyRoutes(); err == nil || !strings.Contains(err.Error(), "ScopedInput") {
		t.Fatalf("expected missing ScopedInput rejection, got %v", err)
	}
}

func TestWritePolicy(t *testing.T) {
	for _, method := range []string{"POST", "PUT", "DELETE", "PATCH"} {
		for _, p := range []RoutePolicy{
			{Auth: Public, Cache: CachePublicETag, Guard: None, Consent: Exempt},
			{Auth: Admin, Permission: "platform.roles.read", Scope: ScopeGlobal, Cache: CachePrivateETag, Guard: None, Consent: Exempt},
		} {
			a := NewAPI(Config{Origins: localOrigin})
			Register(a, op(method, "/api/check", "bad-cache"), p, echo)
			if a.VerifyRoutes() == nil {
				t.Fatal("cacheable write", method)
			}
			if p.Auth != Public {
				continue
			}
			r := httptest.NewRequest(method, "/api/check", nil)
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

func TestConfigSecurity(t *testing.T) {
	cfg := Config{DatabaseURL: "postgres://localhost/test", RuntimeRole: "runtime", CursorKey: strings.Repeat("x", 32)}
	const remote = "https://app.example.org"
	for _, origins := range []string{remote + "," + localOrigin, localOrigin + "," + remote, "http://app.example.org", "https://*.example.org"} {
		cfg.Origins = origins
		if ValidateConfig(cfg) == nil {
			t.Fatal(origins)
		}
	}
	for _, origin := range []string{remote, localOrigin, "https://localhost"} {
		cfg.Origins = origin
		if err := ValidateConfig(cfg); err != nil {
			t.Fatal(err)
		}
		for _, c := range NewAPI(cfg).Cookies("session", "csrf").SetCookie {
			if c.Secure != (origin != localOrigin) {
				t.Fatal(origin, c.Name)
			}
		}
	}
	cfg.Origins = remote
	cfg.DevSeed = true
	if ValidateConfig(cfg) == nil {
		t.Fatal("remote seeds")
	}
	if err := Migrate(t.Context(), cfg); err == nil || !strings.Contains(err.Error(), "development seeds") {
		t.Fatal(err)
	}
	cfg.Origins = localOrigin
	if err := ValidateConfig(cfg); err != nil {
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
	a := NewAPI(Config{})
	Register(a, op("GET", "/api/problem", "fail"), RoutePolicy{Auth: Public, Cache: CacheNoStore, Guard: None, Consent: Exempt}, func(context.Context, *struct{}) (*struct{}, error) { return nil, errors.New("sensitive-credential") })
	w := httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest("GET", "/api/problem", nil))
	if w.Code != 500 || !json.Valid(logs.Bytes()) || !strings.Contains(w.Body.String(), "internal") || !strings.Contains(logs.String(), "cause_type") || !strings.Contains(logs.String(), `"operation":"fail"`) || strings.Contains(w.Body.String()+logs.String(), "sensitive-credential") {
		t.Fatal(w.Code, logs.String(), w.Body.String())
	}

	logs.Reset()
	cancelAPI := NewAPI(Config{})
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
