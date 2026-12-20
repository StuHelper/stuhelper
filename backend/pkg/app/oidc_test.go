package app

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"golang.org/x/oauth2"
)

const redirectURL = localOrigin + "/api/v1/auth/oidc/callback"

func providerWithOptions(t *testing.T, jwksStatus int) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var codes sync.Map
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	send := func(w http.ResponseWriter, data any) {
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(data); err != nil {
			t.Error(err)
		}
	}
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		send(w, map[string]any{"issuer": srv.URL, "authorization_endpoint": srv.URL + "/authorize",
			"token_endpoint": srv.URL + "/token", "jwks_uri": srv.URL + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"}})
	})
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, _ *http.Request) {
		if jwksStatus != 200 {
			w.WriteHeader(jwksStatus)
			return
		}
		send(w, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("GET /authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("client_id") != "client" || q.Get("scope") != "openid profile" || q.Get("redirect_uri") != redirectURL ||
			q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" ||
			q.Get("nonce") == "" || q.Get("state") == "" {
			t.Error("invalid authorization request")
			w.WriteHeader(400)
			return
		}
		code := rand.Text()
		codes.Store(code, q)
		http.Redirect(w, r, redirectURL+"?code="+code+"&state="+q.Get("state"), http.StatusFound)
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		id, secret, ok := r.BasicAuth()
		value, found := codes.LoadAndDelete(r.FormValue("code"))
		if !ok || id != "client" || secret != "test-only" || !found || r.FormValue("grant_type") != "authorization_code" ||
			r.FormValue("redirect_uri") != redirectURL {
			t.Error("invalid exchange")
			w.WriteHeader(400)
			return
		}
		q := value.(url.Values)
		verifier := r.FormValue("code_verifier")
		if verifier == "" || oauth2.S256ChallengeFromVerifier(verifier) != q.Get("code_challenge") {
			t.Error("bad PKCE")
			w.WriteHeader(400)
			return
		}
		claims := map[string]any{
			"iss": srv.URL, "sub": "external", "aud": id,
			"exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Unix(), "nonce": q.Get("nonce"),
			"preferred_username": "alice_stu", "name": "Alice Student", "picture": "https://example.org/alice.png",
		}
		switch q.Get("test") {
		case "nonce":
			claims["nonce"] = "bad"
		case "audience":
			claims["aud"] = "other"
		case "new":
			claims["sub"] = "another"
		case "collision":
			claims["sub"] = "colliding"
			claims["preferred_username"] = "alice_stu"
			claims["name"] = "Alice Two"
		}
		raw, err := jwt.Signed(signer).Claims(claims).Serialize()
		if err != nil {
			t.Error(err)
			w.WriteHeader(500)
			return
		}
		if q.Get("test") == "signature" {
			raw = raw[:strings.LastIndex(raw, ".")+1] + "AAAA"
		}
		send(w, map[string]string{"token_type": "Bearer", "access_token": "temporary", "id_token": raw})
	})
	return srv.URL
}

func provider(t *testing.T) string {
	return providerWithOptions(t, http.StatusOK)
}

func TestOIDCConfig(t *testing.T) {
	t.Setenv("STUHELPER_OIDC_ISSUER", "https://login.example.org")
	t.Setenv("STUHELPER_OIDC_CLIENT_ID", "client")
	t.Setenv("STUHELPER_OIDC_CLIENT_SECRET", "test-only")
	t.Setenv("STUHELPER_OIDC_REDIRECT_URL", redirectURL)
	c := Env()
	c.CursorKey = rand.Text() + rand.Text()
	if err := c.ValidateOIDC(); err != nil || c.OIDCClientSecret != "test-only" || c.OIDCIssuer == "" {
		t.Fatal("OIDC configuration", err)
	}
	c.OIDCIssuer = "http://login.example.org"
	if c.ValidateOIDC() == nil {
		t.Fatal("insecure issuer")
	}
	// Partial configuration (e.g. missing issuer typo) must fail validation instead of silently disabling OIDC.
	partial := Config{OIDCClientID: "client", CursorKey: c.CursorKey}
	if partial.ValidateOIDC() == nil {
		t.Fatal("partial OIDC config silently passed")
	}
}

