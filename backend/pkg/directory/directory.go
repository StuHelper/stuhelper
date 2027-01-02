// Package directory publishes school-scoped snapshots in a caller-owned transaction.
package directory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/number"
	"github.com/jackc/pgx/v5"
	"slices"
	"strings"
)

type Alias = DirectoryAlias
type DirectoryAlias struct {
	From         string `json:"from"`
	To           string `json:"to"`
	RetireSource bool   `json:"retire_source,omitempty"`
}
type Policy = DirectoryPolicy
type DirectoryPolicy struct {
	Mode               string   `json:"mode" enum:"governed,unrestricted"`
	Year               int      `json:"cutoff_year"`
	Season             string   `json:"cutoff_season"`
	ExcludedCourses    []string `json:"excluded_course_names" nullable:"false"`
	ExcludedCategories []string `json:"excluded_category_names" nullable:"false"`
	HiddenCategories   []string `json:"hidden_category_names" nullable:"false"`
	Aliases            []Alias  `json:"category_aliases" nullable:"false"`
	SportsCategory     string   `json:"sports_category_name"`
	SportsCourses      []string `json:"sports_course_names" nullable:"false"`
}
type Project struct {
	Key     string            `json:"key"`
	Name    string            `json:"name"`
	Codes   []string          `json:"source_codes"`
	Labels  map[string]string `json:"localized_names"`
	Aliases []string          `json:"search_aliases"`
}
type Summary = DirectorySummary
type DirectorySummary struct {
	Courses  int `json:"courses"`
	Teachers int `json:"teachers"`
	Sports   int `json:"sports"`
	Variants int `json:"variants"`
}
type State = DirectoryState
type DirectoryState struct {
	Policy   Policy  `json:"policy"`
	Revision int64   `json:"policy_revision"`
	Active   int64   `json:"active_edition_id"`
	Previous int64   `json:"previous_edition_id"`
	Current  Summary `json:"current"`
	Prior    Summary `json:"prior"`
}

func Read(ctx context.Context, q sqlc.DBTX, school string) (State, error) {
	var s State
	raw, err := sqlc.New(q).ReadDirectory(ctx, school)
	if err == nil {
		err = json.Unmarshal(raw, &s)
	}
	s.Policy.normalize()
	return s, err
}

var ErrPolicy = errors.New("invalid directory policy")
var ErrStale = errors.New("directory revision changed")

func fold(v string) string { return strings.ToLower(strings.TrimSpace(v)) }
func (p *Policy) normalize() {
	for _, a := range []*[]string{&p.ExcludedCourses, &p.ExcludedCategories, &p.HiddenCategories, &p.SportsCourses} {
		if *a == nil {
			*a = []string{}
		}
		for i, v := range *a {
			(*a)[i] = fold(v)
		}
	}
	p.SportsCategory = strings.TrimSpace(p.SportsCategory)
	if p.Aliases == nil {
		p.Aliases = []Alias{}
	}
	for i := range p.Aliases {
		p.Aliases[i].From = strings.TrimSpace(p.Aliases[i].From)
		p.Aliases[i].To = strings.TrimSpace(p.Aliases[i].To)
	}
}
func lock(ctx context.Context, tx pgx.Tx, sid string) error {
	return sqlc.New(tx).LockDirectoryBuilder(ctx, sid)
}
func save(ctx context.Context, tx pgx.Tx, sid string, p Policy) error {
	p.normalize()
	season := slices.Index([]string{"", "spring", "summer", "autumn"}, p.Season)
	if p.Mode != "governed" && p.Mode != "unrestricted" || (p.Mode == "governed" && (p.Year < 1900 || p.Year > 2200 || season < 1)) {
		return ErrPolicy
	}
	sources := map[string]bool{}
	for _, a := range p.Aliases {
		if sources[fold(a.From)] || fold(a.From) == "" || fold(a.To) == "" {
			return ErrPolicy
		}
		sources[fold(a.From)] = true
	}
	names := []string{}
	for _, a := range p.Aliases {
		if sources[fold(a.To)] {
			return ErrPolicy
		}
		names = append(names, strings.TrimSpace(a.To))
	}
	if p.SportsCategory != "" {
		names = append(names, p.SportsCategory)
	}
	q := sqlc.New(tx)
	if err := q.CreateFilterCategories(ctx, sqlc.CreateFilterCategoriesParams{SchoolID: sid, Names: names}); err != nil {
		return err
	}
	valid, err := q.CheckFilterCategories(ctx, sqlc.CheckFilterCategoriesParams{SchoolID: sid, Names: names})
	if err != nil {
		return err
	}
	if !valid.Bool {
		return ErrPolicy
	}
	aliases, err := json.Marshal(p.Aliases)
	if err != nil {
		return err
	}
	return q.SetDirectoryPolicy(ctx, sqlc.SetDirectoryPolicyParams{SchoolID: sid, Mode: p.Mode, CutoffYear: int32(p.Year), CutoffSeason: p.Season, CutoffOrderKey: int32(p.Year*10 + max(season, 0)), ExcludedCourseNames: p.ExcludedCourses, ExcludedCategoryNames: p.ExcludedCategories, HiddenCategoryNames: p.HiddenCategories, CategoryAliases: aliases, SportsCategoryName: p.SportsCategory, SportsCourseNames: p.SportsCourses})
}

