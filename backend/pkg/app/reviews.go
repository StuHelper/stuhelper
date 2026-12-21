package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	schoolReviews = schoolPath + "/reviews"
	reviewPath    = "/api/v1/reviews/{short_code}"
	draftsPath    = "/api/v1/me/review-drafts"
)

func contentError(err error) error {
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, reviews.ErrInvalid), errors.As(err, &pg) && (pg.Code == "22P02" || pg.Code == "23514"):
		return Invalid()
	case errors.Is(err, reviews.ErrConflict), errors.Is(err, moderation.ErrConflict):
		return Conflict()
	case errors.Is(err, reviews.ErrForbidden):
		return Forbidden()
	}
	return ResourceError(err)
}
func contentOutput[T any](v T, err error) (*output[T], error) {
	return &output[T]{v}, contentError(err)
}

// Read through the caller's connection, including on publication from a draft.
func reviewService(ctx context.Context, q *sqlc.Queries) reviews.Service {
	return reviews.Service{Q: q, UID: Current(ctx).ID, Policy: func(ctx context.Context, school string) (reviews.Settings, error) {
		rows, err := q.Settings(ctx, school)
		if err != nil {
			return reviews.Settings{}, err
		}
		snapshot, err := ResolvePolicies(rows, school, []Definition{ReviewMode, MinReviews, EditMinutes})
		if err != nil {
			return reviews.Settings{}, err
		}
		mode, _ := PolicyValue(snapshot, ReviewMode)
		minCount, _ := PolicyValue(snapshot, MinReviews)
		minutes, _ := PolicyValue(snapshot, EditMinutes)
		return reviews.Settings{Mode: mode, MinReviews: minCount, EditMinutes: minutes}, nil
	}}
}

func writeReview[T any](ctx context.Context, a *routes, scope, key string, request any, fn func(reviews.Writer) (T, error)) (*output[T], error) {
	policy := UserActiveOnly
	if action, ok := request.(reviews.ReviewAction); ok && action.Action == "withdraw" {
		policy = UserAllowClosing
	}
	authorize := func(tx pgx.Tx) error { return LockUserInTx(ctx, tx, Current(ctx).ID, policy) }
	apply := func(tx pgx.Tx) (T, error) {
		return fn(reviews.Writer{Tx: tx, Service: reviewService(ctx, sqlc.New(tx)), NotifyReply: reviewHandler{notify: a.NotifyTx}.notifyReply})
	}
	if scope != "" {
		return contentOutput(RunAuthorized(ctx, ReplayOptions{Pool: a.Pool(), Scope: scope + ":" + Current(ctx).ID, Key: key, Request: request, Authorize: authorize}, apply))
	}
	var result T
	err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		if err := authorize(tx); err != nil {
			return err
		}
		var e error
		result, e = apply(tx)
		return e
	})
	return contentOutput(result, err)
}

type ReviewFilter struct {
	TargetKind string `query:"target_kind" enum:"course,teacher"`
	TargetID   string `query:"target_id" format:"uuid"`
	TargetCode string `query:"target_code" pattern:"^[1-9][0-9]{9}$"`
	TeacherID  string `query:"teacher_id" format:"uuid"`
	TermID     string `query:"term_id" format:"uuid"`
}
type ReviewTargetInput struct {
	SchoolPathInput
	TargetKind string `query:"target_kind" required:"true" enum:"course,teacher"`
	TargetID   string `query:"target_id" format:"uuid"`
	TargetCode string `query:"target_code" pattern:"^[1-9][0-9]{9}$"`
}
type summaryInput struct {
	ReviewTargetInput
	TeacherID string `query:"teacher_id" format:"uuid"`
	TermID    string `query:"term_id" format:"uuid"`
}
type ReviewPaging struct {
	Kind   string `query:"kind" enum:"course,mentor,reply"`
	Sort   string `query:"sort" enum:"recent,votes,replies,rating" default:"recent"`
	Limit  int32  `query:"limit" default:"30" minimum:"1" maximum:"100"`
	Cursor string `query:"cursor" maxLength:"4096"`
}
type listReviewsInput struct {
	SchoolPathInput
	ReviewFilter
	ReviewPaging
}
type batchSummaryInput struct {
	SchoolPathInput
	TargetKind string `query:"target_kind" required:"true" enum:"course,teacher"`
	IDs        string `query:"ids" required:"true" minLength:"1" maxLength:"3699" pattern:"^[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12}(,[a-fA-F0-9]{8}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{4}-[a-fA-F0-9]{12})*$"`
}
type reviewSummaries struct {
	Items []reviews.ReviewSummary `json:"items" nullable:"false"`
}

