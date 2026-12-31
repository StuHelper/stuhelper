-- name: LockNotificationOwner :one
SELECT status, closure_effective_at, now()::timestamptz AS checked_at
FROM identity.users WHERE id = sqlc.arg(uid)::text::uuid FOR UPDATE;

-- name: NotificationPreferences :one
SELECT reply_enabled, like_enabled, revision FROM core.notification_preferences WHERE owner_id = sqlc.arg(uid)::text::uuid;

-- name: SaveNotificationPreferences :one
INSERT INTO core.notification_preferences AS p(owner_id, reply_enabled, like_enabled)
VALUES (sqlc.arg(uid)::text::uuid, sqlc.arg(reply_enabled), sqlc.arg(like_enabled))
ON CONFLICT (owner_id) DO UPDATE SET reply_enabled=excluded.reply_enabled, like_enabled=excluded.like_enabled,
    revision=p.revision+1, updated_at=now()
RETURNING reply_enabled, like_enabled, revision;

-- name: NotificationDeliverable :one
SELECT EXISTS (
    SELECT FROM identity.users u
    LEFT JOIN core.notification_preferences p ON p.owner_id = u.id
    WHERE u.id = sqlc.arg(uid)::text::uuid
      AND (u.status = 'active' OR (u.status = 'closing' AND u.closure_effective_at > now()
           AND sqlc.arg(title_key)::text = 'account.closure_requested'))
      AND (sqlc.arg(title_key)::text <> 'interaction.like' OR coalesce(p.like_enabled, true))
      AND (sqlc.arg(title_key)::text <> 'interaction.reply' OR coalesce(p.reply_enabled, true))
      AND (sqlc.arg(dedup_key)::text = '' OR NOT EXISTS (
          SELECT FROM core.notification_dedup d
          WHERE d.owner_id = u.id AND d.dedup_key = sqlc.arg(dedup_key)
      ))
);

-- name: ClaimNotification :one
INSERT INTO core.notification_dedup(owner_id,dedup_key) VALUES (sqlc.arg(uid)::text::uuid,sqlc.arg(dedup_key))
ON CONFLICT DO NOTHING RETURNING dedup_key;

-- Only bump the latest row if the window was recently widened or re-enabled.
-- name: AggregateNotification :execrows
UPDATE core.notifications n SET actor_count=n.actor_count+1, updated_at=greatest(n.updated_at+interval '1 microsecond',statement_timestamp())
WHERE n.id = (
    SELECT x.id FROM core.notifications x
    WHERE x.owner_id=sqlc.arg(uid)::text::uuid AND x.kind='interaction' AND x.read_at IS NULL
      AND x.source_module=sqlc.arg(source_module) AND x.target_kind=sqlc.arg(target_kind) AND x.target_id=sqlc.arg(target)::text::uuid
      AND x.title_key=sqlc.arg(title_key) AND x.updated_at >= statement_timestamp()-make_interval(secs => sqlc.arg(seconds)::int)
    ORDER BY x.updated_at DESC,x.id DESC LIMIT 1 FOR UPDATE
);

-- name: InsertNotification :exec
INSERT INTO core.notifications(owner_id,box,kind,source_module,target_kind,target_id,title_key,reason_code,params,created_at,updated_at)
VALUES (sqlc.arg(uid)::text::uuid,sqlc.arg(box),sqlc.arg(kind),sqlc.arg(source_module),sqlc.arg(target_kind),nullif(sqlc.arg(target)::text,'')::uuid,sqlc.arg(title_key),sqlc.arg(reason_code),sqlc.arg(params),statement_timestamp(),statement_timestamp());

-- name: NotificationUnreadCount :one
SELECT count(*) AS total, count(*) FILTER (WHERE box='interaction') AS interaction,
    count(*) FILTER (WHERE box='review') AS review,
    count(*) FILTER (WHERE box='verification') AS verification,
    count(*) FILTER (WHERE box='system') AS system,
    max(updated_at)::timestamptz AS latest_updated_at
FROM core.notifications
WHERE owner_id=sqlc.arg(uid)::text::uuid AND read_at IS NULL AND updated_at >= statement_timestamp()-make_interval(days => sqlc.arg(unread_days)::int);

-- name: MarkNotificationRead :execrows
UPDATE core.notifications SET read_at=coalesce(read_at,greatest(updated_at,statement_timestamp()))
WHERE owner_id=sqlc.arg(uid)::text::uuid AND id=sqlc.arg(id)::text::uuid
  AND ((read_at IS NULL AND updated_at >= statement_timestamp()-make_interval(days => sqlc.arg(unread_days)::int))
    OR (read_at IS NOT NULL AND read_at >= statement_timestamp()-make_interval(days => sqlc.arg(read_days)::int)));

