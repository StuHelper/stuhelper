package appcore

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"
	"go.uber.org/fx"
)

type expireReplays struct{}

func (expireReplays) Kind() string { return "expire_replays" }

type reaper struct {
	river.WorkerDefaults[expireReplays]
	pool *pgxpool.Pool
}

func (w *reaper) Work(ctx context.Context, _ *river.Job[expireReplays]) error {
	return PurgeBatches(ctx, sqlc.New(w.pool).ExpireReplays)
}

func PurgeBatches(ctx context.Context, purge func(context.Context) (int64, error)) error {
	for {
		n, err := purge(ctx)
		if err != nil || n < 1000 {
			return err
		}
	}
}

type expireSessions struct{}

func (expireSessions) Kind() string { return "expire_sessions" }

type sessionReaper struct {
	river.WorkerDefaults[expireSessions]
	pool *pgxpool.Pool
}

func (w *sessionReaper) Work(ctx context.Context, _ *river.Job[expireSessions]) error {
	if err := PurgeBatches(ctx, sqlc.New(w.pool).ExpireSessions); err != nil {
		return err
	}
	if err := PurgeBatches(ctx, sqlc.New(w.pool).ExpireRevoked); err != nil {
		return err
	}
	if err := PurgeBatches(ctx, sqlc.New(w.pool).ExpirePushRegistrations); err != nil {
		return err
	}
	q := sqlc.New(w.pool)
	for _, purge := range []func(context.Context) (int64, error){q.ExpireExchangeCodes, q.ExpireIntents, q.ExpireFences, q.ExpireSessionGrants} {
		if err := PurgeBatches(ctx, purge); err != nil {
			return err
		}
	}
	return nil
}

type jobErrors struct{}

func (jobErrors) HandleError(ctx context.Context, j *rivertype.JobRow, err error) *river.ErrorHandlerResult {
	attrs := append(diagnosticAttrs(err), slog.String("kind", j.Kind), slog.Int("attempt", j.Attempt))
	slog.LogAttrs(ctx, slog.LevelError, "job failed", attrs...)
	return nil
}
func (jobErrors) HandlePanic(ctx context.Context, j *rivertype.JobRow, v any, _ string) *river.ErrorHandlerResult {
	slog.ErrorContext(ctx, "job panic", "kind", j.Kind, "attempt", j.Attempt, "cause_type", fmt.Sprintf("%T", v))
	return nil
}

type finalizeClosures struct{}

func (finalizeClosures) Kind() string { return "finalize_account_closures" }

type closureFinalizer struct {
	river.WorkerDefaults[finalizeClosures]
	extensions []Extension
	pool       *pgxpool.Pool
}

func (w *closureFinalizer) Work(ctx context.Context, _ *river.Job[finalizeClosures]) error {
	_, _, err := runExpiredClosures(ctx, w.pool, w.extensions)
	return err
}

func (a *API) FinalizeExpiredClosures(ctx context.Context) (int, error) {
	return FinalizeExpiredClosures(ctx, a.Pool(), a.extensions...)
}

func FinalizeExpiredClosures(ctx context.Context, pool *pgxpool.Pool, ext ...Extension) (int, error) {
	total, blocked, err := runExpiredClosures(ctx, pool, ext)
	return total, errors.Join(blocked, err)
}

func runExpiredClosures(ctx context.Context, pool *pgxpool.Pool, ext []Extension) (total int, blocked, err error) {
	var blockers, failures []error
	cursor := "00000000-0000-0000-0000-000000000000"
	for {
		ids, err := sqlc.New(pool).ExpiredClosures(ctx, cursor)
		if err != nil || len(ids) == 0 {
			return total, errors.Join(blockers...), errors.Join(append(failures, err)...)
		}
		for _, uid := range ids {
			cursor = uid
			finalized, blocker, err := finalizeClosure(ctx, pool, ext, uid, nil)
			if err != nil {
				if ctx.Err() != nil {
					return total, errors.Join(blockers...), ctx.Err()
				}
				failures = append(failures, err)
				attrs := append(diagnosticAttrs(err), slog.String("user_id", uid))
				slog.LogAttrs(ctx, slog.LevelError, "account closure finalization failed", attrs...)
			} else if blocker != nil {
				blockers = append(blockers, blocker)
				slog.WarnContext(ctx, "account closure blocked pending administrator review", "user_id", uid)
			} else if finalized {
				total++
			}
		}
	}
}

func (a *API) jobs(p *pgxpool.Pool) (*river.Client[pgx.Tx], error) {
	workers := river.NewWorkers()
	river.AddWorker(workers, &sessionReaper{pool: p})
	river.AddWorker(workers, &reaper{pool: p})
	river.AddWorker(workers, &closureFinalizer{pool: p, extensions: a.extensions})
	for _, e := range a.extensions {
		if reg, ok := e.(WorkerRegistrar); ok {
			if err := reg.RegisterWorkers(workers, p); err != nil {
				return nil, err
			}
		}
	}
	cfg := &river.Config{
		ErrorHandler: jobErrors{}, Schema: "platform", Workers: workers, Queues: map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 2}},
		PeriodicJobs: []*river.PeriodicJob{
			river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) { return expireSessions{}, nil }, nil),
			river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) { return expireReplays{}, nil }, nil),
			river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) {
				// Deduplicate outstanding jobs even across hourly boundaries.
				return finalizeClosures{}, &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByState: []rivertype.JobState{
					rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
					rivertype.JobStateRetryable, rivertype.JobStateScheduled,
				}}}
			}, nil),
		},
	}
	for _, e := range a.extensions {
		if r, ok := e.(PeriodicJobRegistrar); ok {
			jobs, queues := r.PeriodicJobs()
			cfg.PeriodicJobs = append(cfg.PeriodicJobs, jobs...)
			for name, q := range queues {
				if _, dup := cfg.Queues[name]; dup {
					return nil, fmt.Errorf("duplicate queue %s", name)
				}
				cfg.Queues[name] = q
			}
		}
	}
	return river.NewClient(riverpgxv5.New(p), cfg)
}

func startJobs(lc fx.Lifecycle, a *API) {
	lc.Append(fx.Hook{OnStart: func(context.Context) error { return a.River().Start(context.Background()) }, OnStop: a.River().Stop})
}
