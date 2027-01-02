-- name: LockSchool :one
-- Serialize catalog writers and block FOR SHARE without blocking the KEY SHARE
-- taken by moderation_decisions.school_id after its content has been locked.
SELECT (to_jsonb(r))::jsonb AS data
FROM core.schools r WHERE r.slug = sqlc.arg(slug) FOR NO KEY UPDATE;

-- name: LockSchoolShare :one
SELECT (to_jsonb(r))::jsonb AS data
FROM core.schools r WHERE r.slug = sqlc.arg(slug) FOR SHARE;

-- name: CreateSchool :one
INSERT INTO core.schools AS r (
    slug, code, name, short_name, english_name, description, status
) VALUES (
    sqlc.arg(slug), sqlc.arg(code), sqlc.arg(name), sqlc.arg(short_name), sqlc.arg(english_name), sqlc.arg(description), sqlc.arg(status)
) RETURNING to_jsonb(r)::jsonb AS data;

-- name: UpdateSchool :one
UPDATE core.schools AS r SET
    code = sqlc.arg(code), name = sqlc.arg(name), short_name = sqlc.arg(short_name), english_name = sqlc.arg(english_name),
    description = sqlc.arg(description), status = sqlc.arg(status), revision = revision+1,
    updated_at = now()
WHERE r.slug = sqlc.arg(slug)
RETURNING to_jsonb(r)::jsonb AS data;

-- name: LockCampus :one
SELECT (to_jsonb(r))::jsonb AS data
FROM core.campuses r WHERE r.school_id = sqlc.arg(school_id)::text::uuid AND r.slug = sqlc.arg(slug) FOR UPDATE;

-- name: CreateCampus :one
INSERT INTO core.campuses AS r (
    school_id, slug, name, short_name, status
) VALUES (
    sqlc.arg(school_id)::text::uuid, sqlc.arg(slug), sqlc.arg(name), sqlc.arg(short_name), sqlc.arg(status)
) RETURNING to_jsonb(r)::jsonb AS data;

-- name: UpdateCampus :one
UPDATE core.campuses AS r SET
    name = sqlc.arg(name), short_name = sqlc.arg(short_name), status = sqlc.arg(status), revision = revision+1,
    updated_at = now()
WHERE r.school_id = sqlc.arg(school_id)::text::uuid AND r.slug = sqlc.arg(slug)
RETURNING to_jsonb(r)::jsonb AS data;

-- name: LockDepartment :one
SELECT (to_jsonb(r))::jsonb AS data
FROM core.departments r WHERE r.school_id = sqlc.arg(school_id)::text::uuid AND r.id = sqlc.arg(id)::text::uuid FOR UPDATE;

-- name: CreateDepartment :one
INSERT INTO core.departments AS r (
    school_id, code, name, status
) VALUES (
    sqlc.arg(school_id)::text::uuid, sqlc.arg(code), sqlc.arg(name), sqlc.arg(status)
) RETURNING to_jsonb(r)::jsonb AS data;

-- name: UpdateDepartment :one
UPDATE core.departments AS r SET
    code = sqlc.arg(code), name = sqlc.arg(name), status = sqlc.arg(status), revision = revision+1,
    updated_at = now()
WHERE r.school_id = sqlc.arg(school_id)::text::uuid AND r.id = sqlc.arg(id)::text::uuid
RETURNING to_jsonb(r)::jsonb AS data;

-- name: LockCategory :one
SELECT (to_jsonb(r))::jsonb AS data
FROM core.course_categories r WHERE r.school_id = sqlc.arg(school_id)::text::uuid AND r.id = sqlc.arg(id)::text::uuid FOR UPDATE;

-- name: CreateCategory :one
INSERT INTO core.course_categories AS r (
    school_id, name, sort_order, status
) VALUES (
    sqlc.arg(school_id)::text::uuid, sqlc.arg(name), sqlc.arg(sort_order), sqlc.arg(status)
) RETURNING to_jsonb(r)::jsonb AS data;

