-- name: ListTeacherHomepageSites :many
SELECT id::text AS id, school_id::text AS school_id, code, name, base_url, adapter_key,
       enabled, schedule_enabled, schedule_days, schedule_start_minute, schedule_window_minutes,
       schedule_timezone, revision, updated_at, created_at
FROM core.teacher_homepage_sites
WHERE school_id = sqlc.arg(school_id)::text::uuid
ORDER BY code ASC, id ASC;

-- name: GetTeacherHomepageSite :one
SELECT id::text AS id, school_id::text AS school_id, code, name, base_url, adapter_key,
       enabled, schedule_enabled, schedule_days, schedule_start_minute, schedule_window_minutes,
       schedule_timezone, revision, updated_at, created_at
FROM core.teacher_homepage_sites
WHERE school_id = sqlc.arg(school_id)::text::uuid AND id = sqlc.arg(id)::text::uuid;

-- name: LockTeacherHomepageSite :one
SELECT id::text AS id, school_id::text AS school_id, code, name, base_url, adapter_key,
       enabled, schedule_enabled, schedule_days, schedule_start_minute, schedule_window_minutes,
       schedule_timezone, revision, updated_at, created_at
FROM core.teacher_homepage_sites
WHERE school_id = sqlc.arg(school_id)::text::uuid AND id = sqlc.arg(id)::text::uuid
FOR UPDATE;

-- name: CreateTeacherHomepageSite :one
INSERT INTO core.teacher_homepage_sites(
    school_id, code, name, base_url, adapter_key, enabled,
    schedule_enabled, schedule_days, schedule_start_minute, schedule_window_minutes,
    schedule_timezone, updated_by
)
VALUES (
    sqlc.arg(school_id)::text::uuid,
    sqlc.arg(code)::text,
    sqlc.arg(name)::text,
    sqlc.arg(base_url)::text,
    sqlc.arg(adapter_key)::text,
    sqlc.arg(enabled)::bool,
    sqlc.arg(schedule_enabled)::bool,
    sqlc.arg(schedule_days)::smallint[],
    sqlc.arg(schedule_start_minute)::int,
    sqlc.arg(schedule_window_minutes)::int,
    sqlc.arg(schedule_timezone)::text,
    sqlc.arg(actor_id)::text::uuid
)
RETURNING id::text AS id, school_id::text AS school_id, code, name, base_url, adapter_key,
          enabled, schedule_enabled, schedule_days, schedule_start_minute, schedule_window_minutes,
          schedule_timezone, revision, updated_at, created_at;

-- name: UpdateTeacherHomepageSite :one
UPDATE core.teacher_homepage_sites
SET name = sqlc.arg(name)::text,
    base_url = sqlc.arg(base_url)::text,
    adapter_key = sqlc.arg(adapter_key)::text,
    enabled = sqlc.arg(enabled)::bool,
    schedule_enabled = sqlc.arg(schedule_enabled)::bool,
    schedule_days = sqlc.arg(schedule_days)::smallint[],
    schedule_start_minute = sqlc.arg(schedule_start_minute)::int,
    schedule_window_minutes = sqlc.arg(schedule_window_minutes)::int,
    schedule_timezone = sqlc.arg(schedule_timezone)::text,
    revision = revision + 1,
    updated_by = sqlc.arg(actor_id)::text::uuid,
    updated_at = now()
WHERE school_id = sqlc.arg(school_id)::text::uuid AND id = sqlc.arg(id)::text::uuid
RETURNING id::text AS id, school_id::text AS school_id, code, name, base_url, adapter_key,
          enabled, schedule_enabled, schedule_days, schedule_start_minute, schedule_window_minutes,
          schedule_timezone, revision, updated_at, created_at;

-- name: ListScheduledTeacherHomepageSites :many
SELECT st.id::text AS id, st.school_id::text AS school_id, s.slug AS school,
       st.code, st.schedule_days, st.schedule_start_minute, st.schedule_window_minutes,
       st.schedule_timezone, st.updated_at
FROM core.teacher_homepage_sites st
JOIN core.schools s ON s.id = st.school_id AND s.status = 'active'
WHERE st.enabled AND st.schedule_enabled
ORDER BY st.school_id ASC, st.id ASC;

-- name: GetTeacherHomepageAllowlist :one
SELECT school_id::text AS school_id, allowed_domains, allowed_fields, fields_customized,
       excluded_photo_sha256s, revision, updated_at
FROM core.teacher_homepage_allowlists
WHERE school_id = sqlc.arg(school_id)::text::uuid;

-- name: LockTeacherHomepageAllowlist :one
SELECT school_id::text AS school_id, allowed_domains, allowed_fields, fields_customized,
       excluded_photo_sha256s, revision, updated_at
