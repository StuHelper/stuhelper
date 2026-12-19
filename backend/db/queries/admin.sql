-- name: Audit :many
SELECT * FROM platform.audit_logs
WHERE (sqlc.narg(until)::timestamptz IS NULL OR
       (created_at,id) < (sqlc.narg(until)::timestamptz,sqlc.arg(last_id)::uuid))
AND (sqlc.arg(school)::text='*' OR school=sqlc.arg(school))
AND (sqlc.arg(campus)::text='*' OR campus=sqlc.arg(campus))
AND (sqlc.arg(module)::text='*' OR module=sqlc.arg(module))
AND (sqlc.arg(group_id)::text='*' OR group_id=sqlc.arg(group_id))
ORDER BY created_at DESC, id DESC LIMIT $1;

-- name: Settings :many
SELECT scope_school,key,value,revision FROM platform.policies
WHERE scope_school='' OR scope_school=$1 ORDER BY scope_school;

-- name: SeedPermissions :exec
WITH system_role AS (
    INSERT INTO platform.roles(code,is_system) VALUES ('super_admin',true)
    ON CONFLICT(code) DO UPDATE SET is_system=true RETURNING id
), removed AS (
    DELETE FROM platform.role_permissions rp
    USING system_role sr
    WHERE rp.role_id=sr.id AND NOT (rp.permission=ANY(sqlc.arg(permissions)::text[]))
)
INSERT INTO platform.role_permissions(role_id,permission)
SELECT id,unnest(sqlc.arg(permissions)::text[]) FROM system_role ON CONFLICT DO NOTHING;

-- name: Grants :many
SELECT r.code, r.is_system, p.permission, b.school, b.campus, b.module, b.group_id
FROM platform.role_bindings b JOIN platform.roles r ON r.id=b.role_id
JOIN platform.role_permissions p ON p.role_id=r.id
WHERE b.user_id=sqlc.arg(uid)::text::uuid
ORDER BY p.permission,b.school,b.campus,b.module,b.group_id;

-- name: Bindings :many
SELECT b.id::text AS id, b.user_id::text AS user_id, u.username, u.display_name,
    b.role_id::text AS role_id, r.code AS role_code, r.is_system AS role_is_system,
    ARRAY(SELECT p.permission FROM platform.role_permissions p WHERE p.role_id=r.id ORDER BY p.permission)::text[] AS role_permissions,
    b.school, b.campus, b.module, b.group_id
FROM platform.role_bindings b
JOIN identity.users u ON u.id=b.user_id
JOIN platform.roles r ON r.id=b.role_id
WHERE (sqlc.arg(school)::text='*' OR b.school=sqlc.arg(school))
AND (sqlc.arg(campus)::text='*' OR b.campus=sqlc.arg(campus))
AND (sqlc.arg(module)::text='*' OR b.module=sqlc.arg(module))
AND (sqlc.arg(group_id)::text='*' OR b.group_id=sqlc.arg(group_id))
ORDER BY b.id;

-- name: Roles :many
SELECT r.id::text AS id, r.code, r.is_system, array_agg(p.permission ORDER BY p.permission)::text[] AS permissions
FROM platform.roles r JOIN platform.role_permissions p ON p.role_id=r.id
GROUP BY r.id ORDER BY r.code;
