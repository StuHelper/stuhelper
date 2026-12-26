-- name: QueueTask :one
INSERT INTO platform.moderation_tasks(ticket_no,school_id,campus_id,module,group_id,content_kind,target_id,target_revision,
 reporter_id,category,reason,payload,search_text)
VALUES (sqlc.arg(ticket),nullif(sqlc.arg(sid)::text,'')::uuid,nullif(sqlc.arg(campus)::text,'')::uuid,sqlc.arg(module),
 coalesce(nullif(sqlc.arg(group_id)::text,''),'*'),sqlc.arg(kind),sqlc.arg(target)::text::uuid,sqlc.arg(revision),nullif(sqlc.arg(reporter)::text,'')::uuid,
 sqlc.arg(category),sqlc.arg(reason),sqlc.arg(payload),sqlc.arg(search_text))
RETURNING id::text;

-- name: ModerationTask :one
SELECT (to_jsonb(t)-'reporter_id'-'decided_by'-'payload'-'search_text'||jsonb_build_object(
 'school',coalesce(s.slug,'*'),
 'campus',CASE WHEN t.school_id IS NULL THEN '*' ELSE coalesce(c.slug,'') END
))::jsonb AS task,
 t.payload FROM platform.moderation_tasks t LEFT JOIN core.schools s ON s.id=t.school_id
 LEFT JOIN core.campuses c ON c.id=t.campus_id WHERE t.id=sqlc.arg(id)::text::uuid;

-- name: ModerationTasks :many
SELECT (to_jsonb(t)-'reporter_id'-'decided_by'-'payload'-'search_text'||jsonb_build_object(
 'school',coalesce(s.slug,'*'),
 'campus',CASE WHEN t.school_id IS NULL THEN '*' ELSE coalesce(c.slug,'') END
))::jsonb
FROM platform.moderation_tasks t LEFT JOIN core.schools s ON s.id=t.school_id LEFT JOIN core.campuses c ON c.id=t.campus_id
WHERE EXISTS (
    SELECT FROM platform.role_bindings b
    JOIN platform.role_permissions rp ON rp.role_id = b.role_id
    JOIN identity.users u ON u.id = b.user_id AND u.status = 'active'
      AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now())
    WHERE b.user_id = sqlc.arg(actor_id)::text::uuid AND rp.permission = 'moderation.decide'
      AND (b.module = '*' OR b.module = t.module)
      AND (b.school = '*' OR b.school = s.slug)
      AND (b.campus = '*' OR b.campus = c.slug)
      AND (b.group_id = '*' OR b.group_id = t.group_id)
  )
 AND (sqlc.arg(group_id)::text IN ('','*') OR t.group_id=sqlc.arg(group_id))
 AND (sqlc.arg(all_modules)::bool OR t.module = ANY(sqlc.arg(modules)::text[]))
 AND (sqlc.arg(school)::text='' OR s.slug=sqlc.arg(school))
 AND (sqlc.arg(campus)::text='' OR c.slug=sqlc.arg(campus))
 AND (sqlc.arg(state)::text='' OR t.state=sqlc.arg(state))
 AND (sqlc.arg(kind)::text='' OR t.content_kind=sqlc.arg(kind))
 AND (sqlc.arg(category)::text='' OR t.category=sqlc.arg(category))
 AND (sqlc.arg(keyword)::text='' OR strpos(lower(t.ticket_no || ' ' || t.reason),lower(sqlc.arg(keyword)))>0
      OR strpos(lower(t.search_text),lower(sqlc.arg(keyword)))>0)
 AND (sqlc.arg(target_id)::text='' OR t.target_id=nullif(sqlc.arg(target_id),'')::uuid)
 AND (sqlc.arg(after_id)::text='' OR t.id>nullif(sqlc.arg(after_id),'')::uuid)
ORDER BY t.id LIMIT sqlc.arg(page_size);

-- name: ModerationSummary :many
SELECT t.category,count(*) FILTER(WHERE t.state='waiting') AS waiting,count(*) FILTER(WHERE t.state='decided') AS decided,
 count(*) FILTER(WHERE t.state='failed') AS failed
FROM platform.moderation_tasks t LEFT JOIN core.schools s ON s.id=t.school_id LEFT JOIN core.campuses c ON c.id=t.campus_id
WHERE EXISTS (
    SELECT FROM platform.role_bindings b
    JOIN platform.role_permissions rp ON rp.role_id = b.role_id
    JOIN identity.users u ON u.id = b.user_id AND u.status = 'active'
      AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now())
    WHERE b.user_id = sqlc.arg(actor_id)::text::uuid AND rp.permission = 'moderation.decide'
      AND (b.module = '*' OR b.module = t.module)
      AND (b.school = '*' OR b.school = s.slug)
      AND (b.campus = '*' OR b.campus = c.slug)
      AND (b.group_id = '*' OR b.group_id = t.group_id)
  )
 AND (sqlc.arg(group_id)::text IN ('','*') OR t.group_id=sqlc.arg(group_id))
 AND (sqlc.arg(all_modules)::bool OR t.module = ANY(sqlc.arg(modules)::text[]))
 AND (sqlc.arg(school)::text='' OR s.slug=sqlc.arg(school))
 AND (sqlc.arg(campus)::text='' OR c.slug=sqlc.arg(campus))
GROUP BY t.category;

-- name: LockModerationTasks :exec
SELECT id FROM platform.moderation_tasks
WHERE id=ANY(sqlc.arg(ids)::text[]::uuid[]) AND state='waiting'
ORDER BY module,target_id,id FOR UPDATE;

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
