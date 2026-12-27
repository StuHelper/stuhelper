-- +goose Up
-- Only the active bearer in a native token family owns the protected routing
-- handle. A rotation moves it without prolonging the independent device lease.
ALTER TABLE identity.sessions
    ADD COLUMN push_handle bytea,
    ADD COLUMN push_expires_at timestamptz,
    ADD CONSTRAINT native_push_registration CHECK (
        (push_handle IS NULL AND push_expires_at IS NULL) OR
        (auth_kind = 'bearer' AND client_kind = 'native' AND revoked_at IS NULL
         AND push_handle IS NOT NULL AND octet_length(push_handle) BETWEEN 1 AND 4096
         AND push_expires_at IS NOT NULL)
    );
CREATE INDEX sessions_push_expiry ON identity.sessions(push_expires_at) WHERE push_handle IS NOT NULL;

-- +goose Down
DROP INDEX identity.sessions_push_expiry;
ALTER TABLE identity.sessions DROP CONSTRAINT native_push_registration,
    DROP COLUMN push_handle, DROP COLUMN push_expires_at;
