package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/StuHelper/stuhelper/backend/internal/number"
	"github.com/jackc/pgx/v5"
)

type Writer struct {
	Service
	Tx  pgx.Tx
	api *appcore.API
}

func (w Writer) Lock(ctx context.Context, id, code string, admin bool) (Review, error) {
	r, err := decode[Review](w.Q.LockReview(ctx, sqlc.LockReviewParams{Uid: w.UID, Admin: admin, ID: id, Code: code}))
	if r.Kind != "course" {
		r.Ratings = nil
	}
	return r, err
}

func (w Writer) visible(ctx context.Context, r Review) error {
	if _, err := w.Target(ctx, r.School, r.TargetKind, r.TargetID, ""); err != nil {
		return err
	}
	if r.State != "published" {
		return pgx.ErrNoRows
	}
	if r.RootID != "" {
		root, err := w.Lock(ctx, r.RootID, "", false)
		if err != nil {
			return err
		}
		if root.State != "published" {
			return pgx.ErrNoRows
		}
	}
	return nil
}

func (w Writer) Create(ctx context.Context, school string, in NewReview) (Review, error) {
	return w.CreateWithSync(ctx, school, in, nil)
}

func (w Writer) CreateWithSync(ctx context.Context, school string, in NewReview, syncRes *appcore.EnrollmentSyncResult) (Review, error) {
	r, err := w.prepareRoot(ctx, school, in, syncRes)
	if err != nil {
		return Review{}, err
	}
	return w.insert(ctx, r, in.ReviewContent)
}

func (w Writer) prepareRoot(ctx context.Context, school string, in NewReview, syncRes *appcore.EnrollmentSyncResult) (Review, error) {
	if (in.Kind != "course" && in.Kind != "mentor") || (in.Kind == "course") != (in.TargetKind == "course") || !in.valid(in.Kind) || (in.Kind == "course") != (in.TermID != "") {
		return Review{}, ErrInvalid
	}
	if in.Kind != "course" {
		if in.EnrollmentStatus != "" || len(in.TeacherIDs) != 0 {
			return Review{}, ErrInvalid
		}
	} else {
		switch in.EnrollmentStatus {
		case "", "enrolled", "not_enrolled", "unknown":
		default:
			return Review{}, ErrInvalid
		}
	}
	if w.api != nil {
		if prob := w.api.CheckEligibility(ctx, appcore.EligibilityInput{
			Action:    "publish_" + in.Kind,
			School:    school,
			Principal: appcore.Current(ctx),
			Operation: "createReview",
		}); prob != nil {
			return Review{}, prob
		}
	}
	if in.Kind == "course" {
		if prob := appcore.CheckReadingRequired(ctx, w.Q, w.UID, "review-faq"); prob != nil {
			return Review{}, prob
		}
	}
	if _, err := w.Q.LockSchoolShare(ctx, school); err != nil {
		return Review{}, err
	}
	target, err := w.Target(ctx, school, in.TargetKind, in.TargetID, "")
	if errors.Is(err, pgx.ErrNoRows) {
		return Review{}, ErrInvalid
	}
	if err != nil {
		return Review{}, err
	}
	if err := w.checkDisclosure(ctx, target.SchoolID, in.ReviewContent); err != nil {
		return Review{}, err
	}
	if in.TeacherIDs == nil {
		in.TeacherIDs = []string{}
	}
	if in.Kind == "course" {
		if err := w.validateOffering(ctx, target.SchoolID, target.ID, in.TermID, in.TeacherIDs); err != nil {
			return Review{}, err
		}
		if len(in.TeacherIDs) == 0 {
			rows, e := w.Q.CourseReviewOptions(ctx, sqlc.CourseReviewOptionsParams{Sid: target.SchoolID, Course: target.ID, Term: in.TermID})
			if e != nil {
				return Review{}, e
			}
			if len(rows) != 1 {
				return Review{}, ErrInvalid
			}
			in.TeacherIDs = rows[0].Teachers
		}
	}
	var enrollStatus string
	var enrollVerified bool
	if in.Kind == "course" {
		enrollStatus, enrollVerified, err = w.courseEnrollment(ctx, target, in, syncRes)
		if err != nil {
			return Review{}, err
		}
	}
	return Review{Kind: in.Kind, School: school, SchoolID: target.SchoolID, CampusID: target.CampusID, TargetKind: in.TargetKind,
		TargetID: target.ID, TeacherIDs: in.TeacherIDs, TermID: in.TermID, EnrollmentStatus: enrollStatus, EnrollmentVerified: enrollVerified}, nil
}

