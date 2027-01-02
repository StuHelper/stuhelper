-- +goose Up
ALTER TABLE core.media_assets ADD COLUMN released_at timestamptz,
 ADD COLUMN cleanup_started_at timestamptz, ADD COLUMN cleaned_at timestamptz,
 ADD CHECK (cleaned_at IS NULL OR cleanup_started_at IS NOT NULL),
 ADD CHECK (cleanup_started_at IS NULL OR released_at IS NOT NULL);
UPDATE core.media_assets a SET released_at=a.updated_at,cleanup_started_at=a.updated_at,
 cleaned_at=CASE WHEN b.state='deleted' OR b.ref_count>0 THEN a.updated_at END
 FROM core.media_blobs b WHERE b.id=a.blob_id AND a.state='deleted';
CREATE INDEX media_released_pending ON core.media_assets(released_at,id)
 WHERE released_at IS NOT NULL AND cleanup_started_at IS NULL;
CREATE INDEX media_assets_all_blobs ON core.media_assets(blob_id,id);
CREATE TABLE core.media_holds (
 id uuid PRIMARY KEY DEFAULT uuidv7(),
 scope text NOT NULL CHECK(scope IN ('content','version','audit','event','replay')),
 object_key text NOT NULL CHECK(btrim(object_key)<>''),
 case_ref text NOT NULL CHECK(btrim(case_ref)<>''),
 basis text NOT NULL CHECK(btrim(basis)<>''),purpose text NOT NULL CHECK(btrim(purpose)<>''),
 end_condition text NOT NULL CHECK(btrim(end_condition)<>''),
 review_at timestamptz NOT NULL,expires_at timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),released_at timestamptz,
 evidence_enc bytea,key_id text,
 UNIQUE(scope,object_key,case_ref),
 CHECK(isfinite(review_at) AND isfinite(expires_at) AND review_at<=expires_at),
 CHECK((evidence_enc IS NULL)=(key_id IS NULL)),
 CHECK(evidence_enc IS NULL OR (octet_length(evidence_enc)>28 AND btrim(key_id)<>'')),
 CHECK(scope IN ('content','version') OR evidence_enc IS NOT NULL)
);
CREATE INDEX media_holds_due ON core.media_holds(expires_at,id) WHERE released_at IS NULL;
CREATE TABLE core.media_hold_assets (
 hold_id uuid NOT NULL REFERENCES core.media_holds(id),
 asset_id uuid NOT NULL REFERENCES core.media_assets(id) ON DELETE CASCADE,
 PRIMARY KEY(hold_id,asset_id)
);
CREATE INDEX media_holds_by_asset ON core.media_hold_assets(asset_id,hold_id);
CREATE VIEW core.active_media_holds AS
 SELECT a.id AS asset_id,a.blob_id,h.scope,h.id AS hold_id
 FROM core.media_holds h JOIN core.media_hold_assets m ON m.hold_id=h.id
 JOIN core.media_assets a ON a.id=m.asset_id
 WHERE h.released_at IS NULL AND h.expires_at>statement_timestamp();

-- +goose StatementBegin
CREATE FUNCTION core.check_media_hold() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN
   IF EXISTS (SELECT FROM core.active_media_holds h WHERE
      CASE WHEN TG_TABLE_NAME='media_assets' THEN h.asset_id ELSE h.blob_id END=OLD.id) THEN
     RAISE EXCEPTION 'media under retention' USING ERRCODE='23514';
   END IF;
   RETURN OLD;
 ELSIF TG_TABLE_NAME='media_holds' THEN
   IF OLD.released_at IS NOT NULL OR NEW.released_at IS NULL OR
      (to_jsonb(NEW)-'released_at') IS DISTINCT FROM (to_jsonb(OLD)-'released_at') THEN
     RAISE EXCEPTION 'immutable retention evidence' USING ERRCODE='23514';
   END IF;
 ELSIF TG_TABLE_NAME='media_hold_assets' THEN
   PERFORM FROM core.media_assets WHERE id=NEW.asset_id FOR UPDATE;
   PERFORM FROM core.media_blobs WHERE id=(SELECT blob_id FROM core.media_assets WHERE id=NEW.asset_id) FOR UPDATE;
   IF EXISTS (SELECT FROM core.media_holds h JOIN core.media_assets a ON a.id=NEW.asset_id
        JOIN core.media_blobs b ON b.id=a.blob_id WHERE h.id=NEW.hold_id AND h.scope='content'
        AND h.expires_at>statement_timestamp() AND h.released_at IS NULL
        AND (a.cleanup_started_at IS NOT NULL OR b.state IN ('deleting','deleted'))) THEN
     RAISE EXCEPTION 'content cleanup already claimed' USING ERRCODE='23514';
   END IF;
 ELSIF TG_TABLE_NAME='media_assets' THEN
   NEW.released_at:=coalesce(OLD.released_at,statement_timestamp());
   IF OLD.cleanup_started_at IS NULL AND NOT EXISTS (
       SELECT FROM core.active_media_holds WHERE asset_id=NEW.id AND scope='content') THEN
     NEW.cleanup_started_at:=statement_timestamp();
   END IF;
 ELSIF EXISTS(SELECT FROM core.active_media_holds WHERE blob_id=OLD.id AND scope='content') THEN
   RAISE EXCEPTION 'blob under retention' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION core.check_media_hold() FROM PUBLIC;
