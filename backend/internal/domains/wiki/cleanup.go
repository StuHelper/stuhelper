package wiki

import (
	"context"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

type orphanImages struct {
	Pages []string `json:"pages"`
}

func (orphanImages) Kind() string { return "wiki_orphan_image_cleanup" }

type expireWiki struct{}

func (expireWiki) Kind() string { return "wiki_expire_private_content" }

type orphanWorker struct {
	river.WorkerDefaults[orphanImages]
	pool *pgxpool.Pool
}
type expiryWorker struct {
	river.WorkerDefaults[expireWiki]
	*Extension
	pool *pgxpool.Pool
}

func (e *Extension) RegisterWorkers(w *river.Workers, pool *pgxpool.Pool) error {
	if err := river.AddWorkerSafely(w, &orphanWorker{pool: pool}); err != nil {
		return err
	}
	return river.AddWorkerSafely(w, &expiryWorker{Extension: e, pool: pool})
}
func (*Extension) PeriodicJobs() ([]*river.PeriodicJob, map[string]river.QueueConfig) {
	return []*river.PeriodicJob{river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) { return expireWiki{}, nil }, nil)}, nil
}
func (e *Extension) enqueueCleanup(ctx context.Context, tx pgx.Tx, pages []string) error {
	for len(pages) > 0 {
		n := min(len(pages), 100)
		if _, err := e.api.River().InsertTx(ctx, tx, orphanImages{pages[:n]}, nil); err != nil {
			return err
		}
		pages = pages[n:]
	}
	return nil
}
func (w *orphanWorker) Work(ctx context.Context, j *river.Job[orphanImages]) error {
	if app.MediaGCPaused(ctx, (orphanImages{}).Kind()) {
		return nil
	}
	return pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		pages := j.Args.Pages
		if len(pages) == 0 {
			return nil
		}
		// Every relation writer holds this page lock. Use a new statement after
		// waiting so an image attached by a concurrent writer is never released.
		if err := q.LockWikiTargets(ctx, pages); err != nil {
			return err
		}
		assets, err := q.WikiOrphanAssets(ctx, pages)
		if err != nil || len(assets) == 0 {
			return err
		}
		if err = q.WikiRemoveOrphans(ctx, assets); err != nil {
			return err
		}
		return attachment.Release(ctx, tx, "", "wiki", pages...)
	})
}
func (w *expiryWorker) Work(ctx context.Context, _ *river.Job[expireWiki]) error {
	if app.MediaGCPaused(ctx, (expireWiki{}).Kind()) {
		return nil
	}
	for {
		var more bool
		err := pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			pages, err := q.WikiExpiredPages(ctx)
			if err != nil || len(pages) == 0 {
				return err
			}
			more = len(pages) == 100
			if err = q.WikiPurgeExpired(ctx, pages); err != nil {
				return err
			}
			if err = q.WikiDiscardShells(ctx, pages); err != nil {
				return err
			}
			return w.enqueueCleanup(ctx, tx, pages)
		})
		if err != nil {
			return err
		}
		if !more {
			break
		}
	}
	// Reconcile one independent batch even when no new proposal expired.
	// A permanently failed orphan job otherwise leaves no future trigger.
	pages, err := sqlc.New(w.pool).WikiOrphanPages(ctx)
	if err != nil || len(pages) == 0 {
		return err
	}
	return (&orphanWorker{pool: w.pool}).Work(ctx, &river.Job[orphanImages]{Args: orphanImages{Pages: pages}})
}

var _ app.ClosureCleaner = (*Extension)(nil)

func (e *Extension) CloseAccount(ctx context.Context, tx pgx.Tx, uid string) error {
	q := sqlc.New(tx)
	pages, err := q.WikiLockAccountPages(ctx, uid)
	if err != nil {
		return err
	}
	if err = q.WikiDeleteAccountContent(ctx, uid); err != nil {
		return err
	}
	tasks, err := q.WikiDeleteAccountSubmissions(ctx, uid)
	if err != nil {
		return err
	}
	if err = e.enqueueCleanup(ctx, tx, pages); err != nil {
		return err
	}
	return moderation.UpdateTasks(tx, func() error {
		return q.WikiCloseAccountTasks(ctx, sqlc.WikiCloseAccountTasksParams{Uid: uid, Tasks: tasks})
	})
}
