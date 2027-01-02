package db_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/db"
	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/StuHelper/stuhelper/backend/pkg/app"
	"github.com/StuHelper/stuhelper/backend/pkg/retention"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func TestRetentionUpgradeAndGrants(t *testing.T) {
	ctx := t.Context()
	d := testpg.New(t)
	owner := grantPool(t, d.Owner)
	files, err := fs.Sub(db.Migrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	conn := stdlib.OpenDBFromPool(owner)
	defer func() { _ = conn.Close() }()
	g, err := goose.NewProvider(goose.DialectPostgres, conn, files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = g.Up(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = g.Down(ctx); err != nil {
		t.Fatal(err)
	}
	grantCheck(t, owner, "SELECT to_regclass('core.catalog_import_runs') IS NULL AND to_regclass('core.homepage_body_pins') IS NULL")
	if _, err = g.Down(ctx); err != nil {
		t.Fatal(err)
	}
	grantCheck(t, owner, "SELECT to_regclass('core.media_holds') IS NULL")
	if _, err = g.Up(ctx); err != nil {
		t.Fatal(err)
	}
	b := app.New()
	cfg := app.Config{DatabaseURL: d.Owner, RuntimeRole: d.Role}
	if err = b.Migrate(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	grantExec(t, owner, b.PrintGrants(cfg))
	runtime := grantPool(t, d.Runtime)
	if err = b.VerifyCatalogGrants(ctx, runtime, d.Role); err != nil {
		t.Fatal(err)
	}
	grantExec(t, owner, "ALTER TABLE core.media_blobs DISABLE TRIGGER media_blob_retained")
	if err := b.VerifyCatalogGrants(ctx, runtime, d.Role); err == nil || !strings.Contains(err.Error(), "media_blob_retained") {
		t.Fatalf("disabled trigger not detected: %v", err)
	}
	grantExec(t, owner, "ALTER TABLE core.media_blobs ENABLE TRIGGER media_blob_retained")
	var id, blob string
	err = owner.QueryRow(ctx, `WITH b AS (INSERT INTO core.media_blobs(id,storage_driver,object_key,sha256,size_bytes,stored_size_bytes,mime_type,state,ref_count)
 SELECT id,'local','blobs/aa/'||id,repeat('a',64),8,8,'image/png','ready',1 FROM (SELECT uuidv7() id) x RETURNING id)
 INSERT INTO core.media_assets(blob_id,purpose,filename,mime_type,size_bytes,sha256,state,module,target_id)
 SELECT id,'teacher_homepage_image','photo.png','image/png',8,repeat('a',64),'active','teacher_homepage',id FROM b RETURNING id::text,blob_id::text`).Scan(&id, &blob)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := objectstore.NewKeyring(strings.Repeat("synthetic-test-only-", 3), "")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	var holds []retention.Hold
	for i, scope := range []string{"content", "version", "audit", "event", "replay"} {
		h := retention.Hold{ID: fmt.Sprintf("09999999-9999-7000-8000-%012d", i+1), ObjectKey: id, CaseRef: "case", Scope: scope, Basis: "test", Purpose: "evidence", EndCondition: "review", ReviewAt: now, ExpiresAt: now.Add(time.Hour)}
		if i < 2 {
			h.Assets = []string{id}
		} else {
			h.Evidence = []byte(`{"sample":true}`)
		}
		for range 2 {
			if err := pgx.BeginFunc(ctx, runtime, func(tx pgx.Tx) error { return retention.Preserve(ctx, tx, keys, h) }); err != nil {
				t.Fatal(scope, err)
			}
		}
		holds = append(holds, h)
	}
	grantCheck(t, runtime, `SELECT count(*)=5 AND count(evidence_enc)=3 AND bool_and(position('sample'::bytea IN evidence_enc)=0) FROM core.media_holds`)
	grantReject(t, owner, "DELETE FROM core.media_assets", "23514")
	grantReject(t, owner, "DELETE FROM core.media_blobs", "23514")
	grantReject(t, runtime, "UPDATE core.media_holds SET case_ref='other'", "23514")
	q := sqlc.New(runtime)
	testCapture(t, runtime, keys, holds[2], holds[4])
	holds[0] = testConcurrentRelease(t, runtime, keys, holds[0], blob)
	grantCheck(t, runtime, `SELECT a.released_at IS NOT NULL AND a.cleanup_started_at IS NULL AND b.ref_count=1 FROM core.media_assets a JOIN core.media_blobs b ON b.id=a.blob_id`)
	if _, err = q.LockUnusedBlob(ctx, "local"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal(err)
	}
	if err := pgx.BeginFunc(ctx, runtime, func(tx pgx.Tx) error { return retention.Release(ctx, tx, holds[0].ID, holds[0].CaseRef) }); err != nil {
		t.Fatal(err)
	}
	for _, want := range []int64{1, 0} {
		if n, err := q.ResumeReleasedAssets(ctx); err != nil || n != want {
			t.Fatal(n, err)
		}
	}
	grantReject(t, owner, "DELETE FROM core.media_assets", "23514")
	if err = pgx.BeginTxFunc(ctx, runtime, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		queries := sqlc.New(tx)
		candidate, err := queries.LockUnusedBlob(ctx, "local")
		if err != nil {
			return err
		}
		_, err = queries.ClaimUnusedBlob(ctx, sqlc.ClaimUnusedBlobParams{Candidate: candidate, Driver: "local"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	late := holds[0]
	late.ID = "09999999-9999-7000-8000-000000000009"
	late.CaseRef = "late"
	if err = pgx.BeginFunc(ctx, runtime, func(tx pgx.Tx) error { return retention.Preserve(ctx, tx, keys, late) }); err == nil {
		t.Fatal("late content hold accepted")
	}
	if err = q.MarkBlobDeleted(ctx, blob); err != nil {
		t.Fatal(err)
	}
	grantCheck(t, runtime, "SELECT cleaned_at IS NOT NULL FROM core.media_assets")
}

func testCapture(t *testing.T, runtime *pgxpool.Pool, keys retention.Keyring, audit, replay retention.Hold) {
	t.Helper()
	ctx := t.Context()
	grantExec(t, runtime, `INSERT INTO platform.idempotency_replays(scope,idempotency_key,request_hash,status_code,response_body,expires_at)
 VALUES ('test','short-lived','abc',201,'{"sample":true}',now()-interval '1 minute')`)
	audit.ID, replay.ID = "09999999-9999-7000-8000-000000000006", "09999999-9999-7000-8000-000000000007"
	audit.CaseRef, replay.CaseRef = "snapshot", "snapshot"
	err := pgx.BeginFunc(ctx, runtime, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `WITH u AS (INSERT INTO identity.users(username,display_name) VALUES ('custodian','Test') RETURNING id)
 INSERT INTO platform.audit_logs(actor_id,action,target_type,target_id,after_value,reason)
 SELECT id,'test','asset','test','{"sample":true}','test' FROM u RETURNING id::text`).Scan(&audit.ObjectKey); err != nil {
			return err
		}
		if err := retention.Capture(ctx, tx, keys, audit, "", ""); err != nil {
			return err
		}
		return retention.Capture(ctx, tx, keys, replay, "test", "short-lived")
	})
	if err != nil {
		t.Fatal(err)
	}
	grantCheck(t, runtime, `SELECT expires_at<now() FROM platform.idempotency_replays WHERE scope='test'`)
	grantExec(t, runtime, `DELETE FROM platform.idempotency_replays WHERE scope='test'`)
	grantCheck(t, runtime, `SELECT count(*)=2 AND bool_and(position('sample'::bytea IN evidence_enc)=0) FROM core.media_holds WHERE case_ref='snapshot'`)
}

// Begin unlinking with a snapshot that cannot yet see the new pin. The asset
// trigger must use the post-lock snapshot before deducting the physical reference.
func testConcurrentRelease(t *testing.T, runtime *pgxpool.Pool, keys retention.Keyring, pin retention.Hold, blob string) retention.Hold {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if err := pgx.BeginFunc(ctx, runtime, func(tx pgx.Tx) error { return retention.Release(ctx, tx, pin.ID, pin.CaseRef) }); err != nil {
		t.Fatal(err)
	}
	pin.ID, pin.CaseRef = "09999999-9999-7000-8000-000000000008", "concurrent"
	tx, err := runtime.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err = retention.Preserve(ctx, tx, keys, pin); err != nil {
		t.Fatal(err)
	}
	conn, err := runtime.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	pid := conn.Conn().PgConn().PID()
	done := make(chan error, 1)
	go func() {
		defer conn.Release()
		done <- sqlc.New(conn).ReleaseMediaAssets(ctx, sqlc.ReleaseMediaAssetsParams{Module: "teacher_homepage", Targets: []string{blob}})
	}()
	for {
		var waiting bool
		if err := tx.QueryRow(ctx, "SELECT pg_backend_pid()=ANY(pg_blocking_pids($1))", pid).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("asset lock not observed: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	return pin
}
