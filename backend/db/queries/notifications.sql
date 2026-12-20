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

-- name: ClaimNotification :one
INSERT INTO core.notification_dedup(owner_id,dedup_key) VALUES (sqlc.arg(uid)::text::uuid,sqlc.arg(dedup_key))
ON CONFLICT DO NOTHING RETURNING dedup_key;

-- Only bump the latest row if the window was recently widened or re-enabled.
-- name: AggregateNotification :execrows
UPDATE core.notifications n SET actor_count=n.actor_count+1, updated_at=now()
WHERE n.id = (
    SELECT x.id FROM core.notifications x
    WHERE x.owner_id=sqlc.arg(uid)::text::uuid AND x.kind='interaction' AND x.read_at IS NULL
      AND x.source_module=sqlc.arg(source_module) AND x.target_kind=sqlc.arg(target_kind) AND x.target_id=sqlc.arg(target)::text::uuid
      AND x.title_key=sqlc.arg(title_key) AND x.updated_at >= now()-make_interval(secs => sqlc.arg(seconds)::int)
    ORDER BY x.updated_at DESC,x.id DESC LIMIT 1 FOR UPDATE
);

-- name: InsertNotification :exec
INSERT INTO core.notifications(owner_id,box,kind,source_module,target_kind,target_id,title_key,reason_code,params)
VALUES (sqlc.arg(uid)::text::uuid,sqlc.arg(box),sqlc.arg(kind),sqlc.arg(source_module),sqlc.arg(target_kind),nullif(sqlc.arg(target)::text,'')::uuid,sqlc.arg(title_key),sqlc.arg(reason_code),sqlc.arg(params));

-- name: NotificationUnreadCount :one
SELECT count(*) AS total, count(*) FILTER (WHERE box='interaction') AS interaction,
    count(*) FILTER (WHERE box='review') AS review, count(*) FILTER (WHERE box='system') AS system
FROM core.notifications
WHERE owner_id=sqlc.arg(uid)::text::uuid AND read_at IS NULL AND updated_at >= now()-make_interval(days => sqlc.arg(unread_days)::int);

-- name: MarkNotificationRead :execrows
UPDATE core.notifications SET read_at=coalesce(read_at,now())
WHERE owner_id=sqlc.arg(uid)::text::uuid AND id=sqlc.arg(id)::text::uuid
  AND ((read_at IS NULL AND updated_at >= now()-make_interval(days => sqlc.arg(unread_days)::int))
    OR (read_at IS NOT NULL AND read_at >= now()-make_interval(days => sqlc.arg(read_days)::int)));

-- name: MarkAllNotificationsRead :exec
UPDATE core.notifications SET read_at=now()
WHERE owner_id=sqlc.arg(uid)::text::uuid AND (sqlc.arg(box)::text='' OR box=sqlc.arg(box))
  AND read_at IS NULL AND updated_at >= now()-make_interval(days => sqlc.arg(unread_days)::int);

-- name: DeleteNotification :execrows
DELETE FROM core.notifications WHERE owner_id=sqlc.arg(uid)::text::uuid AND id=sqlc.arg(id)::text::uuid;

-- name: DeleteOwnerNotifications :exec
DELETE FROM core.notifications WHERE owner_id=sqlc.arg(uid)::text::uuid;

-- name: DeleteNotificationPreferences :exec
DELETE FROM core.notification_preferences WHERE owner_id=sqlc.arg(uid)::text::uuid;

-- name: DeleteNotificationDedup :exec
DELETE FROM core.notification_dedup WHERE owner_id=sqlc.arg(uid)::text::uuid;

-- name: ExpireNotifications :execrows
DELETE FROM core.notifications n WHERE n.id IN (
    SELECT x.id FROM core.notifications x
    WHERE (x.read_at IS NOT NULL AND x.read_at < now()-make_interval(days => sqlc.arg(read_days)::int))
       OR (x.read_at IS NULL AND x.updated_at < now()-make_interval(days => sqlc.arg(unread_days)::int))
    LIMIT 1000 FOR UPDATE SKIP LOCKED
);

-- The runtime role has no UPDATE privilege on dedup, so cannot SELECT FOR UPDATE here.
-- name: ExpireNotificationDedup :execrows
DELETE FROM core.notification_dedup d WHERE (d.owner_id,d.dedup_key) IN (
    SELECT x.owner_id,x.dedup_key FROM core.notification_dedup x
    WHERE x.created_at < now()-make_interval(days => sqlc.arg(days)::int)
    ORDER BY x.created_at LIMIT 1000
);

