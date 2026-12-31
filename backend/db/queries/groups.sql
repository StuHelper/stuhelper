-- name: LockGroupSchool :one
SELECT s.id::text AS school_id, coalesce(c.id::text, '')::text AS campus_id
FROM core.schools s
LEFT JOIN core.campuses c ON c.school_id = s.id AND c.id = nullif(sqlc.arg(campus)::text, '')::uuid AND c.status = 'active'
WHERE s.slug = sqlc.arg(school)::text AND s.status = 'active'
  AND (sqlc.arg(campus)::text = '' OR c.id IS NOT NULL)
FOR SHARE OF s;

-- name: GroupSchoolByID :one
SELECT s.slug
FROM core.groups g
JOIN core.schools s ON s.id = g.school_id
WHERE g.id = sqlc.arg(id)::text::uuid;

-- name: GroupSchoolByCode :one
SELECT s.slug
FROM core.groups g
JOIN core.schools s ON s.id = g.school_id
WHERE g.short_code = sqlc.arg(code)::text;

-- name: GroupSchoolByInviteHash :one
SELECT s.slug AS school, g.id::text AS group_id
FROM core.group_invites i
JOIN core.groups g ON g.id = i.group_id
JOIN core.schools s ON s.id = g.school_id
WHERE i.code_hash = sqlc.arg(code_hash)::bytea;

-- name: GetGroupAccessInfo :one
SELECT
    g.id::text AS id,
    s.slug AS school,
    (s.status = 'active')::boolean AS school_active,
    g.owner_id::text AS owner_id,
    g.state,
    g.visibility
FROM core.groups g
JOIN core.schools s ON s.id = g.school_id
WHERE g.id = sqlc.arg(id)::text::uuid;

-- name: LockGroup :one
SELECT
    g.id::text AS id,
    g.short_code,
    g.school_id::text AS school_id,
    coalesce(g.campus_id::text, '')::text AS campus_id,
    s.slug AS school,
    coalesce(c.slug, '')::text AS campus,
    (s.status = 'active')::boolean AS school_active,
    g.creator_id::text AS creator_id,
    g.owner_id::text AS owner_id,
    g.kind,
    g.name,
    g.description,
    g.tags,
    g.join_mode,
    g.visibility,
    g.member_limit,
    g.member_count,
    g.state,
    g.pre_moderation_state,
    g.decision_reason,
    g.revision,
    g.created_at,
    g.updated_at
FROM core.groups g
JOIN core.schools s ON s.id = g.school_id
LEFT JOIN core.campuses c ON c.id = g.campus_id
WHERE g.id = sqlc.arg(id)::text::uuid
FOR UPDATE OF g;

-- name: LockGroups :exec
SELECT id FROM core.groups WHERE id = ANY(sqlc.arg(ids)::text[]::uuid[]) ORDER BY id FOR UPDATE;

-- name: CountUserOwnedGroups :one
SELECT count(*)
FROM core.groups g
JOIN core.group_members gm ON gm.group_id = g.id AND gm.user_id = g.owner_id AND gm.status = 'active' AND gm.role = 'owner'
WHERE g.owner_id = sqlc.arg(uid)::text::uuid AND g.state IN ('pending','published','hidden');

-- name: CreateGroup :one
INSERT INTO core.groups (
    short_code, school_id, campus_id, creator_id, owner_id, kind, name, description, tags,
    join_mode, visibility, member_limit, member_count, state
) VALUES (
    sqlc.arg(code)::text,
    sqlc.arg(school_id)::text::uuid,
    nullif(sqlc.arg(campus_id)::text, '')::uuid,
    sqlc.arg(creator_id)::text::uuid,
    sqlc.arg(creator_id)::text::uuid,
    sqlc.arg(kind)::text,
    sqlc.arg(name)::text,
    sqlc.arg(description)::text,
    sqlc.arg(tags)::text[],
    sqlc.arg(join_mode)::text,
    sqlc.arg(visibility)::text,
    sqlc.arg(member_limit)::int,
    1,
    sqlc.arg(state)::text
)
RETURNING id::text AS id, short_code, state, revision, created_at, updated_at;

