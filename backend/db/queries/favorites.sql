-- name: EnsureDefaultFolder :exec
INSERT INTO core.favorite_folders(owner_id,is_default) VALUES(sqlc.arg(uid)::text::uuid,true) ON CONFLICT DO NOTHING;

-- name: DefaultFolderID :one
SELECT id::text FROM core.favorite_folders WHERE owner_id=sqlc.arg(uid)::text::uuid AND is_default;

-- name: NormalizeFolderName :one
SELECT pg_catalog.normalize(sqlc.arg(name)::text, 'NFC')::text;

-- name: ListFavoriteFolders :many
SELECT (to_jsonb(f)-'owner_id')::jsonb FROM core.favorite_folders f WHERE owner_id=sqlc.arg(uid)::text::uuid
 AND (sqlc.arg(last_id)::text='' OR (NOT is_default,sort_order,id)>(sqlc.arg(non_default)::boolean,sqlc.arg(last_order)::int,
    nullif(sqlc.arg(last_id)::text,'')::uuid))
 ORDER BY is_default DESC,sort_order,id LIMIT sqlc.arg(page_size)::int;

-- name: FavoriteOwnerClosing :one
SELECT (status='closing')::boolean FROM identity.users WHERE id=sqlc.arg(uid)::text::uuid;

-- name: CreateFavoriteFolder :one
INSERT INTO core.favorite_folders AS f(owner_id,name,sort_order)
 SELECT sqlc.arg(uid)::text::uuid,sqlc.arg(name)::text,sqlc.arg(sort_order)::int WHERE (SELECT count(*) FROM core.favorite_folders
    WHERE owner_id=sqlc.arg(uid)::text::uuid)<200 RETURNING (to_jsonb(f)-'owner_id')::jsonb;

-- name: UpdateFavoriteFolder :one
UPDATE core.favorite_folders f SET name=coalesce(sqlc.narg(name)::text,name),
    sort_order=coalesce(sqlc.narg(sort_order)::int,sort_order),revision=revision+1,updated_at=now()
 WHERE owner_id=sqlc.arg(uid)::text::uuid AND id=sqlc.arg(id)::text::uuid AND NOT is_default AND revision=sqlc.arg(expected)::int
    RETURNING (to_jsonb(f)-'owner_id')::jsonb;

-- name: LockFavoriteFolder :one
SELECT revision FROM core.favorite_folders WHERE owner_id=sqlc.arg(uid)::text::uuid AND id=sqlc.arg(id)::text::uuid FOR UPDATE;

-- name: MoveFolderItems :execrows
WITH locked AS MATERIALIZED (
 SELECT id FROM core.favorite_items WHERE owner_id=sqlc.arg(uid)::text::uuid AND folder_id=sqlc.arg(folder)::text::uuid ORDER BY id
    FOR UPDATE
) UPDATE core.favorite_items f SET folder_id=sqlc.arg(destination)::text::uuid,revision=f.revision+1,updated_at=now() FROM locked l
    WHERE f.id=l.id;

-- name: DeleteFavoriteFolder :exec
DELETE FROM core.favorite_folders WHERE owner_id=sqlc.arg(uid)::text::uuid AND id=sqlc.arg(id)::text::uuid AND NOT is_default;

-- name: ListFavoriteItemsName :many
WITH items AS (
 SELECT f.id,f.folder_id,f.target_kind,f.target_id,f.target_code,f.school_slug,f.revision,
        CASE WHEN f.target_kind='wiki' THEN coalesce(
          (SELECT v.title FROM core.visible_wiki_pages v WHERE v.id=f.target_id),'')
          ELSE f.title_snapshot END AS title_snapshot
 FROM core.favorite_items f
 WHERE f.owner_id=sqlc.arg(uid)::text::uuid
), page AS MATERIALIZED (
 SELECT * FROM items f WHERE (sqlc.arg(folder)::text=''
    OR folder_id=nullif(sqlc.arg(folder)::text,'')::uuid)
 AND (sqlc.arg(kind)::text='' OR target_kind=sqlc.arg(kind)::text) AND (sqlc.arg(query)::text=''
    OR strpos(lower(title_snapshot),lower(sqlc.arg(query)::text))>0)
 AND (sqlc.arg(ids)::text[]::uuid[] IS NULL OR target_id=ANY(sqlc.arg(ids)::text[]::uuid[])) AND (sqlc.arg(last_id)::text=''
    OR (title_snapshot COLLATE "C",id)>(sqlc.arg(last_title)::text,nullif(sqlc.arg(last_id)::text,'')::uuid))
 ORDER BY f.title_snapshot COLLATE "C",f.id LIMIT sqlc.arg(page_size)::int)
 SELECT (to_jsonb(f)-'owner_id'||jsonb_build_object('available',v.id IS NOT NULL))::jsonb
 FROM page f LEFT JOIN LATERAL (
 SELECT target_id AS id,short_code,title,school_slug AS slug FROM core.visible_targets
 WHERE target_kind=f.target_kind AND target_id=f.target_id LIMIT 1
) v ON true ORDER BY f.title_snapshot COLLATE "C",f.id;

