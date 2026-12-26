-- +goose Up
-- NULL denotes a global rule, '*' covers all kinds within the scope.
CREATE TABLE platform.moderation_rules (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    school_slug text REFERENCES core.schools(slug) ON UPDATE CASCADE,
    content_kind text NOT NULL CHECK (content_kind <> ''),
    action text NOT NULL CHECK (action IN ('allow','refer','reject')),
    revision int NOT NULL DEFAULT 1 CHECK (revision > 0),
    UNIQUE NULLS NOT DISTINCT (school_slug,content_kind)
);

CREATE TABLE platform.moderation_terms (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    school_slug text REFERENCES core.schools(slug) ON UPDATE CASCADE,
    content_kind text NOT NULL CHECK (content_kind <> ''),
    term text NOT NULL CHECK (length(btrim(term)) BETWEEN 1 AND 100),
    match_mode text NOT NULL CHECK (match_mode IN ('contains','exact')),
    action text NOT NULL CHECK (action IN ('refer','reject')),
    revision int NOT NULL DEFAULT 1 CHECK (revision > 0),
    UNIQUE NULLS NOT DISTINCT (school_slug,content_kind,match_mode,term)
);

-- Direct actions without a queue ticket use the same append-only decision log.
ALTER TABLE platform.moderation_decisions
    ALTER COLUMN task_id DROP NOT NULL,
    ADD COLUMN applied_revision int CHECK (applied_revision > 0),
    ADD COLUMN adverse boolean NOT NULL DEFAULT false;
CREATE INDEX moderation_adverse_target ON platform.moderation_decisions
    (module,target_id,applied_revision DESC,id DESC) WHERE adverse;

ALTER TABLE platform.moderation_tasks
    ADD COLUMN appeal_decision_id uuid REFERENCES platform.moderation_decisions(id),
    ADD CONSTRAINT moderation_appeal_link CHECK (
        (right(content_kind,7)='_appeal') = (appeal_decision_id IS NOT NULL)
    );
CREATE UNIQUE INDEX moderation_one_appeal ON platform.moderation_tasks (appeal_decision_id)
    WHERE appeal_decision_id IS NOT NULL;
CREATE UNIQUE INDEX moderation_report_revision ON platform.moderation_tasks
    (module,content_kind,target_id,target_revision,reporter_id)
    WHERE (right(content_kind,7)='_report' OR content_kind='teacher_homepage_complaint')
      AND (state='waiting' OR (state='decided' AND decision_action='reject'));

CREATE TABLE platform.moderation_appeal_messages (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    task_id uuid NOT NULL REFERENCES platform.moderation_tasks(id),
    body text NOT NULL CHECK (length(btrim(body)) BETWEEN 1 AND 2000),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX moderation_appeal_thread ON platform.moderation_appeal_messages (task_id,id);

-- Editing flags or moving a linked catalog entry must not reset retention.
ALTER TABLE core.community_posts ADD COLUMN removed_at timestamptz;
UPDATE core.community_posts SET removed_at=updated_at WHERE state='removed';
CREATE INDEX community_removed_retention ON core.community_posts (removed_at,id) WHERE state='removed';

CREATE INDEX audit_actor_time ON platform.audit_logs (actor_id,created_at DESC,id DESC);
CREATE INDEX audit_target_time ON platform.audit_logs (target_type,target_id,created_at DESC,id DESC);
