package reviews

import (
	"context"
	"encoding/json"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/academic"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
)

type Settings struct {
	Mode                                                          string
	Rating                                                        academic.Recommendation
	AppendMax, AppendCooldown, EditMinutes, LowScoreFoldThreshold int
}

type Service struct {
	projection *teacherProjection
	Q          *sqlc.Queries
	UID        string
	Policy     func(context.Context, string) (Settings, error)
}

func (s Service) Target(ctx context.Context, school, kind, id, code string) (sqlc.ReviewTargetRow, error) {
	if id == "" && code == "" || kind == "" {
		return sqlc.ReviewTargetRow{}, ErrInvalid
	}
	return s.Q.ReviewTarget(ctx, sqlc.ReviewTargetParams{School: school, Kind: kind, ID: id, Code: code})
}

func (s Service) Composer(ctx context.Context, in *composerInput, api *appcore.API) (Composer, error) {
	school, kind := in.School, in.TargetKind
	target, err := s.Target(ctx, school, kind, in.TargetID, in.TargetCode)
	if err != nil {
		return Composer{}, err
	}
	terms := []academic.Term{}
	teachers := []string{}
	byTerm := map[string][]string{}
	if kind == "course" {
		rows, err := s.Q.CourseReviewOptions(ctx, sqlc.CourseReviewOptionsParams{Sid: target.SchoolID, Course: target.ID})
		if err != nil {
			return Composer{}, err
		}
		for _, row := range rows {
			term, err := decode[academic.Term](row.Term, nil)
			if err != nil {
				return Composer{}, err
			}
			terms = append(terms, term)
			teachers = append(teachers, row.Teachers...)
			byTerm[term.ID] = row.Teachers
		}
	}
	c, err := decode[Composer](s.Q.ComposerInfo(ctx, sqlc.ComposerInfoParams{Sid: target.SchoolID, Kind: kind, Target: target.ID, Uid: s.UID, Teachers: teachers}))
	if err != nil {
		return c, err
	}
	// Only the no-store composer needs the viewer's disclosed signature. Publishing
	// still checks the actual parent, term and teacher binding in its transaction.
	if in.TeacherReply {
		err = pgx.BeginTxFunc(ctx, api.Pool(), pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			info, err := api.VerifiedTeacher(ctx, tx, s.UID, target.SchoolID)
			if info.Verified && info.DisplayName != "" {
				parts := []string{info.DisplayName, info.Department, info.Gender}
				c.TeacherReplySignature = strings.Join(slices.DeleteFunc(parts, func(part string) bool { return part == "" }), " · ")
			}
			return err
		})
		if err != nil {
			return c, err
		}
	}
	c.TargetID, c.Terms, c.TermTeacherIDs = target.ID, terms, byTerm
	c.EnrolledTeacherIDs = []string{}
	c.Eligible = kind == "teacher" || len(terms) > 0
	if kind == "course" {
		err = s.composerEnrollment(ctx, api, school, target, &c)
		if c.EnrolledTermID != "" {
			allowed, ok := byTerm[c.EnrolledTermID]
			if !ok {
				c.EnrolledTermID = ""
				c.EnrollmentStatus = "unknown"
				c.EnrollmentVerified = false
			}
			c.EnrolledTeacherIDs = slices.DeleteFunc(c.EnrolledTeacherIDs, func(id string) bool { return !slices.Contains(allowed, id) })
		}
	}
	return c, err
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
	settings := map[string]Settings{}
	if s.Policy != nil && p.School != "" {
		policy, e := s.Policy(ctx, p.School)
		if e != nil {
			return page, nil, e
		}
		settings[p.School] = policy
		page.LowScoreFoldThreshold = policy.LowScoreFoldThreshold
	}
	for i, row := range rows {
		if i == int(p.PageSize)-1 {
			return page, &Position{ID: page.Items[i-1].ID, Score: rows[i-1].Score}, nil
		}
		v, err := decode[Review](row.Item, nil)
		if err != nil {
			return page, nil, err
		}
		v.format()
		if v.ParentAuthor != nil {
			v.ParentAuthor.format()
		}
		if v.Kind != "course" {
			v.Ratings = nil
		}
		if s.Policy != nil {
			policy, ok := settings[v.School]
			if !ok {
				policy, err = s.Policy(ctx, v.School)
				if err != nil {
					return page, nil, err
				}
				settings[v.School] = policy
			}
			v.LowScoreFoldThreshold = policy.LowScoreFoldThreshold
			v.Folded = v.State == "published" && int(v.Upvotes-v.Downvotes) <= policy.LowScoreFoldThreshold
			if v.Mine && v.State == "published" && v.PublishedAt != nil {
				until := v.PublishedAt.Add(time.Duration(policy.EditMinutes) * time.Minute)
				v.EditUntil = &until
			}
		}
		if v.Mine && s.projection != nil {
			v.CanAppeal, err = canAppeal(ctx, s.projection.tx, v)
			if err != nil {
				return page, nil, err
			}
			if v.State == "withdrawn" {
				v.CanRepublish, err = s.Q.ReviewWithdrawalActive(ctx, v.ID)
				if err != nil {
					return page, nil, err
				}
			}
		}
		if s.projection != nil {
			if err := s.projection.project(ctx, s, &v, row.SignedAuthor, row.ParentTeacherAuthor, row.ParentTeacherID); err != nil {
				return page, nil, err
			}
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

type courseMean struct {
	sum Dimensions[float64]
	n   int64
}
type courseMeans map[string]*courseMean

func (m courseMeans) add(id string, ratings Ratings, count int64) {
	if m[id] == nil {
		m[id] = &courseMean{}
	}
	c := m[id]
	c.n += count
	for i, f := range c.sum.fields() {
		*f += float64(int64(ratings.values()[i]) * count)
	}
}
func (m courseMeans) mean() (out Dimensions[float64]) {
	for _, id := range slices.Sorted(maps.Keys(m)) {
		c := m[id]
		for i, f := range out.fields() {
			*f += *c.sum.fields()[i] / float64(c.n)
		}
	}
	if len(m) > 0 {
		average(&out, int64(len(m)))
	}
	return out
}
func scaleBuckets(b *[5]int64) {
	peak := slices.Max(b[:])
	if peak > 0 {
		for i, n := range b {
			b[i] = int64(math.Round(20 * float64(n) / float64(peak)))
		}
	}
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
	RatedCount        int64                `json:"rated_count"`
	Recommendation    string               `json:"recommendation" enum:"unrated,not_recommended,average,recommended,strongly_recommended"`
	Averages          Dimensions[float64]  `json:"averages"`
	Distribution      Dimensions[[5]int64] `json:"distribution" doc:"Relative frequencies for levels 1–5, scaled to a maximum of 20."`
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
	courses := map[[2]string]courseMeans{}
	group := func(id, term string) courseMeans {
		k := [2]string{id, term}
		if courses[k] == nil {
			courses[k] = courseMeans{}
		}
		return courses[k]
	}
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
		item.ReviewCount += row.Samples
		if row.TermID == "" {
			continue
		}
		if n := len(item.Terms); n == 0 || item.Terms[n-1].TermID != row.TermID {
			item.Terms = append(item.Terms, ReviewTrend{TermID: row.TermID, TermName: row.TermName})
		}
		term := &item.Terms[len(item.Terms)-1]
		term.ReviewCount += row.Samples
		item.RatedCount += row.Samples
		if row.AssessmentMethod != "" {
			item.AssessmentMethods[row.AssessmentMethod] += row.Samples
		}
		var ratings Ratings
		if err = json.Unmarshal(row.Ratings, &ratings); err != nil {
			return nil, err
		}
		group(row.TargetID, "").add(row.CourseID, ratings, row.Samples)
		group(row.TargetID, row.TermID).add(row.CourseID, ratings, row.Samples)
		buckets := item.Distribution.fields()
		for i, v := range ratings.values() {
			if v < 1 || v > 5 {
				return nil, ErrInvalid
			}
			buckets[i][v-1] += row.Samples
		}
	}
	for _, item := range byID {
		item.Recommendation = "unrated"
		if item.RatedCount == 0 {
			continue
		}
		for i, t := range item.Terms {
			if t.ReviewCount >= int64(policy.Rating.Minimum) {
				item.Terms[i].Averages = group(item.TargetID, t.TermID).mean()
			}
		}
		if item.RatedCount < int64(policy.Rating.Minimum) {
			item.Distribution = Dimensions[[5]int64]{}
			continue
		}
		item.Averages = group(item.TargetID, "").mean()
		for _, b := range item.Distribution.fields() {
			scaleBuckets(b)
		}
		item.Recommendation = policy.Rating.Band(item.Averages.Recommendation)
	}
	return out, nil
}

// The latest adverse decision grants one appeal. An initial screening flag
// without a decision does not, nor does a prior appeal revive an older right.
func canAppeal(ctx context.Context, tx pgx.Tx, r Review) (bool, error) {
	if r.State != "hidden" && r.State != "removed" && r.State != "flagged" {
		return false, nil
	}
	return sqlc.New(tx).CanAppealReview(ctx, sqlc.CanAppealReviewParams{ID: r.ID, Sid: r.SchoolID, Revision: r.Revision})
}