FROM core.teacher_homepage_allowlists
WHERE school_id = sqlc.arg(school_id)::text::uuid
FOR UPDATE;

-- name: UpsertTeacherHomepageAllowlist :one
INSERT INTO core.teacher_homepage_allowlists(
    school_id, allowed_domains, allowed_fields, fields_customized, excluded_photo_sha256s, revision, updated_by
)
VALUES (
    sqlc.arg(school_id)::text::uuid,
    sqlc.arg(allowed_domains)::text[],
    sqlc.arg(allowed_fields)::jsonb,
    sqlc.arg(fields_customized)::bool,
    sqlc.arg(excluded_photo_sha256s)::text[],
    1,
    sqlc.arg(actor_id)::text::uuid
)
ON CONFLICT (school_id) DO UPDATE
SET allowed_domains = excluded.allowed_domains,
    allowed_fields = excluded.allowed_fields,
    fields_customized = excluded.fields_customized,
    excluded_photo_sha256s = excluded.excluded_photo_sha256s,
    revision = core.teacher_homepage_allowlists.revision + 1,
    updated_by = excluded.updated_by,
    updated_at = now()
RETURNING school_id::text AS school_id, allowed_domains, allowed_fields, fields_customized,
          excluded_photo_sha256s, revision, updated_at;

-- name: UpsertTeacherHomepageProfile :one
INSERT INTO core.teacher_homepage_profiles(
    school_id, site_id, source_key, source_url, name, unit, position, education, degree, discipline,
    email, phone, office_location, hire_date, biography_html, research_html, supervisors,
    extra_fields, sections, photo_asset_id, photo_width, photo_height,
    matched_name,matched_department_id,auto_teacher_id, match_reason, candidate_teacher_ids, candidate_count, source_digest, present, fetched_at
)
VALUES (
    sqlc.arg(school_id)::text::uuid,
    sqlc.arg(site_id)::text::uuid,
    sqlc.arg(source_key)::text,
    sqlc.arg(source_url)::text,
    sqlc.arg(name)::text,
    sqlc.arg(unit)::text,
    sqlc.arg(position)::text,
    sqlc.arg(education)::text,
    sqlc.arg(degree)::text,
    sqlc.arg(discipline)::text,
    sqlc.arg(email)::text,
    sqlc.arg(phone)::text,
    sqlc.arg(office_location)::text,
    sqlc.arg(hire_date)::text,
    sqlc.arg(biography_html)::text,
    sqlc.arg(research_html)::text,
    sqlc.arg(supervisors)::text[],
    sqlc.arg(extra_fields)::jsonb,
    sqlc.arg(sections)::jsonb,
    nullif(sqlc.arg(photo_asset_id)::text, '')::uuid,
    sqlc.narg(photo_width)::int,
    sqlc.narg(photo_height)::int,
    coalesce((SELECT name FROM core.teachers WHERE id=nullif(sqlc.arg(auto_teacher_id)::text,'')::uuid),''),
    (SELECT department_id FROM core.teachers WHERE id=nullif(sqlc.arg(auto_teacher_id)::text,'')::uuid),
    nullif(sqlc.arg(auto_teacher_id)::text, '')::uuid,
    sqlc.arg(match_reason)::text,
    sqlc.arg(candidate_teacher_ids)::text[]::uuid[],
    sqlc.arg(candidate_count)::int,
    sqlc.arg(source_digest)::text,
    true,
    now()
)
ON CONFLICT (school_id, site_id, source_key) DO UPDATE
SET source_url = excluded.source_url,
    name = excluded.name,
    unit = excluded.unit,
    position = excluded.position,
    education = excluded.education,
    degree = excluded.degree,
    discipline = excluded.discipline,
    email = excluded.email,
    phone = excluded.phone,
    office_location = excluded.office_location,
    hire_date = excluded.hire_date,
    biography_html = excluded.biography_html,
    research_html = excluded.research_html,
    supervisors = excluded.supervisors,
    extra_fields = excluded.extra_fields,
    sections = excluded.sections,
    photo_asset_id = excluded.photo_asset_id,
    photo_width = excluded.photo_width,
    photo_height = excluded.photo_height,
    matched_name=excluded.matched_name,matched_department_id=excluded.matched_department_id,
    auto_teacher_id = excluded.auto_teacher_id,
    match_reason = excluded.match_reason,
    candidate_teacher_ids = excluded.candidate_teacher_ids,
    candidate_count = excluded.candidate_count,
    source_digest = excluded.source_digest,
    present = true,
    fetched_at = now(),
    revision = core.teacher_homepage_profiles.revision + 1,
    updated_at = now()
RETURNING id::text AS id;