func (a *routes) reviewPage(ctx context.Context, p sqlc.BrowseReviewsParams, in ReviewPaging) (*output[reviews.ReviewPage], error) {
	p.PageSize = in.Limit
	p.Ordering = in.Sort
	p.Kind = in.Kind
	if p.Kind == "" && p.Audience == "member" {
		p.Kind = "roots"
	}
	p.Uid = Current(ctx).ID
	filter, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	codec := Codec[reviews.Position]{Key: []byte(a.Config().CursorKey), Scope: "reviews:" + string(filter), MaxBytes: 512}
	if in.Cursor != "" {
		pos, e := codec.Decode(in.Cursor)
		if e != nil {
			return nil, e
		}
		p.LastID = pos.ID
		p.LastScore = pos.Score
	}
	page, next, err := reviewService(ctx, a.Queries()).Browse(ctx, p)
	if next != nil {
		page.NextCursor, err = codec.Encode(*next)
	}
	return contentOutput(page, err)
}

func (a *routes) reviewRoutes() {
	a.reviewSchema()
	read := RoutePolicy{Auth: Member, Cache: CachePrivateETag, Guard: Protected, Consent: Required}
	private := read
	private.Cache = CacheNoStore
	a.termRoutes(read)
	Register(a.API, op("GET", schoolReviews, "listReviews"), read, func(ctx context.Context, in *listReviewsInput) (*output[reviews.ReviewPage], error) {
		if in.TargetCode != "" {
			target, err := reviewService(ctx, a.Queries()).Target(ctx, in.School, in.TargetKind, in.TargetID, in.TargetCode)
			if err != nil {
				return nil, contentError(err)
			}
			in.TargetID = target.ID
		}
		return a.reviewPage(ctx, sqlc.BrowseReviewsParams{Audience: "member", School: in.School, TargetKind: in.TargetKind, Target: in.TargetID, Term: in.TermID, Teacher: in.TeacherID}, in.ReviewPaging)
	})
	Register(a.API, op("GET", schoolReviews+"/summary", "getReviewSummary"), read, func(ctx context.Context, in *summaryInput) (*output[reviews.ReviewSummary], error) {
		s := reviewService(ctx, a.Queries())
		target, err := s.Target(ctx, in.School, in.TargetKind, in.TargetID, in.TargetCode)
		if err != nil {
			return nil, contentError(err)
		}
		items, err := s.Summaries(ctx, sqlc.ReviewStatsParams{School: in.School, Kind: in.TargetKind, Ids: []string{target.ID}, Teacher: in.TeacherID, Term: in.TermID})
		if err != nil {
			return nil, contentError(err)
		}
		return contentOutput(items[0], nil)
	})
	Register(a.API, op("GET", schoolReviews+"/summaries", "getReviewSummaries"), read, func(ctx context.Context, in *batchSummaryInput) (*output[reviewSummaries], error) {
		ids := strings.Split(strings.ToLower(in.IDs), ",")
		if len(ids) > 100 {
			return nil, Invalid()
		}
		items, err := reviewService(ctx, a.Queries()).Summaries(ctx, sqlc.ReviewStatsParams{School: in.School, Kind: in.TargetKind, Ids: ids})
		return contentOutput(reviewSummaries{Items: items}, err)
	})
	Register(a.API, op("GET", schoolReviews+"/composer", "getReviewComposer"), private, func(ctx context.Context, in *ReviewTargetInput) (*output[reviews.Composer], error) {
		return contentOutput(reviewService(ctx, a.Queries()).Composer(ctx, in.School, in.TargetKind, in.TargetID, in.TargetCode))
	})
	Register(a.API, op("GET", reviewPath, "getReview"), read, func(ctx context.Context, in *ShortCodeInput) (*output[reviews.ReviewDetail], error) {
		var detail reviews.ReviewDetail
		err := pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			var e error
			detail, e = reviewService(ctx, sqlc.New(tx)).Detail(ctx, in.Code, a.replyCodec(ctx, in.Code, 20))
			return e
		})
		return contentOutput(detail, err)
	})
	Register(a.API, op("GET", reviewPath+"/replies", "listReviewReplies"), RoutePolicy{Auth: Member, Cache: CachePrivateETag, Guard: None, Consent: Required}, func(ctx context.Context, in *struct {
		ShortCodeInput
		Cursor string `query:"cursor" maxLength:"4096"`
		Limit  int32  `query:"limit" default:"20" minimum:"1" maximum:"100"`
		Focus  string `query:"focus_id" format:"uuid"`
	}) (*output[reviews.ReviewReplyPage], error) {
		var page reviews.ReviewReplyPage
		err := pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			s := reviewService(ctx, sqlc.New(tx))
			root, err := s.One(ctx, "member", "", in.Code)
			if err != nil {
				return err
			}
			page, err = s.Replies(ctx, root, a.replyCodec(ctx, in.Code, in.Limit), in.Cursor, in.Focus, in.Limit)
			return err
		})
		return contentOutput(page, err)
	})
	Register(a.API, op("GET", "/api/v1/me/reviews", "listMyReviews"), private, func(ctx context.Context, in *ReviewPaging) (*output[reviews.ReviewPage], error) {
		return a.reviewPage(ctx, sqlc.BrowseReviewsParams{Audience: "mine"}, *in)
	})
	Register(a.API, op("GET", "/api/v1/me/reviews/{id}", "getMyReview"), private, func(ctx context.Context, in *ResourceID) (*output[reviews.Review], error) {
		return contentOutput(reviewService(ctx, a.Queries()).One(ctx, "mine", in.ID, ""))
	})
	Register(a.API, op("GET", "/api/v1/me/review-votes", "listMyReviewVotes"), private, func(ctx context.Context, _ *struct{}) (*output[[]sqlc.MyReviewVotesRow], error) {
		items, err := a.Queries().MyReviewVotes(ctx, Current(ctx).ID)
		if items == nil {
			items = []sqlc.MyReviewVotesRow{}
		}
		return contentOutput(items, err)
	})
	a.reviewWrites(private)
	a.draftRoutes(private)
}

