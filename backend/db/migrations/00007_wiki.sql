-- +goose Up
ALTER TABLE platform.moderation_tasks
  ADD COLUMN group_id text NOT NULL DEFAULT '*',
  ADD CONSTRAINT moderation_task_group_shape CHECK (
    (module <> 'wiki' AND group_id = '*') OR
    (module = 'wiki' AND school_id IS NOT NULL AND
     group_id ~ '^wiki[.][0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$')
  ),
  ADD CONSTRAINT wiki_report_waiting CHECK (
    module <> 'wiki' OR content_kind <> 'wiki_report' OR state <> 'waiting' OR
    (reporter_id IS NOT NULL AND jsonb_typeof(payload->'revision_id') = 'string' AND
     NULLIF(btrim(payload->>'revision_id'), '') IS NOT NULL)
  );
CREATE INDEX moderation_scope_queue_school ON platform.moderation_tasks
  (module, school_id, group_id, state, id);
-- Wiki reports identify an immutable revision in the payload. A page's
-- optimistic revision can cover reports for several different versions.
DROP INDEX platform.moderation_report_revision;
CREATE UNIQUE INDEX moderation_report_revision ON platform.moderation_tasks
    (module,content_kind,target_id,target_revision,reporter_id)
    WHERE module <> 'wiki' AND (right(content_kind,7)='_report' OR content_kind='teacher_homepage_complaint')
      AND (state='waiting' OR (state='decided' AND decision_action='reject'));
CREATE UNIQUE INDEX wiki_one_report_per_revision ON platform.moderation_tasks
  (target_id, reporter_id, (payload->>'revision_id'))
  WHERE module = 'wiki' AND content_kind = 'wiki_report' AND state = 'waiting';

ALTER TABLE core.media_assets
  DROP CONSTRAINT media_assets_purpose_check,
  DROP CONSTRAINT media_assets_check,
  ADD COLUMN school_id uuid REFERENCES core.schools(id),
  ADD CONSTRAINT media_assets_purpose_check CHECK (purpose IN (
    'resource_file', 'community_image', 'profile_avatar',
    'feedback_attachment', 'teacher_homepage_image', 'wiki_image'
  )),
  ADD CONSTRAINT media_assets_check CHECK (owner_id IS NOT NULL OR purpose IN ('teacher_homepage_image', 'wiki_image')),
  ADD CONSTRAINT wiki_asset_school CHECK (purpose <> 'wiki_image' OR school_id IS NOT NULL);

ALTER TABLE core.media_uploads
  DROP CONSTRAINT media_uploads_purpose_check,
  ADD CONSTRAINT media_uploads_purpose_check CHECK (purpose IN (
    'resource_file', 'community_image', 'profile_avatar',
    'feedback_attachment', 'teacher_homepage_image', 'wiki_image'
  )),
  ADD CONSTRAINT wiki_upload_school CHECK (purpose <> 'wiki_image' OR school_id IS NOT NULL);

ALTER TABLE core.favorite_items
  DROP CONSTRAINT favorite_items_target_kind_check,
  ADD CONSTRAINT favorite_items_target_kind_check
    CHECK (target_kind IN ('course', 'teacher', 'resource', 'post', 'review', 'wiki'));

CREATE TABLE core.wiki_sections (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  school_id uuid NOT NULL REFERENCES core.schools(id),
  slug text NOT NULL CHECK (slug ~ '^[a-z0-9][a-z0-9-]{0,63}$'),
  names jsonb NOT NULL CHECK (jsonb_typeof(names) = 'object' AND names ? 'zh-CN'),
  nav_group text NOT NULL DEFAULT '' CHECK (length(nav_group) <= 64),
  sort_order int NOT NULL DEFAULT 0,
  status text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'archived')),
  revision int NOT NULL DEFAULT 1 CHECK (revision > 0),
  UNIQUE (school_id, id),
  UNIQUE (school_id, slug)
);
CREATE INDEX wiki_section_order ON core.wiki_sections (school_id, status, sort_order, id);

