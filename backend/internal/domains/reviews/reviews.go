package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	schoolReviews = "/api/v1/schools/{school}/reviews"
	reviewPath    = "/api/v1/reviews/{short_code}"
	draftsPath    = "/api/v1/me/review-drafts"
)

func contentError(err error) error {
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, ErrInvalid), errors.As(err, &pg) && (pg.Code == "22P02" || pg.Code == "23514"):
		return appcore.Invalid()
	case errors.Is(err, ErrConflict), errors.Is(err, moderation.ErrConflict):
		return appcore.Conflict()
	case errors.Is(err, ErrForbidden):
		return appcore.Forbidden()
	}
	return appcore.ResourceError(err)
}
func contentOutput[T any](v T, err error) (*output[T], error) {
	return &output[T]{v}, contentError(err)
}

// Read through the caller's connection, including on publication from a draft.
func reviewService(ctx context.Context, q *sqlc.Queries) Service {
	return Service{Q: q, UID: appcore.Current(ctx).ID, Policy: func(ctx context.Context, school string) (Settings, error) {
		return readSettings(ctx, q, school)
	}}
}

func writeReview[T any](ctx context.Context, a *routes, scope, key string, request any, checkScope func(pgx.Tx) error, checkReplay func(pgx.Tx, []byte) error, fn func(Writer) (T, error)) (*output[T], error) {
	policy := appcore.UserActiveOnly
	if action, ok := request.(ReviewAction); ok && action.Action == "withdraw" {
		policy = appcore.UserAllowClosing
	}
	if vote, ok := request.(int16); ok && vote == 0 {
		policy = appcore.UserAllowClosing
	}
	authorize := func(tx pgx.Tx) error {
		if err := appcore.LockUserInTx(ctx, tx, appcore.Current(ctx).ID, policy); err != nil {
			return err
		}
		if checkScope != nil {
			return checkScope(tx)
		}
		return nil
	}
	apply := func(tx pgx.Tx) (T, error) {
		return fn(Writer{Tx: tx, Service: a.service(ctx, tx), api: a.API})
	}
	if scope != "" {
		return contentOutput(appcore.RunAuthorized(ctx, appcore.ReplayOptions{
			Pool:            a.Pool(),
			Scope:           scope + ":" + appcore.Current(ctx).ID,
			Key:             key,
			Request:         request,
			Authorize:       authorize,
			AuthorizeReplay: checkReplay,
		}, apply))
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

func checkReviewCodeScope(ctx context.Context, a *appcore.API, opID, code string) func(pgx.Tx) error {
	return func(tx pgx.Tx) error {
		school, err := sqlc.New(tx).ReviewSchoolByCode(ctx, code)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if prob := a.CheckGuardScope(ctx, opID, school); prob != nil {
			return prob
		}
		return nil
	}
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
type composerInput struct {
	ReviewTargetInput
	TeacherReply bool `query:"teacher_reply"`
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
type ReviewSummaries struct {
	Items []ReviewSummary `json:"items" nullable:"false"`
}

// Complete the read transaction before consulting an optional reader provider.
func (a *routes) markReviews(ctx context.Context, groups ...[]Review) error {
	marks := map[string]string{}
	for _, items := range groups {
		for i := range items {
			school := items[i].School
			mark, ok := marks[school]
			if !ok {
				var err error
				mark, err = a.ReviewMark(ctx, school)
				if err != nil {
					return err
				}
				marks[school] = mark
			}
			items[i].ReaderMark = mark
		}
	}
	return nil
}

func (a *routes) reviewPage(ctx context.Context, p sqlc.BrowseReviewsParams, in ReviewPaging) (*output[ReviewPage], error) {
	p.PageSize = in.Limit
	p.Ordering = in.Sort
	p.Kind = in.Kind
	if p.Kind == "" && p.Audience == "member" {
		p.Kind = "roots"
	}
	p.Uid = appcore.Current(ctx).ID
	filter, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	codec := appcore.Codec[Position]{Key: []byte(a.Config().CursorKey), Scope: "reviews:" + string(filter), MaxBytes: 512}
	if in.Cursor != "" {
		pos, e := codec.Decode(in.Cursor)
		if e != nil {
			return nil, e
		}
		p.LastID = pos.ID
		p.LastScore = pos.Score
	}
	var page ReviewPage
	var next *Position
	err = pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var e error
		page, next, e = a.service(ctx, tx).Browse(ctx, p)
		return e
	})
	if next != nil {
		page.NextCursor, err = codec.Encode(*next)
	}
	if err == nil && p.Audience != "admin" {
		err = a.markReviews(ctx, page.Items)
	}
	return contentOutput(page, err)
}

func (a *routes) reviewRoutes() {
	a.reviewSchema()
	read := appcore.RoutePolicy{Auth: appcore.Member, Cache: appcore.CachePrivateETag, Guard: appcore.Protected, Consent: appcore.Required}
	private := read
	private.Cache = appcore.CacheNoStore
	read.EligibilityAction = "read_full"
	a.presentationRoutes(read)
	composer := read
	composer.Cache = appcore.CacheNoStore

	appcore.Register(a.API, op("GET", schoolReviews, "listReviews"), read, func(ctx context.Context, in *listReviewsInput) (*output[ReviewPage], error) {
		if in.TargetCode != "" {
			target, err := reviewService(ctx, a.Queries()).Target(ctx, in.School, in.TargetKind, in.TargetID, in.TargetCode)
			if err != nil {
				return nil, contentError(err)
			}
			in.TargetID = target.ID
		}
		return a.reviewPage(ctx, sqlc.BrowseReviewsParams{Audience: "member", School: in.School, TargetKind: in.TargetKind, Target: in.TargetID, Term: in.TermID, Teacher: in.TeacherID}, in.ReviewPaging)
	})
	appcore.Register(a.API, op("GET", schoolReviews+"/summary", "getReviewSummary"), read, func(ctx context.Context, in *summaryInput) (*output[ReviewSummary], error) {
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
	appcore.Register(a.API, op("GET", schoolReviews+"/summaries", "getReviewSummaries"), read, func(ctx context.Context, in *batchSummaryInput) (*output[ReviewSummaries], error) {
		ids := strings.Split(strings.ToLower(in.IDs), ",")
		if len(ids) > 100 {
			return nil, appcore.Invalid()
		}
		items, err := reviewService(ctx, a.Queries()).Summaries(ctx, sqlc.ReviewStatsParams{School: in.School, Kind: in.TargetKind, Ids: ids})
		return contentOutput(ReviewSummaries{Items: items}, err)
	})
	appcore.Register(a.API, op("GET", schoolReviews+"/composer", "getReviewComposer"), composer, func(ctx context.Context, in *composerInput) (*output[Composer], error) {
		return contentOutput(reviewService(ctx, a.Queries()).Composer(ctx, in, a.API))
	})
	appcore.Register(a.API, op("GET", reviewPath, "getReview"), read, func(ctx context.Context, in *ShortCodeInput) (*output[ReviewDetail], error) {
		var detail ReviewDetail
		err := pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			var e error
			detail, e = a.service(ctx, tx).Detail(ctx, in.Code, a.replyCodec(ctx, in.Code, 20))
			return e
		})
		if err == nil {
			detail.ReaderMark, err = a.ReviewMark(ctx, detail.School)
			for i := range detail.Replies {
				detail.Replies[i].ReaderMark = detail.ReaderMark
			}
		}
		return contentOutput(detail, err)
	})
	appcore.Register(a.API, op("GET", reviewPath+"/replies", "listReviewReplies"), read, func(ctx context.Context, in *struct {
		ShortCodeInput
		Cursor string `query:"cursor" maxLength:"4096"`
		Limit  int32  `query:"limit" default:"20" minimum:"1" maximum:"100"`
		Focus  string `query:"focus_id" format:"uuid"`
	}) (*output[ReviewReplyPage], error) {
		var page ReviewReplyPage
		err := pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			s := a.service(ctx, tx)
			root, err := s.One(ctx, "member", "", in.Code)
			if err != nil {
				return err
			}
			page, err = s.Replies(ctx, root, a.replyCodec(ctx, in.Code, in.Limit), in.Cursor, in.Focus, in.Limit)
			return err
		})
		if err == nil {
			err = a.markReviews(ctx, page.Items, page.FocusedChain)
		}
		return contentOutput(page, err)
	})
	appcore.Register(a.API, op("GET", "/api/v1/me/reviews", "listMyReviews"), private, func(ctx context.Context, in *ReviewPaging) (*output[ReviewPage], error) {
		return a.reviewPage(ctx, sqlc.BrowseReviewsParams{Audience: "mine"}, *in)
	})
	appcore.Register(a.API, op("GET", "/api/v1/me/reviews/{id}", "getMyReview"), private, func(ctx context.Context, in *appcore.ResourceID) (*output[Review], error) {
		var rev Review
		err := pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			var e error
			rev, e = a.service(ctx, tx).One(ctx, "mine", in.ID, "")
			return e
		})
		if err == nil {
			if prob := a.CheckGuardScope(ctx, "getMyReview", rev.School); prob != nil {
				return nil, prob
			}
		}
		if err == nil {
			rev.ReaderMark, err = a.ReviewMark(ctx, rev.School)
		}
		return contentOutput(rev, err)
	})
	appcore.Register(a.API, op("GET", "/api/v1/me/review-votes", "listMyReviewVotes"), private, a.myVotes)
	a.reviewWrites(private)
	a.draftRoutes(private)
}

