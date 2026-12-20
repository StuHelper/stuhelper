package app

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/oauth2"
)

var validUsername = regexp.MustCompile(`^[a-z][a-z0-9_]{2,31}$`)

type oidcProfile struct {
	PreferredUsername string `json:"preferred_username"`
	Name              string `json:"name"`
	Nickname          string `json:"nickname"`
	Picture           string `json:"picture"`
}

type oidcClient struct {
	oauth    oauth2.Config
	verifier *oidc.IDTokenVerifier
	codec    Codec[loginState]
}

type loginState struct {
	State, Nonce, Verifier, ReturnTo string
	Expires                          int64
}

func (c Config) validateOIDC() error {
	if c.OIDCIssuer == "" && c.OIDCClientID == "" && c.OIDCClientSecret == "" && c.OIDCRedirectURL == "" {
		return nil
	}
	if c.OIDCIssuer == "" || c.OIDCClientID == "" || c.OIDCRedirectURL == "" || len(c.CursorKey) < 32 {
		return errors.New("OIDC requires issuer, client ID, redirect URL and 32-byte cursor key")
	}
	for _, rawURL := range []string{c.OIDCIssuer, c.OIDCRedirectURL} {
		u, err := url.Parse(rawURL)
		if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
			return errors.New("invalid OIDC URL")
		}
		if u.Scheme != "https" && (!localHost(u.Hostname()) || u.Scheme != "http") {
			return errors.New("non-local OIDC URLs require HTTPS")
		}
	}
	return nil
}

func (a *API) configureOIDC() error {
	c := a.cfg
	if c.OIDCIssuer == "" {
		return nil
	}
	if err := c.validateOIDC(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	provider, err := oidc.NewProvider(ctx, c.OIDCIssuer)
	if err != nil {
		return err
	}
	a.oidc = &oidcClient{
		oauth: oauth2.Config{ClientID: c.OIDCClientID, ClientSecret: c.OIDCClientSecret, RedirectURL: c.OIDCRedirectURL,
			Endpoint: provider.Endpoint(), Scopes: []string{oidc.ScopeOpenID, "profile"}},
		verifier: provider.Verifier(&oidc.Config{ClientID: c.OIDCClientID}),
		codec:    Codec[loginState]{Key: []byte(c.CursorKey), Scope: "oidc-login", MaxBytes: 2500},
	}
	return nil
}

type redirect struct {
	Location  string        `header:"Location"`
	SetCookie []http.Cookie `header:"Set-Cookie"`
}

type oidcLoginInput struct {
	ReturnTo string `query:"return_to" maxLength:"1024"`
}

type callbackInput struct {
	State  string `query:"state"`
	Code   string `query:"code"`
	Cookie string `cookie:"stuhelper_oidc"`
}

func (a *API) oidcRoutes() {
	policy := RoutePolicy{Auth: Public, Cache: CacheNoStore, Guard: Protected, Consent: Exempt}
	login := op("GET", "/api/v1/auth/oidc/login", "oidcLogin")
	login.DefaultStatus = http.StatusFound
	Register(a, login, policy, a.beginOIDC)
	callback := op("GET", "/api/v1/auth/oidc/callback", "oidcCallback")
	callback.DefaultStatus = http.StatusFound
	Register(a, callback, policy, a.finishOIDC)
}

func returnPath(path string) string {
	u, err := url.Parse(path)
	if err != nil || !strings.HasPrefix(path, "/") || u.Host != "" || strings.HasPrefix(u.Path, "//") ||
		strings.ContainsAny(u.Path, "\\\r\n\t") || strings.ContainsAny(path, "\r\n\t") {
		return "/"
	}
	return path
}

func (a *API) stateCookie(value string) http.Cookie {
	secure, _ := a.cfg.origins()
	age := 300
	if value == "" {
		age = -1
	}
	return http.Cookie{Name: "stuhelper_oidc", Path: "/api/v1/auth/oidc", Value: value, MaxAge: age, Secure: secure, HttpOnly: true, SameSite: http.SameSiteLaxMode}
}

func (a *API) beginOIDC(_ context.Context, in *oidcLoginInput) (*redirect, error) {
	if a.oidc == nil {
		return nil, notFound()
	}
	flow := loginState{State: rand.Text(), Nonce: rand.Text(), Verifier: oauth2.GenerateVerifier(),
		ReturnTo: returnPath(in.ReturnTo), Expires: time.Now().Add(5 * time.Minute).Unix()}
	signed, err := a.oidc.codec.Encode(flow)
	if err != nil {
		return nil, err
	}
	location := a.oidc.oauth.AuthCodeURL(flow.State, oidc.Nonce(flow.Nonce), oauth2.S256ChallengeOption(flow.Verifier))
	return &redirect{Location: location, SetCookie: []http.Cookie{a.stateCookie(signed)}}, nil
}

func (a *API) clearOIDCCookie(err error) error {
	cookie := a.stateCookie("")
	return huma.ErrorWithHeaders(err, http.Header{"Set-Cookie": {cookie.String()}})
}

func isTransientOIDCError(err error) bool {
	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || errors.As(err, &netErr) {
		return true
	}
	return strings.Contains(err.Error(), "fetching keys")
}

func normalizeUsername(raw string) string {
	name := strings.ToLower(strings.TrimSpace(raw))
	if !reservedUsername(name) && validUsername.MatchString(name) {
		return name
	}
	return ""
}

func normalizeDisplayName(claims oidcProfile, fallback string) string {
	for _, raw := range []string{claims.Name, claims.Nickname, claims.PreferredUsername, fallback} {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		runes := []rune(name)
		if len(runes) > 80 {
			return string(runes[:80])
		}
		return name
	}
	return fallback
}

func safeAvatarURL(raw string) string {
	pic := strings.TrimSpace(raw)
	if len(pic) <= 1024 && strings.HasPrefix(pic, "https://") && !strings.ContainsAny(pic, " \t\r\n") {
		return pic
	}
	return ""
}

func insertOIDCUser(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, issuer, subject string, claims oidcProfile) (pgtype.UUID, error) {
	candidates := make([]string, 0, 4)
	if preferred := normalizeUsername(claims.PreferredUsername); preferred != "" {
		candidates = append(candidates, preferred)
	}
	for range 3 {
		candidates = append(candidates, "u_"+strings.ToLower(rand.Text()[:8]))
	}
	avatar := safeAvatarURL(claims.Picture)
	for i, candidate := range candidates {
		display := normalizeDisplayName(claims, candidate)
		if _, err := tx.Exec(ctx, "SAVEPOINT oidc_register"); err != nil {
			return pgtype.UUID{}, err
		}
		id, err := q.RegisterIdentity(ctx, sqlc.RegisterIdentityParams{
			Username: candidate, DisplayName: display, AvatarUrl: avatar, Issuer: issuer, Subject: subject,
		})
		if err == nil {
			_, err = tx.Exec(ctx, "RELEASE SAVEPOINT oidc_register")
			return id, err
		}
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23505" || pgErr.ConstraintName != "users_username_key" || i == len(candidates)-1 {
			return pgtype.UUID{}, err
		}
		if _, rbErr := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT oidc_register"); rbErr != nil {
			return pgtype.UUID{}, rbErr
		}
		if _, relErr := tx.Exec(ctx, "RELEASE SAVEPOINT oidc_register"); relErr != nil {
			return pgtype.UUID{}, relErr
		}
	}
	return pgtype.UUID{}, conflict()
}

