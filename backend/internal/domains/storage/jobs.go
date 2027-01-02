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

type BackfillReplicasArgs struct {
	AfterID string `json:"after_id,omitempty"`
}

func (BackfillReplicasArgs) Kind() string { return "storage_backfill_replicas" }

type backfillWorker struct {
	river.WorkerDefaults[BackfillReplicasArgs]
	ext  *Extension
	pool *pgxpool.Pool
}

var storageTarget = app.IntSpec("storage.target_replicas", false, 2, 2, 5)

func (*Extension) RegisterPolicies(r *app.Registry) { r.Add(storageTarget) }

func (e *Extension) managedTarget(ctx context.Context) (int32, error) {
	if e.replicaProvider() == nil {
		return 0, nil
	}
	if e.api != nil && e.api.Store() != nil && e.managedReplicas > 0 {
		snap, err := e.api.Store().Snapshot(ctx, "", storageTarget)
		if err != nil {
			return 0, err
		}
		if snap[0].Revision > 0 {
			v, _ := app.PolicyValue(snap, storageTarget)
			return int32(v - 1), nil
		}
	}
	return int32(e.managedReplicas), nil
}

// Bound each scan transaction to one page. Individual copies have independent
// retries, so one unavailable object cannot stall the rest of the scan.
func (w *backfillWorker) Work(ctx context.Context, job *river.Job[BackfillReplicasArgs]) error {
	target, err := w.ext.managedTarget(ctx)
	if err != nil {
		return err
	}
	const pageSize = 100
	return pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		page, err := sqlc.New(tx).UnderReplicatedBlobs(ctx, sqlc.UnderReplicatedBlobsParams{
			AfterID: job.Args.AfterID, BatchLimit: pageSize, ManagedTarget: target,
		})
		if err != nil {
			return err
		}
		client := w.ext.api.River()
		for _, id := range page.BlobIds {
			if _, err = client.InsertTx(ctx, tx, ReplicateBlobArgs{BlobID: id}, &river.InsertOpts{
				Queue: storageQueue, UniqueOpts: river.UniqueOpts{ByArgs: true, ByPeriod: time.Minute},
			}); err != nil {
				return err
			}
		}
		if len(page.BlobIds) == pageSize {
			_, err = client.InsertTx(ctx, tx, BackfillReplicasArgs{AfterID: page.BlobIds[pageSize-1]}, &river.InsertOpts{Queue: storageQueue})
		}
		return err
	})
}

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

func (*replicateWorker) Timeout(*river.Job[ReplicateBlobArgs]) time.Duration { return 20 * time.Minute }
func (*drainWorker) Timeout(*river.Job[DrainNodeArgs]) time.Duration         { return 20 * time.Minute }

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
	river.AddWorker(w, &backfillWorker{ext: e, pool: p})
	river.AddWorker(w, &replicateWorker{ext: e, pool: p})
	river.AddWorker(w, &verifyWorker{ext: e, pool: p})
	river.AddWorker(w, &drainWorker{ext: e, pool: p})
	river.AddWorker(w, &gcReplicasWorker{ext: e, pool: p})
	return nil
}

func (*Extension) PeriodicJobs() ([]*river.PeriodicJob, map[string]river.QueueConfig) {
	jobs := []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(15*time.Minute), func() (river.JobArgs, *river.InsertOpts) {
			return BackfillReplicasArgs{}, &river.InsertOpts{Queue: storageQueue, UniqueOpts: river.UniqueOpts{ByPeriod: 15 * time.Minute}}
		}, &river.PeriodicJobOpts{RunOnStart: true}),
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
	tmp, err := CreateStagingTemp(e.Staging(), "rep-*")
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

