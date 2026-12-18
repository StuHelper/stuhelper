-- name: Audit :many
SELECT id::text AS event_id, actor_id::text AS actor, action, target_id, reason,
       before_value, after_value, created_at
FROM platform.audit_logs
WHERE (created_at,id) < (sqlc.arg(until)::timestamptz,sqlc.arg(last_id)::uuid)
ORDER BY created_at DESC, id DESC LIMIT $1;

-- name: Settings :many
SELECT scope_school,key,value,revision FROM platform.policies
WHERE scope_school='' OR scope_school=$1 ORDER BY scope_school;
