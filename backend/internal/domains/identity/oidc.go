package identity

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
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/oauth2"
)

var validUsername = regexp.MustCompile(`^[a-z][a-z0-9_]{2,31}$`)

type OIDCProfile struct {
	PreferredUsername string `json:"preferred_username"`
	Name              string `json:"name"`
	Nickname          string `json:"nickname"`
	Picture           string `json:"picture"`
}

type oidcClient struct {
	oauth    oauth2.Config
	verifier *oidc.IDTokenVerifier
	codec    appcore.Codec[loginState]
}

type loginState struct {
	State, Nonce, Verifier, ReturnTo string
	Expires                          int64
	Mobile                           *MobileLogin
}

func (a *routes) configureOIDC() error {
	c := a.Config()
	if c.OIDCIssuer == "" {
		return nil
	}
	if err := c.ValidateOIDC(); err != nil {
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
		codec:    appcore.Codec[loginState]{Key: []byte(c.CursorKey), Scope: "oidc-login", MaxBytes: 2500},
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

type oidcStartInput struct {
	Body struct {
		ReturnTo string `json:"return_to,omitempty" maxLength:"1024"`
	}
}

type oidcStartOutput struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
	Body      struct {
		AuthorizationURL string `json:"authorization_url"`
	}
}

func (a *routes) oidcRoutes() {
	policy := appcore.RoutePolicy{Auth: appcore.Public, Cache: appcore.CacheNoStore, Guard: appcore.Protected, Consent: appcore.Exempt}
	mobile := op("GET", "/api/v1/auth/oidc/mobile/login", "oidcMobileLogin")
	mobile.DefaultStatus = http.StatusFound
	appcore.Register(a.API, mobile, policy, a.mobileLogin)
	policy.AllowNoOrigin = true
	appcore.Register(a.API, op("POST", "/api/v1/auth/tokens/exchange", "exchangeAuthCode"), policy, a.exchange)
	policy.AllowNoOrigin = false
	login := op("GET", "/api/v1/auth/oidc/login", "oidcLogin")
	login.DefaultStatus = http.StatusFound
	appcore.Register(a.API, login, policy, a.beginOIDC)
	appcore.Register(a.API, op("POST", "/api/v1/auth/oidc/start", "startOIDC"), policy, a.startOIDC)
	callback := op("GET", "/api/v1/auth/oidc/callback", "oidcCallback")
	callback.DefaultStatus = http.StatusFound
	appcore.Register(a.API, callback, policy, a.finishOIDC)
}

func returnPath(path string) string {
	u, err := url.Parse(path)
	if err != nil || !strings.HasPrefix(path, "/") || u.Host != "" || strings.HasPrefix(u.Path, "//") ||
		strings.ContainsAny(u.Path, "\\\r\n\t") || strings.ContainsAny(path, "\r\n\t") {
		return "/"
	}
	return path
}

func (a *routes) stateCookie(value string) http.Cookie {
	secure, _ := a.Config().SecureOrigins()
	age := 300
	if value == "" {
		age = -1
	}
	return http.Cookie{Name: "stuhelper_oidc", Path: "/api/v1/auth/oidc", Value: value, MaxAge: age, Secure: secure, HttpOnly: true, SameSite: http.SameSiteLaxMode}
}

func (a *routes) createOIDCFlow(rawReturnTo string, mobile *MobileLogin) (string, http.Cookie, error) {
	if a.oidc == nil {
		return "", http.Cookie{}, appcore.NotFound()
	}
	flow := loginState{State: rand.Text(), Nonce: rand.Text(), Verifier: oauth2.GenerateVerifier(),
		Mobile: mobile, ReturnTo: returnPath(rawReturnTo), Expires: time.Now().Add(5 * time.Minute).Unix()}
	signed, err := a.oidc.codec.Encode(flow)
	if err != nil {
		return "", http.Cookie{}, err
	}
	location := a.oidc.oauth.AuthCodeURL(flow.State, oidc.Nonce(flow.Nonce), oauth2.S256ChallengeOption(flow.Verifier))
	return location, a.stateCookie(signed), nil
}

func (a *routes) beginOIDC(_ context.Context, in *oidcLoginInput) (*redirect, error) {
	location, cookie, err := a.createOIDCFlow(in.ReturnTo, nil)
	if err != nil {
		return nil, err
	}
	return &redirect{Location: location, SetCookie: []http.Cookie{cookie}}, nil
}

func (a *routes) startOIDC(_ context.Context, in *oidcStartInput) (*oidcStartOutput, error) {
	location, cookie, err := a.createOIDCFlow(in.Body.ReturnTo, nil)
	if err != nil {
		return nil, err
	}
	out := &oidcStartOutput{SetCookie: []http.Cookie{cookie}}
	out.Body.AuthorizationURL = location
	return out, nil
}

func (a *routes) clearOIDCCookie(err error) error {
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

func normalizeDisplayName(claims OIDCProfile, fallback string) string {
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

func InsertOIDCUser(ctx context.Context, tx pgx.Tx, q *sqlc.Queries, issuer, subject string, claims OIDCProfile) (pgtype.UUID, error) {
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
		sp, err := tx.Begin(ctx)
		if err != nil {
			return pgtype.UUID{}, err
		}
		id, err := q.WithTx(sp).RegisterIdentity(ctx, sqlc.RegisterIdentityParams{Username: candidate, Issuer: issuer, Subject: subject})
		if err == nil {
			_, err = applyProfileChange(ctx, sp, sqlc.UpdateProfileParams{Uid: id.String()}, ProfileCandidate{ExpectedRevision: 1, DisplayName: &display, AvatarURL: &avatar}, true, 0)
			if err == nil {
				return id, sp.Commit(ctx)
			}
		}
		if rbErr := sp.Rollback(ctx); rbErr != nil {
			return pgtype.UUID{}, errors.Join(err, rbErr)
		}
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23505" || pgErr.ConstraintName != "users_username_key" || i == len(candidates)-1 {
			return pgtype.UUID{}, err
		}
	}
	return pgtype.UUID{}, appcore.Conflict()
}

func (a *routes) finishOIDC(ctx context.Context, in *callbackInput) (*redirect, error) {
	if a.oidc == nil {
		return nil, appcore.NotFound()
	}
	flow, err := a.oidc.codec.Decode(in.Cookie)
	if err != nil || flow.Expires <= time.Now().Unix() || flow.State != in.State || in.Code == "" {
		return nil, a.clearOIDCCookie(appcore.Forbidden())
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	token, err := a.oidc.oauth.Exchange(ctx, in.Code, oauth2.VerifierOption(flow.Verifier))
	if err != nil {
		var providerError *oauth2.RetrieveError
		if errors.As(err, &providerError) && providerError.ErrorCode == "invalid_grant" {
			return nil, a.clearOIDCCookie(appcore.Forbidden())
		}
		return nil, a.clearOIDCCookie(appcore.TransientError(ctx, "OIDC exchange", err))
	}
	rawID, _ := token.Extra("id_token").(string)
	id, err := a.oidc.verifier.Verify(ctx, rawID)
	if err != nil {
		if isTransientOIDCError(err) || ctx.Err() != nil {
			return nil, a.clearOIDCCookie(appcore.TransientError(ctx, "OIDC verify", err))
		}
		return nil, a.clearOIDCCookie(appcore.Forbidden())
	}
	if id.Nonce != flow.Nonce || id.Subject == "" {
		return nil, a.clearOIDCCookie(appcore.Forbidden())
	}
	var claims OIDCProfile
	_ = id.Claims(&claims)
	enabled, err := appcore.GlobalPolicy(ctx, a.Store(), appcore.Registration)
	if err != nil {
		return nil, a.clearOIDCCookie(err)
	}
	var sessionToken, csrf, location string
	err = pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		identity, err := q.FindIdentity(ctx, sqlc.FindIdentityParams{Issuer: id.Issuer, Subject: id.Subject})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			if !enabled {
				return appcore.Forbidden()
			}
			identity.ID, err = InsertOIDCUser(ctx, tx, q, id.Issuer, id.Subject, claims)
			if err != nil {
				return err
			}
		case err != nil:
			return err
		case !identity.Enabled.Bool:
			return appcore.Forbidden()
		}
		if flow.Mobile != nil {
			location, err = a.mobileRedirect(ctx, tx, identity.ID.String(), flow.Mobile)
			return err
		}
		sessionToken, csrf, err = (auth.Service{Q: q}).Start(ctx, identity.ID)
		if errors.Is(err, auth.ErrInvalidCredentials) {
			return appcore.Forbidden()
		}
		return err
	})
	if err != nil {
		return nil, a.clearOIDCCookie(appcore.ResourceError(err))
	}
	if flow.Mobile != nil {
		return &redirect{Location: location, SetCookie: []http.Cookie{a.stateCookie("")}}, nil
	}
	cookies := a.Cookies(sessionToken, csrf)
	return &redirect{Location: flow.ReturnTo, SetCookie: append(cookies.SetCookie, a.stateCookie(""))}, nil
}
