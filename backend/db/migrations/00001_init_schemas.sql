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
    avatar_asset_id uuid,
    pending_avatar_asset_id uuid,
    avatar_review_state text NOT NULL DEFAULT '' CHECK (avatar_review_state IN ('','pending','rejected') AND (avatar_review_state = 'pending') = (pending_avatar_asset_id IS NOT NULL)),
    pending_display_name text CHECK (pending_display_name IS NULL OR (btrim(pending_display_name) <> '' AND char_length(pending_display_name) <= 80)),
    display_name_review_state text NOT NULL DEFAULT '' CHECK (display_name_review_state IN ('','pending','rejected') AND (display_name_review_state = 'pending') = (pending_display_name IS NOT NULL)),
    profile_revision int NOT NULL DEFAULT 1 CHECK (profile_revision >= 1),
    bio text NOT NULL DEFAULT '',
    preferred_school text NOT NULL DEFAULT '',
    preferred_locale text NOT NULL DEFAULT 'zh-CN',
    privacy_settings jsonb NOT NULL DEFAULT '{"show_avatar":true,"show_bio":true,"show_school":true,"show_badge":true,"show_department":true,"show_grade":false,"show_reviews":true,"show_resources":true}'::jsonb,
    group_card_consent jsonb NOT NULL DEFAULT '{"school":false,"grade":false,"department":false,"name":false,"student_id":false,"gender":false,"nickname":false}'::jsonb,
    username_changed_at timestamptz,
    closure_requested_at timestamptz,
    closure_effective_at timestamptz,
    password_hash text,
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','closing','disabled')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX users_closing ON identity.users (closure_effective_at) WHERE status = 'closing';
CREATE INDEX users_status_created ON identity.users (status, created_at DESC, id DESC);
CREATE INDEX users_avatar_pending ON identity.users (id) WHERE avatar_review_state = 'pending';
CREATE INDEX users_nickname_pending ON identity.users (id) WHERE display_name_review_state = 'pending';

CREATE TABLE identity.profile_screening_settings (
    singleton bool PRIMARY KEY DEFAULT true CHECK (singleton),
    nickname_enabled bool NOT NULL DEFAULT false,
    nickname_rule text NOT NULL DEFAULT 'pass' CHECK (nickname_rule IN ('pass','reject','refer')),
    avatar_enabled bool NOT NULL DEFAULT false,
    avatar_rule text NOT NULL DEFAULT 'pass' CHECK (avatar_rule IN ('pass','reject','refer')),
    revision int NOT NULL DEFAULT 1 CHECK (revision >= 1),
    updated_by uuid REFERENCES identity.users(id),
    updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO identity.profile_screening_settings(singleton) VALUES (true);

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
    digest text NOT NULL DEFAULT '' CHECK (digest = '' OR digest ~ '^[0-9a-f]{64}$'),
    source text NOT NULL DEFAULT 'version_update' CHECK (source IN ('registration','version_update','feature')),
    accepted_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, document_key, version)
);

CREATE TABLE platform.legal_documents (
    slug text PRIMARY KEY CHECK (slug ~ '^[a-z][a-z0-9]*(?:-[a-z0-9]+)*$' AND char_length(slug) <= 64),
    kind text NOT NULL CHECK (kind IN ('legal','help')),
    requires_consent bool NOT NULL DEFAULT false,
    requires_reading bool NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO platform.legal_documents(slug, kind, requires_consent, requires_reading) VALUES
    ('terms', 'legal', true, false),
    ('privacy', 'legal', true, false),
    ('review-faq', 'help', false, true);

CREATE TABLE platform.legal_document_versions (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    slug text NOT NULL REFERENCES platform.legal_documents(slug),
    version text NOT NULL CHECK (version ~ '^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$'),
    status text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','published','archived')),
    require_reread bool NOT NULL DEFAULT false,
    effective_date date,
    translations jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(translations) = 'object'),
    publication_digest text NOT NULL DEFAULT '' CHECK (publication_digest = '' OR publication_digest ~ '^[0-9a-f]{64}$'),
    variable_snapshot jsonb,
    published_at timestamptz,
    published_by uuid REFERENCES identity.users(id),
    revision int NOT NULL DEFAULT 1 CHECK (revision >= 1),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (slug, version),
    CHECK (
        status = 'draft'
        OR (
            effective_date IS NOT NULL
            AND published_at IS NOT NULL
            AND publication_digest ~ '^[0-9a-f]{64}$'
            AND variable_snapshot IS NOT NULL
            AND jsonb_typeof(variable_snapshot) = 'object'
            AND translations ?& ARRAY['zh-CN','en-US','fr-FR','ru-RU','ja-JP','ko-KR','es-ES','ar-EG']
        )
    )
);
CREATE INDEX legal_document_versions_pub ON platform.legal_document_versions (slug, effective_date DESC, published_at DESC, version DESC) WHERE status <> 'draft';
CREATE INDEX legal_document_versions_rev ON platform.legal_document_versions (slug, revision DESC);

