-- name: CountUserActiveOAuthApps :one
SELECT count(*) FROM platform.oauth_apps
WHERE owner_id = sqlc.arg(owner_id)::text::uuid AND state <> 'revoked';

-- name: CreateOAuthApp :one
INSERT INTO platform.oauth_apps (
    owner_id, client_id, name, description, homepage_url,
    client_type, secret_prefix, secret_hash, redirect_uris,
    allowed_scopes, grant_types, state
) VALUES (
    sqlc.arg(owner_id)::text::uuid,
    sqlc.arg(client_id)::text,
    sqlc.arg(name)::text,
    sqlc.arg(description)::text,
    sqlc.arg(homepage_url)::text,
    sqlc.arg(client_type)::text,
    sqlc.arg(secret_prefix)::text,
    sqlc.arg(secret_hash)::bytea,
    sqlc.arg(redirect_uris)::text[],
    sqlc.arg(allowed_scopes)::text[],
    sqlc.arg(grant_types)::text[],
    sqlc.arg(state)::text
)
RETURNING
    id::text AS id,
    owner_id::text AS owner_id,
    client_id, name, description, homepage_url, client_type,
    secret_prefix, redirect_uris, allowed_scopes, grant_types,
    daily_quota, state, decision_reason, revision, created_at, updated_at;

-- name: GetOAuthAppByID :one
SELECT
    a.id::text AS id,
    a.owner_id::text AS owner_id,
    a.client_id, a.name, a.description, a.homepage_url, a.client_type,
    a.secret_prefix, a.redirect_uris, a.allowed_scopes,
    a.grant_types, a.daily_quota, a.state, a.decision_reason, a.revision,
    a.created_at, a.updated_at
FROM platform.oauth_apps a
WHERE a.id = sqlc.arg(id)::text::uuid;

