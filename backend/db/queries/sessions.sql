-- name: CreateBearer :one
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
INSERT INTO identity.sessions(user_id,grant_id,auth_kind,client_kind,device_label,csrf_token,token_hash,
 expires_at,refresh_token_hash,refresh_expires_at,token_family_id)
SELECT user_id,grant_id,'bearer',sqlc.arg(client_kind),sqlc.arg(device_label),'',sqlc.arg(token_hash),
 least(absolute_until,now()+sqlc.arg(access_seconds)::int*interval '1 second'),sqlc.arg(refresh_hash),
 least(absolute_until,now()+sqlc.arg(refresh_seconds)::int*interval '1 second'),coalesce(sqlc.narg(family)::uuid,uuidv7())
FROM chosen
RETURNING floor(extract(epoch FROM (expires_at-now())))::int AS access_life,
 floor(extract(epoch FROM (refresh_expires_at-now())))::int AS refresh_life;

-- Lock the account first, so revocation sees a concurrent rotation's successor.
-- name: LockTokenOwner :one
SELECT u.id::text AS uid FROM identity.users u JOIN identity.sessions s ON u.id=s.user_id
WHERE s.auth_kind='bearer' AND (s.refresh_token_hash=sqlc.arg(refresh_hash) OR s.token_hash=sqlc.arg(access_hash))
FOR NO KEY UPDATE OF u;

-- name: LockRefresh :one
SELECT s.id,s.grant_id,s.client_kind,s.device_label,s.token_family_id,s.rotated_at,s.push_handle,s.push_expires_at,
 (s.revoked_at IS NULL AND s.refresh_expires_at>clock_timestamp() AND u.status<>'disabled'
 AND (u.closure_effective_at IS NULL OR u.closure_effective_at>clock_timestamp()))::bool AS usable
FROM identity.sessions s JOIN identity.users u ON u.id=s.user_id
JOIN identity.session_grants g ON g.grant_id=s.grant_id
WHERE s.auth_kind='bearer' AND s.refresh_token_hash=$1 AND g.revoked_at IS NULL AND g.idle_until>clock_timestamp()
 AND g.absolute_until>clock_timestamp() FOR UPDATE OF g,s;

-- name: RotateSession :exec
UPDATE identity.sessions SET revoked_at=now(), push_handle=NULL, push_expires_at=NULL,rotated_at=now() WHERE id=$1;

-- name: RevokeFamily :exec
UPDATE identity.session_grants SET revoked_at=now(),revoke_reason='revoked',upstream_tokens_enc=NULL WHERE revoked_at IS NULL AND grant_id IN (SELECT grant_id FROM identity.sessions WHERE token_family_id=$1);

-- name: RevokeBearer :exec
UPDATE identity.session_grants SET revoked_at=now(),revoke_reason='revoked',upstream_tokens_enc=NULL WHERE revoked_at IS NULL AND grant_id IN (SELECT grant_id FROM identity.sessions WHERE auth_kind='bearer'
 AND (refresh_token_hash=sqlc.arg(refresh_hash) OR token_hash=sqlc.arg(access_hash)));

-- name: ListMySessions :many
SELECT s.id::text AS id,s.auth_kind,s.client_kind,s.device_label,s.created_at,
 least(coalesce(s.refresh_expires_at,s.expires_at),g.idle_until,g.absolute_until)::timestamptz AS expires_at
FROM identity.sessions s JOIN identity.session_grants g ON g.grant_id=s.grant_id
WHERE s.user_id=sqlc.arg(uid)::text::uuid AND s.revoked_at IS NULL AND g.revoked_at IS NULL
 AND least(coalesce(s.refresh_expires_at,s.expires_at),g.idle_until,g.absolute_until)>now() ORDER BY s.created_at DESC,s.id DESC;

-- name: RevokeMySession :execrows
UPDATE identity.session_grants SET revoked_at=now(),revoke_reason='revoked',upstream_tokens_enc=NULL WHERE revoked_at IS NULL AND user_id=sqlc.arg(uid)::text::uuid AND grant_id=(SELECT grant_id FROM identity.sessions WHERE id=sqlc.arg(sid)::text::uuid);