type replyInput struct {
	ShortCodeInput
	Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
	Body ReviewReply
}
type patchReviewInput struct {
	ShortCodeInput
	Body struct {
		appcore.ExpectedRevision
		EditReview
	}
}
type reviewActionInput struct {
	ShortCodeInput
	Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
	Body ReviewAction
}
type voteInput struct {
	ShortCodeInput
	Body struct {
		Vote int16 `json:"vote" enum:"-1,0,1"`
	}
}

func (a *routes) reviewWrites(p appcore.RoutePolicy) {
	appcore.Register(a.API, op("POST", schoolReviews, "createReview"), p, func(ctx context.Context, in *createInput[NewReview]) (*output[Review], error) {
		var syncRes *appcore.EnrollmentSyncResult
		if in.Body.Kind == "course" && a.AcademicEnrollmentSyncer() != nil && in.Body.TermID != "" {
			if schoolID, err := a.Queries().GetActiveSchoolIDBySlug(ctx, in.School); err == nil && schoolID != "" {
				if res, ok, syncErr := a.FetchAcademicEnrollments(ctx, appcore.Current(ctx).ID, schoolID, in.Body.TermID); ok && syncErr == nil {
					syncRes = &res
				}
			}
		}
		return writeReview(ctx, a, "review.create:"+in.School, in.Key, in.Body, nil, nil, func(w Writer) (Review, error) {
			return w.CreateWithSync(ctx, in.School, in.Body, syncRes)
		})
	})
	appcore.Register(a.API, op("POST", reviewPath+"/replies", "replyToReview"), p, func(ctx context.Context, in *replyInput) (*output[Review], error) {
		return writeReview(ctx, a, "review.reply:"+in.Code, in.Key, in.Body, checkReviewCodeScope(ctx, a.API, "replyToReview", in.Code), nil, func(w Writer) (Review, error) { return w.Reply(ctx, in.Code, in.Body) })
	})
	appcore.Register(a.API, op("PATCH", reviewPath, "editReview"), p, func(ctx context.Context, in *patchReviewInput) (*output[Review], error) {
		return writeReview(ctx, a, "", "", nil, nil, nil, func(w Writer) (Review, error) {
			return w.Edit(ctx, in.Code, in.Body.Expected, in.Body.EditReview)
		})
	})
	appcore.Register(a.API, op("POST", reviewPath+"/actions", "actOnReview"), p, func(ctx context.Context, in *reviewActionInput) (*output[ActionResult], error) {
		return writeReview(ctx, a, "review.action:"+in.Code, in.Key, in.Body, checkReviewCodeScope(ctx, a.API, "actOnReview", in.Code), nil, func(w Writer) (ActionResult, error) { return w.Act(ctx, in.Code, in.Body) })
	})
	appcore.Register(a.API, op("PUT", reviewPath+"/vote", "voteReview"), p, func(ctx context.Context, in *voteInput) (*output[VoteResult], error) {
		return writeReview(ctx, a, "", "", in.Body.Vote, nil, nil, func(w Writer) (VoteResult, error) { return w.Vote(ctx, in.Code, in.Body.Vote) })
	})
}

