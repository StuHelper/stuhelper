package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
)

type TeacherNote struct {
	ID               string    `json:"id" format:"uuid"`
	TeacherID        string    `json:"teacher_id" format:"uuid"`
	TeacherName      string    `json:"teacher_name"`
	TeacherShortCode string    `json:"teacher_short_code"`
	Assessment       string    `json:"assessment"`
	ReferencesText   string    `json:"references_text"`
	OfficeHours      string    `json:"office_hours"`
	Revision         int32     `json:"revision"`
	Mine             bool      `json:"mine"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type TeacherNotesResponse struct {
	Items             []TeacherNote `json:"items" nullable:"false"`
	CanEdit           bool          `json:"can_edit"`
	EditableTeacherID string        `json:"editable_teacher_id,omitempty"`
}

type TeacherNoteBody struct {
	Assessment     string `json:"assessment,omitempty" maxLength:"2000"`
	ReferencesText string `json:"references_text,omitempty" maxLength:"2000"`
	OfficeHours    string `json:"office_hours,omitempty" maxLength:"2000"`
}

type ReviewHistoryEntry struct {
	TargetID         string    `json:"target_id,omitempty" format:"uuid"`
	TermID           string    `json:"term_id,omitempty" format:"uuid"`
	TeacherIDs       []string  `json:"teacher_ids" nullable:"false"`
	ReviewID         string    `json:"review_id" format:"uuid"`
	Revision         int32     `json:"revision"`
	Title            string    `json:"title"`
	Body             string    `json:"body"`
	Ratings          *Ratings  `json:"ratings,omitempty"`
	Grade            *Grade    `json:"grade,omitempty"`
	AssessmentMethod string    `json:"assessment_method"`
	Disclosures      []string  `json:"disclosures" nullable:"false"`
	Signed           bool      `json:"signed"`
	State            string    `json:"state"`
	ChangeOrigin     string    `json:"change_origin" enum:"create,edit,moderation,closure,withdraw,save_withdrawn,republish,delete,reassign"`
	CreatedAt        time.Time `json:"created_at"`
}

func (a *routes) teacherNotesRoutes() {
	const path = "/api/v1/schools/{school}/courses/{short_code}/teacher-notes"
	read := appcore.RoutePolicy{Auth: appcore.Member, Cache: appcore.CachePrivateETag, Guard: appcore.Protected, Consent: appcore.Required, EligibilityAction: "content.enter"}
	write := appcore.RoutePolicy{Auth: appcore.Member, Cache: appcore.CacheNoStore, Guard: appcore.Protected, Consent: appcore.Required}

	appcore.Register(a.API, op("GET", path, "listCourseTeacherNotes"), read, func(ctx context.Context, in *struct {
		SchoolPathInput
		ShortCodeInput
	}) (*output[TeacherNotesResponse], error) {
		uid := appcore.Current(ctx).ID
		var resp TeacherNotesResponse
		resp.Items = []TeacherNote{}
		err := pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			course, err := q.GetCourseForTeacherNote(ctx, sqlc.GetCourseForTeacherNoteParams{School: in.School, ShortCode: in.Code})
			if err != nil {
				return err
			}
			rows, err := q.ListTeacherNotes(ctx, sqlc.ListTeacherNotesParams{School: in.School, ShortCode: in.Code, Uid: uid})
			if err != nil {
				return err
			}
			for _, r := range rows {
				resp.Items = append(resp.Items, TeacherNote{
					ID:               r.ID,
					TeacherID:        r.TeacherID,
					TeacherName:      r.TeacherName,
					TeacherShortCode: r.TeacherShortCode,
					Assessment:       r.Assessment,
					ReferencesText:   r.ReferencesText,
					OfficeHours:      r.OfficeHours,
					Revision:         r.Revision,
					Mine:             r.Mine,
					CreatedAt:        r.CreatedAt.Time,
					UpdatedAt:        r.UpdatedAt.Time,
				})
			}
			info, err := a.VerifiedTeacher(ctx, tx, uid, course.SchoolID)
			if err != nil {
				return err
			}
			if info.Verified && len(info.TeacherIDs) > 0 {
				if matched, merr := q.FindVerifiedCourseTeacher(ctx, sqlc.FindVerifiedCourseTeacherParams{
					CourseID:   course.CourseID,
					SchoolID:   course.SchoolID,
					TeacherIds: info.TeacherIDs,
				}); merr == nil {
					resp.CanEdit = true
					resp.EditableTeacherID = matched
				} else if !errors.Is(merr, pgx.ErrNoRows) {
					return merr
				}
			}
			return nil
		})
		return contentOutput(resp, err)
	})

	appcore.Register(a.API, op("PUT", path, "upsertCourseTeacherNote"), write, func(ctx context.Context, in *struct {
		SchoolPathInput
		ShortCodeInput
		Body TeacherNoteBody
	}) (*output[TeacherNote], error) {
		assessment := strings.TrimSpace(in.Body.Assessment)
		refs := strings.TrimSpace(in.Body.ReferencesText)
		hours := strings.TrimSpace(in.Body.OfficeHours)
		if assessment == "" && refs == "" && hours == "" {
			return nil, appcore.Invalid()
		}
		uid := appcore.Current(ctx).ID
		var note TeacherNote
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			if err := appcore.LockUserInTx(ctx, tx, uid, appcore.UserActiveOnly); err != nil {
				return err
			}
			q := sqlc.New(tx)
			course, err := q.LockCourseForTeacherNote(ctx, sqlc.LockCourseForTeacherNoteParams{School: in.School, ShortCode: in.Code})
			if err != nil {
				return err
			}
			info, err := a.VerifiedTeacher(ctx, tx, uid, course.SchoolID)
			if err != nil {
				return err
			}
			if !info.Verified || len(info.TeacherIDs) == 0 {
				return ErrForbidden
			}
			teacherID, err := q.FindVerifiedCourseTeacher(ctx, sqlc.FindVerifiedCourseTeacherParams{
				CourseID:   course.CourseID,
				SchoolID:   course.SchoolID,
				TeacherIds: info.TeacherIDs,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrForbidden
			}
			if err != nil {
				return err
			}
			saved, err := q.UpsertTeacherNote(ctx, sqlc.UpsertTeacherNoteParams{
				SchoolID:       course.SchoolID,
				CourseID:       course.CourseID,
				OwnerID:        uid,
				TeacherID:      teacherID,
				Assessment:     assessment,
				ReferencesText: refs,
				OfficeHours:    hours,
			})
			if err != nil {
				return err
			}
			teacher, err := q.ResolveTeacherByID(ctx, sqlc.ResolveTeacherByIDParams{School: in.School, ID: saved.TeacherID})
			if err != nil {
				return err
			}
			note = TeacherNote{
				ID:               saved.ID,
				TeacherID:        saved.TeacherID,
				TeacherName:      teacher.Name,
				TeacherShortCode: teacher.ShortCode,
				Assessment:       saved.Assessment,
				ReferencesText:   saved.ReferencesText,
				OfficeHours:      saved.OfficeHours,
				Revision:         saved.Revision,
				Mine:             true,
				CreatedAt:        saved.CreatedAt.Time,
				UpdatedAt:        saved.UpdatedAt.Time,
			}
			return nil
		})
		return contentOutput(note, err)
	})

	appcore.Register(a.API, op("DELETE", path, "deleteCourseTeacherNote"), write, func(ctx context.Context, in *struct {
		SchoolPathInput
		ShortCodeInput
	}) (*struct{}, error) {
		uid := appcore.Current(ctx).ID
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			if err := appcore.LockUserInTx(ctx, tx, uid, appcore.UserAllowClosing); err != nil {
				return err
			}
			q := sqlc.New(tx)
			course, err := q.LockCourseForTeacherNote(ctx, sqlc.LockCourseForTeacherNoteParams{School: in.School, ShortCode: in.Code})
			if err != nil {
				return err
			}
			n, err := q.SoftDeleteTeacherNote(ctx, sqlc.SoftDeleteTeacherNoteParams{
				SchoolID: course.SchoolID,
				CourseID: course.CourseID,
				OwnerID:  uid,
			})
			if err != nil {
				return err
			}
			if n == 0 {
				return pgx.ErrNoRows
			}
			return nil
		})
		return &struct{}{}, contentError(err)
	})

	// Admin review edit history
	appcore.Register(a.API, op("GET", adminReviews+"/{id}/history", "listAdminReviewHistory"), appcore.AdminPolicy(moderatePermission, appcore.ScopeResource), func(ctx context.Context, in *appcore.ResourceID) (*output[[]ReviewHistoryEntry], error) {
		r, err := a.adminReview(ctx, in.ID)
		if err != nil {
			return nil, contentError(err)
		}
		rows, err := a.Queries().ListReviewHistories(ctx, r.ID)
		if err != nil {
			return nil, contentError(err)
		}
		items := make([]ReviewHistoryEntry, 0, len(rows))
		for _, row := range rows {
			entry := ReviewHistoryEntry{TargetID: row.TargetID, TermID: row.TermID, TeacherIDs: row.TeacherIds,
				ReviewID:         row.ReviewID,
				Revision:         row.Revision,
				Title:            row.Title,
				Body:             row.Body,
				AssessmentMethod: row.AssessmentMethod,
				Disclosures:      row.Disclosures,
				Signed:           row.Signed,
				State:            row.State,
				ChangeOrigin:     row.ChangeOrigin,
				CreatedAt:        row.CreatedAt.Time,
			}
			if entry.Disclosures == nil {
				entry.Disclosures = []string{}
			}
			if len(row.Ratings) > 2 {
				var rat Ratings
				if err := json.Unmarshal(row.Ratings, &rat); err == nil && rat.Recommendation > 0 {
					entry.Ratings = &rat
				}
			}
			if len(row.Grade) > 0 {
				var gr Grade
				if err := json.Unmarshal(row.Grade, &gr); err == nil && gr.Scale != "" {
					entry.Grade = &gr
				}
			}
			items = append(items, entry)
		}
		return contentOutput(items, nil)
	})
}

// Search implements appcore.SearchProvider for full-text review search.
func (*Extension) Search(ctx context.Context, q *sqlc.Queries, p sqlc.SearchCatalogParams) ([]sqlc.SearchCatalogRow, error) {
	if p.Kind != "all" && p.Kind != "review" {
		return nil, nil
	}
	rows, err := q.SearchReviews(ctx, sqlc.SearchReviewsParams{
		AllowedScopes: p.AllowedScopes,
		Query:         p.Query,
		Kind:          p.Kind,
		School:        p.School,
		Campus:        p.Campus,
		Department:    p.Department,
		Words:         p.Words,
		LastRank:      p.LastRank,
		LastLabel:     p.LastLabel,
		LastID:        p.LastID,
		LastKind:      p.LastKind,
		PageSize:      p.PageSize,
	})
	hits := make([]sqlc.SearchCatalogRow, len(rows))
	for i, row := range rows {
		hits[i] = sqlc.SearchCatalogRow(row)
	}
	return hits, err
}
