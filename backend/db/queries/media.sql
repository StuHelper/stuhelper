-- name: ReleaseMediaAssets :exec
WITH candidates AS MATERIALIZED (
 SELECT id FROM core.media_assets a
 WHERE (sqlc.arg(uid)::text='' OR a.owner_id=sqlc.arg(uid)::text::uuid) AND (
   (sqlc.arg(module)::text='' AND (a.state='staging' OR (a.state='active' AND a.module IN ('community','resources','identity','teacher_homepage'))))
   OR (a.state='active' AND a.module=sqlc.arg(module)::text AND a.target_id=ANY(sqlc.arg(targets)::text[]::uuid[])))
 AND NOT EXISTS (SELECT FROM core.wiki_images wi WHERE wi.asset_id=a.id)
 AND NOT EXISTS (SELECT FROM core.resource_files f WHERE f.media_asset_id=a.id)
 AND NOT EXISTS (SELECT FROM core.community_post_images i WHERE i.media_asset_id=a.id)
 AND NOT EXISTS (SELECT FROM identity.users u WHERE u.avatar_asset_id=a.id OR u.pending_avatar_asset_id=a.id)
 AND NOT EXISTS (SELECT FROM platform.feedback_attachments fa WHERE fa.media_asset_id=a.id)
 AND NOT EXISTS (SELECT FROM core.teacher_homepage_profiles p WHERE p.photo_asset_id=a.id)
 AND NOT EXISTS (SELECT FROM core.teacher_homepage_body_assets ba WHERE ba.media_asset_id=a.id)
 AND NOT EXISTS (SELECT FROM core.teacher_homepage_controls c WHERE c.override_photo_asset_id=a.id)
 AND NOT EXISTS (SELECT FROM core.teacher_homepage_request_assets ra WHERE ra.media_asset_id=a.id)
 ORDER BY a.id FOR UPDATE),
 released AS (UPDATE core.media_assets SET state='deleted',updated_at=now() WHERE id IN (SELECT id FROM candidates)
 RETURNING blob_id,cleanup_started_at),
-- Different owners may release overlapping sets of blobs.
counts AS (SELECT blob_id,count(*) n FROM released WHERE cleanup_started_at IS NOT NULL GROUP BY blob_id),
 locked AS MATERIALIZED (
 SELECT c.blob_id,c.n FROM counts c JOIN core.media_blobs b ON b.id=c.blob_id
 ORDER BY c.blob_id FOR UPDATE OF b)
 UPDATE core.media_blobs b SET ref_count=ref_count-locked.n,updated_at=now() FROM locked WHERE b.id=locked.blob_id;

-- name: ExpireStagingAssets :one
WITH candidates AS (
 SELECT id FROM core.media_assets a WHERE state='staging' AND created_at<now()-interval '24 hours'
 AND NOT EXISTS (SELECT FROM core.wiki_images wi WHERE wi.asset_id=a.id)
 AND NOT EXISTS (SELECT FROM core.resource_files f WHERE f.media_asset_id=a.id)
 AND NOT EXISTS (SELECT FROM core.community_post_images i WHERE i.media_asset_id=a.id)
 AND NOT EXISTS (SELECT FROM identity.users u WHERE u.avatar_asset_id=a.id OR u.pending_avatar_asset_id=a.id)
 AND NOT EXISTS (SELECT FROM platform.feedback_attachments fa WHERE fa.media_asset_id=a.id)
 AND NOT EXISTS (SELECT FROM core.teacher_homepage_profiles p WHERE p.photo_asset_id=a.id)
 AND NOT EXISTS (SELECT FROM core.teacher_homepage_body_assets ba WHERE ba.media_asset_id=a.id)
 AND NOT EXISTS (SELECT FROM core.teacher_homepage_controls c WHERE c.override_photo_asset_id=a.id)
 AND NOT EXISTS (SELECT FROM core.teacher_homepage_request_assets ra WHERE ra.media_asset_id=a.id)
 ORDER BY created_at,id LIMIT 200 FOR UPDATE SKIP LOCKED),
 released AS (UPDATE core.media_assets SET state='deleted',updated_at=now() WHERE id IN (SELECT id FROM candidates)
    RETURNING blob_id,cleanup_started_at),
