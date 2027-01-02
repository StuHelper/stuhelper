package catalog

import (
	"context"
	"crypto/rand"
	"errors"
	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/StuHelper/stuhelper/backend/internal/testdb"
	"github.com/jackc/pgx/v5"
	"os"
	"strings"
	"sync"
	"testing"
)

type failedBodyStore struct {
	objectstore.Store
	root string
	stat error
}

func (s failedBodyStore) Staging() string                             { return s.root }
func (s failedBodyStore) Put(context.Context, string, *os.File) error { return objectstore.ErrStorage }
func (s failedBodyStore) Stat(context.Context, string) (int64, error) { return 0, s.stat }

func TestTeacherBodyImageQuotaPG18(t *testing.T) {
	ctx := t.Context()
	b := appcore.New(func(appcore.Config) []appcore.Extension { return nil })
	f := testdb.Open(t, b, appcore.Config{DevSeed: true, Origins: "http://localhost", CursorKey: rand.Text() + rand.Text()}, nil)
	if _, err := f.Owner.Exec(ctx, "INSERT INTO core.schools(slug,name,status) VALUES('east','East','active') ON CONFLICT DO NOTHING"); err != nil {
		t.Fatal(err)
	}
	var site string
	if err := f.Owner.QueryRow(ctx, `INSERT INTO core.teacher_homepage_sites(school_id,code,name,base_url,adapter_key)
 SELECT id,'quota','Faculty','https://faculty.example.edu/','faculty_v1' FROM core.schools WHERE slug='east' RETURNING id::text`).Scan(&site); err != nil {
		t.Fatal(err)
	}
	batch := func() *bodyBatch {
		return &bodyBatch{pool: f.Runtime, id: rand.Text(), site: site, pinned: map[string]bool{}}
	}
	arg := func(sha string, n int64) sqlc.CreateMediaBlobParams {
		return sqlc.CreateMediaBlobParams{Driver: "local", Sha: strings.Repeat(sha, 64), Size: n, StoredSize: n, ProtectionClass: "standard", Mime: "image/png"}
	}
	q := sqlc.New(f.Runtime)
	check := func(n int64) {
		t.Helper()
		r, err := q.HomepageQuota(ctx)
		if err != nil || r.UsedBytes != n || r.QuotaBytes != 2<<30 {
			t.Fatalf("quota %+v want %d: %v", r, n, err)
		}
	}
	for _, missing := range []bool{true, false} {
		s := failedBodyStore{root: t.TempDir(), stat: objectstore.ErrStorage}
		if missing {
			s.stat = objectstore.ErrNotFound
		}
		var created []string
		x := batch()
		if _, err := x.upload(ctx, &Extension{Storage: s}, arg("a", 1), []byte{1}, "", &created); !errors.Is(err, objectstore.ErrStorage) {
			t.Fatal(err)
		}
		if err := q.AbandonMediaBlob(ctx, created[0]); err != nil {
			t.Fatal(err)
		}
		if err := x.release(ctx); err != nil {
			t.Fatal(err)
		}
		if !missing {
			check(1)
			if err := q.MarkBlobDeleted(ctx, created[0]); err != nil {
				t.Fatal(err)
			}
			if err := x.release(ctx); err != nil {
				t.Fatal(err)
			}
		}
		check(0)
	}
	// Model pre-existing bytes without allocating a multi-gigabyte fixture.
	const limit = 2 << 30
	if _, err := f.Owner.Exec(ctx, "UPDATE core.homepage_body_quota SET used_bytes=2147483647"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	results := make(chan *bodyBatch, 2)
	for _, sha := range []string{"b", "c"} {
		wg.Go(func() {
			x := batch()
			r, err := x.reserve(ctx, arg(sha, 1), "")
			if err != nil {
				t.Error(err)
				return
			}
			if r.id != "" {
				if n, err := q.FinishBodyUpload(ctx, sqlc.FinishBodyUploadParams{Batch: x.id, Blob: r.id}); err != nil || n != 1 {
					t.Error(n, err)
				}
				results <- x
			}
		})
	}
	wg.Wait()
	close(results)
	if len(results) != 1 {
		t.Fatal("expected one admission at boundary")
	}
	x := <-results
	check(limit)
	if r, err := batch().reserve(ctx, arg("d", 1), ""); err != nil || r.id != "" {
		t.Fatal(r, err)
	}
	y := batch()
	for sha := range x.pinned {
		r, err := y.reserve(ctx, arg(sha[:1], 1), "")
		if err != nil || r.id == "" || r.uploading {
			t.Fatal(r, err)
		}
	}
	check(limit)
	abort := errors.New("rollback")
	if err := pgx.BeginFunc(ctx, f.Runtime, func(tx pgx.Tx) error {
		if err := y.publish(ctx, sqlc.New(tx), true); err != nil {
			return err
		}
		return abort
	}); !errors.Is(err, abort) {
		t.Fatal(err)
	}
	if err := y.release(ctx); err != nil {
		t.Fatal(err)
	}
	for _, v := range []*bodyBatch{x, batch()} {
		if err := v.publish(ctx, q, true); err != nil {
			t.Fatal(err)
		}
		if _, err := q.LockUnusedBlob(ctx, "local"); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("pinned GC %v", err)
		}
	}
	if err := batch().publish(ctx, q, true); err != nil {
		t.Fatal(err)
	}
	blob, err := q.LockUnusedBlob(ctx, "local")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = q.ClaimUnusedBlob(ctx, sqlc.ClaimUnusedBlobParams{Driver: "local", Candidate: blob}); err != nil {
		t.Fatal(err)
	}
	if err = q.MarkBlobDeleted(ctx, blob); err != nil {
		t.Fatal(err)
	}
	if err = x.release(ctx); err != nil {
		t.Fatal(err)
	}
	check(limit - 1)

	// Regression: an oversized image hitting quota must not block a subsequent
	// smaller image in the same batch that still fits within the 2 GiB budget.
	if _, err := f.Owner.Exec(ctx, "UPDATE core.homepage_body_quota SET used_bytes=$1, fallbacks=0", limit-10); err != nil {
		t.Fatal(err)
	}
	mixed := batch()
	if r, err := mixed.reserve(ctx, arg("e", 20), ""); err != nil || r.id != "" {
		t.Fatalf("oversized image should fall back: %+v %v", r, err)
	}
	small, err := mixed.reserve(ctx, arg("f", 10), "")
	if err != nil || small.id == "" {
		t.Fatalf("smaller image fitting budget was blocked: %+v %v", small, err)
	}
	if n, err := q.FinishBodyUpload(ctx, sqlc.FinishBodyUploadParams{Batch: mixed.id, Blob: small.id}); err != nil || n != 1 {
		t.Fatalf("finish small upload: %d %v", n, err)
	}
	check(limit)

	// Cross-site shared digest: Site 2 pins the same SHA-256 without charging
	// extra bytes, and retiring Site 1 does not release Site 2's pin.
	var site2 string
	if err := f.Owner.QueryRow(ctx, `INSERT INTO core.teacher_homepage_sites(school_id,code,name,base_url,adapter_key)
 SELECT id,'quota2','Faculty2','https://faculty2.example.edu/','faculty_v1' FROM core.schools WHERE slug='east' RETURNING id::text`).Scan(&site2); err != nil {
		t.Fatal(err)
	}
	if err := mixed.publish(ctx, q, true); err != nil {
		t.Fatal(err)
	}
	site2Batch := &bodyBatch{pool: f.Runtime, id: rand.Text(), site: site2, pinned: map[string]bool{}}
	reused, err := site2Batch.reserve(ctx, arg("f", 10), "")
	if err != nil || reused.id != small.id || reused.uploading {
		t.Fatalf("cross-site dedup failed: %+v %v", reused, err)
	}
	if err := site2Batch.publish(ctx, q, true); err != nil {
		t.Fatal(err)
	}
	check(limit)
	// Retire Site 1's pin across two complete snapshots; blob must stay protected by Site 2.
	for range 2 {
		if err := batch().publish(ctx, q, true); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := q.LockUnusedBlob(ctx, "local"); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("blob still pinned by site2 was unlocked for GC: %v", err)
	}

	// Regression: unverified deleting digest falls back cleanly without crashing
	// the refresh with ErrConflict; once GC marks the blob deleted, the next
	// reserve reaps the dead digest inline and admits the upload cleanly.
	if _, err := f.Owner.Exec(ctx, "UPDATE core.homepage_body_quota SET used_bytes=0, fallbacks=0"); err != nil {
		t.Fatal(err)
	}
	var created []string
	failStore := failedBodyStore{root: t.TempDir(), stat: objectstore.ErrStorage}
	failBatch := batch()
	if _, err := failBatch.upload(ctx, &Extension{Storage: failStore}, arg("9", 64), []byte{1}, "", &created); !errors.Is(err, objectstore.ErrStorage) {
		t.Fatal(err)
	}
	if err := q.AbandonMediaBlob(ctx, created[0]); err != nil {
		t.Fatal(err)
	}
	if err := failBatch.release(ctx); err != nil {
		t.Fatal(err)
	}
	check(64)
	rDeleting, err := batch().reserve(ctx, arg("9", 64), "")
	if err != nil || rDeleting.id != "" {
		t.Fatalf("deleting digest should fall back cleanly, got %+v %v", rDeleting, err)
	}
	check(64)
	if err := q.MarkBlobDeleted(ctx, created[0]); err != nil {
		t.Fatal(err)
	}
	rRecovered, err := batch().reserve(ctx, arg("9", 64), "")
	if err != nil || rRecovered.id == "" || !rRecovered.uploading {
		t.Fatalf("deleted digest should be reaped inline and re-admitted, got %+v %v", rRecovered, err)
	}
	check(64)
}