-- name: ListFavoriteItemsNewest :many
WITH items AS (
 SELECT f.id,f.folder_id,f.target_kind,f.target_id,f.target_code,f.school_slug,f.revision,
        CASE WHEN f.target_kind='wiki' THEN coalesce(
          (SELECT v.title FROM core.visible_wiki_pages v WHERE v.id=f.target_id),'')
          ELSE f.title_snapshot END AS title_snapshot
 FROM core.favorite_items f
 WHERE f.owner_id=sqlc.arg(uid)::text::uuid
), page AS MATERIALIZED (
 SELECT * FROM items f WHERE (sqlc.arg(folder)::text=''
    OR folder_id=nullif(sqlc.arg(folder)::text,'')::uuid)
 AND (sqlc.arg(kind)::text='' OR target_kind=sqlc.arg(kind)::text) AND (sqlc.arg(query)::text=''
    OR strpos(lower(title_snapshot),lower(sqlc.arg(query)::text))>0)
 AND (sqlc.arg(ids)::text[]::uuid[] IS NULL OR target_id=ANY(sqlc.arg(ids)::text[]::uuid[])) AND (sqlc.arg(last_id)::text=''
    OR id<nullif(sqlc.arg(last_id)::text,'')::uuid)
 ORDER BY f.id DESC LIMIT sqlc.arg(page_size)::int)
 SELECT (to_jsonb(f)-'owner_id'||jsonb_build_object('available',v.id IS NOT NULL))::jsonb
 FROM page f LEFT JOIN LATERAL (
 SELECT target_id AS id,short_code,title,school_slug AS slug FROM core.visible_targets
 WHERE target_kind=f.target_kind AND target_id=f.target_id LIMIT 1
) v ON true ORDER BY f.id DESC;

-- name: LockFavoriteCourse :one
SELECT coalesce(canonical_id,id)::text FROM core.courses WHERE id=sqlc.arg(id)::text::uuid FOR SHARE;

-- name: LockFavoriteTeacher :one
SELECT coalesce(canonical_id,id)::text FROM core.teachers WHERE id=sqlc.arg(id)::text::uuid FOR SHARE;

-- name: LockActiveFavoriteCourse :one
SELECT id::text FROM core.courses WHERE id=sqlc.arg(id)::text::uuid AND status='active' FOR SHARE;

-- name: LockActiveFavoriteTeacher :one
SELECT id::text FROM core.teachers WHERE id=sqlc.arg(id)::text::uuid AND status='active' FOR SHARE;

-- name: MoveCourseFavorites :exec
UPDATE core.favorite_items f SET target_id=t.id,target_code=t.short_code,revision=f.revision+1,updated_at=now() FROM core.courses t
    WHERE f.target_kind=sqlc.arg(kind)::text AND f.target_id=sqlc.arg(source)::text::uuid AND t.id=sqlc.arg(target)::text::uuid
    AND t.school_id=sqlc.arg(sid)::text::uuid;

-- name: MoveTeacherFavorites :exec
UPDATE core.favorite_items f SET target_id=t.id,target_code=t.short_code,revision=f.revision+1,updated_at=now() FROM core.teachers t
    WHERE f.target_kind=sqlc.arg(kind)::text AND f.target_id=sqlc.arg(source)::text::uuid AND t.id=sqlc.arg(target)::text::uuid
    AND t.school_id=sqlc.arg(sid)::text::uuid;

-- name: DeleteFavoriteItems :execrows
WITH locked AS MATERIALIZED (
 SELECT id FROM core.favorite_items WHERE owner_id=sqlc.arg(uid)::text::uuid AND id=ANY(sqlc.arg(ids)::text[]::uuid[]) ORDER BY id
    FOR UPDATE
) DELETE FROM core.favorite_items WHERE id IN (SELECT id FROM locked);

