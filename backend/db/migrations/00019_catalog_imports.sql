-- +goose Up
CREATE UNIQUE INDEX class_source_identity ON core.course_classes(school_id,external_ref)
 WHERE external_ref LIKE 'class.v1.%';
ALTER TABLE core.teachers ADD source_ref text;
CREATE UNIQUE INDEX teachers_source_identity ON core.teachers(school_id,source_ref);
ALTER TABLE core.class_schedules ADD imported boolean NOT NULL DEFAULT false;
ALTER TABLE core.courses ADD imported boolean NOT NULL DEFAULT false;
CREATE TABLE core.catalog_import_runs (
 school_id uuid NOT NULL REFERENCES core.schools(id),
 source_run_id bigint NOT NULL CHECK(source_run_id>0),
 source_group smallint NOT NULL CHECK(source_group BETWEEN 0 AND 4),
 coverage integer[] NOT NULL CHECK(cardinality(coverage)=4),
 source_times timestamptz[] NOT NULL CHECK(cardinality(source_times)=4),
 status text NOT NULL CHECK(status IN ('staged','published','failed')),
 edition_id bigint,
 course_count integer NOT NULL, teacher_count integer NOT NULL, class_count integer NOT NULL,
 roster_count integer NOT NULL, enrollment_count integer NOT NULL,
 started_at timestamptz NOT NULL DEFAULT now(), finished_at timestamptz,
 error_code text NOT NULL DEFAULT '' CHECK(error_code IN ('','validation','publication')),
 PRIMARY KEY(school_id,source_run_id),
 CHECK((status='published')=(edition_id IS NOT NULL))
);

CREATE TABLE core.homepage_body_quota (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 used_bytes bigint NOT NULL DEFAULT 0 CHECK(used_bytes>=0),
 quota_bytes bigint NOT NULL DEFAULT 2147483648 CHECK(quota_bytes=2147483648),
 fallbacks bigint NOT NULL DEFAULT 0 CHECK(fallbacks>=0)
);
CREATE TABLE core.homepage_body_digests (
 sha256 text PRIMARY KEY CHECK(sha256 ~ '^[0-9a-f]{64}$'),
 size_bytes bigint NOT NULL CHECK(size_bytes>0),
 blob_id uuid NOT NULL REFERENCES core.media_blobs(id),
 owner_batch text,
 UNIQUE(blob_id)
);
CREATE TABLE core.homepage_body_pins (
 batch_id text NOT NULL, site_id uuid NOT NULL REFERENCES core.teacher_homepage_sites(id) ON DELETE CASCADE,
 sha256 text NOT NULL REFERENCES core.homepage_body_digests(sha256),
 generation smallint NOT NULL DEFAULT 0 CHECK(generation BETWEEN 0 AND 2),
 expires_at timestamptz DEFAULT now()+interval '2 hours',
 PRIMARY KEY(batch_id,sha256), CHECK((generation=0)=(expires_at IS NOT NULL))
);
CREATE INDEX body_pins_digest ON core.homepage_body_pins(sha256);
CREATE INDEX body_pins_site ON core.homepage_body_pins(site_id,generation);
INSERT INTO core.homepage_body_digests(sha256,size_bytes,blob_id)
 SELECT DISTINCT ON (b.sha256) b.sha256,b.size_bytes,b.id
 FROM core.teacher_homepage_body_assets a JOIN core.media_assets m ON m.id=a.media_asset_id
 JOIN core.media_blobs b ON b.id=m.blob_id ORDER BY b.sha256,b.id;
INSERT INTO core.homepage_body_pins(batch_id,site_id,sha256,generation,expires_at)
 SELECT DISTINCT p.site_id::text,p.site_id,b.sha256,1,NULL::timestamptz
 FROM core.teacher_homepage_body_assets a JOIN core.teacher_homepage_profiles p ON p.id=a.profile_id
 JOIN core.media_assets m ON m.id=a.media_asset_id JOIN core.media_blobs b ON b.id=m.blob_id;
INSERT INTO core.homepage_body_quota(used_bytes) SELECT coalesce(sum(size_bytes),0) FROM core.homepage_body_digests;

CREATE TABLE core.storage_intake (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton),
 external_admissions boolean NOT NULL DEFAULT true,
 restricted_intake boolean NOT NULL DEFAULT true,
 revision integer NOT NULL DEFAULT 1 CHECK(revision>0)
);
INSERT INTO core.storage_intake DEFAULT VALUES;

-- +goose Down
DROP TABLE core.storage_intake;
DROP TABLE core.homepage_body_pins,core.homepage_body_digests,core.homepage_body_quota,core.catalog_import_runs;
ALTER TABLE core.class_schedules DROP imported;
ALTER TABLE core.courses DROP imported;
ALTER TABLE core.teachers DROP source_ref;
DROP INDEX core.class_source_identity;