-- name: MarkAllNotificationsRead :exec
UPDATE core.notifications SET read_at=greatest(updated_at,statement_timestamp())
WHERE owner_id=sqlc.arg(uid)::text::uuid AND (sqlc.arg(box)::text='' OR box=sqlc.arg(box))
  AND read_at IS NULL AND updated_at >= statement_timestamp()-make_interval(days => sqlc.arg(unread_days)::int);

-- name: DeleteNotification :execrows
DELETE FROM core.notifications WHERE owner_id=sqlc.arg(uid)::text::uuid AND id=sqlc.arg(id)::text::uuid;

-- name: DeleteOwnerNotifications :exec
DELETE FROM core.notifications WHERE owner_id=sqlc.arg(uid)::text::uuid;

-- name: DeleteNotificationPreferences :exec
DELETE FROM core.notification_preferences WHERE owner_id=sqlc.arg(uid)::text::uuid;

-- name: OwnerNotificationKeys :many
SELECT * FROM core.notification_dedup WHERE owner_id=sqlc.arg(uid)::text::uuid
ORDER BY owner_id,dedup_key LIMIT 1000;

-- Keep each batch bounded even if the planner would hash-join against the whole table.
-- ctid stays inside one statement and the selected rows are locked before deletion.

-- name: ExpireReadNotifications :execrows
DELETE FROM core.notifications n WHERE n.ctid=ANY(ARRAY(
    SELECT ctid FROM core.notifications
    WHERE read_at IS NOT NULL AND read_at < now()-make_interval(days => sqlc.arg(days)::int)
    ORDER BY read_at LIMIT 1000 FOR UPDATE SKIP LOCKED
));

-- name: ExpireUnreadNotifications :execrows
DELETE FROM core.notifications n WHERE n.ctid=ANY(ARRAY(
    SELECT ctid FROM core.notifications
    WHERE read_at IS NULL AND updated_at < now()-make_interval(days => sqlc.arg(days)::int)
    ORDER BY updated_at LIMIT 1000 FOR UPDATE SKIP LOCKED
));

-- The runtime role cannot lock dedup rows with FOR UPDATE. A DELETE USING
-- join can reorder the keys, so both cleanup paths feed ordered keys to pgx.
-- name: ExpiredNotificationKeys :many
SELECT * FROM (
    SELECT * FROM core.notification_dedup
    WHERE created_at < now()-make_interval(days => sqlc.arg(days)::int)
    ORDER BY created_at LIMIT 1000
) batch ORDER BY owner_id,dedup_key;

-- Check the original timestamp in case a key was reclaimed after selection.
-- name: DeleteNotificationDedup :batchexec
DELETE FROM core.notification_dedup WHERE owner_id=$1 AND dedup_key=$2 AND created_at=$3;

-- name: NotificationReporter :one
SELECT coalesce(reporter_id::text,'')::text AS uid FROM platform.moderation_tasks WHERE id=sqlc.arg(task)::text::uuid;

-- name: NotificationReviewSubject :one
SELECT author_id::text AS uid, school_id::text AS school_id, kind, state FROM core.reviews WHERE id=sqlc.arg(target)::text::uuid;

-- name: ReviewReplyRecipients :many
SELECT DISTINCT ON (p.author_id) p.author_id::text AS uid, p.id::text AS target,
    (CASE WHEN p.kind='reply' THEN 'review_reply' ELSE 'review' END)::text AS target_kind
FROM core.reviews r JOIN core.reviews p ON p.id IN (r.parent_id,r.root_id)
WHERE r.id=sqlc.arg(reply)::text::uuid AND r.kind='reply' AND r.state='published'
ORDER BY p.author_id, (p.id=r.parent_id) DESC;

-- name: CommunityCommentRecipients :many
SELECT p.author_id::text AS uid,p.id::text AS target,'community_post'::text AS target_kind
FROM core.community_comments c JOIN core.community_posts p ON p.id=c.post_id
LEFT JOIN core.community_comments parent ON parent.id=c.parent_id
WHERE c.id=sqlc.arg(comment)::text::uuid AND c.state='published' AND p.author_id IS DISTINCT FROM parent.author_id
UNION ALL
SELECT parent.author_id::text,parent.id::text,'community_comment'::text
FROM core.community_comments c JOIN core.community_comments parent ON parent.id=c.parent_id
WHERE c.id=sqlc.arg(comment)::text::uuid AND c.state='published';

-- Each combination has a stable plan, including after pgx switches to a generic plan.
-- Select only the page IDs here. Resolve visibility once for that page in the same snapshot.

