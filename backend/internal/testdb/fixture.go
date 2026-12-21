// Package testdb builds isolated fixtures through the real migration and grant paths.
package testdb

import (
	"context"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Fixture struct {
	Config         appcore.Config
	Owner, Runtime *pgxpool.Pool
}

// Open uses one template per schema and seed configuration. Pass nil when
// testing migrations themselves or a one-off extension's permissions.
func Open(t *testing.T, b *appcore.Builder, c appcore.Config, tpl *testpg.Template) Fixture {
	t.Helper()
	ctx := t.Context()
	c.StorageRoot = t.TempDir()
	var db testpg.Database
	if tpl != nil {
		db = tpl.Clone(t, c.StorageRoot, func(ctx context.Context, dsn, root string) error {
			cfg := c
			cfg.DatabaseURL, cfg.StorageRoot = dsn, root
			return b.Migrate(ctx, cfg)
		})
	} else {
		db = testpg.New(t)
		c.DatabaseURL, c.RuntimeRole = db.Owner, db.Role
		if err := b.Migrate(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	c.DatabaseURL, c.RuntimeRole, c.DevSeed = db.Runtime, db.Role, false
	owner, err := appcore.Open(ctx, db.Owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(owner.Close)
	if _, err = owner.Exec(ctx, b.PrintGrants(c)); err != nil {
		t.Fatal(err)
	}
	runtime, err := appcore.Open(ctx, c.DatabaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(runtime.Close)
	return Fixture{Config: c, Owner: owner, Runtime: runtime}
}
