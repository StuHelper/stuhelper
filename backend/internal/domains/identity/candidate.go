package identity

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// ProfileCandidate contains only fields an external profile offer may propose.
// A reviewable avatar must be a user-owned, immutable profile_avatar asset.
type ProfileCandidate struct {
	ExpectedRevision int32
	DisplayName      *string
	AvatarAssetID    *string
	AvatarURL        *string
}

// ApplyProfileCandidate applies an offer in the transaction that consumes it.
// The caller checks ownership of the offer. This service locks and checks the
// active account, revision, asset ownership and screening policy.
func ApplyProfileCandidate(ctx context.Context, tx pgx.Tx, userID string, c ProfileCandidate) (int32, error) {
	if c.DisplayName == nil && c.AvatarAssetID == nil && c.AvatarURL == nil {
		return 0, appcore.Invalid()
	}
	return applyProfileChange(ctx, tx, sqlc.UpdateProfileParams{Uid: userID}, c, false, 0)
}

// Registration can discard rejected claims without denying access to the account.
// An explicit edit or adoption must report the rejection to its caller.
func applyProfileChange(ctx context.Context, tx pgx.Tx, args sqlc.UpdateProfileParams, c ProfileCandidate, registration bool, renameDays int) (int32, error) {
	uid := args.Uid
	if err := appcore.LockUserInTx(ctx, tx, uid, appcore.UserActiveOnly); err != nil {
		return 0, err
	}
	q := sqlc.New(tx)
	current, err := q.Profile(ctx, uid)
	if err != nil {
		return 0, err
	}
	if current.ProfileRevision != c.ExpectedRevision {
		return 0, appcore.Conflict()
	}
	if args.Username.Valid && args.Username.String != current.Username && renameDays > 0 && current.UsernameChangedAt.Valid && time.Since(current.UsernameChangedAt.Time) < time.Duration(renameDays)*24*time.Hour {
		return 0, appcore.NewError(429, "rate_limited", "Username change cooldown active")
	}
	args.ExpectedRevision = c.ExpectedRevision
	rules, err := q.ShareProfileScreeningSettings(ctx)
	if err != nil {
		return 0, err
	}
	if c.DisplayName != nil {
		name := strings.TrimSpace(*c.DisplayName)
		if name == "" || utf8.RuneCountInString(name) > 80 {
			return 0, appcore.Invalid()
		}
		if name != current.DisplayName {
			policy, err := moderation.EvaluateContentPolicy(ctx, q, "*", "profile_nickname", "published", name)
			if err != nil {
				return 0, err
			}
			switch {
			case policy.Action == "reject" || rules.NicknameEnabled && rules.NicknameRule == "reject":
				if !registration {
					return 0, appcore.Invalid()
				}
			case policy.Action == "refer" || rules.NicknameEnabled && rules.NicknameRule == "refer":
				args.PendingName = optionalText(&name)
			default:
				args.DisplayName = optionalText(&name)
			}
		}
	}
	if c.AvatarURL != nil && c.AvatarAssetID != nil || args.ClearAvatar && (c.AvatarAssetID != nil || c.AvatarURL != nil) {
		return 0, appcore.Invalid()
	}
	if c.AvatarAssetID != nil {
		if rules.AvatarEnabled && rules.AvatarRule == "reject" {
			return 0, appcore.Invalid()
		}
		asset, err := q.LockProfileAvatarAsset(ctx, sqlc.LockProfileAvatarAssetParams{ID: *c.AvatarAssetID, Uid: uid})
		if err != nil {
			return 0, err
		}
		if !attachment.RasterImage(asset.MimeType) || asset.SizeBytes > attachment.ProfileAvatarMax {
			return 0, appcore.Invalid()
		}
		if err := q.ActivateProfileAvatarAsset(ctx, sqlc.ActivateProfileAvatarAssetParams{Uid: uid, ID: asset.ID}); err != nil {
			return 0, err
		}
		if rules.AvatarEnabled && rules.AvatarRule == "refer" {
			args.PendingAvatar = optionalText(&asset.ID)
		} else {
			args.SetAvatarAsset = true
			args.AvatarAssetID = asset.ID
			args.AvatarUrl = pgtype.Text{Valid: true}
		}
	} else if c.AvatarURL != nil && *c.AvatarURL != current.AvatarUrl {
		switch {
		case *c.AvatarURL == "":
			args.ClearAvatar = true
		case safeAvatarURL(*c.AvatarURL) != *c.AvatarURL || (rules.AvatarEnabled && rules.AvatarRule != "pass"):
			if !registration {
				return 0, appcore.Invalid()
			}
		default:
			args.AvatarUrl = optionalText(c.AvatarURL)
			args.SetAvatarAsset = true
		}
	}

	// One profile mutation, one revision shared by both candidate tasks.
	row, err := q.UpdateProfile(ctx, args)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, appcore.Conflict()
	}
	if err != nil {
		return 0, err
	}
	submit := func(kind, key string, pending pgtype.Text, search string) error {
		if err := q.FailProfileTasksByKind(ctx, sqlc.FailProfileTasksByKindParams{Kind: kind, Uid: uid}); err != nil {
			return err
		}
		if !pending.Valid {
			return nil
		}
		payload, err := json.Marshal(map[string]string{key: pending.String})
		if err != nil {
			return err
		}
		_, err = moderation.Enqueue(ctx, tx, sqlc.QueueTaskParams{Module: "profiles", Kind: kind, Target: uid, Revision: row.ProfileRevision, Reporter: uid, Payload: payload, SearchText: search})
		return err
	}
	if args.DisplayName.Valid || args.PendingName.Valid {
		if err := submit("profile_nickname", "pending_display_name", args.PendingName, row.Username+" "+args.PendingName.String); err != nil {
			return 0, err
		}
	}
	if args.SetAvatarAsset || args.ClearAvatar || args.PendingAvatar.Valid {
		if err := submit("profile_avatar", "pending_avatar_asset_id", args.PendingAvatar, row.Username); err != nil {
			return 0, err
		}
		if err := attachment.Release(ctx, tx, uid, "identity", uid); err != nil {
			return 0, err
		}
	}
	return row.ProfileRevision, nil
}
