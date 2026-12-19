package catalog

import (
	"context"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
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

func union(groups ...[]string) []string {
	seen := map[string]bool{"": true}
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

func (w *Writer) CoursePair(ctx context.Context, m Merge) (Pair[CourseItem], error) {
	var pair Pair[CourseItem]
	var err error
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
	t.Aliases = union(t.Aliases, s.Aliases, []string{s.Name, s.EnglishName, s.CourseCode})
	t.FormerCodes = union(t.FormerCodes, s.FormerCodes, []string{s.CourseCode})
	t.FormerNames = union(t.FormerNames, s.FormerNames, []string{s.Name})
	if _, err := w.SaveCourse(ctx, t); err != nil {
		return Pair[CourseItem]{}, err
	}
	if err := w.q.MoveCourseLinks(ctx, sqlc.MoveCourseLinksParams{Source: s.ID, Target: t.ID}); err != nil {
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
	t.Aliases = union(t.Aliases, s.Aliases, []string{s.Name})
	if _, err := w.SaveTeacher(ctx, t); err != nil {
		return Pair[Teacher]{}, err
	}
	if err := w.q.MoveTeacherLinks(ctx, sqlc.MoveTeacherLinksParams{Source: s.ID, Target: t.ID}); err != nil {
		return Pair[Teacher]{}, err
	}
	if err := w.q.RedirectTeacher(ctx, sqlc.RedirectTeacherParams{SchoolID: w.school.ID, Source: s.ID, Target: t.ID}); err != nil {
		return Pair[Teacher]{}, err
	}
	return w.TeacherPair(ctx, m)
}
