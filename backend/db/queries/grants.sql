-- name: LockSubject :exec
SELECT pg_advisory_xact_lock(hashtextextended(jsonb_build_array(sqlc.arg(issuer)::text,sqlc.arg(subject)::text)::text,0));

-- name: StartIntent :one
INSERT INTO identity.login_intents(flow_hash,issuer,subject,provider_name,expires_at)
VALUES($1,$2,$3,$4,clock_timestamp()+interval '20 seconds') RETURNING started_at;

-- name: FinishIntent :execrows
DELETE FROM identity.login_intents i WHERE flow_hash=$1 AND i.issuer=$2 AND i.subject=$3 AND invalidated_at IS NULL
 AND i.expires_at>clock_timestamp() AND NOT EXISTS (SELECT FROM identity.provider_fences f WHERE f.issuer=i.issuer AND f.subject=i.subject AND f.revoke_through>=i.started_at);

-- name: NewProviderGrant :one
INSERT INTO identity.session_grants(grant_id,user_id,issuer,subject,provider_name,upstream_confirmed_at,phone_auth_at,
 upstream_tokens_enc,idle_until,absolute_until)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,now()+least(sqlc.arg(idle_us)::bigint,sqlc.arg(absolute_us)::bigint)*interval '1 microsecond',
 now()+sqlc.arg(absolute_us)::bigint*interval '1 microsecond') RETURNING absolute_until;

-- name: StepUpGrant :execrows
UPDATE identity.session_grants g SET phone_auth_at=$1,upstream_confirmed_at=$2,upstream_tokens_enc=$3,
 recheck_lease_owner=NULL,recheck_lease_until=NULL,retry_at=NULL
WHERE g.grant_id=sqlc.arg(gid)::text::uuid AND g.user_id=$4 AND g.issuer=$5 AND g.subject=$6
 AND g.revoked_at IS NULL AND g.idle_until>clock_timestamp() AND g.absolute_until>clock_timestamp()
 AND g.upstream_confirmed_at<=$2 AND EXISTS(SELECT FROM identity.sessions s WHERE s.grant_id=g.grant_id
 AND s.id=sqlc.arg(sid)::text::uuid AND s.token_hash=sqlc.arg(cookie_hash)::bytea AND s.auth_kind='cookie'
 AND s.revoked_at IS NULL AND s.expires_at>clock_timestamp());

-- name: ClaimRecheck :one
UPDATE identity.session_grants SET recheck_lease_owner=uuidv7(),recheck_lease_until=clock_timestamp()+interval '20 seconds'
WHERE grant_id=sqlc.arg(gid)::text::uuid AND upstream_confirmed_at=$1 AND revoked_at IS NULL AND idle_until>now() AND absolute_until>now()
 AND (retry_at IS NULL OR retry_at<=now()) AND (recheck_lease_until IS NULL OR recheck_lease_until<=now())
RETURNING *,clock_timestamp()::timestamptz AS started;

-- name: SaveSessionRefresh :execrows
UPDATE identity.session_grants SET upstream_tokens_enc=$1 WHERE grant_id=$2 AND recheck_lease_owner=$3
 AND recheck_lease_until>clock_timestamp() AND revoked_at IS NULL AND idle_until>clock_timestamp() AND absolute_until>clock_timestamp();

-- name: ConfirmRecheck :execrows
UPDATE identity.session_grants g SET upstream_tokens_enc=$1,upstream_confirmed_at=$2,recheck_lease_owner=NULL,recheck_lease_until=NULL,retry_at=NULL
WHERE g.grant_id=$3 AND g.recheck_lease_owner=$4 AND g.recheck_lease_until>clock_timestamp() AND g.revoked_at IS NULL
 AND g.idle_until>clock_timestamp() AND g.absolute_until>clock_timestamp()
 AND NOT EXISTS (SELECT FROM identity.provider_fences f WHERE f.issuer=g.issuer AND f.subject=g.subject AND f.revoke_through>=$2);

-- name: FailRecheck :exec
UPDATE identity.session_grants SET retry_at=clock_timestamp()+interval '30 seconds',recheck_lease_owner=NULL,recheck_lease_until=NULL,
 revoked_at=CASE WHEN sqlc.arg(denied)::bool THEN now() END,
 revoke_reason=CASE WHEN sqlc.arg(denied)::bool THEN 'upstream_denied' END,
 upstream_tokens_enc=CASE WHEN sqlc.arg(denied)::bool THEN NULL ELSE upstream_tokens_enc END
WHERE grant_id=$1 AND recheck_lease_owner=$2 AND recheck_lease_until>clock_timestamp() AND revoked_at IS NULL;

-- name: GrantHealth :one
SELECT upstream_confirmed_at,clock_timestamp()::timestamptz AS checked_at FROM identity.session_grants
WHERE grant_id=sqlc.arg(gid)::text::uuid AND revoked_at IS NULL AND idle_until>clock_timestamp() AND absolute_until>clock_timestamp();

-- name: LogoutHint :one
SELECT grant_id,user_id,upstream_tokens_enc FROM identity.session_grants
WHERE grant_id=sqlc.arg(gid)::text::uuid AND revoked_at IS NULL FOR UPDATE;

-- name: RefreshGrantHealth :one
SELECT g.grant_id::text AS grant_ref,g.upstream_confirmed_at,now()::timestamptz AS checked_at
FROM identity.sessions s JOIN identity.session_grants g ON g.grant_id=s.grant_id
WHERE s.refresh_token_hash=$1 AND s.revoked_at IS NULL AND s.refresh_expires_at>now()
 AND g.revoked_at IS NULL AND g.idle_until>now() AND g.absolute_until>now();