-- name: MoveFavoriteItems :execrows
WITH locked AS MATERIALIZED (
 SELECT id FROM core.favorite_items WHERE owner_id=sqlc.arg(uid)::text::uuid AND id=ANY(sqlc.arg(ids)::text[]::uuid[]) ORDER BY id
    FOR UPDATE
) UPDATE core.favorite_items SET folder_id=sqlc.arg(folder)::text::uuid,revision=revision+1,updated_at=now() WHERE id IN (SELECT id
    FROM locked);

-- name: FavoriteItemSchool :one
SELECT school_slug
FROM core.favorite_items
WHERE owner_id = sqlc.arg(uid)::text::uuid AND id = sqlc.arg(id)::text::uuid;

-- name: FavoriteTargetSchool :one
SELECT coalesce(
    (SELECT fi.school_slug FROM core.favorite_items fi
     WHERE fi.owner_id = sqlc.arg(uid)::text::uuid AND fi.target_kind = sqlc.arg(kind)::text AND fi.target_id = sqlc.arg(target)::text::uuid),
    CASE sqlc.arg(kind)::text
        WHEN 'course' THEN (SELECT s.slug FROM core.courses c JOIN core.schools s ON s.id = c.school_id WHERE c.id = sqlc.arg(target)::text::uuid)
        WHEN 'teacher' THEN (SELECT s.slug FROM core.teachers t JOIN core.schools s ON s.id = t.school_id WHERE t.id = sqlc.arg(target)::text::uuid)
        WHEN 'resource' THEN (SELECT s.slug FROM core.resources r JOIN core.schools s ON s.id = r.school_id WHERE r.id = sqlc.arg(target)::text::uuid)
        WHEN 'wiki' THEN (SELECT s.slug FROM core.wiki_pages p JOIN core.schools s ON s.id = p.school_id WHERE p.id = sqlc.arg(target)::text::uuid)
        WHEN 'post' THEN (SELECT s.slug FROM core.community_posts p JOIN core.schools s ON s.id = p.school_id WHERE p.id = sqlc.arg(target)::text::uuid)
        WHEN 'review' THEN (SELECT s.slug FROM core.reviews r JOIN core.schools s ON s.id = r.school_id WHERE r.id = sqlc.arg(target)::text::uuid)
    END,
    ''
)::text AS school;

-- name: VisibleFavoriteTarget :one
WITH input AS (SELECT sqlc.arg(kind)::text target_kind,sqlc.arg(target)::text::uuid target_id)
 SELECT v.short_code,v.slug,v.title FROM input f CROSS JOIN LATERAL (
 SELECT target_id AS id,short_code,title,school_slug AS slug FROM core.visible_targets
 WHERE target_kind=f.target_kind AND target_id=f.target_id LIMIT 1
) v;

-- name: SetFavoriteItem :one
INSERT INTO core.favorite_items AS f(owner_id,folder_id,target_kind,target_id,target_code,school_slug,title_snapshot)
 SELECT sqlc.arg(uid)::text::uuid,sqlc.arg(folder)::text::uuid,sqlc.arg(kind)::text,sqlc.arg(target)::text::uuid,
    sqlc.arg(code)::text,sqlc.arg(school)::text,sqlc.arg(title)::text WHERE (SELECT count(*) FROM core.favorite_items
    WHERE owner_id=sqlc.arg(uid)::text::uuid)<10000
 OR EXISTS(SELECT FROM core.favorite_items WHERE owner_id=sqlc.arg(uid)::text::uuid AND target_kind=sqlc.arg(kind)::text
    AND target_id=sqlc.arg(target)::text::uuid)
 ON CONFLICT(owner_id,target_kind,target_id) DO UPDATE SET folder_id=excluded.folder_id,target_code=excluded.target_code,
 school_slug=excluded.school_slug,title_snapshot=excluded.title_snapshot,revision=f.revision+1,updated_at=now()
 RETURNING (to_jsonb(f)-'owner_id')::jsonb;

-- name: RemoveFavoriteTarget :execrows
DELETE FROM core.favorite_items WHERE owner_id=sqlc.arg(uid)::text::uuid AND target_kind=sqlc.arg(kind)::text
    AND target_id=sqlc.arg(target)::text::uuid;

