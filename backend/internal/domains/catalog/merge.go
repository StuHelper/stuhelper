package catalog

import (
	"context"
	"errors"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
)

type Merge struct {
	SourceID       string
	TargetID       string
	SourceRevision int64
	TargetRevision int64
}

type Pair[T any] struct {
	Source T `json:"source"`
	Target T `json:"target"`
}

func (m Merge) validate(source, target Entry) error {
	if source.ID == target.ID {
		return ErrInvalid
	}
	if source.Revision != m.SourceRevision || target.Revision != m.TargetRevision {
		return ErrConflict
	}
	if source.Status == "merged" || target.Status != "active" {
		return ErrInvalid
	}
	return nil
}

func union(exclude []string, groups ...[]string) []string {
	seen := map[string]bool{"": true}
	for _, v := range exclude {
		seen[v] = true
	}
	result := []string{}
	for _, items := range groups {
		for _, v := range items {
			if !seen[v] {
				seen[v] = true
				result = append(result, v)
			}
		}
	}
	return result
}

// Lock merge pairs in ascending UUID order to match ORDER BY id ASC locks
// across catalog and moderation domains (e.g. LockTeachersForHomepageModeration).
func (w *Writer) CoursePair(ctx context.Context, m Merge) (Pair[CourseItem], error) {
	var pair Pair[CourseItem]
	var err error
	if strings.ToLower(m.TargetID) < strings.ToLower(m.SourceID) {
		pair.Target, err = w.Course(ctx, m.TargetID)
		if err == nil {
			pair.Source, err = w.Course(ctx, m.SourceID)
		}
		return pair, err
	}
	pair.Source, err = w.Course(ctx, m.SourceID)
	if err == nil {
		pair.Target, err = w.Course(ctx, m.TargetID)
	}
	return pair, err
}

func (w *Writer) MergeCourses(ctx context.Context, m Merge, before Pair[CourseItem]) (Pair[CourseItem], error) {
	s, t := before.Source, before.Target
	if err := m.validate(s.Entry, t.Entry); err != nil {
		return Pair[CourseItem]{}, err
	}
	t.FormerNames = union([]string{t.Name}, t.FormerNames, s.FormerNames, []string{s.Name})
	t.FormerCodes = union([]string{t.CourseCode}, t.FormerCodes, s.FormerCodes, []string{s.CourseCode})
	t.Aliases = union([]string{t.Name, t.EnglishName, t.CourseCode}, t.Aliases, s.Aliases, []string{s.EnglishName})
	if _, err := w.q.UpdateCourse(ctx, sqlc.UpdateCourseParams{
		SchoolID: w.school.ID, ID: t.ID, Name: t.Name, Status: t.Status,
		CampusID: value(t.CampusID), DepartmentID: value(t.DepartmentID), CategoryID: value(t.CategoryID), NatureID: value(t.NatureID),
		CourseCode: t.CourseCode, EnglishName: t.EnglishName, Credits: number(t.Credits), Hours: number(t.Hours),
		Description: t.Description, Aliases: t.Aliases, FormerCodes: t.FormerCodes, FormerNames: t.FormerNames,
	}); err != nil {
		return Pair[CourseItem]{}, err
	}
	if err := w.q.MoveCourseLinks(ctx, sqlc.MoveCourseLinksParams{Source: s.ID, Target: t.ID}); err != nil {
		return Pair[CourseItem]{}, err
	}
	if err := w.q.MoveRecentCoursesOnMerge(ctx, sqlc.MoveRecentCoursesOnMergeParams{Sid: w.school.ID, Source: s.ID, Target: t.ID}); err != nil {
		return Pair[CourseItem]{}, err
	}
	if err := w.q.MoveTermCoursesOnCourseMerge(ctx, sqlc.MoveTermCoursesOnCourseMergeParams{Sid: w.school.ID, Source: s.ID, Target: t.ID}); err != nil {
		return Pair[CourseItem]{}, err
	}
	if err := w.combineManualTeachers(ctx, s.ID, t.ID); err != nil {
		return Pair[CourseItem]{}, err
	}
	if err := w.q.MoveUserEnrollmentsOnCourseMerge(ctx, sqlc.MoveUserEnrollmentsOnCourseMergeParams{Sid: w.school.ID, Source: s.ID, Target: t.ID}); err != nil {
		return Pair[CourseItem]{}, err
	}
	if err := w.moveTargets(ctx, sqlc.MoveReviewTargetsParams{Sid: w.school.ID, Kind: "course", Source: s.ID, Target: t.ID, Campus: value(t.CampusID)}); err != nil {
		return Pair[CourseItem]{}, err
	}
	if err := w.q.RedirectCourse(ctx, sqlc.RedirectCourseParams{SchoolID: w.school.ID, Source: s.ID, Target: t.ID}); err != nil {
		return Pair[CourseItem]{}, err
	}
	return w.CoursePair(ctx, m)
}

