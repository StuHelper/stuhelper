-- name: LockLinkedCommunityPosts :one
WITH locked AS MATERIALIZED (
 SELECT p.id FROM core.community_posts p WHERE p.linked_kind=sqlc.arg(kind)::text AND p.linked_id=sqlc.arg(source)::text::uuid
    AND p.school_id=sqlc.arg(sid)::text::uuid ORDER BY p.id FOR UPDATE
) SELECT count(*) FROM locked;

-- name: LockCourseCommunityComments :exec
WITH locked AS MATERIALIZED (
 SELECT c.id FROM core.community_comments c
 JOIN core.community_posts p ON p.id=c.post_id JOIN core.courses src ON src.id=p.linked_id
 WHERE p.linked_kind=sqlc.arg(kind)::text AND p.linked_id=sqlc.arg(source)::text::uuid AND p.school_id=sqlc.arg(sid)::text::uuid
    AND c.campus_id IS DISTINCT FROM CASE WHEN p.campus_id IS NOT DISTINCT
    FROM src.campus_id THEN nullif(sqlc.arg(campus)::text,'')::uuid ELSE p.campus_id END
 ORDER BY c.id FOR UPDATE OF c
) SELECT count(*) FROM locked;

-- name: LockTeacherCommunityComments :exec
WITH locked AS MATERIALIZED (
 SELECT c.id FROM core.community_comments c
 JOIN core.community_posts p ON p.id=c.post_id JOIN core.teachers src ON src.id=p.linked_id
 WHERE p.linked_kind=sqlc.arg(kind)::text AND p.linked_id=sqlc.arg(source)::text::uuid AND p.school_id=sqlc.arg(sid)::text::uuid
    AND c.campus_id IS DISTINCT FROM CASE WHEN p.campus_id IS NOT DISTINCT
    FROM src.campus_id THEN nullif(sqlc.arg(campus)::text,'')::uuid ELSE p.campus_id END
 ORDER BY c.id FOR UPDATE OF c
) SELECT count(*) FROM locked;

-- name: MoveCourseCommunityLinks :exec
WITH moved AS (
 UPDATE core.community_posts p SET linked_id=sqlc.arg(target)::text::uuid,revision=p.revision+1,updated_at=now(),campus_id=CASE
    WHEN p.campus_id IS NOT DISTINCT FROM src.campus_id THEN nullif(sqlc.arg(campus)::text,'')::uuid ELSE p.campus_id END
 FROM core.courses src WHERE p.linked_kind=sqlc.arg(kind)::text AND p.linked_id=sqlc.arg(source)::text::uuid
    AND p.school_id=sqlc.arg(sid)::text::uuid AND src.id=sqlc.arg(source)::text::uuid
 RETURNING p.id,p.revision,p.campus_id), comments AS (
 UPDATE core.community_comments c SET campus_id=m.campus_id,revision=c.revision+1,updated_at=now()
 FROM moved m WHERE c.post_id=m.id AND c.campus_id IS DISTINCT FROM m.campus_id RETURNING c.id,c.revision,c.campus_id)
 UPDATE platform.moderation_tasks t SET campus_id=x.campus_id,target_revision=x.revision,revision=t.revision+1,updated_at=now()
 FROM (SELECT * FROM moved UNION ALL SELECT * FROM comments) x WHERE t.target_id=x.id AND t.module='community' AND t.state='waiting';

-- name: MoveTeacherCommunityLinks :exec
WITH moved AS (
 UPDATE core.community_posts p SET linked_id=sqlc.arg(target)::text::uuid,revision=p.revision+1,updated_at=now(),campus_id=CASE
    WHEN p.campus_id IS NOT DISTINCT FROM src.campus_id THEN nullif(sqlc.arg(campus)::text,'')::uuid ELSE p.campus_id END
 FROM core.teachers src WHERE p.linked_kind=sqlc.arg(kind)::text AND p.linked_id=sqlc.arg(source)::text::uuid
    AND p.school_id=sqlc.arg(sid)::text::uuid AND src.id=sqlc.arg(source)::text::uuid
 RETURNING p.id,p.revision,p.campus_id), comments AS (
 UPDATE core.community_comments c SET campus_id=m.campus_id,revision=c.revision+1,updated_at=now()
 FROM moved m WHERE c.post_id=m.id AND c.campus_id IS DISTINCT FROM m.campus_id RETURNING c.id,c.revision,c.campus_id)
 UPDATE platform.moderation_tasks t SET campus_id=x.campus_id,target_revision=x.revision,revision=t.revision+1,updated_at=now()
 FROM (SELECT * FROM moved UNION ALL SELECT * FROM comments) x WHERE t.target_id=x.id AND t.module='community' AND t.state='waiting';

-- name: LockUserCommunityPosts :exec
SELECT id FROM core.community_posts WHERE author_id=sqlc.arg(uid)::text::uuid
 OR id IN (SELECT post_id FROM core.community_post_likes WHERE user_id=sqlc.arg(uid)::text::uuid)
 OR id IN (SELECT post_id FROM core.community_comments WHERE author_id=sqlc.arg(uid)::text::uuid AND state<>'published')
 ORDER BY id FOR UPDATE;

-- name: LockUserCommunityComments :exec
SELECT c.id FROM core.community_comments c WHERE
 (c.author_id=sqlc.arg(uid)::text::uuid AND c.state<>'published') OR
 (c.state='pending' AND EXISTS (SELECT FROM core.community_posts p WHERE p.id=c.post_id
    AND p.author_id=sqlc.arg(uid)::text::uuid AND (p.zone='mutual_aid' OR p.channel='market' OR p.state<>'published')))
 ORDER BY c.id FOR UPDATE OF c;

-- name: DetachUserCommunityImages :exec
DELETE FROM core.community_post_images i USING core.community_posts p WHERE p.author_id=sqlc.arg(uid)::text::uuid AND i.post_id=p.id;

-- name: RemoveUserCommunityLikes :exec
WITH removed AS (DELETE FROM core.community_post_likes WHERE user_id=sqlc.arg(uid)::text::uuid RETURNING post_id)
 UPDATE core.community_posts SET like_count=like_count-1 FROM removed WHERE id=post_id;

-- name: WithdrawUserCommunityPosts :exec
UPDATE core.community_posts SET state=CASE WHEN zone='mutual_aid' OR channel='market'
    OR state<>'published' THEN 'withdrawn' ELSE state END,
 mutual_aid=mutual_aid-'contact_hint',revision=revision+1,updated_at=now() WHERE author_id=sqlc.arg(uid)::text::uuid;

-- name: CloseCommunityTasks :exec
WITH comments AS (UPDATE core.community_comments SET state='withdrawn',revision=revision+1,updated_at=now()
 WHERE author_id=sqlc.arg(uid)::text::uuid AND state<>'published' RETURNING id,state,revision)
 UPDATE platform.moderation_tasks t SET state=CASE WHEN x.state='withdrawn' THEN 'failed' ELSE t.state END,
 target_revision=x.revision,revision=t.revision+1,updated_at=now()
 FROM (
    SELECT id,state,revision,false AS first_review_only FROM core.community_posts WHERE author_id=sqlc.arg(uid)::text::uuid
    UNION ALL SELECT id,state,revision,false FROM comments
    UNION ALL SELECT c.id,'withdrawn',c.revision,true FROM core.community_comments c
      JOIN core.community_posts p ON p.id=c.post_id WHERE p.author_id=sqlc.arg(uid)::text::uuid
        AND p.state='withdrawn' AND c.author_id IS DISTINCT FROM sqlc.arg(uid)::text::uuid
 ) x
 WHERE t.module='community' AND t.target_id=x.id AND t.state='waiting'
   AND (NOT x.first_review_only OR t.content_kind='community_comment');

