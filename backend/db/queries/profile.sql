-- name: Profile :one
SELECT
    username, display_name,
    CASE WHEN avatar_asset_id IS NOT NULL THEN '/api/v1/users/' || username || '/avatar' ELSE avatar_url END::text AS avatar_url,
    coalesce(avatar_asset_id::text, '')::text AS avatar_asset_id,
    coalesce(pending_avatar_asset_id::text, '')::text AS pending_avatar_asset_id,
    avatar_review_state,
    coalesce(pending_display_name, '')::text AS pending_display_name,
    display_name_review_state,
    profile_revision,
    bio, preferred_school, preferred_locale, privacy_settings, group_card_consent,
    username_changed_at, closure_effective_at
FROM identity.users WHERE id=sqlc.arg(uid)::text::uuid;

-- name: PublicProfile :one
SELECT
    username, display_name,
    CASE WHEN coalesce(privacy_settings->>'show_avatar','true')='true'
         THEN CASE WHEN avatar_asset_id IS NOT NULL THEN '/api/v1/users/' || username || '/avatar' ELSE avatar_url END
         ELSE '' END::text AS avatar_url,
    CASE WHEN coalesce(privacy_settings->>'show_bio','true')='true' THEN bio ELSE '' END::text AS bio,
    CASE WHEN coalesce(privacy_settings->>'show_school','true')='true' THEN preferred_school ELSE '' END::text AS preferred_school,
    coalesce((privacy_settings->>'show_badge')::boolean, true)::boolean AS show_badge,
    coalesce((privacy_settings->>'show_department')::boolean, true)::boolean AS show_department,
    coalesce((privacy_settings->>'show_grade')::boolean, false)::boolean AS show_grade,
    coalesce((privacy_settings->>'show_reviews')::boolean, true)::boolean AS show_reviews,
    coalesce((privacy_settings->>'show_resources')::boolean, true)::boolean AS show_resources
FROM identity.users WHERE username=$1 AND status <> 'disabled'
    AND (closure_effective_at IS NULL OR closure_effective_at > now());

-- name: UpdateProfile :one
UPDATE identity.users SET
    display_name=coalesce(sqlc.narg(display_name),display_name),
    avatar_url=CASE WHEN sqlc.arg(clear_avatar)::boolean THEN '' ELSE coalesce(sqlc.narg(avatar_url),avatar_url) END,
    avatar_asset_id=CASE
        WHEN sqlc.arg(clear_avatar)::boolean THEN NULL
        WHEN sqlc.arg(set_avatar_asset)::boolean THEN nullif(sqlc.arg(avatar_asset_id)::text,'')::uuid
        ELSE avatar_asset_id
    END,
    avatar_review_state=CASE WHEN sqlc.narg(pending_avatar)::text IS NOT NULL THEN 'pending' WHEN sqlc.arg(clear_avatar)::boolean OR sqlc.arg(set_avatar_asset)::boolean THEN '' ELSE avatar_review_state END,
    pending_avatar_asset_id=CASE WHEN sqlc.narg(pending_avatar)::text IS NOT NULL THEN sqlc.narg(pending_avatar)::text::uuid WHEN sqlc.arg(clear_avatar)::boolean OR sqlc.arg(set_avatar_asset)::boolean THEN NULL ELSE pending_avatar_asset_id END,
    display_name_review_state=CASE WHEN sqlc.narg(pending_name)::text IS NOT NULL THEN 'pending' WHEN sqlc.narg(display_name)::text IS NOT NULL THEN '' ELSE display_name_review_state END,
    pending_display_name=CASE WHEN sqlc.narg(pending_name)::text IS NOT NULL THEN sqlc.narg(pending_name)::text WHEN sqlc.narg(display_name)::text IS NOT NULL THEN NULL ELSE pending_display_name END,
    bio=coalesce(sqlc.narg(bio),bio),
    preferred_school=coalesce(sqlc.narg(preferred_school),preferred_school),
    preferred_locale=coalesce(sqlc.narg(preferred_locale),preferred_locale),
    privacy_settings=CASE WHEN sqlc.narg(privacy_settings)::jsonb IS NULL THEN privacy_settings ELSE privacy_settings || sqlc.narg(privacy_settings)::jsonb END,
    group_card_consent=CASE WHEN sqlc.narg(group_card_consent)::jsonb IS NULL THEN group_card_consent ELSE group_card_consent || sqlc.narg(group_card_consent)::jsonb END,
    profile_revision=profile_revision+1,
    updated_at=now()
