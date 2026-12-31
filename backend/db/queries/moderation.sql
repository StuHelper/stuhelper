-- name: QueueTask :one
INSERT INTO platform.moderation_tasks(ticket_no,school_id,campus_id,module,group_id,content_kind,target_id,target_revision,
 reporter_id,category,reason,payload,search_text,appeal_decision_id)
VALUES (sqlc.arg(ticket),nullif(sqlc.arg(sid)::text,'')::uuid,nullif(sqlc.arg(campus)::text,'')::uuid,sqlc.arg(module),
 coalesce(nullif(sqlc.arg(group_id)::text,''),'*'),sqlc.arg(kind),sqlc.arg(target)::text::uuid,sqlc.arg(revision),nullif(sqlc.arg(reporter)::text,'')::uuid,
 sqlc.arg(category),sqlc.arg(reason),sqlc.arg(payload),sqlc.arg(search_text),
 nullif(sqlc.arg(appeal_decision_id)::text,'')::uuid)
RETURNING id::text;

-- name: ModerationTask :one
SELECT (to_jsonb(t)-'reporter_id'-'decided_by'-'payload'-'search_text'||jsonb_build_object(
 'school',coalesce(s.slug,'*'),
 'campus',CASE WHEN t.school_id IS NULL THEN '*' ELSE coalesce(c.slug,'') END
))::jsonb AS task,
 t.payload, coalesce(t.school_id::text,'')::text AS school_id,
 coalesce(original.actor_id::text,'')::text AS original_actor,
 coalesce(decision.id::text,'')::text AS decision_id
 FROM platform.moderation_tasks t
 LEFT JOIN platform.moderation_decisions original ON original.id=t.appeal_decision_id
 LEFT JOIN platform.moderation_decisions decision ON decision.task_id=t.id LEFT JOIN core.schools s ON s.id=t.school_id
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

-- name: CompleteTask :one
WITH done AS (
    UPDATE platform.moderation_tasks SET state='decided',revision=revision+1,updated_at=now(),decided_at=now(),
        decision_action=sqlc.arg(action),decision_reason=sqlc.arg(reason),decided_by=sqlc.arg(actor)::text::uuid
    WHERE id=sqlc.arg(id)::text::uuid AND state='waiting' AND revision=sqlc.arg(expected)
    RETURNING *
)
INSERT INTO platform.moderation_decisions(task_id,school_id,module,content_kind,target_id,target_revision,action,category,reason,actor_id,applied_revision,adverse)
SELECT id,school_id,module,content_kind,target_id,target_revision,decision_action,
 coalesce(nullif(sqlc.arg(category)::text,''),category),decision_reason,decided_by,
 sqlc.arg(applied_revision)::int,sqlc.arg(adverse)::bool FROM done RETURNING id::text;

-- name: DirectModerationDecision :one
INSERT INTO platform.moderation_decisions(school_id,module,content_kind,target_id,target_revision,action,
 category,reason,actor_id,applied_revision,adverse)
VALUES (sqlc.arg(sid)::text::uuid,sqlc.arg(module),sqlc.arg(kind),sqlc.arg(target)::text::uuid,
 sqlc.arg(revision),sqlc.arg(action),sqlc.arg(category),sqlc.arg(reason),sqlc.arg(actor)::text::uuid,
 sqlc.arg(applied_revision)::int,sqlc.arg(adverse))
RETURNING id::text;

-- The caller already holds the target lock. A flag or campus change may advance
-- its revision, but only a new adverse decision can grant a second appeal.
-- name: AppealDecision :one
SELECT id::text FROM platform.moderation_decisions
WHERE module=sqlc.arg(module) AND target_id=sqlc.arg(target)::text::uuid
  AND school_id=sqlc.arg(sid)::text::uuid AND adverse AND content_kind<>'review_append' AND applied_revision<=sqlc.arg(revision)::int
ORDER BY applied_revision DESC,id DESC LIMIT 1;

-- name: LockOwnedAppeal :one
SELECT t.state,coalesce(s.slug,'')::text AS school FROM platform.moderation_tasks t
LEFT JOIN core.schools s ON s.id=t.school_id
WHERE t.id=sqlc.arg(id)::text::uuid AND t.reporter_id=sqlc.arg(uid)::text::uuid
 AND t.appeal_decision_id IS NOT NULL FOR UPDATE OF t;

-- name: AddAppealMessage :one
WITH touched AS (
 UPDATE platform.moderation_tasks SET revision=revision+1,updated_at=now()
 WHERE id=sqlc.arg(task)::text::uuid AND state='waiting' AND appeal_decision_id IS NOT NULL
 RETURNING id
)
INSERT INTO platform.moderation_appeal_messages(task_id,body)
SELECT id,sqlc.arg(body)::text FROM touched RETURNING id::text;

-- name: AppealMessages :many
SELECT id::text,body,created_at FROM platform.moderation_appeal_messages
WHERE task_id=sqlc.arg(task)::text::uuid ORDER BY id;