-- name: ListNotificationIDs :many
SELECT id FROM core.notifications WHERE owner_id=sqlc.arg(uid)::text::uuid
  AND ((read_at IS NULL AND updated_at >= now()-make_interval(days => sqlc.arg(unread_days)::int))
    OR (read_at IS NOT NULL AND read_at >= now()-make_interval(days => sqlc.arg(read_days)::int)))
ORDER BY updated_at DESC,id DESC LIMIT sqlc.arg(page_size);

-- name: ListNotificationIDsAfter :many
SELECT id FROM core.notifications WHERE owner_id=sqlc.arg(uid)::text::uuid
  AND ((read_at IS NULL AND updated_at >= now()-make_interval(days => sqlc.arg(unread_days)::int))
    OR (read_at IS NOT NULL AND read_at >= now()-make_interval(days => sqlc.arg(read_days)::int)))
  AND (updated_at,id) < (sqlc.arg(after_time)::timestamptz,sqlc.arg(after_id)::text::uuid)
ORDER BY updated_at DESC,id DESC LIMIT sqlc.arg(page_size);

-- name: ListNotificationIDsByBox :many
SELECT id FROM core.notifications WHERE owner_id=sqlc.arg(uid)::text::uuid
  AND box=sqlc.arg(box)
  AND ((read_at IS NULL AND updated_at >= now()-make_interval(days => sqlc.arg(unread_days)::int))
    OR (read_at IS NOT NULL AND read_at >= now()-make_interval(days => sqlc.arg(read_days)::int)))
ORDER BY updated_at DESC,id DESC LIMIT sqlc.arg(page_size);

-- name: ListNotificationIDsByBoxAfter :many
SELECT id FROM core.notifications WHERE owner_id=sqlc.arg(uid)::text::uuid
  AND box=sqlc.arg(box)
  AND ((read_at IS NULL AND updated_at >= now()-make_interval(days => sqlc.arg(unread_days)::int))
    OR (read_at IS NOT NULL AND read_at >= now()-make_interval(days => sqlc.arg(read_days)::int)))
  AND (updated_at,id) < (sqlc.arg(after_time)::timestamptz,sqlc.arg(after_id)::text::uuid)
ORDER BY updated_at DESC,id DESC LIMIT sqlc.arg(page_size);

-- name: ListUnreadNotificationIDs :many
SELECT id FROM core.notifications WHERE owner_id=sqlc.arg(uid)::text::uuid
  AND read_at IS NULL AND updated_at >= now()-make_interval(days => sqlc.arg(unread_days)::int)
ORDER BY updated_at DESC,id DESC LIMIT sqlc.arg(page_size);

-- name: ListUnreadNotificationIDsAfter :many
SELECT id FROM core.notifications WHERE owner_id=sqlc.arg(uid)::text::uuid
  AND read_at IS NULL AND updated_at >= now()-make_interval(days => sqlc.arg(unread_days)::int)
  AND (updated_at,id) < (sqlc.arg(after_time)::timestamptz,sqlc.arg(after_id)::text::uuid)
ORDER BY updated_at DESC,id DESC LIMIT sqlc.arg(page_size);

-- name: ListUnreadNotificationIDsByBox :many
SELECT id FROM core.notifications WHERE owner_id=sqlc.arg(uid)::text::uuid
  AND box=sqlc.arg(box)
  AND read_at IS NULL AND updated_at >= now()-make_interval(days => sqlc.arg(unread_days)::int)
ORDER BY updated_at DESC,id DESC LIMIT sqlc.arg(page_size);

-- name: ListUnreadNotificationIDsByBoxAfter :many
SELECT id FROM core.notifications WHERE owner_id=sqlc.arg(uid)::text::uuid
  AND box=sqlc.arg(box)
  AND read_at IS NULL AND updated_at >= now()-make_interval(days => sqlc.arg(unread_days)::int)
  AND (updated_at,id) < (sqlc.arg(after_time)::timestamptz,sqlc.arg(after_id)::text::uuid)
ORDER BY updated_at DESC,id DESC LIMIT sqlc.arg(page_size);

-- name: ListNotifications :many
SELECT n.id::text AS id, n.box,n.kind,n.source_module,n.target_kind,coalesce(n.target_id::text,'')::text AS target_id,
    n.title_key,n.reason_code,
    (CASE WHEN n.target_kind='wiki_page' THEN
      CASE WHEN t.visible THEN jsonb_build_object('school',t.school_slug) ELSE '{}'::jsonb END
      ELSE n.params END)::jsonb AS params,n.actor_count,n.read_at,n.created_at,n.updated_at,
    (CASE WHEN t.visible THEN 'accessible' WHEN t.own THEN 'owner_only' ELSE 'unavailable' END)::text AS target_status,
    (CASE WHEN t.visible OR t.own THEN t.title ELSE '' END)::text AS target_title,
    (CASE WHEN t.visible OR t.own THEN t.code ELSE '' END)::text AS target_code,
    coalesce(t.school_slug,'')::text AS target_school
