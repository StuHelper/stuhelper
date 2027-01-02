-- name: Audit :many
SELECT * FROM platform.audit_logs
WHERE (sqlc.narg(cursor_time)::timestamptz IS NULL OR
       (created_at,id) < (sqlc.narg(cursor_time)::timestamptz,sqlc.arg(last_id)::uuid))
AND (sqlc.arg(school)::text='*' OR school=sqlc.arg(school))
AND (sqlc.arg(campus)::text='*' OR campus=sqlc.arg(campus))
AND (sqlc.arg(module)::text='*' OR module=sqlc.arg(module))
AND (sqlc.arg(group_id)::text='*' OR group_id=sqlc.arg(group_id))
AND (sqlc.arg(actor)::text='' OR actor_id=nullif(sqlc.arg(actor),'')::uuid)
AND (sqlc.arg(action)::text='' OR action=sqlc.arg(action))
AND (sqlc.arg(target_type)::text='' OR target_type=sqlc.arg(target_type))
AND (sqlc.arg(target_id)::text='' OR target_id=sqlc.arg(target_id))
AND (sqlc.narg(from_time)::timestamptz IS NULL OR created_at>=sqlc.narg(from_time))
AND (sqlc.narg(until_time)::timestamptz IS NULL OR created_at<sqlc.narg(until_time))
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
SELECT r.id::text AS id, r.code, r.is_system, r.revision, array_agg(p.permission ORDER BY p.permission)::text[] AS permissions
FROM platform.roles r JOIN platform.role_permissions p ON p.role_id=r.id
GROUP BY r.id ORDER BY r.code;

-- name: LockRole :one
SELECT id::text,code,is_system,revision FROM platform.roles WHERE id=sqlc.arg(id)::text::uuid FOR UPDATE;

-- name: RolePermissions :one
SELECT ARRAY(SELECT permission FROM platform.role_permissions WHERE role_id=sqlc.arg(id)::text::uuid ORDER BY permission)::text[];

-- name: CreateRole :one
INSERT INTO platform.roles(code) VALUES (sqlc.arg(code)::text) RETURNING id::text, revision;

-- name: UpdateRole :one
UPDATE platform.roles SET code=sqlc.arg(code)::text, revision=revision+1, updated_at=now()
WHERE id=sqlc.arg(id)::text::uuid RETURNING revision;

-- name: DeleteRolePermissions :exec
DELETE FROM platform.role_permissions WHERE role_id=sqlc.arg(id)::text::uuid;

-- name: AddRolePermissions :exec
INSERT INTO platform.role_permissions(role_id,permission) SELECT sqlc.arg(role_id)::text::uuid,unnest(sqlc.arg(permissions)::text[]);

-- name: DeleteRoleBindings :many
DELETE FROM platform.role_bindings WHERE role_id=sqlc.arg(role_id)::text::uuid
    RETURNING id::text, user_id::text, school, module;

-- name: DeleteRole :exec
DELETE FROM platform.roles WHERE id=sqlc.arg(id)::text::uuid;

-- name: LockBindingUser :one
SELECT id::text,(status='active' AND (closure_effective_at IS NULL OR closure_effective_at > now()))::boolean AS active
    FROM identity.users WHERE username=sqlc.arg(username)::text FOR NO KEY UPDATE;

-- name: CreateBinding :one
WITH inserted AS (
    INSERT INTO platform.role_bindings(user_id,role_id,school,campus,module,group_id)
    VALUES (sqlc.arg(uid)::text::uuid,sqlc.arg(role_id)::text::uuid,sqlc.arg(school)::text,sqlc.arg(campus)::text,
    sqlc.arg(module)::text,sqlc.arg(group_id)::text) RETURNING id,user_id,role_id,school,campus,module,group_id
)
SELECT b.id::text AS id,b.user_id::text AS user_id,u.username,u.display_name,b.role_id::text AS role_id,r.code AS role_code,b.school,
    b.campus,b.module,b.group_id
FROM inserted b JOIN identity.users u ON u.id=b.user_id JOIN platform.roles r ON r.id=b.role_id;

-- name: FindBinding :one
SELECT b.id::text AS id,b.user_id::text AS user_id,u.username,u.display_name,b.role_id::text AS role_id,r.code AS role_code,b.school,
    b.campus,b.module,b.group_id
    FROM platform.role_bindings b
    JOIN identity.users u ON u.id=b.user_id
    JOIN platform.roles r ON r.id=b.role_id
    WHERE b.id=sqlc.arg(id)::text::uuid;

-- name: DeleteBinding :execrows
DELETE FROM platform.role_bindings WHERE id=sqlc.arg(id)::text::uuid;

-- name: EnsureTemplateRole :exec
INSERT INTO platform.roles(code) VALUES (sqlc.arg(code)::text)
ON CONFLICT (code) DO UPDATE SET is_system=false WHERE platform.roles.is_system;

-- name: LockTemplateRole :one
SELECT id::text FROM platform.roles WHERE code=sqlc.arg(code)::text AND NOT is_system FOR UPDATE;

-- name: AdminUserExists :one
SELECT id::text AS id FROM identity.users WHERE id=sqlc.arg(id)::text::uuid;

-- name: ReadStorageIntake :one
SELECT external_admissions,restricted_intake,revision FROM core.storage_intake WHERE singleton FOR SHARE;

-- name: UpdateStorageIntake :one
UPDATE core.storage_intake SET external_admissions=$1,restricted_intake=$2,revision=revision+1
 WHERE singleton AND revision=$3 RETURNING external_admissions,restricted_intake,revision;

-- name: ClosureAudit :many
SELECT id::text AS event_id,target_id,action,created_at FROM platform.audit_logs
 WHERE target_type='user' AND action LIKE 'account.closure.%' AND school='*' AND campus='*' AND module='*' AND group_id='*'
 ORDER BY created_at DESC,id DESC LIMIT 100;

-- name: CatalogImportHistory :many
SELECT r.source_run_id::text AS run_id,r.source_group,r.coverage,r.source_times,r.status,coalesce(r.edition_id,0)::text AS edition,
 r.course_count,r.teacher_count,r.class_count,r.roster_count,r.enrollment_count,r.started_at,r.finished_at,r.error_code
 FROM core.catalog_import_runs r JOIN core.schools s ON s.id=r.school_id
 WHERE s.slug=sqlc.arg(school)::text ORDER BY r.source_run_id DESC LIMIT 100;