-- name: RevokeOtherSessions :exec
UPDATE identity.session_grants SET revoked_at=now(),revoke_reason='revoked',upstream_tokens_enc=NULL WHERE revoked_at IS NULL AND user_id=sqlc.arg(uid)::text::uuid AND grant_id <>(SELECT grant_id FROM identity.sessions WHERE id=sqlc.arg(sid)::text::uuid);

-- name: IssueExchangeCode :exec
INSERT INTO identity.auth_exchange_codes(user_id,grant_id,code_hash,client_kind,purpose,redirect_uri,code_challenge,expires_at)
VALUES(sqlc.arg(uid)::text::uuid,sqlc.narg(grant_ref)::uuid,$1,$2,$3,$4,$5,clock_timestamp()+interval '60 seconds');

-- name: LockExchangeOwner :one
SELECT u.id::text AS uid FROM identity.users u JOIN identity.auth_exchange_codes c ON u.id=c.user_id
WHERE c.code_hash=$1 AND c.purpose=$2 FOR NO KEY UPDATE OF u;

-- name: ConsumeExchangeCode :execrows
UPDATE identity.auth_exchange_codes SET used_at=clock_timestamp()
WHERE code_hash=$1 AND purpose=$2 AND client_kind=$3 AND redirect_uri=$4 AND code_challenge=$5
 AND used_at IS NULL AND expires_at>clock_timestamp()
 AND (grant_id IS NULL OR grant_id IN (SELECT grant_id FROM identity.session_grants WHERE revoked_at IS NULL AND idle_until>now() AND absolute_until>now()));

-- name: ExchangeGrant :one
SELECT grant_id FROM identity.auth_exchange_codes WHERE code_hash=$1;

-- name: BindWechat :exec
INSERT INTO identity.user_identities(user_id,issuer,subject) VALUES(sqlc.arg(uid)::text::uuid,'wechat_mp',$1);

-- name: ExpireExchangeCodes :execrows
DELETE FROM identity.auth_exchange_codes WHERE id IN (
 SELECT id FROM identity.auth_exchange_codes WHERE expires_at<=now()-interval '24 hours'
 OR used_at<=now()-interval '24 hours' ORDER BY expires_at LIMIT 1000 FOR UPDATE SKIP LOCKED);

-- name: DeleteUserExchangeCodes :exec
DELETE FROM identity.auth_exchange_codes WHERE user_id=sqlc.arg(uid)::text::uuid;

-- name: ListUserSessionsAdmin :many
SELECT s.id::text AS id,s.auth_kind,s.client_kind,s.device_label,s.created_at,
 least(coalesce(s.refresh_expires_at,s.expires_at),g.idle_until,g.absolute_until)::timestamptz AS expires_at
FROM identity.sessions s JOIN identity.session_grants g ON g.grant_id=s.grant_id
WHERE s.user_id=sqlc.arg(uid)::text::uuid AND s.revoked_at IS NULL AND g.revoked_at IS NULL
 AND least(coalesce(s.refresh_expires_at,s.expires_at),g.idle_until,g.absolute_until)>now() ORDER BY s.created_at DESC,s.id DESC;

-- name: AdminRevokeSession :execrows
UPDATE identity.session_grants SET revoked_at=now(),revoke_reason='revoked',upstream_tokens_enc=NULL WHERE revoked_at IS NULL AND user_id=sqlc.arg(uid)::text::uuid AND grant_id=(SELECT grant_id FROM identity.sessions WHERE id=sqlc.arg(sid)::text::uuid);

-- name: AdminRevokeAllUserSessions :execrows
UPDATE identity.session_grants SET revoked_at=now(),revoke_reason='revoked',upstream_tokens_enc=NULL WHERE revoked_at IS NULL AND user_id=sqlc.arg(uid)::text::uuid;

