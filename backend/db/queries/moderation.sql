-- name: QueueTask :one
INSERT INTO platform.moderation_tasks(ticket_no,school_id,campus_id,module,content_kind,target_id,target_revision,
 reporter_id,category,reason,payload)
VALUES (sqlc.arg(ticket),sqlc.arg(sid)::text::uuid,nullif(sqlc.arg(campus)::text,'')::uuid,sqlc.arg(module),
 sqlc.arg(kind),sqlc.arg(target)::text::uuid,sqlc.arg(revision),nullif(sqlc.arg(reporter)::text,'')::uuid,
 sqlc.arg(category),sqlc.arg(reason),sqlc.arg(payload))
RETURNING id::text;

-- name: ModerationTask :one
SELECT (to_jsonb(t)-'reporter_id'-'decided_by'-'payload'||jsonb_build_object('school',s.slug,'campus',coalesce(c.slug,'')))::jsonb AS task,
 t.payload FROM platform.moderation_tasks t JOIN core.schools s ON s.id=t.school_id
 LEFT JOIN core.campuses c ON c.id=t.campus_id WHERE t.id=sqlc.arg(id)::text::uuid;

-- name: ModerationTasks :many
SELECT (to_jsonb(t)-'reporter_id'-'decided_by'-'payload'||jsonb_build_object('school',s.slug,'campus',coalesce(c.slug,'')))::jsonb
FROM platform.moderation_tasks t JOIN core.schools s ON s.id=t.school_id LEFT JOIN core.campuses c ON c.id=t.campus_id
WHERE (sqlc.arg(all_modules)::bool OR t.module = ANY(sqlc.arg(modules)::text[]))
 AND (sqlc.arg(school)::text='' OR s.slug=sqlc.arg(school))
 AND (sqlc.arg(campus)::text='' OR c.slug=sqlc.arg(campus))
 AND (sqlc.arg(state)::text='' OR t.state=sqlc.arg(state))
 AND (sqlc.arg(kind)::text='' OR t.content_kind=sqlc.arg(kind))
 AND (sqlc.arg(category)::text='' OR t.category=sqlc.arg(category))
 AND (sqlc.arg(keyword)::text='' OR strpos(lower(t.ticket_no || ' ' || t.reason),lower(sqlc.arg(keyword)))>0
      OR (t.module='reviews' AND EXISTS (SELECT FROM core.reviews r WHERE r.id=t.target_id AND r.school_id=t.school_id
       AND r.campus_id IS NOT DISTINCT FROM t.campus_id
       AND strpos(lower(r.short_code || ' ' || r.title || ' ' || r.body),lower(sqlc.arg(keyword)))>0)))
 AND (sqlc.arg(after_id)::text='' OR t.id>nullif(sqlc.arg(after_id),'')::uuid)
ORDER BY t.id LIMIT sqlc.arg(page_size);

-- name: ModerationSummary :many
SELECT t.category,count(*) FILTER(WHERE t.state='waiting') AS waiting,count(*) FILTER(WHERE t.state='decided') AS decided,
 count(*) FILTER(WHERE t.state='failed') AS failed
FROM platform.moderation_tasks t JOIN core.schools s ON s.id=t.school_id LEFT JOIN core.campuses c ON c.id=t.campus_id
WHERE (sqlc.arg(all_modules)::bool OR t.module = ANY(sqlc.arg(modules)::text[]))
 AND (sqlc.arg(school)::text='' OR s.slug=sqlc.arg(school))
 AND (sqlc.arg(campus)::text='' OR c.slug=sqlc.arg(campus))
GROUP BY t.category;

-- name: ReviewDecisions :many
-- Keep the history scoped to the original task even if the review moves.
SELECT d.id::text AS id, t.ticket_no, d.content_kind, d.target_revision, d.action,
 d.category, d.reason, d.created_at
FROM platform.moderation_tasks t JOIN platform.moderation_decisions d ON d.task_id=t.id
WHERE t.module='reviews' AND t.target_id=sqlc.arg(target)::text::uuid
 AND t.school_id=sqlc.arg(school)::text::uuid
 AND t.campus_id IS NOT DISTINCT FROM nullif(sqlc.arg(campus)::text,'')::uuid
 AND (sqlc.arg(before_id)::text='' OR d.id<nullif(sqlc.arg(before_id),'')::uuid)
ORDER BY d.id DESC LIMIT sqlc.arg(page_size);

-- name: CompleteTask :execrows
WITH done AS (
    UPDATE platform.moderation_tasks SET state='decided',revision=revision+1,updated_at=now(),decided_at=now(),
        decision_action=sqlc.arg(action),decision_reason=sqlc.arg(reason),decided_by=sqlc.arg(actor)::text::uuid
    WHERE id=sqlc.arg(id)::text::uuid AND state='waiting' AND revision=sqlc.arg(expected)
    RETURNING *
)
INSERT INTO platform.moderation_decisions(task_id,school_id,module,content_kind,target_id,target_revision,action,category,reason,actor_id)
SELECT id,school_id,module,content_kind,target_id,target_revision,decision_action,
 coalesce(nullif(sqlc.arg(category)::text,''),category),decision_reason,decided_by FROM done;

-- name: RetireReviewTasks :exec
UPDATE platform.moderation_tasks SET state='failed',updated_at=now(),revision=revision+1
WHERE module='reviews' AND target_id=sqlc.arg(target)::text::uuid AND state='waiting'
 AND content_kind<>'review_append' AND (sqlc.arg(keep_id)::text='' OR id<>nullif(sqlc.arg(keep_id),'')::uuid);
