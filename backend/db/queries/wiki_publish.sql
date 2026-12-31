-- name: LockWikiTargets :exec
SELECT id FROM core.wiki_pages WHERE id=ANY(sqlc.arg(ids)::text[]::uuid[]) ORDER BY id FOR NO KEY UPDATE;

-- name: LockWikiQueue :exec
SELECT id FROM platform.moderation_tasks WHERE module='wiki' AND target_id=ANY(sqlc.arg(ids)::text[]::uuid[]) AND state='waiting'
ORDER BY module,target_id,id FOR UPDATE;

-- name: WikiPageCode :one
SELECT short_code FROM core.wiki_pages WHERE id=sqlc.arg(id)::text::uuid;

-- name: WikiRevisionContent :one
SELECT r.title,r.slug,r.markdown,r.content_hash,c.suppressed,(c.checked_at IS NOT NULL)::bool AS checked,
 coalesce(a.author_id::text,'')::text AS author,coalesce(c.checked_from_revision_id,r.id)::text AS root,
 (c.checked_from_revision_id IS NULL)::bool AS independent
FROM core.wiki_revisions r JOIN core.wiki_controls c ON c.revision_id=r.id LEFT JOIN core.wiki_credits a ON a.revision_id=r.id
WHERE r.page_id=sqlc.arg(page)::text::uuid AND r.id=sqlc.arg(revision)::text::uuid;

-- name: WikiSubmissionForTask :one
SELECT a.id::text AS id,a.author_id::text AS author,coalesce(a.base_revision_id::text,'')::text AS base,a.title,a.slug,a.markdown,a.summary
FROM core.wiki_submissions a WHERE a.task_id=sqlc.arg(task)::text::uuid AND a.page_id=sqlc.arg(page)::text::uuid;

-- name: WikiAddRevision :one
INSERT INTO core.wiki_revisions(page_id,version_no,base_revision_id,rollback_of,origin,title,slug,markdown,summary,content_hash,added_lines,removed_lines)
SELECT p.id,coalesce(r.version_no,0)+1,p.active_revision_id,nullif(sqlc.arg(rollback)::text,'')::uuid,sqlc.arg(origin),sqlc.arg(title),
 sqlc.arg(slug),sqlc.arg(markdown),sqlc.arg(summary),sqlc.arg(hash),sqlc.narg(added)::int,sqlc.narg(removed)::int
FROM core.wiki_pages p LEFT JOIN core.wiki_revisions r ON r.id=p.active_revision_id
WHERE p.id=sqlc.arg(page)::text::uuid AND p.active_revision_id IS NOT DISTINCT FROM nullif(sqlc.arg(base)::text,'')::uuid
RETURNING id::text;

-- name: WikiAddControl :exec
INSERT INTO core.wiki_controls(page_id,revision_id,checked_at,checked_from_revision_id)
VALUES (sqlc.arg(page)::text::uuid,sqlc.arg(revision)::text::uuid,CASE WHEN sqlc.arg(checked)::boolean THEN now() END,nullif(sqlc.arg(root)::text,'')::uuid);

-- name: WikiAddCredit :exec
INSERT INTO core.wiki_credits(revision_id,author_id) VALUES(sqlc.arg(revision)::text::uuid,sqlc.arg(author)::text::uuid);

-- name: WikiBindRevisionImages :execrows
INSERT INTO core.wiki_revision_images(page_id,revision_id,asset_id)
SELECT sqlc.arg(page)::text::uuid,sqlc.arg(revision)::text::uuid,i.asset_id FROM core.wiki_images i
WHERE i.page_id=sqlc.arg(page)::text::uuid AND i.asset_id=ANY(sqlc.arg(assets)::text[]::uuid[])
 AND (sqlc.arg(submission)::text='' OR (
  EXISTS(SELECT FROM core.wiki_submission_images si
   WHERE si.submission_id=nullif(sqlc.arg(submission),'')::uuid AND si.asset_id=i.asset_id)
  AND (NOT EXISTS(SELECT FROM core.wiki_revision_images ri WHERE ri.asset_id=i.asset_id)
   OR EXISTS(SELECT FROM core.wiki_revision_images ri JOIN core.visible_wiki_revisions r ON r.id=ri.revision_id WHERE ri.asset_id=i.asset_id))))
 AND (sqlc.arg(rollback)::text='' OR EXISTS(SELECT FROM core.wiki_revision_images ri
 WHERE ri.revision_id=nullif(sqlc.arg(rollback),'')::uuid AND ri.asset_id=i.asset_id));

