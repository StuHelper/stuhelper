package app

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
	cursor := "00000000-0000-0000-0000-000000000000"
	for {
		ids, err := sqlc.New(pool).ExpiredClosures(ctx, cursor)
		if err != nil || len(ids) == 0 {
			return total, err
		}
		for _, uid := range ids {
			cursor = uid
			var finalized bool
			err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
				if err := guardClosure(ctx, tx, uid); err != nil {
					return err
				}
				q := sqlc.New(tx)
				n, err := q.FinalizeClosure(ctx, uid)
				if err != nil || n == 0 {
					return err
				}
				if err = q.DeleteUserIdentities(ctx, uid); err != nil {
					return err
				}
				if err = q.RevokeUserSessions(ctx, uid); err != nil {
					return err
				}
				if _, err = tx.Exec(ctx, "DELETE FROM platform.role_bindings WHERE user_id=$1", uid); err != nil {
					return err
				}
				if _, err = tx.Exec(ctx, "DELETE FROM core.review_drafts WHERE author_id=$1", uid); err != nil {
					return err
				}
				finalized = true
				return insertAudit(ctx, tx, uid, auditEvent{
					action: "account.closure.finalized", kind: "user", target: uid,
					reason: "cooling period elapsed", scope: globalScope,
					after: map[string]any{"status": "disabled"},
				})
			})
			if err != nil {
				if ctx.Err() != nil {
					return total, ctx.Err()
				}
				var state string
				var dbError interface{ SQLState() string }
				if errors.As(err, &dbError) {
					state = dbError.SQLState()
				}
				slog.ErrorContext(ctx, "account closure finalization failed", "user_id", uid, "cause_type", fmt.Sprintf("%T", err), "sqlstate", state)
			} else if finalized {
				total++
			}
		}
	}
}

type expireReviewDrafts struct{}

func (expireReviewDrafts) Kind() string { return "expire_review_drafts" }

type draftReaper struct {
	river.WorkerDefaults[expireReviewDrafts]
	pool *pgxpool.Pool
}

func (w *draftReaper) Work(ctx context.Context, _ *river.Job[expireReviewDrafts]) error {
	for {
		tag, err := w.pool.Exec(ctx, `DELETE FROM core.review_drafts WHERE id IN (
 SELECT id FROM core.review_drafts WHERE expires_at<=now() ORDER BY expires_at LIMIT 200 FOR UPDATE SKIP LOCKED)`)
		if err != nil || tag.RowsAffected() < 200 {
			return err
		}
	}
}

func (b *Builder) jobs(p *pgxpool.Pool) (*river.Client[pgx.Tx], error) {
	workers := river.NewWorkers()
	river.AddWorker(workers, &draftReaper{pool: p})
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
			river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) { return expireReviewDrafts{}, nil }, nil),
			river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) { return expireReplays{}, nil }, nil),
			river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) { return finalizeClosures{}, nil }, nil),
		},
	})
}

func startJobs(lc fx.Lifecycle, a *API) {
	lc.Append(fx.Hook{OnStart: func(context.Context) error { return a.River().Start(context.Background()) }, OnStop: a.River().Stop})
}
