package catalog

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/db"
	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
	"github.com/jackc/pgx/v5"
)

func TestShortCode(t *testing.T) {
	valid := regexp.MustCompile(`^[1-9][0-9]{9}$`)
	for range 1000 {
		code, err := shortCode()
		if err != nil || !valid.MatchString(code) {
			t.Fatalf("short code %q: %v", code, err)
		}
	}
}

func TestShortCodeRetry(t *testing.T) {
	ctx := t.Context()
	d := testpg.New(t)
	conn, err := pgx.Connect(ctx, d.Owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	migration, err := db.Migrations.ReadFile("migrations/00001_init_schemas.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = conn.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}
	if err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		w, err := NewWriter(ctx, tx, Options{})
		if err != nil {
			return err
		}
		s, err := w.SaveSchool(ctx, School{Record: Record{Name: "Demo", Status: "active"}, Slug: "demo"})
		if err != nil {
			return err
		}
		calls := 0
		op := codeInsert{generate: func() (string, error) {
			calls++
			if calls == 3 {
				return "9999999999", nil
			}
			return "1000000000", nil
		}, insert: func(q *sqlc.Queries, code string) ([]byte, error) {
			return q.CreateTeacher(ctx, sqlc.CreateTeacherParams{SchoolID: s.ID, ShortCode: code, Name: "Demo", Status: "active", Aliases: []string{}})
		}}
		if _, err = op.insert(w.q, "1000000000"); err != nil {
			return err
		}
		row, err := decode[Teacher](w.insertCode(ctx, op))
		if err != nil {
			return err
		}
		if calls != 3 || row.ShortCode != "9999999999" {
			t.Fatalf("collision retry: %d %+v", calls, row)
		}
		calls = 0
		if _, err = w.insertCode(ctx, op); !errors.Is(err, ErrConflict) || calls != 6 {
			t.Fatalf("retry cap: %d %v", calls, err)
		}
		sentinel := errors.New("boom")
		calls = 0
		op.insert = func(*sqlc.Queries, string) ([]byte, error) { return nil, sentinel }
		if _, err = w.insertCode(ctx, op); !errors.Is(err, sentinel) || calls != 1 {
			t.Fatalf("non-collision error retried: %d %v", calls, err)
		}
		var count int
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM core.teachers").Scan(&count); err != nil {
			return err
		}
		if count != 2 {
			t.Fatal(count)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestMergePairAscendingLockOrder(t *testing.T) {
	ctx := t.Context()
	d := testpg.New(t)
	conn, err := pgx.Connect(ctx, d.Owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	migration, err := db.Migrations.ReadFile("migrations/00001_init_schemas.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = conn.Exec(ctx, string(migration)); err != nil {
		t.Fatal(err)
	}

	directoryMigration, err := db.Migrations.ReadFile("migrations/00016_directory.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, _, _ := strings.Cut(string(directoryMigration), "-- +goose Down")
	if _, err = conn.Exec(ctx, up); err != nil {
		t.Fatal(err)
	}
	var srcCourse, dstCourse CourseItem
	var srcTeacher, dstTeacher Teacher
	allowAll := func(string) error { return nil }
	if err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		w, err := NewWriter(ctx, tx, Options{Allows: allowAll})
		if err != nil {
			return err
		}
		if _, err = w.SaveSchool(ctx, School{Record: Record{Name: "Demo", Status: "active"}, Slug: "demo"}); err != nil {
			return err
		}
		w, err = NewWriter(ctx, tx, Options{School: "demo", Exclusive: true, Allows: allowAll})
		if err != nil {
			return err
		}
		c1, err := w.SaveCourse(ctx, CourseItem{Entry: Entry{Record: Record{Name: "C1", Status: "active"}, Aliases: []string{}}, FormerCodes: []string{}, FormerNames: []string{}, TeacherIDs: []string{}})
		if err != nil {
			return err
		}
		c2, err := w.SaveCourse(ctx, CourseItem{Entry: Entry{Record: Record{Name: "C2", Status: "active"}, Aliases: []string{}}, FormerCodes: []string{}, FormerNames: []string{}, TeacherIDs: []string{}})
		if err != nil {
			return err
		}
		dstCourse, srcCourse = c1, c2
		if strings.ToLower(srcCourse.ID) < strings.ToLower(dstCourse.ID) {
			srcCourse, dstCourse = dstCourse, srcCourse
		}
		t1, err := w.SaveTeacher(ctx, Teacher{Entry: Entry{Record: Record{Name: "T1", Status: "active"}, Aliases: []string{}}})
		if err != nil {
			return err
		}
		t2, err := w.SaveTeacher(ctx, Teacher{Entry: Entry{Record: Record{Name: "T2", Status: "active"}, Aliases: []string{}}})
		if err != nil {
			return err
		}
		dstTeacher, srcTeacher = t1, t2
		if strings.ToLower(srcTeacher.ID) < strings.ToLower(dstTeacher.ID) {
			srcTeacher, dstTeacher = dstTeacher, srcTeacher
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// Verify (Source, Target) mapping with mixed-case UUIDs and NotFound errors in both ID orders.
	const lowMissing = "00000000-0000-7000-8000-000000000001"
	const highMissing = "ffffffff-ffff-7fff-bfff-ffffffffffff"
	if err = pgx.BeginFunc(ctx, conn, func(tx pgx.Tx) error {
		w, err := NewWriter(ctx, tx, Options{School: "demo", Exclusive: true, Allows: allowAll})
		if err != nil {
			return err
		}
		cp, err := w.CoursePair(ctx, Merge{SourceID: strings.ToUpper(srcCourse.ID), TargetID: strings.ToLower(dstCourse.ID)})
		if err != nil || cp.Source.ID != srcCourse.ID || cp.Target.ID != dstCourse.ID {
			t.Fatalf("CoursePair reverse order: pair=%+v err=%v", cp, err)
		}
		tp, err := w.TeacherPair(ctx, Merge{SourceID: strings.ToUpper(srcTeacher.ID), TargetID: strings.ToLower(dstTeacher.ID)})
		if err != nil || tp.Source.ID != srcTeacher.ID || tp.Target.ID != dstTeacher.ID {
			t.Fatalf("TeacherPair reverse order: pair=%+v err=%v", tp, err)
		}
		for _, m := range []Merge{
			{SourceID: srcCourse.ID, TargetID: lowMissing},
			{SourceID: srcCourse.ID, TargetID: highMissing},
			{SourceID: lowMissing, TargetID: dstCourse.ID},
			{SourceID: highMissing, TargetID: dstCourse.ID},
		} {
			if _, err := w.CoursePair(ctx, m); !errors.Is(err, pgx.ErrNoRows) {
				t.Fatalf("CoursePair(%+v): got %v, want ErrNoRows", m, err)
			}
		}
		for _, m := range []Merge{
			{SourceID: srcTeacher.ID, TargetID: lowMissing},
			{SourceID: srcTeacher.ID, TargetID: highMissing},
			{SourceID: lowMissing, TargetID: dstTeacher.ID},
			{SourceID: highMissing, TargetID: dstTeacher.ID},
		} {
			if _, err := w.TeacherPair(ctx, m); !errors.Is(err, pgx.ErrNoRows) {
				t.Fatalf("TeacherPair(%+v): got %v, want ErrNoRows", m, err)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	// Prove via two PostgreSQL row-lock gates that CoursePair locks TargetID (< SourceID) before SourceID.
	gateLow, err := pgx.Connect(ctx, d.Owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gateLow.Close(ctx) }()
	gateHigh, err := pgx.Connect(ctx, d.Owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = gateHigh.Close(ctx) }()
	worker, err := pgx.Connect(ctx, d.Owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = worker.Close(ctx) }()

	txLow, err := gateLow.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = txLow.Rollback(ctx) }()
	txHigh, err := gateHigh.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = txHigh.Rollback(ctx) }()

	if _, err := txLow.Exec(ctx, "SELECT id FROM core.courses WHERE id=$1 FOR UPDATE", dstCourse.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := txHigh.Exec(ctx, "SELECT id FROM core.courses WHERE id=$1 FOR UPDATE", srcCourse.ID); err != nil {
		t.Fatal(err)
	}

	waitBlockedBy := func(workerPID, holderPID uint32) {
		t.Helper()
		waitCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		for {
			if _, err := conn.Exec(waitCtx, "SELECT pg_stat_clear_snapshot()"); err != nil {
				t.Fatal(err)
			}
			var blocked bool
			if err := conn.QueryRow(waitCtx, `SELECT $2 = ANY(pg_blocking_pids($1))`, workerPID, holderPID).Scan(&blocked); err != nil {
				t.Fatal(err)
			}
			if blocked {
				return
			}
			select {
			case <-waitCtx.Done():
				t.Fatalf("worker pid %d was not blocked by holder pid %d: %v", workerPID, holderPID, waitCtx.Err())
			case <-tick.C:
			}
		}
	}

	workerPID := worker.PgConn().PID()
	type pairResult struct {
		pair Pair[CourseItem]
		err  error
	}
	done := make(chan pairResult, 1)
	go func() {
		var res pairResult
		res.err = pgx.BeginFunc(ctx, worker, func(tx pgx.Tx) error {
			w, err := NewWriter(ctx, tx, Options{School: "demo", Exclusive: true, Allows: allowAll})
			if err != nil {
				return err
			}
			res.pair, err = w.CoursePair(ctx, Merge{SourceID: srcCourse.ID, TargetID: dstCourse.ID})
			return err
		})
		done <- res
	}()

	waitBlockedBy(workerPID, gateLow.PgConn().PID())
	if err := txLow.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	waitBlockedBy(workerPID, gateHigh.PgConn().PID())
	if err := txHigh.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	res := <-done
	if res.err != nil || res.pair.Source.ID != srcCourse.ID || res.pair.Target.ID != dstCourse.ID {
		t.Fatalf("CoursePair concurrent ascending lock failed: pair=%+v err=%v", res.pair, res.err)
	}
}

func TestMain(m *testing.M) { testpg.Run(m) }
