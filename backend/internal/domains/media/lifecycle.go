package media

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

func (e *Extension) complete(ctx context.Context, p *pgxpool.Pool, u *Upload, f *os.File, uid, purpose string) error {
	// A crashed uploader must not keep a subsequent request open until hourly recovery.
	ctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	driver := e.Storage.Kind()
	var owned string
	var wait *blobWait
	defer func() {
		if wait != nil {
			wait.close()
		}
	}()
	defer func() {
		if owned != "" && u.State != "ready" {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			_, _ = p.Exec(cleanup, `WITH abandoned AS (
 UPDATE core.media_blobs SET state='deleting',updated_at=now()-interval '11 minutes' WHERE id=$1 AND state='uploading'
 RETURNING storage_driver,sha256)
 SELECT pg_notify('stuhelper_media_blob',storage_driver||':'||sha256) FROM abandoned`, owned)
		}
	}()
	for {
		var id, key string
		// Publish the result only after both the asset and the upload commit.
		next := *u
		attemptCtx := ctx
		if wait != nil {
			attemptCtx = wait.ctx
		}
		err := pgx.BeginFunc(attemptCtx, p, func(tx pgx.Tx) error {
			ctx := attemptCtx
			if err := app.LockUserInTx(ctx, tx, uid, app.UserActiveOnly); err != nil {
				return err
			}
			var state string
			err := tx.QueryRow(ctx, `SELECT id::text,state FROM core.media_blobs WHERE storage_driver=$1 AND sha256=$2 AND state IN ('ready','uploading') FOR UPDATE`, driver, u.SHA).Scan(&id, &state)
			if errors.Is(err, pgx.ErrNoRows) {
				return tx.QueryRow(ctx, `WITH b AS (SELECT uuidv7() AS id) INSERT INTO core.media_blobs(id,storage_driver,object_key,sha256,size_bytes,mime_type,state)
 SELECT id,$1,'blobs/'||left($2,2)||'/'||id::text,$2,$3,$4,'uploading' FROM b ON CONFLICT DO NOTHING RETURNING id::text,object_key`, driver, u.SHA, u.Size, u.MIME).Scan(&id, &key)
			}
			if err != nil {
				return err
			}
			if state == "uploading" && owned != id {
				return nil
			}
			if err = attach(ctx, tx, &next, uid, purpose, id); err != nil {
				return err
			}
			return tx.QueryRow(ctx, `UPDATE core.media_uploads SET state='ready',uploaded_bytes=declared_size,expected_sha256=$2,detected_mime=$3,blob_id=$4,asset_id=$5,updated_at=now() WHERE id=$1 AND state='completing' RETURNING id::text`, u.ID, u.SHA, u.MIME, id, next.Asset).Scan(&next.ID)
		})
		if errors.Is(err, pgx.ErrNoRows) && key == "" && id == "" {
			continue
		}
		if err != nil {
			return err
		}
		if next.State == "ready" {
			*u = next
			return nil
		}
		if key != "" {
			if wait != nil {
				wait.close()
				wait = nil
			}
			owned = id
			if err = e.Storage.Put(ctx, key, f); err != nil {
				return err
			}
		} else {
			if wait == nil {
				wait, err = e.hub.subscribe(ctx, p, driver+":"+u.SHA)
				if err != nil {
					return err
				}
			}
			// The readiness signal forces an immediate recheck after LISTEN
			// commits, closing the gap since our first SELECT.
			select {
			case <-wait.ctx.Done():
				return wait.ctx.Err()
			case <-wait.done:
				return context.Canceled
			case <-wait.wake:
			}
		}
	}
}
func (e *Extension) clean(ctx context.Context, p *pgxpool.Pool, key string) error {
	if err := os.Remove(filepath.Join(e.Storage.Staging(), key)); err == nil || errors.Is(err, os.ErrNotExist) {
		_, err = p.Exec(ctx, "UPDATE core.media_uploads SET cleaned=true WHERE staging_key=$1 AND state IN ('aborted','expired','ready')", key)
		return err
	} else {
		return err
	}
}
func (*Extension) CloseAccount(ctx context.Context, tx pgx.Tx, uid string) error {
	if _, err := tx.Exec(ctx, "UPDATE core.media_uploads SET state='aborted',updated_at=now() WHERE owner_id=$1 AND state IN ('open','completing')", uid); err != nil {
		return err
	}
	return attachment.Release(ctx, tx, uid, "")
}