func (w *Writer) TeacherPair(ctx context.Context, m Merge) (Pair[Teacher], error) {
	var pair Pair[Teacher]
	var err error
	if strings.ToLower(m.TargetID) < strings.ToLower(m.SourceID) {
		pair.Target, err = w.Teacher(ctx, m.TargetID)
		if err == nil {
			pair.Source, err = w.Teacher(ctx, m.SourceID)
		}
		return pair, err
	}
	pair.Source, err = w.Teacher(ctx, m.SourceID)
	if err == nil {
		pair.Target, err = w.Teacher(ctx, m.TargetID)
	}
	return pair, err
}

func (w *Writer) MergeTeachers(ctx context.Context, m Merge, before Pair[Teacher]) (Pair[Teacher], error) {
	s, t := before.Source, before.Target
	if err := m.validate(s.Entry, t.Entry); err != nil {
		return Pair[Teacher]{}, err
	}
	t.Aliases = union([]string{t.Name}, t.Aliases, s.Aliases, []string{s.Name})
	if _, err := w.q.UpdateTeacher(ctx, sqlc.UpdateTeacherParams{
		SchoolID: w.school.ID, ID: t.ID, Name: t.Name, Status: t.Status, CampusID: value(t.CampusID),
		DepartmentID: value(t.DepartmentID), Title: t.Title, Bio: t.Bio, AvatarUrl: t.AvatarURL, HomepageUrl: t.HomepageURL, Aliases: t.Aliases,
	}); err != nil {
		return Pair[Teacher]{}, err
	}
	if err := w.q.MoveTeacherLinks(ctx, sqlc.MoveTeacherLinksParams{Source: s.ID, Target: t.ID}); err != nil {
		return Pair[Teacher]{}, err
	}
	if err := w.q.MoveClassAssignmentsOnTeacherMerge(ctx, sqlc.MoveClassAssignmentsOnTeacherMergeParams{Sid: w.school.ID, Source: s.ID, Target: t.ID}); err != nil {
		return Pair[Teacher]{}, err
	}
	if err := w.q.MoveUserEnrollmentTeachersOnTeacherMerge(ctx, sqlc.MoveUserEnrollmentTeachersOnTeacherMergeParams{Sid: w.school.ID, Source: s.ID, Target: t.ID}); err != nil {
		return Pair[Teacher]{}, err
	}
	if err := w.q.MoveTeacherHomepageProfilesOnMerge(ctx, sqlc.MoveTeacherHomepageProfilesOnMergeParams{Sid: w.school.ID, Source: s.ID, Target: t.ID}); err != nil {
		return Pair[Teacher]{}, err
	}
	if err := w.q.MoveTeacherHomepageMatchDecisionOnMerge(ctx, sqlc.MoveTeacherHomepageMatchDecisionOnMergeParams{Sid: w.school.ID, Source: s.ID, Target: t.ID}); err != nil {
		return Pair[Teacher]{}, err
	}
	if err := w.q.MoveTeacherHomepageControlsOnMerge(ctx, sqlc.MoveTeacherHomepageControlsOnMergeParams{Sid: w.school.ID, Source: s.ID, Target: t.ID}); err != nil {
		return Pair[Teacher]{}, err
	}
	if err := w.moveTargets(ctx, sqlc.MoveReviewTargetsParams{Sid: w.school.ID, Kind: "teacher", Source: s.ID, Target: t.ID, Campus: value(t.CampusID)}); err != nil {
		return Pair[Teacher]{}, err
	}
	retiredTasks, err := w.q.RetireHomepageTasksOnTeacherMerge(ctx, sqlc.RetireHomepageTasksOnTeacherMergeParams{Sid: w.school.ID, Source: s.ID})
	if err != nil {
		return Pair[Teacher]{}, err
	}
	releaseTargets := make([]string, 0, 1+len(retiredTasks))
	releaseTargets = append(releaseTargets, s.ID)
	releaseTargets = append(releaseTargets, retiredTasks...)
	if err := attachment.Release(ctx, w.tx, "", "teacher_homepage", releaseTargets...); err != nil {
		return Pair[Teacher]{}, err
	}
	if err := w.q.RedirectTeacher(ctx, sqlc.RedirectTeacherParams{SchoolID: w.school.ID, Source: s.ID, Target: t.ID}); err != nil {
		return Pair[Teacher]{}, err
	}
	return w.TeacherPair(ctx, m)
}

func (w *Writer) MoveReviewCampus(ctx context.Context, kind, id string, campus *string) error {
	return w.moveTargets(ctx, sqlc.MoveReviewTargetsParams{Sid: w.school.ID, Kind: kind, Source: id, Target: id, Campus: value(campus)})
}
func (w *Writer) moveTargets(ctx context.Context, p sqlc.MoveReviewTargetsParams) error {
	if w.move == nil {
		return errors.New("catalog moves require registered content listeners")
	}
	return w.move(ctx, w.tx, p)
}

// The merge already holds the school lock. Preserve both manual selections
// before the enrollment move removes duplicate rows. A single oversized union
// aborts the entire merge rather than silently truncating an instructor list.
func (w *Writer) combineManualTeachers(ctx context.Context, source, target string) error {
	overflow, err := w.q.CombineManualEnrollmentTeachers(ctx, sqlc.CombineManualEnrollmentTeachersParams{Sid: w.school.ID, Source: source, Target: target})
	if err != nil {
		return err
	}
	if overflow {
		return ErrConflict
	}
	return nil
}
