package identity

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Privacy struct {
	ShowAvatar     bool `json:"show_avatar"`
	ShowBio        bool `json:"show_bio"`
	ShowSchool     bool `json:"show_school"`
	ShowBadge      bool `json:"show_badge"`
	ShowDepartment bool `json:"show_department"`
	ShowGrade      bool `json:"show_grade"`
	ShowReviews    bool `json:"show_reviews"`
	ShowResources  bool `json:"show_resources"`
}

func defaultPrivacy() Privacy {
	return Privacy{
		ShowAvatar:     true,
		ShowBio:        true,
		ShowSchool:     true,
		ShowBadge:      true,
		ShowDepartment: true,
		ShowGrade:      false,
		ShowReviews:    true,
		ShowResources:  true,
	}
}

type PrivacyPatch struct {
	ShowAvatar     *bool `json:"show_avatar,omitempty"`
	ShowBio        *bool `json:"show_bio,omitempty"`
	ShowSchool     *bool `json:"show_school,omitempty"`
	ShowBadge      *bool `json:"show_badge,omitempty"`
	ShowDepartment *bool `json:"show_department,omitempty"`
	ShowGrade      *bool `json:"show_grade,omitempty"`
	ShowReviews    *bool `json:"show_reviews,omitempty"`
	ShowResources  *bool `json:"show_resources,omitempty"`
}

type GroupCardConsent struct {
	School     bool `json:"school"`
	Grade      bool `json:"grade"`
	Department bool `json:"department"`
	Name       bool `json:"name"`
	StudentID  bool `json:"student_id"`
	Gender     bool `json:"gender"`
	Nickname   bool `json:"nickname"`
}

type GroupCardConsentPatch struct {
	School     *bool `json:"school,omitempty"`
	Grade      *bool `json:"grade,omitempty"`
	Department *bool `json:"department,omitempty"`
	Name       *bool `json:"name,omitempty"`
	StudentID  *bool `json:"student_id,omitempty"`
	Gender     *bool `json:"gender,omitempty"`
	Nickname   *bool `json:"nickname,omitempty"`
}

type Profile struct {
	Username               string           `json:"username"`
	DisplayName            string           `json:"display_name"`
	AvatarURL              string           `json:"avatar_url"`
	AvatarAssetID          string           `json:"avatar_asset_id,omitempty"`
	PendingAvatarAssetID   string           `json:"pending_avatar_asset_id,omitempty"`
	AvatarReviewState      string           `json:"avatar_review_state" enum:",pending,rejected"`
	PendingDisplayName     string           `json:"pending_display_name,omitempty"`
	DisplayNameReviewState string           `json:"display_name_review_state" enum:",pending,rejected"`
	ProfileRevision        int32            `json:"profile_revision"`
	Bio                    string           `json:"bio"`
	PreferredSchool        string           `json:"preferred_school"`
	PreferredLocale        string           `json:"preferred_locale"`
	Privacy                Privacy          `json:"privacy_settings"`
	GroupCardConsent       GroupCardConsent `json:"group_card_consent"`
	UsernameChangedAt      *time.Time       `json:"username_changed_at" nullable:"true"`
	ClosureEffectiveAt     *time.Time       `json:"closure_effective_at" nullable:"true"`
}

type profileInput struct {
	Body struct {
		Username         *string                `json:"username,omitempty" pattern:"^[a-z][a-z0-9_]{2,31}$"`
		DisplayName      *string                `json:"display_name,omitempty" minLength:"1" maxLength:"80"`
		AvatarURL        *string                `json:"avatar_url,omitempty" maxLength:"1024" pattern:"^(https://[^[:space:]]+)?$"`
		AvatarAssetID    *string                `json:"avatar_asset_id,omitempty" format:"uuid"`
		ClearAvatar      bool                   `json:"clear_avatar,omitempty"`
		Bio              *string                `json:"bio,omitempty" maxLength:"500"`
		PreferredSchool  *string                `json:"preferred_school,omitempty" maxLength:"100"`
		PreferredLocale  *string                `json:"preferred_locale,omitempty" enum:"zh-CN,en-US,fr-FR,ru-RU,ja-JP,ko-KR,es-ES,ar-EG"`
		Privacy          *PrivacyPatch          `json:"privacy_settings,omitempty"`
		GroupCardConsent *GroupCardConsentPatch `json:"group_card_consent,omitempty"`
	}
}

