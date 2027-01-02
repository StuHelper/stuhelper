package appcore

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type tokenLogin struct {
	Body struct {
		CredentialsBody
		auth.Device
	}
}

func (a *API) authenticate(ctx context.Context, login CredentialsBody) (pgtype.UUID, error) {
	if !a.cfg.LocalAuth {
		return pgtype.UUID{}, NotFound()
	}
	release, ok := a.loginLimits.Acquire(requestInfo(ctx).ip, login.Username)
	if !ok {
		return pgtype.UUID{}, huma.ErrorWithHeaders(NewError(429, "rate_limited", "Too many login attempts"), http.Header{"Retry-After": {"5"}})
	}
	defer release()
	uid, err := a.auth.Authenticate(ctx, login.Username, login.Password)
	if err != nil && !errors.Is(err, auth.ErrInvalidCredentials) {
		return uid, authReadError(ctx, "login", err)
	}
	return uid, TokenError(err)
}

func TokenError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, auth.ErrInvalidCredentials) {
		return NewError(401, "unauthorized", "Invalid credentials")
	}
	return err
}

func (a *API) createTokenSession(ctx context.Context, in *tokenLogin) (*output[auth.TokenPair], error) {
	id, err := a.authenticate(ctx, in.Body.CredentialsBody)
	if err != nil {
		return nil, err
	}
	pair, err := a.auth.Bearer(ctx, id.String(), in.Body.Device, pgtype.UUID{})
	return &output[auth.TokenPair]{pair}, TokenError(err)
}

type refreshInput struct {
	Body struct {
		RefreshToken string `json:"refresh_token" minLength:"1" maxLength:"256"`
	}
}

func (a *API) refreshSession(ctx context.Context, in *refreshInput) (*output[auth.TokenPair], error) {
	hash := auth.Digest(in.Body.RefreshToken)
	if health, e := a.Queries().RefreshGrantHealth(ctx, hash); e == nil {
		if e = a.checkProvider(ctx, health.GrantRef, health.UpstreamConfirmedAt, health.CheckedAt.Time); e != nil {
			if errors.Is(e, pgx.ErrNoRows) {
				return nil, TokenError(e)
			}
			return nil, authReadError(ctx, "session review", e)
		}
	} else if !errors.Is(e, pgx.ErrNoRows) {
		return nil, e
	}
	var pair auth.TokenPair
	err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		uid, err := q.LockTokenOwner(ctx, sqlc.LockTokenOwnerParams{RefreshHash: hash})
		if err != nil {
			return err
		}
		old, err := q.LockRefresh(ctx, hash)
		if err != nil {
			return err
		}
		if old.RotatedAt.Valid {
			// Commit the family revocation before returning the authentication error.
			return q.RevokeFamily(ctx, old.TokenFamilyID)
		}
		if !old.Usable {
			return auth.ErrInvalidCredentials
		}
		t := a.cfg.SessionTiming()
		if _, err = q.TouchGrant(ctx, sqlc.TouchGrantParams{Gid: old.GrantID.String(), Sid: old.ID.String(), Refreshing: true, IdleUs: t.Idle.Microseconds(), RenewUs: t.Renew.Microseconds()}); err != nil {
			return err
		}
		if err = q.RotateSession(ctx, old.ID); err != nil {
			return err
		}
		svc := a.SessionService(q)
		svc.Grant = old.GrantID
		pair, err = svc.Bearer(ctx, uid, auth.Device{ClientKind: old.ClientKind, DeviceLabel: old.DeviceLabel}, old.TokenFamilyID)
		if err == nil && len(old.PushHandle) > 0 {
			err = q.RestorePushRegistration(ctx, sqlc.RestorePushRegistrationParams{TokenFamilyID: old.TokenFamilyID, PushHandle: old.PushHandle, PushExpiresAt: old.PushExpiresAt})
		}
		return err
	})
	if err == nil && pair.AccessToken == "" {
		err = auth.ErrInvalidCredentials
	}
	return &output[auth.TokenPair]{pair}, TokenError(err)
}

