-- name: SessionUserActive :one
SELECT EXISTS(SELECT FROM identity.users WHERE id=sqlc.arg(uid)::text::uuid AND status='active' AND (closure_effective_at IS NULL
    OR closure_effective_at > now()));

-- name: InsertAuditLog :exec
INSERT INTO platform.audit_logs
(actor_id,action,target_type,target_id,before_value,after_value,reason,school,campus,module,group_id)
VALUES (sqlc.arg(actor_id)::text::uuid,sqlc.arg(action)::text,sqlc.arg(target_type)::text,sqlc.arg(target_id)::text,
    sqlc.arg(before_value)::jsonb,sqlc.arg(after_value)::jsonb,sqlc.arg(reason)::text,sqlc.arg(school)::text,sqlc.arg(campus)::text,
    sqlc.arg(module)::text,sqlc.arg(group_id)::text);

-- name: LockSuperAdminRole :one
SELECT id::text FROM platform.roles WHERE code='super_admin' AND is_system FOR UPDATE;

-- name: LastGlobalAdmin :one
WITH admins AS (
 SELECT u.id, (status='active' AND (closure_effective_at IS NULL OR closure_effective_at > now())) AS active
    FROM platform.role_bindings b JOIN identity.users u ON u.id=b.user_id
 WHERE b.role_id=sqlc.arg(role_id)::text::uuid AND b.school='*' AND b.campus='*' AND b.module='*' AND b.group_id='*'
 )
 SELECT (EXISTS(SELECT FROM admins WHERE id=sqlc.arg(uid)::text::uuid) AND NOT EXISTS(SELECT FROM admins
    WHERE id<>sqlc.arg(uid)::text::uuid AND active))::boolean;

-- name: LockUserForWrite :one
WITH locked AS MATERIALIZED (
 SELECT status,closure_effective_at FROM identity.users WHERE id=sqlc.arg(uid)::text::uuid FOR NO KEY UPDATE
 ) SELECT status,(closure_effective_at IS NOT NULL)::boolean AS closing,
 coalesce(closure_effective_at>clock_timestamp(),false)::boolean AS future FROM locked;

-- name: IsPostgres18 :one
SELECT (current_setting('server_version_num')::int / 10000 = 18)::boolean;

-- name: CheckRuntimeRole :one
SELECT EXISTS (SELECT FROM pg_catalog.pg_roles WHERE rolname=current_user AND current_setting('server_version_num')::int/10000=18
 AND NOT rolsuper AND NOT rolcreaterole AND NOT rolcreatedb AND rolname=sqlc.arg(role_name)::text
 AND has_table_privilege('platform.audit_logs','SELECT')
 AND has_table_privilege('platform.audit_logs','INSERT')
 AND NOT has_table_privilege('platform.audit_logs','UPDATE,DELETE,TRUNCATE')
 AND NOT has_any_column_privilege('platform.audit_logs','UPDATE')
 AND has_table_privilege('platform.moderation_decisions','SELECT')
 AND has_table_privilege('platform.moderation_decisions','INSERT')
 AND NOT has_table_privilege('platform.moderation_decisions','UPDATE,DELETE,TRUNCATE')
 AND NOT has_any_column_privilege('platform.moderation_decisions','UPDATE')
);

-- name: LockReplayKey :exec
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg(lock_key)::text,0));

-- name: FindReplay :one
SELECT request_hash,response_body FROM platform.idempotency_replays
 WHERE scope=sqlc.arg(scope)::text AND idempotency_key=sqlc.arg(idempotency_key)::text AND expires_at>now();

-- name: FindFavoriteReplayAuthMeta :one
SELECT
 CASE WHEN jsonb_typeof(response_body->'school_slug')='string' THEN response_body->>'school_slug' ELSE '' END::text AS school_slug,
 CASE
  WHEN jsonb_typeof(response_body->'id')='string'
   AND (response_body->>'id') ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
  THEN (response_body->>'id')::uuid = sqlc.arg(expected_id)::text::uuid
  ELSE false
 END::boolean AS entity_matches,
 (jsonb_typeof(response_body)='object' AND response_body ? 'school')::boolean AS has_conflicting_school