-- name: ContentPolicy :many
-- One snapshot for the effective rule and all applicable terms. Terms can only
-- strengthen the outcome, including terms inherited from the global scope.
SELECT * FROM (
 SELECT r.id::text AS id, coalesce(r.school_slug,'*')::text AS school, r.content_kind, r.action,
        ''::text AS term, ''::text AS match_mode,r.revision
 FROM platform.moderation_rules r
 WHERE (r.school_slug IS NULL OR r.school_slug=sqlc.arg(school)::text)
   AND r.content_kind IN ('*',sqlc.arg(kind)::text)
 UNION ALL
 SELECT t.id::text, coalesce(t.school_slug,'*')::text, t.content_kind, t.action,t.term,t.match_mode,t.revision
 FROM platform.moderation_terms t
 WHERE (t.school_slug IS NULL OR t.school_slug=sqlc.arg(school)::text)
   AND t.content_kind IN ('*',sqlc.arg(kind)::text)
) AS entries
ORDER BY (school='*'),(content_kind='*'),id;

-- name: ListModerationRules :many
SELECT id::text AS id,coalesce(school_slug,'*')::text AS school,content_kind,action,revision FROM platform.moderation_rules
WHERE school_slug IS NOT DISTINCT FROM nullif(sqlc.arg(school)::text,'*') ORDER BY content_kind,id;

-- name: LockModerationRule :one
SELECT id::text AS id,coalesce(school_slug,'*')::text AS school,content_kind,action,revision FROM platform.moderation_rules
WHERE id=sqlc.arg(id)::text::uuid AND school_slug IS NOT DISTINCT FROM nullif(sqlc.arg(school)::text,'*') FOR UPDATE;

-- name: CreateModerationRule :one
INSERT INTO platform.moderation_rules(school_slug,content_kind,action)
VALUES (nullif(sqlc.arg(school)::text,'*'),sqlc.arg(kind),sqlc.arg(action))
RETURNING id::text AS id,coalesce(school_slug,'*')::text AS school,content_kind,action,revision;

-- name: UpdateModerationRule :one
UPDATE platform.moderation_rules SET action=sqlc.arg(action),content_kind=sqlc.arg(kind),revision=revision+1
WHERE id=sqlc.arg(id)::text::uuid AND school_slug IS NOT DISTINCT FROM nullif(sqlc.arg(school)::text,'*')
 AND revision=sqlc.arg(expected)
RETURNING id::text AS id,coalesce(school_slug,'*')::text AS school,content_kind,action,revision;

-- name: DeleteModerationRule :execrows
DELETE FROM platform.moderation_rules WHERE id=sqlc.arg(id)::text::uuid AND school_slug IS NOT DISTINCT FROM nullif(sqlc.arg(school)::text,'*')
 AND revision=sqlc.arg(expected);

-- name: ListModerationTerms :many
SELECT id::text AS id,coalesce(school_slug,'*')::text AS school,content_kind,action,revision,term,match_mode FROM platform.moderation_terms
WHERE school_slug IS NOT DISTINCT FROM nullif(sqlc.arg(school)::text,'*') ORDER BY content_kind,id;

-- name: LockModerationTerm :one
SELECT id::text AS id,coalesce(school_slug,'*')::text AS school,content_kind,action,revision,term,match_mode FROM platform.moderation_terms
WHERE id=sqlc.arg(id)::text::uuid AND school_slug IS NOT DISTINCT FROM nullif(sqlc.arg(school)::text,'*') FOR UPDATE;

-- name: CreateModerationTerm :one
INSERT INTO platform.moderation_terms(school_slug,content_kind,action,term,match_mode)
VALUES (nullif(sqlc.arg(school)::text,'*'),sqlc.arg(kind),sqlc.arg(action),sqlc.arg(term),sqlc.arg(match_mode))
RETURNING id::text AS id,coalesce(school_slug,'*')::text AS school,content_kind,action,revision,term,match_mode;

-- name: UpdateModerationTerm :one
UPDATE platform.moderation_terms SET action=sqlc.arg(action),content_kind=sqlc.arg(kind),revision=revision+1,term=sqlc.arg(term),match_mode=sqlc.arg(match_mode)
WHERE id=sqlc.arg(id)::text::uuid AND school_slug IS NOT DISTINCT FROM nullif(sqlc.arg(school)::text,'*')
 AND revision=sqlc.arg(expected)
RETURNING id::text AS id,coalesce(school_slug,'*')::text AS school,content_kind,action,revision,term,match_mode;

-- name: DeleteModerationTerm :execrows
DELETE FROM platform.moderation_terms WHERE id=sqlc.arg(id)::text::uuid AND school_slug IS NOT DISTINCT FROM nullif(sqlc.arg(school)::text,'*')
 AND revision=sqlc.arg(expected);

-- name: OwnDecisionUnderAppeal :one
SELECT EXISTS (
 SELECT FROM platform.moderation_tasks t
 JOIN platform.moderation_decisions d ON d.id=t.appeal_decision_id
 WHERE t.module=sqlc.arg(module)::text AND t.target_id=sqlc.arg(target)::text::uuid
   AND t.state='waiting' AND d.actor_id=sqlc.arg(actor)::text::uuid
)::bool;
