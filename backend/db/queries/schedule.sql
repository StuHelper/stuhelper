-- name: ResolveSchoolTerm :one
SELECT s.id::text AS school_id, s.slug AS school, t.id::text AS term_id, t.code AS term_code,
       t.name AS term_name, t.starts_on, t.ends_on, t.status AS term_status
FROM core.schools s
JOIN core.terms t ON t.school_id = s.id
WHERE s.slug = sqlc.arg(school)::text
  AND t.id = sqlc.arg(term_id)::text::uuid
  AND (sqlc.arg(admin)::bool OR (s.status = 'active' AND t.status = 'active'));

-- name: GetTimetable :one
SELECT school_id::text AS school_id, term_id::text AS term_id, week_one_start, timezone,
       periods, revision, updated_at
FROM core.timetables
WHERE school_id = sqlc.arg(school_id)::text::uuid
  AND term_id = sqlc.arg(term_id)::text::uuid;

-- name: LockTimetable :one
SELECT school_id::text AS school_id, term_id::text AS term_id, week_one_start, timezone,
       periods, revision, updated_at
FROM core.timetables
WHERE school_id = sqlc.arg(school_id)::text::uuid
  AND term_id = sqlc.arg(term_id)::text::uuid
FOR UPDATE;

-- name: UpsertTimetable :one
INSERT INTO core.timetables(school_id, term_id, week_one_start, timezone, periods, revision, updated_by)
VALUES (
    sqlc.arg(school_id)::text::uuid,
    sqlc.arg(term_id)::text::uuid,
    sqlc.arg(week_one_start)::text::date,
    sqlc.arg(timezone)::text,
    sqlc.arg(periods)::jsonb,
    1,
    sqlc.arg(actor_id)::text::uuid
)
ON CONFLICT (school_id, term_id) DO UPDATE
SET week_one_start = excluded.week_one_start,
    timezone = excluded.timezone,
    periods = excluded.periods,
    revision = core.timetables.revision + 1,
    updated_by = excluded.updated_by,
    updated_at = now()
RETURNING school_id::text AS school_id, term_id::text AS term_id, week_one_start, timezone,
          periods, revision, updated_at;

-- name: ListCourseOfferings :many
WITH target AS (
    SELECT c.id AS course_id, c.school_id, s.slug AS school_slug
    FROM core.courses original
    JOIN core.courses c ON c.id = coalesce(original.canonical_id, original.id)
    JOIN core.schools s ON s.id = c.school_id
    WHERE s.slug = sqlc.arg(school)::text
      AND original.short_code = sqlc.arg(short_code)::text
      AND s.status = 'active' AND c.status = 'active'
)
SELECT jsonb_build_object(
    'id', tc.id,
    'school_id', tc.school_id,
    'term_id', tc.term_id,
    'term_code', tm.code,
    'term_name', tm.name,
    'term_starts_on', tm.starts_on,
    'term_ends_on', tm.ends_on,
    'course_id', tc.course_id,
    'department_id', tc.department_id,
    'category_id', tc.category_id,
    'nature_id', tc.nature_id,
    'external_ref', tc.external_ref,
    'status', tc.status,
    'revision', tc.revision,
    'classes', coalesce((
        SELECT jsonb_agg(jsonb_build_object(
            'id', cc.id,
            'term_course_id', cc.term_course_id,
            'campus_id', cc.campus_id,
            'campus_name', coalesce(cp.name, ''),
            'class_code', cc.class_code,
            'name', cc.name,
            'capacity', cc.capacity,
            'external_ref', cc.external_ref,
            'status', cc.status,
            'revision', cc.revision,
            'teachers', coalesce((
                SELECT jsonb_agg(jsonb_build_object(
                    'id', t.id,
                    'short_code', t.short_code,
                    'name', t.name,
                    'title', t.title,
                    'role', ca.role
                ) ORDER BY ca.role, t.name, t.id)
                FROM core.class_assignments ca
                JOIN core.teachers t ON t.id = ca.teacher_id AND t.school_id = cc.school_id AND t.status = 'active'
                WHERE ca.class_id = cc.id
            ), '[]'::jsonb),
            'schedules', coalesce((
                SELECT jsonb_agg(jsonb_build_object(
                    'id', cs.id,
                    'weekday', cs.weekday,
                    'start_period', cs.start_period,
                    'end_period', cs.end_period,
                    'weeks', cs.weeks,
                    'location', cs.location,
                    'time_text', cs.time_text,
                    'revision', cs.revision
                ) ORDER BY cs.weekday NULLS LAST, cs.start_period NULLS LAST, cs.id)
                FROM core.class_schedules cs
                WHERE cs.class_id = cc.id
            ), '[]'::jsonb)
        ) ORDER BY cc.class_code, cc.name, cc.id)
        FROM core.course_classes cc
        LEFT JOIN core.campuses cp ON cp.id = cc.campus_id AND cp.school_id = cc.school_id
        WHERE cc.term_course_id = tc.id AND cc.status = 'active'
    ), '[]'::jsonb)
)::jsonb AS item
FROM target tg
JOIN core.term_courses tc ON tc.school_id = tg.school_id AND tc.course_id = tg.course_id AND tc.status = 'active'
JOIN core.terms tm ON tm.id = tc.term_id AND tm.school_id = tc.school_id AND tm.status = 'active'
WHERE sqlc.arg(term_id)::text = '' OR tc.term_id = nullif(sqlc.arg(term_id)::text, '')::uuid
ORDER BY tm.starts_on DESC, tc.id ASC;