-- name: UpdateCategory :one
UPDATE core.course_categories AS r SET
    name = sqlc.arg(name), sort_order = sqlc.arg(sort_order), status = sqlc.arg(status), revision = revision+1, updated_at = now()
WHERE r.school_id = sqlc.arg(school_id)::text::uuid AND r.id = sqlc.arg(id)::text::uuid
RETURNING to_jsonb(r)::jsonb AS data;

-- name: LockNature :one
SELECT (to_jsonb(r))::jsonb AS data
FROM core.course_natures r WHERE r.school_id = sqlc.arg(school_id)::text::uuid AND r.id = sqlc.arg(id)::text::uuid FOR UPDATE;

-- name: CreateNature :one
INSERT INTO core.course_natures AS r (
    school_id, name, sort_order, status
) VALUES (
    sqlc.arg(school_id)::text::uuid, sqlc.arg(name), sqlc.arg(sort_order), sqlc.arg(status)
) RETURNING to_jsonb(r)::jsonb AS data;

-- name: UpdateNature :one
UPDATE core.course_natures AS r SET
    name = sqlc.arg(name), sort_order = sqlc.arg(sort_order), status = sqlc.arg(status), revision = revision+1, updated_at = now()
WHERE r.school_id = sqlc.arg(school_id)::text::uuid AND r.id = sqlc.arg(id)::text::uuid
RETURNING to_jsonb(r)::jsonb AS data;

-- name: LockCourse :one
SELECT (to_jsonb(r) || jsonb_build_object(
    'review_count',coalesce(stats.review_count,0),
    'score',CASE WHEN stats.review_count > 0 AND stats.review_count >= @minimum_reviews::int
                THEN stats.recommendation_sum::float8/stats.review_count ELSE 0 END,
    'teacher_ids', ARRAY(
        SELECT teacher_id FROM core.course_teachers WHERE manual AND course_id=r.id ORDER BY teacher_id
    ),
    'teachers', ARRAY(
        SELECT jsonb_build_object('id', t.id, 'short_code', t.short_code, 'name', t.name, 'title', t.title)
        FROM core.course_teachers ct JOIN core.teachers t ON t.id=ct.teacher_id
        WHERE ct.manual AND ct.course_id=r.id AND t.school_id=r.school_id
        ORDER BY t.name, t.id
    )
))::jsonb AS data
FROM core.courses r
LEFT JOIN core.review_target_stats stats ON stats.target_kind='course' AND stats.target_id=r.id
WHERE r.school_id = sqlc.arg(school_id)::text::uuid AND r.id = sqlc.arg(id)::text::uuid FOR UPDATE OF r;

-- name: CreateCourse :one
INSERT INTO core.courses AS r (
    school_id, short_code, campus_id, department_id, category_id, nature_id, course_code,
    name, english_name, credits, hours, description, aliases, former_codes, former_names,
    status
) VALUES (
    sqlc.arg(school_id)::text::uuid, sqlc.arg(short_code), nullif(sqlc.arg(campus_id)::text,'')::uuid,
    nullif(sqlc.arg(department_id)::text,'')::uuid, nullif(sqlc.arg(category_id)::text,'')::uuid,
    nullif(sqlc.arg(nature_id)::text,'')::uuid, sqlc.arg(course_code), sqlc.arg(name), sqlc.arg(english_name),
    sqlc.narg(credits)::float8, sqlc.narg(hours)::float8, sqlc.arg(description), sqlc.arg(aliases),
    sqlc.arg(former_codes), sqlc.arg(former_names), sqlc.arg(status)
) ON CONFLICT (short_code) DO NOTHING
RETURNING to_jsonb(r)::jsonb AS data;