// Provision is for offline imports. A stable project key owns the same course and short code on reruns.
func Provision(ctx context.Context, tx pgx.Tx, sid string, p Policy, projects []Project) (map[string]string, error) {
	if err := lock(ctx, tx, sid); err != nil {
		return nil, err
	}
	if err := save(ctx, tx, sid, p); err != nil {
		return nil, err
	}
	q := sqlc.New(tx)
	if err := q.ClearProjectCodes(ctx, sid); err != nil {
		return nil, err
	}
	ids := map[string]string{}
	for _, v := range projects {
		if v.Key == "" || ids[v.Key] != "" || v.Name == "" || len(v.Codes) == 0 || p.SportsCategory == "" {
			return nil, ErrPolicy
		}
		if v.Labels == nil {
			v.Labels = map[string]string{}
		}
		names := append([]string{v.Name}, v.Aliases...)
		for _, label := range v.Labels {
			names = append(names, label)
		}
		slices.Sort(names)
		labels, err := json.Marshal(v.Labels)
		if err != nil {
			return nil, err
		}
		id, err := number.Insert(ctx, tx, "courses_short_code_key", number.ShortCode, func(sp pgx.Tx, code string) (string, error) {
			return sqlc.New(sp).EnsureProjectCourse(ctx, sqlc.EnsureProjectCourseParams{SchoolID: sid, ShortCode: code, Name: v.Name, ProjectKey: v.Key, Labels: labels, Aliases: slices.Compact(names), EnglishName: v.Labels["en-US"], Category: p.SportsCategory})

		})
		if err != nil {
			return nil, err
		}
		ids[v.Key] = id
		if err = q.EnsureSportsProject(ctx, sqlc.EnsureSportsProjectParams{SchoolID: sid, ProjectID: id, Key: v.Key, Name: v.Name, LocalizedNames: labels}); err != nil {
			return nil, err
		}
		if err = q.MapSportsCodes(ctx, sqlc.MapSportsCodesParams{SchoolID: sid, ProjectID: id, Codes: v.Codes}); err != nil {
			return nil, err
		}
	}
	return ids, nil
}

// Publish serializes builders only. The active edition remains readable throughout.
func Publish(ctx context.Context, tx pgx.Tx, sid string, expected int64, policy *Policy, rollback bool) (State, error) {
	var out State
	if err := lock(ctx, tx, sid); err != nil {
		return out, err
	}
	current, err := Read(ctx, tx, sid)
	if err != nil {
		return out, err
	}
	if expected >= 0 && expected != current.Revision {
		return out, ErrStale
	}
	q := sqlc.New(tx)
	var next int64
	if rollback {
		if current.Previous == 0 {
			return out, ErrStale
		}
		next = current.Previous
		policy = &Policy{}
		raw, e := q.PreviousPolicy(ctx, sqlc.PreviousPolicyParams{SchoolID: sid, EditionID: next})
		if e != nil {
			return out, e
		}
		if err = json.Unmarshal(raw, policy); err != nil {
			return out, err
		}
	}
	if policy != nil {
		if err = save(ctx, tx, sid, *policy); err != nil {
			return out, err
		}
	}
	if !rollback {
		next, err = q.StartEdition(ctx, sid)
		if err != nil {
			return out, err
		}
		effectiveMode := current.Policy.Mode
		if policy != nil {
			effectiveMode = policy.Mode
		}
		if effectiveMode == "governed" {
			if err = q.ProjectCourses(ctx, sqlc.ProjectCoursesParams{SchoolID: sid, EditionID: next}); err != nil {
				return out, fmt.Errorf("courses: %w", err)
			}
			if err = q.ProjectTeachers(ctx, sqlc.ProjectTeachersParams{SchoolID: sid, EditionID: next}); err != nil {
				return out, fmt.Errorf("teachers: %w", err)
			}
			if err = q.ProjectHistory(ctx, sqlc.ProjectHistoryParams{SchoolID: sid, EditionID: next}); err != nil {
				return out, fmt.Errorf("history: %w", err)
			}
			if err = q.AnalyzeDirectory(ctx); err != nil {
				return out, err
			}
		}
		if err = q.FinishEdition(ctx, next); err != nil {
			return out, err
		}
	}
	if err = q.ActivateEdition(ctx, sqlc.ActivateEditionParams{SchoolID: sid, EditionID: next}); err != nil {
		return out, err
	}
	if !rollback {
		if err = q.PruneEditions(ctx, sqlc.PruneEditionsParams{SchoolID: sid, Active: next, Previous: current.Active}); err != nil {
			return out, err
		}
	}
	data, err := json.Marshal(map[string]any{"school_id": sid, "edition_id": next})
	if err != nil {
		return out, err
	}
	if err = q.NotifyEdition(ctx, string(data)); err != nil {
		return out, err
	}
	return Read(ctx, tx, sid)
}