WHERE id=sqlc.arg(uid)::text::uuid AND profile_revision=sqlc.arg(expected_revision)::int
RETURNING profile_revision, username;

-- name: ShareProfileScreeningSettings :one
SELECT nickname_enabled, nickname_rule, avatar_enabled, avatar_rule
FROM identity.profile_screening_settings WHERE singleton = true FOR SHARE;

-- name: GetProfileScreeningSettings :one
SELECT nickname_enabled, nickname_rule, avatar_enabled, avatar_rule, revision, updated_at
FROM identity.profile_screening_settings WHERE singleton = true;

-- name: LockProfileScreeningSettings :one
SELECT nickname_enabled, nickname_rule, avatar_enabled, avatar_rule, revision, updated_at
FROM identity.profile_screening_settings WHERE singleton = true FOR UPDATE;

-- name: UpdateProfileScreeningSettings :one
UPDATE identity.profile_screening_settings
SET nickname_enabled = sqlc.arg(nickname_enabled)::boolean,
    nickname_rule = sqlc.arg(nickname_rule)::text,
    avatar_enabled = sqlc.arg(avatar_enabled)::boolean,
    avatar_rule = sqlc.arg(avatar_rule)::text,
    revision = revision + 1,
    updated_by = sqlc.arg(actor_id)::text::uuid,
    updated_at = now()
WHERE singleton = true AND revision = sqlc.arg(expected)::int
RETURNING nickname_enabled, nickname_rule, avatar_enabled, avatar_rule, revision, updated_at;

-- name: LockProfileAvatarAsset :one
SELECT id::text AS id, mime_type, size_bytes
FROM core.media_assets
WHERE id = sqlc.arg(id)::text::uuid
  AND owner_id = sqlc.arg(uid)::text::uuid
  AND purpose = 'profile_avatar'
  AND state IN ('staging','active')
FOR UPDATE;

-- name: ActivateProfileAvatarAsset :exec
UPDATE core.media_assets
SET state = 'active', module = 'identity', target_id = sqlc.arg(uid)::text::uuid, updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid;

-- name: FailProfileTasksByKind :exec
UPDATE platform.moderation_tasks
SET state = 'failed', revision = revision + 1, updated_at = now()
WHERE module = 'profiles' AND content_kind = sqlc.arg(kind)::text
  AND target_id = sqlc.arg(uid)::text::uuid AND state = 'waiting'
  AND (sqlc.arg(except_id)::text = '' OR id <> nullif(sqlc.arg(except_id)::text, '')::uuid);

-- name: LockProfileUsers :exec
SELECT id FROM identity.users WHERE id = ANY(sqlc.arg(ids)::text[]::uuid[]) ORDER BY id ASC FOR NO KEY UPDATE;

-- name: GetProfileModerationSnapshot :one
SELECT
    u.id::text AS id, u.username, u.display_name,
    coalesce(u.avatar_asset_id::text, '')::text AS avatar_asset_id,
    coalesce(u.pending_avatar_asset_id::text, '')::text AS pending_avatar_asset_id,
    u.avatar_review_state,
    coalesce(u.pending_display_name, '')::text AS pending_display_name,
    u.display_name_review_state,
    u.profile_revision, u.status,
    coalesce(pa.filename, '')::text AS pending_avatar_filename,
    coalesce(pa.mime_type, '')::text AS pending_avatar_mime,
    coalesce(pa.size_bytes, 0)::bigint AS pending_avatar_size
