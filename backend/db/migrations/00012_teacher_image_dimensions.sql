-- +goose Up
ALTER TABLE core.teacher_homepage_profiles
    DROP CONSTRAINT teacher_homepage_profiles_check1,
    ADD CONSTRAINT teacher_homepage_profiles_dimensions
        CHECK (num_nonnulls(photo_asset_id,photo_width,photo_height) IN (0,3));
ALTER TABLE core.teacher_homepage_body_assets
    DROP CONSTRAINT teacher_homepage_body_assets_check1,
    ADD CONSTRAINT teacher_homepage_body_assets_dimensions
        CHECK (num_nonnulls(media_asset_id,width,height) IN (0,3));
ALTER TABLE core.teacher_homepage_controls
    DROP CONSTRAINT teacher_homepage_controls_check,
    ADD CONSTRAINT teacher_homepage_controls_dimensions
        CHECK (num_nonnulls(override_photo_asset_id,override_photo_width,override_photo_height) IN (0,3));

-- +goose Down
ALTER TABLE core.teacher_homepage_profiles
    DROP CONSTRAINT teacher_homepage_profiles_dimensions,
    ADD CONSTRAINT teacher_homepage_profiles_check1
        CHECK ((photo_asset_id IS NULL) = (photo_width IS NULL AND photo_height IS NULL));
ALTER TABLE core.teacher_homepage_body_assets
    DROP CONSTRAINT teacher_homepage_body_assets_dimensions,
    ADD CONSTRAINT teacher_homepage_body_assets_check1
        CHECK ((media_asset_id IS NULL) = (width IS NULL AND height IS NULL));
ALTER TABLE core.teacher_homepage_controls
    DROP CONSTRAINT teacher_homepage_controls_dimensions,
    ADD CONSTRAINT teacher_homepage_controls_check
        CHECK ((override_photo_asset_id IS NULL) = (override_photo_width IS NULL AND override_photo_height IS NULL));
