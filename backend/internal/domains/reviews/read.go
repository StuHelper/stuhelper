package reviews

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/jackc/pgx/v5"
)

type Settings struct {
	Mode                    string
	MinReviews, EditMinutes int
}

type Service struct {
	Q      *sqlc.Queries
	UID    string
	Policy func(context.Context, string) (Settings, error)
}

func (s Service) Terms(ctx context.Context, school string, admin bool) ([]Term, error) {
	return decode[[]Term](s.Q.Terms(ctx, sqlc.TermsParams{School: school, Admin: admin}))
}

func (s Service) Target(ctx context.Context, school, kind, id, code string) (sqlc.ReviewTargetRow, error) {
	if id == "" && code == "" || kind == "" {
		return sqlc.ReviewTargetRow{}, ErrInvalid
	}
	return s.Q.ReviewTarget(ctx, sqlc.ReviewTargetParams{School: school, Kind: kind, ID: id, Code: code})
}

func (s Service) Composer(ctx context.Context, school, kind, id, code string) (Composer, error) {
	target, err := s.Target(ctx, school, kind, id, code)
	if err != nil {
		return Composer{}, err
	}
	c, err := decode[Composer](s.Q.ComposerInfo(ctx, sqlc.ComposerInfoParams{Sid: target.SchoolID, Kind: kind, Target: target.ID, Uid: s.UID}))
	if err != nil {
		return c, err
	}
	c.TargetID = target.ID
	c.Terms, err = s.Terms(ctx, school, false)
	c.Eligible = len(c.Terms) > 0
	return c, err
}

type Position struct {
	ID    string
	Score int32
}

func (s Service) Browse(ctx context.Context, p sqlc.BrowseReviewsParams) (ReviewPage, *Position, error) {
	p.Uid = s.UID
	// A detail request reads the complete thread in a repeatable-read snapshot.
	if p.PageSize > 0 {
		p.PageSize++
	}
	rows, err := s.Q.BrowseReviews(ctx, p)
	page := ReviewPage{Items: []Review{}}
	if err != nil {
		return page, nil, err
	}
	editWindows := map[string]time.Duration{}
	for i, row := range rows {
		if i == int(p.PageSize)-1 {
			return page, &Position{ID: page.Items[i-1].ID, Score: rows[i-1].Score}, nil
		}
		v, err := decode[Review](row.Item, nil)
		if err != nil {
			return page, nil, err
		}
		if v.Kind == "reply" {
			v.Ratings = nil
		}
		if v.Mine && (v.State == "published" || v.State == "pending" || v.State == "flagged") {
			window, ok := editWindows[v.School]
			if !ok {
				policy, e := s.Policy(ctx, v.School)
				if e != nil {
					return page, nil, e
				}
				window = time.Duration(policy.EditMinutes) * time.Minute
				editWindows[v.School] = window
			}
			until := v.CreatedAt.Add(window)
			v.EditUntil = &until
		}
		page.Items = append(page.Items, v)
	}
	return page, nil, nil
}

func (s Service) One(ctx context.Context, audience, id, code string) (Review, error) {
	page, _, err := s.Browse(ctx, sqlc.BrowseReviewsParams{Audience: audience, ID: id, Code: code, PageSize: 1})
	if err != nil {
		return Review{}, err
	}
	if len(page.Items) == 0 {
		return Review{}, pgx.ErrNoRows
	}
	return page.Items[0], nil
}

func (s Service) Detail(ctx context.Context, code string) (ReviewDetail, error) {
	item, err := s.One(ctx, "member", "", code)
	d := ReviewDetail{Review: item, Replies: []Review{}}
	if err != nil || item.Kind == "reply" {
		return d, err
	}
	page, _, err := s.Browse(ctx, sqlc.BrowseReviewsParams{Audience: "member", Root: item.ID})
	slices.Reverse(page.Items)
	d.Replies = page.Items
	return d, err
}