-- name: SeedCommunity :exec
WITH posts AS (
 INSERT INTO core.community_posts(short_code,school_id,author_id,zone,channel,anonymous,state,title,body,mutual_aid,published_at,comment_count)
 SELECT v.code,s.id,u.id,v.zone,v.channel,v.anon,'published',v.title,v.body,v.aid,now(),1 FROM core.schools s CROSS
    JOIN identity.users u CROSS JOIN (VALUES
 ('8111111111','square','campus',false,'Reading club','Meet on Friday',NULL::jsonb),
 ('8222222222','mutual_aid','errand',false,'Library pickup','Collect a reserved book','{"status":"open"}'::jsonb),
 ('8333333333','square','team',true,'Chess partners','Looking for a practice partner',NULL::jsonb)
 ) v(code,zone,channel,anon,title,body,aid) WHERE s.slug='east' AND u.username='admin' ON CONFLICT DO NOTHING RETURNING *)
 INSERT INTO core.community_comments(post_id,school_id,author_id,anonymous,state,body,published_at)
 SELECT id,school_id,author_id,anonymous,'published','More details coming soon',now() FROM posts;

-- name: CommunityImage :one
SELECT b.id::text AS blob_id,s.slug,coalesce(c.slug,'')::text AS campus,b.object_key,m.mime_type,b.size_bytes,b.storage_driver
 FROM core.community_posts p JOIN core.schools s ON s.id=p.school_id LEFT JOIN core.campuses c ON c.id=p.campus_id
 JOIN core.community_post_images i ON i.post_id=p.id JOIN core.media_assets m ON m.id=i.media_asset_id
    JOIN core.media_blobs b ON b.id=m.blob_id
 WHERE m.id=sqlc.arg(asset)::text::uuid AND m.module='community' AND m.target_id=p.id AND m.state='active'
    AND m.purpose='community_image' AND b.state='ready'
 AND (p.id=nullif(sqlc.arg(post_id)::text,'')::uuid OR (sqlc.arg(post_id)::text='' AND p.short_code=sqlc.arg(code)::text
    AND ((p.author_id=sqlc.arg(viewer)::text::uuid AND p.state='published' AND s.status='active') OR EXISTS(SELECT
    FROM core.visible_community_posts vp WHERE vp.id=p.id))));

-- name: LockCommunityPosts :exec
SELECT id FROM core.community_posts WHERE id=ANY(sqlc.arg(ids)::text[]::uuid[]) OR id IN (SELECT post_id
    FROM core.community_comments WHERE id=ANY(sqlc.arg(ids)::text[]::uuid[])) ORDER BY id FOR UPDATE;

-- name: LockCommunityComments :exec
SELECT id FROM core.community_comments WHERE id=ANY(sqlc.arg(ids)::text[]::uuid[]) ORDER BY id FOR UPDATE;

-- name: PreviewCommunityPost :one
SELECT x.title,x.body,x.state,x.short_code,x.anonymous,core.join_text(x.tags)::text AS tags,
 coalesce(x.mutual_aid->>'location','')::text AS location,coalesce(x.mutual_aid->>'time_hint','')::text AS time_hint,
    coalesce(x.mutual_aid->>'contact_hint','')::text AS contact_hint FROM core.community_posts x
    JOIN core.schools s ON s.id=x.school_id LEFT JOIN core.campuses c ON c.id=x.campus_id WHERE x.id=sqlc.arg(id)::text::uuid
    AND s.slug=sqlc.arg(school)::text AND coalesce(c.slug,'')=sqlc.arg(campus)::text;

-- name: TransitionCommunityPost :exec
UPDATE core.community_posts SET state=sqlc.arg(state)::text,revision=revision+1,updated_at=now(),
    removed_at=CASE WHEN sqlc.arg(state)::text='removed' THEN coalesce(removed_at,now()) END,
    published_at=CASE
    WHEN sqlc.arg(state)::text='published' THEN coalesce(published_at,now()) ELSE published_at END WHERE id=sqlc.arg(id)::text::uuid;

-- name: PreviewCommunityComment :one
SELECT ''::text AS title,x.body,x.state,p.short_code,x.anonymous FROM core.community_comments x
    JOIN core.community_posts p ON p.id=x.post_id JOIN core.schools s ON s.id=x.school_id LEFT
    JOIN core.campuses c ON c.id=x.campus_id WHERE x.id=sqlc.arg(id)::text::uuid AND s.slug=sqlc.arg(school)::text
    AND coalesce(c.slug,'')=sqlc.arg(campus)::text;

-- name: TransitionCommunityComment :exec
UPDATE core.community_comments SET state=sqlc.arg(state)::text,revision=revision+1,updated_at=now(),published_at=CASE
    WHEN sqlc.arg(state)::text='published' THEN coalesce(published_at,now()) ELSE published_at END WHERE id=sqlc.arg(id)::text::uuid;

-- name: CommunityPostImages :many
SELECT m.id::text AS id,m.mime_type,m.size_bytes FROM core.community_post_images i JOIN core.media_assets m ON m.id=i.media_asset_id
    WHERE post_id=sqlc.arg(post_id)::text::uuid AND m.state='active' ORDER BY sort_order;

-- name: AdjustCommentCount :exec
UPDATE core.community_posts SET comment_count=comment_count+sqlc.arg(delta)::int WHERE id=sqlc.arg(post_id)::text::uuid;

-- name: FailCommunityTasks :exec
UPDATE platform.moderation_tasks SET state='failed',revision=revision+1,updated_at=now() WHERE module='community'
    AND (target_id=sqlc.arg(target_id)::text::uuid OR (content_kind='community_comment' AND target_id IN (
        SELECT c.id FROM core.community_comments c JOIN core.community_posts p ON p.id=c.post_id
        WHERE p.id=sqlc.arg(target_id)::text::uuid AND p.state='withdrawn'
    ))) AND state='waiting' AND id::text<>sqlc.arg(except_id)::text;

-- name: CommunityAuthor :one
SELECT id::text,username,display_name FROM identity.users WHERE id=sqlc.arg(uid)::text::uuid;

-- name: SetCommunityPostFlags :exec
UPDATE core.community_posts SET pinned=CASE sqlc.arg(action)::text WHEN 'pin' THEN true WHEN 'unpin' THEN false ELSE pinned END,
 locked=CASE sqlc.arg(action)::text WHEN 'lock' THEN true WHEN 'unlock' THEN false ELSE locked END,revision=revision+1,
    updated_at=now() WHERE id=sqlc.arg(id)::text::uuid;

-- name: CommunitySchoolActive :one
SELECT (status='active')::boolean FROM core.schools WHERE slug=sqlc.arg(school)::text;

-- name: LockCommunitySchool :one
SELECT s.id::text,coalesce(c.slug,'')::text AS campus FROM core.schools s LEFT JOIN core.campuses c ON c.school_id=s.id
    AND c.id=nullif(sqlc.arg(campus)::text,'')::uuid AND c.status='active'
 WHERE s.slug=sqlc.arg(school)::text AND s.status='active' AND (sqlc.arg(campus)::text='' OR c.id IS NOT NULL) FOR SHARE OF s;

-- name: LockCommunityPostSchool :exec
SELECT s.id FROM core.schools s JOIN core.community_posts p ON p.school_id=s.id
 WHERE p.short_code=sqlc.arg(code)::text FOR SHARE OF s;

-- name: SetMutualAidStatus :exec
UPDATE core.community_posts SET mutual_aid=jsonb_set(coalesce(mutual_aid,'{}'),'{status}',to_jsonb(sqlc.arg(status)::text)),
    revision=revision+1,updated_at=now() WHERE id=sqlc.arg(id)::text::uuid;

-- name: LikeCommunityPost :execrows
WITH changed AS (INSERT INTO core.community_post_likes(post_id,user_id) VALUES(sqlc.arg(post_id)::text::uuid,
    sqlc.arg(uid)::text::uuid) ON CONFLICT DO NOTHING RETURNING post_id)
 UPDATE core.community_posts SET like_count=like_count+1 FROM changed WHERE id=post_id;