-- name: WikiPublish :execrows
UPDATE core.wiki_pages SET state='published',creator_id=NULL,active_revision_id=sqlc.arg(revision)::text::uuid,
 revision=revision+1,updated_at=now(),ai_hold=ai_hold AND NOT sqlc.arg(checked)::boolean
WHERE id=sqlc.arg(page)::text::uuid AND state IN ('new','published','hidden') AND revision=sqlc.arg(expected);

-- name: WikiSupersede :many
-- A report still points to the historical revision. Invalidate the preview
-- before an operator can hide a newer current page with the old task version.
WITH refreshed_reports AS (
 UPDATE platform.moderation_tasks t SET revision=t.revision+1,target_revision=p.revision,updated_at=now()
 FROM core.wiki_pages p WHERE p.id=sqlc.arg(page)::text::uuid AND t.target_id=p.id
 AND t.module='wiki' AND t.content_kind='wiki_report' AND t.state='waiting'
)
UPDATE platform.moderation_tasks t SET state='failed',decision_action='superseded',revision=t.revision+1,updated_at=now(),decided_at=now(),search_text='',payload='{}'
FROM core.wiki_submissions a WHERE t.id=a.task_id AND t.module='wiki' AND t.content_kind='wiki_submit' AND t.state='waiting'
 AND a.page_id=sqlc.arg(page)::text::uuid AND a.base_revision_id IS NOT DISTINCT FROM nullif(sqlc.arg(base)::text,'')::uuid
 AND a.id IS DISTINCT FROM nullif(sqlc.arg(exclude_id)::text,'')::uuid
RETURNING a.author_id::text AS author,t.id::text AS task;

-- name: WikiPatrolRecipients :many
SELECT DISTINCT u.id::text FROM identity.users u JOIN platform.role_bindings b ON b.user_id=u.id
JOIN platform.role_permissions rp ON rp.role_id=b.role_id
WHERE u.status='active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>clock_timestamp())
 AND rp.permission='wiki.moderate' AND b.module IN ('*','wiki') AND b.school IN ('*',sqlc.arg(school))
 AND b.campus IN ('*',sqlc.arg(campus)) AND b.group_id IN ('*',sqlc.arg(group_id)) AND u.id<>sqlc.arg(author)::text::uuid
ORDER BY u.id::text;

-- name: WikiReportTarget :one
SELECT v.title,v.summary,v.version_no FROM core.visible_wiki_revisions v
WHERE v.page_id=sqlc.arg(page)::text::uuid AND v.id=sqlc.arg(revision)::text::uuid;

-- name: WikiLockAuthors :exec
-- Finalization changes the unique username and may need an exclusive row lock.
-- Acquire approval credit FK dependencies before the pages, including for batches.
SELECT u.id FROM identity.users u WHERE u.id IN (
 SELECT a.author_id FROM core.wiki_submissions a JOIN platform.moderation_tasks t ON t.id=a.task_id
 WHERE a.page_id=ANY(sqlc.arg(ids)::text[]::uuid[]) AND t.state='waiting'
) OR u.id=sqlc.arg(actor)::text::uuid ORDER BY u.id FOR NO KEY UPDATE;

-- name: WikiClearTaskIndex :exec
UPDATE platform.moderation_tasks SET search_text='' WHERE module='wiki' AND id=sqlc.arg(task)::text::uuid;