-- Different owners may release overlapping sets of blobs.
counts AS (SELECT blob_id,count(*) n FROM released WHERE cleanup_started_at IS NOT NULL GROUP BY blob_id),
 locked AS MATERIALIZED (
 SELECT c.blob_id,c.n FROM counts c JOIN core.media_blobs b ON b.id=c.blob_id
 ORDER BY c.blob_id FOR UPDATE OF b)
, deducted AS (UPDATE core.media_blobs b SET ref_count=ref_count-locked.n,updated_at=now() FROM locked WHERE b.id=locked.blob_id RETURNING b.id) SELECT count(*) FROM released;

-- name: ResumeReleasedAssets :one
WITH candidates AS (
 SELECT id FROM core.media_assets a WHERE state='deleted' AND released_at IS NOT NULL AND cleanup_started_at IS NULL
 AND NOT EXISTS (SELECT FROM core.active_media_holds h WHERE h.asset_id=a.id AND h.scope='content')
 ORDER BY released_at,id LIMIT 200 FOR UPDATE SKIP LOCKED),
 released AS (UPDATE core.media_assets SET state='deleted',updated_at=now() WHERE id IN (SELECT id FROM candidates)
    RETURNING blob_id,cleanup_started_at),
-- Different owners may release overlapping sets of blobs.
counts AS (SELECT blob_id,count(*) n FROM released WHERE cleanup_started_at IS NOT NULL GROUP BY blob_id),
 locked AS MATERIALIZED (
 SELECT c.blob_id,c.n FROM counts c JOIN core.media_blobs b ON b.id=c.blob_id
 ORDER BY c.blob_id FOR UPDATE OF b)
, deducted AS (UPDATE core.media_blobs b SET ref_count=ref_count-locked.n,updated_at=now() FROM locked WHERE b.id=locked.blob_id RETURNING b.id) SELECT count(*) FROM released;

-- name: AbandonMediaBlob :exec
WITH abandoned AS (
 UPDATE core.media_blobs SET state='deleting',updated_at=now()-interval '11 minutes' WHERE id=sqlc.arg(id)::text::uuid
    AND state='uploading'
 RETURNING storage_driver,protection_class,sha256)
 SELECT pg_notify('stuhelper_media_blob',storage_driver||':'||protection_class||':'||sha256) FROM abandoned;

-- name: LockMediaBlob :one
SELECT id::text,state FROM core.media_blobs WHERE storage_driver=sqlc.arg(driver)::text
    AND protection_class=sqlc.arg(protection_class)::text AND sha256=sqlc.arg(sha)::text
    AND state IN ('ready','uploading') FOR UPDATE;

-- name: CreateMediaBlob :one
WITH b AS (SELECT uuidv7() AS id) INSERT INTO core.media_blobs(id,storage_driver,object_key,sha256,size_bytes,protection_class,stored_size_bytes,mime_type,state)
 SELECT id,sqlc.arg(driver)::text,'blobs/'||left(sqlc.arg(sha)::text,2)||'/'||id::text,sqlc.arg(sha)::text,sqlc.arg(size)::bigint,
    sqlc.arg(protection_class)::text,sqlc.arg(stored_size)::bigint,sqlc.arg(mime)::text,'uploading' FROM b ON CONFLICT DO NOTHING RETURNING id::text,object_key;

