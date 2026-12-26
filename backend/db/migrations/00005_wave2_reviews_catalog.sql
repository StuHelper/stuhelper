-- +goose Up
ALTER TABLE core.reviews
    DROP CONSTRAINT reviews_check4,
    DROP CONSTRAINT reviews_state_check,
    ADD CONSTRAINT reviews_state_check CHECK (state IN ('published','pending','flagged','hidden','removed','withdrawn','deleted')),
    ADD CONSTRAINT reviews_assessment_method CHECK (assessment_method = '' OR
        (kind = 'course' AND assessment_method IN ('closed_book','open_book','project_or_paper','presentation','mixed'))),
    ADD CONSTRAINT reviews_content_kind CHECK (
        (kind='reply' AND root_id IS NOT NULL AND parent_id IS NOT NULL AND ratings='{}' AND grade IS NULL)
        OR (kind='mentor' AND target_kind='teacher' AND root_id IS NULL AND parent_id IS NULL
            AND term_id IS NULL AND ratings='{}' AND grade IS NULL)
        OR (kind='course' AND target_kind='course' AND root_id IS NULL AND parent_id IS NULL AND term_id IS NOT NULL
            AND jsonb_typeof(ratings)='object'
            AND ratings ?& ARRAY['recommendation','quality','difficulty','workload','grading']
            AND ratings - ARRAY['recommendation','quality','difficulty','workload','grading']='{}'
            AND ratings->'recommendation' IN ('1','2','3','4','5')
            AND ratings->'quality' IN ('1','2','3','4','5')
            AND ratings->'difficulty' IN ('1','2','3','4','5')
            AND ratings->'workload' IN ('1','2','3','4','5')
            AND ratings->'grading' IN ('1','2','3','4','5')));

ALTER TABLE core.review_histories
    ADD COLUMN target_id uuid,
    ADD COLUMN term_id uuid,
    ADD COLUMN teacher_ids uuid[] NOT NULL DEFAULT '{}',
    DROP CONSTRAINT review_histories_change_origin_check,
    ADD CONSTRAINT review_histories_change_origin_check CHECK (change_origin IN
        ('create','edit','moderation','closure','withdraw','save_withdrawn','republish','delete','reassign'));

-- A mentor review counts as a contribution but never supplies a course rating.
ALTER TABLE core.review_target_stats ADD COLUMN rated_count int NOT NULL DEFAULT 0
    CHECK (rated_count BETWEEN 0 AND review_count);

WITH contributions AS (
    SELECT target_kind,target_id,(ratings->>'recommendation')::int AS points
    FROM core.reviews WHERE state='published' AND kind<>'reply'
    UNION ALL
    SELECT 'teacher',rt.teacher_id,(r.ratings->>'recommendation')::int
    FROM core.reviews r JOIN core.review_teachers rt ON rt.review_id=r.id
    WHERE r.kind='course' AND r.state='published'
), totals AS (
    SELECT target_kind,target_id,count(*) AS samples,count(points) AS rated,coalesce(sum(points),0) AS points
    FROM contributions GROUP BY target_kind,target_id
)
UPDATE core.review_target_stats s SET review_count=t.samples,rated_count=t.rated,recommendation_sum=t.points
FROM totals t WHERE s.target_kind=t.target_kind AND s.target_id=t.target_id;

-- Apply ordered deltas both when content changes and when its teacher links change.
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION core.sync_review_target_stats() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    delta record;
    projection text;
    changes text;
BEGIN
    IF TG_WHEN='BEFORE' THEN
        -- Detach before the FK cascade loses access to the old course rating.
        DELETE FROM core.review_teachers WHERE review_id=OLD.id;
        RETURN OLD;
    END IF;
    IF TG_TABLE_NAME='review_teachers' THEN
        projection := 'SELECT r.school_id,''teacher''::text AS target_kind,rt.teacher_id AS target_id,
            (r.ratings->>''recommendation'')::int AS points,%2$s AS n
            FROM %1$I rt JOIN core.reviews r ON r.id=rt.review_id WHERE r.kind=''course'' AND r.state=''published''';
    ELSE
        projection := 'SELECT r.school_id,x.target_kind,x.target_id,(r.ratings->>''recommendation'')::int AS points,%2$s AS n
            FROM %1$I r CROSS JOIN LATERAL (
                SELECT r.target_kind,r.target_id UNION ALL
                SELECT ''teacher'',rt.teacher_id FROM core.review_teachers rt WHERE r.kind=''course'' AND rt.review_id=r.id
            ) x WHERE r.state=''published'' AND r.kind<>''reply''';
    END IF;
    changes := concat_ws(' UNION ALL ',
        CASE WHEN TG_OP<>'INSERT' THEN format(projection,'old_rows',-1) END,
        CASE WHEN TG_OP<>'DELETE' THEN format(projection,'new_rows',1) END);
    FOR delta IN EXECUTE '
        SELECT school_id,target_kind,target_id,sum(n) AS samples,
               sum(n*(points IS NOT NULL)::int) AS rated,sum(n*coalesce(points,0)) AS points
        FROM (' || changes || ') changes GROUP BY school_id,target_kind,target_id
        HAVING sum(n)<>0 OR sum(n*coalesce(points,0))<>0
        ORDER BY target_kind,target_id'
    LOOP
        UPDATE core.review_target_stats SET review_count=review_count+delta.samples,
            rated_count=rated_count+delta.rated,recommendation_sum=recommendation_sum+delta.points
        WHERE target_kind=delta.target_kind AND target_id=delta.target_id AND school_id=delta.school_id;
        IF NOT FOUND THEN
            RAISE EXCEPTION 'missing review target stats';
        END IF;
    END LOOP;
    RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER review_stats_detach BEFORE DELETE ON core.reviews
    FOR EACH ROW EXECUTE FUNCTION core.sync_review_target_stats();
CREATE TRIGGER review_teacher_stats_insert AFTER INSERT ON core.review_teachers REFERENCING NEW TABLE AS new_rows
    FOR EACH STATEMENT EXECUTE FUNCTION core.sync_review_target_stats();
CREATE TRIGGER review_teacher_stats_delete AFTER DELETE ON core.review_teachers REFERENCING OLD TABLE AS old_rows
    FOR EACH STATEMENT EXECUTE FUNCTION core.sync_review_target_stats();

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION core.check_teacher_homepage_photo_exclusion() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    asset uuid;
BEGIN
    IF TG_TABLE_NAME='teacher_homepage_controls' THEN
        asset := NEW.override_photo_asset_id;
    ELSE
        asset := NEW.photo_asset_id;
    END IF;
    IF asset IS NOT NULL AND EXISTS (
        SELECT FROM core.media_assets a JOIN core.teacher_homepage_allowlists l ON l.school_id=NEW.school_id
        WHERE a.id=asset AND a.sha256=ANY(l.excluded_photo_sha256s)
    ) THEN
        RAISE EXCEPTION 'teacher homepage photo sha256 is excluded' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER teacher_homepage_controls_photo_exclusion
    BEFORE INSERT OR UPDATE OF override_photo_asset_id ON core.teacher_homepage_controls
    FOR EACH ROW EXECUTE FUNCTION core.check_teacher_homepage_photo_exclusion();

-- +goose Down
-- Restoring the old CHECK would require inventing grades and terms for mentors.
-- +goose StatementBegin
DO $$ BEGIN RAISE EXCEPTION 'restore the pre-migration snapshot'; END $$;
-- +goose StatementEnd
