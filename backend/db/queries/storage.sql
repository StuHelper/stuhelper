-- name: StorageUsage :one
SELECT count(*) AS blobs,coalesce(sum(size_bytes),0)::bigint AS bytes FROM core.media_blobs
    WHERE storage_driver=sqlc.arg(driver)::text AND state='ready';

-- name: ReadStoragePoolSummary :one
SELECT
    (SELECT count(*)::bigint FROM core.storage_replicas WHERE pool_kind='managed' AND state='healthy') AS healthy_managed_replicas,
    (SELECT count(*)::bigint FROM core.storage_replicas WHERE pool_kind='managed' AND state='corrupt') AS corrupt_managed_replicas,
    (SELECT count(*)::bigint FROM core.storage_replicas WHERE pool_kind='managed' AND state IN ('draining','deleting')) AS draining_managed_replicas,
    (SELECT count(*)::bigint FROM core.media_blobs WHERE protection_class='restricted' AND state='ready') AS total_restricted_blobs;

-- name: CountPendingRewrapEnvelopes :one
SELECT count(*)::bigint
FROM core.storage_envelopes e
JOIN core.media_blobs b ON b.id = e.blob_id
WHERE e.key_id <> sqlc.arg(active_key_id)::text
  AND b.state IN ('uploading', 'ready');

-- name: StorageNodeReplicaStats :one
-- A claimed delete still owns its remote bytes until the provider receipt.
-- Excluding it here lets the drain checker retire credentials during I/O.
SELECT
    count(*) FILTER (WHERE state IN ('syncing','healthy'))::bigint AS active_replicas,
    count(*) FILTER (WHERE state IN ('draining','deleting'))::bigint AS draining_replicas,
    count(*) FILTER (WHERE state = 'corrupt')::bigint AS corrupt_replicas,
    coalesce(sum(stored_size_bytes) FILTER (WHERE state IN ('syncing','healthy','draining','deleting')), 0)::bigint AS active_bytes
FROM core.storage_replicas
WHERE pool_kind = 'managed'
  AND node_id = sqlc.arg(node_id)::text;

-- name: GetBlobForRead :one
SELECT
    b.id::text AS id,
    b.storage_driver,
    b.object_key,
    b.sha256,
    b.size_bytes,
    b.protection_class,
    b.stored_size_bytes,
    b.state,
    coalesce(e.format_version, 0)::smallint AS format_version,
    coalesce(e.cipher_suite, 0)::smallint AS cipher_suite,
    coalesce(e.chunk_size, 0)::int AS chunk_size,
    coalesce(e.key_id, '')::text AS key_id,
    e.nonce_prefix,
    e.wrapped_dek,
    coalesce(e.header_sha256, '')::text AS header_sha256
FROM core.media_blobs b
LEFT JOIN core.storage_envelopes e ON e.blob_id = b.id
WHERE b.id = sqlc.arg(blob_id)::text::uuid;

-- name: InsertStorageEnvelope :exec
INSERT INTO core.storage_envelopes(
    blob_id, format_version, cipher_suite, chunk_size, key_id, nonce_prefix, wrapped_dek, header_sha256
)
SELECT
    b.id,
    sqlc.arg(format_version)::smallint,
    sqlc.arg(cipher_suite)::smallint,
    sqlc.arg(chunk_size)::int,
    sqlc.arg(key_id)::text,
    sqlc.arg(nonce_prefix)::bytea,
    sqlc.arg(wrapped_dek)::bytea,
    sqlc.arg(header_sha256)::text
FROM core.media_blobs b
WHERE b.id = sqlc.arg(blob_id)::text::uuid
  AND b.protection_class = 'restricted'
ON CONFLICT (blob_id) DO NOTHING;

-- name: UpsertPrimaryStorageReplica :one
INSERT INTO core.storage_replicas(
    blob_id, pool_kind, node_id, driver_kind, remote_key, remote_revision, stored_size_bytes, state, verified_at
)
SELECT
    b.id,
    'primary',
    'primary',
    b.storage_driver,
    b.object_key,
    '',
    b.stored_size_bytes,
    'healthy',
    now()
FROM core.media_blobs b
WHERE b.id = sqlc.arg(blob_id)::text::uuid
  AND b.protection_class = 'restricted' AND b.state IN ('uploading','ready')
ON CONFLICT (blob_id, pool_kind, node_id) DO UPDATE SET
    driver_kind = EXCLUDED.driver_kind,
    remote_key = EXCLUDED.remote_key,
    stored_size_bytes = EXCLUDED.stored_size_bytes,
    state = 'healthy',
    verified_at = now(),
    last_error_code = '',
    updated_at = now()
