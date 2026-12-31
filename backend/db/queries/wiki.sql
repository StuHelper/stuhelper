-- name: WikiSections :many
SELECT jsonb_build_object('id',s.id,'slug',s.slug,'names',s.names,'nav_group',s.nav_group,
 'sort_order',s.sort_order,'page_count',count(v.id))::jsonb
FROM core.wiki_sections s JOIN core.schools sc ON sc.id=s.school_id AND sc.status='active'
LEFT JOIN core.visible_wiki_pages v ON v.section_id=s.id AND (sqlc.arg(campus)::text='' OR v.campus_slug=sqlc.arg(campus))
WHERE sc.slug=sqlc.arg(school) AND s.status='active' AND (sqlc.arg(section)::text='' OR s.id=nullif(sqlc.arg(section),'')::uuid)
GROUP BY s.id ORDER BY s.sort_order,s.id;

-- name: WikiTree :many
WITH pages AS MATERIALIZED (
 SELECT id,section_id,parent_id,short_code,title,slug,campus_slug AS campus,sort_order,published_at
 FROM core.visible_wiki_pages WHERE school_slug=sqlc.arg(school)
 AND (sqlc.arg(section)::text='' OR section_id=nullif(sqlc.arg(section),'')::uuid)
 AND (sqlc.arg(campus)::text='' OR campus_slug=sqlc.arg(campus))
)
SELECT (to_jsonb(p)||jsonb_build_object('parent_id',a.id))::jsonb
FROM pages p LEFT JOIN pages a ON a.id=p.parent_id ORDER BY p.sort_order,p.id;

-- name: WikiPage :one
SELECT jsonb_build_object('id',p.id,'short_code',p.short_code,'school',p.school_slug,
 'campus',p.campus_slug,'protection',p.protection,'ai_hold',p.ai_hold,
 'section',jsonb_build_object('id',s.id,'slug',s.slug,'names',s.names,'nav_group',s.nav_group,'sort_order',s.sort_order),
 'revision',jsonb_build_object('id',r.id,'title',r.title,'slug',r.slug,'summary',r.summary,
 'origin',r.origin,'version_no',r.version_no,'published_at',r.published_at,'added_lines',r.added_lines,'removed_lines',r.removed_lines))::jsonb AS detail,
 r.markdown
FROM core.visible_wiki_pages p JOIN core.wiki_sections s ON s.id=p.section_id
JOIN core.visible_wiki_revisions r ON r.id=p.active_revision_id AND r.page_id=p.id
WHERE p.school_slug=sqlc.arg(school) AND p.short_code=sqlc.arg(code);

-- name: WikiAncestors :many
WITH RECURSIVE chain AS (
 SELECT v.id,v.parent_id,v.title,v.slug,v.short_code,0 AS depth FROM core.visible_wiki_pages v
 WHERE v.school_slug=sqlc.arg(school) AND v.id=sqlc.arg(page)::text::uuid
 UNION ALL
 SELECT p.id,p.parent_id,p.title,p.slug,p.short_code,c.depth+1 FROM chain c
 JOIN core.visible_wiki_pages p ON p.id=c.parent_id AND p.school_slug=sqlc.arg(school) WHERE c.depth<5
)
SELECT jsonb_build_object('id',id,'short_code',short_code,'title',title,'slug',slug)::jsonb
FROM chain WHERE depth>0 ORDER BY depth DESC;

-- name: WikiResolve :many
SELECT v.short_code,v.title,v.slug FROM core.visible_wiki_pages v
WHERE v.school_slug=sqlc.arg(school) AND v.short_code=ANY(sqlc.arg(codes)::text[]);

-- name: WikiImages :many
SELECT a.id::text AS asset_id,a.filename,a.mime_type,a.size_bytes,a.blob_id::text AS blob_id,
 coalesce(w.width,0)::int AS width,coalesce(w.height,0)::int AS height
FROM core.visible_wiki_revisions r
JOIN core.wiki_revision_images i ON i.page_id=r.page_id AND i.revision_id=r.id
JOIN core.wiki_images w ON w.asset_id=i.asset_id AND w.page_id=i.page_id
JOIN core.media_assets a ON a.id=i.asset_id AND a.school_id=r.school_id AND a.module='wiki'
 AND a.target_id=r.page_id AND a.purpose='wiki_image' AND a.state='active'
JOIN core.media_blobs b ON b.id=a.blob_id AND b.state='ready' AND b.sha256=a.sha256
 AND b.size_bytes=a.size_bytes AND b.mime_type=a.mime_type
