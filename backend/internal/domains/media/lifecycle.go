package media

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/storage"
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
	delays := [...]time.Duration{100 * time.Millisecond, 200 * time.Millisecond, 500 * time.Millisecond, time.Second, 2 * time.Second}
	attempt := 0
	var waitingSince time.Time
	defer func() {
		if owned != "" && u.State != "ready" {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			_, _ = p.Exec(cleanup, "UPDATE core.media_blobs SET state='deleting',updated_at=now()-interval '11 minutes' WHERE id=$1 AND state='uploading'", owned)
		}
	}()
	for {
		var id, key string
		// Publish the result only after both the asset and the upload commit.
		next := *u
		err := pgx.BeginFunc(ctx, p, func(tx pgx.Tx) error {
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
			owned = id
			if err = e.Storage.Put(ctx, key, f); err != nil {
				return err
			}
		} else {
			if waitingSince.IsZero() {
				waitingSince = time.Now()
			}
			if time.Since(waitingSince) >= time.Minute {
				return context.DeadlineExceeded
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(delays[attempt]):
				attempt = min(attempt+1, len(delays)-1)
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
	return Release(ctx, tx, uid, "")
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

// Different owners can release overlapping sets of blobs in the same batch.
const decrementRefs = `, counts AS (SELECT blob_id,count(*) n FROM released GROUP BY blob_id),
 locked AS MATERIALIZED (
 SELECT c.blob_id,c.n FROM counts c JOIN core.media_blobs b ON b.id=c.blob_id
 ORDER BY c.blob_id FOR UPDATE OF b)
 UPDATE core.media_blobs b SET ref_count=ref_count-locked.n,updated_at=now() FROM locked WHERE b.id=locked.blob_id`

// Release removes unreferenced assets for the supplied module targets.
// At closure the content hooks have already detached images and draft files.
// Release those assets and staging uploads together, preserving all live references.
func Release(ctx context.Context, tx pgx.Tx, uid, module string, targets ...string) error {
	_, err := tx.Exec(ctx, `WITH released AS (UPDATE core.media_assets a SET state='deleted',updated_at=now()
 WHERE a.owner_id=$1 AND (
   ($2='' AND (a.state='staging' OR (a.state='active' AND a.module IN ('community','resources'))))
   OR (a.state='active' AND a.module=$2 AND a.target_id=ANY($3::uuid[])))
 AND NOT EXISTS (SELECT FROM core.resource_files f WHERE f.media_asset_id=a.id)
 AND NOT EXISTS (SELECT FROM core.community_post_images i WHERE i.media_asset_id=a.id)
 RETURNING blob_id)`+decrementRefs, uid, module, targets)
	return err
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
	for {
		// The batch may contain many assets for one blob. Drain until no references changed.
		tag, err := p.Exec(ctx, `WITH candidates AS (
 SELECT id FROM core.media_assets a WHERE state='staging' AND created_at<now()-interval '24 hours'
 AND NOT EXISTS (SELECT FROM core.resource_files f WHERE f.media_asset_id=a.id)
 AND NOT EXISTS (SELECT FROM core.community_post_images i WHERE i.media_asset_id=a.id)
 ORDER BY created_at,id LIMIT 200 FOR UPDATE SKIP LOCKED),
 released AS (UPDATE core.media_assets SET state='deleted',updated_at=now() WHERE id IN (SELECT id FROM candidates) RETURNING blob_id)`+decrementRefs)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
	}
}
func (e *Extension) gc(ctx context.Context, p *pgxpool.Pool) error {
	for {
		var id, key string
		// One autocommitted claim per object. Scan releases the connection before remote I/O.
		err := p.QueryRow(ctx, `UPDATE core.media_blobs SET state='deleting',updated_at=now() WHERE id=(
 SELECT b.id FROM core.media_blobs b WHERE b.storage_driver=$1 AND b.ref_count=0 AND
 (b.state='ready' OR (b.state='deleting' AND b.updated_at<now()-interval '10 minutes') OR (b.state='uploading' AND b.updated_at<now()-interval '2 hours'))
 AND NOT EXISTS (SELECT FROM core.media_assets a WHERE a.blob_id=b.id AND a.state<>'deleted') LIMIT 1 FOR UPDATE SKIP LOCKED) RETURNING id::text,object_key`, e.Storage.Kind()).Scan(&id, &key)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err = e.Storage.Delete(ctx, key); err != nil && !errors.Is(err, storage.ErrNotFound) {
			return err
		}
		if _, err = p.Exec(ctx, "UPDATE core.media_blobs SET state='deleted',updated_at=now() WHERE id=$1 AND state='deleting'", id); err != nil {
			return err
		}
	}
}