// openHealthyEncryptedSource stages and authenticates (48B header + every
// 1 MiB AES-256-GCM chunk) ciphertext from the first verified healthy source:
// healthy primary replica first, then other non-draining healthy managed
// replicas (excluding excludeNodeID), falling back to the primary object key
// when no healthy primary replica row was listed.
func (e *Extension) openHealthyEncryptedSource(
	ctx context.Context,
	pool *pgxpool.Pool,
	blobID, storageDriver, objectKey string,
	env objectstore.Envelope,
	excludeNodeID string,
) (*os.File, func(), error) {
	q := sqlc.New(pool)
	replicas, err := q.ListHealthyBlobReplicas(ctx, blobID)
	if err != nil {
		return nil, nil, err
	}
	provider := e.replicaProvider()
	sawPrimary := false
	var lastErr error
	tryStage := func(open func() (io.ReadCloser, error)) (*os.File, func(), bool, error) {
		rc, oerr := open()
		if oerr != nil {
			if ctx.Err() != nil {
				return nil, nil, false, ctx.Err()
			}
			lastErr = oerr
			return nil, nil, false, nil
		}
		staged, cleanup, serr := e.stageCiphertextCopy(ctx, rc, env)
		_ = rc.Close()
		if serr == nil {
			return staged, cleanup, true, nil
		}
		if errors.Is(serr, objectstore.ErrEncryptionUnavailable) || ctx.Err() != nil {
			return nil, nil, false, serr
		}
		lastErr = serr
		return nil, nil, false, nil
	}

	for _, r := range replicas {
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
		if r.PoolKind == "primary" {
			sawPrimary = true
			if drv, ok := e.ForDriver(storageDriver); ok {
				key := r.RemoteKey
				staged, cleanup, ok, fatalErr := tryStage(func() (io.ReadCloser, error) {
					return drv.Open(ctx, key)
				})
				if fatalErr != nil {
					return nil, nil, fatalErr
				}
				if ok {
					return staged, cleanup, nil
				}
			}
			continue
		}
		if provider == nil || (excludeNodeID != "" && r.NodeID == excludeNodeID) {
			continue
		}
		if draining, derr := provider.IsNodeDraining(ctx, r.NodeID); derr != nil || draining {
			continue
		}
		nodeID, remoteKey := r.NodeID, r.RemoteKey
		staged, cleanup, ok, fatalErr := tryStage(func() (io.ReadCloser, error) {
			return provider.OpenReplica(ctx, nodeID, remoteKey)
		})
		if fatalErr != nil {
			return nil, nil, fatalErr
		}
		if ok {
			return staged, cleanup, nil
		}
	}
	if !sawPrimary {
		if drv, ok := e.ForDriver(storageDriver); ok {
			staged, cleanup, ok, fatalErr := tryStage(func() (io.ReadCloser, error) {
				return drv.Open(ctx, objectKey)
			})
			if fatalErr != nil {
				return nil, nil, fatalErr
			}
			if ok {
				return staged, cleanup, nil
			}
		}
	}
	if lastErr != nil {
		return nil, nil, lastErr
	}
	return nil, nil, ErrNotFound
}