CREATE TRIGGER media_asset_retained BEFORE DELETE ON core.media_assets FOR EACH ROW EXECUTE FUNCTION core.check_media_hold();
CREATE TRIGGER media_blob_retained BEFORE DELETE ON core.media_blobs FOR EACH ROW EXECUTE FUNCTION core.check_media_hold();
CREATE TRIGGER media_blob_claim BEFORE UPDATE OF state ON core.media_blobs FOR EACH ROW
 WHEN (NEW.state IN ('deleting','deleted')) EXECUTE FUNCTION core.check_media_hold();
CREATE TRIGGER media_release BEFORE UPDATE OF state ON core.media_assets FOR EACH ROW
 WHEN (NEW.state='deleted') EXECUTE FUNCTION core.check_media_hold();
CREATE TRIGGER media_pin BEFORE INSERT ON core.media_hold_assets FOR EACH ROW EXECUTE FUNCTION core.check_media_hold();
CREATE TRIGGER media_hold_immutable BEFORE UPDATE ON core.media_holds FOR EACH ROW EXECUTE FUNCTION core.check_media_hold();

LOCK TABLE core.reviews,core.review_teachers IN SHARE ROW EXCLUSIVE MODE;
CREATE TABLE core.review_thread_identities (
 root_id uuid NOT NULL REFERENCES core.reviews(id) ON DELETE CASCADE,
 author_id uuid NOT NULL REFERENCES identity.users(id),
 is_root boolean NOT NULL,seq integer NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(root_id,author_id),CHECK((is_root AND seq=0) OR (NOT is_root AND seq>0))
);
CREATE UNIQUE INDEX review_thread_owner ON core.review_thread_identities(root_id) WHERE is_root;
CREATE UNIQUE INDEX review_thread_seq ON core.review_thread_identities(root_id,seq) WHERE NOT is_root;
INSERT INTO core.review_thread_identities
 SELECT id,author_id,true,0,created_at FROM core.reviews WHERE root_id IS NULL;
WITH first_posts AS (
 SELECT r.root_id,r.author_id,min(r.created_at) AS first_at
 FROM core.reviews r JOIN core.reviews root ON root.id=r.root_id
 WHERE NOT r.signed AND r.author_id<>root.author_id GROUP BY r.root_id,r.author_id
)
INSERT INTO core.review_thread_identities
 SELECT root_id,author_id,false,row_number() OVER (PARTITION BY root_id ORDER BY first_at,author_id),first_at FROM first_posts;
-- +goose StatementBegin
CREATE FUNCTION core.assign_review_identity() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE owner_id uuid;
BEGIN
 IF NEW.root_id IS NULL THEN
   INSERT INTO core.review_thread_identities VALUES(NEW.id,NEW.author_id,true,0,NEW.created_at) ON CONFLICT DO NOTHING;
 ELSIF NOT NEW.signed THEN
   SELECT author_id INTO STRICT owner_id FROM core.reviews WHERE id=NEW.root_id AND root_id IS NULL FOR NO KEY UPDATE;
   IF owner_id<>NEW.author_id AND NOT EXISTS(SELECT FROM core.review_thread_identities
       WHERE root_id=NEW.root_id AND author_id=NEW.author_id) THEN
     INSERT INTO core.review_thread_identities
       SELECT NEW.root_id,NEW.author_id,false,coalesce(max(seq),0)+1,NEW.created_at
       FROM core.review_thread_identities WHERE root_id=NEW.root_id AND NOT is_root;
   END IF;
 END IF;
 RETURN NULL;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION core.assign_review_identity() FROM PUBLIC;
CREATE TRIGGER review_identity AFTER INSERT OR UPDATE OF signed ON core.reviews
 FOR EACH ROW EXECUTE FUNCTION core.assign_review_identity();

