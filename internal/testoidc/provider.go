// Package testoidc serves a loopback RSA/PKCE identity provider for tests.
package testoidc

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"golang.org/x/oauth2"
)

type Config struct {
	ClientID, Secret, RedirectURL, Subject string
	JWKSStatus                             int
	Report                                 func(...any)
}

// The isolated provider has one pre-authenticated synthetic student. The real
// server still performs discovery, code exchange, PKCE and ID token verification.
func Start(c Config) (*httptest.Server, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	srv := httptest.NewServer(mux)
	send := func(w http.ResponseWriter, data any) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		if err := json.NewEncoder(w).Encode(data); err != nil {
			log.Print(err)
		}
	}
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		send(w, map[string]any{"issuer": srv.URL, "authorization_endpoint": srv.URL + "/authorize",
			"token_endpoint": srv.URL + "/token", "jwks_uri": srv.URL + "/keys",
			"response_types_supported": []string{"code"}, "subject_types_supported": []string{"public"},
			"scopes_supported": []string{"openid", "profile"}, "code_challenge_methods_supported": []string{"S256"},
			"token_endpoint_auth_methods_supported": []string{"client_secret_basic"},
			"id_token_signing_alg_values_supported": []string{"RS256"}})
	})
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, _ *http.Request) {
		if c.JWKSStatus != 0 && c.JWKSStatus != http.StatusOK {
			w.WriteHeader(c.JWKSStatus)
			return
		}
		send(w, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, Algorithm: "RS256", Use: "sig"}}})
	})
	var codes sync.Map
	mux.HandleFunc("GET /authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("client_id") != c.ClientID || q.Get("scope") != "openid profile" || q.Get("redirect_uri") != c.RedirectURL ||
			q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" ||
			q.Get("nonce") == "" || q.Get("state") == "" {
			if c.Report != nil {
				c.Report("invalid OIDC request", r.URL.Path)
			}
			http.Error(w, "invalid_request", http.StatusBadRequest)
			return
		}
		code := rand.Text()
		codes.Store(code, q)
		http.Redirect(w, r, c.RedirectURL+"?code="+code+"&state="+url.QueryEscape(q.Get("state")), http.StatusFound)
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		id, pass, ok := r.BasicAuth()
		if !ok || id != c.ClientID || pass != c.Secret {
			if c.Report != nil {
				c.Report("invalid OIDC request", r.URL.Path)
			}
			http.Error(w, "invalid_client", http.StatusUnauthorized)
			return
		}
		value, found := codes.LoadAndDelete(r.PostFormValue("code"))
		verifier := r.PostFormValue("code_verifier")
		if !found || r.PostFormValue("grant_type") != "authorization_code" || r.PostFormValue("redirect_uri") != c.RedirectURL ||
			verifier == "" || oauth2.S256ChallengeFromVerifier(verifier) != value.(url.Values).Get("code_challenge") {
			if c.Report != nil {
				c.Report("invalid OIDC request", r.URL.Path)
			}
			http.Error(w, "invalid_grant", http.StatusBadRequest)
			return
		}
		claims := map[string]any{
			"iss": srv.URL, "sub": c.Subject, "aud": id, "nonce": value.(url.Values).Get("nonce"),
			"exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Unix(),
			"preferred_username": "alice_stu", "name": "Alice Student", "picture": "https://example.org/alice.png",
		}
		q := value.(url.Values)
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
			if c.Report != nil {
				c.Report("invalid OIDC request", r.URL.Path)
			}
			http.Error(w, "signing failed", http.StatusInternalServerError)
			return
		}
		if q.Get("test") == "signature" {
			raw = raw[:strings.LastIndex(raw, ".")+1] + "AAAA"
		}
		send(w, map[string]any{"token_type": "Bearer", "access_token": rand.Text(), "expires_in": 60, "id_token": raw})
	})
	return srv, nil
}