CREATE TABLE core.wiki_pages (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  school_id uuid NOT NULL,
  section_id uuid NOT NULL,
  campus_id uuid,
  parent_id uuid,
  sort_order int NOT NULL DEFAULT 0,
  short_code text NOT NULL UNIQUE CHECK (short_code ~ '^[1-9][0-9]{9}$'),
  state text NOT NULL DEFAULT 'new' CHECK (state IN ('new', 'published', 'hidden', 'removed')),
  protection text NOT NULL DEFAULT 'open' CHECK (protection IN ('open', 'trusted', 'reviewers')),
  ai_hold boolean NOT NULL DEFAULT false,
  creator_id uuid REFERENCES identity.users(id),
  active_revision_id uuid,
  revision int NOT NULL DEFAULT 1 CHECK (revision > 0),
  updated_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (school_id, id),
  FOREIGN KEY (school_id, section_id) REFERENCES core.wiki_sections(school_id, id),
  FOREIGN KEY (school_id, campus_id) REFERENCES core.campuses(school_id, id),
  FOREIGN KEY (school_id, parent_id) REFERENCES core.wiki_pages(school_id, id),
  CHECK (id IS DISTINCT FROM parent_id),
  CHECK (
    (state = 'new' AND creator_id IS NOT NULL AND active_revision_id IS NULL) OR
    (state IN ('published', 'hidden') AND creator_id IS NULL AND active_revision_id IS NOT NULL) OR
    (state = 'removed' AND creator_id IS NULL)
  )
);
CREATE INDEX wiki_page_children ON core.wiki_pages (school_id, parent_id, sort_order, id);
CREATE INDEX wiki_section_pages ON core.wiki_pages (school_id, section_id, state, id);
CREATE INDEX wiki_new_owner ON core.wiki_pages (creator_id, id) WHERE state = 'new';

-- 只追加正式历史表（运行角色仅授 SELECT, INSERT，绝无 UPDATE/DELETE）
CREATE TABLE core.wiki_revisions (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  page_id uuid NOT NULL REFERENCES core.wiki_pages(id),
  version_no int NOT NULL CHECK (version_no > 0),
  base_revision_id uuid,
  rollback_of uuid,
  origin text NOT NULL CHECK (origin IN ('review', 'trusted', 'rollback', 'import')),
  title text NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 200),
  slug text NOT NULL DEFAULT '' CHECK (slug = '' OR slug ~ '^[a-z0-9][a-z0-9-]{0,95}$'),
  markdown text NOT NULL CHECK (octet_length(markdown) BETWEEN 1 AND 262144),
  summary text NOT NULL CHECK (length(btrim(summary)) BETWEEN 1 AND 300),
  content_hash bytea NOT NULL CHECK (octet_length(content_hash) = 32),
  added_lines int,
  removed_lines int,
  published_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (page_id, id),
  UNIQUE (page_id, version_no),
  FOREIGN KEY (page_id, base_revision_id) REFERENCES core.wiki_revisions(page_id, id),
  FOREIGN KEY (page_id, rollback_of) REFERENCES core.wiki_revisions(page_id, id),
  CHECK ((version_no = 1) = (base_revision_id IS NULL)),
  CHECK ((origin = 'rollback') = (rollback_of IS NOT NULL)),
  CHECK (id IS DISTINCT FROM base_revision_id AND id IS DISTINCT FROM rollback_of),
  CHECK (
    (added_lines IS NULL) = (removed_lines IS NULL) AND
    (added_lines IS NULL OR (added_lines >= 0 AND removed_lines >= 0))
  )
);
ALTER TABLE core.wiki_pages ADD CONSTRAINT wiki_current_same_page
  FOREIGN KEY (id, active_revision_id) REFERENCES core.wiki_revisions(page_id, id)
  DEFERRABLE INITIALLY DEFERRED;

