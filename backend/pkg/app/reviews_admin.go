package app

import (
	"context"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
	"github.com/jackc/pgx/v5"
)

const (
	moderatePermission = "reviews.moderate"
	revealPermission   = "reviews.author.read"
	adminReviews       = "/api/v1/admin/reviews"
)

func reviewsScope(school, campus string) Scope {
	return moderationScope(school, campus, "reviews")
}

type ReviewScope struct {
	School string `query:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
	Campus string `query:"campus" pattern:"^[a-z0-9][a-z0-9-]{0,47}$"`
}

func (in ReviewScope) AuthorizationScope() Scope { return reviewsScope(in.School, in.Campus) }

type reviewHistoryInput struct {
	ResourceID
	BeforeID string `query:"before_id" format:"uuid"`
	Limit    int32  `query:"limit" default:"25" minimum:"1" maximum:"100"`
}
type reviewDecision struct {
	ID             string    `json:"id" format:"uuid"`
	TicketNo       string    `json:"ticket_no"`
	ContentKind    string    `json:"content_kind"`
	TargetRevision int32     `json:"target_revision"`
	Action         string    `json:"action"`
	Category       string    `json:"category"`
	Reason         string    `json:"reason"`
	CreatedAt      time.Time `json:"created_at"`
}
type decisionPage struct {
	Items  []reviewDecision `json:"items" nullable:"false"`
	NextID string           `json:"next_id,omitempty"`
}
type adminReviewList struct {
	ReviewScope
	ReviewPaging
	Keyword string `query:"q" maxLength:"160"`
	State   string `query:"state" enum:"published,pending,flagged,hidden,removed,withdrawn"`
}
type revealAuthorInput struct {
	ResourceID
	Body *ReasonInput
}

func (a *routes) adminReviewRoutes() {
	list := AdminPolicy(moderatePermission, ScopeScoped)
	one := AdminPolicy(moderatePermission, ScopeResource)
	Register(a.API, op("GET", adminReviews, "listAdminReviews"), list, func(ctx context.Context, in *adminReviewList) (*output[reviews.ReviewPage], error) {
		return a.reviewPage(ctx, sqlc.BrowseReviewsParams{Audience: "admin", School: in.School, Campus: in.Campus, State: in.State, Keyword: strings.TrimSpace(in.Keyword)}, in.ReviewPaging)
	})
	Register(a.API, op("GET", adminReviews+"/{id}", "getAdminReview"), one, func(ctx context.Context, in *ResourceID) (*output[reviews.Review], error) {
		return contentOutput(a.adminReview(ctx, in.ID))
	})
	Register(a.API, op("GET", adminReviews+"/{id}/decisions", "listReviewDecisions"), one, func(ctx context.Context, in *reviewHistoryInput) (*output[decisionPage], error) {
		r, err := a.adminReview(ctx, in.ID)
		if err != nil {
			return nil, contentError(err)
		}
		rows, err := a.Queries().ReviewDecisions(ctx, sqlc.ReviewDecisionsParams{Target: r.ID, School: r.SchoolID, Campus: r.CampusID, BeforeID: in.BeforeID, PageSize: in.Limit + 1})
		page := decisionPage{Items: make([]reviewDecision, 0, len(rows))}
		if len(rows) > int(in.Limit) {
			rows = rows[:in.Limit]
			page.NextID = rows[in.Limit-1].ID
		}
		for _, row := range rows {
			page.Items = append(page.Items, reviewDecision{
				ID: row.ID, TicketNo: row.TicketNo, ContentKind: row.ContentKind, TargetRevision: row.TargetRevision,
				Action: row.Action, Category: row.Category, Reason: row.Reason, CreatedAt: row.CreatedAt.Time,
			})
		}
		return contentOutput(page, err)
	})
	Register(a.API, op("POST", adminReviews+"/{id}/moderate", "moderateReview"), one, func(ctx context.Context, in *DecideInput) (*output[DecisionReceipt], error) {
		return a.moderateReview(ctx, in)
	})
	Register(a.API, op("POST", adminReviews+"/{id}/author-reveal", "revealReviewAuthor"), AdminPolicy(revealPermission, ScopeResource), a.revealAuthor)
}

func (a *routes) adminReview(ctx context.Context, id string) (reviews.Review, error) {
	r, err := reviewService(ctx, a.Queries()).One(ctx, "admin", id, "")
	if err == nil && !CurrentSession(ctx).Allows(moderatePermission, reviewsScope(r.School, r.Campus)) {
		return reviews.Review{}, Forbidden()
	}
	return r, err
}

func (a *routes) revealAuthor(ctx context.Context, in *revealAuthorInput) (*output[sqlc.RevealReviewAuthorRow], error) {
	var author sqlc.RevealReviewAuthorRow
	err := a.Audited(ctx, in.Body.Value(), func(tx pgx.Tx) (AuditEvent, error) {
		w := reviews.Writer{Tx: tx, Service: reviewService(ctx, sqlc.New(tx))}
		r, e := w.Lock(ctx, in.ID, "", true)
		if e != nil {
			return AuditEvent{}, e
		}
		scope := reviewsScope(r.School, r.Campus)
		if _, err := AuthorizeInTx(ctx, tx, revealPermission, scope, in.Body.Value()); err != nil {
			return AuditEvent{}, err
		}
		author, e = w.Q.RevealReviewAuthor(ctx, r.ID)
		return AuditEvent{Action: "reviews.author.read", Kind: "review", Target: r.ID, Scope: scope}, e
	})
	return contentOutput(author, err)
}

func (a *routes) moderateReview(ctx context.Context, in *DecideInput) (*output[DecisionReceipt], error) {
	d := in.Body.Decision
	d.Reason = strings.TrimSpace(d.Reason)
	if d.Category != "" && moderation.CategoryCode(d.Category) == "" {
		return nil, Invalid()
	}
	if d.Reason == "" && !Current(ctx).IsSuperAdmin {
		return nil, Invalid()
	}
	var review reviews.Review
	opts := ReplayOptions{Pool: a.Pool(), Scope: moderatePermission + ":" + Current(ctx).ID, Key: in.Key, Request: in}
	opts.Authorize = func(tx pgx.Tx) error {
		w := reviews.Writer{Tx: tx, Service: reviewService(ctx, sqlc.New(tx))}
		var err error
		review, err = w.Lock(ctx, in.ID, "", true)
		if err != nil {
			return err
		}
		_, err = AuthorizeInTx(ctx, tx, moderatePermission, reviewsScope(review.School, review.Campus), d.Reason)
		return err
	}
	return contentOutput(RunAuthorized(ctx, opts, func(tx pgx.Tx) (DecisionReceipt, error) {
		if in.Body.Expected != review.Revision {
			return DecisionReceipt{}, Conflict()
		}
		kind := "review"
		if review.Kind == "reply" {
			kind = "review_reply"
		}
		id, err := moderation.Enqueue(ctx, tx, sqlc.QueueTaskParams{Module: "reviews", Sid: review.SchoolID, Campus: review.CampusID, Kind: kind, Target: review.ID, Revision: review.Revision, SearchText: review.SearchText()})
		if err != nil {
			return DecisionReceipt{}, err
		}
		task, err := moderation.Get(ctx, tx, id)
		if err != nil {
			return DecisionReceipt{}, err
		}
		task.Direct = true
		return a.CompleteDecision(ctx, tx, task, d, moderatePermission)
	}))
}

// Keep review error translation on the content side of the moderation boundary.
type reviewHandler struct {
	reviews.Handler
	notify NotifyFunc
}

func (h reviewHandler) notifyReply(ctx context.Context, tx pgx.Tx, id, actor string) error {
	recipients, err := sqlc.New(tx).ReviewReplyRecipients(ctx, id)
	if err != nil {
		return err
	}
	for _, r := range recipients {
		if err = h.notify(ctx, tx, NotificationEvent{OwnerID: r.Uid, ActorID: actor, SourceModule: h.Module(),
			TargetKind: r.TargetKind, TargetID: r.Target, TitleKey: "interaction.reply", DedupKey: "reply:" + id + ":" + r.Uid}); err != nil {
			return err
		}
	}
	return nil
}

func (h reviewHandler) LoadPreview(ctx context.Context, tx pgx.Tx, t ModerationTask) (ModerationPreview, error) {
	p, err := h.Handler.LoadPreview(ctx, tx, t)
	return p, contentError(err)
}
func (h reviewHandler) ApplyDecision(ctx context.Context, tx pgx.Tx, t ModerationTask, d ModerationDecision) (int32, string, error) {
	subject, err := sqlc.New(tx).NotificationReviewSubject(ctx, t.TargetID)
	if err != nil {
		return 0, "", contentError(err)
	}
	n, s, err := h.Handler.ApplyDecision(ctx, tx, t, d)
	if err != nil {
		return 0, "", contentError(err)
	}
	kind := "review"
	if subject.Kind == "reply" {
		kind = "review_reply"
		if subject.State != "published" && s == "published" {
			if err = h.notifyReply(ctx, tx, t.TargetID, subject.Uid); err != nil {
				return 0, "", err
			}
		}
	}
	return n, s, appcore.NotifyDecision(ctx, tx, h.notify, appcore.DecisionNotice{Task: t, Decision: d, OwnerID: subject.Uid, TargetKind: kind, Revision: n})
}
