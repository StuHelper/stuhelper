package reviews

import (
	"context"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/academic"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
)

var (
	LowScoreFoldThreshold = appcore.IntSpec("reviews.low_score_fold_threshold", true, -10, -100, -1)
	ReviewMode            = appcore.StringSpec("reviews.default_moderation_mode", true, "published", "published", "pending", "flagged")
	MinReviews            = appcore.Field("reviews.recommendation", "min_reviews", appcore.IntSpec("reviews.min_reviews_for_rating", false, 3, 1, 1000))
	averageAt             = appcore.Field("reviews.recommendation", "average_at", appcore.NumberSpec("reviews.average_at", false, 2.5, 1, 5))
	recommendedAt         = appcore.Field("reviews.recommendation", "recommended_at", appcore.NumberSpec("reviews.recommended_at", false, 3.5, 1, 5))
	strongAt              = appcore.Field("reviews.recommendation", "strongly_recommended_at", appcore.NumberSpec("reviews.strongly_recommended_at", false, 4.5, 1, 5))
	appendMax             = appcore.Field("reviews.append", "max_per_review", appcore.IntSpec("reviews.append_max_per_review", true, 5, 1, 10))
	appendCooldown        = appcore.Field("reviews.append", "cooldown_seconds", appcore.IntSpec("reviews.append_cooldown_seconds", true, 3600, 0, 86400))
	EditMinutes           = appcore.IntSpec("reviews.edit_window_minutes", true, 30, 0, 1440)
)

func (*Extension) RegisterPolicies(r *appcore.Registry) {
	r.Add(LowScoreFoldThreshold)
	r.Add(ReviewMode)
	r.AddGroup(func(m map[string]any) bool {
		return m["average_at"].(float64) < m["recommended_at"].(float64) && m["recommended_at"].(float64) < m["strongly_recommended_at"].(float64)
	}, MinReviews, averageAt, recommendedAt, strongAt)
	r.AddGroup(nil, appendMax, appendCooldown)
	r.Add(appcore.ReviewFAQSeconds)
	r.Add(EditMinutes)
}

// Recommendation reads through the caller's query handle, including in catalog writes.
func Recommendation(ctx context.Context, q *sqlc.Queries, school string) (academic.Recommendation, error) {
	settings, err := readSettings(ctx, q, school)
	return settings.Rating, err
}

func readSettings(ctx context.Context, q *sqlc.Queries, school string) (Settings, error) {
	rows, err := q.Settings(ctx, school)
	if err != nil {
		return Settings{}, err
	}
	snapshot, err := appcore.ResolvePolicies(rows, school, []appcore.Definition{ReviewMode, MinReviews, averageAt, recommendedAt, strongAt, appendMax, appendCooldown, EditMinutes, LowScoreFoldThreshold})
	if err != nil {
		return Settings{}, err
	}
	mode, _ := appcore.PolicyValue(snapshot, ReviewMode)
	minCount, _ := appcore.PolicyValue(snapshot, MinReviews)
	minutes, _ := appcore.PolicyValue(snapshot, EditMinutes)
	fold, _ := appcore.PolicyValue(snapshot, LowScoreFoldThreshold)
	avg, _ := appcore.PolicyValue(snapshot, averageAt)
	rec, _ := appcore.PolicyValue(snapshot, recommendedAt)
	strong, _ := appcore.PolicyValue(snapshot, strongAt)
	count, _ := appcore.PolicyValue(snapshot, appendMax)
	seconds, _ := appcore.PolicyValue(snapshot, appendCooldown)
	if !(avg < rec && rec < strong) {
		return Settings{}, appcore.Invalid()
	}
	return Settings{Rating: academic.Recommendation{Minimum: minCount, Average: avg, Recommended: rec, Strong: strong}, AppendMax: count, AppendCooldown: seconds, LowScoreFoldThreshold: fold, Mode: mode, EditMinutes: minutes}, nil
}
