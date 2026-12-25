package reviews

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/academic"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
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

func (s Service) Target(ctx context.Context, school, kind, id, code string) (sqlc.ReviewTargetRow, error) {
	if id == "" && code == "" || kind == "" {
		return sqlc.ReviewTargetRow{}, ErrInvalid
	}
	return s.Q.ReviewTarget(ctx, sqlc.ReviewTargetParams{School: school, Kind: kind, ID: id, Code: code})
}

func (s Service) Composer(ctx context.Context, school, kind, id, code string, api *appcore.API) (Composer, error) {
	target, err := s.Target(ctx, school, kind, id, code)
	if err != nil {
		return Composer{}, err
	}
	c, err := decode[Composer](s.Q.ComposerInfo(ctx, sqlc.ComposerInfoParams{Sid: target.SchoolID, Kind: kind, Target: target.ID, Uid: s.UID}))
	if err != nil {
		return c, err
	}
	c.TargetID = target.ID
	c.EnrolledTeacherIDs = []string{}
	c.Terms, err = academic.Terms(ctx, s.Q, school, false)
	if err != nil {
		return c, err
	}
	c.Eligible = len(c.Terms) > 0
	if kind == "course" {
		c.EnrollmentStatus = "unknown"
		var syncComplete bool
		if api != nil && api.AcademicEnrollmentSyncer() != nil && api.Pool() != nil {
			c.EnrollmentSyncActive = true
			if res, ok, syncErr := api.FetchAcademicEnrollments(ctx, s.UID, target.SchoolID, ""); ok && syncErr == nil && res.Authorized {
				txErr := pgx.BeginFunc(ctx, api.Pool(), func(tx pgx.Tx) error {
					if err := appcore.LockUserInTx(ctx, tx, s.UID, appcore.UserAllowClosing); err != nil {
						return err
					}
					if _, err := sqlc.New(tx).LockSchoolShare(ctx, school); err != nil {
						return err
					}
					_, err := appcore.SyncUserEnrollments(ctx, tx, s.UID, target.SchoolID, res)
					return err
				})
				if txErr == nil && res.Complete {
					syncComplete = true
				}
			}
		}
		latest, lerr := s.Q.LatestUserCourseEnrollment(ctx, sqlc.LatestUserCourseEnrollmentParams{
			Uid:      s.UID,
			Sid:      target.SchoolID,
			CourseID: target.ID,
		})
		if lerr == nil {
			c.EnrolledTermID = latest.TermID
			if latest.TeacherIds != nil {
				c.EnrolledTeacherIDs = latest.TeacherIds
			}
			c.EnrollmentStatus = "enrolled"
			c.EnrollmentVerified = latest.Source == "synced"
		} else if errors.Is(lerr, pgx.ErrNoRows) {
			if syncComplete {
				c.EnrollmentStatus = "not_enrolled"
				c.EnrollmentVerified = true
			}
		} else {
			return c, lerr
		}
	}
	return c, nil
}

type Position struct {
	ID    string
	Score int32
}

func (s Service) Browse(ctx context.Context, p sqlc.BrowseReviewsParams) (ReviewPage, *Position, error) {
	p.Uid = s.UID
	p.PageSize++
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

type ReplyCursor interface {
	Encode(string) (string, error)
	Decode(string) (string, error)
}

type ReviewReplyPage struct {
	ReviewPage
	FocusedChain []Review `json:"focused_chain,omitempty"`
}

func (s Service) Detail(ctx context.Context, code string, codec ReplyCursor) (ReviewDetail, error) {
	item, err := s.One(ctx, "member", "", code)
	d := ReviewDetail{Review: item, Replies: []Review{}}
	if err != nil || item.Kind == "reply" {
		return d, err
	}
	page, err := s.Replies(ctx, item, codec, "", "", 20)
	d.Replies, d.RepliesNextCursor = page.Items, page.NextCursor
	return d, err
}

func (s Service) Replies(ctx context.Context, root Review, codec ReplyCursor, cursor, focus string, limit int32) (ReviewReplyPage, error) {
	var page ReviewReplyPage
	if root.Kind == "reply" || limit < 1 || limit > 100 {
		return page, ErrInvalid
	}
	p := sqlc.ReplyPageIDsParams{Root: root.ID, PageSize: limit}
	var err error
	if cursor != "" {
		if p.LastID, err = codec.Decode(cursor); err != nil {
			return page, err
		}
	}
	ids, err := s.Q.ReplyPageIDs(ctx, p)
	if err != nil {
		return page, err
	}
	if len(ids) > int(limit) {
		ids = ids[:limit]
		page.NextCursor, err = codec.Encode(ids[limit-1])
		if err != nil {
			return page, err
		}
	}
	// Hydrate only the selected IDs, preserving the same author and vote projection as other reads.
	load := func(ids []string) ([]Review, error) {
		if len(ids) == 0 {
			return []Review{}, nil
		}
		result, _, err := s.Browse(ctx, sqlc.BrowseReviewsParams{Audience: "member", ReplyIds: ids, PageSize: int32(len(ids))})
		return result.Items, err
	}
	page.Items, err = load(ids)
	if err != nil || focus == "" {
		return page, err
	}
	chain, err := s.Q.FocusedReplyIDs(ctx, sqlc.FocusedReplyIDsParams{Root: root.ID, Focus: focus})
	if err != nil {
		return page, err
	}
	if len(chain) == 0 {
		return page, pgx.ErrNoRows
	}
	page.FocusedChain, err = load(chain)
	return page, err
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
			item.Recommendation = academic.Band(item.Averages.Recommendation)
		}
	}
	return out, nil
}
