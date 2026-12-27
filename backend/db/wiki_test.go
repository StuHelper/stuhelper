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
	before := snapshot()
	up := func() string {
		t.Helper()
		if applied, err := g.UpTo(ctx, 7); err != nil || len(applied) != 1 {
			t.Fatalf("apply 00007: %v %v", applied, err)
		}
		var tables, views int
		if err := owner.QueryRow(ctx, `SELECT count(*) FILTER(WHERE relkind='r'),count(*) FILTER(WHERE relkind='v')
 FROM pg_class WHERE relnamespace='core'::regnamespace AND relname ~ '^(visible_)?wiki_'`).Scan(&tables, &views); err != nil || tables != 14 || views != 4 {
			t.Fatalf("wiki tables=%d views=%d: %v", tables, views, err)
		}
		return snapshot()
	}
	after := up()
	if _, err = g.UpTo(ctx, 8); err != nil {
		t.Fatal(err)
	}
	withDimensions := snapshot()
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
	if _, err = g.UpTo(ctx, 8); err != nil || snapshot() != withDimensions || withDimensions == after {
		t.Fatal("reapply version 8", err)
	}
}