type replyInput struct {
	ShortCodeInput
	Key  string `header:"Idempotency-Key" required:"true"`
	Body reviews.ReviewReply
}
type patchReviewInput struct {
	ShortCodeInput
	Body struct {
		ExpectedRevision
		reviews.EditReview
	}
}
type reviewActionInput struct {
	ShortCodeInput
	Key  string `header:"Idempotency-Key" required:"true"`
	Body reviews.ReviewAction
}
type voteInput struct {
	ShortCodeInput
	Body struct {
		Vote int16 `json:"vote" enum:"-1,0,1"`
	}
}

func (a *routes) reviewWrites(p RoutePolicy) {
	Register(a.API, op("POST", schoolReviews, "createReview"), p, func(ctx context.Context, in *createInput[reviews.NewReview]) (*output[reviews.Review], error) {
		return writeReview(ctx, a, "review.create:"+in.School, in.Key, in.Body, func(w reviews.Writer) (reviews.Review, error) { return w.Create(ctx, in.School, in.Body) })
	})
	Register(a.API, op("POST", reviewPath+"/replies", "replyToReview"), p, func(ctx context.Context, in *replyInput) (*output[reviews.Review], error) {
		return writeReview(ctx, a, "review.reply:"+in.Code, in.Key, in.Body, func(w reviews.Writer) (reviews.Review, error) { return w.Reply(ctx, in.Code, in.Body) })
	})
	Register(a.API, op("PATCH", reviewPath, "editReview"), p, func(ctx context.Context, in *patchReviewInput) (*output[reviews.Review], error) {
		return writeReview(ctx, a, "", "", nil, func(w reviews.Writer) (reviews.Review, error) {
			return w.Edit(ctx, in.Code, in.Body.Expected, in.Body.EditReview)
		})
	})
	Register(a.API, op("POST", reviewPath+"/actions", "actOnReview"), p, func(ctx context.Context, in *reviewActionInput) (*output[reviews.ActionResult], error) {
		return writeReview(ctx, a, "review.action:"+in.Code, in.Key, in.Body, func(w reviews.Writer) (reviews.ActionResult, error) { return w.Act(ctx, in.Code, in.Body) })
	})
	Register(a.API, op("PUT", reviewPath+"/vote", "voteReview"), p, func(ctx context.Context, in *voteInput) (*output[reviews.VoteResult], error) {
		return writeReview(ctx, a, "", "", nil, func(w reviews.Writer) (reviews.VoteResult, error) { return w.Vote(ctx, in.Code, in.Body.Vote) })
	})
}