-- name: UpdateGroup :one
UPDATE core.groups
SET
    name = sqlc.arg(name)::text,
    description = sqlc.arg(description)::text,
    tags = sqlc.arg(tags)::text[],
    kind = sqlc.arg(kind)::text,
    join_mode = sqlc.arg(join_mode)::text,
    visibility = sqlc.arg(visibility)::text,
    member_limit = sqlc.arg(member_limit)::int,
    state = sqlc.arg(state)::text,
    revision = revision + 1,
    updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid AND revision = sqlc.arg(expected)::int
RETURNING state, revision, updated_at;

-- name: SetGroupOwner :exec
UPDATE core.groups
SET owner_id = sqlc.arg(owner_id)::text::uuid, decision_reason = '', updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid;

-- name: TransitionGroupState :one
UPDATE core.groups
SET
    pre_moderation_state = CASE
        WHEN sqlc.arg(state)::text IN ('hidden', 'removed') AND state IN ('published', 'archived') THEN state
        WHEN sqlc.arg(state)::text IN ('published', 'archived') THEN ''
        ELSE pre_moderation_state
    END,
    state = sqlc.arg(state)::text,
    decision_reason = sqlc.arg(decision_reason)::text,
    revision = revision + 1,
    updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid
RETURNING state, revision, updated_at;

-- name: AdjustGroupMemberCount :exec
UPDATE core.groups
SET member_count = greatest(0, member_count + sqlc.arg(delta)::int), updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid;

-- name: BrowseSchoolGroups :many
SELECT
    vg.id::text AS id,
    vg.short_code,
    vg.school_slug AS school,
    vg.campus_slug AS campus,
    vg.kind,
    vg.name,
    vg.description,
    vg.tags,
    vg.join_mode,
    vg.visibility,
    vg.member_limit,
    vg.member_count,
    vg.state,
    vg.revision,
    vg.created_at,
    vg.updated_at,
    coalesce(gm.role, '')::text AS my_role,
    coalesce(jr.state, '')::text AS my_request_state
FROM core.visible_groups vg
LEFT JOIN core.group_members gm ON gm.group_id = vg.id AND gm.user_id = sqlc.arg(viewer)::text::uuid AND gm.status = 'active'
LEFT JOIN core.group_join_requests jr ON jr.group_id = vg.id AND jr.applicant_id = sqlc.arg(viewer)::text::uuid AND jr.state = 'pending'
WHERE vg.school_slug = sqlc.arg(school)::text
  AND (sqlc.arg(campus)::text = '' OR vg.campus_slug = sqlc.arg(campus)::text)
  AND (sqlc.arg(kind)::text = '' OR vg.kind = sqlc.arg(kind)::text)
  AND (
      sqlc.arg(query)::text = ''
      OR (core.search_tokens(ARRAY[vg.short_code, vg.name, vg.description] || vg.tags) @> core.search_query_tokens(sqlc.arg(words)::text[])
          AND NOT EXISTS (
              SELECT FROM unnest(sqlc.arg(words)::text[]) AS term
              WHERE strpos(lower(core.join_text(ARRAY[vg.short_code, vg.name, vg.description] || vg.tags)), lower(term)) = 0
          ))
      OR (length(sqlc.arg(query)::text) >= 3 AND sqlc.arg(query)::text OPERATOR(extensions.<%) core.join_text(ARRAY[vg.short_code, vg.name, vg.description] || vg.tags))
      OR vg.search_tsv @@ plainto_tsquery('simple', sqlc.arg(query)::text)
  )
  AND (
      sqlc.arg(last_id)::text = ''
      OR (vg.updated_at, vg.id) < (sqlc.arg(last_time)::timestamptz, sqlc.arg(last_id)::text::uuid)
  )
