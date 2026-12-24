-- +goose Up
CREATE SCHEMA core;
CREATE SCHEMA identity;
CREATE SCHEMA billing;
CREATE SCHEMA guard;
CREATE SCHEMA platform;
CREATE SCHEMA IF NOT EXISTS extensions;
CREATE EXTENSION IF NOT EXISTS pg_trgm SCHEMA extensions;

-- +goose StatementBegin
CREATE FUNCTION core.join_text(texts text[]) RETURNS text
LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
    SELECT COALESCE(string_agg(v, ' ' ORDER BY ord), '')
    FROM unnest(COALESCE(texts, '{}'::text[])) WITH ORDINALITY AS u(v, ord)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION core.search_tokens(texts text[]) RETURNS text[]
LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
    -- Index single characters inside longer words as well as bigrams.
    SELECT COALESCE(array_agg(DISTINCT substring(word FROM pos FOR width)), '{}'::text[])
    FROM unnest(COALESCE(texts, '{}'::text[])) AS raw
    CROSS JOIN LATERAL unnest(regexp_split_to_array(lower(trim(COALESCE(raw, ''))), '\s+')) AS word
    CROSS JOIN (VALUES (1),(2)) AS sizes(width)
    CROSS JOIN LATERAL generate_series(1, length(word) - width + 1) AS pos
    WHERE word <> ''
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION core.search_query_tokens(texts text[]) RETURNS text[]
LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
    -- Bigrams already imply every character of a multi-character term.
    SELECT COALESCE(array_agg(DISTINCT substring(word FROM pos FOR 2)), '{}'::text[])
    FROM unnest(texts) AS raw
    CROSS JOIN LATERAL unnest(regexp_split_to_array(lower(trim(raw)), '\s+')) AS word
    CROSS JOIN LATERAL generate_series(1, greatest(1, length(word) - 1)) AS pos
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
    auth_kind text NOT NULL DEFAULT 'cookie' CHECK (auth_kind IN ('cookie','bearer')),
    client_kind text NOT NULL DEFAULT 'web' CHECK (client_kind IN ('web','miniprogram','native')),
    device_label text NOT NULL DEFAULT '' CHECK (char_length(device_label) <= 80),
    refresh_token_hash bytea UNIQUE,
    refresh_expires_at timestamptz,
    token_family_id uuid,
    rotated_at timestamptz,
    CHECK ((auth_kind='cookie' AND refresh_token_hash IS NULL AND refresh_expires_at IS NULL AND token_family_id IS NULL)
        OR (auth_kind='bearer' AND refresh_token_hash IS NOT NULL AND refresh_expires_at IS NOT NULL AND token_family_id IS NOT NULL)),
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX sessions_family ON identity.sessions(token_family_id) WHERE token_family_id IS NOT NULL;
CREATE INDEX sessions_user_active ON identity.sessions(user_id,created_at DESC) WHERE revoked_at IS NULL;