type newDraftInput struct {
	Key  string `header:"Idempotency-Key" required:"true"`
	Body reviews.NewDraft
}
type editDraftInput struct {
	ResourceID
	Body struct {
		ExpectedRevision
		Payload   *reviews.DraftPayload `json:"payload,omitempty"`
		Withdrawn *bool                 `json:"withdrawn,omitempty"`
	}
}
type publishDraftInput struct {
	ResourceID
	Key  string `header:"Idempotency-Key" required:"true"`
	Body ExpectedRevision
}

func (a *routes) draftRoutes(p RoutePolicy) {
	Register(a.API, op("GET", draftsPath, "listReviewDrafts"), p, func(ctx context.Context, _ *struct{}) (*output[[]reviews.ReviewDraft], error) {
		return contentOutput(reviewService(ctx, a.Queries()).Drafts(ctx))
	})
	Register(a.API, op("POST", draftsPath, "createReviewDraft"), p, func(ctx context.Context, in *newDraftInput) (*output[reviews.ReviewDraft], error) {
		return writeReview(ctx, a, "review.draft.create", in.Key, in.Body, func(w reviews.Writer) (reviews.ReviewDraft, error) { return w.CreateDraft(ctx, in.Body) })
	})
	Register(a.API, op("PATCH", draftsPath+"/{id}", "updateReviewDraft"), p, func(ctx context.Context, in *editDraftInput) (*output[reviews.ReviewDraft], error) {
		return writeReview(ctx, a, "", "", nil, func(w reviews.Writer) (reviews.ReviewDraft, error) {
			return w.EditDraft(ctx, in.ID, in.Body.Expected, in.Body.Payload, in.Body.Withdrawn)
		})
	})
	Register(a.API, op("DELETE", draftsPath+"/{id}", "deleteReviewDraft"), p, func(ctx context.Context, in *ResourceID) (*struct{}, error) {
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			if err := LockUserInTx(ctx, tx, Current(ctx).ID, UserAllowClosing); err != nil {
				return err
			}
			return (reviews.Writer{Tx: tx, Service: reviewService(ctx, sqlc.New(tx))}).DeleteDraft(ctx, in.ID)
		})
		return &struct{}{}, contentError(err)
	})
	Register(a.API, op("POST", draftsPath+"/{id}/publish", "publishReviewDraft"), p, func(ctx context.Context, in *publishDraftInput) (*output[reviews.Review], error) {
		return writeReview(ctx, a, "review.publish:"+in.ID, in.Key, in.Body, func(w reviews.Writer) (reviews.Review, error) { return w.Publish(ctx, in.ID, in.Body.Expected) })
	})
}

func (a *routes) replyCodec(ctx context.Context, code string, limit int32) Codec[string] {
	return Codec[string]{Key: []byte(a.Config().CursorKey), Scope: fmt.Sprintf("review-replies:%s:%s:%d", Current(ctx).ID, code, limit), MaxBytes: 128}
}
