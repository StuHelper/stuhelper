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
    SELECT u.id,u.status,u.closure_effective_at FROM identity.users u
    WHERE u.id=sqlc.arg(user_id) FOR NO KEY UPDATE
)
INSERT INTO identity.sessions(user_id,token_hash,csrf_token,expires_at)
SELECT id,sqlc.arg(token_hash)::bytea,sqlc.arg(csrf_token)::text,now()+interval '12 hours'
FROM locked WHERE status <> 'disabled'
    AND (closure_effective_at IS NULL OR closure_effective_at > clock_timestamp());

-- name: LookupCookie :one
SELECT u.id::text AS uid, u.username, u.display_name, u.closure_effective_at, s.csrf_token, s.id::text AS session_id, s.client_kind
FROM identity.sessions s JOIN identity.users u ON u.id=s.user_id
WHERE s.auth_kind='cookie' AND s.token_hash=$1 AND s.expires_at>now() AND s.revoked_at IS NULL
AND u.status <> 'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now());

-- name: LookupBearer :one
SELECT u.id::text AS uid, u.username, u.display_name, u.closure_effective_at, s.csrf_token, s.id::text AS session_id, s.client_kind
FROM identity.sessions s JOIN identity.users u ON u.id=s.user_id
WHERE s.auth_kind='bearer' AND s.token_hash=$1 AND s.expires_at>now() AND s.revoked_at IS NULL
AND u.status <> 'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now());

-- name: Logout :exec
UPDATE identity.sessions SET revoked_at=now(), push_handle=NULL, push_expires_at=NULL WHERE token_hash=$1 AND revoked_at IS NULL;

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