CREATE TABLE identity.auth_exchange_codes (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    code_hash bytea UNIQUE NOT NULL,
    user_id uuid NOT NULL REFERENCES identity.users(id),
    client_kind text NOT NULL CHECK (client_kind IN ('miniprogram','native')),
    purpose text NOT NULL CHECK (purpose IN ('oidc_mobile','wechat_bind')),
    redirect_uri text NOT NULL DEFAULT '',
    code_challenge text NOT NULL,
    expires_at timestamptz NOT NULL,
    used_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX auth_exchange_codes_expiry ON identity.auth_exchange_codes(expires_at);
CREATE INDEX auth_exchange_codes_user ON identity.auth_exchange_codes(user_id);

CREATE INDEX sessions_user ON identity.sessions(user_id);
CREATE INDEX sessions_expiry ON identity.sessions(expires_at);
CREATE INDEX sessions_revoked ON identity.sessions(revoked_at) WHERE revoked_at IS NOT NULL;
CREATE INDEX user_identities_user ON identity.user_identities(user_id);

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
CREATE INDEX replays_expiry ON platform.idempotency_replays(expires_at);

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
CREATE INDEX reviews_target ON core.reviews(school_id,target_kind,target_id);
CREATE INDEX reviews_author ON core.reviews (author_id,id DESC);
CREATE INDEX reviews_root ON core.reviews (root_id,state,id);
CREATE INDEX reviews_moderation ON core.reviews (school_id,campus_id,state,id DESC);

CREATE TABLE core.review_target_stats (
    school_id uuid NOT NULL REFERENCES core.schools(id),
    target_kind text NOT NULL CHECK (target_kind IN ('course','teacher')),
    target_id uuid NOT NULL,
    review_count int NOT NULL DEFAULT 0 CHECK (review_count >= 0),
    recommendation_sum int NOT NULL DEFAULT 0 CHECK (recommendation_sum >= 0),
    PRIMARY KEY (target_kind,target_id)
);

-- +goose StatementBegin
CREATE FUNCTION core.init_review_target_stats() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO core.review_target_stats(school_id,target_kind,target_id)
    VALUES (NEW.school_id,TG_ARGV[0],NEW.id) ON CONFLICT DO NOTHING;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER course_stats AFTER INSERT ON core.courses
    FOR EACH ROW EXECUTE FUNCTION core.init_review_target_stats('course');
CREATE TRIGGER teacher_stats AFTER INSERT ON core.teachers
    FOR EACH ROW EXECUTE FUNCTION core.init_review_target_stats('teacher');

-- +goose StatementBegin
CREATE FUNCTION core.sync_review_target_stats() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    delta record;
    -- INSERT and DELETE each expose only one transition relation.
    added constant text := 'SELECT school_id,target_kind,target_id,ratings,1 AS n FROM new_rows
                            WHERE state=''published'' AND kind<>''reply''';
    removed constant text := 'SELECT school_id,target_kind,target_id,ratings,-1 AS n FROM old_rows
                              WHERE state=''published'' AND kind<>''reply''';
    changes text := CASE TG_OP WHEN 'INSERT' THEN added WHEN 'DELETE' THEN removed
                             ELSE removed || ' UNION ALL ' || added END;
BEGIN
    -- PG18 forbids UPDATE OF with transition tables. Discard zero deltas
    -- before acquiring any stats locks, including votes and text-only edits.
    FOR delta IN EXECUTE '
        SELECT school_id,target_kind,target_id,sum(n) AS samples,
               sum(n*(ratings->>''recommendation'')::int) AS points
        FROM (' || changes || ') changes
        GROUP BY school_id,target_kind,target_id
        HAVING sum(n)<>0 OR sum(n*(ratings->>''recommendation'')::int)<>0
        ORDER BY target_kind,target_id'
    LOOP
        UPDATE core.review_target_stats SET
            review_count=review_count+delta.samples,
            recommendation_sum=recommendation_sum+delta.points
        WHERE target_kind=delta.target_kind AND target_id=delta.target_id AND school_id=delta.school_id;
        IF NOT FOUND THEN
            RAISE EXCEPTION 'missing review target stats';
        END IF;
    END LOOP;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER review_stats_insert AFTER INSERT ON core.reviews REFERENCING NEW TABLE AS new_rows
    FOR EACH STATEMENT EXECUTE FUNCTION core.sync_review_target_stats();
CREATE TRIGGER review_stats_update AFTER UPDATE ON core.reviews REFERENCING OLD TABLE AS old_rows NEW TABLE AS new_rows
    FOR EACH STATEMENT EXECUTE FUNCTION core.sync_review_target_stats();
CREATE TRIGGER review_stats_delete AFTER DELETE ON core.reviews REFERENCING OLD TABLE AS old_rows
    FOR EACH STATEMENT EXECUTE FUNCTION core.sync_review_target_stats();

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
CREATE INDEX review_drafts_author_recent ON core.review_drafts (author_id,updated_at DESC,id DESC);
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
CREATE INDEX review_votes_user ON core.review_votes (user_id,updated_at DESC,review_id DESC);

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

CREATE TABLE core.media_blobs (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    storage_driver text NOT NULL,
    object_key text NOT NULL UNIQUE,
    sha256 text NOT NULL CHECK (sha256 ~ '^[0-9a-f]{64}$'),
    size_bytes bigint NOT NULL CHECK (size_bytes>0),
    mime_type text NOT NULL,
    ref_count int NOT NULL DEFAULT 0 CHECK (ref_count>=0),
    state text NOT NULL CHECK (state IN ('uploading','ready','deleting','deleted')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (object_key='blobs/'||left(sha256,2)||'/'||id::text)
);
CREATE UNIQUE INDEX media_blobs_live ON core.media_blobs(storage_driver,sha256) WHERE state IN ('uploading','ready');
CREATE INDEX media_blobs_gc ON core.media_blobs(state,updated_at) WHERE ref_count=0;

CREATE TABLE core.media_assets (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    owner_id uuid NOT NULL REFERENCES identity.users(id),
    blob_id uuid NOT NULL REFERENCES core.media_blobs(id),
    purpose text NOT NULL CHECK (purpose IN ('resource_file','community_image')),
    filename text NOT NULL,
    mime_type text NOT NULL,
    size_bytes bigint NOT NULL,
    sha256 text NOT NULL,
    state text NOT NULL CHECK (state IN ('staging','active','quarantined','deleted')),
    module text,
    target_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX media_assets_staging ON core.media_assets(created_at,id) WHERE state='staging';
CREATE INDEX media_assets_owner ON core.media_assets(owner_id,sha256);
CREATE INDEX media_assets_blob ON core.media_assets(blob_id) WHERE state <> 'deleted';

CREATE TABLE core.media_uploads (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    owner_id uuid NOT NULL REFERENCES identity.users(id),
    school_id uuid REFERENCES core.schools(id),
    purpose text NOT NULL CHECK(purpose IN ('resource_file','community_image')),
    filename text NOT NULL,
    declared_size bigint NOT NULL CHECK(declared_size>0),
    uploaded_bytes bigint NOT NULL DEFAULT 0 CHECK(uploaded_bytes BETWEEN 0 AND declared_size),
    expected_sha256 text NOT NULL DEFAULT '',
    detected_mime text,
    staging_key text NOT NULL UNIQUE CHECK(staging_key=id::text),
    cleaned boolean NOT NULL DEFAULT false,
    blob_id uuid REFERENCES core.media_blobs(id),
    asset_id uuid REFERENCES core.media_assets(id),
    state text NOT NULL CHECK(state IN ('open','completing','ready','aborted','expired')),
    expires_at timestamptz NOT NULL DEFAULT now()+interval '24 hours',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX media_uploads_cleaned ON core.media_uploads(updated_at) WHERE cleaned;
CREATE INDEX media_uploads_expiry ON core.media_uploads(expires_at);
CREATE INDEX media_uploads_owner ON core.media_uploads(owner_id,state);

CREATE TABLE core.resource_categories (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    slug text NOT NULL,
    names jsonb NOT NULL,
    fields_schema jsonb NOT NULL DEFAULT '[]',
    group_by_field text NOT NULL DEFAULT '',
    sort_order int NOT NULL DEFAULT 0,
    status text NOT NULL DEFAULT 'active' CHECK(status IN ('active','inactive')),
    revision int NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(school_id,slug), UNIQUE(school_id,id)
);

CREATE TABLE core.resource_directories (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    course_id uuid NOT NULL,
    parent_id uuid CHECK (parent_id<>id),
    names jsonb NOT NULL,
    sort_order int NOT NULL DEFAULT 0,
    status text NOT NULL DEFAULT 'active' CHECK(status IN ('active','inactive')),
    revision int NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(school_id,course_id,id),
    FOREIGN KEY (school_id,course_id) REFERENCES core.courses(school_id,id),
    FOREIGN KEY (school_id,course_id,parent_id) REFERENCES core.resource_directories(school_id,course_id,id)
);

CREATE TABLE core.resources (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    short_code text UNIQUE NOT NULL CHECK (short_code ~ '^[1-9][0-9]{9}$'),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    campus_id uuid,
    course_id uuid NOT NULL,
    teacher_id uuid,
    term_id uuid,
    directory_id uuid,
    uploader_id uuid NOT NULL REFERENCES identity.users(id),
    state text NOT NULL DEFAULT 'draft' CHECK(state IN ('draft','pending','published','hidden','removed','withdrawn')),
    category_id uuid NOT NULL REFERENCES core.resource_categories(id),
    title text NOT NULL CHECK(btrim(title)<>''),
    description text NOT NULL DEFAULT '',
    tags text[] NOT NULL DEFAULT '{}',
    attributes jsonb NOT NULL DEFAULT '{}',
    origin_kind text NOT NULL CHECK(origin_kind IN ('original','known','unknown')),
    origin_source text NOT NULL DEFAULT '',
    origin_author text NOT NULL DEFAULT '',
    origin_license text NOT NULL DEFAULT '',
    active_version_id uuid,
    pending_version_id uuid,
    search_tsv tsvector GENERATED ALWAYS AS (to_tsvector('simple', coalesce(short_code,'') || ' ' || coalesce(title,'') || ' ' || coalesce(description,'') || ' ' || core.join_text(tags))) STORED,
    revision int NOT NULL DEFAULT 1,
    published_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (school_id,campus_id) REFERENCES core.campuses(school_id,id),
    FOREIGN KEY (school_id,course_id) REFERENCES core.courses(school_id,id),
    FOREIGN KEY (school_id,teacher_id) REFERENCES core.teachers(school_id,id),
    FOREIGN KEY (school_id,category_id) REFERENCES core.resource_categories(school_id,id),
    FOREIGN KEY (school_id,term_id) REFERENCES core.terms(school_id,id),
    FOREIGN KEY (school_id,course_id,directory_id) REFERENCES core.resource_directories(school_id,course_id,id) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX resources_browse ON core.resources(school_id,course_id,state,published_at);
CREATE INDEX resources_owner ON core.resources(uploader_id,updated_at);
CREATE INDEX resources_tsv ON core.resources USING gin(search_tsv);
CREATE INDEX resources_school_browse ON core.resources(school_id,published_at DESC,id DESC) WHERE state='published';
CREATE INDEX resources_search ON core.resources USING gin(core.search_tokens(ARRAY[short_code,title,description] || tags));
CREATE INDEX resources_trgm ON core.resources USING gin(core.join_text(ARRAY[short_code,title,description] || tags) extensions.gin_trgm_ops);
CREATE INDEX schools_trgm ON core.schools USING gin(core.join_text(ARRAY[slug,code,name,short_name,english_name]) extensions.gin_trgm_ops);
CREATE INDEX courses_trgm ON core.courses USING gin(core.join_text(ARRAY[short_code,course_code,name,english_name] || aliases || former_codes || former_names) extensions.gin_trgm_ops);
CREATE INDEX teachers_trgm ON core.teachers USING gin(core.join_text(ARRAY[short_code,name,title] || aliases) extensions.gin_trgm_ops);

CREATE TABLE core.resource_versions (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    resource_id uuid NOT NULL REFERENCES core.resources(id),
    version_no int NOT NULL,
    state text NOT NULL DEFAULT 'draft' CHECK(state IN ('draft','pending','published','rejected','superseded','removed')),
    category_id uuid NOT NULL REFERENCES core.resource_categories(id),
    title text NOT NULL CHECK(btrim(title)<>''),
    description text NOT NULL DEFAULT '',
    tags text[] NOT NULL DEFAULT '{}',
    attributes jsonb NOT NULL DEFAULT '{}',
    origin_kind text NOT NULL CHECK(origin_kind IN ('original','known','unknown')),
    origin_source text NOT NULL DEFAULT '',
    origin_author text NOT NULL DEFAULT '',
    origin_license text NOT NULL DEFAULT '',
    decision_reason text NOT NULL DEFAULT '',
    submitted_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(resource_id,id), UNIQUE(resource_id,version_no)
);
CREATE UNIQUE INDEX resource_versions_inflight ON core.resource_versions(resource_id) WHERE state IN ('draft','pending');
ALTER TABLE core.resources ADD FOREIGN KEY (id,active_version_id) REFERENCES core.resource_versions(resource_id,id),
    ADD FOREIGN KEY (id,pending_version_id) REFERENCES core.resource_versions(resource_id,id);

CREATE TABLE core.resource_files (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    version_id uuid NOT NULL REFERENCES core.resource_versions(id),
    media_asset_id uuid NOT NULL REFERENCES core.media_assets(id),
    sort_order int NOT NULL,
    display_name text NOT NULL,
    UNIQUE(version_id,media_asset_id), UNIQUE(version_id,sort_order)
);
CREATE INDEX resource_files_asset ON core.resource_files(media_asset_id);
CREATE TABLE core.resource_packages (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    owner_id uuid NOT NULL REFERENCES identity.users(id),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    file_ids uuid[] NOT NULL,
    expires_at timestamptz NOT NULL DEFAULT now()+interval '10 minutes'
);
CREATE INDEX resource_packages_owner ON core.resource_packages(owner_id,expires_at);
CREATE INDEX resource_packages_expiry ON core.resource_packages(expires_at);

CREATE INDEX media_assets_target ON core.media_assets (module, target_id) WHERE target_id IS NOT NULL;

CREATE TABLE core.community_posts (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    short_code text UNIQUE NOT NULL CHECK (short_code ~ '^[1-9][0-9]{9}$'),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    campus_id uuid,
    zone text NOT NULL,
    channel text NOT NULL,
    author_id uuid NOT NULL REFERENCES identity.users(id),
    anonymous boolean NOT NULL DEFAULT false,
    state text NOT NULL CHECK (state IN ('pending','published','hidden','removed','withdrawn')),
    pinned boolean NOT NULL DEFAULT false,
    locked boolean NOT NULL DEFAULT false,
    title text NOT NULL CHECK (length(title) BETWEEN 1 AND 120),
    body text NOT NULL CHECK (length(body) BETWEEN 1 AND 8000),
    tags text[] NOT NULL DEFAULT '{}' CHECK (cardinality(tags)<=4),
    linked_kind text NOT NULL DEFAULT '',
    linked_id uuid,
    mutual_aid jsonb,
    like_count int NOT NULL DEFAULT 0 CHECK (like_count>=0),
    comment_count int NOT NULL DEFAULT 0 CHECK (comment_count>=0),
    search_tsv tsvector GENERATED ALWAYS AS (to_tsvector('simple', coalesce(short_code,'') || ' ' || coalesce(title,'') || ' ' || coalesce(body,'') || ' ' || core.join_text(tags))) STORED,
    revision int NOT NULL DEFAULT 1,
    published_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (school_id,campus_id) REFERENCES core.campuses(school_id,id),
    CHECK ((zone='square' AND channel IN ('course','resource','campus','market','team'))
        OR (zone='mutual_aid' AND channel IN ('errand','agency'))),
    CHECK ((linked_kind = '' AND linked_id IS NULL) OR (linked_kind IN ('course','teacher','resource') AND linked_id IS NOT NULL))
);
CREATE INDEX community_posts_browse ON core.community_posts (school_id,state,zone,channel,pinned,id);
CREATE INDEX community_school_browse ON core.community_posts(school_id,pinned DESC,id DESC) WHERE state='published';
CREATE INDEX community_posts_author ON core.community_posts (author_id,updated_at,id);
CREATE INDEX community_posts_linked ON core.community_posts (linked_kind, linked_id) WHERE linked_id IS NOT NULL;
CREATE INDEX community_posts_fts ON core.community_posts USING gin(search_tsv);
CREATE INDEX community_posts_trgm ON core.community_posts USING gin(core.join_text(ARRAY[short_code,title,body] || tags) extensions.gin_trgm_ops);
CREATE INDEX community_posts_tokens ON core.community_posts USING gin(core.search_tokens(ARRAY[short_code,title,body] || tags));

CREATE VIEW core.visible_courses AS
SELECT c.*,s.slug AS school_slug FROM core.courses c JOIN core.schools s ON s.id=c.school_id
WHERE c.status='active' AND s.status='active';

CREATE VIEW core.visible_teachers AS
SELECT t.*,s.slug AS school_slug FROM core.teachers t JOIN core.schools s ON s.id=t.school_id
WHERE t.status='active' AND s.status='active';

CREATE VIEW core.visible_resources AS
SELECT r.*,s.slug AS school_slug FROM core.resources r JOIN core.schools s ON s.id=r.school_id
JOIN core.courses c ON c.id=r.course_id
WHERE r.state='published' AND r.active_version_id IS NOT NULL AND s.status='active' AND c.status='active';

-- +goose StatementBegin
CREATE FUNCTION core.community_link_available(sid uuid, kind text, target uuid) RETURNS boolean
LANGUAGE sql STABLE AS $$
    SELECT CASE kind
      WHEN '' THEN target IS NULL
      WHEN 'course' THEN EXISTS(SELECT FROM core.visible_courses WHERE school_id=sid AND id=target)
      WHEN 'teacher' THEN EXISTS(SELECT FROM core.visible_teachers WHERE school_id=sid AND id=target)
      WHEN 'resource' THEN EXISTS(SELECT FROM core.visible_resources WHERE school_id=sid AND id=target)
      ELSE false END
$$;
-- +goose StatementEnd

CREATE VIEW core.visible_community_posts AS
SELECT p.*,s.slug AS school_slug FROM core.community_posts p JOIN core.schools s ON s.id=p.school_id
WHERE p.state='published' AND s.status='active' AND core.community_link_available(p.school_id,p.linked_kind,p.linked_id);

CREATE VIEW core.visible_reviews AS
SELECT r.*,s.slug AS school_slug FROM core.reviews r JOIN core.schools s ON s.id=r.school_id
WHERE r.state='published' AND s.status='active'
  AND (r.root_id IS NULL OR EXISTS(SELECT FROM core.reviews root WHERE root.id=r.root_id AND root.state='published'));

CREATE VIEW core.visible_targets AS
SELECT 'course'::text AS target_kind,id AS target_id,school_id,school_slug,short_code,name AS title FROM core.visible_courses
UNION ALL SELECT 'teacher',id,school_id,school_slug,short_code,name FROM core.visible_teachers
UNION ALL SELECT 'resource',id,school_id,school_slug,short_code,title FROM core.visible_resources
UNION ALL SELECT 'post',id,school_id,school_slug,short_code,title FROM core.visible_community_posts
UNION ALL SELECT 'review',id,school_id,school_slug,short_code,coalesce(nullif(title,''),left(body,120)) FROM core.visible_reviews;

CREATE TABLE core.community_post_images (
    post_id uuid NOT NULL REFERENCES core.community_posts(id),
    sort_order int NOT NULL CHECK (sort_order BETWEEN 0 AND 8),
    media_asset_id uuid NOT NULL REFERENCES core.media_assets(id),
    PRIMARY KEY (post_id,sort_order),
    UNIQUE(post_id,media_asset_id)
);
CREATE INDEX community_post_images_asset ON core.community_post_images(media_asset_id);

CREATE TABLE core.community_comments (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    post_id uuid NOT NULL REFERENCES core.community_posts(id),
    parent_id uuid CHECK (parent_id <> id),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    campus_id uuid,
    author_id uuid NOT NULL REFERENCES identity.users(id),
    anonymous boolean NOT NULL DEFAULT false,
    state text NOT NULL CHECK (state IN ('pending','published','hidden','removed','withdrawn')),
    body text NOT NULL CHECK (length(body) BETWEEN 1 AND 4000),
    revision int NOT NULL DEFAULT 1,
    published_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(post_id,id),
    FOREIGN KEY (post_id,parent_id) REFERENCES core.community_comments(post_id,id),
    FOREIGN KEY (school_id,campus_id) REFERENCES core.campuses(school_id,id)
);
CREATE INDEX community_comments_thread ON core.community_comments(post_id,state,id);
CREATE INDEX community_comments_author ON core.community_comments(author_id);
CREATE TABLE core.community_post_likes (
    post_id uuid NOT NULL REFERENCES core.community_posts(id),
    user_id uuid NOT NULL REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(post_id,user_id)
);
CREATE INDEX community_likes_user ON core.community_post_likes(user_id);

CREATE TABLE core.favorite_folders (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    owner_id uuid NOT NULL REFERENCES identity.users(id),
    name text NOT NULL DEFAULT '',
    is_default boolean NOT NULL DEFAULT false,
    sort_order int NOT NULL DEFAULT 0,
    revision int NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(owner_id,id),
    UNIQUE(owner_id,name),
    CHECK ((is_default AND name='') OR (NOT is_default AND length(name) BETWEEN 1 AND 20 AND name=normalize(name)))
);
CREATE UNIQUE INDEX favorite_folders_default ON core.favorite_folders(owner_id) WHERE is_default;
CREATE TABLE core.favorite_items (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    owner_id uuid NOT NULL REFERENCES identity.users(id),
    folder_id uuid NOT NULL,
    target_kind text NOT NULL CHECK(target_kind IN ('course','teacher','resource','post','review')),
    target_id uuid NOT NULL,
    target_code text NOT NULL,
    school_slug text NOT NULL,
    title_snapshot text NOT NULL,
    revision int NOT NULL DEFAULT 1,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY(owner_id,folder_id) REFERENCES core.favorite_folders(owner_id,id),
    UNIQUE(owner_id,target_kind,target_id)
);
CREATE INDEX favorite_items_target ON core.favorite_items (target_kind, target_id);
CREATE INDEX favorite_items_owner ON core.favorite_items(owner_id,id);

CREATE TABLE core.notifications (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    owner_id uuid NOT NULL REFERENCES identity.users(id),
    box text NOT NULL CHECK (box IN ('interaction','review','system')),
    kind text NOT NULL CHECK (kind IN ('interaction','business','security','account')),
    source_module text NOT NULL CHECK (source_module <> ''),
    target_kind text NOT NULL CHECK (target_kind <> ''),
    target_id uuid,
    title_key text NOT NULL CHECK (title_key <> ''),
    reason_code text NOT NULL DEFAULT '',
    params jsonb NOT NULL DEFAULT '{}'::jsonb,
    actor_count int NOT NULL DEFAULT 1 CHECK (actor_count >= 1),
    read_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX notifications_owner_browse ON core.notifications (owner_id, updated_at DESC, id DESC);
CREATE INDEX notifications_owner_box ON core.notifications (owner_id, box, updated_at DESC, id DESC);
CREATE INDEX notifications_owner_unread ON core.notifications (owner_id, updated_at DESC, id DESC) INCLUDE (box) WHERE read_at IS NULL;
CREATE INDEX notifications_interaction_agg ON core.notifications (owner_id, source_module, target_kind, target_id, title_key, updated_at DESC, id DESC)
    WHERE kind = 'interaction' AND read_at IS NULL;
CREATE INDEX notifications_expire_read ON core.notifications (read_at) WHERE read_at IS NOT NULL;
CREATE INDEX notifications_expire_unread ON core.notifications (updated_at) WHERE read_at IS NULL;

CREATE TABLE core.notification_preferences (
    owner_id uuid PRIMARY KEY REFERENCES identity.users(id),
    reply_enabled boolean NOT NULL DEFAULT true,
    like_enabled boolean NOT NULL DEFAULT true,
    revision int NOT NULL DEFAULT 1,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE core.notification_dedup (
    owner_id uuid NOT NULL REFERENCES identity.users(id),
    dedup_key text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (owner_id, dedup_key)
);
CREATE INDEX notification_dedup_created ON core.notification_dedup (created_at);

CREATE TABLE core.groups (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    short_code text NOT NULL UNIQUE CHECK (short_code ~ '^[1-9][0-9]{9}$'),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    campus_id uuid REFERENCES core.campuses(id),
    creator_id uuid NOT NULL REFERENCES identity.users(id),
    owner_id uuid NOT NULL REFERENCES identity.users(id),
    kind text NOT NULL CHECK (kind IN ('study','club','course','project','interest')),
    name text NOT NULL CHECK (btrim(name) <> ''),
    description text NOT NULL DEFAULT '',
    tags text[] NOT NULL DEFAULT '{}',
    join_mode text NOT NULL DEFAULT 'approval' CHECK (join_mode IN ('open','approval','invite_only')),
    visibility text NOT NULL DEFAULT 'school' CHECK (visibility IN ('school','members_only')),
    member_limit int NOT NULL DEFAULT 200 CHECK (member_limit BETWEEN 2 AND 2000),
    member_count int NOT NULL DEFAULT 1 CHECK (member_count >= 0),
    state text NOT NULL DEFAULT 'published' CHECK (state IN ('pending','published','hidden','archived','removed')),
    decision_reason text NOT NULL DEFAULT '',
    revision int NOT NULL DEFAULT 1 CHECK (revision >= 1),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    search_tsv tsvector GENERATED ALWAYS AS (
        setweight(to_tsvector('simple', coalesce(short_code,'') || ' ' || coalesce(name,'')), 'A') ||
        setweight(to_tsvector('simple', coalesce(description,'') || ' ' || core.join_text(tags)), 'B')
    ) STORED
);
CREATE INDEX groups_school_browse ON core.groups (school_id, updated_at DESC, id DESC)
    WHERE state = 'published' AND visibility = 'school';
CREATE INDEX groups_owner ON core.groups (owner_id, updated_at DESC, id DESC);
CREATE INDEX groups_search_tsv ON core.groups USING gin (search_tsv);
CREATE INDEX groups_search_tokens ON core.groups USING gin (core.search_tokens(ARRAY[short_code, name, description] || tags));
CREATE INDEX groups_search_trgm ON core.groups USING gin (core.join_text(ARRAY[short_code, name, description] || tags) extensions.gin_trgm_ops);

CREATE VIEW core.visible_groups AS
SELECT g.*, s.slug AS school_slug, coalesce(c.slug, '') AS campus_slug
FROM core.groups g
JOIN core.schools s ON s.id = g.school_id AND s.status = 'active'
LEFT JOIN core.campuses c ON c.id = g.campus_id AND c.status = 'active'
WHERE g.state = 'published' AND g.visibility = 'school';

CREATE TABLE core.group_members (
    group_id uuid NOT NULL REFERENCES core.groups(id),
    user_id uuid NOT NULL REFERENCES identity.users(id),
    role text NOT NULL CHECK (role IN ('owner','admin','member')),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','left','removed')),
    joined_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (group_id, user_id)
);
CREATE INDEX group_members_user_active ON core.group_members (user_id, updated_at DESC, group_id DESC)
    WHERE status = 'active';
CREATE INDEX group_members_group_active ON core.group_members (group_id, role, joined_at ASC, user_id ASC)
    WHERE status = 'active';
CREATE UNIQUE INDEX group_members_single_owner ON core.group_members (group_id)
    WHERE status = 'active' AND role = 'owner';

CREATE TABLE core.group_join_requests (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    group_id uuid NOT NULL REFERENCES core.groups(id),
    applicant_id uuid NOT NULL REFERENCES identity.users(id),
    message text NOT NULL DEFAULT '',
    state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','approved','rejected','canceled')),
    reviewer_id uuid REFERENCES identity.users(id),
    review_note text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX group_join_requests_pending ON core.group_join_requests (group_id, applicant_id)
    WHERE state = 'pending';
CREATE INDEX group_join_requests_group ON core.group_join_requests (group_id, state, created_at DESC, id DESC);
CREATE INDEX group_join_requests_applicant ON core.group_join_requests (applicant_id, state);

CREATE TABLE core.group_invites (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    group_id uuid NOT NULL REFERENCES core.groups(id),
    created_by uuid NOT NULL REFERENCES identity.users(id),
    code_prefix text NOT NULL CHECK (btrim(code_prefix) <> ''),
    code_hash bytea NOT NULL UNIQUE,
    max_uses int NOT NULL DEFAULT 20 CHECK (max_uses BETWEEN 1 AND 500),
    used_count int NOT NULL DEFAULT 0 CHECK (used_count >= 0 AND used_count <= max_uses),
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX group_invites_group ON core.group_invites (group_id, created_at DESC, id DESC);
CREATE INDEX group_invites_expire ON core.group_invites (expires_at) WHERE revoked_at IS NULL;

CREATE TABLE core.group_announcements (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    group_id uuid NOT NULL REFERENCES core.groups(id),
    author_id uuid NOT NULL REFERENCES identity.users(id),
    title text NOT NULL CHECK (btrim(title) <> ''),
    body text NOT NULL CHECK (btrim(body) <> ''),
    pinned boolean NOT NULL DEFAULT false,
    revision int NOT NULL DEFAULT 1 CHECK (revision >= 1),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz
);
CREATE INDEX group_announcements_group ON core.group_announcements (group_id, pinned DESC, created_at DESC, id DESC)
    WHERE deleted_at IS NULL;

CREATE TABLE platform.oauth_apps (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    owner_id uuid NOT NULL REFERENCES identity.users(id),
    client_id text NOT NULL UNIQUE CHECK (client_id ~ '^shc_[a-zA-Z0-9_-]{16,64}$'),
    name text NOT NULL CHECK (btrim(name) <> '' AND length(name) <= 80),
    description text NOT NULL DEFAULT '' CHECK (length(description) <= 500),
    homepage_url text NOT NULL DEFAULT '' CHECK (length(homepage_url) <= 512),
    client_type text NOT NULL CHECK (client_type IN ('confidential','public')),
    secret_prefix text NOT NULL DEFAULT '',
    secret_hash bytea,
    redirect_uris text[] NOT NULL DEFAULT '{}' CHECK (cardinality(redirect_uris) <= 10),
    allowed_scopes text[] NOT NULL DEFAULT '{}' CHECK (cardinality(allowed_scopes) BETWEEN 1 AND 16),
    grant_types text[] NOT NULL DEFAULT '{}' CHECK (cardinality(grant_types) BETWEEN 1 AND 4),
    state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending','active','suspended','revoked')),
    decision_reason text NOT NULL DEFAULT '',
    revision int NOT NULL DEFAULT 1 CHECK (revision >= 1),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX oauth_apps_owner ON platform.oauth_apps (owner_id, updated_at DESC, id DESC);
CREATE INDEX oauth_apps_state ON platform.oauth_apps (state, updated_at DESC, id DESC);

CREATE TABLE platform.oauth_user_grants (
    grant_id uuid UNIQUE NOT NULL DEFAULT uuidv7(),
    app_id uuid NOT NULL REFERENCES platform.oauth_apps(id),
    user_id uuid NOT NULL REFERENCES identity.users(id),
    scopes text[] NOT NULL CHECK (cardinality(scopes) >= 1),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (app_id, user_id)
);
CREATE INDEX oauth_user_grants_user ON platform.oauth_user_grants (user_id, updated_at DESC, app_id DESC);

CREATE TABLE platform.oauth_codes (
    code_hash bytea PRIMARY KEY,
    request_id text NOT NULL,
    app_id uuid NOT NULL REFERENCES platform.oauth_apps(id),
    subject_user_id uuid NOT NULL REFERENCES identity.users(id),
    used boolean NOT NULL DEFAULT false,
    session_data jsonb NOT NULL,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX oauth_codes_app ON platform.oauth_codes (app_id);
CREATE INDEX oauth_codes_subject ON platform.oauth_codes (subject_user_id);
CREATE INDEX oauth_codes_expires ON platform.oauth_codes (expires_at);

CREATE TABLE platform.oauth_pkce (
    code_hash bytea PRIMARY KEY,
    request_id text NOT NULL,
    app_id uuid NOT NULL REFERENCES platform.oauth_apps(id),
    subject_user_id uuid REFERENCES identity.users(id),
    session_data jsonb NOT NULL,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX oauth_pkce_app ON platform.oauth_pkce (app_id);
CREATE INDEX oauth_pkce_subject ON platform.oauth_pkce (subject_user_id) WHERE subject_user_id IS NOT NULL;
CREATE INDEX oauth_pkce_expires ON platform.oauth_pkce (expires_at);

CREATE TABLE platform.oauth_pkce_challenges (
    client_id text NOT NULL,
    challenge_hash bytea NOT NULL,
    expires_at timestamptz NOT NULL,
    PRIMARY KEY (client_id, challenge_hash)
);
CREATE INDEX oauth_pkce_challenges_expires ON platform.oauth_pkce_challenges (expires_at);

CREATE TABLE platform.oauth_tokens (
    signature_hash bytea PRIMARY KEY,
    token_type text NOT NULL CHECK (token_type IN ('access','refresh')),
    request_id text NOT NULL,
    app_id uuid NOT NULL REFERENCES platform.oauth_apps(id),
    subject_user_id uuid REFERENCES identity.users(id),
    scopes text[] NOT NULL DEFAULT '{}',
    session_data jsonb NOT NULL,
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX oauth_tokens_request ON platform.oauth_tokens (request_id, token_type);
CREATE INDEX oauth_tokens_app_subject ON platform.oauth_tokens (app_id, subject_user_id);
CREATE INDEX oauth_tokens_subject ON platform.oauth_tokens (subject_user_id) WHERE subject_user_id IS NOT NULL;
CREATE INDEX oauth_tokens_expires ON platform.oauth_tokens (expires_at);

CREATE TABLE platform.oauth_webhooks (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    app_id uuid NOT NULL REFERENCES platform.oauth_apps(id),
    url text NOT NULL CHECK (url ~ '^https://[^[:space:]]+$' AND length(url) <= 512),
    description text NOT NULL DEFAULT '' CHECK (length(description) <= 200),
    events text[] NOT NULL CHECK (cardinality(events) BETWEEN 1 AND 16),
    secret_prefix text NOT NULL CHECK (btrim(secret_prefix) <> ''),
    secret_ciphertext bytea NOT NULL,
    enabled boolean NOT NULL DEFAULT true,
    revision int NOT NULL DEFAULT 1 CHECK (revision >= 1),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX oauth_webhooks_app ON platform.oauth_webhooks (app_id, created_at DESC, id DESC);

CREATE TABLE platform.oauth_webhook_deliveries (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    webhook_id uuid NOT NULL REFERENCES platform.oauth_webhooks(id) ON DELETE CASCADE,
    app_id uuid NOT NULL REFERENCES platform.oauth_apps(id),
    event_type text NOT NULL CHECK (btrim(event_type) <> ''),
    payload jsonb NOT NULL,
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','retrying','delivered','failed')),
    attempt_count int NOT NULL DEFAULT 0 CHECK (attempt_count >= 0),
    http_status int NOT NULL DEFAULT 0,
    error_code text NOT NULL DEFAULT '',
    created_at timestamptz NOT NULL DEFAULT now(),
    delivered_at timestamptz
);
CREATE INDEX oauth_webhook_deliveries_wh ON platform.oauth_webhook_deliveries (webhook_id, created_at DESC, id DESC);
CREATE INDEX oauth_webhook_deliveries_created ON platform.oauth_webhook_deliveries (created_at);
