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

type Extension struct{}

func (*Extension) Capability() string { return "notifications" }

var (
	readRetention   = app.IntSpec("notifications.read_retention_days", false, 180, 1, 365)
	unreadRetention = app.IntSpec("notifications.unread_retention_days", false, 365, 1, 730)
	aggregation     = app.IntSpec("notifications.aggregation_seconds", false, 600, 0, 86400)
)

func (*Extension) RegisterPolicies(r *app.Registry) {
	r.Add(readRetention)
	r.Add(unreadRetention)
	r.Add(aggregation)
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

func lockOwner(ctx context.Context, q *sqlc.Queries, uid string, closureRequest bool) (bool, error) {
	row, err := q.LockNotificationOwner(ctx, uid)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil || (row.ClosureEffectiveAt.Valid && !row.ClosureEffectiveAt.Time.After(row.CheckedAt.Time)) {
		return false, err
	}
	// RequestClosure changes the status before River can see the job.
	// Only its own receipt is deliverable during the cooling-off period.
	return row.Status == "active" || (closureRequest && row.Status == "closing" && row.ClosureEffectiveAt.Valid), nil
}

type DeliverNotificationWorker struct {
	river.WorkerDefaults[app.NotificationJobArgs]
	pool *pgxpool.Pool
}

func (w *DeliverNotificationWorker) Work(ctx context.Context, job *river.Job[app.NotificationJobArgs]) error {
	return pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		if err := deliver(ctx, sqlc.New(tx), job.Args.NotificationEvent); err != nil {
			return err
		}
		_, err := river.JobCompleteTx[*riverpgxv5.Driver](ctx, tx, job)
		return err
	})
}

func deliver(ctx context.Context, q *sqlc.Queries, ev app.NotificationEvent) error {
	if err := ev.Normalize(); err != nil {
		return err
	}
	ok, err := lockOwner(ctx, q, ev.OwnerID, ev.TitleKey == "account.closure_requested")
	if err != nil || !ok {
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
			if err != nil || n != 0 {
				return err
			}
		}
	}
	params, err := json.Marshal(ev.Params)
	if err != nil {
		return err
	}
	return q.InsertNotification(ctx, sqlc.InsertNotificationParams{Uid: ev.OwnerID, Box: ev.Box, Kind: ev.Kind,
		SourceModule: ev.SourceModule, TargetKind: ev.TargetKind, Target: ev.TargetID, TitleKey: ev.TitleKey, ReasonCode: ev.ReasonCode, Params: params})
}

type expireNotifications struct{}

func (expireNotifications) Kind() string { return "expire_notifications" }

type ExpireNotificationsWorker struct {
	river.WorkerDefaults[expireNotifications]
	pool *pgxpool.Pool
}

func (w *ExpireNotificationsWorker) Work(ctx context.Context, _ *river.Job[expireNotifications]) error {
	q := sqlc.New(w.pool)
	for {
		p, err := policies(ctx, q)
		if err != nil {
			return err
		}
		n, err := q.ExpireNotifications(ctx, sqlc.ExpireNotificationsParams{ReadDays: p.read, UnreadDays: p.unread})
		if err != nil {
			return err
		}
		d, err := q.ExpireNotificationDedup(ctx, max(p.read, p.unread))
		if err != nil || n < 1000 && d < 1000 {
			return err
		}
	}
}
func (*Extension) RegisterWorkers(w *river.Workers, p *pgxpool.Pool) error {
	river.AddWorker(w, &DeliverNotificationWorker{pool: p})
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
	return q.DeleteNotificationDedup(ctx, uid)
}
