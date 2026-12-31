-- +goose Up
ALTER TABLE platform.roles
    ADD COLUMN revision integer NOT NULL DEFAULT 1 CHECK (revision >= 1);

-- +goose Down
ALTER TABLE platform.roles DROP COLUMN revision;
