-- +goose Up
CREATE TABLE identity.session_grants (
 grant_id uuid PRIMARY KEY DEFAULT uuidv7(),
 user_id uuid NOT NULL REFERENCES identity.users(id),
 issuer text NOT NULL DEFAULT 'local', subject text NOT NULL DEFAULT '',
 provider_name text NOT NULL DEFAULT '',
 idle_until timestamptz NOT NULL, absolute_until timestamptz NOT NULL,
 last_active_at timestamptz NOT NULL DEFAULT now(),
 upstream_confirmed_at timestamptz, recheck_lease_owner uuid, recheck_lease_until timestamptz,
 retry_at timestamptz, upstream_tokens_enc bytea, phone_auth_at timestamptz,
 revoked_at timestamptz, revoke_reason text, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(user_id,grant_id),
 CHECK(idle_until<=absolute_until),
 CHECK((recheck_lease_owner IS NULL)=(recheck_lease_until IS NULL)),
 CHECK(issuer <> 'local' OR (phone_auth_at IS NULL AND upstream_tokens_enc IS NULL)),
 CHECK(issuer='local' OR revoked_at IS NOT NULL OR
       (subject<>'' AND upstream_tokens_enc IS NOT NULL AND upstream_confirmed_at IS NOT NULL))
) WITH (fillfactor=85);
CREATE INDEX session_grants_subject ON identity.session_grants(issuer,subject) WHERE revoked_at IS NULL;
CREATE INDEX session_grants_expiry ON identity.session_grants(absolute_until);
CREATE TABLE identity.login_intents (
 flow_hash bytea PRIMARY KEY, issuer text NOT NULL, subject text NOT NULL, provider_name text NOT NULL,
 started_at timestamptz NOT NULL DEFAULT clock_timestamp(), expires_at timestamptz NOT NULL,
 invalidated_at timestamptz, CHECK(expires_at>started_at)
);
CREATE INDEX login_intents_subject ON identity.login_intents(issuer,subject);
CREATE INDEX login_intents_expiry ON identity.login_intents(expires_at);
CREATE TABLE identity.provider_fences (
 issuer text NOT NULL, subject text NOT NULL, event_time timestamptz NOT NULL,
 event_name text COLLATE "C" NOT NULL, revoke_through timestamptz NOT NULL, expires_at timestamptz NOT NULL,
 PRIMARY KEY(issuer,subject)
);
CREATE INDEX provider_fences_expiry ON identity.provider_fences(expires_at);

ALTER TABLE identity.sessions ADD COLUMN grant_id uuid;
ALTER TABLE identity.auth_exchange_codes ADD COLUMN grant_id uuid;
-- Old cookies have no verified upstream identity or refresh material. Only
-- unambiguous local credentials keep their original upper bound.
UPDATE identity.sessions SET grant_id=coalesce(token_family_id,id);
INSERT INTO identity.session_grants(grant_id,user_id,idle_until,absolute_until,last_active_at,created_at,revoked_at,revoke_reason)
SELECT s.grant_id,s.user_id,max(coalesce(refresh_expires_at,expires_at)),max(coalesce(refresh_expires_at,expires_at)),
 max(s.created_at),min(s.created_at),CASE WHEN NOT local_only THEN now() WHEN bool_and(revoked_at IS NOT NULL) THEN max(revoked_at) END,
 CASE WHEN NOT local_only THEN 'reauthentication_required' END
FROM identity.sessions s JOIN (
 SELECT u.id,u.password_hash IS NOT NULL AND NOT EXISTS(SELECT FROM identity.user_identities i WHERE i.user_id=u.id AND i.issuer<>'local') AS local_only
 FROM identity.users u
) a ON a.id=s.user_id GROUP BY s.grant_id,s.user_id,a.local_only;
UPDATE identity.sessions s SET revoked_at=now(),push_handle=NULL,push_expires_at=NULL
 FROM identity.session_grants g WHERE s.grant_id=g.grant_id AND g.revoked_at IS NOT NULL AND s.revoked_at IS NULL;
UPDATE identity.auth_exchange_codes SET used_at=now() WHERE used_at IS NULL;
ALTER TABLE identity.sessions ALTER COLUMN grant_id SET NOT NULL,
 ADD FOREIGN KEY(user_id,grant_id) REFERENCES identity.session_grants(user_id,grant_id);
ALTER TABLE identity.auth_exchange_codes ADD FOREIGN KEY(user_id,grant_id) REFERENCES identity.session_grants(user_id,grant_id);
CREATE INDEX sessions_grant ON identity.sessions(grant_id);
CREATE INDEX exchange_grant ON identity.auth_exchange_codes(grant_id);

-- +goose StatementBegin
CREATE FUNCTION identity.end_session_grant() RETURNS trigger
LANGUAGE plpgsql SET search_path=pg_catalog AS $$
BEGIN
 UPDATE identity.sessions SET revoked_at=NEW.revoked_at,push_handle=NULL,push_expires_at=NULL
 WHERE grant_id=NEW.grant_id AND revoked_at IS NULL;
 UPDATE identity.auth_exchange_codes SET used_at=NEW.revoked_at WHERE grant_id=NEW.grant_id AND used_at IS NULL;
 PERFORM pg_notify('stuhelper_session_revoked',NEW.user_id::text);
 RETURN NULL;
END;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION identity.end_session_grant() FROM PUBLIC;
CREATE TRIGGER end_session_grant AFTER UPDATE OF revoked_at ON identity.session_grants
 FOR EACH ROW WHEN (OLD.revoked_at IS NULL AND NEW.revoked_at IS NOT NULL) EXECUTE FUNCTION identity.end_session_grant();

-- +goose Down
-- Older binaries can only enforce session-row deadlines.
UPDATE identity.sessions s SET expires_at=least(s.expires_at,g.idle_until,g.absolute_until),
 refresh_expires_at=CASE WHEN s.auth_kind='bearer' THEN least(s.refresh_expires_at,g.idle_until,g.absolute_until) END,
 revoked_at=coalesce(s.revoked_at,g.revoked_at,CASE WHEN g.issuer<>'local' THEN now() END)
 FROM identity.session_grants g WHERE g.grant_id=s.grant_id;
UPDATE identity.auth_exchange_codes SET used_at=now() WHERE used_at IS NULL;
ALTER TABLE identity.auth_exchange_codes DROP COLUMN grant_id;
ALTER TABLE identity.sessions DROP COLUMN grant_id;
DROP TABLE identity.provider_fences,identity.login_intents,identity.session_grants;
DROP FUNCTION identity.end_session_grant();
