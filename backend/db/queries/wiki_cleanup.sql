-- name: WikiLockAccountPages :many
SELECT p.id::text FROM core.wiki_pages p WHERE p.id IN (
 SELECT id FROM core.wiki_pages WHERE state='new' AND creator_id=sqlc.arg(uid)::text::uuid
 UNION SELECT page_id FROM core.wiki_drafts WHERE owner_id=sqlc.arg(uid)::text::uuid
 UNION SELECT page_id FROM core.wiki_submissions WHERE author_id=sqlc.arg(uid)::text::uuid
 UNION SELECT target_id FROM platform.moderation_tasks WHERE module='wiki' AND reporter_id=sqlc.arg(uid)::text::uuid
) ORDER BY p.id FOR NO KEY UPDATE OF p;

-- name: WikiDeleteAccountContent :exec
WITH drafts AS (DELETE FROM core.wiki_drafts WHERE owner_id=sqlc.arg(uid)::text::uuid),
credits AS (DELETE FROM core.wiki_credits WHERE author_id=sqlc.arg(uid)::text::uuid)
UPDATE core.wiki_pages SET state='removed',creator_id=NULL,ai_hold=true,revision=revision+1,updated_at=now()
WHERE state='new' AND creator_id=sqlc.arg(uid)::text::uuid;

-- name: WikiDeleteAccountSubmissions :many
DELETE FROM core.wiki_submissions WHERE author_id=sqlc.arg(uid)::text::uuid RETURNING task_id::text;

-- name: WikiCloseAccountTasks :exec
WITH locked AS MATERIALIZED (
 SELECT id FROM platform.moderation_tasks WHERE module='wiki' AND (reporter_id=sqlc.arg(uid)::text::uuid OR id=ANY(sqlc.arg(tasks)::text[]::uuid[]))
 ORDER BY module,target_id,id FOR UPDATE
)
UPDATE platform.moderation_tasks t SET reporter_id=NULL,reason='',payload='{}',search_text='',revision=revision+1,
 state=CASE WHEN state='waiting' THEN 'failed' ELSE state END,decision_action=CASE WHEN state='waiting' THEN 'account_closed' ELSE decision_action END,
 decided_at=coalesce(decided_at,now()),updated_at=now() FROM locked l WHERE t.id=l.id;

-- name: WikiExpiredPages :many
-- Wait behind concurrent image cleanup. A skipped last page would otherwise survive until the next hourly run.
SELECT p.id::text FROM core.wiki_pages p WHERE p.id IN (
 SELECT page_id FROM core.wiki_drafts WHERE expires_at<=now()
 UNION SELECT a.page_id FROM core.wiki_submissions a JOIN platform.moderation_tasks t ON t.id=a.task_id
 WHERE t.state<>'waiting' AND t.updated_at<=now()-interval '30 days'

) ORDER BY p.id LIMIT 100 FOR NO KEY UPDATE OF p;

-- name: WikiPurgeExpired :exec
WITH drafts AS (DELETE FROM core.wiki_drafts WHERE page_id=ANY(sqlc.arg(pages)::text[]::uuid[]) AND expires_at<=now()),
proposals AS (DELETE FROM core.wiki_submissions a USING platform.moderation_tasks t
 WHERE a.page_id=ANY(sqlc.arg(pages)::text[]::uuid[]) AND a.task_id=t.id AND t.state<>'waiting' AND t.updated_at<=now()-interval '30 days'
 RETURNING a.task_id)
UPDATE platform.moderation_tasks SET search_text='',payload='{}' WHERE id IN (SELECT task_id FROM proposals);

-- name: WikiDiscardShells :exec
UPDATE core.wiki_pages p SET state='removed',creator_id=NULL,ai_hold=true,revision=revision+1,updated_at=now()
WHERE p.id=ANY(sqlc.arg(pages)::text[]::uuid[]) AND p.state='new'
 AND NOT EXISTS(SELECT FROM core.wiki_drafts d WHERE d.page_id=p.id)
 AND NOT EXISTS(SELECT FROM core.wiki_submissions a WHERE a.page_id=p.id);

-- name: WikiOrphanAssets :many
SELECT i.asset_id::text FROM core.wiki_images i WHERE i.page_id=ANY(sqlc.arg(pages)::text[]::uuid[])
 AND NOT EXISTS(SELECT FROM core.wiki_draft_images d WHERE d.asset_id=i.asset_id)
 AND NOT EXISTS(SELECT FROM core.wiki_submission_images s WHERE s.asset_id=i.asset_id)
 AND NOT EXISTS(SELECT FROM core.wiki_revision_images r WHERE r.asset_id=i.asset_id)
ORDER BY i.asset_id;

-- name: WikiRemoveOrphans :exec
DELETE FROM core.wiki_images WHERE asset_id=ANY(sqlc.arg(assets)::text[]::uuid[]);

-- name: WikiOrphanPages :many
SELECT DISTINCT i.page_id::text AS page_id FROM core.wiki_images i
 WHERE NOT EXISTS (SELECT FROM core.wiki_draft_images d WHERE d.asset_id=i.asset_id)
   AND NOT EXISTS (SELECT FROM core.wiki_submission_images s WHERE s.asset_id=i.asset_id)
   AND NOT EXISTS (SELECT FROM core.wiki_revision_images r WHERE r.asset_id=i.asset_id)
 ORDER BY page_id LIMIT 100;
