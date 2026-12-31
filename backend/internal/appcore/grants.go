package appcore

import (
	"context"

	"github.com/StuHelper/stuhelper/backend/db"
	"github.com/jackc/pgx/v5/pgxpool"
)

func (*Builder) PrintExtensionGrants(c Config) string {
	return db.PrintExtensionGrants(c.RuntimeRole)
}

func (b *Builder) VerifyCatalogGrantsForOwner(ctx context.Context, runtime *pgxpool.Pool, role, _ string) error {
	return b.VerifyCatalogGrants(ctx, runtime, role)
}
