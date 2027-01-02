-- name: LockCourseResources :exec
SELECT id FROM core.resources WHERE course_id=sqlc.arg(source)::text::uuid AND school_id=sqlc.arg(sid)::text::uuid ORDER BY id
    FOR UPDATE;

-- name: LockTeacherResources :exec
SELECT id FROM core.resources WHERE teacher_id=sqlc.arg(source)::text::uuid AND school_id=sqlc.arg(sid)::text::uuid ORDER BY id
    FOR UPDATE;

-- name: MoveCourseResources :exec
WITH moved AS (
 UPDATE core.resources SET course_id=sqlc.arg(target)::text::uuid,campus_id=nullif(sqlc.arg(campus)::text,'')::uuid,
 updated_at=now(),revision=revision+1 WHERE course_id=sqlc.arg(source)::text::uuid AND school_id=sqlc.arg(sid)::text::uuid
    RETURNING id,campus_id,revision)
 UPDATE platform.moderation_tasks t SET campus_id=m.campus_id,revision=t.revision+1,target_revision=m.revision,updated_at=now()
 FROM moved m WHERE t.module='resources' AND t.target_id=m.id AND t.state='waiting';

-- name: MoveTeacherResources :exec
WITH moved AS (
 UPDATE core.resources SET teacher_id=sqlc.arg(target)::text::uuid,
 updated_at=now(),revision=revision+1 WHERE teacher_id=sqlc.arg(source)::text::uuid AND school_id=sqlc.arg(sid)::text::uuid
    RETURNING id,campus_id,revision)
 UPDATE platform.moderation_tasks t SET campus_id=m.campus_id,revision=t.revision+1,target_revision=m.revision,updated_at=now()
 FROM moved m WHERE t.module='resources' AND t.target_id=m.id AND t.state='waiting';

-- name: CountMergedDirectories :one
SELECT count(*) FROM core.resource_directories WHERE course_id IN (sqlc.arg(source)::text::uuid,sqlc.arg(target)::text::uuid);

-- name: MoveResourceDirectories :exec
UPDATE core.resource_directories SET course_id=sqlc.arg(target)::text::uuid,revision=revision+1,updated_at=now()
    WHERE course_id=sqlc.arg(source)::text::uuid;

-- name: LockUserResources :exec
SELECT id FROM core.resources WHERE uploader_id=sqlc.arg(uid)::text::uuid ORDER BY id FOR UPDATE;

-- Read unpublished versions in a fresh snapshot after locking all user resources.
-- name: UserUnpublishedResources :many
SELECT r.id::text FROM core.resources r WHERE r.uploader_id=sqlc.arg(uid)::text::uuid AND (
 r.pending_version_id IS NOT NULL OR r.active_version_id IS NULL
 OR EXISTS (SELECT FROM core.resource_versions v WHERE v.resource_id=r.id AND v.state IN ('draft','pending','rejected'))
) ORDER BY r.id;

-- name: DeleteUserPackages :exec
DELETE FROM core.resource_packages WHERE owner_id=sqlc.arg(uid)::text::uuid;

-- name: CloseResourceTasks :exec
UPDATE platform.moderation_tasks t SET state='failed',revision=t.revision+1,updated_at=now() FROM core.resources r
    WHERE r.uploader_id=sqlc.arg(uid)::text::uuid AND r.id=t.target_id AND t.module='resources' AND t.state='waiting'
    AND (r.active_version_id IS NULL OR t.content_kind IN ('resource','resource_edit','resource_delete_request','resource_appeal'));

-- name: ExpireResourcePackages :execrows
DELETE FROM core.resource_packages WHERE ctid=ANY(ARRAY(
 SELECT ctid FROM core.resource_packages WHERE expires_at<=now() ORDER BY expires_at LIMIT 1000));

-- name: LockResources :exec
SELECT id FROM core.resources WHERE id=ANY(sqlc.arg(ids)::text[]::uuid[]) ORDER BY id FOR UPDATE;

-- name: FailResourceTasks :exec
UPDATE platform.moderation_tasks SET state='failed',revision=revision+1,updated_at=now() WHERE target_id=sqlc.arg(id)::text::uuid
    AND module='resources' AND state='waiting' AND id::text<>sqlc.arg(except_id)::text;

-- name: SupersedeResourceVersion :exec
UPDATE core.resource_versions SET state='superseded' WHERE id=sqlc.arg(id)::text::uuid;

-- name: PublishResource :execrows
WITH v AS (UPDATE core.resource_versions SET state='published',decision_reason='',submitted_at=coalesce(submitted_at,now())
    WHERE id=sqlc.arg(version)::text::uuid AND state='pending' RETURNING *)
 UPDATE core.resources r SET active_version_id=v.id,pending_version_id=NULL,access=v.access,title=v.title,description=v.description,tags=v.tags,
    category_id=v.category_id,attributes=v.attributes,origin_kind=v.origin_kind,origin_source=v.origin_source,
    origin_author=v.origin_author,origin_license=v.origin_license,state='published',published_at=now(),revision=revision+1,
    updated_at=now() FROM v WHERE r.id=sqlc.arg(id)::text::uuid;

-- name: ResourceSubmissionFiles :many
SELECT a.mime_type,a.filename,a.size_bytes,a.state,b.state AS blob_state,b.protection_class,
    EXISTS(SELECT FROM core.storage_envelopes e WHERE e.blob_id=b.id) AS encrypted,
    v.access,v.origin_kind,v.upload_license_version,v.upload_license_digest,v.upload_license_confirmed_at
FROM core.resource_files f JOIN core.resource_versions v ON v.id=f.version_id
JOIN core.media_assets a ON a.id=f.media_asset_id JOIN core.media_blobs b ON b.id=a.blob_id
WHERE f.version_id=sqlc.arg(version)::text::uuid
ORDER BY a.id FOR SHARE OF v,a,b;

-- name: SubmitResourceVersion :one
UPDATE core.resource_versions SET state='pending',submitted_at=now() WHERE id=sqlc.arg(id)::text::uuid AND state='draft'
    RETURNING title,description;

-- name: SetResourceState :exec
UPDATE core.resources SET state=sqlc.arg(state)::text,updated_at=now(),revision=revision+1 WHERE id=sqlc.arg(id)::text::uuid;

-- name: SetResourceTaskVersion :exec
UPDATE platform.moderation_tasks SET payload=jsonb_build_object('version',sqlc.arg(version)::text) WHERE id=sqlc.arg(id)::text::uuid;

-- name: ResubmitResourceVersion :one
UPDATE core.resource_versions SET state='pending',decision_reason='' WHERE id=(SELECT id FROM core.resource_versions
    WHERE resource_id=sqlc.arg(id)::text::uuid AND state='rejected' ORDER BY version_no DESC LIMIT 1) RETURNING id::text;

-- name: RejectResourceVersion :execrows
UPDATE core.resource_versions SET state='rejected',decision_reason=sqlc.arg(reason)::text WHERE id=sqlc.arg(id)::text::uuid
    AND state='pending';

-- name: DecideResource :exec
UPDATE core.resources SET state=sqlc.arg(state)::text,pending_version_id=nullif(sqlc.arg(pending)::text,'')::uuid,updated_at=now(),
    revision=revision+1 WHERE id=sqlc.arg(id)::text::uuid;