-- name: NotificationReporter :one
SELECT coalesce(reporter_id::text,'')::text AS uid FROM platform.moderation_tasks WHERE id=sqlc.arg(task)::text::uuid;

-- name: NotificationReviewSubject :one
SELECT author_id::text AS uid, kind, state FROM core.reviews WHERE id=sqlc.arg(target)::text::uuid;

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

-- name: ListNotifications :many
WITH page AS (
    SELECT n.* FROM core.notifications n
    WHERE n.owner_id=sqlc.arg(uid)::text::uuid AND (sqlc.arg(box)::text='' OR n.box=sqlc.arg(box))
      AND ((n.read_at IS NULL AND n.updated_at >= now()-make_interval(days => sqlc.arg(unread_days)::int))
        OR (NOT sqlc.arg(unread_only)::bool AND n.read_at IS NOT NULL AND n.read_at >= now()-make_interval(days => sqlc.arg(read_days)::int)))
      AND (sqlc.arg(after_id)::text='' OR (n.updated_at,n.id)<(sqlc.arg(after_time)::timestamptz,nullif(sqlc.arg(after_id),'')::uuid))
    ORDER BY n.updated_at DESC,n.id DESC LIMIT sqlc.arg(page_size)
)
SELECT n.id::text AS id, n.box,n.kind,n.source_module,n.target_kind,coalesce(n.target_id::text,'')::text AS target_id,
    n.title_key,n.reason_code,n.params,n.actor_count,n.read_at,n.created_at,n.updated_at,
    (CASE WHEN t.visible THEN 'accessible' WHEN t.own THEN 'owner_only' ELSE 'unavailable' END)::text AS target_status,
    (CASE WHEN t.visible OR t.own THEN t.title ELSE '' END)::text AS target_title,
    (CASE WHEN t.visible OR t.own THEN t.code ELSE '' END)::text AS target_code
FROM page n LEFT JOIN LATERAL (
    SELECT true AS visible,false AS own,''::text AS title,''::text AS code
    WHERE n.target_kind IN ('role_binding','account')
    UNION ALL
    SELECT r.state='published' AND (r.kind<>'reply' OR root.state='published'), r.author_id=n.owner_id,
        CASE WHEN r.kind='reply' AND root.state='published' THEN root.title ELSE r.title END, r.short_code
    FROM core.reviews r JOIN core.schools s ON s.id=r.school_id AND s.status='active'
    LEFT JOIN core.reviews root ON root.id=r.root_id
    WHERE r.id=n.target_id AND ((n.target_kind='review' AND r.kind<>'reply') OR (n.target_kind='review_reply' AND r.kind='reply'))
    UNION ALL
    SELECT r.state='published' AND v.state='published' AND c.status='active',
        r.uploader_id=n.owner_id AND r.state<>'removed',r.title,r.short_code
    FROM core.resources r JOIN core.schools s ON s.id=r.school_id AND s.status='active'
    JOIN core.courses c ON c.id=r.course_id
    LEFT JOIN core.resource_versions v ON v.id=r.active_version_id
    WHERE n.target_kind='resource' AND r.id=n.target_id
    UNION ALL
    SELECT p.state='published' AND core.community_link_available(p.school_id,p.linked_kind,p.linked_id),
        p.author_id=n.owner_id,p.title,p.short_code
    FROM core.community_posts p JOIN core.schools s ON s.id=p.school_id AND s.status='active'
    WHERE n.target_kind='community_post' AND p.id=n.target_id
    UNION ALL
    SELECT c.state='published' AND p.live,c.author_id=n.owner_id,
        CASE WHEN p.live OR p.author_id=n.owner_id THEN p.title ELSE '' END,
        CASE WHEN p.live OR p.author_id=n.owner_id THEN p.short_code ELSE '' END
    FROM core.community_comments c JOIN core.schools s ON s.id=c.school_id AND s.status='active'
    JOIN LATERAL (
        SELECT x.title,x.short_code,x.author_id,
            x.state='published' AND core.community_link_available(x.school_id,x.linked_kind,x.linked_id) AS live
        FROM core.community_posts x WHERE x.id=c.post_id AND x.school_id=c.school_id
    ) p ON true
    WHERE n.target_kind='community_comment' AND c.id=n.target_id
) t ON true
ORDER BY n.updated_at DESC,n.id DESC;