func profile(ctx context.Context, q *sqlc.Queries) (*output[Profile], error) {
	row, err := q.Profile(ctx, appcore.Current(ctx).ID)
	if err != nil {
		return nil, appcore.ResourceError(err)
	}
	p := Profile{
		Username:               row.Username,
		DisplayName:            row.DisplayName,
		AvatarURL:              row.AvatarUrl,
		AvatarAssetID:          row.AvatarAssetID,
		PendingAvatarAssetID:   row.PendingAvatarAssetID,
		AvatarReviewState:      row.AvatarReviewState,
		PendingDisplayName:     row.PendingDisplayName,
		DisplayNameReviewState: row.DisplayNameReviewState,
		ProfileRevision:        row.ProfileRevision,
		Bio:                    row.Bio,
		PreferredSchool:        row.PreferredSchool,
		PreferredLocale:        row.PreferredLocale,
		Privacy:                defaultPrivacy(),
	}
	if row.UsernameChangedAt.Valid {
		p.UsernameChangedAt = &row.UsernameChangedAt.Time
	}
	if row.ClosureEffectiveAt.Valid {
		p.ClosureEffectiveAt = &row.ClosureEffectiveAt.Time
	}
	if err = json.Unmarshal(row.PrivacySettings, &p.Privacy); err != nil {
		return nil, err
	}
	if len(row.GroupCardConsent) > 0 {
		if err = json.Unmarshal(row.GroupCardConsent, &p.GroupCardConsent); err != nil {
			return nil, err
		}
	}
	return &output[Profile]{p}, nil
}

func optionalText(v *string) pgtype.Text {
	if v == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *v, Valid: true}
}

func reservedUsername(name string) bool {
	return strings.HasPrefix(strings.ToLower(name), "deleted_")
}