INSERT INTO platform.legal_document_versions(slug, version, status, require_reread, effective_date, translations, publication_digest, variable_snapshot, published_at) VALUES
(
    'terms', 'v2026-01', 'published', false, '2026-01-01',
    '{"ar-EG":{"title":"شروط الخدمة","markdown":"مرحبًا بك في StuHelper. يُرجى قراءة شروط الخدمة هذه بعناية، ولا يجوز استخدام المنصة إلا بعد النقر للموافقة عليها. بالنقر على الموافقة، فإنك تتعهد بالالتزام بإرشادات المجتمع واحترام حقوق الملكية الفكرية واستخدام المنصة بشكل قانوني.","html":"<p>مرحبًا بك في StuHelper. يُرجى قراءة شروط الخدمة هذه بعناية، ولا يجوز استخدام المنصة إلا بعد النقر للموافقة عليها. بالنقر على الموافقة، فإنك تتعهد بالالتزام بإرشادات المجتمع واحترام حقوق الملكية الفكرية واستخدام المنصة بشكل قانوني.</p>\n"},"en-US":{"title":"Terms of Service","markdown":"Welcome to StuHelper. Please read these Terms of Service carefully; you may use the platform only after clicking to accept them. By clicking to accept, you agree to follow community guidelines, respect intellectual property, and use the platform lawfully.","html":"<p>Welcome to StuHelper. Please read these Terms of Service carefully; you may use the platform only after clicking to accept them. By clicking to accept, you agree to follow community guidelines, respect intellectual property, and use the platform lawfully.</p>\n"},"es-ES":{"title":"Términos del servicio","markdown":"Bienvenido a StuHelper. Lee atentamente estos Términos del servicio; solo podrás usar la plataforma después de hacer clic para aceptarlos. Al hacer clic en aceptar, te comprometes a cumplir las normas de la comunidad, respetar la propiedad intelectual y usar la plataforma de forma legal.","html":"<p>Bienvenido a StuHelper. Lee atentamente estos Términos del servicio; solo podrás usar la plataforma después de hacer clic para aceptarlos. Al hacer clic en aceptar, te comprometes a cumplir las normas de la comunidad, respetar la propiedad intelectual y usar la plataforma de forma legal.</p>\n"},"fr-FR":{"title":"Conditions d’utilisation","markdown":"Bienvenue sur StuHelper. Veuillez lire attentivement ces Conditions d’utilisation ; vous ne pouvez utiliser la plateforme qu’après avoir cliqué pour les accepter. En cliquant pour accepter, vous vous engagez à respecter les règles de la communauté, la propriété intellectuelle et la législation en vigueur.","html":"<p>Bienvenue sur StuHelper. Veuillez lire attentivement ces Conditions d’utilisation ; vous ne pouvez utiliser la plateforme qu’après avoir cliqué pour les accepter. En cliquant pour accepter, vous vous engagez à respecter les règles de la communauté, la propriété intellectuelle et la législation en vigueur.</p>\n"},"ja-JP":{"title":"利用規約","markdown":"StuHelper へようこそ。本利用規約をよくお読みのうえ、同意ボタンをクリックした後に本プラットフォームをご利用ください。同意をクリックすることで、コミュニティガイドラインの遵守、知的財産権の尊重、および適法な利用に同意したものとします。","html":"<p>StuHelper へようこそ。本利用規約をよくお読みのうえ、同意ボタンをクリックした後に本プラットフォームをご利用ください。同意をクリックすることで、コミュニティガイドラインの遵守、知的財産権の尊重、および適法な利用に同意したものとします。</p>\n"},"ko-KR":{"title":"이용약관","markdown":"StuHelper에 오신 것을 환영합니다. 본 이용약관을 주의 깊게 읽고 동의 버튼을 클릭한 후 플랫폼을 이용해 주세요. 동의를 클릭하면 커뮤니티 가이드라인을 준수하고 지식재산권을 존중하며 적법하게 플랫폼을 이용하는 데 동의하게 됩니다.","html":"<p>StuHelper에 오신 것을 환영합니다. 본 이용약관을 주의 깊게 읽고 동의 버튼을 클릭한 후 플랫폼을 이용해 주세요. 동의를 클릭하면 커뮤니티 가이드라인을 준수하고 지식재산권을 존중하며 적법하게 플랫폼을 이용하는 데 동의하게 됩니다.</p>\n"},"ru-RU":{"title":"Условия использования","markdown":"Добро пожаловать в StuHelper. Пожалуйста, внимательно прочитайте настоящие Условия использования; вы можете пользоваться платформой только после нажатия кнопки согласия. Нажимая «Принять», вы соглашаетесь соблюдать правила сообщества, уважать интеллектуальную собственность и использовать платформу законно.","html":"<p>Добро пожаловать в StuHelper. Пожалуйста, внимательно прочитайте настоящие Условия использования; вы можете пользоваться платформой только после нажатия кнопки согласия. Нажимая «Принять», вы соглашаетесь соблюдать правила сообщества, уважать интеллектуальную собственность и использовать платформу законно.</p>\n"},"zh-CN":{"title":"服务条款","markdown":"欢迎使用 StuHelper。请您仔细阅读本《服务条款》，在点击确认同意后方可使用本平台。点击同意即表示您承诺遵守社区规范、尊重知识产权并合法合规地使用平台功能。","html":"<p>欢迎使用 StuHelper。请您仔细阅读本《服务条款》，在点击确认同意后方可使用本平台。点击同意即表示您承诺遵守社区规范、尊重知识产权并合法合规地使用平台功能。</p>\n"}}'::jsonb,
    '0716c096cb20de97ab210e610bc211683cfb7095b3b88d0fe69e053ef03ff975',
    '{}'::jsonb,
    '2026-01-01T00:00:00Z'::timestamptz
),
(
    'privacy', 'v2026-01', 'published', false, '2026-01-01',
    '{"ar-EG":{"title":"سياسة الخصوصية","markdown":"تجمع StuHelper وتعالج الحد الأدنى فقط من بيانات الحساب والاستخدام اللازمة لتقديم ميزات المنصة، وتمنحك أدوات التحكم في الخصوصية وحق إغلاق الحساب.","html":"<p>تجمع StuHelper وتعالج الحد الأدنى فقط من بيانات الحساب والاستخدام اللازمة لتقديم ميزات المنصة، وتمنحك أدوات التحكم في الخصوصية وحق إغلاق الحساب.</p>\n"},"en-US":{"title":"Privacy Policy","markdown":"StuHelper collects and processes only the minimum account and usage data necessary to provide platform features, and gives you privacy controls and account closure rights.","html":"<p>StuHelper collects and processes only the minimum account and usage data necessary to provide platform features, and gives you privacy controls and account closure rights.</p>\n"},"es-ES":{"title":"Política de privacidad","markdown":"StuHelper recopila y procesa únicamente los datos mínimos de cuenta y uso necesarios para ofrecer las funciones de la plataforma, y te otorga controles de privacidad y el derecho a cerrar tu cuenta.","html":"<p>StuHelper recopila y procesa únicamente los datos mínimos de cuenta y uso necesarios para ofrecer las funciones de la plataforma, y te otorga controles de privacidad y el derecho a cerrar tu cuenta.</p>\n"},"fr-FR":{"title":"Politique de confidentialité","markdown":"StuHelper ne collecte et ne traite que les données minimales nécessaires au fonctionnement de la plateforme et vous offre des contrôles de confidentialité ainsi que le droit de fermer votre compte.","html":"<p>StuHelper ne collecte et ne traite que les données minimales nécessaires au fonctionnement de la plateforme et vous offre des contrôles de confidentialité ainsi que le droit de fermer votre compte.</p>\n"},"ja-JP":{"title":"プライバシーポリシー","markdown":"StuHelper は、プラットフォーム機能の提供に必要な最小限のアカウントおよび利用情報のみを収集・処理し、プライバシー設定およびアカウント削除の権利を提供します。","html":"<p>StuHelper は、プラットフォーム機能の提供に必要な最小限のアカウントおよび利用情報のみを収集・処理し、プライバシー設定およびアカウント削除の権利を提供します。</p>\n"},"ko-KR":{"title":"개인정보 처리방침","markdown":"StuHelper는 플랫폼 기능 제공에 필요한 최소한의 계정 및 이용 정보만 수집·처리하며, 개인정보 설정과 계정 삭제 권리를 제공합니다.","html":"<p>StuHelper는 플랫폼 기능 제공에 필요한 최소한의 계정 및 이용 정보만 수집·처리하며, 개인정보 설정과 계정 삭제 권리를 제공합니다.</p>\n"},"ru-RU":{"title":"Политика конфиденциальности","markdown":"StuHelper собирает и обрабатывает только минимальный объём данных аккаунта и использования, необходимый для работы платформы, предоставляя вам настройки приватности и право на удаление аккаунта.","html":"<p>StuHelper собирает и обрабатывает только минимальный объём данных аккаунта и использования, необходимый для работы платформы, предоставляя вам настройки приватности и право на удаление аккаунта.</p>\n"},"zh-CN":{"title":"隐私政策","markdown":"StuHelper 仅在提供平台功能所需的最小范围内收集和处理您的账户与使用信息，并为您提供隐私开关与账号注销权利。","html":"<p>StuHelper 仅在提供平台功能所需的最小范围内收集和处理您的账户与使用信息，并为您提供隐私开关与账号注销权利。</p>\n"}}'::jsonb,
    '5f556542ec89ee01818987c60e344d3c46653be7d02afcf07d164349a00cfbff',
    '{}'::jsonb,
    '2026-01-01T00:00:00Z'::timestamptz
);