ORDER BY vg.updated_at DESC, vg.id DESC
LIMIT sqlc.arg(page_size)::int;

-- name: ListMyGroups :many
SELECT
    g.id::text AS id,
    g.short_code,
    s.slug AS school,
    coalesce(c.slug, '')::text AS campus,
    g.kind,
    g.name,
    g.description,
    g.tags,
    g.join_mode,
    g.visibility,
    g.member_limit,
    g.member_count,
    g.state,
    CASE WHEN g.owner_id = sqlc.arg(viewer)::text::uuid AND gm.role = 'owner' THEN g.decision_reason ELSE '' END::text AS decision_reason,
    g.revision,
    g.created_at,
    g.updated_at,
    gm.role AS my_role,
    (g.owner_id = sqlc.arg(viewer)::text::uuid AND gm.role = 'owner')::boolean AS mine,
    gm.updated_at AS sort_time
FROM core.groups g
JOIN core.schools s ON s.id = g.school_id AND s.status = 'active'
LEFT JOIN core.campuses c ON c.id = g.campus_id AND c.status = 'active'
JOIN core.group_members gm ON gm.group_id = g.id AND gm.user_id = sqlc.arg(viewer)::text::uuid AND gm.status = 'active'
WHERE (sqlc.arg(school)::text = '' OR s.slug = sqlc.arg(school)::text)
  AND (
      g.state IN ('published','archived')
      OR (g.owner_id = sqlc.arg(viewer)::text::uuid AND gm.role = 'owner' AND g.state IN ('pending','hidden','removed'))
  )
  AND (
      sqlc.arg(last_id)::text = ''
      OR (gm.updated_at, g.id) < (sqlc.arg(last_time)::timestamptz, sqlc.arg(last_id)::text::uuid)
  )
ORDER BY gm.updated_at DESC, g.id DESC
LIMIT sqlc.arg(page_size)::int;

-- name: GetGroupByCode :one
SELECT
    g.id::text AS id,
    g.short_code,
    s.slug AS school,
    coalesce(c.slug, '')::text AS campus,
    g.kind,
    g.name,
    g.description,
    g.tags,
    g.join_mode,
    g.visibility,
    g.member_limit,
    g.member_count,
    g.state,
    CASE WHEN g.owner_id = sqlc.arg(viewer)::text::uuid AND coalesce(gm.role, '') = 'owner' THEN g.decision_reason ELSE '' END::text AS decision_reason,
    g.revision,
    g.created_at,
    g.updated_at,
    coalesce(gm.role, '')::text AS my_role,
    (g.owner_id = sqlc.arg(viewer)::text::uuid AND coalesce(gm.role, '') = 'owner')::boolean AS mine,
    coalesce(jr.state, '')::text AS my_request_state
FROM core.groups g
JOIN core.schools s ON s.id = g.school_id AND s.status = 'active'
LEFT JOIN core.campuses c ON c.id = g.campus_id AND c.status = 'active'
LEFT JOIN core.group_members gm ON gm.group_id = g.id AND gm.user_id = sqlc.arg(viewer)::text::uuid AND gm.status = 'active'
LEFT JOIN core.group_join_requests jr ON jr.group_id = g.id AND jr.applicant_id = sqlc.arg(viewer)::text::uuid AND jr.state = 'pending'
WHERE g.short_code = sqlc.arg(code)::text
  AND (
      (g.state = 'published' AND g.visibility = 'school')
      OR (gm.user_id IS NOT NULL AND g.state IN ('published','archived'))
      OR (g.owner_id = sqlc.arg(viewer)::text::uuid AND coalesce(gm.role, '') = 'owner')
  );

-- name: ListAdminGroups :many
SELECT
    g.id::text AS id,
    g.short_code,
    s.slug AS school,
    coalesce(c.slug, '')::text AS campus,
    g.kind,
    g.name,
    g.description,
    g.tags,
    g.join_mode,
    g.visibility,
    g.member_limit,
    g.member_count,
    g.state,
    g.revision,
    g.created_at,
    g.updated_at
