package storage

import (
	"context"
	"errors"
	"io"
	"os"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/jackc/pgx/v5"
)

func (e *Extension) EncryptionEnabled() bool {
	return e != nil && e.keyring != nil && e.keyring.Enabled()
}

func (e *Extension) ActiveKeyID() string {
	if !e.EncryptionEnabled() {
		return ""
	}
	return e.keyring.ActiveKeyID()
}

func (e *Extension) ProtectionClassFor(purpose string) string {
	if e.EncryptionEnabled() && e.restrictedPurposes[purpose] {
		return objectstore.ProtectionRestricted
	}
	return objectstore.ProtectionStandard
}

func (e *Extension) EncryptBlobToFile(src *os.File, dst *os.File, blobID string, plaintextSize int64, plaintextSHA256 string) (objectstore.Envelope, error) {
	if !e.EncryptionEnabled() {
		return objectstore.Envelope{}, objectstore.ErrEncryptionUnavailable
	}
	return objectstore.EncryptToFile(src, dst, blobID, plaintextSize, plaintextSHA256, e.keyring)
}

func (e *Extension) replicaProvider() app.StorageReplicaProvider {
	if e == nil || e.api == nil {
		return nil
	}
	return e.api.StorageReplicaProvider()
}

func envelopeFromBlobRow(row sqlc.GetBlobForReadRow) (objectstore.Envelope, error) {
	if len(row.NoncePrefix) != 8 || len(row.WrappedDek) != objectstore.SHCEWrappedDEKSize || row.KeyID == "" {
		return objectstore.Envelope{}, objectstore.ErrIntegrity
	}
	env := objectstore.Envelope{
		BlobID:          row.ID,
		FormatVersion:   row.FormatVersion,
		CipherSuite:     row.CipherSuite,
		ChunkSize:       row.ChunkSize,
		KeyID:           row.KeyID,
		HeaderSHA256:    row.HeaderSha256,
		PlaintextSize:   row.SizeBytes,
		PlaintextSHA256: row.Sha256,
		StoredSize:      row.StoredSizeBytes,
	}
	copy(env.NoncePrefix[:], row.NoncePrefix)
	copy(env.WrappedDEK[:], row.WrappedDek)
	return env, nil
}

