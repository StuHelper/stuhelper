-- name: ResolveLegalVersions :many
-- An empty slug resolves the entire required set in one statement snapshot.
-- Keep missing documents visible so a scheduled release cannot open the gate.
SELECT d.slug, d.kind, d.requires_consent, d.requires_reading,
    coalesce(v.version, '')::text AS version, coalesce(v.publication_digest, '')::text AS digest,
    v.effective_date, v.published_at, v.translations,
    coalesce(m.version, '')::text AS reread_version,
    EXISTS (
        SELECT FROM identity.legal_consents c
        WHERE c.user_id = nullif(sqlc.arg(uid)::text, '')::uuid
          AND c.document_key = d.slug AND c.version = v.version AND c.digest = v.publication_digest
    )::boolean AS accepted,
    EXISTS (
        SELECT FROM identity.legal_reading_confirmations c
        JOIN platform.legal_document_versions r ON r.slug = c.slug AND r.version = c.version
        WHERE c.user_id = nullif(sqlc.arg(uid)::text, '')::uuid
          AND c.slug = d.slug AND r.status IN ('published','archived') AND c.digest = r.publication_digest
          AND (r.effective_date, r.published_at, r.version) <= (v.effective_date, v.published_at, v.version)
          AND (m.version IS NULL OR (r.effective_date, r.published_at, r.version) >= (m.effective_date, m.published_at, m.version))
    )::boolean AS confirmed
FROM platform.legal_documents d
LEFT JOIN LATERAL (
    SELECT lv.version, lv.publication_digest, lv.effective_date, lv.published_at, lv.translations
    FROM platform.legal_document_versions lv
    WHERE lv.slug = d.slug AND lv.status = 'published'
      AND lv.effective_date <= (statement_timestamp() AT TIME ZONE 'Asia/Shanghai')::date
    ORDER BY lv.effective_date DESC, lv.published_at DESC, lv.version DESC
    LIMIT 1
) v ON true
LEFT JOIN LATERAL (
    SELECT lv.version, lv.effective_date, lv.published_at
    FROM platform.legal_document_versions lv
    WHERE lv.slug = d.slug AND lv.require_reread
      AND (lv.status = 'published' OR (lv.status = 'archived' AND lv.effective_date <= (lv.updated_at AT TIME ZONE 'Asia/Shanghai')::date))
      AND (lv.effective_date, lv.published_at, lv.version) <= (v.effective_date, v.published_at, v.version)
    ORDER BY lv.effective_date DESC, lv.published_at DESC, lv.version DESC
    LIMIT 1
) m ON true
WHERE (sqlc.arg(slug)::text = '' AND d.requires_consent) OR d.slug = sqlc.arg(slug)::text
ORDER BY CASE d.slug WHEN 'terms' THEN 0 WHEN 'privacy' THEN 1 ELSE 2 END, d.slug;

-- name: LockLegalDocument :one
SELECT requires_consent FROM platform.legal_documents WHERE slug = sqlc.arg(slug)::text FOR UPDATE;

-- name: LockRequiredLegalDocuments :exec
SELECT slug FROM platform.legal_documents WHERE requires_consent ORDER BY slug FOR SHARE;

-- name: AcceptLegalConsent :exec
INSERT INTO identity.legal_consents(user_id, document_key, version, digest, source)
VALUES (
    sqlc.arg(uid)::text::uuid,
    sqlc.arg(document_key)::text,
    sqlc.arg(version)::text,
    sqlc.arg(digest)::text,
    sqlc.arg(source)::text
)
ON CONFLICT (user_id, document_key, version) DO NOTHING;

-- name: GetLegalDocument :one
SELECT slug, kind, requires_consent, requires_reading, created_at
FROM platform.legal_documents
WHERE slug = sqlc.arg(slug)::text;

-- name: ListLegalDocuments :many
SELECT slug, kind, requires_consent, requires_reading, created_at
FROM platform.legal_documents
ORDER BY CASE slug WHEN 'terms' THEN 0 WHEN 'privacy' THEN 1 WHEN 'review-faq' THEN 2 ELSE 3 END, slug;

-- name: GetPublicLegalVersion :one
SELECT
    id::text AS id, slug, version, status, require_reread, effective_date,
    translations, publication_digest, variable_snapshot, published_at,
    coalesce(published_by::text, '')::text AS published_by, revision, created_at, updated_at
FROM platform.legal_document_versions
WHERE slug = sqlc.arg(slug)::text AND version = sqlc.arg(version)::text AND status IN ('published','archived');

-- name: ListPublishedLegalHistory :many
SELECT
    id::text AS id, slug, version, status, require_reread, effective_date,
    publication_digest, published_at, revision
FROM platform.legal_document_versions
WHERE slug = sqlc.arg(slug)::text AND status IN ('published','archived')
ORDER BY effective_date DESC, published_at DESC, version DESC;

-- name: AdminListLegalVersions :many
SELECT
    id::text AS id, slug, version, status, require_reread, effective_date,
    publication_digest, published_at, revision, created_at, updated_at, variable_snapshot
