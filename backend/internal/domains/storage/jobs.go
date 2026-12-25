package storage

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"math/big"
	"os"
	"slices"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

const storageQueue = "storage"

type ReplicateBlobArgs struct {
	BlobID string `json:"blob_id"`
}

func (ReplicateBlobArgs) Kind() string { return "storage_replicate_blob" }

type VerifyReplicasArgs struct{}

func (VerifyReplicasArgs) Kind() string { return "storage_verify_replicas" }

type DrainNodeArgs struct {
	NodeID string `json:"node_id,omitempty"`
}

func (DrainNodeArgs) Kind() string { return "storage_drain_node" }

type GCReplicasArgs struct {
	BlobID string `json:"blob_id,omitempty"`
}

func (GCReplicasArgs) Kind() string { return "storage_gc_replicas" }

type replicateWorker struct {
	river.WorkerDefaults[ReplicateBlobArgs]
	ext  *Extension
	pool *pgxpool.Pool
}

func (w *replicateWorker) Work(ctx context.Context, job *river.Job[ReplicateBlobArgs]) error {
	return w.ext.ReplicateBlob(ctx, w.pool, job.Args.BlobID)
}

type verifyWorker struct {
	river.WorkerDefaults[VerifyReplicasArgs]
	ext  *Extension
	pool *pgxpool.Pool
}

func (w *verifyWorker) Work(ctx context.Context, _ *river.Job[VerifyReplicasArgs]) error {
	return w.ext.VerifyReplicas(ctx, w.pool)
}

type drainWorker struct {
	river.WorkerDefaults[DrainNodeArgs]
	ext  *Extension
	pool *pgxpool.Pool
}

func (w *drainWorker) Work(ctx context.Context, job *river.Job[DrainNodeArgs]) error {
	return w.ext.DrainNode(ctx, w.pool, job.Args.NodeID)
}

type gcReplicasWorker struct {
	river.WorkerDefaults[GCReplicasArgs]
	ext  *Extension
	pool *pgxpool.Pool
}

func (w *gcReplicasWorker) Work(ctx context.Context, job *river.Job[GCReplicasArgs]) error {
	return w.ext.GCReplicas(ctx, w.pool, job.Args.BlobID)
}

func (e *Extension) RegisterWorkers(w *river.Workers, p *pgxpool.Pool) error {
	river.AddWorker(w, &replicateWorker{ext: e, pool: p})
	river.AddWorker(w, &verifyWorker{ext: e, pool: p})
	river.AddWorker(w, &drainWorker{ext: e, pool: p})
	river.AddWorker(w, &gcReplicasWorker{ext: e, pool: p})
	return nil
}

func (*Extension) PeriodicJobs() ([]*river.PeriodicJob, map[string]river.QueueConfig) {
	jobs := []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(6*time.Hour),
			func() (river.JobArgs, *river.InsertOpts) {
				return VerifyReplicasArgs{}, &river.InsertOpts{
					Queue:      storageQueue,
					UniqueOpts: river.UniqueOpts{ByPeriod: 6 * time.Hour},
				}
			},
			&river.PeriodicJobOpts{RunOnStart: false},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(15*time.Minute),
			func() (river.JobArgs, *river.InsertOpts) {
				return DrainNodeArgs{}, &river.InsertOpts{
					Queue:      storageQueue,
					UniqueOpts: river.UniqueOpts{ByPeriod: 15 * time.Minute},
				}
			},
			&river.PeriodicJobOpts{RunOnStart: false},
		),
		river.NewPeriodicJob(
			river.PeriodicInterval(time.Hour),
			func() (river.JobArgs, *river.InsertOpts) {
				return GCReplicasArgs{}, &river.InsertOpts{
					Queue:      storageQueue,
					UniqueOpts: river.UniqueOpts{ByPeriod: time.Hour},
				}
			},
			&river.PeriodicJobOpts{RunOnStart: false},
		),
	}
	return jobs, map[string]river.QueueConfig{storageQueue: {MaxWorkers: 2}}
}

