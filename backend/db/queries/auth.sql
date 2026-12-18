-- name: Seed :exec
INSERT INTO identity.users(username,display_name,role,password_hash)
VALUES ($1,$2,$3,$4) ON CONFLICT (username) DO NOTHING;

-- name: Credentials :one
SELECT id, password_hash FROM identity.users WHERE username=$1;

-- name: Login :exec
INSERT INTO identity.sessions(user_id,token_hash,csrf_token,expires_at)
VALUES ($1,$2,$3,now()+interval '12 hours');

-- name: Lookup :one
SELECT u.id::text AS uid, u.display_name, u.role, s.csrf_token
FROM identity.sessions s JOIN identity.users u ON u.id=s.user_id
WHERE s.token_hash=$1 AND s.expires_at>now() AND s.revoked_at IS NULL;

-- name: Logout :exec
UPDATE identity.sessions SET revoked_at=now() WHERE token_hash=$1 AND revoked_at IS NULL;
