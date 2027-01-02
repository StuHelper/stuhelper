package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/StuHelper/stuhelper/backend/internal/testdb"
	"github.com/jackc/pgx/v5"
)

type drainSource struct {
	app.StorageReplicaProvider
	data    []byte
	removed bool
}

func (s *drainSource) ListWritableNodes(context.Context, int64, []string) ([]app.ReplicaNode, error) {
	return nil, nil
}
func (s *drainSource) OpenReplica(context.Context, string, string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(s.data)), nil
}
func (s *drainSource) DeleteReplica(context.Context, string, string) error {
	s.removed = true
	return nil
}

func TestDrainAuthenticatesHealthyMetadataAndRepair(t *testing.T) {
	ctx := t.Context()
	e := NewAt(t.TempDir())
	f := testdb.Open(t, app.New(nil, e), app.Config{}, nil)
	e.managedReplicas = 1
	var err error
	e.keyring, err = objectstore.NewKeyring(strings.Repeat("unit-test-", 5), "")
	if err != nil {
		t.Fatal(err)
	}
	data := bytes.Repeat([]byte("test content"), 100000)
	sha := fmt.Sprintf("%x", sha256.Sum256(data))
	size := int64(len(data))
	stored, err := objectstore.SHCEStoredSize(size)
	if err != nil {
		t.Fatal(err)
	}
	q := sqlc.New(f.Runtime)
	blob, err := q.CreateMediaBlob(ctx, sqlc.CreateMediaBlobParams{Driver: "local", ProtectionClass: "restricted", Sha: sha, Size: size, StoredSize: stored, Mime: "text/plain"})
	if err != nil {
		t.Fatal(err)
	}
	src, err := os.CreateTemp(t.TempDir(), "src")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = src.Close() }()
	if _, err = src.Write(data); err != nil {
		t.Fatal(err)
	}
	if _, err = src.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	dst, err := os.CreateTemp(t.TempDir(), "dst")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dst.Close() }()
	env, err := e.EncryptBlobToFile(src, dst, blob.ID, size, sha)
	if err != nil {
		t.Fatal(err)
	}
	if err = q.InsertStorageEnvelope(ctx, sqlc.InsertStorageEnvelopeParams{BlobID: blob.ID, FormatVersion: env.FormatVersion, CipherSuite: env.CipherSuite, ChunkSize: env.ChunkSize, KeyID: env.KeyID, NoncePrefix: env.NoncePrefix[:], WrappedDek: env.WrappedDEK[:], HeaderSha256: env.HeaderSHA256}); err != nil {
		t.Fatal(err)
	}
	if _, err = q.UpsertPrimaryStorageReplica(ctx, blob.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = f.Owner.Exec(ctx, "UPDATE core.media_blobs SET state='ready' WHERE id=$1", blob.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = q.InsertManagedStorageReplica(ctx, sqlc.InsertManagedStorageReplicaParams{NodeID: "old", DriverKind: "local", RemoteKey: blob.ObjectKey, BlobID: blob.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err = q.MarkNodeReplicasDraining(ctx, "old"); err != nil {
		t.Fatal(err)
	}
	rows, err := q.ListDrainingReplicas(ctx, sqlc.ListDrainingReplicasParams{NodeID: "old", BatchLimit: 1})
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}
	ciphertext, err := os.ReadFile(dst.Name())
	if err != nil {
		t.Fatal(err)
	}
	source := &drainSource{data: bytes.Clone(ciphertext)}
	ciphertext[len(ciphertext)-1] ^= 1
	filename := filepath.Join(e.Root, blob.ObjectKey)
	if err = os.MkdirAll(filepath.Dir(filename), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filename, ciphertext, 0600); err != nil {
		t.Fatal(err)
	}
	// Same size, still marked healthy. A corrupt repair must keep the source.
	driver := e.Driver
	e.Driver = discardRepair{driver}
	if err = e.drainReplica(ctx, f.Runtime, source, q, rows[0]); err == nil || source.removed {
		t.Fatal("lost the final readable copy", err)
	}
	e.Driver = driver
	if err = e.drainReplica(ctx, f.Runtime, source, q, rows[0]); err != nil || !source.removed {
		t.Fatal(source.removed, err)
	}
	rc, err := e.OpenBlob(ctx, f.Runtime, blob.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rc.Close() }()
	got, err := io.ReadAll(rc)
	if err != nil || !bytes.Equal(data, got) {
		t.Fatal(len(got), err)
	}
}

type discardRepair struct{ Driver }

func (discardRepair) Put(context.Context, string, *os.File) error { return nil }

func TestStoragePlacementLeaseAndRecovery(t *testing.T) {
	f := testdb.Open(t, app.New(nil), app.Config{}, nil)
	ctx := t.Context()
	var blob, key string
	if err := f.Owner.QueryRow(ctx, `WITH b AS (SELECT uuidv7() AS id)
 INSERT INTO core.media_blobs(id,storage_driver,object_key,sha256,size_bytes,protection_class,stored_size_bytes,mime_type,state)
 SELECT id,'local','blobs/aa/'||id::text,repeat('a',64),1,'restricted',65,'text/plain','ready' FROM b
 RETURNING id::text,object_key`).Scan(&blob, &key); err != nil {
		t.Fatal(err)
	}
	q := sqlc.New(f.Runtime)
	arg := sqlc.InsertManagedStorageReplicaParams{NodeID: "managed", DriverKind: "local", BlobID: blob, RemoteKey: key}
	old, err := q.InsertManagedStorageReplica(ctx, arg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = q.InsertManagedStorageReplica(ctx, arg); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("stole live attempt", err)
	}
	if _, err = q.ClaimUnusedBlob(ctx, sqlc.ClaimUnusedBlobParams{Driver: "local", Candidate: blob}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("GC raced upload", err)
	}
	if _, err = f.Owner.Exec(ctx, "UPDATE core.storage_replicas SET updated_at=now()-interval '31 minutes' WHERE id=$1", old); err != nil {
		t.Fatal(err)
	}
	rows, err := q.ListActiveBlobReplicas(ctx, blob)
	if err != nil || len(rows) != 1 || !rows[0].LeaseExpired {
		t.Fatal(rows, err)
	}
	fresh, err := q.InsertManagedStorageReplica(ctx, arg)
	if err != nil || old == fresh {
		t.Fatal(old, fresh, err)
	}
	if n, err := q.MarkStorageReplicaHealthy(ctx, sqlc.MarkStorageReplicaHealthyParams{ID: old, RemoteKey: key}); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if n, err := q.MarkStorageReplicaHealthy(ctx, sqlc.MarkStorageReplicaHealthyParams{ID: fresh, RemoteKey: key}); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	repair, err := q.StartPrimaryRepair(ctx, blob)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = q.ClaimUnusedBlob(ctx, sqlc.ClaimUnusedBlobParams{Driver: "local", Candidate: blob}); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("GC raced repair", err)
	}
	if err = q.MarkStorageReplicaCorrupt(ctx, sqlc.MarkStorageReplicaCorruptParams{ID: repair, ErrCode: "test"}); err != nil {
		t.Fatal(err)
	}
	if _, err = q.ClaimUnusedBlob(ctx, sqlc.ClaimUnusedBlobParams{Driver: "local", Candidate: blob}); err != nil {
		t.Fatal(err)
	}
	if _, err = q.StartPrimaryRepair(ctx, blob); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("repair after GC", err)
	}
}

