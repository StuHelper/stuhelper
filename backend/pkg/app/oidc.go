package app

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"
)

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
	if c.OIDCIssuer == "" {
		return nil
	}
	if c.OIDCClientID == "" || c.OIDCRedirectURL == "" || len(c.CursorKey) < 32 {
		return errors.New("OIDC requires client ID, redirect URL and 32-byte cursor key")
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
			Endpoint: provider.Endpoint(), Scopes: []string{oidc.ScopeOpenID}},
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

func (a *API) finishOIDC(ctx context.Context, in *callbackInput) (*redirect, error) {
	if a.oidc == nil {
		return nil, notFound()
	}
	flow, err := a.oidc.codec.Decode(in.Cookie)
	if err != nil || flow.Expires <= time.Now().Unix() || flow.State != in.State || in.Code == "" {
		return nil, forbidden()
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	token, err := a.oidc.oauth.Exchange(ctx, in.Code, oauth2.VerifierOption(flow.Verifier))
	if err != nil {
		var providerError *oauth2.RetrieveError
		if errors.As(err, &providerError) && providerError.ErrorCode == "invalid_grant" {
			return nil, forbidden()
		}
		return nil, serverError(503, "OIDC exchange", err)
	}
	rawID, _ := token.Extra("id_token").(string)
	id, err := a.oidc.verifier.Verify(ctx, rawID)
	if err != nil || id.Nonce != flow.Nonce || id.Subject == "" {
		return nil, forbidden()
	}
	enabled, err := globalPolicy(ctx, a.store, registration)
	if err != nil {
		return nil, err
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
			name := "u_" + strings.ToLower(rand.Text())
			identity.ID, err = q.RegisterIdentity(ctx, sqlc.RegisterIdentityParams{Username: name, DisplayName: name, Issuer: id.Issuer, Subject: id.Subject})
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
		return nil, resourceError(err)
	}
	cookies := a.cookies(sessionToken, csrf)
	return &redirect{Location: flow.ReturnTo, SetCookie: append(cookies.SetCookie, a.stateCookie(""))}, nil
}