-- name: UnlikeCommunityPost :execrows
WITH changed AS (DELETE FROM core.community_post_likes WHERE post_id=sqlc.arg(post_id)::text::uuid
    AND user_id=sqlc.arg(uid)::text::uuid RETURNING post_id)
 UPDATE core.community_posts SET like_count=like_count-1 FROM changed WHERE id=post_id;

-- name: LockCommunityPostByCode :one
SELECT p.id::text AS id,p.short_code,p.state,p.revision,p.author_id::text AS author_id,p.school_id::text AS school_id,
    coalesce(p.campus_id::text,'')::text AS campus_id,s.slug,coalesce(c.slug,'') AS campus,
 p.title,p.body,p.anonymous,p.locked,p.zone,p.channel,p.mutual_aid,p.linked_kind,
    coalesce(p.linked_id::text,'')::text AS linked_id
 FROM core.community_posts p JOIN core.schools s ON s.id=p.school_id LEFT JOIN core.campuses c ON c.id=p.campus_id
    WHERE p.short_code=sqlc.arg(code)::text FOR UPDATE OF p;

-- name: LockCommunityPost :one
SELECT p.id::text AS id,p.short_code,p.state,p.revision,p.author_id::text AS author_id,p.school_id::text AS school_id,
    coalesce(p.campus_id::text,'')::text AS campus_id,s.slug,coalesce(c.slug,'') AS campus,
 p.title,p.body,p.anonymous,p.locked,p.zone,p.channel,p.mutual_aid,p.linked_kind,
    coalesce(p.linked_id::text,'')::text AS linked_id
 FROM core.community_posts p JOIN core.schools s ON s.id=p.school_id LEFT JOIN core.campuses c ON c.id=p.campus_id
    WHERE p.id=sqlc.arg(id)::text::uuid FOR UPDATE OF p;

-- name: LockCommunityPostForComment :one
SELECT p.id::text AS id,p.short_code,p.state,p.revision,p.author_id::text AS author_id,p.school_id::text AS school_id,
    coalesce(p.campus_id::text,'')::text AS campus_id,s.slug,coalesce(c.slug,'') AS campus,
 p.title,p.body,p.anonymous,p.locked,p.zone,p.channel,p.mutual_aid,p.linked_kind,
    coalesce(p.linked_id::text,'')::text AS linked_id
 FROM core.community_posts p JOIN core.schools s ON s.id=p.school_id LEFT JOIN core.campuses c ON c.id=p.campus_id
    WHERE p.id=(SELECT post_id FROM core.community_comments WHERE id=sqlc.arg(id)::text::uuid) FOR UPDATE OF p;

-- name: LockCommunityCourseLink :one
SELECT id::text FROM core.courses WHERE school_id=sqlc.arg(school_id)::text::uuid AND id=sqlc.arg(id)::text::uuid
    AND status='active' FOR SHARE;

-- name: LockCommunityTeacherLink :one
SELECT id::text FROM core.teachers WHERE school_id=sqlc.arg(school_id)::text::uuid AND id=sqlc.arg(id)::text::uuid
    AND status='active' FOR SHARE;

-- Recheck visibility in a new snapshot after acquiring the thread lock.
-- name: CommunityPostVisible :one
SELECT EXISTS(SELECT FROM core.visible_community_posts WHERE id=sqlc.arg(id)::text::uuid) AS live,
    EXISTS(SELECT FROM core.community_posts p JOIN core.schools s ON s.id=p.school_id
           WHERE p.id=sqlc.arg(id)::text::uuid AND s.status='active') AS school_active;

-- name: LockCommunityComment :one
SELECT state,revision,author_id::text,body,anonymous FROM core.community_comments WHERE id=sqlc.arg(id)::text::uuid
    AND post_id=sqlc.arg(post_id)::text::uuid FOR UPDATE;

-- name: LockCommunityImage :one
SELECT mime_type,size_bytes FROM core.media_assets WHERE id=sqlc.arg(id)::text::uuid AND owner_id=sqlc.arg(uid)::text::uuid
    AND purpose='community_image'
 AND (state='staging' OR (state='active' AND module='community' AND target_id=sqlc.arg(post_id)::text::uuid))
 FOR UPDATE;

-- name: DeleteCommunityImages :exec
DELETE FROM core.community_post_images WHERE post_id=sqlc.arg(post_id)::text::uuid;

-- name: BindCommunityImage :exec
WITH bound AS (UPDATE core.media_assets SET state='active',module='community',target_id=sqlc.arg(post_id)::text::uuid,
    updated_at=now() WHERE id=sqlc.arg(asset)::text::uuid RETURNING id)
 INSERT INTO core.community_post_images(post_id,media_asset_id,sort_order) SELECT sqlc.arg(post_id)::text::uuid,id,
    sqlc.arg(sort_order)::int FROM bound;

-- name: CommunityLinkAvailable :one
SELECT core.community_link_available(sqlc.arg(school_id)::text::uuid,sqlc.arg(kind)::text,sqlc.arg(id)::text::uuid,sqlc.arg(ext_avail)::boolean)::boolean;

-- name: SyncCommunityExtLinkAvailability :execrows
WITH locked AS MATERIALIZED (
    SELECT id FROM core.community_posts
    WHERE linked_kind=sqlc.arg(kind)::text AND linked_id=sqlc.arg(target_id)::text::uuid AND linked_ext_available IS DISTINCT FROM sqlc.arg(available)::boolean
    ORDER BY id FOR UPDATE
), changed AS (
    UPDATE core.community_posts p SET linked_ext_available=sqlc.arg(available)::boolean, revision=p.revision+1, updated_at=now()
    FROM locked l WHERE p.id=l.id RETURNING p.id,p.revision
), tasks AS MATERIALIZED (
    SELECT t.id,c.revision FROM platform.moderation_tasks t JOIN changed c ON t.target_id=c.id
    WHERE t.module='community' AND t.content_kind IN ('community_post','community_post_report','community_post_appeal') AND t.state='waiting'
      AND t.target_revision=c.revision-1 ORDER BY t.target_id,t.id FOR UPDATE OF t
)
UPDATE platform.moderation_tasks t SET target_revision=x.revision, revision=t.revision+1, updated_at=now()
FROM tasks x WHERE t.id=x.id;

-- name: CreateCommunityPost :one
INSERT INTO core.community_posts(short_code,school_id,campus_id,zone,channel,author_id,anonymous,state,title,body,tags,linked_kind,linked_id,linked_ext_available,mutual_aid,published_at)
 VALUES(sqlc.arg(code)::text,sqlc.arg(school_id)::text::uuid,nullif(sqlc.arg(campus)::text,'')::uuid,sqlc.arg(zone)::text,
    sqlc.arg(channel)::text,sqlc.arg(uid)::text::uuid,sqlc.arg(anonymous)::boolean,sqlc.arg(state)::text,sqlc.arg(title)::text,
    sqlc.arg(body)::text,coalesce(sqlc.arg(tags)::text[],'{}'),sqlc.arg(linked_kind)::text,
    nullif(sqlc.arg(linked_id)::text,'')::uuid,sqlc.arg(linked_ext_available)::boolean,sqlc.arg(mutual_aid)::jsonb,CASE
    WHEN sqlc.arg(state)::text='published' THEN now() END) RETURNING id::text;

-- name: UpdateCommunityPost :exec
UPDATE core.community_posts SET title=sqlc.arg(title)::text,body=sqlc.arg(body)::text,tags=coalesce(sqlc.arg(tags)::text[],tags),
    anonymous=sqlc.arg(anonymous)::boolean,linked_kind=sqlc.arg(linked_kind)::text,
    linked_id=nullif(sqlc.arg(linked_id)::text,'')::uuid,linked_ext_available=sqlc.arg(linked_ext_available)::boolean,
    mutual_aid=sqlc.arg(mutual_aid)::jsonb,state=sqlc.arg(state)::text,
 revision=revision+1,updated_at=now() WHERE id=sqlc.arg(id)::text::uuid;