-- name: ListAdminTermOfferings :many
SELECT tc.id::text AS id, jsonb_build_object(
    'id', tc.id,
    'school_id', tc.school_id,
    'term_id', tc.term_id,
    'term_code', tm.code,
    'term_name', tm.name,
    'term_starts_on', tm.starts_on,
    'term_ends_on', tm.ends_on,
    'course_id', tc.course_id,
    'course_short_code', c.short_code,
    'course_code', c.course_code,
    'course_name', c.name,
    'department_id', tc.department_id,
    'category_id', tc.category_id,
    'nature_id', tc.nature_id,
    'external_ref', tc.external_ref,
    'status', tc.status,
    'revision', tc.revision,
    'classes', coalesce((
        SELECT jsonb_agg(jsonb_build_object(
            'id', cc.id,
            'term_course_id', cc.term_course_id,
            'campus_id', cc.campus_id,
            'campus_name', coalesce(cp.name, ''),
            'class_code', cc.class_code,
            'name', cc.name,
            'capacity', cc.capacity,
            'external_ref', cc.external_ref,
            'status', cc.status,
            'revision', cc.revision,
            'teachers', coalesce((
                SELECT jsonb_agg(jsonb_build_object(
                    'id', t.id,
                    'short_code', t.short_code,
                    'name', t.name,
                    'title', t.title,
                    'role', ca.role
                ) ORDER BY ca.role, t.name, t.id)
                FROM core.class_assignments ca
                JOIN core.teachers t ON t.id = ca.teacher_id AND t.school_id = cc.school_id
                WHERE ca.class_id = cc.id
            ), '[]'::jsonb),
            'schedules', coalesce((
                SELECT jsonb_agg(jsonb_build_object(
                    'id', cs.id,
                    'weekday', cs.weekday,
                    'start_period', cs.start_period,
                    'end_period', cs.end_period,
                    'weeks', cs.weeks,
                    'location', cs.location,
                    'time_text', cs.time_text,
                    'revision', cs.revision
                ) ORDER BY cs.weekday NULLS LAST, cs.start_period NULLS LAST, cs.id)
                FROM core.class_schedules cs
                WHERE cs.class_id = cc.id
            ), '[]'::jsonb)
        ) ORDER BY cc.class_code, cc.name, cc.id)
        FROM core.course_classes cc
        LEFT JOIN core.campuses cp ON cp.id = cc.campus_id AND cp.school_id = cc.school_id
        WHERE cc.term_course_id = tc.id
    ), '[]'::jsonb)
)::jsonb AS item
FROM core.term_courses tc
JOIN core.schools s ON s.id = tc.school_id
JOIN core.terms tm ON tm.id = tc.term_id AND tm.school_id = tc.school_id
JOIN core.courses c ON c.id = tc.course_id AND c.school_id = tc.school_id
WHERE s.slug = sqlc.arg(school)::text
  AND tc.term_id = sqlc.arg(term_id)::text::uuid
  AND (sqlc.arg(course_id)::text = '' OR tc.course_id = nullif(sqlc.arg(course_id)::text, '')::uuid)
  AND (sqlc.arg(q)::text = '' OR strpos(lower(c.short_code || ' ' || c.course_code || ' ' || c.name || ' ' || tc.external_ref), lower(sqlc.arg(q)::text)) > 0)
  AND (sqlc.arg(after_id)::text = '' OR tc.id > nullif(sqlc.arg(after_id)::text, '')::uuid)
ORDER BY tc.id ASC
LIMIT sqlc.arg(page_size)::int;

-- name: ValidateTermCourseRefs :one
SELECT (
    EXISTS(SELECT 1 FROM core.terms WHERE school_id = sqlc.arg(school_id)::text::uuid AND id = sqlc.arg(term_id)::text::uuid)
    AND EXISTS(SELECT 1 FROM core.courses WHERE school_id = sqlc.arg(school_id)::text::uuid AND id = sqlc.arg(course_id)::text::uuid AND status <> 'merged')
    AND (sqlc.arg(department_id)::text = '' OR EXISTS(SELECT 1 FROM core.departments WHERE school_id = sqlc.arg(school_id)::text::uuid AND id = nullif(sqlc.arg(department_id)::text,'')::uuid))
    AND (sqlc.arg(category_id)::text = '' OR EXISTS(SELECT 1 FROM core.course_categories WHERE school_id = sqlc.arg(school_id)::text::uuid AND id = nullif(sqlc.arg(category_id)::text,'')::uuid))
    AND (sqlc.arg(nature_id)::text = '' OR EXISTS(SELECT 1 FROM core.course_natures WHERE school_id = sqlc.arg(school_id)::text::uuid AND id = nullif(sqlc.arg(nature_id)::text,'')::uuid))
)::bool AS valid;