FROM platform.idempotency_replays
WHERE scope=sqlc.arg(scope)::text AND idempotency_key=sqlc.arg(idempotency_key)::text
 AND request_hash=sqlc.arg(request_hash)::bytea AND expires_at>now();

-- name: FindReviewReplayAuthMeta :one
SELECT
 CASE WHEN jsonb_typeof(response_body->'school')='string' THEN response_body->>'school' ELSE '' END::text AS school,
 (jsonb_typeof(response_body)='object' AND response_body ? 'school_slug')::boolean AS has_conflicting_school_slug
FROM platform.idempotency_replays
WHERE scope=sqlc.arg(scope)::text AND idempotency_key=sqlc.arg(idempotency_key)::text
 AND request_hash=sqlc.arg(request_hash)::bytea AND expires_at>now();

-- name: StoreReplay :exec
INSERT INTO platform.idempotency_replays
 (scope,idempotency_key,request_hash,status_code,response_body,expires_at)
 VALUES (sqlc.arg(scope)::text,sqlc.arg(idempotency_key)::text,sqlc.arg(request_hash)::bytea,200,
    sqlc.arg(response_body)::jsonb,now()+sqlc.arg(ttl)::interval)
 ON CONFLICT (scope,idempotency_key) DO UPDATE SET request_hash=sqlc.arg(request_hash)::bytea,
    response_body=sqlc.arg(response_body)::jsonb,
 expires_at=excluded.expires_at,created_at=now();

-- name: ExpireReplays :execrows
DELETE FROM platform.idempotency_replays WHERE ctid=ANY(ARRAY(
 SELECT ctid FROM platform.idempotency_replays WHERE expires_at<=now() ORDER BY expires_at LIMIT 1000 FOR UPDATE SKIP LOCKED));

-- name: ExpireSessions :execrows
DELETE FROM identity.sessions WHERE ctid=ANY(ARRAY(
 SELECT ctid FROM identity.sessions WHERE expires_at<=now()-interval '7 days' ORDER BY expires_at LIMIT 1000 FOR UPDATE SKIP LOCKED));

-- name: ExpireRevoked :execrows
DELETE FROM identity.sessions WHERE ctid=ANY(ARRAY(
 SELECT ctid FROM identity.sessions WHERE revoked_at<=now()-interval '7 days' ORDER BY revoked_at LIMIT 1000 FOR UPDATE SKIP LOCKED));

-- name: DeleteUserBindings :exec
DELETE FROM platform.role_bindings WHERE user_id=sqlc.arg(uid)::text::uuid;

-- name: LockPolicyKey :exec
SELECT pg_advisory_xact_lock(hashtextextended(sqlc.arg(lock_key)::text,1));

-- name: LockPolicy :one
SELECT value,revision FROM platform.policies WHERE scope_school=sqlc.arg(school)::text AND key=sqlc.arg(key)::text FOR UPDATE;

-- name: WritePolicy :execrows
INSERT INTO platform.policies(scope_school,key,value,revision,updated_by)
 VALUES(sqlc.arg(school)::text,sqlc.arg(key)::text,sqlc.arg(value)::jsonb,1,
    sqlc.arg(actor)::text::uuid) ON CONFLICT(scope_school,key) DO UPDATE
 SET value=sqlc.arg(value)::jsonb,revision=platform.policies.revision+1,updated_by=sqlc.arg(actor)::text::uuid,updated_at=now()
 WHERE platform.policies.revision=sqlc.arg(expected)::bigint;

-- name: NotifyPolicyChange :exec
SELECT pg_notify('stuhelper_policy_changed',sqlc.arg(key)::text);