-- name: MarkAbsentSiteProfiles :execrows
UPDATE core.teacher_homepage_profiles
SET present = false, updated_at = now()
WHERE school_id = sqlc.arg(school_id)::text::uuid
  AND site_id = sqlc.arg(site_id)::text::uuid
  AND present = true
  AND NOT (source_key = ANY(sqlc.arg(present_keys)::text[]));

-- name: DeleteTeacherHomepageBodyAssets :exec
DELETE FROM core.teacher_homepage_body_assets
WHERE school_id = sqlc.arg(school_id)::text::uuid AND profile_id = sqlc.arg(profile_id)::text::uuid;

-- name: InsertTeacherHomepageBodyAsset :one
INSERT INTO core.teacher_homepage_body_assets(
    school_id, profile_id, kind, field, section_title, title, link_url,
    media_asset_id, width, height, sort_order
)
VALUES (
    sqlc.arg(school_id)::text::uuid,
    sqlc.arg(profile_id)::text::uuid,
    sqlc.arg(kind)::text,
    sqlc.arg(field)::text,
    sqlc.arg(section_title)::text,
    sqlc.arg(title)::text,
    sqlc.arg(link_url)::text,
    nullif(sqlc.arg(media_asset_id)::text, '')::uuid,
    sqlc.narg(width)::int,
    sqlc.narg(height)::int,
    sqlc.arg(sort_order)::int
)
RETURNING id::text AS id;

-- name: ListTeacherHomepageBodyAssets :many
SELECT id::text AS id, kind, field, section_title, title, link_url,
       coalesce(media_asset_id::text, '')::text AS media_asset_id,
       width, height, sort_order
FROM core.teacher_homepage_body_assets
WHERE profile_id = sqlc.arg(profile_id)::text::uuid
ORDER BY sort_order ASC, id ASC;

-- name: GetEffectiveTeacherHomepageProfile :one
SELECT
    p.id::text AS id, p.school_id::text AS school_id, p.site_id::text AS site_id,
    p.source_key, p.source_url, p.name, p.unit, p.position, p.education, p.degree,
    p.discipline, p.email, p.phone, p.office_location, p.hire_date,
    p.biography_html, p.research_html, p.supervisors, p.extra_fields, p.sections,
    coalesce(p.photo_asset_id::text, '')::text AS photo_asset_id,
    p.photo_width, p.photo_height, p.source_digest, p.fetched_at, p.revision
FROM core.teacher_homepage_profiles p
LEFT JOIN core.teacher_homepage_match_decisions md
       ON md.school_id = p.school_id AND md.profile_id = p.id
WHERE p.school_id = sqlc.arg(school_id)::text::uuid
  AND p.present = true
  AND (
      (md.action = 'bind' AND md.teacher_id = sqlc.arg(teacher_id)::text::uuid)
      OR (md.profile_id IS NULL AND p.auto_teacher_id = sqlc.arg(teacher_id)::text::uuid)
  )
ORDER BY CASE WHEN md.action = 'bind' THEN 0 ELSE 1 END ASC, p.updated_at DESC, p.id DESC
LIMIT 1;

-- name: ResolveTeacherByShortCode :one
SELECT t.id::text AS id, t.school_id::text AS school_id, s.slug AS school,
       coalesce(t.campus_id::text, '')::text AS campus_id, coalesce(cp.slug, '')::text AS campus,
       t.short_code, t.name, t.title, coalesce(d.name, '')::text AS department
FROM core.teachers original
JOIN core.visible_teachers t ON t.id = coalesce(original.canonical_id, original.id)
JOIN core.schools s ON s.id = t.school_id
LEFT JOIN core.campuses cp ON cp.id = t.campus_id AND cp.school_id = s.id
LEFT JOIN core.departments d ON d.id = t.department_id AND d.school_id = s.id AND d.status='active'
WHERE s.slug = sqlc.arg(school)::text
  AND original.short_code = sqlc.arg(short_code)::text
  AND s.status = 'active' AND t.status = 'active';

-- name: ResolveTeacherByID :one
SELECT t.id::text AS id, t.school_id::text AS school_id, s.slug AS school,
       coalesce(t.campus_id::text, '')::text AS campus_id, coalesce(cp.slug, '')::text AS campus,
       t.short_code, t.name, t.title, t.status
FROM core.teachers t
JOIN core.schools s ON s.id = t.school_id
LEFT JOIN core.campuses cp ON cp.id = t.campus_id AND cp.school_id = s.id
WHERE s.slug = sqlc.arg(school)::text AND t.id = sqlc.arg(id)::text::uuid;

-- name: GetTeacherHomepageControls :one
SELECT school_id::text AS school_id, teacher_id::text AS teacher_id, page_visibility, independent,
       rules, coalesce(override_photo_asset_id::text, '')::text AS override_photo_asset_id,
       override_photo_width, override_photo_height, revision, updated_at
