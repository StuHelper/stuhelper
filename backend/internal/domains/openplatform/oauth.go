package openplatform

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	fosite "authelia.com/provider/oauth2"
	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/crypto/bcrypt"
)

type AuthorizePreview struct {
	AppID                string   `json:"app_id" format:"uuid"`
	ClientID             string   `json:"client_id"`
	Name                 string   `json:"name"`
	Description          string   `json:"description"`
	HomepageURL          string   `json:"homepage_url"`
	RedirectURI          string   `json:"redirect_uri"`
	RequestedScopes      []string `json:"requested_scopes" nullable:"false"`
	AlreadyGrantedScopes []string `json:"already_granted_scopes" nullable:"false"`
	State                string   `json:"state"`
}

type AuthorizeDecisionBody struct {
	ClientID            string   `json:"client_id" minLength:"8" maxLength:"80"`
	RedirectURI         string   `json:"redirect_uri" minLength:"8" maxLength:"512"`
	ResponseType        string   `json:"response_type" enum:"code"`
	Scope               string   `json:"scope" minLength:"1" maxLength:"256"`
	State               string   `json:"state" minLength:"8" maxLength:"256"`
	CodeChallenge       string   `json:"code_challenge" minLength:"43" maxLength:"128"`
	CodeChallengeMethod string   `json:"code_challenge_method" enum:"S256"`
	Decision            string   `json:"decision" enum:"approve,deny"`
	GrantedScopes       []string `json:"granted_scopes,omitempty" maxItems:"16"`
}

type AuthorizeDecisionResult struct {
	RedirectTo string `json:"redirect_to"`
}

type OpenProfile struct {
	ID              string `json:"id" format:"uuid"`
	Username        string `json:"username"`
	DisplayName     string `json:"display_name"`
	AvatarURL       string `json:"avatar_url"`
	PreferredSchool string `json:"preferred_school"`
}

type OpenCourse struct {
	ID          string `json:"id" format:"uuid"`
	ShortCode   string `json:"short_code"`
	CourseCode  string `json:"course_code"`
	Name        string `json:"name"`
	EnglishName string `json:"english_name"`
	Credits     string `json:"credits"`
	Campus      string `json:"campus"`
	Department  string `json:"department"`
}

type OpenCoursePage struct {
	Items      []OpenCourse `json:"items" nullable:"false"`
	NextCursor string       `json:"next_cursor,omitempty"`
}