FROM platform.legal_document_versions
WHERE sqlc.arg(slug)::text = '' OR slug = sqlc.arg(slug)::text
ORDER BY slug ASC, CASE status WHEN 'draft' THEN 0 WHEN 'published' THEN 1 ELSE 2 END, effective_date DESC NULLS FIRST, published_at DESC NULLS FIRST, version DESC;

-- name: AdminGetLegalVersion :one
SELECT
    id::text AS id, slug, version, status, require_reread, effective_date,
    translations, publication_digest, variable_snapshot, published_at,
    coalesce(published_by::text, '')::text AS published_by, revision, created_at, updated_at
FROM platform.legal_document_versions
WHERE slug = sqlc.arg(slug)::text AND version = sqlc.arg(version)::text;

-- name: LockLegalDocumentVersion :one
SELECT
    id::text AS id, slug, version, status, require_reread, effective_date,
    translations, publication_digest, variable_snapshot, published_at,
    coalesce(published_by::text, '')::text AS published_by, revision, created_at, updated_at
FROM platform.legal_document_versions
WHERE slug = sqlc.arg(slug)::text AND version = sqlc.arg(version)::text
FOR UPDATE;

-- name: CreateLegalDraft :one
INSERT INTO platform.legal_document_versions(slug, version, status, require_reread, effective_date, translations)
VALUES (
    sqlc.arg(slug)::text,
    sqlc.arg(version)::text,
    'draft',
    sqlc.arg(require_reread)::boolean,
    sqlc.narg(effective_date)::date,
    sqlc.arg(translations)::jsonb
)
RETURNING
    id::text AS id, slug, version, status, require_reread, effective_date,
    translations, publication_digest, variable_snapshot, published_at,
    coalesce(published_by::text, '')::text AS published_by, revision, created_at, updated_at;

-- name: UpdateLegalDraft :one
UPDATE platform.legal_document_versions
SET require_reread = coalesce(sqlc.narg(require_reread)::boolean, require_reread),
    effective_date = CASE WHEN sqlc.arg(set_effective_date)::boolean THEN sqlc.narg(effective_date)::date ELSE effective_date END,
    translations = sqlc.arg(translations)::jsonb,
    revision = revision + 1,
    updated_at = now()
WHERE slug = sqlc.arg(slug)::text
  AND version = sqlc.arg(version)::text
  AND status = 'draft'
  AND revision = sqlc.arg(expected)::int
RETURNING
    id::text AS id, slug, version, status, require_reread, effective_date,
    translations, publication_digest, variable_snapshot, published_at,
    coalesce(published_by::text, '')::text AS published_by, revision, created_at, updated_at;

-- name: DeleteLegalDraft :execrows
DELETE FROM platform.legal_document_versions
WHERE slug = sqlc.arg(slug)::text AND version = sqlc.arg(version)::text AND status = 'draft';

-- name: PublishLegalVersion :one
UPDATE platform.legal_document_versions
SET status = 'published',
    effective_date = sqlc.arg(effective_date)::date,
    translations = sqlc.arg(translations)::jsonb,
    publication_digest = sqlc.arg(publication_digest)::text,
    variable_snapshot = sqlc.arg(variable_snapshot)::jsonb,
    published_at = now(),
    published_by = sqlc.arg(actor_id)::text::uuid,
    revision = revision + 1,
    updated_at = now()
WHERE slug = sqlc.arg(slug)::text
  AND version = sqlc.arg(version)::text
  AND status = 'draft'
  AND revision = sqlc.arg(expected)::int
RETURNING
    id::text AS id, slug, version, status, require_reread, effective_date,
    translations, publication_digest, variable_snapshot, published_at,
    coalesce(published_by::text, '')::text AS published_by, revision, created_at, updated_at;

-- name: ArchiveLegalVersion :one
UPDATE platform.legal_document_versions
SET status = 'archived',
    revision = revision + 1,
    updated_at = now()
WHERE slug = sqlc.arg(slug)::text
  AND version = sqlc.arg(version)::text
  AND status = 'published'
  AND revision = sqlc.arg(expected)::int
RETURNING
    id::text AS id, slug, version, status, require_reread, effective_date,
    translations, publication_digest, variable_snapshot, published_at,
    coalesce(published_by::text, '')::text AS published_by, revision, created_at, updated_at;

-- name: ListLegalVariables :many
SELECT key, description, value, revision, coalesce(updated_by::text, '')::text AS updated_by, updated_at
FROM platform.legal_variables
ORDER BY key ASC;

-- name: LockLegalVariable :one
SELECT key, description, value, revision, coalesce(updated_by::text, '')::text AS updated_by, updated_at
FROM platform.legal_variables
WHERE key = sqlc.arg(key)::text
FOR UPDATE;

-- name: CreateLegalVariable :one
INSERT INTO platform.legal_variables(key, description, value, updated_by)
VALUES (sqlc.arg(key)::text, sqlc.arg(description)::text, sqlc.arg(value)::text, sqlc.arg(actor_id)::text::uuid)
RETURNING key, description, value, revision, coalesce(updated_by::text, '')::text AS updated_by, updated_at;