-- name: SeedResourceCategory :exec
INSERT INTO core.resource_categories(school_id,slug,names,fields_schema,sort_order)
 SELECT id,sqlc.arg(slug)::text,jsonb_build_object('zh-CN',sqlc.arg(zh)::text,'en-US',sqlc.arg(en)::text),
 '[{"key":"year","type":"integer","names":{"zh-CN":"年份","en-US":"Year"},"filterable":true,"groupable":true},{"key":"completeness","type":"choice","names":{"zh-CN":"完整度","en-US":"Completeness"},"choices":["full","partial"],"filterable":true,"groupable":true}]',sqlc.arg(sort_order)::int
 FROM core.schools WHERE slug IN ('east','west') ON CONFLICT DO NOTHING;

-- name: ResourceSeedIDs :one
SELECT s.id::text AS school_id,c.id::text AS course_id,u.id::text AS user_id,k.id::text AS category_id FROM core.schools s
    JOIN core.courses c ON c.school_id=s.id JOIN core.resource_categories k ON k.school_id=s.id
    JOIN identity.users u ON u.username='admin' WHERE s.slug='east' AND c.course_code='MATH101' AND k.slug='slides';

-- name: SeedResourceDirectory :one
INSERT INTO core.resource_directories(school_id,course_id,names) SELECT sqlc.arg(school)::text::uuid,
    sqlc.arg(course)::text::uuid,'{"zh-CN":"课堂笔记","en-US":"Lecture notes"}' WHERE NOT EXISTS(SELECT FROM core.resource_directories
    WHERE course_id=sqlc.arg(course)::text::uuid) RETURNING id::text;

-- name: SeedResourceBlob :one
WITH b AS (SELECT uuidv7() id) INSERT INTO core.media_blobs(id,storage_driver,object_key,sha256,size_bytes,stored_size_bytes,mime_type,ref_count,state)
 SELECT id,'local','blobs/'||left(sqlc.arg(sha)::text,2)||'/'||id::text,sqlc.arg(sha)::text,
    sqlc.arg(size)::bigint,sqlc.arg(size)::bigint,'text/plain',1,'ready' FROM b RETURNING object_key,id::text;

-- name: SeedResourceAsset :one
INSERT INTO core.media_assets(owner_id,blob_id,purpose,filename,mime_type,size_bytes,sha256,state)
    SELECT sqlc.arg(uid)::text::uuid,id,'resource_file','lecture.txt',mime_type,size_bytes,sha256,'staging' FROM core.media_blobs
    WHERE id=sqlc.arg(blob)::text::uuid RETURNING id::text;

-- name: MarkSeedVersionPending :exec
UPDATE core.resource_versions SET state='pending' WHERE id=sqlc.arg(id)::text::uuid;

-- name: ListResourceCourses :many
SELECT c.id::text AS id,c.short_code,c.course_code,c.name FROM core.visible_courses c
 JOIN core.schools s ON s.id=c.school_id
 CROSS JOIN LATERAL (SELECT ARRAY[c.short_code,c.course_code,c.name,
    c.english_name] || c.aliases || c.former_codes || c.former_names AS terms) search
 WHERE s.slug=sqlc.arg(school)::text AND c.status='active' AND (sqlc.arg(id)::text='' OR c.id=nullif(sqlc.arg(id)::text,'')::uuid)
 AND (cardinality(sqlc.arg(words)::text[])=0 OR (core.search_tokens(terms) @> core.search_query_tokens(sqlc.arg(words)::text[])
 AND NOT EXISTS(SELECT FROM unnest(sqlc.arg(words)::text[]) term WHERE strpos(lower(core.join_text(terms)),lower(term))=0))
 OR (length(sqlc.arg(phrase)::text)>=3 AND sqlc.arg(phrase)::text OPERATOR(extensions.<%) core.join_text(terms)
    AND extensions.word_similarity(sqlc.arg(phrase)::text,core.join_text(terms))>0.8))
 ORDER BY c.name,c.course_code,c.id LIMIT sqlc.arg(page_size)::int;

-- name: LockTaxonomySchool :one
SELECT id::text FROM core.schools WHERE slug=sqlc.arg(school)::text FOR NO KEY UPDATE;

-- name: ResourceDirectoryUsed :one
SELECT EXISTS(SELECT FROM core.resources WHERE directory_id=sqlc.arg(id)::text::uuid UNION ALL SELECT FROM core.resource_directories
    WHERE parent_id=sqlc.arg(id)::text::uuid);

-- name: DeleteResourceDirectory :exec
DELETE FROM core.resource_directories WHERE id=sqlc.arg(id)::text::uuid;

-- name: CountResourceDirectories :one
SELECT count(*) FROM core.resource_directories WHERE course_id=sqlc.arg(course)::text::uuid;

-- name: ResourceDirectoryTooDeep :one
WITH RECURSIVE depth(id,parent_id,n) AS (
 SELECT id,parent_id,1 FROM core.resource_directories WHERE course_id=sqlc.arg(course)::text::uuid UNION ALL
 SELECT d.id,d.parent_id,x.n+1 FROM depth x JOIN core.resource_directories d ON d.id=x.parent_id WHERE x.n<=16)
 SELECT EXISTS(SELECT FROM depth WHERE n>16);

-- name: CheckPackageFile :one
SELECT EXISTS(SELECT 1
 FROM core.resource_files f JOIN core.resource_versions v ON v.id=f.version_id JOIN core.resources r ON r.id=v.resource_id
 JOIN core.schools s ON s.id=r.school_id LEFT JOIN core.campuses p ON p.id=r.campus_id
 JOIN core.media_assets m ON m.id=f.media_asset_id JOIN core.media_blobs b ON b.id=m.blob_id WHERE f.id=sqlc.arg(id)::text::uuid
    AND m.state='active' AND m.target_id=r.id AND b.state='ready' AND EXISTS(SELECT FROM core.visible_resources vr WHERE vr.id=r.id
    AND vr.active_version_id=v.id) AND v.state='published' AND r.access=v.access
    AND (v.access='public' OR (b.protection_class='restricted'
        AND EXISTS(SELECT FROM core.storage_envelopes e WHERE e.blob_id=b.id))) AND s.slug=sqlc.arg(school)::text
    AND b.object_key=sqlc.arg(object_key)::text AND b.storage_driver=sqlc.arg(driver)::text);

