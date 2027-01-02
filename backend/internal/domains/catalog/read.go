package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/academic"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var ErrInvalid = errors.New("invalid catalog input")

type Reader struct{ Q *sqlc.Queries }

func decode[T any](data []byte, err error) (T, error) {
	var v T
	if err == nil {
		err = json.Unmarshal(data, &v)
	}
	return v, err
}

func decodeRows[T any](data [][]byte, err error) ([]T, error) {
	if err != nil {
		return nil, err
	}
	rows := make([]T, len(data))
	for i, row := range data {
		if err = json.Unmarshal(row, &rows[i]); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

func (r Reader) Schools(ctx context.Context) ([]SchoolSummary, error) {
	schools, err := decodeRows[SchoolSummary](r.Q.CatalogSchools(ctx))
	if err != nil {
		return nil, err
	}
	values, err := schedulePolicies(ctx, r.Q, "")
	if err != nil {
		return nil, err
	}
	for i := range schools {
		schools[i].MyScheduleEnabled = values.enabled(schools[i].Slug)
	}
	return schools, nil
}

func (r Reader) AdminSchools(ctx context.Context, slugs []string) ([]School, error) {
	return decodeRows[School](r.Q.AdminSchools(ctx, slugs))
}

func (r Reader) Structure(ctx context.Context, school string, admin bool) (Structure, error) {
	st, err := decode[Structure](r.Q.SchoolStructure(ctx, sqlc.SchoolStructureParams{School: school, Admin: admin}))
	if err != nil {
		return st, err
	}
	values, err := schedulePolicies(ctx, r.Q, school)
	st.MyScheduleEnabled = values.enabled(school)
	return st, err
}

func (r Reader) Course(ctx context.Context, school, code string) (CourseDetail, error) {
	return decode[CourseDetail](r.Q.CourseDetail(ctx, sqlc.CourseDetailParams{School: school, ShortCode: code}))
}

func (r Reader) Teacher(ctx context.Context, school, code string) (TeacherDetail, error) {
	return decode[TeacherDetail](r.Q.TeacherDetail(ctx, sqlc.TeacherDetailParams{School: school, ShortCode: code}))
}

type Filter struct {
	ID                                                        string `json:",omitempty"`
	Rating                                                    academic.Recommendation
	School, Campus, Department, Category, Nature, TeacherCode string
	Query, Kind, Sort, Status                                 string
	Limit                                                     int32
	Admin                                                     bool
	IncludeSchools                                            bool
}

// Position is the last emitted sort tuple. The HTTP layer signs it with the full filter.
type Position struct {
	Epoch           int64
	Metric          float64
	Label, ID, Kind string
	Updated         time.Time
	Rank            int32
}

func metric(sort string, count int64, score float64) float64 {
	switch sort {
	case "reviews":
		return float64(count)
	case "recommend":
		return score
	}
	return 0
}

func (r Reader) Courses(ctx context.Context, f Filter, pos Position) (CoursesPage, *Position, error) {
	result, err := decode[struct {
		CoursesPage
		Epoch  int64              `json:"epoch"`
		Scores map[string]float64 `json:"scores"`
	}](r.Q.BrowseCourses(ctx, sqlc.BrowseCoursesParams{
		CourseID: f.ID, MinimumReviews: int32(f.Rating.Minimum), LastMetric: pos.Metric,
		School: f.School, Admin: f.Admin, Status: f.Status, Campus: f.Campus, Department: f.Department,
		Category: f.Category, Nature: f.Nature, TeacherCode: f.TeacherCode, Words: strings.Fields(f.Query),
		Ordering: f.Sort, PageSize: f.Limit + 1, LastID: pos.ID, LastLabel: pos.Label,
		LastTime: pgtype.Timestamptz{Time: pos.Updated, Valid: pos.ID != ""},
	}))
	page := result.CoursesPage
	if err == nil && pos.ID != "" && pos.Epoch != result.Epoch {
		return CoursesPage{}, nil, appcore.NewError(409, "directory_cursor_stale", "Directory edition changed")
	}
	for i, item := range page.Items {
		page.Items[i].Recommendation = f.Rating.Band(result.Scores[item.ID])
	}
	if err != nil || len(page.Items) <= int(f.Limit) {
		return page, nil, err
	}
	page.Items = page.Items[:f.Limit]
	last := page.Items[f.Limit-1]
	label := last.Name
	if f.Sort == "code" {
		label = last.CourseCode
	}
	return page, &Position{Epoch: result.Epoch, Metric: metric(f.Sort, last.ReviewCount, result.Scores[last.ID]), ID: last.ID, Label: label, Updated: last.UpdatedAt}, nil
}

func (r Reader) Teachers(ctx context.Context, f Filter, pos Position) (TeachersPage, *Position, error) {
	result, err := decode[struct {
		TeachersPage
		Epoch  int64              `json:"epoch"`
		Scores map[string]float64 `json:"scores"`
	}](r.Q.BrowseTeachers(ctx, sqlc.BrowseTeachersParams{
		TeacherID: f.ID, MinimumReviews: int32(f.Rating.Minimum), LastMetric: pos.Metric,
		School: f.School, Admin: f.Admin, Status: f.Status, Campus: f.Campus, Department: f.Department,
		Words: strings.Fields(f.Query), Ordering: f.Sort, PageSize: f.Limit + 1, LastID: pos.ID, LastLabel: pos.Label,
		LastTime: pgtype.Timestamptz{Time: pos.Updated, Valid: pos.ID != ""},
	}))
	page := result.TeachersPage
	if err == nil && pos.ID != "" && pos.Epoch != result.Epoch {
		return TeachersPage{}, nil, appcore.NewError(409, "directory_cursor_stale", "Directory edition changed")
	}
	for i, item := range page.Items {
		page.Items[i].Recommendation = f.Rating.Band(result.Scores[item.ID])
	}
	if err != nil || len(page.Items) <= int(f.Limit) {
		return page, nil, err
	}
	page.Items = page.Items[:f.Limit]
	last := page.Items[f.Limit-1]
	return page, &Position{Epoch: result.Epoch, Metric: metric(f.Sort, last.ReviewCount, result.Scores[last.ID]), ID: last.ID, Label: last.Name, Updated: last.UpdatedAt}, nil
}

func (r Reader) Search(ctx context.Context, f Filter, pos Position, scopes []string, search func(context.Context, *sqlc.Queries, sqlc.SearchCatalogParams) ([]sqlc.SearchCatalogRow, error)) (SearchPage, *Position, error) {
	page := SearchPage{Items: []SearchHit{}}
	words := strings.Fields(f.Query)
	if len(words) == 0 {
		return page, nil, ErrInvalid
	}
	if len(scopes) == 0 {
		return page, nil, nil
	}
	if !f.IncludeSchools && f.School != "" {
		exists, err := r.Q.ActiveSchoolExists(ctx, f.School)
		if err != nil {
			return page, nil, err
		}
		if !exists {
			return page, nil, pgx.ErrNoRows
		}
	}
	if pos.ID == "" {
		pos.Rank = -1
	}
	hits, err := search(ctx, r.Q, sqlc.SearchCatalogParams{
		AllowedScopes: scopes, School: f.School, Campus: f.Campus, Department: f.Department,
		Kind: f.Kind, IncludeSchools: f.IncludeSchools, Query: strings.Join(words, " "), Words: words,
		PageSize: f.Limit + 1, LastRank: pos.Rank, LastLabel: pos.Label, LastID: pos.ID, LastKind: pos.Kind,
	})
	if err != nil {
		return page, nil, err
	}
	for i, hit := range hits {
		if i == int(f.Limit) {
			last := hits[i-1]
			return page, &Position{ID: last.ID, Label: last.Name, Kind: last.Kind, Rank: last.Relevance}, nil
		}
		var credits *float64
		if hit.Credits.Valid {
			v, convErr := hit.Credits.Float64Value()
			if convErr != nil {
				return page, nil, convErr
			}
			if v.Valid {
				val := v.Float64
				credits = &val
			}
		}
		page.Items = append(page.Items, SearchHit{
			Kind: hit.Kind, School: hit.School, ID: hit.ID, Name: hit.Name, Title: hit.Title,
			ShortCode: hit.ShortCode, Code: hit.Code, Credits: credits,
			Department: hit.Department, CategoryID: hit.CategoryID, Category: hit.Category,
		})
	}
	return page, nil, nil
}