FROM core.notifications n LEFT JOIN LATERAL (
    SELECT true AS visible,false AS own,''::text AS title,''::text AS code,''::text AS school_slug
    WHERE n.target_kind IN ('role_binding','account')
    UNION ALL
    SELECT EXISTS(SELECT FROM core.visible_reviews v WHERE v.id=r.id), r.author_id=n.owner_id,
        CASE WHEN r.kind='reply' AND root.id IS NOT NULL THEN root.title ELSE r.title END, r.short_code,''
    FROM core.reviews r JOIN core.schools s ON s.id=r.school_id AND s.status='active'
    LEFT JOIN core.visible_reviews root ON root.id=r.root_id
    WHERE r.id=n.target_id AND ((n.target_kind='review' AND r.kind<>'reply') OR (n.target_kind='review_reply' AND r.kind='reply'))
    UNION ALL
    SELECT EXISTS(SELECT FROM core.visible_resources v WHERE v.id=r.id),
        r.uploader_id=n.owner_id AND (r.state<>'removed' OR r.active_version_id IS NOT NULL OR EXISTS(
            SELECT FROM core.resource_versions rv WHERE rv.resource_id=r.id AND rv.state='rejected'
        )),r.title,r.short_code,''
    FROM core.resources r JOIN core.schools s ON s.id=r.school_id AND s.status='active'
    WHERE n.target_kind='resource' AND r.id=n.target_id
    UNION ALL
    SELECT EXISTS(SELECT FROM core.visible_community_posts v WHERE v.id=p.id),
        p.author_id=n.owner_id,p.title,p.short_code,''
    FROM core.community_posts p JOIN core.schools s ON s.id=p.school_id AND s.status='active'
    WHERE n.target_kind='community_post' AND p.id=n.target_id
    UNION ALL
    SELECT c.state='published',
        c.author_id=n.owner_id AND c.state IN ('hidden','removed'),p.title,p.short_code,''
    FROM core.community_comments c
    JOIN core.visible_community_posts p ON p.id=c.post_id AND p.school_id=c.school_id
    WHERE n.target_kind='community_comment' AND c.id=n.target_id
    UNION ALL
    SELECT (
        EXISTS(SELECT FROM core.visible_groups vg WHERE vg.id=g.id)
        OR (g.state IN ('published','archived') AND EXISTS(
            SELECT FROM core.group_members gm WHERE gm.group_id=g.id AND gm.user_id=n.owner_id AND gm.status='active'
        ))
    ), (
        g.owner_id=n.owner_id AND EXISTS(
            SELECT FROM core.group_members gm WHERE gm.group_id=g.id AND gm.user_id=n.owner_id AND gm.status='active' AND gm.role='owner'
        )
    ), g.name, g.short_code,''
    FROM core.groups g JOIN core.schools s ON s.id=g.school_id AND s.status='active'
    WHERE n.target_kind='group' AND g.id=n.target_id
    UNION ALL
    SELECT false, a.owner_id=n.owner_id, a.name, a.client_id,''
    FROM platform.oauth_apps a
    WHERE n.target_kind='oauth_app' AND a.id=n.target_id
    UNION ALL
    SELECT true AS visible, true AS own, ''::text AS title, ''::text AS code,''
    WHERE n.target_kind='profile'
    UNION ALL
    SELECT (ft.reporter_id=n.owner_id), (ft.reporter_id=n.owner_id), ft.subject, ft.ticket_no,''
    FROM platform.feedback_tickets ft
    WHERE n.target_kind='feedback_ticket' AND ft.id=n.target_id
    UNION ALL
    SELECT true, false, v.title, v.short_code, v.school_slug
    FROM core.visible_wiki_pages v
    WHERE n.target_kind='wiki_page' AND v.id=n.target_id
    UNION ALL
    SELECT true, false, teacher.name, teacher.short_code, teacher.school_slug
    FROM core.visible_teachers teacher
    WHERE n.target_kind='teacher_homepage' AND teacher.id=n.target_id
    UNION ALL
    SELECT true AS visible, false AS own, ''::text AS title, ''::text AS code,''
    WHERE n.target_kind NOT IN ('wiki_page','role_binding','account','review','review_reply','resource','community_post','community_comment','group','oauth_app','profile','feedback_ticket','teacher_homepage')
) t ON true
WHERE n.owner_id=sqlc.arg(uid)::text::uuid AND n.id=ANY(sqlc.arg(ids)::uuid[])
ORDER BY n.updated_at DESC,n.id DESC;
