package wiki

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/storage"
	"github.com/StuHelper/stuhelper/backend/internal/testdb"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

func TestWikiBatchActionsAreArrays(t *testing.T) {
	specs := (&Extension{}).KindSpecs()
	want := map[string]string{"wiki_report": "[]", "wiki_submit": `["reject"]`}
	for _, s := range specs {
		b, err := json.Marshal(s)
		var m map[string]json.RawMessage
		if err != nil || json.Unmarshal(b, &m) != nil || string(m["batch_actions"]) != want[s.Kind] {
			t.Fatalf("%s: %s %v", s.Kind, b, err)
		}
		delete(want, s.Kind)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}

func TestImportBlobLockOrderAndWithdrawnImageLifetime(t *testing.T) {
	s := storage.NewAt(t.TempDir())
	f := testdb.Open(t, app.New(nil, s), app.Config{}, nil)
	ctx := t.Context()
	_, err := f.Owner.Exec(ctx, `
 WITH objects(id,sha) AS (VALUES
 ('10000000-0000-4000-8000-000000000001'::uuid,repeat('b',64)),
 ('10000000-0000-4000-8000-000000000002'::uuid,repeat('a',64)))
 INSERT INTO core.media_blobs(id,storage_driver,object_key,sha256,size_bytes,stored_size_bytes,mime_type,state)
 SELECT id,'local','blobs/'||left(sha,2)||'/'||id::text,sha,1,1,'image/png','ready' FROM objects`)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := f.Runtime.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	a, b, c := strings.Repeat("a", 64), strings.Repeat("b", 64), strings.Repeat("c", 64)
	blobs, err := sqlc.New(tx).WikiLockImportBlobs(ctx, sqlc.WikiLockImportBlobsParams{Driver: "local", ProtectionClass: "standard", Digests: []string{a, b, c}})
	if err != nil || len(blobs) != 2 || blobs[0].Sha256 != b || blobs[1].Sha256 != a {
		t.Fatal(blobs, err)
	}
	tag, err := f.Owner.Exec(ctx, "SELECT id FROM core.media_blobs ORDER BY id FOR UPDATE SKIP LOCKED")
	if err != nil || tag.RowsAffected() != 0 {
		t.Fatal(tag, err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var page, task, submission, uid string
	err = f.Owner.QueryRow(ctx, `
 WITH u AS (INSERT INTO identity.users(username,display_name) VALUES('author','Author') RETURNING id),
 s AS (INSERT INTO core.schools(slug,name) VALUES('test','Test') RETURNING id),
 section AS (INSERT INTO core.wiki_sections(school_id,slug,names) SELECT id,'test','{"zh-CN":"Test"}' FROM s RETURNING id,school_id),
 p AS (INSERT INTO core.wiki_pages(school_id,section_id,short_code,creator_id) SELECT school_id,section.id,'1234567890',u.id FROM section,u RETURNING *),
 t AS (INSERT INTO platform.moderation_tasks(ticket_no,school_id,module,group_id,content_kind,target_id) SELECT 'RV260101123456',school_id,'wiki','wiki.'||section_id::text,'wiki_submit',id FROM p RETURNING id),
 sub AS (INSERT INTO core.wiki_submissions(task_id,page_id,author_id,title,markdown,summary,content_hash) SELECT t.id,p.id,p.creator_id,'A','A','A',decode(repeat('00',32),'hex') FROM t,p RETURNING id),
 ref AS (UPDATE core.media_blobs SET ref_count=1 WHERE sha256=repeat('a',64) RETURNING *),
 a AS (INSERT INTO core.media_assets(owner_id,blob_id,purpose,filename,mime_type,size_bytes,sha256,state,module,target_id,school_id)
 SELECT p.creator_id,ref.id,'wiki_image','image.png','image/png',1,ref.sha256,'active','wiki',p.id,p.school_id FROM p,ref RETURNING id,target_id),
 i AS (INSERT INTO core.wiki_images(page_id,asset_id,width,height) SELECT target_id,id,1,1 FROM a RETURNING *),
 rel AS (INSERT INTO core.wiki_submission_images SELECT i.page_id,sub.id,i.asset_id FROM i,sub)
 SELECT p.id::text,t.id::text,sub.id::text,u.id::text FROM p,t,sub,u`).Scan(&page, &task, &submission, &uid)
	if err != nil {
		t.Fatal(err)
	}
	if err = pgx.BeginFunc(ctx, f.Runtime, func(tx pgx.Tx) error { return withdrawSubmission(ctx, tx, task) }); err != nil {
		t.Fatal(err)
	}
	q := sqlc.New(f.Runtime)
	pages := []string{page}
	cleanup := func() {
		t.Helper()
		if err := q.WikiPurgeExpired(ctx, pages); err != nil {
			t.Fatal(err)
		}
		if err := (&orphanWorker{pool: f.Runtime}).Work(ctx, &river.Job[orphanImages]{Args: orphanImages{pages}}); err != nil {
			t.Fatal(err)
		}
	}
	cleanup()
	images, err := q.WikiPrivateImages(ctx, sqlc.WikiPrivateImagesParams{School: "test", Uid: uid, Submission: submission})
	if err != nil || len(images) != 1 {
		t.Fatal(images, err)
	}
	if _, err = f.Owner.Exec(ctx, "UPDATE platform.moderation_tasks SET updated_at=now()-interval '31 days' WHERE id=$1", task); err != nil {
		t.Fatal(err)
	}
	if err := q.WikiPurgeExpired(ctx, pages); err != nil {
		t.Fatal(err)
	}
	// Simulate exhaustion of the orphan job. Only the hourly job can
	// discover the dangling image now that the proposal has disappeared.
	t.Run("media gc pause skips wiki orphan and expiry cleanup", func(t *testing.T) {
		t.Setenv("STUHELPER_MEDIA_GC_PAUSED", "true")
		if err := (&orphanWorker{pool: f.Runtime}).Work(ctx, &river.Job[orphanImages]{Args: orphanImages{pages}}); err != nil {
			t.Fatal(err)
		}
		if err := (&expiryWorker{pool: f.Runtime}).Work(ctx, nil); err != nil {
			t.Fatal(err)
		}
		var refs int
		if err := f.Owner.QueryRow(ctx, "SELECT ref_count FROM core.media_blobs WHERE sha256=$1", a).Scan(&refs); err != nil || refs != 1 {
			t.Fatalf("expected ref_count=1 while paused, got %d (%v)", refs, err)
		}
	})
	for range 2 {
		if err := (&expiryWorker{pool: f.Runtime}).Work(ctx, nil); err != nil {
			t.Fatal(err)
		}
	}
	var refs int
	if err = f.Owner.QueryRow(ctx, "SELECT ref_count FROM core.media_blobs WHERE sha256=$1", a).Scan(&refs); err != nil || refs != 0 {
		t.Fatal(refs, err)
	}
}
