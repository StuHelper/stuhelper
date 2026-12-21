package catalog

import (
	"errors"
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

func TestMain(m *testing.M) { testpg.Run(m) }
