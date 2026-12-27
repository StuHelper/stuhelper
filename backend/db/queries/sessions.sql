-- name: CreateBearer :execrows
WITH locked AS MATERIALIZED (
 SELECT id,status,closure_effective_at FROM identity.users WHERE id=sqlc.arg(uid)::text::uuid FOR NO KEY UPDATE
)
INSERT INTO identity.sessions(user_id,auth_kind,client_kind,device_label,csrf_token,token_hash,
 expires_at,refresh_token_hash,refresh_expires_at,token_family_id)
SELECT id,'bearer',sqlc.arg(client_kind),sqlc.arg(device_label),'',sqlc.arg(token_hash),
 now()+sqlc.arg(access_seconds)::int*interval '1 second',sqlc.arg(refresh_hash),
 now()+sqlc.arg(refresh_seconds)::int*interval '1 second',coalesce(sqlc.narg(family)::uuid,uuidv7())
FROM locked WHERE status<>'disabled' AND (closure_effective_at IS NULL OR closure_effective_at>clock_timestamp());

-- Lock the account first, so revocation sees a concurrent rotation's successor.
-- name: LockTokenOwner :one
SELECT u.id::text AS uid FROM identity.users u JOIN identity.sessions s ON u.id=s.user_id
WHERE s.auth_kind='bearer' AND (s.refresh_token_hash=sqlc.arg(refresh_hash) OR s.token_hash=sqlc.arg(access_hash))
FOR NO KEY UPDATE OF u;

-- name: LockRefresh :one
SELECT s.id,s.client_kind,s.device_label,s.token_family_id,s.rotated_at,s.push_handle,s.push_expires_at,
 (s.revoked_at IS NULL AND s.refresh_expires_at>clock_timestamp() AND u.status<>'disabled'
 AND (u.closure_effective_at IS NULL OR u.closure_effective_at>clock_timestamp()))::bool AS usable
FROM identity.sessions s JOIN identity.users u ON u.id=s.user_id
WHERE s.auth_kind='bearer' AND s.refresh_token_hash=$1 FOR UPDATE OF s;

-- name: RotateSession :exec
UPDATE identity.sessions SET revoked_at=now(), push_handle=NULL, push_expires_at=NULL,rotated_at=now() WHERE id=$1;

-- name: RevokeFamily :exec
UPDATE identity.sessions SET revoked_at=now(), push_handle=NULL, push_expires_at=NULL WHERE token_family_id=$1 AND revoked_at IS NULL;

-- name: RevokeBearer :exec
UPDATE identity.sessions SET revoked_at=now(), push_handle=NULL, push_expires_at=NULL WHERE auth_kind='bearer' AND revoked_at IS NULL
 AND token_family_id IN (SELECT token_family_id FROM identity.sessions src WHERE auth_kind='bearer'
 AND (src.refresh_token_hash=sqlc.arg(refresh_hash) OR src.token_hash=sqlc.arg(access_hash)));

-- name: ListMySessions :many
SELECT id::text AS id,auth_kind,client_kind,device_label,created_at,coalesce(refresh_expires_at,expires_at)::timestamptz AS expires_at
FROM identity.sessions WHERE user_id=sqlc.arg(uid)::text::uuid AND revoked_at IS NULL
 AND coalesce(refresh_expires_at,expires_at)>now() ORDER BY created_at DESC;

-- name: RevokeMySession :execrows
UPDATE identity.sessions SET revoked_at=now(), push_handle=NULL, push_expires_at=NULL
WHERE user_id=sqlc.arg(uid)::text::uuid AND revoked_at IS NULL
 AND (id=sqlc.arg(sid)::text::uuid OR token_family_id=(SELECT token_family_id FROM identity.sessions
 WHERE id=sqlc.arg(sid)::text::uuid AND user_id=sqlc.arg(uid)::text::uuid));

-- name: RevokeOtherSessions :exec
UPDATE identity.sessions SET revoked_at=now(), push_handle=NULL, push_expires_at=NULL WHERE user_id=sqlc.arg(uid)::text::uuid AND revoked_at IS NULL
 AND id<>sqlc.arg(sid)::text::uuid;

-- name: IssueExchangeCode :exec
INSERT INTO identity.auth_exchange_codes(user_id,code_hash,client_kind,purpose,redirect_uri,code_challenge,expires_at)
VALUES(sqlc.arg(uid)::text::uuid,$1,$2,$3,$4,$5,clock_timestamp()+interval '60 seconds');

