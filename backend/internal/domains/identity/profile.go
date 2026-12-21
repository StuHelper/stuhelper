package identity

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Privacy struct {
	ShowAvatar bool `json:"show_avatar"`
	ShowBio    bool `json:"show_bio"`
	ShowSchool bool `json:"show_school"`
}

type PrivacyPatch struct {
	ShowAvatar *bool `json:"show_avatar,omitempty"`
	ShowBio    *bool `json:"show_bio,omitempty"`
	ShowSchool *bool `json:"show_school,omitempty"`
}

type Profile struct {
	Username           string     `json:"username"`
	DisplayName        string     `json:"display_name"`
	AvatarURL          string     `json:"avatar_url"`
	Bio                string     `json:"bio"`
	PreferredSchool    string     `json:"preferred_school"`
	PreferredLocale    string     `json:"preferred_locale"`
	Privacy            Privacy    `json:"privacy_settings"`
	UsernameChangedAt  *time.Time `json:"username_changed_at" nullable:"true"`
	ClosureEffectiveAt *time.Time `json:"closure_effective_at" nullable:"true"`
}

type profileInput struct {
	Body struct {
		Username        *string       `json:"username,omitempty" pattern:"^[a-z][a-z0-9_]{2,31}$"`
		DisplayName     *string       `json:"display_name,omitempty" minLength:"1" maxLength:"80"`
		AvatarURL       *string       `json:"avatar_url,omitempty" maxLength:"1024" pattern:"^(https://[^[:space:]]+)?$"`
		Bio             *string       `json:"bio,omitempty" maxLength:"500"`
		PreferredSchool *string       `json:"preferred_school,omitempty" maxLength:"100"`
		PreferredLocale *string       `json:"preferred_locale,omitempty" enum:"zh-CN,en-US,fr-FR,ru-RU,ja-JP,ko-KR,es-ES,ar-EG"`
		Privacy         *PrivacyPatch `json:"privacy_settings,omitempty"`
	}
}

func profile(ctx context.Context, q *sqlc.Queries) (*output[Profile], error) {
	row, err := q.Profile(ctx, appcore.Current(ctx).ID)
	if err != nil {
		return nil, appcore.ResourceError(err)
	}
	p := Profile{
		Username:        row.Username,
		DisplayName:     row.DisplayName,
		AvatarURL:       row.AvatarUrl,
		Bio:             row.Bio,
		PreferredSchool: row.PreferredSchool,
		PreferredLocale: row.PreferredLocale,
		Privacy:         Privacy{ShowAvatar: true, ShowBio: true, ShowSchool: true},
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
	if v.DisplayName != nil && strings.TrimSpace(*v.DisplayName) == "" {
		return nil, appcore.Invalid()
	}
	args := sqlc.UpdateProfileParams{Uid: appcore.Current(ctx).ID, Username: optionalText(v.Username),
		DisplayName: optionalText(v.DisplayName), Bio: optionalText(v.Bio), AvatarUrl: optionalText(v.AvatarURL),
		PreferredSchool: optionalText(v.PreferredSchool), PreferredLocale: optionalText(v.PreferredLocale)}
	if v.Privacy != nil {
		data, err := json.Marshal(v.Privacy)
		if err != nil {
			return nil, err
		}
		args.PrivacySettings = data
	}
	days, err := appcore.GlobalPolicy(ctx, a.Store(), appcore.RenameDays)
	if err != nil {
		return nil, err
	}
	var result *output[Profile]
	err = pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		if err := appcore.LockUserInTx(ctx, tx, args.Uid, appcore.UserActiveOnly); err != nil {
			return err
		}
		if v.Username != nil {
			var old string
			var changedAt pgtype.Timestamptz
			if err := tx.QueryRow(ctx, "SELECT username,username_changed_at FROM identity.users WHERE id=$1 FOR UPDATE", args.Uid).Scan(&old, &changedAt); err != nil {
				return err
			}
			if old != *v.Username && days > 0 && changedAt.Valid && time.Since(changedAt.Time) < time.Duration(days)*24*time.Hour {
				return appcore.NewError(429, "rate_limited", "Username change cooldown active")
			}
		}
		q := sqlc.New(tx)
		if err := q.UpdateProfile(ctx, args); err != nil {
			return err
		}
		var err error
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
		if _, err := tx.Exec(ctx, "SELECT id FROM identity.users WHERE username=$1 FOR SHARE", in.Username); err != nil {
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

func (a *routes) profileRoutes() {
	read := appcore.RoutePolicy{Auth: appcore.Member, Cache: appcore.CachePrivateETag, Guard: appcore.None, Consent: appcore.Required}
	write := appcore.RoutePolicy{Auth: appcore.Member, Cache: appcore.CacheNoStore, Guard: appcore.None, Consent: appcore.Required}
	public := appcore.RoutePolicy{Auth: appcore.Public, Cache: appcore.CachePublicETag, Guard: appcore.None, Consent: appcore.Exempt}
	appcore.Register(a.API, op("GET", "/api/v1/profile/me", "myProfile"), read, func(ctx context.Context, _ *struct{}) (*output[Profile], error) {
		return profile(ctx, a.Queries())
	})
	appcore.Register(a.API, op("PATCH", "/api/v1/profile/me", "updateProfile"), write, a.updateProfile)
	appcore.Register(a.API, op("POST", "/api/v1/profile/closure", "requestClosure"), write, a.requestClosure)
	appcore.Register(a.API, op("DELETE", "/api/v1/profile/closure", "cancelClosure"), write, a.cancelClosure)
	appcore.Register(a.API, op("GET", "/api/v1/users/{username}", "publicProfile"), public, func(ctx context.Context, in *usernameInput) (*output[sqlc.PublicProfileRow], error) {
		row, err := a.Queries().PublicProfile(ctx, in.Username)
		return &output[sqlc.PublicProfileRow]{row}, appcore.ResourceError(err)
	})
}