// ReplicateBlob repairs the primary and fills the configured managed pool
// from an authenticated ciphertext copy. Migration drivers remain read-only.
func (e *Extension) ReplicateBlob(ctx context.Context, pool *pgxpool.Pool, blobID string) error {
	provider := e.replicaProvider()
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
	primaryHealthy := false
	healthyManaged := 0
	exclude := map[string]bool{}
	excludeList := make([]string, 0, len(active))
	for _, r := range active {
		if r.PoolKind != "managed" {
			primaryHealthy = r.State == "healthy"
			continue
		}
		if r.State != "corrupt" && !r.LeaseExpired {
			exclude[r.NodeID] = true
			excludeList = append(excludeList, r.NodeID)
		}
		if r.State == "healthy" {
			healthyManaged++
		}
	}
	target, err := e.managedTarget(ctx)
	if err != nil {
		return err
	}
	needed := int(target) - healthyManaged
	repairPrimary := !primaryHealthy && row.StorageDriver == e.Kind()
	var nodes []app.ReplicaNode
	var listErr error
	if needed > 0 && provider != nil {
		var raw []app.ReplicaNode
		raw, listErr = provider.ListWritableNodes(ctx, row.StoredSizeBytes, excludeList)
		if listErr == nil {
			nodes = sortWritableNodes(raw, row.StoredSizeBytes, exclude)
		}
	}
	if len(nodes) == 0 && !repairPrimary {
		return listErr
	}
	staged, cleanup, err := e.openHealthyEncryptedSource(ctx, pool, row.ID, row.StorageDriver, row.ObjectKey, env, "")
	if err != nil {
		return err
	}
	defer cleanup()

	errs := []error{listErr}
	if repairPrimary {
		errs = append(errs, e.restorePrimary(ctx, q, staged, row.ID, row.ObjectKey, row.StoredSizeBytes))
	}
	for _, node := range nodes {
		if needed <= 0 {
			break
		}
		_, ok, err := putManaged(ctx, q, provider, node, staged, row.ID, row.ObjectKey, row.StoredSizeBytes, "")
		if err != nil {
			errs = append(errs, err)
		}
		if ok {
			needed--
		}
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

// VerifyReplicas audits up to 100 least-recently-attempted healthy restricted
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
			var retired bool
			statSize, retired, statErr = statManaged(ctx, q, provider, r.ReplicaID, r.NodeID, r.RemoteKey)
			if retired {
				if statErr != nil {
					return statErr
				}
				continue
			}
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
		if err := e.drainReplica(ctx, pool, provider, q, r); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (e *Extension) verifyRetained(ctx context.Context, src io.ReadCloser, env objectstore.Envelope) error {
	defer func() { _ = src.Close() }()
	return objectstore.CopyAndVerifyEncrypted(ctx, e.keyring, env, src, io.Discard)
}

func (e *Extension) drainReplica(ctx context.Context, pool *pgxpool.Pool, provider app.StorageReplicaProvider, q *sqlc.Queries, r sqlc.ListDrainingReplicasRow) error {
	if r.BlobState == "deleting" || r.BlobState == "deleted" {
		if app.MediaGCPaused(ctx, (DrainNodeArgs{}).Kind()) {
			return nil
		}
		n, err := q.MarkStorageReplicaDeleting(ctx, r.ReplicaID)
		if err != nil || n != 1 {
			return err
		}
		return deleteManaged(ctx, q, provider, r.ReplicaID, r.NodeID, r.RemoteKey)
	}
	if len(r.NoncePrefix) != 8 || len(r.WrappedDek) != objectstore.SHCEWrappedDEKSize || r.KeyID == "" {
		return objectstore.ErrIntegrity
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
		return err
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
						rc, openErr := drv.Open(ctx, a.RemoteKey)
						primaryHealthy = openErr == nil && e.verifyRetained(ctx, rc, env) == nil
					}
				}
			}
			continue
		}
		if a.State != "corrupt" && !a.LeaseExpired {
			exclude[a.NodeID] = true
			excludeList = append(excludeList, a.NodeID)
		}
		if a.State == "healthy" {
			draining, derr := provider.IsNodeDraining(ctx, a.NodeID)
			if derr == nil && !draining {
				sz, retired, serr := statManaged(ctx, q, provider, a.ID, a.NodeID, a.RemoteKey)
				if retired && serr != nil {
					return serr
				}
				if !retired && serr == nil && sz == r.StoredSizeBytes {
					rc, openErr := provider.OpenReplica(ctx, a.NodeID, a.RemoteKey)
					if openErr == nil && e.verifyRetained(ctx, rc, env) == nil {
						otherHealthyManaged++
					}
				}
			}
		}
	}

	canRestorePrimary := r.StorageDriver == e.Kind()
	needPrimaryRestore := !primaryHealthy && canRestorePrimary
	policyTarget, err := e.managedTarget(ctx)
	if err != nil {
		return err
	}
	targetManaged := int(policyTarget)
	if (!primaryHealthy || !canRestorePrimary) && targetManaged < 1 {
		targetManaged = 1
	}
	needManagedReplacement := otherHealthyManaged < targetManaged

	// Stage a verified encrypted copy only when migration or restore is needed,
	// preferring healthy primary/other non-draining managed sources before falling
	// back to the draining replica itself.
	var staged *os.File
	var cleanup func()
	defer func() {
		if cleanup != nil {
			cleanup()
		}
	}()
	stageSource := func() error {
		if staged != nil {
			return nil
		}
		f, clean, serr := e.openHealthyEncryptedSource(ctx, pool, r.BlobID, r.StorageDriver, r.ObjectKey, env, r.NodeID)
		if serr == nil {
			staged, cleanup = f, clean
			return nil
		}
		if errors.Is(serr, objectstore.ErrEncryptionUnavailable) || ctx.Err() != nil {
			return serr
		}
		rc, oerr := provider.OpenReplica(ctx, r.NodeID, r.RemoteKey)
		if oerr != nil {
			return oerr
		}
		f, clean, ferr := e.stageCiphertextCopy(ctx, rc, env)
		_ = rc.Close()
		if ferr != nil {
			return ferr
		}
		staged, cleanup = f, clean
		return nil
	}

	if needPrimaryRestore {
		if err := stageSource(); err != nil {
			return err
		}
		if err := e.restorePrimary(ctx, q, staged, r.BlobID, r.ObjectKey, r.StoredSizeBytes); err != nil {
			return err
		}
		primaryHealthy = true
	}

	var errs []error
	if needManagedReplacement {
		rawNodes, lerr := provider.ListWritableNodes(ctx, r.StoredSizeBytes, excludeList)
		if lerr != nil {
			errs = append(errs, lerr)
		} else {
			candidates := sortWritableNodes(rawNodes, r.StoredSizeBytes, exclude)
			for _, target := range candidates {
				if otherHealthyManaged >= targetManaged {
					break
				}
				if err := stageSource(); err != nil {
					errs = append(errs, err)
					break
				}
				remoteKey, ok, err := putManaged(ctx, q, provider, target, staged, r.BlobID, r.ObjectKey, r.StoredSizeBytes, "drain_")
				if err != nil {
					errs = append(errs, err)
				}
				if ok {
					rc, openErr := provider.OpenReplica(ctx, target.NodeID, remoteKey)
					if openErr == nil && e.verifyRetained(ctx, rc, env) == nil {
						otherHealthyManaged++
					} else {
						errs = append(errs, ErrIntegrity)
					}
				}
			}
		}
	}

	// Enforce strict redundancy guard before deleting from the draining node.
	// Read-only migration drivers (r.StorageDriver != e.Kind()) cannot restore
	// primary and must confirm >= 1 other non-draining healthy managed replica.
	if (!primaryHealthy || !canRestorePrimary) && otherHealthyManaged == 0 {
		errs = append(errs, ErrStorage)
		return errors.Join(errs...)
	}
	// Verification can outlive the candidate snapshot. Serialize the final
	// drain claim with preservation, then release the lock before remote I/O.
	claimed := false
	err = pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		l := sqlc.New(tx)
		if err := l.LockReplicaDrainBlob(ctx, r.BlobID); err != nil {
			return err
		}
		n, err := l.ClaimReplicaDrain(ctx, sqlc.ClaimReplicaDrainParams{ID: r.ReplicaID, Blob: r.BlobID})
		claimed = n == 1
		return err
	})
	if err != nil || !claimed {
		return err
	}
	retired, err := removeRemote(ctx, q, provider, r.ReplicaID, r.NodeID, r.RemoteKey)
	if retired {
		return err
	}
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	if err := q.MarkStorageReplicaDeleted(ctx, r.ReplicaID); err != nil {
		return errors.Join(append(errs, err)...)
	}
	if otherHealthyManaged < targetManaged {
		e.enqueueReplicateBestEffort(ctx, r.BlobID)
	}
	return errors.Join(errs...)
}

