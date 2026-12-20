package app

import (
	"context"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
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

func (a *API) adminReviewRoutes() {
	list := adminPolicy(moderatePermission, ScopeScoped)
	one := adminPolicy(moderatePermission, ScopeResource)
	Register(a, op("GET", adminReviews, "listAdminReviews"), list, func(ctx context.Context, in *adminReviewList) (*output[reviews.ReviewPage], error) {
		return a.reviewPage(ctx, sqlc.BrowseReviewsParams{Audience: "admin", School: in.School, Campus: in.Campus, State: in.State, Keyword: strings.TrimSpace(in.Keyword)}, in.ReviewPaging)
	})
	Register(a, op("GET", adminReviews+"/{id}", "getAdminReview"), one, func(ctx context.Context, in *ResourceID) (*output[reviews.Review], error) {
		return contentOutput(a.adminReview(ctx, in.ID))
	})
	Register(a, op("GET", adminReviews+"/{id}/decisions", "listReviewDecisions"), one, func(ctx context.Context, in *reviewHistoryInput) (*output[decisionPage], error) {
		r, err := a.adminReview(ctx, in.ID)
		if err != nil {
			return nil, contentError(err)
		}
		rows, err := a.store.queries.ReviewDecisions(ctx, sqlc.ReviewDecisionsParams{Target: r.ID, School: r.SchoolID, Campus: r.CampusID, BeforeID: in.BeforeID, PageSize: in.Limit + 1})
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
	Register(a, op("POST", adminReviews+"/{id}/moderate", "moderateReview"), one, func(ctx context.Context, in *decideInput) (*output[decisionReceipt], error) {
		return a.moderateReview(ctx, in)
	})
	Register(a, op("POST", adminReviews+"/{id}/author-reveal", "revealReviewAuthor"), adminPolicy(revealPermission, ScopeResource), a.revealAuthor)
}

func (a *API) adminReview(ctx context.Context, id string) (reviews.Review, error) {
	r, err := reviewService(ctx, a.store.queries).One(ctx, "admin", id, "")
	if err == nil && !currentSession(ctx).allows(moderatePermission, reviewsScope(r.School, r.Campus)) {
		return reviews.Review{}, forbidden()
	}
	return r, err
}

func (a *API) revealAuthor(ctx context.Context, in *revealAuthorInput) (*output[sqlc.RevealReviewAuthorRow], error) {
	var author sqlc.RevealReviewAuthorRow
	err := a.audited(ctx, in.Body.value(), func(tx pgx.Tx) (auditEvent, error) {
		w := reviews.Writer{Tx: tx, Service: reviewService(ctx, sqlc.New(tx))}
		r, e := w.Lock(ctx, in.ID, "", true)
		if e != nil {
			return auditEvent{}, e
		}
		scope := reviewsScope(r.School, r.Campus)
		if _, err := authorizeInTx(ctx, tx, revealPermission, scope, in.Body.value()); err != nil {
			return auditEvent{}, err
		}
		author, e = w.Q.RevealReviewAuthor(ctx, r.ID)
		return auditEvent{action: "reviews.author.read", kind: "review", target: r.ID, scope: scope}, e
	})
	return contentOutput(author, err)
}

func (a *API) moderateReview(ctx context.Context, in *decideInput) (*output[decisionReceipt], error) {
	d := in.Body.Decision
	d.Reason = strings.TrimSpace(d.Reason)
	if d.Reason == "" && !Current(ctx).IsSuperAdmin {
		return nil, invalid()
	}
	var review reviews.Review
	opts := replayOptions{pool: a.Pool(), scope: moderatePermission + ":" + Current(ctx).ID, key: in.Key, request: in}
	opts.authorize = func(tx pgx.Tx) error {
		w := reviews.Writer{Tx: tx, Service: reviewService(ctx, sqlc.New(tx))}
		var err error
		review, err = w.Lock(ctx, in.ID, "", true)
		if err != nil {
			return err
		}
		_, err = authorizeInTx(ctx, tx, moderatePermission, reviewsScope(review.School, review.Campus), d.Reason)
		return err
	}
	return contentOutput(run(ctx, opts, func(tx pgx.Tx) (decisionReceipt, error) {
		if in.Body.Expected != review.Revision {
			return decisionReceipt{}, conflict()
		}
		kind := "review"
		if review.Kind == "reply" {
			kind = "review_reply"
		}
		id, err := moderation.Enqueue(ctx, tx, sqlc.QueueTaskParams{Module: "reviews", Sid: review.SchoolID, Campus: review.CampusID, Kind: kind, Target: review.ID, Revision: review.Revision, SearchText: review.SearchText()})
		if err != nil {
			return decisionReceipt{}, err
		}
		task, err := moderation.Get(ctx, tx, id)
		if err != nil {
			return decisionReceipt{}, err
		}
		return a.completeDecision(ctx, tx, task, d, moderatePermission)
	}))
}
