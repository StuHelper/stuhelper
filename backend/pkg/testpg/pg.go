// Package testpg provisions a disposable database and a unique unprivileged login.
package testpg

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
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
