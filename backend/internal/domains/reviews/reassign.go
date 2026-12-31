package reviews

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
)

type ReviewAttribution struct {
	TargetID   string   `json:"target_id" format:"uuid"`
	TermID     string   `json:"term_id,omitempty" format:"uuid"`
	TeacherIDs []string `json:"teacher_ids,omitempty" maxItems:"50" nullable:"false"`
}

type reassignInput struct {
	appcore.ResourceID
	Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
	Body struct {
		appcore.ExpectedRevision
		appcore.ReasonInput
		ReviewAttribution
	}
}

func (a *routes) reassign(ctx context.Context, in *reassignInput) (*output[Review], error) {
	var current Review
	var target sqlc.ReviewTargetRow
	reason := strings.TrimSpace(in.Body.Reason)
	if reason == "" && !appcore.Current(ctx).IsSuperAdmin {
		return nil, appcore.Invalid()
	}
	next := in.Body.ReviewAttribution
	opts := appcore.ReplayOptions{Pool: a.Pool(), Scope: "reviews.reassign:" + appcore.Current(ctx).ID, Key: in.Key, Request: in}
	authorize := func(tx pgx.Tx) error {
		session, err := appcore.AuthorizeInTx(ctx, tx, moderatePermission, reviewsScope(current.School, current.Campus), reason)
		if err != nil {
			return err
		}
		if !session.Allows(moderatePermission, reviewsScope(current.School, target.Campus)) {
			return appcore.Forbidden()
		}
		return nil
	}
	opts.Authorize = func(tx pgx.Tx) error {
		w := Writer{Tx: tx, Service: reviewService(ctx, sqlc.New(tx))}
		if err := w.Q.ShareReviewSchoolByID(ctx, in.ID); err != nil {
			return err
		}
		var err error
		current, err = w.Lock(ctx, in.ID, "", true)
		if err != nil {
			return err
		}
		if !appcore.CurrentSession(ctx).Allows(moderatePermission, reviewsScope(current.School, current.Campus)) {
			return appcore.Forbidden()
		}
		if current.Kind == "reply" || current.State == "deleted" {
			return ErrInvalid
		}
		target, err = w.Target(ctx, current.School, current.TargetKind, next.TargetID, "")
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalid
		}
		if err != nil {
			return err
		}
		return authorize(tx)
	}
	return contentOutput(appcore.RunAuthorized(ctx, opts, func(tx pgx.Tx) (Review, error) {
		if current.Revision != in.Body.Expected {
			return Review{}, appcore.Conflict()
		}
		w := Writer{Tx: tx, Service: reviewService(ctx, sqlc.New(tx))}
		if current.Kind == "course" {
			if err := w.validateOffering(ctx, current.SchoolID, target.ID, next.TermID, next.TeacherIDs); err != nil {
				return Review{}, err
			}
		} else if next.TermID != "" || len(next.TeacherIDs) > 0 {
			return Review{}, ErrInvalid
		}
		// Match account closure: lock roots and replies before any target stats.
		if err := w.Q.LockReviewThread(ctx, current.ID); err != nil {
			return Review{}, err
		}
		if err := w.Q.LockReassignmentStats(ctx, sqlc.LockReassignmentStatsParams{Kind: current.TargetKind, Source: current.TargetID, Target: target.ID, Teachers: slices.Concat(current.TeacherIDs, next.TeacherIDs)}); err != nil {
			return Review{}, err
		}
		// Permissions can change while waiting for offering and aggregate locks.
		if err := authorize(tx); err != nil {
			return Review{}, err
		}
		if err := w.Q.UnlinkReviewTeachers(ctx, current.ID); err != nil {
			return Review{}, err
		}
		if err := w.Q.ReassignReviewThread(ctx, sqlc.ReassignReviewThreadParams{ID: current.ID, Target: target.ID, Campus: target.CampusID, Term: next.TermID}); err != nil {
			return Review{}, err
		}
		if err := w.Q.MoveReplyDrafts(ctx, sqlc.MoveReplyDraftsParams{RootID: current.ID, Target: target.ID}); err != nil {
			return Review{}, err
		}
		if len(next.TeacherIDs) > 0 {
			if err := w.Q.LinkReviewTeachers(ctx, sqlc.LinkReviewTeachersParams{ID: current.ID, Teachers: next.TeacherIDs}); err != nil {
				return Review{}, err
			}
		}
		if err := w.Q.InsertReviewHistory(ctx, sqlc.InsertReviewHistoryParams{ReviewID: current.ID, Origin: "reassign"}); err != nil {
			return Review{}, err
		}
		changed, err := w.One(ctx, "admin", current.ID, "")
		if err != nil {
			return Review{}, err
		}
		scope := reviewsScope(current.School, current.Campus)
		if current.Campus != target.Campus {
			scope = reviewsScope(current.School, "")
		}
		snapshot := func(r Review) ReviewAttribution {
			return ReviewAttribution{TargetID: r.TargetID, TermID: r.TermID, TeacherIDs: r.TeacherIDs}
		}
		return changed, appcore.InsertAudit(ctx, tx, w.UID, appcore.AuditEvent{Action: "reviews.reassign", Kind: "review", Target: current.ID, Scope: scope, Reason: reason, Before: snapshot(current), After: snapshot(changed)})
	}))
}
