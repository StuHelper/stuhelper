-- +goose Up
-- A publication slot only. An approved version is required for original work.
INSERT INTO platform.legal_documents(slug, kind) VALUES ('upload-license', 'legal')
ON CONFLICT (slug) DO NOTHING;

ALTER TABLE core.resources
    ADD COLUMN access text NOT NULL DEFAULT 'public' CHECK (access IN ('public', 'restricted'));

-- Evidence belongs to the immutable submitted version. An edited draft must
-- never overwrite the access level or confirmation of the live version.
ALTER TABLE core.resource_versions
    ADD COLUMN access text NOT NULL DEFAULT 'public' CHECK (access IN ('public', 'restricted')),
    ADD COLUMN upload_license_version text NOT NULL DEFAULT '',
    ADD COLUMN upload_license_digest text NOT NULL DEFAULT '',
    ADD COLUMN upload_license_confirmed_at timestamptz,
    ADD CONSTRAINT resource_upload_license_evidence CHECK (
        (upload_license_confirmed_at IS NULL AND upload_license_version = '' AND upload_license_digest = '')
        OR (origin_kind = 'original' AND upload_license_confirmed_at IS NOT NULL
            AND upload_license_version ~ '^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$'
            AND upload_license_digest ~ '^[0-9a-f]{64}$')
    );

ALTER TABLE core.storage_replicas
    DROP CONSTRAINT storage_replicas_state_check,
    ADD CONSTRAINT storage_replicas_state_check CHECK (
        state IN ('syncing', 'healthy', 'corrupt', 'draining', 'deleting', 'deleted', 'retired_unverified')
    );

-- +goose Down
-- Refuse to erase terminal records that cannot be represented by the old schema.
ALTER TABLE core.storage_replicas
    DROP CONSTRAINT storage_replicas_state_check,
    ADD CONSTRAINT storage_replicas_state_check CHECK (
        state IN ('syncing', 'healthy', 'corrupt', 'draining', 'deleting', 'deleted')
    );
ALTER TABLE core.resource_versions DROP COLUMN access, DROP COLUMN upload_license_version,
    DROP COLUMN upload_license_digest, DROP COLUMN upload_license_confirmed_at;
ALTER TABLE core.resources DROP COLUMN access;
DELETE FROM platform.legal_documents d WHERE d.slug = 'upload-license'
    AND NOT EXISTS (SELECT FROM platform.legal_document_versions v WHERE v.slug = d.slug);
