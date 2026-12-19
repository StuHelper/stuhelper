// Package testpg provisions a disposable database and a unique unprivileged login.
package testpg

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Database struct{ Owner, Runtime, Role string }

func New(t *testing.T) Database {
	t.Helper()
	db, closeDB, err := Start(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeDB)
	return db
}

func Start(ctx context.Context) (Database, func(), error) {
	var db Database
	base := os.Getenv("TEST_DATABASE_URL")
	stop := func() {}
	if base == "" {
		bin := os.Getenv("STUHELPER_TEST_PG_BIN")
		dir, err := os.MkdirTemp("", "m0pg")
		if err != nil {
			return db, nil, err
		}
		run := func(tool string, args ...string) error {
			out, e := exec.CommandContext(ctx, filepath.Join(bin, tool), args...).CombinedOutput()
			if e != nil {
				return fmt.Errorf("%s: %w %s", tool, e, out)
			}
			return nil
		}
		data := filepath.Join(dir, "data")
		if err = run("initdb", "-D", data, "-A", "trust", "-U", "postgres", "--locale=C", "-E", "UTF8"); err == nil {
			err = run("pg_ctl", "-D", data, "-l", filepath.Join(dir, "log"), "-o", "-F -h '' -k "+dir, "-w", "start")
		}
		if err != nil {
			_ = os.RemoveAll(dir)
			return db, nil, err
		}
		stop = func() {
			if e := run("pg_ctl", "-D", data, "-m", "immediate", "-w", "stop"); e == nil {
				_ = os.RemoveAll(dir)
			}
		}
		base = "postgres://postgres@localhost/postgres?sslmode=disable&host=" + url.QueryEscape(dir)
	}
	u, err := url.Parse(base)
	if err != nil {
		stop()
		return db, nil, err
	}
	c, err := pgx.Connect(ctx, base)
	if err != nil {
		stop()
		return db, nil, err
	}
	name := "m0_" + strings.ToLower(rand.Text())
	db.Role = name + "_runtime"
	pass := rand.Text()
	cleanup := func() {
		_, _ = c.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
		_, _ = c.Exec(ctx, "DROP ROLE IF EXISTS "+db.Role)
		_ = c.Close(ctx)
		stop()
	}
	for _, s := range []string{"CREATE DATABASE " + name, "CREATE ROLE " + db.Role + " LOGIN NOSUPERUSER PASSWORD '" + pass + "'"} {
		if _, err = c.Exec(ctx, s); err != nil {
			cleanup()
			return db, nil, err
		}
	}
	u.Path = "/" + name
	db.Owner = u.String()
	u.User = url.UserPassword(db.Role, pass)
	db.Runtime = u.String()
	return db, cleanup, nil
}

// VerifyAuditImmutability probes write rejection inside rolled-back savepoints so
// even a misconfigured database can never retain mutated or truncated audit rows.
func VerifyAuditImmutability(ctx context.Context, runtime *pgxpool.Pool) error {
	tx, err := runtime.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, q := range []string{
		"UPDATE platform.audit_logs SET reason='changed'",
		"DELETE FROM platform.audit_logs",
		"TRUNCATE platform.audit_logs",
		"UPDATE platform.moderation_decisions SET reason='changed'",
		"DELETE FROM platform.moderation_decisions",
		"TRUNCATE platform.moderation_decisions",
	} {
		if _, err = tx.Exec(ctx, "SAVEPOINT audit_probe"); err != nil {
			return err
		}
		_, probeErr := tx.Exec(ctx, q)
		if _, rbErr := tx.Exec(ctx, "ROLLBACK TO SAVEPOINT audit_probe"); rbErr != nil {
			return rbErr
		}
		if _, relErr := tx.Exec(ctx, "RELEASE SAVEPOINT audit_probe"); relErr != nil {
			return relErr
		}
		var pg *pgconn.PgError
		if !errors.As(probeErr, &pg) || pg.Code != "42501" {
			return fmt.Errorf("expected 42501 on %q, got %v", q, probeErr)
		}
	}
	return nil
}