func TestOIDC(t *testing.T) {
	issuer := provider(t)
	api, owner := testAPI(t, Config{OIDCIssuer: issuer, OIDCClientID: "client", OIDCClientSecret: "test-only", OIDCRedirectURL: redirectURL})
	c := client{t: t, api: api}
	caps := c.do("GET", "system/capabilities", "", 200).Body.String()
	if !strings.Contains(caps, "auth.oidc") || strings.Contains(caps, "auth.local") {
		t.Fatal(caps)
	}
	browser := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	start := func(mode, path string) string {
		t.Helper()
		w := c.do("GET", "auth/oidc/login?return_to="+url.QueryEscape(path), "", 302)
		c.cookies = w.Result().Cookies()
		if len(c.cookies) != 1 || !c.cookies[0].HttpOnly || c.cookies[0].MaxAge != 300 || c.cookies[0].SameSite != http.SameSiteLaxMode ||
			w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("invalid login cookie")
		}
		location := w.Header().Get("Location")
		if !strings.HasPrefix(location, issuer+"/authorize?") {
			t.Fatal("wrong provider")
		}
		res, err := browser.Get(location + "&test=" + mode)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		if res.StatusCode != 302 {
			t.Fatal("authorization failed")
		}
		return strings.TrimPrefix(res.Header.Get("Location"), localOrigin+"/api/v1/")
	}
	callback := start("", "/")
	if w := c.do("GET", callback+"bad", "", 403); !strings.Contains(w.Header().Get("Set-Cookie"), "Max-Age=0") && !strings.Contains(w.Header().Get("Set-Cookie"), "Max-Age=-1") {
		t.Fatal("expected state cookie cleanup on callback error", w.Header())
	}
	c.cookies[0].Value += "x"
	c.do("GET", callback, "", 403)
	for _, mode := range []string{"nonce", "signature", "audience"} {
		c.do("GET", start(mode, "/"), "", 403)
	}
	login := func(mode, path, want string) Principal {
		t.Helper()
		w := c.do("GET", start(mode, path), "", 302)
		if w.Header().Get("Location") != want || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("callback redirect", w.Header().Get("Location"))
		}
		c.cookies = w.Result().Cookies()
		if len(c.cookies) != 3 || c.cookies[2].MaxAge != -1 {
			t.Fatal("cookie rotation")
		}
		return decode[Principal](t, c.do("GET", "auth/session", "", 200))
	}
	p := login("", "/account?tab=me", "/account?tab=me")
	if p.ID == "" || !p.ConsentRequired || p.IsSuperAdmin || p.Username != "alice_stu" || p.DisplayName != "Alice Student" {
		t.Fatal(p)
	}
	// Username collision on preferred_username falls back to short random u_<8 chars>.
	collided := login("collision", "/admin/", "/admin/")
	if collided.ID == p.ID || !strings.HasPrefix(collided.Username, "u_") || len(collided.Username) != 10 || collided.DisplayName != "Alice Two" {
		t.Fatal("collision fallback failed", collided)
	}
	if _, err := owner.Exec(t.Context(), `INSERT INTO platform.policies(scope_school,key,value,revision,updated_by)
        VALUES ('','site.registration_enabled','false',1,$1)`, p.ID); err != nil {
		t.Fatal(err)
	}
	if login("", "//other.example", "/").ID != p.ID {
		t.Fatal("identity not reused")
	}
	c.do("GET", start("new", "/"), "", 403)
	var valid bool
	err := owner.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM identity.users)=2
        AND (SELECT count(*) FROM identity.sessions)=3
        AND EXISTS(SELECT FROM identity.user_identities i JOIN identity.users u ON u.id=i.user_id
                   WHERE i.issuer=$1 AND i.subject='external' AND u.username='alice_stu'
                   AND u.avatar_url='https://example.org/alice.png' AND u.password_hash IS NULL AND uuid_extract_version(u.id)=7)`, issuer).Scan(&valid)
	if err != nil || !valid {
		t.Fatal("JIT invariant", err)
	}
	for _, bad := range []string{"https://other.example", "///host", "/\\other", "/%2fother", "/a\r\nb"} {
		if returnPath(bad) != "/" {
			t.Fatal("unsafe redirect", bad)
		}
	}

	// Upstream JWKS outage must return 503 (not 403) and clear stuhelper_oidc cookie.
	brokenIssuer := providerWithOptions(t, http.StatusInternalServerError)
	brokenAPI, _ := testAPI(t, Config{OIDCIssuer: brokenIssuer, OIDCClientID: "client", OIDCClientSecret: "test-only", OIDCRedirectURL: redirectURL})
	bc := client{t: t, api: brokenAPI}
	startBroken := bc.do("GET", "auth/oidc/login", "", 302)
	bc.cookies = startBroken.Result().Cookies()
	res, err := browser.Get(startBroken.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	cb := strings.TrimPrefix(res.Header.Get("Location"), localOrigin+"/api/v1/")
	errResp := bc.do("GET", cb, "", 503)
	if !strings.Contains(errResp.Header().Get("Set-Cookie"), "Max-Age=0") && !strings.Contains(errResp.Header().Get("Set-Cookie"), "Max-Age=-1") {
		t.Fatal("expected cookie clear on 503", errResp.Header())
	}
}
