-- +goose Up
-- The volatile default generates a separate, random subject for each existing
-- grant as well as new grants. Refresh and incremental consent keep that value.
ALTER TABLE platform.oauth_user_grants
    ADD COLUMN pairwise_subject text NOT NULL DEFAULT ('sub_' || gen_random_uuid()::text),
    ADD CONSTRAINT oauth_grant_subject_format CHECK (pairwise_subject ~ '^sub_[0-9a-f-]{36}$'),
    ADD CONSTRAINT oauth_grant_subject_unique UNIQUE (app_id, pairwise_subject);

ALTER TABLE platform.oauth_apps ADD COLUMN rpm_limit integer NOT NULL DEFAULT 60 CHECK (rpm_limit > 0);
ALTER TABLE platform.oauth_daily_quotas
    ADD COLUMN rpm_minute timestamptz NOT NULL DEFAULT date_trunc('minute', now()),
    ADD COLUMN rpm_used integer NOT NULL DEFAULT 0 CHECK (rpm_used >= 0);

ALTER TABLE platform.oauth_deletion_notices
    ADD COLUMN scopes text[] NOT NULL DEFAULT '{}',
    DROP CONSTRAINT oauth_deletion_notices_acknowledgement_check,
    ADD CONSTRAINT oauth_deletion_notices_acknowledgement_check
        CHECK (acknowledgement IN ('pending','received','retention_exception','deleted'));

-- The relational subject_user_id is internal. Rewrite stored protocol sessions
-- in place so that even an outstanding code or refresh cannot emit the old ID.
UPDATE platform.oauth_codes c SET session_data = (c.session_data - 'username') ||
    jsonb_build_object('subject', coalesce((SELECT g.pairwise_subject FROM platform.oauth_user_grants g
        WHERE g.app_id = c.app_id AND g.user_id = c.subject_user_id), ''));
UPDATE platform.oauth_pkce p SET session_data = (p.session_data - 'username') ||
    jsonb_build_object('subject', coalesce((SELECT g.pairwise_subject FROM platform.oauth_user_grants g
        WHERE g.app_id = p.app_id AND g.user_id = p.subject_user_id), ''));
UPDATE platform.oauth_tokens t SET session_data = (t.session_data - 'username') ||
    jsonb_build_object('subject', coalesce((SELECT g.pairwise_subject FROM platform.oauth_user_grants g
        WHERE g.app_id = t.app_id AND g.user_id = t.subject_user_id), ''))
WHERE t.subject_user_id IS NOT NULL;

-- Old revocations often have no grant left. Give each such pair one opaque
-- reference shared by notices and queued retries, without recreating a grant.
-- No historical scope set was recorded, so keep it explicitly empty.
WITH old_refs AS (
    SELECT app_id, user_ref FROM platform.oauth_deletion_notices
    UNION
    SELECT app_id, payload #>> '{data,user_id}' FROM platform.oauth_webhook_deliveries
    WHERE event_type = 'oauth.grant.revoked' AND payload #>> '{data,user_id}' IS NOT NULL
), subjects AS MATERIALIZED (
    SELECT r.*, coalesce(g.pairwise_subject, 'sub_' || gen_random_uuid()::text) AS sub
    FROM old_refs r LEFT JOIN platform.oauth_user_grants g
        ON g.app_id = r.app_id AND g.user_id::text = r.user_ref
), rewritten AS (
    UPDATE platform.oauth_deletion_notices n SET user_ref = s.sub
    FROM subjects s WHERE n.app_id = s.app_id AND n.user_ref = s.user_ref
)
UPDATE platform.oauth_webhook_deliveries d
SET payload = jsonb_set(d.payload, '{data}', jsonb_build_object('app_id', d.app_id, 'sub', s.sub, 'scopes', '[]'::jsonb))
FROM subjects s
WHERE d.event_type = 'oauth.grant.revoked' AND d.app_id = s.app_id AND d.payload #>> '{data,user_id}' = s.user_ref;

ALTER TABLE platform.oauth_deletion_notices
    ADD CONSTRAINT oauth_notice_subject_format CHECK (user_ref ~ '^sub_[0-9a-f-]{36}$');

-- +goose Down
-- Do not reconstruct internal identifiers in external payloads or silently
-- discard an in-progress receipt that the previous schema cannot represent.
ALTER TABLE platform.oauth_deletion_notices
    DROP CONSTRAINT oauth_notice_subject_format,
    DROP CONSTRAINT oauth_deletion_notices_acknowledgement_check,
    ADD CONSTRAINT oauth_deletion_notices_acknowledgement_check
        CHECK (acknowledgement IN ('pending','retention_exception','deleted')),
    DROP COLUMN scopes;
ALTER TABLE platform.oauth_daily_quotas DROP COLUMN rpm_minute, DROP COLUMN rpm_used;
ALTER TABLE platform.oauth_apps DROP COLUMN rpm_limit;
ALTER TABLE platform.oauth_user_grants DROP COLUMN pairwise_subject;