func (a *API) finishOIDC(ctx context.Context, in *callbackInput) (*redirect, error) {
	if a.oidc == nil {
		return nil, notFound()
	}
	flow, err := a.oidc.codec.Decode(in.Cookie)
	if err != nil || flow.Expires <= time.Now().Unix() || flow.State != in.State || in.Code == "" {
		return nil, a.clearOIDCCookie(forbidden())
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	token, err := a.oidc.oauth.Exchange(ctx, in.Code, oauth2.VerifierOption(flow.Verifier))
	if err != nil {
		var providerError *oauth2.RetrieveError
		if errors.As(err, &providerError) && providerError.ErrorCode == "invalid_grant" {
			return nil, a.clearOIDCCookie(forbidden())
		}
		return nil, a.clearOIDCCookie(serverError(503, "OIDC exchange", err))
	}
	rawID, _ := token.Extra("id_token").(string)
	id, err := a.oidc.verifier.Verify(ctx, rawID)
	if err != nil {
		if isTransientOIDCError(err) {
			return nil, a.clearOIDCCookie(serverError(503, "OIDC verify", err))
		}
		return nil, a.clearOIDCCookie(forbidden())
	}
	if id.Nonce != flow.Nonce || id.Subject == "" {
		return nil, a.clearOIDCCookie(forbidden())
	}
	var claims oidcProfile
	_ = id.Claims(&claims)
	enabled, err := globalPolicy(ctx, a.store, registration)
	if err != nil {
		return nil, a.clearOIDCCookie(err)
	}
	var sessionToken, csrf string
	err = pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		identity, err := q.FindIdentity(ctx, sqlc.FindIdentityParams{Issuer: id.Issuer, Subject: id.Subject})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			if !enabled {
				return forbidden()
			}
			identity.ID, err = insertOIDCUser(ctx, tx, q, id.Issuer, id.Subject, claims)
			if err != nil {
				return err
			}
		case err != nil:
			return err
		case !identity.Enabled.Bool:
			return forbidden()
		}
		sessionToken, csrf, err = (auth.Service{Q: q}).Start(ctx, identity.ID)
		return err
	})
	if err != nil {
		return nil, a.clearOIDCCookie(resourceError(err))
	}
	cookies := a.cookies(sessionToken, csrf)
	return &redirect{Location: flow.ReturnTo, SetCookie: append(cookies.SetCookie, a.stateCookie(""))}, nil
}