WHERE core.storage_replicas.state <> 'retired_unverified'
RETURNING id::text;

-- name: InsertManagedStorageReplica :one
INSERT INTO core.storage_replicas(
    blob_id, pool_kind, node_id, driver_kind, remote_key, remote_revision, stored_size_bytes, state
)
SELECT
    b.id,
    'managed',
    sqlc.arg(node_id)::text,
    sqlc.arg(driver_kind)::text,
    sqlc.arg(remote_key)::text,
    '',
    b.stored_size_bytes,
    'syncing'
FROM core.media_blobs b
WHERE b.id = sqlc.arg(blob_id)::text::uuid
  AND b.protection_class = 'restricted'
  AND b.state = 'ready'
ON CONFLICT (blob_id, pool_kind, node_id) DO UPDATE SET
    id = EXCLUDED.id,
    driver_kind = EXCLUDED.driver_kind,
    remote_key = EXCLUDED.remote_key,
    remote_revision = '',
    stored_size_bytes = EXCLUDED.stored_size_bytes,
    state = 'syncing',
    last_error_code = '',
    updated_at = statement_timestamp()
WHERE core.storage_replicas.state IN ('corrupt', 'deleted')
   OR (core.storage_replicas.state='syncing'
       AND core.storage_replicas.updated_at < statement_timestamp()-interval '30 minutes')
RETURNING id::text;

-- name: ListHealthyBlobReplicas :many
SELECT
    id::text AS id,
    pool_kind,
    node_id,
    driver_kind,
    remote_key,
    stored_size_bytes
FROM core.storage_replicas
WHERE blob_id = sqlc.arg(blob_id)::text::uuid
  AND state = 'healthy'
ORDER BY CASE WHEN pool_kind = 'primary' THEN 0 ELSE 1 END, verified_at DESC NULLS LAST, id ASC;

-- name: ListActiveBlobReplicas :many
SELECT
    id::text AS id,
    pool_kind,
    node_id,
    driver_kind,
    remote_key,
    stored_size_bytes,
    state,
    (state='syncing' AND updated_at<statement_timestamp()-interval '30 minutes')::boolean AS lease_expired
FROM core.storage_replicas
WHERE blob_id = sqlc.arg(blob_id)::text::uuid
  AND state NOT IN ('deleted','retired_unverified')
ORDER BY CASE WHEN pool_kind = 'primary' THEN 0 ELSE 1 END, id ASC;

-- name: MarkStorageReplicaHealthy :execrows
UPDATE core.storage_replicas
SET state = 'healthy',
    remote_key = sqlc.arg(remote_key)::text,
    remote_revision = sqlc.arg(remote_revision)::text,
    verified_at = now(),
    last_error_code = '',
    updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid
  AND state='syncing';

-- name: MarkStorageReplicaCorrupt :exec
UPDATE core.storage_replicas
SET state = 'corrupt',
    last_error_code = left(sqlc.arg(err_code)::text, 64),
    updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid
  AND state IN ('syncing', 'healthy');

-- name: MarkStorageReplicaVerified :exec
UPDATE core.storage_replicas
SET verified_at = now(),
    last_error_code = '',
    updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid
  AND state = 'healthy';

-- name: MarkStorageReplicaDeleting :execrows
UPDATE core.storage_replicas
SET state = 'deleting',
    updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid
  AND state NOT IN ('deleted','retired_unverified')
  AND NOT EXISTS (SELECT FROM core.active_media_holds h WHERE h.blob_id=storage_replicas.blob_id AND h.scope='content');

-- name: MarkStorageReplicaDeleted :exec
UPDATE core.storage_replicas
SET state = 'deleted',
    last_error_code = '',
    updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid AND state <> 'retired_unverified';

-- name: RetireStorageReplica :exec
UPDATE core.storage_replicas
SET state='retired_unverified', last_error_code='retired_unverified',
    remote_key=sqlc.arg(remote_key)::text, updated_at=now()
WHERE id=sqlc.arg(id)::text::uuid AND pool_kind='managed'
  AND state NOT IN ('deleted','retired_unverified');

-- name: MarkNodeReplicasDraining :execrows
UPDATE core.storage_replicas
SET state = 'draining',
    updated_at = now()
WHERE pool_kind = 'managed'
  AND node_id = sqlc.arg(node_id)::text
  AND state IN ('syncing', 'healthy', 'corrupt');