func (a *routes) updateProfile(ctx context.Context, in *profileInput) (*output[Profile], error) {
	v := in.Body
	if v.Username != nil && reservedUsername(*v.Username) {
		return nil, appcore.NewError(400, "invalid", "Reserved username")
	}
	if v.DisplayName != nil {
		trimmed := strings.TrimSpace(*v.DisplayName)
		if trimmed == "" {
			return nil, appcore.Invalid()
		}
		v.DisplayName = &trimmed
	}
	if v.ClearAvatar && (v.AvatarAssetID != nil || v.AvatarURL != nil) {
		return nil, appcore.Invalid()
	}
	uid := appcore.Current(ctx).ID
	args := sqlc.UpdateProfileParams{
		Uid:             uid,
		Username:        optionalText(v.Username),
		Bio:             optionalText(v.Bio),
		PreferredSchool: optionalText(v.PreferredSchool),
		PreferredLocale: optionalText(v.PreferredLocale),
		ClearAvatar:     v.ClearAvatar,
	}
	if v.Privacy != nil {
		data, err := json.Marshal(v.Privacy)
		if err != nil {
			return nil, err
		}
		args.PrivacySettings = data
	}
	if v.GroupCardConsent != nil {
		data, err := json.Marshal(v.GroupCardConsent)
		if err != nil {
			return nil, err
		}
		args.GroupCardConsent = data
	}
	days, err := appcore.GlobalPolicy(ctx, a.Store(), appcore.RenameDays)
	if err != nil {
		return nil, err
	}
	var result *output[Profile]
	err = pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		if err := appcore.LockUserInTx(ctx, tx, uid, appcore.UserActiveOnly); err != nil {
			return err
		}
		q := sqlc.New(tx)
		screening, err := q.GetProfileScreeningSettings(ctx)
		if err != nil {
			return err
		}
		current, err := q.Profile(ctx, uid)
		if err != nil {
			return err
		}
		if v.Username != nil {
			history, err := q.UsernameHistory(ctx, uid)
			if err != nil {
				return err
			}
			old, changedAt := history.Username, history.UsernameChangedAt
			if old != *v.Username && days > 0 && changedAt.Valid && time.Since(changedAt.Time) < time.Duration(days)*24*time.Hour {
				return appcore.NewError(429, "rate_limited", "Username change cooldown active")
			}
		}

		// Handle display name screening
		referNickname := false
		if v.DisplayName != nil && *v.DisplayName != current.DisplayName {
			if screening.NicknameEnabled {
				switch screening.NicknameRule {
				case "reject":
					return appcore.Invalid()
				case "refer":
					referNickname = true
				default:
					args.DisplayName = optionalText(v.DisplayName)
				}
			} else {
				args.DisplayName = optionalText(v.DisplayName)
			}
		}

		// Handle avatar upload / external URL / clear
		referAvatar := false
		var pendingAvatarAssetID string
		releaseOldAvatar := v.ClearAvatar
		if v.AvatarAssetID != nil {
			assetRow, err := q.LockProfileAvatarAsset(ctx, sqlc.LockProfileAvatarAssetParams{ID: *v.AvatarAssetID, Uid: uid})
			if err != nil {
				return err
			}
			if !attachment.RasterImage(assetRow.MimeType) || assetRow.SizeBytes > attachment.ProfileAvatarMax {
				return appcore.Invalid()
			}
			if err := q.ActivateProfileAvatarAsset(ctx, sqlc.ActivateProfileAvatarAssetParams{Uid: uid, ID: assetRow.ID}); err != nil {
				return err
			}
			if screening.AvatarEnabled {
				switch screening.AvatarRule {
				case "reject":
					return appcore.Invalid()
				case "refer":
					referAvatar = true
					pendingAvatarAssetID = assetRow.ID
				default:
					args.SetAvatarAsset = true
					args.AvatarAssetID = assetRow.ID
					empty := ""
					args.AvatarUrl = optionalText(&empty)
					releaseOldAvatar = true
				}
			} else {
				args.SetAvatarAsset = true
				args.AvatarAssetID = assetRow.ID
				empty := ""
				args.AvatarUrl = optionalText(&empty)
				releaseOldAvatar = true
			}
		} else if v.AvatarURL != nil && !v.ClearAvatar {
			if screening.AvatarEnabled && *v.AvatarURL != "" && *v.AvatarURL != current.AvatarUrl {
				if screening.AvatarRule == "reject" {
					return appcore.Invalid()
				}
			}
			args.AvatarUrl = optionalText(v.AvatarURL)
			if *v.AvatarURL != "" {
				args.SetAvatarAsset = true
				args.AvatarAssetID = ""
				releaseOldAvatar = true
			}
		}

		if err := q.UpdateProfile(ctx, args); err != nil {
			return err
		}
		if args.DisplayName.Valid {
			if err := q.FailProfileTasksByKind(ctx, sqlc.FailProfileTasksByKindParams{Kind: "profile_nickname", Uid: uid}); err != nil {
				return err
			}
		}
		if args.ClearAvatar || args.SetAvatarAsset {
			if err := q.FailProfileTasksByKind(ctx, sqlc.FailProfileTasksByKindParams{Kind: "profile_avatar", Uid: uid}); err != nil {
				return err
			}
		}
		if referNickname {
			if err := q.FailProfileTasksByKind(ctx, sqlc.FailProfileTasksByKindParams{Kind: "profile_nickname", Uid: uid}); err != nil {
				return err
			}
			sub, err := q.SubmitPendingDisplayName(ctx, sqlc.SubmitPendingDisplayNameParams{
				DisplayName: *v.DisplayName,
				Uid:         uid,
			})
			if err != nil {
				return err
			}
			payload, _ := json.Marshal(map[string]string{"pending_display_name": *v.DisplayName})
			if _, err := moderation.Enqueue(ctx, tx, sqlc.QueueTaskParams{
				Module:     "profiles",
				Kind:       "profile_nickname",
				Target:     uid,
				Revision:   sub.ProfileRevision,
				Reporter:   uid,
				Payload:    payload,
				SearchText: sub.Username + " " + *v.DisplayName,
			}); err != nil {
				return err
			}
		}
		if referAvatar {
			if err := q.FailProfileTasksByKind(ctx, sqlc.FailProfileTasksByKindParams{Kind: "profile_avatar", Uid: uid}); err != nil {
				return err
			}
			sub, err := q.SubmitPendingAvatar(ctx, sqlc.SubmitPendingAvatarParams{
				AssetID: pendingAvatarAssetID,
				Uid:     uid,
			})
			if err != nil {
				return err
			}
			payload, _ := json.Marshal(map[string]string{"pending_avatar_asset_id": pendingAvatarAssetID})
			if _, err := moderation.Enqueue(ctx, tx, sqlc.QueueTaskParams{
				Module:     "profiles",
				Kind:       "profile_avatar",
				Target:     uid,
				Revision:   sub.ProfileRevision,
				Reporter:   uid,
				Payload:    payload,
				SearchText: sub.Username,
			}); err != nil {
				return err
			}
			releaseOldAvatar = true
		}
		if releaseOldAvatar {
			if err := attachment.Release(ctx, tx, uid, "identity", uid); err != nil {
				return err
			}
		}
		result, err = profile(ctx, q)
		return err
	})
	return result, appcore.ResourceError(err)
}