-- 独立署名表（注销到期即隐藏，最终清理直接 DELETE 而不改 wiki_revisions）
CREATE TABLE core.wiki_credits (
  revision_id uuid PRIMARY KEY REFERENCES core.wiki_revisions(id),
  author_id uuid NOT NULL REFERENCES identity.users(id)
);
CREATE INDEX wiki_author ON core.wiki_credits (author_id, revision_id);

-- 独立治理与巡查状态表（支持精确回滚继承与根版本封存级联失效）
CREATE TABLE core.wiki_controls (
  revision_id uuid PRIMARY KEY,
  page_id uuid NOT NULL,
  suppressed boolean NOT NULL DEFAULT false,
  checked_at timestamptz,
  checked_from_revision_id uuid,
  FOREIGN KEY (page_id, revision_id) REFERENCES core.wiki_revisions(page_id, id),
  FOREIGN KEY (page_id, checked_from_revision_id) REFERENCES core.wiki_revisions(page_id, id),
  CHECK (NOT suppressed OR checked_at IS NULL),
  CHECK (checked_from_revision_id IS NULL OR (checked_at IS NOT NULL AND NOT suppressed AND checked_from_revision_id <> revision_id))
);
CREATE INDEX wiki_unchecked ON core.wiki_controls (page_id, revision_id)
  WHERE NOT suppressed AND checked_at IS NULL;

CREATE TABLE core.wiki_drafts (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  page_id uuid NOT NULL REFERENCES core.wiki_pages(id),
  owner_id uuid NOT NULL REFERENCES identity.users(id),
  base_revision_id uuid,
  title text NOT NULL DEFAULT '' CHECK (length(title) <= 200),
  slug text NOT NULL DEFAULT '' CHECK (length(slug) <= 96),
  markdown text NOT NULL DEFAULT '' CHECK (octet_length(markdown) <= 262144),
  summary text NOT NULL DEFAULT '' CHECK (length(summary) <= 300),
  revision int NOT NULL DEFAULT 1 CHECK (revision > 0),
  updated_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL CHECK (expires_at > updated_at),
  UNIQUE (page_id, owner_id),
  UNIQUE (page_id, id),
  FOREIGN KEY (page_id, base_revision_id) REFERENCES core.wiki_revisions(page_id, id)
);
CREATE INDEX wiki_draft_expiry ON core.wiki_drafts (expires_at, id);
CREATE INDEX wiki_draft_owner ON core.wiki_drafts (owner_id, updated_at DESC, id DESC);

CREATE TABLE core.wiki_submissions (
  id uuid PRIMARY KEY DEFAULT uuidv7(),
  task_id uuid NOT NULL UNIQUE REFERENCES platform.moderation_tasks(id),
  page_id uuid NOT NULL REFERENCES core.wiki_pages(id),
  author_id uuid NOT NULL REFERENCES identity.users(id),
  base_revision_id uuid,
  title text NOT NULL CHECK (length(btrim(title)) BETWEEN 1 AND 200),
  slug text NOT NULL DEFAULT '' CHECK (slug = '' OR slug ~ '^[a-z0-9][a-z0-9-]{0,95}$'),
  markdown text NOT NULL CHECK (octet_length(markdown) BETWEEN 1 AND 262144),
  summary text NOT NULL CHECK (length(btrim(summary)) BETWEEN 1 AND 300),
  content_hash bytea NOT NULL CHECK (octet_length(content_hash) = 32),
  submitted_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (page_id, id),
  FOREIGN KEY (page_id, base_revision_id) REFERENCES core.wiki_revisions(page_id, id)
);
CREATE INDEX wiki_submit_owner ON core.wiki_submissions (author_id, page_id, id);
CREATE INDEX wiki_submit_page ON core.wiki_submissions (page_id, author_id);