// EnqueueReplicateBlobTx enqueues a storage_replicate_blob job inside tx when
// a StorageReplicaProvider is registered and managedReplicas > 0.
func (e *Extension) EnqueueReplicateBlobTx(ctx context.Context, tx pgx.Tx, blobID string) error {
	if e.managedReplicas <= 0 || e.replicaProvider() == nil || e.api == nil || e.api.River() == nil {
		return nil
	}
	_, err := e.api.River().InsertTx(ctx, tx, ReplicateBlobArgs{BlobID: blobID}, &river.InsertOpts{
		Queue:      storageQueue,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByPeriod: time.Minute},
	})
	return err
}

func (e *Extension) enqueueReplicateBestEffort(ctx context.Context, blobID string) {
	if e.managedReplicas <= 0 || e.replicaProvider() == nil || e.api == nil || e.api.River() == nil {
		return
	}
	_, _ = e.api.River().Insert(ctx, ReplicateBlobArgs{BlobID: blobID}, &river.InsertOpts{
		Queue:      storageQueue,
		UniqueOpts: river.UniqueOpts{ByArgs: true, ByPeriod: time.Minute},
	})
}

func (e *Extension) triggerNodeDrain(ctx context.Context, a *app.API, nodeID string) error {
	return pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		if _, err := sqlc.New(tx).MarkNodeReplicasDraining(ctx, nodeID); err != nil {
			return err
		}
		if a.River() == nil {
			return nil
		}
		_, err := a.River().InsertTx(ctx, tx, DrainNodeArgs{NodeID: nodeID}, &river.InsertOpts{
			Queue:      storageQueue,
			UniqueOpts: river.UniqueOpts{ByArgs: true, ByPeriod: time.Minute},
		})
		return err
	})
}

func sortWritableNodes(nodes []app.ReplicaNode, minFree int64, exclude map[string]bool) []app.ReplicaNode {
	filtered := make([]app.ReplicaNode, 0, len(nodes))
	for _, n := range nodes {
		if n.NodeID == "" || n.Draining || n.ReadOnly || n.AvailableBytes < minFree || exclude[n.NodeID] {
			continue
		}
		switch n.DriverKind {
		case "bhpan", "s3", "cos", "local":
		default:
			continue
		}
		filtered = append(filtered, n)
	}
	slices.SortFunc(filtered, func(a, b app.ReplicaNode) int {
		return cmp.Or(
			cmp.Compare(b.Priority, a.Priority),
			cmp.Compare(b.AvailableBytes, a.AvailableBytes),
			cmp.Compare(a.NodeID, b.NodeID),
		)
	})
	return filtered
}

func (e *Extension) stageCiphertextCopy(ctx context.Context, src io.Reader, env objectstore.Envelope) (*os.File, func(), error) {
	if err := os.MkdirAll(e.Staging(), 0700); err != nil {
		return nil, nil, err
	}
	tmp, err := os.CreateTemp(e.Staging(), "rep-*")
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
	}
	if err := objectstore.CopyAndVerifyEncrypted(ctx, e.keyring, env, src, tmp); err != nil {
		cleanup()
		return nil, nil, err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		cleanup()
		return nil, nil, err
	}
	return tmp, cleanup, nil
}

func (e *Extension) openHealthyEncryptedSource(ctx context.Context, pool *pgxpool.Pool, row sqlc.GetBlobForReadRow) (io.ReadCloser, error) {
	q := sqlc.New(pool)
	replicas, err := q.ListHealthyBlobReplicas(ctx, row.ID)
	if err != nil {
		return nil, err
	}
	provider := e.replicaProvider()
	sawPrimary := false
	for _, r := range replicas {
		if r.PoolKind == "primary" {
			sawPrimary = true
			if drv, ok := e.ForDriver(row.StorageDriver); ok {
				if rc, err := drv.Open(ctx, r.RemoteKey); err == nil {
					return rc, nil
				}
			}
			continue
		}
		if provider != nil {
			if rc, err := provider.OpenReplica(ctx, r.NodeID, r.RemoteKey); err == nil {
				return rc, nil
			}
		}
	}
	if !sawPrimary {
		if drv, ok := e.ForDriver(row.StorageDriver); ok {
			return drv.Open(ctx, row.ObjectKey)
		}
	}
	return nil, ErrNotFound
}

