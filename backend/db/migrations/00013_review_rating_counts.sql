-- +goose Up
-- Do not race a detail write between the snapshot and the stats repair.
LOCK TABLE core.reviews, core.review_teachers IN SHARE ROW EXCLUSIVE MODE;

-- Equal totals can hide a change in the number of rated contributions.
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
        HAVING sum(n)<>0 OR sum(n*(points IS NOT NULL)::int)<>0 OR sum(n*coalesce(points,0))<>0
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

WITH contributions AS (
    SELECT school_id,target_kind,target_id,(ratings->>'recommendation')::int AS points
    FROM core.reviews WHERE state='published' AND kind<>'reply'
    UNION ALL
    SELECT r.school_id,'teacher',rt.teacher_id,(r.ratings->>'recommendation')::int
    FROM core.reviews r JOIN core.review_teachers rt ON rt.review_id=r.id
    WHERE r.kind='course' AND r.state='published'
), totals AS (
    SELECT s.school_id,s.target_kind,s.target_id,count(c.target_id) AS samples,
           count(c.points) AS rated,coalesce(sum(c.points),0) AS points
    FROM core.review_target_stats s LEFT JOIN contributions c USING (school_id,target_kind,target_id)
    GROUP BY s.school_id,s.target_kind,s.target_id
)
UPDATE core.review_target_stats s
SET review_count=t.samples,rated_count=t.rated,recommendation_sum=t.points
FROM totals t
WHERE (s.school_id,s.target_kind,s.target_id)=(t.school_id,t.target_kind,t.target_id)
  AND (s.review_count,s.rated_count,s.recommendation_sum) IS DISTINCT FROM (t.samples,t.rated,t.points);

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION core.sync_review_target_stats() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    delta record;
    projection text;
    changes text;
BEGIN
    IF TG_WHEN='BEFORE' THEN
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