FROM identity.users u
LEFT JOIN core.media_assets pa ON pa.id = u.pending_avatar_asset_id
WHERE u.id = sqlc.arg(uid)::text::uuid;

-- name: ApprovePendingAvatar :one
UPDATE identity.users
SET avatar_asset_id = pending_avatar_asset_id,
    avatar_url = '',
    pending_avatar_asset_id = NULL,
    avatar_review_state = '',
    profile_revision = profile_revision + 1,
    updated_at = now()
WHERE id = sqlc.arg(uid)::text::uuid AND avatar_review_state = 'pending' AND pending_avatar_asset_id IS NOT NULL
RETURNING profile_revision;

-- name: RejectPendingAvatar :one
UPDATE identity.users
SET pending_avatar_asset_id = NULL,
    avatar_review_state = 'rejected',
    profile_revision = profile_revision + 1,
    updated_at = now()
WHERE id = sqlc.arg(uid)::text::uuid AND avatar_review_state = 'pending'
RETURNING profile_revision;

-- name: ApprovePendingDisplayName :one
UPDATE identity.users
SET display_name = pending_display_name,
    pending_display_name = NULL,
    display_name_review_state = '',
    profile_revision = profile_revision + 1,
    updated_at = now()
WHERE id = sqlc.arg(uid)::text::uuid AND display_name_review_state = 'pending' AND pending_display_name IS NOT NULL
RETURNING profile_revision;

-- name: RejectPendingDisplayName :one
UPDATE identity.users
SET pending_display_name = NULL,
    display_name_review_state = 'rejected',
    profile_revision = profile_revision + 1,
    updated_at = now()
WHERE id = sqlc.arg(uid)::text::uuid AND display_name_review_state = 'pending'
RETURNING profile_revision;

-- name: GetUserAvatarAsset :one
SELECT b.id::text AS blob_id, a.filename, a.mime_type, a.size_bytes, b.object_key, b.storage_driver
FROM identity.users u
JOIN core.media_assets a ON a.id = u.avatar_asset_id
JOIN core.media_blobs b ON b.id = a.blob_id
WHERE u.username = sqlc.arg(username)::text
  AND u.status <> 'disabled'
  AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now())
  AND coalesce(u.privacy_settings->>'show_avatar','true') = 'true'
  AND a.state = 'active' AND b.state = 'ready';

-- name: GetPendingAvatarAsset :one
SELECT b.id::text AS blob_id, a.filename, a.mime_type, a.size_bytes, b.object_key, b.storage_driver
FROM identity.users u
JOIN core.media_assets a ON a.id = u.pending_avatar_asset_id
JOIN core.media_blobs b ON b.id = a.blob_id
WHERE u.id = sqlc.arg(uid)::text::uuid
  AND u.avatar_review_state = 'pending'
  AND a.state = 'active' AND b.state = 'ready';

-- name: CloseProfileTasks :exec
UPDATE platform.moderation_tasks
SET state = 'failed', revision = revision + 1, updated_at = now()
WHERE module = 'profiles' AND target_id = sqlc.arg(uid)::text::uuid AND state = 'waiting';

-- name: PublicProfileSubject :one
SELECT id::text AS id FROM identity.users
WHERE username = sqlc.arg(username)::text AND status <> 'disabled'
    AND (closure_effective_at IS NULL OR closure_effective_at > now()) FOR SHARE;

-- name: ClosureStatus :one
SELECT status, closure_requested_at, closure_effective_at
FROM identity.users WHERE id=sqlc.arg(uid)::text::uuid;

-- name: LockClosure :one
WITH locked AS MATERIALIZED (
    SELECT status, closure_effective_at, closure_blocked_reason FROM identity.users
    WHERE id=sqlc.arg(uid)::text::uuid FOR NO KEY UPDATE
)
SELECT status, closure_blocked_reason,
    coalesce(closure_effective_at <= clock_timestamp(),false)::boolean AS expired
