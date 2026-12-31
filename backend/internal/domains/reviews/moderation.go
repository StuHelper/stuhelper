package reviews

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
)

type Handler struct{}

func (Handler) Module() string { return "reviews" }
func (Handler) ContentKinds() []string {
	return []string{"review", "review_reply", "review_append", "review_report", "review_edit_request", "review_delete_request", "review_withdraw_request", "review_appeal"}
}

func (Handler) LoadPreview(ctx context.Context, tx pgx.Tx, t moderation.Task) (moderation.Preview, error) {
	var p moderation.Preview
	r, err := (Service{Q: sqlc.New(tx)}).One(ctx, "admin", t.TargetID, "")
	if err != nil {
		return p, err
	}
	if t.School != r.School || t.Campus != r.Campus {
		return p, ErrForbidden
	}
	p = moderation.Preview{Title: r.Title, Body: r.Body, State: r.State, ShortCode: r.ShortCode}
	if !r.Signed {
		p.AuthorRevealPath = "/api/v1/admin/reviews/" + r.ID + "/author-reveal"
		p.AuthorRevealPermission = "reviews.author.read"
	}
	var request proposal
	if err = json.Unmarshal(t.Payload, &request); err != nil {
		return p, err
	}
	if t.ContentKind == "review_append" {
		for _, a := range r.Appends {
			if a.ID == request.AppendID {
				p.OriginalBody = r.Body
				p.ProposedBody = a.Body
				p.Body = r.Body
				p.State = a.State
				return p, nil
			}
		}
		return p, pgx.ErrNoRows
	}
	p.ProposedBody = request.Body
	return p, nil
}

func (Handler) LockTargets(ctx context.Context, tx pgx.Tx, targetIDs []string) error {
	if len(targetIDs) == 0 {
		return nil
	}
	q := sqlc.New(tx)
	if err := q.LockReviewRoots(ctx, targetIDs); err != nil {
		return err
	}
	return q.LockReviewStats(ctx, targetIDs)
}

func (Handler) ApplyDecision(ctx context.Context, tx pgx.Tx, t moderation.Task, d moderation.Decision) (int32, string, error) {
	w := Writer{Tx: tx, Service: Service{Q: sqlc.New(tx)}}
	r, err := w.Lock(ctx, t.TargetID, "", true)
	if err != nil {
		return 0, "", err
	}
	if t.School != r.School || t.Campus != r.Campus {
		return 0, "", ErrForbidden
	}
	var request proposal
	if err = json.Unmarshal(t.Payload, &request); err != nil {
		return 0, "", err
	}
	if t.ContentKind == "review_append" {
		if r.State == "deleted" {
			return 0, "", ErrConflict
		}
		state := "removed"
		switch d.Action {
		case "approve":
			state = "published"
		case "remove", "reject", "hide":
		default:
			return 0, "", ErrInvalid
		}
		n, e := w.Q.DecideAppend(ctx, sqlc.DecideAppendParams{ID: request.AppendID, Review: r.ID, State: state})
		if e == nil && n != 1 {
			return 0, "", ErrConflict
		}
		if e != nil {
			return 0, "", e
		}
		return r.Revision, r.State, nil
	}
	if t.TargetRevision != r.Revision {
		return 0, "", ErrConflict
	}
	old := r.State
	if old == "withdrawn" || old == "deleted" {
		return 0, "", ErrConflict
	}
	switch d.Action {
	case "approve":
		switch t.ContentKind {
		case "review_withdraw_request":
			r.State = "withdrawn"
		case "review_delete_request":
			r.State = "removed"
		case "review_edit_request":
			if strings.TrimSpace(request.Body) == "" {
				return 0, "", ErrInvalid
			}
			r.Body = request.Body
		case "review_report":
			r.State = "hidden"
		default:
			r.State = "published"
		}
	case "reject":
		if t.ContentKind != "review" && t.ContentKind != "review_reply" {
			return r.Revision, r.State, nil
		}
		r.State = "removed"
	case "hide":
		r.State = "hidden"
	case "remove":
		r.State = "removed"
	case "restore":
		r.State = "published"
	case "feature", "unfeature":
		if old != "published" || t.ContentKind != "review" {
			return 0, "", ErrInvalid
		}
		r.Featured = d.Action == "feature"
	default:
		return 0, "", ErrInvalid
	}
	r.ReasonCode = ""
	if r.State != "published" {
		r.ReasonCode = moderation.CategoryCode(d.Category)
		if r.ReasonCode == "" {
			r.ReasonCode = moderation.CategoryCode(t.Category)
		}
	}
	origin := "moderation"
	if r.State == "withdrawn" {
		origin = "withdraw"
	}
	if err = w.saveWithOrigin(ctx, r, old, t.ID, origin, ""); err != nil {
		return 0, "", err
	}
	return r.Revision + 1, r.State, nil
}
func (h Handler) KindSpecs() []moderation.KindSpec {
	var out []moderation.KindSpec
	for _, kind := range h.ContentKinds() {
		s := moderation.KindSpec{Kind: kind, Module: h.Module(), Actions: []string{"approve", "reject", "hide", "remove", "restore"}, BatchActions: []string{"approve", "reject", "hide", "remove"}, QuickApprove: "approve", QuickReject: "reject", QuickHide: "hide", ProposalMode: "none"}
		switch kind {
		case "review":
			s.Actions = append(s.Actions, "feature", "unfeature")
		case "review_report":
			s.QuickApprove = "reject"
			s.QuickReject = "hide"
		case "review_delete_request", "review_withdraw_request":
			s.QuickApprove = ""
		case "review_edit_request":
			s.ProposalMode = "replace"
		case "review_append":
			s.ProposalMode = "append"
			s.Actions = s.BatchActions
		}
		out = append(out, s)
	}
	return out
}

// CloseAccount takes the same root-before-reply locks as batch moderation.
// Preserve published contributions and reports from other members.
func (Handler) CloseAccount(ctx context.Context, tx pgx.Tx, uid string) error {
	q := sqlc.New(tx)
	if err := q.LockUserReviews(ctx, uid); err != nil {
		return err
	}
	if err := q.LockUserReviewStats(ctx, uid); err != nil {
		return err
	}
	if err := q.RemoveUserReviewAppends(ctx, uid); err != nil {
		return err
	}
	if err := q.HideClosedTeacherReplies(ctx, uid); err != nil {
		return err
	}
	if err := q.WithdrawUserReviews(ctx, uid); err != nil {
		return err
	}
	if err := q.SoftDeleteUserTeacherNotes(ctx, uid); err != nil {
		return err
	}
	if err := q.DeleteUserReviewDrafts(ctx, uid); err != nil {
		return err
	}
	return moderation.UpdateTasks(tx, func() error {
		return q.CloseReviewTasks(ctx, uid)
	})
}