-- 页面级图片资产登记与三态关系表（历史版本保留配图保证回滚不破图）
CREATE TABLE core.wiki_images (
  asset_id uuid PRIMARY KEY REFERENCES core.media_assets(id),
  page_id uuid NOT NULL REFERENCES core.wiki_pages(id),
  UNIQUE (page_id, asset_id)
);
CREATE TABLE core.wiki_draft_images (
  page_id uuid NOT NULL, draft_id uuid NOT NULL, asset_id uuid NOT NULL,
  PRIMARY KEY (draft_id, asset_id),
  FOREIGN KEY (page_id, draft_id) REFERENCES core.wiki_drafts(page_id, id) ON DELETE CASCADE,
  FOREIGN KEY (page_id, asset_id) REFERENCES core.wiki_images(page_id, asset_id)
);
CREATE INDEX wiki_draft_asset ON core.wiki_draft_images (asset_id);

CREATE TABLE core.wiki_submission_images (
  page_id uuid NOT NULL, submission_id uuid NOT NULL, asset_id uuid NOT NULL,
  PRIMARY KEY (submission_id, asset_id),
  FOREIGN KEY (page_id, submission_id) REFERENCES core.wiki_submissions(page_id, id) ON DELETE CASCADE,
  FOREIGN KEY (page_id, asset_id) REFERENCES core.wiki_images(page_id, asset_id)
);
CREATE INDEX wiki_submission_asset ON core.wiki_submission_images (asset_id);

CREATE TABLE core.wiki_revision_images (
  page_id uuid NOT NULL, revision_id uuid NOT NULL, asset_id uuid NOT NULL,
  PRIMARY KEY (revision_id, asset_id),
  FOREIGN KEY (page_id, revision_id) REFERENCES core.wiki_revisions(page_id, id),
  FOREIGN KEY (page_id, asset_id) REFERENCES core.wiki_images(page_id, asset_id)
);
CREATE INDEX wiki_revision_asset ON core.wiki_revision_images (asset_id);

-- 当前发布态链接投影表（发布/回滚原子替换；隐藏/移除清空；允许自链入表，反链去重过滤自身）
CREATE TABLE core.wiki_links (
  school_id uuid NOT NULL,
  page_id uuid NOT NULL,
  revision_id uuid NOT NULL,
  position int NOT NULL CHECK (position >= 0),
  target_id uuid NOT NULL,
  fragment text NOT NULL DEFAULT '' CHECK (length(fragment) <= 240),
  PRIMARY KEY (page_id, position),
  FOREIGN KEY (school_id, page_id) REFERENCES core.wiki_pages(school_id, id),
  FOREIGN KEY (page_id, revision_id) REFERENCES core.wiki_revisions(page_id, id),
  FOREIGN KEY (school_id, target_id) REFERENCES core.wiki_pages(school_id, id)
);
CREATE INDEX wiki_backlinks ON core.wiki_links (school_id, target_id, page_id);

-- 当前发布态全文搜索投影表（不截断 16k，完整覆盖 256 KiB 中文页）
CREATE TABLE core.wiki_search (
  page_id uuid PRIMARY KEY REFERENCES core.wiki_pages(id),
  revision_id uuid NOT NULL,
  short_code text NOT NULL,
  title text NOT NULL,
  body_text text NOT NULL,
  parser_version int NOT NULL CHECK (parser_version > 0),
  tokens text[] GENERATED ALWAYS AS
    (core.search_tokens(ARRAY[short_code, title, body_text])) STORED,
  search_tsv tsvector GENERATED ALWAYS AS (
    setweight(to_tsvector('simple'::regconfig, short_code || ' ' || title), 'A') ||
    setweight(to_tsvector('simple'::regconfig, body_text), 'B')
  ) STORED,
  FOREIGN KEY (page_id, revision_id) REFERENCES core.wiki_revisions(page_id, id)
);
CREATE INDEX wiki_search_tokens ON core.wiki_search USING gin (tokens);
CREATE INDEX wiki_search_tsv ON core.wiki_search USING gin (search_tsv);
CREATE INDEX wiki_search_trgm ON core.wiki_search USING gin
  (core.join_text(ARRAY[short_code, title, body_text]) extensions.gin_trgm_ops);