FROM locked;

-- name: MarkClosureBlocked :execrows
UPDATE identity.users SET closure_blocked_reason = sqlc.arg(reason)::text,
    closure_blocked_at=clock_timestamp(), updated_at=clock_timestamp()
WHERE id=sqlc.arg(uid)::text::uuid AND status='closing' AND closure_effective_at<=clock_timestamp()
    AND closure_blocked_reason <> sqlc.arg(reason)::text;

-- name: CancelBlockedClosure :one
UPDATE identity.users SET status='active',closure_requested_at=NULL,closure_effective_at=NULL,
    closure_blocked_reason='',closure_blocked_at=NULL,updated_at=now()
WHERE id=sqlc.arg(uid)::text::uuid AND status='closing' AND closure_effective_at<=clock_timestamp()
    AND closure_blocked_at IS NOT NULL RETURNING uuidv7()::text AS token;

-- name: RequestClosure :one
UPDATE identity.users SET status='closing', closure_requested_at=now(),
    closure_effective_at=now()+sqlc.arg(days)::int*interval '24 hours',updated_at=now()
WHERE id=sqlc.arg(uid)::text::uuid AND status='active' RETURNING closure_effective_at,uuidv7()::text AS token;

-- name: CancelClosure :one
UPDATE identity.users SET status='active',closure_requested_at=NULL,closure_effective_at=NULL,updated_at=now()
WHERE id=sqlc.arg(uid)::text::uuid AND status='closing' AND closure_effective_at>clock_timestamp() RETURNING uuidv7()::text AS token;

-- name: IdentitySummary :one
SELECT u.id::text AS id, u.username, u.display_name, u.status,
    ARRAY(SELECT issuer FROM identity.user_identities WHERE user_id=u.id ORDER BY issuer)::text[] AS issuers
FROM identity.users u WHERE u.username=$1;

-- name: ExpiredClosures :many
SELECT id::text AS id FROM identity.users
WHERE status='closing' AND closure_effective_at <= now() AND closure_blocked_at IS NULL
AND id > sqlc.arg(cursor_id)::text::uuid ORDER BY id LIMIT 50;

-- name: DeleteUserIdentities :exec
DELETE FROM identity.user_identities WHERE user_id = sqlc.arg(uid)::text::uuid;

-- name: RevokeUserSessions :exec
UPDATE identity.session_grants SET revoked_at=now(),revoke_reason='revoked',upstream_tokens_enc=NULL WHERE revoked_at IS NULL AND user_id=sqlc.arg(uid)::text::uuid;

-- name: FinalizeClosure :execrows
UPDATE identity.users
SET status = 'disabled',
    closure_blocked_at = NULL, closure_blocked_reason = '',
    username = 'deleted_' || replace(id::text, '-', ''),
    display_name = 'Deleted User',
    avatar_url = '',
    avatar_asset_id = NULL,
    pending_avatar_asset_id = NULL,
    avatar_review_state = '',
    pending_display_name = NULL,
    display_name_review_state = '',
    bio = '',
    preferred_school = '',
    password_hash = NULL,
    privacy_settings = '{"show_avatar":false,"show_bio":false,"show_school":false,"show_badge":false,"show_department":false,"show_grade":false,"show_reviews":false,"show_resources":false}'::jsonb,
    group_card_consent = '{"school":false,"grade":false,"department":false,"name":false,"student_id":false,"gender":false,"nickname":false}'::jsonb,
    profile_revision = profile_revision + 1,
    updated_at = now()
WHERE id = sqlc.arg(uid)::text::uuid AND status = 'closing' AND closure_effective_at <= clock_timestamp();

-- name: LockProfileByUsername :exec
SELECT id FROM identity.users WHERE username=sqlc.arg(username)::text FOR SHARE;

