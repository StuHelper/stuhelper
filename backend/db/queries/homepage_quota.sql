-- name: HomepageQuota :one
SELECT used_bytes,quota_bytes,fallbacks FROM core.homepage_body_quota WHERE singleton;

-- name: LockHomepageQuota :one
SELECT used_bytes,quota_bytes FROM core.homepage_body_quota WHERE singleton FOR UPDATE;

-- name: AddHomepageFallback :exec
UPDATE core.homepage_body_quota SET fallbacks=fallbacks+1 WHERE singleton;

-- name: GetBodyDigest :one
SELECT d.blob_id::text AS blob,d.size_bytes,coalesce(d.owner_batch,'')::text AS owner,b.state
 FROM core.homepage_body_digests d JOIN core.media_blobs b ON b.id=d.blob_id
 WHERE d.sha256=sqlc.arg(sha)::text FOR UPDATE OF b;

-- name: AddBodyDigest :exec
WITH added AS (INSERT INTO core.homepage_body_digests(sha256,size_bytes,blob_id,owner_batch)
 VALUES(sqlc.arg(sha)::text,sqlc.arg(size)::bigint,sqlc.arg(blob)::text::uuid,nullif(sqlc.arg(batch)::text,'')) RETURNING size_bytes)
 UPDATE core.homepage_body_quota SET used_bytes=used_bytes+added.size_bytes FROM added WHERE singleton;

-- name: PinBodyDigest :exec
INSERT INTO core.homepage_body_pins(batch_id,site_id,sha256)
 VALUES(sqlc.arg(batch)::text,sqlc.arg(site)::text::uuid,sqlc.arg(sha)::text) ON CONFLICT DO NOTHING;

-- name: ExpireBodyPins :exec
DELETE FROM core.homepage_body_pins WHERE generation=0 AND (expires_at<=now() OR batch_id=sqlc.arg(abandoned)::text);

-- name: DropPreviousBodyPins :exec
DELETE FROM core.homepage_body_pins WHERE site_id=sqlc.arg(site)::text::uuid AND generation=2;

-- name: RotateBodyPins :exec
UPDATE core.homepage_body_pins SET generation=2 WHERE site_id=sqlc.arg(site)::text::uuid AND generation=1;

-- name: PromoteBodyPins :execrows
UPDATE core.homepage_body_pins p SET generation=1,expires_at=NULL FROM core.homepage_body_digests d JOIN core.media_blobs b ON b.id=d.blob_id
 WHERE p.batch_id=sqlc.arg(batch)::text AND p.generation=0 AND p.expires_at>clock_timestamp()
 AND p.sha256=d.sha256 AND (d.owner_batch IS NULL OR d.owner_batch=p.batch_id)
 AND b.state='ready' AND b.sha256=d.sha256 AND b.size_bytes=d.size_bytes;

-- name: ReapBodyDigests :exec
WITH removed AS (
 DELETE FROM core.homepage_body_digests d USING core.media_blobs b
 WHERE b.id=d.blob_id AND (b.state='deleted' OR b.id::text=sqlc.arg(missing)::text OR (b.state='ready' AND b.ref_count>0))
 AND NOT EXISTS (SELECT FROM core.homepage_body_pins p WHERE p.sha256=d.sha256)
 AND NOT EXISTS (SELECT FROM core.teacher_homepage_body_assets a JOIN core.media_assets m ON m.id=a.media_asset_id
 JOIN core.media_blobs live ON live.id=m.blob_id WHERE live.sha256=d.sha256)
 RETURNING d.size_bytes)
 UPDATE core.homepage_body_quota SET used_bytes=used_bytes-(SELECT coalesce(sum(size_bytes),0) FROM removed) WHERE singleton;

-- name: FinishBodyUpload :execrows
WITH ready AS (
 UPDATE core.media_blobs b SET state='ready',updated_at=now()
 FROM core.homepage_body_digests d JOIN core.homepage_body_pins p USING(sha256)
 WHERE b.id=sqlc.arg(blob)::text::uuid AND d.blob_id=b.id AND d.owner_batch=sqlc.arg(batch)::text
 AND p.batch_id=d.owner_batch AND p.expires_at>clock_timestamp() AND b.state='uploading'
 RETURNING b.id,pg_notify('stuhelper_media_blob',b.storage_driver||':'||b.protection_class||':'||b.sha256))
 UPDATE core.homepage_body_digests SET owner_batch=NULL WHERE blob_id IN (SELECT id FROM ready);

-- name: LockHomepageSiteForSnapshot :one
SELECT id::text FROM core.teacher_homepage_sites WHERE id=sqlc.arg(site)::text::uuid FOR UPDATE;

-- name: RemoveAbsentBodyReferences :many
WITH removed AS (
 DELETE FROM core.teacher_homepage_body_assets b USING core.teacher_homepage_profiles p
 WHERE p.id=b.profile_id AND p.site_id=sqlc.arg(site)::text::uuid AND NOT p.present AND b.media_asset_id IS NOT NULL
 RETURNING b.profile_id)
 SELECT DISTINCT profile_id::text FROM removed;
