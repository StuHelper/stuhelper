package openplatform

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"time"

	fosite "authelia.com/provider/oauth2"
	foauth2 "authelia.com/provider/oauth2/handler/oauth2"
	"authelia.com/provider/oauth2/handler/pkce"
	fstorage "authelia.com/provider/oauth2/storage"
	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type txCtxKey struct{}

func withTx(ctx context.Context, tx pgx.Tx) context.Context {
	return context.WithValue(ctx, txCtxKey{}, tx)
}

var (
	_ fosite.IntrospectionClient     = (*oauthClient)(nil)
	_ fosite.Storage                 = (*pgStore)(nil)
	_ foauth2.CoreStorage            = (*pgStore)(nil)
	_ foauth2.TokenRevocationStorage = (*pgStore)(nil)
	_ pkce.Storage                   = (*pgStore)(nil)
	_ fstorage.Transactional         = (*pgStore)(nil)
)

type oauthClient struct {
	*fosite.DefaultClient
	appID   string
	ownerID string
}

// GetResponseTypes overrides DefaultClient.GetResponseTypes so an empty slice
// does NOT fall back to ["code"] for pure client_credentials applications.
func (c *oauthClient) GetResponseTypes() fosite.Arguments {
	return c.ResponseTypes
}

// This client may inspect tokens issued to itself only. It is never a
// resource server serving other clients' audiences.
func (*oauthClient) GetIntrospectionPermitted() bool    { return false }
func (*oauthClient) GetIntrospectionAudience() []string { return nil }

type storedRequest struct {
	ID                string                         `json:"id"`
	RequestedAt       time.Time                      `json:"requested_at"`
	ClientID          string                         `json:"client_id"`
	RequestedScope    []string                       `json:"requested_scope"`
	GrantedScope      []string                       `json:"granted_scope"`
	RequestedAudience []string                       `json:"requested_audience"`
	GrantedAudience   []string                       `json:"granted_audience"`
	Form              url.Values                     `json:"form"`
	Subject           string                         `json:"subject"`
	ExpiresAt         map[fosite.TokenType]time.Time `json:"expires_at"`
	Extra             map[string]any                 `json:"extra,omitempty"`
}

func marshalRequest(req fosite.Requester) ([]byte, string, error) {
	sess, _ := req.GetSession().(*fosite.DefaultSession)
	var subject string
	var expires map[fosite.TokenType]time.Time
	var extra map[string]any
	if sess != nil {
		subject = sess.Subject
		expires = sess.ExpiresAt
		extra = sess.Extra
	}
	data := storedRequest{
		ID:                req.GetID(),
		RequestedAt:       req.GetRequestedAt(),
		ClientID:          req.GetClient().GetID(),
		RequestedScope:    []string(req.GetRequestedScopes()),
		GrantedScope:      []string(req.GetGrantedScopes()),
		RequestedAudience: []string(req.GetRequestedAudience()),
		GrantedAudience:   []string(req.GetGrantedAudience()),
		Form:              req.GetRequestForm(),
		Subject:           subject,
		ExpiresAt:         expires,
		Extra:             extra,
	}
	raw, err := json.Marshal(data)
	return raw, subject, err
}

func (s *pgStore) unmarshalRequest(ctx context.Context, raw []byte, session fosite.Session) (fosite.Requester, error) {
	var data storedRequest
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	client, err := s.GetClient(ctx, data.ClientID)
	if err != nil {
		return nil, err
	}
	defSess, ok := session.(*fosite.DefaultSession)
	if !ok || defSess == nil {
		defSess = &fosite.DefaultSession{}
	}
	defSess.Subject = data.Subject
	defSess.Username = ""
	defSess.ExpiresAt = data.ExpiresAt
	defSess.Extra = data.Extra

	req := fosite.NewRequest()
	req.ID = data.ID
	req.RequestedAt = data.RequestedAt
	req.Client = client
	req.RequestedScope = fosite.Arguments(data.RequestedScope)
	req.GrantedScope = fosite.Arguments(data.GrantedScope)
	req.RequestedAudience = fosite.Arguments(data.RequestedAudience)
	req.GrantedAudience = fosite.Arguments(data.GrantedAudience)
	req.Form = data.Form
	req.Session = defSess
	return req, nil
}

type pgStore struct {
	pool *pgxpool.Pool
}