-- name: UpdateLegalVariable :one
UPDATE platform.legal_variables
SET description = sqlc.arg(description)::text,
    value = sqlc.arg(value)::text,
    revision = revision + 1,
    updated_by = sqlc.arg(actor_id)::text::uuid,
    updated_at = now()
WHERE key = sqlc.arg(key)::text AND revision = sqlc.arg(expected)::int
RETURNING key, description, value, revision, coalesce(updated_by::text, '')::text AS updated_by, updated_at;

-- name: DeleteLegalVariable :execrows
DELETE FROM platform.legal_variables WHERE key = sqlc.arg(key)::text;

-- name: UpsertReadingAttempt :one
INSERT INTO identity.legal_reading_attempts(user_id, slug, locale, version, digest, started_at)
VALUES (
    sqlc.arg(uid)::text::uuid,
    sqlc.arg(slug)::text,
    sqlc.arg(locale)::text,
    sqlc.arg(version)::text,
    sqlc.arg(digest)::text,
    now()
)
ON CONFLICT (user_id, slug, locale) DO UPDATE
SET version = excluded.version,
    digest = excluded.digest,
    started_at = CASE
        WHEN identity.legal_reading_attempts.version = excluded.version
         AND identity.legal_reading_attempts.digest = excluded.digest
        THEN identity.legal_reading_attempts.started_at
        ELSE now()
    END
RETURNING user_id::text AS user_id, slug, locale, version, digest, started_at;

-- name: GetReadingAttempt :one
SELECT user_id::text AS user_id, slug, locale, version, digest, started_at, now()::timestamptz AS checked_at
FROM identity.legal_reading_attempts
WHERE user_id = sqlc.arg(uid)::text::uuid AND slug = sqlc.arg(slug)::text AND locale = sqlc.arg(locale)::text;

-- name: ConfirmReading :one
INSERT INTO identity.legal_reading_confirmations(user_id, slug, version, locale, digest, confirmed_at)
VALUES (
    sqlc.arg(uid)::text::uuid,
    sqlc.arg(slug)::text,
    sqlc.arg(version)::text,
    sqlc.arg(locale)::text,
    sqlc.arg(digest)::text,
    now()
)
ON CONFLICT (user_id, slug, version) DO UPDATE
SET locale = excluded.locale, digest = excluded.digest,
    confirmed_at = CASE WHEN (identity.legal_reading_confirmations.locale,identity.legal_reading_confirmations.digest)
                        IS DISTINCT FROM (excluded.locale,excluded.digest)
                   THEN excluded.confirmed_at ELSE identity.legal_reading_confirmations.confirmed_at END
RETURNING confirmed_at;

-- name: ArchiveClosedLegalConsents :exec
INSERT INTO identity.legal_consent_archive(account_ref, document_key, version, digest, accepted_at, source, expires_at)
SELECT
    sqlc.arg(account_ref)::text,
    c.document_key,
    c.version,
    c.digest,
    c.accepted_at,
    c.source,
    now() + interval '3 years'
FROM identity.legal_consents c
WHERE c.user_id = sqlc.arg(uid)::text::uuid
ON CONFLICT (account_ref, document_key, version, digest) DO NOTHING;

-- name: DeleteUserLegalConsents :exec
DELETE FROM identity.legal_consents WHERE user_id = sqlc.arg(uid)::text::uuid;

-- name: DeleteUserReadingAttempts :exec
DELETE FROM identity.legal_reading_attempts WHERE user_id = sqlc.arg(uid)::text::uuid;

-- name: DeleteUserReadingConfirmations :exec
DELETE FROM identity.legal_reading_confirmations WHERE user_id = sqlc.arg(uid)::text::uuid;

-- name: PruneExpiredLegalConsentArchive :execrows
DELETE FROM identity.legal_consent_archive WHERE ctid = ANY(ARRAY(
    SELECT ctid FROM identity.legal_consent_archive
    WHERE delete_after <= now()
    ORDER BY delete_after ASC, account_ref ASC
    LIMIT 1000 FOR UPDATE SKIP LOCKED
));

-- name: ShareLegalDocument :exec
SELECT slug FROM platform.legal_documents WHERE slug = sqlc.arg(slug)::text FOR SHARE;

-- name: RequiredConsentStatus :one
SELECT
    (count(*) FILTER (WHERE d.slug IN ('terms','privacy'))=2 AND count(*)=count(v.version))::boolean AS available,
    coalesce(bool_and(c.user_id IS NOT NULL),false)::boolean AS accepted
FROM platform.legal_documents d
LEFT JOIN LATERAL (
    SELECT lv.version,lv.publication_digest FROM platform.legal_document_versions lv
    WHERE lv.slug=d.slug AND lv.status='published'
      AND lv.effective_date <= (statement_timestamp() AT TIME ZONE 'Asia/Shanghai')::date
    ORDER BY lv.effective_date DESC,lv.published_at DESC,lv.version DESC LIMIT 1
) v ON true
LEFT JOIN identity.legal_consents c ON c.user_id=sqlc.arg(uid)::text::uuid
    AND c.document_key=d.slug AND c.version=v.version AND c.digest=v.publication_digest
WHERE d.requires_consent;
