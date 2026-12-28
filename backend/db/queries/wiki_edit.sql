-- name: WikiActiveSection :one
SELECT EXISTS (SELECT FROM core.wiki_sections w JOIN core.schools s ON s.id=w.school_id
 WHERE s.slug=sqlc.arg(school) AND w.id=sqlc.arg(section)::text::uuid AND w.status='active');

-- name: WikiPublishedRevisions :many
SELECT jsonb_build_object('id',v.id,'version_no',v.version_no,'title',v.title,'slug',v.slug,'summary',v.summary,
 'added_lines',v.added_lines,'removed_lines',v.removed_lines,'origin',v.origin,'rollback_of',r.rollback_of,
 'published_at',v.published_at,'checked',x.checked_at IS NOT NULL,
 'author',CASE WHEN u.id IS NOT NULL AND u.status<>'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>clock_timestamp())
 THEN jsonb_build_object('username',u.username,'display_name',u.display_name) END)::jsonb AS meta,
 CASE WHEN sqlc.arg(with_body)::boolean THEN v.markdown ELSE '' END::text AS markdown
FROM core.visible_wiki_revisions v JOIN core.wiki_revisions r ON r.id=v.id
JOIN core.wiki_controls x ON x.revision_id=v.id
LEFT JOIN core.wiki_credits a ON a.revision_id=v.id LEFT JOIN identity.users u ON u.id=a.author_id
WHERE v.school_slug=sqlc.arg(school) AND v.short_code=sqlc.arg(code)
 AND (sqlc.arg(revision)::text='' OR v.id=nullif(sqlc.arg(revision),'')::uuid)
 AND (sqlc.arg(before_version)::int<0 OR v.version_no<sqlc.arg(before_version))
ORDER BY v.version_no DESC LIMIT sqlc.arg(page_size)::int;

-- name: WikiCreatePage :one
INSERT INTO core.wiki_pages(school_id,section_id,campus_id,parent_id,short_code,creator_id)
VALUES (sqlc.arg(school)::text::uuid,sqlc.arg(section)::text::uuid,nullif(sqlc.arg(campus)::text,'')::uuid,
 nullif(sqlc.arg(parent)::text,'')::uuid,sqlc.arg(code),sqlc.arg(uid)::text::uuid)
RETURNING id::text;

-- name: WikiDraftCount :one
SELECT count(*) FROM core.wiki_drafts WHERE owner_id=sqlc.arg(uid)::text::uuid AND expires_at>now();

-- name: WikiDraft :one
SELECT (to_jsonb(d)-'owner_id'||jsonb_build_object('short_code',p.short_code,'page_revision',p.revision,
 'images',(SELECT jsonb_agg(jsonb_build_object('asset_id',i.asset_id,'width',i.width,'height',i.height,
          'filename',a.filename,'mime_type',a.mime_type,'size_bytes',a.size_bytes) ORDER BY i.asset_id)
  FROM core.wiki_draft_images di JOIN core.wiki_images i USING(page_id,asset_id)
  JOIN core.media_assets a ON a.id=i.asset_id AND a.state='active' AND a.target_id=i.page_id
   AND a.purpose='wiki_image' AND a.module='wiki' AND a.school_id=p.school_id
  JOIN core.media_blobs b ON b.id=a.blob_id AND b.state='ready' AND b.sha256=a.sha256
  WHERE di.draft_id=d.id AND (NOT EXISTS(SELECT FROM core.wiki_revision_images r WHERE r.asset_id=i.asset_id)
    OR EXISTS(SELECT FROM core.wiki_revision_images r JOIN core.visible_wiki_revisions v ON v.id=r.revision_id WHERE r.asset_id=i.asset_id)))))::jsonb
FROM core.wiki_drafts d JOIN core.wiki_pages p ON p.id=d.page_id JOIN core.schools s ON s.id=p.school_id
WHERE d.owner_id=sqlc.arg(uid)::text::uuid AND s.slug=sqlc.arg(school) AND d.expires_at>clock_timestamp()
 AND (sqlc.arg(id)::text='' OR d.id=nullif(sqlc.arg(id),'')::uuid)
 AND (sqlc.arg(page)::text='' OR p.id=nullif(sqlc.arg(page),'')::uuid);

-- name: WikiInsertDraft :one
INSERT INTO core.wiki_drafts(page_id,owner_id,base_revision_id,title,slug,markdown,summary,expires_at)
VALUES (sqlc.arg(page)::text::uuid,sqlc.arg(uid)::text::uuid,nullif(sqlc.arg(base)::text,'')::uuid,
 sqlc.arg(title),sqlc.arg(slug),sqlc.arg(markdown),sqlc.arg(summary),now()+interval '30 days')
RETURNING id::text;

