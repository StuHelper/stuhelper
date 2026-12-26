package openplatform

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type OAuthApp struct {
	ID             string    `json:"id" format:"uuid"`
	OwnerID        string    `json:"owner_id" format:"uuid"`
	OwnerUsername  string    `json:"owner_username,omitempty"`
	ClientID       string    `json:"client_id"`
	Name           string    `json:"name"`
	Description    string    `json:"description"`
	HomepageURL    string    `json:"homepage_url"`
	ClientType     string    `json:"client_type" enum:"confidential,public"`
	SecretPrefix   string    `json:"secret_prefix"`
	ClientSecret   string    `json:"client_secret,omitempty"`
	RedirectURIs   []string  `json:"redirect_uris" nullable:"false"`
	AllowedScopes  []string  `json:"allowed_scopes" nullable:"false"`
	GrantTypes     []string  `json:"grant_types" nullable:"false"`
	DailyQuota     int32     `json:"daily_quota"`
	State          string    `json:"state" enum:"pending,active,suspended,revoked"`
	DecisionReason string    `json:"decision_reason"`
	Revision       int32     `json:"revision"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type OAuthAppPage struct {
	Items      []OAuthApp `json:"items" nullable:"false"`
	NextCursor string     `json:"next_cursor,omitempty"`
}

type CreateOAuthAppBody struct {
	Name          string    `json:"name" minLength:"2" maxLength:"80"`
	Description   string    `json:"description,omitempty" maxLength:"500"`
	HomepageURL   string    `json:"homepage_url,omitempty" maxLength:"512"`
	ClientType    string    `json:"client_type" enum:"confidential,public"`
	RedirectURIs  []string  `json:"redirect_uris,omitempty" maxItems:"10"`
	AllowedScopes []string  `json:"allowed_scopes" minItems:"1" maxItems:"16"`
	GrantTypes    *[]string `json:"grant_types,omitempty" minItems:"1" maxItems:"4"`
}

type UpdateOAuthAppBody struct {
	app.ExpectedRevision
	Name        string  `json:"name,omitempty" minLength:"2" maxLength:"80"`
	Description *string `json:"description,omitempty" maxLength:"500"`
	HomepageURL *string `json:"homepage_url,omitempty" maxLength:"512"`
	// RedirectURIs may be cleared to [] ONLY for pure client_credentials apps that do not enable authorization_code.
	RedirectURIs  *[]string `json:"redirect_uris,omitempty" maxItems:"10"`
	AllowedScopes *[]string `json:"allowed_scopes,omitempty" minItems:"1" maxItems:"16"`
	GrantTypes    *[]string `json:"grant_types,omitempty" minItems:"1" maxItems:"4"`
}

type AuthorizedGrant struct {
	GrantID     string    `json:"grant_id" format:"uuid"`
	AppID       string    `json:"app_id" format:"uuid"`
	ClientID    string    `json:"client_id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	HomepageURL string    `json:"homepage_url"`
	AppState    string    `json:"app_state" enum:"pending,active,suspended,revoked"`
	Scopes      []string  `json:"scopes" nullable:"false"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type revokeMyGrantInput struct {
	app.ResourceID
	GrantID string   `query:"grant_id" format:"uuid"`
	Scopes  []string `query:"scopes" minItems:"1" maxItems:"16" doc:"Comma-separated scopes to revoke. Omit to revoke the whole grant."`
}

// An empty or malformed partial selection must never become a full revocation.
func (in *revokeMyGrantInput) Resolve(ctx huma.Context) []error {
	query, err := url.ParseQuery(ctx.URL().RawQuery)
	if err != nil || (query.Has("scopes") && (len(query["scopes"]) != 1 || len(in.Scopes) == 0)) ||
		(query.Has("grant_id") && (len(query["grant_id"]) != 1 || in.GrantID == "")) {
		return []error{app.Invalid()}
	}
	return nil
}

type AdminAppStateBody struct {
	app.ExpectedRevision
	app.ReasonInput
	Action string `json:"action" enum:"approve,suspend,restore,revoke"`
}

type AdminAppScopesBody struct {
	app.ExpectedRevision
	app.ReasonInput
	AllowedScopes []string `json:"allowed_scopes" minItems:"1" maxItems:"16"`
}

type AdminAppQuotaBody struct {
	app.ExpectedRevision
	app.ReasonInput
	DailyQuota int32 `json:"daily_quota" minimum:"100" maximum:"1000000"`
}

type OverdueNoticeApp struct {
	AppID           string    `json:"app_id" format:"uuid"`
	ClientID        string    `json:"client_id"`
	Name            string    `json:"name"`
	State           string    `json:"state"`
	PendingCount    int64     `json:"pending_count"`
	OldestCreatedAt time.Time `json:"oldest_created_at"`
}

type appCursor struct {
	At time.Time
	ID string
}

func lockOwnedApp(ctx context.Context, tx pgx.Tx, uid, appID string, policy app.UserWritePolicy) (sqlc.LockOAuthAppRow, error) {
	if err := app.LockUserInTx(ctx, tx, uid, policy); err != nil {
		return sqlc.LockOAuthAppRow{}, err
	}
	locked, err := sqlc.New(tx).LockOAuthApp(ctx, appID)
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.LockOAuthAppRow{}, app.NotFound()
	}
	if err != nil {
		return sqlc.LockOAuthAppRow{}, err
	}
	if locked.OwnerID != uid {
		return sqlc.LockOAuthAppRow{}, app.Forbidden()
	}
	return locked, nil
}

func sliceRemoved(prev, next []string) bool {
	for _, v := range prev {
		if !slices.Contains(next, v) {
			return true
		}
	}
	return false
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func toOAuthApp(
	id, ownerID, ownerUsername, clientID, name, description, homepageURL, clientType, secretPrefix string,
	redirectURIs, allowedScopes, grantTypes []string,
	dailyQuota int32,
	state, decisionReason string,
	revision int32,
	createdAt, updatedAt pgtype.Timestamptz,
) OAuthApp {
	return OAuthApp{
		ID: id, OwnerID: ownerID, OwnerUsername: ownerUsername, ClientID: clientID,
		Name: name, Description: description, HomepageURL: homepageURL, ClientType: clientType,
		SecretPrefix: secretPrefix, RedirectURIs: nonNilSlice(redirectURIs),
		AllowedScopes: nonNilSlice(allowedScopes), GrantTypes: nonNilSlice(grantTypes),
		DailyQuota: dailyQuota,
		State:      state, DecisionReason: decisionReason, Revision: revision,
		CreatedAt: createdAt.Time, UpdatedAt: updatedAt.Time,
	}
}

func (e *Extension) registerApps(a *app.API) {
	memberRead := app.RoutePolicy{Auth: app.Member, Cache: app.CacheNoStore, Guard: app.None, Consent: app.Required}
	memberWrite := app.RoutePolicy{Auth: app.Member, Cache: app.CacheNoStore, Guard: app.Protected, Consent: app.Required}

	app.Register(a, op("GET", "/api/v1/me/developer-apps", "listMyDeveloperApps"), memberRead, func(ctx context.Context, in *struct {
		Cursor string `query:"cursor" maxLength:"4096"`
		Limit  int32  `query:"limit" default:"20" minimum:"1" maximum:"100"`
	}) (*out[OAuthAppPage], error) {
		uid := app.Current(ctx).ID
		codec := app.Codec[appCursor]{
			Key:      []byte(a.Config().CursorKey),
			MaxBytes: 256,
			Scope:    timeCursorScope("openplatform.myapps", uid, strconv.Itoa(int(in.Limit))),
		}
		var pos appCursor
		var err error
		if in.Cursor != "" {
			if pos, err = codec.Decode(in.Cursor); err != nil {
				return nil, err
			}
		}
		rows, err := a.Queries().ListMyOAuthApps(ctx, sqlc.ListMyOAuthAppsParams{
			OwnerID:  uid,
			LastID:   pos.ID,
			LastTime: pgtype.Timestamptz{Time: pos.At, Valid: pos.ID != ""},
			PageSize: in.Limit + 1,
		})
		if err != nil {
			return nil, app.ResourceError(err)
		}
		page := OAuthAppPage{Items: make([]OAuthApp, 0, min(len(rows), int(in.Limit)))}
		for i, r := range rows {
			if i == int(in.Limit) {
				prev := rows[i-1]
				page.NextCursor, err = codec.Encode(appCursor{At: prev.UpdatedAt.Time, ID: prev.ID})
				return reply(page, err)
			}
			page.Items = append(page.Items, toOAuthApp(
				r.ID, r.OwnerID, "", r.ClientID, r.Name, r.Description, r.HomepageUrl,
				r.ClientType, r.SecretPrefix, r.RedirectUris, r.AllowedScopes, r.GrantTypes,
				r.DailyQuota, r.State, r.DecisionReason, r.Revision, r.CreatedAt, r.UpdatedAt,
			))
		}
		return reply(page, nil)
	})

	app.Register(a, op("POST", "/api/v1/me/developer-apps", "createDeveloperApp"), memberWrite, func(ctx context.Context, in *struct {
		Mutation
		Body CreateOAuthAppBody
	}) (*out[OAuthApp], error) {
		uid := app.Current(ctx).ID
		// Hold plaintext client secret ONLY in request memory for the initial commit;
		// never store it inside platform.idempotency_replays.response_body.
		var plainSecret string
		opts := app.UserReplay(ctx, app.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "openplatform.app.create:" + uid,
			Key:     in.Key,
			Request: in,
		}, app.UserActiveOnly)
		res, err := reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (OAuthApp, error) {
			q := sqlc.New(tx)
			en, approvalRequired, err := readOpenPlatformPolicies(ctx, q)
			if err != nil {
				return OAuthApp{}, err
			}
			if !en {
				return OAuthApp{}, app.Forbidden()
			}
			name := strings.TrimSpace(in.Body.Name)
			if name == "" {
				return OAuthApp{}, app.Invalid()
			}
			desc := strings.TrimSpace(in.Body.Description)
			homepage, err := validateHomepageURL(in.Body.HomepageURL)
			if err != nil {
				return OAuthApp{}, err
			}
			grants, err := validateGrantTypes(in.Body.GrantTypes, in.Body.ClientType, true)
			if err != nil {
				return OAuthApp{}, err
			}
			scopes, err := validateAllowedScopesWith(in.Body.AllowedScopes, in.Body.ClientType, grants, e.effectiveScopes(), e.effectiveClientCredentialsScopes())
			if err != nil {
				return OAuthApp{}, err
			}
			redirects, err := validateRedirectURIs(in.Body.RedirectURIs, slices.Contains(grants, "authorization_code"), in.Body.ClientType == "public")
			if err != nil {
				return OAuthApp{}, err
			}
			cnt, err := q.CountUserActiveOAuthApps(ctx, uid)
			if err != nil {
				return OAuthApp{}, err
			}
			if cnt >= maxAppsPerUser {
				return OAuthApp{}, app.Conflict()
			}
			clientID, err := generateRandomToken(clientIDPrefix, 18)
			if err != nil {
				return OAuthApp{}, err
			}
			var secretPrefix string
			var secretHash []byte
			if in.Body.ClientType == "confidential" {
				sec, err := generateRandomToken(clientSecretPrefix, 32)
				if err != nil {
					return OAuthApp{}, err
				}
				hash, err := hashClientSecret(sec)
				if err != nil {
					return OAuthApp{}, err
				}
				plainSecret = sec
				secretPrefix = sec[:12]
				secretHash = hash
			}
			state := "active"
			if approvalRequired {
				state = "pending"
			}
			r, err := q.CreateOAuthApp(ctx, sqlc.CreateOAuthAppParams{
				OwnerID:       uid,
				ClientID:      clientID,
				Name:          name,
				Description:   desc,
				HomepageUrl:   homepage,
				ClientType:    in.Body.ClientType,
				SecretPrefix:  secretPrefix,
				SecretHash:    secretHash,
				RedirectUris:  redirects,
				AllowedScopes: scopes,
				GrantTypes:    grants,
				State:         state,
			})
			if err != nil {
				return OAuthApp{}, err
			}
			return toOAuthApp(
				r.ID, r.OwnerID, "", r.ClientID, r.Name, r.Description, r.HomepageUrl,
				r.ClientType, r.SecretPrefix, r.RedirectUris, r.AllowedScopes, r.GrantTypes,
				r.DailyQuota, r.State, r.DecisionReason, r.Revision, r.CreatedAt, r.UpdatedAt,
			), nil
		}))
		if err == nil && res != nil && plainSecret != "" {
			res.Body.ClientSecret = plainSecret
		}
		return res, err
	})

	app.Register(a, op("PATCH", "/api/v1/me/developer-apps/{id}", "updateDeveloperApp"), memberWrite, func(ctx context.Context, in *struct {
		app.ResourceID
		Mutation
		Body UpdateOAuthAppBody
	}) (*out[OAuthApp], error) {
		uid := app.Current(ctx).ID
		var locked sqlc.LockOAuthAppRow
		opts := app.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "openplatform.app.update:" + in.ID + ":" + uid,
			Key:     in.Key,
			Request: in,
			Authorize: func(tx pgx.Tx) error {
				var err error
				locked, err = lockOwnedApp(ctx, tx, uid, in.ID, app.UserActiveOnly)
				if err != nil {
					return err
				}
				if locked.State == "revoked" {
					return app.Conflict()
				}
				return nil
			},
		}
		return reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (OAuthApp, error) {
			q := sqlc.New(tx)
			if locked.Revision != in.Body.Expected {
				return OAuthApp{}, app.Conflict()
			}
			name := locked.Name
			if in.Body.Name != "" {
				name = strings.TrimSpace(in.Body.Name)
				if name == "" {
					return OAuthApp{}, app.Invalid()
				}
			}
			desc := locked.Description
			if in.Body.Description != nil {
				desc = strings.TrimSpace(*in.Body.Description)
			}
			homepage := locked.HomepageUrl
			if in.Body.HomepageURL != nil {
				var err error
				homepage, err = validateHomepageURL(*in.Body.HomepageURL)
				if err != nil {
					return OAuthApp{}, err
				}
			}
			grants := locked.GrantTypes
			if in.Body.GrantTypes != nil {
				var err error
				grants, err = validateGrantTypes(in.Body.GrantTypes, locked.ClientType, false)
				if err != nil {
					return OAuthApp{}, err
				}
			}
			scopes := locked.AllowedScopes
			if in.Body.AllowedScopes != nil {
				var err error
				scopes, err = validateAllowedScopesWith(*in.Body.AllowedScopes, locked.ClientType, grants, e.effectiveScopes(), e.effectiveClientCredentialsScopes())
				if err != nil {
					return OAuthApp{}, err
				}
			} else {
				// Re-validate existing scopes against updated grants.
				if _, err := validateAllowedScopesWith(scopes, locked.ClientType, grants, e.effectiveScopes(), e.effectiveClientCredentialsScopes()); err != nil {
					return OAuthApp{}, err
				}
			}
			redirects := locked.RedirectUris
			if in.Body.RedirectURIs != nil {
				var err error
				redirects, err = validateRedirectURIs(*in.Body.RedirectURIs, slices.Contains(grants, "authorization_code"), locked.ClientType == "public")
				if err != nil {
					return OAuthApp{}, err
				}
			} else if slices.Contains(grants, "authorization_code") && len(redirects) == 0 {
				return OAuthApp{}, app.Invalid()
			}
			r, err := q.UpdateOAuthApp(ctx, sqlc.UpdateOAuthAppParams{
				ID:            locked.ID,
				Expected:      in.Body.Expected,
				Name:          name,
				Description:   desc,
				HomepageUrl:   homepage,
				RedirectUris:  redirects,
				AllowedScopes: scopes,
				GrantTypes:    grants,
			})
			if err != nil {
				return OAuthApp{}, err
			}
			// Removing authorization_code withdraws every user grant, even
			// when the same scope is still available to a machine client.
			removeUsers := slices.Contains(locked.GrantTypes, "authorization_code") && !slices.Contains(grants, "authorization_code")
			if removeUsers || sliceRemoved(locked.AllowedScopes, scopes) {
				if err := restrictAppScopes(ctx, q, locked.ID, scopes, removeUsers); err != nil {
					return OAuthApp{}, err
				}
			}
			if sliceRemoved(locked.GrantTypes, grants) {
				if !slices.Contains(grants, "refresh_token") {
					if err := q.RevokeOAuthTokensByTypeForApp(ctx, sqlc.RevokeOAuthTokensByTypeForAppParams{
						AppID:     locked.ID,
						TokenType: "refresh",
					}); err != nil {
						return OAuthApp{}, err
					}
				}
				if !slices.Contains(grants, "client_credentials") {
					if err := q.RevokeOAuthClientCredentialsTokensForApp(ctx, locked.ID); err != nil {
						return OAuthApp{}, err
					}
				}
			}
			if sliceRemoved(locked.RedirectUris, redirects) {
				if err := q.DeleteOAuthCodesForApp(ctx, locked.ID); err != nil {
					return OAuthApp{}, err
				}
				if err := q.DeleteOAuthPKCEForApp(ctx, locked.ID); err != nil {
					return OAuthApp{}, err
				}
			}
			return toOAuthApp(
				r.ID, r.OwnerID, "", r.ClientID, r.Name, r.Description, r.HomepageUrl,
				r.ClientType, r.SecretPrefix, r.RedirectUris, r.AllowedScopes, r.GrantTypes,
				r.DailyQuota, r.State, r.DecisionReason, r.Revision, r.CreatedAt, r.UpdatedAt,
			), nil
		}))
	})

	app.Register(a, op("POST", "/api/v1/me/developer-apps/{id}/rotate-secret", "rotateDeveloperAppSecret"), memberWrite, func(ctx context.Context, in *struct {
		app.ResourceID
		Mutation
	}) (*out[OAuthApp], error) {
		uid := app.Current(ctx).ID
		var plainSecret string
		var locked sqlc.LockOAuthAppRow
		opts := app.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "openplatform.app.rotate:" + in.ID + ":" + uid,
			Key:     in.Key,
			Request: in,
			TTL:     10 * time.Minute,
			Authorize: func(tx pgx.Tx) error {
				var err error
				locked, err = lockOwnedApp(ctx, tx, uid, in.ID, app.UserActiveOnly)
				if err != nil {
					return err
				}
				if locked.ClientType != "confidential" || locked.State == "revoked" {
					return app.Conflict()
				}
				return nil
			},
		}
		res, err := reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (OAuthApp, error) {
			sec, err := generateRandomToken(clientSecretPrefix, 32)
			if err != nil {
				return OAuthApp{}, err
			}
			hash, err := hashClientSecret(sec)
			if err != nil {
				return OAuthApp{}, err
			}
			r, err := sqlc.New(tx).RotateOAuthAppSecret(ctx, sqlc.RotateOAuthAppSecretParams{
				ID:           locked.ID,
				SecretPrefix: sec[:12],
				SecretHash:   hash,
			})
			if err != nil {
				return OAuthApp{}, err
			}
			plainSecret = sec
			return toOAuthApp(
				r.ID, r.OwnerID, "", r.ClientID, r.Name, r.Description, r.HomepageUrl,
				r.ClientType, r.SecretPrefix, r.RedirectUris, r.AllowedScopes, r.GrantTypes,
				r.DailyQuota, r.State, r.DecisionReason, r.Revision, r.CreatedAt, r.UpdatedAt,
			), nil
		}))
		if err == nil && res != nil && plainSecret != "" {
			res.Body.ClientSecret = plainSecret
		}
		return res, err
	})

	app.Register(a, op("DELETE", "/api/v1/me/developer-apps/{id}", "revokeDeveloperApp"), memberWrite, func(ctx context.Context, in *app.ResourceID) (*struct{}, error) {
		uid := app.Current(ctx).ID
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			locked, err := lockOwnedApp(ctx, tx, uid, in.ID, app.UserAllowClosing)
			if err != nil {
				return err
			}
			q := sqlc.New(tx)
			if locked.State == "revoked" {
				return nil
			}
			if _, err := q.TransitionOAuthAppState(ctx, sqlc.TransitionOAuthAppStateParams{
				ID:             locked.ID,
				State:          "revoked",
				DecisionReason: "",
			}); err != nil {
				return err
			}
			return revokeAppArtifacts(ctx, q, locked.ID, true)
		})
		return &struct{}{}, app.ResourceError(err)
	})

	// User Authorized Apps Management (/me/apps).
	app.Register(a, op("GET", "/api/v1/me/oauth-grants", "listMyOAuthGrants"), memberRead, func(ctx context.Context, _ *struct{}) (*out[[]AuthorizedGrant], error) {
		rows, err := a.Queries().ListMyOAuthGrants(ctx, app.Current(ctx).ID)
		if err != nil {
			return nil, app.ResourceError(err)
		}
		items := make([]AuthorizedGrant, 0, len(rows))
		for _, r := range rows {
			items = append(items, AuthorizedGrant{
				GrantID: r.GrantID, AppID: r.AppID, ClientID: r.ClientID, Name: r.Name, Description: r.Description,
				HomepageURL: r.HomepageUrl, AppState: r.AppState, Scopes: nonNilSlice(r.Scopes),
				CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time,
			})
		}
		return reply(items, nil)
	})

	revokeGrant := op("DELETE", "/api/v1/me/oauth-grants/{id}", "revokeMyOAuthGrant")
	revokeGrant.RejectUnknownQueryParameters = true
	app.Register(a, revokeGrant, memberWrite, func(ctx context.Context, in *revokeMyGrantInput) (*struct{}, error) {
		uid := app.Current(ctx).ID
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			if err := app.LockUserInTx(ctx, tx, uid, app.UserAllowClosing); err != nil {
				return err
			}
			q := sqlc.New(tx)
			// The exclusive app lock serializes the grant change with code
			// exchange, refresh rotation and changes to the allowed scopes.
			if _, err := q.LockOAuthApp(ctx, in.ID); err != nil {
				return err
			}
			grant, err := q.GetOAuthUserGrant(ctx, sqlc.GetOAuthUserGrantParams{AppID: in.ID, UserID: uid})
			if err != nil {
				return err
			}
			if in.GrantID != "" && !strings.EqualFold(in.GrantID, grant.GrantID) {
				return app.Conflict()
			}
			retained, removed := []string{}, []string{}
			for _, scope := range grant.Scopes {
				if len(in.Scopes) == 0 || slices.Contains(in.Scopes, scope) {
					removed = append(removed, scope)
				} else {
					retained = append(retained, scope)
				}
			}
			if len(in.Scopes) != 0 && len(removed) != len(in.Scopes) {
				return app.Invalid()
			}
			if len(retained) == 0 {
				err = q.DeleteOAuthUserGrant(ctx, grant.GrantID)
			} else {
				err = q.ReduceOAuthUserGrant(ctx, sqlc.ReduceOAuthUserGrantParams{GrantID: grant.GrantID, Scopes: retained})
			}
			if err != nil {
				return err
			}
			if err := q.DeleteOAuthCodesForAppUser(ctx, sqlc.DeleteOAuthCodesForAppUserParams{AppID: in.ID, UserID: uid, Retained: retained}); err != nil {
				return err
			}
			if err := q.DeleteOAuthPKCEForAppUser(ctx, sqlc.DeleteOAuthPKCEForAppUserParams{AppID: in.ID, UserID: uid, Retained: retained}); err != nil {
				return err
			}
			if err := q.RevokeOAuthTokensForAppUser(ctx, sqlc.RevokeOAuthTokensForAppUserParams{AppID: in.ID, UserID: uid, Retained: retained}); err != nil {
				return err
			}
			if err := q.InsertDeletionNotice(ctx, sqlc.InsertDeletionNoticeParams{
				AppID: in.ID, UserRef: grant.PairwiseSubject, Scopes: removed,
			}); err != nil {
				return err
			}
			return e.enqueueAppWebhookEventTx(ctx, tx, in.ID, "oauth.grant.revoked", map[string]any{
				"app_id": in.ID, "sub": grant.PairwiseSubject, "scopes": removed,
			})
		})
		return &struct{}{}, app.ResourceError(err)
	})

	// Admin Governance (/api/v1/admin/open-platform/apps).
	adminPolicy := app.AdminPolicy(managePermission, app.ScopeGlobal)
	app.Register(a, op("GET", "/api/v1/admin/open-platform/apps", "listAdminOAuthApps"), adminPolicy, func(ctx context.Context, in *struct {
		State  string `query:"state" enum:"pending,active,suspended,revoked"`
		Q      string `query:"q" maxLength:"128"`
		Cursor string `query:"cursor" maxLength:"4096"`
		Limit  int32  `query:"limit" default:"20" minimum:"1" maximum:"100"`
	}) (*out[OAuthAppPage], error) {
		qText := strings.TrimSpace(in.Q)
		codec := app.Codec[appCursor]{
			Key:      []byte(a.Config().CursorKey),
			MaxBytes: 256,
			Scope:    timeCursorScope("openplatform.admin", app.Current(ctx).ID, in.State, qText, strconv.Itoa(int(in.Limit))),
		}
		var pos appCursor
		var err error
		if in.Cursor != "" {
			if pos, err = codec.Decode(in.Cursor); err != nil {
				return nil, err
			}
		}
		rows, err := a.Queries().ListAdminOAuthApps(ctx, sqlc.ListAdminOAuthAppsParams{
			State:    in.State,
			Query:    likeEscaper.Replace(qText),
			LastID:   pos.ID,
			LastTime: pgtype.Timestamptz{Time: pos.At, Valid: pos.ID != ""},
			PageSize: in.Limit + 1,
		})
		if err != nil {
			return reply(OAuthAppPage{}, err)
		}
		page := OAuthAppPage{Items: make([]OAuthApp, 0, min(len(rows), int(in.Limit)))}
		for i, r := range rows {
			if i == int(in.Limit) {
				prev := rows[i-1]
				page.NextCursor, err = codec.Encode(appCursor{At: prev.UpdatedAt.Time, ID: prev.ID})
				return reply(page, err)
			}
			page.Items = append(page.Items, toOAuthApp(
				r.ID, r.OwnerID, r.OwnerUsername, r.ClientID, r.Name, r.Description,
				r.HomepageUrl, r.ClientType, r.SecretPrefix, r.RedirectUris, r.AllowedScopes,
				r.GrantTypes, r.DailyQuota, r.State, r.DecisionReason, r.Revision, r.CreatedAt, r.UpdatedAt,
			))
		}
		return reply(page, nil)
	})

	app.Register(a, op("POST", "/api/v1/admin/open-platform/apps/{id}/state", "updateAdminOAuthAppState"), adminPolicy, func(ctx context.Context, in *struct {
		app.ResourceID
		Mutation
		Body AdminAppStateBody
	}) (*out[OAuthApp], error) {
		uid := app.Current(ctx).ID
		reason := strings.TrimSpace(in.Body.Reason)
		if reason == "" && !app.Current(ctx).IsSuperAdmin {
			return nil, app.Invalid()
		}
		var locked sqlc.LockOAuthAppRow
		opts := app.ReplayOptions{
			Pool:      a.Pool(),
			Scope:     "openplatform.admin.state:" + in.ID + ":" + uid,
			Key:       in.Key,
			Request:   in,
			Authorize: authorizeAppAdmin(ctx, in.ID, reason, &locked),
		}
		return reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (OAuthApp, error) {
			if locked.Revision != in.Body.Expected {
				return OAuthApp{}, app.Conflict()
			}
			q := sqlc.New(tx)
			var nextState, storedReason, notifTitle, webhookEvent string
			switch in.Body.Action {
			case "approve":
				if locked.State != "pending" || !locked.OwnerEnabled {
					return OAuthApp{}, app.Conflict()
				}
				nextState, storedReason, notifTitle, webhookEvent = "active", "", "open_platform.app_approved", "open_platform.app.approved"
			case "suspend":
				if locked.State != "active" {
					return OAuthApp{}, app.Conflict()
				}
				nextState, storedReason, notifTitle, webhookEvent = "suspended", reason, "open_platform.app_suspended", "open_platform.app.suspended"
			case "restore":
				if locked.State != "suspended" || !locked.OwnerEnabled {
					return OAuthApp{}, app.Conflict()
				}
				nextState, storedReason, notifTitle = "active", "", "open_platform.app_restored"
			case "revoke":
				if locked.State == "revoked" {
					return OAuthApp{}, app.Conflict()
				}
				nextState, storedReason, notifTitle = "revoked", reason, "open_platform.app_revoked"
			default:
				return OAuthApp{}, app.Invalid()
			}
			tr, err := q.TransitionOAuthAppState(ctx, sqlc.TransitionOAuthAppStateParams{
				ID:             locked.ID,
				State:          nextState,
				DecisionReason: storedReason,
			})
			if err != nil {
				return OAuthApp{}, err
			}
			if nextState == "suspended" || nextState == "revoked" {
				if err := revokeAppArtifacts(ctx, q, locked.ID, nextState == "revoked"); err != nil {
					return OAuthApp{}, err
				}
			}
			if err := app.InsertAudit(ctx, tx, uid, app.AuditEvent{
				Action: "open_platform.app.state",
				Kind:   "oauth_app",
				Target: locked.ID,
				Scope:  app.GlobalScope,
				Reason: reason,
				After: map[string]any{
					"client_id":  locked.ClientID,
					"action":     in.Body.Action,
					"from_state": locked.State,
					"to_state":   tr.State,
					"revision":   tr.Revision,
				},
			}); err != nil {
				return OAuthApp{}, err
			}
			if locked.OwnerEnabled {
				if err := a.NotifyTx(ctx, tx, app.NotificationEvent{
					OwnerID:      locked.OwnerID,
					ActorID:      uid,
					SourceModule: "open_platform",
					TargetKind:   "oauth_app",
					TargetID:     locked.ID,
					TitleKey:     notifTitle,
					DedupKey:     fmt.Sprintf("oauth-app-state:%s:r%d", locked.ID, tr.Revision),
				}); err != nil {
					return OAuthApp{}, err
				}
			}
			if webhookEvent != "" {
				if err := e.enqueueAppWebhookEventTx(ctx, tx, locked.ID, webhookEvent, map[string]any{
					"app_id":    locked.ID,
					"client_id": locked.ClientID,
					"state":     tr.State,
					"revision":  tr.Revision,
				}); err != nil {
					return OAuthApp{}, err
				}
			}
			return toOAuthApp(
				tr.ID, tr.OwnerID, "", tr.ClientID, tr.Name, tr.Description, tr.HomepageUrl,
				tr.ClientType, tr.SecretPrefix, tr.RedirectUris, tr.AllowedScopes, tr.GrantTypes,
				tr.DailyQuota, tr.State, tr.DecisionReason, tr.Revision, tr.CreatedAt, tr.UpdatedAt,
			), nil
		}))
	})

	app.Register(a, op("GET", "/api/v1/admin/open-platform/overdue-notices", "listOverdueDeletionNotices"), adminPolicy, func(ctx context.Context, in *struct {
		OlderThanDays int32 `query:"older_than_days" default:"7" minimum:"1" maximum:"365"`
	}) (*out[[]OverdueNoticeApp], error) {
		rows, err := a.Queries().ListOverdueNoticeApps(ctx, in.OlderThanDays)
		if err != nil {
			return nil, app.ResourceError(err)
		}
		items := make([]OverdueNoticeApp, 0, len(rows))
		for _, r := range rows {
			items = append(items, OverdueNoticeApp{
				AppID:           r.AppID,
				ClientID:        r.ClientID,
				Name:            r.Name,
				State:           r.State,
				PendingCount:    r.PendingCount,
				OldestCreatedAt: r.OldestCreatedAt.Time,
			})
		}
		return reply(items, nil)
	})

	app.Register(a, op("PATCH", "/api/v1/admin/open-platform/apps/{id}/scopes", "restrictAdminOAuthAppScopes"), adminPolicy, func(ctx context.Context, in *struct {
		app.ResourceID
		Mutation
		Body AdminAppScopesBody
	}) (*out[OAuthApp], error) {
		uid := app.Current(ctx).ID
		reason := strings.TrimSpace(in.Body.Reason)
		if reason == "" && !app.Current(ctx).IsSuperAdmin {
			return nil, app.Invalid()
		}
		var locked sqlc.LockOAuthAppRow
		opts := app.ReplayOptions{
			Pool: a.Pool(), Scope: "openplatform.admin.scopes:" + in.ID + ":" + uid,
			Key: in.Key, Request: in,
			Authorize: authorizeAppAdmin(ctx, in.ID, reason, &locked),
		}
		return reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (OAuthApp, error) {
			if locked.State == "revoked" || locked.Revision != in.Body.Expected {
				return OAuthApp{}, app.Conflict()
			}
			scopes, err := validateAllowedScopesWith(in.Body.AllowedScopes, locked.ClientType, locked.GrantTypes, locked.AllowedScopes, e.effectiveClientCredentialsScopes())
			if err != nil || len(scopes) >= len(locked.AllowedScopes) {
				return OAuthApp{}, app.Invalid()
			}
			q := sqlc.New(tx)
			r, err := q.UpdateOAuthApp(ctx, sqlc.UpdateOAuthAppParams{
				ID: locked.ID, Expected: in.Body.Expected, Name: locked.Name, Description: locked.Description,
				HomepageUrl: locked.HomepageUrl, RedirectUris: locked.RedirectUris, AllowedScopes: scopes, GrantTypes: locked.GrantTypes,
			})
			if err != nil {
				return OAuthApp{}, err
			}
			if err := restrictAppScopes(ctx, q, locked.ID, scopes, false); err != nil {
				return OAuthApp{}, err
			}
			if err := app.InsertAudit(ctx, tx, uid, app.AuditEvent{
				Action: "open_platform.app.scopes", Kind: "oauth_app", Target: locked.ID, Scope: app.GlobalScope, Reason: reason,
				After: map[string]any{"client_id": locked.ClientID, "from_scopes": locked.AllowedScopes, "to_scopes": scopes, "revision": r.Revision},
			}); err != nil {
				return OAuthApp{}, err
			}
			return toOAuthApp(
				r.ID, r.OwnerID, "", r.ClientID, r.Name, r.Description, r.HomepageUrl,
				r.ClientType, r.SecretPrefix, r.RedirectUris, r.AllowedScopes, r.GrantTypes,
				r.DailyQuota, r.State, r.DecisionReason, r.Revision, r.CreatedAt, r.UpdatedAt,
			), nil
		}))
	})

	app.Register(a, op("PATCH", "/api/v1/admin/open-platform/apps/{id}/quota", "updateAdminOAuthAppQuota"), adminPolicy, func(ctx context.Context, in *struct {
		app.ResourceID
		Mutation
		Body AdminAppQuotaBody
	}) (*out[OAuthApp], error) {
		uid := app.Current(ctx).ID
		reason := strings.TrimSpace(in.Body.Reason)
		if reason == "" && !app.Current(ctx).IsSuperAdmin {
			return nil, app.Invalid()
		}
		var locked sqlc.LockOAuthAppRow
		opts := app.ReplayOptions{
			Pool:      a.Pool(),
			Scope:     "openplatform.admin.quota:" + in.ID + ":" + uid,
			Key:       in.Key,
			Request:   in,
			Authorize: authorizeAppAdmin(ctx, in.ID, reason, &locked),
		}
		return reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (OAuthApp, error) {
			if locked.Revision != in.Body.Expected {
				return OAuthApp{}, app.Conflict()
			}
			upd, err := sqlc.New(tx).UpdateAppDailyQuota(ctx, sqlc.UpdateAppDailyQuotaParams{
				ID:         locked.ID,
				Expected:   in.Body.Expected,
				DailyQuota: in.Body.DailyQuota,
			})
			if err != nil {
				return OAuthApp{}, err
			}
			if err := app.InsertAudit(ctx, tx, uid, app.AuditEvent{
				Action: "open_platform.app.quota",
				Kind:   "oauth_app",
				Target: locked.ID,
				Scope:  app.GlobalScope,
				Reason: reason,
				After: map[string]any{
					"client_id":        locked.ClientID,
					"from_daily_quota": locked.DailyQuota,
					"to_daily_quota":   upd.DailyQuota,
					"revision":         upd.Revision,
				},
			}); err != nil {
				return OAuthApp{}, err
			}
			return toOAuthApp(
				upd.ID, upd.OwnerID, "", upd.ClientID, upd.Name, upd.Description, upd.HomepageUrl,
				upd.ClientType, upd.SecretPrefix, upd.RedirectUris, upd.AllowedScopes, upd.GrantTypes,
				upd.DailyQuota, upd.State, upd.DecisionReason, upd.Revision, upd.CreatedAt, upd.UpdatedAt,
			), nil
		}))
	})
}

// Called under the application lock. Capture the difference before pruning or
// deleting grants. Unaffected access and refresh tokens remain usable.
func restrictAppScopes(ctx context.Context, q *sqlc.Queries, appID string, allowed []string, removeUsers bool) error {
	retained := allowed
	if removeUsers {
		retained = []string{}
	}
	if err := q.InsertRemovedScopeNotices(ctx, sqlc.InsertRemovedScopeNoticesParams{AppID: appID, Retained: retained}); err != nil {
		return err
	}
	if err := q.DeleteDisjointOAuthUserGrantsForApp(ctx, sqlc.DeleteDisjointOAuthUserGrantsForAppParams{AppID: appID, AllowedScopes: retained}); err != nil {
		return err
	}
	if err := q.PruneOAuthUserGrantsScopes(ctx, sqlc.PruneOAuthUserGrantsScopesParams{AppID: appID, AllowedScopes: retained}); err != nil {
		return err
	}
	if removeUsers {
		if err := q.RevokeOAuthUserTokensForApp(ctx, appID); err != nil {
			return err
		}
	}
	if err := q.RevokeOAuthTokensNotInScopesForApp(ctx, sqlc.RevokeOAuthTokensNotInScopesForAppParams{AppID: appID, AllowedScopes: allowed}); err != nil {
		return err
	}
	return q.DeleteOAuthCodesOutsideScopes(ctx, sqlc.DeleteOAuthCodesOutsideScopesParams{AppID: appID, Retained: retained})
}

// Both writes and idempotent replays recheck permissions after waiting on the
// app lock. Keep the same actor -> app lock order as developer operations.
func authorizeAppAdmin(ctx context.Context, appID, reason string, locked *sqlc.LockOAuthAppRow) func(pgx.Tx) error {
	return func(tx pgx.Tx) error {
		if err := app.LockUserInTx(ctx, tx, app.Current(ctx).ID, app.UserActiveOnly); err != nil {
			return err
		}
		var err error
		*locked, err = sqlc.New(tx).LockOAuthApp(ctx, appID)
		if errors.Is(err, pgx.ErrNoRows) {
			return app.NotFound()
		}
		if err != nil {
			return err
		}
		_, err = app.AuthorizeInTx(ctx, tx, managePermission, app.GlobalScope, reason)
		return err
	}
}
