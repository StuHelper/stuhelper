package catalog

import (
	"context"
	"crypto/rand"
	"errors"
	"math/big"
	"strconv"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrConflict = errors.New("catalog revision conflict")
	ErrDenied   = errors.New("catalog scope denied")
)

// Lock the school first so link replacements, redirects and reference checks
// for one school see a stable graph, even for overlapping merges.
type Writer struct {
	tx       pgx.Tx
	q        *sqlc.Queries
	school   School
	allows   func(string) bool
	campuses map[string]string
}

type Options struct {
	School string
	Allows func(campus string) bool
}

func NewWriter(ctx context.Context, tx pgx.Tx, opt Options) (*Writer, error) {
	w := &Writer{tx: tx, q: sqlc.New(tx), allows: opt.Allows, campuses: make(map[string]string)}
	if opt.School != "" {
		s, err := decode[School](w.q.LockSchool(ctx, opt.School))
		if err != nil {
			return nil, err
		}
		w.school = s
	}
	return w, nil
}

func shortCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(9_000_000_000))
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(n.Int64()+1_000_000_000, 10), nil
}

type codeInsert struct {
	constraint string
	generate   func() (string, error)
	insert     func(*sqlc.Queries, string) ([]byte, error)
}

func (w *Writer) insertCode(ctx context.Context, op codeInsert) ([]byte, error) {
	for attempt := 0; ; attempt++ {
		code, err := op.generate()
		if err != nil {
			return nil, err
		}
		var row []byte
		// pgx implements nested transactions with SAVEPOINT / ROLLBACK TO SAVEPOINT.
		err = pgx.BeginFunc(ctx, w.tx, func(savepoint pgx.Tx) error {
			q := sqlc.New(savepoint)
			if e := q.LockCatalogCode(ctx, code); e != nil {
				return e
			}
			taken, e := q.OtherCatalogCodeExists(ctx, sqlc.OtherCatalogCodeExistsParams{Course: op.constraint == "courses_short_code_key", Code: code})
			if e != nil {
				return e
			}
			if taken {
				return ErrConflict
			}
			row, e = op.insert(q, code)
			return e
		})
		var pg *pgconn.PgError
		collision := errors.Is(err, ErrConflict) || (errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == op.constraint)
		if attempt == 5 || !collision {
			return row, err
		}
	}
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
	if w.allows == nil || !w.allows(r.CampusSlug) {
		return "", ErrDenied
	}
	w.campuses[refs.Campus] = r.CampusSlug
	return r.CampusSlug, nil
}

func (w *Writer) CheckCampus(ctx context.Context, id *string) (string, error) {
	// Slugs cannot change while this writer holds the school's lock.
	if slug, ok := w.campuses[value(id)]; ok {
		return slug, nil
	}
	return w.references(ctx, sqlc.CatalogReferencesParams{Campus: value(id)})
}

func (w *Writer) Course(ctx context.Context, id string) (CourseItem, error) {
	c, err := decode[CourseItem](w.q.LockCourse(ctx, sqlc.LockCourseParams{SchoolID: w.school.ID, ID: id}))
	if err == nil {
		_, err = w.CheckCampus(ctx, c.CampusID)
	}
	return c, err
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
			constraint: "courses_short_code_key", generate: shortCode,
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
			constraint: "teachers_short_code_key", generate: shortCode,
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
