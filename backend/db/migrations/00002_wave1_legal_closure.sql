-- +goose Up
-- Only create publication slots. Text and translations require separate approval.
INSERT INTO platform.legal_documents(slug, kind) VALUES ('sso-terms', 'legal'), ('sso-privacy', 'legal')
ON CONFLICT (slug) DO NOTHING;

ALTER TABLE identity.users
    ADD COLUMN closure_blocked_reason text NOT NULL DEFAULT '',
    ADD COLUMN closure_blocked_at timestamptz,
    ADD CONSTRAINT closure_blocked_state CHECK (
        (closure_blocked_at IS NULL AND closure_blocked_reason = '')
        OR (closure_blocked_at IS NOT NULL AND closure_blocked_reason <> ''
            AND status = 'closing' AND closure_effective_at IS NOT NULL AND closure_blocked_at >= closure_effective_at)
    );

-- +goose Down
ALTER TABLE identity.users DROP COLUMN closure_blocked_at, DROP COLUMN closure_blocked_reason;
-- Preserve approved versions and their document keys.
DELETE FROM platform.legal_documents d WHERE d.slug IN ('sso-terms', 'sso-privacy')
    AND NOT EXISTS (SELECT FROM platform.legal_document_versions v WHERE v.slug = d.slug);