-- name: CreateTermCourse :one
INSERT INTO core.term_courses(school_id, term_id, course_id, department_id, category_id, nature_id, external_ref, status)
VALUES (
    sqlc.arg(school_id)::text::uuid,
    sqlc.arg(term_id)::text::uuid,
    sqlc.arg(course_id)::text::uuid,
    nullif(sqlc.arg(department_id)::text, '')::uuid,
    nullif(sqlc.arg(category_id)::text, '')::uuid,
    nullif(sqlc.arg(nature_id)::text, '')::uuid,
    sqlc.arg(external_ref)::text,
    sqlc.arg(status)::text
)
RETURNING id::text AS id;

-- name: LockTermCourse :one
SELECT tc.id::text AS id, tc.school_id::text AS school_id, tc.term_id::text AS term_id, tc.course_id::text AS course_id,
       coalesce(tc.department_id::text, '')::text AS department_id,
       coalesce(tc.category_id::text, '')::text AS category_id,
       coalesce(tc.nature_id::text, '')::text AS nature_id,
       tc.external_ref, tc.status, tc.revision
FROM core.term_courses tc
JOIN core.schools s ON s.id = tc.school_id
WHERE s.slug = sqlc.arg(school)::text AND tc.id = sqlc.arg(id)::text::uuid
FOR UPDATE OF tc;

-- name: UpdateTermCourse :exec
UPDATE core.term_courses
SET department_id = nullif(sqlc.arg(department_id)::text, '')::uuid,
    category_id = nullif(sqlc.arg(category_id)::text, '')::uuid,
    nature_id = nullif(sqlc.arg(nature_id)::text, '')::uuid,
    external_ref = sqlc.arg(external_ref)::text,
    status = sqlc.arg(status)::text,
    revision = revision + 1,
    updated_at = now()
WHERE school_id = sqlc.arg(school_id)::text::uuid AND id = sqlc.arg(id)::text::uuid;

-- name: GetTermCourseDetail :one
SELECT jsonb_build_object(
    'id', tc.id,
    'school_id', tc.school_id,
    'term_id', tc.term_id,
    'term_code', tm.code,
    'term_name', tm.name,
    'term_starts_on', tm.starts_on,
    'term_ends_on', tm.ends_on,
    'course_id', tc.course_id,
    'course_short_code', c.short_code,
    'course_code', c.course_code,
    'course_name', c.name,
    'department_id', tc.department_id,
    'category_id', tc.category_id,
    'nature_id', tc.nature_id,
    'external_ref', tc.external_ref,
    'status', tc.status,
    'revision', tc.revision,
    'classes', coalesce((
        SELECT jsonb_agg(jsonb_build_object(
            'id', cc.id,
            'term_course_id', cc.term_course_id,
            'campus_id', cc.campus_id,
            'campus_name', coalesce(cp.name, ''),
            'class_code', cc.class_code,
            'name', cc.name,
            'capacity', cc.capacity,
            'external_ref', cc.external_ref,
            'status', cc.status,
            'revision', cc.revision,
            'teachers', coalesce((
                SELECT jsonb_agg(jsonb_build_object(
                    'id', t.id,
                    'short_code', t.short_code,
                    'name', t.name,
                    'title', t.title,
                    'role', ca.role
                ) ORDER BY ca.role, t.name, t.id)
                FROM core.class_assignments ca
                JOIN core.teachers t ON t.id = ca.teacher_id AND t.school_id = cc.school_id
                WHERE ca.class_id = cc.id
            ), '[]'::jsonb),
            'schedules', coalesce((
                SELECT jsonb_agg(jsonb_build_object(
                    'id', cs.id,
                    'weekday', cs.weekday,
                    'start_period', cs.start_period,
                    'end_period', cs.end_period,
                    'weeks', cs.weeks,
                    'location', cs.location,
                    'time_text', cs.time_text,
                    'revision', cs.revision
                ) ORDER BY cs.weekday NULLS LAST, cs.start_period NULLS LAST, cs.id)
                FROM core.class_schedules cs
                WHERE cs.class_id = cc.id
            ), '[]'::jsonb)
        ) ORDER BY cc.class_code, cc.name, cc.id)
        FROM core.course_classes cc
        LEFT JOIN core.campuses cp ON cp.id = cc.campus_id AND cp.school_id = cc.school_id
        WHERE cc.term_course_id = tc.id
    ), '[]'::jsonb)
)::jsonb AS item
FROM core.term_courses tc
JOIN core.terms tm ON tm.id = tc.term_id AND tm.school_id = tc.school_id
JOIN core.courses c ON c.id = tc.course_id AND c.school_id = tc.school_id
WHERE tc.school_id = sqlc.arg(school_id)::text::uuid AND tc.id = sqlc.arg(id)::text::uuid;

