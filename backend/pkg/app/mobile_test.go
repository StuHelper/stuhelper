package app

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/StuHelper/stuhelper/backend/internal/domains/identity"
	"golang.org/x/oauth2"
)

const localDevice = `{"username":"member","password":"demo-member","client_kind":"native","device_label":"Phone"}`

func mobileClient(t *testing.T, a *API, p auth.TokenPair) client {
	return client{t: t, api: a, headers: map[string]string{"Authorization": "Bearer " + p.AccessToken}}
}

func TestMobileSessions(t *testing.T) {
	t.Parallel()
	a, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	web := client{t: t, api: a}
	account := web.login("member")
	pair := decode[auth.TokenPair](t, web.do("POST", "auth/tokens", localDevice, 200))
	if pair.ExpiresIn != 1800 || pair.RefreshExpiresIn != 2592000 || pair.TokenType != "Bearer" || pair.AccessToken == pair.RefreshToken {
		t.Fatal("token pair")
	}
	phone := mobileClient(t, a, pair)
	if decode[appcore.Principal](t, phone.do("GET", "auth/session", "", 200)).ID != account.ID {
		t.Fatal("wrong account")
	}
	mixed := phone
	mixed.cookies = web.cookies
	if decode[Problem](t, mixed.do("GET", "auth/session", "", 403)).Code != "csrf" {
		t.Fatal("mixed credentials")
	}
	for _, c := range web.cookies {
		if c.Name == "stuhelper_session" {
			mobileClient(t, a, auth.TokenPair{AccessToken: c.Value}).do("GET", "auth/session", "", 401)
		}
	}
	fake := client{t: t, api: a, cookies: []*http.Cookie{{Name: "stuhelper_session", Value: pair.AccessToken}}}
	fake.do("GET", "auth/session", "", 401)
	send := func(override string, origins ...string) int {
		p := decode[identity.Profile](t, phone.do("GET", "profile/me", "", 200))
		r := httptest.NewRequest("POST", "/api/v1/profile/me", strings.NewReader(fmt.Sprintf(`{"expected_revision":%d,"display_name":"Mobile"}`, p.ProfileRevision)))
		r.Header.Set("Authorization", phone.headers["Authorization"])
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", rand.Text())
		r.Header.Set("X-HTTP-Method-Override", override)
		for _, v := range origins {
			r.Header.Add("Origin", v)
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		return w.Code
	}
	phone.do("POST", "auth/consents", defaultConsentsBody, 200)
	if send("PATCH") != 200 || send("PATCH", localOrigin) != 200 || send("PATCH", localOrigin, localOrigin) != 403 || send("PATCH", "https://other.invalid") != 403 || send("PATCH", "") != 403 || send("DELETE") == 200 || send("patch") == 200 {
		t.Fatal("override or origin policy")
	}
	if phone.do("GET", "profile/me", "", 200).Header().Get("Vary") != "Cookie, Authorization, Accept-Language" {
		t.Fatal("vary")
	}
	list := web.do("GET", "auth/sessions", "", 200)
	if strings.Contains(list.Body.String(), "token") || strings.Contains(list.Body.String(), pair.AccessToken) {
		t.Fatal("session leak")
	}
	devices := decode[[]appcore.DeviceSession](t, list)
	if len(devices) != 2 || devices[0].Current || !devices[1].Current || devices[0].DeviceLabel != "Phone" {
		t.Fatal(devices)
	}
	other := client{t: t, api: a}
	other.login("admin")
	other.do("DELETE", "auth/sessions/"+devices[0].ID, "", 404)
	refresh := func(p auth.TokenPair, status int) *httptest.ResponseRecorder {
		return web.do("POST", "auth/tokens/refresh", fmt.Sprintf(`{"refresh_token":%q}`, p.RefreshToken), status)
	}
	next := decode[auth.TokenPair](t, refresh(pair, 200))
	phone.do("GET", "auth/session", "", 401)
	phone = mobileClient(t, a, next)
	phone.do("GET", "auth/session", "", 200)
	refresh(pair, 401)
	phone.do("GET", "auth/session", "", 401)
	refresh(next, 401)
	web.do("GET", "auth/session", "", 200)
	for _, action := range []string{"one", "others", "refresh_token", "access_token", "disabled"} {
		p := decode[auth.TokenPair](t, web.do("POST", "auth/tokens", localDevice, 200))
		c := mobileClient(t, a, p)
		switch action {
		case "one":
			list := decode[[]appcore.DeviceSession](t, c.do("GET", "auth/sessions", "", 200))
			if !list[0].Current {
				t.Fatal(list)
			}
			web.do("DELETE", "auth/sessions/"+list[0].ID, "", 204)
		case "others":
			web.do("POST", "auth/sessions/revoke-others", "", 204)
		case "disabled":
			if _, err := owner.Exec(t.Context(), "UPDATE identity.users SET status='disabled' WHERE id=$1", account.ID); err != nil {
				t.Fatal(err)
			}
		default:
			token := p.RefreshToken
			if action == "access_token" {
				token = p.AccessToken
			}
			for range 2 {
				web.do("POST", "auth/tokens/revoke", fmt.Sprintf(`{%q:%q}`, action, token), 204)
			}
		}
		c.do("GET", "auth/session", "", 401)
		refresh(p, 401)
	}
}

func TestConcurrentRefresh(t *testing.T) {
	t.Parallel()
	a, _ := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	c := client{t: t, api: a}
	pair := decode[auth.TokenPair](t, c.do("POST", "auth/tokens", localDevice, 200))
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() {
			r := httptest.NewRequest("POST", "/api/v1/auth/tokens/refresh", strings.NewReader(fmt.Sprintf(`{"refresh_token":%q}`, pair.RefreshToken)))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			a.ServeHTTP(w, r)
			results <- w
		}()
	}
	first, second := <-results, <-results
	if first.Code == 401 {
		first, second = second, first
	}
	if first.Code != 200 || second.Code != 401 {
		t.Fatal(first.Code, second.Code)
	}
	mobileClient(t, a, decode[auth.TokenPair](t, first)).do("GET", "auth/session", "", 401)
}

