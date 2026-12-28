-- name: WikiModerationSections :many
SELECT jsonb_build_object('id',w.id,'slug',w.slug,'names',w.names)::jsonb
FROM core.wiki_sections w JOIN core.schools s ON s.id=w.school_id
WHERE s.slug=sqlc.arg(school) AND ('*'=ANY(@groups::text[]) OR 'wiki.'||w.id::text=ANY(@groups::text[]))
ORDER BY w.sort_order,w.id;

-- name: WikiAdminSections :many
SELECT (to_jsonb(w)-'school_id'||jsonb_build_object('page_count',count(p.id),'new_count',count(*) FILTER(WHERE p.state='new'),
 'published_count',count(*) FILTER(WHERE p.state='published'),'hidden_count',count(*) FILTER(WHERE p.state='hidden'),
 'removed_count',count(*) FILTER(WHERE p.state='removed')))::jsonb
FROM core.wiki_sections w JOIN core.schools s ON s.id=w.school_id LEFT JOIN core.wiki_pages p ON p.section_id=w.id
WHERE s.slug=sqlc.arg(school) GROUP BY w.id ORDER BY w.sort_order,w.id;

-- name: WikiLockSection :one
SELECT (to_jsonb(w)-'school_id')::jsonb FROM core.wiki_sections w
WHERE w.school_id=sqlc.arg(school)::text::uuid AND w.id=sqlc.arg(section)::text::uuid FOR UPDATE;

-- name: WikiSectionBusy :one
SELECT (EXISTS(SELECT FROM core.wiki_pages WHERE section_id=sqlc.arg(section)::text::uuid AND state<>'removed')
 OR EXISTS(SELECT FROM platform.moderation_tasks WHERE module='wiki' AND group_id='wiki.'||sqlc.arg(section)::text AND state='waiting'))::boolean AS busy;

-- name: WikiUpdateSection :exec
UPDATE core.wiki_sections SET names=sqlc.arg(names),nav_group=sqlc.arg(nav),sort_order=sqlc.arg(sort_order),status=sqlc.arg(status),revision=revision+1
WHERE id=sqlc.arg(section)::text::uuid;

-- name: WikiCanMove :one
-- School lock serializes changes to the tree. Count the entire subtree, including non-visible nodes.
WITH RECURSIVE ancestors AS (
 SELECT p.id,p.parent_id,1 AS depth FROM core.wiki_pages p WHERE p.school_id=sqlc.arg(school)::text::uuid AND p.id=nullif(sqlc.arg(parent)::text,'')::uuid
 UNION ALL
 SELECT p.id,p.parent_id,a.depth+1 FROM ancestors a JOIN core.wiki_pages p ON p.id=a.parent_id WHERE a.depth<=6
), subtree AS (
 SELECT nullif(sqlc.arg(page)::text,'')::uuid AS id,1 AS depth
 UNION ALL
 SELECT p.id,t.depth+1 FROM subtree t JOIN core.wiki_pages p ON p.school_id=sqlc.arg(school)::text::uuid AND p.parent_id=t.id WHERE t.depth<=6
)
SELECT (EXISTS(SELECT FROM core.wiki_sections WHERE school_id=sqlc.arg(school)::text::uuid AND id=sqlc.arg(section)::text::uuid AND status='active')
 AND (sqlc.arg(campus)::text='' OR EXISTS(SELECT FROM core.campuses WHERE school_id=sqlc.arg(school)::text::uuid AND id=nullif(sqlc.arg(campus),'')::uuid AND status='active'))
 AND (sqlc.arg(parent)::text='' OR EXISTS(SELECT FROM core.visible_wiki_pages WHERE school_id=sqlc.arg(school)::text::uuid AND id=nullif(sqlc.arg(parent),'')::uuid))
 AND NOT EXISTS(SELECT FROM ancestors WHERE id=nullif(sqlc.arg(page)::text,'')::uuid)
 AND coalesce((SELECT max(depth) FROM ancestors),0)+(SELECT max(depth) FROM subtree)<=6)::boolean AS allowed;

-- name: WikiPageWaiting :one
SELECT EXISTS(SELECT FROM platform.moderation_tasks WHERE module='wiki' AND target_id=sqlc.arg(page)::text::uuid AND state='waiting');

