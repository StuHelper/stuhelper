package media

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/domains/storage"
	"github.com/StuHelper/stuhelper/backend/internal/testdb"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type deleting struct {
	storage.Driver
	pool        *pgxpool.Pool
	t           *testing.T
	replacement string
}

func (d *deleting) Delete(ctx context.Context, key string) error {
	// A pool of one cannot run this statement if the GC claim holds a connection.
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var state string
	if err := d.pool.QueryRow(ctx, "SELECT state FROM core.media_blobs WHERE object_key=$1", key).Scan(&state); err != nil || state != "deleting" {
		d.t.Fatal(state, err)
	}
	if d.replacement == "" {
		err := d.pool.QueryRow(ctx, `WITH replacement AS (SELECT uuidv7() id,sha256 FROM core.media_blobs WHERE object_key=$1)
 INSERT INTO core.media_blobs(id,storage_driver,object_key,sha256,size_bytes,stored_size_bytes,mime_type,ref_count,state)
 SELECT id,'local','blobs/'||left(sha256,2)||'/'||id::text,sha256,6,6,'text/plain',1,'ready' FROM replacement RETURNING object_key`, key).Scan(&d.replacement)
		if err != nil || key == d.replacement {
			d.t.Fatal(err, key)
		}
	}
	return storage.ErrNotFound
}
func mediaFixture(t *testing.T) (*Extension, *pgxpool.Pool) {
	t.Helper()
	ctx := t.Context()
	s := storage.NewAt(t.TempDir())
	m := &Extension{Storage: s}
	fixture := testdb.Open(t, app.New(nil, s, m), app.Config{}, &mediaTemplate)
	cfg := fixture.Runtime.Config()
	cfg.MaxConns = 1
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return m, p
}
func TestTwoPhaseGCAndExpiry(t *testing.T) {
	ctx := t.Context()
	m, p := mediaFixture(t)
	s := m.Storage.(*storage.Extension)
	d := &deleting{Driver: s.Driver, pool: p, t: t}
	s.Driver = d
	_, err := p.Exec(ctx, `WITH old AS (SELECT uuidv7() id,repeat('a',64) sha UNION ALL SELECT uuidv7(),repeat('b',64))
 INSERT INTO core.media_blobs(id,storage_driver,object_key,sha256,size_bytes,stored_size_bytes,mime_type,state,updated_at)
 SELECT id,'local','blobs/'||left(sha,2)||'/'||id::text,sha,6,6,'text/plain',CASE WHEN left(sha,1)='a' THEN 'ready' ELSE 'deleting' END,now()-interval '11 minutes' FROM old`)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("paused leaves both ready and deleting blobs untouched", func(t *testing.T) {
		t.Setenv("STUHELPER_MEDIA_GC_PAUSED", "true")
		if err := m.gc(ctx, p); err != nil {
			t.Fatal(err)
		}
		if err := s.GCReplicas(ctx, nil, ""); err != nil {
			t.Fatal(err)
		}
		var untouched bool
		if err := p.QueryRow(ctx, "SELECT count(*) FILTER (WHERE state='ready')=1 AND count(*) FILTER (WHERE state='deleting')=1 FROM core.media_blobs").Scan(&untouched); err != nil || !untouched || d.replacement != "" {
			t.Fatal(untouched, err)
		}
	})
	if err = m.gc(ctx, p); err != nil {
		t.Fatal(err)
	}
	var n int
	if err = p.QueryRow(ctx, "SELECT count(*) FROM core.media_blobs WHERE state='deleted'").Scan(&n); err != nil || n != 2 || d.replacement == "" {
		t.Fatal(n, err)
	}
	var id string
	err = p.QueryRow(ctx, `WITH u AS(INSERT INTO identity.users(username,display_name) VALUES('tester','Tester') RETURNING id),k AS(SELECT uuidv7() id)
 INSERT INTO core.media_uploads(id,owner_id,purpose,filename,declared_size,staging_key,state,expires_at) SELECT k.id,u.id,'resource_file','notes.txt',10,k.id::text,'open',now()-interval '1 hour' FROM u,k RETURNING staging_key`).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(s.Staging(), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.Staging(), id)
	if err = os.WriteFile(path, []byte("123"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Run("paused preserves expired upload", func(t *testing.T) {
		t.Setenv("STUHELPER_MEDIA_GC_PAUSED", "true")
		if err := m.expire(ctx, p); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	})
	if err = m.expire(ctx, p); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}
func TestFileSafety(t *testing.T) {
	for _, n := range []string{"", "/escape", "../etc", "x\\y", "x\x00.pdf", "NUL.txt", "aux", "bad.", "x.SvG", strings.Repeat("a", 241)} {
		if attachment.ValidName(n) {
			t.Fatal(n)
		}
	}
	for _, m := range []string{"image/svg+xml", "image/tiff", "text/html", "application/zip"} {
		if attachment.Safe(m) {
			t.Fatal(m)
		}
	}
}

type abortAfterPut struct {
	storage.Driver
	pool    *pgxpool.Pool
	id, key string
}

func (d *abortAfterPut) Put(ctx context.Context, key string, f *os.File) error {
	if err := d.Driver.Put(ctx, key, f); err != nil {
		return err
	}
	d.key = key
	_, err := d.pool.Exec(ctx, "UPDATE core.media_uploads SET state='aborted' WHERE id=$1", d.id)
	return err
}

func TestFailedAttachRetryAndStagingExpiry(t *testing.T) {
	ctx := t.Context()
	m, p := mediaFixture(t)
	var uid string
	if err := p.QueryRow(ctx, "INSERT INTO identity.users(username,display_name) VALUES('tester','Tester') RETURNING id::text").Scan(&uid); err != nil {
		t.Fatal(err)
	}
	const data = "abcdef"
	f, err := os.CreateTemp(t.TempDir(), "chunk")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err = f.WriteString(data); err != nil {
		t.Fatal(err)
	}
	newUpload := func() Upload {
		t.Helper()
		u := Upload{Filename: "notes.txt", Size: int64(len(data)), MIME: "text/plain", SHA: fmt.Sprintf("%x", sha256.Sum256([]byte(data)))}
		if err := p.QueryRow(ctx, `WITH k AS(SELECT uuidv7() id) INSERT INTO core.media_uploads(id,owner_id,purpose,filename,declared_size,staging_key,state)
 SELECT id,$1,'resource_file',$2,$3,id::text,'completing' FROM k RETURNING id::text`, uid, u.Filename, u.Size).Scan(&u.ID); err != nil {
			t.Fatal(err)
		}
		return u
	}
	failed := newUpload()
	d := &abortAfterPut{Driver: m.Storage.(*storage.Extension).Driver, pool: p, id: failed.ID}
	m.Storage.(*storage.Extension).Driver = d
	if err = m.complete(ctx, p, &failed, f, uid, "resource_file"); !errors.Is(err, pgx.ErrNoRows) || d.key == "" || failed.State == "ready" {
		t.Fatal(failed, d.key, err)
	}
	m.Storage.(*storage.Extension).Driver = d.Driver
	retry, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	first, second := newUpload(), newUpload()
	second.MIME = "text/markdown"
	for _, u := range []*Upload{&first, &second} {
		if err = m.complete(retry, p, u, f, uid, "resource_file"); err != nil || u.State != "ready" {
			t.Fatal(u, err)
		}
	}
	var mime string
	if err = p.QueryRow(ctx, "SELECT mime_type FROM core.media_assets WHERE id=$1", second.Asset).Scan(&mime); err != nil || mime != second.MIME {
		t.Fatal(mime, err)
	}
	var key string
	if err = p.QueryRow(ctx, "SELECT object_key FROM core.media_blobs WHERE sha256=$1 AND state='ready' AND ref_count=2", first.SHA).Scan(&key); err != nil || key == d.key {
		t.Fatal(key, err)
	}
	// Force a second expiry batch of references to the same blob.
	if _, err = p.Exec(ctx, `WITH extra AS (INSERT INTO core.media_assets(owner_id,blob_id,purpose,filename,mime_type,size_bytes,sha256,state,created_at)
 SELECT owner_id,blob_id,purpose,filename,mime_type,size_bytes,sha256,state,now()-interval '26 hours'
 FROM core.media_assets CROSS JOIN generate_series(1,200) WHERE id=$1 RETURNING blob_id)
 UPDATE core.media_blobs SET ref_count=ref_count+200 WHERE id IN (SELECT blob_id FROM extra)`, first.Asset); err != nil {
		t.Fatal(err)
	}
	for i, u := range []Upload{first, second} {
		if _, err = p.Exec(ctx, "UPDATE core.media_assets SET created_at=now()-interval '25 hours' WHERE id=$1", u.Asset); err != nil {
			t.Fatal(err)
		}
		if err = m.expire(ctx, p); err != nil {
			t.Fatal(err)
		}
		var refs int
		if err = p.QueryRow(ctx, "SELECT b.ref_count FROM core.media_assets a JOIN core.media_blobs b ON b.id=a.blob_id WHERE a.id=$1 AND a.state='deleted'", u.Asset).Scan(&refs); err != nil || refs != 1-i {
			t.Fatal(refs, err)
		}
		if err = m.gc(ctx, p); err != nil {
			t.Fatal(err)
		}
		if _, err = m.Storage.Stat(ctx, d.key); !errors.Is(err, storage.ErrNotFound) {
			t.Fatal("orphan not collected", err)
		}
		_, err = m.Storage.Stat(ctx, key)
		if i == 0 && err != nil || i == 1 && !errors.Is(err, storage.ErrNotFound) {
			t.Fatal(i, err)
		}
	}
}

func TestCommunityImageReferences(t *testing.T) {
	ctx := t.Context()
	m, p := mediaFixture(t)
	var uid, post, asset string
	err := p.QueryRow(ctx, `WITH u AS (INSERT INTO identity.users(username,display_name) VALUES('tester','Tester') RETURNING id),
 s AS (INSERT INTO core.schools(slug,name) VALUES('test','Test') RETURNING id),
 post AS (INSERT INTO core.community_posts(school_id,short_code,author_id,zone,channel,title,body,state)
 SELECT s.id,'9111111111',u.id,'square','team','Title','Body','published' FROM u,s RETURNING id),
 k AS (SELECT uuidv7() id), b AS (INSERT INTO core.media_blobs(id,storage_driver,object_key,sha256,size_bytes,stored_size_bytes,mime_type,ref_count,state)
 SELECT id,'local','blobs/aa/'||id::text,repeat('a',64),8,8,'image/png',1,'ready' FROM k RETURNING *),
 asset AS (INSERT INTO core.media_assets(owner_id,blob_id,purpose,filename,mime_type,size_bytes,sha256,state,created_at)
 SELECT u.id,b.id,'community_image','image.png',b.mime_type,b.size_bytes,b.sha256,'staging',now()-interval '26 hours' FROM u,b RETURNING id),
 image AS (INSERT INTO core.community_post_images(post_id,sort_order,media_asset_id) SELECT post.id,0,asset.id FROM post,asset)
 SELECT u.id::text,post.id::text,asset.id::text FROM u,post,asset`).Scan(&uid, &post, &asset)
	if err != nil {
		t.Fatal(err)
	}
	check := func(want string, refs int) {
		t.Helper()
		var state string
		var n int
		err := p.QueryRow(ctx, "SELECT a.state,b.ref_count FROM core.media_assets a JOIN core.media_blobs b ON b.id=a.blob_id WHERE a.id=$1", asset).Scan(&state, &n)
		if err != nil || n != refs || state != want {
			t.Fatal(state, n, err)
		}
	}
	if err = m.expire(ctx, p); err != nil {
		t.Fatal(err)
	}
	check("staging", 1)
	if _, err = p.Exec(ctx, "UPDATE core.media_assets SET state='active',module='community',target_id=$2 WHERE id=$1", asset, post); err != nil {
		t.Fatal(err)
	}
	release := func(module string) {
		t.Helper()
		if err := pgx.BeginFunc(ctx, p, func(tx pgx.Tx) error { return attachment.Release(ctx, tx, uid, module, post) }); err != nil {
			t.Fatal(err)
		}
	}
	release("community")
	check("active", 1)
	if _, err = p.Exec(ctx, "DELETE FROM core.community_post_images WHERE post_id=$1", post); err != nil {
		t.Fatal(err)
	}
	release("resources")
	check("active", 1)
	release("community")
	release("community")
	check("deleted", 0)
}

type controlledPut struct {
	storage.Driver
	started, release chan struct{}
	fail             bool
}

func (d *controlledPut) Put(ctx context.Context, key string, f *os.File) error {
	if d.fail {
		return storage.ErrStorage
	}
	close(d.started)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-d.release:
	}
	return d.Driver.Put(ctx, key, f)
}

func TestConcurrentUploadAndFailedPut(t *testing.T) {
	m, p := mediaFixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var uid string
	if err := p.QueryRow(ctx, "INSERT INTO identity.users(username,display_name) VALUES('tester','Tester') RETURNING id::text").Scan(&uid); err != nil {
		t.Fatal(err)
	}
	file, err := os.CreateTemp(t.TempDir(), "blob")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if _, err = file.WriteString("hello"); err != nil {
		t.Fatal(err)
	}
	upload := func() Upload {
		u := Upload{Filename: "test.txt", Size: 5, MIME: "text/plain", SHA: fmt.Sprintf("%x", sha256.Sum256([]byte("hello")))}
		if err := p.QueryRow(ctx, `WITH k AS (SELECT uuidv7() id)
 INSERT INTO core.media_uploads(id,owner_id,purpose,filename,declared_size,staging_key,state)
 SELECT id,$1,'resource_file',$2,5,id::text,'completing' FROM k RETURNING id::text`, uid, u.Filename).Scan(&u.ID); err != nil {
			t.Fatal(err)
		}
		return u
	}
	d := &controlledPut{Driver: m.Storage.(*storage.Extension).Driver, fail: true, started: make(chan struct{}), release: make(chan struct{})}
	m.Storage.(*storage.Extension).Driver = d
	failed := upload()
	if err := m.complete(ctx, p, &failed, file, uid, "resource_file"); !errors.Is(err, storage.ErrStorage) {
		t.Fatal(err)
	}
	var state string
	if err := p.QueryRow(ctx, "SELECT state FROM core.media_blobs WHERE sha256=$1", failed.SHA).Scan(&state); err != nil || state != "deleting" {
		t.Fatal(state, err)
	}
	d.fail = false
	a, b := upload(), upload()
	done := make(chan error, 2)
	go func() { done <- m.complete(ctx, p, &a, file, uid, "resource_file") }()
	select {
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	case <-d.started:
	}
	// The fixture has one connection. Wait for a competing resolution transaction
	// to finish while Put is held, so the second uploader must observe uploading.
	acquired := p.Stat().AcquireCount()
	go func() { done <- m.complete(ctx, p, &b, file, uid, "resource_file") }()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for p.Stat().AcquireCount() == acquired || p.Stat().AcquiredConns() != 0 {
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-tick.C:
		}
	}
	close(d.release)
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if a.State != "ready" || b.State != "ready" || a.Asset == b.Asset {
		t.Fatal(a, b)
	}
	var refs int
	if err := p.QueryRow(ctx, "SELECT ref_count FROM core.media_blobs WHERE sha256=$1 AND state='ready'", a.SHA).Scan(&refs); err != nil || refs != 2 {
		t.Fatal(refs, err)
	}
}

var mediaTemplate testpg.Template

func TestMain(m *testing.M) { testpg.Run(m) }