type closure struct {
	EffectiveAt time.Time `json:"closure_effective_at"`
}

func (a *routes) notifyClosure(ctx context.Context, tx pgx.Tx, uid, key, token string) error {
	return a.NotifyTx(ctx, tx, appcore.NotificationEvent{OwnerID: uid, SourceModule: "identity", TargetKind: "account",
		TitleKey: key, DedupKey: "closure:" + uid + ":" + key + ":" + token})
}

func (a *routes) requestClosure(ctx context.Context, _ *struct{}) (*output[closure], error) {
	days, err := appcore.GlobalPolicy(ctx, a.Store(), appcore.ClosureDays)
	if err != nil {
		return nil, err
	}
	uid := appcore.Current(ctx).ID
	var request sqlc.RequestClosureRow
	err = pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		if err := appcore.GuardClosure(ctx, tx, uid); err != nil {
			return err
		}
		var e error
		request, e = sqlc.New(tx).RequestClosure(ctx, sqlc.RequestClosureParams{Uid: uid, Days: int32(days)})
		if e != nil {
			return e
		}
		return a.notifyClosure(ctx, tx, uid, "account.closure_requested", request.Token)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, appcore.Conflict()
	}
	return &output[closure]{closure{request.ClosureEffectiveAt.Time}}, err
}

func (a *routes) cancelClosure(ctx context.Context, _ *struct{}) (*struct{}, error) {
	uid := appcore.Current(ctx).ID
	err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		if err := appcore.LockUserInTx(ctx, tx, uid, appcore.UserAllowClosing); err != nil {
			return err
		}
		token, err := sqlc.New(tx).CancelClosure(ctx, uid)
		if errors.Is(err, pgx.ErrNoRows) {
			return appcore.Conflict()
		}
		if err != nil {
			return err
		}
		return a.notifyClosure(ctx, tx, uid, "account.closure_cancelled", token)
	})
	return &struct{}{}, err
}

type usernameInput struct {
	Username string `path:"username"`
}

type piiInput struct {
	Username string `path:"username"`
	Body     *appcore.ReasonInput
}

