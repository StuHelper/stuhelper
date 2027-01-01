package community

import (
	"context"
	"slices"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

const removedImageRetention = 30 * 24 * time.Hour

type PruneCommunityImages struct{}

func (PruneCommunityImages) Kind() string { return "prune_community_images" }

type imageReaper struct {
	river.WorkerDefaults[PruneCommunityImages]
	pool *pgxpool.Pool
}

func (w *imageReaper) Work(ctx context.Context, _ *river.Job[PruneCommunityImages]) error {
	if app.MediaGCPaused(ctx, (PruneCommunityImages{}).Kind()) {
		return nil
	}
	const batchSize = 100
	for {
		var count int
		err := pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			ids, err := q.LockExpiredCommunityImages(ctx, sqlc.LockExpiredCommunityImagesParams{
				Retention: pgtype.Interval{Microseconds: removedImageRetention.Microseconds(), Valid: true},
				BatchSize: batchSize,
			})
			if err != nil || len(ids) == 0 {
				return err
			}
			count = len(ids)
			detached, err := q.DetachExpiredCommunityImages(ctx, ids)
			if err != nil || len(detached) == 0 {
				return err
			}
			slices.Sort(detached)
			return attachment.Release(ctx, tx, "", "community", slices.Compact(detached)...)
		})
		if err != nil || count < batchSize {
			return err
		}
	}
}
func (*Extension) RegisterWorkers(workers *river.Workers, pool *pgxpool.Pool) error {
	return river.AddWorkerSafely(workers, &imageReaper{pool: pool})
}
func (*Extension) PeriodicJobs() ([]*river.PeriodicJob, map[string]river.QueueConfig) {
	job := river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) {
		return PruneCommunityImages{}, &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByPeriod: time.Hour}}
	}, nil)
	return []*river.PeriodicJob{job}, nil
}
