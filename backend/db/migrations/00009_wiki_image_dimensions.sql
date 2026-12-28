-- +goose Up
-- Uploads have no page yet. Move the decoded dimensions to the page binding
-- when activating a staged asset, without opening the blob a second time.
ALTER TABLE core.media_assets
  ADD COLUMN staged_width int CHECK (staged_width IS NULL OR staged_width BETWEEN 1 AND 8192),
  ADD COLUMN staged_height int CHECK (staged_height IS NULL OR staged_height BETWEEN 1 AND 8192);
ALTER TABLE core.wiki_images
  ADD COLUMN width int CHECK (width IS NULL OR width BETWEEN 1 AND 8192),
  ADD COLUMN height int CHECK (height IS NULL OR height BETWEEN 1 AND 8192);

-- +goose Down
ALTER TABLE core.wiki_images DROP COLUMN width, DROP COLUMN height;
ALTER TABLE core.media_assets DROP COLUMN staged_width, DROP COLUMN staged_height;
