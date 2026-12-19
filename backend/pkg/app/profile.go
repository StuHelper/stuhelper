package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Privacy struct {
	ShowAvatar bool `json:"show_avatar"`
	ShowBio    bool `json:"show_bio"`
}

type Profile struct {
	Username           string     `json:"username"`
	DisplayName        string     `json:"display_name"`
	AvatarURL          string     `json:"avatar_url"`
	Bio                string     `json:"bio"`
	PreferredSchool    string     `json:"preferred_school"`
	PreferredLocale    string     `json:"preferred_locale"`
	Privacy            Privacy    `json:"privacy_settings"`
	ClosureEffectiveAt *time.Time `json:"closure_effective_at" nullable:"true"`
}

type profileInput struct {
	Body struct {
		Username        *string  `json:"username,omitempty" pattern:"^[a-z][a-z0-9_]{2,31}$"`
		DisplayName     *string  `json:"display_name,omitempty" minLength:"1" maxLength:"80"`
		AvatarURL       *string  `json:"avatar_url,omitempty" maxLength:"1024" pattern:"^(https://[^[:space:]]+)?$"`
		Bio             *string  `json:"bio,omitempty" maxLength:"500"`
		PreferredSchool *string  `json:"preferred_school,omitempty" maxLength:"100"`
		PreferredLocale *string  `json:"preferred_locale,omitempty" enum:"zh-CN,en-US,fr-FR,ru-RU,ja-JP,ko-KR,es-ES,ar-EG"`
		Privacy         *Privacy `json:"privacy_settings,omitempty"`
	}
}

func profile(ctx context.Context, q *sqlc.Queries) (*output[Profile], error) {
	row, err := q.Profile(ctx, Current(ctx).ID)
	if err != nil {
		return nil, resourceError(err)
	}
	p := Profile{Username: row.Username, DisplayName: row.DisplayName, AvatarURL: row.AvatarUrl, Bio: row.Bio,
		PreferredSchool: row.PreferredSchool, PreferredLocale: row.PreferredLocale}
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

func checkRename(ctx context.Context, tx pgx.Tx, change rename) error {
	uid := Current(ctx).ID
	var old string
	if err := tx.QueryRow(ctx, "SELECT username FROM identity.users WHERE id=$1 FOR UPDATE", uid).Scan(&old); err != nil {
		return err
	}
	if old == change.username {
		return nil
	}
	var cooling bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM platform.audit_logs
        WHERE actor_id=$1 AND action='profile.rename' AND created_at>now()-$2::int*interval '24 hours')`, uid, change.days).Scan(&cooling)
	if err != nil {
		return err
	}
	if cooling {
		return conflict()
	}
	event := auditEvent{action: "profile.rename", kind: "user", target: uid, scope: globalScope}
	return event.record(ctx, tx)
}

type rename struct {
	username string
	days     int
}

func (a *API) updateProfile(ctx context.Context, in *profileInput) (*output[Profile], error) {
	v := in.Body
	if v.DisplayName != nil && strings.TrimSpace(*v.DisplayName) == "" {
		return nil, invalid()
	}
	args := sqlc.UpdateProfileParams{Uid: Current(ctx).ID, Username: optionalText(v.Username),
		DisplayName: optionalText(v.DisplayName), Bio: optionalText(v.Bio), AvatarUrl: optionalText(v.AvatarURL),
		PreferredSchool: optionalText(v.PreferredSchool), PreferredLocale: optionalText(v.PreferredLocale)}
	if v.Privacy != nil {
		data, err := json.Marshal(v.Privacy)
		if err != nil {
			return nil, err
		}
		args.PrivacySettings = data
	}
	days, err := globalPolicy(ctx, a.store, renameDays)
	if err != nil {
		return nil, err
	}
	var result *output[Profile]
	err = pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		if v.Username != nil {
			if err := checkRename(ctx, tx, rename{*v.Username, days}); err != nil {
				return err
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
	return result, resourceError(err)
}

type closure struct {
	EffectiveAt time.Time `json:"closure_effective_at"`
}

func (a *API) requestClosure(ctx context.Context, _ *struct{}) (*output[closure], error) {
	days, err := globalPolicy(ctx, a.store, closureDays)
	if err != nil {
		return nil, err
	}
	at, err := a.store.queries.RequestClosure(ctx, sqlc.RequestClosureParams{Uid: Current(ctx).ID, Days: int32(days)})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, conflict()
	}
	return &output[closure]{closure{at.Time}}, err
}

func (a *API) cancelClosure(ctx context.Context, _ *struct{}) (*struct{}, error) {
	count, err := a.store.queries.CancelClosure(ctx, Current(ctx).ID)
	if err == nil && count == 0 {
		return nil, conflict()
	}
	return &struct{}{}, err
}

type usernameInput struct {
	Username string `path:"username"`
}

type piiInput struct {
	Username string `path:"username"`
	Body     ReasonInput
}

func (a *API) readPII(ctx context.Context, in *piiInput) (*output[sqlc.IdentitySummaryRow], error) {
	var summary sqlc.IdentitySummaryRow
	err := a.audited(ctx, in.Body.Reason, func(tx pgx.Tx) (auditEvent, error) {
		var err error
		summary, err = sqlc.New(tx).IdentitySummary(ctx, in.Username)
		return auditEvent{action: "profiles.pii.read", kind: "user", target: summary.ID, scope: globalScope}, err
	})
	return &output[sqlc.IdentitySummaryRow]{summary}, err
}

func (a *API) profileRoutes() {
	read := RoutePolicy{Auth: Member, Cache: CachePrivateETag, Guard: None, Consent: Required}
	write := RoutePolicy{Auth: Member, Cache: CacheNoStore, Guard: None, Consent: Required}
	public := RoutePolicy{Auth: Public, Cache: CachePublicETag, Guard: None, Consent: Exempt}
	Register(a, op("GET", "/api/v1/profile/me", "myProfile"), read, func(ctx context.Context, _ *struct{}) (*output[Profile], error) {
		return profile(ctx, a.store.queries)
	})
	Register(a, op("PATCH", "/api/v1/profile/me", "updateProfile"), write, a.updateProfile)
	Register(a, op("POST", "/api/v1/profile/closure", "requestClosure"), write, a.requestClosure)
	Register(a, op("DELETE", "/api/v1/profile/closure", "cancelClosure"), write, a.cancelClosure)
	Register(a, op("GET", "/api/v1/users/{username}", "publicProfile"), public, func(ctx context.Context, in *usernameInput) (*output[sqlc.PublicProfileRow], error) {
		row, err := a.store.queries.PublicProfile(ctx, in.Username)
		return &output[sqlc.PublicProfileRow]{row}, resourceError(err)
	})
}