-- name: ResolveResourceFile :one
SELECT b.id::text AS blob_id,b.object_key,f.display_name,m.mime_type,b.size_bytes,s.slug,coalesce(p.slug,'')::text AS campus,b.storage_driver,r.short_code,
    r.id::text AS resource_id,v.access,b.protection_class
 FROM core.resource_files f JOIN core.resource_versions v ON v.id=f.version_id JOIN core.resources r ON r.id=v.resource_id
 JOIN core.schools s ON s.id=r.school_id LEFT JOIN core.campuses p ON p.id=r.campus_id
 JOIN core.media_assets m ON m.id=f.media_asset_id JOIN core.media_blobs b ON b.id=m.blob_id WHERE f.id=sqlc.arg(id)::text::uuid
    AND m.state='active' AND m.target_id=r.id AND b.state='ready'
    AND (v.access='public' OR (b.protection_class='restricted'
        AND EXISTS(SELECT FROM core.storage_envelopes e WHERE e.blob_id=b.id)))
 AND ((sqlc.arg(version)::text='' AND (EXISTS(SELECT FROM core.visible_resources vr WHERE vr.id=r.id AND vr.active_version_id=v.id)
    AND v.state='published' AND r.access=v.access)
    AND (sqlc.arg(code)::text='' OR r.short_code=sqlc.arg(code)::text) AND (sqlc.arg(school)::text=''
    OR s.slug=sqlc.arg(school)::text))
 OR (sqlc.arg(version)::text<>'' AND v.id=nullif(sqlc.arg(version)::text,'')::uuid AND v.state<>'draft'
 AND (sqlc.arg(resource)::text='' OR (r.id=nullif(sqlc.arg(resource)::text,'')::uuid AND r.state<>'draft'))))
 FOR SHARE OF r,v,m,b;

-- name: CountResourcePackages :one
SELECT count(*) FROM core.resource_packages WHERE owner_id=sqlc.arg(uid)::text::uuid AND expires_at>now();

-- name: CreateResourcePackage :one
INSERT INTO core.resource_packages(owner_id,school_id,file_ids)
 SELECT sqlc.arg(uid)::text::uuid,school.id,sqlc.arg(ids)::text[]::uuid[] FROM core.schools school
    WHERE school.slug=sqlc.arg(school)::text
 AND NOT EXISTS (
   SELECT FROM ROWS FROM (unnest(sqlc.arg(ids)::text[]::uuid[]), unnest(sqlc.arg(keys)::text[]), unnest(sqlc.arg(drivers)::text[])) AS wanted(id,key,driver)
   WHERE NOT EXISTS (SELECT 1
 FROM core.resource_files f JOIN core.resource_versions v ON v.id=f.version_id JOIN core.resources r ON r.id=v.resource_id
 JOIN core.schools s ON s.id=r.school_id LEFT JOIN core.campuses p ON p.id=r.campus_id
 JOIN core.media_assets m ON m.id=f.media_asset_id JOIN core.media_blobs b ON b.id=m.blob_id WHERE m.state='active'
    AND m.target_id=r.id AND b.state='ready' AND EXISTS(SELECT FROM core.visible_resources vr WHERE vr.id=r.id
    AND vr.active_version_id=v.id) AND v.state='published' AND r.access=v.access
    AND (v.access='public' OR (b.protection_class='restricted'
        AND EXISTS(SELECT FROM core.storage_envelopes e WHERE e.blob_id=b.id)))
     AND s.id=school.id AND f.id=wanted.id AND b.object_key=wanted.key AND b.storage_driver=wanted.driver))
 RETURNING id::text;

-- name: ResourcePackageFiles :one
SELECT file_ids::text[] FROM core.resource_packages p JOIN core.schools s ON s.id=p.school_id WHERE p.id=sqlc.arg(id)::text::uuid
    AND p.owner_id=sqlc.arg(uid)::text::uuid AND s.slug=sqlc.arg(school)::text AND expires_at>now();

-- name: LockResource :one
SELECT r.id::text AS id,r.short_code,r.revision,r.state,r.uploader_id::text AS uploader_id,r.school_id::text AS school_id,s.slug,
    coalesce(p.slug,'')::text AS campus,coalesce(r.campus_id::text,'')::text AS campus_id,
 coalesce(r.active_version_id::text,'')::text AS active_version_id,
    coalesce(r.pending_version_id::text,'')::text AS pending_version_id,r.title,r.description,r.course_id::text AS course_id,
    coalesce(r.directory_id::text,'')::text AS directory_id,coalesce(r.teacher_id::text,'')::text AS teacher_id,
    coalesce(r.term_id::text,'')::text AS term_id
 FROM core.resources r JOIN core.schools s ON s.id=r.school_id LEFT JOIN core.campuses p ON p.id=r.campus_id
    WHERE r.id=sqlc.arg(id)::text::uuid FOR UPDATE OF r;

-- name: ResourceEditAccess :one
-- Read after LockResource to retain the latest draft's protection on partial edits.
SELECT coalesce(v.access,r.access)::text AS access
FROM core.resources r LEFT JOIN core.resource_versions v ON v.id=r.pending_version_id
WHERE r.id=sqlc.arg(id)::text::uuid;

-- name: LockResourceSchema :one
SELECT fields_schema FROM core.resource_categories WHERE school_id=sqlc.arg(sid)::text::uuid AND id=sqlc.arg(category)::text::uuid
    AND status='active' FOR SHARE;

-- name: LockResourceCourse :one
SELECT coalesce(c.campus_id::text,'')::text FROM core.courses c WHERE EXISTS(SELECT FROM core.visible_courses vc WHERE vc.id=c.id) AND c.school_id=sqlc.arg(sid)::text::uuid
    AND c.id=sqlc.arg(course)::text::uuid AND c.status='active'
 AND (sqlc.arg(directory)::text='' OR EXISTS(SELECT FROM core.resource_directories WHERE course_id=c.id
    AND id=nullif(sqlc.arg(directory)::text,'')::uuid AND status='active'))
 AND (sqlc.arg(teacher)::text='' OR EXISTS(SELECT FROM core.visible_teachers WHERE school_id=c.school_id
    AND id=nullif(sqlc.arg(teacher)::text,'')::uuid AND status='active'))
 AND (sqlc.arg(term)::text='' OR EXISTS(SELECT FROM core.terms WHERE school_id=c.school_id
    AND id=nullif(sqlc.arg(term)::text,'')::uuid AND status='active')) FOR SHARE;

-- name: CreateResource :one
INSERT INTO core.resources(short_code,school_id,campus_id,course_id,teacher_id,term_id,directory_id,uploader_id,title,category_id,origin_kind)
 VALUES(sqlc.arg(code)::text,sqlc.arg(sid)::text::uuid,nullif(sqlc.arg(campus)::text,'')::uuid,sqlc.arg(course)::text::uuid,
    nullif(sqlc.arg(teacher)::text,'')::uuid,nullif(sqlc.arg(term)::text,'')::uuid,nullif(sqlc.arg(directory)::text,'')::uuid,
    sqlc.arg(uid)::text::uuid,sqlc.arg(title)::text,sqlc.arg(category)::text::uuid,sqlc.arg(origin)::text) RETURNING id::text;

-- name: CreateResourceVersion :one
INSERT INTO core.resource_versions(resource_id,version_no,title,description,tags,category_id,attributes,origin_kind,origin_source,origin_author,origin_license,
    access,upload_license_version,upload_license_digest,upload_license_confirmed_at)
 SELECT sqlc.arg(id)::text::uuid,coalesce(max(version_no),0)+1,sqlc.arg(title)::text,sqlc.arg(description)::text,
    sqlc.arg(tags)::text[],sqlc.arg(category)::text::uuid,sqlc.arg(attributes)::jsonb,sqlc.arg(origin)::text,sqlc.arg(source)::text,
    sqlc.arg(author)::text,sqlc.arg(license)::text,sqlc.arg(access)::text,sqlc.arg(upload_license_version)::text,
    sqlc.arg(upload_license_digest)::text,CASE WHEN sqlc.arg(origin)::text='original' THEN statement_timestamp() END
 FROM core.resource_versions WHERE resource_id=sqlc.arg(id)::text::uuid
    RETURNING id::text;

