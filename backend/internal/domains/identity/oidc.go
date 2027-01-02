package identity

import (
	"context"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"github.com/google/uuid"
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
	AuthTime          int64  `json:"auth_time"`
	PreferredUsername string `json:"preferred_username"`
	Name              string `json:"name"`
	Nickname          string `json:"nickname"`
	Picture           string `json:"picture"`
}

type oidcClient struct {
	http     *http.Client
	box      cipher.AEAD
	provider *oidc.Provider
	logout   string
	slots    chan struct{}
	oauth    oauth2.Config
	verifier *oidc.IDTokenVerifier
	codec    appcore.Codec[loginState]
}

type loginState struct {
	Session, Grant                   string
	Started                          int64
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
	tr, err := newTransport(ctx, c.OIDCIssuer, c.UpstreamCandidates)
	if err != nil {
		return err
	}
	a.RegisterProviderRoute(func() int { tr.mu.Lock(); defer tr.mu.Unlock(); return tr.current })
	client := &http.Client{Transport: tr, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	ctx = oidc.ClientContext(ctx, client)
	box, err := sessionCipher(c.CursorKey)
	if err != nil {
		return err
	}
	provider, err := oidc.NewProvider(ctx, c.OIDCIssuer)
	if err != nil {
		return err
	}
	var metadata struct {
		End string `json:"end_session_endpoint"`
	}
	if err = provider.Claims(&metadata); err != nil {
		return err
	}
	endpoint := provider.Endpoint()
	endpoint.AuthStyle = oauth2.AuthStyleInHeader
	a.oidc = &oidcClient{http: client, box: box, provider: provider, logout: metadata.End, slots: make(chan struct{}, 32),
		oauth: oauth2.Config{ClientID: c.OIDCClientID, ClientSecret: c.OIDCClientSecret, RedirectURL: c.OIDCRedirectURL,
			Endpoint: endpoint, Scopes: []string{oidc.ScopeOpenID, "profile", "offline_access"}},
		verifier: provider.VerifierContext(context.WithoutCancel(ctx), &oidc.Config{ClientID: c.OIDCClientID}),
		codec:    appcore.Codec[loginState]{Key: []byte(c.CursorKey), Scope: "oidc-login", MaxBytes: 2500},
	}
	a.SetSessionProvider(a)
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
	SessionCookie string `cookie:"stuhelper_session"`
	State         string `query:"state"`
	Code          string `query:"code"`
	Cookie        string `cookie:"stuhelper_oidc"`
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
	reauth := op("GET", "/api/v1/auth/phone/reauthenticate", "reauthenticatePhone")
	reauth.DefaultStatus = http.StatusFound
	appcore.Register(a.API, reauth, appcore.RoutePolicy{Auth: appcore.Member, Cache: appcore.CacheNoStore, Guard: appcore.None, Consent: appcore.Required}, a.stepUp)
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

func (a *routes) createOIDCFlow(rawReturnTo string, mobile *MobileLogin, recent ...*appcore.Session) (string, http.Cookie, error) {
	if a.oidc == nil {
		return "", http.Cookie{}, appcore.NotFound()
	}
	flow := loginState{State: rand.Text(), Nonce: rand.Text(), Verifier: oauth2.GenerateVerifier(),
		Mobile: mobile, ReturnTo: returnPath(rawReturnTo), Expires: time.Now().Add(5 * time.Minute).Unix()}
	opts := []oauth2.AuthCodeOption{oidc.Nonce(flow.Nonce), oauth2.S256ChallengeOption(flow.Verifier)}
	if len(recent) > 0 {
		flow.Session = recent[0].SessionID()
		flow.Grant = recent[0].GrantID()
	}
	if len(recent) > 0 || mobile != nil && mobile.StepUp {
		flow.Started = time.Now().Unix()
		opts = append(opts, oauth2.SetAuthURLParam("prompt", "login"), oauth2.SetAuthURLParam("max_age", "0"))
	}
	signed, err := a.oidc.codec.Encode(flow)
	if err != nil {
		return "", http.Cookie{}, err
	}
	location := a.oidc.oauth.AuthCodeURL(flow.State, opts...)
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
			_, err = applyProfileChange(ctx, sp, sqlc.UpdateProfileParams{Uid: id.String()}, ProfileCandidate{ExpectedRevision: 1, DisplayName: &display, AvatarURL: &avatar}, true)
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
	ctx = oidc.ClientContext(ctx, a.oidc.http)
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
	if err := id.Claims(&claims); err != nil || id.AccessTokenHash != "" && id.VerifyAccessToken(token.AccessToken) != nil {
		return nil, a.clearOIDCCookie(appcore.Forbidden())
	}
	if token.RefreshToken == "" {
		return nil, a.clearOIDCCookie(appcore.NewError(503, "internal", "Offline authorization required"))
	}
	if flow.Started > 0 && (claims.AuthTime < flow.Started || claims.AuthTime > time.Now().Unix()) {
		return nil, a.clearOIDCCookie(appcore.NewError(401, "unauthorized", "Fresh authentication required"))
	}
	var confirmed pgtype.Timestamptz
	key := sqlc.LockSubjectParams{Issuer: id.Issuer, Subject: id.Subject}
	digest := auth.Digest(flow.State)
	err = pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		if err := q.LockSubject(ctx, key); err != nil {
			return err
		}
		var e error
		confirmed, e = q.StartIntent(ctx, sqlc.StartIntentParams{Issuer: id.Issuer, Subject: id.Subject, FlowHash: digest, ProviderName: claims.PreferredUsername})
		return e
	})
	if err == nil {
		err = a.checkUser(ctx, id.Subject, token)
	}
	if err != nil {
		if errors.Is(err, auth.ErrInvalidCredentials) {
			return nil, a.clearOIDCCookie(appcore.TokenError(err))
		}
		return nil, a.clearOIDCCookie(appcore.NewError(503, "internal", "Identity verification unavailable"))
	}
	var absolute pgtype.Timestamptz
	enabled, err := appcore.GlobalPolicy(ctx, a.Store(), appcore.Registration)
	if err != nil {
		return nil, a.clearOIDCCookie(err)
	}
	var sessionToken, csrf, location string
	err = pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		if err := q.LockSubject(ctx, key); err != nil {
			return err
		}
		n, err := q.FinishIntent(ctx, sqlc.FinishIntentParams{Issuer: id.Issuer, Subject: id.Subject, FlowHash: digest})
		if err != nil {
			return err
		}
		if n != 1 {
			return appcore.TokenError(auth.ErrInvalidCredentials)
		}
		identity, err := q.FindIdentity(ctx, sqlc.FindIdentityParams{Issuer: id.Issuer, Subject: id.Subject})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			if flow.Session != "" {
				return appcore.TokenError(auth.ErrInvalidCredentials)
			}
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
		uid := identity.ID.String()
		if err = appcore.LockUserInTx(ctx, tx, uid, appcore.UserAllowClosing); err != nil {
			return err
		}
		grant := pgtype.UUID{Bytes: uuid.Must(uuid.NewV7()), Valid: true}
		gid := grant.String()
		if flow.Session != "" {
			gid = flow.Grant
		}
		enc, err := a.oidc.seal(gid, uid, upstreamTokens{token.RefreshToken, rawID, token.AccessToken})
		if err != nil {
			return err
		}
		var proof pgtype.Timestamptz
		if claims.AuthTime > 0 && claims.AuthTime <= time.Now().Unix() {
			proof = pgtype.Timestamptz{Time: time.Unix(claims.AuthTime, 0), Valid: true}
		}
		if flow.Session != "" {
			n, err = q.StepUpGrant(ctx, sqlc.StepUpGrantParams{UserID: identity.ID, Gid: gid, Sid: flow.Session, CookieHash: auth.Digest(in.SessionCookie), Issuer: id.Issuer, Subject: id.Subject, PhoneAuthAt: proof, UpstreamConfirmedAt: confirmed, UpstreamTokensEnc: enc})
			if err == nil && n != 1 {
				return appcore.TokenError(auth.ErrInvalidCredentials)
			}
			return err
		}
		svc := a.SessionService(q)
		svc.Grant = grant
		absolute, err = q.NewProviderGrant(ctx, sqlc.NewProviderGrantParams{GrantID: grant, UserID: identity.ID, Issuer: id.Issuer, Subject: id.Subject, ProviderName: claims.PreferredUsername, UpstreamConfirmedAt: confirmed, PhoneAuthAt: proof, UpstreamTokensEnc: enc, IdleUs: svc.IdleUs, AbsoluteUs: svc.AbsoluteUs})
		if err != nil {
			return err
		}
		if flow.Mobile != nil {
			location, err = a.mobileRedirect(ctx, tx, uid, grant, flow.Mobile)
			return err
		}
		sessionToken, csrf, err = svc.Start(ctx, identity.ID)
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
	if flow.Session != "" {
		return &redirect{Location: flow.ReturnTo, SetCookie: []http.Cookie{a.stateCookie("")}}, nil
	}
	cookies := a.Cookies(sessionToken, csrf, absolute.Time)
	return &redirect{Location: flow.ReturnTo, SetCookie: append(cookies.SetCookie, a.stateCookie(""))}, nil
}
