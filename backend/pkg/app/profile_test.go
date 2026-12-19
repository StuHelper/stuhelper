package app

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
	"github.com/jackc/pgx/v5/pgxpool"
)

type client struct {
	t       *testing.T
	api     *API
	cookies []*http.Cookie
	school  string
	headers map[string]string
}

func testAPI(t *testing.T, c Config) (*API, *pgxpool.Pool) {
	t.Helper()
	ctx := t.Context()
	d := testpg.New(t)
	c.DatabaseURL, c.RuntimeRole, c.Origins, c.CursorKey = d.Owner, d.Role, localOrigin, rand.Text()+rand.Text()
	if err := Migrate(ctx, c); err != nil {
		t.Fatal(err)
	}
	owner, err := Open(ctx, d.Owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(owner.Close)
	if _, err = owner.Exec(ctx, PrintGrants(c)); err != nil {
		t.Fatal(err)
	}
	runtime, err := Open(ctx, d.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(runtime.Close)
	c.DatabaseURL, c.DevSeed = d.Runtime, false
	api, err := New().Build(c, runtime)
	if err != nil {
		t.Fatal(err)
	}
	return api, owner
}

func (c client) do(method, path, body string, status int) *httptest.ResponseRecorder {
	c.t.Helper()
	r := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
	r.Header.Set("Origin", localOrigin)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Idempotency-Key", rand.Text())
	r.Header.Set("X-School-ID", c.school)
	for name, value := range c.headers {
		r.Header.Set(name, value)
	}
	for _, cookie := range c.cookies {
		r.AddCookie(cookie)
		if cookie.Name == "stuhelper_csrf" {
			r.Header.Set("X-CSRF-Token", cookie.Value)
		}
	}
	w := httptest.NewRecorder()
	c.api.ServeHTTP(w, r)
	if w.Code != status {
		c.t.Fatalf("%s %s: expected %d, got %d %s", method, path, status, w.Code, w.Body.String())
	}
	return w
}

func decode[T any](t *testing.T, w *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func (c *client) login(username string) Principal {
	c.t.Helper()
	w := c.do("POST", "auth/login", fmt.Sprintf(`{"username":"%[1]s","password":"demo-%[1]s"}`, username), 204)
	c.cookies = w.Result().Cookies()
	return decode[Principal](c.t, c.do("GET", "auth/session", "", 200))
}

func TestLocalAuth(t *testing.T) {
	t.Setenv("STUHELPER_LOCAL_AUTH", "")
	if Env().LocalAuth {
		t.Fatal("enabled by default")
	}
	t.Setenv("STUHELPER_LOCAL_AUTH", "1")
	if !Env().LocalAuth {
		t.Fatal("explicit opt-in ignored")
	}
	api, _ := testAPI(t, Config{DevSeed: true})
	c := client{t: t, api: api}
	if strings.Contains(c.do("GET", "system/capabilities", "", 200).Body.String(), "auth.") {
		t.Fatal("disabled capability advertised")
	}
	c.do("POST", "auth/login", `{"username":"member","password":"demo-member"}`, 404)
	c.do("GET", "auth/oidc/login", "", 404)
	c.do("GET", "auth/oidc/callback", "", 404)
}

func TestConsentAndProfile(t *testing.T) {
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	member := client{t: t, api: api}
	p := member.login("member")
	if p.IsSuperAdmin || !p.ConsentRequired || len(p.Permissions) != 0 || p.Username != "member" {
		t.Fatal(p)
	}
	w := member.do("GET", "profile/me", "", 403)
	if decode[Problem](t, w).Code != "consent_required" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(w.Body)
	}
	member.do("POST", "auth/consents", `{"version":"old"}`, 409)
	terms := decode[Terms](t, member.do("GET", "auth/consents", "", 200))
	if terms.Version != "2026-01" || terms.Accepted {
		t.Fatal(terms)
	}
	for range 2 {
		member.do("POST", "auth/consents", `{"document_key":"terms","version":"2026-01"}`, 200)
	}
	if decode[Principal](t, member.do("GET", "auth/session", "", 200)).ConsentRequired {
		t.Fatal("consent not recorded")
	}
	if member.do("GET", "profile/me", "", 200).Header().Get("ETag") == "" {
		t.Fatal("no private validator")
	}
	member.do("PATCH", "profile/me", `{"username":"bad name"}`, 422)
	member.do("PATCH", "profile/me", `{"username":"admin"}`, 409)
	profile := decode[Profile](t, member.do("PATCH", "profile/me", `{"username":"reader","display_name":"Reader","avatar_url":"https://example.org/avatar","bio":"About","preferred_school":"east","preferred_locale":"fr-FR"}`, 200))
	if profile.Username != "reader" || profile.PreferredLocale != "fr-FR" || profile.UsernameChangedAt == nil || !profile.Privacy.ShowAvatar || !profile.Privacy.ShowBio || !profile.Privacy.ShowSchool {
		t.Fatal(profile)
	}
	// Rename cooldown returns 429 rate_limited (distinct from duplicate username 409) and never pollutes audit_logs.
	cooldownResp := member.do("PATCH", "profile/me", `{"username":"again"}`, 429)
	if decode[Problem](t, cooldownResp).Code != "rate_limited" {
		t.Fatal(cooldownResp.Body.String())
	}
	var auditRenames int
	if err := owner.QueryRow(t.Context(), "SELECT count(*) FROM platform.audit_logs WHERE action='profile.rename'").Scan(&auditRenames); err != nil || auditRenames != 0 {
		t.Fatal("student rename polluted audit_logs", auditRenames, err)
	}
	anon := client{t: t, api: api}
	anon.do("GET", "users/member", "", 404)
	// Public profile shows avatar, bio, and school by default (opt-out privacy model) with zero UUID/PII.
	public := anon.do("GET", "users/reader", "", 200)
	fields := decode[map[string]string](t, public)
	if len(fields) != 5 || fields["username"] != "reader" || fields["display_name"] != "Reader" ||
		fields["avatar_url"] != "https://example.org/avatar" || fields["bio"] != "About" ||
		fields["preferred_school"] != "east" || strings.Contains(public.Body.String(), p.ID) {
		t.Fatal(fields)
	}
	// Partial privacy PATCH updates only provided flags without resetting untouched keys.
	member.do("PATCH", "profile/me", `{"privacy_settings":{"show_avatar":false}}`, 200)
	hiddenAvatar := anon.do("GET", "users/reader", "", 200)
	hiddenFields := decode[map[string]string](t, hiddenAvatar)
	if hiddenAvatar.Header().Get("ETag") == public.Header().Get("ETag") || hiddenFields["avatar_url"] != "" || hiddenFields["bio"] != "About" || hiddenFields["preferred_school"] != "east" {
		t.Fatal(hiddenAvatar.Body.String())
	}
	admin := client{t: t, api: api}
	admin.login("admin")
	admin.do("PUT", "admin/policies/account.closure_cooling_days", `{"value":3,"expected_revision":0}`, 200)
	member.do("POST", "profile/closure", "", 200)
	member.do("POST", "profile/closure", "", 409)
	p = decode[Principal](t, member.do("GET", "auth/session", "", 200))
	if p.ClosureEffectiveAt == nil || time.Until(*p.ClosureEffectiveAt).Round(time.Hour) != 72*time.Hour {
		t.Fatal(p)
	}
	member.do("DELETE", "profile/closure", "", 204)
	if decode[Principal](t, member.do("GET", "auth/session", "", 200)).ClosureEffectiveAt != nil {
		t.Fatal("closure still scheduled")
	}
	admin.do("PUT", "admin/policies/legal.current_terms_version", `{"value":"bad version","expected_revision":0}`, 422)
	admin.do("PUT", "admin/policies/legal.current_terms_version", `{"value":"v2","expected_revision":0}`, 200)
	member.do("GET", "profile/me", "", 403)
	member.do("POST", "auth/consents", `{"version":"v2"}`, 200)
	member.do("POST", "profile/closure", "", 200)
	if _, err := owner.Exec(t.Context(), "UPDATE identity.users SET closure_effective_at=now() WHERE id=$1", p.ID); err != nil {
		t.Fatal(err)
	}
	member.do("GET", "auth/session", "", 401)
	if _, err := owner.Exec(t.Context(), "REVOKE SELECT ON identity.legal_consents FROM "+api.Config().RuntimeRole); err != nil {
		t.Fatal(err)
	}
	admin.do("GET", "profile/me", "", 503)
	admin.do("GET", "auth/session", "", 503)
	anon.do("GET", "users/reader", "", 404)
}
