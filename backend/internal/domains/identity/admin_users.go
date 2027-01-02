package identity

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type AdminUserItem struct {
	ID                     string     `json:"id" format:"uuid"`
	Username               string     `json:"username"`
	DisplayName            string     `json:"display_name"`
	Status                 string     `json:"status" enum:"active,closing,disabled"`
	PreferredSchool        string     `json:"preferred_school"`
	AvatarReviewState      string     `json:"avatar_review_state"`
	DisplayNameReviewState string     `json:"display_name_review_state"`
	ActiveSessionCount     int64      `json:"active_session_count"`
	RoleCodes              []string   `json:"role_codes" nullable:"false"`
	ClosureRequestedAt     *time.Time `json:"closure_requested_at,omitempty"`
	ClosureEffectiveAt     *time.Time `json:"closure_effective_at,omitempty"`
	CreatedAt              time.Time  `json:"created_at"`
	UpdatedAt              time.Time  `json:"updated_at"`
}

type AdminUserPage struct {
	Items      []AdminUserItem `json:"items" nullable:"false"`
	NextCursor string          `json:"next_cursor,omitempty"`
}

type AdminUserDetail struct {
	AdminUserItem
	PreferredLocale string `json:"preferred_locale"`
	ReviewCount     int64  `json:"review_count"`
	ResourceCount   int64  `json:"resource_count"`
	PostCount       int64  `json:"post_count"`
	GroupCount      int64  `json:"group_count"`
}

type AdminUserSession struct {
	ID          string    `json:"id" format:"uuid"`
	AuthKind    string    `json:"auth_kind" enum:"cookie,bearer"`
	ClientKind  string    `json:"client_kind" enum:"web,miniprogram,native"`
	DeviceLabel string    `json:"device_label"`
	CreatedAt   time.Time `json:"created_at"`
	ExpiresAt   time.Time `json:"expires_at"`
}

