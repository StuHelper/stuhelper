package identity

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"
)

type upstreamTokens struct{ Refresh, ID, Access string }

func sessionCipher(key string) (cipher.AEAD, error) {
	k, err := hkdf.Key(sha256.New, []byte(key), nil, "stuhelper/session-grant/v1", 32)
	if err != nil {
		return nil, err
	}
	b, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(b)
}
func (o *oidcClient) seal(gid, uid string, v upstreamTokens) ([]byte, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return o.box.Seal(nil, nil, data, []byte(gid+":"+uid)), nil
}
func (o *oidcClient) open(gid, uid string, enc []byte) (upstreamTokens, error) {
	var v upstreamTokens
	data, err := o.box.Open(nil, nil, enc, []byte(gid+":"+uid))
	if err == nil {
		err = json.Unmarshal(data, &v)
	}
	return v, err
}

func (a *routes) ProviderTransport() http.RoundTripper { return a.oidc.http.Transport }

func (a *routes) checkUser(ctx context.Context, subject string, token *oauth2.Token) error {
	if check := a.ProviderFacts(); check != nil {
		ok, err := check(ctx, subject)
		if err != nil {
			return err
		}
		if !ok {
			return auth.ErrInvalidCredentials
		}
		return nil
	}
	info, err := a.oidc.provider.UserInfo(ctx, oauth2.StaticTokenSource(token))
	if err != nil {
		return err
	}
	var flags struct {
		Forbidden bool `json:"isForbidden"`
		Deleted   bool `json:"isDeleted"`
	}
	if err = info.Claims(&flags); err != nil {
		return err
	}
	if info.Subject != subject || flags.Forbidden || flags.Deleted {
		return auth.ErrInvalidCredentials
	}
	return nil
}

func (a *routes) Review(ctx context.Context, g sqlc.ClaimRecheckRow) error {
	o := a.oidc
	select {
	case o.slots <- struct{}{}:
		defer func() { <-o.slots }()
	case <-time.After(2 * time.Second):
		return errors.New("provider busy")
	case <-ctx.Done():
		return ctx.Err()
	}
	ctx = oidc.ClientContext(ctx, o.http)
	gid, uid := g.GrantID.String(), g.UserID.String()
	old, err := o.open(gid, uid, g.UpstreamTokensEnc)
	if err != nil {
		return err
	}
	token, err := o.oauth.TokenSource(ctx, &oauth2.Token{RefreshToken: old.Refresh}).Token()
	if err != nil {
		var e *oauth2.RetrieveError
		if errors.As(err, &e) && e.Response != nil && e.Response.StatusCode >= 400 && e.Response.StatusCode < 500 && (e.ErrorCode == "invalid_grant" || e.ErrorCode == "access_denied") {
			return auth.ErrInvalidCredentials
		}
		return err
	}
	if token.RefreshToken != "" && token.RefreshToken != old.Refresh {
		old.Refresh = token.RefreshToken
		enc, e := o.seal(gid, uid, old)
		if e != nil {
			return e
		}
		n, e := a.Queries().SaveSessionRefresh(ctx, sqlc.SaveSessionRefreshParams{GrantID: g.GrantID, RecheckLeaseOwner: g.RecheckLeaseOwner, UpstreamTokensEnc: enc})
		if e != nil {
			return e
		}
		if n != 1 {
			return pgx.ErrNoRows
		}
	}
	raw, _ := token.Extra("id_token").(string)
	id, err := o.verifier.Verify(ctx, raw)
	if err != nil {
		return err
	}
	if id.Subject != g.Subject {
		return auth.ErrInvalidCredentials
	}
	if id.AccessTokenHash != "" {
		if err = id.VerifyAccessToken(token.AccessToken); err != nil {
			return err
		}
	}
	if err = a.checkUser(ctx, g.Subject, token); err != nil {
		return err
	}
	enc, err := o.seal(gid, uid, upstreamTokens{old.Refresh, raw, token.AccessToken})
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		if err := q.LockSubject(ctx, sqlc.LockSubjectParams{Issuer: g.Issuer, Subject: g.Subject}); err != nil {
			return err
		}
		n, err := q.ConfirmRecheck(ctx, sqlc.ConfirmRecheckParams{GrantID: g.GrantID, RecheckLeaseOwner: g.RecheckLeaseOwner, UpstreamConfirmedAt: g.Started, UpstreamTokensEnc: enc})
		if err == nil && n != 1 {
			return pgx.ErrNoRows
		}
		return err
	})
}

func (a *routes) EndSession(ctx context.Context, h sqlc.LogoutHintRow) {
	o := a.oidc
	if o.logout == "" {
		return
	}
	select {
	case o.slots <- struct{}{}:
		defer func() { <-o.slots }()
	default:
		return
	}
	v, err := o.open(h.GrantID.String(), h.UserID.String(), h.UpstreamTokensEnc)
	if err != nil || v.ID == "" {
		return
	}
	form := url.Values{"client_id": {o.oauth.ClientID}, "id_token_hint": {v.ID}}
	r, err := http.NewRequestWithContext(SelectedRouteOnly(ctx), http.MethodPost, o.logout, strings.NewReader(form.Encode()))
	if err != nil {
		return
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if res, err := o.http.Do(r); err == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
		_ = res.Body.Close()
	}
}

func (a *routes) stepUp(ctx context.Context, in *oidcLoginInput) (*redirect, error) {
	s := appcore.CurrentSession(ctx)
	if s.ClientKind != "web" {
		return nil, appcore.Forbidden()
	}
	loc, cookie, err := a.createOIDCFlow(in.ReturnTo, nil, &s)
	if err != nil {
		return nil, err
	}
	return &redirect{Location: loc, SetCookie: []http.Cookie{cookie}}, nil
}