FROM core.teacher_homepage_controls
WHERE school_id = sqlc.arg(school_id)::text::uuid AND teacher_id = sqlc.arg(teacher_id)::text::uuid;

-- name: LockTeacherHomepageControls :one
SELECT school_id::text AS school_id, teacher_id::text AS teacher_id, page_visibility, independent,
       rules, coalesce(override_photo_asset_id::text, '')::text AS override_photo_asset_id,
       override_photo_width, override_photo_height, revision, updated_at
FROM core.teacher_homepage_controls
WHERE school_id = sqlc.arg(school_id)::text::uuid AND teacher_id = sqlc.arg(teacher_id)::text::uuid
FOR UPDATE;

-- name: UpsertTeacherHomepageControls :one
INSERT INTO core.teacher_homepage_controls(
    school_id, teacher_id, page_visibility, independent, rules,
    override_photo_asset_id, override_photo_width, override_photo_height, revision, updated_by
)
VALUES (
    sqlc.arg(school_id)::text::uuid,
    sqlc.arg(teacher_id)::text::uuid,
    sqlc.arg(page_visibility)::text,
    sqlc.arg(independent)::bool,
    sqlc.arg(rules)::jsonb,
    nullif(sqlc.arg(override_photo_asset_id)::text, '')::uuid,
    sqlc.narg(override_photo_width)::int,
    sqlc.narg(override_photo_height)::int,
    1,
    nullif(sqlc.arg(actor_id)::text, '')::uuid
)
ON CONFLICT (school_id, teacher_id) DO UPDATE
SET page_visibility = excluded.page_visibility,
    independent = excluded.independent,
    rules = excluded.rules,
    override_photo_asset_id = excluded.override_photo_asset_id,
    override_photo_width = excluded.override_photo_width,
    override_photo_height = excluded.override_photo_height,
    revision = core.teacher_homepage_controls.revision + 1,
    updated_by = excluded.updated_by,
    updated_at = now()
RETURNING school_id::text AS school_id, teacher_id::text AS teacher_id, page_visibility, independent,
          rules, coalesce(override_photo_asset_id::text, '')::text AS override_photo_asset_id,
          override_photo_width, override_photo_height, revision, updated_at;

-- name: ListTeacherHomepageMatches :many
SELECT p.id::text AS id, jsonb_build_object(
    'id', p.id,
    'site_id', p.site_id,
    'site_code', st.code,
    'site_name', st.name,
    'source_key', p.source_key,
    'source_url', p.source_url,
    'name', p.name,
    'unit', p.unit,
    'position', p.position,
    'discipline', p.discipline,
    'auto_teacher_id', p.auto_teacher_id,
    'match_reason', p.match_reason,
    'candidate_count', p.candidate_count,
    'candidates', coalesce((
        SELECT jsonb_agg(jsonb_build_object(
            'id', t.id,
            'short_code', t.short_code,
            'name', t.name,
            'title', t.title,
            'department', coalesce(d.name, '')
        ) ORDER BY t.name, t.id)
        FROM core.teachers t
        LEFT JOIN core.departments d ON d.id = t.department_id AND d.school_id = t.school_id
        WHERE t.school_id = p.school_id AND t.id = ANY(p.candidate_teacher_ids) AND t.status = 'active'
    ), '[]'::jsonb),
    'decision', CASE WHEN md.profile_id IS NOT NULL THEN jsonb_build_object(
        'action', md.action,
        'teacher_id', md.teacher_id,
        'teacher_name', coalesce(bt.name, ''),
        'teacher_short_code', coalesce(bt.short_code, ''),
        'revision', md.revision,
        'reason', md.reason,
        'updated_at', md.updated_at
    ) END,
    'present', p.present,
    'fetched_at', p.fetched_at
)::jsonb AS item
FROM core.teacher_homepage_profiles p
JOIN core.teacher_homepage_sites st ON st.id = p.site_id AND st.school_id = p.school_id
LEFT JOIN core.teacher_homepage_match_decisions md ON md.school_id = p.school_id AND md.profile_id = p.id
LEFT JOIN core.teachers bt ON bt.id = md.teacher_id AND bt.school_id = p.school_id
WHERE p.school_id = sqlc.arg(school_id)::text::uuid
  AND (p.present OR md.profile_id IS NOT NULL)
  AND (
      (sqlc.arg(status)::text = 'pending' AND p.match_reason <> '' AND md.profile_id IS NULL)
      OR (sqlc.arg(status)::text = 'decided' AND md.profile_id IS NOT NULL)
      OR (sqlc.arg(status)::text IN ('', 'all'))
  )
  AND (sqlc.arg(reason)::text = '' OR p.match_reason = sqlc.arg(reason)::text)
  AND (sqlc.arg(q)::text = '' OR strpos(lower(p.name || ' ' || p.unit || ' ' || p.source_key), lower(sqlc.arg(q)::text)) > 0)
  AND (sqlc.arg(after_id)::text = '' OR p.id > nullif(sqlc.arg(after_id)::text, '')::uuid)
