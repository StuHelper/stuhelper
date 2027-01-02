package directory

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/number"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var nextShortCode = number.ShortCode

// Fact deliberately has no raw row, free-form metadata or personal identifiers.
// Teacher keys are opaque references. Only the public directory label is accepted.
type Fact struct {
	Kind       string  `json:"kind"`
	Key        string  `json:"key"`
	Name       string  `json:"name,omitempty"`
	Code       string  `json:"code,omitempty"`
	Term       string  `json:"term,omitempty"`
	Course     string  `json:"course,omitempty"`
	Class      string  `json:"class,omitempty"`
	Teacher    string  `json:"teacher,omitempty"`
	Department string  `json:"department,omitempty"`
	Category   string  `json:"category,omitempty"`
	Nature     string  `json:"nature,omitempty"`
	Sport      string  `json:"sport,omitempty"`
	Order      int32   `json:"order_key,omitempty"`
	Start      string  `json:"start,omitempty"`
	End        string  `json:"end,omitempty"`
	Day        int16   `json:"day,omitempty"`
	First      int16   `json:"first,omitempty"`
	Last       int16   `json:"last,omitempty"`
	Weeks      []int16 `json:"weeks,omitempty"`
	Location   string  `json:"location,omitempty"`
}

type Candidate struct {
	Facts []Fact
	index map[string]map[string]int
}

func (c *Candidate) Count(kind string) int { return len(c.index[kind]) }
func (c *Candidate) Lookup(kind, key string) (Fact, bool) {
	i, ok := c.index[kind][key]
	if !ok {
		return Fact{}, false
	}
	return c.Facts[i], true
}

var ErrCoverage = errors.New("incomplete or inconsistent directory candidate")

func (c *Candidate) Add(f Fact) error {
	if c.index == nil {
		c.index = map[string]map[string]int{}
	}
	switch f.Kind {
	case "term":
		a, e := time.Parse(time.DateOnly, f.Start)
		b, err := time.Parse(time.DateOnly, f.End)
		if e != nil || err != nil || b.Before(a) || f.Order <= 0 {
			return ErrCoverage
		}
	case "class":
		if !strings.HasPrefix(f.Key, "class.v1.") || f.Term == "" || f.Course == "" {
			return ErrCoverage
		}
	case "assignment":
		if f.Class == "" || f.Teacher == "" {
			return ErrCoverage
		}
	case "schedule":
		if f.Class == "" || f.Day < 1 || f.Day > 7 || f.First < 1 || f.Last < f.First || f.Last > 30 || len(f.Weeks) == 0 {
			return ErrCoverage
		}
		for _, w := range f.Weeks {
			if w < 1 || w > 60 {
				return ErrCoverage
			}
		}
	case "teacher", "course", "category", "nature", "department":
	default:
		return ErrCoverage
	}
	if f.Key == "" || (f.Kind != "assignment" && f.Kind != "schedule" && strings.TrimSpace(f.Name) == "") {
		return ErrCoverage
	}
	if c.index[f.Kind] == nil {
		c.index[f.Kind] = map[string]int{}
	}
	if _, exists := c.index[f.Kind][f.Key]; exists {
		return fmt.Errorf("%w: duplicate %s", ErrCoverage, f.Kind)
	}
	c.index[f.Kind][f.Key] = len(c.Facts)
	c.Facts = append(c.Facts, f)
	return nil
}

func (c *Candidate) Validate() error {
	for _, kind := range []string{"department", "category", "nature", "term", "course", "teacher", "class", "assignment", "schedule"} {
		if c.Count(kind) == 0 {
			return fmt.Errorf("%w: missing %s", ErrCoverage, kind)
		}
	}
	for _, f := range c.Facts {
		for kind, key := range map[string]string{"term": f.Term, "course": f.Course, "class": f.Class, "teacher": f.Teacher, "department": f.Department, "category": f.Category, "nature": f.Nature} {
			if _, ok := c.index[kind][key]; key != "" && !ok {
				return fmt.Errorf("%w: unresolved %s", ErrCoverage, kind)
			}
		}
	}
	return nil
}

