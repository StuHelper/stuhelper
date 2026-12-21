-- name: Profile :one
SELECT username,display_name,avatar_url,bio,preferred_school,preferred_locale,privacy_settings,username_changed_at,closure_effective_at
FROM identity.users WHERE id=sqlc.arg(uid)::text::uuid;

-- name: PublicProfile :one
SELECT username,display_name,
    CASE WHEN coalesce(privacy_settings->>'show_avatar','true')='true' THEN avatar_url ELSE '' END::text AS avatar_url,
    CASE WHEN coalesce(privacy_settings->>'show_bio','true')='true' THEN bio ELSE '' END::text AS bio,
    CASE WHEN coalesce(privacy_settings->>'show_school','true')='true' THEN preferred_school ELSE '' END::text AS preferred_school
FROM identity.users WHERE username=$1 AND status <> 'disabled'
    AND (closure_effective_at IS NULL OR closure_effective_at > now());

-- name: UpdateProfile :exec
UPDATE identity.users SET
    username_changed_at=CASE WHEN sqlc.narg(username)::text IS NOT NULL AND sqlc.narg(username)::text <> username THEN now() ELSE username_changed_at END,
    username=coalesce(sqlc.narg(username),username),
    display_name=coalesce(sqlc.narg(display_name),display_name),
    avatar_url=coalesce(sqlc.narg(avatar_url),avatar_url),
    bio=coalesce(sqlc.narg(bio),bio),
    preferred_school=coalesce(sqlc.narg(preferred_school),preferred_school),
    preferred_locale=coalesce(sqlc.narg(preferred_locale),preferred_locale),
    privacy_settings=CASE WHEN sqlc.narg(privacy_settings)::jsonb IS NULL THEN privacy_settings ELSE privacy_settings || sqlc.narg(privacy_settings)::jsonb END,
    updated_at=now()
WHERE id=sqlc.arg(uid)::text::uuid;

-- name: RequestClosure :one
UPDATE identity.users SET status='closing', closure_requested_at=now(),
    closure_effective_at=now()+sqlc.arg(days)::int*interval '24 hours',updated_at=now()
WHERE id=sqlc.arg(uid)::text::uuid AND status='active' RETURNING closure_effective_at,uuidv7()::text AS token;

-- name: CancelClosure :one
UPDATE identity.users SET status='active',closure_requested_at=NULL,closure_effective_at=NULL,updated_at=now()
WHERE id=sqlc.arg(uid)::text::uuid AND status='closing' AND closure_effective_at>now() RETURNING uuidv7()::text AS token;

-- name: IdentitySummary :one
SELECT u.id::text AS id, u.username, u.display_name, u.status,
    ARRAY(SELECT issuer FROM identity.user_identities WHERE user_id=u.id ORDER BY issuer)::text[] AS issuers
FROM identity.users u WHERE u.username=$1;

-- name: ExpiredClosures :many
SELECT id::text AS id FROM identity.users
WHERE status='closing' AND closure_effective_at <= now()
AND id > sqlc.arg(cursor_id)::text::uuid ORDER BY id LIMIT 50;

-- name: DeleteUserIdentities :exec
DELETE FROM identity.user_identities WHERE user_id = sqlc.arg(uid)::text::uuid;

-- name: RevokeUserSessions :exec
UPDATE identity.sessions SET revoked_at = now()
WHERE user_id = sqlc.arg(uid)::text::uuid AND revoked_at IS NULL;

-- name: FinalizeClosure :execrows
UPDATE identity.users
SET status = 'disabled',
    username = 'deleted_' || replace(id::text, '-', ''),
    display_name = 'Deleted User',
    avatar_url = '',
    bio = '',
    preferred_school = '',
    password_hash = NULL,
    privacy_settings = '{"show_avatar":false,"show_bio":false,"show_school":false}'::jsonb,
    updated_at = now()
WHERE id = sqlc.arg(uid)::text::uuid AND status = 'closing' AND closure_effective_at <= now();

-- name: UsernameHistory :one
SELECT username,username_changed_at FROM identity.users WHERE id=sqlc.arg(uid)::text::uuid FOR UPDATE;

-- name: LockProfileByUsername :exec
SELECT id FROM identity.users WHERE username=sqlc.arg(username)::text FOR SHARE;