func (s *pgStore) queries(ctx context.Context) *sqlc.Queries {
	if tx, ok := ctx.Value(txCtxKey{}).(pgx.Tx); ok && tx != nil {
		return sqlc.New(tx)
	}
	return sqlc.New(s.pool)
}

// runInTx reuses an active transaction from ctx or opens a short transaction so
// app-level coordination locks remain held across subsequent child-table writes.
func (s *pgStore) runInTx(ctx context.Context, fn func(context.Context, *sqlc.Queries) error) error {
	if tx, ok := ctx.Value(txCtxKey{}).(pgx.Tx); ok && tx != nil {
		return fn(ctx, sqlc.New(tx))
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(withTx(ctx, tx), sqlc.New(tx))
	})
}

func (s *pgStore) BeginTX(ctx context.Context) (context.Context, error) {
	if parentTx, ok := ctx.Value(txCtxKey{}).(pgx.Tx); ok && parentTx != nil {
		subTx, err := parentTx.Begin(ctx)
		if err != nil {
			return ctx, err
		}
		return withTx(ctx, subTx), nil
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ctx, err
	}
	return withTx(ctx, tx), nil
}

func (s *pgStore) Commit(ctx context.Context) error {
	tx, ok := ctx.Value(txCtxKey{}).(pgx.Tx)
	if !ok || tx == nil {
		return errors.New("no active transaction in context")
	}
	return tx.Commit(ctx)
}

func (s *pgStore) Rollback(ctx context.Context) error {
	tx, ok := ctx.Value(txCtxKey{}).(pgx.Tx)
	if !ok || tx == nil {
		return nil
	}
	err := tx.Rollback(ctx)
	if errors.Is(err, pgx.ErrTxClosed) {
		return nil
	}
	return err
}

func (s *pgStore) GetClient(ctx context.Context, id string) (fosite.Client, error) {
	row, err := s.queries(ctx).GetOAuthAppByClientID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fosite.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if row.State != "active" || !row.OwnerEnabled {
		return nil, fosite.ErrNotFound
	}
	respTypes := []string{}
	if slices.Contains(row.GrantTypes, "authorization_code") {
		respTypes = append(respTypes, "code")
	}
	var clientSecret fosite.ClientSecret
	if len(row.SecretHash) > 0 {
		clientSecret = fosite.NewBCryptClientSecret(string(row.SecretHash))
	}
	return &oauthClient{
		DefaultClient: &fosite.DefaultClient{
			ID:            row.ClientID,
			ClientSecret:  clientSecret,
			RedirectURIs:  row.RedirectUris,
			GrantTypes:    row.GrantTypes,
			ResponseTypes: respTypes,
			Scopes:        row.AllowedScopes,
			Public:        row.ClientType == "public",
		},
		appID:   row.ID,
		ownerID: row.OwnerID,
	}, nil
}

// ClientAssertionJWTValid / SetClientAssertionJWT are unused because private_key_jwt
// client authentication is not enabled; fail closed if invoked unexpectedly.
func (s *pgStore) ClientAssertionJWTValid(_ context.Context, _, _ string) error {
	return fosite.ErrJTIKnown
}

func (s *pgStore) SetClientAssertionJWT(_ context.Context, _, _ string, _ time.Time) error {
	return fosite.ErrJTIKnown
}

// RFC 7591/7592 dynamic client registration is intentionally disabled; clients are
// managed exclusively through the authenticated developer portal and admin governance.
func (s *pgStore) CreateClient(_ context.Context, _ fosite.Client) error {
	return fosite.ErrNotFound
}

func (s *pgStore) UpdateClient(_ context.Context, _ string, _ fosite.Client) error {
	return fosite.ErrNotFound
}

func (s *pgStore) DeleteClient(_ context.Context, _ string) error {
	return fosite.ErrNotFound
}

func clientAppID(ctx context.Context, s *pgStore, req fosite.Requester) (string, error) {
	if oc, ok := req.GetClient().(*oauthClient); ok && oc.appID != "" {
		return oc.appID, nil
	}
	row, err := s.queries(ctx).GetOAuthAppByClientID(ctx, req.GetClient().GetID())
	if err != nil {
		return "", err
	}
	return row.ID, nil
}