-- +goose StatementBegin
CREATE FUNCTION platform.protect_legal_document_version() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'DELETE' THEN
        IF OLD.status <> 'draft' THEN
            RAISE EXCEPTION 'cannot delete non-draft legal document version' USING ERRCODE = '23514';
        END IF;
        RETURN OLD;
    END IF;
    IF TG_OP = 'UPDATE' AND OLD.status <> 'draft' THEN
        IF OLD.status = 'published' AND NEW.status = 'archived'
           AND NEW.id = OLD.id
           AND NEW.slug = OLD.slug
           AND NEW.version = OLD.version
           AND NEW.require_reread = OLD.require_reread
           AND NEW.effective_date = OLD.effective_date
           AND NEW.translations = OLD.translations
           AND NEW.publication_digest = OLD.publication_digest
           AND NEW.variable_snapshot IS NOT DISTINCT FROM OLD.variable_snapshot
           AND NEW.published_at IS NOT DISTINCT FROM OLD.published_at
           AND NEW.published_by IS NOT DISTINCT FROM OLD.published_by
           AND NEW.created_at = OLD.created_at
           AND NEW.revision = OLD.revision + 1
        THEN
            RETURN NEW;
        END IF;
        RAISE EXCEPTION 'published or archived legal document version is immutable' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER legal_document_version_immutable
    BEFORE UPDATE OR DELETE ON platform.legal_document_versions
    FOR EACH ROW EXECUTE FUNCTION platform.protect_legal_document_version();

CREATE TABLE platform.legal_variables (
    key text PRIMARY KEY CHECK (key ~ '^[a-z][a-z0-9_]{0,63}$' AND key NOT IN ('document_version','effective_date')),
    description text NOT NULL CHECK (char_length(btrim(description)) BETWEEN 1 AND 512),
    value text NOT NULL DEFAULT '' CHECK (char_length(value) <= 4096),
    revision int NOT NULL DEFAULT 1 CHECK (revision >= 1),
    updated_by uuid REFERENCES identity.users(id),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE identity.legal_reading_attempts (
    user_id uuid NOT NULL REFERENCES identity.users(id),
    slug text NOT NULL REFERENCES platform.legal_documents(slug),
    locale text NOT NULL CHECK (locale IN ('zh-CN','en-US','fr-FR','ru-RU','ja-JP','ko-KR','es-ES','ar-EG')),
    version text NOT NULL,
    digest text NOT NULL CHECK (digest ~ '^[0-9a-f]{64}$'),
    started_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, slug, locale),
    FOREIGN KEY (slug, version) REFERENCES platform.legal_document_versions(slug, version)
);

CREATE TABLE identity.legal_reading_confirmations (
    user_id uuid NOT NULL REFERENCES identity.users(id),
    slug text NOT NULL REFERENCES platform.legal_documents(slug),
    version text NOT NULL,
    locale text NOT NULL CHECK (locale IN ('zh-CN','en-US','fr-FR','ru-RU','ja-JP','ko-KR','es-ES','ar-EG')),
    digest text NOT NULL CHECK (digest ~ '^[0-9a-f]{64}$'),
    confirmed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, slug, version),
    FOREIGN KEY (slug, version) REFERENCES platform.legal_document_versions(slug, version)
);
CREATE INDEX legal_reading_confirmations_user ON identity.legal_reading_confirmations (user_id, slug, confirmed_at DESC);

CREATE TABLE identity.legal_consent_archive (
    account_ref text NOT NULL CHECK (account_ref ~ '^[0-9a-f]{64}$'),
    document_key text NOT NULL CHECK (btrim(document_key) <> ''),
    version text NOT NULL CHECK (btrim(version) <> ''),
    digest text NOT NULL DEFAULT '' CHECK (digest = '' OR digest ~ '^[0-9a-f]{64}$'),
    accepted_at timestamptz NOT NULL,
    source text NOT NULL DEFAULT 'version_update' CHECK (source IN ('registration','version_update','feature')),
    expires_at timestamptz NOT NULL,
    legal_hold_until timestamptz,
    legal_hold_ref text NOT NULL DEFAULT '' CHECK (char_length(legal_hold_ref) <= 200),
    delete_after timestamptz GENERATED ALWAYS AS (GREATEST(expires_at, COALESCE(legal_hold_until, expires_at))) STORED,
    PRIMARY KEY (account_ref, document_key, version, digest)
);
CREATE INDEX legal_consent_archive_delete ON identity.legal_consent_archive (delete_after, account_ref);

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
    teacher_reply boolean NOT NULL DEFAULT false,
    teacher_id uuid,
    enrollment_status text NOT NULL DEFAULT '',
    enrollment_verified boolean NOT NULL DEFAULT false,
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
    search_tsv tsvector GENERATED ALWAYS AS (to_tsvector('simple', coalesce(short_code,'') || ' ' || coalesce(title,'') || ' ' || coalesce(body,''))) STORED,
    revision int NOT NULL DEFAULT 1 CHECK (revision > 0),
    published_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (school_id,campus_id) REFERENCES core.campuses(school_id,id),
    FOREIGN KEY (school_id,term_id) REFERENCES core.terms(school_id,id),
    FOREIGN KEY (school_id,teacher_id) REFERENCES core.teachers(school_id,id),
    UNIQUE (school_id,id),
    CHECK (root_id <> id AND parent_id <> id),
    CHECK (NOT teacher_reply OR (kind = 'reply' AND signed = true AND teacher_id IS NOT NULL)),
    CHECK ((kind = 'course' AND enrollment_status IN ('enrolled','not_enrolled','unknown'))
        OR (kind <> 'course' AND enrollment_status = '' AND NOT enrollment_verified)),
    CHECK (NOT enrollment_verified OR enrollment_status IN ('enrolled','not_enrolled')),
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
CREATE INDEX reviews_search_tsv ON core.reviews USING gin (search_tsv);
CREATE INDEX reviews_search_tokens ON core.reviews USING gin (core.search_tokens(ARRAY[short_code, title, body]));
CREATE INDEX reviews_search_trgm ON core.reviews USING gin (core.join_text(ARRAY[short_code, title, body]) extensions.gin_trgm_ops);
CREATE INDEX reviews_teacher_replies ON core.reviews (root_id, id) WHERE state = 'published' AND teacher_reply;

CREATE TABLE core.review_teacher_notes (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    course_id uuid NOT NULL,
    owner_id uuid NOT NULL REFERENCES identity.users(id),
    teacher_id uuid NOT NULL,
    assessment text NOT NULL DEFAULT '' CHECK (char_length(assessment) <= 2000),
    references_text text NOT NULL DEFAULT '' CHECK (char_length(references_text) <= 2000),
    office_hours text NOT NULL DEFAULT '' CHECK (char_length(office_hours) <= 2000),
    revision int NOT NULL DEFAULT 1 CHECK (revision >= 1),
    deleted bool NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (school_id, course_id, owner_id),
    FOREIGN KEY (school_id, course_id) REFERENCES core.courses(school_id, id),
    FOREIGN KEY (school_id, teacher_id) REFERENCES core.teachers(school_id, id),
    CHECK (deleted = (assessment = '' AND references_text = '' AND office_hours = ''))
);
CREATE INDEX review_teacher_notes_course ON core.review_teacher_notes (school_id, course_id, updated_at DESC) WHERE NOT deleted;
CREATE INDEX review_teacher_notes_owner ON core.review_teacher_notes (owner_id);

