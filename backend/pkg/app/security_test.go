package app

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const localOrigin = "http://localhost:5173"

type checks struct{ consent, verified bool }

func (*checks) Capability() string { return "checks" }

func (c *checks) CheckConsent(context.Context, Principal) error {
	if !c.consent {
		return errors.New("missing consent")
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
	if in.Request == nil || in.Request.URL.Path != "/api/check" || in.Class != Protected || in.Principal.ID != "" {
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

func echo(context.Context, *struct{}) (*output[string], error) { return &output[string]{"ok"}, nil }

func (*checks) Register(a *API) {
	Register(a, op("POST", "/api/check", "check"), RoutePolicy{Auth: Public, Cache: CacheNoStore, Guard: Protected, Consent: Required, RequireVerification: true}, echo)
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
	call(a, "", 403)
	checks.verified, checks.consent = false, true
	call(a, "", 403)
	checks.verified = true
	call(a, "", 200)
	core := newAPI(cfg)
	Register(core, op("POST", "/api/check", "consent"), RoutePolicy{Auth: Public, Cache: CacheNoStore, Guard: None, Consent: Required}, echo)
	if err := core.VerifyRoutes(); err != nil {
		t.Fatal(err)
	}
	call(core, "", 403)
	core.consent = checks
	call(core, "", 200)
}

func TestWritePolicy(t *testing.T) {
	for _, method := range []string{"POST", "PUT", "DELETE", "PATCH"} {
		for _, p := range []RoutePolicy{
			{Auth: Public, Cache: CachePublicETag, Guard: None, Consent: Exempt},
			{Auth: Admin, Cache: CachePrivateETag, Guard: None, Consent: Exempt},
		} {
			a := newAPI(Config{Origins: localOrigin})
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
		for _, c := range newAPI(cfg).cookies("session", "csrf").SetCookie {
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
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	a := newAPI(Config{})
	Register(a, op("GET", "/api/problem", "fail"), RoutePolicy{Auth: Public, Cache: CacheNoStore, Guard: None, Consent: Exempt}, func(context.Context, *struct{}) (*struct{}, error) { return nil, errors.New("sensitive-credential") })
	w := httptest.NewRecorder()
	a.ServeHTTP(w, httptest.NewRequest("GET", "/api/problem", nil))
	if w.Code != 500 || !strings.Contains(w.Body.String(), "internal") || !strings.Contains(logs.String(), "cause_type") || !strings.Contains(logs.String(), `"operation":"fail"`) || strings.Contains(w.Body.String()+logs.String(), "sensitive-credential") {
		t.Fatal(w.Code, logs.String(), w.Body.String())
	}
}