// Keep the database foreign key out of all serialized protocol sessions.
// A subject only identifies a user in the namespace of the issuing client.
func resolveSubject(ctx context.Context, q *sqlc.Queries, appID, subject string, scopes []string) (sqlc.ResolveOAuthSubjectRow, error) {
	row, err := q.ResolveOAuthSubject(ctx, sqlc.ResolveOAuthSubjectParams{AppID: appID, Subject: subject, Scopes: scopes})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, fosite.ErrNotFound
	}
	return row, err
}

func (s *pgStore) CreateAuthorizeCodeSession(ctx context.Context, code string, req fosite.Requester) error {
	raw, subject, err := marshalRequest(req)
	if err != nil {
		return err
	}
	appID, err := clientAppID(ctx, s, req)
	if err != nil {
		return err
	}
	user, err := resolveSubject(ctx, s.queries(ctx), appID, subject, req.GetGrantedScopes())
	if err != nil {
		return err
	}
	exp := req.GetSession().GetExpiresAt(fosite.AuthorizeCode)
	if exp.IsZero() {
		exp = time.Now().UTC().Add(5 * time.Minute)
	}
	return s.queries(ctx).CreateOAuthCode(ctx, sqlc.CreateOAuthCodeParams{
		CodeHash:      sha256Bytes(code),
		RequestID:     req.GetID(),
		AppID:         appID,
		SubjectUserID: user.UserID,
		SessionData:   raw,
		ExpiresAt:     pgtype.Timestamptz{Time: exp, Valid: true},
	})
}

func (s *pgStore) GetAuthorizeCodeSession(ctx context.Context, code string, session fosite.Session) (fosite.Requester, error) {
	row, err := s.queries(ctx).GetOAuthCode(ctx, sha256Bytes(code))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fosite.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if row.AppState != "active" || !row.SubjectEnabled || !row.GrantActive {
		return nil, fosite.ErrNotFound
	}
	req, err := s.unmarshalRequest(ctx, row.SessionData, session)
	if err != nil {
		return nil, err
	}
	if row.Used {
		// RFC 6749 §4.1.2: return both requester and ErrInvalidatedAuthorizeCode so the provider revokes issued tokens.
		return req, fosite.ErrInvalidatedAuthorizeCode
	}
	if !time.Now().Before(row.ExpiresAt.Time) {
		return nil, fosite.ErrNotFound
	}
	return req, nil
}

func (s *pgStore) InvalidateAuthorizeCodeSession(ctx context.Context, code string) error {
	q := s.queries(ctx)
	hash := sha256Bytes(code)
	// Canonical lock order: acquire FOR KEY SHARE on platform.oauth_apps BEFORE locking oauth_codes.
	appLock, err := q.LockOAuthAppShareByCode(ctx, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return fosite.ErrNotFound
	}
	if err != nil {
		return err
	}
	if appLock.State != "active" || !appLock.OwnerEnabled {
		return fosite.ErrNotFound
	}
	row, err := q.LockOAuthCode(ctx, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return fosite.ErrNotFound
	}
	if err != nil {
		return err
	}
	if row.Used {
		return fosite.ErrInvalidatedAuthorizeCode
	}
	if !time.Now().Before(row.ExpiresAt.Time) {
		return fosite.ErrNotFound
	}
	return q.InvalidateOAuthCode(ctx, hash)
}

func (s *pgStore) CreatePKCERequestSession(ctx context.Context, signature string, req fosite.Requester) error {
	raw, subject, err := marshalRequest(req)
	if err != nil {
		return err
	}
	appID, err := clientAppID(ctx, s, req)
	if err != nil {
		return err
	}
	user, err := resolveSubject(ctx, s.queries(ctx), appID, subject, req.GetGrantedScopes())
	if err != nil {
		return err
	}
	exp := req.GetSession().GetExpiresAt(fosite.AuthorizeCode)
	if exp.IsZero() {
		exp = time.Now().UTC().Add(5 * time.Minute)
	}
	return s.queries(ctx).CreateOAuthPKCE(ctx, sqlc.CreateOAuthPKCEParams{
		CodeHash:      sha256Bytes(signature),
		RequestID:     req.GetID(),
		AppID:         appID,
		SubjectUserID: user.UserID,
		SessionData:   raw,
		ExpiresAt:     pgtype.Timestamptz{Time: exp, Valid: true},
	})
}