-- name: WikiSaveDraft :execrows
UPDATE core.wiki_drafts SET base_revision_id=coalesce(nullif(sqlc.arg(rebase)::text,'')::uuid,base_revision_id),title=sqlc.arg(title),slug=sqlc.arg(slug),markdown=sqlc.arg(markdown),summary=sqlc.arg(summary),
 revision=revision+1,updated_at=now(),expires_at=now()+interval '30 days'
WHERE id=sqlc.arg(id)::text::uuid AND owner_id=sqlc.arg(uid)::text::uuid AND revision=sqlc.arg(expected) AND expires_at>clock_timestamp();

-- name: WikiDeleteDraft :execrows
DELETE FROM core.wiki_drafts WHERE id=sqlc.arg(id)::text::uuid AND owner_id=sqlc.arg(uid)::text::uuid AND revision=sqlc.arg(expected);

-- name: WikiPruneDraft :execrows
DELETE FROM core.wiki_drafts WHERE page_id=sqlc.arg(page)::text::uuid AND owner_id=sqlc.arg(uid)::text::uuid AND expires_at<=clock_timestamp();

-- name: WikiDetachDraftImages :execrows
DELETE FROM core.wiki_draft_images WHERE draft_id=sqlc.arg(id)::text::uuid
 AND NOT (asset_id=ANY(coalesce(sqlc.arg(assets)::text[]::uuid[], '{}')));

-- name: WikiAttachDraftImages :exec
INSERT INTO core.wiki_draft_images(page_id,draft_id,asset_id)
SELECT sqlc.arg(page)::text::uuid,sqlc.arg(id)::text::uuid,unnest(sqlc.arg(assets)::text[]::uuid[])
ON CONFLICT DO NOTHING;

-- name: WikiPendingCounts :one
SELECT count(*) AS total,count(*) FILTER(WHERE a.page_id=sqlc.arg(page)::text::uuid) AS on_page
FROM core.wiki_submissions a JOIN platform.moderation_tasks t ON t.id=a.task_id AND t.state='waiting'
WHERE a.author_id=sqlc.arg(uid)::text::uuid AND t.school_id=sqlc.arg(school)::text::uuid;

-- name: WikiInsertSubmission :one
INSERT INTO core.wiki_submissions(task_id,page_id,author_id,base_revision_id,title,slug,markdown,summary,content_hash)
VALUES(sqlc.arg(task)::text::uuid,sqlc.arg(page)::text::uuid,sqlc.arg(uid)::text::uuid,nullif(sqlc.arg(base)::text,'')::uuid,
 sqlc.arg(title),sqlc.arg(slug),sqlc.arg(markdown),sqlc.arg(summary),sqlc.arg(hash))
RETURNING id::text;

-- name: WikiAttachSubmissionImages :exec
INSERT INTO core.wiki_submission_images(page_id,submission_id,asset_id)
SELECT sqlc.arg(page)::text::uuid,sqlc.arg(id)::text::uuid,unnest(sqlc.arg(assets)::text[]::uuid[]);

-- name: WikiSubmission :one
SELECT (to_jsonb(a)-'author_id'-'content_hash'||jsonb_build_object('state',t.state,'decision_action',t.decision_action,
 'short_code',p.short_code,'page_revision',t.target_revision,'ticket_no',t.ticket_no))::jsonb
FROM core.wiki_submissions a JOIN platform.moderation_tasks t ON t.id=a.task_id
JOIN core.wiki_pages p ON p.id=a.page_id JOIN core.schools s ON s.id=p.school_id
WHERE a.author_id=sqlc.arg(uid)::text::uuid AND s.slug=sqlc.arg(school)
 AND (t.state='waiting' OR t.updated_at>now()-interval '30 days')
 AND (a.id=nullif(sqlc.arg(id)::text,'')::uuid OR (t.state='waiting' AND a.page_id=nullif(sqlc.arg(page)::text,'')::uuid));

-- name: WikiWithdraw :execrows
UPDATE platform.moderation_tasks SET state='failed',decision_action='withdrawn',revision=revision+1,updated_at=now(),decided_at=now(),
 search_text='',payload='{}',reason=''
WHERE id=sqlc.arg(task)::text::uuid AND state='waiting' AND module='wiki' AND content_kind='wiki_submit';

-- name: WikiDetachSubmissionImages :execrows
DELETE FROM core.wiki_submission_images WHERE submission_id=sqlc.arg(id)::text::uuid;

-- name: WikiMyReports :many
SELECT jsonb_build_object('id',t.id,'ticket_no',t.ticket_no,'state',t.state,'category',t.category,'created_at',t.created_at,
 'decision_action',t.decision_action,'revision_id',r.id,'short_code',r.short_code,'title',r.title)::jsonb