-- name: ListReplicasForVerification :many
-- Rotate the oldest attempts first, including unsuccessful ones. Only a
-- successful verifier advances verified_at.
WITH candidates AS MATERIALIZED (
 SELECT r.id FROM core.storage_replicas r
JOIN core.media_blobs b ON b.id = r.blob_id
JOIN core.storage_envelopes e ON e.blob_id = b.id
WHERE r.state = 'healthy'
  AND b.protection_class = 'restricted'
  AND b.state = 'ready'
ORDER BY r.updated_at, r.id LIMIT sqlc.arg(batch_limit)::int FOR UPDATE OF r SKIP LOCKED
), attempted AS (
 UPDATE core.storage_replicas sr SET updated_at=statement_timestamp()
 FROM candidates c WHERE sr.id=c.id RETURNING sr.id
)
SELECT
    r.id::text AS replica_id,
    r.blob_id::text AS blob_id,
    r.pool_kind,
    r.node_id,
    r.driver_kind,
    r.remote_key,
    r.stored_size_bytes,
    b.sha256,
    b.size_bytes,
    e.format_version,
    e.cipher_suite,
    e.chunk_size,
    e.key_id,
    e.nonce_prefix,
    e.wrapped_dek,
    e.header_sha256
FROM core.storage_replicas r
JOIN core.media_blobs b ON b.id = r.blob_id
JOIN core.storage_envelopes e ON e.blob_id = b.id
JOIN attempted a ON a.id=r.id
ORDER BY r.updated_at, r.id;

-- name: ListDrainingReplicas :many
-- Rotate the oldest attempts first, including unsuccessful ones. Only a
-- successful verifier advances verified_at.
WITH candidates AS MATERIALIZED (
 SELECT r.id FROM core.storage_replicas r
JOIN core.media_blobs b ON b.id = r.blob_id
LEFT JOIN core.storage_envelopes e ON e.blob_id = b.id
WHERE r.pool_kind = 'managed'
  AND (r.state = 'draining' OR (r.state='deleting' AND b.state='ready' AND r.updated_at<statement_timestamp()-interval '10 minutes'))
  AND NOT EXISTS (SELECT FROM core.active_media_holds h WHERE h.blob_id=r.blob_id AND h.scope='content')
  AND (sqlc.arg(node_id)::text = '' OR r.node_id = sqlc.arg(node_id)::text)
ORDER BY r.updated_at, r.id LIMIT sqlc.arg(batch_limit)::int FOR UPDATE OF r SKIP LOCKED
), attempted AS (
 UPDATE core.storage_replicas sr SET updated_at=statement_timestamp()
 FROM candidates c WHERE sr.id=c.id RETURNING sr.id
)
SELECT
    r.id::text AS replica_id,
    r.blob_id::text AS blob_id,
    r.node_id,
    r.driver_kind,
    r.remote_key,
    r.stored_size_bytes,
    b.storage_driver,
    b.object_key,
    b.sha256,
    b.size_bytes,
    b.state AS blob_state,
    coalesce(e.format_version, 0)::smallint AS format_version,
    coalesce(e.cipher_suite, 0)::smallint AS cipher_suite,
    coalesce(e.chunk_size, 0)::int AS chunk_size,
    coalesce(e.key_id, '')::text AS key_id,
    e.nonce_prefix,
    e.wrapped_dek,
    coalesce(e.header_sha256, '')::text AS header_sha256
FROM core.storage_replicas r
JOIN core.media_blobs b ON b.id = r.blob_id
LEFT JOIN core.storage_envelopes e ON e.blob_id = b.id
JOIN attempted a ON a.id=r.id
ORDER BY r.updated_at, r.id;

-- name: ListOrphanReplicasForGC :many
-- Rotate the oldest attempts first, including unsuccessful ones. Only a
-- successful verifier advances verified_at.
WITH candidates AS MATERIALIZED (
 SELECT r.id FROM core.storage_replicas r
JOIN core.media_blobs b ON b.id = r.blob_id
WHERE r.state NOT IN ('deleted','retired_unverified')
  AND b.state IN ('deleting', 'deleted')
  AND NOT EXISTS (SELECT FROM core.active_media_holds h WHERE h.blob_id=b.id AND h.scope='content')
  AND (sqlc.arg(blob_id)::text = '' OR r.blob_id = nullif(sqlc.arg(blob_id)::text, '')::uuid)
ORDER BY r.updated_at, r.id LIMIT sqlc.arg(batch_limit)::int FOR UPDATE OF r SKIP LOCKED
), attempted AS (
 UPDATE core.storage_replicas sr SET updated_at=statement_timestamp()
 FROM candidates c WHERE sr.id=c.id RETURNING sr.id
)
SELECT
    r.id::text AS replica_id,
    r.blob_id::text AS blob_id,
    r.pool_kind,
    r.node_id,
    r.driver_kind,
    r.remote_key
