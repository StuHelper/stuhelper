package attachment

import (
	"context"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Release removes unreferenced assets for the supplied module targets.
// At closure the content hooks have already detached images and draft files.
// Release those assets and staging uploads together, preserving all live references.
func Release(ctx context.Context, tx pgx.Tx, uid, module string, targets ...string) error {
	return sqlc.New(tx).ReleaseMediaAssets(ctx, sqlc.ReleaseMediaAssetsParams{Uid: uid, Module: module, Targets: targets})
}

func ExpireStaging(ctx context.Context, p *pgxpool.Pool) error {
	for {
		// The batch may contain many assets for one blob. Drain until no references changed.
		affected, err := sqlc.New(p).ExpireStagingAssets(ctx)
		if err != nil || affected == 0 {
			return err
		}
	}
}