FROM platform.moderation_tasks t JOIN core.schools s ON s.id=t.school_id
LEFT JOIN core.visible_wiki_revisions r ON r.page_id=t.target_id AND r.id::text=t.payload->>'revision_id'
WHERE t.module='wiki' AND t.content_kind='wiki_report' AND t.reporter_id=sqlc.arg(uid)::text::uuid
 AND s.slug=sqlc.arg(school) AND (sqlc.arg(before_id)::text='' OR t.id<nullif(sqlc.arg(before_id),'')::uuid)
ORDER BY t.id DESC LIMIT sqlc.arg(page_size)::int;

-- name: WikiAvailableImages :many
-- Once published, an asset needs a visible revision even for its original author.
SELECT a.id::text AS asset_id,a.state,a.filename,a.mime_type,a.size_bytes,
 coalesce(i.width,a.staged_width,0)::int AS width,coalesce(i.height,a.staged_height,0)::int AS height
FROM core.media_assets a JOIN core.media_blobs b ON b.id=a.blob_id AND b.state='ready'
LEFT JOIN core.wiki_images i ON i.asset_id=a.id
JOIN core.schools s ON s.id=a.school_id AND s.slug=sqlc.arg(school)
WHERE a.id=ANY(sqlc.arg(assets)::text[]::uuid[]) AND a.purpose='wiki_image'
 AND a.mime_type IN ('image/png','image/jpeg') AND a.size_bytes BETWEEN 1 AND 20971520
 AND ((a.state='staging' AND a.owner_id=sqlc.arg(uid)::text::uuid)
 OR (a.state='active' AND a.module='wiki' AND a.target_id=nullif(sqlc.arg(page)::text,'')::uuid AND (
  EXISTS(SELECT FROM core.wiki_revision_images i JOIN core.visible_wiki_revisions r ON r.id=i.revision_id WHERE i.asset_id=a.id)
  OR (NOT EXISTS(SELECT FROM core.wiki_revision_images i WHERE i.asset_id=a.id) AND (
   EXISTS(SELECT FROM core.wiki_draft_images i JOIN core.wiki_drafts d ON d.id=i.draft_id
    WHERE i.asset_id=a.id AND d.owner_id=sqlc.arg(uid)::text::uuid AND d.expires_at>now())
   OR EXISTS(SELECT FROM core.wiki_submission_images i JOIN core.wiki_submissions v ON v.id=i.submission_id JOIN platform.moderation_tasks t ON t.id=v.task_id
    WHERE i.asset_id=a.id AND v.author_id=sqlc.arg(uid)::text::uuid AND (t.state='waiting' OR t.updated_at>now()-interval '30 days'))
  ))
 )))
ORDER BY a.id;

-- name: WikiRetainedRevisionImage :one
-- Only an editor who already has the reference may get an input error for a
-- hidden page. This check never authorizes a read or a write.
SELECT EXISTS (
 SELECT FROM core.wiki_draft_images i JOIN core.wiki_drafts d ON d.id=i.draft_id
 WHERE i.page_id=sqlc.arg(page)::text::uuid AND d.owner_id=sqlc.arg(uid)::text::uuid AND d.expires_at>now()
  AND (i.asset_id=ANY(sqlc.arg(assets)::text[]::uuid[]) OR i.draft_id=nullif(sqlc.arg(draft)::text,'')::uuid)
  AND EXISTS(SELECT FROM core.wiki_revision_images r WHERE r.asset_id=i.asset_id)
 UNION ALL
 SELECT FROM core.wiki_submission_images i JOIN core.wiki_submissions v ON v.id=i.submission_id
 JOIN platform.moderation_tasks t ON t.id=v.task_id
 WHERE i.page_id=sqlc.arg(page)::text::uuid AND v.author_id=sqlc.arg(uid)::text::uuid
  AND (t.state='waiting' OR t.updated_at>now()-interval '30 days') AND i.asset_id=ANY(sqlc.arg(assets)::text[]::uuid[])
  AND EXISTS(SELECT FROM core.wiki_revision_images r WHERE r.asset_id=i.asset_id)
);

-- name: WikiActivateImages :execrows
WITH ready AS MATERIALIZED (
 SELECT id,staged_width,staged_height FROM core.media_assets WHERE id=ANY(sqlc.arg(assets)::text[]::uuid[]) AND owner_id=sqlc.arg(uid)::text::uuid
 AND school_id=sqlc.arg(school)::text::uuid AND purpose='wiki_image' AND state='staging' ORDER BY id FOR UPDATE
), activated AS (
 UPDATE core.media_assets a SET state='active',module='wiki',target_id=sqlc.arg(page)::text::uuid,updated_at=now(),
 staged_width=NULL,staged_height=NULL
 FROM ready r WHERE r.id=a.id RETURNING a.id,a.target_id,r.staged_width,r.staged_height)