FROM core.storage_replicas r
JOIN core.media_blobs b ON b.id = r.blob_id
JOIN attempted a ON a.id=r.id
ORDER BY CASE WHEN r.pool_kind = 'managed' THEN 0 ELSE 1 END, r.id ASC;

-- name: LockEnvelopesForRewrap :many
SELECT
    e.blob_id::text AS blob_id,
    e.key_id,
    e.nonce_prefix,
    e.wrapped_dek,
    e.header_sha256,
    b.size_bytes,
    b.sha256
FROM core.storage_envelopes e
JOIN core.media_blobs b ON b.id = e.blob_id
WHERE e.key_id <> sqlc.arg(active_key_id)::text
  AND b.state IN ('uploading', 'ready')
  AND (sqlc.arg(after_blob_id)::text = '' OR e.blob_id > nullif(sqlc.arg(after_blob_id)::text, '')::uuid)
ORDER BY e.blob_id ASC
LIMIT sqlc.arg(batch_limit)::int
FOR UPDATE OF e;

-- name: UpdateStorageEnvelopeKey :exec
UPDATE core.storage_envelopes
SET key_id = sqlc.arg(key_id)::text,
    wrapped_dek = sqlc.arg(wrapped_dek)::bytea,
    updated_at = now()
WHERE blob_id = sqlc.arg(blob_id)::text::uuid;

-- name: UnderReplicatedBlobs :one
-- Limit zero counts the whole set without materialising IDs. Workers use
-- keyset pages so a blob with no available placement cannot starve later IDs.
WITH deficient AS (
    SELECT b.id
    FROM core.media_blobs b
    WHERE b.state='ready' AND b.protection_class='restricted'
      AND b.id > coalesce(nullif(sqlc.arg(after_id)::text,'')::uuid, '00000000-0000-0000-0000-000000000000'::uuid)
      AND (
          NOT EXISTS (SELECT FROM core.storage_replicas r
                      WHERE r.blob_id=b.id AND r.pool_kind='primary' AND r.state='healthy')
          OR (SELECT count(*) FROM core.storage_replicas r
              WHERE r.blob_id=b.id AND r.pool_kind='managed' AND r.state='healthy') < sqlc.arg(managed_target)::int
      )
    ORDER BY b.id LIMIT nullif(sqlc.arg(batch_limit)::int,0)
)
SELECT count(*)::bigint AS under_replicated_blobs,
       coalesce(array_agg(id::text ORDER BY id) FILTER (WHERE sqlc.arg(batch_limit)::int>0),'{}')::text[] AS blob_ids
FROM deficient;

-- name: StartPrimaryRepair :one
-- Claim a ready blob before writing to the immutable primary key. A fresh
-- replica ID fences late completions from earlier attempts.
WITH live AS MATERIALIZED (
 SELECT b.* FROM core.media_blobs b WHERE b.id=sqlc.arg(blob_id)::text::uuid
 AND b.state='ready' AND b.protection_class='restricted' FOR UPDATE
)
INSERT INTO core.storage_replicas(blob_id,pool_kind,node_id,driver_kind,remote_key,stored_size_bytes,state)
SELECT id,'primary','primary',storage_driver,object_key,stored_size_bytes,'syncing' FROM live
ON CONFLICT (blob_id,pool_kind,node_id) DO UPDATE SET
 id=excluded.id,state='syncing',updated_at=statement_timestamp(),last_error_code=''
WHERE core.storage_replicas.state IN ('healthy','corrupt','deleted')
 OR (core.storage_replicas.state='syncing' AND core.storage_replicas.updated_at<statement_timestamp()-interval '30 minutes')
RETURNING id::text;

-- name: LockReplicaDrainBlob :exec
SELECT id FROM core.media_blobs WHERE id=sqlc.arg(id)::text::uuid FOR UPDATE;

-- name: ClaimReplicaDrain :execrows
UPDATE core.storage_replicas r SET state='deleting',updated_at=statement_timestamp()
 WHERE r.id=sqlc.arg(id)::text::uuid AND r.blob_id=sqlc.arg(blob)::text::uuid
 AND r.state IN ('draining','deleting') AND r.pool_kind='managed'
 AND NOT EXISTS(SELECT FROM core.active_media_holds h WHERE h.blob_id=r.blob_id AND h.scope='content');

-- name: MediaContentRetained :one
SELECT EXISTS(SELECT FROM core.active_media_holds WHERE blob_id=sqlc.arg(blob)::text::uuid AND scope='content');