ORDER BY p.id ASC
LIMIT sqlc.arg(page_size)::int;

-- name: LockTeacherHomepageProfile :one
SELECT id::text AS id, school_id::text AS school_id, site_id::text AS site_id, source_key, name, present
FROM core.teacher_homepage_profiles
WHERE school_id = sqlc.arg(school_id)::text::uuid AND id = sqlc.arg(id)::text::uuid
FOR UPDATE;

-- name: LockTeacherHomepageMatchDecision :one
SELECT school_id::text AS school_id, profile_id::text AS profile_id, action,
       coalesce(teacher_id::text, '')::text AS teacher_id, revision, reason, updated_at
FROM core.teacher_homepage_match_decisions
WHERE school_id = sqlc.arg(school_id)::text::uuid AND profile_id = sqlc.arg(profile_id)::text::uuid
FOR UPDATE;

-- name: UpsertTeacherHomepageMatchDecision :one
INSERT INTO core.teacher_homepage_match_decisions(
    school_id, profile_id, action, teacher_id, revision, decided_by, reason
)
VALUES (
    sqlc.arg(school_id)::text::uuid,
    sqlc.arg(profile_id)::text::uuid,
    sqlc.arg(action)::text,
    nullif(sqlc.arg(teacher_id)::text, '')::uuid,
    1,
    sqlc.arg(actor_id)::text::uuid,
    sqlc.arg(reason)::text
)
ON CONFLICT (school_id, profile_id) DO UPDATE
SET action = excluded.action,
    teacher_id = excluded.teacher_id,
    revision = core.teacher_homepage_match_decisions.revision + 1,
    decided_by = excluded.decided_by,
    reason = excluded.reason,
    updated_at = now()
RETURNING school_id::text AS school_id, profile_id::text AS profile_id, action,
          coalesce(teacher_id::text, '')::text AS teacher_id, revision, reason, updated_at;

-- name: CountPendingTeacherHomepageMatches :one
SELECT count(*)::bigint AS pending_count, min(p.fetched_at) AS oldest_pending_at
FROM core.teacher_homepage_profiles p
JOIN core.schools s ON s.id = p.school_id AND s.status = 'active'
LEFT JOIN core.teacher_homepage_match_decisions md ON md.school_id = p.school_id AND md.profile_id = p.id
WHERE p.present = true
  AND p.match_reason <> ''
  AND md.profile_id IS NULL
  AND (sqlc.arg(all_schools)::bool OR s.slug = ANY(sqlc.arg(schools)::text[]));

-- name: ListTeacherHomepageRefreshRuns :many
SELECT r.id::text AS id, r.school_id::text AS school_id, coalesce(r.site_id::text, '')::text AS site_id,
       coalesce(r.river_job_id, 0)::bigint AS river_job_id,
       r.mode, r.trigger, r.status, coalesce(r.requested_by::text, '')::text AS requested_by,
       r.requested_at, r.started_at, r.finished_at, r.deadline_at,
       r.duration_ms, r.requests_count, r.sites_fetched, r.matched_count, r.unmatched_count,
       r.failure_reason, r.diagnostic
FROM core.teacher_homepage_refresh_runs r
WHERE r.school_id = sqlc.arg(school_id)::text::uuid
ORDER BY r.requested_at DESC, r.id DESC
LIMIT sqlc.arg(page_size)::int;

-- name: CreateTeacherHomepageRefreshRun :one
INSERT INTO core.teacher_homepage_refresh_runs(
    school_id, site_id, mode, trigger, status, requested_by, deadline_at
)
VALUES (
    sqlc.arg(school_id)::text::uuid,
    nullif(sqlc.arg(site_id)::text, '')::uuid,
    sqlc.arg(mode)::text,
    sqlc.arg(trigger)::text,
    'queued',
    nullif(sqlc.arg(requested_by)::text, '')::uuid,
    sqlc.arg(deadline_at)::timestamptz
)
RETURNING id::text AS id, school_id::text AS school_id, coalesce(site_id::text, '')::text AS site_id,
          mode, trigger, status, requested_at, deadline_at;

-- name: SetTeacherHomepageRefreshRunJobID :exec
UPDATE core.teacher_homepage_refresh_runs
SET river_job_id = sqlc.arg(job_id)::bigint, updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid;