// The hourly expiry job also picks up aborted uploads if the process stops after commit.
func (e *Extension) AfterClosure(ctx context.Context, p *pgxpool.Pool, uid string) error {
	rows, err := p.Query(ctx, "SELECT staging_key FROM core.media_uploads WHERE owner_id=$1 AND state='aborted' AND NOT cleaned", uid)
	if err != nil {
		return err
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, k := range keys {
		if err = e.clean(ctx, p, k); err != nil {
			return err
		}
	}
	return nil
}

type expire struct{}

func (expire) Kind() string { return "expire_media_uploads" }

type gc struct{}

func (gc) Kind() string { return "gc_orphan_media_blobs" }

type worker[T river.JobArgs] struct {
	river.WorkerDefaults[T]
	run func(context.Context) error
}

func (w *worker[T]) Work(ctx context.Context, _ *river.Job[T]) error { return w.run(ctx) }
func (e *Extension) RegisterWorkers(w *river.Workers, p *pgxpool.Pool) error {
	river.AddWorker(w, &worker[expire]{run: func(ctx context.Context) error { return e.expire(ctx, p) }})
	river.AddWorker(w, &worker[gc]{run: func(ctx context.Context) error { return e.gc(ctx, p) }})
	return nil
}
func (*Extension) PeriodicJobs() ([]*river.PeriodicJob, map[string]river.QueueConfig) {
	var jobs []*river.PeriodicJob
	for _, args := range []river.JobArgs{expire{}, gc{}} {
		jobs = append(jobs, river.NewPeriodicJob(river.PeriodicInterval(time.Hour), func() (river.JobArgs, *river.InsertOpts) { return args, &river.InsertOpts{Queue: "media"} }, nil))
	}
	return jobs, map[string]river.QueueConfig{"media": {MaxWorkers: 2}}
}
func (e *Extension) expire(ctx context.Context, p *pgxpool.Pool) error {
	if err := e.Storage.CleanTemps(ctx); err != nil {
		return err
	}
	if err := app.PurgeBatches(ctx, p, `DELETE FROM core.media_uploads WHERE ctid=ANY(ARRAY(
 SELECT ctid FROM core.media_uploads WHERE cleaned AND updated_at<now()-interval '1 day' ORDER BY updated_at LIMIT 1000 FOR UPDATE SKIP LOCKED))`); err != nil {
		return err
	}
	for {
		rows, err := p.Query(ctx, `WITH candidates AS (SELECT id FROM core.media_uploads WHERE NOT cleaned AND
 (state IN ('expired','aborted','ready') OR (state='open' AND expires_at<=now()) OR (state='completing' AND updated_at<now()-interval '2 hours')) LIMIT 200 FOR UPDATE SKIP LOCKED)
 UPDATE core.media_uploads SET state=CASE WHEN state IN ('open','completing') THEN 'expired' ELSE state END,updated_at=now() WHERE id IN (SELECT id FROM candidates) RETURNING staging_key`)
		if err != nil {
			return err
		}
		keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, key := range keys {
			if err = e.clean(ctx, p, key); err != nil {
				return err
			}
		}
		if len(keys) < 200 {
			break
		}
	}
	return attachment.ExpireStaging(ctx, p)
}
func (e *Extension) gc(ctx context.Context, p *pgxpool.Pool) error {
	for {
		var id, key string
		// One autocommitted claim per object. Scan releases the connection before remote I/O.
		err := p.QueryRow(ctx, `UPDATE core.media_blobs SET state='deleting',updated_at=now() WHERE id=(
 SELECT b.id FROM core.media_blobs b WHERE b.storage_driver=$1 AND b.ref_count=0 AND
 (b.state='ready' OR (b.state='deleting' AND b.updated_at<now()-interval '10 minutes') OR (b.state='uploading' AND b.updated_at<now()-interval '2 hours'))
 AND NOT EXISTS (SELECT FROM core.media_assets a WHERE a.blob_id=b.id AND a.state<>'deleted') LIMIT 1 FOR UPDATE SKIP LOCKED) RETURNING id::text,object_key,
 CASE WHEN old.state='uploading' THEN pg_notify('stuhelper_media_blob',storage_driver||':'||sha256) END`, e.Storage.Kind()).Scan(&id, &key, nil)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err = e.Storage.Delete(ctx, key); err != nil && !errors.Is(err, objectstore.ErrNotFound) {
			return err
		}
		if _, err = p.Exec(ctx, "UPDATE core.media_blobs SET state='deleted',updated_at=now() WHERE id=$1 AND state='deleting'", id); err != nil {
			return err
		}
	}
}
