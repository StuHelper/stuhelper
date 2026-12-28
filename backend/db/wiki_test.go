package db_test

import (
	"io/fs"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db"
	"github.com/StuHelper/stuhelper/backend/pkg/app"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func TestWikiMigrationRoundTrip(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	d := testpg.New(t)
	owner, err := app.Open(ctx, d.Owner)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	conn := stdlib.OpenDBFromPool(owner)
	defer func() { _ = conn.Close() }()
	files, err := fs.Sub(db.Migrations, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	g, err := goose.NewProvider(goose.DialectPostgres, conn, files)
	if err != nil {
		t.Fatal(err)
	}
	// Compare the real definitions on both passes, including the preexisting
	// constraints, indexes and view that the down migration must restore.
	snapshot := func() string {
		t.Helper()
		var schema string
		err := owner.QueryRow(ctx, `WITH relations AS (
 SELECT c.oid,c.oid::regclass::text AS name,relkind FROM pg_class c
 WHERE relnamespace IN ('core'::regnamespace,'platform'::regnamespace)
 AND (relname IN ('media_assets','media_uploads','favorite_items','moderation_tasks','visible_targets')
      OR relname ~ '^(visible_)?wiki_') AND relkind IN ('r','v')
), objects AS (
 SELECT name,attname AS key,format_type(atttypid,atttypmod) AS def FROM relations
 JOIN pg_attribute ON attrelid=oid AND attnum>0 AND NOT attisdropped
 UNION ALL SELECT name,conname,pg_get_constraintdef(c.oid) FROM relations r JOIN pg_constraint c ON c.conrelid=r.oid
 UNION ALL SELECT name,'index',pg_get_indexdef(indexrelid) FROM relations JOIN pg_index ON indrelid=oid
 UNION ALL SELECT name,'view',pg_get_viewdef(oid) FROM relations WHERE relkind='v'
) SELECT jsonb_agg(objects ORDER BY name,key,def)::text FROM objects`).Scan(&schema)
		if err != nil {
			t.Fatal(err)
		}
		return schema
	}
	if _, err = g.UpTo(ctx, 6); err != nil {
		t.Fatal(err)
	}
	// v6 rows exercise the existing report index, asset purpose and favorite constraints.
	if _, err = owner.Exec(ctx, `INSERT INTO identity.users(username,display_name) VALUES ('legacy','Legacy');
 INSERT INTO platform.moderation_tasks(ticket_no,module,content_kind,target_id,reporter_id,payload)
 SELECT 'RV000000000001','community','post_report',uuidv7(),id,'{"legacy":true}' FROM identity.users WHERE username='legacy';
 INSERT INTO core.media_blobs(id,storage_driver,object_key,sha256,size_bytes,stored_size_bytes,mime_type,state)
 SELECT id,'local','blobs/aa/'||id,repeat('a',64),8,8,'text/plain','ready' FROM (SELECT uuidv7() id) b;
 INSERT INTO core.media_assets(owner_id,blob_id,purpose,filename,mime_type,size_bytes,sha256,state)
 SELECT u.id,b.id,'feedback_attachment','legacy.txt',b.mime_type,b.size_bytes,b.sha256,'active'
 FROM identity.users u,core.media_blobs b WHERE username='legacy';
 INSERT INTO core.favorite_folders(owner_id,is_default) SELECT id,true FROM identity.users WHERE username='legacy';
 INSERT INTO core.favorite_items(owner_id,folder_id,target_kind,target_id,target_code,school_slug,title_snapshot)
 SELECT owner_id,id,'post',uuidv7(),'1234567890','east','Legacy post' FROM core.favorite_folders`); err != nil {
		t.Fatal(err)
	}
	before := snapshot()
	up := func() string {
		t.Helper()
		if applied, err := g.UpTo(ctx, 7); err != nil || len(applied) != 1 {
			t.Fatalf("apply 00007: %v %v", applied, err)
		}
		var retained bool
		if err := owner.QueryRow(ctx, `SELECT EXISTS(SELECT FROM platform.moderation_tasks t
 JOIN core.media_assets a ON a.owner_id=t.reporter_id JOIN core.favorite_items i ON i.owner_id=a.owner_id
 WHERE t.ticket_no='RV000000000001' AND t.group_id='*' AND t.payload='{"legacy":true}' AND t.state='waiting'
 AND a.purpose='feedback_attachment' AND a.filename='legacy.txt' AND i.target_kind='post' AND i.title_snapshot='Legacy post')`).Scan(&retained); err != nil || !retained {
			t.Fatal("lost or changed v6 data", err)
		}
		var tables, views int
		if err := owner.QueryRow(ctx, `SELECT count(*) FILTER(WHERE relkind='r'),count(*) FILTER(WHERE relkind='v')
 FROM pg_class WHERE relnamespace='core'::regnamespace AND relname ~ '^(visible_)?wiki_'`).Scan(&tables, &views); err != nil || tables != 14 || views != 4 {
			t.Fatalf("wiki tables=%d views=%d: %v", tables, views, err)
		}
		return snapshot()
	}
	after := up()
	// Mobile push (v8) changes only identity.sessions. Wiki dimensions are v9.
	if _, err = g.UpTo(ctx, 8); err != nil || snapshot() != after {
		t.Fatal("apply version 8", err)
	}
	if _, err = g.UpTo(ctx, 9); err != nil {
		t.Fatal(err)
	}
	withDimensions := snapshot()
	if _, err = g.Down(ctx); err != nil || snapshot() != after {
		t.Fatal("restore version 8", err)
	}
	if _, err = g.Down(ctx); err != nil || snapshot() != after {
		t.Fatal("restore version 7", err)
	}
	if _, err = g.Down(ctx); err != nil {
		t.Fatal(err)
	}
	if snapshot() != before {
		t.Fatal("down did not restore the version 6 schema")
	}
	if up() != after {
		t.Fatal("second up produced a different version 7 schema")
	}
	if _, err = g.UpTo(ctx, 9); err != nil || snapshot() != withDimensions || withDimensions == after {
		t.Fatal("reapply version 9", err)
	}
}