-- name: UpdateResourceVersion :execrows
UPDATE core.resource_versions SET title=sqlc.arg(title)::text,description=sqlc.arg(description)::text,tags=sqlc.arg(tags)::text[],
    category_id=sqlc.arg(category)::text::uuid,attributes=sqlc.arg(attributes)::jsonb,origin_kind=sqlc.arg(origin)::text,
    origin_source=sqlc.arg(source)::text,origin_author=sqlc.arg(author)::text,origin_license=sqlc.arg(license)::text,
    access=sqlc.arg(access)::text,upload_license_version=sqlc.arg(upload_license_version)::text,
    upload_license_digest=sqlc.arg(upload_license_digest)::text,
    upload_license_confirmed_at=CASE WHEN sqlc.arg(origin)::text='original' THEN statement_timestamp() END
    WHERE resource_id=sqlc.arg(id)::text::uuid AND state='draft';

-- name: DeleteResourceFiles :exec
DELETE FROM core.resource_files WHERE version_id=sqlc.arg(version)::text::uuid;

-- name: LockResourceAsset :one
-- An active or staged asset pins its immutable blob. Lock only the asset here.
-- ReleaseMediaAssets must acquire overlapping blob locks in UUID order.
SELECT a.filename,a.mime_type,a.size_bytes,b.protection_class,
    EXISTS(SELECT FROM core.storage_envelopes e WHERE e.blob_id=b.id) AS encrypted
 FROM core.media_assets a JOIN core.media_blobs b ON b.id=a.blob_id
 WHERE a.id=sqlc.arg(id)::text::uuid AND a.owner_id=sqlc.arg(uid)::text::uuid
    AND a.purpose='resource_file' AND b.state='ready'
 AND (a.state='staging' OR (a.state='active' AND a.module='resources' AND a.target_id=sqlc.arg(target)::text::uuid))
 FOR UPDATE OF a;

-- name: ActivateResourceAsset :exec
UPDATE core.media_assets SET state='active',module='resources',target_id=sqlc.arg(target)::text::uuid,updated_at=now()
    WHERE id=sqlc.arg(id)::text::uuid;

-- name: BindResourceFile :exec
INSERT INTO core.resource_files(version_id,media_asset_id,display_name,sort_order) VALUES(sqlc.arg(version)::text::uuid,
    sqlc.arg(asset)::text::uuid,sqlc.arg(name)::text,sqlc.arg(sort_order)::int);

-- name: SaveResource :one
UPDATE core.resources SET pending_version_id=sqlc.arg(pending)::text::uuid,revision=sqlc.arg(revision)::int,updated_at=now(),
    course_id=sqlc.arg(course)::text::uuid,teacher_id=nullif(sqlc.arg(teacher)::text,'')::uuid,
    term_id=nullif(sqlc.arg(term)::text,'')::uuid,directory_id=nullif(sqlc.arg(directory)::text,'')::uuid,
 access=CASE WHEN active_version_id IS NULL THEN sqlc.arg(access)::text ELSE access END,
 campus_id=CASE WHEN active_version_id IS NULL THEN nullif(sqlc.arg(campus)::text,'')::uuid ELSE campus_id END,
 title=CASE WHEN active_version_id IS NULL THEN sqlc.arg(title)::text ELSE title END,category_id=CASE
    WHEN active_version_id IS NULL THEN sqlc.arg(category)::text::uuid ELSE category_id END
 WHERE id=sqlc.arg(id)::text::uuid RETURNING state,revision;

-- name: LockResourceSchool :exec
SELECT s.id FROM core.schools s JOIN core.resources r ON r.school_id=s.id
 WHERE r.id=sqlc.arg(id)::text::uuid FOR SHARE OF s;

-- name: DeleteDraftFiles :exec
DELETE FROM core.resource_files f USING core.resource_versions v WHERE f.version_id=v.id AND v.resource_id=sqlc.arg(id)::text::uuid
    AND v.state IN ('draft','pending','rejected');

-- name: RemoveDraftVersions :exec
UPDATE core.resource_versions SET state='removed',title='-',description='',tags='{}',attributes='{}',origin_author='',
    origin_license='',origin_source='' WHERE resource_id=sqlc.arg(id)::text::uuid AND state IN ('draft','pending','rejected');

-- name: ClearResourceDraft :exec
UPDATE core.resources SET pending_version_id=NULL,revision=revision+1,updated_at=now(),
    directory_id=CASE WHEN active_version_id IS NULL THEN NULL ELSE directory_id END,title=CASE
    WHEN active_version_id IS NULL THEN '-' ELSE title END,state=CASE WHEN active_version_id IS NULL THEN 'removed' ELSE state END
    WHERE id=sqlc.arg(id)::text::uuid;

-- name: DeleteResourceVersionFiles :exec
DELETE FROM core.resource_files f USING core.resource_versions v WHERE f.version_id=v.id AND v.id=sqlc.arg(id)::text::uuid
    AND v.state='draft';

-- name: RemoveDraftVersion :exec
UPDATE core.resource_versions SET state='removed',title='-',description='',tags='{}',attributes='{}',origin_author='',
    origin_license='',origin_source='' WHERE id=sqlc.arg(id)::text::uuid AND state='draft';

-- name: WithdrawResourceWithDraft :exec
UPDATE core.resources SET state='withdrawn',pending_version_id=NULL,revision=revision+1,updated_at=now()
    WHERE id=sqlc.arg(id)::text::uuid;

-- name: LockActiveResourceSchool :one
SELECT id::text FROM core.schools WHERE slug=sqlc.arg(school)::text AND status='active' FOR SHARE;

-- Read in a fresh snapshot after LockResource, even if the pointer did not change.
-- name: ResourcePendingState :one
SELECT state AS pending_state FROM core.resource_versions WHERE id=sqlc.arg(id)::text::uuid;

-- name: ReopenResourceVersion :exec
UPDATE core.resource_versions SET state='draft' WHERE id=sqlc.arg(id)::text::uuid AND state='pending';

-- name: FailResourceEditTasks :exec
UPDATE platform.moderation_tasks SET state='failed',revision=revision+1,updated_at=now()
WHERE target_id=sqlc.arg(id)::text::uuid AND module='resources' AND content_kind='resource_edit' AND state='waiting'
    AND id::text<>sqlc.arg(except_id)::text;

-- name: CreateResourceCategory :one
INSERT INTO core.resource_categories(school_id,slug,names,fields_schema,group_by_field,sort_order,status)
    VALUES(sqlc.arg(sid)::text::uuid,sqlc.arg(slug)::text,sqlc.arg(names)::jsonb,sqlc.arg(fields)::jsonb,sqlc.arg(group_field)::text,
    sqlc.arg(sort_order)::bigint::int,sqlc.arg(status)::text) RETURNING id::text,revision;

