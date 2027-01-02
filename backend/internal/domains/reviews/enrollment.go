package reviews

import (
	"context"
	"slices"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
)

// Only the current sync can establish a course enrollment. Persisted synced
// rows can outlive a grant, or belong to a different source or partial fetch.
type courseEvidence struct {
	byTerm   map[string][]appcore.SyncedEnrollmentItem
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
	if stats.Superseded || stats.Upserted != len(res.Items) {
		// A newer stored revision superseded at least one fetched item.
		return courseEvidence{}, appcore.Conflict()
	}
	evidence := courseEvidence{byTerm: make(map[string][]appcore.SyncedEnrollmentItem), complete: res.Complete}
	for _, item := range res.Items {
		match := strings.EqualFold(item.CourseID, target.ID)
		if target.CourseKind == "sports_project" {
			match = false
			if item.ClassID != "" {
				match, err = sqlc.New(tx).MatchesSportsEnrollment(ctx, sqlc.MatchesSportsEnrollmentParams{Sid: target.SchoolID, Source: item.CourseID, Term: item.TermID, ClassID: item.ClassID, Project: target.ID})
				if err != nil {
					return courseEvidence{}, err
				}
			}
		}
		if match {
			term := strings.ToLower(item.TermID)
			evidence.byTerm[term] = append(evidence.byTerm[term], item)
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
				if items, found := evidence.byTerm[term.ID]; found {
					for _, item := range items {
						teachers, err := enrolledTeachers(ctx, q, target.SchoolID, item)
						if err != nil {
							return err
						}
						c.EnrolledTermID = term.ID
						c.EnrolledTeacherIDs = append(c.EnrolledTeacherIDs, teachers...)
					}
					slices.Sort(c.EnrolledTeacherIDs)
					c.EnrolledTeacherIDs = slices.Compact(c.EnrolledTeacherIDs)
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
	return nil
}

// An exact class takes precedence over provider hints. The composer then
// intersects the instructors with the public options for the enrolled term.
func enrolledTeachers(ctx context.Context, q *sqlc.Queries, schoolID string, item appcore.SyncedEnrollmentItem) ([]string, error) {
	var ids []string
	for _, id := range item.TeacherIDs {
		if id = strings.TrimSpace(id); id != "" {
			ids = append(ids, id)
		}
	}
	if classID := strings.TrimSpace(item.ClassID); classID != "" {
		return q.EnrolledInstructors(ctx, sqlc.EnrolledInstructorsParams{Sid: schoolID, ClassID: classID})
	}
	if len(ids) == 0 {
		return nil, nil
	}
	active, err := q.ListActiveTeachersByIDs(ctx, sqlc.ListActiveTeachersByIDsParams{SchoolID: schoolID, Ids: ids})
	slices.Sort(active)
	return active, err
}