func TestMobileOIDC(t *testing.T) {
	t.Parallel()
	const redirect = "stuhelper://auth/callback"
	a, _ := testAPI(t, Config{OIDCIssuer: provider(t), OIDCClientID: "client", OIDCClientSecret: "test-only", OIDCRedirectURL: redirectURL, MobileRedirectURIs: redirect + ",https://app.example.org/login"})
	c := client{t: t, api: a}
	verifier := oauth2.GenerateVerifier()
	path := "auth/oidc/mobile/login?state=app&code_challenge=" + oauth2.S256ChallengeFromVerifier(verifier) + "&redirect_uri="
	c.do("GET", path+"https://wrong.example.org", "", 422)
	c.do("GET", path+redirect+"&code_challenge_method=plain", "", 422)
	start := c.do("GET", path+redirect, "", 302)
	c.cookies = start.Result().Cookies()
	browser := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := browser.Get(start.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	callback := c.do("GET", strings.TrimPrefix(res.Header.Get("Location"), localOrigin+"/api/v1/"), "", 302)
	u, err := url.Parse(callback.Header().Get("Location"))
	if err != nil || !strings.HasPrefix(u.String(), redirect+"?") || u.Query().Get("state") != "app" || u.Query().Get("code") == "" || len(u.Query()) != 2 || len(callback.Result().Cookies()) != 1 {
		t.Fatal("mobile callback")
	}
	exchange := func(kind, uri, v string, status int) {
		c.do("POST", "auth/tokens/exchange", fmt.Sprintf(`{"code":%q,"client_kind":%q,"redirect_uri":%q,"code_verifier":%q}`, u.Query().Get("code"), kind, uri, v), status)
	}
	exchange("native", redirect, oauth2.GenerateVerifier(), 401)
	exchange("miniprogram", redirect, verifier, 401)
	exchange("native", "https://app.example.org/login", verifier, 401)
	exchange("native", redirect, verifier, 200)
	exchange("native", redirect, verifier, 401)
}

func TestMobileConfig(t *testing.T) {
	for _, s := range []string{"https://*.example.com", "https://app.com/#", "http://app.com", "stuhelper://auth,", " ,https://app.com", "https://a b", "/callback"} {
		if (Config{MobileRedirectURIs: s}).ValidateMobile() == nil {
			t.Fatal(s)
		}
	}
	for _, c := range []Config{{WechatAppID: "a"}, {WechatAppSecret: "b"}, {Origins: localOrigin, WechatAPIBase: "https://example.org"}, {Origins: "https://app.example.org", WechatAPIBase: localOrigin}} {
		if c.ValidateMobile() == nil {
			t.Fatal("invalid config accepted")
		}
	}
	if (Config{MobileRedirectURIs: "http://localhost:8200/callback,stuhelper://auth/callback"}).ValidateMobile() != nil {
		t.Fatal("valid redirects")
	}
}

func TestWechatLogin(t *testing.T) {
	t.Parallel()
	disabled, _ := testAPI(t, Config{})
	guest := client{t: t, api: disabled}
	guest.do("POST", "auth/wechat/login", `{"code":"ok"}`, 404)
	guest.do("POST", "auth/tokens", localDevice, 404)
	if strings.Contains(guest.do("GET", "system/capabilities", "", 200).Body.String(), "auth.wechat_mp") {
		t.Fatal("unexpected capability")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/sns/jscode2session" || q.Get("appid") != "example" || q.Get("secret") != "test-only" || q.Get("grant_type") != "authorization_code" {
			t.Error("provider parameters")
		}
		if q.Get("js_code") == "bad" {
			_, _ = fmt.Fprint(w, `{"errcode":40029}`)
			return
		}
		_, _ = fmt.Fprintf(w, `{"openid":%q,"session_key":"discard"}`, q.Get("js_code"))
	}))
	defer srv.Close()
	a, owner := testAPI(t, Config{WechatAppID: "example", WechatAppSecret: "test-only", WechatAPIBase: srv.URL, DevSeed: true, LocalAuth: true})
	web := client{t: t, api: a}
	if !strings.Contains(web.do("GET", "system/capabilities", "", 200).Body.String(), "auth.wechat_mp") {
		t.Fatal("missing capability")
	}
	member := web.login("member")
	web.do("POST", "auth/wechat/bind-code", "", 403)
	web.do("POST", "auth/consents", defaultConsentsBody, 200)
	login := func(code, bind string, status int) string {
		body := fmt.Sprintf(`{"code":%q}`, code)
		if bind != "" {
			body = fmt.Sprintf(`{"code":%q,"bind_code":%q}`, code, bind)
		}
		w := web.do("POST", "auth/wechat/login", body, status)
		if status != 200 {
			return ""
		}
		if strings.Contains(w.Body.String(), "discard") {
			t.Fatal("session key leaked")
		}
		return decode[appcore.Principal](t, mobileClient(t, a, decode[auth.TokenPair](t, w)).do("GET", "auth/session", "", 200)).ID
	}
	login("bad", "", 401)
	uid := login("new", "", 200)
	if _, err := owner.Exec(t.Context(), `INSERT INTO platform.policies(scope_school,key,value,revision,updated_by) VALUES ('','site.registration_enabled','false',1,$1)`, member.ID); err != nil {
		t.Fatal(err)
	}
	if login("new", "", 200) != uid || uid == member.ID {
		t.Fatal("identity mapping")
	}
	login("closed", "", 403)
	bind := decode[identity.WechatBindCode](t, web.do("POST", "auth/wechat/bind-code", "", 200))
	login("new", bind.BindCode, 409)
	if login("existing", bind.BindCode, 200) != member.ID || login("existing", "", 200) != member.ID {
		t.Fatal("bind")
	}
	login("reused", bind.BindCode, 401)
	if _, err := owner.Exec(t.Context(), `UPDATE identity.users SET status='closing',closure_effective_at=now()+interval '1 day' WHERE id=$1`, member.ID); err != nil {
		t.Fatal(err)
	}
	web.do("POST", "auth/wechat/bind-code", "", 403)
	if _, err := owner.Exec(t.Context(), `UPDATE identity.users SET closure_effective_at=now() WHERE id=$1`, member.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := a.FinalizeExpiredClosures(t.Context()); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	var left int
	if err := owner.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM identity.sessions WHERE user_id=$1 AND revoked_at IS NULL)+(SELECT count(*) FROM identity.auth_exchange_codes WHERE user_id=$1)`, member.ID).Scan(&left); err != nil || left != 0 {
		t.Fatal(left, err)
	}
}