-- name: FailCommunityPostTasks :exec
UPDATE platform.moderation_tasks SET state='failed',revision=revision+1,updated_at=now() WHERE target_id=sqlc.arg(id)::text::uuid
    AND content_kind='community_post' AND state='waiting';

-- name: RefreshCommunityTasks :exec
UPDATE platform.moderation_tasks SET target_revision=sqlc.arg(revision)::int,search_text=sqlc.arg(search_text)::text,
    updated_at=now(),revision=revision+1 WHERE module='community' AND target_id=sqlc.arg(target_id)::text::uuid AND state='waiting';

-- name: CreateCommunityComment :one
INSERT INTO core.community_comments(post_id,parent_id,school_id,campus_id,author_id,anonymous,state,body,published_at)
 SELECT sqlc.arg(post_id)::text::uuid,nullif(sqlc.arg(parent)::text,'')::uuid,sqlc.arg(school_id)::text::uuid,
    nullif(sqlc.arg(campus)::text,'')::uuid,sqlc.arg(uid)::text::uuid,sqlc.arg(anonymous)::boolean,sqlc.arg(state)::text,
    sqlc.arg(body)::text,CASE WHEN sqlc.arg(state)::text='published' THEN now() END
 WHERE sqlc.arg(parent)::text='' OR EXISTS(SELECT FROM core.community_comments WHERE id=nullif(sqlc.arg(parent)::text,'')::uuid
    AND post_id=sqlc.arg(post_id)::text::uuid AND state='published') RETURNING id::text;

-- Anonymous labels depend only on the entry. Keep real author IDs out of every response.
-- name: CommunityTargetSchool :one
SELECT s.slug
FROM core.schools s
WHERE s.id = CASE
    WHEN sqlc.arg(comment_id)::text <> '' THEN (SELECT school_id FROM core.community_comments WHERE id = sqlc.arg(comment_id)::text::uuid)
    ELSE (SELECT school_id FROM core.community_posts WHERE short_code = sqlc.arg(code)::text)
END;

-- name: CommunityPostDetail :one
SELECT (CASE WHEN p.author_id<>sqlc.arg(viewer)::text::uuid AND NOT core.community_link_available(p.school_id,p.linked_kind,
    p.linked_id,p.linked_ext_available) THEN
 jsonb_build_object('id',p.id,'short_code',p.short_code,'school',s.slug,'unavailable_reason','linked_target_unavailable')
 ELSE to_jsonb(p)-'school_slug'-'author_id'-'search_tsv'||jsonb_build_object('school',s.slug,'campus',coalesce(c.slug,''),'mine',
    p.author_id=sqlc.arg(viewer)::text::uuid,
 'anonymous_label',CASE WHEN p.anonymous THEN right(p.id::text,8) END,
 'author',CASE WHEN NOT p.anonymous AND u.status='active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now())
 THEN jsonb_build_object('username',u.username,'display_name',u.display_name,'avatar_url',
 CASE WHEN u.privacy_settings->>'show_avatar'='true' THEN CASE WHEN u.avatar_asset_id IS NOT NULL THEN '/api/v1/users/' || u.username || '/avatar' ELSE u.avatar_url END ELSE '' END) END,
 'unavailable_reason',CASE WHEN NOT core.community_link_available(p.school_id,p.linked_kind,
    p.linked_id,p.linked_ext_available) THEN 'linked_target_unavailable' END,
 'mutual_aid',CASE WHEN p.author_id=sqlc.arg(viewer)::text::uuid OR (p.state='published'
    AND coalesce(p.mutual_aid->>'status','open') IN ('open','in_progress') AND u.status='active' AND (u.closure_effective_at IS NULL
    OR u.closure_effective_at>now())) THEN p.mutual_aid ELSE p.mutual_aid-'contact_hint' END,
 'linked_title',CASE p.linked_kind
   WHEN 'course' THEN (SELECT name FROM core.courses WHERE id=p.linked_id)
   WHEN 'teacher' THEN (SELECT name FROM core.teachers WHERE id=p.linked_id)
   WHEN 'resource' THEN (SELECT title FROM core.resources WHERE id=p.linked_id) END,
 'linked_short_code',CASE p.linked_kind
   WHEN 'course' THEN (SELECT short_code FROM core.courses WHERE id=p.linked_id)
   WHEN 'teacher' THEN (SELECT short_code FROM core.teachers WHERE id=p.linked_id)
   WHEN 'resource' THEN (SELECT short_code FROM core.resources WHERE id=p.linked_id) END,
 'liked',EXISTS(SELECT FROM core.community_post_likes l WHERE l.post_id=p.id AND l.user_id=sqlc.arg(viewer)::text::uuid),
 'images',ARRAY(SELECT jsonb_build_object('media_asset_id',m.id,'mime_type',m.mime_type,'size_bytes',m.size_bytes)
 FROM core.community_post_images i JOIN core.media_assets m ON m.id=i.media_asset_id WHERE i.post_id=p.id AND m.state='active'
    ORDER BY i.sort_order)) END
)::jsonb
 FROM core.community_posts p JOIN core.schools s ON s.id=p.school_id LEFT JOIN core.campuses c ON c.id=p.campus_id
    JOIN identity.users u ON u.id=p.author_id WHERE p.short_code=sqlc.arg(code)::text AND p.state='published' AND s.status='active';

-- name: AdminCommunityPostDetail :one
SELECT (to_jsonb(p)-'school_slug'-'author_id'-'search_tsv'||jsonb_build_object('school',s.slug,'campus',coalesce(c.slug,''),'mine',
    p.author_id=sqlc.arg(viewer)::text::uuid,
 'anonymous_label',CASE WHEN p.anonymous THEN right(p.id::text,8) END,
 'author',CASE WHEN NOT p.anonymous AND u.status='active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now())
 THEN jsonb_build_object('username',u.username,'display_name',u.display_name,'avatar_url',
 CASE WHEN u.privacy_settings->>'show_avatar'='true' THEN CASE WHEN u.avatar_asset_id IS NOT NULL THEN '/api/v1/users/' || u.username || '/avatar' ELSE u.avatar_url END ELSE '' END) END,
 'unavailable_reason',CASE WHEN NOT core.community_link_available(p.school_id,p.linked_kind,
    p.linked_id,p.linked_ext_available) THEN 'linked_target_unavailable' END,
 'mutual_aid',p.mutual_aid,
 'linked_title',CASE p.linked_kind
   WHEN 'course' THEN (SELECT name FROM core.courses WHERE id=p.linked_id)
   WHEN 'teacher' THEN (SELECT name FROM core.teachers WHERE id=p.linked_id)
   WHEN 'resource' THEN (SELECT title FROM core.resources WHERE id=p.linked_id) END,
 'linked_short_code',CASE p.linked_kind
   WHEN 'course' THEN (SELECT short_code FROM core.courses WHERE id=p.linked_id)
   WHEN 'teacher' THEN (SELECT short_code FROM core.teachers WHERE id=p.linked_id)
   WHEN 'resource' THEN (SELECT short_code FROM core.resources WHERE id=p.linked_id) END,
 'liked',EXISTS(SELECT FROM core.community_post_likes l WHERE l.post_id=p.id AND l.user_id=sqlc.arg(viewer)::text::uuid),
 'images',ARRAY(SELECT jsonb_build_object('media_asset_id',m.id,'mime_type',m.mime_type,'size_bytes',m.size_bytes)
 FROM core.community_post_images i JOIN core.media_assets m ON m.id=i.media_asset_id WHERE i.post_id=p.id AND m.state='active'
    ORDER BY i.sort_order))
)::jsonb
 FROM core.community_posts p JOIN core.schools s ON s.id=p.school_id LEFT JOIN core.campuses c ON c.id=p.campus_id
    JOIN identity.users u ON u.id=p.author_id WHERE p.id=sqlc.arg(id)::text::uuid;