type revokeInput struct {
	Body struct {
		RefreshToken string `json:"refresh_token,omitempty" maxLength:"256"`
		AccessToken  string `json:"access_token,omitempty" maxLength:"256"`
	}
}

func (a *API) revokeToken(ctx context.Context, in *revokeInput) (*struct{}, error) {
	if (in.Body.RefreshToken == "") == (in.Body.AccessToken == "") {
		return nil, Invalid()
	}
	hashes := sqlc.LockTokenOwnerParams{RefreshHash: auth.Digest(in.Body.RefreshToken), AccessHash: auth.Digest(in.Body.AccessToken)}
	err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		if _, err := q.LockTokenOwner(ctx, hashes); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		return q.RevokeBearer(ctx, sqlc.RevokeBearerParams(hashes))
	})
	return nil, err
}

type DeviceSession struct {
	ID          string    `json:"id" format:"uuid"`
	AuthKind    string    `json:"auth_kind" enum:"cookie,bearer"`
	ClientKind  string    `json:"client_kind" enum:"web,native,miniprogram"`
	DeviceLabel string    `json:"device_label"`
	CreatedAt   time.Time `json:"created_at"`
	ExpiresAt   time.Time `json:"expires_at"`
	Current     bool      `json:"current"`
}

func tokenPolicy() RoutePolicy {
	return RoutePolicy{Auth: Public, Cache: CacheNoStore, Guard: Protected, Consent: Exempt, AllowNoOrigin: true}
}

func (a *API) sessionRoutes() {
	a.pushRoutes()
	Register(a, op("POST", "/api/v1/auth/tokens/refresh", "refreshTokenSession"), tokenPolicy(), a.refreshSession)
	Register(a, op("POST", "/api/v1/auth/tokens/revoke", "revokeTokenSession"), tokenPolicy(), a.revokeToken)
	member := RoutePolicy{Auth: Member, Cache: CacheNoStore, Guard: None, Consent: Exempt}
	const path = "/api/v1/auth/sessions"
	Register(a, op("GET", path, "listMySessions"), member, func(ctx context.Context, _ *struct{}) (*output[[]DeviceSession], error) {
		s := CurrentSession(ctx)
		rows, err := a.Queries().ListMySessions(ctx, s.ID)
		if err != nil {
			return nil, err
		}
		sessions := make([]DeviceSession, 0, len(rows))
		for _, r := range rows {
			sessions = append(sessions, DeviceSession{ID: r.ID, AuthKind: r.AuthKind, ClientKind: r.ClientKind, DeviceLabel: r.DeviceLabel, CreatedAt: r.CreatedAt.Time, ExpiresAt: r.ExpiresAt.Time, Current: r.ID == s.sessionID})
		}
		return &output[[]DeviceSession]{sessions}, nil
	})
	Register(a, op("DELETE", path+"/{id}", "revokeMySession"), member, func(ctx context.Context, in *ResourceID) (*struct{}, error) {
		return nil, a.revokeSessions(ctx, in.ID)
	})
	Register(a, op("POST", path+"/revoke-others", "revokeOtherSessions"), member, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		return nil, a.revokeSessions(ctx, "")
	})
}

func (a *API) revokeSessions(ctx context.Context, id string) error {
	s := CurrentSession(ctx)
	return pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		if err := LockUserInTx(ctx, tx, s.ID, UserAllowClosing); err != nil {
			return err
		}
		q := sqlc.New(tx)
		if id == "" {
			return q.RevokeOtherSessions(ctx, sqlc.RevokeOtherSessionsParams{Uid: s.ID, Sid: s.sessionID})
		}
		n, err := q.RevokeMySession(ctx, sqlc.RevokeMySessionParams{Uid: s.ID, Sid: id})
		if err == nil && n == 0 {
			return NotFound()
		}
		return err
	})
}