-- name: RefreshFavoriteItem :one
WITH current AS (
 SELECT f.*,v.short_code,v.title,v.slug FROM core.favorite_items f LEFT JOIN LATERAL (
 SELECT target_id AS id,short_code,title,school_slug AS slug FROM core.visible_targets
 WHERE target_kind=f.target_kind AND target_id=f.target_id LIMIT 1
) v ON true
 WHERE f.owner_id=sqlc.arg(uid)::text::uuid AND f.id=sqlc.arg(id)::text::uuid FOR UPDATE OF f),
 refreshed AS (UPDATE core.favorite_items f SET target_code=c.short_code,title_snapshot=c.title,school_slug=c.slug,
    revision=f.revision+1,updated_at=now()
 FROM current c WHERE f.id=c.id AND c.short_code IS NOT NULL RETURNING f.*)
 SELECT (to_jsonb(r)-'owner_id'||'{"available":true}'::jsonb)::jsonb FROM refreshed r
 UNION ALL SELECT (to_jsonb(c)-'owner_id'||jsonb_build_object('available',false,
    'title_snapshot',CASE WHEN c.target_kind='wiki' THEN '' ELSE c.title_snapshot END))::jsonb FROM current c WHERE c.short_code IS NULL;

-- name: DeleteDuplicateFavorites :exec
WITH locked AS MATERIALIZED (
 SELECT id,owner_id,target_id FROM core.favorite_items
 WHERE target_kind=sqlc.arg(kind)::text AND target_id IN (sqlc.arg(source)::text::uuid,sqlc.arg(target)::text::uuid) ORDER BY id
    FOR UPDATE
)
 DELETE FROM core.favorite_items f USING locked src JOIN locked dst ON dst.owner_id=src.owner_id
 WHERE f.id=src.id AND src.target_id=sqlc.arg(source)::text::uuid AND dst.target_id=sqlc.arg(target)::text::uuid;

-- name: DeleteUserFavorites :exec
WITH locked AS MATERIALIZED (
 SELECT id FROM core.favorite_items WHERE owner_id=sqlc.arg(uid)::text::uuid ORDER BY id FOR UPDATE
) DELETE FROM core.favorite_items f USING locked l WHERE f.id=l.id;

-- name: DeleteUserFolders :exec
DELETE FROM core.favorite_folders WHERE owner_id=sqlc.arg(uid)::text::uuid;

-- name: ExportFavoriteFolders :many
SELECT id::text AS id, name, is_default, sort_order, revision, created_at, updated_at
FROM core.favorite_folders
WHERE owner_id = sqlc.arg(uid)::text::uuid
ORDER BY is_default DESC, sort_order ASC, id ASC;

-- name: ExportFavoriteItems :many
SELECT
    f.id::text AS id,
    f.folder_id::text AS folder_id,
    f.target_kind,
    f.target_id::text AS target_id,
    f.target_code,
    f.school_slug,
    (CASE WHEN f.target_kind='wiki' THEN coalesce(v.title,'') ELSE f.title_snapshot END)::text AS title_snapshot,
    (v.target_id IS NOT NULL)::boolean AS available,
    coalesce(v.title, CASE WHEN f.target_kind='wiki' THEN '' ELSE f.title_snapshot END)::text AS current_title,
    coalesce(v.short_code, f.target_code)::text AS current_code,
    f.created_at,
    f.updated_at
FROM core.favorite_items f
LEFT JOIN LATERAL (
    SELECT target_id, short_code, title FROM core.visible_targets
    WHERE target_kind = f.target_kind AND target_id = f.target_id LIMIT 1
) v ON true
WHERE f.owner_id = sqlc.arg(uid)::text::uuid
  AND (sqlc.arg(after_id)::text = '' OR f.id > nullif(sqlc.arg(after_id)::text, '')::uuid)
ORDER BY f.id ASC
LIMIT sqlc.arg(page_size)::int;

-- name: LockFavoriteSchool :one
SELECT s.slug FROM core.schools s JOIN (
    SELECT school_id FROM core.courses WHERE sqlc.arg(kind)::text='course' AND id=sqlc.arg(target)::text::uuid
    UNION ALL SELECT school_id FROM core.teachers WHERE sqlc.arg(kind)::text='teacher' AND id=sqlc.arg(target)::text::uuid
        ) original ON original.school_id=s.id FOR SHARE OF s;