-- name: ListCommunityPostsPublic :many
SELECT (to_jsonb(p)-'school_slug'-'author_id'-'search_tsv'||jsonb_build_object('school',s.slug,'campus',coalesce(c.slug,''),'mine',
    p.author_id=sqlc.arg(viewer)::text::uuid,
 'anonymous_label',CASE WHEN p.anonymous THEN right(p.id::text,8) END,
 'author',CASE WHEN NOT p.anonymous AND u.status='active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now())
 THEN jsonb_build_object('username',u.username,'display_name',u.display_name,'avatar_url',
 CASE WHEN u.privacy_settings->>'show_avatar'='true' THEN CASE WHEN u.avatar_asset_id IS NOT NULL THEN '/api/v1/users/' || u.username || '/avatar' ELSE u.avatar_url END ELSE '' END) END,
 'unavailable_reason',CASE WHEN NOT core.community_link_available(p.school_id,p.linked_kind,
    p.linked_id,p.linked_ext_available) THEN 'linked_target_unavailable' END,
 'mutual_aid',CASE WHEN p.author_id=sqlc.arg(viewer)::text::uuid THEN p.mutual_aid ELSE p.mutual_aid-'contact_hint' END,
 'linked_title',CASE p.linked_kind
   WHEN 'course' THEN (SELECT name FROM core.courses WHERE id=p.linked_id)
   WHEN 'teacher' THEN (SELECT name FROM core.teachers WHERE id=p.linked_id)
   WHEN 'resource' THEN (SELECT title FROM core.resources WHERE id=p.linked_id) END,
 'linked_short_code',CASE p.linked_kind
   WHEN 'course' THEN (SELECT short_code FROM core.courses WHERE id=p.linked_id)
   WHEN 'teacher' THEN (SELECT short_code FROM core.teachers WHERE id=p.linked_id)
   WHEN 'resource' THEN (SELECT short_code FROM core.resources WHERE id=p.linked_id) END,
 'liked',EXISTS(SELECT FROM core.community_post_likes l WHERE l.post_id=p.id AND l.user_id=sqlc.arg(viewer)::text::uuid),
 'images',ARRAY(SELECT jsonb_build_object('media_asset_id',m.id,'mime_type',m.mime_type,'size_bytes',m.size_bytes)
 FROM core.community_post_images i JOIN core.media_assets m ON m.id=i.media_asset_id WHERE i.post_id=p.id AND m.state='active'
    ORDER BY i.sort_order))
)::jsonb
 FROM core.visible_community_posts p JOIN core.schools s ON s.id=p.school_id LEFT JOIN core.campuses c ON c.id=p.campus_id
    JOIN identity.users u ON u.id=p.author_id WHERE s.slug=sqlc.arg(school)::text AND (sqlc.arg(campus)::text=''
    OR c.slug=sqlc.arg(campus)::text) AND (sqlc.arg(zone)::text='' OR p.zone=sqlc.arg(zone)::text) AND (sqlc.arg(channel)::text=''
    OR p.channel=sqlc.arg(channel)::text)
 AND (sqlc.arg(linked_kind)::text='' OR p.linked_kind=sqlc.arg(linked_kind)::text) AND (sqlc.arg(linked_id)::text=''
    OR p.linked_id=nullif(sqlc.arg(linked_id)::text,'')::uuid)
 AND (sqlc.arg(last_id)::text='' OR (p.pinned,p.id)<(sqlc.arg(pinned)::boolean,nullif(sqlc.arg(last_id)::text,'')::uuid))
    ORDER BY p.pinned DESC,p.id DESC LIMIT sqlc.arg(page_size)::int;

-- name: ListCommunityPostsPublicSearch :many
SELECT (to_jsonb(p)-'school_slug'-'author_id'-'search_tsv'||jsonb_build_object('school',s.slug,'campus',coalesce(c.slug,''),'mine',
    p.author_id=sqlc.arg(viewer)::text::uuid,
 'anonymous_label',CASE WHEN p.anonymous THEN right(p.id::text,8) END,
 'author',CASE WHEN NOT p.anonymous AND u.status='active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now())
 THEN jsonb_build_object('username',u.username,'display_name',u.display_name,'avatar_url',
 CASE WHEN u.privacy_settings->>'show_avatar'='true' THEN CASE WHEN u.avatar_asset_id IS NOT NULL THEN '/api/v1/users/' || u.username || '/avatar' ELSE u.avatar_url END ELSE '' END) END,
 'unavailable_reason',CASE WHEN NOT core.community_link_available(p.school_id,p.linked_kind,
    p.linked_id,p.linked_ext_available) THEN 'linked_target_unavailable' END,
 'mutual_aid',CASE WHEN p.author_id=sqlc.arg(viewer)::text::uuid THEN p.mutual_aid ELSE p.mutual_aid-'contact_hint' END,
 'linked_title',CASE p.linked_kind
   WHEN 'course' THEN (SELECT name FROM core.courses WHERE id=p.linked_id)
   WHEN 'teacher' THEN (SELECT name FROM core.teachers WHERE id=p.linked_id)
   WHEN 'resource' THEN (SELECT title FROM core.resources WHERE id=p.linked_id) END,
 'linked_short_code',CASE p.linked_kind
   WHEN 'course' THEN (SELECT short_code FROM core.courses WHERE id=p.linked_id)
   WHEN 'teacher' THEN (SELECT short_code FROM core.teachers WHERE id=p.linked_id)
   WHEN 'resource' THEN (SELECT short_code FROM core.resources WHERE id=p.linked_id) END,
 'liked',EXISTS(SELECT FROM core.community_post_likes l WHERE l.post_id=p.id AND l.user_id=sqlc.arg(viewer)::text::uuid),
 'images',ARRAY(SELECT jsonb_build_object('media_asset_id',m.id,'mime_type',m.mime_type,'size_bytes',m.size_bytes)
 FROM core.community_post_images i JOIN core.media_assets m ON m.id=i.media_asset_id WHERE i.post_id=p.id AND m.state='active'
    ORDER BY i.sort_order))
)::jsonb
 FROM core.visible_community_posts p JOIN core.schools s ON s.id=p.school_id LEFT JOIN core.campuses c ON c.id=p.campus_id
    JOIN identity.users u ON u.id=p.author_id WHERE s.slug=sqlc.arg(school)::text AND (sqlc.arg(campus)::text=''
    OR c.slug=sqlc.arg(campus)::text) AND (sqlc.arg(zone)::text='' OR p.zone=sqlc.arg(zone)::text) AND (sqlc.arg(channel)::text=''
    OR p.channel=sqlc.arg(channel)::text)
 AND (sqlc.arg(linked_kind)::text='' OR p.linked_kind=sqlc.arg(linked_kind)::text) AND (sqlc.arg(linked_id)::text=''
    OR p.linked_id=nullif(sqlc.arg(linked_id)::text,'')::uuid)
 AND ((core.search_tokens(ARRAY[p.short_code,p.title,p.body] || p.tags) @> core.search_query_tokens(ARRAY[sqlc.arg(query)::text])
      AND NOT EXISTS (SELECT FROM unnest(regexp_split_to_array(sqlc.arg(query)::text, '\s+')) AS term
              WHERE strpos(lower(core.join_text(ARRAY[p.short_code,p.title,p.body] || p.tags)), lower(term))=0))
      OR (length(sqlc.arg(query)::text)>=3 AND sqlc.arg(query)::text OPERATOR(extensions.<%) core.join_text(ARRAY[p.short_code,
    p.title,p.body] || p.tags))
      OR p.search_tsv @@ plainto_tsquery('simple',sqlc.arg(query)::text))

 AND (sqlc.arg(last_id)::text='' OR (p.pinned,p.id)<(sqlc.arg(pinned)::boolean,nullif(sqlc.arg(last_id)::text,'')::uuid))
    ORDER BY p.pinned DESC,p.id DESC LIMIT sqlc.arg(page_size)::int;

