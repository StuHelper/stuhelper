package reviews

import (
	"context"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
)

// MoveCatalog runs between resources and favorites. The catalog writer holds
// the school lock while we lock reviews and stats, then move drafts.
func (Handler) MoveCatalog(ctx context.Context, tx pgx.Tx, p sqlc.MoveReviewTargetsParams) error {
	q := sqlc.New(tx)
	// Lock the whole affected set, including course roots of official replies.
	if err := q.LockCatalogReviews(ctx, sqlc.LockCatalogReviewsParams{Sid: p.Sid, Kind: p.Kind, Source: p.Source, Target: p.Target}); err != nil {
		return err
	}
	if err := q.LockCatalogStats(ctx, sqlc.LockCatalogStatsParams{Kind: p.Kind, Source: p.Source, Target: p.Target}); err != nil {
		return err
	}
	if err := moderation.UpdateTasks(tx, func() error { return q.MoveReviewTargets(ctx, p) }); err != nil || p.Source == p.Target {
		return err
	}
	if p.Kind == "course" {
		if err := reconcileTeacherNotes(ctx, tx, p); err != nil {
			return err
		}
		if err := q.MoveTeacherNotesOnCourseMerge(ctx, sqlc.MoveTeacherNotesOnCourseMergeParams{Sid: p.Sid, Source: p.Source, Target: p.Target}); err != nil {
			return err
		}
	}
	if p.Kind == "teacher" {
		if err := q.MoveReviewTeachers(ctx, sqlc.MoveReviewTeachersParams{Source: p.Source, Target: p.Target}); err != nil {
			return err
		}
		if err := q.MoveTeacherNotesOnTeacherMerge(ctx, sqlc.MoveTeacherNotesOnTeacherMergeParams{Sid: p.Sid, Source: p.Source, Target: p.Target}); err != nil {
			return err
		}
		if err := moveOfficialReplies(ctx, tx, p); err != nil {
			return err
		}
	}
	if err := q.LockCatalogDrafts(ctx, sqlc.LockCatalogDraftsParams{Sid: p.Sid, Kind: p.Kind, Source: p.Source}); err != nil {
		return err
	}
	if err := q.MoveReviewDrafts(ctx, sqlc.MoveReviewDraftsParams{Source: p.Source, Target: p.Target, Sid: p.Sid, Kind: p.Kind}); err != nil {
		return err
	}
	if p.Kind == "teacher" {
		return q.MoveDraftTeachers(ctx, sqlc.MoveDraftTeachersParams{Sid: p.Sid, Source: p.Source, Target: p.Target})
	}
	return nil
}

// Restore a deleted destination in place so the unique owner/course key and
// its revision history survive. Two distinct live notes require a decision.
func reconcileTeacherNotes(ctx context.Context, tx pgx.Tx, p sqlc.MoveReviewTargetsParams) error {
	conflict, err := sqlc.New(tx).ReconcileTeacherNotes(ctx, sqlc.ReconcileTeacherNotesParams{Sid: p.Sid, Source: p.Source, Target: p.Target})
	if err != nil {
		return err
	}
	if conflict {
		return appcore.Conflict()
	}
	return nil
}

func moveOfficialReplies(ctx context.Context, tx pgx.Tx, p sqlc.MoveReviewTargetsParams) error {
	q := sqlc.New(tx)
	ids, err := q.MoveOfficialReplies(ctx, sqlc.MoveOfficialRepliesParams{Sid: p.Sid, Source: p.Source, Target: p.Target})
	if err != nil || len(ids) == 0 {
		return err
	}
	return moderation.UpdateTasks(tx, func() error {
		// MoveReviewTargets has now applied any direct-target changes. Only
		// advance tasks that matched immediately before this reassignment.
		return q.RefreshOfficialReplyTasks(ctx, ids)
	})
}