-- name: UpdateCourse :one
UPDATE core.courses AS r SET
    campus_id = nullif(sqlc.arg(campus_id)::text,'')::uuid,
    department_id = nullif(sqlc.arg(department_id)::text,'')::uuid,
    category_id = nullif(sqlc.arg(category_id)::text,'')::uuid,
    nature_id = nullif(sqlc.arg(nature_id)::text,'')::uuid, course_code = sqlc.arg(course_code),
    name = sqlc.arg(name), english_name = sqlc.arg(english_name), credits = sqlc.narg(credits)::float8,
    hours = sqlc.narg(hours)::float8, description = sqlc.arg(description), aliases = sqlc.arg(aliases),
    former_codes = sqlc.arg(former_codes), former_names = sqlc.arg(former_names), status = sqlc.arg(status),
    revision = revision+1, updated_at = now()
WHERE r.school_id = sqlc.arg(school_id)::text::uuid AND r.id = sqlc.arg(id)::text::uuid
RETURNING to_jsonb(r)::jsonb AS data;

-- name: RedirectCourse :exec
UPDATE core.courses
SET canonical_id = sqlc.arg(target)::text::uuid, status='merged', revision=revision+1, updated_at=now()
WHERE school_id = sqlc.arg(school_id)::text::uuid
  AND (id = sqlc.arg(source)::text::uuid OR canonical_id = sqlc.arg(source)::text::uuid);

-- name: MoveCourseLinks :exec
WITH moved AS (
    DELETE FROM core.course_teachers WHERE course_id = sqlc.arg(source)::text::uuid
    RETURNING teacher_id,created_at,manual,projected
)
INSERT INTO core.course_teachers (course_id,teacher_id,created_at,manual,projected)
SELECT sqlc.arg(target)::text::uuid,teacher_id,created_at,manual,projected FROM moved
ON CONFLICT (course_id,teacher_id) DO UPDATE SET manual=course_teachers.manual OR excluded.manual,projected=course_teachers.projected OR excluded.projected;

-- name: LockTeacher :one
SELECT (to_jsonb(r))::jsonb AS data
FROM core.teachers r WHERE r.school_id = sqlc.arg(school_id)::text::uuid AND r.id = sqlc.arg(id)::text::uuid FOR UPDATE;

-- name: CreateTeacher :one
INSERT INTO core.teachers AS r (
    school_id, short_code, campus_id, department_id, name, title, bio, avatar_url,
    homepage_url, aliases, status
) VALUES (
    sqlc.arg(school_id)::text::uuid, sqlc.arg(short_code), nullif(sqlc.arg(campus_id)::text,'')::uuid,
    nullif(sqlc.arg(department_id)::text,'')::uuid, sqlc.arg(name), sqlc.arg(title), sqlc.arg(bio), sqlc.arg(avatar_url),
    sqlc.arg(homepage_url), sqlc.arg(aliases), sqlc.arg(status)
) ON CONFLICT (short_code) DO NOTHING
RETURNING to_jsonb(r)::jsonb AS data;

-- name: UpdateTeacher :one
UPDATE core.teachers AS r SET
    campus_id = nullif(sqlc.arg(campus_id)::text,'')::uuid,
    department_id = nullif(sqlc.arg(department_id)::text,'')::uuid, name = sqlc.arg(name), title = sqlc.arg(title),
    bio = sqlc.arg(bio), avatar_url = sqlc.arg(avatar_url), homepage_url = sqlc.arg(homepage_url),
    aliases = sqlc.arg(aliases), status = sqlc.arg(status), revision = revision+1, updated_at = now()
WHERE r.school_id = sqlc.arg(school_id)::text::uuid AND r.id = sqlc.arg(id)::text::uuid
RETURNING to_jsonb(r)::jsonb AS data;

-- name: RedirectTeacher :exec
UPDATE core.teachers
SET canonical_id = sqlc.arg(target)::text::uuid, status='merged', revision=revision+1, updated_at=now()
WHERE school_id = sqlc.arg(school_id)::text::uuid
  AND (id = sqlc.arg(source)::text::uuid OR canonical_id = sqlc.arg(source)::text::uuid);