-- name: ListCommunityPostsMine :many
SELECT (to_jsonb(p)-'school_slug'-'author_id'-'search_tsv'||jsonb_build_object('school',s.slug,'campus',coalesce(c.slug,''),'mine',
    p.author_id=sqlc.arg(viewer)::text::uuid,
 'anonymous_label',CASE WHEN p.anonymous THEN right(p.id::text,8) END,
 'author',CASE WHEN NOT p.anonymous AND u.status='active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now())
 THEN jsonb_build_object('username',u.username,'display_name',u.display_name,'avatar_url',
 CASE WHEN u.privacy_settings->>'show_avatar'='true' THEN CASE WHEN u.avatar_asset_id IS NOT NULL THEN '/api/v1/users/' || u.username || '/avatar' ELSE u.avatar_url END ELSE '' END) END,
 'unavailable_reason',CASE WHEN NOT core.community_link_available(p.school_id,p.linked_kind,
    p.linked_id,p.linked_ext_available) THEN 'linked_target_unavailable' END,
 'mutual_aid',p.mutual_aid,
 'linked_title',CASE p.linked_kind
   WHEN 'course' THEN (SELECT name FROM core.courses WHERE id=p.linked_id)
   WHEN 'teacher' THEN (SELECT name FROM core.teachers WHERE id=p.linked_id)
   WHEN 'resource' THEN (SELECT title FROM core.resources WHERE id=p.linked_id) END,
 'linked_short_code',CASE p.linked_kind
   WHEN 'course' THEN (SELECT short_code FROM core.courses WHERE id=p.linked_id)
   WHEN 'teacher' THEN (SELECT short_code FROM core.teachers WHERE id=p.linked_id)
   WHEN 'resource' THEN (SELECT short_code FROM core.resources WHERE id=p.linked_id) END,
 'liked',EXISTS(SELECT FROM core.community_post_likes l WHERE l.post_id=p.id AND l.user_id=sqlc.arg(viewer)::text::uuid),
 'images',ARRAY(SELECT jsonb_build_object('media_asset_id',m.id,'mime_type',m.mime_type,'size_bytes',m.size_bytes)
 FROM core.community_post_images i JOIN core.media_assets m ON m.id=i.media_asset_id WHERE i.post_id=p.id AND m.state='active'
    ORDER BY i.sort_order))
)::jsonb
 FROM core.community_posts p JOIN core.schools s ON s.id=p.school_id LEFT JOIN core.campuses c ON c.id=p.campus_id
    JOIN identity.users u ON u.id=p.author_id WHERE p.author_id=sqlc.arg(viewer)::text::uuid AND (sqlc.arg(campus)::text=''
    OR c.slug=sqlc.arg(campus)::text) AND (sqlc.arg(zone)::text='' OR p.zone=sqlc.arg(zone)::text) AND (sqlc.arg(channel)::text=''
    OR p.channel=sqlc.arg(channel)::text)
 AND (sqlc.arg(linked_kind)::text='' OR p.linked_kind=sqlc.arg(linked_kind)::text) AND (sqlc.arg(linked_id)::text=''
    OR p.linked_id=nullif(sqlc.arg(linked_id)::text,'')::uuid)
 AND (sqlc.arg(last_id)::text='' OR (p.pinned,p.id)<(sqlc.arg(pinned)::boolean,nullif(sqlc.arg(last_id)::text,'')::uuid))
    ORDER BY p.pinned DESC,p.id DESC LIMIT sqlc.arg(page_size)::int;

-- name: ListCommunityPostsMineSearch :many
SELECT (to_jsonb(p)-'school_slug'-'author_id'-'search_tsv'||jsonb_build_object('school',s.slug,'campus',coalesce(c.slug,''),'mine',
    p.author_id=sqlc.arg(viewer)::text::uuid,
 'anonymous_label',CASE WHEN p.anonymous THEN right(p.id::text,8) END,
 'author',CASE WHEN NOT p.anonymous AND u.status='active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now())
 THEN jsonb_build_object('username',u.username,'display_name',u.display_name,'avatar_url',
 CASE WHEN u.privacy_settings->>'show_avatar'='true' THEN CASE WHEN u.avatar_asset_id IS NOT NULL THEN '/api/v1/users/' || u.username || '/avatar' ELSE u.avatar_url END ELSE '' END) END,
 'unavailable_reason',CASE WHEN NOT core.community_link_available(p.school_id,p.linked_kind,
    p.linked_id,p.linked_ext_available) THEN 'linked_target_unavailable' END,
 'mutual_aid',p.mutual_aid,
 'linked_title',CASE p.linked_kind
   WHEN 'course' THEN (SELECT name FROM core.courses WHERE id=p.linked_id)
   WHEN 'teacher' THEN (SELECT name FROM core.teachers WHERE id=p.linked_id)
   WHEN 'resource' THEN (SELECT title FROM core.resources WHERE id=p.linked_id) END,
 'linked_short_code',CASE p.linked_kind
   WHEN 'course' THEN (SELECT short_code FROM core.courses WHERE id=p.linked_id)
   WHEN 'teacher' THEN (SELECT short_code FROM core.teachers WHERE id=p.linked_id)
   WHEN 'resource' THEN (SELECT short_code FROM core.resources WHERE id=p.linked_id) END,
 'liked',EXISTS(SELECT FROM core.community_post_likes l WHERE l.post_id=p.id AND l.user_id=sqlc.arg(viewer)::text::uuid),
 'images',ARRAY(SELECT jsonb_build_object('media_asset_id',m.id,'mime_type',m.mime_type,'size_bytes',m.size_bytes)
 FROM core.community_post_images i JOIN core.media_assets m ON m.id=i.media_asset_id WHERE i.post_id=p.id AND m.state='active'
    ORDER BY i.sort_order))
)::jsonb
 FROM core.community_posts p JOIN core.schools s ON s.id=p.school_id LEFT JOIN core.campuses c ON c.id=p.campus_id
    JOIN identity.users u ON u.id=p.author_id WHERE p.author_id=sqlc.arg(viewer)::text::uuid AND (sqlc.arg(campus)::text=''
    OR c.slug=sqlc.arg(campus)::text) AND (sqlc.arg(zone)::text='' OR p.zone=sqlc.arg(zone)::text) AND (sqlc.arg(channel)::text=''
    OR p.channel=sqlc.arg(channel)::text)
 AND (sqlc.arg(linked_kind)::text='' OR p.linked_kind=sqlc.arg(linked_kind)::text) AND (sqlc.arg(linked_id)::text=''
    OR p.linked_id=nullif(sqlc.arg(linked_id)::text,'')::uuid)
 AND ((core.search_tokens(ARRAY[p.short_code,p.title,p.body] || p.tags) @> core.search_query_tokens(ARRAY[sqlc.arg(query)::text])
      AND NOT EXISTS (SELECT FROM unnest(regexp_split_to_array(sqlc.arg(query)::text, '\s+')) AS term
              WHERE strpos(lower(core.join_text(ARRAY[p.short_code,p.title,p.body] || p.tags)), lower(term))=0))
      OR (length(sqlc.arg(query)::text)>=3 AND sqlc.arg(query)::text OPERATOR(extensions.<%) core.join_text(ARRAY[p.short_code,
    p.title,p.body] || p.tags))
      OR p.search_tsv @@ plainto_tsquery('simple',sqlc.arg(query)::text))

 AND (sqlc.arg(last_id)::text='' OR (p.pinned,p.id)<(sqlc.arg(pinned)::boolean,nullif(sqlc.arg(last_id)::text,'')::uuid))
    ORDER BY p.pinned DESC,p.id DESC LIMIT sqlc.arg(page_size)::int;