-- name: UpdateResourceCategory :one
UPDATE core.resource_categories SET slug=sqlc.arg(slug)::text,names=sqlc.arg(names)::jsonb,fields_schema=sqlc.arg(fields)::jsonb,
    group_by_field=sqlc.arg(group_field)::text,sort_order=sqlc.arg(sort_order)::bigint::int,status=sqlc.arg(status)::text,
    revision=revision+1,updated_at=now() WHERE school_id=sqlc.arg(sid)::text::uuid AND id=sqlc.arg(id)::text::uuid
    RETURNING id::text,revision;

-- name: LockResourceCategory :one
SELECT to_jsonb(t)::jsonb FROM core.resource_categories t WHERE school_id=sqlc.arg(sid)::text::uuid AND id=sqlc.arg(id)::text::uuid
    FOR UPDATE;

-- name: ListResourceCategories :many
SELECT to_jsonb(t)::jsonb FROM core.resource_categories t JOIN core.schools s ON s.id=t.school_id
    WHERE s.slug=sqlc.arg(school)::text AND (sqlc.arg(include_inactive)::boolean OR (s.status='active' AND t.status='active'))
    ORDER BY t.sort_order,t.id;

-- name: CreateResourceDirectory :one
INSERT INTO core.resource_directories(school_id,course_id,parent_id,names,sort_order,status) VALUES(sqlc.arg(sid)::text::uuid,
    sqlc.arg(course)::text::uuid,nullif(sqlc.arg(parent)::text,'')::uuid,sqlc.arg(names)::jsonb,sqlc.arg(sort_order)::bigint::int,
    sqlc.arg(status)::text) RETURNING id::text,revision;

-- name: UpdateResourceDirectory :one
UPDATE core.resource_directories SET parent_id=nullif(sqlc.arg(parent)::text,'')::uuid,names=sqlc.arg(names)::jsonb,
    sort_order=sqlc.arg(sort_order)::bigint::int,status=sqlc.arg(status)::text,revision=revision+1,updated_at=now()
    WHERE school_id=sqlc.arg(sid)::text::uuid AND course_id=sqlc.arg(course)::text::uuid AND id=sqlc.arg(id)::text::uuid
    RETURNING id::text,revision;

-- name: LockResourceDirectory :one
SELECT to_jsonb(t)::jsonb FROM core.resource_directories t WHERE school_id=sqlc.arg(sid)::text::uuid AND id=sqlc.arg(id)::text::uuid
    FOR UPDATE;

-- name: ListResourceDirectories :many
SELECT to_jsonb(t)::jsonb FROM core.resource_directories t JOIN core.schools s ON s.id=t.school_id
    WHERE s.slug=sqlc.arg(school)::text AND (sqlc.arg(include_inactive)::boolean OR (s.status='active' AND t.status='active'))
    AND t.course_id=sqlc.arg(course)::text::uuid AND (sqlc.arg(include_inactive)::boolean OR EXISTS (SELECT FROM core.visible_courses c
    WHERE c.id=t.course_id AND c.status='active')) ORDER BY t.sort_order,t.id LIMIT 500;

-- DESC puts null publication times first. A null cursor must also reach dated rows.
-- name: BrowseResourcesRecent :many
SELECT jsonb_build_object(
 'id',r.id,'short_code',r.short_code,'school',s.slug,'campus',coalesce(p.slug,''),
 'course_id',r.course_id,'course_name',c.name,'teacher_id',r.teacher_id,'term_id',r.term_id,'directory_id',r.directory_id,
 'state',r.state,'revision',r.revision,'mine',r.uploader_id=sqlc.arg(viewer)::text::uuid,'title',r.title,'ordered_at',r.published_at,
 'uploader',CASE WHEN u.status<>'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now()) THEN u.username END,
 'versions',(SELECT coalesce(jsonb_agg((to_jsonb(v)-'decision_reason')||jsonb_build_object('files',coalesce((
 SELECT jsonb_agg(jsonb_build_object('id',f.id,'display_name',f.display_name,'mime_type',a.mime_type,'size_bytes',
    a.size_bytes,'sha256',a.sha256,
 'media_asset_id',CASE WHEN r.uploader_id=sqlc.arg(viewer)::text::uuid THEN a.id END) ORDER BY f.sort_order)
 FROM core.resource_files f JOIN core.media_assets a ON a.id=f.media_asset_id WHERE f.version_id=v.id),'[]'))
    ORDER BY v.version_no DESC),'[]')
 FROM (SELECT v.* FROM core.resource_versions v WHERE v.resource_id=r.id
 AND v.id=r.active_version_id ORDER BY v.version_no DESC LIMIT 1) v)
)::jsonb
FROM core.visible_resources r JOIN identity.users u ON u.id=r.uploader_id JOIN core.schools s ON s.id=r.school_id
JOIN core.courses c ON c.id=r.course_id LEFT JOIN core.campuses p ON p.id=r.campus_id
WHERE s.slug=sqlc.arg(school)::text AND (sqlc.arg(course)::text='' OR r.course_id=nullif(sqlc.arg(course)::text,'')::uuid)
    AND (sqlc.arg(category)::text='' OR r.category_id=nullif(sqlc.arg(category)::text,'')::uuid)
 AND (sqlc.arg(directory)::text='' OR r.directory_id=nullif(sqlc.arg(directory)::text,'')::uuid)
 AND (sqlc.arg(field)::text='' OR r.attributes->>sqlc.arg(field)::text=sqlc.arg(value)::text) AND (sqlc.arg(id)::text=''
    OR r.id=nullif(sqlc.arg(id)::text,'')::uuid)
 AND (sqlc.arg(last_id)::text='' OR (r.published_at,r.id)<(sqlc.narg(last_time)::timestamptz,nullif(sqlc.arg(last_id)::text,'')::uuid)
 OR (sqlc.narg(last_time)::timestamptz IS NULL AND (r.published_at IS NOT NULL OR r.id<nullif(sqlc.arg(last_id)::text,'')::uuid)))
 ORDER BY r.published_at DESC,r.id DESC LIMIT sqlc.arg(page_size)::int;