type OpenGroup struct {
	ID          string    `json:"id" format:"uuid"`
	ShortCode   string    `json:"short_code"`
	School      string    `json:"school"`
	Campus      string    `json:"campus"`
	Kind        string    `json:"kind"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Tags        []string  `json:"tags" nullable:"false"`
	JoinMode    string    `json:"join_mode"`
	MemberLimit int32     `json:"member_limit"`
	MemberCount int32     `json:"member_count"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type OpenGroupPage struct {
	Items      []OpenGroup `json:"items" nullable:"false"`
	NextCursor string      `json:"next_cursor,omitempty"`
}

type OpenTeacher struct {
	ID         string `json:"id" format:"uuid"`
	ShortCode  string `json:"short_code"`
	Name       string `json:"name"`
	Title      string `json:"title"`
	Campus     string `json:"campus"`
	Department string `json:"department"`
}

type OpenTeacherPage struct {
	Items      []OpenTeacher `json:"items" nullable:"false"`
	NextCursor string        `json:"next_cursor,omitempty"`
}

type OpenReview struct {
	ID               string         `json:"id" format:"uuid"`
	ShortCode        string         `json:"short_code"`
	Kind             string         `json:"kind"`
	TargetKind       string         `json:"target_kind"`
	TargetID         string         `json:"target_id" format:"uuid"`
	TargetShortCode  string         `json:"target_short_code"`
	TargetName       string         `json:"target_name"`
	Title            string         `json:"title"`
	Body             string         `json:"body"`
	Ratings          map[string]int `json:"ratings" nullable:"false"`
	AssessmentMethod string         `json:"assessment_method"`
	Upvotes          int32          `json:"upvotes"`
	Downvotes        int32          `json:"downvotes"`
	ReplyCount       int32          `json:"reply_count"`
	PublishedAt      *time.Time     `json:"published_at,omitempty"`
	CreatedAt        time.Time      `json:"created_at"`
}

type OpenReviewPage struct {
	Items      []OpenReview `json:"items" nullable:"false"`
	NextCursor string       `json:"next_cursor,omitempty"`
}

type DeletionNotice struct {
	ID              string     `json:"id" format:"uuid"`
	AppID           string     `json:"app_id" format:"uuid"`
	UserRef         string     `json:"user_ref"`
	Reason          string     `json:"reason"`
	Acknowledgement string     `json:"acknowledgement" enum:"pending,deleted,retention_exception"`
	AckNote         string     `json:"ack_note"`
	AcknowledgedAt  *time.Time `json:"acknowledged_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

type DeletionNoticePage struct {
	Items      []DeletionNotice `json:"items" nullable:"false"`
	NextCursor string           `json:"next_cursor,omitempty"`
}

type AcknowledgeNoticeBody struct {
	Acknowledgement string `json:"acknowledgement" enum:"deleted,retention_exception"`
	AckNote         string `json:"ack_note,omitempty" maxLength:"500"`
}

func oauthErrorSchema() *huma.Schema {
	return &huma.Schema{
		Type: huma.TypeObject,
		Properties: map[string]*huma.Schema{
			"error":             {Type: huma.TypeString},
			"error_description": {Type: huma.TypeString},
		},
		Required: []string{"error"},
	}
}

func oauthErrorResponses() map[string]*huma.Response {
	errMedia := map[string]*huma.MediaType{
		"application/json": {Schema: oauthErrorSchema()},
	}
	return map[string]*huma.Response{
		"400": {Description: "OAuth 2.0 Invalid Request / Grant / Scope", Content: errMedia},
		"401": {Description: "OAuth 2.0 Client Authentication Failed", Content: errMedia},
		"403": {Description: "Open Platform Disabled or Access Denied", Content: errMedia},
		"503": {Description: "Temporarily Unavailable", Content: errMedia},
	}
}

func oauthFormOp(path, id string, formProps map[string]*huma.Schema, required []string, okResp *huma.Response) huma.Operation {
	responses := oauthErrorResponses()
	responses["200"] = okResp
	return huma.Operation{
		Method:           "POST",
		Path:             path,
		OperationID:      id,
		MaxBodyBytes:     64 * 1024,
		SkipValidateBody: true,
		RequestBody: &huma.RequestBody{
			Required: true,
			Content: map[string]*huma.MediaType{
				"application/x-www-form-urlencoded": {
					Schema: &huma.Schema{
						Type:       huma.TypeObject,
						Properties: formProps,
						Required:   required,
					},
				},
			},
		},
		Responses: responses,
	}
}

func oauthTokenOp() huma.Operation {
	return oauthFormOp("/api/v1/oauth/token", "oauthToken", map[string]*huma.Schema{
		"grant_type":    {Type: huma.TypeString, Enum: []any{"authorization_code", "refresh_token", "client_credentials"}},
		"code":          {Type: huma.TypeString},
		"redirect_uri":  {Type: huma.TypeString},
		"code_verifier": {Type: huma.TypeString},
		"refresh_token": {Type: huma.TypeString},
		"scope":         {Type: huma.TypeString},
		"client_id":     {Type: huma.TypeString},
		"client_secret": {Type: huma.TypeString},
	}, []string{"grant_type"}, &huma.Response{
		Description: "OAuth 2.0 Token Response",
		Content: map[string]*huma.MediaType{
			"application/json": {
				Schema: &huma.Schema{
					Type: huma.TypeObject,
					Properties: map[string]*huma.Schema{
						"access_token":  {Type: huma.TypeString},
						"token_type":    {Type: huma.TypeString},
						"expires_in":    {Type: huma.TypeInteger},
						"refresh_token": {Type: huma.TypeString},
						"scope":         {Type: huma.TypeString},
					},
					Required: []string{"access_token", "token_type"},
				},
			},
		},
	})
}

func oauthRevokeOp() huma.Operation {
	return oauthFormOp("/api/v1/oauth/revoke", "oauthRevoke", map[string]*huma.Schema{
		"token":           {Type: huma.TypeString},
		"token_type_hint": {Type: huma.TypeString, Enum: []any{"access_token", "refresh_token"}},
		"client_id":       {Type: huma.TypeString},
		"client_secret":   {Type: huma.TypeString},
	}, []string{"token"}, &huma.Response{
		Description: "RFC 7009 Token Revoked",
	})
}

func oauthIntrospectOp() huma.Operation {
	return oauthFormOp("/api/v1/oauth/introspect", "oauthIntrospect", map[string]*huma.Schema{
		"token":           {Type: huma.TypeString},
		"token_type_hint": {Type: huma.TypeString, Enum: []any{"access_token", "refresh_token"}},
		"client_id":       {Type: huma.TypeString},
		"client_secret":   {Type: huma.TypeString},
	}, []string{"token"}, &huma.Response{
		Description: "RFC 7662 Token Introspection Response",
		Content: map[string]*huma.MediaType{
			"application/json": {
				Schema: &huma.Schema{
					Type: huma.TypeObject,
					Properties: map[string]*huma.Schema{
						"active":     {Type: huma.TypeBoolean},
						"scope":      {Type: huma.TypeString},
						"client_id":  {Type: huma.TypeString},
						"sub":        {Type: huma.TypeString},
						"username":   {Type: huma.TypeString},
						"token_type": {Type: huma.TypeString},
						"exp":        {Type: huma.TypeInteger},
						"iat":        {Type: huma.TypeInteger},
						"nbf":        {Type: huma.TypeInteger},
						"aud":        {Type: huma.TypeArray, Items: &huma.Schema{Type: huma.TypeString}},
						"iss":        {Type: huma.TypeString},
						"jti":        {Type: huma.TypeString},
					},
					Required: []string{"active"},
				},
			},
		},
	})
}

func syntheticAuthorizeHTTPRequest(ctx context.Context, clientID, redirectURI, responseType, scope, state, challenge, method string) *http.Request {
	q := url.Values{}
	q.Set("client_id", clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("response_type", responseType)
	q.Set("scope", scope)
	q.Set("state", state)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", method)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/oauth/authorize?"+q.Encode(), nil)
	return req
}

func writeOAuthDisabledError(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json;charset=UTF-8")
	w.WriteHeader(http.StatusForbidden)
	_ = json.NewEncoder(w).Encode(map[string]string{
		"error":             "access_denied",
		"error_description": "Open platform is currently disabled",
	})
}

func extractBearerToken(header string) string {
	const prefix = "Bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return ""
	}
	return strings.TrimSpace(header[len(prefix):])
}

func mapOAuthError(err error) error {
	if err == nil {
		return nil
	}
	var rfcErr *fosite.RFC6749Error
	if errors.As(err, &rfcErr) {
		if rfcErr.CodeField == http.StatusInternalServerError {
			return err
		}
		return app.Invalid()
	}
	return err
}

func (e *Extension) introspectBearerTx(ctx context.Context, tx pgx.Tx, authHeader, requiredScope string) (fosite.AccessRequester, error) {
	token := extractBearerToken(authHeader)
	if token == "" {
		return nil, app.NewError(401, "unauthorized", "Bearer token required")
	}
	q := sqlc.New(tx)
	en, _, err := readOpenPlatformPolicies(ctx, q)
	if err != nil {
		return nil, app.TransientError(ctx, "openPlatformPolicy", err)
	}
	if !en {
		return nil, app.Forbidden()
	}
	txCtx := withTx(ctx, tx)
	sess := &fosite.DefaultSession{}
	_, ar, err := e.provider.IntrospectToken(txCtx, token, fosite.AccessToken, sess, requiredScope)
	if err != nil {
		if errors.Is(err, fosite.ErrInvalidScope) {
			return nil, app.Forbidden()
		}
		return nil, app.NewError(401, "unauthorized", "Invalid or expired access token")
	}
	quota, qerr := q.ConsumeAppDailyQuota(ctx, ar.GetClient().GetID())
	if qerr != nil {
		return nil, app.TransientError(ctx, "openPlatformQuota", qerr)
	}
	if quota.Used < 0 {
		return nil, app.NewError(429, "rate_limited", "Daily API quota exceeded")
	}
	return ar, nil
}

func (e *Extension) authenticateConfidentialClient(ctx context.Context, q *sqlc.Queries, authHeader string) (sqlc.GetOAuthAppByClientIDRow, error) {
	en, _, err := readOpenPlatformPolicies(ctx, q)
	if err != nil {
		return sqlc.GetOAuthAppByClientIDRow{}, app.TransientError(ctx, "openPlatformPolicy", err)
	}
	if !en {
		return sqlc.GetOAuthAppByClientIDRow{}, app.Forbidden()
	}
	const prefix = "Basic "
	if len(authHeader) <= len(prefix) || !strings.EqualFold(authHeader[:len(prefix)], prefix) {
		return sqlc.GetOAuthAppByClientIDRow{}, app.NewError(401, "unauthorized", "Client authentication required")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(authHeader[len(prefix):]))
	if err != nil {
		return sqlc.GetOAuthAppByClientIDRow{}, app.NewError(401, "unauthorized", "Invalid client authentication header")
	}
	clientID, clientSecret, ok := strings.Cut(string(raw), ":")
	if !ok || clientID == "" || clientSecret == "" {
		return sqlc.GetOAuthAppByClientIDRow{}, app.NewError(401, "unauthorized", "Invalid client credentials")
	}
	appRow, err := q.GetOAuthAppByClientID(ctx, clientID)
	if errors.Is(err, pgx.ErrNoRows) {
		return sqlc.GetOAuthAppByClientIDRow{}, app.NewError(401, "unauthorized", "Invalid client credentials")
	}
	if err != nil {
		return sqlc.GetOAuthAppByClientIDRow{}, app.TransientError(ctx, "openPlatformClientAuth", err)
	}
	if appRow.ClientType != "confidential" || len(appRow.SecretHash) == 0 {
		return sqlc.GetOAuthAppByClientIDRow{}, app.NewError(401, "unauthorized", "Confidential client required")
	}
	if bcrypt.CompareHashAndPassword(appRow.SecretHash, []byte(clientSecret)) != nil {
		return sqlc.GetOAuthAppByClientIDRow{}, app.NewError(401, "unauthorized", "Invalid client credentials")
	}
	return appRow, nil
}

func (e *Extension) registerOAuth(a *app.API) {
	memberPolicy := app.RoutePolicy{
		Auth:    app.Member,
		Cache:   app.CacheNoStore,
		Guard:   app.Protected,
		Consent: app.Required,
	}
	oauthPublic := app.RoutePolicy{
		Auth:          app.Public,
		Cache:         app.CacheNoStore,
		Guard:         app.Protected,
		Consent:       app.Exempt,
		AllowNoOrigin: true,
	}

	// Browser consent screen preview.
	app.Register(a, op("GET", "/api/v1/oauth/authorize/preview", "previewOAuthAuthorize"), memberPolicy, func(ctx context.Context, in *struct {
		ClientID            string `query:"client_id" required:"true" minLength:"8" maxLength:"80"`
		RedirectURI         string `query:"redirect_uri" required:"true" minLength:"8" maxLength:"512"`
		ResponseType        string `query:"response_type" required:"true" enum:"code"`
		Scope               string `query:"scope" required:"true" minLength:"1" maxLength:"256"`
		State               string `query:"state" required:"true" minLength:"8" maxLength:"256"`
		CodeChallenge       string `query:"code_challenge" required:"true" minLength:"43" maxLength:"128"`
		CodeChallengeMethod string `query:"code_challenge_method" required:"true" enum:"S256"`
	}) (*out[AuthorizePreview], error) {
		var preview AuthorizePreview
		err := pgx.BeginTxFunc(ctx, a.Pool(), readOnlySnapshot, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			en, _, err := readOpenPlatformPolicies(ctx, q)
			if err != nil {
				return err
			}
			if !en {
				return app.Forbidden()
			}
			appRow, err := q.GetOAuthAppByClientID(ctx, in.ClientID)
			if errors.Is(err, pgx.ErrNoRows) {
				return app.Invalid()
			}
			if err != nil {
				return err
			}
			if appRow.State != "active" || !appRow.OwnerEnabled || !slices.Contains(appRow.GrantTypes, "authorization_code") {
				return app.Invalid()
			}
			txCtx := withTx(ctx, tx)
			req := syntheticAuthorizeHTTPRequest(txCtx, in.ClientID, in.RedirectURI, in.ResponseType, in.Scope, in.State, in.CodeChallenge, in.CodeChallengeMethod)
			ar, err := e.provider.NewAuthorizeRequest(txCtx, req)
			if err != nil {
				return mapOAuthError(err)
			}
			requested := []string(ar.GetRequestedScopes())
			if len(requested) == 0 {
				return app.Invalid()
			}
			var already []string
			grantRow, gerr := q.GetOAuthUserGrant(ctx, sqlc.GetOAuthUserGrantParams{
				AppID:  appRow.ID,
				UserID: app.Current(ctx).ID,
			})
			if gerr == nil {
				already = nonNilSlice(grantRow.Scopes)
			} else if !errors.Is(gerr, pgx.ErrNoRows) {
				return gerr
			}
			preview = AuthorizePreview{
				AppID:                appRow.ID,
				ClientID:             appRow.ClientID,
				Name:                 appRow.Name,
				Description:          appRow.Description,
				HomepageURL:          appRow.HomepageUrl,
				RedirectURI:          ar.GetRedirectURI().String(),
				RequestedScopes:      requested,
				AlreadyGrantedScopes: nonNilSlice(already),
				State:                ar.GetState(),
			}
			return nil
		})
		return reply(preview, err)
	})

	// Browser consent decision (approve or deny). Does not store one-time authorization code in idempotency_replays.
	app.Register(a, op("POST", "/api/v1/oauth/authorize", "decideOAuthAuthorize"), memberPolicy, func(ctx context.Context, in *struct {
		Body AuthorizeDecisionBody
	}) (*out[AuthorizeDecisionResult], error) {
		uid := app.Current(ctx).ID
		cur := app.Current(ctx)
		var redirectTo string
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			if err := app.LockUserInTx(ctx, tx, uid, app.UserActiveOnly); err != nil {
				return err
			}
			q := sqlc.New(tx)
			en, _, err := readOpenPlatformPolicies(ctx, q)
			if err != nil {
				return err
			}
			if !en {
				return app.Forbidden()
			}
			appRow, err := q.GetOAuthAppByClientID(ctx, in.Body.ClientID)
			if errors.Is(err, pgx.ErrNoRows) {
				return app.NotFound()
			}
			if err != nil {
				return err
			}
			lockedApp, err := q.LockOAuthApp(ctx, appRow.ID)
			if err != nil {
				return err
			}
			if lockedApp.State != "active" || !lockedApp.OwnerEnabled {
				return app.Forbidden()
			}
			if !slices.Contains(lockedApp.GrantTypes, "authorization_code") {
				return app.Invalid()
			}
			txCtx := withTx(ctx, tx)
			req := syntheticAuthorizeHTTPRequest(
				txCtx,
				in.Body.ClientID,
				in.Body.RedirectURI,
				in.Body.ResponseType,
				in.Body.Scope,
				in.Body.State,
				in.Body.CodeChallenge,
				in.Body.CodeChallengeMethod,
			)
			ar, err := e.provider.NewAuthorizeRequest(txCtx, req)
			if err != nil {
				return mapOAuthError(err)
			}
			if in.Body.Decision == "deny" {
				rec := httptest.NewRecorder()
				e.provider.WriteAuthorizeError(txCtx, rec, ar, fosite.ErrAccessDenied)
				loc := rec.Header().Get("Location")
				if loc == "" {
					return app.Invalid()
				}
				redirectTo = loc
				return nil
			}
			requested := []string(ar.GetRequestedScopes())
			if len(requested) == 0 {
				return app.Invalid()
			}
			grantList := requested
			if len(in.Body.GrantedScopes) > 0 {
				grantList = make([]string, 0, len(in.Body.GrantedScopes))
				for _, sc := range in.Body.GrantedScopes {
					if !slices.Contains(requested, sc) || slices.Contains(grantList, sc) {
						return app.Invalid()
					}
					grantList = append(grantList, sc)
				}
			}
			if len(grantList) == 0 {
				return app.Invalid()
			}
			for _, sc := range grantList {
				ar.GrantScope(sc)
			}
			// Merge newly approved scopes with any previously granted scopes for the user grant record.
			merged := slices.Clone(grantList)
			if prev, gerr := q.GetOAuthUserGrant(ctx, sqlc.GetOAuthUserGrantParams{AppID: lockedApp.ID, UserID: uid}); gerr == nil {
				for _, sc := range prev.Scopes {
					if slices.Contains(lockedApp.AllowedScopes, sc) && !slices.Contains(merged, sc) {
						merged = append(merged, sc)
					}
				}
			} else if !errors.Is(gerr, pgx.ErrNoRows) {
				return gerr
			}
			if err := q.UpsertOAuthUserGrant(ctx, sqlc.UpsertOAuthUserGrantParams{
				AppID:  lockedApp.ID,
				UserID: uid,
				Scopes: merged,
			}); err != nil {
				return err
			}
			sess := &fosite.DefaultSession{
				Subject:  uid,
				Username: cur.Username,
				ExpiresAt: map[fosite.TokenType]time.Time{
					fosite.AuthorizeCode: time.Now().UTC().Add(5 * time.Minute),
				},
			}
			resp, err := e.provider.NewAuthorizeResponse(txCtx, ar, sess)
			if err != nil {
				return mapOAuthError(err)
			}
			rec := httptest.NewRecorder()
			e.provider.WriteAuthorizeResponse(txCtx, rec, ar, resp)
			loc := rec.Header().Get("Location")
			if loc == "" {
				return app.ServerError(ctx, 500, "decideOAuthAuthorize", errors.New("missing authorize redirect location"))
			}
			redirectTo = loc
			return nil
		})
		return reply(AuthorizeDecisionResult{RedirectTo: redirectTo}, err)
	})

	// RFC 6749 Token Endpoint (authorization_code + PKCE S256, refresh_token, client_credentials).
	app.Register(a, oauthTokenOp(), oauthPublic, func(ctx context.Context, in *struct {
		RawBody []byte
	}) (*huma.StreamResponse, error) {
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			r, w := humachi.Unwrap(hctx)
			en, _, err := readOpenPlatformPolicies(r.Context(), a.Queries())
			if err != nil {
				w.Header().Set("Content-Type", "application/json;charset=UTF-8")
				w.WriteHeader(http.StatusServiceUnavailable)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "temporarily_unavailable"})
				return
			}
			if !en {
				writeOAuthDisabledError(w)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(in.RawBody))
			if err := r.ParseForm(); err != nil {
				e.provider.WriteAccessError(r.Context(), w, nil, fosite.ErrInvalidRequest)
				return
			}
			sess := &fosite.DefaultSession{}
			ar, err := e.provider.NewAccessRequest(r.Context(), r, sess)
			if err != nil {
				e.provider.WriteAccessError(r.Context(), w, ar, err)
				return
			}
			if ar.GetGrantTypes().ExactOne("client_credentials") {
				reqScopes := ar.GetRequestedScopes()
				if len(reqScopes) == 0 {
					e.provider.WriteAccessError(r.Context(), w, ar, fosite.ErrInvalidScope)
					return
				}
				allowedCC := e.effectiveClientCredentialsScopes()
				for _, sc := range reqScopes {
					if !slices.Contains(allowedCC, sc) {
						e.provider.WriteAccessError(r.Context(), w, ar, fosite.ErrInvalidScope)
						return
					}
					ar.GrantScope(sc)
				}
			}
			resp, err := e.provider.NewAccessResponse(r.Context(), ar)
			if err != nil {
				e.provider.WriteAccessError(r.Context(), w, ar, err)
				return
			}
			e.provider.WriteAccessResponse(r.Context(), w, ar, resp)
		}}, nil
	})

	// RFC 7009 Token Revocation Endpoint.
	app.Register(a, oauthRevokeOp(), oauthPublic, func(ctx context.Context, in *struct {
		RawBody []byte
	}) (*huma.StreamResponse, error) {
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			r, w := humachi.Unwrap(hctx)
			r.Body = io.NopCloser(bytes.NewReader(in.RawBody))
			err := e.provider.NewRevocationRequest(r.Context(), r)
			e.provider.WriteRevocationResponse(r.Context(), w, err)
		}}, nil
	})

	// RFC 7662 Token Introspection Endpoint (authenticated confidential clients).
	app.Register(a, oauthIntrospectOp(), oauthPublic, func(ctx context.Context, in *struct {
		RawBody []byte
	}) (*huma.StreamResponse, error) {
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			r, w := humachi.Unwrap(hctx)
			en, _, err := readOpenPlatformPolicies(r.Context(), a.Queries())
			if err != nil {
				w.Header().Set("Content-Type", "application/json;charset=UTF-8")
				w.WriteHeader(http.StatusServiceUnavailable)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "temporarily_unavailable"})
				return
			}
			if !en {
				writeOAuthDisabledError(w)
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(in.RawBody))
			sess := &fosite.DefaultSession{}
			ir, err := e.provider.NewIntrospectionRequest(r.Context(), r, sess)
			if err != nil {
				e.provider.WriteIntrospectionError(r.Context(), w, r, err)
				return
			}
			e.provider.WriteIntrospectionResponse(r.Context(), w, ir)
		}}, nil
	})

	// Bearer-authenticated Open API: current user profile (scope: profile:read).
	app.Register(a, op("GET", "/api/v1/open/me", "openMe"), oauthPublic, func(ctx context.Context, in *struct {
		Authorization string `header:"Authorization"`
	}) (*out[OpenProfile], error) {
		var profile OpenProfile
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			ar, err := e.introspectBearerTx(ctx, tx, in.Authorization, "profile:read")
			if err != nil {
				return err
			}
			sub := ar.GetSession().GetSubject()
			if sub == "" {
				return app.Forbidden()
			}
			row, err := sqlc.New(tx).GetOpenProfileByID(ctx, sub)
			if errors.Is(err, pgx.ErrNoRows) {
				return app.NewError(401, "unauthorized", "User account unavailable")
			}
			if err != nil {
				return err
			}
			profile = OpenProfile{
				ID:              row.ID,
				Username:        row.Username,
				DisplayName:     row.DisplayName,
				AvatarURL:       row.AvatarUrl,
				PreferredSchool: row.PreferredSchool,
			}
			return nil
		})
		return reply(profile, err)
	})

	// Bearer-authenticated Open API: active courses in an active school (scope: catalog:read).
	app.Register(a, op("GET", "/api/v1/open/schools/{school}/courses", "openSchoolCourses"), oauthPublic, func(ctx context.Context, in *struct {
		School        string `path:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
		Authorization string `header:"Authorization"`
		Cursor        string `query:"cursor" maxLength:"4096"`
		Limit         int32  `query:"limit" default:"20" minimum:"1" maximum:"100"`
	}) (*out[OpenCoursePage], error) {
		var page OpenCoursePage
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			ar, err := e.introspectBearerTx(ctx, tx, in.Authorization, "catalog:read")
			if err != nil {
				return err
			}
			codec := app.Codec[string]{
				Key:      []byte(a.Config().CursorKey),
				MaxBytes: 256,
				Scope:    fmt.Sprintf("open.courses:%s:%s:%d", ar.GetClient().GetID(), in.School, in.Limit),
			}
			var lastID string
			if in.Cursor != "" {
				if lastID, err = codec.Decode(in.Cursor); err != nil {
					return err
				}
			}
			q := sqlc.New(tx)
			exists, err := q.ActiveSchoolExists(ctx, in.School)
			if err != nil {
				return err
			}
			if !exists {
				return pgx.ErrNoRows
			}
			rows, err := q.ListOpenSchoolCourses(ctx, sqlc.ListOpenSchoolCoursesParams{
				School:   in.School,
				LastID:   lastID,
				PageSize: in.Limit + 1,
			})
			if err != nil {
				return err
			}
			page.Items = make([]OpenCourse, 0, min(len(rows), int(in.Limit)))
			for i, r := range rows {
				if i == int(in.Limit) {
					page.NextCursor, err = codec.Encode(rows[i-1].ID)
					return err
				}
				credits := ""
				if r.Credits.Valid {
					if fv, ferr := r.Credits.Float64Value(); ferr == nil && fv.Valid {
						credits = fmt.Sprintf("%.1f", fv.Float64)
					}
				}
				page.Items = append(page.Items, OpenCourse{
					ID:          r.ID,
					ShortCode:   r.ShortCode,
					CourseCode:  r.CourseCode,
					Name:        r.Name,
					EnglishName: r.EnglishName,
					Credits:     credits,
					Campus:      r.Campus,
					Department:  r.Department,
				})
			}
			return nil
		})
		return reply(page, err)
	})

	// Bearer-authenticated Open API: public groups in an active school (scope: groups:read).
	app.Register(a, op("GET", "/api/v1/open/schools/{school}/groups", "openSchoolGroups"), oauthPublic, func(ctx context.Context, in *struct {
		School        string `path:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
		Authorization string `header:"Authorization"`
		Cursor        string `query:"cursor" maxLength:"4096"`
		Limit         int32  `query:"limit" default:"20" minimum:"1" maximum:"100"`
	}) (*out[OpenGroupPage], error) {
		type timePos struct {
			At time.Time
			ID string
		}
		var page OpenGroupPage
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			ar, err := e.introspectBearerTx(ctx, tx, in.Authorization, "groups:read")
			if err != nil {
				return err
			}
			codec := app.Codec[timePos]{
				Key:      []byte(a.Config().CursorKey),
				MaxBytes: 256,
				Scope:    fmt.Sprintf("open.groups:%s:%s:%d", ar.GetClient().GetID(), in.School, in.Limit),
			}
			var pos timePos
			if in.Cursor != "" {
				if pos, err = codec.Decode(in.Cursor); err != nil {
					return err
				}
			}
			q := sqlc.New(tx)
			exists, err := q.ActiveSchoolExists(ctx, in.School)
			if err != nil {
				return err
			}
			if !exists {
				return pgx.ErrNoRows
			}
			rows, err := q.ListOpenSchoolGroups(ctx, sqlc.ListOpenSchoolGroupsParams{
				School:   in.School,
				LastID:   pos.ID,
				LastTime: pgtype.Timestamptz{Time: pos.At, Valid: pos.ID != ""},
				PageSize: in.Limit + 1,
			})
			if err != nil {
				return err
			}
			page.Items = make([]OpenGroup, 0, min(len(rows), int(in.Limit)))
			for i, r := range rows {
				if i == int(in.Limit) {
					prev := rows[i-1]
					page.NextCursor, err = codec.Encode(timePos{At: prev.UpdatedAt.Time, ID: prev.ID})
					return err
				}
				page.Items = append(page.Items, OpenGroup{
					ID:          r.ID,
					ShortCode:   r.ShortCode,
					School:      r.School,
					Campus:      r.Campus,
					Kind:        r.Kind,
					Name:        r.Name,
					Description: r.Description,
					Tags:        nonNilSlice(r.Tags),
					JoinMode:    r.JoinMode,
					MemberLimit: r.MemberLimit,
					MemberCount: r.MemberCount,
					UpdatedAt:   r.UpdatedAt.Time,
				})
			}
			return nil
		})
		return reply(page, err)
	})

	// Bearer-authenticated Open API: active teachers in an active school (scope: catalog:read).
	app.Register(a, op("GET", "/api/v1/open/schools/{school}/teachers", "openSchoolTeachers"), oauthPublic, func(ctx context.Context, in *struct {
		School        string `path:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
		Authorization string `header:"Authorization"`
		Cursor        string `query:"cursor" maxLength:"4096"`
		Limit         int32  `query:"limit" default:"20" minimum:"1" maximum:"100"`
	}) (*out[OpenTeacherPage], error) {
		var page OpenTeacherPage
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			ar, err := e.introspectBearerTx(ctx, tx, in.Authorization, "catalog:read")
			if err != nil {
				return err
			}
			codec := app.Codec[string]{
				Key:      []byte(a.Config().CursorKey),
				MaxBytes: 256,
				Scope:    fmt.Sprintf("open.teachers:%s:%s:%d", ar.GetClient().GetID(), in.School, in.Limit),
			}
			var lastID string
			if in.Cursor != "" {
				if lastID, err = codec.Decode(in.Cursor); err != nil {
					return err
				}
			}
			q := sqlc.New(tx)
			exists, err := q.ActiveSchoolExists(ctx, in.School)
			if err != nil {
				return err
			}
			if !exists {
				return pgx.ErrNoRows
			}
			rows, err := q.ListOpenSchoolTeachers(ctx, sqlc.ListOpenSchoolTeachersParams{
				School:   in.School,
				LastID:   lastID,
				PageSize: in.Limit + 1,
			})
			if err != nil {
				return err
			}
			page.Items = make([]OpenTeacher, 0, min(len(rows), int(in.Limit)))
			for i, r := range rows {
				if i == int(in.Limit) {
					page.NextCursor, err = codec.Encode(rows[i-1].ID)
					return err
				}
				page.Items = append(page.Items, OpenTeacher{
					ID:         r.ID,
					ShortCode:  r.ShortCode,
					Name:       r.Name,
					Title:      r.Title,
					Campus:     r.Campus,
					Department: r.Department,
				})
			}
			return nil
		})
		return reply(page, err)
	})

	// Bearer-authenticated Open API: public reviews without author PII (scope: public_reviews:read).
	app.Register(a, op("GET", "/api/v1/open/schools/{school}/reviews", "openSchoolReviews"), oauthPublic, func(ctx context.Context, in *struct {
		School        string `path:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
		Authorization string `header:"Authorization"`
		Cursor        string `query:"cursor" maxLength:"4096"`
		Limit         int32  `query:"limit" default:"20" minimum:"1" maximum:"100"`
	}) (*out[OpenReviewPage], error) {
		var page OpenReviewPage
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			ar, err := e.introspectBearerTx(ctx, tx, in.Authorization, "public_reviews:read")
			if err != nil {
				return err
			}
			codec := app.Codec[string]{
				Key:      []byte(a.Config().CursorKey),
				MaxBytes: 256,
				Scope:    fmt.Sprintf("open.reviews:%s:%s:%d", ar.GetClient().GetID(), in.School, in.Limit),
			}
			var lastID string
			if in.Cursor != "" {
				if lastID, err = codec.Decode(in.Cursor); err != nil {
					return err
				}
			}
			q := sqlc.New(tx)
			exists, err := q.ActiveSchoolExists(ctx, in.School)
			if err != nil {
				return err
			}
			if !exists {
				return pgx.ErrNoRows
			}
			rows, err := q.ListOpenSchoolReviews(ctx, sqlc.ListOpenSchoolReviewsParams{
				School:   in.School,
				LastID:   lastID,
				PageSize: in.Limit + 1,
			})
			if err != nil {
				return err
			}
			page.Items = make([]OpenReview, 0, min(len(rows), int(in.Limit)))
			for i, r := range rows {
				if i == int(in.Limit) {
					page.NextCursor, err = codec.Encode(rows[i-1].ID)
					return err
				}
				ratings := map[string]int{}
				if len(r.Ratings) > 0 {
					_ = json.Unmarshal(r.Ratings, &ratings)
				}
				item := OpenReview{
					ID:               r.ID,
					ShortCode:        r.ShortCode,
					Kind:             r.Kind,
					TargetKind:       r.TargetKind,
					TargetID:         r.TargetID,
					TargetShortCode:  r.TargetShortCode,
					TargetName:       r.TargetName,
					Title:            r.Title,
					Body:             r.Body,
					Ratings:          ratings,
					AssessmentMethod: r.AssessmentMethod,
					Upvotes:          r.Upvotes,
					Downvotes:        r.Downvotes,
					ReplyCount:       r.ReplyCount,
					CreatedAt:        r.CreatedAt.Time,
				}
				if r.PublishedAt.Valid {
					t := r.PublishedAt.Time
					item.PublishedAt = &t
				}
				page.Items = append(page.Items, item)
			}
			return nil
		})
		return reply(page, err)
	})

	// Confidential client authenticated Open API: data deletion notices.
	app.Register(a, op("GET", "/api/v1/open/notices", "listOpenDeletionNotices"), oauthPublic, func(ctx context.Context, in *struct {
		Authorization string `header:"Authorization"`
		Status        string `query:"status" enum:"pending,deleted,retention_exception"`
		Cursor        string `query:"cursor" maxLength:"4096"`
		Limit         int32  `query:"limit" default:"20" minimum:"1" maximum:"100"`
	}) (*out[DeletionNoticePage], error) {
		var page DeletionNoticePage
		err := pgx.BeginTxFunc(ctx, a.Pool(), readOnlySnapshot, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			appRow, err := e.authenticateConfidentialClient(ctx, q, in.Authorization)
			if err != nil {
				return err
			}
			codec := app.Codec[appCursor]{
				Key:      []byte(a.Config().CursorKey),
				MaxBytes: 256,
				Scope:    timeCursorScope("open.notices", appRow.ID, in.Status, strconv.Itoa(int(in.Limit))),
			}
			var pos appCursor
			if in.Cursor != "" {
				if pos, err = codec.Decode(in.Cursor); err != nil {
					return err
				}
			}
			rows, err := q.ListAppDeletionNotices(ctx, sqlc.ListAppDeletionNoticesParams{
				AppID:    appRow.ID,
				Status:   in.Status,
				LastID:   pos.ID,
				LastTime: pgtype.Timestamptz{Time: pos.At, Valid: pos.ID != ""},
				PageSize: in.Limit + 1,
			})
			if err != nil {
				return err
			}
			page.Items = make([]DeletionNotice, 0, min(len(rows), int(in.Limit)))
			for i, r := range rows {
				if i == int(in.Limit) {
					prev := rows[i-1]
					page.NextCursor, err = codec.Encode(appCursor{At: prev.CreatedAt.Time, ID: prev.ID})
					return err
				}
				item := DeletionNotice{
					ID:              r.ID,
					AppID:           r.AppID,
					UserRef:         r.UserRef,
					Reason:          r.Reason,
					Acknowledgement: r.Acknowledgement,
					AckNote:         r.AckNote,
					CreatedAt:       r.CreatedAt.Time,
				}
				if r.AcknowledgedAt.Valid {
					t := r.AcknowledgedAt.Time
					item.AcknowledgedAt = &t
				}
				page.Items = append(page.Items, item)
			}
			return nil
		})
		return reply(page, err)
	})

	app.Register(a, op("POST", "/api/v1/open/notices/{id}/acknowledge", "acknowledgeOpenDeletionNotice"), oauthPublic, func(ctx context.Context, in *struct {
		app.ResourceID
		Authorization string `header:"Authorization"`
		Body          AcknowledgeNoticeBody
	}) (*out[DeletionNotice], error) {
		var notice DeletionNotice
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			appRow, err := e.authenticateConfidentialClient(ctx, q, in.Authorization)
			if err != nil {
				return err
			}
			existing, err := q.GetDeletionNoticeForApp(ctx, sqlc.GetDeletionNoticeForAppParams{
				ID:    in.ID,
				AppID: appRow.ID,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return app.NotFound()
			}
			if err != nil {
				return err
			}
			if existing.Acknowledgement != "pending" {
				return app.Conflict()
			}
			ackRow, err := q.AcknowledgeDeletionNotice(ctx, sqlc.AcknowledgeDeletionNoticeParams{
				ID:              in.ID,
				AppID:           appRow.ID,
				Acknowledgement: in.Body.Acknowledgement,
				AckNote:         strings.TrimSpace(in.Body.AckNote),
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return app.Conflict()
			}
			if err != nil {
				return err
			}
			notice = DeletionNotice{
				ID:              ackRow.ID,
				AppID:           ackRow.AppID,
				UserRef:         ackRow.UserRef,
				Reason:          ackRow.Reason,
				Acknowledgement: ackRow.Acknowledgement,
				AckNote:         ackRow.AckNote,
				CreatedAt:       ackRow.CreatedAt.Time,
			}
			if ackRow.AcknowledgedAt.Valid {
				t := ackRow.AcknowledgedAt.Time
				notice.AcknowledgedAt = &t
			}
			return nil
		})
		return reply(notice, err)
	})

	// Register extension-provided Open Data routes with shared Bearer + daily quota validation.
	requireBearer := func(ctx context.Context, tx pgx.Tx, authHeader, scope string) (app.OpenBearerContext, error) {
		ar, err := e.introspectBearerTx(ctx, tx, authHeader, scope)
		if err != nil {
			return app.OpenBearerContext{}, err
		}
		appID := ""
		if oc, ok := ar.GetClient().(*oauthClient); ok {
			appID = oc.appID
		}
		sub := ""
		if sess := ar.GetSession(); sess != nil {
			sub = sess.GetSubject()
		}
		return app.OpenBearerContext{
			AppID:         appID,
			ClientID:      ar.GetClient().GetID(),
			SubjectUserID: sub,
			Scopes:        []string(ar.GetGrantedScopes()),
		}, nil
	}
	for _, provider := range a.OpenDataProviders() {
		provider.RegisterOpenRoutes(a, requireBearer)
	}
}
