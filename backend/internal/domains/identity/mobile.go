package identity

import (
	"context"
	"crypto/rand"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/oauth2"
)

type MobileLogin struct {
	StepUp      bool   `query:"reauthenticate"`
	RedirectURI string `query:"redirect_uri" required:"true" minLength:"1" maxLength:"1024"`
	ClientKind  string `query:"client_kind" default:"native" enum:"native,miniprogram"`
	Challenge   string `query:"code_challenge" required:"true" pattern:"^[A-Za-z0-9_-]{43}$"`
	Method      string `query:"code_challenge_method" default:"S256" enum:"S256"`
	State       string `query:"state" required:"true" minLength:"1" maxLength:"256"`
}

func (a *routes) allowedRedirect(raw string) bool {
	return raw != "" && slices.Contains(strings.Split(a.Config().MobileRedirectURIs, ","), raw)
}

func (a *routes) mobileLogin(_ context.Context, in *MobileLogin) (*redirect, error) {
	if !a.allowedRedirect(in.RedirectURI) || strings.TrimSpace(in.State) == "" || in.Method != "S256" {
		return nil, appcore.Invalid()
	}
	location, cookie, err := a.createOIDCFlow("/", in)
	if err != nil {
		return nil, err
	}
	return &redirect{Location: location, SetCookie: []http.Cookie{cookie}}, nil
}

func issueCode(ctx context.Context, tx pgx.Tx, params sqlc.IssueExchangeCodeParams, policy appcore.UserWritePolicy) (string, error) {
	if err := appcore.LockUserInTx(ctx, tx, params.Uid, policy); err != nil {
		return "", err
	}
	code := rand.Text()
	params.CodeHash = auth.Digest(code)
	return code, sqlc.New(tx).IssueExchangeCode(ctx, params)
}

func consumeCode(ctx context.Context, q *sqlc.Queries, params sqlc.ConsumeExchangeCodeParams) (string, error) {
	uid, err := q.LockExchangeOwner(ctx, sqlc.LockExchangeOwnerParams{CodeHash: params.CodeHash, Purpose: params.Purpose})
	if err != nil {
		return "", appcore.TokenError(err)
	}
	n, err := q.ConsumeExchangeCode(ctx, params)
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", appcore.TokenError(auth.ErrInvalidCredentials)
	}
	return uid, nil
}

func (a *routes) mobileRedirect(ctx context.Context, tx pgx.Tx, uid string, grant pgtype.UUID, m *MobileLogin) (string, error) {
	if !a.allowedRedirect(m.RedirectURI) {
		return "", appcore.Invalid()
	}
	u, err := url.Parse(m.RedirectURI)
	if err != nil {
		return "", appcore.Invalid()
	}
	code, err := issueCode(ctx, tx, sqlc.IssueExchangeCodeParams{Uid: uid, GrantRef: grant, Purpose: "oidc_mobile", ClientKind: m.ClientKind, RedirectUri: m.RedirectURI, CodeChallenge: m.Challenge}, appcore.UserAllowClosing)
	if err != nil {
		return "", err
	}
	query := u.Query()
	query.Set("state", m.State)
	query.Set("code", code)
	u.RawQuery = query.Encode()
	return u.String(), nil
}

type exchangeInput struct {
	Body struct {
		auth.Device
		Code        string `json:"code" minLength:"1" maxLength:"256"`
		RedirectURI string `json:"redirect_uri" minLength:"1" maxLength:"1024"`
		Verifier    string `json:"code_verifier" minLength:"43" maxLength:"128"`
	}
}

var validVerifier = regexp.MustCompile(`^[a-zA-Z0-9._~-]+$`)

func (a *routes) exchange(ctx context.Context, in *exchangeInput) (*output[auth.TokenPair], error) {
	b := in.Body
	if !a.allowedRedirect(b.RedirectURI) || !validVerifier.MatchString(b.Verifier) {
		return nil, appcore.Invalid()
	}
	var pair auth.TokenPair
	err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		uid, err := consumeCode(ctx, q, sqlc.ConsumeExchangeCodeParams{Purpose: "oidc_mobile", CodeHash: auth.Digest(b.Code), ClientKind: b.ClientKind, RedirectUri: b.RedirectURI, CodeChallenge: oauth2.S256ChallengeFromVerifier(b.Verifier)})
		if err != nil {
			return err
		}
		svc := a.SessionService(q)
		svc.Grant, err = q.ExchangeGrant(ctx, auth.Digest(b.Code))
		if err != nil {
			return err
		}
		pair, err = svc.Bearer(ctx, uid, b.Device, pgtype.UUID{})
		return err
	})
	return &output[auth.TokenPair]{pair}, appcore.TokenError(err)
}