// Import uses a transaction-local staging relation. All joins resolve by school
// and source key. The caller also owns the academic publication commit.
func Import(ctx context.Context, tx pgx.Tx, sid string, c *Candidate) (State, error) {
	if err := c.Validate(); err != nil {
		return State{}, err
	}
	if err := lock(ctx, tx, sid); err != nil {
		return State{}, err
	}
	q := sqlc.New(tx)
	if err := q.CreateDirectoryInput(ctx); err != nil {
		return State{}, err
	}
	usedCodes := map[string]map[string]bool{"course": {}, "teacher": {}}
	allocCode := func(kind string) (string, error) {
		for {
			code, err := nextShortCode()
			if err != nil {
				return "", err
			}
			if !usedCodes[kind][code] {
				usedCodes[kind][code] = true
				return code, nil
			}
		}
	}
	for chunk := range slices.Chunk(c.Facts, 2048) {
		rows := make([]sqlc.StageDirectoryInputParams, len(chunk))
		for i, f := range chunk {
			var short string
			if f.Kind == "course" || f.Kind == "teacher" {
				var err error
				short, err = allocCode(f.Kind)
				if err != nil {
					return State{}, err
				}
			}
			rows[i] = sqlc.StageDirectoryInputParams{Kind: f.Kind, K: f.Key, Label: f.Name, Code: f.Code, Term: f.Term, Course: f.Course, Class: f.Class, Teacher: f.Teacher, Department: f.Department, Category: f.Category, Nature: f.Nature, Sport: f.Sport, Ord: f.Order, Starts: f.Start, Ends: f.End, Day: f.Day, FirstPeriod: f.First, LastPeriod: f.Last, Weeks: f.Weeks, Location: f.Location, ShortCode: short}
		}
		if n, err := q.StageDirectoryInput(ctx, rows); err != nil || int(n) != len(rows) {
			return State{}, errors.Join(ErrCoverage, err)
		}
	}
	if err := q.AnalyzeDirectoryInput(ctx); err != nil {
		return State{}, err
	}
	insertWithShortCodes := func(kind, constraint string, insert func(*sqlc.Queries) error, collisions func(*sqlc.Queries) ([]string, error)) func(context.Context, string) error {
		return func(ctx context.Context, _ string) error {
			var err error
			for range 6 {
				err = pgx.BeginFunc(ctx, tx, func(sp pgx.Tx) error { return insert(sqlc.New(sp)) })
				var pg *pgconn.PgError
				if !errors.As(err, &pg) || pg.Code != "23505" || pg.ConstraintName != constraint {
					return err
				}
				keys, cerr := collisions(q)
				if cerr != nil {
					return cerr
				}
				if len(keys) == 0 {
					return err
				}
				for _, k := range keys {
					code, gerr := allocCode(kind)
					if gerr != nil {
						return gerr
					}
					if uerr := q.ImportSetShortCode(ctx, sqlc.ImportSetShortCodeParams{Kind: kind, K: k, Code: code}); uerr != nil {
						return uerr
					}
				}
			}
			return err
		}
	}
	for _, step := range []func(context.Context, string) error{
		q.ImportResolveCourses,
		q.ImportResolveTeachers,
		q.ImportEnsurePolicy,
		q.ImportTerms,
		q.ImportDepartments,
		q.ImportDepartmentIDs,
		q.ImportCategories,
		q.ImportCategoryIDs,
		q.ImportNatures,
		q.ImportNatureIDs,
		q.ImportUpdateCourses,
		insertWithShortCodes("course", "courses_short_code_key", func(sq *sqlc.Queries) error { return sq.ImportCourses(ctx, sid) }, func(sq *sqlc.Queries) ([]string, error) { return sq.ImportCourseShortCodeCollisions(ctx) }),
		q.ImportCourseIDs,
		insertWithShortCodes("teacher", "teachers_short_code_key", func(sq *sqlc.Queries) error { return sq.ImportTeachers(ctx, sid) }, func(sq *sqlc.Queries) ([]string, error) { return sq.ImportTeacherShortCodeCollisions(ctx) }),
		q.ImportTeacherIDs,
		q.ImportClearOfferings,
		q.ImportOfferings,
		q.ImportClearClasses,
		q.ImportClasses,
		q.ImportClassIDs,
		q.ImportClearAssignments,
		q.ImportKeepOverrides,
		q.ImportAssignments,
		q.ImportClearSchedules,
		q.ImportSchedules,
		q.ImportClearLinks,
		q.ImportResetManualProjected,
		q.ImportLinks,
	} {
		if err := step(ctx, sid); err != nil {
			return State{}, err
		}
	}
	if ok, err := q.CheckDirectoryImport(ctx, sid); err != nil || !ok {
		return State{}, errors.Join(ErrCoverage, err)
	}
	current, err := Read(ctx, tx, sid)
	if err != nil {
		return State{}, err
	}
	if current.Policy.Mode != "governed" {
		if err = sqlc.New(tx).AnalyzeDirectory(ctx); err != nil {
			return State{}, err
		}
	}
	state, err := Publish(ctx, tx, sid, current.Revision, nil, false)
	if err == nil && current.Policy.Mode == "governed" && state.Current.Courses == 0 {
		return State{}, ErrCoverage
	}
	return state, err
}
