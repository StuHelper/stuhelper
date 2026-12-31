-- +goose Up
CREATE INDEX sessions_effective_expiry ON identity.sessions (coalesce(refresh_expires_at, expires_at), id);
CREATE INDEX feedback_attachments_message ON platform.feedback_attachments (message_id);

-- +goose Down
DROP INDEX platform.feedback_attachments_message;
DROP INDEX identity.sessions_effective_expiry;