type AdminClosureItem struct {
	ClosureBlockedAt     *time.Time `json:"closure_blocked_at,omitempty"`
	ClosureBlockedReason string     `json:"closure_blocked_reason,omitempty"`
	ID                   string     `json:"id" format:"uuid"`
	Username             string     `json:"username"`
	DisplayName          string     `json:"display_name"`
	Status               string     `json:"status" enum:"closing,disabled"`
	Actionable           bool       `json:"actionable"`
	ClosureRequestedAt   *time.Time `json:"closure_requested_at,omitempty"`
	ClosureEffectiveAt   *time.Time `json:"closure_effective_at,omitempty"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

type AdminClosurePage struct {
	Items      []AdminClosureItem `json:"items" nullable:"false"`
	NextCursor string             `json:"next_cursor,omitempty"`
}

type ProfileScreeningSettings struct {
	NicknameEnabled bool      `json:"nickname_enabled"`
	NicknameRule    string    `json:"nickname_rule" enum:"pass,reject,refer"`
	AvatarEnabled   bool      `json:"avatar_enabled"`
	AvatarRule      string    `json:"avatar_rule" enum:"pass,reject,refer"`
	Revision        int32     `json:"revision"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type updateScreeningInput struct {
	Body struct {
		appcore.ExpectedRevision
		appcore.ReasonInput
		NicknameEnabled bool   `json:"nickname_enabled"`
		NicknameRule    string `json:"nickname_rule" enum:"pass,reject,refer"`
		AvatarEnabled   bool   `json:"avatar_enabled"`
		AvatarRule      string `json:"avatar_rule" enum:"pass,reject,refer"`
	}
}

type RevokeResult struct {
	Revoked int64 `json:"revoked"`
}

type timeCursor struct {
	At time.Time
	ID string
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func (a *routes) adminUserRoutes() {
	appcore.Register(a.API, op("GET", "/api/v1/admin/closures/audit", "closureAudit"), appcore.AdminPolicy("platform.audit.read", appcore.ScopeGlobal), func(ctx context.Context, _ *struct{}) (*output[ClosureAudit], error) {
		if !appcore.CurrentSession(ctx).Allows("users.read", appcore.GlobalScope) {
			return nil, appcore.Forbidden()
		}
		rows, err := a.Queries().ClosureAudit(ctx)
		if err != nil {
			return nil, err
		}
		result := ClosureAudit{Items: []ClosureEvent{}}
		for _, r := range rows {
			result.Items = append(result.Items, ClosureEvent{r.EventID, r.TargetID, r.Action, r.CreatedAt.Time})
		}
		return &output[ClosureAudit]{Body: result}, nil
	})
	usersRead := appcore.AdminPolicy("users.read", appcore.ScopeGlobal)
	usersManage := appcore.AdminPolicy("users.manage", appcore.ScopeGlobal)
	sessionsRead := appcore.AdminPolicy("sessions.read", appcore.ScopeGlobal)
	sessionsManage := appcore.AdminPolicy("sessions.manage", appcore.ScopeGlobal)
	screeningRead := appcore.AdminPolicy("profiles.screening.manage", appcore.ScopeGlobal)
	screeningRead.Cache = appcore.CachePrivateETag
	screeningWrite := appcore.AdminPolicy("profiles.screening.manage", appcore.ScopeGlobal)

	appcore.Register(a.API, op("GET", "/api/v1/admin/users", "listAdminUsers"), usersRead, func(ctx context.Context, in *struct {
		Q      string `query:"q" maxLength:"128"`
		Status string `query:"status" enum:"active,closing,disabled"`
		Cursor string `query:"cursor" maxLength:"4096"`
		Limit  int32  `query:"limit" default:"30" minimum:"1" maximum:"100"`
	}) (*output[AdminUserPage], error) {
		qText := strings.TrimSpace(in.Q)
		codec := appcore.Codec[timeCursor]{
			Key:      []byte(a.Config().CursorKey),
			MaxBytes: 256,
			Scope:    fmt.Sprintf("admin.users:%s:%s:%s:%d", appcore.Current(ctx).ID, in.Status, qText, in.Limit),
		}
		var pos timeCursor
		var err error
		if in.Cursor != "" {
			if pos, err = codec.Decode(in.Cursor); err != nil {
				return nil, err
			}
		}
		rows, err := a.Queries().ListAdminUsers(ctx, sqlc.ListAdminUsersParams{
			Status:   in.Status,
			Query:    qText,
			LastID:   pos.ID,
			LastTime: pgtype.Timestamptz{Time: pos.At, Valid: pos.ID != ""},
			PageSize: in.Limit + 1,
		})
		if err != nil {
			return nil, appcore.ResourceError(err)
		}
		page := AdminUserPage{Items: make([]AdminUserItem, 0, min(len(rows), int(in.Limit)))}
		for i, r := range rows {
			if i == int(in.Limit) {
				prev := rows[i-1]
				page.NextCursor, err = codec.Encode(timeCursor{At: prev.CreatedAt.Time, ID: prev.ID})
				return &output[AdminUserPage]{page}, err
			}
			item := AdminUserItem{
				ID:                     r.ID,
				Username:               r.Username,
				DisplayName:            r.DisplayName,
				Status:                 r.Status,
				PreferredSchool:        r.PreferredSchool,
				AvatarReviewState:      r.AvatarReviewState,
				DisplayNameReviewState: r.DisplayNameReviewState,
				ActiveSessionCount:     r.ActiveSessionCount,
				RoleCodes:              nonNilStrings(r.RoleCodes),
				CreatedAt:              r.CreatedAt.Time,
				UpdatedAt:              r.UpdatedAt.Time,
			}
			if r.ClosureRequestedAt.Valid {
				t := r.ClosureRequestedAt.Time
				item.ClosureRequestedAt = &t
			}
			if r.ClosureEffectiveAt.Valid {
				t := r.ClosureEffectiveAt.Time
				item.ClosureEffectiveAt = &t
			}
			page.Items = append(page.Items, item)
		}
		return &output[AdminUserPage]{page}, nil
	})

	appcore.Register(a.API, op("GET", "/api/v1/admin/users/{id}", "getAdminUser"), usersRead, func(ctx context.Context, in *appcore.ResourceID) (*output[AdminUserDetail], error) {
		r, err := a.Queries().GetAdminUserDetail(ctx, in.ID)
		if err != nil {
			return nil, appcore.ResourceError(err)
		}
		item := AdminUserDetail{
			AdminUserItem: AdminUserItem{
				ID:                     r.ID,
				Username:               r.Username,
				DisplayName:            r.DisplayName,
				Status:                 r.Status,
				PreferredSchool:        r.PreferredSchool,
				AvatarReviewState:      r.AvatarReviewState,
				DisplayNameReviewState: r.DisplayNameReviewState,
				ActiveSessionCount:     r.ActiveSessionCount,
				RoleCodes:              nonNilStrings(r.RoleCodes),
				CreatedAt:              r.CreatedAt.Time,
				UpdatedAt:              r.UpdatedAt.Time,
			},
			PreferredLocale: r.PreferredLocale,
			ReviewCount:     r.ReviewCount,
			ResourceCount:   r.ResourceCount,
			PostCount:       r.PostCount,
			GroupCount:      r.GroupCount,
		}
		if r.ClosureRequestedAt.Valid {
			t := r.ClosureRequestedAt.Time
			item.ClosureRequestedAt = &t
		}
		if r.ClosureEffectiveAt.Valid {
			t := r.ClosureEffectiveAt.Time
			item.ClosureEffectiveAt = &t
		}
		return &output[AdminUserDetail]{item}, nil
	})

	appcore.Register(a.API, op("GET", "/api/v1/admin/users/{id}/sessions", "listAdminUserSessions"), sessionsRead, func(ctx context.Context, in *appcore.ResourceID) (*output[[]AdminUserSession], error) {
		if _, err := a.Queries().AdminUserExists(ctx, in.ID); err != nil {
			return nil, appcore.ResourceError(err)
		}
		rows, err := a.Queries().ListUserSessionsAdmin(ctx, in.ID)
		if err != nil {
			return nil, appcore.ResourceError(err)
		}
		items := make([]AdminUserSession, 0, len(rows))
		for _, r := range rows {
			items = append(items, AdminUserSession{
				ID:          r.ID,
				AuthKind:    r.AuthKind,
				ClientKind:  r.ClientKind,
				DeviceLabel: r.DeviceLabel,
				CreatedAt:   r.CreatedAt.Time,
				ExpiresAt:   r.ExpiresAt.Time,
			})
		}
		return &output[[]AdminUserSession]{items}, nil
	})

	appcore.Register(a.API, op("DELETE", "/api/v1/admin/users/{id}/sessions/{session_id}", "revokeAdminUserSession"), sessionsManage, func(ctx context.Context, in *struct {
		appcore.ResourceID
		SessionID string `path:"session_id" format:"uuid"`
		Body      *appcore.ReasonInput
	}) (*output[RevokeResult], error) {
		var revoked int64
		err := a.Audited(ctx, in.Body.Value(), func(tx pgx.Tx) (appcore.AuditEvent, error) {
			if err := sqlc.New(tx).LockProfileUsers(ctx, []string{in.ID}); err != nil {
				return appcore.AuditEvent{}, err
			}
			if _, err := appcore.AuthorizeInTx(ctx, tx, "sessions.manage", appcore.GlobalScope, in.Body.Value()); err != nil {
				return appcore.AuditEvent{}, err
			}
			n, err := sqlc.New(tx).AdminRevokeSession(ctx, sqlc.AdminRevokeSessionParams{Uid: in.ID, Sid: in.SessionID})
			if err != nil {
				return appcore.AuditEvent{}, err
			}
			if n == 0 {
				return appcore.AuditEvent{}, appcore.NotFound()
			}
			revoked = n
			return appcore.AuditEvent{
				Action: "sessions.revoke",
				Kind:   "user",
				Target: in.ID,
				Scope:  appcore.GlobalScope,
				After:  map[string]any{"session_id": in.SessionID, "revoked": n},
			}, nil
		})
		return &output[RevokeResult]{RevokeResult{Revoked: revoked}}, err
	})

	appcore.Register(a.API, op("POST", "/api/v1/admin/users/{id}/sessions/revoke-all", "revokeAllAdminUserSessions"), sessionsManage, func(ctx context.Context, in *struct {
		appcore.ResourceID
		Body *appcore.ReasonInput
	}) (*output[RevokeResult], error) {
		var revoked int64
		err := a.Audited(ctx, in.Body.Value(), func(tx pgx.Tx) (appcore.AuditEvent, error) {
			if err := sqlc.New(tx).LockProfileUsers(ctx, []string{in.ID}); err != nil {
				return appcore.AuditEvent{}, err
			}
			if _, err := appcore.AuthorizeInTx(ctx, tx, "sessions.manage", appcore.GlobalScope, in.Body.Value()); err != nil {
				return appcore.AuditEvent{}, err
			}
			if _, err := sqlc.New(tx).AdminUserExists(ctx, in.ID); err != nil {
				return appcore.AuditEvent{}, err
			}
			n, err := sqlc.New(tx).AdminRevokeAllUserSessions(ctx, in.ID)
			if err != nil {
				return appcore.AuditEvent{}, err
			}
			revoked = n
			return appcore.AuditEvent{
				Action: "sessions.revoke_all",
				Kind:   "user",
				Target: in.ID,
				Scope:  appcore.GlobalScope,
				After:  map[string]any{"revoked": n},
			}, nil
		})
		return &output[RevokeResult]{RevokeResult{Revoked: revoked}}, err
	})

	appcore.Register(a.API, op("GET", "/api/v1/admin/closures", "listAdminClosures"), usersRead, func(ctx context.Context, in *struct {
		Status     string `query:"status" enum:"closing,disabled"`
		Actionable bool   `query:"actionable"`
		Cursor     string `query:"cursor" maxLength:"4096"`
		Limit      int32  `query:"limit" default:"30" minimum:"1" maximum:"100"`
	}) (*output[AdminClosurePage], error) {
		codec := appcore.Codec[timeCursor]{
			Key:      []byte(a.Config().CursorKey),
			MaxBytes: 256,
			Scope:    fmt.Sprintf("admin.closures:%s:%s:%t:%d", appcore.Current(ctx).ID, in.Status, in.Actionable, in.Limit),
		}
		var pos timeCursor
		var err error
		if in.Cursor != "" {
			if pos, err = codec.Decode(in.Cursor); err != nil {
				return nil, err
			}
		}
		rows, err := a.Queries().ListAdminClosures(ctx, sqlc.ListAdminClosuresParams{
			Status:         in.Status,
			ActionableOnly: in.Actionable,
			LastID:         pos.ID,
			LastTime:       pgtype.Timestamptz{Time: pos.At, Valid: pos.ID != ""},
			PageSize:       in.Limit + 1,
		})
		if err != nil {
			return nil, appcore.ResourceError(err)
		}
		page := AdminClosurePage{Items: make([]AdminClosureItem, 0, min(len(rows), int(in.Limit)))}
		for i, r := range rows {
			if i == int(in.Limit) {
				prev := rows[i-1]
				page.NextCursor, err = codec.Encode(timeCursor{At: prev.UpdatedAt.Time, ID: prev.ID})
				return &output[AdminClosurePage]{page}, err
			}
			item := AdminClosureItem{
				ID:          r.ID,
				Username:    r.Username,
				DisplayName: r.DisplayName,
				Status:      r.Status,
				Actionable:  r.Actionable,
				UpdatedAt:   r.UpdatedAt.Time,
			}
			if r.ClosureBlockedAt.Valid {
				item.ClosureBlockedAt = &r.ClosureBlockedAt.Time
				item.ClosureBlockedReason = r.ClosureBlockedReason
			}
			if r.ClosureRequestedAt.Valid {
				t := r.ClosureRequestedAt.Time
				item.ClosureRequestedAt = &t
			}
			if r.ClosureEffectiveAt.Valid {
				t := r.ClosureEffectiveAt.Time
				item.ClosureEffectiveAt = &t
			}
			page.Items = append(page.Items, item)
		}
		return &output[AdminClosurePage]{page}, nil
	})

	appcore.Register(a.API, op("POST", "/api/v1/admin/closures/{id}/cancel", "adminCancelClosure"), usersManage, func(ctx context.Context, in *struct {
		appcore.ResourceID
		Body *appcore.ReasonInput
	}) (*struct{}, error) {
		err := a.Audited(ctx, in.Body.Value(), func(tx pgx.Tx) (appcore.AuditEvent, error) {
			q := sqlc.New(tx)
			state, err := q.LockClosure(ctx, in.ID)
			if err != nil {
				return appcore.AuditEvent{}, err
			}
			actor, err := appcore.AuthorizeInTx(ctx, tx, "users.manage", appcore.GlobalScope, in.Body.Value())
			if err != nil {
				return appcore.AuditEvent{}, err
			}
			var token string
			if state.Expired && state.ClosureBlockedReason != "" {
				if !actor.IsSuperAdmin {
					return appcore.AuditEvent{}, appcore.Forbidden()
				}
				token, err = q.CancelBlockedClosure(ctx, in.ID)
			} else {
				token, err = q.CancelClosure(ctx, in.ID)
			}
			if errors.Is(err, pgx.ErrNoRows) {
				return appcore.AuditEvent{}, appcore.Conflict()
			}
			if err != nil {
				return appcore.AuditEvent{}, err
			}
			if err := a.notifyClosure(ctx, tx, in.ID, "account.closure_cancelled", token); err != nil {
				return appcore.AuditEvent{}, err
			}
			return appcore.AuditEvent{
				Action: "account.closure.admin_cancel",
				Kind:   "user",
				Target: in.ID,
				Scope:  appcore.GlobalScope,
				Before: map[string]any{"status": state.Status, "blocker": state.ClosureBlockedReason},
				After:  map[string]any{"status": "active"},
			}, nil
		})
		return &struct{}{}, err
	})

	appcore.Register(a.API, op("POST", "/api/v1/admin/closures/{id}/retry", "adminRetryClosure"), usersManage, func(ctx context.Context, in *struct {
		appcore.ResourceID
		Body *appcore.ReasonInput
	}) (*struct{}, error) {
		return &struct{}{}, a.RetryBlockedClosure(ctx, in.ID, in.Body.Value())
	})

	appcore.Register(a.API, op("GET", "/api/v1/admin/profile-screening", "getProfileScreening"), screeningRead, func(ctx context.Context, _ *struct{}) (*output[ProfileScreeningSettings], error) {
		row, err := a.Queries().GetProfileScreeningSettings(ctx)
		if err != nil {
			return nil, appcore.ResourceError(err)
		}
		return &output[ProfileScreeningSettings]{ProfileScreeningSettings{
			NicknameEnabled: row.NicknameEnabled,
			NicknameRule:    row.NicknameRule,
			AvatarEnabled:   row.AvatarEnabled,
			AvatarRule:      row.AvatarRule,
			Revision:        row.Revision,
			UpdatedAt:       row.UpdatedAt.Time,
		}}, nil
	})

	appcore.Register(a.API, op("PUT", "/api/v1/admin/profile-screening", "updateProfileScreening"), screeningWrite, func(ctx context.Context, in *updateScreeningInput) (*output[ProfileScreeningSettings], error) {
		var out ProfileScreeningSettings
		err := a.Audited(ctx, in.Body.Reason, func(tx pgx.Tx) (appcore.AuditEvent, error) {
			before, err := sqlc.New(tx).LockProfileScreeningSettings(ctx)
			if err != nil {
				return appcore.AuditEvent{}, err
			}
			if _, err := appcore.AuthorizeInTx(ctx, tx, "profiles.screening.manage", appcore.GlobalScope, in.Body.Reason); err != nil {
				return appcore.AuditEvent{}, err
			}
			if before.Revision != in.Body.Expected {
				return appcore.AuditEvent{}, appcore.Conflict()
			}
			row, err := sqlc.New(tx).UpdateProfileScreeningSettings(ctx, sqlc.UpdateProfileScreeningSettingsParams{
				NicknameEnabled: in.Body.NicknameEnabled,
				NicknameRule:    in.Body.NicknameRule,
				AvatarEnabled:   in.Body.AvatarEnabled,
				AvatarRule:      in.Body.AvatarRule,
				ActorID:         appcore.Current(ctx).ID,
				Expected:        in.Body.Expected,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return appcore.AuditEvent{}, appcore.Conflict()
			}
			if err != nil {
				return appcore.AuditEvent{}, err
			}
			out = ProfileScreeningSettings{
				NicknameEnabled: row.NicknameEnabled,
				NicknameRule:    row.NicknameRule,
				AvatarEnabled:   row.AvatarEnabled,
				AvatarRule:      row.AvatarRule,
				Revision:        row.Revision,
				UpdatedAt:       row.UpdatedAt.Time,
			}
			return appcore.AuditEvent{
				Action: "profiles.screening.update",
				Kind:   "profile_screening_settings",
				Target: "singleton",
				Scope:  appcore.GlobalScope,
				Before: before,
				After:  out,
			}, nil
		})
		return &output[ProfileScreeningSettings]{out}, err
	})

	appcore.Register(a.API, attachment.ImageOperation("/api/v1/admin/profiles/{id}/pending-avatar", "previewPendingProfileAvatar"), appcore.AdminPolicy("moderation.decide", appcore.ScopeResource), func(ctx context.Context, in *appcore.ResourceID) (*attachment.StreamResponse, error) {
		if !appcore.CurrentSession(ctx).Allows("moderation.decide", appcore.ModuleScope("*", "*", "profiles")) {
			return nil, appcore.Forbidden()
		}
		if a.storage == nil {
			return nil, appcore.NotFound()
		}
		row, err := a.Queries().GetPendingAvatarAsset(ctx, in.ID)
		if err != nil {
			return nil, appcore.ResourceError(err)
		}
		if !attachment.RasterImage(row.MimeType) || row.SizeBytes > attachment.ProfileAvatarMax {
			return nil, appcore.NotFound()
		}
		f, err := a.storage.OpenBlob(ctx, a.Pool(), row.BlobID)
		if errors.Is(err, objectstore.ErrNotFound) {
			return nil, appcore.NotFound()
		}
		if err != nil {
			return nil, err
		}
		return attachment.Stream(row.Filename, row.MimeType, true, 0, row.SizeBytes, row.SizeBytes, false, func(w io.Writer) error {
			defer func() { _ = f.Close() }()
			_, err := io.CopyN(w, f, row.SizeBytes)
			return err
		}), nil
	})
}

type ClosureAudit struct {
	Items []ClosureEvent `json:"items" nullable:"false"`
}
type ClosureEvent struct {
	ID     string    `json:"id"`
	User   string    `json:"user_id"`
	Action string    `json:"action"`
	At     time.Time `json:"at"`
}
