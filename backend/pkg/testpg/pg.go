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
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Database struct {
	Owner, Runtime, Role string
	base, name           string
	cloneMu              *sync.Mutex // Shared by all copies of this database handle.
}

// SealTemplate prevents new connections before draining any backend still
// disconnecting after migration. Always operate from the maintenance database.
func (d Database) SealTemplate(ctx context.Context) error {
	conn, err := pgx.Connect(ctx, d.base)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(context.Background()) }()
	if _, err := conn.Exec(ctx, "ALTER DATABASE "+d.name+" ALLOW_CONNECTIONS false"); err != nil {
		return err
	}
	if _, err := conn.Exec(ctx, "SELECT pg_terminate_backend(pid, 5000) FROM pg_stat_activity WHERE datname=$1", d.name); err != nil {
		return err
	}
	var active bool
	if err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT FROM pg_stat_activity WHERE datname=$1)", d.name).Scan(&active); err != nil {
		return err
	}
	if active {
		return fmt.Errorf("testpg: template %s still has connections", d.name)
	}
	return nil
}

// Clone copies a prepared, disconnected database and provisions a fresh login.
// The caller must close all clones before stopping the source cluster.
func (d Database) Clone(ctx context.Context) (Database, func(), error) {
	d.cloneMu.Lock()
	defer d.cloneMu.Unlock()
	return create(ctx, d.base, databaseName(), d.name, true)
}

// Run owns the cluster and templates for a package's TestMain. Startup is
// lazy so unit-only runs do not require PostgreSQL binaries.
func Run(m *testing.M) {
	suite.managed = true
	defer func() {
		for i := len(suite.cleanups) - 1; i >= 0; i-- {
			suite.cleanups[i]()
		}
	}()
	m.Run()
}

var suite struct {
	sync.Mutex
	managed  bool
	base     string
	cleanups []func()
}

