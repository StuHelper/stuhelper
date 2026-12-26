package app

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db"
	"github.com/StuHelper/stuhelper/backend/internal/domains/openplatform"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const wp03Redirect = "https://oauth.example.org/callback"

type wp03Tokens struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
}

func wp03Create(dev client, kind, scopes string) openplatform.OAuthApp {
	dev.t.Helper()
	body := fmt.Sprintf(`{"name":"Reader","client_type":%q,"redirect_uris":[%q],"allowed_scopes":%s}`, kind, wp03Redirect, scopes)
	return decode[openplatform.OAuthApp](dev.t, dev.do("POST", "me/developer-apps", body, 200))
}

func wp03Authorize(user client, a openplatform.OAuthApp, scopes string) url.Values {
	user.t.Helper()
	verifier, challenge := pkcePair(rand.Text() + rand.Text())
	decision := decode[openplatform.AuthorizeDecisionResult](user.t, user.do("POST", "oauth/authorize", fmt.Sprintf(
		`{"client_id":%q,"redirect_uri":%q,"response_type":"code","scope":%q,"state":"test-wp03","code_challenge":%q,"code_challenge_method":"S256","decision":"approve"}`,
		a.ClientID, wp03Redirect, scopes, challenge), 200))
	u, err := url.Parse(decision.RedirectTo)
	if err != nil || u.Query().Get("code") == "" {
		user.t.Fatal("no authorization code", err)
	}
	return url.Values{"grant_type": {"authorization_code"}, "code": {u.Query().Get("code")}, "redirect_uri": {wp03Redirect}, "code_verifier": {verifier}}
}

func wp03Exchange(t *testing.T, api *API, a openplatform.OAuthApp, form url.Values, want int) wp03Tokens {
	t.Helper()
	id := a.ClientID
	if a.ClientType == "public" {
		form.Set("client_id", id)
		id = ""
	}
	w := oauthFormRequest(t, api, "oauth/token", form, id, a.ClientSecret)
	if w.Code != want {
		t.Fatalf("token %s: HTTP %d, want %d", form.Get("grant_type"), w.Code, want)
	}
	if want != 200 {
		return wp03Tokens{}
	}
	tokens := decode[wp03Tokens](t, w)
	if tokens.Access == "" {
		t.Fatal("missing access token")
	}
	return tokens
}

func wp03Read(t *testing.T, api *API, token, path string, want int) *httptest.ResponseRecorder {
	t.Helper()
	w := bearerRequest(t, api, "open/"+path, token)
	if w.Code != want || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%s: HTTP %d, want %d, cache %q, body %s", path, w.Code, want, w.Header().Get("Cache-Control"), w.Body.String())
	}
	return w
}

// A real provider route exercises the exact callback installed by the core.
type wp03Provider struct{}

func (wp03Provider) Capability() string          { return "test_subject" }
func (wp03Provider) Register(*API)               {}
func (wp03Provider) OpenScopes() []OpenScopeSpec { return []OpenScopeSpec{{Scope: "example:read"}} }
func (wp03Provider) RegisterOpenRoutes(a *API, require func(context.Context, Tx, string, string) (OpenBearerContext, error)) {
	Register(a, op("GET", "/api/v1/open/example", "openExample"), RoutePolicy{
		Auth: Public, Cache: CacheNoStore, Guard: Protected, Consent: Exempt, AllowNoOrigin: true,
	}, func(ctx context.Context, in *struct {
		Authorization string `header:"Authorization"`
	}) (*output[map[string]string], error) {
		var result map[string]string
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			b, err := require(ctx, tx, in.Authorization, "example:read")
			if err != nil {
				return err
			}
			if b.SubjectUserID == "" || b.SubjectUserID == b.PairwiseSubject {
				return Forbidden()
			}
			result = map[string]string{"client_id": b.ClientID, "sub": b.PairwiseSubject}
			return nil
		})
		return &output[map[string]string]{Body: result}, ResourceError(err)
	})
}