-- name: StartTeacherHomepageRefreshRun :one
UPDATE core.teacher_homepage_refresh_runs
SET status = 'running', started_at = now(), updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid AND status = 'queued' AND deadline_at > now()
RETURNING id::text AS id, school_id::text AS school_id, coalesce(site_id::text, '')::text AS site_id,
          mode, trigger, started_at, deadline_at;

-- name: FinishTeacherHomepageRefreshRun :exec
UPDATE core.teacher_homepage_refresh_runs
SET status = sqlc.arg(status)::text,
    finished_at = now(),
    duration_ms = sqlc.arg(duration_ms)::bigint,
    requests_count = sqlc.arg(requests_count)::bigint,
    sites_fetched = sqlc.arg(sites_fetched)::int,
    matched_count = sqlc.arg(matched_count)::int,
    unmatched_count = sqlc.arg(unmatched_count)::int,
    failure_reason = sqlc.arg(failure_reason)::text,
    diagnostic = sqlc.arg(diagnostic)::jsonb,
    updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid AND status IN ('queued','running');

-- name: TimeoutExpiredHomepageRefreshRuns :execrows
UPDATE core.teacher_homepage_refresh_runs
SET status = 'timed_out',
    failure_reason = 'timeout',
    finished_at = now(),
    duration_ms = GREATEST(0, (EXTRACT(EPOCH FROM (now() - coalesce(started_at, requested_at))) * 1000)::bigint),
    updated_at = now()
WHERE status IN ('queued','running') AND deadline_at <= now();

-- name: HasScheduledRefreshRunSince :one
SELECT EXISTS(
    SELECT 1 FROM core.teacher_homepage_refresh_runs
    WHERE school_id = sqlc.arg(school_id)::text::uuid
      AND (sqlc.arg(site_id)::text = '' OR site_id = nullif(sqlc.arg(site_id)::text, '')::uuid)
      AND trigger = 'scheduled'
      AND requested_at >= sqlc.arg(since)::timestamptz
)::bool;

-- name: PruneOldHomepageRefreshRuns :execrows
DELETE FROM core.teacher_homepage_refresh_runs
WHERE id IN (
    SELECT id FROM core.teacher_homepage_refresh_runs
    WHERE status IN ('succeeded','failed','timed_out')
      AND requested_at < now() - interval '90 days'
    ORDER BY requested_at ASC, id ASC
    LIMIT 1000
    FOR UPDATE SKIP LOCKED
);

-- name: GetSchoolSlugByID :one
SELECT slug FROM core.schools WHERE id = sqlc.arg(id)::text::uuid;

-- name: LockTeacherHomepageImageUploadAsset :one
SELECT a.id::text AS id, a.mime_type, a.size_bytes, a.sha256, a.filename, b.id::text AS blob_id, b.object_key, b.storage_driver
FROM core.media_assets a
JOIN core.media_blobs b ON b.id = a.blob_id
WHERE a.id = sqlc.arg(id)::text::uuid
  AND a.owner_id = sqlc.arg(uid)::text::uuid
  AND a.purpose = 'teacher_homepage_image'
  AND a.state = 'staging'
  AND b.state = 'ready'
FOR UPDATE OF a;

-- name: ActivateTeacherHomepageImageAsset :exec
UPDATE core.media_assets
SET state = 'active', module = 'teacher_homepage', target_id = sqlc.arg(target_id)::text::uuid, updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid AND state IN ('staging','active');

-- name: GetMediaAssetBlob :one
SELECT a.id::text AS id, a.filename, a.mime_type, a.size_bytes, a.sha256, a.state, b.id::text AS blob_id, b.object_key, b.storage_driver
FROM core.media_assets a
JOIN core.media_blobs b ON b.id = a.blob_id
WHERE a.id = sqlc.arg(id)::text::uuid AND a.state = 'active' AND b.state = 'ready';

-- name: InsertTeacherHomepageRequestAsset :exec
INSERT INTO core.teacher_homepage_request_assets(task_id, media_asset_id, width, height)
VALUES (
    sqlc.arg(task_id)::text::uuid,
    sqlc.arg(media_asset_id)::text::uuid,
    sqlc.arg(width)::int,
    sqlc.arg(height)::int
);

-- name: GetTeacherHomepageRequestAsset :one
SELECT ra.task_id::text AS task_id, ra.media_asset_id::text AS media_asset_id, ra.width, ra.height,
       a.filename, a.mime_type, a.size_bytes, b.object_key, b.storage_driver
FROM core.teacher_homepage_request_assets ra
JOIN core.media_assets a ON a.id = ra.media_asset_id
JOIN core.media_blobs b ON b.id = a.blob_id
WHERE ra.task_id = sqlc.arg(task_id)::text::uuid AND a.state = 'active' AND b.state = 'ready';

