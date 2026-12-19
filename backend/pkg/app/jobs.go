package app

import (
	"context"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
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

type finalizeClosures struct{}

func (finalizeClosures) Kind() string { return "finalize_account_closures" }

type closureFinalizer struct {
	river.WorkerDefaults[finalizeClosures]
	pool *pgxpool.Pool
}

func (w *closureFinalizer) Work(ctx context.Context, _ *river.Job[finalizeClosures]) error {
	_, err := finalizeExpiredClosures(ctx, w.pool)
	return err
}

func finalizeExpiredClosures(ctx context.Context, pool *pgxpool.Pool) (int, error) {
	total := 0
	for {
		processed := 0
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			ids, err := q.ExpiredClosures(ctx, 50)
			if err != nil || len(ids) == 0 {
				return err
			}
			for _, uid := range ids {
				if err = q.DeleteUserIdentities(ctx, uid); err != nil {
					return err
				}
				if err = q.RevokeUserSessions(ctx, uid); err != nil {
					return err
				}
				n, err := q.FinalizeClosure(ctx, uid)
				if err != nil {
					return err
				}
				if n == 1 {
					if err = insertAudit(ctx, tx, uid, auditEvent{
						action: "account.closure.finalized",
						kind:   "user",
						target: uid,
						reason: "cooling period elapsed",
						scope:  globalScope,
						after:  map[string]any{"status": "disabled"},
					}); err != nil {
						return err
					}
					processed++
				}
			}
			return nil
		})
		if err != nil {
			return total, err
		}
		total += processed
		if processed == 0 {
			return total, nil
		}
	}
}

func (b *Builder) jobs(p *pgxpool.Pool) (*river.Client[pgx.Tx], error) {
	workers := river.NewWorkers()
	river.AddWorker(workers, &reaper{pool: p})
	river.AddWorker(workers, &closureFinalizer{pool: p})
	for _, e := range b.extensions {
		if reg, ok := e.(WorkerRegistrar); ok {
			if err := reg.RegisterWorkers(workers, p); err != nil {
				return nil, err
			}
		}
	}
	return river.NewClient(riverpgxv5.New(p), &river.Config{
		Schema: "platform", Workers: workers, Queues: map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 2}},
		PeriodicJobs: []*river.PeriodicJob{
			river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) { return expireReplays{}, nil }, nil),
			river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) { return finalizeClosures{}, nil }, nil),
		},
	})
}

func startJobs(lc fx.Lifecycle, a *API) {
	lc.Append(fx.Hook{OnStart: func(context.Context) error { return a.River().Start(context.Background()) }, OnStop: a.River().Stop})
}