WHERE r.school_slug=sqlc.arg(school) AND r.short_code=sqlc.arg(code) AND r.id=sqlc.arg(revision)::text::uuid
 AND (sqlc.arg(asset)::text='' OR a.id=nullif(sqlc.arg(asset),'')::uuid)
 AND a.mime_type IN ('image/png','image/jpeg') AND a.size_bytes BETWEEN 1 AND 20971520
ORDER BY a.id;

-- name: WikiRecent :many
SELECT jsonb_build_object('id',p.id,'section_id',p.section_id,'short_code',p.short_code,'title',p.title,
 'slug',p.slug,'campus',p.campus_slug,'published_at',p.published_at,'sort_order',p.sort_order)::jsonb
FROM core.visible_wiki_pages p
WHERE p.school_slug=sqlc.arg(school) AND (sqlc.arg(section)::text='' OR p.section_id=nullif(sqlc.arg(section),'')::uuid)
 AND (sqlc.arg(campus)::text='' OR p.campus_slug=sqlc.arg(campus))
 AND (sqlc.arg(target)::text='' OR (p.id<>nullif(sqlc.arg(target),'')::uuid AND EXISTS (
    SELECT FROM core.wiki_links l WHERE l.school_id=p.school_id AND l.page_id=p.id
     AND l.revision_id=p.active_revision_id AND l.target_id=nullif(sqlc.arg(target),'')::uuid)))
 AND (sqlc.arg(last_id)::text='' OR (p.published_at,p.id)<(sqlc.arg(last_time)::timestamptz,nullif(sqlc.arg(last_id),'')::uuid))
ORDER BY p.published_at DESC,p.id DESC LIMIT sqlc.arg(page_size)::int;

-- name: WikiVisibleID :one
SELECT id::text FROM core.visible_wiki_pages WHERE school_slug=sqlc.arg(school) AND short_code=sqlc.arg(code);

-- name: SearchWiki :many
-- Rank only matching rows. Inlining would evaluate word_similarity again in the cursor predicate.
WITH hits AS MATERIALIZED (
 SELECT 'wiki'::text AS kind,w.school_slug AS school,w.page_id::text AS id,w.title AS name,
 coalesce(nullif(s.names->>sqlc.arg(locale)::text,''),s.names->>'zh-CN','')::text AS title,w.short_code,''::text AS code,NULL::numeric AS credits,
 ''::text AS department,s.id::text AS category_id,coalesce(nullif(s.names->>sqlc.arg(locale)::text,''),s.names->>'zh-CN','')::text AS category,
 CASE WHEN lower(sqlc.arg(query)::text) IN (lower(w.title),w.short_code) THEN 0
 WHEN starts_with(lower(w.title),lower(sqlc.arg(query))) OR starts_with(w.short_code,sqlc.arg(query)) THEN 1
 WHEN strpos(lower(w.title),lower(sqlc.arg(query)))>0 THEN 2
 ELSE 2000-least(1000,(1000*ts_rank_cd(w.search_tsv,plainto_tsquery('simple',sqlc.arg(query))))::int)
 - (500*extensions.word_similarity(sqlc.arg(query),core.join_text(ARRAY[w.short_code,w.title,w.body_text])))::int END::int AS relevance
 FROM core.visible_wiki_search w JOIN core.wiki_sections s ON s.id=w.section_id
 WHERE (sqlc.arg(school)::text='' OR w.school_slug=sqlc.arg(school)) AND (sqlc.arg(campus)::text='' OR w.campus_slug=sqlc.arg(campus))
 AND (w.school_slug || ':wiki') = ANY(@allowed_scopes::text[])
 AND (sqlc.arg(section)::text='' OR w.section_id=nullif(sqlc.arg(section),'')::uuid)
 AND ((w.tokens @> core.search_query_tokens(sqlc.arg(words)::text[])
 AND NOT EXISTS (SELECT FROM unnest(sqlc.arg(words)::text[]) AS term WHERE strpos(lower(core.join_text(ARRAY[w.short_code,w.title,w.body_text])),lower(term))=0))
 OR (length(sqlc.arg(query))>=3 AND sqlc.arg(query)::text OPERATOR(extensions.<%) core.join_text(ARRAY[w.short_code,w.title,w.body_text]))
 OR w.search_tsv @@ plainto_tsquery('simple',sqlc.arg(query)))
)
SELECT * FROM hits WHERE (relevance,name COLLATE "C",id,kind) > (sqlc.arg(last_rank)::int,sqlc.arg(last_label)::text,sqlc.arg(last_id)::text,sqlc.arg(last_kind)::text)
ORDER BY relevance,name COLLATE "C",id,kind LIMIT sqlc.arg(page_size)::int;

