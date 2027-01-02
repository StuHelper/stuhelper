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
	RequirePrompt                          bool
	OnRefresh                              func(string) bool
	OnLogout                               func()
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
			"userinfo_endpoint": srv.URL + "/userinfo", "end_session_endpoint": srv.URL + "/logout", "token_endpoint": srv.URL + "/token", "jwks_uri": srv.URL + "/keys",
			"response_types_supported": []string{"code"}, "subject_types_supported": []string{"public"},
			"scopes_supported": []string{"openid", "profile", "offline_access"}, "code_challenge_methods_supported": []string{"S256"},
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
	var codes, subjects, refresh sync.Map
	mux.HandleFunc("POST /logout", func(w http.ResponseWriter, r *http.Request) {
		if r.PostFormValue("id_token_hint") == "" || r.PostFormValue("client_id") != c.ClientID {
			w.WriteHeader(400)
			return
		}
		if c.OnLogout != nil {
			c.OnLogout()
		}
		send(w, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /userinfo", func(w http.ResponseWriter, r *http.Request) {
		sub, _ := subjects.Load(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		send(w, map[string]any{"sub": sub})
	})
	mux.HandleFunc("GET /authorize", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("client_id") != c.ClientID || q.Get("scope") != "openid profile offline_access" || q.Get("redirect_uri") != c.RedirectURL ||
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
		if r.PostFormValue("grant_type") == "refresh_token" {
			previous := r.PostFormValue("refresh_token")
			sub, ok := refresh.LoadAndDelete(previous)
			if !ok {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(400)
				send(w, map[string]string{"error": "invalid_grant"})
				return
			}
			access, next := rand.Text(), rand.Text()
			subjects.Store(access, sub)
			refresh.Store(next, sub)
			idToken, err := jwt.Signed(signer).Claims(map[string]any{"iss": srv.URL, "sub": sub, "aud": id, "exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Unix()}).Serialize()
			if err != nil {
				w.WriteHeader(500)
				return
			}
			if c.OnRefresh != nil && !c.OnRefresh(previous) {
				idToken = "not-verified"
			}
			send(w, map[string]any{"token_type": "Bearer", "access_token": access, "refresh_token": next, "id_token": idToken, "expires_in": 60})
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
			"auth_time": time.Now().Unix(), "iss": srv.URL, "sub": c.Subject, "aud": id, "nonce": value.(url.Values).Get("nonce"),
			"exp": time.Now().Add(time.Minute).Unix(), "iat": time.Now().Unix(),
			"preferred_username": "alice_stu", "name": "Alice Student", "picture": "https://example.org/alice.png",
		}
		q := value.(url.Values)
		if c.RequirePrompt && (q.Get("prompt") != "login" || q.Get("max_age") != "0") {
			delete(claims, "auth_time")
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
			if c.Report != nil {
				c.Report("invalid OIDC request", r.URL.Path)
			}
			http.Error(w, "signing failed", http.StatusInternalServerError)
			return
		}
		if q.Get("test") == "signature" {
			raw = raw[:strings.LastIndex(raw, ".")+1] + "AAAA"
		}
		access := rand.Text()
		subjects.Store(access, claims["sub"])
		offline := rand.Text()
		refresh.Store(offline, claims["sub"])
		send(w, map[string]any{"token_type": "Bearer", "refresh_token": offline, "access_token": access, "expires_in": 60, "id_token": raw})
	})
	return srv, nil
}