-- name: CompleteMediaUpload :one
UPDATE core.media_uploads SET state='ready',uploaded_bytes=declared_size,expected_sha256=sqlc.arg(sha)::text,
    detected_mime=sqlc.arg(mime)::text,blob_id=sqlc.arg(blob)::text::uuid,asset_id=sqlc.arg(asset)::text::uuid,updated_at=now()
    WHERE id=sqlc.arg(id)::text::uuid AND state='completing' RETURNING id::text;

-- name: MarkUploadCleaned :exec
UPDATE core.media_uploads SET cleaned=true WHERE staging_key=sqlc.arg(staging_key)::text AND state IN ('aborted','expired','ready');

-- name: AbortUserUploads :exec
UPDATE core.media_uploads SET state='aborted',updated_at=now() WHERE owner_id=sqlc.arg(uid)::text::uuid
    AND state IN ('open','completing');

-- name: UserStagingKeys :many
SELECT staging_key FROM core.media_uploads WHERE owner_id=sqlc.arg(uid)::text::uuid AND state='aborted' AND NOT cleaned;

-- name: ExpireMediaUploads :execrows
DELETE FROM core.media_uploads WHERE ctid=ANY(ARRAY(
 SELECT ctid FROM core.media_uploads WHERE cleaned AND updated_at<now()-interval '1 day' ORDER BY updated_at LIMIT 1000
    FOR UPDATE SKIP LOCKED));

-- name: ClaimStaleUploads :many
WITH candidates AS (SELECT id FROM core.media_uploads WHERE NOT cleaned AND
 (state IN ('expired','aborted','ready') OR (state='open' AND expires_at<=now()) OR (state='completing'
    AND updated_at<now()-interval '2 hours')) ORDER BY updated_at,id LIMIT 200 FOR UPDATE SKIP LOCKED)
 UPDATE core.media_uploads SET state=CASE WHEN state IN ('open','completing') THEN 'expired' ELSE state END,updated_at=now()
    WHERE id IN (SELECT id FROM candidates) RETURNING staging_key;

-- name: LockUnusedBlob :one
 SELECT b.id::text FROM core.media_blobs b WHERE b.storage_driver=sqlc.arg(driver)::text AND b.ref_count=0 AND
 (b.state='ready' OR (b.state='deleting' AND b.updated_at<now()-interval '10 minutes') OR (b.state='uploading'
    AND b.updated_at<now()-interval '2 hours'))
 AND NOT EXISTS (SELECT FROM core.active_media_holds h WHERE h.blob_id=b.id AND h.scope='content')
 AND NOT EXISTS (SELECT FROM core.homepage_body_digests d JOIN core.homepage_body_pins p USING(sha256) WHERE d.blob_id=b.id)
 AND NOT EXISTS (SELECT FROM core.storage_replicas r WHERE r.blob_id=b.id AND r.state='syncing'
                 AND r.updated_at>=statement_timestamp()-interval '30 minutes')
 AND NOT EXISTS (SELECT FROM core.media_assets a WHERE a.blob_id=b.id AND a.state<>'deleted') LIMIT 1 FOR UPDATE SKIP LOCKED;

-- name: MarkBlobDeleted :exec
WITH done AS (
 UPDATE core.media_blobs SET state='deleted',updated_at=now() WHERE id=sqlc.arg(id)::text::uuid AND state='deleting' RETURNING id)
UPDATE core.media_assets SET cleaned_at=now() WHERE blob_id IN (SELECT id FROM done)
 AND cleanup_started_at IS NOT NULL AND cleaned_at IS NULL;

-- name: FinishSharedReleases :execrows
UPDATE core.media_assets a SET cleaned_at=statement_timestamp() WHERE id IN (
 SELECT x.id FROM core.media_assets x JOIN core.media_blobs b ON b.id=x.blob_id
 WHERE x.cleanup_started_at IS NOT NULL AND x.cleaned_at IS NULL AND (b.ref_count>0 OR b.state='deleted')
 ORDER BY x.id LIMIT 200 FOR UPDATE OF x SKIP LOCKED);