-- name: BrowseResourcesRecentSearch :many
SELECT jsonb_build_object(
 'id',r.id,'short_code',r.short_code,'school',s.slug,'campus',coalesce(p.slug,''),
 'course_id',r.course_id,'course_name',c.name,'teacher_id',r.teacher_id,'term_id',r.term_id,'directory_id',r.directory_id,
 'state',r.state,'revision',r.revision,'mine',r.uploader_id=sqlc.arg(viewer)::text::uuid,'title',r.title,'ordered_at',r.published_at,
 'uploader',CASE WHEN u.status<>'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now()) THEN u.username END,
 'versions',(SELECT coalesce(jsonb_agg((to_jsonb(v)-'decision_reason')||jsonb_build_object('files',coalesce((
 SELECT jsonb_agg(jsonb_build_object('id',f.id,'display_name',f.display_name,'mime_type',a.mime_type,'size_bytes',
    a.size_bytes,'sha256',a.sha256,
 'media_asset_id',CASE WHEN r.uploader_id=sqlc.arg(viewer)::text::uuid THEN a.id END) ORDER BY f.sort_order)
 FROM core.resource_files f JOIN core.media_assets a ON a.id=f.media_asset_id WHERE f.version_id=v.id),'[]'))
    ORDER BY v.version_no DESC),'[]')
 FROM (SELECT v.* FROM core.resource_versions v WHERE v.resource_id=r.id
 AND v.id=r.active_version_id ORDER BY v.version_no DESC LIMIT 1) v)
)::jsonb
FROM core.visible_resources r JOIN identity.users u ON u.id=r.uploader_id JOIN core.schools s ON s.id=r.school_id
JOIN core.courses c ON c.id=r.course_id LEFT JOIN core.campuses p ON p.id=r.campus_id
WHERE s.slug=sqlc.arg(school)::text AND (sqlc.arg(course)::text='' OR r.course_id=nullif(sqlc.arg(course)::text,'')::uuid)
    AND (sqlc.arg(category)::text='' OR r.category_id=nullif(sqlc.arg(category)::text,'')::uuid)
 AND (sqlc.arg(directory)::text='' OR r.directory_id=nullif(sqlc.arg(directory)::text,'')::uuid)
 AND (sqlc.arg(field)::text='' OR r.attributes->>sqlc.arg(field)::text=sqlc.arg(value)::text) AND (sqlc.arg(id)::text=''
    OR r.id=nullif(sqlc.arg(id)::text,'')::uuid)
 AND ((core.search_tokens(ARRAY[r.short_code,r.title,
    r.description] || r.tags) @> core.search_query_tokens(ARRAY[sqlc.arg(query)::text])
      AND NOT EXISTS (SELECT FROM unnest(regexp_split_to_array(sqlc.arg(query)::text, '\s+')) AS term
              WHERE strpos(lower(core.join_text(ARRAY[r.short_code,r.title,r.description] || r.tags)), lower(term))=0))
      OR (length(sqlc.arg(query)::text)>=3 AND sqlc.arg(query)::text OPERATOR(extensions.<%) core.join_text(ARRAY[r.short_code,
    r.title,r.description] || r.tags))
      OR r.search_tsv @@ plainto_tsquery('simple',sqlc.arg(query)::text))
 AND (sqlc.arg(last_id)::text='' OR (r.published_at,r.id)<(sqlc.narg(last_time)::timestamptz,nullif(sqlc.arg(last_id)::text,'')::uuid)
 OR (sqlc.narg(last_time)::timestamptz IS NULL AND (r.published_at IS NOT NULL OR r.id<nullif(sqlc.arg(last_id)::text,'')::uuid)))
 ORDER BY r.published_at DESC,r.id DESC LIMIT sqlc.arg(page_size)::int;

-- name: BrowseResourcesTitle :many
SELECT jsonb_build_object(
 'id',r.id,'short_code',r.short_code,'school',s.slug,'campus',coalesce(p.slug,''),
 'course_id',r.course_id,'course_name',c.name,'teacher_id',r.teacher_id,'term_id',r.term_id,'directory_id',r.directory_id,
 'state',r.state,'revision',r.revision,'mine',r.uploader_id=sqlc.arg(viewer)::text::uuid,'title',r.title,'ordered_at',r.published_at,
 'uploader',CASE WHEN u.status<>'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now()) THEN u.username END,
 'versions',(SELECT coalesce(jsonb_agg((to_jsonb(v)-'decision_reason')||jsonb_build_object('files',coalesce((
 SELECT jsonb_agg(jsonb_build_object('id',f.id,'display_name',f.display_name,'mime_type',a.mime_type,'size_bytes',
    a.size_bytes,'sha256',a.sha256,
 'media_asset_id',CASE WHEN r.uploader_id=sqlc.arg(viewer)::text::uuid THEN a.id END) ORDER BY f.sort_order)
 FROM core.resource_files f JOIN core.media_assets a ON a.id=f.media_asset_id WHERE f.version_id=v.id),'[]'))
    ORDER BY v.version_no DESC),'[]')
 FROM (SELECT v.* FROM core.resource_versions v WHERE v.resource_id=r.id
 AND v.id=r.active_version_id ORDER BY v.version_no DESC LIMIT 1) v)
)::jsonb
FROM core.visible_resources r JOIN identity.users u ON u.id=r.uploader_id JOIN core.schools s ON s.id=r.school_id
JOIN core.courses c ON c.id=r.course_id LEFT JOIN core.campuses p ON p.id=r.campus_id
WHERE s.slug=sqlc.arg(school)::text AND (sqlc.arg(course)::text='' OR r.course_id=nullif(sqlc.arg(course)::text,'')::uuid)
    AND (sqlc.arg(category)::text='' OR r.category_id=nullif(sqlc.arg(category)::text,'')::uuid)
 AND (sqlc.arg(directory)::text='' OR r.directory_id=nullif(sqlc.arg(directory)::text,'')::uuid)
 AND (sqlc.arg(field)::text='' OR r.attributes->>sqlc.arg(field)::text=sqlc.arg(value)::text) AND (sqlc.arg(id)::text=''
    OR r.id=nullif(sqlc.arg(id)::text,'')::uuid)
 AND (sqlc.arg(last_id)::text='' OR (r.title COLLATE "C",r.id)>(sqlc.arg(last_title)::text,
    nullif(sqlc.arg(last_id)::text,'')::uuid)) ORDER BY r.title COLLATE "C" ASC,r.id ASC LIMIT sqlc.arg(page_size)::int;

-- name: BrowseResourcesTitleSearch :many
SELECT jsonb_build_object(
 'id',r.id,'short_code',r.short_code,'school',s.slug,'campus',coalesce(p.slug,''),
 'course_id',r.course_id,'course_name',c.name,'teacher_id',r.teacher_id,'term_id',r.term_id,'directory_id',r.directory_id,
 'state',r.state,'revision',r.revision,'mine',r.uploader_id=sqlc.arg(viewer)::text::uuid,'title',r.title,'ordered_at',r.published_at,
 'uploader',CASE WHEN u.status<>'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now()) THEN u.username END,
 'versions',(SELECT coalesce(jsonb_agg((to_jsonb(v)-'decision_reason')||jsonb_build_object('files',coalesce((
 SELECT jsonb_agg(jsonb_build_object('id',f.id,'display_name',f.display_name,'mime_type',a.mime_type,'size_bytes',
    a.size_bytes,'sha256',a.sha256,
 'media_asset_id',CASE WHEN r.uploader_id=sqlc.arg(viewer)::text::uuid THEN a.id END) ORDER BY f.sort_order)
 FROM core.resource_files f JOIN core.media_assets a ON a.id=f.media_asset_id WHERE f.version_id=v.id),'[]'))
    ORDER BY v.version_no DESC),'[]')
 FROM (SELECT v.* FROM core.resource_versions v WHERE v.resource_id=r.id
 AND v.id=r.active_version_id ORDER BY v.version_no DESC LIMIT 1) v)
)::jsonb
FROM core.visible_resources r JOIN identity.users u ON u.id=r.uploader_id JOIN core.schools s ON s.id=r.school_id
JOIN core.courses c ON c.id=r.course_id LEFT JOIN core.campuses p ON p.id=r.campus_id
WHERE s.slug=sqlc.arg(school)::text AND (sqlc.arg(course)::text='' OR r.course_id=nullif(sqlc.arg(course)::text,'')::uuid)
    AND (sqlc.arg(category)::text='' OR r.category_id=nullif(sqlc.arg(category)::text,'')::uuid)
 AND (sqlc.arg(directory)::text='' OR r.directory_id=nullif(sqlc.arg(directory)::text,'')::uuid)
 AND (sqlc.arg(field)::text='' OR r.attributes->>sqlc.arg(field)::text=sqlc.arg(value)::text) AND (sqlc.arg(id)::text=''
    OR r.id=nullif(sqlc.arg(id)::text,'')::uuid)
 AND ((core.search_tokens(ARRAY[r.short_code,r.title,
    r.description] || r.tags) @> core.search_query_tokens(ARRAY[sqlc.arg(query)::text])
      AND NOT EXISTS (SELECT FROM unnest(regexp_split_to_array(sqlc.arg(query)::text, '\s+')) AS term
              WHERE strpos(lower(core.join_text(ARRAY[r.short_code,r.title,r.description] || r.tags)), lower(term))=0))
      OR (length(sqlc.arg(query)::text)>=3 AND sqlc.arg(query)::text OPERATOR(extensions.<%) core.join_text(ARRAY[r.short_code,
    r.title,r.description] || r.tags))
      OR r.search_tsv @@ plainto_tsquery('simple',sqlc.arg(query)::text))
 AND (sqlc.arg(last_id)::text='' OR (r.title COLLATE "C",r.id)>(sqlc.arg(last_title)::text,
    nullif(sqlc.arg(last_id)::text,'')::uuid)) ORDER BY r.title COLLATE "C" ASC,r.id ASC LIMIT sqlc.arg(page_size)::int;