func (w Writer) Reply(ctx context.Context, code string, in ReviewReply) (Review, error) {
	if err := w.Q.ShareReviewSchool(ctx, code); err != nil {
		return Review{}, err
	}
	parent, err := w.Lock(ctx, "", code, false)
	if err != nil {
		return Review{}, err
	}
	if in.ParentID != "" && parent.ID != in.ParentID {
		if parent.Kind == "reply" || parent.State != "published" {
			return Review{}, ErrInvalid
		}
		child, e := decode[Review](w.Q.LockReview(ctx, sqlc.LockReviewParams{Uid: w.UID, ID: in.ParentID, Root: parent.ID}))
		if errors.Is(e, pgx.ErrNoRows) {
			return Review{}, ErrInvalid
		}
		if e != nil {
			return Review{}, e
		}
		parent = child
	}
	if in.TeacherReply && !in.Signed {
		return Review{}, ErrInvalid
	}
	return w.postReply(ctx, parent, ReviewContent{Body: in.Body, Signed: in.Signed}, in.TeacherReply)
}

func (w Writer) replyTo(ctx context.Context, parent Review, c ReviewContent) (Review, error) {
	return w.postReply(ctx, parent, c, false)
}

func (w Writer) replyIdentity(ctx context.Context, parent Review, official bool) (replyIdentity, error) {
	var id replyIdentity
	if w.projection != nil {
		var err error
		id, err = w.projection.identity(ctx, w.Service, parent)
		if err != nil {
			return id, err
		}
	}
	if (official || id.teacher != "") && !id.allowed {
		return id, ErrForbidden
	}
	if id.allowed && parent.TargetKind == "course" {
		if err := w.validateOffering(ctx, parent.SchoolID, parent.TargetID, parent.TermID, []string{id.teacher}); err != nil {
			return id, err
		}
	}
	action := "reply"
	if id.allowed {
		action = "reply_teacher"
	}
	if w.api != nil {
		if prob := w.api.CheckEligibility(ctx, appcore.EligibilityInput{Action: action, School: parent.School, Principal: appcore.Current(ctx), Operation: "replyToReview"}); prob != nil {
			return id, prob
		}
	}
	return id, nil
}

func (w Writer) postReply(ctx context.Context, parent Review, c ReviewContent, official bool) (Review, error) {
	if !c.valid("reply") {
		return Review{}, ErrInvalid
	}
	if err := w.visible(ctx, parent); err != nil {
		return Review{}, err
	}
	id, err := w.replyIdentity(ctx, parent, official)
	if err != nil {
		return Review{}, err
	}
	if id.allowed {
		c.Signed = true
	}
	root := parent.RootID
	if root == "" {
		root = parent.ID
	}
	return w.insert(ctx, Review{Kind: "reply", School: parent.School, SchoolID: parent.SchoolID, CampusID: parent.CampusID,
		TargetKind: parent.TargetKind, TargetID: parent.TargetID, TermID: parent.TermID, ParentID: parent.ID, RootID: root,
		TeacherReply: id.allowed, TeacherID: id.teacher}, c)
}

func encode(r *Ratings, g *Grade) ([]byte, []byte, error) {
	ratings := []byte("{}")
	var grade []byte
	var err error
	if r != nil {
		ratings, err = json.Marshal(r)
	}
	if err == nil && g != nil {
		grade, err = json.Marshal(g)
	}
	return ratings, grade, err
}