func (s *pgStore) GetPKCERequestSession(ctx context.Context, signature string, session fosite.Session) (fosite.Requester, error) {
	row, err := s.queries(ctx).GetOAuthPKCE(ctx, sha256Bytes(signature))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fosite.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if !time.Now().Before(row.ExpiresAt.Time) {
		return nil, fosite.ErrNotFound
	}
	return s.unmarshalRequest(ctx, row.SessionData, session)
}

func (s *pgStore) DeletePKCERequestSession(ctx context.Context, signature string) error {
	return s.queries(ctx).DeleteOAuthPKCE(ctx, sha256Bytes(signature))
}

func (s *pgStore) SetPKCEChallengeUsed(ctx context.Context, clientID, challenge string, expiresAt time.Time) error {
	if expiresAt.IsZero() {
		expiresAt = time.Now().UTC().Add(5 * time.Minute)
	}
	rows, err := s.queries(ctx).ClaimOAuthPKCEChallenge(ctx, sqlc.ClaimOAuthPKCEChallengeParams{
		ClientID:      clientID,
		ChallengeHash: sha256Bytes(challenge),
		ExpiresAt:     pgtype.Timestamptz{Time: expiresAt, Valid: true},
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return fosite.ErrPKCEChallengeReused
	}
	return nil
}

func (s *pgStore) CreateAccessTokenSession(ctx context.Context, signature string, req fosite.Requester) error {
	return s.createTokenSession(ctx, signature, req, fosite.AccessToken, "access", time.Hour)
}

func (s *pgStore) CreateRefreshTokenSession(ctx context.Context, signature, _ string, req fosite.Requester) error {
	return s.createTokenSession(ctx, signature, req, fosite.RefreshToken, "refresh", 30*24*time.Hour)
}

func (s *pgStore) createTokenSession(ctx context.Context, signature string, req fosite.Requester, kind fosite.TokenType, tokenType string, lifetime time.Duration) error {
	raw, subject, err := marshalRequest(req)
	if err != nil {
		return err
	}
	exp := req.GetSession().GetExpiresAt(kind)
	if exp.IsZero() {
		exp = time.Now().UTC().Add(lifetime)
	}
	return s.runInTx(ctx, func(txCtx context.Context, q *sqlc.Queries) error {
		appID, err := clientAppID(txCtx, s, req)
		if err != nil {
			return err
		}
		// Recheck authorization under the same application lock as the insert.
		locked, err := q.LockOAuthAppShare(txCtx, appID)
		if errors.Is(err, pgx.ErrNoRows) {
			return fosite.ErrNotFound
		}
		if err != nil {
			return err
		}
		if locked.State != "active" || !locked.OwnerEnabled {
			return fosite.ErrNotFound
		}
		for _, scope := range req.GetGrantedScopes() {
			if !slices.Contains(locked.AllowedScopes, scope) {
				return fosite.ErrInvalidScope
			}
		}
		var uid string
		if subject == "" {
			if kind != fosite.AccessToken || !slices.Contains(locked.GrantTypes, "client_credentials") {
				return fosite.ErrInvalidGrant
			}
		} else {
			user, err := resolveSubject(txCtx, q, appID, subject, req.GetGrantedScopes())
			if err != nil {
				return err
			}
			uid = user.UserID
		}
		return q.CreateOAuthToken(txCtx, sqlc.CreateOAuthTokenParams{
			SignatureHash: sha256Bytes(signature),
			TokenType:     tokenType,
			RequestID:     req.GetID(),
			AppID:         appID,
			SubjectUserID: uid,
			Scopes:        []string(req.GetGrantedScopes()),
			SessionData:   raw,
			ExpiresAt:     pgtype.Timestamptz{Time: exp, Valid: true},
		})
	})
}

func (s *pgStore) GetAccessTokenSession(ctx context.Context, signature string, session fosite.Session) (fosite.Requester, error) {
	row, err := s.queries(ctx).GetOAuthToken(ctx, sqlc.GetOAuthTokenParams{
		SignatureHash: sha256Bytes(signature),
		TokenType:     "access",
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fosite.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if row.RevokedAt.Valid || row.AppState != "active" || !row.SubjectEnabled || !row.GrantActive || !time.Now().Before(row.ExpiresAt.Time) {
		return nil, fosite.ErrNotFound
	}
	return s.unmarshalRequest(ctx, row.SessionData, session)
}

func (s *pgStore) DeleteAccessTokenSession(ctx context.Context, signature string) error {
	return s.queries(ctx).RevokeOAuthTokenByHash(ctx, sqlc.RevokeOAuthTokenByHashParams{
		SignatureHash: sha256Bytes(signature),
		TokenType:     "access",
	})
}

func (s *pgStore) GetRefreshTokenSession(ctx context.Context, signature string, session fosite.Session) (fosite.Requester, error) {
	row, err := s.queries(ctx).GetOAuthToken(ctx, sqlc.GetOAuthTokenParams{
		SignatureHash: sha256Bytes(signature),
		TokenType:     "refresh",
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fosite.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if row.AppState != "active" || !row.SubjectEnabled {
		return nil, fosite.ErrNotFound
	}
	req, err := s.unmarshalRequest(ctx, row.SessionData, session)
	if err != nil {
		return nil, err
	}
	if row.RevokedAt.Valid || !row.GrantActive {
		return req, fosite.ErrInactiveToken
	}
	if !time.Now().Before(row.ExpiresAt.Time) {
		return nil, fosite.ErrNotFound
	}
	return req, nil
}

func (s *pgStore) UpdateRefreshTokenSession(ctx context.Context, signature string, req fosite.Requester) error {
	raw, _, err := marshalRequest(req)
	if err != nil {
		return err
	}
	rows, err := s.queries(ctx).UpdateOAuthTokenSession(ctx, sqlc.UpdateOAuthTokenSessionParams{
		SignatureHash: sha256Bytes(signature),
		TokenType:     "refresh",
		Scopes:        []string(req.GetGrantedScopes()),
		SessionData:   raw,
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return fosite.ErrNotFound
	}
	return nil
}

func (s *pgStore) DeleteRefreshTokenSession(ctx context.Context, signature string) error {
	return s.queries(ctx).RevokeOAuthTokenByHash(ctx, sqlc.RevokeOAuthTokenByHashParams{
		SignatureHash: sha256Bytes(signature),
		TokenType:     "refresh",
	})
}

func (s *pgStore) RotateRefreshToken(ctx context.Context, requestID, refreshTokenSignature string) error {
	q := s.queries(ctx)
	hash := sha256Bytes(refreshTokenSignature)
	// Canonical lock order: acquire FOR KEY SHARE on platform.oauth_apps BEFORE locking oauth_tokens.
	appLock, err := q.LockOAuthAppShareByToken(ctx, sqlc.LockOAuthAppShareByTokenParams{
		SignatureHash: hash,
		TokenType:     "refresh",
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return fosite.ErrNotFound
	}
	if err != nil {
		return err
	}
	if appLock.State != "active" || !appLock.OwnerEnabled {
		return fosite.ErrNotFound
	}
	row, err := q.LockOAuthTokenForUpdate(ctx, sqlc.LockOAuthTokenForUpdateParams{
		SignatureHash: hash,
		TokenType:     "refresh",
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return fosite.ErrNotFound
	}
	if err != nil {
		return err
	}
	if row.RevokedAt.Valid {
		return fosite.ErrInactiveToken
	}
	if !time.Now().Before(row.ExpiresAt.Time) {
		return fosite.ErrNotFound
	}
	if err := q.RevokeOAuthTokenByHash(ctx, sqlc.RevokeOAuthTokenByHashParams{
		SignatureHash: hash,
		TokenType:     "refresh",
	}); err != nil {
		return err
	}
	return q.RevokeOAuthTokensByRequest(ctx, sqlc.RevokeOAuthTokensByRequestParams{
		RequestID: requestID,
		TokenType: "access",
	})
}

func (s *pgStore) RevokeRefreshToken(ctx context.Context, requestID string) error {
	return s.queries(ctx).RevokeOAuthTokensByRequest(ctx, sqlc.RevokeOAuthTokensByRequestParams{
		RequestID: requestID,
		TokenType: "",
	})
}

func (s *pgStore) RevokeAccessToken(ctx context.Context, requestID string) error {
	return s.queries(ctx).RevokeOAuthTokensByRequest(ctx, sqlc.RevokeOAuthTokensByRequestParams{
		RequestID: requestID,
		TokenType: "access",
	})
}