-- name: ListAdminUsers :many
SELECT
    u.id::text AS id, u.username, u.display_name, u.status, u.preferred_school,
    u.avatar_review_state, u.display_name_review_state,
    u.closure_requested_at, u.closure_effective_at, u.created_at, u.updated_at,
    (SELECT count(*)::bigint FROM identity.sessions s WHERE s.user_id = u.id AND s.revoked_at IS NULL  AND grant_id IN (SELECT grant_id FROM identity.session_grants WHERE revoked_at IS NULL AND idle_until>now() AND absolute_until>now()) AND coalesce(s.refresh_expires_at, s.expires_at) > now()) AS active_session_count,
    ARRAY(SELECT DISTINCT r.code FROM platform.role_bindings b JOIN platform.roles r ON r.id = b.role_id WHERE b.user_id = u.id ORDER BY r.code)::text[] AS role_codes
FROM identity.users u
WHERE (sqlc.arg(status)::text = '' OR u.status = sqlc.arg(status)::text)
  AND (
      sqlc.arg(query)::text = ''
      OR strpos(lower(u.username || ' ' || u.display_name), lower(sqlc.arg(query)::text)) > 0
  )
  AND (sqlc.arg(last_id)::text = '' OR (u.created_at, u.id) < (sqlc.arg(last_time)::timestamptz, sqlc.arg(last_id)::text::uuid))
ORDER BY u.created_at DESC, u.id DESC
LIMIT sqlc.arg(page_size)::int;

-- name: GetAdminUserDetail :one
SELECT
    u.id::text AS id, u.username, u.display_name, u.status, u.preferred_school,
    u.preferred_locale, u.avatar_review_state, u.display_name_review_state,
    u.closure_requested_at, u.closure_effective_at, u.created_at, u.updated_at,
    (SELECT count(*)::bigint FROM identity.sessions s WHERE s.user_id = u.id AND s.revoked_at IS NULL  AND grant_id IN (SELECT grant_id FROM identity.session_grants WHERE revoked_at IS NULL AND idle_until>now() AND absolute_until>now()) AND coalesce(s.refresh_expires_at, s.expires_at) > now()) AS active_session_count,
    ARRAY(SELECT DISTINCT r.code FROM platform.role_bindings b JOIN platform.roles r ON r.id = b.role_id WHERE b.user_id = u.id ORDER BY r.code)::text[] AS role_codes,
    (SELECT count(*)::bigint FROM core.reviews r WHERE r.author_id = u.id AND r.state <> 'withdrawn') AS review_count,
    (SELECT count(*)::bigint FROM core.resources r WHERE r.uploader_id = u.id AND r.state NOT IN ('withdrawn','removed')) AS resource_count,
    (SELECT count(*)::bigint FROM core.community_posts p WHERE p.author_id = u.id AND p.state <> 'withdrawn') AS post_count,
    (SELECT count(*)::bigint FROM core.group_members gm WHERE gm.user_id = u.id AND gm.status = 'active') AS group_count
FROM identity.users u
WHERE u.id = sqlc.arg(uid)::text::uuid;

-- name: ListAdminClosures :many
SELECT
    u.id::text AS id, u.username, u.display_name, u.status,
    u.closure_requested_at, u.closure_effective_at, u.closure_blocked_at, u.closure_blocked_reason, u.updated_at,
    (u.status = 'closing' AND (u.closure_effective_at > now() OR u.closure_blocked_at IS NOT NULL))::boolean AS actionable
FROM identity.users u
WHERE u.status IN ('closing','disabled')
  AND (sqlc.arg(status)::text = '' OR u.status = sqlc.arg(status)::text)
  AND (NOT sqlc.arg(actionable_only)::boolean OR (u.status = 'closing' AND (u.closure_effective_at > now() OR u.closure_blocked_at IS NOT NULL)))
  AND (sqlc.arg(last_id)::text = '' OR (u.updated_at, u.id) < (sqlc.arg(last_time)::timestamptz, sqlc.arg(last_id)::text::uuid))
ORDER BY u.updated_at DESC, u.id DESC
LIMIT sqlc.arg(page_size)::int;
