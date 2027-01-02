package notifications

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
)

type Extension struct{ Push app.PushGateway }

func (*Extension) Capability() string { return "notifications" }

var (
	readRetention   = app.Field("notifications.lifecycle", "read_days", app.IntSpec("notifications.read_retention_days", false, 180, 1, 365))
	unreadRetention = app.Field("notifications.lifecycle", "unread_days", app.IntSpec("notifications.unread_retention_days", false, 365, 1, 730))
	aggregation     = app.Field("notifications.lifecycle", "aggregation_seconds", app.IntSpec("notifications.aggregation_seconds", false, 600, 0, 86400))
)

func (*Extension) RegisterPolicies(r *app.Registry) {
	r.AddGroup(nil, readRetention, unreadRetention, aggregation)
}

type settings struct{ read, unread, seconds int32 }

// Resolve through the caller's connection, including inside the owner lock.
func policies(ctx context.Context, q *sqlc.Queries) (settings, error) {
	rows, err := q.Settings(ctx, "")
	if err != nil {
		return settings{}, err
	}
	values, err := app.ResolvePolicies(rows, "", []app.Definition{readRetention, unreadRetention, aggregation})
	if err != nil {
		return settings{}, err
	}
	read, _ := app.PolicyValue(values, readRetention)
	unread, _ := app.PolicyValue(values, unreadRetention)
	seconds, _ := app.PolicyValue(values, aggregation)
	return settings{int32(read), int32(unread), int32(seconds)}, nil
}

// Lock the account through the write or replay, serializing with closure finalization.
func lockOwner(ctx context.Context, q *sqlc.Queries, uid string) (string, error) {
	row, err := q.LockNotificationOwner(ctx, uid)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if row.Status == "active" || (row.Status == "closing" && row.ClosureEffectiveAt.Valid && row.ClosureEffectiveAt.Time.After(row.CheckedAt.Time)) {
		return row.Status, nil
	}
	return "", nil
}

type DeliverNotificationWorker struct {
	river.WorkerDefaults[app.NotificationJobArgs]
	pool *pgxpool.Pool
	push app.PushGateway
}

func (w *DeliverNotificationWorker) Work(ctx context.Context, job *river.Job[app.NotificationJobArgs]) error {
	return pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		if err := deliver(ctx, tx, job.Args.NotificationEvent, w.push); err != nil {
			return err
		}
		_, err := river.JobCompleteTx[*riverpgxv5.Driver](ctx, tx, job)
		return err
	})
}

func deliver(ctx context.Context, tx pgx.Tx, ev app.NotificationEvent, push app.PushGateway) error {
	q := sqlc.New(tx)
	if err := ev.Normalize(); err != nil {
		return err
	}
	status, err := lockOwner(ctx, q, ev.OwnerID)
	// A closing account can still manage its inbox but receives only the closure receipt.
	if err != nil || status == "" || (status == "closing" && ev.TitleKey != "account.closure_requested") {
		return err
	}
	if ev.Kind == "interaction" {
		p, err := preferences(ctx, q, ev.OwnerID)
		if err != nil {
			return err
		}
		if ev.TitleKey == "interaction.like" && !p.LikeEnabled || ev.TitleKey == "interaction.reply" && !p.ReplyEnabled {
			return nil
		}
	}
	if ev.DedupKey != "" {
		_, err = q.ClaimNotification(ctx, sqlc.ClaimNotificationParams{Uid: ev.OwnerID, DedupKey: ev.DedupKey})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
	}
	if ev.Kind == "interaction" {
		p, err := policies(ctx, q)
		if err != nil {
			return err
		}
		if p.seconds > 0 {
			n, err := q.AggregateNotification(ctx, sqlc.AggregateNotificationParams{Uid: ev.OwnerID, SourceModule: ev.SourceModule,
				TargetKind: ev.TargetKind, Target: ev.TargetID, TitleKey: ev.TitleKey, Seconds: p.seconds})
			if err != nil {
				return err
			}
			if n != 0 {
				return app.DispatchPushTx(ctx, tx, push, ev.OwnerID)
			}
		}
	}
	params, err := json.Marshal(ev.Params)
	if err != nil {
		return err
	}
	err = q.InsertNotification(ctx, sqlc.InsertNotificationParams{Uid: ev.OwnerID, Box: ev.Box, Kind: ev.Kind,
		SourceModule: ev.SourceModule, TargetKind: ev.TargetKind, Target: ev.TargetID, TitleKey: ev.TitleKey, ReasonCode: ev.ReasonCode, Params: params})
	if err != nil || status != "active" {
		return err
	}
	return app.DispatchPushTx(ctx, tx, push, ev.OwnerID)
}

type expireNotifications struct{}

func (expireNotifications) Kind() string { return "expire_notifications" }

type ExpireNotificationsWorker struct {
	river.WorkerDefaults[expireNotifications]
	pool *pgxpool.Pool
}

func (w *ExpireNotificationsWorker) Work(ctx context.Context, _ *river.Job[expireNotifications]) error {
	q := sqlc.New(w.pool)
	p, err := policies(ctx, q)
	if err != nil {
		return err
	}
	for _, batch := range []struct {
		expire func(context.Context, int32) (int64, error)
		days   int32
	}{
		{q.ExpireReadNotifications, p.read},
		{q.ExpireUnreadNotifications, p.unread},
	} {
		if err := app.PurgeBatches(ctx, func(ctx context.Context) (int64, error) { return batch.expire(ctx, batch.days) }); err != nil {
			return err
		}
	}
	return drainDedup(ctx, q, q.ExpiredNotificationKeys, max(p.read, p.unread))
}

// A single ordered batch per round trip keeps account closure and retention
// deletes in the same primary-key order without granting UPDATE on dedup.
func drainDedup[T any](ctx context.Context, q *sqlc.Queries, selectKeys func(context.Context, T) ([]sqlc.CoreNotificationDedup, error), arg T) error {
	for {
		keys, err := selectKeys(ctx, arg)
		if err != nil || len(keys) == 0 {
			return err
		}
		batch := make([]sqlc.DeleteNotificationDedupParams, len(keys))
		for i, k := range keys {
			batch[i] = sqlc.DeleteNotificationDedupParams(k)
		}
		if err = q.DeleteNotificationDedup(ctx, batch).Close(); err != nil || len(keys) < 1000 {
			return err
		}
	}
}

func (e *Extension) RegisterWorkers(w *river.Workers, p *pgxpool.Pool) error {
	river.AddWorker(w, &DeliverNotificationWorker{pool: p, push: e.Push})
	river.AddWorker(w, &ExpireNotificationsWorker{pool: p})
	return nil
}
func (*Extension) PeriodicJobs() ([]*river.PeriodicJob, map[string]river.QueueConfig) {
	job := river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) {
		return expireNotifications{}, &river.InsertOpts{Queue: "notifications"}
	}, nil)
	return []*river.PeriodicJob{job}, map[string]river.QueueConfig{"notifications": {MaxWorkers: 2}}
}
func (*Extension) CloseAccount(ctx context.Context, tx pgx.Tx, uid string) error {
	q := sqlc.New(tx)
	if err := q.DeleteOwnerNotifications(ctx, uid); err != nil {
		return err
	}
	if err := q.DeleteNotificationPreferences(ctx, uid); err != nil {
		return err
	}
	return drainDedup(ctx, q, q.OwnerNotificationKeys, uid)
}
