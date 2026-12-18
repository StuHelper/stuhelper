package app

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"go.uber.org/fx"
)

type expireReplays struct{}

func (expireReplays) Kind() string { return "expire_replays" }

type reaper struct {
	river.WorkerDefaults[expireReplays]
	pool *pgxpool.Pool
}

func (w *reaper) Work(ctx context.Context, _ *river.Job[expireReplays]) error {
	_, err := w.pool.Exec(ctx, "DELETE FROM platform.idempotency_replays WHERE expires_at <= now()")
	return err
}

func (b *Builder) jobs(p *pgxpool.Pool) (*river.Client[pgx.Tx], error) {
	workers := river.NewWorkers()
	river.AddWorker(workers, &reaper{pool: p})
	for _, e := range b.extensions {
		if reg, ok := e.(WorkerRegistrar); ok {
			if err := reg.RegisterWorkers(workers, p); err != nil {
				return nil, err
			}
		}
	}
	return river.NewClient(riverpgxv5.New(p), &river.Config{
		Schema: "platform", Workers: workers, Queues: map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 2}},
		PeriodicJobs: []*river.PeriodicJob{river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) { return expireReplays{}, nil }, nil)},
	})
}

func startJobs(lc fx.Lifecycle, a *API) {
	lc.Append(fx.Hook{OnStart: func(context.Context) error { return a.River().Start(context.Background()) }, OnStop: a.River().Stop})
}
