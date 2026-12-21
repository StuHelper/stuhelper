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
	return PurgeBatches(ctx, w.pool, ExpireReplaysSQL)
}

const ExpireReplaysSQL = `DELETE FROM platform.idempotency_replays WHERE ctid=ANY(ARRAY(
 SELECT ctid FROM platform.idempotency_replays WHERE expires_at<=now() ORDER BY expires_at LIMIT 1000 FOR UPDATE SKIP LOCKED))`
const ExpireSessionsSQL = `DELETE FROM identity.sessions WHERE ctid=ANY(ARRAY(
 SELECT ctid FROM identity.sessions WHERE expires_at<=now()-interval '7 days' ORDER BY expires_at LIMIT 1000 FOR UPDATE SKIP LOCKED))`
const expireRevokedSQL = `DELETE FROM identity.sessions WHERE ctid=ANY(ARRAY(
 SELECT ctid FROM identity.sessions WHERE revoked_at<=now()-interval '7 days' ORDER BY revoked_at LIMIT 1000 FOR UPDATE SKIP LOCKED))`

func PurgeBatches(ctx context.Context, p *pgxpool.Pool, query string) error {
	for {
		tag, err := p.Exec(ctx, query)
		if err != nil || tag.RowsAffected() < 1000 {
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
	if err := PurgeBatches(ctx, w.pool, ExpireSessionsSQL); err != nil {
		return err
	}
	return PurgeBatches(ctx, w.pool, expireRevokedSQL)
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
	_, err := FinalizeExpiredClosures(ctx, w.pool, w.extensions...)
	return err
}

func FinalizeExpiredClosures(ctx context.Context, pool *pgxpool.Pool, ext ...Extension) (int, error) {
	var failures []error
	total := 0
	cursor := "00000000-0000-0000-0000-000000000000"
	for {
		ids, err := sqlc.New(pool).ExpiredClosures(ctx, cursor)
		if err != nil || len(ids) == 0 {
			return total, errors.Join(append(failures, err)...)
		}
		for _, uid := range ids {
			cursor = uid
			var finalized bool
			err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
				if err := GuardClosure(ctx, tx, uid); err != nil {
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
				for _, e := range ext {
					if c, ok := e.(ClosureCleaner); ok {
						if err = c.CloseAccount(ctx, tx, uid); err != nil {
							return err
						}
					}
				}
				finalized = true
				return InsertAudit(ctx, tx, uid, AuditEvent{
					Action: "account.closure.finalized", Kind: "user", Target: uid,
					Reason: "cooling period elapsed", Scope: GlobalScope,
					After: map[string]any{"status": "disabled"},
				})
			})
			if err != nil {
				if ctx.Err() != nil {
					return total, ctx.Err()
				}
				failures = append(failures, err)
				attrs := append(diagnosticAttrs(err), slog.String("user_id", uid))
				slog.LogAttrs(ctx, slog.LevelError, "account closure finalization failed", attrs...)
			} else if finalized {
				total++
				for _, e := range ext {
					if hook, ok := e.(ClosureFinalizer); ok {
						if cleanupErr := hook.AfterClosure(ctx, pool, uid); cleanupErr != nil {
							slog.ErrorContext(ctx, "deferred account cleanup failed", "module", e.Capability(), "cause_type", fmt.Sprintf("%T", cleanupErr))
						}
					}
				}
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

func (b *Builder) jobs(p *pgxpool.Pool) (*river.Client[pgx.Tx], error) {
	workers := river.NewWorkers()
	river.AddWorker(workers, &draftReaper{pool: p})
	river.AddWorker(workers, &sessionReaper{pool: p})
	river.AddWorker(workers, &reaper{pool: p})
	river.AddWorker(workers, &closureFinalizer{pool: p, extensions: b.extensions})
	for _, e := range b.extensions {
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
			river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) { return expireReviewDrafts{}, nil }, nil),
			river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) { return expireReplays{}, nil }, nil),
			river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) { return finalizeClosures{}, nil }, nil),
		},
	}
	for _, e := range b.extensions {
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
