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

func TestDirectoryUpgradeAndGrants(t *testing.T) {
	ctx := t.Context()
	d := testpg.New(t)
	owner := grantPool(t, d.Owner)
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
	if _, err = g.UpTo(ctx, 15); err != nil {
		t.Fatal(err)
	}
	grantExec(t, owner, `INSERT INTO core.schools(slug,name) VALUES('demo','Demo');
 INSERT INTO core.terms(school_id,code,name,starts_on,ends_on)
 SELECT id,v.code,v.code,d::date,d::date+30 FROM core.schools CROSS JOIN (VALUES
 ('2024-2025-3','2025-06-30'),('2027-2028-1','2027-08-30'),('2025-2027-2','2026-03-01'),('opaque','2026-07-30')) v(code,d);
 INSERT INTO core.courses(school_id,name,short_code) SELECT id,'Course','1234567890' FROM core.schools;
 INSERT INTO core.teachers(school_id,name,short_code) SELECT id,'Instructor','1234567891' FROM core.schools;
 INSERT INTO core.course_teachers(course_id,teacher_id) SELECT c.id,t.id FROM core.courses c,core.teachers t`)
	if _, err = g.UpTo(ctx, 16); err != nil {
		t.Fatal(err)
	}
	grantCheck(t, owner, `SELECT (SELECT array_agg(order_key ORDER BY code) FROM core.terms)=ARRAY[20252,0,20273,0]
 AND EXISTS(SELECT FROM core.course_teachers WHERE manual AND NOT projected)
 AND EXISTS(SELECT FROM core.visible_courses) AND EXISTS(SELECT FROM core.visible_teachers)`)
	grantCheck(t, owner, `SELECT p.prosecdef AND p.pronargs=0 AND p.proconfig=ARRAY['search_path=core, pg_temp']
 AND NOT EXISTS(SELECT FROM aclexplode(p.proacl) a WHERE a.grantee=0 AND a.privilege_type='EXECUTE')
 FROM pg_proc p WHERE p.oid='core.analyze_directory_projection()'::regprocedure`)
	if _, err = g.Down(ctx); err != nil {
		t.Fatal(err)
	}
	grantCheck(t, owner, `SELECT to_regclass('core.directory_editions') IS NULL AND to_regprocedure('core.analyze_directory_projection()') IS NULL
 AND EXISTS(SELECT FROM core.course_teachers)`)
	b := app.New()
	cfg := app.Config{RuntimeRole: d.Role, DatabaseURL: d.Owner}
	if err = b.Migrate(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	grantExec(t, owner, b.PrintGrants(cfg))
	runtime := grantPool(t, d.Runtime)
	if err = b.VerifyCatalogGrants(ctx, runtime, d.Role); err != nil {
		t.Fatal(err)
	}
	grantExec(t, runtime, "SELECT core.analyze_directory_projection()")
}