-- name: WikiAdminPage :one
SELECT p.id::text AS id,p.short_code,s.slug AS school,p.section_id::text AS section_id,coalesce(c.slug,'')::text AS campus,
 sec.slug AS section_slug,sec.names AS section_names,
 p.school_id::text AS school_id,coalesce(p.campus_id::text,'')::text AS campus_id,coalesce(p.creator_id::text,'')::text AS creator_id,
 coalesce(p.parent_id::text,'')::text AS parent_id,p.sort_order,
 (s.status='active' AND (p.campus_id IS NULL OR c.status='active') AND sec.status='active')::boolean AS location_active,
 p.state,p.revision,p.ai_hold,p.protection,coalesce(p.active_revision_id::text,'')::text AS active_revision_id
FROM core.wiki_pages p JOIN core.schools s ON s.id=p.school_id JOIN core.wiki_sections sec ON sec.id=p.section_id
LEFT JOIN core.campuses c ON c.id=p.campus_id
WHERE s.slug=sqlc.arg(school) AND p.short_code=sqlc.arg(code);

-- name: LockWikiPage :one
SELECT p.id::text FROM core.wiki_pages p JOIN core.schools s ON s.id=p.school_id
WHERE s.slug=sqlc.arg(school) AND p.short_code=sqlc.arg(code) FOR NO KEY UPDATE OF p;

-- name: WikiHistory :many
SELECT jsonb_build_object('id',r.id,'version_no',r.version_no,'title',r.title,'origin',r.origin,
 'published_at',r.published_at,'suppressed',c.suppressed,'checked_at',c.checked_at,
 'checked_from_revision_id',c.checked_from_revision_id)::jsonb
FROM core.wiki_revisions r JOIN core.wiki_controls c ON c.revision_id=r.id
WHERE r.page_id=sqlc.arg(page)::text::uuid ORDER BY r.version_no DESC;

-- name: WikiRestrictedRevision :one
SELECT r.markdown,r.title,c.suppressed,jsonb_build_object('id',r.id,'version_no',r.version_no,
 'title',r.title,'slug',r.slug,'summary',r.summary,'origin',r.origin,'published_at',r.published_at,
 'added_lines',r.added_lines,'removed_lines',r.removed_lines)::jsonb AS metadata
FROM core.wiki_revisions r JOIN core.wiki_controls c ON c.revision_id=r.id
WHERE r.page_id=sqlc.arg(page)::text::uuid AND r.id=sqlc.arg(revision)::text::uuid;

-- name: WikiDescendants :one
WITH RECURSIVE children AS (
 SELECT v.id,v.school_id,1 AS depth FROM core.wiki_pages root
 JOIN core.visible_wiki_pages v ON v.school_id=root.school_id AND v.parent_id=root.id
 WHERE root.id=sqlc.arg(page)::text::uuid
 UNION ALL
 SELECT v.id,v.school_id,c.depth+1 FROM children c JOIN core.visible_wiki_pages v ON v.school_id=c.school_id AND v.parent_id=c.id WHERE c.depth<5
)
SELECT count(*) FILTER (WHERE depth=1)::int AS direct,count(*)::int AS descendants
FROM children;

-- name: WikiVisibility :exec
UPDATE core.wiki_pages SET state=sqlc.arg(state),ai_hold=ai_hold OR sqlc.arg(hold)::boolean,revision=revision+1,updated_at=now()
WHERE id=sqlc.arg(page)::text::uuid;

-- name: SuppressWikiRevision :execrows
UPDATE core.wiki_controls SET suppressed=true,checked_at=NULL,checked_from_revision_id=NULL
WHERE page_id=sqlc.arg(page)::text::uuid AND revision_id=sqlc.arg(revision)::text::uuid AND NOT suppressed;

-- name: RevokeWikiChecks :many
UPDATE core.wiki_controls c SET checked_at=NULL,checked_from_revision_id=NULL
FROM core.wiki_revisions r WHERE c.revision_id=r.id AND r.page_id=sqlc.arg(page)::text::uuid
 AND c.checked_from_revision_id=sqlc.arg(revision)::text::uuid
RETURNING c.revision_id::text;

-- name: DeleteWikiSearch :exec
DELETE FROM core.wiki_search WHERE page_id=sqlc.arg(page)::text::uuid;

-- name: DeleteWikiLinks :exec
DELETE FROM core.wiki_links WHERE page_id=sqlc.arg(page)::text::uuid;

-- name: IndexWikiPage :exec
INSERT INTO core.wiki_search(page_id,revision_id,short_code,title,body_text,parser_version)
VALUES (sqlc.arg(page)::text::uuid,sqlc.arg(revision)::text::uuid,sqlc.arg(code),sqlc.arg(title),sqlc.arg(body),sqlc.arg(parser_version));