type Dimensions[T any] struct {
	Recommendation T `json:"recommendation" nullable:"false"`
	Quality        T `json:"quality" nullable:"false"`
	Difficulty     T `json:"difficulty" nullable:"false"`
	Workload       T `json:"workload" nullable:"false"`
	Grading        T `json:"grading" nullable:"false"`
}

func (d *Dimensions[T]) fields() [5]*T {
	return [5]*T{&d.Recommendation, &d.Quality, &d.Difficulty, &d.Workload, &d.Grading}
}

func average(d *Dimensions[float64], count int64) {
	for _, field := range d.fields() {
		*field /= float64(count)
	}
}

type ReviewTrend struct {
	TermID      string              `json:"term_id" format:"uuid"`
	TermName    string              `json:"term_name"`
	ReviewCount int64               `json:"review_count"`
	Averages    Dimensions[float64] `json:"averages"`
}

type ReviewSummary struct {
	TargetKind        string               `json:"target_kind" enum:"course,teacher"`
	TargetID          string               `json:"target_id" format:"uuid"`
	ReviewCount       int64                `json:"review_count"`
	Recommendation    string               `json:"recommendation" enum:"unrated,not_recommended,average,recommended,strongly_recommended"`
	Averages          Dimensions[float64]  `json:"averages"`
	Distribution      Dimensions[[5]int64] `json:"distribution" doc:"Buckets in ascending order, from 1 through 5."`
	Terms             []ReviewTrend        `json:"terms" nullable:"false"`
	AssessmentMethods map[string]int64     `json:"assessment_methods"`
}

func Band(avg float64) string {
	switch {
	case avg >= 4.5:
		return "strongly_recommended"
	case avg >= 3.5:
		return "recommended"
	case avg >= 2.5:
		return "average"
	case avg > 0:
		return "not_recommended"
	default:
		return "unrated"
	}
}

func (s Service) Summaries(ctx context.Context, p sqlc.ReviewStatsParams) ([]ReviewSummary, error) {
	policy, err := s.Policy(ctx, p.School)
	if err != nil {
		return nil, err
	}
	rows, err := s.Q.ReviewStats(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]ReviewSummary, len(p.Ids))
	byID := map[string]*ReviewSummary{}
	for i, id := range p.Ids {
		if id == "" || byID[id] != nil {
			return nil, ErrInvalid
		}
		out[i] = ReviewSummary{TargetKind: p.Kind, TargetID: id, Terms: []ReviewTrend{}, AssessmentMethods: map[string]int64{}}
		byID[id] = &out[i]
	}
	for _, row := range rows {
		item := byID[row.TargetID]
		if item == nil {
			return nil, ErrInvalid
		}
		if n := len(item.Terms); n == 0 || item.Terms[n-1].TermID != row.TermID {
			item.Terms = append(item.Terms, ReviewTrend{TermID: row.TermID, TermName: row.TermName})
		}
		term := &item.Terms[len(item.Terms)-1]
		term.ReviewCount += row.Samples
		item.ReviewCount += row.Samples
		if row.AssessmentMethod != "" {
			item.AssessmentMethods[row.AssessmentMethod] += row.Samples
		}
		var ratings Ratings
		if err = json.Unmarshal(row.Ratings, &ratings); err != nil {
			return nil, err
		}
		sums, trend, buckets := item.Averages.fields(), term.Averages.fields(), item.Distribution.fields()
		for i, v := range ratings.values() {
			if v < 1 || v > 5 {
				return nil, ErrInvalid
			}
			buckets[i][v-1] += row.Samples
			*sums[i] += float64(int64(v) * row.Samples)
			*trend[i] += float64(int64(v) * row.Samples)
		}
	}
	for _, item := range byID {
		item.Recommendation = "unrated"
		if item.ReviewCount == 0 {
			continue
		}
		average(&item.Averages, item.ReviewCount)
		for i := range item.Terms {
			average(&item.Terms[i].Averages, item.Terms[i].ReviewCount)
		}
		if item.ReviewCount >= int64(policy.MinReviews) {
			item.Recommendation = Band(item.Averages.Recommendation)
		}
	}
	return out, nil
}
