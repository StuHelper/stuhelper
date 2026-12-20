package app

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"

	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
	"github.com/jackc/pgx/v5"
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
	t.Setenv("STUHELPER_STORAGE_ROOT", t.TempDir())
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
	return c.doReader(method, path, strings.NewReader(body), status)
}
func (c client) doReader(method, path string, body io.Reader, status int) *httptest.ResponseRecorder {
	c.t.Helper()
	r := httptest.NewRequest(method, "/api/v1/"+path, body)
	r.Header.Set("Origin", localOrigin)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Idempotency-Key", rand.Text())
	if c.school != "" {
		r.Header.Set("X-School-ID", c.school)
	}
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

func TestFinalizeAccountClosures(t *testing.T) {
	ctx := t.Context()
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	var activeUID, expiredUID string
	if err := owner.QueryRow(ctx, `INSERT INTO identity.users(username,display_name,avatar_url,bio,preferred_school,password_hash,status,closure_requested_at,closure_effective_at)
		VALUES ('stay_closing','Stay','https://example.org/a.png','Bio','east','hash','closing',now(),now()+interval '2 days') RETURNING id::text`).Scan(&activeUID); err != nil {
		t.Fatal(err)
	}
	if err := pgx.BeginFunc(ctx, owner, func(tx pgx.Tx) error {
		id, err := insertOIDCUser(ctx, tx, sqlc.New(tx), "https://idp.example.org", "sub-expire", oidcProfile{
			PreferredUsername: "bye_stu",
			Name:              "Bye Student",
			Picture:           "https://example.org/bye.png",
		})
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE identity.users SET bio='Secret bio', preferred_school='east', password_hash='hash', status='closing', closure_requested_at=now()-interval '20 days', closure_effective_at=now()-interval '1 minute' WHERE id=$1`, id); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO identity.sessions(user_id,token_hash,csrf_token,expires_at) VALUES ($1,'\x010203','csrf',now()+interval '1 hour')`, id); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT $1::uuid::text`, id).Scan(&expiredUID)
	}); err != nil {
		t.Fatal(err)
	}

	// Author a review linked to expiredUID to prove FK integrity survives tombstoning.
	var reviewID string
	if err := owner.QueryRow(ctx, `INSERT INTO core.reviews(short_code,school_id,kind,target_kind,target_id,term_id,author_id,signed,state,title,body,ratings)
		SELECT '9123456789', c.school_id, 'course', 'course', c.id, tm.id, $1::uuid, false, 'published', 'Kept', 'Body', '{"recommendation":4,"quality":4,"difficulty":3,"workload":3,"grading":4}'::jsonb
		FROM core.courses c JOIN core.terms tm ON tm.school_id=c.school_id LIMIT 1 RETURNING id::text`, expiredUID).Scan(&reviewID); err != nil {
		t.Fatal(err)
	}

	// Run through the restricted runtime pool to verify least-privilege DELETE on identity.user_identities.
	n, err := FinalizeExpiredClosures(ctx, api.Pool())
	if err != nil || n != 1 {
		t.Fatalf("finalized=%d err=%v", n, err)
	}
	var stillClosing string
	if err = owner.QueryRow(ctx, `SELECT status FROM identity.users WHERE id=$1`, activeUID).Scan(&stillClosing); err != nil || stillClosing != "closing" {
		t.Fatal("non-expired user touched", stillClosing, err)
	}
	var username, displayName, avatar, bio, school, status string
	var hasPassword bool
	if err = owner.QueryRow(ctx, `SELECT username,display_name,avatar_url,bio,preferred_school,status,password_hash IS NOT NULL FROM identity.users WHERE id=$1`, expiredUID).
		Scan(&username, &displayName, &avatar, &bio, &school, &status, &hasPassword); err != nil {
		t.Fatal(err)
	}
	if status != "disabled" || username != "deleted_"+strings.ReplaceAll(expiredUID, "-", "") || displayName != "Deleted User" || avatar != "" || bio != "" || school != "" || hasPassword {
		t.Fatalf("bad tombstone: %q %q %q %q %q %q %t", username, displayName, avatar, bio, school, status, hasPassword)
	}
	var count int
	if err = owner.QueryRow(ctx, `SELECT count(*) FROM identity.user_identities WHERE user_id=$1`, expiredUID).Scan(&count); err != nil || count != 0 {
		t.Fatal("identity not unlinked", count, err)
	}
	if err = owner.QueryRow(ctx, `SELECT count(*) FROM identity.sessions WHERE user_id=$1 AND revoked_at IS NULL`, expiredUID).Scan(&count); err != nil || count != 0 {
		t.Fatal("sessions not revoked", count, err)
	}
	var auditAfter string
	if err = owner.QueryRow(ctx, `SELECT after_value::text FROM platform.audit_logs WHERE action='account.closure.finalized' AND actor_id=$1 AND target_id=$1::text`, expiredUID).Scan(&auditAfter); err != nil || strings.Contains(auditAfter, "bye_stu") || strings.Contains(auditAfter, "Secret bio") {
		t.Fatal("bad audit log", auditAfter, err)
	}
	if err = owner.QueryRow(ctx, `SELECT count(*) FROM core.reviews WHERE id=$1 AND author_id=$2`, reviewID, expiredUID).Scan(&count); err != nil || count != 1 {
		t.Fatal("historical review broken", count, err)
	}

	// Re-registering with the original username and exact same OIDC (issuer, sub) must succeed as a new user.
	var newUID string
	if err = pgx.BeginFunc(ctx, api.Pool(), func(tx pgx.Tx) error {
		id, e := insertOIDCUser(ctx, tx, sqlc.New(tx), "https://idp.example.org", "sub-expire", oidcProfile{
			PreferredUsername: "bye_stu",
			Name:              "Returned Student",
		})
		if e != nil {
			return e
		}
		return tx.QueryRow(ctx, `SELECT $1::uuid::text`, id).Scan(&newUID)
	}); err != nil {
		t.Fatal("re-Registration failed", err)
	}
	if newUID == expiredUID {
		t.Fatal("reused tombstoned user ID")
	}
}
