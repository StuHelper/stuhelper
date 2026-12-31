package catalog

import (
	"context"
	"errors"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/academic"
	codes "github.com/StuHelper/stuhelper/backend/internal/number"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrConflict = errors.New("catalog revision conflict")
	ErrDenied   = errors.New("catalog scope denied")
)

// Lock the school first so link replacements, redirects and reference checks
// for one school see a stable graph, even for overlapping merges.
type Writer struct {
	move           MoveHook
	minimumReviews int64
	tx             pgx.Tx
	q              *sqlc.Queries
	school         School
	allows         func(string) error
	campuses       map[string]string
}

type MoveHook func(context.Context, pgx.Tx, sqlc.MoveReviewTargetsParams) error
type Options struct {
	Move           MoveHook
	MinimumReviews int64
	School         string
	Exclusive      bool
	Allows         func(campus string) error
}

func NewWriter(ctx context.Context, tx pgx.Tx, opt Options) (*Writer, error) {
	w := &Writer{move: opt.Move, minimumReviews: opt.MinimumReviews, tx: tx, q: sqlc.New(tx), allows: opt.Allows, campuses: make(map[string]string)}
	if opt.School != "" {
		lock := w.q.LockSchoolShare
		if opt.Exclusive {
			lock = w.q.LockSchool
		}
		s, err := decode[School](lock(ctx, opt.School))
		if err != nil {
			return nil, err
		}
		w.school = s
	}
	return w, nil
}

func shortCode() (string, error) { return codes.ShortCode() }

type codeInsert struct {
	generate func() (string, error)
	insert   func(*sqlc.Queries, string) ([]byte, error)
}

func (w *Writer) insertCode(ctx context.Context, op codeInsert) ([]byte, error) {
	_ = ctx
	for attempt := 0; attempt <= 5; attempt++ {
		code, err := op.generate()
		if err != nil {
			return nil, err
		}
		row, err := op.insert(w.q, code)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		return row, err
	}
	return nil, ErrConflict
}

func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func number(n *float64) pgtype.Float8 {
	if n == nil {
		return pgtype.Float8{}
	}
	return pgtype.Float8{Float64: *n, Valid: true}
}

func (w *Writer) references(ctx context.Context, refs sqlc.CatalogReferencesParams) (string, error) {
	refs.SchoolID = w.school.ID
	r, err := w.q.CatalogReferences(ctx, refs)
	if err != nil {
		return "", err
	}
	if !r.Valid || refs.Campus != "" && r.CampusSlug == "" {
		return "", ErrInvalid
	}
	if w.allows == nil {
		return "", ErrDenied
	}
	if err := w.allows(r.CampusSlug); err != nil {
		return "", err
	}
	w.campuses[strings.ToLower(refs.Campus)] = r.CampusSlug
	return r.CampusSlug, nil
}

func (w *Writer) CampusSlug(id *string) string {
	return w.campuses[strings.ToLower(value(id))]
}

func (w *Writer) CheckCampus(ctx context.Context, id *string) (string, error) {
	// Slugs cannot change while this writer holds the school's lock.
	if slug, ok := w.campuses[strings.ToLower(value(id))]; ok {
		return slug, nil
	}
	return w.references(ctx, sqlc.CatalogReferencesParams{Campus: value(id)})
}

func (w *Writer) Course(ctx context.Context, id string) (CourseItem, error) {
	data, err := decode[struct {
		CourseItem
		Score float64 `json:"score"`
	}](w.q.LockCourse(ctx, sqlc.LockCourseParams{MinimumReviews: int32(w.minimumReviews), SchoolID: w.school.ID, ID: id}))
	if err == nil {
		_, err = w.CheckCampus(ctx, data.CampusID)
	}
	data.Recommendation = "unrated"
	if data.ReviewCount >= w.minimumReviews {
		data.Recommendation = academic.Band(data.Score)
	}
	return data.CourseItem, err
}

func (w *Writer) Teacher(ctx context.Context, id string) (Teacher, error) {
	t, err := decode[Teacher](w.q.LockTeacher(ctx, sqlc.LockTeacherParams{SchoolID: w.school.ID, ID: id}))
	if err == nil {
		_, err = w.CheckCampus(ctx, t.CampusID)
	}
	return t, err
}