func baseURL(t *testing.T) string {
	t.Helper()
	suite.Lock()
	defer suite.Unlock()
	if suite.base != "" {
		return suite.base
	}
	ctx := t.Context()
	if suite.managed {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
	}
	base, stop, err := cluster(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if suite.managed {
		suite.base = base
		suite.cleanups = append(suite.cleanups, stop)
	} else {
		// Standalone consumers without TestMain own their own cluster.
		t.Cleanup(stop)
	}
	return base
}

func New(t *testing.T) Database {
	t.Helper()
	return clone(t, baseURL(t), "")
}

func clone(t *testing.T, base, template string) Database {
	t.Helper()
	db, closeDB, err := create(t.Context(), base, databaseName(), template, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeDB)
	return db
}

// Template is a process-local, immutable migrated database. The preparation
// callback must close all its connections before returning.
type Template struct {
	mu         sync.Mutex
	name, root string
}

func (tpl *Template) Clone(t *testing.T, root string, prepare func(ctx context.Context, dsn, root string) error) Database {
	t.Helper()
	if !suite.managed {
		t.Fatal("testpg.Template requires testpg.Run in TestMain")
	}
	base := baseURL(t)
	tpl.mu.Lock()
	defer tpl.mu.Unlock()
	if tpl.name == "" {
		dir, err := os.MkdirTemp("", "stuhelper-template-*")
		if err != nil {
			t.Fatal(err)
		}
		name := databaseName()
		db, drop, err := create(t.Context(), base, name, "", false)
		if err != nil {
			_ = os.RemoveAll(dir)
			t.Fatal(err)
		}
		cleanup := func() { drop(); _ = os.RemoveAll(dir) }
		if err = prepare(t.Context(), db.Owner, dir); err == nil {
			err = db.SealTemplate(t.Context())
		}
		if err != nil {
			cleanup()
			t.Fatal(err)
		}
		suite.Lock()
		suite.cleanups = append(suite.cleanups, cleanup)
		suite.Unlock()
		tpl.name = name
		tpl.root = dir
	}
	db := clone(t, base, tpl.name)
	if root != "" {
		if err := os.CopyFS(root, os.DirFS(tpl.root)); err != nil {
			t.Fatal(err)
		}
	}
	return db
}

// Start is the standalone variant used by the browser runner.
func Start(ctx context.Context) (Database, func(), error) {
	base, stop, err := cluster(ctx)
	if err != nil {
		return Database{}, nil, err
	}
	db, drop, err := create(ctx, base, databaseName(), "", true)
	if err != nil {
		stop()
		return Database{}, nil, err
	}
	return db, func() { drop(); stop() }, nil
}

func cluster(ctx context.Context) (string, func(), error) {
	base := os.Getenv("TEST_DATABASE_URL")
	stop := func() {}
	if base == "" {
		bin := os.Getenv("STUHELPER_TEST_PG_BIN")
		dir, err := os.MkdirTemp("", "m0pg")
		if err != nil {
			return "", nil, err
		}
		run := func(ctx context.Context, tool string, args ...string) error {
			out, e := exec.CommandContext(ctx, filepath.Join(bin, tool), args...).CombinedOutput()
			if e != nil {
				return fmt.Errorf("%s: %w %s", tool, e, out)
			}
			return nil
		}
		data := filepath.Join(dir, "data")
		shutdown := func() error {
			return run(context.Background(), "pg_ctl", "-D", data, "-m", "immediate", "-w", "stop")
		}
		if err = run(ctx, "initdb", "-D", data, "-A", "trust", "-U", "postgres", "--locale=C", "-E", "UTF8"); err == nil {
			err = run(ctx, "pg_ctl", "-D", data, "-l", filepath.Join(dir, "log"), "-o", "-F -N 300 -h '' -k "+dir, "-w", "start")
			if err != nil {
				// pg_ctl may have launched postgres before timing out.
				_ = shutdown()
			}
		}
		if err != nil {
			_ = os.RemoveAll(dir)
			return "", nil, err
		}
		stop = func() {
			if shutdown() == nil {
				_ = os.RemoveAll(dir)
			}
		}
		base = "postgres://postgres@localhost/postgres?sslmode=disable&host=" + url.QueryEscape(dir)
	}
	return base, stop, nil
}

func databaseName() string { return "stu_" + strings.ToLower(rand.Text()) }

func create(ctx context.Context, base, name, template string, runtime bool) (Database, func(), error) {
	db := Database{base: base, name: name, cloneMu: new(sync.Mutex)}
	u, err := url.Parse(base)
	if err != nil {
		return db, nil, err
	}
	c, err := pgx.Connect(ctx, base)
	if err != nil {
		return db, nil, err
	}
	defer func() { _ = c.Close(context.Background()) }()
	sql := "CREATE DATABASE " + name
	if template != "" {
		sql += " TEMPLATE " + template
	}
	if _, err = c.Exec(ctx, sql); err != nil {
		return db, nil, err
	}
	cleanup := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		conn, err := pgx.Connect(ctx, base)
		if err != nil {
			fmt.Fprintf(os.Stderr, "testpg: reconnect to drop %s: %v\n", name, err)
			return
		}
		defer func() { _ = conn.Close(context.Background()) }()
		if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			fmt.Fprintf(os.Stderr, "testpg: drop database %s: %v\n", name, err)
		}
		if db.Role != "" {
			if _, err := conn.Exec(ctx, "DROP ROLE IF EXISTS "+db.Role); err != nil {
				fmt.Fprintf(os.Stderr, "testpg: drop role %s: %v\n", db.Role, err)
			}
		}
	}
	u.Path = "/" + name
	db.Owner = u.String()
	if !runtime {
		return db, cleanup, nil
	}
	role := name + "_runtime"
	pass := rand.Text()
	if _, err = c.Exec(ctx, "CREATE ROLE "+role+" LOGIN NOSUPERUSER PASSWORD '"+pass+"'"); err != nil {
		_ = c.Close(context.Background())
		cleanup()
		return db, nil, err
	}
	db.Role = role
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
		"UPDATE core.wiki_revisions SET markdown='changed'",
		"DELETE FROM core.wiki_revisions",
		"TRUNCATE core.wiki_revisions",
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
