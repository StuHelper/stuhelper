-- name: Seed :exec
WITH created AS (
    INSERT INTO identity.users(username,display_name,password_hash)
    SELECT $1,$2,$3 WHERE NOT EXISTS (
        SELECT FROM identity.user_identities WHERE issuer='local' AND subject=$1
    )
    ON CONFLICT (username) DO NOTHING RETURNING id, username
), linked AS (
    INSERT INTO identity.user_identities(user_id,issuer,subject)
    SELECT id,'local',username FROM created RETURNING user_id,subject
)
INSERT INTO platform.role_bindings(user_id,role_id)
SELECT user_id,r.id FROM linked,platform.roles r WHERE subject='admin' AND r.code='super_admin';

-- name: Credentials :one
SELECT id, password_hash FROM identity.users
WHERE username=$1 AND password_hash IS NOT NULL AND status <> 'disabled'
AND (closure_effective_at IS NULL OR closure_effective_at > now());

-- name: Login :execrows
WITH locked AS MATERIALIZED (
 SELECT id FROM identity.users WHERE id=sqlc.arg(uid)::text::uuid AND status<>'disabled'
 AND (closure_effective_at IS NULL OR closure_effective_at>clock_timestamp()) FOR NO KEY UPDATE
), fresh AS (
 INSERT INTO identity.session_grants(user_id,idle_until,absolute_until)
 SELECT id,now()+least(sqlc.arg(idle_us)::bigint,sqlc.arg(absolute_us)::bigint)*interval '1 microsecond',
 now()+sqlc.arg(absolute_us)::bigint*interval '1 microsecond' FROM locked WHERE sqlc.narg(grant_ref)::uuid IS NULL
 RETURNING user_id,grant_id,absolute_until
), chosen AS (
 SELECT * FROM fresh UNION ALL
 SELECT g.user_id,g.grant_id,g.absolute_until FROM identity.session_grants g JOIN locked l ON l.id=g.user_id
 WHERE g.grant_id=sqlc.narg(grant_ref)::uuid AND g.revoked_at IS NULL AND g.idle_until>clock_timestamp() AND g.absolute_until>clock_timestamp()
)
INSERT INTO identity.sessions(user_id,grant_id,token_hash,csrf_token,expires_at)
SELECT user_id,grant_id,sqlc.arg(token_hash)::bytea,sqlc.arg(csrf_token)::text,absolute_until FROM chosen;

-- name: LookupCookie :one
SELECT u.id::text AS uid, u.username, u.display_name, u.closure_effective_at, s.csrf_token, s.id::text AS session_id, s.client_kind,
 g.grant_id::text AS grant_ref,g.absolute_until,g.last_active_at,g.upstream_confirmed_at,now()::timestamptz AS checked_at
FROM identity.sessions s JOIN identity.session_grants g ON g.grant_id=s.grant_id AND g.revoked_at IS NULL AND g.idle_until>now() AND g.absolute_until>now() JOIN identity.users u ON u.id=s.user_id
WHERE s.auth_kind='cookie' AND s.token_hash=$1 AND s.expires_at>now() AND s.revoked_at IS NULL
AND u.status <> 'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now());

-- name: LookupBearer :one
SELECT u.id::text AS uid, u.username, u.display_name, u.closure_effective_at, s.csrf_token, s.id::text AS session_id, s.client_kind,
 g.grant_id::text AS grant_ref,g.absolute_until,g.last_active_at,g.upstream_confirmed_at,now()::timestamptz AS checked_at
FROM identity.sessions s JOIN identity.session_grants g ON g.grant_id=s.grant_id AND g.revoked_at IS NULL AND g.idle_until>now() AND g.absolute_until>now() JOIN identity.users u ON u.id=s.user_id
WHERE s.auth_kind='bearer' AND s.token_hash=$1 AND s.expires_at>now() AND s.revoked_at IS NULL
AND u.status <> 'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now());

-- name: Logout :execrows
UPDATE identity.session_grants SET revoked_at=now(),revoke_reason='logout',upstream_tokens_enc=NULL
WHERE grant_id=(SELECT grant_id FROM identity.sessions WHERE token_hash=$1 AND revoked_at IS NULL) AND revoked_at IS NULL;

-- name: FindIdentity :one
SELECT u.id, u.status <> 'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now()) AS enabled
FROM identity.user_identities i JOIN identity.users u ON i.user_id=u.id
WHERE i.issuer=$1 AND i.subject=$2;

-- name: RegisterIdentity :one
WITH created AS (
    INSERT INTO identity.users(username,display_name) VALUES ($1,'User') RETURNING id
)
INSERT INTO identity.user_identities(user_id,issuer,subject)
SELECT id,$2,$3 FROM created RETURNING user_id;

-- name: Accepted :one
SELECT EXISTS(SELECT FROM identity.legal_consents
WHERE user_id=sqlc.arg(uid)::text::uuid AND document_key='terms' AND version=$1);

-- name: Accept :exec
INSERT INTO identity.legal_consents(user_id,document_key,version)
VALUES (sqlc.arg(uid)::text::uuid,'terms',$1) ON CONFLICT DO NOTHING;