-- name: ListCommunityPostsAdmin :many
SELECT (to_jsonb(p)-'school_slug'-'author_id'-'search_tsv'||jsonb_build_object('school',s.slug,'campus',coalesce(c.slug,''),'mine',
    p.author_id=sqlc.arg(viewer)::text::uuid,
 'anonymous_label',CASE WHEN p.anonymous THEN right(p.id::text,8) END,
 'author',CASE WHEN NOT p.anonymous AND u.status='active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now())
 THEN jsonb_build_object('username',u.username,'display_name',u.display_name,'avatar_url',
 CASE WHEN u.privacy_settings->>'show_avatar'='true' THEN CASE WHEN u.avatar_asset_id IS NOT NULL THEN '/api/v1/users/' || u.username || '/avatar' ELSE u.avatar_url END ELSE '' END) END,
 'unavailable_reason',CASE WHEN NOT core.community_link_available(p.school_id,p.linked_kind,
    p.linked_id,p.linked_ext_available) THEN 'linked_target_unavailable' END,
 'mutual_aid',p.mutual_aid,
 'linked_title',CASE p.linked_kind
   WHEN 'course' THEN (SELECT name FROM core.courses WHERE id=p.linked_id)
   WHEN 'teacher' THEN (SELECT name FROM core.teachers WHERE id=p.linked_id)
   WHEN 'resource' THEN (SELECT title FROM core.resources WHERE id=p.linked_id) END,
 'linked_short_code',CASE p.linked_kind
   WHEN 'course' THEN (SELECT short_code FROM core.courses WHERE id=p.linked_id)
   WHEN 'teacher' THEN (SELECT short_code FROM core.teachers WHERE id=p.linked_id)
   WHEN 'resource' THEN (SELECT short_code FROM core.resources WHERE id=p.linked_id) END,
 'liked',EXISTS(SELECT FROM core.community_post_likes l WHERE l.post_id=p.id AND l.user_id=sqlc.arg(viewer)::text::uuid),
 'images',ARRAY(SELECT jsonb_build_object('media_asset_id',m.id,'mime_type',m.mime_type,'size_bytes',m.size_bytes)
 FROM core.community_post_images i JOIN core.media_assets m ON m.id=i.media_asset_id WHERE i.post_id=p.id AND m.state='active'
    ORDER BY i.sort_order))
)::jsonb
 FROM core.community_posts p JOIN core.schools s ON s.id=p.school_id LEFT JOIN core.campuses c ON c.id=p.campus_id
    JOIN identity.users u ON u.id=p.author_id WHERE (sqlc.arg(school)::text='' OR s.slug=sqlc.arg(school)::text)
    AND (sqlc.arg(campus)::text='' OR c.slug=sqlc.arg(campus)::text) AND (sqlc.arg(zone)::text='' OR p.zone=sqlc.arg(zone)::text)
    AND (sqlc.arg(channel)::text='' OR p.channel=sqlc.arg(channel)::text)
 AND (sqlc.arg(linked_kind)::text='' OR p.linked_kind=sqlc.arg(linked_kind)::text) AND (sqlc.arg(linked_id)::text=''
    OR p.linked_id=nullif(sqlc.arg(linked_id)::text,'')::uuid) AND (sqlc.arg(state)::text='' OR p.state=sqlc.arg(state)::text)
    AND (sqlc.arg(post)::text='' OR p.id=nullif(sqlc.arg(post)::text,'')::uuid)
 AND (sqlc.arg(last_id)::text='' OR (p.pinned,p.id)<(sqlc.arg(pinned)::boolean,nullif(sqlc.arg(last_id)::text,'')::uuid))
    ORDER BY p.pinned DESC,p.id DESC LIMIT sqlc.arg(page_size)::int;

-- name: ListCommunityPostsAdminSearch :many
SELECT (to_jsonb(p)-'school_slug'-'author_id'-'search_tsv'||jsonb_build_object('school',s.slug,'campus',coalesce(c.slug,''),'mine',
    p.author_id=sqlc.arg(viewer)::text::uuid,
 'anonymous_label',CASE WHEN p.anonymous THEN right(p.id::text,8) END,
 'author',CASE WHEN NOT p.anonymous AND u.status='active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now())
 THEN jsonb_build_object('username',u.username,'display_name',u.display_name,'avatar_url',
 CASE WHEN u.privacy_settings->>'show_avatar'='true' THEN CASE WHEN u.avatar_asset_id IS NOT NULL THEN '/api/v1/users/' || u.username || '/avatar' ELSE u.avatar_url END ELSE '' END) END,
 'unavailable_reason',CASE WHEN NOT core.community_link_available(p.school_id,p.linked_kind,
    p.linked_id,p.linked_ext_available) THEN 'linked_target_unavailable' END,
 'mutual_aid',p.mutual_aid,
 'linked_title',CASE p.linked_kind
   WHEN 'course' THEN (SELECT name FROM core.courses WHERE id=p.linked_id)
   WHEN 'teacher' THEN (SELECT name FROM core.teachers WHERE id=p.linked_id)
   WHEN 'resource' THEN (SELECT title FROM core.resources WHERE id=p.linked_id) END,
 'linked_short_code',CASE p.linked_kind
   WHEN 'course' THEN (SELECT short_code FROM core.courses WHERE id=p.linked_id)
   WHEN 'teacher' THEN (SELECT short_code FROM core.teachers WHERE id=p.linked_id)
   WHEN 'resource' THEN (SELECT short_code FROM core.resources WHERE id=p.linked_id) END,
 'liked',EXISTS(SELECT FROM core.community_post_likes l WHERE l.post_id=p.id AND l.user_id=sqlc.arg(viewer)::text::uuid),
 'images',ARRAY(SELECT jsonb_build_object('media_asset_id',m.id,'mime_type',m.mime_type,'size_bytes',m.size_bytes)
 FROM core.community_post_images i JOIN core.media_assets m ON m.id=i.media_asset_id WHERE i.post_id=p.id AND m.state='active'
    ORDER BY i.sort_order))
)::jsonb
 FROM core.community_posts p JOIN core.schools s ON s.id=p.school_id LEFT JOIN core.campuses c ON c.id=p.campus_id
    JOIN identity.users u ON u.id=p.author_id WHERE (sqlc.arg(school)::text='' OR s.slug=sqlc.arg(school)::text)
    AND (sqlc.arg(campus)::text='' OR c.slug=sqlc.arg(campus)::text) AND (sqlc.arg(zone)::text='' OR p.zone=sqlc.arg(zone)::text)
    AND (sqlc.arg(channel)::text='' OR p.channel=sqlc.arg(channel)::text)
 AND (sqlc.arg(linked_kind)::text='' OR p.linked_kind=sqlc.arg(linked_kind)::text) AND (sqlc.arg(linked_id)::text=''
    OR p.linked_id=nullif(sqlc.arg(linked_id)::text,'')::uuid) AND (sqlc.arg(state)::text='' OR p.state=sqlc.arg(state)::text)
    AND (sqlc.arg(post)::text='' OR p.id=nullif(sqlc.arg(post)::text,'')::uuid)
 AND ((core.search_tokens(ARRAY[p.short_code,p.title,p.body] || p.tags) @> core.search_query_tokens(ARRAY[sqlc.arg(query)::text])
      AND NOT EXISTS (SELECT FROM unnest(regexp_split_to_array(sqlc.arg(query)::text, '\s+')) AS term
              WHERE strpos(lower(core.join_text(ARRAY[p.short_code,p.title,p.body] || p.tags)), lower(term))=0))
      OR (length(sqlc.arg(query)::text)>=3 AND sqlc.arg(query)::text OPERATOR(extensions.<%) core.join_text(ARRAY[p.short_code,
    p.title,p.body] || p.tags))
      OR p.search_tsv @@ plainto_tsquery('simple',sqlc.arg(query)::text))

 AND (sqlc.arg(last_id)::text='' OR (p.pinned,p.id)<(sqlc.arg(pinned)::boolean,nullif(sqlc.arg(last_id)::text,'')::uuid))
    ORDER BY p.pinned DESC,p.id DESC LIMIT sqlc.arg(page_size)::int;