// ReplicateBlob ensures a ready restricted blob has up to managedReplicas
// healthy managed copies via the registered StorageReplicaProvider.
func (e *Extension) ReplicateBlob(ctx context.Context, pool *pgxpool.Pool, blobID string) error {
	provider := e.replicaProvider()
	if provider == nil || e.managedReplicas <= 0 {
		return nil
	}
	q := sqlc.New(pool)
	row, err := q.GetBlobForRead(ctx, blobID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (row.State != "ready" || row.ProtectionClass != objectstore.ProtectionRestricted)) {
		return nil
	}
	if err != nil {
		return err
	}
	env, err := envelopeFromBlobRow(row)
	if err != nil {
		return err
	}
	active, err := q.ListActiveBlobReplicas(ctx, blobID)
	if err != nil {
		return err
	}
	healthyManaged := 0
	exclude := map[string]bool{}
	excludeList := make([]string, 0, len(active))
	for _, r := range active {
		if r.PoolKind != "managed" {
			continue
		}
		if r.State != "corrupt" {
			exclude[r.NodeID] = true
			excludeList = append(excludeList, r.NodeID)
		}
		if r.State == "healthy" {
			healthyManaged++
		}
	}
	needed := e.managedReplicas - healthyManaged
	if needed <= 0 {
		return nil
	}
	rawNodes, err := provider.ListWritableNodes(ctx, row.StoredSizeBytes, excludeList)
	if err != nil {
		return err
	}
	nodes := sortWritableNodes(rawNodes, row.StoredSizeBytes, exclude)
	if len(nodes) == 0 {
		return nil
	}
	srcStream, err := e.openHealthyEncryptedSource(ctx, pool, row)
	if err != nil {
		return err
	}
	staged, cleanup, err := e.stageCiphertextCopy(ctx, srcStream, env)
	_ = srcStream.Close()
	if err != nil {
		return err
	}
	defer cleanup()

	var errs []error
	replicated := 0
	for _, node := range nodes {
		if replicated >= needed {
			break
		}
		replicaID, err := q.InsertManagedStorageReplica(ctx, sqlc.InsertManagedStorageReplicaParams{
			NodeID:     node.NodeID,
			DriverKind: node.DriverKind,
			RemoteKey:  row.ObjectKey,
			BlobID:     row.ID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if _, err := staged.Seek(0, io.SeekStart); err != nil {
			errs = append(errs, err)
			continue
		}
		res, err := provider.PutReplica(ctx, node.NodeID, row.ObjectKey, staged, row.StoredSizeBytes)
		if err != nil {
			_ = q.MarkStorageReplicaCorrupt(ctx, sqlc.MarkStorageReplicaCorruptParams{ID: replicaID, ErrCode: "put_failed"})
			errs = append(errs, err)
			continue
		}
		remoteKey := res.RemoteKey
		if remoteKey == "" {
			remoteKey = row.ObjectKey
		}
		sz, err := provider.StatReplica(ctx, node.NodeID, remoteKey)
		if err != nil || sz != row.StoredSizeBytes {
			_ = q.MarkStorageReplicaCorrupt(ctx, sqlc.MarkStorageReplicaCorruptParams{ID: replicaID, ErrCode: "stat_mismatch"})
			if err != nil {
				errs = append(errs, err)
			} else {
				errs = append(errs, ErrIntegrity)
			}
			continue
		}
		if err := q.MarkStorageReplicaHealthy(ctx, sqlc.MarkStorageReplicaHealthyParams{
			ID:             replicaID,
			RemoteKey:      remoteKey,
			RemoteRevision: res.RemoteRevision,
		}); err != nil {
			errs = append(errs, err)
			continue
		}
		replicated++
	}
	return errors.Join(errs...)
}

func randomChunkIndex(numChunks uint32) uint32 {
	if numChunks <= 1 {
		return 0
	}
	n, err := rand.Int(rand.Reader, big.NewInt(int64(numChunks)))
	if err != nil {
		return 0
	}
	return uint32(n.Uint64())
}

// VerifyReplicas audits up to 100 least-recently-verified healthy restricted
// replicas with Stat + random 1 MiB AES-256-GCM chunk authentication.
func (e *Extension) VerifyReplicas(ctx context.Context, pool *pgxpool.Pool) error {
	q := sqlc.New(pool)
	rows, err := q.ListReplicasForVerification(ctx, 100)
	if err != nil {
		return err
	}
	provider := e.replicaProvider()
	for _, r := range rows {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if r.PoolKind == "managed" && provider == nil {
			continue
		}
		if len(r.NoncePrefix) != 8 || len(r.WrappedDek) != objectstore.SHCEWrappedDEKSize {
			continue
		}
		env := objectstore.Envelope{
			BlobID:          r.BlobID,
			FormatVersion:   r.FormatVersion,
			CipherSuite:     r.CipherSuite,
			ChunkSize:       r.ChunkSize,
			KeyID:           r.KeyID,
			HeaderSHA256:    r.HeaderSha256,
			PlaintextSize:   r.SizeBytes,
			PlaintextSHA256: r.Sha256,
			StoredSize:      r.StoredSizeBytes,
		}
		copy(env.NoncePrefix[:], r.NoncePrefix)
		copy(env.WrappedDEK[:], r.WrappedDek)

		// Do not mark replicas corrupt when the KEK is unavailable.
		if !e.EncryptionEnabled() || !e.keyring.HasKey(env.KeyID) {
			continue
		}
		numChunks, err := objectstore.SHCEChunkCount(env.PlaintextSize)
		if err != nil {
			continue
		}
		var statSize int64
		var statErr error
		var openRange func(context.Context, int64, int64) (io.ReadCloser, error)
		if r.PoolKind == "primary" {
			drv, ok := e.ForDriver(r.DriverKind)
			if !ok {
				continue
			}
			statSize, statErr = drv.Stat(ctx, r.RemoteKey)
			remoteKey := r.RemoteKey
			openRange = func(ctx context.Context, offset, length int64) (io.ReadCloser, error) {
				return drv.OpenRange(ctx, remoteKey, offset, length)
			}
		} else {
			statSize, statErr = provider.StatReplica(ctx, r.NodeID, r.RemoteKey)
			nodeID, remoteKey := r.NodeID, r.RemoteKey
			openRange = func(ctx context.Context, offset, length int64) (io.ReadCloser, error) {
				return provider.OpenReplicaRange(ctx, nodeID, remoteKey, offset, length)
			}
		}
		if errors.Is(statErr, ErrNotFound) || (statErr == nil && statSize != r.StoredSizeBytes) {
			errCode := "stat_mismatch"
			if errors.Is(statErr, ErrNotFound) {
				errCode = "not_found"
			}
			_ = q.MarkStorageReplicaCorrupt(ctx, sqlc.MarkStorageReplicaCorruptParams{ID: r.ReplicaID, ErrCode: errCode})
			e.enqueueReplicateBestEffort(ctx, r.BlobID)
			continue
		}
		if statErr != nil {
			// Transient network failure: leave state healthy for next check.
			continue
		}
		chunkIdx := randomChunkIndex(numChunks)
		verr := objectstore.VerifyChunk(ctx, e.keyring, env, chunkIdx, openRange)
		if errors.Is(verr, objectstore.ErrEncryptionUnavailable) {
			continue
		}
		if errors.Is(verr, objectstore.ErrIntegrity) || errors.Is(verr, ErrNotFound) {
			_ = q.MarkStorageReplicaCorrupt(ctx, sqlc.MarkStorageReplicaCorruptParams{ID: r.ReplicaID, ErrCode: "integrity_failed"})
			e.enqueueReplicateBestEffort(ctx, r.BlobID)
			continue
		}
		if verr != nil {
			continue
		}
		_ = q.MarkStorageReplicaVerified(ctx, r.ReplicaID)
	}
	return nil
}

// DrainNode safely migrates draining managed replicas before deleting them.
// A draining replica is NEVER deleted until another non-draining healthy replica
// is confirmed present and verified.
func (e *Extension) DrainNode(ctx context.Context, pool *pgxpool.Pool, nodeID string) error {
	provider := e.replicaProvider()
	if provider == nil {
		return nil
	}
	q := sqlc.New(pool)
	rows, err := q.ListDrainingReplicas(ctx, sqlc.ListDrainingReplicasParams{
		NodeID:     nodeID,
		BatchLimit: 100,
	})
	if err != nil {
		return err
	}
	var errs []error
	for _, r := range rows {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if r.BlobState == "deleting" || r.BlobState == "deleted" {
			if err := provider.DeleteReplica(ctx, r.NodeID, r.RemoteKey); err != nil && !errors.Is(err, ErrNotFound) {
				errs = append(errs, err)
				continue
			}
			if err := q.MarkStorageReplicaDeleted(ctx, r.ReplicaID); err != nil {
				errs = append(errs, err)
			}
			continue
		}
		if len(r.NoncePrefix) != 8 || len(r.WrappedDek) != objectstore.SHCEWrappedDEKSize || r.KeyID == "" {
			errs = append(errs, objectstore.ErrIntegrity)
			continue
		}
		env := objectstore.Envelope{
			BlobID:          r.BlobID,
			FormatVersion:   r.FormatVersion,
			CipherSuite:     r.CipherSuite,
			ChunkSize:       r.ChunkSize,
			KeyID:           r.KeyID,
			HeaderSHA256:    r.HeaderSha256,
			PlaintextSize:   r.SizeBytes,
			PlaintextSHA256: r.Sha256,
			StoredSize:      r.StoredSizeBytes,
		}
		copy(env.NoncePrefix[:], r.NoncePrefix)
		copy(env.WrappedDEK[:], r.WrappedDek)

		active, err := q.ListActiveBlobReplicas(ctx, r.BlobID)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		primaryHealthy := false
		otherHealthyManaged := 0
		exclude := map[string]bool{r.NodeID: true}
		excludeList := []string{r.NodeID}
		for _, a := range active {
			if a.ID == r.ReplicaID {
				continue
			}
			if a.PoolKind == "primary" {
				if a.State == "healthy" {
					if drv, ok := e.ForDriver(r.StorageDriver); ok {
						if sz, serr := drv.Stat(ctx, a.RemoteKey); serr == nil && sz == r.StoredSizeBytes {
							primaryHealthy = true
						}
					}
				}
				continue
			}
			if a.State != "corrupt" {
				exclude[a.NodeID] = true
				excludeList = append(excludeList, a.NodeID)
			}
			if a.State == "healthy" {
				draining, derr := provider.IsNodeDraining(ctx, a.NodeID)
				if derr == nil && !draining {
					if sz, serr := provider.StatReplica(ctx, a.NodeID, a.RemoteKey); serr == nil && sz == r.StoredSizeBytes {
						otherHealthyManaged++
					}
				}
			}
		}

		// Stage a verified encrypted copy from the draining replica only when migration is needed.
		needPrimaryRestore := !primaryHealthy
		needManagedReplacement := otherHealthyManaged < e.managedReplicas
		var staged *os.File
		var cleanup func()
		stageFromDraining := func() error {
			if staged != nil {
				return nil
			}
			rc, err := provider.OpenReplica(ctx, r.NodeID, r.RemoteKey)
			if err != nil {
				return err
			}
			f, clean, err := e.stageCiphertextCopy(ctx, rc, env)
			_ = rc.Close()
			if err != nil {
				return err
			}
			staged, cleanup = f, clean
			return nil
		}

		if needPrimaryRestore {
			if err := stageFromDraining(); err != nil {
				errs = append(errs, err)
				continue
			}
			if err := e.Put(ctx, r.ObjectKey, staged); err != nil {
				cleanup()
				errs = append(errs, err)
				continue
			}
			if sz, err := e.Stat(ctx, r.ObjectKey); err != nil || sz != r.StoredSizeBytes {
				cleanup()
				if err != nil {
					errs = append(errs, err)
				} else {
					errs = append(errs, ErrIntegrity)
				}
				continue
			}
			if _, err := q.UpsertPrimaryStorageReplica(ctx, r.BlobID); err != nil {
				cleanup()
				errs = append(errs, err)
				continue
			}
			primaryHealthy = true
		}

		if needManagedReplacement {
			rawNodes, lerr := provider.ListWritableNodes(ctx, r.StoredSizeBytes, excludeList)
			if lerr == nil {
				candidates := sortWritableNodes(rawNodes, r.StoredSizeBytes, exclude)
				for _, target := range candidates {
					if otherHealthyManaged >= e.managedReplicas {
						break
					}
					if err := stageFromDraining(); err != nil {
						errs = append(errs, err)
						break
					}
					newID, ierr := q.InsertManagedStorageReplica(ctx, sqlc.InsertManagedStorageReplicaParams{
						NodeID:     target.NodeID,
						DriverKind: target.DriverKind,
						RemoteKey:  r.ObjectKey,
						BlobID:     r.BlobID,
					})
					if errors.Is(ierr, pgx.ErrNoRows) {
						continue
					}
					if ierr != nil {
						errs = append(errs, ierr)
						continue
					}
					if _, err := staged.Seek(0, io.SeekStart); err != nil {
						errs = append(errs, err)
						continue
					}
					putRes, perr := provider.PutReplica(ctx, target.NodeID, r.ObjectKey, staged, r.StoredSizeBytes)
					if perr != nil {
						_ = q.MarkStorageReplicaCorrupt(ctx, sqlc.MarkStorageReplicaCorruptParams{ID: newID, ErrCode: "drain_put_failed"})
						errs = append(errs, perr)
						continue
					}
					remoteKey := putRes.RemoteKey
					if remoteKey == "" {
						remoteKey = r.ObjectKey
					}
					if sz, serr := provider.StatReplica(ctx, target.NodeID, remoteKey); serr != nil || sz != r.StoredSizeBytes {
						_ = q.MarkStorageReplicaCorrupt(ctx, sqlc.MarkStorageReplicaCorruptParams{ID: newID, ErrCode: "drain_stat_mismatch"})
						continue
					}
					if herr := q.MarkStorageReplicaHealthy(ctx, sqlc.MarkStorageReplicaHealthyParams{
						ID:             newID,
						RemoteKey:      remoteKey,
						RemoteRevision: putRes.RemoteRevision,
					}); herr != nil {
						errs = append(errs, herr)
						continue
					}
					otherHealthyManaged++
				}
			}
		}
		if cleanup != nil {
			cleanup()
		}

		// Enforce strict redundancy guard before deleting from the draining node.
		if !primaryHealthy && otherHealthyManaged == 0 {
			errs = append(errs, ErrStorage)
			continue
		}
		if err := provider.DeleteReplica(ctx, r.NodeID, r.RemoteKey); err != nil && !errors.Is(err, ErrNotFound) {
			errs = append(errs, err)
			continue
		}
		if err := q.MarkStorageReplicaDeleted(ctx, r.ReplicaID); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// GCReplicas sweeps non-deleted replicas belonging to deleting/deleted blobs,
// removing managed replicas first and primary replicas second.
func (e *Extension) GCReplicas(ctx context.Context, pool *pgxpool.Pool, blobID string) error {
	q := sqlc.New(pool)
	rows, err := q.ListOrphanReplicasForGC(ctx, sqlc.ListOrphanReplicasForGCParams{
		BlobID:     blobID,
		BatchLimit: 100,
	})
	if err != nil {
		return err
	}
	provider := e.replicaProvider()
	var errs []error
	for _, r := range rows {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if r.PoolKind == "managed" {
			if provider == nil {
				continue
			}
			if err := q.MarkStorageReplicaDeleting(ctx, r.ReplicaID); err != nil {
				errs = append(errs, err)
				continue
			}
			if err := provider.DeleteReplica(ctx, r.NodeID, r.RemoteKey); err != nil && !errors.Is(err, ErrNotFound) {
				errs = append(errs, err)
				continue
			}
			if err := q.MarkStorageReplicaDeleted(ctx, r.ReplicaID); err != nil {
				errs = append(errs, err)
			}
			continue
		}
		drv, ok := e.ForDriver(r.DriverKind)
		if !ok {
			continue
		}
		if err := drv.Delete(ctx, r.RemoteKey); err != nil && !errors.Is(err, ErrNotFound) {
			errs = append(errs, err)
			continue
		}
		if err := q.MarkStorageReplicaDeleted(ctx, r.ReplicaID); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
