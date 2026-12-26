package reviews

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/academic"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
)

// Only the current sync can establish a course enrollment. Persisted synced
// rows can outlive a grant, or belong to a different source or partial fetch.
type courseEvidence struct {
	byTerm   map[string]appcore.SyncedEnrollmentItem
	complete bool
}

func applyCourseSync(ctx context.Context, tx pgx.Tx, uid string, target sqlc.ReviewTargetRow, res *appcore.EnrollmentSyncResult) (courseEvidence, error) {
	if res == nil || !res.Authorized {
		return courseEvidence{}, nil
	}
	// SyncUserEnrollments runs VerifyInTx before writing. Keep the fence in
	// the caller's transaction and propagate failures through publication.
	stats, err := appcore.SyncUserEnrollments(ctx, tx, uid, target.SchoolID, *res)
	if err != nil {
		return courseEvidence{}, err
	}
	if stats.Upserted != len(res.Items) {
		// A newer stored revision superseded at least one fetched item.
		return courseEvidence{}, appcore.Conflict()
	}
	evidence := courseEvidence{byTerm: make(map[string]appcore.SyncedEnrollmentItem), complete: res.Complete}
	for _, item := range res.Items {
		if strings.EqualFold(item.CourseID, target.ID) {
			evidence.byTerm[strings.ToLower(item.TermID)] = item
		}
	}
	return evidence, nil
}

func (w Writer) courseEnrollment(ctx context.Context, target sqlc.ReviewTargetRow, in NewReview, res *appcore.EnrollmentSyncResult) (string, bool, error) {
	evidence, err := applyCourseSync(ctx, w.Tx, w.UID, target, res)
	if err != nil {
		return "", false, err
	}
	if _, ok := evidence.byTerm[strings.ToLower(in.TermID)]; ok {
		return "enrolled", true, nil
	}
	if evidence.complete {
		return "not_enrolled", true, nil
	}
	if in.EnrollmentStatus == "unknown" || in.EnrollmentStatus == "not_enrolled" {
		return in.EnrollmentStatus, false, nil
	}
	chk, err := w.Q.CheckUserCourseEnrollment(ctx, sqlc.CheckUserCourseEnrollmentParams{
		Uid: w.UID, Sid: target.SchoolID, CourseID: target.ID, TermID: in.TermID,
	})
	if err != nil {
		return "", false, err
	}
	if chk.HasManual {
		return "enrolled", false, nil
	}
	if in.EnrollmentStatus == "enrolled" {
		return "", false, ErrInvalid
	}
	return "unknown", false, nil
}

func (s Service) composerEnrollment(ctx context.Context, api *appcore.API, school string, target sqlc.ReviewTargetRow, c *Composer) error {
	c.EnrollmentStatus = "unknown"
	res, ok, fetchErr := api.FetchAcademicEnrollments(ctx, s.UID, target.SchoolID, "")
	if ok && fetchErr == nil && res.Authorized {
		err := pgx.BeginFunc(ctx, api.Pool(), func(tx pgx.Tx) error {
			if err := appcore.LockUserInTx(ctx, tx, s.UID, appcore.UserAllowClosing); err != nil {
				return err
			}
			q := sqlc.New(tx)
			if _, err := q.LockSchoolShare(ctx, school); err != nil {
				return err
			}
			evidence, err := applyCourseSync(ctx, tx, s.UID, target, &res)
			if err != nil {
				return err
			}
			c.EnrollmentSyncActive = true
			for _, term := range c.Terms {
				if item, found := evidence.byTerm[term.ID]; found {
					teachers, err := enrolledTeachers(ctx, q, target.SchoolID, item)
					if err != nil {
						return err
					}
					c.EnrolledTermID = term.ID
					c.EnrolledTeacherIDs = append(c.EnrolledTeacherIDs, teachers...)
					c.EnrollmentStatus, c.EnrollmentVerified = "enrolled", true
					return nil
				}
			}
			if evidence.complete {
				c.EnrollmentStatus, c.EnrollmentVerified = "not_enrolled", true
			}
			return nil
		})
		if err != nil || c.EnrollmentVerified {
			return err
		}
	}
	return s.prefillManual(ctx, school, target, c)
}

// A sync may identify the class without listing its teachers. Resolve the
// current assignment and filter both sets of IDs to active teachers at this school.
func enrolledTeachers(ctx context.Context, q *sqlc.Queries, schoolID string, item appcore.SyncedEnrollmentItem) ([]string, error) {
	var ids []string
	for _, id := range item.TeacherIDs {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	if classID := strings.TrimSpace(item.ClassID); classID != "" {
		class, err := decode[struct {
			Teachers []struct{ ID string } `json:"teachers"`
		}](q.GetCourseClassDetail(ctx, sqlc.GetCourseClassDetailParams{SchoolID: schoolID, ID: classID}))
		if err != nil {
			return nil, err
		}
		for _, teacher := range class.Teachers {
			ids = append(ids, teacher.ID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	active, err := q.ListActiveTeachersByIDs(ctx, sqlc.ListActiveTeachersByIDsParams{SchoolID: schoolID, Ids: ids})
	slices.Sort(active)
	return active, err
}

func (s Service) prefillManual(ctx context.Context, school string, target sqlc.ReviewTargetRow, c *Composer) error {
	latest, err := s.Q.LatestUserCourseEnrollment(ctx, sqlc.LatestUserCourseEnrollmentParams{
		Uid: s.UID, Sid: target.SchoolID, CourseID: target.ID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if latest.Source == "manual" {
		c.EnrolledTermID, c.EnrolledTeacherIDs, c.EnrollmentStatus = latest.TermID, latest.TeacherIds, "enrolled"
		return nil
	}
	// The latest query ranks synced rows first. A retained snapshot must
	// neither supply a prefill nor hide the user's own manual entry.
	rows, err := s.Q.ListMyEnrollments(ctx, sqlc.ListMyEnrollmentsParams{Uid: s.UID, School: school})
	if err != nil {
		return err
	}
	for _, row := range rows {
		entry, err := decode[struct {
			Source   string                `json:"source"`
			TermID   string                `json:"term_id"`
			CourseID string                `json:"course_id"`
			Teachers []struct{ ID string } `json:"teachers"`
		}](row, nil)
		if err != nil {
			return err
		}
		if entry.Source == "manual" && entry.CourseID == target.ID && slices.ContainsFunc(c.Terms, func(term academic.Term) bool { return term.ID == entry.TermID }) {
			c.EnrolledTermID, c.EnrollmentStatus = entry.TermID, "enrolled"
			for _, teacher := range entry.Teachers {
				c.EnrolledTeacherIDs = append(c.EnrolledTeacherIDs, teacher.ID)
			}
			slices.Sort(c.EnrolledTeacherIDs)
			break
		}
	}
	return nil
}