func (a *routes) readPII(ctx context.Context, in *piiInput) (*output[sqlc.IdentitySummaryRow], error) {
	var summary sqlc.IdentitySummaryRow
	err := a.Audited(ctx, in.Body.Value(), func(tx pgx.Tx) (appcore.AuditEvent, error) {
		if err := sqlc.New(tx).LockProfileByUsername(ctx, in.Username); err != nil {
			return appcore.AuditEvent{}, err
		}
		if _, err := appcore.AuthorizeInTx(ctx, tx, "profiles.pii.read", appcore.GlobalScope, in.Body.Value()); err != nil {
			return appcore.AuditEvent{}, err
		}
		var err error
		summary, err = sqlc.New(tx).IdentitySummary(ctx, in.Username)
		return appcore.AuditEvent{Action: "profiles.pii.read", Kind: "user", Target: summary.ID, Scope: appcore.GlobalScope}, err
	})
	return &output[sqlc.IdentitySummaryRow]{summary}, err
}

func (a *routes) serveUserAvatar(ctx context.Context, in *usernameInput) (*attachment.StreamResponse, error) {
	if a.storage == nil {
		return nil, appcore.NotFound()
	}
	row, err := a.Queries().GetUserAvatarAsset(ctx, in.Username)
	if err != nil {
		return nil, appcore.ResourceError(err)
	}
	if !attachment.RasterImage(row.MimeType) || row.SizeBytes > attachment.ProfileAvatarMax {
		return nil, appcore.NotFound()
	}
	drv, ok := a.storage.ForDriver(row.StorageDriver)
	if !ok {
		return nil, appcore.ResourceError(objectstore.MissingDriver(row.StorageDriver))
	}
	f, err := drv.Open(ctx, row.ObjectKey)
	if errors.Is(err, objectstore.ErrNotFound) {
		return nil, appcore.NotFound()
	}
	if err != nil {
		return nil, err
	}
	return &huma.StreamResponse{Body: func(hctx huma.Context) {
		defer func() { _ = f.Close() }()
		_, w := humachi.Unwrap(hctx)
		w.Header().Set("Content-Type", row.MimeType)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": row.Filename}))
		_, _ = io.CopyN(w, f, row.SizeBytes)
	}}, nil
}

func (a *routes) profileRoutes() {
	read := appcore.RoutePolicy{Auth: appcore.Member, Cache: appcore.CachePrivateETag, Guard: appcore.None, Consent: appcore.Required}
	write := appcore.RoutePolicy{Auth: appcore.Member, Cache: appcore.CacheNoStore, Guard: appcore.None, Consent: appcore.Required}
	profileWrite := appcore.RoutePolicy{Auth: appcore.Member, Cache: appcore.CacheNoStore, Guard: appcore.Protected, Consent: appcore.Required}
	public := appcore.RoutePolicy{Auth: appcore.Public, Cache: appcore.CachePublicETag, Guard: appcore.None, Consent: appcore.Exempt}
	appcore.Register(a.API, op("GET", "/api/v1/profile/me", "myProfile"), read, func(ctx context.Context, _ *struct{}) (*output[Profile], error) {
		return profile(ctx, a.Queries())
	})
	appcore.Register(a.API, op("PATCH", "/api/v1/profile/me", "updateProfile"), profileWrite, a.updateProfile)
	appcore.Register(a.API, op("POST", "/api/v1/profile/closure", "requestClosure"), write, a.requestClosure)
	appcore.Register(a.API, op("DELETE", "/api/v1/profile/closure", "cancelClosure"), write, a.cancelClosure)
	appcore.Register(a.API, op("GET", "/api/v1/users/{username}", "publicProfile"), public, func(ctx context.Context, in *usernameInput) (*output[sqlc.PublicProfileRow], error) {
		row, err := a.Queries().PublicProfile(ctx, in.Username)
		return &output[sqlc.PublicProfileRow]{row}, appcore.ResourceError(err)
	})
	appcore.Register(a.API, attachment.ImageOperation("/api/v1/users/{username}/avatar", "getUserAvatar"), public, a.serveUserAvatar)
}
