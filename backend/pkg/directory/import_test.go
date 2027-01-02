package directory

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db"
	"github.com/StuHelper/stuhelper/backend/internal/number"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	"io/fs"
)

func TestDirectoryImportCollisionAndLinkPreservation(t *testing.T) {
	ctx := t.Context()
	d := testpg.New(t)
	owner, err := pgxpool.New(ctx, d.Owner)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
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
	migrator, err := rivermigrate.New(riverpgxv5.New(owner), &rivermigrate.Config{Schema: "platform"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = migrator.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		t.Fatal(err)
	}
	if _, err = owner.Exec(ctx, db.PrintGrants(d.Role)); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, d.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	var sid, legacyCourse, legacyTeacher, manualTeacher string
	if err = pool.QueryRow(ctx, "INSERT INTO core.schools(slug,name) VALUES ('imp','Import') RETURNING id::text").Scan(&sid); err != nil {
		t.Fatal(err)
	}
	// Seed pre-existing short codes ("1111111111", "2222222222"), an ETL/manual non-class.v1.%
	// class with projected link, and a manual+projected link no longer taught.
	if err = pool.QueryRow(ctx, `INSERT INTO core.courses(school_id,short_code,course_code,name) VALUES($1,'1111111111','LEGACY1','Legacy Course') RETURNING id::text`, sid).Scan(&legacyCourse); err != nil {
		t.Fatal(err)
	}
	if err = pool.QueryRow(ctx, `INSERT INTO core.teachers(school_id,short_code,name) VALUES($1,'2222222222','Legacy Teacher') RETURNING id::text`, sid).Scan(&legacyTeacher); err != nil {
		t.Fatal(err)
	}
	if err = pool.QueryRow(ctx, `INSERT INTO core.teachers(school_id,short_code,name) VALUES($1,'3333333333','Manual Only Teacher') RETURNING id::text`, sid).Scan(&manualTeacher); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `
 WITH tm AS (INSERT INTO core.terms(school_id,code,name,starts_on,ends_on,order_key) VALUES($1,'2024-2025-1','Old','2024-09-01','2025-01-01',20243) RETURNING id),
 tc AS (INSERT INTO core.term_courses(school_id,term_id,course_id,external_ref) SELECT $1,id,$2,'legacy:tc' FROM tm RETURNING id),
 cl AS (INSERT INTO core.course_classes(school_id,term_course_id,class_code,name,external_ref) SELECT $1,id,'L1','Legacy Class','legacy:cl' FROM tc RETURNING id)
 INSERT INTO core.class_assignments(school_id,class_id,teacher_id,sync_role) SELECT $1,id,$3,'instructor' FROM cl`,
		sid, legacyCourse, legacyTeacher); err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, `INSERT INTO core.course_teachers(course_id,teacher_id,manual,projected) VALUES($1,$2,false,true),($1,$3,true,true)`,
		legacyCourse, legacyTeacher, manualTeacher); err != nil {
		t.Fatal(err)
	}

	// Force collisions against existing course/teacher short codes and within-batch duplicates.
	orig := nextShortCode
	t.Cleanup(func() { nextShortCode = orig })
	seq := []string{"1111111111", "1111111111", "2222222222"}
	var idx atomic.Int32
	nextShortCode = func() (string, error) {
		i := int(idx.Add(1)) - 1
		if i < len(seq) {
			return seq[i], nil
		}
		return number.ShortCode()
	}

	sum := sha256.Sum256([]byte("c1"))
	clsKey := "class.v1." + hex.EncodeToString(sum[:])
	teacherKey := strings.Repeat("b", 64)
	var cand Candidate
	for _, f := range []Fact{
		{Kind: "department", Key: "D", Name: "Dept"},
		{Kind: "category", Key: "C", Name: "Cat"},
		{Kind: "nature", Key: "N", Name: "Nat"},
		{Kind: "term", Key: "2025-2026-1", Name: "Autumn", Order: 20253, Start: "2025-09-01", End: "2026-01-01"},
		{Kind: "course", Key: "NEW1", Name: "New Course", Department: "D"},
		{Kind: "teacher", Key: teacherKey, Name: "New Teacher", Department: "D"},
		{Kind: "class", Key: clsKey, Code: "01", Name: "Class 1", Term: "2025-2026-1", Course: "NEW1", Department: "D", Category: "C", Nature: "N"},
		{Kind: "assignment", Key: clsKey + "/" + teacherKey, Class: clsKey, Teacher: teacherKey},
		{Kind: "schedule", Key: "s1", Class: clsKey, Day: 1, First: 1, Last: 2, Weeks: []int16{1, 2}},
	} {
		if err := cand.Add(f); err != nil {
			t.Fatal(err)
		}
	}

	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		_, err := Import(ctx, tx, sid, &cand)
		return err
	}); err != nil {
		t.Fatalf("import failed under short_code collision: %v", err)
	}

	var ok bool
	if err := pool.QueryRow(ctx, `SELECT
 EXISTS(SELECT FROM core.courses WHERE school_id=$1 AND course_code='NEW1' AND short_code<>'1111111111')
 AND EXISTS(SELECT FROM core.teachers WHERE school_id=$1 AND source_ref=$2 AND short_code<>'2222222222')
 AND EXISTS(SELECT FROM core.course_teachers WHERE course_id=$3 AND teacher_id=$4 AND NOT manual AND projected)
 AND EXISTS(SELECT FROM core.course_teachers WHERE course_id=$3 AND teacher_id=$5 AND manual AND NOT projected)`,
		sid, teacherKey, legacyCourse, legacyTeacher, manualTeacher).Scan(&ok); err != nil || !ok {
		t.Fatalf("post-import invariant failed: ok=%v err=%v", ok, err)
	}
}
