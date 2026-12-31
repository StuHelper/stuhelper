package reviews

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
)

// Unset dimensions are only valid in a draft. Publish requires all five.
type DraftRatings struct {
	Recommendation int `json:"recommendation,omitempty" minimum:"1" maximum:"5"`
	Quality        int `json:"quality,omitempty" minimum:"1" maximum:"5"`
	Difficulty     int `json:"difficulty,omitempty" minimum:"1" maximum:"5"`
	Workload       int `json:"workload,omitempty" minimum:"1" maximum:"5"`
	Grading        int `json:"grading,omitempty" minimum:"1" maximum:"5"`
}

// Drafts may lack a term or a complete rating. Publication uses the same
// validation and policy snapshot as a direct submission.
type DraftPayload struct {
	TermID           string            `json:"term_id,omitempty" format:"uuid"`
	TeacherIDs       []string          `json:"teacher_ids,omitempty" maxItems:"50" nullable:"false"`
	Title            string            `json:"title,omitempty" maxLength:"200"`
	Body             string            `json:"body,omitempty" maxLength:"20000"`
	Signed           bool              `json:"signed,omitempty"`
	Ratings          *DraftRatings     `json:"ratings,omitempty"`
	Grade            *Grade            `json:"grade,omitempty"`
	AssessmentMethod string            `json:"assessment_method,omitempty" enum:"closed_book,open_book,project_or_paper,presentation,mixed"`
	Disclosures      []DisclosureField `json:"disclosures,omitempty" maxItems:"5" nullable:"false"`
	EnrollmentStatus string            `json:"enrollment_status,omitempty" enum:"enrolled,not_enrolled,unknown"`
}
type NewDraft struct {
	School     string       `json:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
	Kind       string       `json:"kind" enum:"course,mentor,reply"`
	TargetKind string       `json:"target_kind" enum:"course,teacher"`
	TargetID   string       `json:"target_id" format:"uuid"`
	RootID     string       `json:"root_id,omitempty" format:"uuid"`
	ParentID   string       `json:"parent_id,omitempty" format:"uuid"`
	Payload    DraftPayload `json:"payload"`
}
type ReviewDraft struct {
	NewDraft
	TargetName string    `json:"target_name"`
	ID         string    `json:"id" format:"uuid"`
	Revision   int32     `json:"revision"`
	Withdrawn  bool      `json:"withdrawn"`
	ExpiresAt  time.Time `json:"expires_at"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

const MaxDraftsPerUser = 50

func (s Service) Drafts(ctx context.Context, pos recentPosition, limit int32, api *appcore.API) ([]ReviewDraft, bool, error) {
	data, err := s.Q.MyDrafts(ctx, sqlc.MyDraftsParams{Uid: s.UID, LastID: pos.ID, LastUpdated: pos.Updated, PageSize: limit + 1})
	if err != nil {
		return nil, false, err
	}
	n := min(len(data), int(limit))
	out := make([]ReviewDraft, n)
	canView := appcore.CatalogTargetVisibility(ctx, api, "listReviewDrafts")
	for i, b := range data[:n] {
		d := &out[i]
		if err = json.Unmarshal(b, d); err != nil {
			return nil, false, err
		}
		if d.TargetName == "" {
			continue
		}
		visible, err := canView(d.School)
		if err != nil {
			return nil, false, err
		}
		if !visible {
			d.TargetName = ""
		}
	}
	return out, len(data) > n, nil
}

// Single-draft operations already enforce the school's guard. Catalog access
// governs the extra display name independently of the author's draft access.
func (d ReviewDraft) projectTarget(ctx context.Context, api *appcore.API, operation string) (ReviewDraft, error) {
	if d.TargetName == "" {
		return d, nil
	}
	if prob := api.CheckEligibility(ctx, appcore.EligibilityInput{
		Action: "content.enter", School: d.School, Principal: appcore.Current(ctx), Operation: operation,
	}); prob != nil {
		if prob.Status != 403 {
			return ReviewDraft{}, prob
		}
		d.TargetName = ""
	}
	return d, nil
}

func (w Writer) draftResponse(ctx context.Context, id, operation string) (ReviewDraft, error) {
	d, err := w.draft(ctx, id)
	if err != nil {
		return ReviewDraft{}, err
	}
	return d.projectTarget(ctx, w.api, operation)
}

func (w Writer) draft(ctx context.Context, id string) (ReviewDraft, error) {
	return decode[ReviewDraft](w.Q.LockDraft(ctx, sqlc.LockDraftParams{ID: id, Uid: w.UID}))
}

func (p DraftPayload) valid(kind string) bool {
	if !validDisclosures(p.Disclosures) || !validAssessment(p.AssessmentMethod) || !p.Grade.valid() {
		return false
	}
	if kind == "course" {
		return len(p.TeacherIDs) == 0 || p.TermID != ""
	}
	return p.TermID == "" && len(p.TeacherIDs) == 0 && p.EnrollmentStatus == "" && p.Ratings == nil && p.Grade == nil && p.AssessmentMethod == "" &&
		(kind == "mentor" || kind == "reply" && p.Title == "" && len(p.Disclosures) == 0)
}

func (w Writer) normalizeTeachers(ctx context.Context, schoolID, course string, payload *DraftPayload) error {
	if len(payload.TeacherIDs) == 0 {
		if payload.TermID != "" {
			return w.validateOffering(ctx, schoolID, course, payload.TermID, nil)
		}
		return nil
	}
	ids, err := w.Q.CanonicalDraftTeachers(ctx, sqlc.CanonicalDraftTeachersParams{SchoolID: schoolID, TeacherIds: payload.TeacherIDs})
	if err != nil {
		return err
	}
	if len(ids) == 0 || slices.Contains(ids, "") {
		return ErrInvalid
	}
	payload.TeacherIDs = ids
	return w.validateOffering(ctx, schoolID, course, payload.TermID, ids)
}

func (w Writer) CreateDraft(ctx context.Context, in NewDraft) (ReviewDraft, error) {
	if !in.Payload.valid(in.Kind) {
		return ReviewDraft{}, ErrInvalid
	}
	if _, err := w.Q.LockSchoolShare(ctx, in.School); err != nil {
		return ReviewDraft{}, err
	}
	t, err := w.Target(ctx, in.School, in.TargetKind, in.TargetID, "")
	if err != nil {
		return ReviewDraft{}, err
	}
	if err := w.normalizeTeachers(ctx, t.SchoolID, t.ID, &in.Payload); err != nil {
		return ReviewDraft{}, err
	}
	if in.Kind == "reply" {
		if in.ParentID == "" {
			in.ParentID = in.RootID
		}
		if in.ParentID == "" {
			return ReviewDraft{}, ErrInvalid
		}
		parent, e := w.One(ctx, "member", in.ParentID, "")
		if e != nil {
			return ReviewDraft{}, e
		}
		root := parent.RootID
		if root == "" {
			root = parent.ID
		}
		if parent.School != in.School || parent.TargetID != t.ID || parent.TargetKind != in.TargetKind || in.RootID != "" && in.RootID != root {
			return ReviewDraft{}, ErrInvalid
		}
		in.RootID = root
	} else if in.RootID != "" || in.ParentID != "" || (in.Kind == "course") != (in.TargetKind == "course") {
		return ReviewDraft{}, ErrInvalid
	}
	// writeReview holds the author's row lock, including across schools.
	count, err := w.Q.CountActiveDrafts(ctx, w.UID)
	if err != nil {
		return ReviewDraft{}, err
	}
	if count >= MaxDraftsPerUser {
		return ReviewDraft{}, ErrConflict
	}
	data, err := json.Marshal(in.Payload)
	if err != nil {
		return ReviewDraft{}, err
	}
	id, err := w.Q.CreateDraft(ctx, sqlc.CreateDraftParams{Uid: w.UID, Sid: t.SchoolID, Kind: in.Kind, Target: t.ID, TargetKind: in.TargetKind, Root: in.RootID, Parent: in.ParentID, Payload: data})
	if err != nil {
		return ReviewDraft{}, err
	}
	return w.draftResponse(ctx, id, "createReviewDraft")
}

func (w Writer) EditDraft(ctx context.Context, id string, expected int32, payload *DraftPayload, withdrawn *bool) (ReviewDraft, error) {
	schoolID, err := w.Q.ShareDraftSchool(ctx, sqlc.ShareDraftSchoolParams{ID: id, Uid: w.UID})
	if err != nil {
		return ReviewDraft{}, err
	}
	d, err := w.draft(ctx, id)
	if err != nil {
		return d, err
	}
	if w.api != nil {
		if prob := w.api.CheckGuardScope(ctx, "updateReviewDraft", d.School); prob != nil {
			return d, prob
		}
	}
	if d.Revision != expected {
		return d, ErrConflict
	}
	if payload == nil && withdrawn == nil {
		return d, ErrInvalid
	}
	if payload != nil {
		if !payload.valid(d.Kind) {
			return d, ErrInvalid
		}
		d.Payload = *payload
		if err := w.normalizeTeachers(ctx, schoolID, d.TargetID, &d.Payload); err != nil {
			return d, err
		}
	}
	if withdrawn != nil {
		d.Withdrawn = *withdrawn
	}
	data, err := json.Marshal(d.Payload)
	if err != nil {
		return d, err
	}
	if err = w.Q.UpdateDraft(ctx, sqlc.UpdateDraftParams{ID: id, Uid: w.UID, Payload: data, Withdrawn: d.Withdrawn}); err != nil {
		return d, err
	}
	return w.draftResponse(ctx, id, "updateReviewDraft")
}

func (w Writer) DeleteDraft(ctx context.Context, id string) error {
	school, err := w.Q.DeleteDraft(ctx, sqlc.DeleteDraftParams{ID: id, Uid: w.UID})
	if err != nil {
		return err
	}
	if w.api != nil {
		if prob := w.api.CheckGuardScope(ctx, "deleteReviewDraft", school); prob != nil {
			return prob
		}
	}
	return nil
}

func (w Writer) Publish(ctx context.Context, id string, expected int32) (Review, error) {
	return w.PublishWithSync(ctx, id, expected, nil)
}

func (w Writer) PublishWithSync(ctx context.Context, id string, expected int32, syncRes *appcore.EnrollmentSyncResult) (Review, error) {
	if _, err := w.Q.ShareDraftSchool(ctx, sqlc.ShareDraftSchoolParams{ID: id, Uid: w.UID}); err != nil {
		return Review{}, err
	}
	d, err := w.draft(ctx, id)
	if err != nil {
		return Review{}, err
	}
	if d.Withdrawn || expected != d.Revision {
		return Review{}, ErrConflict
	}
	p := d.Payload
	c := ReviewContent{Body: p.Body, Title: p.Title, Signed: p.Signed, Ratings: (*Ratings)(p.Ratings), Grade: p.Grade, AssessmentMethod: p.AssessmentMethod, Disclosures: p.Disclosures}
	var r Review
	if d.Kind == "reply" {
		parent, e := w.Lock(ctx, d.ParentID, "", false)
		if e != nil {
			return r, e
		}
		if parent.TargetID != d.TargetID || parent.TargetKind != d.TargetKind {
			return r, ErrConflict
		}
		r, err = w.replyTo(ctx, parent, c)
	} else {
		r, err = w.CreateWithSync(ctx, d.School, NewReview{Kind: d.Kind, TargetID: d.TargetID, TargetKind: d.TargetKind, TermID: p.TermID, TeacherIDs: p.TeacherIDs, EnrollmentStatus: p.EnrollmentStatus, ReviewContent: c}, syncRes)
	}
	if err != nil {
		return r, err
	}
	_, err = w.Q.DeleteDraft(ctx, sqlc.DeleteDraftParams{ID: id, Uid: w.UID})
	return r, err
}