func (r Review) policyKind() string {
	switch r.Kind {
	case "reply":
		return "review_reply"
	case "mentor":
		return "mentor"
	default:
		return "review"
	}
}

func (w Writer) insert(ctx context.Context, r Review, c ReviewContent) (Review, error) {
	policy, err := w.Policy(ctx, r.School)
	if err != nil {
		return Review{}, err
	}
	ratings, grade, err := encode(c.Ratings, c.Grade)
	if err != nil {
		return Review{}, err
	}
	r.State, err = appcore.ScreenContent(ctx, w.Tx, r.School, r.policyKind(), policy.Mode, c.Title, c.Body)
	if err != nil {
		return Review{}, err
	}
	r.Revision = 1
	r.ID, err = number.Insert(ctx, w.Tx, "reviews_short_code_key", number.ShortCode, func(sp pgx.Tx, code string) (string, error) {
		r.ShortCode, r.Title, r.Body = code, c.Title, c.Body
		return sqlc.New(sp).CreateReview(ctx, sqlc.CreateReviewParams{Sid: r.SchoolID, Campus: r.CampusID, Code: code,
			Kind: r.Kind, TargetKind: r.TargetKind, Target: r.TargetID, Root: r.RootID, Parent: r.ParentID, Term: r.TermID, Uid: w.UID,
			Signed: c.Signed, TeacherReply: r.TeacherReply, TeacherID: r.TeacherID,
			EnrollmentStatus: r.EnrollmentStatus, EnrollmentVerified: r.EnrollmentVerified,
			Title: c.Title, Body: c.Body, Ratings: ratings, Grade: grade, Method: c.AssessmentMethod, Disclosures: disclosureStrings(c.Disclosures), State: r.State})
	})
	if err != nil {
		return Review{}, err
	}
	if len(r.TeacherIDs) > 0 {
		if err = w.Q.LinkReviewTeachers(ctx, sqlc.LinkReviewTeachersParams{ID: r.ID, Teachers: r.TeacherIDs}); err != nil {
			return Review{}, err
		}
	}
	if err = w.Q.InsertReviewHistory(ctx, sqlc.InsertReviewHistoryParams{ReviewID: r.ID, Origin: "create"}); err != nil {
		return Review{}, err
	}
	if r.State == "published" {
		err = w.adjust(ctx, r, "")
		if err == nil && r.Kind == "reply" {
			err = notifyReply(w.api, ctx, w.Tx, r.ID, w.UID)
		}
		if err == nil && w.api != nil {
			err = w.api.NotifyContentLifecycle(ctx, w.Tx, appcore.ContentLifecycleEvent{
				Module:     "reviews",
				Action:     "published",
				SchoolID:   r.SchoolID,
				TargetKind: r.Kind,
				TargetID:   r.ID,
				AuthorID:   w.UID,
			})
		}
	} else {
		err = w.queueContent(ctx, r)
	}
	if err != nil {
		return Review{}, err
	}
	return w.One(ctx, "mine", r.ID, "")
}

func (w Writer) queueContent(ctx context.Context, r Review) error {
	kind := "review"
	if r.Kind == "reply" {
		kind = "review_reply"
	}
	_, err := w.queue(ctx, r, kind, "", "", "", nil)
	return err
}

func (r Review) SearchText() string { return r.ShortCode + " " + r.Title + " " + r.Body }

func (w Writer) queue(ctx context.Context, r Review, kind, reporter, category, reason string, payload []byte) (string, error) {
	return moderation.Enqueue(ctx, w.Tx, sqlc.QueueTaskParams{Module: "reviews", Kind: kind, Sid: r.SchoolID, Campus: r.CampusID, Target: r.ID,
		SearchText: r.SearchText(), Revision: r.Revision, Reporter: reporter, Category: category, Reason: reason, Payload: payload})
}

// Counters never advance the content revision or invalidate a moderation preview.
func (w Writer) adjust(ctx context.Context, r Review, old string) error {
	if r.Kind != "reply" || (r.State == "published") == (old == "published") {
		return nil
	}
	delta := int32(-1)
	if r.State == "published" {
		delta = 1
	}
	return w.Q.AdjustReplies(ctx, sqlc.AdjustRepliesParams{ID: r.RootID, Delta: delta})
}