CREATE TABLE core.review_histories (
    review_id uuid NOT NULL REFERENCES core.reviews(id) ON DELETE CASCADE,
    revision int NOT NULL CHECK (revision > 0),
    title text NOT NULL DEFAULT '',
    body text NOT NULL,
    ratings jsonb NOT NULL DEFAULT '{}'::jsonb,
    grade jsonb,
    assessment_method text NOT NULL DEFAULT '',
    disclosures text[] NOT NULL DEFAULT '{}',
    signed bool NOT NULL DEFAULT false,
    state text NOT NULL,
    change_origin text NOT NULL CHECK (change_origin IN ('create','edit','moderation','closure')),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (review_id, revision)
);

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
    school_id uuid REFERENCES core.schools(id),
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
    FOREIGN KEY (school_id,campus_id) REFERENCES core.campuses(school_id,id),
    CHECK (campus_id IS NULL OR school_id IS NOT NULL)
);
CREATE INDEX moderation_queue ON platform.moderation_tasks (module,state,school_id,campus_id,id);
CREATE INDEX moderation_target ON platform.moderation_tasks (module,target_id,state);

CREATE TABLE platform.moderation_decisions (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    task_id uuid NOT NULL UNIQUE REFERENCES platform.moderation_tasks(id),
    school_id uuid REFERENCES core.schools(id),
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
    protection_class text NOT NULL DEFAULT 'standard' CHECK (protection_class IN ('standard','restricted')),
    stored_size_bytes bigint NOT NULL CHECK (stored_size_bytes >= size_bytes),
    mime_type text NOT NULL,
    ref_count int NOT NULL DEFAULT 0 CHECK (ref_count>=0),
    state text NOT NULL CHECK (state IN ('uploading','ready','deleting','deleted')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (object_key='blobs/'||left(sha256,2)||'/'||id::text),
    CHECK (
        (protection_class = 'standard' AND stored_size_bytes = size_bytes)
        OR (protection_class = 'restricted' AND stored_size_bytes = 48 + size_bytes + ((size_bytes - 1) / 1048576 + 1) * 16)
    )
);
CREATE UNIQUE INDEX media_blobs_live ON core.media_blobs(storage_driver,protection_class,sha256) WHERE state IN ('uploading','ready');
CREATE INDEX media_blobs_gc ON core.media_blobs(state,updated_at) WHERE ref_count=0;

CREATE TABLE core.storage_envelopes (
    blob_id uuid PRIMARY KEY REFERENCES core.media_blobs(id) ON DELETE CASCADE,
    format_version smallint NOT NULL DEFAULT 1 CHECK (format_version = 1),
    cipher_suite smallint NOT NULL DEFAULT 1 CHECK (cipher_suite = 1),
    chunk_size int NOT NULL DEFAULT 1048576 CHECK (chunk_size = 1048576),
    key_id text NOT NULL CHECK (key_id ~ '^[0-9a-f]{16}$'),
    nonce_prefix bytea NOT NULL CHECK (octet_length(nonce_prefix) = 8),
    wrapped_dek bytea NOT NULL CHECK (octet_length(wrapped_dek) = 60),
    header_sha256 text NOT NULL CHECK (header_sha256 ~ '^[0-9a-f]{64}$'),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX storage_envelopes_key_id ON core.storage_envelopes(key_id, blob_id);

CREATE TABLE core.storage_replicas (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    blob_id uuid NOT NULL REFERENCES core.media_blobs(id) ON DELETE CASCADE,
    pool_kind text NOT NULL CHECK (pool_kind IN ('primary','managed')),
    node_id text NOT NULL CHECK (btrim(node_id) <> '' AND char_length(node_id) <= 128),
    driver_kind text NOT NULL CHECK (driver_kind IN ('local','s3','cos','bhpan')),
    remote_key text NOT NULL CHECK (btrim(remote_key) <> '' AND char_length(remote_key) <= 512),
    remote_revision text NOT NULL DEFAULT '' CHECK (char_length(remote_revision) <= 128),
    stored_size_bytes bigint NOT NULL CHECK (stored_size_bytes > 0),
    state text NOT NULL CHECK (state IN ('syncing','healthy','corrupt','draining','deleting','deleted')),
    verified_at timestamptz,
    last_error_code text NOT NULL DEFAULT '' CHECK (char_length(last_error_code) <= 64),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (blob_id, pool_kind, node_id)
);
CREATE INDEX storage_replicas_blob_active ON core.storage_replicas(blob_id, state) WHERE state <> 'deleted';
CREATE INDEX storage_replicas_node_drain ON core.storage_replicas(pool_kind, node_id, state, id) WHERE state <> 'deleted';
CREATE INDEX storage_replicas_verify ON core.storage_replicas(state, verified_at ASC NULLS FIRST, id ASC) WHERE state = 'healthy';

CREATE TABLE core.media_assets (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    owner_id uuid REFERENCES identity.users(id),
    blob_id uuid NOT NULL REFERENCES core.media_blobs(id),
    purpose text NOT NULL CHECK (purpose IN ('resource_file','community_image','profile_avatar','feedback_attachment','teacher_homepage_image')),
    filename text NOT NULL,
    mime_type text NOT NULL,
    size_bytes bigint NOT NULL,
    sha256 text NOT NULL,
    state text NOT NULL CHECK (state IN ('staging','active','quarantined','deleted')),
    module text,
    target_id uuid,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (owner_id IS NOT NULL OR purpose = 'teacher_homepage_image')
);
CREATE INDEX media_assets_staging ON core.media_assets(created_at,id) WHERE state='staging';
CREATE INDEX media_assets_owner ON core.media_assets(owner_id,sha256);
CREATE INDEX media_assets_blob ON core.media_assets(blob_id) WHERE state <> 'deleted';

ALTER TABLE identity.users
    ADD FOREIGN KEY (avatar_asset_id) REFERENCES core.media_assets(id),
    ADD FOREIGN KEY (pending_avatar_asset_id) REFERENCES core.media_assets(id);

CREATE TABLE core.media_uploads (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    owner_id uuid NOT NULL REFERENCES identity.users(id),
    school_id uuid REFERENCES core.schools(id),
    purpose text NOT NULL CHECK(purpose IN ('resource_file','community_image','profile_avatar','feedback_attachment','teacher_homepage_image')),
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
    linked_ext_available boolean NOT NULL DEFAULT true,
    mutual_aid jsonb,
    like_count int NOT NULL DEFAULT 0 CHECK (like_count>=0),
    comment_count int NOT NULL DEFAULT 0 CHECK (comment_count>=0),
    search_tsv tsvector GENERATED ALWAYS AS (to_tsvector('simple', coalesce(short_code,'') || ' ' || coalesce(title,'') || ' ' || coalesce(body,'') || ' ' || core.join_text(tags))) STORED,
    revision int NOT NULL DEFAULT 1,
    published_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (school_id,campus_id) REFERENCES core.campuses(school_id,id),
    CHECK (zone IN ('square','mutual_aid')),
    CHECK (channel ~ '^[a-z][a-z0-9_]{1,31}$'),
    CHECK ((linked_kind = '' AND linked_id IS NULL) OR (linked_kind ~ '^[a-z][a-z0-9_]{1,31}$' AND linked_id IS NOT NULL))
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
CREATE FUNCTION core.community_link_available(sid uuid, kind text, target uuid, ext_avail boolean) RETURNS boolean
LANGUAGE sql STABLE AS $$
    SELECT CASE kind
      WHEN '' THEN target IS NULL
      WHEN 'course' THEN EXISTS(SELECT FROM core.visible_courses WHERE school_id=sid AND id=target)
      WHEN 'teacher' THEN EXISTS(SELECT FROM core.visible_teachers WHERE school_id=sid AND id=target)
      WHEN 'resource' THEN EXISTS(SELECT FROM core.visible_resources WHERE school_id=sid AND id=target)
      ELSE target IS NOT NULL AND ext_avail END
$$;
-- +goose StatementEnd

CREATE VIEW core.visible_community_posts AS
SELECT p.*,s.slug AS school_slug FROM core.community_posts p JOIN core.schools s ON s.id=p.school_id
WHERE p.state='published' AND s.status='active' AND core.community_link_available(p.school_id,p.linked_kind,p.linked_id,p.linked_ext_available);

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
    box text NOT NULL CHECK (box IN ('interaction','review','verification','system')),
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
    pre_moderation_state text NOT NULL DEFAULT '' CHECK (pre_moderation_state IN ('','published','archived')),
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
    daily_quota int NOT NULL DEFAULT 10000 CHECK (daily_quota BETWEEN 100 AND 1000000),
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

CREATE TABLE platform.oauth_daily_quotas (
    app_id uuid NOT NULL REFERENCES platform.oauth_apps(id) ON DELETE CASCADE,
    day date NOT NULL,
    used int NOT NULL DEFAULT 0 CHECK (used >= 0),
    PRIMARY KEY (app_id, day)
);
CREATE INDEX oauth_daily_quotas_day ON platform.oauth_daily_quotas (day);

CREATE TABLE platform.oauth_deletion_notices (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    app_id uuid NOT NULL REFERENCES platform.oauth_apps(id),
    user_ref text NOT NULL CHECK (btrim(user_ref) <> ''),
    reason text NOT NULL CHECK (reason IN ('grant_revoked','account_closed','app_revoked')),
    acknowledgement text NOT NULL DEFAULT 'pending' CHECK (acknowledgement IN ('pending','deleted','retention_exception')),
    ack_note text NOT NULL DEFAULT '' CHECK (char_length(ack_note) <= 500),
    acknowledged_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX oauth_deletion_notices_app ON platform.oauth_deletion_notices (app_id, created_at DESC, id DESC);
CREATE INDEX oauth_deletion_notices_pending ON platform.oauth_deletion_notices (created_at, app_id) WHERE acknowledgement = 'pending';

CREATE TABLE core.search_heat_settings (
    singleton bool PRIMARY KEY DEFAULT true CHECK (singleton),
    view_weight float8 NOT NULL DEFAULT 1.0 CHECK (view_weight >= 0),
    favorite_weight float8 NOT NULL DEFAULT 3.0 CHECK (favorite_weight >= 0),
    review_weight float8 NOT NULL DEFAULT 5.0 CHECK (review_weight >= 0),
    interaction_weight float8 NOT NULL DEFAULT 2.0 CHECK (interaction_weight >= 0),
    window_days int NOT NULL DEFAULT 30 CHECK (window_days BETWEEN 1 AND 366),
    min_samples int NOT NULL DEFAULT 1 CHECK (min_samples >= 1),
    revision int NOT NULL DEFAULT 1 CHECK (revision >= 1),
    updated_by uuid REFERENCES identity.users(id),
    updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO core.search_heat_settings(singleton) VALUES (true);

CREATE TABLE core.target_daily_activity (
    school_id uuid NOT NULL REFERENCES core.schools(id),
    target_kind text NOT NULL CHECK (target_kind IN ('course','teacher','resource')),
    target_id uuid NOT NULL,
    day date NOT NULL,
    views bigint NOT NULL DEFAULT 0 CHECK (views >= 0),
    favorites bigint NOT NULL DEFAULT 0 CHECK (favorites >= 0),
    reviews bigint NOT NULL DEFAULT 0 CHECK (reviews >= 0),
    interactions bigint NOT NULL DEFAULT 0 CHECK (interactions >= 0),
    PRIMARY KEY (target_kind, target_id, day)
);
CREATE INDEX target_daily_activity_school ON core.target_daily_activity (school_id, target_kind, day DESC);
CREATE INDEX target_daily_activity_day ON core.target_daily_activity (day);

CREATE TABLE core.popular_rankings (
    school_id uuid NOT NULL REFERENCES core.schools(id),
    target_kind text NOT NULL CHECK (target_kind IN ('course','teacher','resource')),
    target_id uuid NOT NULL,
    score float8 NOT NULL,
    samples bigint NOT NULL CHECK (samples >= 0),
    refreshed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (school_id, target_kind, target_id)
);
CREATE INDEX popular_rankings_browse ON core.popular_rankings (school_id, target_kind, score DESC, target_id ASC);

CREATE TABLE core.recent_courses (
    user_id uuid NOT NULL REFERENCES identity.users(id),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    course_id uuid NOT NULL REFERENCES core.courses(id),
    visited_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, course_id)
);
CREATE INDEX recent_courses_user ON core.recent_courses (user_id, school_id, visited_at DESC, course_id);
CREATE INDEX recent_courses_visited ON core.recent_courses (visited_at);

CREATE TABLE platform.feedback_tickets (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    ticket_no text NOT NULL UNIQUE CHECK (ticket_no ~ '^FB[0-9]{12}$'),
    source text NOT NULL CHECK (source IN ('web','email')),
    dedupe_key text UNIQUE,
    reporter_id uuid REFERENCES identity.users(id),
    sender_email text NOT NULL DEFAULT '',
    external_message_id text NOT NULL DEFAULT '',
    auth_results text NOT NULL DEFAULT '',
    suspicious bool NOT NULL DEFAULT false,
    category text NOT NULL DEFAULT 'general' CHECK (category IN ('general','bug','suggestion','appeal','abuse','other')),
    subject text NOT NULL CHECK (char_length(btrim(subject)) BETWEEN 1 AND 200),
    state text NOT NULL DEFAULT 'new' CHECK (state IN ('new','processing','resolved','spam')),
    assignee_id uuid REFERENCES identity.users(id),
    related_task_id uuid REFERENCES platform.moderation_tasks(id),
    internal_note text NOT NULL DEFAULT '' CHECK (char_length(internal_note) <= 2000),
    revision int NOT NULL DEFAULT 1 CHECK (revision >= 1),
    received_at timestamptz NOT NULL DEFAULT now(),
    closed_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((source = 'web' AND reporter_id IS NOT NULL) OR (source = 'email' AND btrim(sender_email) <> ''))
);
CREATE INDEX feedback_tickets_browse ON platform.feedback_tickets (state, received_at DESC, id DESC);
CREATE INDEX feedback_tickets_assignee ON platform.feedback_tickets (assignee_id, state, id);
CREATE INDEX feedback_tickets_reporter ON platform.feedback_tickets (reporter_id, created_at DESC, id DESC) WHERE reporter_id IS NOT NULL;
CREATE INDEX feedback_tickets_closed ON platform.feedback_tickets (closed_at, id) WHERE closed_at IS NOT NULL;

CREATE TABLE platform.feedback_messages (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    ticket_id uuid NOT NULL REFERENCES platform.feedback_tickets(id) ON DELETE CASCADE,
    direction text NOT NULL CHECK (direction IN ('inbound','outbound')),
    author_id uuid REFERENCES identity.users(id),
    body text NOT NULL CHECK (char_length(btrim(body)) BETWEEN 1 AND 20000),
    delivery_state text NOT NULL DEFAULT 'delivered' CHECK (delivery_state IN ('delivered','sending','sent','failed','unknown')),
    idempotency_key text,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (ticket_id, idempotency_key)
);
CREATE INDEX feedback_messages_ticket ON platform.feedback_messages (ticket_id, created_at ASC, id ASC);

CREATE TABLE platform.feedback_attachments (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    ticket_id uuid NOT NULL REFERENCES platform.feedback_tickets(id) ON DELETE CASCADE,
    message_id uuid NOT NULL REFERENCES platform.feedback_messages(id) ON DELETE CASCADE,
    media_asset_id uuid REFERENCES core.media_assets(id),
    filename text NOT NULL CHECK (char_length(btrim(filename)) BETWEEN 1 AND 240),
    mime_type text NOT NULL CHECK (btrim(mime_type) <> ''),
    size_bytes bigint NOT NULL CHECK (size_bytes >= 0),
    status text NOT NULL CHECK (status IN ('stored','rejected')),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX feedback_attachments_ticket ON platform.feedback_attachments (ticket_id, id);
CREATE INDEX feedback_attachments_asset ON platform.feedback_attachments (media_asset_id) WHERE media_asset_id IS NOT NULL;

CREATE TABLE core.timetables (
    school_id uuid NOT NULL REFERENCES core.schools(id),
    term_id uuid NOT NULL,
    week_one_start date NOT NULL CHECK (EXTRACT(ISODOW FROM week_one_start) = 1),
    timezone text NOT NULL DEFAULT 'Asia/Shanghai' CHECK (btrim(timezone) <> '' AND timezone <> 'Local' AND char_length(timezone) <= 64),
    periods jsonb NOT NULL CHECK (jsonb_typeof(periods) = 'array' AND jsonb_array_length(periods) BETWEEN 1 AND 30),
    revision int NOT NULL DEFAULT 1 CHECK (revision >= 1),
    updated_by uuid REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (school_id, term_id),
    FOREIGN KEY (school_id, term_id) REFERENCES core.terms(school_id, id)
);

CREATE TABLE core.term_courses (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    term_id uuid NOT NULL,
    course_id uuid NOT NULL,
    department_id uuid,
    category_id uuid,
    nature_id uuid,
    external_ref text NOT NULL DEFAULT '' CHECK (char_length(external_ref) <= 128),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','inactive')),
    revision int NOT NULL DEFAULT 1 CHECK (revision >= 1),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (school_id, term_id, course_id),
    UNIQUE (school_id, id),
    FOREIGN KEY (school_id, term_id) REFERENCES core.terms(school_id, id),
    FOREIGN KEY (school_id, course_id) REFERENCES core.courses(school_id, id),
    FOREIGN KEY (school_id, department_id) REFERENCES core.departments(school_id, id),
    FOREIGN KEY (school_id, category_id) REFERENCES core.course_categories(school_id, id),
    FOREIGN KEY (school_id, nature_id) REFERENCES core.course_natures(school_id, id)
);
CREATE INDEX term_courses_course ON core.term_courses (school_id, course_id, term_id);
CREATE INDEX term_courses_term_status ON core.term_courses (school_id, term_id, status, id);
CREATE UNIQUE INDEX term_courses_external_ref ON core.term_courses (school_id, term_id, external_ref) WHERE external_ref <> '';

CREATE TABLE core.course_classes (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    term_course_id uuid NOT NULL,
    campus_id uuid,
    class_code text NOT NULL DEFAULT '' CHECK (char_length(class_code) <= 64),
    name text NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 120),
    capacity int CHECK (capacity IS NULL OR capacity BETWEEN 0 AND 10000),
    external_ref text NOT NULL DEFAULT '' CHECK (char_length(external_ref) <= 128),
    status text NOT NULL DEFAULT 'active' CHECK (status IN ('active','inactive')),
    revision int NOT NULL DEFAULT 1 CHECK (revision >= 1),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (school_id, id),
    FOREIGN KEY (school_id, term_course_id) REFERENCES core.term_courses(school_id, id) ON DELETE CASCADE,
    FOREIGN KEY (school_id, campus_id) REFERENCES core.campuses(school_id, id)
);
CREATE INDEX course_classes_term_course ON core.course_classes (school_id, term_course_id, status, id);
CREATE UNIQUE INDEX course_classes_external_ref ON core.course_classes (school_id, term_course_id, external_ref) WHERE external_ref <> '';

CREATE TABLE core.class_assignments (
    school_id uuid NOT NULL REFERENCES core.schools(id),
    class_id uuid NOT NULL,
    teacher_id uuid NOT NULL,
    role text NOT NULL DEFAULT 'instructor' CHECK (role IN ('instructor','assistant')),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (class_id, teacher_id),
    FOREIGN KEY (school_id, class_id) REFERENCES core.course_classes(school_id, id) ON DELETE CASCADE,
    FOREIGN KEY (school_id, teacher_id) REFERENCES core.teachers(school_id, id)
);
CREATE INDEX class_assignments_teacher ON core.class_assignments (school_id, teacher_id, class_id);

CREATE TABLE core.class_schedules (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    class_id uuid NOT NULL,
    weekday smallint CHECK (weekday IS NULL OR weekday BETWEEN 1 AND 7),
    start_period smallint CHECK (start_period IS NULL OR start_period BETWEEN 1 AND 30),
    end_period smallint CHECK (end_period IS NULL OR end_period BETWEEN 1 AND 30),
    weeks smallint[] NOT NULL DEFAULT '{}' CHECK (cardinality(weeks) <= 60),
    location text NOT NULL DEFAULT '' CHECK (char_length(location) <= 200),
    time_text text NOT NULL DEFAULT '' CHECK (char_length(time_text) <= 256),
    revision int NOT NULL DEFAULT 1 CHECK (revision >= 1),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (school_id, class_id) REFERENCES core.course_classes(school_id, id) ON DELETE CASCADE,
    CHECK (
        (weekday IS NULL AND start_period IS NULL AND end_period IS NULL AND cardinality(weeks) = 0 AND btrim(time_text) <> '')
        OR (weekday IS NOT NULL AND start_period IS NOT NULL AND end_period IS NOT NULL AND end_period >= start_period AND cardinality(weeks) >= 1)
    )
);
CREATE INDEX class_schedules_class ON core.class_schedules (school_id, class_id, weekday, start_period, id);

CREATE TABLE core.user_enrollments (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id uuid NOT NULL REFERENCES identity.users(id),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    term_id uuid NOT NULL,
    course_id uuid NOT NULL,
    class_id uuid,
    teacher_ids uuid[] NOT NULL DEFAULT '{}' CHECK (cardinality(teacher_ids) <= 50),
    source text NOT NULL CHECK (source IN ('manual','synced')),
    source_id text NOT NULL DEFAULT '' CHECK (char_length(source_id) <= 128),
    external_ref text NOT NULL DEFAULT '' CHECK (char_length(external_ref) <= 160),
    source_revision bigint NOT NULL DEFAULT 0 CHECK (source_revision >= 0),
    fetched_at timestamptz,
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (school_id, term_id) REFERENCES core.terms(school_id, id),
    FOREIGN KEY (school_id, course_id) REFERENCES core.courses(school_id, id),
    FOREIGN KEY (school_id, class_id) REFERENCES core.course_classes(school_id, id) ON DELETE SET NULL (class_id),
    CHECK (
        (source = 'manual' AND source_id = '' AND external_ref = '' AND source_revision = 0 AND fetched_at IS NULL)
        OR (source = 'synced' AND btrim(source_id) <> '' AND btrim(external_ref) <> '' AND source_revision >= 1 AND fetched_at IS NOT NULL)
    )
);
CREATE UNIQUE INDEX user_enrollments_synced_ref ON core.user_enrollments (user_id, school_id, source_id, external_ref) WHERE source = 'synced';
CREATE UNIQUE INDEX user_enrollments_manual_active ON core.user_enrollments (user_id, school_id, term_id, course_id, COALESCE(class_id, '00000000-0000-0000-0000-000000000000'::uuid)) WHERE source = 'manual' AND active;
CREATE INDEX user_enrollments_user_term ON core.user_enrollments (user_id, school_id, term_id, id) WHERE active;
CREATE INDEX user_enrollments_user_course ON core.user_enrollments (user_id, school_id, course_id, term_id) WHERE active;

CREATE TABLE core.teacher_homepage_sites (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    code text NOT NULL CHECK (code ~ '^[a-z0-9][a-z0-9_-]{1,47}$'),
    name text NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 120),
    base_url text NOT NULL CHECK (base_url ~ '^https://[^[:space:]]+$' AND char_length(base_url) <= 512),
    adapter_key text NOT NULL DEFAULT '' CHECK (adapter_key = '' OR adapter_key ~ '^[a-z][a-z0-9_.-]{1,63}$'),
    enabled boolean NOT NULL DEFAULT true,
    schedule_enabled boolean NOT NULL DEFAULT false,
    schedule_days smallint[] NOT NULL DEFAULT '{1}' CHECK (cardinality(schedule_days) BETWEEN 1 AND 28),
    schedule_start_minute int NOT NULL DEFAULT 690 CHECK (schedule_start_minute BETWEEN 0 AND 1439),
    schedule_window_minutes int NOT NULL DEFAULT 15 CHECK (schedule_window_minutes BETWEEN 5 AND 120 AND schedule_start_minute + schedule_window_minutes <= 1440),
    schedule_timezone text NOT NULL DEFAULT 'Asia/Shanghai' CHECK (btrim(schedule_timezone) <> '' AND schedule_timezone <> 'Local' AND char_length(schedule_timezone) <= 64),
    revision int NOT NULL DEFAULT 1 CHECK (revision >= 1),
    updated_by uuid REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (school_id, code),
    UNIQUE (school_id, id)
);
CREATE INDEX teacher_homepage_sites_enabled ON core.teacher_homepage_sites (school_id, enabled, id);

CREATE TABLE core.teacher_homepage_allowlists (
    school_id uuid PRIMARY KEY REFERENCES core.schools(id),
    allowed_domains text[] NOT NULL DEFAULT '{}' CHECK (cardinality(allowed_domains) <= 64),
    allowed_fields jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(allowed_fields) = 'array' AND jsonb_array_length(allowed_fields) <= 256),
    fields_customized boolean NOT NULL DEFAULT false,
    excluded_photo_sha256s text[] NOT NULL DEFAULT '{}' CHECK (cardinality(excluded_photo_sha256s) <= 200),
    revision int NOT NULL DEFAULT 1 CHECK (revision >= 1),
    updated_by uuid REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE core.teacher_homepage_profiles (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    site_id uuid NOT NULL,
    source_key text NOT NULL CHECK (source_key ~ '^[a-z0-9][a-z0-9_:-]{1,127}$'),
    source_url text NOT NULL CHECK (source_url ~ '^https://[^[:space:]]+$' AND char_length(source_url) <= 1024),
    name text NOT NULL CHECK (char_length(btrim(name)) BETWEEN 1 AND 256),
    unit text NOT NULL DEFAULT '' CHECK (char_length(unit) <= 512),
    position text NOT NULL DEFAULT '' CHECK (char_length(position) <= 512),
    education text NOT NULL DEFAULT '' CHECK (char_length(education) <= 512),
    degree text NOT NULL DEFAULT '' CHECK (char_length(degree) <= 512),
    discipline text NOT NULL DEFAULT '' CHECK (char_length(discipline) <= 512),
    email text NOT NULL DEFAULT '' CHECK (char_length(email) <= 512),
    phone text NOT NULL DEFAULT '' CHECK (char_length(phone) <= 512),
    office_location text NOT NULL DEFAULT '' CHECK (char_length(office_location) <= 512),
    hire_date text NOT NULL DEFAULT '' CHECK (char_length(hire_date) <= 128),
    biography_html text NOT NULL DEFAULT '' CHECK (char_length(biography_html) <= 32000),
    research_html text NOT NULL DEFAULT '' CHECK (char_length(research_html) <= 32000),
    supervisors text[] NOT NULL DEFAULT '{}' CHECK (cardinality(supervisors) <= 4),
    extra_fields jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(extra_fields) = 'array' AND jsonb_array_length(extra_fields) <= 128),
    sections jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(sections) = 'array' AND jsonb_array_length(sections) <= 64),
    photo_asset_id uuid REFERENCES core.media_assets(id),
    photo_width int CHECK (photo_width IS NULL OR photo_width BETWEEN 1 AND 4096),
    photo_height int CHECK (photo_height IS NULL OR photo_height BETWEEN 1 AND 4096),
    auto_teacher_id uuid,
    match_reason text NOT NULL DEFAULT '' CHECK (match_reason IN ('','catalog_name_absent','catalog_unit_missing','site_unit_missing','unit_mismatch','ambiguous_catalog','ambiguous_site','site_unavailable')),
    candidate_teacher_ids uuid[] NOT NULL DEFAULT '{}' CHECK (cardinality(candidate_teacher_ids) <= 100),
    candidate_count int NOT NULL DEFAULT 0 CHECK (candidate_count >= cardinality(candidate_teacher_ids)),
    source_digest text NOT NULL DEFAULT '' CHECK (source_digest = '' OR source_digest ~ '^[0-9a-f]{64}$'),
    present boolean NOT NULL DEFAULT true,
    fetched_at timestamptz NOT NULL DEFAULT now(),
    revision int NOT NULL DEFAULT 1 CHECK (revision >= 1),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (school_id, site_id, source_key),
    UNIQUE (school_id, source_url),
    UNIQUE (school_id, id),
    FOREIGN KEY (school_id, site_id) REFERENCES core.teacher_homepage_sites(school_id, id),
    FOREIGN KEY (school_id, auto_teacher_id) REFERENCES core.teachers(school_id, id),
    CHECK ((photo_asset_id IS NULL) = (photo_width IS NULL AND photo_height IS NULL))
);
CREATE INDEX teacher_homepage_profiles_auto ON core.teacher_homepage_profiles (school_id, auto_teacher_id) WHERE auto_teacher_id IS NOT NULL AND present;
CREATE INDEX teacher_homepage_profiles_unmatched ON core.teacher_homepage_profiles (school_id, match_reason, id) WHERE match_reason <> '' AND present;
CREATE INDEX teacher_homepage_profiles_photo ON core.teacher_homepage_profiles (photo_asset_id) WHERE photo_asset_id IS NOT NULL;

-- +goose StatementBegin
CREATE FUNCTION core.check_teacher_homepage_photo_exclusion() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    digest text;
BEGIN
    IF NEW.photo_asset_id IS NULL THEN
        RETURN NEW;
    END IF;
    SELECT a.sha256 INTO digest FROM core.media_assets a WHERE a.id = NEW.photo_asset_id;
    IF digest IS NOT NULL AND EXISTS (
        SELECT 1 FROM core.teacher_homepage_allowlists l
        WHERE l.school_id = NEW.school_id AND digest = ANY(l.excluded_photo_sha256s)
    ) THEN
        RAISE EXCEPTION 'teacher homepage photo sha256 is excluded' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER teacher_homepage_profiles_photo_exclusion
    BEFORE INSERT OR UPDATE OF photo_asset_id ON core.teacher_homepage_profiles
    FOR EACH ROW EXECUTE FUNCTION core.check_teacher_homepage_photo_exclusion();

CREATE TABLE core.teacher_homepage_body_assets (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    profile_id uuid NOT NULL,
    kind text NOT NULL CHECK (kind IN ('image','video','attachment')),
    field text NOT NULL CHECK (field IN ('biography','research','sections')),
    section_title text NOT NULL DEFAULT '' CHECK (char_length(section_title) <= 160),
    title text NOT NULL DEFAULT '' CHECK (char_length(title) <= 160),
    link_url text NOT NULL CHECK (link_url ~ '^https?://[^[:space:]]+$' AND char_length(link_url) <= 2048),
    media_asset_id uuid REFERENCES core.media_assets(id),
    width int CHECK (width IS NULL OR width BETWEEN 1 AND 8192),
    height int CHECK (height IS NULL OR height BETWEEN 1 AND 8192),
    sort_order int NOT NULL DEFAULT 0 CHECK (sort_order >= 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((field = 'sections') = (section_title <> '')),
    CHECK ((media_asset_id IS NULL) = (width IS NULL AND height IS NULL)),
    CHECK (kind = 'image' OR media_asset_id IS NULL),
    FOREIGN KEY (school_id, profile_id) REFERENCES core.teacher_homepage_profiles(school_id, id) ON DELETE CASCADE
);
CREATE INDEX teacher_homepage_body_assets_profile ON core.teacher_homepage_body_assets (profile_id, sort_order, id);
CREATE INDEX teacher_homepage_body_assets_media ON core.teacher_homepage_body_assets (media_asset_id) WHERE media_asset_id IS NOT NULL;

CREATE TABLE core.teacher_homepage_match_decisions (
    school_id uuid NOT NULL REFERENCES core.schools(id),
    profile_id uuid NOT NULL,
    action text NOT NULL CHECK (action IN ('bind','reject','revoke')),
    teacher_id uuid,
    revision int NOT NULL DEFAULT 1 CHECK (revision >= 1),
    decided_by uuid NOT NULL REFERENCES identity.users(id),
    reason text NOT NULL DEFAULT '' CHECK (char_length(reason) <= 500),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (school_id, profile_id),
    FOREIGN KEY (school_id, profile_id) REFERENCES core.teacher_homepage_profiles(school_id, id) ON DELETE CASCADE,
    FOREIGN KEY (school_id, teacher_id) REFERENCES core.teachers(school_id, id),
    CHECK ((action = 'bind') = (teacher_id IS NOT NULL))
);
CREATE UNIQUE INDEX teacher_homepage_match_decisions_teacher ON core.teacher_homepage_match_decisions (school_id, teacher_id) WHERE action = 'bind';

CREATE TABLE core.teacher_homepage_controls (
    school_id uuid NOT NULL REFERENCES core.schools(id),
    teacher_id uuid NOT NULL,
    page_visibility text NOT NULL DEFAULT 'visible' CHECK (page_visibility IN ('visible','hidden','stopped')),
    independent boolean NOT NULL DEFAULT false,
    rules jsonb NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(rules) = 'array' AND jsonb_array_length(rules) <= 256),
    override_photo_asset_id uuid REFERENCES core.media_assets(id),
    override_photo_width int CHECK (override_photo_width IS NULL OR override_photo_width BETWEEN 1 AND 4096),
    override_photo_height int CHECK (override_photo_height IS NULL OR override_photo_height BETWEEN 1 AND 4096),
    revision int NOT NULL DEFAULT 1 CHECK (revision >= 1),
    updated_by uuid REFERENCES identity.users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (school_id, teacher_id),
    FOREIGN KEY (school_id, teacher_id) REFERENCES core.teachers(school_id, id),
    CHECK ((override_photo_asset_id IS NULL) = (override_photo_width IS NULL AND override_photo_height IS NULL))
);
CREATE INDEX teacher_homepage_controls_override_photo ON core.teacher_homepage_controls (override_photo_asset_id) WHERE override_photo_asset_id IS NOT NULL;

CREATE TABLE core.teacher_homepage_refresh_runs (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    site_id uuid,
    river_job_id bigint,
    mode text NOT NULL CHECK (mode IN ('incremental','full')),
    trigger text NOT NULL CHECK (trigger IN ('manual','scheduled')),
    status text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','running','succeeded','failed','timed_out')),
    requested_by uuid REFERENCES identity.users(id),
    requested_at timestamptz NOT NULL DEFAULT now(),
    started_at timestamptz,
    finished_at timestamptz,
    deadline_at timestamptz NOT NULL,
    duration_ms bigint NOT NULL DEFAULT 0 CHECK (duration_ms >= 0),
    requests_count bigint NOT NULL DEFAULT 0 CHECK (requests_count >= 0),
    sites_fetched int NOT NULL DEFAULT 0 CHECK (sites_fetched >= 0),
    matched_count int NOT NULL DEFAULT 0 CHECK (matched_count >= 0),
    unmatched_count int NOT NULL DEFAULT 0 CHECK (unmatched_count >= 0),
    failure_reason text NOT NULL DEFAULT '' CHECK (failure_reason IN ('','no_scraper_registered','crawl_failed','request_failed','invalid_snapshot','import_conflict','dependency_unavailable','worker_interrupted','timeout')),
    diagnostic jsonb NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(diagnostic) = 'object'),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (school_id, site_id) REFERENCES core.teacher_homepage_sites(school_id, id) ON DELETE SET NULL (site_id)
);
CREATE UNIQUE INDEX teacher_homepage_refresh_runs_inflight ON core.teacher_homepage_refresh_runs (school_id) WHERE status IN ('queued','running');
CREATE INDEX teacher_homepage_refresh_runs_school ON core.teacher_homepage_refresh_runs (school_id, requested_at DESC, id DESC);
CREATE INDEX teacher_homepage_refresh_runs_prune ON core.teacher_homepage_refresh_runs (requested_at, id) WHERE status IN ('succeeded','failed','timed_out');

CREATE TABLE core.teacher_homepage_request_assets (
    task_id uuid PRIMARY KEY REFERENCES platform.moderation_tasks(id) ON DELETE CASCADE,
    media_asset_id uuid NOT NULL REFERENCES core.media_assets(id),
    width int NOT NULL CHECK (width BETWEEN 1 AND 4096),
    height int NOT NULL CHECK (height BETWEEN 1 AND 4096),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX teacher_homepage_request_assets_media ON core.teacher_homepage_request_assets (media_asset_id);