-- 离线导入去重与幂等对账表
CREATE TABLE core.wiki_import_items (
  school_id uuid NOT NULL,
  source_key bytea NOT NULL CHECK (octet_length(source_key) = 32),
  source_hash bytea NOT NULL CHECK (octet_length(source_hash) = 32),
  page_id uuid NOT NULL,
  revision_id uuid NOT NULL,
  imported_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (school_id, source_key),
  UNIQUE (page_id),
  FOREIGN KEY (school_id, page_id) REFERENCES core.wiki_pages(school_id, id),
  FOREIGN KEY (page_id, revision_id) REFERENCES core.wiki_revisions(page_id, id)
);

CREATE VIEW core.visible_wiki_pages AS
SELECT p.id, p.school_id, s.slug AS school_slug, p.section_id, p.campus_id,
       coalesce(c.slug, '') AS campus_slug, p.parent_id, p.sort_order,
       p.short_code, p.active_revision_id, r.title, r.slug,
       r.published_at, p.protection, p.ai_hold
FROM core.wiki_pages p
JOIN core.schools s ON s.id = p.school_id AND s.status = 'active'
JOIN core.wiki_sections sec ON sec.school_id = p.school_id AND sec.id = p.section_id AND sec.status = 'active'
LEFT JOIN core.campuses c ON c.school_id = p.school_id AND c.id = p.campus_id
JOIN core.wiki_revisions r ON r.page_id = p.id AND r.id = p.active_revision_id
JOIN core.wiki_controls x ON x.page_id = p.id AND x.revision_id = r.id AND NOT x.suppressed
WHERE p.state = 'published' AND (p.campus_id IS NULL OR c.status = 'active');

CREATE VIEW core.visible_wiki_revisions AS
SELECT v.school_id, v.school_slug, v.short_code, v.section_id, r.page_id, r.id,
       r.version_no, r.title, r.slug, r.markdown, r.summary,
       r.added_lines, r.removed_lines, r.published_at, r.origin
FROM core.visible_wiki_pages v
JOIN core.wiki_revisions r ON r.page_id = v.id
JOIN core.wiki_controls x ON x.page_id = r.page_id AND x.revision_id = r.id AND NOT x.suppressed;

CREATE VIEW core.visible_wiki_search AS
SELECT v.school_id, v.school_slug, v.section_id, v.campus_slug, w.short_code, w.title,
       w.page_id, w.revision_id, w.body_text, w.tokens, w.search_tsv, w.parser_version
FROM core.visible_wiki_pages v
JOIN core.wiki_search w
  ON w.page_id = v.id AND w.revision_id = v.active_revision_id
 AND w.title = v.title AND w.short_code = v.short_code;

-- 封存事务同步撤销继承的复核状态，并暂停该页的证据输出。
CREATE VIEW core.visible_wiki_evidence AS
SELECT w.school_id, w.school_slug, w.section_id, w.page_id, w.short_code,
       w.revision_id, w.title, w.body_text, w.parser_version
FROM core.visible_wiki_search w
JOIN core.wiki_pages p ON p.id = w.page_id
JOIN core.wiki_controls x ON x.page_id = w.page_id AND x.revision_id = w.revision_id
WHERE NOT p.ai_hold AND x.checked_at IS NOT NULL AND NOT x.suppressed;

CREATE OR REPLACE VIEW core.visible_targets AS
SELECT 'course'::text AS target_kind,id AS target_id,school_id,school_slug,short_code,name AS title FROM core.visible_courses
UNION ALL SELECT 'teacher',id,school_id,school_slug,short_code,name FROM core.visible_teachers
UNION ALL SELECT 'resource',id,school_id,school_slug,short_code,title FROM core.visible_resources
UNION ALL SELECT 'post',id,school_id,school_slug,short_code,title FROM core.visible_community_posts
UNION ALL SELECT 'review',id,school_id,school_slug,short_code,coalesce(nullif(title,''),left(body,120)) FROM core.visible_reviews
UNION ALL SELECT 'wiki',id,school_id,school_slug,short_code,title FROM core.visible_wiki_pages;