-- name: ListCommunityCommentsPublic :many
SELECT (to_jsonb(x)-'author_id'||jsonb_build_object('school',s.slug,'campus',coalesce(c.slug,''),'mine',
    x.author_id=sqlc.arg(viewer)::text::uuid,
 'anonymous_label',CASE WHEN x.anonymous THEN right(x.id::text,8) END,
 'author',CASE WHEN NOT x.anonymous AND u.status='active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now())
 THEN jsonb_build_object('username',u.username,'display_name',u.display_name,'avatar_url',
 CASE WHEN u.privacy_settings->>'show_avatar'='true' THEN CASE WHEN u.avatar_asset_id IS NOT NULL THEN '/api/v1/users/' || u.username || '/avatar' ELSE u.avatar_url END ELSE '' END) END,'short_code',p.short_code,
 'is_post_author',x.author_id=p.author_id AND x.anonymous=p.anonymous AND u.status='active' AND (u.closure_effective_at IS NULL
    OR u.closure_effective_at>now()))
)::jsonb FROM core.community_comments x JOIN core.community_posts p ON p.id=x.post_id  JOIN core.schools s ON s.id=x.school_id LEFT
    JOIN core.campuses c ON c.id=x.campus_id JOIN identity.users u ON u.id=x.author_id WHERE p.short_code=sqlc.arg(code)::text
    AND x.state='published' AND EXISTS(SELECT FROM core.visible_community_posts vp WHERE vp.id=p.id)
 AND (sqlc.arg(last_id)::text='' OR x.id>nullif(sqlc.arg(last_id)::text,'')::uuid) ORDER BY x.id ASC LIMIT sqlc.arg(page_size)::int;

-- name: ListCommunityCommentsModerated :many
SELECT (to_jsonb(x)-'author_id'||jsonb_build_object('school',s.slug,'campus',coalesce(c.slug,''),'mine',
    x.author_id=sqlc.arg(viewer)::text::uuid,
 'anonymous_label',CASE WHEN x.anonymous THEN right(x.id::text,8) END,
 'author',CASE WHEN NOT x.anonymous AND u.status='active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now())
 THEN jsonb_build_object('username',u.username,'display_name',u.display_name,'avatar_url',
 CASE WHEN u.privacy_settings->>'show_avatar'='true' THEN CASE WHEN u.avatar_asset_id IS NOT NULL THEN '/api/v1/users/' || u.username || '/avatar' ELSE u.avatar_url END ELSE '' END) END,'short_code',p.short_code,
 'is_post_author',x.author_id=p.author_id AND x.anonymous=p.anonymous AND u.status='active' AND (u.closure_effective_at IS NULL
    OR u.closure_effective_at>now()))
)::jsonb FROM core.community_comments x JOIN core.community_posts p ON p.id=x.post_id  JOIN core.schools s ON s.id=x.school_id LEFT
    JOIN core.campuses c ON c.id=x.campus_id JOIN identity.users u ON u.id=x.author_id WHERE p.short_code=sqlc.arg(code)::text
    AND x.author_id=sqlc.arg(viewer)::text::uuid AND x.state IN ('hidden','removed') AND EXISTS(SELECT
    FROM core.visible_community_posts vp WHERE vp.id=p.id)
 AND (sqlc.arg(last_id)::text='' OR x.id>nullif(sqlc.arg(last_id)::text,'')::uuid) ORDER BY x.id ASC LIMIT sqlc.arg(page_size)::int;

-- name: ListCommunityCommentsAdmin :many
SELECT (to_jsonb(x)-'author_id'||jsonb_build_object('school',s.slug,'campus',coalesce(c.slug,''),'mine',
    x.author_id=sqlc.arg(viewer)::text::uuid,
 'anonymous_label',CASE WHEN x.anonymous THEN right(x.id::text,8) END,
 'author',CASE WHEN NOT x.anonymous AND u.status='active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now())
 THEN jsonb_build_object('username',u.username,'display_name',u.display_name,'avatar_url',
 CASE WHEN u.privacy_settings->>'show_avatar'='true' THEN CASE WHEN u.avatar_asset_id IS NOT NULL THEN '/api/v1/users/' || u.username || '/avatar' ELSE u.avatar_url END ELSE '' END) END,'short_code',p.short_code,
 'is_post_author',x.author_id=p.author_id AND x.anonymous=p.anonymous AND u.status='active' AND (u.closure_effective_at IS NULL
    OR u.closure_effective_at>now()))
)::jsonb FROM core.community_comments x JOIN core.community_posts p ON p.id=x.post_id  JOIN core.schools s ON s.id=x.school_id LEFT
    JOIN core.campuses c ON c.id=x.campus_id JOIN identity.users u ON u.id=x.author_id WHERE (sqlc.arg(school)::text=''
    OR s.slug=sqlc.arg(school)::text) AND (sqlc.arg(campus)::text='' OR c.slug=sqlc.arg(campus)::text) AND (sqlc.arg(state)::text=''
    OR x.state=sqlc.arg(state)::text)
 AND (sqlc.arg(query)::text='' OR strpos(lower(x.body),lower(sqlc.arg(query)::text))>0) AND (sqlc.arg(post)::text=''
    OR x.post_id=nullif(sqlc.arg(post)::text,'')::uuid)
 AND (sqlc.arg(zone)::text='' OR p.zone=sqlc.arg(zone)::text) AND (sqlc.arg(channel)::text='' OR p.channel=sqlc.arg(channel)::text)
    AND (sqlc.arg(linked_kind)::text='' OR p.linked_kind=sqlc.arg(linked_kind)::text)
 AND (sqlc.arg(linked_id)::text='' OR p.linked_id=nullif(sqlc.arg(linked_id)::text,'')::uuid)

 AND (sqlc.arg(last_id)::text='' OR x.id>nullif(sqlc.arg(last_id)::text,'')::uuid) ORDER BY x.id ASC LIMIT sqlc.arg(page_size)::int;

-- name: LockExpiredCommunityImages :many
SELECT p.id::text AS id FROM core.community_posts p
WHERE p.state='removed' AND p.removed_at<=now()-sqlc.arg(retention)::interval
  AND EXISTS (SELECT FROM core.community_post_images i WHERE i.post_id=p.id)
  AND NOT EXISTS (SELECT FROM platform.moderation_tasks t WHERE t.module='community'
    AND t.target_id=p.id AND t.content_kind='community_post_appeal' AND t.state='waiting')
ORDER BY p.removed_at,p.id LIMIT sqlc.arg(batch_size) FOR UPDATE OF p SKIP LOCKED;

-- Check again in a new statement snapshot after taking the same post locks as appeals.
-- name: DetachExpiredCommunityImages :many
DELETE FROM core.community_post_images i
WHERE i.post_id=ANY(sqlc.arg(ids)::text[]::uuid[])
  AND NOT EXISTS (SELECT FROM platform.moderation_tasks t WHERE t.module='community'
    AND t.target_id=i.post_id AND t.content_kind='community_post_appeal' AND t.state='waiting')
RETURNING i.post_id::text;

-- name: ClosingCommunityLinks :many
SELECT school_id::text AS school_id,id::text AS id,linked_kind,linked_id::text AS linked_id
FROM core.community_posts
WHERE author_id=sqlc.arg(uid)::text::uuid AND state='published' AND (zone='mutual_aid' OR channel='market')
  AND linked_id IS NOT NULL
ORDER BY school_id,linked_kind,linked_id,id;
