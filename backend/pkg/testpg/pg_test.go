package testpg

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestMain(m *testing.M) { Run(m) }

// Tag only this test's maintenance connections. Other packages may use the
// same external cluster concurrently.
func maintenance(t *testing.T) (string, string, *pgx.Conn) {
	t.Helper()
	base := baseURL(t)
	observer, err := pgx.Connect(t.Context(), base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = observer.Close(context.Background()) })
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	name := databaseName()
	q := u.Query()
	q.Set("application_name", name)
	u.RawQuery = q.Encode()
	return u.String(), name, observer
}

// Closing a client socket and removing its backend from pg_stat_activity
// happen in different processes. Wait for the server to observe the change.
func waitForIdle(t *testing.T, observer *pgx.Conn, name string, wantIdle bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		var idle int
		if err := observer.QueryRow(ctx, `
			SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND application_name = $1 AND state = 'idle'`, name).Scan(&idle); err != nil {
			t.Fatal(err)
		}
		if (idle > 0) == wantIdle {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("got %d idle maintenance connections, want idle=%t", idle, wantIdle)
		case <-tick.C:
		}
	}
}

func TestCreateReleasesMaintenanceConnections(t *testing.T) {
	base, name, observer := maintenance(t)
	_, drop, err := create(t.Context(), base, name, "", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(drop)
	clone(t, base, name)
	waitForIdle(t, observer, name, false)
}

func TestCleanupAfterMaintenanceDisconnect(t *testing.T) {
	base, name, observer := maintenance(t)
	var role string
	t.Run("disconnect", func(t *testing.T) {
		db, drop, err := create(t.Context(), base, name, "", true)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(drop)
		role = db.Role

		// Ensure there is a real idle session to terminate even when create
		// has already closed its own connection.
		idle, err := pgx.Connect(t.Context(), base)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = idle.Close(context.Background()) }()
		waitForIdle(t, observer, name, true)
		var terminated int
		if err := observer.QueryRow(t.Context(), `
			SELECT count(*) FILTER (WHERE pg_terminate_backend(pid, 5000))
			FROM pg_stat_activity
			WHERE datname = current_database() AND application_name = $1 AND state = 'idle'`, name).Scan(&terminated); err != nil {
			t.Fatal(err)
		}
		if terminated == 0 {
			t.Fatal("no idle maintenance session terminated")
		}
	})
	var databaseExists, roleExists bool
	if err := observer.QueryRow(t.Context(), `
		SELECT EXISTS (SELECT FROM pg_database WHERE datname = $1),
		       EXISTS (SELECT FROM pg_roles WHERE rolname = $2)`, name, role).Scan(&databaseExists, &roleExists); err != nil {
		t.Fatal(err)
	}
	if databaseExists || roleExists {
		t.Fatalf("cleanup left database=%t role=%t", databaseExists, roleExists)
	}
}

func TestCreatePreservesExistingRoleOnRollback(t *testing.T) {
	base, name, observer := maintenance(t)
	role := name + "_runtime"
	if _, err := observer.Exec(t.Context(), "CREATE ROLE "+role+" NOLOGIN"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := observer.Exec(context.Background(), "DROP ROLE IF EXISTS "+role); err != nil {
			t.Error(err)
		}
	})
	_, drop, err := create(t.Context(), base, name, "", true)
	if drop != nil {
		t.Cleanup(drop)
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42710" {
		t.Fatalf("expected duplicate_object from CREATE ROLE, got %v", err)
	}
	var databaseExists, rolePreserved bool
	if err := observer.QueryRow(t.Context(), `SELECT
 EXISTS (SELECT FROM pg_database WHERE datname = $1),
 EXISTS (SELECT FROM pg_roles WHERE rolname = $2 AND NOT rolcanlogin)`, name, role).Scan(&databaseExists, &rolePreserved); err != nil {
		t.Fatal(err)
	}
	if databaseExists || !rolePreserved {
		t.Fatalf("after rollback database=%t original role=%t", databaseExists, rolePreserved)
	}
}

func TestSealedTemplateClones(t *testing.T) {
	template := New(t)
	conn, err := pgx.Connect(t.Context(), template.Owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	if err = template.SealTemplate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err = conn.Ping(t.Context()); err == nil {
		t.Fatal("template retained an open connection")
	}
	if c, err := pgx.Connect(t.Context(), template.Owner); err == nil {
		_ = c.Close(t.Context())
		t.Fatal("template accepted a new connection")
	}
	for range 4 {
		t.Run("clone", func(t *testing.T) {
			t.Parallel()
			db, drop, err := template.Clone(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(drop)
			c, err := pgx.Connect(t.Context(), db.Runtime)
			if err != nil {
				t.Fatal(err)
			}
			_ = c.Close(t.Context())
		})
	}
}