-- name: MoveTeacherLinks :exec
WITH moved AS (
    DELETE FROM core.course_teachers WHERE teacher_id = sqlc.arg(source)::text::uuid
    RETURNING course_id,created_at,manual,projected
)
INSERT INTO core.course_teachers (teacher_id,course_id,created_at,manual,projected)
SELECT sqlc.arg(target)::text::uuid,course_id,created_at,manual,projected FROM moved
ON CONFLICT (course_id,teacher_id) DO UPDATE SET manual=course_teachers.manual OR excluded.manual,projected=course_teachers.projected OR excluded.projected;

-- name: CatalogReferences :one
SELECT
    coalesce((SELECT p.slug FROM core.campuses p
              WHERE p.school_id = sqlc.arg(school_id)::text::uuid AND p.id=nullif(sqlc.arg(campus)::text,'')::uuid),'')::text AS campus_slug,
    ((sqlc.arg(department)::text='' OR EXISTS (SELECT FROM core.departments d
        WHERE d.school_id = sqlc.arg(school_id)::text::uuid AND d.id=nullif(sqlc.arg(department),'')::uuid))
    AND (sqlc.arg(category)::text='' OR EXISTS (SELECT FROM core.course_categories c
        WHERE c.school_id = sqlc.arg(school_id)::text::uuid AND c.id=nullif(sqlc.arg(category),'')::uuid))
    AND (sqlc.arg(nature)::text='' OR EXISTS (SELECT FROM core.course_natures n
        WHERE n.school_id = sqlc.arg(school_id)::text::uuid AND n.id=nullif(sqlc.arg(nature),'')::uuid))
    AND NOT EXISTS (
        SELECT FROM unnest(sqlc.arg(teachers)::text[]) AS requested(id)
        WHERE NOT EXISTS (SELECT FROM core.teachers t WHERE t.school_id = sqlc.arg(school_id)::text::uuid
                          AND t.id=requested.id::uuid AND t.status<>'merged')
    ))::bool AS valid;

-- name: ReplaceCourseTeachers :exec
WITH demoted AS (
    UPDATE core.course_teachers SET manual=false WHERE course_id=sqlc.arg(course_id)::text::uuid AND projected AND NOT (teacher_id=ANY(sqlc.arg(teachers)::text[]::uuid[]))
), removed AS (
    DELETE FROM core.course_teachers
    WHERE NOT projected AND course_id = sqlc.arg(course_id)::text::uuid AND NOT (teacher_id = ANY(sqlc.arg(teachers)::text[]::uuid[]))
)
INSERT INTO core.course_teachers (course_id,teacher_id)
SELECT sqlc.arg(course_id)::text::uuid,unnest(sqlc.arg(teachers)::text[]::uuid[])
ON CONFLICT(course_id,teacher_id) DO UPDATE SET manual=true;

-- name: LockCatalogReviews :exec
-- A teacher merge also inserts review_teachers links, whose FK checks lock
-- course reviews. Lock both sets together before any review or task changes.
SELECT r.id FROM core.reviews r
WHERE r.school_id = sqlc.arg(sid)::text::uuid AND (
    (r.target_kind = sqlc.arg(kind)::text AND r.target_id = sqlc.arg(source)::text::uuid)
    OR (sqlc.arg(kind)::text = 'teacher' AND sqlc.arg(source)::text <> sqlc.arg(target)::text
        AND (r.teacher_id=sqlc.arg(source)::text::uuid
          OR EXISTS (SELECT FROM core.review_teachers rt
                    WHERE rt.review_id = r.id AND rt.teacher_id = sqlc.arg(source)::text::uuid)
          OR EXISTS (SELECT FROM core.reviews reply WHERE reply.root_id=r.id AND reply.teacher_id=sqlc.arg(source)::text::uuid)))
)
ORDER BY r.root_id IS NOT NULL,r.id FOR UPDATE OF r;

