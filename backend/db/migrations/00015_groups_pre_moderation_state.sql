-- +goose Up
ALTER TABLE core.groups
    ADD COLUMN IF NOT EXISTS pre_moderation_state text NOT NULL DEFAULT ''
    CHECK (pre_moderation_state IN ('','published','archived'));

-- +goose Down
ALTER TABLE core.groups DROP COLUMN IF EXISTS pre_moderation_state;
