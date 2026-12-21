package reviews

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

type expireReviewDrafts struct{}

func (expireReviewDrafts) Kind() string { return "expire_review_drafts" }

type draftReaper struct {
	river.WorkerDefaults[expireReviewDrafts]
	pool *pgxpool.Pool
}

func (w *draftReaper) Work(ctx context.Context, _ *river.Job[expireReviewDrafts]) error {
	return ReapDrafts(ctx, w.pool)
}
func ReapDrafts(ctx context.Context, pool *pgxpool.Pool) error {
	for {
		tag, err := pool.Exec(ctx, `DELETE FROM core.review_drafts WHERE id IN (
 SELECT id FROM core.review_drafts WHERE expires_at<=now() ORDER BY expires_at LIMIT 200 FOR UPDATE SKIP LOCKED)`)
		if err != nil || tag.RowsAffected() < 200 {
			return err
		}
	}
}

func (*Extension) RegisterWorkers(workers *river.Workers, p *pgxpool.Pool) error {
	return river.AddWorkerSafely(workers, &draftReaper{pool: p})
}
func (*Extension) PeriodicJobs() ([]*river.PeriodicJob, map[string]river.QueueConfig) {
	job := river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) { return expireReviewDrafts{}, nil }, nil)
	return []*river.PeriodicJob{job}, nil
}