-- name: AbortMediaUpload :one
UPDATE core.media_uploads SET state='aborted',updated_at=now() WHERE id=sqlc.arg(id)::text::uuid
    AND owner_id=sqlc.arg(uid)::text::uuid AND state IN ('open','completing') RETURNING staging_key,old.state::text AS old_state;

-- name: GetMediaUpload :one
SELECT id::text,state,uploaded_bytes,declared_size,coalesce(asset_id::text,'')::text AS asset_id,
    coalesce(detected_mime,'')::text AS detected_mime,filename,expected_sha256 FROM core.media_uploads
    WHERE id=sqlc.arg(id)::text::uuid AND owner_id=sqlc.arg(uid)::text::uuid;

-- name: UploadSchoolID :one
SELECT id::text FROM core.schools WHERE slug=sqlc.arg(school)::text AND status='active';

-- name: NewUploadID :one
SELECT uuidv7()::text;

-- name: LockReusableBlob :one
SELECT b.id::text AS id,a.mime_type FROM core.media_assets a JOIN core.media_blobs b ON b.id=a.blob_id
    WHERE a.owner_id=sqlc.arg(uid)::text::uuid AND a.purpose=sqlc.arg(purpose)::text AND a.state IN ('staging','active')
    AND (a.purpose <> 'wiki_image' OR a.school_id=nullif(sqlc.arg(school_id)::text,'')::uuid)
    AND b.sha256=sqlc.arg(sha)::text AND b.size_bytes=sqlc.arg(size)::bigint AND b.storage_driver=sqlc.arg(driver)::text
    AND b.protection_class=sqlc.arg(protection_class)::text
    AND b.state='ready' LIMIT 1 FOR UPDATE OF b;

-- name: CountOpenUploads :one
SELECT count(*) FROM core.media_uploads WHERE owner_id=sqlc.arg(uid)::text::uuid AND state IN ('open','completing')
    AND expires_at>now();

-- name: CreateMediaUpload :exec
INSERT INTO core.media_uploads(id,owner_id,school_id,purpose,filename,declared_size,expected_sha256,state,staging_key,uploaded_bytes,detected_mime,asset_id,blob_id)
 VALUES(sqlc.arg(id)::text::uuid,sqlc.arg(uid)::text::uuid,nullif(sqlc.arg(school)::text,'')::uuid,sqlc.arg(purpose)::text,
    sqlc.arg(filename)::text,sqlc.arg(size)::bigint,sqlc.arg(sha)::text,sqlc.arg(state)::text,sqlc.arg(id)::text,
    sqlc.arg(uploaded)::bigint,sqlc.arg(mime)::text,nullif(sqlc.arg(asset)::text,'')::uuid,(SELECT blob_id FROM core.media_assets
    WHERE id=nullif(sqlc.arg(asset)::text,'')::uuid));

-- name: CreateMediaAsset :one
WITH ref AS (UPDATE core.media_blobs SET ref_count=ref_count+1,state='ready',updated_at=now() WHERE id=sqlc.arg(blob)::text::uuid
    AND state IN ('ready','uploading')
 RETURNING *,CASE WHEN old.state='uploading' THEN pg_notify('stuhelper_media_blob',storage_driver||':'||protection_class||':'||sha256) END)
 INSERT INTO core.media_assets(owner_id,school_id,blob_id,purpose,filename,mime_type,size_bytes,sha256,state,staged_width,staged_height)
    SELECT nullif(sqlc.arg(uid)::text,'')::uuid,nullif(sqlc.arg(school_id)::text,'')::uuid,id,sqlc.arg(purpose)::text,sqlc.arg(filename)::text,
    sqlc.arg(mime)::text,size_bytes,sha256,'staging',nullif(sqlc.arg(width)::int,0),nullif(sqlc.arg(height)::int,0) FROM ref RETURNING id::text;

