-- +goose Up
-- The source revision must survive an empty full snapshot and deactivation
-- of the last enrollment.
CREATE TABLE core.enrollment_snapshots (
    user_id uuid NOT NULL REFERENCES identity.users(id),
    school_id uuid NOT NULL REFERENCES core.schools(id),
    source_id text NOT NULL CHECK (btrim(source_id) <> '' AND char_length(source_id) <= 128),
    source_revision bigint NOT NULL CHECK (source_revision >= 1),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, school_id, source_id)
);

-- +goose Down
DROP TABLE core.enrollment_snapshots;