func TestWave1WP03Pairwise(t *testing.T) {
	t.Parallel()
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true}, wp03Provider{})
	root := client{t: t, api: api}
	root.login("admin")
	root.do("POST", "auth/consents", defaultConsentsBody, 200)
	root.do("PUT", "admin/policies/open_platform.app_approval_required", `{"school":"","value":false,"expected_revision":0}`, 200)
	user, uid := addLocalUser(t, owner, api, "wp03_reader", "Reader Display")
	if ok, err := api.Queries().IsPostgres18(t.Context()); err != nil || !ok {
		t.Fatal("PostgreSQL 18 required", err)
	}
	secretFree := func(raw string) {
		t.Helper()
		for _, value := range []string{uid, "wp03_reader", `"username"`, `"user_id"`, `"avatar_url"`} {
			if strings.Contains(raw, value) {
				t.Fatal("global identity in protocol data", value)
			}
		}
	}
	const scopes = `["profile:read","offline_access","example:read"]`
	apps := []openplatform.OAuthApp{wp03Create(root, "confidential", scopes), wp03Create(root, "confidential", scopes)}
	seen := map[string]bool{}
	for i, a := range apps {
		root.do("POST", "me/developer-apps/"+a.ID+"/webhooks", `{"url":"https://hooks.example.org/notify","events":["oauth.grant.revoked"]}`, 200)
		form := wp03Authorize(user, a, "profile:read offline_access example:read")
		var sub string
		if err := owner.QueryRow(t.Context(), `SELECT pairwise_subject FROM platform.oauth_user_grants WHERE app_id=$1 AND user_id=$2`, a.ID, uid).Scan(&sub); err != nil || sub == "" || seen[sub] || sub == uid {
			t.Fatal("pairwise subject", sub, err)
		}
		seen[sub] = true
		checkSessions := func(query string) {
			t.Helper()
			var raw []string
			if err := owner.QueryRow(t.Context(), query, a.ID, uid).Scan(&raw); err != nil || len(raw) != 2 {
				t.Fatal("missing stored sessions", err)
			}
			for _, data := range raw {
				secretFree(data)
				var stored struct {
					Subject string `json:"subject"`
				}
				if err := json.Unmarshal([]byte(data), &stored); err != nil || stored.Subject != sub {
					t.Fatal("session subject mismatch", err)
				}
			}
		}
		checkSessions(`SELECT ARRAY(SELECT session_data::text FROM platform.oauth_codes WHERE app_id=$1 AND subject_user_id=$2
            UNION ALL SELECT session_data::text FROM platform.oauth_pkce WHERE app_id=$1 AND subject_user_id=$2)`)
		pair := wp03Exchange(t, api, a, form, 200)
		checkSessions(`SELECT ARRAY(SELECT session_data::text FROM platform.oauth_tokens WHERE app_id=$1 AND subject_user_id=$2)`)
		if pair.Refresh == "" {
			t.Fatal("missing refresh token")
		}
		for _, token := range []string{pair.Access, pair.Refresh} {
			w := oauthFormRequest(t, api, "oauth/introspect", url.Values{"token": {token}}, a.ClientID, a.ClientSecret)
			secretFree(w.Body.String())
			intro := decode[map[string]any](t, w)
			if w.Code != 200 || intro["active"] != true || intro["sub"] != sub {
				t.Fatal("introspection", intro)
			}
			other := apps[1-i]
			foreign := oauthFormRequest(t, api, "oauth/introspect", url.Values{"token": {token}}, other.ClientID, other.ClientSecret)
			if data := decode[map[string]any](t, foreign); foreign.Code != 200 || data["active"] != false || data["sub"] != nil {
				t.Fatal("cross-client introspection", data)
			}
		}
		wp03Read(t, api, pair.Refresh, "me", 401)
		rotated := wp03Exchange(t, api, a, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {pair.Refresh}}, 200)
		for _, path := range []string{"me", "example"} {
			w := wp03Read(t, api, rotated.Access, path, 200)
			secretFree(w.Body.String())
			data := decode[map[string]any](t, w)
			if data["sub"] != sub || data["id"] != nil || path == "me" && data["display_name"] != "Reader Display" || path == "example" && data["client_id"] != a.ClientID {
				t.Fatal(path, data)
			}
		}
		if i == 1 {
			if _, err := owner.Exec(t.Context(), `UPDATE identity.users SET display_name=username WHERE id=$1`, uid); err != nil {
				t.Fatal(err)
			}
			redacted := wp03Read(t, api, rotated.Access, "me", 200)
			secretFree(redacted.Body.String())
			if got := decode[map[string]any](t, redacted); len(got) != 1 || got["sub"] != sub {
				t.Fatal(got)
			}
		}
		user.do("DELETE", "me/oauth-grants/"+a.ID, "", 204)
		var raw string
		if err := owner.QueryRow(t.Context(), `SELECT payload::text FROM platform.oauth_webhook_deliveries WHERE app_id=$1 AND event_type='oauth.grant.revoked'`, a.ID).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		secretFree(raw)
		var event struct {
			Data struct {
				Sub    string   `json:"sub"`
				Scopes []string `json:"scopes"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(raw), &event); err != nil || event.Data.Sub != sub || !slices.Equal(event.Data.Scopes, []string{"profile:read", "offline_access", "example:read"}) {
			t.Fatal(event, err)
		}
		req := httptest.NewRequest(http.MethodGet, "/api/v1/open/notices", nil)
		req.SetBasicAuth(a.ClientID, a.ClientSecret)
		out := httptest.NewRecorder()
		api.ServeHTTP(out, req)
		secretFree(out.Body.String())
		notes := decode[openplatform.DeletionNoticePage](t, out).Items
		if out.Code != 200 || len(notes) != 1 || notes[0].UserRef != sub || !slices.Equal(notes[0].Scopes, event.Data.Scopes) {
			t.Fatal(notes)
		}
	}
}

// Model a restricted school with a live membership row in the migrated DB.
type wp03Eligibility struct {
	pool        *pgxpool.Pool
	denyReviews bool
}

func (g *wp03Eligibility) CheckEligibility(ctx context.Context, in EligibilityInput) (EligibilityDecision, error) {
	if in.School != "east" {
		return EligibilityDecision{Allowed: true}, nil
	}
	if in.Principal.ID == "" || in.Principal.Username != "member" || in.Operation == "" || (in.Action == "read_full" && g.denyReviews) {
		return EligibilityDecision{MissingConditions: []string{in.Action}}, nil
	}
	var member bool
	err := g.pool.QueryRow(ctx, `SELECT EXISTS(SELECT FROM core.group_members m JOIN core.groups g ON m.group_id=g.id
        WHERE m.user_id=$1 AND m.status='active' AND g.short_code='8511111111')`, in.Principal.ID).Scan(&member)
	return EligibilityDecision{Allowed: member, MissingConditions: []string{in.Action}}, err
}

func TestWave1WP03Eligibility(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	f.post()
	api := f.root.api
	f.root.do("PUT", "admin/policies/open_platform.app_approval_required", `{"school":"","value":false,"expected_revision":0}`, 200)
	a := wp03Create(f.root, "confidential", `["catalog:read","public_reviews:read","groups:read"]`)
	const scopes = "catalog:read public_reviews:read groups:read"
	pair := wp03Exchange(t, api, a, wp03Authorize(f.member, a, scopes), 200)
	machine := wp03Exchange(t, api, a, url.Values{"grant_type": {"client_credentials"}, "scope": {scopes}}, 200)
	gate := &wp03Eligibility{pool: api.Pool()}
	api.RegisterEligibilityHook(gate)
	paths := []string{"courses", "teachers", "groups", "reviews"}
	for _, kind := range paths {
		path := "schools/east/" + kind
		w := wp03Read(t, api, pair.Access, path, 200)
		if items := decode[struct {
			Items []json.RawMessage `json:"items"`
		}](t, w); len(items.Items) == 0 {
			t.Fatal("empty fixture", kind)
		}
		wp03Read(t, api, machine.Access, path, 403)
		wp03Read(t, api, machine.Access, "schools/west/"+kind, 200)
	}
	gate.denyReviews = true
	if w := wp03Read(t, api, pair.Access, "schools/east/reviews", 403); w.Header().Get("X-Eligibility-Missing") != "read_full" {
		t.Fatal(w.Header())
	}
	wp03Read(t, api, pair.Access, "schools/east/courses", 200)
	gate.denyReviews = false
	f.exec(`UPDATE core.group_members SET status='removed' WHERE user_id=(SELECT id FROM identity.users WHERE username='member')
        AND group_id=(SELECT id FROM core.groups WHERE short_code='8511111111')`)
	for _, kind := range paths {
		w := wp03Read(t, api, pair.Access, "schools/east/"+kind, 403)
		if decode[Problem](t, w).Code != "eligibility_required" || w.Header().Get("X-Eligibility-Missing") != "content.enter" {
			t.Fatal(w.Body.String(), w.Header())
		}
	}
	f.count(1, `SELECT count(*) FROM platform.oauth_tokens WHERE app_id=$1 AND subject_user_id IS NOT NULL AND expires_at>now() AND revoked_at IS NULL`, a.ID)
}

func TestWave1WP03RPM(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	api := f.root.api
	f.root.do("PUT", "admin/policies/open_platform.app_approval_required", `{"school":"","value":false,"expected_revision":0}`, 200)
	a := wp03Create(f.member, "confidential", `["catalog:read"]`)
	b := wp03Create(f.member, "confidential", `["catalog:read"]`)
	form := url.Values{"grant_type": {"client_credentials"}, "scope": {"catalog:read"}}
	first, second := wp03Exchange(t, api, a, form, 200), wp03Exchange(t, api, a, form, 200)
	other := wp03Exchange(t, api, b, form, 200)
	f.exec(`UPDATE platform.oauth_apps SET rpm_limit=1 WHERE id=$1`, a.ID)
	wp03Read(t, api, first.Access, "schools/east/courses", 200)
	w := bearerRequest(t, api, "open/schools/east/teachers", second.Access)
	if w.Code == 200 {
		// Requests can straddle a UTC minute boundary.
		f.count(1, `SELECT count(*) FROM platform.oauth_daily_quotas WHERE app_id=$1 AND used=2 AND rpm_used=1`, a.ID)
		w = wp03Read(t, api, second.Access, "schools/east/teachers", 429)
	}
	wait, err := strconv.Atoi(w.Header().Get("Retry-After"))
	if w.Code != 429 || err != nil || wait < 1 || wait > 60 || !strings.HasPrefix(w.Header().Get("Content-Type"), "application/problem+json") || decode[Problem](t, w).Code != "rate_limited" {
		t.Fatal(w.Code, w.Header(), w.Body.String())
	}
	wp03Read(t, api, other.Access, "schools/east/teachers", 200)
	f.exec(`UPDATE platform.oauth_daily_quotas SET rpm_minute=rpm_minute-interval '1 minute' WHERE app_id=$1`, a.ID)
	wp03Read(t, api, second.Access, "schools/east/teachers", 200)
	f.count(1, `SELECT count(*) FROM platform.oauth_daily_quotas WHERE app_id=$1 AND used=1 AND rpm_used=1`, b.ID)
	api.RegisterEligibilityHook(&wp03Eligibility{pool: api.Pool()})
	f.exec("UPDATE platform.oauth_apps SET rpm_limit=1,daily_quota=100 WHERE id=$1", b.ID)
	for _, tc := range []struct {
		path   string
		status int
	}{
		{"schools/east/courses", 403},
		{"schools/missing/courses", 404},
		{"schools/west/courses?cursor=invalid", 422},
	} {
		t.Run(tc.path, func(t *testing.T) {
			f := f
			f.root.t = t
			// Start a fresh window for each business failure.
			f.exec("UPDATE platform.oauth_daily_quotas SET used=98,rpm_minute=now()-interval '1 minute' WHERE app_id=$1", b.ID)
			wp03Read(t, api, other.Access, tc.path, tc.status)
			f.count(1, "SELECT count(*) FROM platform.oauth_daily_quotas WHERE app_id=$1 AND used=99 AND rpm_used=1", b.ID)
			w := bearerRequest(t, api, "open/"+tc.path, other.Access)
			if w.Code == tc.status { // Crossed the minute boundary.
				f.count(1, "SELECT count(*) FROM platform.oauth_daily_quotas WHERE app_id=$1 AND used=100 AND rpm_used=1", b.ID)
			} else {
				wait, err := strconv.Atoi(w.Header().Get("Retry-After"))
				if w.Code != 429 || err != nil || wait < 1 || wait > 60 || decode[Problem](t, w).Code != "rate_limited" {
					t.Fatal(w.Code, w.Header(), w.Body.String())
				}
				f.exec("UPDATE platform.oauth_daily_quotas SET rpm_minute=now()-interval '1 minute' WHERE app_id=$1", b.ID)
				wp03Read(t, api, other.Access, tc.path, tc.status)
			}
			f.exec("UPDATE platform.oauth_daily_quotas SET rpm_minute=now()-interval '1 minute' WHERE app_id=$1", b.ID)
			w = wp03Read(t, api, other.Access, tc.path, 429)
			wait, err := strconv.Atoi(w.Header().Get("Retry-After"))
			if err != nil || wait < 1 || wait > 86400 || decode[Problem](t, w).Code != "rate_limited" {
				t.Fatal(w.Header(), w.Body.String())
			}
			f.count(1, "SELECT count(*) FROM platform.oauth_daily_quotas WHERE app_id=$1 AND used=100 AND rpm_used=1", b.ID)
		})
	}
}

func TestWave1WP03PartialRevocationAndPublicReceipts(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	dev, user := f.root, f.member
	api := dev.api
	dev.do("PUT", "admin/policies/open_platform.app_approval_required", `{"school":"","value":false,"expected_revision":0}`, 200)
	a := wp03Create(dev, "public", `["profile:read","catalog:read","groups:read","offline_access"]`)
	if a.ClientSecret != "" {
		t.Fatal("public app has a secret")
	}
	dev.do("POST", "me/developer-apps/"+a.ID+"/webhooks", `{"url":"https://hooks.example.org/notify","events":["oauth.grant.revoked"]}`, 200)
	affected := wp03Exchange(t, api, a, wp03Authorize(user, a, "profile:read groups:read catalog:read offline_access"), 200)
	unaffected := wp03Exchange(t, api, a, wp03Authorize(user, a, "catalog:read"), 200)
	pending := wp03Authorize(user, a, "groups:read")
	pendingOK := wp03Authorize(user, a, "catalog:read")
	var sub string
	if err := f.owner.QueryRow(t.Context(), `SELECT pairwise_subject FROM platform.oauth_user_grants WHERE app_id=$1`, a.ID).Scan(&sub); err != nil {
		t.Fatal(err)
	}
	grants := func() []openplatform.AuthorizedGrant {
		return decode[[]openplatform.AuthorizedGrant](t, user.do("GET", "me/oauth-grants", "", 200))
	}
	grant := grants()[0]
	path := "me/oauth-grants/" + a.ID + "?grant_id=" + grant.GrantID
	for _, query := range []string{"&scopes=", "&scope=groups:read", "&scopes=unknown", "&scopes=groups:read,groups:read", "&scopes=catalog:read&scopes=groups:read"} {
		user.do("DELETE", path+query, "", 422)
	}
	wp03Read(t, api, affected.Access, "schools/east/groups", 200)
	user.do("DELETE", path+"&scopes=groups:read,offline_access", "", 204)
	after := grants()
	if len(after) != 1 || after[0].GrantID != grant.GrantID || len(after[0].Scopes) != 2 || !slices.Contains(after[0].Scopes, "profile:read") || !slices.Contains(after[0].Scopes, "catalog:read") {
		t.Fatal(after)
	}
	wp03Read(t, api, affected.Access, "me", 401)
	wp03Exchange(t, api, a, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {affected.Refresh}}, 400)
	wp03Exchange(t, api, a, pending, 400)
	wp03Exchange(t, api, a, pendingOK, 200)
	wp03Read(t, api, unaffected.Access, "schools/east/courses", 200)
	f.count(1, `SELECT count(*) FROM platform.oauth_webhook_deliveries WHERE app_id=$1 AND payload #>> '{data,sub}'=$2
        AND payload #> '{data,scopes}' = '["groups:read","offline_access"]'::jsonb`, a.ID, sub)

	notices := "me/developer-apps/" + a.ID + "/notices"
	user.do("GET", notices, "", 403)
	listed := decode[openplatform.DeletionNoticePage](t, dev.do("GET", notices+"?status=pending", "", 200)).Items
	if len(listed) != 1 || listed[0].UserRef != sub || listed[0].Acknowledgement != "pending" || !slices.Equal(listed[0].Scopes, []string{"groups:read", "offline_access"}) {
		t.Fatal(listed)
	}
	ack := notices + "/" + listed[0].ID + "/acknowledge"
	user.do("POST", ack, `{"acknowledgement":"deleted"}`, 403)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/open/notices", nil)
	req.SetBasicAuth(a.ClientID, "")
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	if rec.Code != 401 {
		t.Fatal("public client basic auth", rec.Code)
	}
	for _, step := range []struct {
		state string
		want  int
	}{
		{"retention_exception", 409}, {"received", 200}, {"received", 409}, {"retention_exception", 200},
		{"received", 409}, {"deleted", 200}, {"retention_exception", 409}, {"received", 409}, {"deleted", 409},
	} {
		w := dev.do("POST", ack, fmt.Sprintf(`{"acknowledgement":%q,"ack_note":"event"}`, step.state), step.want)
		if step.want == 200 {
			result := decode[openplatform.DeletionNotice](t, w)
			if result.Acknowledgement != step.state || result.AcknowledgedAt == nil || result.UserRef != sub || !slices.Equal(result.Scopes, listed[0].Scopes) {
				t.Fatal(result)
			}
		}
	}
	f.count(1, `SELECT count(*) FROM platform.oauth_deletion_notices WHERE id=$1 AND acknowledgement='deleted'`, listed[0].ID)
	user.do("DELETE", path, "", 204)
	if left := grants(); len(left) != 0 {
		t.Fatal(left)
	}
	wp03Read(t, api, unaffected.Access, "schools/east/courses", 401)
	rest := decode[openplatform.DeletionNoticePage](t, dev.do("GET", notices+"?status=pending", "", 200)).Items
	if len(rest) != 1 || rest[0].UserRef != sub || !slices.Equal(rest[0].Scopes, after[0].Scopes) {
		t.Fatal(rest)
	}
	dev.do("POST", notices+"/"+rest[0].ID+"/acknowledge", `{"acknowledgement":"deleted"}`, 200)
}

func TestWave1WP03AppScopeReduction(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	dev, user := f.member, f.root
	user.do("PUT", "admin/policies/open_platform.app_approval_required", `{"school":"","value":false,"expected_revision":0}`, 200)
	a := wp03Create(dev, "public", `["profile:read","catalog:read","groups:read"]`)
	first := wp03Exchange(t, dev.api, a, wp03Authorize(user, a, "groups:read catalog:read profile:read"), 200)
	other := wp03Exchange(t, dev.api, a, wp03Authorize(dev, a, "groups:read"), 200)
	third, uid := addLocalUser(t, f.owner, dev.api, "wp03_scopes", "Test")
	kept := wp03Exchange(t, dev.api, a, wp03Authorize(third, a, "catalog:read"), 200)
	var sub string
	if err := f.owner.QueryRow(t.Context(), `SELECT g.pairwise_subject FROM platform.oauth_user_grants g JOIN identity.users u ON u.id=g.user_id WHERE g.app_id=$1 AND u.username='admin'`, a.ID).Scan(&sub); err != nil {
		t.Fatal(err)
	}
	oldCode := wp03Authorize(dev, a, "groups:read")
	keptCode := wp03Authorize(third, a, "catalog:read")
	path := "me/developer-apps/" + a.ID
	dev.do("PATCH", path, `{"expected_revision":1,"allowed_scopes":["profile:read","catalog:read"]}`, 200)
	wp03Exchange(t, dev.api, a, oldCode, 400)
	wp03Exchange(t, dev.api, a, keptCode, 200)
	wp03Read(t, dev.api, first.Access, "me", 401)
	wp03Read(t, dev.api, other.Access, "schools/east/groups", 401)
	wp03Read(t, dev.api, kept.Access, "schools/east/courses", 200)
	f.count(2, `SELECT count(*) FROM platform.oauth_deletion_notices WHERE app_id=$1 AND scopes=ARRAY['groups:read']`, a.ID)
	f.count(2, `SELECT count(DISTINCT user_ref) FROM platform.oauth_deletion_notices WHERE app_id=$1`, a.ID)
	f.count(0, `SELECT count(*) FROM platform.oauth_deletion_notices n JOIN platform.oauth_user_grants g ON g.app_id=n.app_id AND g.pairwise_subject=n.user_ref WHERE g.user_id=$1`, uid)
	adminPath := "admin/open-platform/apps/" + a.ID + "/scopes"
	const body = `{"expected_revision":2,"allowed_scopes":["catalog:read"],"reason":"Scope reduction"}`
	dev.do("PATCH", adminPath, body, 403)
	user.do("PATCH", adminPath, `{"expected_revision":2,"allowed_scopes":["groups:read"]}`, 422)
	user.headers = map[string]string{"Idempotency-Key": "scope-reduction"}
	user.do("PATCH", adminPath, body, 200)
	user.do("PATCH", adminPath, body, 200)
	f.count(1, `SELECT count(*) FROM platform.oauth_deletion_notices WHERE app_id=$1 AND user_ref=$2 AND scopes=ARRAY['profile:read']`, a.ID, sub)
	f.count(3, `SELECT count(*) FROM platform.oauth_deletion_notices WHERE app_id=$1`, a.ID)
	f.count(2, `SELECT count(*) FROM platform.oauth_user_grants WHERE app_id=$1 AND scopes=ARRAY['catalog:read']`, a.ID)
	wp03Read(t, dev.api, kept.Access, "schools/east/courses", 200)
	dev.do("DELETE", path, "", 204)
	f.count(2, `SELECT count(*) FROM platform.oauth_deletion_notices WHERE app_id=$1 AND reason='app_revoked' AND scopes=ARRAY['catalog:read']`, a.ID)
	pending := decode[openplatform.DeletionNoticePage](t, dev.do("GET", path+"/notices?status=pending&limit=1", "", 200))
	if len(pending.Items) != 1 || pending.NextCursor == "" {
		t.Fatal(pending)
	}
	ack := path + "/notices/" + pending.Items[0].ID + "/acknowledge"
	dev.do("POST", ack, `{"acknowledgement":"received"}`, 200)
	dev.do("POST", ack, `{"acknowledgement":"deleted"}`, 200)
}

func TestWave1WP03MigrationAndClosure(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	ctx := t.Context()
	dev, api := f.root, f.root.api
	const username = "wp03_migrate"
	user, uid := addLocalUser(t, f.owner, api, username, "Reader")
	dev.do("PUT", "admin/policies/open_platform.app_approval_required", `{"school":"","value":false,"expected_revision":0}`, 200)
	a := wp03Create(dev, "public", `["profile:read","offline_access"]`)
	b := wp03Create(dev, "public", `["profile:read"]`)
	historical := wp03Create(dev, "public", `["profile:read"]`)
	pair := wp03Exchange(t, api, a, wp03Authorize(user, a, "profile:read offline_access"), 200)
	form := wp03Authorize(user, b, "profile:read")
	wh := decode[openplatform.OAuthWebhook](t, dev.do("POST", "me/developer-apps/"+historical.ID+"/webhooks", `{"url":"https://hooks.example.org/events","events":["oauth.grant.revoked"]}`, 200))

	// Recreate the previous schema and legacy sessions only in this isolated
	// test clone. Execute the embedded migration, including data backfills.
	migration, err := db.Migrations.ReadFile("migrations/00004_wave1_openplatform.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, down, ok := strings.Cut(string(migration), "-- +goose Down")
	if !ok {
		t.Fatal("missing rollback")
	}
	err = pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, down); err != nil {
			return err
		}
		for _, table := range []string{"oauth_codes", "oauth_pkce", "oauth_tokens"} {
			if _, err := tx.Exec(ctx, `UPDATE platform.`+table+`
 SET session_data=session_data||jsonb_build_object('subject',subject_user_id,'username',$1::text)
 WHERE subject_user_id=$2`, username, uid); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO platform.oauth_deletion_notices(app_id,user_ref,reason) VALUES ($1,$2,'grant_revoked')`, historical.ID, uid); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO platform.oauth_webhook_deliveries(app_id,webhook_id,event_type,status,payload)
            VALUES($1,$2,'oauth.grant.revoked','retrying',jsonb_build_object('data',jsonb_build_object('user_id',$3::text)))`, historical.ID, wh.ID, uid); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, up)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	f.count(2, `SELECT count(DISTINCT pairwise_subject) FROM platform.oauth_user_grants WHERE user_id=$1 AND pairwise_subject<>user_id::text`, uid)
	f.count(1, `SELECT count(*) FROM platform.oauth_deletion_notices n JOIN platform.oauth_webhook_deliveries d ON d.app_id=n.app_id
        WHERE n.app_id=$1 AND n.user_ref=d.payload #>> '{data,sub}' AND n.user_ref<>$2 AND NOT (d.payload->'data' ? 'user_id') AND cardinality(n.scopes)=0`, historical.ID, uid)
	f.count(5, `SELECT count(*) FROM (
        SELECT app_id,session_data FROM platform.oauth_tokens UNION ALL SELECT app_id,session_data FROM platform.oauth_codes
        UNION ALL SELECT app_id,session_data FROM platform.oauth_pkce) s
        JOIN platform.oauth_user_grants g ON g.app_id=s.app_id AND g.pairwise_subject=s.session_data->>'subject'
        WHERE NOT(s.session_data ? 'username') AND g.user_id=$1`, uid)
	migrated := decode[openplatform.OpenProfile](t, wp03Read(t, api, pair.Access, "me", 200))
	fresh := wp03Exchange(t, api, a, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {pair.Refresh}}, 200)
	if got := decode[openplatform.OpenProfile](t, wp03Read(t, api, fresh.Access, "me", 200)); got.Sub != migrated.Sub || got.Sub == uid {
		t.Fatal(got)
	}
	other := wp03Exchange(t, api, b, form, 200)
	second := decode[openplatform.OpenProfile](t, wp03Read(t, api, other.Access, "me", 200))
	if second.Sub == migrated.Sub || second.Sub == uid {
		t.Fatal(second)
	}
	user.do("POST", "profile/closure", "", 200)
	f.exec(`UPDATE identity.users SET closure_effective_at=now()-interval '1 minute' WHERE id=$1`, uid)
	if n, err := api.FinalizeExpiredClosures(ctx); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	f.count(1, `SELECT count(*) FROM platform.oauth_deletion_notices WHERE app_id=$1 AND user_ref=$2 AND scopes=ARRAY['profile:read','offline_access'] AND reason='account_closed'`, a.ID, migrated.Sub)
	f.count(1, `SELECT count(*) FROM platform.oauth_deletion_notices WHERE app_id=$1 AND user_ref=$2 AND scopes=ARRAY['profile:read'] AND reason='account_closed'`, b.ID, second.Sub)
	wp03Read(t, api, fresh.Access, "me", 401)
	wp03Read(t, api, other.Access, "me", 401)
}