// GCReplicas sweeps non-deleted replicas belonging to deleting/deleted blobs,
// removing managed replicas first and primary replicas second.
func (e *Extension) GCReplicas(ctx context.Context, pool *pgxpool.Pool, blobID string) error {
	if app.MediaGCPaused(ctx, (GCReplicasArgs{}).Kind()) {
		return nil
	}
	q := sqlc.New(pool)
	rows, err := q.ListOrphanReplicasForGC(ctx, sqlc.ListOrphanReplicasForGCParams{
		BlobID:     blobID,
		BatchLimit: 100,
	})
	if err != nil {
		return err
	}
	provider := e.replicaProvider()
	blockedBlobs := map[string]bool{}
	var errs []error
	for _, r := range rows {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if r.PoolKind == "managed" {
			if provider == nil {
				blockedBlobs[r.BlobID] = true
				continue
			}
			if n, err := q.MarkStorageReplicaDeleting(ctx, r.ReplicaID); err != nil || n != 1 {
				if err == nil {
					err = ErrStorage
				}
				blockedBlobs[r.BlobID] = true
				errs = append(errs, err)
				continue
			}
			if err := deleteManaged(ctx, q, provider, r.ReplicaID, r.NodeID, r.RemoteKey); err != nil {
				blockedBlobs[r.BlobID] = true
				errs = append(errs, err)
			}
			continue
		}
		if blockedBlobs[r.BlobID] {
			continue
		}
		if r.DriverKind != e.Kind() {
			continue
		}
		// An older managed replica may have fallen outside this attempt page.
		active, err := q.ListActiveBlobReplicas(ctx, r.BlobID)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if slices.ContainsFunc(active, func(a sqlc.ListActiveBlobReplicasRow) bool { return a.PoolKind == "managed" }) {
			continue
		}
		retained, err := q.MediaContentRetained(ctx, r.BlobID)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if retained {
			blockedBlobs[r.BlobID] = true
			continue
		}
		if err := e.Delete(ctx, r.RemoteKey); err != nil && !errors.Is(err, ErrNotFound) {
			errs = append(errs, err)
			continue
		}
		if err := q.MarkStorageReplicaDeleted(ctx, r.ReplicaID); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
