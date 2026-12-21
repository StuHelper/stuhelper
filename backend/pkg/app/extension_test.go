package app_test

import (
	"bytes"
	"context"
	"io/fs"
	"testing"
	"testing/fstest"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/testdb"
	"github.com/StuHelper/stuhelper/backend/pkg/app"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

var sampleSize = app.IntSpec("catalog.limit", false, 10, 1, 50)

type sample struct {
	river.WorkerDefaults[record]
	api  *app.API
	done chan error
}

type record struct{}

func (record) Kind() string { return "catalog_record" }

func (*sample) Capability() string { return "sample" }

func (e *sample) Register(a *app.API) { e.api = a }

func (*sample) RegisterPolicies(r *app.Registry) { r.Add(sampleSize) }

func (*sample) Migrations() (string, fs.FS) {
	return "catalog_history", fstest.MapFS{"00001_catalog.sql": {Data: []byte("-- +goose Up\nCREATE TABLE core.catalog_log (amount int NOT NULL);\n")}}
}

func (*sample) Grants() []app.GrantSpec {
	return []app.GrantSpec{{Kind: "TABLE", Object: "core.catalog_log", Rights: "SELECT, INSERT"}}
}

func (e *sample) RegisterWorkers(workers *river.Workers, _ *pgxpool.Pool) error {
	return river.AddWorkerSafely(workers, e)
}

func (e *sample) Work(ctx context.Context, _ *river.Job[record]) error {
	values, err := e.api.Store().Snapshot(ctx, "", sampleSize)
	if err == nil {
		amount, _ := app.PolicyValue(values, sampleSize)
		_, err = e.api.Pool().Exec(ctx, "INSERT INTO core.catalog_log VALUES($1)", amount)
	}
	e.done <- err
	return err
}

func TestExtension(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	e := &sample{done: make(chan error, 1)}
	b := app.New(e)
	var buf bytes.Buffer
	if err := b.ExportI18nKeys(&buf); err != nil || !bytes.Contains(buf.Bytes(), []byte("policy.catalog.limit.title")) {
		t.Fatal(err, buf.String())
	}
	buf.Reset()
	if err := b.ExportOpenAPI(&buf); err != nil || e.api.River() != nil || e.api.Pool() != nil {
		t.Fatal("offline registration", err)
	}
	fixture := testdb.Open(t, b, app.Config{}, nil)
	c, owner, pool := fixture.Config, fixture.Owner, fixture.Runtime
	// Reapplying migrations and grants must also work on the existing schema.
	migration := c
	migration.DatabaseURL = owner.Config().ConnString()
	if err := b.Migrate(ctx, migration); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, b.PrintGrants(c)); err != nil {
		t.Fatal(err)
	}
	api, err := b.Build(c, pool)
	if err != nil || api != e.api || api.Pool() != pool || api.Config() != c || api.River() == nil || api.Store() == nil {
		t.Fatal("runtime registration", err)
	}
	if err = api.River().Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := api.River().Stop(ctx); err != nil {
			t.Error(err)
		}
	}()
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		_, err := api.River().InsertTx(ctx, tx, record{}, nil)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-e.done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("worker did not run")
	}
	var n int
	if err = pool.QueryRow(ctx, "SELECT amount FROM core.catalog_log").Scan(&n); err != nil || n != 10 {
		t.Fatal(n, err)
	}
}