-- name: GetOAuthAppByClientID :one
SELECT
    a.id::text AS id,
    a.owner_id::text AS owner_id,
    a.client_id, a.name, a.description, a.homepage_url, a.client_type,
    a.secret_prefix, a.secret_hash, a.redirect_uris, a.allowed_scopes,
    a.grant_types, a.daily_quota, a.state, a.decision_reason, a.revision,
    a.created_at, a.updated_at,
    (u.status <> 'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now()))::boolean AS owner_enabled
FROM platform.oauth_apps a
JOIN identity.users u ON u.id = a.owner_id
WHERE a.client_id = sqlc.arg(client_id)::text;

-- name: LockOAuthApp :one
SELECT
    a.id::text AS id,
    a.owner_id::text AS owner_id,
    a.client_id, a.name, a.description, a.homepage_url, a.client_type,
    a.secret_prefix, a.secret_hash, a.redirect_uris, a.allowed_scopes,
    a.grant_types, a.daily_quota, a.state, a.decision_reason, a.revision,
    a.created_at, a.updated_at,
    (u.status <> 'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now()))::boolean AS owner_enabled
FROM platform.oauth_apps a
JOIN identity.users u ON u.id = a.owner_id
WHERE a.id = sqlc.arg(id)::text::uuid
FOR UPDATE OF a;

-- name: LockOAuthAppShare :one
SELECT
    a.id::text AS id,
    a.state, a.allowed_scopes, a.grant_types,
    (u.status <> 'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now()))::boolean AS owner_enabled
FROM platform.oauth_apps a
JOIN identity.users u ON u.id = a.owner_id
WHERE a.id = sqlc.arg(id)::text::uuid
FOR KEY SHARE OF a;

-- name: LockOAuthAppShareByCode :one
SELECT
    a.id::text AS id,
    a.state,
    (u.status <> 'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now()))::boolean AS owner_enabled
FROM platform.oauth_codes c
JOIN platform.oauth_apps a ON a.id = c.app_id
JOIN identity.users u ON u.id = a.owner_id
WHERE c.code_hash = sqlc.arg(code_hash)::bytea
FOR KEY SHARE OF a;

-- name: LockOAuthAppShareByToken :one
SELECT
    a.id::text AS id,
    a.state,
    (u.status <> 'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now()))::boolean AS owner_enabled
FROM platform.oauth_tokens t
JOIN platform.oauth_apps a ON a.id = t.app_id
JOIN identity.users u ON u.id = a.owner_id
WHERE t.signature_hash = sqlc.arg(signature_hash)::bytea
  AND t.token_type = sqlc.arg(token_type)::text
FOR KEY SHARE OF a;

-- name: ListMyOAuthApps :many
SELECT
    id::text AS id,
    owner_id::text AS owner_id,
    client_id, name, description, homepage_url, client_type,
    secret_prefix, redirect_uris, allowed_scopes, grant_types,
    daily_quota, state, decision_reason, revision, created_at, updated_at
FROM platform.oauth_apps
WHERE owner_id = sqlc.arg(owner_id)::text::uuid
  AND (
      sqlc.arg(last_id)::text = ''
      OR (updated_at, id) < (sqlc.arg(last_time)::timestamptz, sqlc.arg(last_id)::text::uuid)
  )
ORDER BY updated_at DESC, id DESC
LIMIT sqlc.arg(page_size)::int;

-- name: ListAdminOAuthApps :many
SELECT
    a.id::text AS id,
    a.owner_id::text AS owner_id,
    CASE WHEN u.status <> 'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now())
         THEN u.username ELSE '' END::text AS owner_username,
    a.client_id, a.name, a.description, a.homepage_url, a.client_type,
    a.secret_prefix, a.redirect_uris, a.allowed_scopes, a.grant_types,
    a.daily_quota, a.state, a.decision_reason, a.revision, a.created_at, a.updated_at
FROM platform.oauth_apps a
JOIN identity.users u ON u.id = a.owner_id
WHERE (sqlc.arg(state)::text = '' OR a.state = sqlc.arg(state)::text)
  AND (
      sqlc.arg(query)::text = ''
      OR a.name ILIKE '%' || sqlc.arg(query)::text || '%' ESCAPE '\'
      OR a.client_id ILIKE '%' || sqlc.arg(query)::text || '%' ESCAPE '\'
  )
  AND (
      sqlc.arg(last_id)::text = ''
      OR (a.updated_at, a.id) < (sqlc.arg(last_time)::timestamptz, sqlc.arg(last_id)::text::uuid)
  )
ORDER BY a.updated_at DESC, a.id DESC
LIMIT sqlc.arg(page_size)::int;

-- name: UpdateOAuthApp :one
UPDATE platform.oauth_apps
SET name = sqlc.arg(name)::text,
    description = sqlc.arg(description)::text,
    homepage_url = sqlc.arg(homepage_url)::text,
    redirect_uris = sqlc.arg(redirect_uris)::text[],
    allowed_scopes = sqlc.arg(allowed_scopes)::text[],
    grant_types = sqlc.arg(grant_types)::text[],
    revision = revision + 1,
    updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid
  AND revision = sqlc.arg(expected)::int
RETURNING
    id::text AS id,
    owner_id::text AS owner_id,
    client_id, name, description, homepage_url, client_type,
    secret_prefix, redirect_uris, allowed_scopes, grant_types,
    daily_quota, state, decision_reason, revision, created_at, updated_at;

-- name: RotateOAuthAppSecret :one
UPDATE platform.oauth_apps
SET secret_prefix = sqlc.arg(secret_prefix)::text,
    secret_hash = sqlc.arg(secret_hash)::bytea,
    revision = revision + 1,
    updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid
  AND client_type = 'confidential'
  AND state <> 'revoked'
RETURNING
    id::text AS id,
    owner_id::text AS owner_id,
    client_id, name, description, homepage_url, client_type,
    secret_prefix, redirect_uris, allowed_scopes, grant_types,
    daily_quota, state, decision_reason, revision, created_at, updated_at;

-- name: TransitionOAuthAppState :one
UPDATE platform.oauth_apps
SET state = sqlc.arg(state)::text,
    decision_reason = sqlc.arg(decision_reason)::text,
    revision = revision + 1,
    updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid
RETURNING
    id::text AS id,
    owner_id::text AS owner_id,
    client_id, name, description, homepage_url, client_type,
    secret_prefix, redirect_uris, allowed_scopes, grant_types,
    daily_quota, state, decision_reason, revision, created_at, updated_at;

-- name: LockOAuthAppsForClosure :many
SELECT a.id::text AS id, (a.owner_id = sqlc.arg(uid)::text::uuid)::boolean AS owned
FROM platform.oauth_apps a
WHERE a.owner_id = sqlc.arg(uid)::text::uuid
   OR EXISTS (SELECT FROM platform.oauth_user_grants g
              WHERE g.app_id = a.id AND g.user_id = sqlc.arg(uid)::text::uuid)
ORDER BY a.id ASC
FOR UPDATE OF a;

-- name: GetOAuthUserGrant :one
SELECT grant_id::text AS grant_id, pairwise_subject, scopes, created_at, updated_at
FROM platform.oauth_user_grants
WHERE app_id = sqlc.arg(app_id)::text::uuid AND user_id = sqlc.arg(user_id)::text::uuid;

-- name: UpsertOAuthUserGrant :one
INSERT INTO platform.oauth_user_grants (app_id, user_id, scopes, created_at, updated_at)
VALUES (sqlc.arg(app_id)::text::uuid, sqlc.arg(user_id)::text::uuid, sqlc.arg(scopes)::text[], now(), now())
ON CONFLICT (app_id, user_id) DO UPDATE
SET scopes = excluded.scopes, updated_at = now()
RETURNING pairwise_subject;

-- name: ResolveOAuthSubject :one
SELECT u.id::text AS user_id, u.username, u.display_name
FROM platform.oauth_user_grants g
JOIN identity.users u ON u.id = g.user_id
WHERE g.app_id = sqlc.arg(app_id)::text::uuid AND g.pairwise_subject = sqlc.arg(subject)::text
  AND sqlc.arg(scopes)::text[] <@ g.scopes
  AND u.status <> 'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now());

-- name: ListMyOAuthGrants :many
SELECT
    g.grant_id::text AS grant_id,
    g.app_id::text AS app_id,
    a.client_id,
    a.name,
    a.description,
    a.homepage_url,
    a.state AS app_state,
    g.scopes,
    g.created_at,
    g.updated_at
FROM platform.oauth_user_grants g
JOIN platform.oauth_apps a ON a.id = g.app_id
WHERE g.user_id = sqlc.arg(user_id)::text::uuid
  AND a.state <> 'revoked'
ORDER BY g.updated_at DESC, g.app_id DESC;

-- name: DeleteOAuthUserGrant :exec
DELETE FROM platform.oauth_user_grants WHERE grant_id = sqlc.arg(grant_id)::text::uuid;

-- name: ReduceOAuthUserGrant :exec
UPDATE platform.oauth_user_grants SET scopes = sqlc.arg(scopes)::text[], updated_at = now()
WHERE grant_id = sqlc.arg(grant_id)::text::uuid;

-- name: DeleteAllOAuthGrantsForApp :exec
DELETE FROM platform.oauth_user_grants WHERE app_id = sqlc.arg(app_id)::text::uuid;

-- name: DeleteAllOAuthGrantsForUser :exec
DELETE FROM platform.oauth_user_grants WHERE user_id = sqlc.arg(user_id)::text::uuid;

-- name: DeleteDisjointOAuthUserGrantsForApp :exec
DELETE FROM platform.oauth_user_grants
WHERE app_id = sqlc.arg(app_id)::text::uuid
  AND NOT (scopes && sqlc.arg(allowed_scopes)::text[]);

-- name: PruneOAuthUserGrantsScopes :exec
UPDATE platform.oauth_user_grants
SET scopes = ARRAY(
        SELECT s FROM unnest(scopes) AS s
        WHERE s = ANY(sqlc.arg(allowed_scopes)::text[])
    ),
    updated_at = now()
WHERE app_id = sqlc.arg(app_id)::text::uuid
  AND scopes && sqlc.arg(allowed_scopes)::text[]
  AND NOT (scopes <@ sqlc.arg(allowed_scopes)::text[]);

-- name: CreateOAuthCode :exec
INSERT INTO platform.oauth_codes (code_hash, request_id, app_id, subject_user_id, used, session_data, expires_at)
VALUES (
    sqlc.arg(code_hash)::bytea,
    sqlc.arg(request_id)::text,
    sqlc.arg(app_id)::text::uuid,
    sqlc.arg(subject_user_id)::text::uuid,
    false,
    sqlc.arg(session_data)::jsonb,
    sqlc.arg(expires_at)::timestamptz
);

-- name: GetOAuthCode :one
SELECT c.code_hash, c.request_id, c.app_id::text AS app_id, c.subject_user_id::text AS subject_user_id,
       c.used, c.session_data, c.expires_at,
       a.state AS app_state,
       (u.status <> 'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now()))::boolean AS subject_enabled,
       EXISTS(
           SELECT FROM platform.oauth_user_grants g WHERE g.app_id = c.app_id AND g.user_id = c.subject_user_id
             AND g.pairwise_subject = c.session_data->>'subject'
             AND to_jsonb(g.scopes) @> (c.session_data->'granted_scope')
       )::boolean AS grant_active
FROM platform.oauth_codes c
JOIN platform.oauth_apps a ON a.id = c.app_id
JOIN identity.users u ON u.id = c.subject_user_id
WHERE c.code_hash = sqlc.arg(code_hash)::bytea;

-- name: LockOAuthCode :one
SELECT used, expires_at
FROM platform.oauth_codes
WHERE code_hash = sqlc.arg(code_hash)::bytea
FOR UPDATE;

-- name: InvalidateOAuthCode :exec
UPDATE platform.oauth_codes SET used = true
WHERE code_hash = sqlc.arg(code_hash)::bytea;

-- name: DeleteOAuthCodesForApp :exec
DELETE FROM platform.oauth_codes WHERE app_id = sqlc.arg(app_id)::text::uuid;

-- name: DeleteOAuthCodesOutsideScopes :exec
WITH removed_codes AS (
    DELETE FROM platform.oauth_codes
    WHERE app_id = sqlc.arg(app_id)::text::uuid
      AND NOT (to_jsonb(sqlc.arg(retained)::text[]) @> (session_data->'granted_scope'))
)
DELETE FROM platform.oauth_pkce
WHERE app_id = sqlc.arg(app_id)::text::uuid
  AND NOT (to_jsonb(sqlc.arg(retained)::text[]) @> (session_data->'granted_scope'));

-- name: DeleteOAuthCodesForAppUser :exec
DELETE FROM platform.oauth_codes
WHERE app_id = sqlc.arg(app_id)::text::uuid AND subject_user_id = sqlc.arg(user_id)::text::uuid
  AND (cardinality(sqlc.arg(retained)::text[]) = 0 OR NOT (to_jsonb(sqlc.arg(retained)::text[]) @> (session_data->'granted_scope')));

-- name: DeleteOAuthCodesForUser :exec
DELETE FROM platform.oauth_codes WHERE subject_user_id = sqlc.arg(user_id)::text::uuid;

-- name: CreateOAuthPKCE :exec
INSERT INTO platform.oauth_pkce (code_hash, request_id, app_id, subject_user_id, session_data, expires_at)
VALUES (
    sqlc.arg(code_hash)::bytea,
    sqlc.arg(request_id)::text,
    sqlc.arg(app_id)::text::uuid,
    nullif(sqlc.arg(subject_user_id)::text, '')::uuid,
    sqlc.arg(session_data)::jsonb,
    sqlc.arg(expires_at)::timestamptz
);

-- name: GetOAuthPKCE :one
SELECT code_hash, request_id, app_id::text AS app_id, coalesce(subject_user_id::text, '')::text AS subject_user_id,
       session_data, expires_at
FROM platform.oauth_pkce
WHERE code_hash = sqlc.arg(code_hash)::bytea;

-- name: DeleteOAuthPKCE :exec
DELETE FROM platform.oauth_pkce WHERE code_hash = sqlc.arg(code_hash)::bytea;

-- name: DeleteOAuthPKCEForApp :exec
DELETE FROM platform.oauth_pkce WHERE app_id = sqlc.arg(app_id)::text::uuid;

-- name: DeleteOAuthPKCEForAppUser :exec
DELETE FROM platform.oauth_pkce
WHERE app_id = sqlc.arg(app_id)::text::uuid AND subject_user_id = sqlc.arg(user_id)::text::uuid
  AND (cardinality(sqlc.arg(retained)::text[]) = 0 OR NOT (to_jsonb(sqlc.arg(retained)::text[]) @> (session_data->'granted_scope')));

-- name: DeleteOAuthPKCEForUser :exec
DELETE FROM platform.oauth_pkce WHERE subject_user_id = sqlc.arg(user_id)::text::uuid;

-- name: ClaimOAuthPKCEChallenge :execrows
INSERT INTO platform.oauth_pkce_challenges (client_id, challenge_hash, expires_at)
VALUES (
    sqlc.arg(client_id)::text,
    sqlc.arg(challenge_hash)::bytea,
    sqlc.arg(expires_at)::timestamptz
)
ON CONFLICT (client_id, challenge_hash) DO UPDATE
SET expires_at = excluded.expires_at
WHERE platform.oauth_pkce_challenges.expires_at <= now();

-- name: CreateOAuthToken :exec
INSERT INTO platform.oauth_tokens (
    signature_hash, token_type, request_id, app_id, subject_user_id,
    scopes, session_data, expires_at
) VALUES (
    sqlc.arg(signature_hash)::bytea,
    sqlc.arg(token_type)::text,
    sqlc.arg(request_id)::text,
    sqlc.arg(app_id)::text::uuid,
    nullif(sqlc.arg(subject_user_id)::text, '')::uuid,
    sqlc.arg(scopes)::text[],
    sqlc.arg(session_data)::jsonb,
    sqlc.arg(expires_at)::timestamptz
);

-- name: GetOAuthToken :one
SELECT
    t.signature_hash, t.token_type, t.request_id,
    t.app_id::text AS app_id,
    coalesce(t.subject_user_id::text, '')::text AS subject_user_id,
    t.scopes, t.session_data, t.expires_at, t.revoked_at,
    a.state AS app_state,
    (u.id IS NULL OR (u.status <> 'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now())))::boolean AS subject_enabled,
    (t.scopes <@ a.allowed_scopes AND ((t.subject_user_id IS NULL AND t.session_data->>'subject' = '') OR EXISTS(
        SELECT FROM platform.oauth_user_grants g WHERE g.app_id = t.app_id AND g.user_id = t.subject_user_id
          AND g.pairwise_subject = t.session_data->>'subject' AND t.scopes <@ g.scopes
    )))::boolean AS grant_active
FROM platform.oauth_tokens t
JOIN platform.oauth_apps a ON a.id = t.app_id
LEFT JOIN identity.users u ON u.id = t.subject_user_id
WHERE t.signature_hash = sqlc.arg(signature_hash)::bytea
  AND t.token_type = sqlc.arg(token_type)::text;

-- name: LockOAuthTokenForUpdate :one
SELECT revoked_at, expires_at
FROM platform.oauth_tokens
WHERE signature_hash = sqlc.arg(signature_hash)::bytea
  AND token_type = sqlc.arg(token_type)::text
FOR UPDATE;

-- name: UpdateOAuthTokenSession :execrows
UPDATE platform.oauth_tokens
SET scopes = sqlc.arg(scopes)::text[],
    session_data = sqlc.arg(session_data)::jsonb
WHERE signature_hash = sqlc.arg(signature_hash)::bytea
  AND token_type = sqlc.arg(token_type)::text
  AND revoked_at IS NULL;

-- name: RevokeOAuthTokenByHash :exec
UPDATE platform.oauth_tokens SET revoked_at = coalesce(revoked_at, now())
WHERE signature_hash = sqlc.arg(signature_hash)::bytea AND token_type = sqlc.arg(token_type)::text;

-- name: RevokeOAuthTokensByRequest :exec
UPDATE platform.oauth_tokens SET revoked_at = coalesce(revoked_at, now())
WHERE request_id = sqlc.arg(request_id)::text
  AND (sqlc.arg(token_type)::text = '' OR token_type = sqlc.arg(token_type)::text);

-- name: RevokeOAuthTokensForApp :exec
UPDATE platform.oauth_tokens SET revoked_at = coalesce(revoked_at, now())
WHERE app_id = sqlc.arg(app_id)::text::uuid AND revoked_at IS NULL;

-- name: RevokeOAuthTokensNotInScopesForApp :exec
UPDATE platform.oauth_tokens SET revoked_at = coalesce(revoked_at, now())
WHERE app_id = sqlc.arg(app_id)::text::uuid
  AND revoked_at IS NULL
  AND NOT (scopes <@ sqlc.arg(allowed_scopes)::text[]);

-- name: RevokeOAuthTokensByTypeForApp :exec
UPDATE platform.oauth_tokens SET revoked_at = coalesce(revoked_at, now())
WHERE app_id = sqlc.arg(app_id)::text::uuid
  AND token_type = sqlc.arg(token_type)::text
  AND revoked_at IS NULL;

-- name: RevokeOAuthClientCredentialsTokensForApp :exec
UPDATE platform.oauth_tokens SET revoked_at = coalesce(revoked_at, now())
WHERE app_id = sqlc.arg(app_id)::text::uuid
  AND subject_user_id IS NULL
  AND revoked_at IS NULL;

-- name: RevokeOAuthUserTokensForApp :exec
UPDATE platform.oauth_tokens SET revoked_at = coalesce(revoked_at, now())
WHERE app_id = sqlc.arg(app_id)::text::uuid
  AND subject_user_id IS NOT NULL
  AND revoked_at IS NULL;

-- name: RevokeOAuthTokensForAppUser :exec
UPDATE platform.oauth_tokens SET revoked_at = coalesce(revoked_at, now())
WHERE app_id = sqlc.arg(app_id)::text::uuid AND subject_user_id = sqlc.arg(user_id)::text::uuid AND revoked_at IS NULL
  AND (cardinality(sqlc.arg(retained)::text[]) = 0 OR NOT (scopes <@ sqlc.arg(retained)::text[]));

-- name: RevokeOAuthTokensForUser :exec
UPDATE platform.oauth_tokens SET revoked_at = coalesce(revoked_at, now())
WHERE subject_user_id = sqlc.arg(user_id)::text::uuid AND revoked_at IS NULL;

-- name: ListOpenSchoolCourses :many
SELECT
    c.id::text AS id,
    c.short_code,
    c.course_code,
    c.name,
    c.english_name,
    c.credits,
    coalesce(cp.slug, '')::text AS campus,
    coalesce(d.name, '')::text AS department
FROM core.visible_courses c
LEFT JOIN core.campuses cp ON cp.id = c.campus_id AND cp.status = 'active'
LEFT JOIN core.departments d ON d.id = c.department_id AND d.status = 'active'
WHERE c.school_slug = sqlc.arg(school)::text
  AND (sqlc.arg(last_id)::text = '' OR c.id > sqlc.arg(last_id)::text::uuid)
ORDER BY c.id ASC
LIMIT sqlc.arg(page_size)::int;

-- name: ListOpenSchoolGroups :many
SELECT
    g.id::text AS id,
    g.short_code,
    g.school_slug AS school,
    g.campus_slug AS campus,
    g.kind,
    g.name,
    g.description,
    g.tags,
    g.join_mode,
    g.member_limit,
    g.member_count,
    g.updated_at
FROM core.visible_groups g
WHERE g.school_slug = sqlc.arg(school)::text
  AND (
      sqlc.arg(last_id)::text = ''
      OR (g.updated_at, g.id) < (sqlc.arg(last_time)::timestamptz, sqlc.arg(last_id)::text::uuid)
  )
ORDER BY g.updated_at DESC, g.id DESC
LIMIT sqlc.arg(page_size)::int;

-- name: CountAppOAuthWebhooks :one
SELECT count(*) FROM platform.oauth_webhooks WHERE app_id = sqlc.arg(app_id)::text::uuid;

-- name: CreateOAuthWebhook :one
INSERT INTO platform.oauth_webhooks (app_id, url, description, events, secret_prefix, secret_ciphertext, enabled)
VALUES (
    sqlc.arg(app_id)::text::uuid,
    sqlc.arg(url)::text,
    sqlc.arg(description)::text,
    sqlc.arg(events)::text[],
    sqlc.arg(secret_prefix)::text,
    sqlc.arg(secret_ciphertext)::bytea,
    true
)
RETURNING id::text AS id, app_id::text AS app_id, url, description, events, secret_prefix, enabled, revision, created_at, updated_at;

-- name: ListOAuthWebhooks :many
SELECT id::text AS id, app_id::text AS app_id, url, description, events, secret_prefix, enabled, revision, created_at, updated_at
FROM platform.oauth_webhooks
WHERE app_id = sqlc.arg(app_id)::text::uuid
ORDER BY created_at DESC, id DESC;

-- name: GetOAuthWebhookByIDAndApp :one
SELECT id::text AS id
FROM platform.oauth_webhooks
WHERE id = sqlc.arg(id)::text::uuid AND app_id = sqlc.arg(app_id)::text::uuid;

-- name: LockOAuthWebhook :one
SELECT id::text AS id, app_id::text AS app_id, url, description, events, secret_prefix, secret_ciphertext, enabled, revision, created_at, updated_at
FROM platform.oauth_webhooks
WHERE id = sqlc.arg(id)::text::uuid AND app_id = sqlc.arg(app_id)::text::uuid
FOR UPDATE;

-- name: UpdateOAuthWebhook :one
UPDATE platform.oauth_webhooks
SET description = sqlc.arg(description)::text,
    events = sqlc.arg(events)::text[],
    enabled = sqlc.arg(enabled)::boolean,
    revision = revision + 1,
    updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid AND app_id = sqlc.arg(app_id)::text::uuid AND revision = sqlc.arg(expected)::int
RETURNING id::text AS id, app_id::text AS app_id, url, description, events, secret_prefix, enabled, revision, created_at, updated_at;

-- name: RotateOAuthWebhookSecret :one
UPDATE platform.oauth_webhooks
SET secret_prefix = sqlc.arg(secret_prefix)::text,
    secret_ciphertext = sqlc.arg(secret_ciphertext)::bytea,
    revision = revision + 1,
    updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid AND app_id = sqlc.arg(app_id)::text::uuid
RETURNING id::text AS id, app_id::text AS app_id, url, description, events, secret_prefix, enabled, revision, created_at, updated_at;

-- name: DisableOAuthWebhooksForApp :exec
UPDATE platform.oauth_webhooks SET enabled = false, revision = revision + 1, updated_at = now()
WHERE app_id = sqlc.arg(app_id)::text::uuid AND enabled = true;

-- name: DeleteOAuthWebhook :execrows
DELETE FROM platform.oauth_webhooks
WHERE id = sqlc.arg(id)::text::uuid AND app_id = sqlc.arg(app_id)::text::uuid;

-- name: ListSubscribedOAuthWebhooks :many
SELECT id::text AS id
FROM platform.oauth_webhooks
WHERE app_id = sqlc.arg(app_id)::text::uuid
  AND enabled = true
  AND sqlc.arg(event_type)::text = ANY(events);

-- name: CreateOAuthWebhookDelivery :one
INSERT INTO platform.oauth_webhook_deliveries (webhook_id, app_id, event_type, payload, status)
VALUES (
    sqlc.arg(webhook_id)::text::uuid,
    sqlc.arg(app_id)::text::uuid,
    sqlc.arg(event_type)::text,
    sqlc.arg(payload)::jsonb,
    'pending'
)
RETURNING id::text AS id, webhook_id::text AS webhook_id, app_id::text AS app_id,
          event_type, status, attempt_count, http_status, error_code, created_at, delivered_at;

-- name: LoadOAuthWebhookDeliveryTarget :one
SELECT
    d.id::text AS id,
    d.webhook_id::text AS webhook_id,
    d.app_id::text AS app_id,
    d.event_type,
    d.payload,
    d.status,
    d.attempt_count,
    w.url,
    w.secret_ciphertext,
    w.enabled AS webhook_enabled,
    a.state AS app_state,
    (u.status <> 'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now()))::boolean AS owner_enabled
FROM platform.oauth_webhook_deliveries d
JOIN platform.oauth_webhooks w ON w.id = d.webhook_id
JOIN platform.oauth_apps a ON a.id = d.app_id
JOIN identity.users u ON u.id = a.owner_id
WHERE d.id = sqlc.arg(id)::text::uuid;

-- name: RecordOAuthWebhookDeliveryAttempt :exec
UPDATE platform.oauth_webhook_deliveries
SET status = sqlc.arg(status)::text,
    attempt_count = attempt_count + 1,
    http_status = sqlc.arg(http_status)::int,
    error_code = sqlc.arg(error_code)::text,
    delivered_at = CASE WHEN sqlc.arg(status)::text = 'delivered' THEN now() ELSE delivered_at END
WHERE id = sqlc.arg(id)::text::uuid;

-- name: ListOAuthWebhookDeliveries :many
SELECT id::text AS id, webhook_id::text AS webhook_id, app_id::text AS app_id,
       event_type, status, attempt_count, http_status, error_code, created_at, delivered_at
FROM platform.oauth_webhook_deliveries
WHERE webhook_id = sqlc.arg(webhook_id)::text::uuid AND app_id = sqlc.arg(app_id)::text::uuid
  AND (
      sqlc.arg(last_id)::text = ''
      OR (created_at, id) < (sqlc.arg(last_time)::timestamptz, sqlc.arg(last_id)::text::uuid)
  )
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_size)::int;

-- name: ExpireOAuthCodes :execrows
DELETE FROM platform.oauth_codes WHERE code_hash IN (
    SELECT code_hash FROM platform.oauth_codes
    WHERE expires_at < now() - interval '1 day'
    ORDER BY expires_at ASC LIMIT 1000
);

-- name: ExpireOAuthPKCE :execrows
DELETE FROM platform.oauth_pkce WHERE code_hash IN (
    SELECT code_hash FROM platform.oauth_pkce
    WHERE expires_at < now() - interval '1 day'
    ORDER BY expires_at ASC LIMIT 1000
);

-- name: ExpireOAuthPKCEChallenges :execrows
DELETE FROM platform.oauth_pkce_challenges WHERE (client_id, challenge_hash) IN (
    SELECT client_id, challenge_hash FROM platform.oauth_pkce_challenges
    WHERE expires_at < now() - interval '1 hour'
    ORDER BY expires_at ASC LIMIT 1000
);

-- name: ExpireOAuthTokens :execrows
DELETE FROM platform.oauth_tokens WHERE signature_hash IN (
    SELECT signature_hash FROM platform.oauth_tokens
    WHERE expires_at < now() - interval '7 days'
       OR (revoked_at IS NOT NULL AND revoked_at < now() - interval '7 days')
    ORDER BY expires_at ASC LIMIT 1000
);

-- name: ExpireOAuthWebhookDeliveries :execrows
DELETE FROM platform.oauth_webhook_deliveries WHERE id IN (
    SELECT id FROM platform.oauth_webhook_deliveries
    WHERE created_at < now() - interval '30 days'
    ORDER BY created_at ASC LIMIT 1000
);

-- name: ConsumeOAuthQuota :one
WITH app AS (
    SELECT id, daily_quota, rpm_limit FROM platform.oauth_apps
    WHERE client_id = sqlc.arg(client_id)::text AND state = 'active'
), upserted AS (
    INSERT INTO platform.oauth_daily_quotas AS q (app_id, day, used, rpm_minute, rpm_used)
    SELECT id, current_date, 1, date_trunc('minute', statement_timestamp()), 1 FROM app
    ON CONFLICT (app_id, day) DO UPDATE
    SET used = q.used + 1,
        rpm_used = CASE WHEN q.rpm_minute < excluded.rpm_minute THEN 1 ELSE q.rpm_used + 1 END,
        rpm_minute = greatest(q.rpm_minute, excluded.rpm_minute)
    WHERE q.used < (SELECT daily_quota FROM app)
      AND (q.rpm_minute < excluded.rpm_minute OR q.rpm_used < (SELECT rpm_limit FROM app))
    RETURNING used
)
SELECT EXISTS (SELECT FROM upserted)::boolean AS allowed,
       CASE WHEN EXISTS (
           SELECT FROM platform.oauth_daily_quotas q JOIN app ON app.id = q.app_id
           WHERE q.day = current_date AND q.used >= app.daily_quota
       ) THEN ceil(extract(epoch FROM (current_date + 1)::timestamptz - statement_timestamp()))
         ELSE 60 - floor(extract(second FROM statement_timestamp())) END::int AS retry_after;

-- name: UpdateAppDailyQuota :one
UPDATE platform.oauth_apps
SET daily_quota = sqlc.arg(daily_quota)::int,
    revision = revision + 1,
    updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid AND revision = sqlc.arg(expected)::int
RETURNING
    id::text AS id,
    owner_id::text AS owner_id,
    client_id, name, description, homepage_url, client_type,
    secret_prefix, redirect_uris, allowed_scopes, grant_types,
    daily_quota, state, decision_reason, revision, created_at, updated_at;

-- name: PruneOldDailyQuotas :execrows
DELETE FROM platform.oauth_daily_quotas WHERE ctid = ANY(ARRAY(
    SELECT ctid FROM platform.oauth_daily_quotas
    WHERE day < current_date - 90
    ORDER BY day ASC LIMIT 1000 FOR UPDATE SKIP LOCKED
));

-- name: InsertDeletionNotice :exec
INSERT INTO platform.oauth_deletion_notices(app_id, user_ref, reason, scopes)
VALUES (sqlc.arg(app_id)::text::uuid, sqlc.arg(user_ref)::text, 'grant_revoked', sqlc.arg(scopes)::text[]);

-- name: InsertDeletionNoticesForUser :exec
INSERT INTO platform.oauth_deletion_notices(app_id, user_ref, reason, scopes)
SELECT g.app_id, g.pairwise_subject, 'account_closed', g.scopes
FROM platform.oauth_user_grants g
WHERE g.user_id = sqlc.arg(uid)::text::uuid;

-- name: InsertDeletionNoticesForApp :exec
INSERT INTO platform.oauth_deletion_notices(app_id, user_ref, reason, scopes)
SELECT g.app_id, g.pairwise_subject, 'app_revoked', g.scopes
FROM platform.oauth_user_grants g
WHERE g.app_id = sqlc.arg(app_id)::text::uuid;

-- name: InsertRemovedScopeNotices :exec
INSERT INTO platform.oauth_deletion_notices(app_id, user_ref, reason, scopes)
SELECT g.app_id, g.pairwise_subject, 'grant_revoked',
       ARRAY(SELECT s FROM unnest(g.scopes) AS s WHERE NOT (s = ANY(sqlc.arg(retained)::text[])))
FROM platform.oauth_user_grants g
WHERE g.app_id = sqlc.arg(app_id)::text::uuid AND NOT (g.scopes <@ sqlc.arg(retained)::text[]);

-- name: ListAppDeletionNotices :many
SELECT
    id::text AS id, app_id::text AS app_id, user_ref, reason, scopes,
    acknowledgement, ack_note, acknowledged_at, created_at
FROM platform.oauth_deletion_notices
WHERE app_id = sqlc.arg(app_id)::text::uuid
  AND (sqlc.arg(status)::text = '' OR acknowledgement = sqlc.arg(status)::text)
  AND (sqlc.arg(last_id)::text = '' OR (created_at, id) < (sqlc.arg(last_time)::timestamptz, sqlc.arg(last_id)::text::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_size)::int;

-- name: GetDeletionNoticeForApp :one
SELECT
    id::text AS id, app_id::text AS app_id, user_ref, reason, scopes,
    acknowledgement, ack_note, acknowledged_at, created_at
FROM platform.oauth_deletion_notices
WHERE id = sqlc.arg(id)::text::uuid AND app_id = sqlc.arg(app_id)::text::uuid;

-- name: AcknowledgeDeletionNotice :one
UPDATE platform.oauth_deletion_notices
SET acknowledgement = sqlc.arg(acknowledgement)::text,
    ack_note = sqlc.arg(ack_note)::text,
    acknowledged_at = now()
WHERE id = sqlc.arg(id)::text::uuid
  AND app_id = sqlc.arg(app_id)::text::uuid
  AND CASE sqlc.arg(acknowledgement)::text
      WHEN 'received' THEN acknowledgement = 'pending'
      WHEN 'retention_exception' THEN acknowledgement = 'received'
      WHEN 'deleted' THEN acknowledgement IN ('pending','received','retention_exception')
      ELSE false END
RETURNING id::text AS id, app_id::text AS app_id, user_ref, reason, scopes,
    acknowledgement, ack_note, acknowledged_at, created_at;

-- name: ListOverdueNoticeApps :many
SELECT
    a.id::text AS app_id,
    a.client_id,
    a.name,
    a.state,
    count(n.id)::bigint AS pending_count,
    min(n.created_at)::timestamptz AS oldest_created_at
FROM platform.oauth_deletion_notices n
JOIN platform.oauth_apps a ON a.id = n.app_id
WHERE n.acknowledgement = 'pending'
  AND n.created_at <= now() - make_interval(days => sqlc.arg(older_than_days)::int)
GROUP BY a.id, a.client_id, a.name, a.state
ORDER BY min(n.created_at) ASC, a.id ASC;

-- name: ListOpenSchoolTeachers :many
SELECT
    t.id::text AS id,
    t.short_code,
    t.name,
    t.title,
    coalesce(cp.slug, '')::text AS campus,
    coalesce(d.name, '')::text AS department
FROM core.visible_teachers t
LEFT JOIN core.campuses cp ON cp.id = t.campus_id AND cp.status = 'active'
LEFT JOIN core.departments d ON d.id = t.department_id AND d.status = 'active'
WHERE t.school_slug = sqlc.arg(school)::text
  AND (sqlc.arg(last_id)::text = '' OR t.id > sqlc.arg(last_id)::text::uuid)
ORDER BY t.id ASC
LIMIT sqlc.arg(page_size)::int;

-- name: ListOpenSchoolReviews :many
SELECT
    r.id::text AS id,
    r.short_code,
    r.kind,
    r.target_kind,
    r.target_id::text AS target_id,
    coalesce(c.short_code, t.short_code, '')::text AS target_short_code,
    coalesce(c.name, t.name, '')::text AS target_name,
    r.title,
    r.body,
    r.ratings,
    r.assessment_method,
    r.upvotes,
    r.downvotes,
    r.reply_count,
    r.published_at,
    r.created_at
FROM core.visible_reviews r
LEFT JOIN core.courses c ON r.target_kind = 'course' AND c.id = r.target_id
LEFT JOIN core.teachers t ON r.target_kind = 'teacher' AND t.id = r.target_id
WHERE r.school_slug = sqlc.arg(school)::text
  AND r.kind <> 'reply'
  AND (sqlc.arg(last_id)::text = '' OR r.id < sqlc.arg(last_id)::text::uuid)
ORDER BY r.id DESC
LIMIT sqlc.arg(page_size)::int;

-- name: FailInterruptedWebhookDeliveries :exec
UPDATE platform.oauth_webhook_deliveries SET status='failed',error_code='delivery_result_unknown'
WHERE id=ANY(sqlc.arg(ids)::text[]::uuid[]) AND status IN ('pending','retrying');