CREATE TABLE core.review_presentation_settings (
 scope_school text PRIMARY KEY DEFAULT '',rating_texts jsonb NOT NULL CHECK(jsonb_typeof(rating_texts)='object'),
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE core.review_teacher_course_stats (
 school_id uuid NOT NULL, teacher_id uuid NOT NULL, course_id uuid NOT NULL,
 rated_count bigint NOT NULL DEFAULT 0, recommendation_sum bigint NOT NULL DEFAULT 0,
 PRIMARY KEY(school_id,teacher_id,course_id),
 CHECK(rated_count>=0 AND recommendation_sum BETWEEN rated_count AND 5*rated_count)
);
INSERT INTO core.review_teacher_course_stats
 SELECT r.school_id,t.teacher_id,r.target_id,count(*),sum((r.ratings->>'recommendation')::int)
 FROM core.reviews r JOIN core.review_teachers t ON t.review_id=r.id
 WHERE r.kind='course' AND r.state='published' AND r.ratings ? 'recommendation'
 GROUP BY r.school_id,t.teacher_id,r.target_id;
-- +goose StatementBegin
CREATE FUNCTION core.sync_teacher_courses() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE projection text; changes text; d record;
BEGIN
 IF TG_TABLE_NAME='review_teachers' THEN
   projection := 'SELECT r.school_id,t.teacher_id,r.target_id AS course_id,(r.ratings->>''recommendation'')::int AS points,%2$s AS n
     FROM %1$I t JOIN core.reviews r ON r.id=t.review_id WHERE r.kind=''course'' AND r.state=''published''';
 ELSE
   projection := 'SELECT r.school_id,t.teacher_id,r.target_id AS course_id,(r.ratings->>''recommendation'')::int AS points,%2$s AS n
     FROM %1$I r JOIN core.review_teachers t ON t.review_id=r.id WHERE r.kind=''course'' AND r.state=''published''';
 END IF;
 changes:=concat_ws(' UNION ALL ',CASE WHEN TG_OP<>'INSERT' THEN format(projection,'old_rows',-1) END,
   CASE WHEN TG_OP<>'DELETE' THEN format(projection,'new_rows',1) END);
 FOR d IN EXECUTE 'SELECT school_id,teacher_id,course_id,sum(n) AS samples,sum(n*points) AS score
   FROM ('||changes||') x WHERE points IS NOT NULL GROUP BY 1,2,3 HAVING sum(n)<>0 OR sum(n*points)<>0 ORDER BY 1,2,3'
 LOOP
   INSERT INTO core.review_teacher_course_stats(school_id,teacher_id,course_id)
    VALUES(d.school_id,d.teacher_id,d.course_id) ON CONFLICT DO NOTHING;
   UPDATE core.review_teacher_course_stats SET rated_count=rated_count+d.samples,recommendation_sum=recommendation_sum+d.score
    WHERE (school_id,teacher_id,course_id)=(d.school_id,d.teacher_id,d.course_id);
 END LOOP;
 RETURN NULL;
END $$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION core.sync_teacher_courses() FROM PUBLIC;
CREATE TRIGGER teacher_courses_insert AFTER INSERT ON core.review_teachers REFERENCING NEW TABLE AS new_rows
 FOR EACH STATEMENT EXECUTE FUNCTION core.sync_teacher_courses();
CREATE TRIGGER teacher_courses_delete AFTER DELETE ON core.review_teachers REFERENCING OLD TABLE AS old_rows
 FOR EACH STATEMENT EXECUTE FUNCTION core.sync_teacher_courses();
CREATE TRIGGER teacher_courses_update AFTER UPDATE ON core.reviews REFERENCING NEW TABLE AS new_rows OLD TABLE AS old_rows
 FOR EACH STATEMENT EXECUTE FUNCTION core.sync_teacher_courses();
CREATE VIEW core.teacher_course_means AS
 SELECT st.school_id,st.teacher_id,sum(st.rated_count)::bigint AS samples,
 avg(st.recommendation_sum::numeric/st.rated_count)::float8 AS mean
 FROM core.review_teacher_course_stats st JOIN core.visible_courses c ON c.id=st.course_id AND c.school_id=st.school_id
 WHERE st.rated_count>0 GROUP BY st.school_id,st.teacher_id;

-- +goose Down
DROP VIEW core.teacher_course_means;
DROP TRIGGER teacher_courses_update ON core.reviews;
DROP TRIGGER teacher_courses_insert ON core.review_teachers;
DROP TRIGGER teacher_courses_delete ON core.review_teachers;
DROP FUNCTION core.sync_teacher_courses();
DROP TABLE core.review_teacher_course_stats,core.review_presentation_settings;
DROP TRIGGER review_identity ON core.reviews;
DROP FUNCTION core.assign_review_identity();
DROP TABLE core.review_thread_identities;
DROP TRIGGER media_pin ON core.media_hold_assets;
DROP TRIGGER media_hold_immutable ON core.media_holds;
DROP TRIGGER media_release ON core.media_assets;
DROP TRIGGER media_asset_retained ON core.media_assets;
DROP TRIGGER media_blob_retained ON core.media_blobs;
DROP TRIGGER media_blob_claim ON core.media_blobs;
DROP FUNCTION core.check_media_hold();
DROP VIEW core.active_media_holds;
DROP TABLE core.media_hold_assets,core.media_holds;
DROP INDEX core.media_assets_all_blobs;
ALTER TABLE core.media_assets DROP COLUMN cleaned_at,DROP COLUMN cleanup_started_at,DROP COLUMN released_at;