// StatBlob verifies physical object presence and exact expected size across the
// primary driver and healthy managed replicas, returning the logical plaintext size.
func (e *Extension) StatBlob(ctx context.Context, db sqlc.DBTX, blobID string) (int64, error) {
	row, err := sqlc.New(db).GetBlobForRead(ctx, blobID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if row.ProtectionClass == objectstore.ProtectionStandard {
		drv, ok := e.ForDriver(row.StorageDriver)
		if !ok {
			return 0, objectstore.MissingDriver(row.StorageDriver)
		}
		n, err := drv.Stat(ctx, row.ObjectKey)
		if err != nil {
			return 0, err
		}
		if n != row.SizeBytes {
			return 0, ErrStorage
		}
		return row.SizeBytes, nil
	}

	replicas, err := sqlc.New(db).ListHealthyBlobReplicas(ctx, blobID)
	if err != nil {
		return 0, err
	}
	provider := e.replicaProvider()
	var missingPrimary bool
	var lastErr error
	sawPrimary := false
	checkPrimary := func(driverKind, key string) (bool, error) {
		drv, ok := e.ForDriver(driverKind)
		if !ok {
			missingPrimary = true
			return false, objectstore.MissingDriver(driverKind)
		}
		n, err := drv.Stat(ctx, key)
		if err != nil {
			return false, err
		}
		if n != row.StoredSizeBytes {
			return false, ErrIntegrity
		}
		return true, nil
	}

	for _, r := range replicas {
		if r.PoolKind == "primary" {
			sawPrimary = true
			ok, err := checkPrimary(row.StorageDriver, r.RemoteKey)
			if ok {
				return row.SizeBytes, nil
			}
			lastErr = err
			continue
		}
		if provider == nil {
			continue
		}
		n, retired, err := statManaged(ctx, sqlc.New(db), provider, r.ID, r.NodeID, r.RemoteKey)
		if retired {
			if err != nil {
				return 0, err
			}
			continue
		}
		if err == nil && n == row.StoredSizeBytes {
			return row.SizeBytes, nil
		}
		if err != nil {
			lastErr = err
		} else {
			lastErr = ErrIntegrity
		}
	}
	if !sawPrimary {
		ok, err := checkPrimary(row.StorageDriver, row.ObjectKey)
		if ok {
			return row.SizeBytes, nil
		}
		lastErr = err
	}
	if missingPrimary && len(replicas) == 0 {
		return 0, objectstore.MissingDriver(row.StorageDriver)
	}
	if lastErr == nil {
		return 0, ErrNotFound
	}
	return 0, lastErr
}

// OpenBlob opens the full logical plaintext stream for blobID.
func (e *Extension) OpenBlob(ctx context.Context, db sqlc.DBTX, blobID string) (io.ReadCloser, error) {
	return e.openBlob(ctx, db, blobID, 0, 0, false)
}

// OpenBlobRange opens the logical plaintext byte range [start, start+length) for blobID.
func (e *Extension) OpenBlobRange(ctx context.Context, db sqlc.DBTX, blobID string, start, length int64) (io.ReadCloser, error) {
	return e.openBlob(ctx, db, blobID, start, length, true)
}

func (e *Extension) openBlob(ctx context.Context, db sqlc.DBTX, blobID string, start, length int64, ranged bool) (io.ReadCloser, error) {
	row, err := sqlc.New(db).GetBlobForRead(ctx, blobID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if row.ProtectionClass == objectstore.ProtectionStandard {
		drv, ok := e.ForDriver(row.StorageDriver)
		if !ok {
			return nil, objectstore.MissingDriver(row.StorageDriver)
		}
		if ranged {
			return drv.OpenRange(ctx, row.ObjectKey, start, length)
		}
		return drv.Open(ctx, row.ObjectKey)
	}

	env, err := envelopeFromBlobRow(row)
	if err != nil {
		return nil, err
	}
	if !ranged {
		start = 0
		length = row.SizeBytes
	}
	replicas, err := sqlc.New(db).ListHealthyBlobReplicas(ctx, blobID)
	if err != nil {
		return nil, err
	}
	candidates, missingPrimary := e.buildReplicaCandidates(db, row, replicas)
	if len(candidates) == 0 {
		if missingPrimary {
			return nil, objectstore.MissingDriver(row.StorageDriver)
		}
		return nil, ErrNotFound
	}
	return objectstore.NewDecryptReader(ctx, e.keyring, env, start, length, !ranged, candidates)
}

func (e *Extension) buildReplicaCandidates(db sqlc.DBTX, row sqlc.GetBlobForReadRow, replicas []sqlc.ListHealthyBlobReplicasRow) ([]objectstore.ReplicaCandidate, bool) {
	provider := e.replicaProvider()
	candidates := make([]objectstore.ReplicaCandidate, 0, len(replicas)+1)
	sawPrimary := false
	missingPrimary := false

	markCorrupt := func(replicaID string) func(context.Context, string) {
		if replicaID == "" {
			return nil
		}
		return func(reqCtx context.Context, errCode string) {
			bgCtx, cancel := context.WithTimeout(context.WithoutCancel(reqCtx), 3*time.Second)
			defer cancel()
			target := db
			if e.api != nil && e.api.Pool() != nil {
				target = e.api.Pool()
			}
			_ = sqlc.New(target).MarkStorageReplicaCorrupt(bgCtx, sqlc.MarkStorageReplicaCorruptParams{
				ID:      replicaID,
				ErrCode: errCode,
			})
			e.enqueueReplicateBestEffort(bgCtx, row.ID)
		}
	}

	for _, r := range replicas {
		if r.PoolKind == "primary" {
			sawPrimary = true
			drv, ok := e.ForDriver(row.StorageDriver)
			if !ok {
				missingPrimary = true
				continue
			}
			key := r.RemoteKey
			candidates = append(candidates, objectstore.ReplicaCandidate{
				ReplicaID: r.ID,
				PoolKind:  "primary",
				NodeID:    r.NodeID,
				Open: func(ctx context.Context) (io.ReadCloser, error) {
					return drv.Open(ctx, key)
				},
				OpenRange: func(ctx context.Context, offset, length int64) (io.ReadCloser, error) {
					return drv.OpenRange(ctx, key, offset, length)
				},
				MarkCorrupt: markCorrupt(r.ID),
			})
			continue
		}
		if provider == nil {
			continue
		}
		nodeID := r.NodeID
		remoteKey := r.RemoteKey
		candidates = append(candidates, objectstore.ReplicaCandidate{
			ReplicaID: r.ID,
			PoolKind:  "managed",
			NodeID:    nodeID,
			Open: func(ctx context.Context) (io.ReadCloser, error) {
				return provider.OpenReplica(ctx, nodeID, remoteKey)
			},
			OpenRange: func(ctx context.Context, offset, length int64) (io.ReadCloser, error) {
				return provider.OpenReplicaRange(ctx, nodeID, remoteKey, offset, length)
			},
			MarkCorrupt: markCorrupt(r.ID),
		})
	}
	if !sawPrimary {
		drv, ok := e.ForDriver(row.StorageDriver)
		if !ok {
			missingPrimary = true
		} else {
			key := row.ObjectKey
			candidates = append(candidates, objectstore.ReplicaCandidate{
				PoolKind: "primary",
				NodeID:   "primary",
				Open: func(ctx context.Context) (io.ReadCloser, error) {
					return drv.Open(ctx, key)
				},
				OpenRange: func(ctx context.Context, offset, length int64) (io.ReadCloser, error) {
					return drv.OpenRange(ctx, key, offset, length)
				},
			})
		}
	}
	return candidates, missingPrimary
}

// DeleteBlob deletes all managed replicas before deleting the primary physical
// object and marking replica metadata deleted.
func (e *Extension) DeleteBlob(ctx context.Context, db sqlc.DBTX, blobID, primaryDriver, primaryKey string) error {
	q := sqlc.New(db)
	retained, err := q.MediaContentRetained(ctx, blobID)
	if err != nil {
		return err
	}
	if retained {
		return ErrStorage
	}
	replicas, err := q.ListActiveBlobReplicas(ctx, blobID)
	if err != nil {
		return err
	}
	provider := e.replicaProvider()
	var primaryIDs []string
	for _, r := range replicas {
		if r.PoolKind == "primary" {
			primaryIDs = append(primaryIDs, r.ID)
			continue
		}
		if provider == nil {
			return ErrStorage
		}
		if n, err := q.MarkStorageReplicaDeleting(ctx, r.ID); err != nil || n != 1 {
			if err == nil {
				err = ErrStorage
			}
			return err
		}
		if err := deleteManaged(ctx, q, provider, r.ID, r.NodeID, r.RemoteKey); err != nil {
			return err
		}
	}
	drv, ok := e.ForDriver(primaryDriver)
	if !ok {
		drv = e.Driver
	}
	if err := drv.Delete(ctx, primaryKey); err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	for _, id := range primaryIDs {
		if err := q.MarkStorageReplicaDeleted(ctx, id); err != nil {
			return err
		}
	}
	return nil
}