-- name: LockCatalogStats :exec
SELECT target_id FROM core.review_target_stats
WHERE target_kind=sqlc.arg(kind)::text AND target_id IN (sqlc.arg(source)::text::uuid,sqlc.arg(target)::text::uuid)
ORDER BY target_kind,target_id FOR UPDATE;

-- name: MoveReviewTargets :exec
WITH moved AS (
    UPDATE core.reviews r SET target_id = sqlc.arg(target)::text::uuid,
        campus_id = nullif(sqlc.arg(campus)::text,'')::uuid
    WHERE r.school_id = sqlc.arg(sid)::text::uuid AND r.target_kind = sqlc.arg(kind)
      AND r.target_id = sqlc.arg(source)::text::uuid
    RETURNING r.id,r.campus_id
)
UPDATE platform.moderation_tasks t SET campus_id=m.campus_id,updated_at=now()
FROM moved m WHERE t.module='reviews' AND t.target_id=m.id AND t.state='waiting';

-- name: LockCatalogDrafts :exec
-- Target and payload updates can touch different drafts of the same author.
SELECT d.id FROM core.review_drafts d
WHERE d.school_id = sqlc.arg(sid)::text::uuid AND (
    (d.target_kind = sqlc.arg(kind)::text AND d.target_id = sqlc.arg(source)::text::uuid)
    OR (sqlc.arg(kind)::text = 'teacher' AND EXISTS (
        SELECT FROM jsonb_array_elements_text(d.payload->'teacher_ids') AS v(id)
        WHERE lower(v.id) = sqlc.arg(source)::text
    ))
)
ORDER BY d.id FOR UPDATE;

-- name: MoveReviewDrafts :exec
UPDATE core.review_drafts AS d SET target_id = sqlc.arg(target)::text::uuid, revision = revision + 1, updated_at = now()
WHERE d.school_id = sqlc.arg(sid)::text::uuid AND d.target_kind = sqlc.arg(kind)
  AND d.target_id = sqlc.arg(source)::text::uuid;

-- name: MoveReviewTeachers :exec
WITH moved AS (
    DELETE FROM core.review_teachers WHERE teacher_id = sqlc.arg(source)::text::uuid
    RETURNING review_id
)
INSERT INTO core.review_teachers (review_id,teacher_id)
SELECT review_id,sqlc.arg(target)::text::uuid FROM moved ON CONFLICT DO NOTHING;

-- name: MoveDraftTeachers :exec
-- Keep the first occurrence of each selected teacher, in selection order.
UPDATE core.review_drafts d
SET payload = jsonb_set(d.payload,'{teacher_ids}',(
    SELECT jsonb_agg(teacher ORDER BY first_pos) FROM (
        SELECT CASE WHEN lower(x.id) = sqlc.arg(source)::text THEN sqlc.arg(target)::text ELSE lower(x.id) END AS teacher,
               min(x.pos) AS first_pos
        FROM jsonb_array_elements_text(d.payload->'teacher_ids') WITH ORDINALITY x(id,pos)
        GROUP BY 1
    ) dedup
)),revision=revision+1,updated_at=now()
WHERE d.school_id = sqlc.arg(sid)::text::uuid AND EXISTS (
    SELECT FROM jsonb_array_elements_text(d.payload->'teacher_ids') AS v(id) WHERE lower(v.id) = sqlc.arg(source)::text
);

-- name: SeedCatalogTerms :exec
INSERT INTO core.terms(school_id,code,name,starts_on,ends_on,order_key)
 VALUES (sqlc.arg(school_id)::text::uuid,'2025-fall','Fall 2025','2025-09-01','2026-01-31',20253),
(sqlc.arg(school_id)::text::uuid,'2026-spring','Spring 2026','2026-02-01','2026-07-31',20261);