-- name: ListMyResources :many
SELECT jsonb_build_object(
 'id',r.id,'short_code',r.short_code,'school',s.slug,'campus',coalesce(p.slug,''),
 'course_id',r.course_id,'course_name',c.name,'teacher_id',r.teacher_id,'term_id',r.term_id,'directory_id',r.directory_id,
 'state',r.state,'revision',r.revision,'mine',r.uploader_id=sqlc.arg(viewer)::text::uuid,'title',r.title,'ordered_at',r.updated_at,
 'uploader',CASE WHEN u.status<>'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now()) THEN u.username END,
 'versions',(SELECT coalesce(jsonb_agg(to_jsonb(v)||jsonb_build_object('files',coalesce((
 SELECT jsonb_agg(jsonb_build_object('id',f.id,'display_name',f.display_name,'mime_type',a.mime_type,'size_bytes',
    a.size_bytes,'sha256',a.sha256,
 'media_asset_id',CASE WHEN r.uploader_id=sqlc.arg(viewer)::text::uuid THEN a.id END) ORDER BY f.sort_order)
 FROM core.resource_files f JOIN core.media_assets a ON a.id=f.media_asset_id WHERE f.version_id=v.id),'[]'))
    ORDER BY v.version_no DESC),'[]')
 FROM (SELECT v.* FROM core.resource_versions v WHERE v.resource_id=r.id AND v.state<>'removed'
 ORDER BY v.version_no DESC LIMIT 1) v)
)::jsonb
FROM core.resources r JOIN identity.users u ON u.id=r.uploader_id JOIN core.schools s ON s.id=r.school_id
JOIN core.courses c ON c.id=r.course_id LEFT JOIN core.campuses p ON p.id=r.campus_id
WHERE r.uploader_id=sqlc.arg(viewer)::text::uuid AND (r.state<>'removed' OR r.active_version_id IS NOT NULL OR EXISTS(SELECT
    FROM core.resource_versions v WHERE v.resource_id=r.id AND v.state='rejected')) AND (sqlc.arg(code)::text=''
    OR r.short_code=sqlc.arg(code)::text) AND (sqlc.arg(last_id)::text='' OR (r.updated_at,r.id)<(sqlc.arg(last_time)::timestamptz,
    nullif(sqlc.arg(last_id)::text,'')::uuid)) ORDER BY r.updated_at DESC,r.id DESC LIMIT sqlc.arg(page_size)::int;

-- name: ListAdminResources :many
SELECT jsonb_build_object(
 'id',r.id,'short_code',r.short_code,'school',s.slug,'campus',coalesce(p.slug,''),
 'course_id',r.course_id,'course_name',c.name,'teacher_id',r.teacher_id,'term_id',r.term_id,'directory_id',r.directory_id,
 'state',r.state,'revision',r.revision,'mine',r.uploader_id=sqlc.arg(viewer)::text::uuid,'title',r.title,'ordered_at',r.updated_at,
 'uploader',CASE WHEN u.status<>'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now()) THEN u.username END,
 'versions',jsonb_build_array(to_jsonb(v)||jsonb_build_object('files',coalesce((
 SELECT jsonb_agg(jsonb_build_object('id',f.id,'display_name',f.display_name,'mime_type',a.mime_type,'size_bytes',
    a.size_bytes,'sha256',a.sha256,
 'media_asset_id',CASE WHEN r.uploader_id=sqlc.arg(viewer)::text::uuid THEN a.id END) ORDER BY f.sort_order)
 FROM core.resource_files f JOIN core.media_assets a ON a.id=f.media_asset_id WHERE f.version_id=v.id),'[]')))
)::jsonb
FROM core.resources r JOIN identity.users u ON u.id=r.uploader_id JOIN core.schools s ON s.id=r.school_id
JOIN core.courses c ON c.id=r.course_id LEFT JOIN core.campuses p ON p.id=r.campus_id
JOIN LATERAL (SELECT rv.* FROM core.resource_versions rv WHERE rv.resource_id=r.id
    AND rv.state NOT IN ('draft','removed') ORDER BY rv.version_no DESC LIMIT 1) v ON true
WHERE r.state<>'draft' AND (sqlc.arg(school)::text='' OR s.slug=sqlc.arg(school)::text) AND (sqlc.arg(campus)::text=''
    OR p.slug=sqlc.arg(campus)::text) AND (sqlc.arg(state)::text='' OR r.state=sqlc.arg(state)::text) AND (sqlc.arg(query)::text=''
    OR strpos(lower(v.title||' '||r.short_code),lower(sqlc.arg(query)::text))>0) AND (sqlc.arg(last_id)::text='' OR (r.updated_at,
    r.id)<(sqlc.arg(last_time)::timestamptz,nullif(sqlc.arg(last_id)::text,'')::uuid)) ORDER BY r.updated_at DESC,r.id DESC
    LIMIT sqlc.arg(page_size)::int;

