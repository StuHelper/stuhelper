-- +goose Up
CREATE SCHEMA core;
CREATE SCHEMA identity;
CREATE SCHEMA billing;
CREATE SCHEMA guard;
CREATE SCHEMA platform;

-- +goose StatementBegin
CREATE FUNCTION core.search_tokens(texts text[]) RETURNS text[]
LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
    SELECT COALESCE(array_agg(DISTINCT substring(word FROM pos FOR len)), '{}'::text[])
    FROM unnest(COALESCE(texts, '{}'::text[])) AS raw
    CROSS JOIN LATERAL unnest(regexp_split_to_array(lower(trim(COALESCE(raw, ''))), '\s+')) AS word
    CROSS JOIN generate_series(1, 2) AS len
    CROSS JOIN LATERAL generate_series(1, length(word) - len + 1) AS pos
    WHERE word <> ''
$$;
-- +goose StatementEnd

CREATE TABLE core.schools (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    slug text UNIQUE NOT NULL CHECK (slug ~ '^[a-z0-9][a-z0-9-]{1,47}$'),
    code text NOT NULL DEFAULT '',
    name text NOT NULL CHECK (btrim(name) <> ''),
    short_name text NOT NULL DEFAULT '',
    english_name text NOT NULL DEFAULT '',
    description text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','inactive')),
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX schools_search ON core.schools USING gin (core.search_tokens(ARRAY[slug,code,name,short_name,english_name]));

CREATE TABLE core.campuses (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    slug text NOT NULL CHECK (slug ~ '^[a-z0-9][a-z0-9-]{0,47}$'),
    name text NOT NULL CHECK (btrim(name) <> ''),
    short_name text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','inactive')),
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (school_id,slug),
    UNIQUE (school_id,id)
);

CREATE TABLE core.departments (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    code text NOT NULL DEFAULT '',
    name text NOT NULL CHECK (btrim(name) <> ''),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','inactive')),
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (school_id,name),
    UNIQUE (school_id,id)
);

CREATE TABLE core.course_categories (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    name text NOT NULL CHECK (btrim(name) <> ''),
    sort_order integer NOT NULL DEFAULT 0,
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','inactive')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (school_id,name),
    UNIQUE (school_id,id)
);

CREATE TABLE core.course_natures (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    name text NOT NULL CHECK (btrim(name) <> ''),
    sort_order integer NOT NULL DEFAULT 0,
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','inactive')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (school_id,name),
    UNIQUE (school_id,id)
);

CREATE TABLE core.courses (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    short_code text UNIQUE NOT NULL CHECK (short_code ~ '^[1-9][0-9]{9}$'),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    campus_id uuid,
    department_id uuid,
    category_id uuid,
    nature_id uuid,
    course_code text NOT NULL DEFAULT '',
    name text NOT NULL CHECK (btrim(name) <> ''),
    english_name text NOT NULL DEFAULT '',
    credits numeric(4,1) CHECK (credits BETWEEN 0 AND 100),
    hours numeric(5,1) CHECK (hours BETWEEN 0 AND 1000),
    description text NOT NULL DEFAULT '',
    aliases text[] NOT NULL DEFAULT '{}',
    former_codes text[] NOT NULL DEFAULT '{}',
    former_names text[] NOT NULL DEFAULT '{}',
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','inactive','merged')),
    canonical_id uuid,
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (school_id,id),
    FOREIGN KEY (school_id,campus_id) REFERENCES core.campuses(school_id,id),
    FOREIGN KEY (school_id,department_id) REFERENCES core.departments(school_id,id),
    FOREIGN KEY (school_id,category_id) REFERENCES core.course_categories(school_id,id),
    FOREIGN KEY (school_id,nature_id) REFERENCES core.course_natures(school_id,id),
    FOREIGN KEY (school_id,canonical_id) REFERENCES core.courses(school_id,id),
    CHECK ((status = 'merged') = (canonical_id IS NOT NULL)),
    CHECK (canonical_id IS NULL OR canonical_id <> id)
);
CREATE INDEX courses_browse ON core.courses (school_id,status,name,id);
CREATE INDEX courses_department ON core.courses (school_id,department_id);
CREATE INDEX courses_campus ON core.courses (school_id,campus_id);
CREATE INDEX courses_canonical ON core.courses (canonical_id) WHERE canonical_id IS NOT NULL;
CREATE INDEX courses_search ON core.courses USING gin (
    core.search_tokens(ARRAY[short_code,course_code,name,english_name] || aliases || former_codes || former_names)
);

CREATE TABLE core.teachers (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    short_code text UNIQUE NOT NULL CHECK (short_code ~ '^[1-9][0-9]{9}$'),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    campus_id uuid,
    department_id uuid,
    name text NOT NULL CHECK (btrim(name) <> ''),
    title text NOT NULL DEFAULT '',
    bio text NOT NULL DEFAULT '',
    avatar_url text NOT NULL DEFAULT '',
    homepage_url text NOT NULL DEFAULT '',
    aliases text[] NOT NULL DEFAULT '{}',
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','inactive','merged')),
    canonical_id uuid,
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (school_id,id),
    FOREIGN KEY (school_id,campus_id) REFERENCES core.campuses(school_id,id),
    FOREIGN KEY (school_id,department_id) REFERENCES core.departments(school_id,id),
    FOREIGN KEY (school_id,canonical_id) REFERENCES core.teachers(school_id,id),
    CHECK ((status = 'merged') = (canonical_id IS NOT NULL)),
    CHECK (canonical_id IS NULL OR canonical_id <> id)
);
CREATE INDEX teachers_browse ON core.teachers (school_id,status,name,id);
CREATE INDEX teachers_department ON core.teachers (school_id,department_id);
CREATE INDEX teachers_campus ON core.teachers (school_id,campus_id);
CREATE INDEX teachers_canonical ON core.teachers (canonical_id) WHERE canonical_id IS NOT NULL;
CREATE INDEX teachers_search ON core.teachers USING gin (
    core.search_tokens(ARRAY[short_code,name,title] || aliases)
);

CREATE TABLE core.course_teachers (
    course_id uuid NOT NULL REFERENCES core.courses(id) ON DELETE CASCADE,
    teacher_id uuid NOT NULL REFERENCES core.teachers(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (course_id,teacher_id)
);
CREATE INDEX course_teachers_teacher ON core.course_teachers (teacher_id,course_id);

CREATE TABLE identity.users (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    username text UNIQUE NOT NULL,
    display_name text NOT NULL,
    avatar_url text NOT NULL DEFAULT '',
    bio text NOT NULL DEFAULT '',
    preferred_school text NOT NULL DEFAULT '',
    preferred_locale text NOT NULL DEFAULT 'zh-CN',
    privacy_settings jsonb NOT NULL DEFAULT '{"show_avatar":true,"show_bio":true,"show_school":true}'::jsonb,
    username_changed_at timestamptz,
    closure_requested_at timestamptz,
    closure_effective_at timestamptz,
    password_hash text,
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','closing','disabled')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX users_closing ON identity.users (closure_effective_at) WHERE status = 'closing';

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

CREATE TABLE core.terms (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    code text NOT NULL CHECK (btrim(code) <> ''),
    name text NOT NULL CHECK (btrim(name) <> ''),
    starts_on date NOT NULL,
    ends_on date NOT NULL CHECK (ends_on >= starts_on),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','inactive')),
    revision int NOT NULL DEFAULT 1 CHECK (revision > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (school_id,code),
    UNIQUE (school_id,id)
);

CREATE TABLE core.reviews (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    short_code text NOT NULL UNIQUE CHECK (short_code ~ '^[1-9][0-9]{9}$'),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    campus_id uuid,
    kind text NOT NULL CHECK (kind IN ('course','mentor','reply')),
    target_kind text NOT NULL CHECK (target_kind IN ('course','teacher')),
    target_id uuid NOT NULL,
    root_id uuid,
    parent_id uuid,
    FOREIGN KEY (school_id,root_id) REFERENCES core.reviews(school_id,id),
    FOREIGN KEY (school_id,parent_id) REFERENCES core.reviews(school_id,id),
    term_id uuid,
    author_id uuid NOT NULL REFERENCES identity.users(id),
    signed boolean NOT NULL DEFAULT false,
    state text NOT NULL CHECK (state IN ('published','pending','flagged','hidden','removed','withdrawn')),
    title text NOT NULL DEFAULT '',
    body text NOT NULL CHECK (btrim(body) <> ''),
    ratings jsonb NOT NULL DEFAULT '{}',
    grade jsonb,
    assessment_method text NOT NULL DEFAULT '',
    disclosures text[] NOT NULL DEFAULT '{}',
    featured boolean NOT NULL DEFAULT false,
    moderation_reason_code text NOT NULL DEFAULT '',
    upvotes int NOT NULL DEFAULT 0 CHECK (upvotes >= 0),
    downvotes int NOT NULL DEFAULT 0 CHECK (downvotes >= 0),
    reply_count int NOT NULL DEFAULT 0 CHECK (reply_count >= 0),
    revision int NOT NULL DEFAULT 1 CHECK (revision > 0),
    published_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (school_id,campus_id) REFERENCES core.campuses(school_id,id),
    FOREIGN KEY (school_id,term_id) REFERENCES core.terms(school_id,id),
    UNIQUE (school_id,id),
    CHECK (root_id <> id AND parent_id <> id),
    CHECK ((kind='reply' AND root_id IS NOT NULL AND parent_id IS NOT NULL AND ratings='{}' AND grade IS NULL)
        OR (kind<>'reply' AND root_id IS NULL AND parent_id IS NULL AND term_id IS NOT NULL
            AND (kind='course')=(target_kind='course')
            AND jsonb_typeof(ratings)='object'
            AND ratings ?& ARRAY['recommendation','quality','difficulty','workload','grading']
            AND ratings - ARRAY['recommendation','quality','difficulty','workload','grading']='{}'
            AND ratings->'recommendation' IN ('1','2','3','4','5')
            AND ratings->'quality' IN ('1','2','3','4','5')
            AND ratings->'difficulty' IN ('1','2','3','4','5')
            AND ratings->'workload' IN ('1','2','3','4','5')
            AND ratings->'grading' IN ('1','2','3','4','5')))
);
CREATE INDEX reviews_browse ON core.reviews (school_id,target_kind,target_id,term_id,id DESC) WHERE state='published' AND kind<>'reply';
CREATE INDEX reviews_author ON core.reviews (author_id,id DESC);
CREATE INDEX reviews_root ON core.reviews (root_id,state,id);
CREATE INDEX reviews_moderation ON core.reviews (school_id,campus_id,state,id DESC);

CREATE TABLE core.review_teachers (
    review_id uuid NOT NULL REFERENCES core.reviews(id) ON DELETE CASCADE,
    teacher_id uuid NOT NULL REFERENCES core.teachers(id),
    PRIMARY KEY (review_id,teacher_id)
);
CREATE INDEX review_teachers_teacher ON core.review_teachers (teacher_id,review_id);

CREATE TABLE core.review_appends (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    review_id uuid NOT NULL REFERENCES core.reviews(id) ON DELETE CASCADE,
    body text NOT NULL CHECK (btrim(body) <> ''),
    state text NOT NULL CHECK (state IN ('published','pending','removed')),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX review_appends_review ON core.review_appends (review_id,id);

CREATE TABLE core.review_drafts (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    author_id uuid NOT NULL REFERENCES identity.users(id),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    kind text NOT NULL CHECK (kind IN ('course','mentor','reply')),
    target_kind text NOT NULL CHECK (target_kind IN ('course','teacher')),
    target_id uuid NOT NULL,
    root_id uuid,
    parent_id uuid,
    FOREIGN KEY (school_id,root_id) REFERENCES core.reviews(school_id,id),
    FOREIGN KEY (school_id,parent_id) REFERENCES core.reviews(school_id,id),
    payload jsonb NOT NULL CHECK (jsonb_typeof(payload)='object'),
    withdrawn boolean NOT NULL DEFAULT false,
    revision int NOT NULL DEFAULT 1 CHECK (revision > 0),
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX review_drafts_expires ON core.review_drafts (expires_at);
CREATE INDEX review_drafts_author ON core.review_drafts (author_id,school_id,target_id);

CREATE TABLE core.review_votes (
    review_id uuid NOT NULL REFERENCES core.reviews(id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES identity.users(id),
    vote smallint NOT NULL CHECK (vote IN (-1,1)),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (review_id,user_id)
);
CREATE INDEX review_votes_user ON core.review_votes (user_id,updated_at DESC);

CREATE TABLE platform.moderation_tasks (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    search_text text NOT NULL DEFAULT '',
    ticket_no text NOT NULL UNIQUE CHECK (ticket_no ~ '^RV[0-9]{12}$'),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    campus_id uuid,
    module text NOT NULL,
    content_kind text NOT NULL,
    target_id uuid NOT NULL,
    target_revision int NOT NULL DEFAULT 1 CHECK (target_revision > 0),
    reporter_id uuid REFERENCES identity.users(id),
    state text NOT NULL DEFAULT 'waiting' CHECK (state IN ('waiting','decided','failed')),
    category text NOT NULL DEFAULT '',
    reason text NOT NULL DEFAULT '',
    payload jsonb NOT NULL DEFAULT '{}',
    decision_action text NOT NULL DEFAULT '',
    decision_reason text NOT NULL DEFAULT '',
    decided_by uuid REFERENCES identity.users(id),
    decided_at timestamptz,
    revision int NOT NULL DEFAULT 1 CHECK (revision > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (school_id,campus_id) REFERENCES core.campuses(school_id,id)
);
CREATE INDEX moderation_queue ON platform.moderation_tasks (module,state,school_id,campus_id,id);
CREATE INDEX moderation_target ON platform.moderation_tasks (module,target_id,state);

CREATE TABLE platform.moderation_decisions (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    task_id uuid NOT NULL UNIQUE REFERENCES platform.moderation_tasks(id),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    module text NOT NULL,
    content_kind text NOT NULL,
    target_id uuid NOT NULL,
    target_revision int NOT NULL,
    action text NOT NULL,
    category text NOT NULL DEFAULT '',
    reason text NOT NULL DEFAULT '',
    actor_id uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now()
);