-- name: CreateCourseClass :one
INSERT INTO core.course_classes(school_id, term_course_id, campus_id, class_code, name, capacity, external_ref, status)
VALUES (
    sqlc.arg(school_id)::text::uuid,
    sqlc.arg(term_course_id)::text::uuid,
    nullif(sqlc.arg(campus_id)::text, '')::uuid,
    sqlc.arg(class_code)::text,
    sqlc.arg(name)::text,
    sqlc.narg(capacity)::int,
    sqlc.arg(external_ref)::text,
    sqlc.arg(status)::text
)
RETURNING id::text AS id;

-- name: LockCourseClass :one
SELECT cc.id::text AS id, cc.school_id::text AS school_id, cc.term_course_id::text AS term_course_id,
       coalesce(cc.campus_id::text, '')::text AS campus_id, cc.class_code, cc.name, cc.capacity,
       cc.external_ref, cc.status, cc.revision
FROM core.course_classes cc
JOIN core.schools s ON s.id = cc.school_id
WHERE s.slug = sqlc.arg(school)::text AND cc.id = sqlc.arg(id)::text::uuid
FOR UPDATE OF cc;

-- name: UpdateCourseClass :exec
UPDATE core.course_classes
SET campus_id = nullif(sqlc.arg(campus_id)::text, '')::uuid,
    class_code = sqlc.arg(class_code)::text,
    name = sqlc.arg(name)::text,
    capacity = sqlc.narg(capacity)::int,
    external_ref = sqlc.arg(external_ref)::text,
    status = sqlc.arg(status)::text,
    revision = revision + 1,
    updated_at = now()
WHERE school_id = sqlc.arg(school_id)::text::uuid AND id = sqlc.arg(id)::text::uuid;

-- name: AdvanceCourseClassRevision :exec
UPDATE core.course_classes SET revision = revision + 1, updated_at = now()
WHERE school_id = sqlc.arg(school_id)::text::uuid AND id = sqlc.arg(id)::text::uuid;

-- name: GetCourseClassDetail :one
SELECT jsonb_build_object(
    'id', cc.id,
    'term_course_id', cc.term_course_id,
    'campus_id', cc.campus_id,
    'campus_name', coalesce(cp.name, ''),
    'class_code', cc.class_code,
    'name', cc.name,
    'capacity', cc.capacity,
    'external_ref', cc.external_ref,
    'status', cc.status,
    'revision', cc.revision,
    'teachers', coalesce((
        SELECT jsonb_agg(jsonb_build_object(
            'id', t.id,
            'short_code', t.short_code,
            'name', t.name,
            'title', t.title,
            'role', ca.role
        ) ORDER BY ca.role, t.name, t.id)
        FROM core.class_assignments ca
        JOIN core.teachers t ON t.id = ca.teacher_id AND t.school_id = cc.school_id
        WHERE ca.class_id = cc.id
    ), '[]'::jsonb),
    'schedules', coalesce((
        SELECT jsonb_agg(jsonb_build_object(
            'id', cs.id,
            'weekday', cs.weekday,
            'start_period', cs.start_period,
            'end_period', cs.end_period,
            'weeks', cs.weeks,
            'location', cs.location,
            'time_text', cs.time_text,
            'revision', cs.revision
        ) ORDER BY cs.weekday NULLS LAST, cs.start_period NULLS LAST, cs.id)
        FROM core.class_schedules cs
        WHERE cs.class_id = cc.id
    ), '[]'::jsonb)
)::jsonb AS item
FROM core.course_classes cc
LEFT JOIN core.campuses cp ON cp.id = cc.campus_id AND cp.school_id = cc.school_id
WHERE cc.school_id = sqlc.arg(school_id)::text::uuid AND cc.id = sqlc.arg(id)::text::uuid;

-- name: DeleteClassAssignments :exec
DELETE FROM core.class_assignments
WHERE school_id = sqlc.arg(school_id)::text::uuid AND class_id = sqlc.arg(class_id)::text::uuid;

-- name: InsertClassAssignment :exec
INSERT INTO core.class_assignments(school_id, class_id, teacher_id, role)
VALUES (
    sqlc.arg(school_id)::text::uuid,
    sqlc.arg(class_id)::text::uuid,
    sqlc.arg(teacher_id)::text::uuid,
    sqlc.arg(role)::text
);

-- name: DeleteClassSchedules :exec
DELETE FROM core.class_schedules
WHERE school_id = sqlc.arg(school_id)::text::uuid AND class_id = sqlc.arg(class_id)::text::uuid;