-- name: SetPushRegistration :execrows
UPDATE identity.sessions SET push_handle=sqlc.narg(handle)::bytea,
 push_expires_at=CASE WHEN sqlc.narg(handle)::bytea IS NULL THEN NULL ELSE clock_timestamp()+interval '24 hours' END
WHERE id=sqlc.arg(sid)::text::uuid AND user_id=sqlc.arg(uid)::text::uuid
 AND grant_id IN (SELECT grant_id FROM identity.session_grants WHERE revoked_at IS NULL AND idle_until>now() AND absolute_until>now()) AND client_kind='native' AND auth_kind='bearer' AND revoked_at IS NULL AND expires_at>clock_timestamp();

-- name: RestorePushRegistration :exec
UPDATE identity.sessions SET push_handle=$1,push_expires_at=$2
WHERE token_family_id=$3 AND revoked_at IS NULL AND client_kind='native' AND $2>clock_timestamp();

-- name: ClearUserPushRegistrations :exec
UPDATE identity.sessions SET push_handle=NULL, push_expires_at=NULL
WHERE user_id=sqlc.arg(uid)::text::uuid AND push_handle IS NOT NULL;

-- name: ActivePushRegistrations :many
SELECT push_handle FROM identity.sessions
WHERE user_id=sqlc.arg(uid)::text::uuid AND revoked_at IS NULL AND push_handle IS NOT NULL
 AND grant_id IN (SELECT grant_id FROM identity.session_grants WHERE revoked_at IS NULL AND idle_until>now() AND absolute_until>now()) AND refresh_expires_at>clock_timestamp() AND push_expires_at>clock_timestamp()
ORDER BY id;

-- name: ExpirePushRegistrations :execrows
UPDATE identity.sessions SET push_handle=NULL,push_expires_at=NULL WHERE id IN (
 SELECT id FROM identity.sessions WHERE push_handle IS NOT NULL AND push_expires_at<=now()
 ORDER BY push_expires_at LIMIT 1000 FOR UPDATE SKIP LOCKED);

-- name: TouchGrant :execrows
UPDATE identity.session_grants g SET last_active_at=now(),idle_until=least(absolute_until,now()+sqlc.arg(idle_us)::bigint*interval '1 microsecond')
WHERE g.grant_id=sqlc.arg(gid)::text::uuid AND g.revoked_at IS NULL AND g.idle_until>now() AND g.absolute_until>now()
 AND g.last_active_at<=now()-sqlc.arg(renew_us)::bigint*interval '1 microsecond'
 AND EXISTS (SELECT FROM identity.sessions s WHERE s.id=sqlc.arg(sid)::text::uuid AND s.grant_id=g.grant_id AND s.revoked_at IS NULL
 AND CASE WHEN sqlc.arg(refreshing)::boolean THEN s.refresh_expires_at ELSE s.expires_at END>now());

-- name: ExpireSessionGrants :execrows
DELETE FROM identity.session_grants WHERE grant_id IN (
 SELECT g.grant_id FROM identity.session_grants g WHERE least(g.idle_until,g.absolute_until,g.revoked_at)<now()-interval '7 days'
 AND NOT EXISTS(SELECT FROM identity.sessions s WHERE s.grant_id=g.grant_id)
 AND NOT EXISTS(SELECT FROM identity.auth_exchange_codes c WHERE c.grant_id=g.grant_id)
 LIMIT 1000 FOR UPDATE SKIP LOCKED);

-- name: ExpireIntents :execrows
DELETE FROM identity.login_intents WHERE flow_hash IN (SELECT flow_hash FROM identity.login_intents WHERE expires_at<=now() LIMIT 1000 FOR UPDATE SKIP LOCKED);

-- name: ExpireFences :execrows
DELETE FROM identity.provider_fences WHERE (issuer,subject) IN (SELECT issuer,subject FROM identity.provider_fences WHERE expires_at<=now() LIMIT 1000 FOR UPDATE SKIP LOCKED);
