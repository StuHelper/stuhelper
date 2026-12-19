package catalog

import (
	"regexp"
	"testing"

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

func TestShortCodeSavepoint(t *testing.T) {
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
		op := codeInsert{constraint: "teachers_short_code_key", generate: func() (string, error) {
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
		if _, err = w.insertCode(ctx, op); err == nil || calls != 6 {
			t.Fatalf("unbounded retry: %d %v", calls, err)
		}
		calls = 0
		op.constraint = "unrelated_key"
		if _, err = w.insertCode(ctx, op); err == nil || calls != 1 {
			t.Fatalf("unrelated constraint retried: %d %v", calls, err)
		}
		if _, err = tx.Exec(ctx, "INSERT INTO core.courses(school_id,short_code,name) VALUES ($1,'7777777777','Demo')", s.ID); err != nil {
			return err
		}
		calls = 0
		op.constraint = "teachers_short_code_key"
		op.generate = func() (string, error) {
			calls++
			if calls == 1 {
				return "7777777777", nil
			}
			return "8888888888", nil
		}
		row, err = decode[Teacher](w.insertCode(ctx, op))
		if err != nil || calls != 2 || row.ShortCode != "8888888888" {
			t.Fatalf("cross-kind collision: %d %v", calls, err)
		}
		var count int
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM core.teachers").Scan(&count); err != nil {
			return err
		}
		if count != 3 {
			t.Fatal(count)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