func (w Writer) saveWithOrigin(ctx context.Context, r Review, old, keepTask, origin, authorID string) error {
	ratings, grade, err := encode(r.Ratings, r.Grade)
	if err != nil {
		return err
	}
	if err = w.Q.UpdateReview(ctx, sqlc.UpdateReviewParams{ID: r.ID, TeacherID: r.TeacherID, TeacherReply: r.TeacherReply, EnrollmentStatus: r.EnrollmentStatus, EnrollmentVerified: r.EnrollmentVerified, Title: r.Title, Body: r.Body, Signed: r.Signed, Ratings: ratings,
		Grade: grade, Method: r.AssessmentMethod, Disclosures: disclosureStrings(r.Disclosures), State: r.State, Featured: r.Featured, ReasonCode: r.ReasonCode}); err != nil {
		return err
	}
	if err = w.Q.InsertReviewHistory(ctx, sqlc.InsertReviewHistoryParams{ReviewID: r.ID, Origin: origin}); err != nil {
		return err
	}
	if err = w.adjust(ctx, r, old); err != nil {
		return err
	}
	if err = w.Q.RetireReviewTasks(ctx, sqlc.RetireReviewTasksParams{Target: r.ID, KeepID: keepTask}); err != nil {
		return err
	}
	if err = w.Q.RefreshReviewSearch(ctx, r.ID); err != nil {
		return err
	}
	if w.api != nil && r.State != old {
		switch r.State {
		case "published", "hidden", "removed", "withdrawn", "deleted":
			aid := authorID
			if aid == "" {
				aid = w.UID
			}
			if err = w.api.NotifyContentLifecycle(ctx, w.Tx, appcore.ContentLifecycleEvent{
				Module:     "reviews",
				Action:     r.State,
				SchoolID:   r.SchoolID,
				TargetKind: r.Kind,
				TargetID:   r.ID,
				AuthorID:   aid,
			}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r Review) inEditWindow(policy Settings) bool {
	return r.PublishedAt != nil && time.Now().Before(r.PublishedAt.Add(time.Duration(policy.EditMinutes)*time.Minute))
}

func (w Writer) Edit(ctx context.Context, code string, expected int32, edit EditReview) (Review, error) {
	if err := w.Q.ShareReviewSchool(ctx, code); err != nil {
		return Review{}, err
	}
	r, err := w.Lock(ctx, "", code, false)
	if err != nil {
		return Review{}, err
	}
	if w.api != nil {
		if prob := w.api.CheckGuardScope(ctx, "editReview", r.School); prob != nil {
			return Review{}, prob
		}
	}
	if !r.Mine {
		return Review{}, ErrForbidden
	}
	if r.Revision != expected {
		return Review{}, ErrConflict
	}
	policy, err := w.Policy(ctx, r.School)
	if err != nil {
		return Review{}, err
	}
	if r.State != "published" || !r.inEditWindow(policy) {
		return Review{}, ErrForbidden
	}
	if edit == (EditReview{}) {
		return Review{}, ErrInvalid
	}
	if err := w.revise(ctx, &r, edit, policy.Mode, "edit"); err != nil {
		return Review{}, err
	}
	return w.One(ctx, "mine", r.ID, "")
}

func (r *Review) apply(edit EditReview) error {
	if edit.ClearGrade && edit.Grade != nil || edit.ClearAssessment && edit.AssessmentMethod != nil {
		return ErrInvalid
	}
	if edit.ClearGrade {
		r.Grade = nil
	}
	if edit.ClearAssessment {
		r.AssessmentMethod = ""
	}
	if edit.Body != nil {
		r.Body = *edit.Body
	}
	if edit.Title != nil {
		r.Title = *edit.Title
	}
	if edit.Signed != nil {
		if r.TeacherReply && !*edit.Signed {
			return ErrInvalid
		}
		r.Signed = *edit.Signed
	}
	if edit.Ratings != nil {
		r.Ratings = edit.Ratings
	}
	if edit.Grade != nil {
		r.Grade = edit.Grade
	}
	if edit.AssessmentMethod != nil {
		r.AssessmentMethod = *edit.AssessmentMethod
	}
	if edit.Disclosures != nil {
		r.Disclosures = *edit.Disclosures
	}
	return nil
}

// Saving a withdrawal keeps attribution immutable and never extends its lifetime.
// Republish and edit share validation with the direct publication paths.
func (w Writer) revise(ctx context.Context, r *Review, edit EditReview, state, origin string) error {
	if err := r.apply(edit); err != nil {
		return err
	}
	content := ReviewContent{Title: r.Title, Body: r.Body, Signed: r.Signed, Ratings: r.Ratings, Grade: r.Grade, AssessmentMethod: r.AssessmentMethod, Disclosures: r.Disclosures}
	if !content.valid(r.Kind) {
		return ErrInvalid
	}
	if state != "withdrawn" {
		screened, err := appcore.ScreenContent(ctx, w.Tx, r.School, r.policyKind(), state, r.Title, r.Body)
		if err != nil {
			return err
		}
		state = screened
		if r.Kind == "reply" {
			parent, err := w.Lock(ctx, r.ParentID, "", false)
			if err != nil {
				return err
			}
			if err := w.visible(ctx, parent); err != nil {
				return err
			}
			id, err := w.replyIdentity(ctx, parent, r.TeacherReply)
			if err != nil {
				return err
			}
			r.TeacherReply, r.TeacherID = id.allowed, id.teacher
			r.Signed = r.Signed || id.allowed
		} else {
			_, err := w.prepareRoot(ctx, r.School, NewReview{Kind: r.Kind, TargetID: r.TargetID, TargetKind: r.TargetKind, TermID: r.TermID, TeacherIDs: r.TeacherIDs, ReviewContent: content}, nil)
			if err != nil {
				return err
			}
		}
	}
	old := r.State
	r.State = state
	if err := w.saveWithOrigin(ctx, *r, old, "", origin, ""); err != nil {
		return err
	}
	r.Revision++
	if state == "pending" || state == "flagged" {
		return w.queueContent(ctx, *r)
	}
	return nil
}

type ReviewAction struct {
	Input            *EditReview `json:"input,omitempty"`
	Action           string      `json:"action" enum:"append,withdraw,delete,save_withdrawn,republish,request_edit,request_delete,appeal,report"`
	Body             string      `json:"body,omitempty" maxLength:"20000"`
	Category         string      `json:"category,omitempty" maxLength:"80"`
	Reason           string      `json:"reason,omitempty" maxLength:"500"`
	ExpectedRevision int32       `json:"expected_revision,omitempty" minimum:"1"`
}
type ActionResult struct {
	Revision int32  `json:"revision"`
	State    string `json:"state"`
	TaskID   string `json:"task_id,omitempty" format:"uuid"`
	AppendID string `json:"append_id,omitempty" format:"uuid"`
}
type proposal struct {
	Body     string `json:"body,omitempty"`
	AppendID string `json:"append_id,omitempty"`
}

func (w Writer) Act(ctx context.Context, code string, in ReviewAction) (ActionResult, error) {
	var out ActionResult
	if err := w.Q.ShareReviewSchool(ctx, code); err != nil {
		return out, err
	}
	r, err := w.Lock(ctx, "", code, false)
	if err != nil {
		return out, err
	}
	if in.Action == "report" {
		if err = w.visible(ctx, r); err != nil {
			return out, err
		}
	} else if !r.Mine {
		return out, ErrForbidden
	}
	if in.ExpectedRevision != 0 && r.Revision != in.ExpectedRevision {
		return out, ErrConflict
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Category != "" && moderation.CategoryCode(in.Category) == "" {
		return out, ErrInvalid
	}
	out.State, out.Revision = r.State, r.Revision
	if r.State == "deleted" {
		return out, ErrConflict
	}
	if in.Input != nil && in.Action != "save_withdrawn" && in.Action != "republish" {
		return out, ErrInvalid
	}
	var kind string
	var p proposal
	switch in.Action {
	case "withdraw", "delete":
		if r.State != "published" && r.State != "pending" && r.State != "flagged" && (in.Action != "delete" || r.State != "withdrawn") {
			return out, ErrConflict
		}
		policy, e := w.Policy(ctx, r.School)
		if e != nil {
			return out, e
		}
		if r.PublishedAt != nil && !r.inEditWindow(policy) && r.State != "withdrawn" {
			kind = "review_" + in.Action + "_request"
			break
		}
		old := r.State
		r.State = "withdrawn"
		if in.Action == "delete" {
			r.State = "deleted"
		}
		out.State, out.Revision = r.State, r.Revision+1
		return out, w.saveWithOrigin(ctx, r, old, "", in.Action, "")
	case "save_withdrawn", "republish":
		if r.State != "withdrawn" {
			return out, ErrConflict
		}
		active, e := w.Q.ReviewWithdrawalActive(ctx, r.ID)
		if e != nil {
			return out, e
		}
		if !active {
			return out, ErrConflict
		}
		var edit EditReview
		if in.Input != nil {
			edit = *in.Input
		}
		if in.Body != "" {
			if edit.Body != nil {
				return out, ErrInvalid
			}
			edit.Body = &in.Body
		}
		if in.Action == "save_withdrawn" && edit == (EditReview{}) {
			return out, ErrInvalid
		}
		state := "withdrawn"
		if in.Action == "republish" {
			policy, e := w.Policy(ctx, r.School)
			if e != nil {
				return out, e
			}
			state = policy.Mode
		}
		if err := w.revise(ctx, &r, edit, state, in.Action); err != nil {
			return out, err
		}
		out.State, out.Revision = r.State, r.Revision
		return out, nil
	case "append":
		if strings.TrimSpace(in.Body) == "" || r.Kind == "reply" || r.State != "published" {
			return out, ErrInvalid
		}
		policy, e := w.Policy(ctx, r.School)
		if e != nil {
			return out, e
		}
		if r.PublishedAt == nil || r.inEditWindow(policy) {
			return out, ErrConflict
		}
		allowed, e := w.Q.ReviewAppendAllowed(ctx, sqlc.ReviewAppendAllowedParams{ID: r.ID, Maximum: int32(policy.AppendMax), Cooldown: int32(policy.AppendCooldown)})
		if e != nil {
			return out, e
		}
		if !allowed {
			return out, ErrConflict
		}
		if w.api != nil {
			if prob := w.api.CheckEligibility(ctx, appcore.EligibilityInput{Action: "publish_" + r.Kind, School: r.School, Principal: appcore.Current(ctx), Operation: "actOnReview"}); prob != nil {
				return out, prob
			}
		}
		out.State, err = appcore.ScreenContent(ctx, w.Tx, r.School, "review_append", policy.Mode, in.Body)
		if err != nil {
			return out, err
		}
		if out.State == "flagged" {
			out.State = "pending"
		}
		out.AppendID, err = w.Q.AddAppend(ctx, sqlc.AddAppendParams{ID: r.ID, State: out.State, Body: in.Body})
		if err != nil || out.State == "published" {
			return out, err
		}
		kind = "review_append"
		p.AppendID = out.AppendID
	case "report":
		if in.Reason == "" || in.Category == "" {
			return out, ErrInvalid
		}
		if w.api != nil {
			if prob := w.api.CheckEligibility(ctx, appcore.EligibilityInput{
				Action:    "report",
				School:    r.School,
				Principal: appcore.Current(ctx),
				Operation: "actOnReview",
			}); prob != nil {
				return out, prob
			}
		}
		kind = "review_report"
	case "request_edit":
		if r.State != "published" || strings.TrimSpace(in.Body) == "" {
			return out, ErrInvalid
		}
		if _, err := appcore.ScreenContent(ctx, w.Tx, r.School, r.policyKind(), "pending", r.Title, in.Body); err != nil {
			return out, err
		}
		kind = "review_edit_request"
		p.Body = in.Body
	case "request_delete":
		if r.State == "withdrawn" || r.State == "removed" {
			return out, ErrConflict
		}
		kind = "review_delete_request"
	case "appeal":
		allowed, err := canAppeal(ctx, w.Tx, r)
		if err != nil {
			return out, err
		}
		if !allowed {
			if r.State == "hidden" || r.State == "removed" {
				return out, ErrConflict
			}
			return out, ErrInvalid
		}
		kind = "review_appeal"
	default:
		return out, ErrInvalid
	}
	payload, err := json.Marshal(p)
	if err != nil {
		return out, err
	}
	out.TaskID, err = w.queue(ctx, r, kind, w.UID, in.Category, in.Reason, payload)
	return out, err
}

type VoteResult struct {
	Vote      int16 `json:"vote"`
	Upvotes   int32 `json:"upvotes"`
	Downvotes int32 `json:"downvotes"`
}

func (w Writer) Vote(ctx context.Context, code string, vote int16) (VoteResult, error) {
	// An existing vote is an owner resource even after the school or thread disappears.
	r, err := w.Lock(ctx, "", code, vote == 0)
	if err != nil {
		return VoteResult{}, err
	}
	old, err := w.Q.PreviousVote(ctx, sqlc.PreviousVoteParams{ID: r.ID, Uid: w.UID})
	if err != nil {
		return VoteResult{}, err
	}
	if vote == 0 && old == 0 {
		if _, err := w.Lock(ctx, "", code, false); err != nil {
			return VoteResult{}, err
		}
	}
	if vote != 0 || old == 0 {
		if w.api != nil {
			if prob := w.api.CheckGuardScope(ctx, "voteReview", r.School); prob != nil {
				return VoteResult{}, prob
			}
			if prob := w.api.CheckEligibility(ctx, appcore.EligibilityInput{Action: "vote", School: r.School, Principal: appcore.Current(ctx), Operation: "voteReview"}); prob != nil {
				return VoteResult{}, prob
			}
		}
		if err := w.visible(ctx, r); err != nil {
			return VoteResult{}, err
		}
	}
	if old == vote {
		return VoteResult{Vote: vote, Upvotes: r.Upvotes, Downvotes: r.Downvotes}, nil
	}
	if vote == 0 {
		err = w.Q.DeleteVote(ctx, sqlc.DeleteVoteParams{ID: r.ID, Uid: w.UID})
	} else {
		err = w.Q.SaveVote(ctx, sqlc.SaveVoteParams{ID: r.ID, Uid: w.UID, Vote: vote})
	}
	if err != nil {
		return VoteResult{}, err
	}
	counts, err := w.Q.AdjustVotes(ctx, sqlc.AdjustVotesParams{ID: r.ID,
		UpDelta: int32(max(vote, 0) - max(old, 0)), DownDelta: int32(max(-vote, 0) - max(-old, 0))})
	return VoteResult{Vote: vote, Upvotes: counts.Upvotes, Downvotes: counts.Downvotes}, err
}

func (w Writer) validateOffering(ctx context.Context, school, course, term string, teachers []string) error {
	if term == "" {
		return ErrInvalid
	}
	if err := w.Q.LockReviewOffering(ctx, sqlc.LockReviewOfferingParams{Sid: school, Course: course, Term: term, Teachers: teachers}); err != nil {
		return err
	}
	rows, err := w.Q.CourseReviewOptions(ctx, sqlc.CourseReviewOptionsParams{Sid: school, Course: course, Term: term})
	if err != nil {
		return err
	}
	if len(rows) != 1 {
		return ErrInvalid
	}
	seen := map[string]bool{}
	for _, id := range teachers {
		id = strings.ToLower(id)
		if seen[id] || !slices.Contains(rows[0].Teachers, id) {
			return ErrInvalid
		}
		seen[id] = true
	}
	return nil
}