-- name: InsertClassSchedule :one
INSERT INTO core.class_schedules(school_id, class_id, weekday, start_period, end_period, weeks, location, time_text)
VALUES (
    sqlc.arg(school_id)::text::uuid,
    sqlc.arg(class_id)::text::uuid,
    sqlc.narg(weekday)::smallint,
    sqlc.narg(start_period)::smallint,
    sqlc.narg(end_period)::smallint,
    sqlc.arg(weeks)::smallint[],
    sqlc.arg(location)::text,
    sqlc.arg(time_text)::text
)
RETURNING id::text AS id;

-- name: ValidateManualEnrollmentTarget :one
SELECT
    s.id::text AS school_id,
    s.slug AS school,
    tm.id::text AS term_id,
    c.id::text AS course_id,
    coalesce(cc.id::text, '')::text AS class_id
FROM core.schools s
JOIN core.terms tm ON tm.school_id = s.id AND tm.id = sqlc.arg(term_id)::text::uuid AND tm.status = 'active'
JOIN core.courses c ON c.school_id = s.id AND c.id = sqlc.arg(course_id)::text::uuid AND c.status = 'active'
LEFT JOIN core.term_courses tc ON tc.school_id = s.id AND tc.term_id = tm.id AND tc.course_id = c.id AND tc.status = 'active'
LEFT JOIN core.course_classes cc ON cc.school_id = s.id AND cc.term_course_id = tc.id AND cc.id = nullif(sqlc.arg(class_id)::text, '')::uuid AND cc.status = 'active'
WHERE s.slug = sqlc.arg(school)::text AND s.status = 'active'
  AND (sqlc.arg(class_id)::text = '' OR cc.id IS NOT NULL);

-- name: ValidateSchoolActiveTeachers :one
SELECT (
    (SELECT count(*) FROM core.teachers t
     WHERE t.school_id = sqlc.arg(school_id)::text::uuid
       AND t.id = ANY(sqlc.arg(teacher_ids)::text[]::uuid[])
       AND t.status <> 'merged') = cardinality(sqlc.arg(teacher_ids)::text[])
)::bool AS valid;

-- name: CreateManualEnrollment :one
INSERT INTO core.user_enrollments(user_id, school_id, term_id, course_id, class_id, teacher_ids, source)
VALUES (
    sqlc.arg(user_id)::text::uuid,
    sqlc.arg(school_id)::text::uuid,
    sqlc.arg(term_id)::text::uuid,
    sqlc.arg(course_id)::text::uuid,
    nullif(sqlc.arg(class_id)::text, '')::uuid,
    sqlc.arg(teacher_ids)::text[]::uuid[],
    'manual'
)
RETURNING id::text AS id;

-- name: ListMyEnrollments :many
SELECT jsonb_build_object(
    'id', e.id,
    'school_id', e.school_id,
    'school', s.slug,
    'term_id', e.term_id,
    'term_name', tm.name,
    'course_id', e.course_id,
    'course_short_code', c.short_code,
    'course_code', c.course_code,
    'course_name', c.name,
    'class_id', e.class_id,
    'class_code', coalesce(cc.class_code, ''),
    'class_name', coalesce(cc.name, ''),
    'teacher_ids', coalesce((
        SELECT array_agg(x.tid::text ORDER BY x.tid::text)
        FROM (
            SELECT DISTINCT unnest(e.teacher_ids) AS tid
            UNION
            SELECT ca.teacher_id AS tid FROM core.class_assignments ca WHERE ca.class_id = e.class_id
        ) x
    ), '{}'::text[]),
    'teachers', coalesce((
        SELECT jsonb_agg(jsonb_build_object(
            'id', t.id,
            'short_code', t.short_code,
            'name', t.name,
            'title', t.title
        ) ORDER BY t.name, t.id)
        FROM core.teachers t
        WHERE t.school_id = e.school_id AND t.status = 'active'
          AND (t.id = ANY(e.teacher_ids) OR EXISTS(SELECT 1 FROM core.class_assignments ca WHERE ca.class_id = e.class_id AND ca.teacher_id = t.id))
    ), '[]'::jsonb),
    'source', e.source,
    'external_ref', e.external_ref,
    'fetched_at', e.fetched_at,
    'created_at', e.created_at,
    'updated_at', e.updated_at
)::jsonb AS item
FROM core.user_enrollments e
JOIN core.schools s ON s.id = e.school_id AND s.status = 'active'
JOIN core.terms tm ON tm.id = e.term_id AND tm.school_id = e.school_id
JOIN core.courses c ON c.id = e.course_id AND c.school_id = e.school_id AND c.status = 'active'
LEFT JOIN core.course_classes cc ON cc.id = e.class_id AND cc.school_id = e.school_id
WHERE e.user_id = sqlc.arg(uid)::text::uuid
  AND e.active
  AND (sqlc.arg(school)::text = '' OR s.slug = sqlc.arg(school)::text)
  AND (sqlc.arg(term_id)::text = '' OR e.term_id = nullif(sqlc.arg(term_id)::text, '')::uuid)
  AND (sqlc.arg(enrollment_id)::text = '' OR e.id = nullif(sqlc.arg(enrollment_id)::text, '')::uuid)