-- name: LockExchangeOwner :one
SELECT u.id::text AS uid FROM identity.users u JOIN identity.auth_exchange_codes c ON u.id=c.user_id
WHERE c.code_hash=$1 AND c.purpose=$2 FOR NO KEY UPDATE OF u;

-- name: ConsumeExchangeCode :execrows
UPDATE identity.auth_exchange_codes SET used_at=clock_timestamp()
WHERE code_hash=$1 AND purpose=$2 AND client_kind=$3 AND redirect_uri=$4 AND code_challenge=$5
 AND used_at IS NULL AND expires_at>clock_timestamp();

-- name: BindWechat :exec
INSERT INTO identity.user_identities(user_id,issuer,subject) VALUES(sqlc.arg(uid)::text::uuid,'wechat_mp',$1);

-- name: ExpireExchangeCodes :execrows
DELETE FROM identity.auth_exchange_codes WHERE id IN (
 SELECT id FROM identity.auth_exchange_codes WHERE expires_at<=now()-interval '24 hours'
 OR used_at<=now()-interval '24 hours' ORDER BY expires_at LIMIT 1000 FOR UPDATE SKIP LOCKED);

-- name: DeleteUserExchangeCodes :exec
DELETE FROM identity.auth_exchange_codes WHERE user_id=sqlc.arg(uid)::text::uuid;

-- name: ListUserSessionsAdmin :many
SELECT id::text AS id, auth_kind, client_kind, device_label, created_at,
    coalesce(refresh_expires_at, expires_at)::timestamptz AS expires_at
FROM identity.sessions
WHERE user_id = sqlc.arg(uid)::text::uuid
  AND revoked_at IS NULL
  AND coalesce(refresh_expires_at, expires_at) > now()
ORDER BY created_at DESC, id DESC;

-- name: AdminRevokeSession :execrows
UPDATE identity.sessions SET revoked_at = now(), push_handle=NULL, push_expires_at=NULL
WHERE user_id = sqlc.arg(uid)::text::uuid
  AND revoked_at IS NULL
  AND (
      id = sqlc.arg(sid)::text::uuid
      OR token_family_id = (
          SELECT token_family_id FROM identity.sessions
          WHERE id = sqlc.arg(sid)::text::uuid AND user_id = sqlc.arg(uid)::text::uuid
      )
  );

-- name: AdminRevokeAllUserSessions :execrows
UPDATE identity.sessions SET revoked_at = now(), push_handle=NULL, push_expires_at=NULL
WHERE user_id = sqlc.arg(uid)::text::uuid AND revoked_at IS NULL;

-- name: SetPushRegistration :execrows
UPDATE identity.sessions SET push_handle=sqlc.narg(handle)::bytea,
 push_expires_at=CASE WHEN sqlc.narg(handle)::bytea IS NULL THEN NULL ELSE clock_timestamp()+interval '24 hours' END
WHERE id=sqlc.arg(sid)::text::uuid AND user_id=sqlc.arg(uid)::text::uuid
 AND client_kind='native' AND auth_kind='bearer' AND revoked_at IS NULL AND expires_at>clock_timestamp();

-- name: RestorePushRegistration :exec
UPDATE identity.sessions SET push_handle=$1,push_expires_at=$2
WHERE token_family_id=$3 AND revoked_at IS NULL AND client_kind='native' AND $2>clock_timestamp();

-- name: ClearUserPushRegistrations :exec
UPDATE identity.sessions SET push_handle=NULL, push_expires_at=NULL
WHERE user_id=sqlc.arg(uid)::text::uuid AND push_handle IS NOT NULL;

-- name: ActivePushRegistrations :many
SELECT push_handle FROM identity.sessions
WHERE user_id=sqlc.arg(uid)::text::uuid AND revoked_at IS NULL AND push_handle IS NOT NULL
 AND refresh_expires_at>clock_timestamp() AND push_expires_at>clock_timestamp()
ORDER BY id;

-- name: ExpirePushRegistrations :execrows
UPDATE identity.sessions SET push_handle=NULL,push_expires_at=NULL WHERE id IN (
 SELECT id FROM identity.sessions WHERE push_handle IS NOT NULL AND push_expires_at<=now()
 ORDER BY push_expires_at LIMIT 1000 FOR UPDATE SKIP LOCKED);