-- name: DuplicateResources :many
SELECT jsonb_build_object(
 'id',r.id,'short_code',r.short_code,'school',s.slug,'campus',coalesce(p.slug,''),
 'course_id',r.course_id,'course_name',c.name,'teacher_id',r.teacher_id,'term_id',r.term_id,'directory_id',r.directory_id,
 'state',r.state,'revision',r.revision,'mine',r.uploader_id=sqlc.arg(viewer)::text::uuid,'title',r.title,'ordered_at',r.published_at,
 'uploader',CASE WHEN u.status<>'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now()) THEN u.username END,
 'versions',(SELECT coalesce(jsonb_agg((to_jsonb(v)-'decision_reason')||jsonb_build_object('files',coalesce((
 SELECT jsonb_agg(jsonb_build_object('id',f.id,'display_name',f.display_name,'mime_type',a.mime_type,'size_bytes',
    a.size_bytes,'sha256',a.sha256,
 'media_asset_id',CASE WHEN r.uploader_id=sqlc.arg(viewer)::text::uuid THEN a.id END) ORDER BY f.sort_order)
 FROM core.resource_files f JOIN core.media_assets a ON a.id=f.media_asset_id WHERE f.version_id=v.id),'[]'))
    ORDER BY v.version_no DESC),'[]')
 FROM (SELECT v.* FROM core.resource_versions v WHERE v.resource_id=r.id
 AND v.id=r.active_version_id ORDER BY v.version_no DESC LIMIT 1) v)
)::jsonb
FROM core.visible_resources r JOIN identity.users u ON u.id=r.uploader_id JOIN core.schools s ON s.id=r.school_id
JOIN core.courses c ON c.id=r.course_id LEFT JOIN core.campuses p ON p.id=r.campus_id
WHERE s.slug=sqlc.arg(school)::text AND r.course_id=(SELECT coalesce(canonical_id,id) FROM core.courses WHERE school_id=s.id
    AND id=sqlc.arg(course)::text::uuid)
 AND EXISTS(SELECT FROM core.resource_files f JOIN core.media_assets a ON a.id=f.media_asset_id
    WHERE f.version_id=r.active_version_id AND a.sha256=sqlc.arg(sha)::text) LIMIT 50;

-- name: PublicResource :many
SELECT jsonb_build_object(
 'id',r.id,'short_code',r.short_code,'school',s.slug,'campus',coalesce(p.slug,''),
 'course_id',r.course_id,'course_name',c.name,'teacher_id',r.teacher_id,'term_id',r.term_id,'directory_id',r.directory_id,
 'state',r.state,'revision',r.revision,'mine',r.uploader_id=sqlc.arg(viewer)::text::uuid,'title',r.title,'ordered_at',r.published_at,
 'uploader',CASE WHEN u.status<>'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now()) THEN u.username END,
 'versions',(SELECT coalesce(jsonb_agg((to_jsonb(v)-'decision_reason')||jsonb_build_object('files',coalesce((
 SELECT jsonb_agg(jsonb_build_object('id',f.id,'display_name',f.display_name,'mime_type',a.mime_type,'size_bytes',
    a.size_bytes,'sha256',a.sha256,
 'media_asset_id',CASE WHEN r.uploader_id=sqlc.arg(viewer)::text::uuid THEN a.id END) ORDER BY f.sort_order)
 FROM core.resource_files f JOIN core.media_assets a ON a.id=f.media_asset_id WHERE f.version_id=v.id),'[]'))
    ORDER BY v.version_no DESC),'[]')
 FROM (SELECT v.* FROM core.resource_versions v WHERE v.resource_id=r.id
 AND v.id=r.active_version_id ORDER BY v.version_no DESC LIMIT 1) v)
)::jsonb
FROM core.visible_resources r JOIN identity.users u ON u.id=r.uploader_id JOIN core.schools s ON s.id=r.school_id
JOIN core.courses c ON c.id=r.course_id LEFT JOIN core.campuses p ON p.id=r.campus_id
WHERE r.short_code=sqlc.arg(code)::text AND (sqlc.arg(school)::text='' OR s.slug=sqlc.arg(school)::text);

-- name: AdminResource :many
SELECT jsonb_build_object(
 'id',r.id,'short_code',r.short_code,'school',s.slug,'campus',coalesce(p.slug,''),
 'course_id',r.course_id,'course_name',c.name,'teacher_id',r.teacher_id,'term_id',r.term_id,'directory_id',r.directory_id,
 'state',r.state,'revision',r.revision,'mine',r.uploader_id=sqlc.arg(viewer)::text::uuid,'title',r.title,'ordered_at',r.updated_at,
 'uploader',CASE WHEN u.status<>'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now()) THEN u.username END,
 'versions',(SELECT coalesce(jsonb_agg(to_jsonb(v)||jsonb_build_object('files',coalesce((
 SELECT jsonb_agg(jsonb_build_object('id',f.id,'display_name',f.display_name,'mime_type',a.mime_type,'size_bytes',
    a.size_bytes,'sha256',a.sha256,
 'media_asset_id',CASE WHEN r.uploader_id=sqlc.arg(viewer)::text::uuid THEN a.id END) ORDER BY f.sort_order)
 FROM core.resource_files f JOIN core.media_assets a ON a.id=f.media_asset_id WHERE f.version_id=v.id),'[]'))
    ORDER BY v.version_no DESC),'[]')
 FROM (SELECT v.* FROM core.resource_versions v WHERE v.resource_id=r.id
 AND v.state NOT IN ('draft','removed') ORDER BY v.version_no DESC) v)
)::jsonb
FROM core.resources r JOIN identity.users u ON u.id=r.uploader_id JOIN core.schools s ON s.id=r.school_id
JOIN core.courses c ON c.id=r.course_id LEFT JOIN core.campuses p ON p.id=r.campus_id
WHERE r.state<>'draft' AND r.id=sqlc.arg(id)::text::uuid AND EXISTS (SELECT FROM core.resource_versions v
    WHERE v.resource_id=r.id AND v.state NOT IN ('draft','removed'));

-- name: PreviewResource :many
SELECT jsonb_build_object(
 'id',r.id,'short_code',r.short_code,'school',s.slug,'campus',coalesce(p.slug,''),
 'course_id',r.course_id,'course_name',c.name,'teacher_id',r.teacher_id,'term_id',r.term_id,'directory_id',r.directory_id,
 'state',r.state,'revision',r.revision,'mine',r.uploader_id=sqlc.arg(viewer)::text::uuid,'title',r.title,'ordered_at',r.updated_at,
 'uploader',CASE WHEN u.status<>'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now()) THEN u.username END,
 'versions',(SELECT coalesce(jsonb_agg(to_jsonb(v)||jsonb_build_object('files',coalesce((
 SELECT jsonb_agg(jsonb_build_object('id',f.id,'display_name',f.display_name,'mime_type',a.mime_type,'size_bytes',
    a.size_bytes,'sha256',a.sha256,
 'media_asset_id',CASE WHEN r.uploader_id=sqlc.arg(viewer)::text::uuid THEN a.id END) ORDER BY f.sort_order)
 FROM core.resource_files f JOIN core.media_assets a ON a.id=f.media_asset_id WHERE f.version_id=v.id),'[]'))
    ORDER BY v.version_no DESC),'[]')
 FROM (SELECT v.* FROM core.resource_versions v WHERE v.resource_id=r.id
 AND v.state<>'draft' ORDER BY v.version_no DESC) v)
)::jsonb
FROM core.resources r JOIN identity.users u ON u.id=r.uploader_id JOIN core.schools s ON s.id=r.school_id
JOIN core.courses c ON c.id=r.course_id LEFT JOIN core.campuses p ON p.id=r.campus_id
WHERE r.id=sqlc.arg(id)::text::uuid AND EXISTS (SELECT FROM core.resource_versions v WHERE v.resource_id=r.id AND v.state<>'draft');