-- name: DeleteTeacherHomepageRequestAsset :exec
DELETE FROM core.teacher_homepage_request_assets WHERE task_id = sqlc.arg(task_id)::text::uuid;

-- name: CountRecentTeacherHomepageRequests :one
SELECT count(*)::bigint
FROM platform.moderation_tasks
WHERE module = 'teacher_homepage'
  AND content_kind = 'teacher_homepage_request'
  AND reporter_id = sqlc.arg(uid)::text::uuid
  AND created_at >= now() - interval '1 minute';

-- name: ListMyTeacherHomepageRequests :many
SELECT t.id::text AS id, t.ticket_no, t.state, t.reason, t.payload, t.decision_action,
       t.decision_reason, t.created_at, t.decided_at,
       CASE WHEN EXISTS (
           SELECT FROM core.media_assets a JOIN core.teacher_homepage_allowlists al ON al.school_id=t.school_id
           WHERE a.id=ra.media_asset_id AND a.sha256=ANY(al.excluded_photo_sha256s)
       ) THEN '' ELSE coalesce(ra.media_asset_id::text, '') END::text AS photo_asset_id
FROM platform.moderation_tasks t
LEFT JOIN core.teacher_homepage_request_assets ra ON ra.task_id = t.id
WHERE t.module = 'teacher_homepage'
  AND t.content_kind = 'teacher_homepage_request'
  AND t.school_id = sqlc.arg(school_id)::text::uuid
  AND t.target_id = sqlc.arg(teacher_id)::text::uuid
  AND t.reporter_id = sqlc.arg(uid)::text::uuid
ORDER BY t.created_at DESC, t.id DESC
LIMIT 50;

-- name: LockTeachersForHomepageModeration :exec
SELECT id FROM core.teachers WHERE id = ANY(sqlc.arg(ids)::text[]::uuid[]) ORDER BY id ASC FOR NO KEY UPDATE;

-- name: LockHomepageControlsForModeration :exec
SELECT teacher_id FROM core.teacher_homepage_controls WHERE teacher_id = ANY(sqlc.arg(ids)::text[]::uuid[]) ORDER BY teacher_id ASC FOR UPDATE;

-- name: GetTeacherHomepageModerationTarget :one
SELECT t.id::text AS teacher_id, t.school_id::text AS school_id, s.slug AS school,
       coalesce(cp.slug, '')::text AS campus, t.short_code, t.name, t.status, t.revision
FROM core.teachers t
JOIN core.schools s ON s.id = t.school_id
LEFT JOIN core.campuses cp ON cp.id = t.campus_id AND cp.school_id = s.id
WHERE t.id = sqlc.arg(id)::text::uuid;

-- name: MoveTeacherHomepageProfilesOnMerge :exec
UPDATE core.teacher_homepage_profiles p
SET auto_teacher_id = CASE WHEN p.auto_teacher_id = sqlc.arg(source)::text::uuid THEN sqlc.arg(target)::text::uuid ELSE p.auto_teacher_id END,
    candidate_teacher_ids = CASE
        WHEN sqlc.arg(source)::text::uuid = ANY(p.candidate_teacher_ids) THEN (
            SELECT coalesce(array_agg(DISTINCT CASE WHEN cid = sqlc.arg(source)::text::uuid THEN sqlc.arg(target)::text::uuid ELSE cid END), '{}'::uuid[])
            FROM unnest(p.candidate_teacher_ids) AS cid
        )
        ELSE p.candidate_teacher_ids
    END,
    updated_at = now()
WHERE p.school_id = sqlc.arg(sid)::text::uuid
  AND (p.auto_teacher_id = sqlc.arg(source)::text::uuid OR sqlc.arg(source)::text::uuid = ANY(p.candidate_teacher_ids));

-- name: MoveTeacherHomepageMatchDecisionOnMerge :exec
WITH target_has AS (
    SELECT 1 FROM core.teacher_homepage_match_decisions
    WHERE school_id = sqlc.arg(sid)::text::uuid AND teacher_id = sqlc.arg(target)::text::uuid AND action = 'bind'
), deleted_src AS (
    DELETE FROM core.teacher_homepage_match_decisions
    WHERE school_id = sqlc.arg(sid)::text::uuid AND teacher_id = sqlc.arg(source)::text::uuid AND action = 'bind'
      AND EXISTS (SELECT 1 FROM target_has)
)
UPDATE core.teacher_homepage_match_decisions
SET teacher_id = sqlc.arg(target)::text::uuid, revision = revision + 1, updated_at = now()
WHERE school_id = sqlc.arg(sid)::text::uuid AND teacher_id = sqlc.arg(source)::text::uuid AND action = 'bind'
  AND NOT EXISTS (SELECT 1 FROM target_has);