-- name: WikiMove :exec
UPDATE core.wiki_pages SET section_id=sqlc.arg(section)::text::uuid,campus_id=nullif(sqlc.arg(campus)::text,'')::uuid,
 parent_id=nullif(sqlc.arg(parent)::text,'')::uuid,sort_order=sqlc.arg(sort_order),revision=revision+1,updated_at=now()
WHERE id=sqlc.arg(page)::text::uuid;

-- name: WikiSetProtection :exec
UPDATE core.wiki_pages SET protection=sqlc.arg(protection),revision=revision+1,updated_at=now() WHERE id=sqlc.arg(page)::text::uuid;

-- name: WikiCheck :execrows
UPDATE core.wiki_controls SET checked_at=now(),checked_from_revision_id=NULL
WHERE page_id=sqlc.arg(page)::text::uuid AND revision_id=sqlc.arg(revision)::text::uuid AND NOT suppressed;

-- name: WikiAfterCheck :exec
UPDATE core.wiki_pages SET ai_hold=ai_hold AND active_revision_id IS DISTINCT FROM sqlc.arg(revision)::text::uuid,revision=revision+1,updated_at=now()
WHERE id=sqlc.arg(page)::text::uuid;

-- name: WikiRemove :exec
UPDATE core.wiki_pages SET state='removed',creator_id=NULL,ai_hold=true,revision=revision+1,updated_at=now()
WHERE id=sqlc.arg(page)::text::uuid;

-- name: WikiClosePageTasks :exec
UPDATE platform.moderation_tasks SET state='failed',decision_action='removed',updated_at=now(),decided_at=now(),revision=revision+1,
 search_text='',payload='{}',reason='' WHERE module='wiki' AND target_id=sqlc.arg(page)::text::uuid AND state='waiting';

-- name: WikiPatrol :one
WITH pending AS MATERIALIZED (
 SELECT v.id,v.short_code,v.title,v.section_id,v.campus_slug AS campus,v.active_revision_id AS revision_id,v.published_at,p.revision AS page_revision,
 EXISTS (SELECT FROM core.wiki_credits a WHERE a.revision_id=v.active_revision_id AND a.author_id=sqlc.arg(actor)::text::uuid) AS own_revision
 FROM core.visible_wiki_pages v JOIN core.wiki_pages p ON p.id=v.id JOIN core.wiki_controls x ON x.revision_id=v.active_revision_id
 WHERE v.school_slug=sqlc.arg(school) AND x.checked_at IS NULL AND NOT x.suppressed
 AND (sqlc.arg(section)::text='' OR v.section_id=nullif(sqlc.arg(section),'')::uuid)
 AND (sqlc.arg(campus)::text='' OR v.campus_slug=sqlc.arg(campus))
 AND EXISTS (SELECT FROM platform.role_bindings b
  JOIN platform.role_permissions rp ON rp.role_id=b.role_id JOIN identity.users u ON u.id=b.user_id
  WHERE u.id=sqlc.arg(actor)::text::uuid AND u.status='active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>clock_timestamp())
  AND rp.permission='wiki.moderate' AND b.module IN ('*','wiki') AND b.school IN ('*',v.school_slug)
  AND b.campus IN ('*',v.campus_slug) AND b.group_id IN ('*','wiki.'||v.section_id::text))
), entries AS (
 SELECT * FROM pending WHERE sqlc.arg(last_id)::text='' OR (published_at,id)>(sqlc.arg(last_time)::timestamptz,nullif(sqlc.arg(last_id),'')::uuid)
 ORDER BY published_at,id LIMIT sqlc.arg(page_size)::int
), totals AS (
 SELECT section_id,count(*) AS pending_count,greatest(0,extract(epoch FROM now()-min(published_at))::bigint) AS oldest_wait_seconds
 FROM pending GROUP BY section_id
)
SELECT jsonb_build_object('items',coalesce((SELECT jsonb_agg(e ORDER BY e.published_at,e.id) FROM entries e),'[]'::jsonb),
 'sections',coalesce((SELECT jsonb_agg(g ORDER BY g.section_id) FROM totals g),'[]'::jsonb))::jsonb;

-- name: WikiLockPlacement :exec
-- A parent can disappear from the visible view independently of school-level
-- directory writes. Lock it along with the moving page before checking the tree.
SELECT id FROM core.wiki_pages
WHERE school_id=sqlc.arg(school)::text::uuid
 AND (short_code=sqlc.arg(code) OR id=nullif(sqlc.arg(parent)::text,'')::uuid)
ORDER BY id FOR NO KEY UPDATE;