FROM core.groups g
JOIN core.schools s ON s.id = g.school_id
LEFT JOIN core.campuses c ON c.id = g.campus_id
WHERE (sqlc.arg(school)::text = '' OR s.slug = sqlc.arg(school)::text)
  AND (sqlc.arg(campus)::text = '' OR coalesce(c.slug, '') = sqlc.arg(campus)::text)
  AND (sqlc.arg(group_id)::text = '' OR g.id::text = sqlc.arg(group_id)::text)
  AND (sqlc.arg(state)::text = '' OR g.state = sqlc.arg(state)::text)
  AND (
      sqlc.arg(query)::text = ''
      OR g.short_code = sqlc.arg(query)::text
      OR strpos(lower(g.name || ' ' || g.description), lower(sqlc.arg(query)::text)) > 0
  )
  AND EXISTS (
      SELECT 1
      FROM jsonb_to_recordset(sqlc.arg(grant_scopes)::jsonb) AS gr(school text, campus text, group_id text)
      WHERE (gr.school = '*' OR gr.school = s.slug)
        AND (gr.campus = '*' OR (c.slug IS NOT NULL AND gr.campus = c.slug))
        AND (gr.group_id = '*' OR gr.group_id = g.id::text)
  )
  AND (
      sqlc.arg(last_id)::text = ''
      OR (g.updated_at, g.id) < (sqlc.arg(last_time)::timestamptz, sqlc.arg(last_id)::text::uuid)
  )
ORDER BY g.updated_at DESC, g.id DESC
LIMIT sqlc.arg(page_size)::int;

-- name: GetAdminGroup :one
SELECT
    g.id::text AS id,
    g.short_code,
    s.slug AS school,
    coalesce(c.slug, '')::text AS campus,
    g.kind,
    g.name,
    g.description,
    g.tags,
    g.join_mode,
    g.visibility,
    g.member_limit,
    g.member_count,
    g.state,
    g.decision_reason,
    g.revision,
    g.created_at,
    g.updated_at
FROM core.groups g
JOIN core.schools s ON s.id = g.school_id
LEFT JOIN core.campuses c ON c.id = g.campus_id
WHERE g.id = sqlc.arg(id)::text::uuid;

-- name: PreviewGroup :one
SELECT
    g.name,
    g.description,
    g.state,
    g.short_code,
    g.kind,
    g.join_mode,
    g.visibility,
    core.join_text(g.tags) AS tags
FROM core.groups g
JOIN core.schools s ON s.id = g.school_id
LEFT JOIN core.campuses c ON c.id = g.campus_id
WHERE g.id = sqlc.arg(id)::text::uuid
  AND (sqlc.arg(school)::text = '' OR s.slug = sqlc.arg(school)::text)
  AND (sqlc.arg(campus)::text = '' OR coalesce(c.slug, '') = sqlc.arg(campus)::text);

-- name: UpsertGroupMember :exec
INSERT INTO core.group_members (group_id, user_id, role, status, joined_at, updated_at)
VALUES (sqlc.arg(group_id)::text::uuid, sqlc.arg(user_id)::text::uuid, sqlc.arg(role)::text, 'active', now(), now())
ON CONFLICT (group_id, user_id) DO UPDATE
SET role = excluded.role, status = 'active', joined_at = CASE WHEN core.group_members.status <> 'active' THEN now() ELSE core.group_members.joined_at END, updated_at = now();

