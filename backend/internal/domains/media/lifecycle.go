package media

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

var errStorageWrite = errors.New("temporary object write failed")

func (e *Extension) complete(ctx context.Context, p *pgxpool.Pool, u *Upload, f *os.File, uid, purpose string) error {
	// A crashed uploader must not keep a subsequent request open until hourly recovery.
	ctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	driver := e.Storage.Kind()
	protectionClass := e.Storage.ProtectionClassFor(purpose)
	storedSize := u.Size
	if protectionClass == objectstore.ProtectionRestricted {
		var sizeErr error
		storedSize, sizeErr = objectstore.SHCEStoredSize(u.Size)
		if sizeErr != nil {
			return sizeErr
		}
	}
	var owned string
	var ownedEnv *objectstore.Envelope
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
			_ = sqlc.New(p).AbandonMediaBlob(cleanup, owned)
		}
	}()
	for {
		var id, key string
		// Publish the result only after the asset and any upload session commit.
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
			existing, err := sqlc.New(tx).LockMediaBlob(ctx, sqlc.LockMediaBlobParams{
				Driver:          driver,
				ProtectionClass: protectionClass,
				Sha:             u.SHA,
			})
			id, state = existing.ID, existing.State
			if errors.Is(err, pgx.ErrNoRows) {
				created, err := sqlc.New(tx).CreateMediaBlob(ctx, sqlc.CreateMediaBlobParams{
					Driver:          driver,
					Sha:             u.SHA,
					Size:            u.Size,
					ProtectionClass: protectionClass,
					StoredSize:      storedSize,
					Mime:            u.MIME,
				})
				id, key = created.ID, created.ObjectKey
				return err
			}
			if err != nil {
				return err
			}
			if state == "uploading" && owned != id {
				return nil
			}
			if owned == id && ownedEnv != nil {
				if err = sqlc.New(tx).InsertStorageEnvelope(ctx, sqlc.InsertStorageEnvelopeParams{
					BlobID:        id,
					FormatVersion: ownedEnv.FormatVersion,
					CipherSuite:   ownedEnv.CipherSuite,
					ChunkSize:     ownedEnv.ChunkSize,
					KeyID:         ownedEnv.KeyID,
					NoncePrefix:   ownedEnv.NoncePrefix[:],
					WrappedDek:    ownedEnv.WrappedDEK[:],
					HeaderSha256:  ownedEnv.HeaderSHA256,
				}); err != nil {
					return err
				}
				if _, err = sqlc.New(tx).UpsertPrimaryStorageReplica(ctx, id); err != nil {
					return err
				}
			}
			if err = attach(ctx, tx, &next, sqlc.CreateMediaAssetParams{Uid: uid, Purpose: purpose, SchoolID: u.schoolID, Blob: id}); err != nil {
				return err
			}
			// Direct imports have no resumable upload session to finalize.
			if u.ID != "" {
				next.ID, err = sqlc.New(tx).CompleteMediaUpload(ctx, sqlc.CompleteMediaUploadParams{
					Sha:   u.SHA,
					Mime:  u.MIME,
					Blob:  id,
					Asset: next.Asset,
					ID:    u.ID,
				})
				if err != nil {
					return err
				}
			}
			if owned == id && ownedEnv != nil {
				return e.Storage.EnqueueReplicateBlobTx(ctx, tx, id)
			}
			return nil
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
			if protectionClass == objectstore.ProtectionRestricted {
				if err = os.MkdirAll(e.Storage.Staging(), 0700); err != nil {
					return err
				}
				encFile, encErr := objectstore.CreateStagingTemp(e.Storage.Staging(), "enc-"+id+"-*")
				if encErr != nil {
					return encErr
				}
				encPath := encFile.Name()
				env, encErr := e.Storage.EncryptBlobToFile(f, encFile, id, u.Size, u.SHA)
				if encErr != nil {
					_ = encFile.Close()
					_ = os.Remove(encPath)
					return encErr
				}
				putErr := e.Storage.Put(ctx, key, encFile)
				_ = encFile.Close()
				_ = os.Remove(encPath)
				if putErr != nil {
					return errors.Join(errStorageWrite, putErr)
				}
				ownedEnv = &env
			} else if err = e.Storage.Put(ctx, key, f); err != nil {
				return errors.Join(errStorageWrite, err)
			}
		} else {
			if wait == nil {
				wait, err = e.hub.subscribe(ctx, p, driver+":"+protectionClass+":"+u.SHA)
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
		return sqlc.New(p).MarkUploadCleaned(ctx, key)
	} else {
		return err
	}
}
func (*Extension) CloseAccount(ctx context.Context, tx pgx.Tx, uid string) error {
	if err := sqlc.New(tx).AbortUserUploads(ctx, uid); err != nil {
		return err
	}
	return attachment.Release(ctx, tx, uid, "")
}