-- name: MoveTeacherHomepageControlsOnMerge :exec
WITH target_has AS (
    SELECT EXISTS(
        SELECT 1 FROM core.teacher_homepage_controls
        WHERE school_id = sqlc.arg(sid)::text::uuid AND teacher_id = sqlc.arg(target)::text::uuid
    ) AS has
), moved_assets AS (
    UPDATE core.media_assets a
    SET target_id = sqlc.arg(target)::text::uuid, updated_at = now()
    FROM core.teacher_homepage_controls c, target_has th
    WHERE c.school_id = sqlc.arg(sid)::text::uuid AND c.teacher_id = sqlc.arg(source)::text::uuid
      AND c.override_photo_asset_id = a.id
      AND NOT th.has
)
UPDATE core.teacher_homepage_controls c
SET teacher_id = CASE WHEN th.has THEN c.teacher_id ELSE sqlc.arg(target)::text::uuid END,
    override_photo_asset_id = CASE WHEN th.has THEN NULL::uuid ELSE c.override_photo_asset_id END,
    override_photo_width = CASE WHEN th.has THEN NULL::int ELSE c.override_photo_width END,
    override_photo_height = CASE WHEN th.has THEN NULL::int ELSE c.override_photo_height END,
    revision = c.revision + 1,
    updated_at = now()
FROM target_has th
WHERE c.school_id = sqlc.arg(sid)::text::uuid AND c.teacher_id = sqlc.arg(source)::text::uuid
  AND (NOT th.has OR c.override_photo_asset_id IS NOT NULL);

-- name: MoveTeacherHomepageTasksCampus :exec
UPDATE platform.moderation_tasks
SET campus_id = nullif(sqlc.arg(campus)::text, '')::uuid,
    updated_at = now()
WHERE module = 'teacher_homepage'
  AND school_id = sqlc.arg(sid)::text::uuid
  AND target_id = sqlc.arg(target)::text::uuid
  AND state = 'waiting';

-- name: RetireHomepageTasksOnTeacherMerge :many
WITH failed AS (
    UPDATE platform.moderation_tasks
    SET state = 'failed', revision = revision + 1, updated_at = now()
    WHERE module = 'teacher_homepage'
      AND school_id = sqlc.arg(sid)::text::uuid
      AND target_id = sqlc.arg(source)::text::uuid
      AND state = 'waiting'
    RETURNING id
), cleared AS (
    DELETE FROM core.teacher_homepage_request_assets
    WHERE task_id IN (SELECT id FROM failed)
)
SELECT id::text AS id FROM failed;

-- name: CloseUserHomepageRequests :many
WITH failed AS (
    UPDATE platform.moderation_tasks
    SET state = 'failed', revision = revision + 1, updated_at = now()
    WHERE module = 'teacher_homepage'
      AND content_kind = 'teacher_homepage_request'
      AND reporter_id = sqlc.arg(uid)::text::uuid
      AND state = 'waiting'
    RETURNING id
), cleared AS (
    DELETE FROM core.teacher_homepage_request_assets
    WHERE task_id IN (SELECT id FROM failed)
)
SELECT id::text AS id FROM failed;

-- name: ListMatchedSiteStats :one
SELECT
    count(*) FILTER (WHERE p.present AND (md.action = 'bind' OR (md.profile_id IS NULL AND p.auto_teacher_id IS NOT NULL)))::int AS matched_count,
    count(*) FILTER (WHERE p.present AND md.action IS DISTINCT FROM 'bind' AND (md.profile_id IS NOT NULL OR p.auto_teacher_id IS NULL))::int AS unmatched_count
FROM core.teacher_homepage_profiles p
LEFT JOIN core.teacher_homepage_match_decisions md ON md.school_id = p.school_id AND md.profile_id = p.id
WHERE p.school_id = sqlc.arg(school_id)::text::uuid
  AND (sqlc.arg(site_id)::text = '' OR p.site_id = nullif(sqlc.arg(site_id)::text, '')::uuid);

-- name: ListActiveTeachersByIDs :many
SELECT id::text AS id FROM core.teachers
WHERE school_id = sqlc.arg(school_id)::text::uuid
  AND id = ANY(sqlc.arg(ids)::text[]::uuid[])
  AND status = 'active';

-- name: SetImportedHomepagePortrait :execrows
UPDATE core.teacher_homepage_profiles
SET photo_asset_id=sqlc.arg(asset_id)::text::uuid,photo_width=sqlc.arg(width)::int,photo_height=sqlc.arg(height)::int
WHERE id=sqlc.arg(profile_id)::text::uuid AND school_id=sqlc.arg(school_id)::text::uuid;
