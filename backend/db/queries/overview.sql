-- name: CoreOverviewModerationStats :many
SELECT
    t.module,
    count(*)::bigint AS waiting_count,
    min(t.created_at)::timestamptz AS oldest_pending_at
FROM platform.moderation_tasks t
LEFT JOIN core.schools s ON s.id = t.school_id
LEFT JOIN core.campuses c ON c.id = t.campus_id
WHERE t.state = 'waiting'
  AND (sqlc.arg(school)::text = '' OR s.slug = sqlc.arg(school)::text)
  AND EXISTS (
    SELECT FROM platform.role_bindings b
    JOIN platform.role_permissions rp ON rp.role_id = b.role_id
    JOIN identity.users u ON u.id = b.user_id AND u.status = 'active'
      AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now())
    WHERE b.user_id = sqlc.arg(actor_id)::text::uuid AND rp.permission = 'moderation.decide'
      AND (b.module = '*' OR b.module = t.module)
      AND (b.school = '*' OR b.school = s.slug)
      AND (b.campus = '*' OR b.campus = c.slug)
      AND (b.group_id = '*' OR b.group_id = t.group_id)
  )
GROUP BY t.module
ORDER BY t.module ASC;

-- name: CoreOverviewGlobalCounts :one
SELECT
    (SELECT count(*)::bigint FROM identity.users WHERE status = 'closing' AND (closure_effective_at > now() OR closure_blocked_reason <> '')) AS closing_accounts,
    (SELECT min(closure_requested_at)::timestamptz FROM identity.users WHERE status = 'closing' AND (closure_effective_at > now() OR closure_blocked_reason <> '')) AS oldest_closing_at,
    (SELECT count(*)::bigint FROM platform.feedback_tickets WHERE state IN ('new','processing')) AS open_feedback_tickets,
    (SELECT min(received_at)::timestamptz FROM platform.feedback_tickets WHERE state IN ('new','processing')) AS oldest_feedback_at,
    (SELECT count(*)::bigint FROM platform.oauth_apps WHERE state = 'pending') AS pending_oauth_apps,
    (SELECT min(created_at)::timestamptz FROM platform.oauth_apps WHERE state = 'pending') AS oldest_oauth_app_at,
    (SELECT count(*)::bigint FROM platform.oauth_deletion_notices WHERE acknowledgement = 'pending' AND created_at <= now() - interval '7 days') AS overdue_oauth_notices,
    (SELECT min(created_at)::timestamptz FROM platform.oauth_deletion_notices WHERE acknowledgement = 'pending' AND created_at <= now() - interval '7 days') AS oldest_overdue_notice_at;

-- name: ReadAccountCoreSummary :one
SELECT
    u.id::text AS user_id,
    u.username,
    u.display_name,
    u.status,
    u.preferred_school,
    u.created_at,
    u.closure_effective_at,
    (SELECT count(*)::bigint FROM core.reviews r WHERE r.author_id = u.id AND r.state <> 'withdrawn') AS review_count,
    (SELECT count(*)::bigint FROM core.resources r WHERE r.uploader_id = u.id AND r.state NOT IN ('withdrawn','removed')) AS resource_count,
    (SELECT count(*)::bigint FROM core.community_posts p WHERE p.author_id = u.id AND p.state <> 'withdrawn') AS post_count,
    (SELECT count(*)::bigint FROM core.community_comments c WHERE c.author_id = u.id AND c.state <> 'withdrawn') AS comment_count,
    (SELECT count(*)::bigint FROM core.group_members gm WHERE gm.user_id = u.id AND gm.status = 'active') AS group_count,
    (SELECT count(*)::bigint FROM core.favorite_items fi WHERE fi.owner_id = u.id) AS favorite_count,
    (SELECT count(*)::bigint FROM identity.sessions s WHERE s.user_id = u.id AND s.revoked_at IS NULL  AND grant_id IN (SELECT grant_id FROM identity.session_grants WHERE revoked_at IS NULL AND idle_until>now() AND absolute_until>now()) AND coalesce(s.refresh_expires_at, s.expires_at) > now()) AS active_session_count,
    (SELECT count(*)::bigint FROM platform.oauth_user_grants g WHERE g.user_id = u.id) AS oauth_grant_count,
    (SELECT count(*)::bigint FROM platform.feedback_tickets ft WHERE ft.reporter_id = u.id) AS feedback_ticket_count
FROM identity.users u
WHERE u.id = sqlc.arg(uid)::text::uuid;