-- +goose Down
-- Only for disposable development databases with no Wiki data.
CREATE OR REPLACE VIEW core.visible_targets AS
SELECT 'course'::text AS target_kind,id AS target_id,school_id,school_slug,short_code,name AS title FROM core.visible_courses
UNION ALL SELECT 'teacher',id,school_id,school_slug,short_code,name FROM core.visible_teachers
UNION ALL SELECT 'resource',id,school_id,school_slug,short_code,title FROM core.visible_resources
UNION ALL SELECT 'post',id,school_id,school_slug,short_code,title FROM core.visible_community_posts
UNION ALL SELECT 'review',id,school_id,school_slug,short_code,coalesce(nullif(title,''),left(body,120)) FROM core.visible_reviews;

DROP VIEW core.visible_wiki_evidence;
DROP VIEW core.visible_wiki_search;
DROP VIEW core.visible_wiki_revisions;
DROP VIEW core.visible_wiki_pages;

ALTER TABLE core.wiki_pages DROP CONSTRAINT wiki_current_same_page;
DROP TABLE core.wiki_import_items;
DROP TABLE core.wiki_search;
DROP TABLE core.wiki_links;
DROP TABLE core.wiki_revision_images;
DROP TABLE core.wiki_submission_images;
DROP TABLE core.wiki_draft_images;
DROP TABLE core.wiki_images;
DROP TABLE core.wiki_submissions;
DROP TABLE core.wiki_drafts;
DROP TABLE core.wiki_controls;
DROP TABLE core.wiki_credits;
DROP TABLE core.wiki_revisions;
DROP TABLE core.wiki_pages;
DROP TABLE core.wiki_sections;

DROP INDEX platform.wiki_one_report_per_revision;
DROP INDEX platform.moderation_report_revision;
CREATE UNIQUE INDEX moderation_report_revision ON platform.moderation_tasks
    (module,content_kind,target_id,target_revision,reporter_id)
    WHERE (right(content_kind,7)='_report' OR content_kind='teacher_homepage_complaint')
      AND (state='waiting' OR (state='decided' AND decision_action='reject'));
DROP INDEX platform.moderation_scope_queue_school;
ALTER TABLE platform.moderation_tasks
  DROP CONSTRAINT wiki_report_waiting,
  DROP CONSTRAINT moderation_task_group_shape,
  DROP COLUMN group_id;

ALTER TABLE core.favorite_items
  DROP CONSTRAINT favorite_items_target_kind_check,
  ADD CONSTRAINT favorite_items_target_kind_check
    CHECK (target_kind IN ('course', 'teacher', 'resource', 'post', 'review'));

ALTER TABLE core.media_uploads
  DROP CONSTRAINT wiki_upload_school,
  DROP CONSTRAINT media_uploads_purpose_check,
  ADD CONSTRAINT media_uploads_purpose_check CHECK (purpose IN (
    'resource_file', 'community_image', 'profile_avatar', 'feedback_attachment', 'teacher_homepage_image'
  ));

ALTER TABLE core.media_assets
  DROP CONSTRAINT wiki_asset_school,
  DROP CONSTRAINT media_assets_check,
  DROP CONSTRAINT media_assets_purpose_check,
  ADD CONSTRAINT media_assets_check CHECK (owner_id IS NOT NULL OR purpose = 'teacher_homepage_image'),
  ADD CONSTRAINT media_assets_purpose_check CHECK (purpose IN (
    'resource_file', 'community_image', 'profile_avatar', 'feedback_attachment', 'teacher_homepage_image'
  )),
  DROP COLUMN school_id;
