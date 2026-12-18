-- name: AuditFirst :many
SELECT * FROM platform.audit_logs
ORDER BY created_at DESC, id DESC LIMIT $1;

-- name: AuditAfter :many
SELECT * FROM platform.audit_logs
WHERE (created_at,id) < (sqlc.arg(until)::timestamptz,sqlc.arg(last_id)::uuid)
ORDER BY created_at DESC, id DESC LIMIT $1;

-- name: Settings :many
SELECT scope_school,key,value,revision FROM platform.policies
WHERE scope_school='' OR scope_school=$1 ORDER BY scope_school;