func TestDrainSkipsDeletingBlobWhenMediaGCPaused(t *testing.T) {
	ctx := t.Context()
	e := NewAt(t.TempDir())
	f := testdb.Open(t, app.New(nil, e), app.Config{}, nil)
	q := sqlc.New(f.Runtime)

	var blob, key string
	if err := f.Owner.QueryRow(ctx, `WITH b AS (SELECT uuidv7() AS id)
 INSERT INTO core.media_blobs(id,storage_driver,object_key,sha256,size_bytes,protection_class,stored_size_bytes,mime_type,state)
 SELECT id,'local','blobs/bb/'||id::text,repeat('b',64),1,'restricted',65,'text/plain','ready' FROM b
 RETURNING id::text,object_key`).Scan(&blob, &key); err != nil {
		t.Fatal(err)
	}
	if _, err := q.InsertManagedStorageReplica(ctx, sqlc.InsertManagedStorageReplicaParams{
		NodeID: "old", DriverKind: "local", RemoteKey: key, BlobID: blob,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.MarkNodeReplicasDraining(ctx, "old"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Owner.Exec(ctx, "UPDATE core.media_blobs SET state='deleting' WHERE id=$1", blob); err != nil {
		t.Fatal(err)
	}
	rows, err := q.ListDrainingReplicas(ctx, sqlc.ListDrainingReplicasParams{NodeID: "old", BatchLimit: 1})
	if err != nil || len(rows) != 1 {
		t.Fatal(rows, err)
	}

	source := &drainSource{}
	for _, envVal := range []string{"true", "invalid-fail-closed"} {
		t.Run("paused="+envVal, func(t *testing.T) {
			t.Setenv("STUHELPER_MEDIA_GC_PAUSED", envVal)
			if err := e.drainReplica(ctx, f.Runtime, source, q, rows[0]); err != nil {
				t.Fatal(err)
			}
			if source.removed {
				t.Fatalf("drainReplica deleted replica while STUHELPER_MEDIA_GC_PAUSED=%q", envVal)
			}
		})
	}

	t.Setenv("STUHELPER_MEDIA_GC_PAUSED", "")
	if err := e.drainReplica(ctx, f.Runtime, source, q, rows[0]); err != nil || !source.removed {
		t.Fatalf("expected unpaused drainReplica to remove deleting-blob replica, removed=%v err=%v", source.removed, err)
	}
}
