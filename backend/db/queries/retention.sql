-- name: LockHoldAssets :many
SELECT id::text,blob_id::text FROM core.media_assets WHERE id=ANY(sqlc.arg(ids)::text[]::uuid[])
 ORDER BY id FOR UPDATE;

-- name: LockHoldBlobs :exec
SELECT id FROM core.media_blobs WHERE id=ANY(sqlc.arg(ids)::text[]::uuid[]) ORDER BY id FOR UPDATE;

-- name: InsertMediaHold :execrows
INSERT INTO core.media_holds(id,scope,object_key,case_ref,basis,purpose,end_condition,review_at,expires_at,evidence_enc,key_id)
 VALUES(sqlc.arg(id)::text::uuid,sqlc.arg(scope),sqlc.arg(object_key),sqlc.arg(case_ref),sqlc.arg(basis),sqlc.arg(purpose),
 sqlc.arg(end_condition),sqlc.arg(review_at)::timestamptz,sqlc.arg(expires_at)::timestamptz,sqlc.arg(evidence_enc),nullif(sqlc.arg(key_id)::text,''))
 ON CONFLICT(id) DO NOTHING;

-- name: InsertMediaPins :exec
INSERT INTO core.media_hold_assets(hold_id,asset_id)
 SELECT sqlc.arg(id)::text::uuid, a FROM unnest(sqlc.arg(assets)::text[]::uuid[]) AS a ORDER BY a;

-- name: MatchMediaHold :one
SELECT h.evidence_enc,coalesce(h.key_id,'')::text AS key_id,
 ARRAY(SELECT asset_id::text FROM core.media_hold_assets WHERE hold_id=h.id ORDER BY asset_id)::text[] AS assets
 FROM core.media_holds h WHERE h.id=sqlc.arg(id)::text::uuid AND h.scope=sqlc.arg(scope) AND h.object_key=sqlc.arg(object_key)
 AND h.case_ref=sqlc.arg(case_ref) AND h.basis=sqlc.arg(basis) AND h.purpose=sqlc.arg(purpose)
 AND h.end_condition=sqlc.arg(end_condition) AND h.review_at=sqlc.arg(review_at)::timestamptz AND h.expires_at=sqlc.arg(expires_at)::timestamptz
 AND h.released_at IS NULL;

-- name: ReleaseMediaHold :execrows
UPDATE core.media_holds SET released_at=statement_timestamp() WHERE id=sqlc.arg(id)::text::uuid
 AND case_ref=sqlc.arg(case_ref) AND released_at IS NULL;

-- name: FreezeAudit :one
SELECT to_jsonb(a)::jsonb FROM platform.audit_logs a WHERE a.id=sqlc.arg(id)::text::uuid;

-- name: FreezeReplay :one
SELECT jsonb_build_object('request_hash',request_hash,'status',status_code,'result',response_body,
 'expires_at',expires_at,'created_at',created_at)::jsonb FROM platform.idempotency_replays
 WHERE scope=sqlc.arg(scope) AND idempotency_key=sqlc.arg(replay_key) FOR SHARE;