ORDER BY tm.starts_on DESC, e.created_at DESC, e.id DESC;

-- name: LockUserEnrollment :one
SELECT e.id::text AS id, e.source, s.slug AS school
FROM core.user_enrollments e
JOIN core.schools s ON s.id = e.school_id
WHERE e.id = sqlc.arg(id)::text::uuid AND e.user_id = sqlc.arg(uid)::text::uuid AND e.active
FOR UPDATE OF e;

-- name: DeleteManualEnrollment :execrows
DELETE FROM core.user_enrollments
WHERE id = sqlc.arg(id)::text::uuid AND user_id = sqlc.arg(uid)::text::uuid AND source = 'manual';

-- name: LockUserSyncedEnrollments :many
SELECT id::text AS id, external_ref, source_revision, active
FROM core.user_enrollments
WHERE user_id = sqlc.arg(uid)::text::uuid
  AND school_id = sqlc.arg(school_id)::text::uuid
  AND source = 'synced'
  AND source_id = sqlc.arg(source_id)::text
ORDER BY id ASC
FOR UPDATE;

-- name: UpsertSyncedEnrollment :one
INSERT INTO core.user_enrollments(
    user_id, school_id, term_id, course_id, class_id, teacher_ids,
    source, source_id, external_ref, source_revision, fetched_at, active
)
VALUES (
    sqlc.arg(uid)::text::uuid,
    sqlc.arg(school_id)::text::uuid,
    sqlc.arg(term_id)::text::uuid,
    sqlc.arg(course_id)::text::uuid,
    nullif(sqlc.arg(class_id)::text, '')::uuid,
    sqlc.arg(teacher_ids)::text[]::uuid[],
    'synced',
    sqlc.arg(source_id)::text,
    sqlc.arg(external_ref)::text,
    sqlc.arg(source_revision)::bigint,
    sqlc.arg(fetched_at)::timestamptz,
    true
)
ON CONFLICT (user_id, school_id, source_id, external_ref) WHERE source = 'synced' DO UPDATE
SET term_id = excluded.term_id,
    course_id = excluded.course_id,
    class_id = excluded.class_id,
    teacher_ids = excluded.teacher_ids,
    source_revision = excluded.source_revision,
    fetched_at = excluded.fetched_at,
    active = true,
    updated_at = now()
WHERE excluded.source_revision >= core.user_enrollments.source_revision
RETURNING id::text AS id;

-- name: DeactivateMissingSyncedEnrollments :execrows
UPDATE core.user_enrollments
SET active = false,
    source_revision = GREATEST(source_revision, sqlc.arg(source_revision)::bigint),
    fetched_at = sqlc.arg(fetched_at)::timestamptz,
    updated_at = now()
WHERE user_id = sqlc.arg(uid)::text::uuid
  AND school_id = sqlc.arg(school_id)::text::uuid
  AND source = 'synced'
  AND source_id = sqlc.arg(source_id)::text
  AND active = true
  AND source_revision <= sqlc.arg(source_revision)::bigint
  AND NOT (external_ref = ANY(sqlc.arg(keep_refs)::text[]));