type newDraftInput struct {
	Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
	Body NewDraft
}
type editDraftInput struct {
	appcore.ResourceID
	Body struct {
		appcore.ExpectedRevision
		Payload   *DraftPayload `json:"payload,omitempty"`
		Withdrawn *bool         `json:"withdrawn,omitempty"`
	}
}
type publishDraftInput struct {
	appcore.ResourceID
	Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
	Body appcore.ExpectedRevision
}

func (a *routes) draftRoutes(p appcore.RoutePolicy) {
	appcore.Register(a.API, op("GET", draftsPath, "listReviewDrafts"), p, a.myDrafts)
	appcore.Register(a.API, op("GET", draftsPath+"/{id}", "getReviewDraft"), p, func(ctx context.Context, in *appcore.ResourceID) (*output[ReviewDraft], error) {
		draft, err := decode[ReviewDraft](a.Queries().MyDraft(ctx, sqlc.MyDraftParams{ID: in.ID, Uid: appcore.Current(ctx).ID}))
		if err == nil {
			if prob := a.CheckGuardScope(ctx, "getReviewDraft", draft.School); prob != nil {
				return nil, prob
			}
			draft, err = draft.projectTarget(ctx, a.API, "getReviewDraft")
		}
		return contentOutput(draft, err)
	})
	appcore.Register(a.API, op("POST", draftsPath, "createReviewDraft"), p, func(ctx context.Context, in *newDraftInput) (*output[ReviewDraft], error) {
		check := func(tx pgx.Tx) error {
			if _, err := sqlc.New(tx).LockSchoolShare(ctx, in.Body.School); err != nil {
				return err
			}
			if prob := a.CheckGuardScope(ctx, "createReviewDraft", in.Body.School); prob != nil {
				return prob
			}
			return nil
		}
		// Keep the original creation receipt, but never persist a catalog name
		// in the replay. Re-resolve it under the same account and school locks.
		var targetName string
		checkReplay := func(tx pgx.Tx, body []byte) error {
			cached, err := decode[ReviewDraft](body, nil)
			if err != nil {
				return err
			}
			current, err := decode[ReviewDraft](sqlc.New(tx).MyDraft(ctx, sqlc.MyDraftParams{ID: cached.ID, Uid: appcore.Current(ctx).ID}))
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			if current.School == cached.School && current.TargetKind == cached.TargetKind && current.TargetID == cached.TargetID {
				current, err = current.projectTarget(ctx, a.API, "createReviewDraft")
				targetName = current.TargetName
			}
			return err
		}
		out, err := writeReview(ctx, a, "review.draft.create", in.Key, in.Body, check, checkReplay, func(w Writer) (ReviewDraft, error) {
			draft, err := w.CreateDraft(ctx, in.Body)
			targetName, draft.TargetName = draft.TargetName, ""
			return draft, err
		})
		if err == nil {
			out.Body.TargetName = targetName
		}
		return out, err
	})
	appcore.Register(a.API, op("PATCH", draftsPath+"/{id}", "updateReviewDraft"), p, func(ctx context.Context, in *editDraftInput) (*output[ReviewDraft], error) {
		return writeReview(ctx, a, "", "", nil, nil, nil, func(w Writer) (ReviewDraft, error) {
			return w.EditDraft(ctx, in.ID, in.Body.Expected, in.Body.Payload, in.Body.Withdrawn)
		})
	})
	appcore.Register(a.API, op("DELETE", draftsPath+"/{id}", "deleteReviewDraft"), p, func(ctx context.Context, in *appcore.ResourceID) (*struct{}, error) {
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			if err := appcore.LockUserInTx(ctx, tx, appcore.Current(ctx).ID, appcore.UserAllowClosing); err != nil {
				return err
			}
			return (Writer{Tx: tx, Service: a.service(ctx, tx), api: a.API}).DeleteDraft(ctx, in.ID)
		})
		return &struct{}{}, contentError(err)
	})
	appcore.Register(a.API, op("POST", draftsPath+"/{id}/publish", "publishReviewDraft"), p, func(ctx context.Context, in *publishDraftInput) (*output[Review], error) {
		uid := appcore.Current(ctx).ID
		check := func(tx pgx.Tx) error {
			school, err := sqlc.New(tx).DraftSchoolByID(ctx, sqlc.DraftSchoolByIDParams{ID: in.ID, Uid: uid})
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			if err != nil {
				return err
			}
			if prob := a.CheckGuardScope(ctx, "publishReviewDraft", school); prob != nil {
				return prob
			}
			return nil
		}
		checkReplay := func(_ pgx.Tx, body []byte) error {
			var cached Review
			if err := json.Unmarshal(body, &cached); err != nil {
				return err
			}
			if prob := a.CheckGuardScope(ctx, "publishReviewDraft", cached.School); prob != nil {
				return prob
			}
			return nil
		}
		var syncRes *appcore.EnrollmentSyncResult
		if a.AcademicEnrollmentSyncer() != nil {
			if target, err := a.Queries().ResolveDraftSyncTarget(ctx, sqlc.ResolveDraftSyncTargetParams{ID: in.ID, Uid: uid}); err == nil && target.Kind == "course" && target.TermID != "" {
				if res, ok, syncErr := a.FetchAcademicEnrollments(ctx, uid, target.SchoolID, target.TermID); ok && syncErr == nil {
					syncRes = &res
				}
			}
		}
		return writeReview(ctx, a, "review.publish:"+in.ID, in.Key, in.Body, check, checkReplay, func(w Writer) (Review, error) {
			return w.PublishWithSync(ctx, in.ID, in.Body.Expected, syncRes)
		})
	})
}

func (a *routes) replyCodec(ctx context.Context, code string, limit int32) appcore.Codec[string] {
	return appcore.Codec[string]{Key: []byte(a.Config().CursorKey), Scope: fmt.Sprintf("review-replies:%s:%s:%d", appcore.Current(ctx).ID, code, limit), MaxBytes: 128}
}

type SchoolPathInput struct {
	School string `path:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
}
type ShortCodeInput struct {
	Code string `path:"short_code" pattern:"^[1-9][0-9]{9}$"`
}

func (in ShortCodeInput) EligibilitySchool(ctx context.Context, a *appcore.API) (string, error) {
	return a.Queries().ReviewSchoolByCode(ctx, in.Code)
}

type createInput[T any] struct {
	SchoolPathInput
	Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
	Body T
}
