package media

import (
	"context"
	"errors"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/storage"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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
 INSERT INTO core.media_blobs(id,storage_driver,object_key,sha256,size_bytes,mime_type,ref_count,state)
 SELECT id,'local','blobs/'||left(sha256,2)||'/'||id::text,sha256,6,'text/plain',1,'ready' FROM replacement RETURNING object_key`, key).Scan(&d.replacement)
		if err != nil || key == d.replacement {
			d.t.Fatal(err, key)
		}
	}
	return storage.ErrNotFound
}
func TestTwoPhaseGCAndExpiry(t *testing.T) {
	ctx := t.Context()
	db := testpg.New(t)
	t.Setenv("STUHELPER_STORAGE_ROOT", t.TempDir())
	s := storage.New()
	m := &Extension{Storage: s}
	builder := app.New(nil, s, m)
	c := app.Config{DatabaseURL: db.Owner, RuntimeRole: db.Role}
	if err := builder.Migrate(ctx, c); err != nil {
		t.Fatal(err)
	}
	owner, err := app.Open(ctx, db.Owner)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	if _, err = owner.Exec(ctx, builder.PrintGrants(c)); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(db.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	p, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	d := &deleting{Driver: s.Driver, pool: p, t: t}
	s.Driver = d
	_, err = p.Exec(ctx, `WITH old AS (SELECT uuidv7() id,repeat('a',64) sha UNION ALL SELECT uuidv7(),repeat('b',64))
 INSERT INTO core.media_blobs(id,storage_driver,object_key,sha256,size_bytes,mime_type,state,updated_at)
 SELECT id,'local','blobs/'||left(sha,2)||'/'||id::text,sha,6,'text/plain',CASE WHEN left(sha,1)='a' THEN 'ready' ELSE 'deleting' END,now()-interval '11 minutes' FROM old`)
	if err != nil {
		t.Fatal(err)
	}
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
	if err = m.expire(ctx, p); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}
func TestFileSafety(t *testing.T) {
	for _, n := range []string{"", "/escape", "../etc", "x\\y", "x\x00.pdf", "NUL.txt", "aux", "bad.", strings.Repeat("a", 241)} {
		if ValidName(n) {
			t.Fatal(n)
		}
	}
	for _, m := range []string{"image/svg+xml", "image/tiff", "text/html", "application/zip"} {
		if Safe(m) {
			t.Fatal(m)
		}
	}
}