INSERT INTO core.wiki_images(page_id,asset_id,width,height)
SELECT target_id,id,staged_width,staged_height FROM activated ORDER BY id;

-- name: WikiPrivateImages :many
-- A draft preview can include unsaved references from the same page. Once
-- published, an image always needs a visible revision, even if saved locally.
SELECT a.id::text AS asset_id,a.filename,a.mime_type,a.size_bytes,a.blob_id::text AS blob_id,
 coalesce(i.width,0)::int AS width,coalesce(i.height,0)::int AS height
FROM core.media_assets a JOIN core.media_blobs b ON b.id=a.blob_id AND b.state='ready' AND b.sha256=a.sha256
JOIN core.wiki_images i ON i.asset_id=a.id AND i.page_id=a.target_id
JOIN core.wiki_pages p ON p.id=i.page_id AND p.school_id=a.school_id
JOIN core.schools s ON s.id=p.school_id
WHERE s.slug=sqlc.arg(school) AND a.purpose='wiki_image' AND a.module='wiki' AND a.state='active'
 AND (sqlc.arg(asset)::text='' OR a.id=nullif(sqlc.arg(asset),'')::uuid)
 AND ((
  (NOT EXISTS(SELECT FROM core.wiki_revision_images ri WHERE ri.asset_id=a.id)
   OR EXISTS(SELECT FROM core.wiki_revision_images ri JOIN core.visible_wiki_revisions r ON r.id=ri.revision_id
    WHERE ri.asset_id=a.id AND r.page_id=i.page_id))
  AND (
   EXISTS(SELECT FROM core.wiki_drafts w
    WHERE w.id=nullif(sqlc.arg(draft)::text,'')::uuid AND w.owner_id=nullif(sqlc.arg(uid)::text,'')::uuid
     AND w.expires_at>now() AND w.page_id=i.page_id AND (
      EXISTS(SELECT FROM core.wiki_draft_images d WHERE d.draft_id=w.id AND d.asset_id=a.id)
      OR EXISTS(SELECT FROM core.wiki_revision_images ri WHERE ri.page_id=w.page_id AND ri.asset_id=a.id)))
   OR EXISTS(SELECT FROM core.wiki_submission_images j JOIN core.wiki_submissions v ON v.id=j.submission_id JOIN platform.moderation_tasks t ON t.id=v.task_id
    WHERE j.asset_id=a.id AND v.id=nullif(sqlc.arg(submission)::text,'')::uuid AND v.author_id=nullif(sqlc.arg(uid)::text,'')::uuid
    AND (t.state='waiting' OR t.updated_at>now()-interval '30 days'))
  )
 ) OR EXISTS(SELECT FROM core.wiki_submission_images j JOIN core.wiki_submissions v ON v.id=j.submission_id JOIN platform.moderation_tasks t ON t.id=v.task_id
  WHERE j.asset_id=a.id AND t.id=nullif(sqlc.arg(task)::text,'')::uuid AND t.state='waiting'
  AND t.module='wiki' AND t.content_kind='wiki_submit' AND t.target_id=p.id AND t.school_id=p.school_id AND t.campus_id IS NOT DISTINCT FROM p.campus_id
  AND t.group_id='wiki.'||p.section_id::text AND p.state IN ('new','published')))
ORDER BY a.id;

-- name: WikiMyWork :many
-- Use only the author's own titles. Keep every live draft and pending proposal,
-- then the most recent retained decisions.
WITH mine AS (
 SELECT p.short_code,d.id AS draft_id,NULL::uuid AS submission_id,'' AS decision_action,0 AS priority,d.updated_at,d.revision AS draft_revision,d.title
 FROM core.wiki_drafts d JOIN core.wiki_pages p ON p.id=d.page_id JOIN core.schools s ON s.id=p.school_id
 WHERE d.owner_id=sqlc.arg(uid)::text::uuid AND s.slug=sqlc.arg(school) AND d.expires_at>now()
 UNION ALL
 SELECT p.short_code,NULL,a.id,coalesce(t.decision_action,''),CASE WHEN t.state='waiting' THEN 1 ELSE 2 END,t.updated_at,NULL,a.title
 FROM core.wiki_submissions a JOIN platform.moderation_tasks t ON t.id=a.task_id
 JOIN core.wiki_pages p ON p.id=a.page_id JOIN core.schools s ON s.id=p.school_id
 WHERE a.author_id=sqlc.arg(uid)::text::uuid AND s.slug=sqlc.arg(school)
 AND (t.state='waiting' OR t.updated_at>now()-interval '30 days')
)
SELECT jsonb_build_object('short_code',short_code,'draft_id',draft_id,'submission_id',submission_id,'decision_action',decision_action,
 'draft_revision',draft_revision,'title',title,'updated_at',updated_at)::jsonb
FROM mine ORDER BY priority,updated_at DESC,short_code LIMIT 120;
