-- name: WikiDelegationTarget :one
SELECT id::text, username, display_name,
 (status='active' AND (closure_effective_at IS NULL OR closure_effective_at > clock_timestamp()))::boolean AS active
FROM identity.users WHERE username=sqlc.arg(username)::text;

-- name: WikiDelegationSections :many
SELECT jsonb_build_object('id',w.id,'slug',w.slug,'names',w.names,'nav_group',w.nav_group,'sort_order',w.sort_order)::jsonb
FROM core.wiki_sections w JOIN core.schools s ON s.id=w.school_id
WHERE s.slug=sqlc.arg(school) AND s.status='active' AND w.status='active'
 AND (sqlc.arg(campus)::text='' OR EXISTS (SELECT FROM core.campuses c
      WHERE c.school_id=s.id AND c.slug=sqlc.arg(campus) AND c.status='active'))
 AND (cardinality(sqlc.arg(sections)::text[])=0 OR w.id=ANY(sqlc.arg(sections)::text[]::uuid[]))
ORDER BY w.id;

-- name: LockWikiDelegationSections :exec
SELECT w.id FROM core.wiki_sections w JOIN core.schools s ON s.id=w.school_id
WHERE s.slug=sqlc.arg(school) AND w.id=ANY(sqlc.arg(sections)::text[]::uuid[])
ORDER BY w.id FOR SHARE OF w;

-- name: WikiDelegations :many
SELECT b.id::text AS id, b.user_id::text AS user_id, u.username, u.display_name, r.code AS role_code, b.campus,
 w.id::text AS section_id, w.slug AS section_slug, w.names AS section_names
FROM platform.role_bindings b
JOIN platform.roles r ON r.id=b.role_id AND NOT r.is_system
JOIN identity.users u ON u.id=b.user_id
JOIN core.schools s ON s.slug=b.school
JOIN core.wiki_sections w ON w.school_id=s.id AND b.group_id='wiki.'||w.id::text
WHERE b.school=sqlc.arg(school) AND b.module='wiki' AND b.group_id LIKE 'wiki.%'
 AND r.code=ANY(sqlc.arg(codes)::text[])
 AND ('*'=ANY(sqlc.arg(campuses)::text[]) OR b.campus=ANY(sqlc.arg(campuses)::text[]))
 AND (sqlc.arg(uid)::text='' OR b.user_id=nullif(sqlc.arg(uid),'')::uuid)
 AND (sqlc.arg(section)::text='' OR w.id=nullif(sqlc.arg(section),'')::uuid)
ORDER BY b.id;

-- name: DeleteWikiDelegation :one
-- role_bindings deliberately has no UPDATE privilege. DELETE acquires the row
-- lock and returns the exact scope for a second authorization before commit.
DELETE FROM platform.role_bindings b
USING core.schools s, core.wiki_sections w
WHERE b.id=sqlc.arg(id)::text::uuid AND b.school=sqlc.arg(school) AND b.module='wiki'
 AND b.role_id=sqlc.arg(role_id)::text::uuid AND b.user_id=sqlc.arg(uid)::text::uuid
 AND b.campus=sqlc.arg(campus) AND b.group_id=sqlc.arg(group_id)
 AND s.slug=b.school AND w.school_id=s.id AND b.group_id='wiki.'||w.id::text
RETURNING b.id::text AS id, b.user_id::text AS user_id, b.school, b.campus, b.module, b.group_id;