func validRecord(r Record) bool {
	return strings.TrimSpace(r.Name) != "" && (r.Status == "active" || r.Status == "inactive")
}

func (w *Writer) SaveCourse(ctx context.Context, c CourseItem) (CourseItem, error) {
	if !validRecord(c.Record) || c.CanonicalID != nil {
		return CourseItem{}, ErrInvalid
	}
	refs := sqlc.CatalogReferencesParams{Campus: value(c.CampusID), Department: value(c.DepartmentID), Category: value(c.CategoryID), Nature: value(c.NatureID), Teachers: c.TeacherIDs}
	if _, err := w.references(ctx, refs); err != nil {
		return CourseItem{}, err
	}
	var data []byte
	var err error
	if c.ID == "" {
		data, err = w.insertCode(ctx, codeInsert{
			generate: shortCode,
			insert: func(q *sqlc.Queries, code string) ([]byte, error) {
				return q.CreateCourse(ctx, sqlc.CreateCourseParams{
					SchoolID: w.school.ID, ShortCode: code, Name: c.Name, Status: c.Status,
					CampusID: refs.Campus, DepartmentID: refs.Department, CategoryID: refs.Category, NatureID: refs.Nature,
					CourseCode: c.CourseCode, EnglishName: c.EnglishName, Credits: number(c.Credits), Hours: number(c.Hours),
					Description: c.Description, Aliases: c.Aliases, FormerCodes: c.FormerCodes, FormerNames: c.FormerNames,
				})
			},
		})
	} else {
		data, err = w.q.UpdateCourse(ctx, sqlc.UpdateCourseParams{
			SchoolID: w.school.ID, ID: c.ID, Name: c.Name, Status: c.Status,
			CampusID: refs.Campus, DepartmentID: refs.Department, CategoryID: refs.Category, NatureID: refs.Nature,
			CourseCode: c.CourseCode, EnglishName: c.EnglishName, Credits: number(c.Credits), Hours: number(c.Hours),
			Description: c.Description, Aliases: c.Aliases, FormerCodes: c.FormerCodes, FormerNames: c.FormerNames,
		})
	}
	saved, err := decode[CourseItem](data, err)
	if err != nil {
		return CourseItem{}, err
	}
	if err = w.q.ReplaceCourseTeachers(ctx, sqlc.ReplaceCourseTeachersParams{CourseID: saved.ID, Teachers: c.TeacherIDs}); err != nil {
		return CourseItem{}, err
	}
	return w.Course(ctx, saved.ID)
}

func (w *Writer) SaveTeacher(ctx context.Context, t Teacher) (Teacher, error) {
	if !validRecord(t.Record) || t.CanonicalID != nil {
		return Teacher{}, ErrInvalid
	}
	refs := sqlc.CatalogReferencesParams{Campus: value(t.CampusID), Department: value(t.DepartmentID)}
	if _, err := w.references(ctx, refs); err != nil {
		return Teacher{}, err
	}
	if t.ID == "" {
		return decode[Teacher](w.insertCode(ctx, codeInsert{
			generate: shortCode,
			insert: func(q *sqlc.Queries, code string) ([]byte, error) {
				return q.CreateTeacher(ctx, sqlc.CreateTeacherParams{
					SchoolID: w.school.ID, ShortCode: code, Name: t.Name, Status: t.Status, CampusID: refs.Campus,
					DepartmentID: refs.Department, Title: t.Title, Bio: t.Bio, AvatarUrl: t.AvatarURL, HomepageUrl: t.HomepageURL, Aliases: t.Aliases,
				})
			},
		}))
	}
	return decode[Teacher](w.q.UpdateTeacher(ctx, sqlc.UpdateTeacherParams{
		SchoolID: w.school.ID, ID: t.ID, Name: t.Name, Status: t.Status, CampusID: refs.Campus,
		DepartmentID: refs.Department, Title: t.Title, Bio: t.Bio, AvatarUrl: t.AvatarURL, HomepageUrl: t.HomepageURL, Aliases: t.Aliases,
	}))
}