-- name: GetGroupMember :one
SELECT gm.role, gm.status, gm.joined_at, gm.updated_at,
    (u.status = 'active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now()))::boolean AS user_active,
    (u.status <> 'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now()))::boolean AS user_enabled
FROM core.group_members gm
JOIN identity.users u ON u.id = gm.user_id
WHERE gm.group_id = sqlc.arg(group_id)::text::uuid AND gm.user_id = sqlc.arg(user_id)::text::uuid;

-- name: ListGroupMembers :many
SELECT
    gm.user_id::text AS user_id,
    CASE WHEN u.status = 'active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now())
         THEN u.username ELSE '' END::text AS username,
    CASE WHEN u.status = 'active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now())
         THEN u.display_name ELSE '' END::text AS display_name,
    CASE WHEN u.status = 'active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now())
          AND coalesce(u.privacy_settings->>'show_avatar', 'true') = 'true'
         THEN CASE WHEN u.avatar_asset_id IS NOT NULL THEN '/api/v1/users/' || u.username || '/avatar' ELSE u.avatar_url END
         ELSE '' END::text AS avatar_url,
    gm.role,
    gm.joined_at
FROM core.group_members gm
JOIN identity.users u ON u.id = gm.user_id
WHERE gm.group_id = sqlc.arg(group_id)::text::uuid
  AND gm.status = 'active'
  AND (
      sqlc.arg(last_uid)::text = ''
      OR (gm.joined_at, gm.user_id) > (sqlc.arg(last_joined)::timestamptz, sqlc.arg(last_uid)::text::uuid)
  )
ORDER BY gm.joined_at ASC, gm.user_id ASC
LIMIT sqlc.arg(page_size)::int;

-- name: ListGroupManagers :many
SELECT user_id::text AS user_id
FROM core.group_members
WHERE group_id = sqlc.arg(group_id)::text::uuid
  AND status = 'active'
  AND role IN ('owner','admin')
ORDER BY joined_at ASC, user_id ASC;

-- name: CountGroupOwners :one
SELECT count(*) FROM core.group_members
WHERE group_id = sqlc.arg(group_id)::text::uuid AND status = 'active' AND role = 'owner';

-- name: UpdateGroupMemberRole :execrows
UPDATE core.group_members
SET role = sqlc.arg(role)::text, updated_at = now()
WHERE group_id = sqlc.arg(group_id)::text::uuid
  AND user_id = sqlc.arg(user_id)::text::uuid
  AND status = 'active';

-- name: RemoveGroupMember :execrows
UPDATE core.group_members
SET status = sqlc.arg(status)::text, updated_at = now()
WHERE group_id = sqlc.arg(group_id)::text::uuid
  AND user_id = sqlc.arg(user_id)::text::uuid
  AND status = 'active';

-- name: NextGroupOwnerCandidate :one
SELECT gm.user_id::text AS user_id
FROM core.group_members gm
JOIN identity.users u ON u.id = gm.user_id AND u.status = 'active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now())
WHERE gm.group_id = sqlc.arg(group_id)::text::uuid
  AND gm.status = 'active'
  AND gm.user_id <> sqlc.arg(exclude_uid)::text::uuid
ORDER BY CASE gm.role WHEN 'admin' THEN 0 ELSE 1 END, gm.joined_at ASC, gm.user_id ASC
LIMIT 1;

-- name: CreateGroupJoinRequest :one
INSERT INTO core.group_join_requests (group_id, applicant_id, message, state)
VALUES (sqlc.arg(group_id)::text::uuid, sqlc.arg(applicant_id)::text::uuid, sqlc.arg(message)::text, 'pending')
ON CONFLICT (group_id, applicant_id) WHERE state = 'pending' DO UPDATE
SET message = excluded.message, updated_at = now()
RETURNING id::text AS id, state, created_at, updated_at;

-- name: ListGroupJoinRequests :many
SELECT
    jr.id::text AS id,
    jr.applicant_id::text AS applicant_id,
    CASE WHEN u.status = 'active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now())
         THEN u.username ELSE '' END::text AS username,
    CASE WHEN u.status = 'active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now())
         THEN u.display_name ELSE '' END::text AS display_name,
    CASE WHEN u.status = 'active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now())
          AND coalesce(u.privacy_settings->>'show_avatar', 'true') = 'true'
         THEN CASE WHEN u.avatar_asset_id IS NOT NULL THEN '/api/v1/users/' || u.username || '/avatar' ELSE u.avatar_url END
         ELSE '' END::text AS avatar_url,
    jr.message,
    jr.state,
    jr.review_note,
    jr.created_at,
    jr.updated_at
FROM core.group_join_requests jr
JOIN identity.users u ON u.id = jr.applicant_id
WHERE jr.group_id = sqlc.arg(group_id)::text::uuid
  AND (sqlc.arg(state)::text = '' OR jr.state = sqlc.arg(state)::text)
  AND (
      sqlc.arg(last_id)::text = ''
      OR (jr.created_at, jr.id) < (sqlc.arg(last_time)::timestamptz, sqlc.arg(last_id)::text::uuid)
  )
ORDER BY jr.created_at DESC, jr.id DESC
LIMIT sqlc.arg(page_size)::int;

-- name: LockGroupJoinRequest :one
SELECT
    jr.id::text AS id,
    jr.group_id::text AS group_id,
    jr.applicant_id::text AS applicant_id,
    jr.state,
    (u.status = 'active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now()))::boolean AS applicant_active
FROM core.group_join_requests jr
JOIN identity.users u ON u.id = jr.applicant_id
WHERE jr.id = sqlc.arg(id)::text::uuid AND jr.group_id = sqlc.arg(group_id)::text::uuid
FOR UPDATE OF jr;

-- name: DecideGroupJoinRequest :one
UPDATE core.group_join_requests
SET state = sqlc.arg(state)::text, reviewer_id = sqlc.arg(reviewer_id)::text::uuid, review_note = sqlc.arg(review_note)::text, updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid AND state = 'pending'
RETURNING id::text AS id, applicant_id::text AS applicant_id, state, review_note, updated_at;

-- name: CancelPendingGroupRequest :exec
UPDATE core.group_join_requests
SET state = 'canceled', updated_at = now()
WHERE group_id = sqlc.arg(group_id)::text::uuid AND applicant_id = sqlc.arg(applicant_id)::text::uuid AND state = 'pending';

-- name: CancelAllPendingGroupRequests :exec
UPDATE core.group_join_requests
SET state = 'canceled', updated_at = now()
WHERE group_id = sqlc.arg(group_id)::text::uuid AND state = 'pending';

-- name: CountActiveGroupInvites :one
SELECT count(*) FROM core.group_invites
WHERE group_id = sqlc.arg(group_id)::text::uuid AND revoked_at IS NULL AND expires_at > now() AND used_count < max_uses;

-- name: CreateGroupInvite :one
INSERT INTO core.group_invites (group_id, created_by, code_prefix, code_hash, max_uses, expires_at)
VALUES (
    sqlc.arg(group_id)::text::uuid,
    sqlc.arg(created_by)::text::uuid,
    sqlc.arg(code_prefix)::text,
    sqlc.arg(code_hash)::bytea,
    sqlc.arg(max_uses)::int,
    sqlc.arg(expires_at)::timestamptz
)
RETURNING id::text AS id, code_prefix, max_uses, used_count, expires_at, created_at;

-- name: ListGroupInvites :many
-- Freeze the active-first ranking for the entire cursor traversal. Clients
-- still receive the real expiry and revocation times.
WITH ranked AS (
 SELECT i.*, anchor.as_of,
  (i.revoked_at IS NULL AND i.expires_at > anchor.as_of AND i.used_count < i.max_uses)::boolean AS is_active
 FROM core.group_invites i
 CROSS JOIN (SELECT coalesce(sqlc.narg(as_of)::timestamptz,statement_timestamp())::timestamptz AS as_of) anchor
 WHERE i.group_id=sqlc.arg(group_id)::text::uuid
)
SELECT id::text AS id,code_prefix,max_uses,used_count,expires_at,revoked_at,created_at,is_active,as_of
FROM ranked
WHERE sqlc.arg(last_id)::text='' OR (is_active,created_at,id)
 < (sqlc.arg(last_active)::boolean,sqlc.arg(last_time)::timestamptz,nullif(sqlc.arg(last_id)::text,'')::uuid)
ORDER BY is_active DESC,created_at DESC,id DESC
LIMIT sqlc.arg(page_size)::int;

-- name: LockGroupInviteByHash :one
SELECT id::text AS id, group_id::text AS group_id, max_uses, used_count, expires_at, revoked_at
FROM core.group_invites
WHERE code_hash = sqlc.arg(code_hash)::bytea
FOR UPDATE;

-- name: IncrementGroupInviteUse :execrows
UPDATE core.group_invites
SET used_count = used_count + 1
WHERE id = sqlc.arg(id)::text::uuid AND revoked_at IS NULL AND expires_at > now() AND used_count < max_uses;

-- name: RevokeGroupInvite :execrows
UPDATE core.group_invites
SET revoked_at = now()
WHERE id = sqlc.arg(id)::text::uuid AND group_id = sqlc.arg(group_id)::text::uuid AND revoked_at IS NULL;

-- name: ExpireGroupInvites :execrows
DELETE FROM core.group_invites i WHERE i.ctid = ANY(ARRAY(
    SELECT ctid FROM core.group_invites
    WHERE (expires_at < now() - interval '7 days')
       OR (revoked_at IS NOT NULL AND revoked_at < now() - interval '7 days')
    ORDER BY created_at LIMIT 200 FOR UPDATE SKIP LOCKED
));

-- name: ListGroupAnnouncements :many
SELECT
    a.id::text AS id,
    a.author_id::text AS author_id,
    CASE WHEN u.status = 'active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now())
         THEN u.username ELSE '' END::text AS author_username,
    CASE WHEN u.status = 'active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now())
         THEN u.display_name ELSE '' END::text AS author_display_name,
    a.title,
    a.body,
    a.pinned,
    a.revision,
    a.created_at,
    a.updated_at
FROM core.group_announcements a
JOIN identity.users u ON u.id = a.author_id
WHERE a.group_id = sqlc.arg(group_id)::text::uuid
  AND a.deleted_at IS NULL
  AND (
      sqlc.arg(last_id)::text = ''
      OR (a.pinned, a.created_at, a.id) < (sqlc.arg(last_pinned)::boolean, sqlc.arg(last_time)::timestamptz, sqlc.arg(last_id)::text::uuid)
  )
ORDER BY a.pinned DESC, a.created_at DESC, a.id DESC
LIMIT sqlc.arg(page_size)::int;

-- name: CreateGroupAnnouncement :one
INSERT INTO core.group_announcements (group_id, author_id, title, body, pinned)
VALUES (
    sqlc.arg(group_id)::text::uuid,
    sqlc.arg(author_id)::text::uuid,
    sqlc.arg(title)::text,
    sqlc.arg(body)::text,
    sqlc.arg(pinned)::boolean
)
RETURNING id::text AS id, title, body, pinned, revision, created_at, updated_at;

-- name: DeleteGroupAnnouncement :execrows
UPDATE core.group_announcements
SET deleted_at = now(), revision = revision + 1, updated_at = now()
WHERE id = sqlc.arg(id)::text::uuid AND group_id = sqlc.arg(group_id)::text::uuid AND deleted_at IS NULL;

-- name: ListActiveGroupMemberIDs :many
SELECT user_id::text AS user_id
FROM core.group_members
WHERE group_id = sqlc.arg(group_id)::text::uuid AND status = 'active'
ORDER BY joined_at ASC, user_id ASC
LIMIT 2000;

-- name: SyncGroupTasks :exec
UPDATE platform.moderation_tasks
SET target_revision = sqlc.arg(revision)::int,
    search_text = sqlc.arg(search_text)::text,
    revision = revision + 1,
    updated_at = now()
WHERE module = 'groups' AND target_id = sqlc.arg(target_id)::text::uuid
  AND state IN ('waiting','claimed');

-- name: FailGroupTasks :exec
UPDATE platform.moderation_tasks
SET state = 'failed', revision = revision + 1, updated_at = now()
WHERE module = 'groups' AND target_id = sqlc.arg(target_id)::text::uuid
  AND state IN ('waiting','claimed')
  AND (sqlc.arg(except_id)::text = '' OR id <> sqlc.arg(except_id)::text::uuid);

-- name: LockUserGroupsForClosure :many
SELECT g.id::text AS id
FROM core.groups g
WHERE g.owner_id = sqlc.arg(uid)::text::uuid
   OR EXISTS (
       SELECT 1 FROM core.group_members gm
       WHERE gm.group_id = g.id AND gm.user_id = sqlc.arg(uid)::text::uuid AND gm.status = 'active'
   )
ORDER BY g.id ASC
FOR UPDATE OF g;

-- name: GetGroupClosureState :one
SELECT
    g.id::text AS id,
    g.state,
    g.owner_id::text AS owner_id,
    g.short_code,
    g.name,
    g.description,
    coalesce(gm.role, '')::text AS member_role
FROM core.groups g
LEFT JOIN core.group_members gm ON gm.group_id = g.id AND gm.user_id = sqlc.arg(uid)::text::uuid AND gm.status = 'active'
WHERE g.id = sqlc.arg(group_id)::text::uuid;

-- name: CancelUserGroupJoinRequests :exec
UPDATE core.group_join_requests
SET state = 'canceled', updated_at = now()
WHERE applicant_id = sqlc.arg(uid)::text::uuid AND state = 'pending';

-- name: RevokeUserGroupInvites :exec
UPDATE core.group_invites
SET revoked_at = now()
WHERE created_by = sqlc.arg(uid)::text::uuid AND revoked_at IS NULL;

-- name: CloseGroupTasksForUser :exec
UPDATE platform.moderation_tasks
SET state = 'failed', revision = revision + 1, updated_at = now()
WHERE module = 'groups' AND state IN ('waiting','claimed')
  AND target_id IN (SELECT id FROM core.groups WHERE owner_id = sqlc.arg(uid)::text::uuid AND state IN ('pending','removed'));

-- name: SeedGroups :exec
INSERT INTO core.groups (id, short_code, school_id, campus_id, creator_id, owner_id, kind, name, description, tags, join_mode, visibility, member_limit, member_count, state)
SELECT
    '01944000-0000-7000-8000-00000000a101'::uuid,
    '8511111111',
    s.id,
    c.id,
    u.id,
    u.id,
    'study',
    'Algorithms Study Circle',
    'Weekly problem solving and exam review group.',
    ARRAY['algorithms','cs'],
    'open',
    'school',
    200,
    2,
    'published'
FROM core.schools s
LEFT JOIN core.campuses c ON c.school_id = s.id AND c.slug = 'main'
JOIN identity.users u ON u.username = 'admin'
WHERE s.slug = 'east'
ON CONFLICT (short_code) DO NOTHING;

-- name: SeedGroupMembers :exec
INSERT INTO core.group_members (group_id, user_id, role, status)
SELECT g.id, u.id, CASE u.username WHEN 'admin' THEN 'owner' ELSE 'member' END, 'active'
FROM core.groups g
JOIN identity.users u ON u.username IN ('admin','member')
WHERE g.short_code = '8511111111'
ON CONFLICT (group_id, user_id) DO NOTHING;

-- name: SeedGroupAnnouncements :exec
INSERT INTO core.group_announcements (id, group_id, author_id, title, body, pinned)
SELECT '01944000-0000-7000-8000-00000000a201'::uuid, g.id, u.id, 'Welcome to Algorithms Study Circle', 'Meet every Thursday evening in the library study room.', true
FROM core.groups g
JOIN identity.users u ON u.username = 'admin'
WHERE g.short_code = '8511111111'
ON CONFLICT (id) DO NOTHING;
