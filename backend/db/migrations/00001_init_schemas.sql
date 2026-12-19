-- +goose Up
CREATE SCHEMA core;
CREATE SCHEMA identity;
CREATE SCHEMA billing;
CREATE SCHEMA guard;
CREATE SCHEMA platform;

CREATE TABLE identity.users (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    username text UNIQUE NOT NULL,
    display_name text NOT NULL,
    avatar_url text NOT NULL DEFAULT '',
    bio text NOT NULL DEFAULT '',
    preferred_school text NOT NULL DEFAULT '',
    preferred_locale text NOT NULL DEFAULT 'zh-CN',
    privacy_settings jsonb NOT NULL DEFAULT '{}'::jsonb,
    closure_requested_at timestamptz,
    closure_effective_at timestamptz,
    password_hash text,
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','closing','disabled')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE identity.user_identities (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id uuid NOT NULL REFERENCES identity.users(id),
    issuer text NOT NULL,
    subject text NOT NULL,
    UNIQUE (issuer, subject),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE identity.sessions (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id uuid NOT NULL REFERENCES identity.users(id),
    token_hash bytea UNIQUE NOT NULL,
    csrf_token text NOT NULL,
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE identity.legal_consents (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id uuid NOT NULL REFERENCES identity.users(id),
    document_key text NOT NULL,
    version text NOT NULL,
    accepted_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, document_key, version)
);

CREATE TABLE platform.roles (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    code text UNIQUE NOT NULL,
    is_system boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE platform.role_permissions (
    role_id uuid NOT NULL REFERENCES platform.roles(id) ON DELETE CASCADE,
    permission text NOT NULL,
    PRIMARY KEY (role_id, permission)
);

CREATE TABLE platform.role_bindings (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id uuid NOT NULL REFERENCES identity.users(id),
    role_id uuid NOT NULL REFERENCES platform.roles(id) ON DELETE CASCADE,
    school text NOT NULL DEFAULT '*',
    campus text NOT NULL DEFAULT '*',
    module text NOT NULL DEFAULT '*',
    group_id text NOT NULL DEFAULT '*',
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, role_id, school, campus, module, group_id)
);

CREATE TABLE platform.policies (
    scope_school text NOT NULL,
    key text NOT NULL,
    value jsonb NOT NULL,
    revision bigint NOT NULL CHECK (revision > 0),
    updated_by uuid NOT NULL REFERENCES identity.users(id),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (scope_school, key)
);

CREATE TABLE platform.audit_logs (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    actor_id uuid NOT NULL REFERENCES identity.users(id),
    action text NOT NULL,
    target_type text NOT NULL,
    target_id text NOT NULL,
    before_value jsonb,
    after_value jsonb NOT NULL,
    reason text NOT NULL,
    school text NOT NULL DEFAULT '*',
    campus text NOT NULL DEFAULT '*',
    module text NOT NULL DEFAULT '*',
    group_id text NOT NULL DEFAULT '*',
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_time ON platform.audit_logs (created_at DESC, id DESC);

CREATE INDEX username_changes ON platform.audit_logs (actor_id, created_at DESC)
    WHERE action='profile.rename';

CREATE TABLE platform.idempotency_replays (
    scope text NOT NULL,
    idempotency_key text NOT NULL,
    request_hash bytea NOT NULL,
    status_code int NOT NULL,
    response_body jsonb NOT NULL,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (scope, idempotency_key)
);