-- name: GetMyScheduleItems :many
SELECT jsonb_build_object(
    'enrollment', jsonb_build_object(
        'id', e.id,
        'school_id', e.school_id,
        'school', s.slug,
        'term_id', e.term_id,
        'term_name', tm.name,
        'course_id', e.course_id,
        'course_short_code', c.short_code,
        'course_code', c.course_code,
        'course_name', c.name,
        'class_id', e.class_id,
        'class_code', coalesce(cc.class_code, ''),
        'class_name', coalesce(cc.name, ''),
        'teacher_ids', coalesce((
            SELECT array_agg(x.tid::text ORDER BY x.tid::text)
            FROM (
                SELECT DISTINCT unnest(e.teacher_ids) AS tid
                UNION
                SELECT ca.teacher_id AS tid FROM core.class_assignments ca WHERE ca.class_id = e.class_id
            ) x
        ), '{}'::text[]),
        'teachers', coalesce((
            SELECT jsonb_agg(jsonb_build_object(
                'id', t.id,
                'short_code', t.short_code,
                'name', t.name,
                'title', t.title
            ) ORDER BY t.name, t.id)
            FROM core.teachers t
            WHERE t.school_id = e.school_id AND t.status = 'active'
              AND (t.id = ANY(e.teacher_ids) OR EXISTS(SELECT 1 FROM core.class_assignments ca WHERE ca.class_id = e.class_id AND ca.teacher_id = t.id))
        ), '[]'::jsonb),
        'source', e.source,
        'external_ref', e.external_ref,
        'fetched_at', e.fetched_at,
        'created_at', e.created_at,
        'updated_at', e.updated_at
    ),
    'course_name', c.name,
    'course_short_code', c.short_code,
    'course_code', c.course_code,
    'class_name', coalesce(cc.name, ''),
    'meetings', coalesce((
        SELECT jsonb_agg(jsonb_build_object(
            'id', cs.id,
            'weekday', cs.weekday,
            'start_period', cs.start_period,
            'end_period', cs.end_period,
            'weeks', cs.weeks,
            'location', cs.location,
            'time_text', cs.time_text,
            'revision', cs.revision
        ) ORDER BY cs.weekday NULLS LAST, cs.start_period NULLS LAST, cs.id)
        FROM core.class_schedules cs
        WHERE cs.class_id = e.class_id
    ), '[]'::jsonb),
    'timetable', CASE WHEN tb.term_id IS NOT NULL THEN jsonb_build_object(
        'school_id', tb.school_id,
        'term_id', tb.term_id,
        'week_one_start', tb.week_one_start,
        'timezone', tb.timezone,
        'periods', tb.periods,
        'revision', tb.revision
    ) END
)::jsonb AS item
FROM core.user_enrollments e
JOIN core.schools s ON s.id = e.school_id AND s.status = 'active'
JOIN core.terms tm ON tm.id = e.term_id AND tm.school_id = e.school_id AND tm.status = 'active'
JOIN core.courses c ON c.id = e.course_id AND c.school_id = e.school_id AND c.status = 'active'
LEFT JOIN core.course_classes cc ON cc.id = e.class_id AND cc.school_id = e.school_id AND cc.status = 'active'
LEFT JOIN core.timetables tb ON tb.school_id = e.school_id AND tb.term_id = e.term_id
WHERE e.user_id = sqlc.arg(uid)::text::uuid
  AND e.active
  AND (e.class_id IS NULL OR EXISTS (
      SELECT FROM core.term_courses tc WHERE tc.id=cc.term_course_id AND tc.school_id=e.school_id
        AND tc.status='active' AND tc.course_id=e.course_id AND tc.term_id=e.term_id
  ))
  AND (sqlc.arg(school)::text = '' OR s.slug = sqlc.arg(school)::text)
  AND (sqlc.arg(term_id)::text = '' OR e.term_id = nullif(sqlc.arg(term_id)::text, '')::uuid)
ORDER BY tm.starts_on DESC, c.name ASC, e.id ASC;

-- name: GetTermTimetableByTermID :one
SELECT s.id::text AS school_id, s.slug AS school, tm.id::text AS term_id, tm.name AS term_name,
       tb.week_one_start, coalesce(tb.timezone, '')::text AS timezone,
       coalesce(tb.periods, '[]'::jsonb) AS periods, coalesce(tb.revision, 0)::int AS revision
FROM core.terms tm
JOIN core.schools s ON s.id = tm.school_id AND s.status = 'active'
LEFT JOIN core.timetables tb ON tb.school_id = tm.school_id AND tb.term_id = tm.id
WHERE tm.id = sqlc.arg(term_id)::text::uuid AND tm.status = 'active';

-- name: MoveTermCoursesOnCourseMerge :exec
WITH paired AS (
    SELECT src.id AS src_id, dst.id AS dst_id
    FROM core.term_courses src
    JOIN core.term_courses dst
      ON dst.school_id = src.school_id
     AND dst.term_id = src.term_id
     AND dst.course_id = sqlc.arg(target)::text::uuid
    WHERE src.school_id = sqlc.arg(sid)::text::uuid
      AND src.course_id = sqlc.arg(source)::text::uuid
), moved_classes AS (
    UPDATE core.course_classes cc
    SET term_course_id = p.dst_id, revision = cc.revision + 1, updated_at = now()
    FROM paired p
    WHERE cc.school_id = sqlc.arg(sid)::text::uuid AND cc.term_course_id = p.src_id
), deactivated_src AS (
    UPDATE core.term_courses tc
    SET status = 'inactive', external_ref = '', revision = tc.revision + 1, updated_at = now()
    FROM paired p
    WHERE tc.id = p.src_id
)
UPDATE core.term_courses tc
SET course_id = sqlc.arg(target)::text::uuid, revision = tc.revision + 1, updated_at = now()
WHERE tc.school_id = sqlc.arg(sid)::text::uuid
  AND tc.course_id = sqlc.arg(source)::text::uuid
  AND tc.id NOT IN (SELECT src_id FROM paired);

