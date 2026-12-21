package attachment

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Different owners can release overlapping sets of blobs in the same batch.
const decrementRefs = `, counts AS (SELECT blob_id,count(*) n FROM released GROUP BY blob_id),
 locked AS MATERIALIZED (
 SELECT c.blob_id,c.n FROM counts c JOIN core.media_blobs b ON b.id=c.blob_id
 ORDER BY c.blob_id FOR UPDATE OF b)
 UPDATE core.media_blobs b SET ref_count=ref_count-locked.n,updated_at=now() FROM locked WHERE b.id=locked.blob_id`

// Release removes unreferenced assets for the supplied module targets.
// At closure the content hooks have already detached images and draft files.
// Release those assets and staging uploads together, preserving all live references.
func Release(ctx context.Context, tx pgx.Tx, uid, module string, targets ...string) error {
	_, err := tx.Exec(ctx, `WITH released AS (UPDATE core.media_assets a SET state='deleted',updated_at=now()
 WHERE a.owner_id=$1 AND (
   ($2='' AND (a.state='staging' OR (a.state='active' AND a.module IN ('community','resources'))))
   OR (a.state='active' AND a.module=$2 AND a.target_id=ANY($3::uuid[])))
 AND NOT EXISTS (SELECT FROM core.resource_files f WHERE f.media_asset_id=a.id)
 AND NOT EXISTS (SELECT FROM core.community_post_images i WHERE i.media_asset_id=a.id)
 RETURNING blob_id)`+decrementRefs, uid, module, targets)
	return err
}

func ExpireStaging(ctx context.Context, p *pgxpool.Pool) error {
	for {
		// The batch may contain many assets for one blob. Drain until no references changed.
		tag, err := p.Exec(ctx, `WITH candidates AS (
 SELECT id FROM core.media_assets a WHERE state='staging' AND created_at<now()-interval '24 hours'
 AND NOT EXISTS (SELECT FROM core.resource_files f WHERE f.media_asset_id=a.id)
 AND NOT EXISTS (SELECT FROM core.community_post_images i WHERE i.media_asset_id=a.id)
 ORDER BY created_at,id LIMIT 200 FOR UPDATE SKIP LOCKED),
 released AS (UPDATE core.media_assets SET state='deleted',updated_at=now() WHERE id IN (SELECT id FROM candidates) RETURNING blob_id)`+decrementRefs)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
	}
}
