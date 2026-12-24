package app

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/domains/notifications"
	"github.com/StuHelper/stuhelper/backend/internal/domains/openplatform"
)

func pkcePair(verifier string) (string, string) {
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

func oauthFormRequest(t *testing.T, api *API, path string, form url.Values, clientID, clientSecret string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/"+path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	// Deliberately omit Origin header to verify AllowNoOrigin on OAuth2 machine endpoints.
	if clientID != "" {
		req.SetBasicAuth(clientID, clientSecret)
	}
	w := httptest.NewRecorder()
	api.ServeHTTP(w, req)
	return w
}

func bearerRequest(t *testing.T, api *API, path, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/"+path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	api.ServeHTTP(w, req)
	return w
}

func TestOpenPlatformAppLifecyclePoliciesAndGovernance(t *testing.T) {
	t.Parallel()
	f := notificationClients(t)
	root, dev := f.root, f.member
	opsUser, _ := addLocalUser(t, f.owner, root.api, "op_governor", "Open Platform Governor")

	// PeriodicJobRegistrar exports hourly expire_open_platform_records.
	var registrar PeriodicJobRegistrar = &openplatform.Extension{}
	pjobs, _ := registrar.PeriodicJobs()
	if len(pjobs) != 1 {
		t.Fatalf("expected 1 periodic job, got %d", len(pjobs))
	}

	// Disable open_platform globally -> app creation & token endpoint blocked!
	root.do("PUT", "admin/policies/open_platform.enabled", `{"school":"","value":false,"expected_revision":0}`, 200)
	dev.do("POST", "me/developer-apps", `{"name":"Blocked App","client_type":"confidential","redirect_uris":["https://app.example.org/cb"],"allowed_scopes":["profile:read"]}`, 403)
	if w := oauthFormRequest(t, root.api, "oauth/token", url.Values{"grant_type": {"client_credentials"}}, "", ""); w.Code != 403 {
		t.Fatalf("expected 403 when disabled, got %d %s", w.Code, w.Body.String())
	}

	// Re-enable open_platform globally (app_approval_required defaults to true).
	root.do("PUT", "admin/policies/open_platform.enabled", `{"school":"","value":true,"expected_revision":1}`, 200)

	// Invalid redirect URIs and invalid client_type/grant combinations rejected.
	dev.do("POST", "me/developer-apps", `{"name":"Bad HTTP","client_type":"public","redirect_uris":["http://evil.example.org/cb"],"allowed_scopes":["profile:read"]}`, 422)
	dev.do("POST", "me/developer-apps", `{"name":"Bad Conf Loopback","client_type":"confidential","redirect_uris":["http://127.0.0.1:8787/cb"],"allowed_scopes":["profile:read"]}`, 422)
	dev.do("POST", "me/developer-apps", `{"name":"Bad Frag","client_type":"public","redirect_uris":["https://ok.example.org/cb#frag"],"allowed_scopes":["profile:read"]}`, 422)
	dev.do("POST", "me/developer-apps", `{"name":"Bad Public CC","client_type":"public","redirect_uris":["https://ok.example.org/cb"],"allowed_scopes":["catalog:read"],"grant_types":["client_credentials"]}`, 422)
	dev.do("POST", "me/developer-apps", `{"name":"Bad Offline","client_type":"confidential","redirect_uris":["https://ok.example.org/cb"],"allowed_scopes":["profile:read","offline_access"],"grant_types":["authorization_code"]}`, 422)

	// Create confidential app with idempotency key -> starts pending, returns one-time client_secret.
	dev.headers = map[string]string{"Idempotency-Key": "op-app-create-1"}
	body := `{"name":"Campus_Helper%Bot","description":"Timetable sync","homepage_url":"https://helper.example.org","client_type":"confidential","redirect_uris":["https://helper.example.org/cb"],"allowed_scopes":["profile:read","catalog:read","groups:read","offline_access"]}`
	created := decode[openplatform.OAuthApp](t, dev.do("POST", "me/developer-apps", body, 200))
	if created.State != "pending" || !strings.HasPrefix(created.ClientID, "shc_") || !strings.HasPrefix(created.ClientSecret, "shs_") || created.SecretPrefix != created.ClientSecret[:12] {
		t.Fatalf("unexpected created app: %+v", created)
	}
	firstSecret := created.ClientSecret

	// Idempotent replay returns same app ID with NO plaintext secret; replay row in DB must NOT contain secret.
	replayed := decode[openplatform.OAuthApp](t, dev.do("POST", "me/developer-apps", body, 200))
	dev.headers = nil
	if replayed.ID != created.ID || replayed.ClientSecret != "" {
		t.Fatalf("replay leaked secret or diverged: %+v", replayed)
	}
	var leaked int
	if err := f.owner.QueryRow(t.Context(), `SELECT count(*) FROM platform.idempotency_replays WHERE response_body::text LIKE '%' || $1 || '%'`, firstSecret).Scan(&leaked); err != nil || leaked != 0 {
		t.Fatalf("client_secret leaked in idempotency_replays: count=%d err=%v", leaked, err)
	}

	// Pending app cannot exchange client_credentials tokens yet.
	if w := oauthFormRequest(t, root.api, "oauth/token", url.Values{"grant_type": {"client_credentials"}, "scope": {"catalog:read"}}, created.ClientID, firstSecret); w.Code != 401 {
		t.Fatalf("expected 401 for pending app, got %d %s", w.Code, w.Body.String())
	}

	// Delegate global open_platform.manage to opsUser.
	opsUser.do("GET", "admin/open-platform/apps", "", 403)
	roleID := root.createRole("open_platform_mgr", "open_platform.manage")
	root.grant("op_governor", roleID, "")

	// Admin search escapes LIKE wildcards (% and _) literally!
	foundExact := decode[openplatform.OAuthAppPage](t, opsUser.do("GET", "admin/open-platform/apps?state=pending&q="+url.QueryEscape("_Helper%"), "", 200))
	if len(foundExact.Items) != 1 || foundExact.Items[0].ID != created.ID {
		t.Fatalf("expected literal wildcard match, got %+v", foundExact)
	}
	notFoundWildcard := decode[openplatform.OAuthAppPage](t, opsUser.do("GET", "admin/open-platform/apps?state=pending&q="+url.QueryEscape("CampusXHelper"), "", 200))
	if len(notFoundWildcard.Items) != 0 {
		t.Fatalf("underscore wildcard was not escaped: %+v", notFoundWildcard)
	}

	// Non-superadmin MUST provide reason when transitioning app state.
	opsUser.do("POST", "admin/open-platform/apps/"+created.ID+"/state", `{"action":"approve","expected_revision":1}`, 422)
	// Stale revision rejected with 409.
	opsUser.do("POST", "admin/open-platform/apps/"+created.ID+"/state", `{"action":"approve","reason":"Looks good","expected_revision":99}`, 409)
	approved := decode[openplatform.OAuthApp](t, opsUser.do("POST", "admin/open-platform/apps/"+created.ID+"/state", `{"action":"approve","reason":"Verified student project","expected_revision":1}`, 200))
	if approved.State != "active" || approved.Revision != 2 {
		t.Fatalf("unexpected approved app: %+v", approved)
	}

	// Owner receives open_platform.app_approved notification via River.
	f.drainNotifications()
	inboxPage := decode[notifications.NotificationPage](t, dev.do("GET", "notifications?box=system", "", 200))
	foundNotif := false
	for _, n := range inboxPage.Items {
		if string(n.TitleKey) == "open_platform.app_approved" && n.TargetKind == "oauth_app" && n.TargetStatus == "owner_only" {
			foundNotif = true
		}
	}
	if !foundNotif {
		t.Fatalf("expected open_platform.app_approved notification, got %+v", inboxPage.Items)
	}

	// Secret rotation returns new one-time secret and immediately invalidates old secret.
	dev.headers = map[string]string{"Idempotency-Key": "op-app-rot-1"}
	rotated := decode[openplatform.OAuthApp](t, dev.do("POST", "me/developer-apps/"+created.ID+"/rotate-secret", "", 200))
	if !strings.HasPrefix(rotated.ClientSecret, "shs_") || rotated.ClientSecret == firstSecret {
		t.Fatalf("secret rotation failed: %+v", rotated)
	}
	secondSecret := rotated.ClientSecret
	rotReplay := decode[openplatform.OAuthApp](t, dev.do("POST", "me/developer-apps/"+created.ID+"/rotate-secret", "", 200))
	dev.headers = nil
	if rotReplay.ClientSecret != "" {
		t.Fatalf("rotate replay leaked secret: %+v", rotReplay)
	}
	if w := oauthFormRequest(t, root.api, "oauth/token", url.Values{"grant_type": {"client_credentials"}, "scope": {"catalog:read"}}, created.ClientID, firstSecret); w.Code != 401 {
		t.Fatalf("old secret still accepted: %d %s", w.Code, w.Body.String())
	}
	wTok := oauthFormRequest(t, root.api, "oauth/token", url.Values{"grant_type": {"client_credentials"}, "scope": {"catalog:read"}}, created.ClientID, secondSecret)
	if wTok.Code != 200 {
		t.Fatalf("new secret rejected: %d %s", wTok.Code, wTok.Body.String())
	}
	var tokResp struct {
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(wTok.Body.Bytes(), &tokResp); err != nil || tokResp.AccessToken == "" {
		t.Fatalf("bad token response: %s %v", wTok.Body.String(), err)
	}
	if w := bearerRequest(t, root.api, "open/schools/east/courses", tokResp.AccessToken); w.Code != 200 {
		t.Fatalf("expected 200 on open courses, got %d %s", w.Code, w.Body.String())
	}

	// Suspend app -> active token IMMEDIATELY stops working with 401!
	suspended := decode[openplatform.OAuthApp](t, opsUser.do("POST", "admin/open-platform/apps/"+created.ID+"/state", fmt.Sprintf(`{"action":"suspend","reason":"Rate spike","expected_revision":%d}`, rotated.Revision), 200))
	if suspended.State != "suspended" || suspended.DecisionReason != "Rate spike" {
		t.Fatalf("unexpected suspend state: %+v", suspended)
	}
	if w := bearerRequest(t, root.api, "open/schools/east/courses", tokResp.AccessToken); w.Code != 401 {
		t.Fatalf("token remained valid after suspend: %d %s", w.Code, w.Body.String())
	}

	// Restore app -> active again; revoke app -> terminal state, further edits 409.
	restored := decode[openplatform.OAuthApp](t, opsUser.do("POST", "admin/open-platform/apps/"+created.ID+"/state", fmt.Sprintf(`{"action":"restore","reason":"Resolved","expected_revision":%d}`, suspended.Revision), 200))
	if restored.State != "active" {
		t.Fatalf("unexpected restore state: %+v", restored)
	}
	revoked := decode[openplatform.OAuthApp](t, opsUser.do("POST", "admin/open-platform/apps/"+created.ID+"/state", fmt.Sprintf(`{"action":"revoke","reason":"Policy violation","expected_revision":%d}`, restored.Revision), 200))
	if revoked.State != "revoked" {
		t.Fatalf("unexpected revoke state: %+v", revoked)
	}
	dev.do("PATCH", "me/developer-apps/"+created.ID, fmt.Sprintf(`{"expected_revision":%d,"name":"After Revoke"}`, revoked.Revision), 409)
}

func TestOpenPlatformOAuth21PKCEReplayRefreshRotationAndOpenAPIs(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	root, dev := f.root, f.member
	alice, aliceID := addLocalUser(t, f.owner, root.api, "alice_oauth", "Alice OAuth")
	// Set Alice's show_avatar privacy preference to false to verify /open/me honors privacy_settings!
	alice.do("PATCH", "profile/me", `{"privacy_settings":{"show_avatar":false}}`, 200)

	// Configure auto-approval for streamlined developer flow (open_platform.enabled defaults to true).
	root.do("PUT", "admin/policies/open_platform.app_approval_required", `{"school":"","value":false,"expected_revision":0}`, 200)

	// Create confidential app -> immediately active.
	appRes := decode[openplatform.OAuthApp](t, dev.do("POST", "me/developer-apps", `{"name":"Study Sync","client_type":"confidential","redirect_uris":["https://sync.example.org/cb"],"allowed_scopes":["profile:read","catalog:read","groups:read","offline_access"]}`, 200))
	if appRes.State != "active" || appRes.ClientSecret == "" {
		t.Fatalf("expected active confidential app, got %+v", appRes)
	}

	// Helper to run authorize preview + approve and extract authorization code.
	authorize := func(user client, scope, verifier, state string) string {
		t.Helper()
		_, challenge := pkcePair(verifier)
		q := url.Values{
			"client_id":             {appRes.ClientID},
			"redirect_uri":          {"https://sync.example.org/cb"},
			"response_type":         {"code"},
			"scope":                 {scope},
			"state":                 {state},
			"code_challenge":        {challenge},
			"code_challenge_method": {"S256"},
		}
		prev := decode[openplatform.AuthorizePreview](t, user.do("GET", "oauth/authorize/preview?"+q.Encode(), "", 200))
		if prev.ClientID != appRes.ClientID || prev.State != state {
			t.Fatalf("unexpected preview: %+v", prev)
		}
		dec := decode[openplatform.AuthorizeDecisionResult](t, user.do("POST", "oauth/authorize", fmt.Sprintf(
			`{"client_id":%q,"redirect_uri":"https://sync.example.org/cb","response_type":"code","scope":%q,"state":%q,"code_challenge":%q,"code_challenge_method":"S256","decision":"approve"}`,
			appRes.ClientID, scope, state, challenge,
		), 200))
		u, err := url.Parse(dec.RedirectTo)
		if err != nil {
			t.Fatal(err)
		}
		code := u.Query().Get("code")
		if code == "" || u.Query().Get("state") != state {
			t.Fatalf("missing code/state in redirect: %s", dec.RedirectTo)
		}
		return code
	}

	// Deny flow returns access_denied redirect without creating a grant.
	_, denyChallenge := pkcePair("deny-verifier-0000000000000000000000000000000000001")
	denyRes := decode[openplatform.AuthorizeDecisionResult](t, alice.do("POST", "oauth/authorize", fmt.Sprintf(
		`{"client_id":%q,"redirect_uri":"https://sync.example.org/cb","response_type":"code","scope":"profile:read","state":"state-deny-1","code_challenge":%q,"code_challenge_method":"S256","decision":"deny"}`,
		appRes.ClientID, denyChallenge,
	), 200))
	if !strings.Contains(denyRes.RedirectTo, "error=access_denied") || !strings.Contains(denyRes.RedirectTo, "state=state-deny-1") {
		t.Fatalf("unexpected deny redirect: %s", denyRes.RedirectTo)
	}
	if grants := decode[[]openplatform.AuthorizedGrant](t, alice.do("GET", "me/oauth-grants", "", 200)); len(grants) != 0 {
		t.Fatalf("deny created grant: %+v", grants)
	}

	// 1) Approve flow + RFC 9700 PKCE code_challenge replay protection!
	v1, c1 := pkcePair("verifier-one-00000000000000000000000000000000000001")
	code1 := authorize(alice, "profile:read catalog:read groups:read offline_access", v1, "state-ok-01")
	// Reusing the exact same code_challenge for the same client MUST fail with 422!
	alice.do("POST", "oauth/authorize", fmt.Sprintf(
		`{"client_id":%q,"redirect_uri":"https://sync.example.org/cb","response_type":"code","scope":"profile:read","state":"state-replay-1","code_challenge":%q,"code_challenge_method":"S256","decision":"approve"}`,
		appRes.ClientID, c1,
	), 422)

	// Wrong PKCE verifier rejected!
	if w := oauthFormRequest(t, root.api, "oauth/token", url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code1},
		"redirect_uri":  {"https://sync.example.org/cb"},
		"code_verifier": {"wrong-verifier-000000000000000000000000000000000000"},
	}, appRes.ClientID, appRes.ClientSecret); w.Code != 400 {
		t.Fatalf("expected 400 for wrong PKCE verifier, got %d %s", w.Code, w.Body.String())
	}

	// Valid PKCE exchange succeeds.
	type tokenPair struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		Scope        string `json:"scope"`
		TokenType    string `json:"token_type"`
	}
	wEx1 := oauthFormRequest(t, root.api, "oauth/token", url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code1},
		"redirect_uri":  {"https://sync.example.org/cb"},
		"code_verifier": {v1},
	}, appRes.ClientID, appRes.ClientSecret)
	if wEx1.Code != 200 {
		t.Fatalf("code exchange failed: %d %s", wEx1.Code, wEx1.Body.String())
	}
	var pair1 tokenPair
	if err := json.Unmarshal(wEx1.Body.Bytes(), &pair1); err != nil || pair1.AccessToken == "" || pair1.RefreshToken == "" {
		t.Fatalf("bad token pair: %s %v", wEx1.Body.String(), err)
	}

	// RFC 6749 §4.1.2: replaying the used authorization code revokes pair1!
	if wReplay := oauthFormRequest(t, root.api, "oauth/token", url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code1},
		"redirect_uri":  {"https://sync.example.org/cb"},
		"code_verifier": {v1},
	}, appRes.ClientID, appRes.ClientSecret); wReplay.Code != 400 {
		t.Fatalf("expected 400 on code replay, got %d %s", wReplay.Code, wReplay.Body.String())
	}
	if w := bearerRequest(t, root.api, "open/me", pair1.AccessToken); w.Code != 401 {
		t.Fatalf("access token survived auth-code replay: %d %s", w.Code, w.Body.String())
	}

	// 2) Fresh authorization + Bearer Open APIs + Introspection + Refresh Rotation & Reuse Detection.
	v2, _ := pkcePair("verifier-two-00000000000000000000000000000000000002")
	code2 := authorize(alice, "profile:read catalog:read groups:read offline_access", v2, "state-ok-02")
	wEx2 := oauthFormRequest(t, root.api, "oauth/token", url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code2},
		"redirect_uri":  {"https://sync.example.org/cb"},
		"code_verifier": {v2},
	}, appRes.ClientID, appRes.ClientSecret)
	if wEx2.Code != 200 {
		t.Fatalf("code2 exchange failed: %d %s", wEx2.Code, wEx2.Body.String())
	}
	var pair2 tokenPair
	_ = json.Unmarshal(wEx2.Body.Bytes(), &pair2)

	// Open API /open/me respects privacy_settings.show_avatar = false!
	wMe := bearerRequest(t, root.api, "open/me", pair2.AccessToken)
	if wMe.Code != 200 {
		t.Fatalf("open/me failed: %d %s", wMe.Code, wMe.Body.String())
	}
	var openMe openplatform.OpenProfile
	_ = json.Unmarshal(wMe.Body.Bytes(), &openMe)
	if openMe.ID != aliceID || openMe.Username != "alice_oauth" || openMe.AvatarURL != "" {
		t.Fatalf("unexpected open/me response: %+v", openMe)
	}
	// Missing Bearer header -> 401.
	if w := bearerRequest(t, root.api, "open/me", ""); w.Code != 401 {
		t.Fatalf("expected 401 without bearer, got %d", w.Code)
	}
	// Open API /open/schools/east/courses & /groups work with granted scopes.
	if w := bearerRequest(t, root.api, "open/schools/east/courses?limit=1", pair2.AccessToken); w.Code != 200 {
		t.Fatalf("open courses failed: %d %s", w.Code, w.Body.String())
	}
	wGrps := bearerRequest(t, root.api, "open/schools/east/groups", pair2.AccessToken)
	if wGrps.Code != 200 {
		t.Fatalf("open groups failed: %d %s", wGrps.Code, wGrps.Body.String())
	}
	var grpPage openplatform.OpenGroupPage
	_ = json.Unmarshal(wGrps.Body.Bytes(), &grpPage)
	if len(grpPage.Items) == 0 {
		t.Fatalf("expected seeded public group in open groups API")
	}

	// RFC 7662 Introspection returns active=true with subject and scopes.
	wIntro := oauthFormRequest(t, root.api, "oauth/introspect", url.Values{"token": {pair2.AccessToken}}, appRes.ClientID, appRes.ClientSecret)
	if wIntro.Code != 200 {
		t.Fatalf("introspect failed: %d %s", wIntro.Code, wIntro.Body.String())
	}
	var intro map[string]any
	_ = json.Unmarshal(wIntro.Body.Bytes(), &intro)
	if intro["active"] != true || intro["sub"] != aliceID {
		t.Fatalf("unexpected introspect payload: %+v", intro)
	}

	// Refresh token rotation: pair2.RefreshToken -> pair3; old pair2.AccessToken revoked immediately!
	wRef := oauthFormRequest(t, root.api, "oauth/token", url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {pair2.RefreshToken},
	}, appRes.ClientID, appRes.ClientSecret)
	if wRef.Code != 200 {
		t.Fatalf("refresh failed: %d %s", wRef.Code, wRef.Body.String())
	}
	var pair3 tokenPair
	_ = json.Unmarshal(wRef.Body.Bytes(), &pair3)
	if pair3.AccessToken == "" || pair3.RefreshToken == "" || pair3.RefreshToken == pair2.RefreshToken {
		t.Fatalf("refresh did not rotate token: %+v", pair3)
	}
	if w := bearerRequest(t, root.api, "open/me", pair2.AccessToken); w.Code != 401 {
		t.Fatalf("old access token survived rotation: %d", w.Code)
	}
	if w := bearerRequest(t, root.api, "open/me", pair3.AccessToken); w.Code != 200 {
		t.Fatalf("new rotated access token failed: %d %s", w.Code, w.Body.String())
	}

	// Refresh token reuse detection: replaying pair2.RefreshToken revokes pair3 too!
	if wReuse := oauthFormRequest(t, root.api, "oauth/token", url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {pair2.RefreshToken},
	}, appRes.ClientID, appRes.ClientSecret); wReuse.Code != 400 {
		t.Fatalf("expected 400 on refresh token reuse, got %d %s", wReuse.Code, wReuse.Body.String())
	}
	if w := bearerRequest(t, root.api, "open/me", pair3.AccessToken); w.Code != 401 {
		t.Fatalf("rotated access token survived refresh replay: %d", w.Code)
	}

	// 3) Concurrent refresh token rotation race: 2 goroutines rotate the SAME refresh token -> NEVER 2 live rotated tokens!
	v3, _ := pkcePair("verifier-three-000000000000000000000000000000000003")
	code3 := authorize(alice, "profile:read offline_access", v3, "state-ok-03")
	wEx3 := oauthFormRequest(t, root.api, "oauth/token", url.Values{
		"grant_type": {"authorization_code"}, "code": {code3}, "redirect_uri": {"https://sync.example.org/cb"}, "code_verifier": {v3},
	}, appRes.ClientID, appRes.ClientSecret)
	var pairRace tokenPair
	_ = json.Unmarshal(wEx3.Body.Bytes(), &pairRace)
	var wg sync.WaitGroup
	results := make([]int, 2)
	tokens := make([]string, 2)
	start := make(chan struct{})
	for i := range 2 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			w := oauthFormRequest(t, root.api, "oauth/token", url.Values{
				"grant_type": {"refresh_token"}, "refresh_token": {pairRace.RefreshToken},
			}, appRes.ClientID, appRes.ClientSecret)
			results[idx] = w.Code
			if w.Code == 200 {
				var p tokenPair
				_ = json.Unmarshal(w.Body.Bytes(), &p)
				tokens[idx] = p.AccessToken
			}
		}(i)
	}
	close(start)
	wg.Wait()
	if results[0] == 200 && results[1] == 200 {
		t.Fatalf("both concurrent refresh rotations succeeded! results=%v", results)
	}
	// If one succeeded and the other detected replay, the grant family must be revoked!
	liveCount := 0
	for _, tok := range tokens {
		if tok != "" && bearerRequest(t, root.api, "open/me", tok).Code == 200 {
			liveCount++
		}
	}
	if liveCount != 0 {
		t.Fatalf("expected concurrent refresh replay to revoke entire family, got %d live tokens (results=%v)", liveCount, results)
	}

	// 4) client_credentials grant: rejects user-only/empty scopes, works for catalog:read, 403 on profile/groups.
	for _, badScope := range []string{"", "profile:read", "offline_access", "catalog:read profile:read"} {
		if w := oauthFormRequest(t, root.api, "oauth/token", url.Values{"grant_type": {"client_credentials"}, "scope": {badScope}}, appRes.ClientID, appRes.ClientSecret); w.Code != 400 {
			t.Fatalf("expected 400 for client_credentials scope=%q, got %d %s", badScope, w.Code, w.Body.String())
		}
	}
	wCC := oauthFormRequest(t, root.api, "oauth/token", url.Values{"grant_type": {"client_credentials"}, "scope": {"catalog:read"}}, appRes.ClientID, appRes.ClientSecret)
	if wCC.Code != 200 {
		t.Fatalf("client_credentials failed: %d %s", wCC.Code, wCC.Body.String())
	}
	var ccPair tokenPair
	_ = json.Unmarshal(wCC.Body.Bytes(), &ccPair)
	if w := bearerRequest(t, root.api, "open/schools/east/courses", ccPair.AccessToken); w.Code != 200 {
		t.Fatalf("client_credentials courses failed: %d %s", w.Code, w.Body.String())
	}
	if w := bearerRequest(t, root.api, "open/schools/east/groups", ccPair.AccessToken); w.Code != 403 {
		t.Fatalf("expected 403 for missing groups:read scope, got %d", w.Code)
	}
	if w := bearerRequest(t, root.api, "open/me", ccPair.AccessToken); w.Code != 403 {
		t.Fatalf("expected 403 on open/me for client_credentials token, got %d", w.Code)
	}

	// RFC 7009 Revocation revokes ccPair immediately.
	if w := oauthFormRequest(t, root.api, "oauth/revoke", url.Values{"token": {ccPair.AccessToken}}, appRes.ClientID, appRes.ClientSecret); w.Code != 200 {
		t.Fatalf("revoke failed: %d %s", w.Code, w.Body.String())
	}
	if w := bearerRequest(t, root.api, "open/schools/east/courses", ccPair.AccessToken); w.Code != 401 {
		t.Fatalf("revoked token still accepted: %d", w.Code)
	}

	// 5) Privilege shrinkage on PATCH /me/developer-apps/{id}: removing groups:read revokes tokens holding groups:read!
	v4, _ := pkcePair("verifier-four-0000000000000000000000000000000000004")
	code4 := authorize(alice, "profile:read groups:read", v4, "state-ok-04")
	wEx4 := oauthFormRequest(t, root.api, "oauth/token", url.Values{
		"grant_type": {"authorization_code"}, "code": {code4}, "redirect_uri": {"https://sync.example.org/cb"}, "code_verifier": {v4},
	}, appRes.ClientID, appRes.ClientSecret)
	var pair4 tokenPair
	_ = json.Unmarshal(wEx4.Body.Bytes(), &pair4)
	if w := bearerRequest(t, root.api, "open/schools/east/groups", pair4.AccessToken); w.Code != 200 {
		t.Fatalf("expected 200 before scope shrink, got %d", w.Code)
	}
	shrunk := decode[openplatform.OAuthApp](t, dev.do("PATCH", "me/developer-apps/"+appRes.ID, fmt.Sprintf(`{"expected_revision":%d,"allowed_scopes":["profile:read","catalog:read"]}`, appRes.Revision), 200))
	if len(shrunk.AllowedScopes) != 2 {
		t.Fatalf("unexpected shrunk app: %+v", shrunk)
	}
	if w := bearerRequest(t, root.api, "open/schools/east/groups", pair4.AccessToken); w.Code != 401 {
		t.Fatalf("token with removed groups:read survived scope shrink: %d", w.Code)
	}

	// 6) User revokes grant via /me/oauth-grants/{app_id} -> tokens immediately invalidated.
	v5, _ := pkcePair("verifier-five-0000000000000000000000000000000000005")
	code5 := authorize(alice, "profile:read", v5, "state-ok-05")
	wEx5 := oauthFormRequest(t, root.api, "oauth/token", url.Values{
		"grant_type": {"authorization_code"}, "code": {code5}, "redirect_uri": {"https://sync.example.org/cb"}, "code_verifier": {v5},
	}, appRes.ClientID, appRes.ClientSecret)
	var pair5 tokenPair
	_ = json.Unmarshal(wEx5.Body.Bytes(), &pair5)
	if w := bearerRequest(t, root.api, "open/me", pair5.AccessToken); w.Code != 200 {
		t.Fatalf("expected 200 before grant revoke, got %d", w.Code)
	}
	grants := decode[[]openplatform.AuthorizedGrant](t, alice.do("GET", "me/oauth-grants", "", 200))
	if len(grants) != 1 || grants[0].AppID != appRes.ID {
		t.Fatalf("unexpected user grants: %+v", grants)
	}
	alice.do("DELETE", "me/oauth-grants/"+appRes.ID, "", 204)
	if w := bearerRequest(t, root.api, "open/me", pair5.AccessToken); w.Code != 401 {
		t.Fatalf("token survived user grant revocation: %d", w.Code)
	}

	// 7) Account closure cleans up BOTH user's granted tokens AND owned developer apps!
	bob, bobID := addLocalUser(t, f.owner, root.api, "bob_close_op", "Bob Close")
	bobApp := decode[openplatform.OAuthApp](t, bob.do("POST", "me/developer-apps", `{"name":"Bob App","client_type":"confidential","redirect_uris":["https://bob.example.org/cb"],"allowed_scopes":["profile:read","catalog:read"]}`, 200))
	v6, _ := pkcePair("verifier-six-00000000000000000000000000000000000006")
	code6 := authorize(bob, "profile:read", v6, "state-ok-06")
	wEx6 := oauthFormRequest(t, root.api, "oauth/token", url.Values{
		"grant_type": {"authorization_code"}, "code": {code6}, "redirect_uri": {"https://sync.example.org/cb"}, "code_verifier": {v6},
	}, appRes.ClientID, appRes.ClientSecret)
	var pair6 tokenPair
	_ = json.Unmarshal(wEx6.Body.Bytes(), &pair6)
	wBobCC := oauthFormRequest(t, root.api, "oauth/token", url.Values{"grant_type": {"client_credentials"}, "scope": {"catalog:read"}}, bobApp.ClientID, bobApp.ClientSecret)
	var bobCC tokenPair
	_ = json.Unmarshal(wBobCC.Body.Bytes(), &bobCC)

	// Schedule closure and fast-forward closure_effective_at to expire Bob's account immediately.
	bob.do("POST", "profile/closure", "", 200)
	if _, err := f.owner.Exec(t.Context(), `UPDATE identity.users SET closure_effective_at = now() - interval '1 minute' WHERE id = $1::uuid`, bobID); err != nil {
		t.Fatal(err)
	}
	// Run CloseAccount directly in a transaction to exercise the ClosureCleaner hook.
	tx, err := f.owner.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := (&openplatform.Extension{}).CloseAccount(t.Context(), tx, bobID); err != nil {
		_ = tx.Rollback(t.Context())
		t.Fatal(err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if w := bearerRequest(t, root.api, "open/me", pair6.AccessToken); w.Code != 401 {
		t.Fatalf("bob user token survived closure: %d", w.Code)
	}
	if w := bearerRequest(t, root.api, "open/schools/east/courses", bobCC.AccessToken); w.Code != 401 {
		t.Fatalf("bob owned app token survived closure: %d", w.Code)
	}
	var bobAppState string
	if err := f.owner.QueryRow(t.Context(), `SELECT state FROM platform.oauth_apps WHERE id = $1::uuid`, bobApp.ID).Scan(&bobAppState); err != nil || bobAppState != "revoked" {
		t.Fatalf("expected bob owned app revoked, got %q err=%v", bobAppState, err)
	}
}

func TestOpenPlatformWebhookValidationAndSSRF(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	root, dev := f.root, f.member
	root.do("PUT", "admin/policies/open_platform.app_approval_required", `{"school":"","value":false,"expected_revision":0}`, 200)

	appRes := decode[openplatform.OAuthApp](t, dev.do("POST", "me/developer-apps", `{"name":"Hook App","client_type":"confidential","redirect_uris":["https://hook.example.org/cb"],"allowed_scopes":["catalog:read"]}`, 200))

	// Production URL validation rejects non-HTTPS, non-443 ports, loopback, private IPs, and metadata endpoints.
	for _, badURL := range []string{
		"http://hook.example.org/wh",
		"https://localhost/wh",
		"https://127.0.0.1/wh",
		"https://169.254.169.254/latest/meta-data",
		"https://10.0.0.1/wh",
		"https://hook.example.org:8443/wh",
		"https://hook.example.org/wh#frag",
	} {
		dev.do("POST", "me/developer-apps/"+appRes.ID+"/webhooks", fmt.Sprintf(`{"url":%q,"events":["webhook.test"]}`, badURL), 422)
	}

	// Valid public HTTPS webhook creation returns one-time whsec_ secret (never stored in idempotency_replays).
	dev.headers = map[string]string{"Idempotency-Key": "op-wh-create-1"}
	wh := decode[openplatform.OAuthWebhook](t, dev.do("POST", "me/developer-apps/"+appRes.ID+"/webhooks", `{"url":"https://hooks.example.org/stuhelper","description":"Main hook","events":["webhook.test","oauth.grant.revoked"]}`, 200))
	if !strings.HasPrefix(wh.SigningSecret, "whsec_") || wh.SecretPrefix != wh.SigningSecret[:12] || !wh.Enabled {
		t.Fatalf("unexpected webhook: %+v", wh)
	}
	firstWHSecret := wh.SigningSecret
	whReplay := decode[openplatform.OAuthWebhook](t, dev.do("POST", "me/developer-apps/"+appRes.ID+"/webhooks", `{"url":"https://hooks.example.org/stuhelper","description":"Main hook","events":["webhook.test","oauth.grant.revoked"]}`, 200))
	dev.headers = nil
	if whReplay.ID != wh.ID || whReplay.SigningSecret != "" {
		t.Fatalf("webhook replay leaked secret: %+v", whReplay)
	}
	var whLeaked int
	if err := f.owner.QueryRow(t.Context(), `SELECT count(*) FROM platform.idempotency_replays WHERE response_body::text LIKE '%' || $1 || '%'`, firstWHSecret).Scan(&whLeaked); err != nil || whLeaked != 0 {
		t.Fatalf("webhook secret leaked in idempotency_replays: %d %v", whLeaked, err)
	}

	// Rotate webhook secret + update events/enabled + test delivery enqueued + deliveries list 404 on unknown webhook_id.
	dev.headers = map[string]string{"Idempotency-Key": "op-wh-rot-1"}
	whRot := decode[openplatform.OAuthWebhook](t, dev.do("POST", "me/developer-apps/"+appRes.ID+"/webhooks/"+wh.ID+"/rotate-secret", "", 200))
	dev.headers = nil
	if !strings.HasPrefix(whRot.SigningSecret, "whsec_") || whRot.SigningSecret == firstWHSecret {
		t.Fatalf("webhook secret did not rotate: %+v", whRot)
	}
	dev.do("GET", "me/developer-apps/"+appRes.ID+"/webhooks/01999999-9999-7000-8000-000000000099/deliveries", "", 404)

	deliv := decode[openplatform.WebhookDelivery](t, dev.do("POST", "me/developer-apps/"+appRes.ID+"/webhooks/"+wh.ID+"/test", "", 200))
	if deliv.Status != "pending" || deliv.EventType != "webhook.test" {
		t.Fatalf("unexpected test delivery: %+v", deliv)
	}
	delivs := decode[openplatform.WebhookDeliveryPage](t, dev.do("GET", "me/developer-apps/"+appRes.ID+"/webhooks/"+wh.ID+"/deliveries", "", 200))
	if len(delivs.Items) != 1 || delivs.Items[0].ID != deliv.ID {
		t.Fatalf("expected 1 delivery, got %+v", delivs)
	}

	// Disable webhook -> test returns 409; delete webhook -> 204.
	upd := decode[openplatform.OAuthWebhook](t, dev.do("PATCH", "me/developer-apps/"+appRes.ID+"/webhooks/"+wh.ID, fmt.Sprintf(`{"expected_revision":%d,"enabled":false}`, whRot.Revision), 200))
	if upd.Enabled {
		t.Fatalf("webhook not disabled: %+v", upd)
	}
	dev.do("POST", "me/developer-apps/"+appRes.ID+"/webhooks/"+wh.ID+"/test", "", 409)
	dev.do("DELETE", "me/developer-apps/"+appRes.ID+"/webhooks/"+wh.ID, "", 204)
	dev.do("DELETE", "me/developer-apps/"+appRes.ID+"/webhooks/"+wh.ID, "", 404)
	_ = time.Second
}