-- name: MoveUserEnrollmentsOnCourseMerge :exec
WITH dup_manual AS (
    SELECT src.id
    FROM core.user_enrollments src
    JOIN core.user_enrollments dst
      ON dst.user_id = src.user_id
     AND dst.school_id = src.school_id
     AND dst.term_id = src.term_id
     AND dst.course_id = sqlc.arg(target)::text::uuid
     AND coalesce(dst.class_id, '00000000-0000-0000-0000-000000000000'::uuid) = coalesce(src.class_id, '00000000-0000-0000-0000-000000000000'::uuid)
     AND dst.source = 'manual' AND dst.active
    WHERE src.school_id = sqlc.arg(sid)::text::uuid
      AND src.course_id = sqlc.arg(source)::text::uuid
      AND src.source = 'manual' AND src.active
), del_dup AS (
    DELETE FROM core.user_enrollments WHERE id IN (SELECT id FROM dup_manual)
)
UPDATE core.user_enrollments
SET course_id = sqlc.arg(target)::text::uuid, updated_at = now()
WHERE school_id = sqlc.arg(sid)::text::uuid
  AND course_id = sqlc.arg(source)::text::uuid
  AND id NOT IN (SELECT id FROM dup_manual);

-- name: MoveClassAssignmentsOnTeacherMerge :exec
WITH moved AS (
    DELETE FROM core.class_assignments
    WHERE school_id = sqlc.arg(sid)::text::uuid AND teacher_id = sqlc.arg(source)::text::uuid
    RETURNING school_id, class_id, role, created_at
), changed_classes AS (
    UPDATE core.course_classes cc
    SET revision = cc.revision + 1, updated_at = now()
    FROM moved m WHERE cc.school_id = m.school_id AND cc.id = m.class_id
)
INSERT INTO core.class_assignments(school_id, class_id, teacher_id, role, created_at)
SELECT school_id, class_id, sqlc.arg(target)::text::uuid, role, created_at
FROM moved
ON CONFLICT (class_id, teacher_id) DO NOTHING;

-- name: MoveUserEnrollmentTeachersOnTeacherMerge :exec
UPDATE core.user_enrollments e
SET teacher_ids = (
        SELECT coalesce(array_agg(DISTINCT CASE WHEN tid = sqlc.arg(source)::text::uuid THEN sqlc.arg(target)::text::uuid ELSE tid END), '{}'::uuid[])
        FROM unnest(e.teacher_ids) AS tid
    ),
    updated_at = now()
WHERE e.school_id = sqlc.arg(sid)::text::uuid
  AND sqlc.arg(source)::text::uuid = ANY(e.teacher_ids);

-- name: DeleteUserEnrollments :exec
DELETE FROM core.user_enrollments WHERE user_id = sqlc.arg(uid)::text::uuid;

-- name: LockEnrollmentSnapshot :one
SELECT source_revision FROM core.enrollment_snapshots
WHERE user_id=sqlc.arg(uid)::text::uuid AND school_id=sqlc.arg(school_id)::text::uuid
 AND source_id=sqlc.arg(source_id)::text FOR UPDATE;

-- name: AdvanceEnrollmentSnapshot :exec
INSERT INTO core.enrollment_snapshots(user_id, school_id, source_id, source_revision)
VALUES (sqlc.arg(uid)::text::uuid,sqlc.arg(school_id)::text::uuid,sqlc.arg(source_id)::text,sqlc.arg(source_revision)::bigint)
ON CONFLICT (user_id,school_id,source_id) DO UPDATE
SET source_revision=excluded.source_revision, updated_at=now()
WHERE core.enrollment_snapshots.source_revision < excluded.source_revision;

-- name: DeleteEnrollmentSnapshots :exec
DELETE FROM core.enrollment_snapshots WHERE user_id=sqlc.arg(uid)::text::uuid;

-- name: CombineManualEnrollmentTeachers :one
WITH locked AS MATERIALIZED (
    SELECT id,user_id,term_id,class_id,course_id,teacher_ids FROM core.user_enrollments
    WHERE school_id=sqlc.arg(sid)::text::uuid AND course_id IN (sqlc.arg(source)::text::uuid,sqlc.arg(target)::text::uuid) AND active AND source='manual'
    ORDER BY id FOR UPDATE
), merged AS MATERIALIZED (
    SELECT dst.id,ARRAY(SELECT DISTINCT tid FROM unnest(dst.teacher_ids||src.teacher_ids) AS ids(tid) ORDER BY tid) AS ids
    FROM locked src JOIN locked dst ON src.user_id=dst.user_id AND src.term_id=dst.term_id
      AND src.class_id IS NOT DISTINCT FROM dst.class_id
    WHERE src.course_id=sqlc.arg(source)::text::uuid AND dst.course_id=sqlc.arg(target)::text::uuid
), updated AS (
    UPDATE core.user_enrollments e SET teacher_ids=m.ids,updated_at=now()
    FROM merged m WHERE e.id=m.id AND cardinality(m.ids)<=50
)
SELECT EXISTS(SELECT FROM merged WHERE cardinality(ids)>50)::boolean;