-- name: CreateSystemMediaAsset :one
WITH ref AS (UPDATE core.media_blobs SET ref_count=ref_count+1,state='ready',updated_at=now() WHERE id=sqlc.arg(blob)::text::uuid
    AND state IN ('ready','uploading')
 RETURNING *,CASE WHEN old.state='uploading' THEN pg_notify('stuhelper_media_blob',storage_driver||':'||protection_class||':'||sha256) END)
 INSERT INTO core.media_assets(owner_id,school_id,blob_id,purpose,filename,mime_type,size_bytes,sha256,state,module,target_id)
    SELECT NULL,nullif(sqlc.arg(school_id)::text,'')::uuid,id,sqlc.arg(purpose)::text,sqlc.arg(filename)::text,
    sqlc.arg(mime)::text,size_bytes,sha256,'active',sqlc.arg(module)::text,sqlc.arg(target_id)::text::uuid FROM ref RETURNING id::text;

-- name: MediaUploadAborted :one
SELECT state='aborted' AS aborted FROM core.media_uploads WHERE id=sqlc.arg(id)::text::uuid;

-- name: ResetMediaUpload :execrows
UPDATE core.media_uploads SET state='open',uploaded_bytes=sqlc.arg(uploaded)::bigint,updated_at=now()
    WHERE id=sqlc.arg(id)::text::uuid AND state='completing' AND uploaded_bytes=sqlc.arg(uploaded)::bigint;

-- name: ClaimMediaUpload :one
UPDATE core.media_uploads SET state='completing',updated_at=now() WHERE id=sqlc.arg(id)::text::uuid
    AND owner_id=sqlc.arg(uid)::text::uuid AND state='open' AND uploaded_bytes=sqlc.arg(uploaded)::bigint AND expires_at>now()
 RETURNING id::text,filename,declared_size,uploaded_bytes,expected_sha256,purpose,staging_key,
    coalesce(school_id::text,'')::text AS school_id,coalesce((SELECT slug
    FROM core.schools WHERE id=school_id),'')::text AS school;

-- name: AbortCompletingUpload :exec
UPDATE core.media_uploads SET state='aborted',updated_at=now() WHERE id=sqlc.arg(id)::text::uuid AND state='completing';

-- name: AdvanceMediaUpload :one
UPDATE core.media_uploads SET state='open',uploaded_bytes=sqlc.arg(uploaded)::bigint,updated_at=now()
    WHERE id=sqlc.arg(id)::text::uuid AND state='completing' RETURNING id::text;

-- name: ClaimUnusedBlob :one
UPDATE core.media_blobs SET state='deleting',updated_at=now() WHERE id=(
 SELECT b.id FROM core.media_blobs b WHERE b.id=sqlc.arg(candidate)::text::uuid AND b.storage_driver=sqlc.arg(driver)::text AND b.ref_count=0 AND
 (b.state='ready' OR (b.state='deleting' AND b.updated_at<now()-interval '10 minutes') OR (b.state='uploading'
    AND b.updated_at<now()-interval '2 hours'))
 AND NOT EXISTS (SELECT FROM core.active_media_holds h WHERE h.blob_id=b.id AND h.scope='content')
 AND NOT EXISTS (SELECT FROM core.homepage_body_digests d JOIN core.homepage_body_pins p USING(sha256) WHERE d.blob_id=b.id)
 AND NOT EXISTS (SELECT FROM core.storage_replicas r WHERE r.blob_id=b.id AND r.state='syncing'
                 AND r.updated_at>=statement_timestamp()-interval '30 minutes')
 AND NOT EXISTS (SELECT FROM core.media_assets a WHERE a.blob_id=b.id AND a.state<>'deleted') LIMIT 1 FOR UPDATE SKIP LOCKED)
    RETURNING id::text,object_key,
 coalesce(CASE WHEN old.state='uploading' THEN pg_notify('stuhelper_media_blob',storage_driver||':'||protection_class||':'||sha256) END::text, '')::text AS notified;
