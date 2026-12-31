package storage

import (
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
)

// Only an explicit terminal signal can retire an object. Network failures
// remain retryable, and remote absence retains its ordinary semantics.
func retiredUnverified(err error) bool {
	var retired interface{ RetiredUnverified() bool }
	return errors.As(err, &retired) && retired.RetiredUnverified()
}

func retire(ctx context.Context, q *sqlc.Queries, id, key string) error {
	return q.RetireStorageReplica(ctx, sqlc.RetireStorageReplicaParams{ID: id, RemoteKey: key})
}

func statManaged(ctx context.Context, q *sqlc.Queries, p app.StorageReplicaProvider, id, node, key string) (size int64, retired bool, err error) {
	size, err = p.StatReplica(ctx, node, key)
	if retiredUnverified(err) {
		return 0, true, retire(ctx, q, id, key)
	}
	return size, false, err
}

// Cleanup after a failed placement may have raced with a drain. In that
// case only the draining worker can confirm the final deletion.
func removeRemote(ctx context.Context, q *sqlc.Queries, p app.StorageReplicaProvider, id, node, key string) (retired bool, err error) {
	err = p.DeleteReplica(ctx, node, key)
	if retiredUnverified(err) {
		return true, retire(ctx, q, id, key)
	}
	if errors.Is(err, ErrNotFound) {
		err = nil
	}
	return false, err
}

func deleteManaged(ctx context.Context, q *sqlc.Queries, p app.StorageReplicaProvider, id, node, key string) error {
	retired, err := removeRemote(ctx, q, p, id, node, key)
	if retired || err != nil {
		return err
	}
	return q.MarkStorageReplicaDeleted(ctx, id)
}

// Both ordinary replication and drain replacements publish the same way.
// A terminal response is neither a verified placement nor a retryable failure.
func putManaged(ctx context.Context, q *sqlc.Queries, p app.StorageReplicaProvider, node app.ReplicaNode, staged *os.File, blobID, key string, size int64, prefix string) (string, bool, error) {
	if _, err := staged.Seek(0, io.SeekStart); err != nil {
		return "", false, err
	}
	id, err := q.InsertManagedStorageReplica(ctx, sqlc.InsertManagedStorageReplicaParams{
		NodeID: node.NodeID, DriverKind: node.DriverKind, RemoteKey: key, BlobID: blobID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	corrupt := func(code string, cause error) error {
		end, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		return errors.Join(cause, q.MarkStorageReplicaCorrupt(end, sqlc.MarkStorageReplicaCorruptParams{ID: id, ErrCode: prefix + code}))
	}
	cleanup := func() (bool, error) {
		active, err := q.ListActiveBlobReplicas(ctx, blobID)
		if err != nil {
			return false, err
		}
		// A later lease may already have published the same remote key.
		if slices.ContainsFunc(active, func(r sqlc.ListActiveBlobReplicasRow) bool {
			return r.NodeID == node.NodeID && r.PoolKind == "managed" && r.ID != id
		}) {
			return false, nil
		}
		return removeRemote(ctx, q, p, id, node.NodeID, key)
	}
	res, err := p.PutReplica(ctx, node.NodeID, key, staged, size)
	if retiredUnverified(err) {
		return "", false, retire(ctx, q, id, key)
	}
	if err != nil {
		return "", false, corrupt("put_failed", err)
	}
	if res.RemoteKey != "" {
		key = res.RemoteKey
	}
	n, retired, err := statManaged(ctx, q, p, id, node.NodeID, key)
	if retired {
		return "", false, err
	}
	if err != nil || n != size {
		retired, cleanupErr := cleanup()
		if retired {
			return "", false, cleanupErr
		}
		if err == nil {
			err = ErrIntegrity
		}
		return "", false, corrupt("stat_mismatch", errors.Join(err, cleanupErr))
	}
	affected, err := q.MarkStorageReplicaHealthy(ctx, sqlc.MarkStorageReplicaHealthyParams{ID: id, RemoteKey: key, RemoteRevision: res.RemoteRevision})
	if err != nil {
		// Unknown commit result. Never remove a possibly published copy.
		return "", false, err
	}
	if affected == 0 {
		_, cleanupErr := cleanup()
		return "", false, cleanupErr
	}
	return key, true, nil
}

func (e *Extension) restorePrimary(ctx context.Context, q *sqlc.Queries, staged *os.File, blobID, key string, size int64) (err error) {
	if _, err = staged.Seek(0, io.SeekStart); err != nil {
		return err
	}
	row, err := q.GetBlobForRead(ctx, blobID)
	if err != nil {
		return err
	}
	if row.State != "ready" || row.StorageDriver != e.Kind() || row.ObjectKey != key {
		return ErrStorage
	}
	env, err := envelopeFromBlobRow(row)
	if err != nil {
		return err
	}
	id, err := q.StartPrimaryRepair(ctx, blobID)
	if err != nil {
		return err
	}
	// The claim prevents GC until this bounded attempt publishes or expires.
	// On an ambiguous write consult the authoritative blob before cleanup.
	defer func() {
		if err == nil {
			return
		}
		end, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		current, readErr := q.GetBlobForRead(end, blobID)
		if readErr != nil {
			err = errors.Join(err, readErr)
			return
		}
		if current.State == "deleted" || current.State == "deleting" {
			if delErr := e.Delete(end, key); delErr != nil && !errors.Is(delErr, ErrNotFound) {
				err = errors.Join(err, delErr)
			}
			return
		}
		active, readErr := q.ListActiveBlobReplicas(end, blobID)
		if readErr != nil {
			err = errors.Join(err, readErr)
			return
		}
		if slices.ContainsFunc(active, func(a sqlc.ListActiveBlobReplicasRow) bool { return a.ID == id && a.State == "syncing" }) {
			err = errors.Join(err, q.MarkStorageReplicaCorrupt(end, sqlc.MarkStorageReplicaCorruptParams{ID: id, ErrCode: "repair_failed"}))
		}
	}()
	if err = e.Put(ctx, key, staged); err != nil {
		return err
	}
	n, err := e.Stat(ctx, key)
	if err != nil {
		return err
	}
	if n != size {
		return ErrIntegrity
	}
	rc, err := e.Open(ctx, key)
	if err != nil {
		return err
	}
	if err = e.verifyRetained(ctx, rc, env); err != nil {
		return err
	}
	n, err = q.MarkStorageReplicaHealthy(ctx, sqlc.MarkStorageReplicaHealthyParams{ID: id, RemoteKey: key})
	if err == nil && n != 1 {
		return ErrStorage
	}
	return err
}
