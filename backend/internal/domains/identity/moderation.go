package identity

import (
	"context"
	"errors"
	"fmt"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
)

func (*Extension) Module() string { return "profiles" }

func (*Extension) ContentKinds() []string {
	return []string{"profile_avatar", "profile_nickname"}
}

func (e *Extension) KindSpecs() []moderation.KindSpec {
	return []moderation.KindSpec{
		{
			Kind:         "profile_avatar",
			Module:       e.Module(),
			Actions:      []string{"approve", "reject"},
			BatchActions: []string{"approve", "reject"},
			QuickApprove: "approve",
			QuickReject:  "reject",
			ProposalMode: "none",
		},
		{
			Kind:         "profile_nickname",
			Module:       e.Module(),
			Actions:      []string{"approve", "reject"},
			BatchActions: []string{"approve", "reject"},
			QuickApprove: "approve",
			QuickReject:  "reject",
			ProposalMode: "replace",
		},
	}
}

func (*Extension) LockTargets(ctx context.Context, tx pgx.Tx, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	return sqlc.New(tx).LockProfileUsers(ctx, ids)
}

func (*Extension) LoadPreview(ctx context.Context, tx pgx.Tx, t moderation.Task) (moderation.Preview, error) {
	snap, err := sqlc.New(tx).GetProfileModerationSnapshot(ctx, t.TargetID)
	if err != nil {
		return moderation.Preview{}, appcore.ResourceError(err)
	}
	p := moderation.Preview{
		Title:     snap.Username,
		ShortCode: snap.Username,
		State:     snap.Status,
	}
	switch t.ContentKind {
	case "profile_nickname":
		p.Body = snap.DisplayName
		p.OriginalBody = snap.DisplayName
		p.ProposedBody = snap.PendingDisplayName
		p.State = snap.DisplayNameReviewState
		p.Fields = []moderation.Field{
			{Key: "username", Value: snap.Username},
			{Key: "current_display_name", Value: snap.DisplayName},
			{Key: "pending_display_name", Value: snap.PendingDisplayName},
		}
	case "profile_avatar":
		p.Body = snap.DisplayName
		p.State = snap.AvatarReviewState
		p.Fields = []moderation.Field{
			{Key: "username", Value: snap.Username},
		}
		if snap.PendingAvatarAssetID != "" {
			p.Attachments = []moderation.Attachment{{
				Filename: snap.PendingAvatarFilename,
				MIME:     snap.PendingAvatarMime,
				Size:     snap.PendingAvatarSize,
				URL:      "/api/v1/admin/profiles/" + snap.ID + "/pending-avatar",
			}}
		}
	}
	return p, nil
}

func (e *Extension) ApplyDecision(ctx context.Context, tx pgx.Tx, t moderation.Task, d moderation.Decision) (int32, string, error) {
	q := sqlc.New(tx)
	snap, err := q.GetProfileModerationSnapshot(ctx, t.TargetID)
	if err != nil {
		return 0, "", appcore.ResourceError(err)
	}
	if snap.Status == "disabled" {
		return 0, "", appcore.Conflict()
	}
	var rev int32
	var state, titleKey string
	switch t.ContentKind {
	case "profile_avatar":
		if snap.AvatarReviewState != "pending" {
			return 0, "", appcore.Conflict()
		}
		switch d.Action {
		case "approve":
			rev, err = q.ApprovePendingAvatar(ctx, snap.ID)
			state, titleKey = "approved", "profile.avatar_approved"
		case "reject":
			rev, err = q.RejectPendingAvatar(ctx, snap.ID)
			state, titleKey = "rejected", "profile.avatar_rejected"
		default:
			return 0, "", appcore.Invalid()
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, "", appcore.Conflict()
		}
		if err != nil {
			return 0, "", err
		}
		if err := attachment.Release(ctx, tx, snap.ID, "identity", snap.ID); err != nil {
			return 0, "", err
		}
	case "profile_nickname":
		if snap.DisplayNameReviewState != "pending" {
			return 0, "", appcore.Conflict()
		}
		switch d.Action {
		case "approve":
			rev, err = q.ApprovePendingDisplayName(ctx, snap.ID)
			state, titleKey = "approved", "profile.nickname_approved"
		case "reject":
			rev, err = q.RejectPendingDisplayName(ctx, snap.ID)
			state, titleKey = "rejected", "profile.nickname_rejected"
		default:
			return 0, "", appcore.Invalid()
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, "", appcore.Conflict()
		}
		if err != nil {
			return 0, "", err
		}
	default:
		return 0, "", appcore.Invalid()
	}
	if err := q.FailProfileTasksByKind(ctx, sqlc.FailProfileTasksByKindParams{
		Kind:     t.ContentKind,
		Uid:      snap.ID,
		ExceptID: t.ID,
	}); err != nil {
		return 0, "", err
	}
	if e.api != nil && titleKey != "" {
		if err := e.api.NotifyTx(ctx, tx, appcore.NotificationEvent{
			OwnerID:      snap.ID,
			ActorID:      appcore.Current(ctx).ID,
			SourceModule: "profiles",
			TargetKind:   "profile",
			TargetID:     snap.ID,
			TitleKey:     titleKey,
			ReasonCode:   moderation.CategoryCode(d.Category),
			DedupKey:     fmt.Sprintf("profile:%s:%s:r%d", t.ContentKind, snap.ID, rev),
		}); err != nil {
			return 0, "", err
		}
	}
	return rev, state, nil
}
