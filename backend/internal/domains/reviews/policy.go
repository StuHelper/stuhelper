package reviews

import (
	"context"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
)

var (
	LowScoreFoldThreshold = appcore.IntSpec("reviews.low_score_fold_threshold", true, -10, -100, -1)
	ReviewMode            = appcore.StringSpec("reviews.default_moderation_mode", true, "published", "published", "pending", "flagged")
	MinReviews            = appcore.IntSpec("reviews.min_reviews_for_rating", true, 3, 1, 50)
	EditMinutes           = appcore.IntSpec("reviews.edit_window_minutes", true, 30, 0, 1440)
)

func (*Extension) RegisterPolicies(r *appcore.Registry) {
	r.Add(LowScoreFoldThreshold)
	r.Add(ReviewMode)
	r.Add(MinReviews)
	r.Add(EditMinutes)
}

// MinimumReviews reads through the caller's query handle, including in catalog writes.
func MinimumReviews(ctx context.Context, q *sqlc.Queries, school string) (int, error) {
	settings, err := readSettings(ctx, q, school)
	return settings.MinReviews, err
}

func readSettings(ctx context.Context, q *sqlc.Queries, school string) (Settings, error) {
	rows, err := q.Settings(ctx, school)
	if err != nil {
		return Settings{}, err
	}
	snapshot, err := appcore.ResolvePolicies(rows, school, []appcore.Definition{ReviewMode, MinReviews, EditMinutes, LowScoreFoldThreshold})
	if err != nil {
		return Settings{}, err
	}
	mode, _ := appcore.PolicyValue(snapshot, ReviewMode)
	minCount, _ := appcore.PolicyValue(snapshot, MinReviews)
	minutes, _ := appcore.PolicyValue(snapshot, EditMinutes)
	fold, _ := appcore.PolicyValue(snapshot, LowScoreFoldThreshold)
	return Settings{LowScoreFoldThreshold: fold, Mode: mode, MinReviews: minCount, EditMinutes: minutes}, nil
}