// The hourly expiry job also picks up aborted uploads if the process stops after commit.
func (e *Extension) AfterClosure(ctx context.Context, p *pgxpool.Pool, uid string) error {
	keys, err := sqlc.New(p).UserStagingKeys(ctx, uid)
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
	if app.MediaGCPaused(ctx, (expire{}).Kind()) {
		return nil
	}
	// Expire asset references independently of the filesystem. A stuck
	// staging key must not prevent unrelated blobs from becoming collectible.
	errs := []error{attachment.ExpireStaging(ctx, p), e.Storage.CleanTemps(ctx), app.PurgeBatches(ctx, sqlc.New(p).ExpireMediaUploads)}
	failed := map[string]bool{}
	for {
		keys, err := sqlc.New(p).ClaimStaleUploads(ctx)
		if err != nil {
			return errors.Join(append(errs, err)...)
		}
		progress := false
		for _, key := range keys {
			if failed[key] {
				continue
			}
			progress = true
			if err = e.clean(ctx, p, key); err != nil {
				failed[key] = true
				errs = append(errs, err)
			}
		}
		if len(keys) < 200 || !progress {
			break
		}
	}
	return errors.Join(errs...)
}
func (e *Extension) gc(ctx context.Context, p *pgxpool.Pool) error {
	if app.MediaGCPaused(ctx, (gc{}).Kind()) {
		return nil
	}
	if err := reapBodyPins(ctx, p); err != nil {
		return err
	}
	for _, sweep := range []func(context.Context) (int64, error){sqlc.New(p).ResumeReleasedAssets, sqlc.New(p).FinishSharedReleases} {
		for {
			n, err := sweep(ctx)
			if err != nil {
				return err
			}
			if n == 0 {
				break
			}
		}
	}
	for {
		var id, key string
		var locked bool
		// Recheck in a fresh READ COMMITTED snapshot after taking the blob lock.
		err := pgx.BeginTxFunc(ctx, p, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			candidate, err := q.LockUnusedBlob(ctx, e.Storage.Kind())
			if err != nil {
				return err
			}
			locked = true
			claim, err := q.ClaimUnusedBlob(ctx, sqlc.ClaimUnusedBlobParams{Driver: e.Storage.Kind(), Candidate: candidate})
			id, key = claim.ID, claim.ObjectKey
			return err
		})
		if errors.Is(err, pgx.ErrNoRows) {
			if locked {
				// Candidate became ineligible (e.g. concurrent hold or reference)
				// before recheck; continue sweeping remaining blobs.
				continue
			}
			return reapBodyPins(ctx, p)
		}
		if err != nil {
			return err
		}
		if err = e.Storage.DeleteBlob(ctx, p, id, e.Storage.Kind(), key); err != nil {
			return err
		}
		if err = sqlc.New(p).MarkBlobDeleted(ctx, id); err != nil {
			return err
		}
	}
}

func reapBodyPins(ctx context.Context, p *pgxpool.Pool) error {
	return pgx.BeginFunc(ctx, p, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		if _, err := q.LockHomepageQuota(ctx); err != nil {
			return err
		}
		if err := q.ExpireBodyPins(ctx, ""); err != nil {
			return err
		}
		return q.ReapBodyDigests(ctx, "")
	})
}