-- name: IndexWikiLinks :execrows
INSERT INTO core.wiki_links(school_id,page_id,revision_id,position,target_id,fragment)
SELECT p.school_id,p.id,p.active_revision_id,(l.ord-1)::int,t.id,(sqlc.arg(fragments)::text[])[l.ord]
FROM core.wiki_pages p CROSS JOIN unnest(sqlc.arg(codes)::text[]) WITH ORDINALITY l(code,ord)
JOIN core.wiki_pages t ON t.short_code=l.code
WHERE p.id=sqlc.arg(page)::text::uuid AND t.school_id=p.school_id
-- Normal page writers keep the target keys stable. Fail fast if a stronger
-- lock ever prevents a reciprocal FK check after locking the source page.
ORDER BY t.id FOR KEY SHARE OF t NOWAIT;

-- name: WikiImportItem :one
SELECT i.source_hash,p.id::text AS id,p.short_code,p.section_id::text AS section_id
FROM core.wiki_import_items i JOIN core.wiki_pages p ON p.id=i.page_id
WHERE i.school_id=sqlc.arg(school)::text::uuid AND i.source_key=sqlc.arg(source_key);

-- name: WikiImportSection :one
WITH created AS (
 INSERT INTO core.wiki_sections(school_id,slug,names,nav_group,sort_order)
 VALUES (sqlc.arg(school)::text::uuid,sqlc.arg(slug),sqlc.arg(names)::jsonb,sqlc.arg(nav_group),sqlc.arg(sort_order))
 ON CONFLICT (school_id,slug) DO NOTHING RETURNING id)
SELECT id::text,true AS created FROM created
UNION ALL SELECT id::text,false FROM core.wiki_sections WHERE school_id=sqlc.arg(school)::text::uuid AND slug=sqlc.arg(slug) AND status='active';

-- name: WikiImportPage :one
INSERT INTO core.wiki_pages(school_id,section_id,campus_id,parent_id,sort_order,short_code,state,active_revision_id)
SELECT sqlc.arg(school)::text::uuid,sqlc.arg(section)::text::uuid,c.id,nullif(sqlc.arg(parent)::text,'')::uuid,sqlc.arg(sort_order)::int,sqlc.arg(code)::text,'published',uuidv7()
FROM (SELECT 1) base LEFT JOIN core.campuses c ON c.school_id=sqlc.arg(school)::text::uuid AND c.slug=sqlc.arg(campus)::text AND c.status='active'
WHERE sqlc.arg(campus)::text='' OR c.id IS NOT NULL
RETURNING id::text,active_revision_id::text;

-- name: WikiImportRevision :exec
INSERT INTO core.wiki_revisions(id,page_id,version_no,origin,title,slug,markdown,summary,content_hash,added_lines,removed_lines)
VALUES (sqlc.arg(revision)::text::uuid,sqlc.arg(page)::text::uuid,1,'import',sqlc.arg(title),sqlc.arg(slug),sqlc.arg(markdown),sqlc.arg(summary),sqlc.arg(hash),sqlc.narg(added)::int,sqlc.narg(removed)::int);

-- name: WikiImportControl :exec
INSERT INTO core.wiki_controls(revision_id,page_id,checked_at)
VALUES (sqlc.arg(revision)::text::uuid,sqlc.arg(page)::text::uuid,CASE WHEN sqlc.arg(checked)::boolean THEN now() END);

-- name: WikiImportImage :exec
WITH bound AS (
 INSERT INTO core.wiki_images(page_id,asset_id,width,height)
 VALUES (sqlc.arg(page)::text::uuid,sqlc.arg(asset)::text::uuid,sqlc.arg(width)::int,sqlc.arg(height)::int) RETURNING page_id,asset_id)
INSERT INTO core.wiki_revision_images(page_id,revision_id,asset_id) SELECT page_id,sqlc.arg(revision)::text::uuid,asset_id FROM bound;

-- name: RecordWikiImport :exec
INSERT INTO core.wiki_import_items(school_id,source_key,source_hash,page_id,revision_id)
VALUES (sqlc.arg(school)::text::uuid,sqlc.arg(source_key),sqlc.arg(source_hash),sqlc.arg(page)::text::uuid,sqlc.arg(revision)::text::uuid);

-- name: WikiLockImportBlobs :many
SELECT b.id::text AS id,b.sha256,b.state
FROM core.media_blobs b WHERE b.storage_driver=sqlc.arg(driver)::text
 AND b.protection_class=sqlc.arg(protection_class)::text AND b.sha256=ANY(sqlc.arg(digests)::text[])
 AND b.state IN ('ready','uploading')
ORDER BY b.id FOR UPDATE;
