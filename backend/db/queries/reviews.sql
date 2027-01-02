-- name: Terms :one
SELECT coalesce(jsonb_agg(t ORDER BY t.order_key DESC,t.starts_on DESC,t.id) FILTER (WHERE t.id IS NOT NULL),'[]')::jsonb
FROM core.schools s LEFT JOIN core.terms t ON t.school_id=s.id AND (sqlc.arg(admin)::bool OR t.status='active')
WHERE s.slug = sqlc.arg(school) AND (sqlc.arg(admin)::bool OR s.status='active') GROUP BY s.id;

-- name: CreateTerm :one
INSERT INTO core.terms (school_id,code,name,starts_on,ends_on,status,order_key)
SELECT s.id,sqlc.arg(code),sqlc.arg(name),sqlc.arg(starts)::text::date,sqlc.arg(ends)::text::date,sqlc.arg(status),core.term_order(sqlc.arg(code)) FROM core.schools s WHERE s.slug = sqlc.arg(school)
RETURNING to_jsonb(terms.*)::jsonb;

-- name: LockTerm :one
SELECT to_jsonb(t)::jsonb FROM core.terms t JOIN core.schools s ON s.id=t.school_id
WHERE s.slug = sqlc.arg(school) AND t.id = sqlc.arg(id)::text::uuid FOR UPDATE OF t;

-- name: UpdateTerm :one
UPDATE core.terms SET order_key=CASE WHEN code=sqlc.arg(code) THEN order_key ELSE core.term_order(sqlc.arg(code)) END,code = sqlc.arg(code),name = sqlc.arg(name),starts_on = sqlc.arg(starts)::text::date,ends_on = sqlc.arg(ends)::text::date,
 status = sqlc.arg(status),revision=revision+1,updated_at=now() WHERE id = sqlc.arg(id)::text::uuid RETURNING to_jsonb(terms.*)::jsonb;

-- name: ReviewTarget :one
WITH targets AS (
    SELECT c.id,c.school_id,c.campus_id,c.short_code,(SELECT x.course_kind FROM core.courses x WHERE x.id=c.id) AS course_kind FROM core.visible_courses c
    WHERE sqlc.arg(kind)::text='course' AND c.status='active'
    UNION ALL
    SELECT t.id,t.school_id,t.campus_id,t.short_code,'teacher'::text AS course_kind FROM core.visible_teachers t
    WHERE sqlc.arg(kind)::text='teacher' AND t.status='active'
)
SELECT t.course_kind::text AS course_kind,t.id::text AS id,s.id::text AS school_id,coalesce(t.campus_id::text,'')::text AS campus_id,
 coalesce(cp.slug,'')::text AS campus
FROM targets t JOIN core.schools s ON s.id=t.school_id LEFT JOIN core.campuses cp ON cp.id=t.campus_id
WHERE s.slug = sqlc.arg(school) AND s.status='active'
AND (sqlc.arg(id)::text='' OR t.id=nullif(sqlc.arg(id),'')::uuid) AND (sqlc.arg(code)::text='' OR t.short_code = sqlc.arg(code));

-- name: CourseReviewOptions :many
WITH eligible AS (
 SELECT unnest(v.term_ids) AS term_id,v.teacher_id FROM core.directory_variants v
 JOIN core.catalog_directory_policies p ON p.school_id=v.school_id AND p.active_edition_id=v.edition_id AND p.mode='governed'
 WHERE v.school_id=sqlc.arg(sid)::text::uuid AND v.course_id=sqlc.arg(course)::text::uuid
 UNION ALL
 SELECT tc.term_id,ca.teacher_id FROM core.term_courses tc
 LEFT JOIN core.course_classes cc ON cc.term_course_id=tc.id AND cc.status='active'
 LEFT JOIN core.effective_class_assignments ca ON ca.class_id=cc.id AND ca.role='instructor'
 WHERE tc.school_id=sqlc.arg(sid)::text::uuid AND tc.course_id=sqlc.arg(course)::text::uuid AND tc.status='active'
 AND NOT EXISTS(SELECT FROM core.catalog_directory_policies p WHERE p.school_id=tc.school_id AND p.mode='governed')
)
SELECT to_jsonb(tm)::jsonb AS term,
 coalesce(array_agg(DISTINCT t.id::text ORDER BY t.id::text) FILTER(WHERE t.id IS NOT NULL),'{}')::text[] AS teachers
FROM eligible e JOIN core.terms tm ON tm.id=e.term_id AND tm.school_id=sqlc.arg(sid)::text::uuid
LEFT JOIN core.visible_teachers t ON t.id=e.teacher_id AND t.school_id=tm.school_id
WHERE tm.status='active' AND tm.starts_on<=CURRENT_DATE
 AND (sqlc.arg(term)::text='' OR tm.id=nullif(sqlc.arg(term),'')::uuid)
GROUP BY tm.id ORDER BY tm.order_key DESC,tm.starts_on DESC,tm.id;

-- name: MatchesSportsEnrollment :one
SELECT EXISTS(SELECT FROM core.course_classes cc JOIN core.term_courses tc ON tc.id=cc.term_course_id
 JOIN core.catalog_sports_codes sc ON sc.school_id=cc.school_id AND sc.source_code=cc.sports_project_code
 JOIN core.catalog_directory_policies p ON p.school_id=sc.school_id AND p.mode='governed'
 JOIN core.directory_variants v ON v.school_id=p.school_id AND v.edition_id=p.active_edition_id AND v.course_id=sc.project_id
 WHERE cc.school_id=sqlc.arg(sid)::text::uuid AND cc.id=sqlc.arg(class_id)::text::uuid AND cc.status='active'
 AND tc.course_id=sqlc.arg(source)::text::uuid AND tc.term_id=sqlc.arg(term)::text::uuid AND tc.status='active'
 AND sc.project_id=sqlc.arg(project)::text::uuid AND cc.id=ANY(v.class_ids) AND v.teacher_id IS NOT NULL)::bool;

-- name: EnrolledInstructors :many
SELECT t.id::text FROM core.effective_class_assignments a JOIN core.visible_teachers t ON t.id=a.teacher_id
WHERE a.school_id=sqlc.arg(sid)::text::uuid AND a.class_id=sqlc.arg(class_id)::text::uuid AND a.role='instructor' ORDER BY t.id;

-- name: LockReviewOffering :exec
WITH offering AS MATERIALIZED (
 SELECT tc.id FROM core.term_courses tc JOIN core.terms tm ON tm.id=tc.term_id
 WHERE tc.school_id=sqlc.arg(sid)::text::uuid AND tc.term_id=sqlc.arg(term)::text::uuid
 AND (tc.course_id=sqlc.arg(course)::text::uuid OR EXISTS (
 SELECT FROM core.course_classes cl JOIN core.catalog_sports_codes sc ON sc.school_id=cl.school_id AND sc.source_code=cl.sports_project_code
 WHERE cl.term_course_id=tc.id AND sc.project_id=sqlc.arg(course)::text::uuid))
 ORDER BY tc.id FOR SHARE OF tc,tm
)
SELECT ca.teacher_id FROM offering o JOIN core.course_classes cc ON cc.term_course_id=o.id
JOIN core.class_assignments ca ON ca.class_id=cc.id JOIN core.teachers t ON t.id=ca.teacher_id
WHERE (coalesce(cardinality(sqlc.arg(teachers)::text[]),0)=0 OR t.id=ANY(sqlc.arg(teachers)::text[]::uuid[]))
ORDER BY cc.id,t.id FOR SHARE OF cc,ca,t;

-- name: ComposerInfo :one
SELECT jsonb_build_object(
    'teachers',ARRAY(SELECT jsonb_build_object('id',t.id,'name',t.name,'short_code',t.short_code)
        FROM core.visible_teachers t WHERE t.school_id = sqlc.arg(sid)::text::uuid AND t.status='active'
        AND t.id=ANY(sqlc.arg(teachers)::text[]::uuid[]) ORDER BY t.name,t.id),
    'draft_ids',ARRAY(SELECT id FROM core.review_drafts d WHERE school_id = sqlc.arg(sid)::text::uuid AND author_id = sqlc.arg(uid)::text::uuid
        AND d.target_kind = sqlc.arg(kind) AND d.target_id = sqlc.arg(target)::text::uuid AND expires_at>now() ORDER BY id DESC),
    'entry_ids',ARRAY(SELECT id FROM core.reviews r WHERE school_id = sqlc.arg(sid)::text::uuid AND author_id = sqlc.arg(uid)::text::uuid
        AND r.target_kind = sqlc.arg(kind) AND r.target_id = sqlc.arg(target)::text::uuid AND kind<>'reply' ORDER BY id DESC)
)::jsonb;

-- name: BrowseReviews :many
WITH audience_reviews AS (
    SELECT v.* FROM core.visible_reviews v WHERE sqlc.arg(audience)::text='member'
    UNION ALL
    SELECT r.*,s.slug AS school_slug FROM core.reviews r JOIN core.schools s ON s.id=r.school_id
    WHERE sqlc.arg(audience)::text='admin'
    UNION ALL
    SELECT r.*,s.slug AS school_slug FROM core.reviews r JOIN core.schools s ON s.id=r.school_id
    WHERE sqlc.arg(audience)::text='mine' AND r.author_id=nullif(sqlc.arg(uid)::text,'')::uuid
), matches AS (
    SELECT r.*,r.school_slug AS school,coalesce(c.slug,'') AS campus,
      CASE sqlc.arg(ordering)::text WHEN 'votes' THEN r.upvotes-r.downvotes WHEN 'replies' THEN r.reply_count
      WHEN 'rating' THEN coalesce((r.ratings->>'recommendation')::int,0) ELSE 0 END AS score
    FROM audience_reviews r LEFT JOIN core.campuses c ON c.id=r.campus_id
    WHERE (sqlc.arg(school)::text='' OR r.school_slug = sqlc.arg(school)) AND (sqlc.arg(campus)::text='' OR c.slug = sqlc.arg(campus))
      AND (sqlc.arg(id)::text='' OR r.id=nullif(sqlc.arg(id),'')::uuid)
      AND (sqlc.arg(code)::text='' OR r.short_code = sqlc.arg(code))
      AND (sqlc.arg(reply_ids)::text[] IS NULL OR r.id=ANY(sqlc.arg(reply_ids)::text[]::uuid[]))
      AND (sqlc.arg(thread)::text='' OR (NOT r.signed AND EXISTS (
 SELECT FROM core.review_thread_identities ti WHERE ti.root_id=nullif(sqlc.arg(thread),'')::uuid
 AND ti.root_id=coalesce(r.root_id,r.id) AND ti.author_id=r.author_id AND ti.seq=sqlc.arg(anonymous_seq)::int)))
 AND (sqlc.arg(keyword)::text='' OR strpos(lower(r.short_code || ' ' || r.title || ' ' || r.body),lower(sqlc.arg(keyword)))>0)
      AND (sqlc.arg(state)::text='' OR r.state = sqlc.arg(state))
      AND (sqlc.arg(target_kind)::text='' OR r.target_kind = sqlc.arg(target_kind))
      AND (sqlc.arg(target)::text='' OR r.target_id=nullif(sqlc.arg(target),'')::uuid)
      AND (sqlc.arg(term)::text='' OR r.term_id=nullif(sqlc.arg(term),'')::uuid)
      AND (sqlc.arg(kind)::text='' OR r.kind = sqlc.arg(kind) OR (sqlc.arg(kind)='roots' AND r.kind<>'reply'))
      AND (sqlc.arg(teacher)::text='' OR EXISTS (SELECT FROM core.review_teachers rt
           WHERE rt.review_id=r.id AND rt.teacher_id=nullif(sqlc.arg(teacher),'')::uuid
             AND (sqlc.arg(audience)::text<>'member' OR EXISTS(SELECT FROM core.visible_teachers vy WHERE vy.id=rt.teacher_id))))
), page AS (
    SELECT m.* FROM matches m
    WHERE sqlc.arg(last_id)::text='' OR (m.score,m.id)<(sqlc.arg(last_score)::int,nullif(sqlc.arg(last_id),'')::uuid)
    ORDER BY m.score DESC,m.id DESC LIMIT sqlc.arg(page_size)::int
)
SELECT (to_jsonb(p)-'school_slug'-'author_id'-'score'-'search_tsv' || jsonb_build_object(
    'mine',sqlc.arg(audience)::text<>'admin' AND p.author_id = nullif(sqlc.arg(uid)::text,'')::uuid,
    'target_short_code',coalesce(course.short_code,teacher.short_code),
    'target_name',coalesce(course.name,teacher.name),
    'term_name',term.name,
    'root_short_code',root.short_code,
    'is_anonymous',NOT p.signed,
    'is_root_author',NOT p.signed AND ident.is_root,
    'anonymous_seq',CASE WHEN NOT p.signed THEN ident.seq END,
    'parent_author',CASE WHEN parent.id IS NOT NULL THEN jsonb_build_object(
      'is_anonymous',NOT parent.signed,'is_root_author',NOT parent.signed AND pi.is_root,
      'anonymous_seq',CASE WHEN NOT parent.signed THEN pi.seq END,
      'display_name',CASE WHEN parent.signed AND NOT parent.teacher_reply THEN pu.display_name END) END,
    'my_vote',coalesce(v.vote,0),
    'teacher_names',ARRAY(SELECT t.name FROM core.review_teachers rt JOIN core.visible_teachers t ON t.id=rt.teacher_id
                          WHERE rt.review_id=p.id ORDER BY rt.teacher_id),
    'author',CASE WHEN p.signed AND u.id IS NOT NULL THEN jsonb_build_object('username',u.username,'display_name',u.display_name,
       'avatar_url',CASE WHEN u.privacy_settings->>'show_avatar'='true' THEN CASE WHEN u.avatar_asset_id IS NOT NULL THEN '/api/v1/users/' || u.username || '/avatar' ELSE u.avatar_url END ELSE '' END) END,
    'teacher_ids',ARRAY(SELECT rt.teacher_id FROM core.review_teachers rt WHERE rt.review_id=p.id
        AND (sqlc.arg(audience)::text<>'member' OR EXISTS(SELECT FROM core.visible_teachers vy WHERE vy.id=rt.teacher_id))
        ORDER BY rt.teacher_id),
    'appends',ARRAY(SELECT to_jsonb(a) FROM core.review_appends a WHERE a.review_id=p.id
        AND (sqlc.arg(audience)::text<>'member' OR a.state='published') ORDER BY a.id)
))::jsonb AS item,coalesce(p.score,0)::int AS score,
CASE WHEN u.id IS NOT NULL THEN u.id::text ELSE '' END::text AS signed_author,
CASE WHEN parent.signed AND parent.teacher_reply AND pu.id IS NOT NULL THEN pu.id::text ELSE '' END::text AS parent_teacher_author,
coalesce(CASE WHEN parent.signed AND parent.teacher_reply THEN parent.teacher_id::text END,'')::text AS parent_teacher_id
FROM page p
LEFT JOIN core.reviews root ON root.id=p.root_id
LEFT JOIN core.review_thread_identities ident ON ident.root_id=coalesce(p.root_id,p.id) AND ident.author_id=p.author_id
LEFT JOIN core.visible_reviews parent ON parent.id=p.parent_id AND coalesce(parent.root_id,parent.id)=p.root_id
LEFT JOIN core.review_thread_identities pi ON pi.root_id=p.root_id AND pi.author_id=parent.author_id
LEFT JOIN identity.users pu ON parent.signed AND pu.id=parent.author_id AND pu.status<>'disabled'
 AND (pu.closure_effective_at IS NULL OR pu.closure_effective_at>now())
LEFT JOIN core.courses course ON p.target_kind='course' AND course.id=p.target_id AND course.school_id=p.school_id
LEFT JOIN core.teachers teacher ON p.target_kind='teacher' AND teacher.id=p.target_id AND teacher.school_id=p.school_id
LEFT JOIN core.terms term ON term.id=p.term_id
LEFT JOIN core.review_votes v ON v.review_id=p.id AND v.user_id=nullif(sqlc.arg(uid)::text,'')::uuid AND sqlc.arg(audience)<>'admin'
LEFT JOIN identity.users u ON p.signed AND u.id=p.author_id AND u.status <> 'disabled'
 AND (u.closure_effective_at IS NULL OR u.closure_effective_at > now()) ORDER BY array_position(sqlc.arg(reply_ids)::text[],p.id::text),p.score DESC,p.id DESC;

-- name: ReviewStats :many
WITH contributions AS (
    SELECT r.target_id,r.id,r.target_id AS course_id,r.term_id,r.assessment_method,r.ratings FROM core.visible_reviews r
    WHERE r.school_slug = sqlc.arg(school) AND r.target_kind = sqlc.arg(kind) AND r.target_id=ANY(sqlc.arg(ids)::text[]::uuid[]) AND r.kind<>'reply'
    UNION ALL
    SELECT rt.teacher_id,r.id,r.target_id AS course_id,r.term_id,r.assessment_method,r.ratings
    FROM core.visible_reviews r JOIN core.review_teachers rt ON rt.review_id=r.id JOIN core.visible_teachers vt ON vt.id=rt.teacher_id
    WHERE sqlc.arg(kind)::text='teacher' AND r.school_slug = sqlc.arg(school) AND r.kind='course' AND rt.teacher_id=ANY(sqlc.arg(ids)::text[]::uuid[])
)
SELECT r.target_id::text AS target_id,r.course_id::text AS course_id,coalesce(t.id::text,'')::text AS term_id,
 coalesce(t.name,'')::text AS term_name,r.assessment_method,r.ratings,count(*) AS samples
FROM contributions r LEFT JOIN core.terms t ON t.id=r.term_id
WHERE (sqlc.arg(term)::text='' OR t.id=nullif(sqlc.arg(term),'')::uuid)
 AND (sqlc.arg(teacher)::text='' OR EXISTS (SELECT FROM core.review_teachers rt JOIN core.visible_teachers vt ON vt.id=rt.teacher_id WHERE rt.review_id=r.id AND rt.teacher_id=nullif(sqlc.arg(teacher),'')::uuid))
GROUP BY r.target_id,r.course_id,t.id,r.assessment_method,r.ratings ORDER BY t.starts_on,t.id,r.course_id;

-- name: RevealReviewAuthor :one
SELECT u.id::text AS user_id,u.username,u.display_name FROM identity.users u
JOIN core.reviews r ON r.author_id=u.id WHERE r.id = sqlc.arg(id)::text::uuid;

-- name: LockReview :one
-- Lock the root before a reply for nested posts, votes and moderation alike.
WITH target AS (
    SELECT input.id,input.root_id FROM core.reviews input
    WHERE (input.id=nullif(sqlc.arg(id)::text,'')::uuid OR input.short_code=sqlc.arg(code))
      AND (sqlc.arg(root)::text='' OR input.root_id=nullif(sqlc.arg(root),'')::uuid)
), locked AS MATERIALIZED (
    SELECT r.* FROM core.reviews r JOIN target t ON r.id=t.id OR r.id=t.root_id
    ORDER BY r.root_id NULLS FIRST FOR UPDATE OF r
)
SELECT (to_jsonb(r)-'author_id'-'search_tsv' || jsonb_build_object('school',s.slug,'campus',coalesce(c.slug,''),
    'teacher_ids',ARRAY(SELECT teacher_id FROM core.review_teachers WHERE review_id=r.id ORDER BY teacher_id),
    'mine',r.author_id=nullif(sqlc.arg(uid)::text,'')::uuid))::jsonb
FROM locked r JOIN target t ON r.id=t.id JOIN core.schools s ON s.id=r.school_id
LEFT JOIN core.campuses c ON c.id=r.campus_id WHERE sqlc.arg(admin)::bool OR s.status='active';

-- name: CreateReview :one
INSERT INTO core.reviews (short_code,school_id,campus_id,kind,target_kind,target_id,root_id,parent_id,term_id,
 author_id,signed,teacher_reply,teacher_id,enrollment_status,enrollment_verified,state,title,body,ratings,grade,assessment_method,disclosures,published_at)
VALUES (sqlc.arg(code),sqlc.arg(sid)::text::uuid,nullif(sqlc.arg(campus)::text,'')::uuid,sqlc.arg(kind),sqlc.arg(target_kind),sqlc.arg(target)::text::uuid,
 nullif(sqlc.arg(root)::text,'')::uuid,nullif(sqlc.arg(parent)::text,'')::uuid,nullif(sqlc.arg(term)::text,'')::uuid,sqlc.arg(uid)::text::uuid,
 sqlc.arg(signed),sqlc.arg(teacher_reply)::boolean,nullif(sqlc.arg(teacher_id)::text,'')::uuid,
 sqlc.arg(enrollment_status)::text,sqlc.arg(enrollment_verified)::boolean,
 sqlc.arg(state),sqlc.arg(title),sqlc.arg(body),sqlc.arg(ratings),sqlc.arg(grade),sqlc.arg(method),sqlc.arg(disclosures),CASE WHEN sqlc.arg(state)='published' THEN now() END)
RETURNING id::text;

-- name: LinkReviewTeachers :exec
INSERT INTO core.review_teachers(review_id,teacher_id) SELECT sqlc.arg(id)::text::uuid,unnest(sqlc.arg(teachers)::text[]::uuid[]);

-- name: UpdateReview :exec
UPDATE core.reviews SET teacher_reply = sqlc.arg(teacher_reply)::bool,teacher_id=nullif(sqlc.arg(teacher_id)::text,'')::uuid,
 enrollment_status = sqlc.arg(enrollment_status)::text,enrollment_verified = sqlc.arg(enrollment_verified)::bool,title = sqlc.arg(title),body = sqlc.arg(body),signed = sqlc.arg(signed),ratings = sqlc.arg(ratings),grade = sqlc.arg(grade),
 assessment_method = sqlc.arg(method),disclosures = sqlc.arg(disclosures),state = sqlc.arg(state),featured = sqlc.arg(featured),moderation_reason_code = sqlc.arg(reason_code),
 revision=revision+1,updated_at=now(),published_at=CASE WHEN sqlc.arg(state)='published' THEN coalesce(published_at,now()) ELSE published_at END
WHERE id = sqlc.arg(id)::text::uuid;

-- name: AdjustReplies :exec
UPDATE core.reviews SET reply_count=reply_count+sqlc.arg(delta)::int,updated_at=now() WHERE id = sqlc.arg(id)::text::uuid;

-- name: AddAppend :one
INSERT INTO core.review_appends(review_id,body,state) VALUES (sqlc.arg(id)::text::uuid,sqlc.arg(body),sqlc.arg(state)) RETURNING id::text;

-- name: DecideAppend :execrows
UPDATE core.review_appends SET state = sqlc.arg(state) WHERE id = sqlc.arg(id)::text::uuid AND review_id = sqlc.arg(review)::text::uuid AND state='pending';

-- name: SaveVote :exec
INSERT INTO core.review_votes(review_id,user_id,vote) VALUES (sqlc.arg(id)::text::uuid,sqlc.arg(uid)::text::uuid,sqlc.arg(vote))
ON CONFLICT(review_id,user_id) DO UPDATE SET vote=excluded.vote,updated_at=now()
WHERE review_votes.vote<>excluded.vote;

-- name: DeleteVote :exec
DELETE FROM core.review_votes WHERE review_id = sqlc.arg(id)::text::uuid AND user_id = sqlc.arg(uid)::text::uuid;

-- name: PreviousVote :one
SELECT coalesce((SELECT vote FROM core.review_votes WHERE review_id=sqlc.arg(id)::text::uuid
 AND user_id=sqlc.arg(uid)::text::uuid),0)::smallint AS vote;

-- name: AdjustVotes :one
UPDATE core.reviews SET upvotes=upvotes+sqlc.arg(up_delta)::int,downvotes=downvotes+sqlc.arg(down_delta)::int
WHERE id=sqlc.arg(id)::text::uuid RETURNING upvotes,downvotes;

-- name: MyReviewVotes :many
SELECT v.review_id::text AS review_id,r.short_code,v.vote,v.updated_at
FROM core.review_votes v JOIN core.visible_reviews r ON r.id=v.review_id
WHERE v.user_id=sqlc.arg(uid)::text::uuid
 AND (sqlc.arg(last_id)::text='' OR (v.updated_at,v.review_id)<(sqlc.arg(last_updated)::timestamptz,nullif(sqlc.arg(last_id),'')::uuid))
ORDER BY v.updated_at DESC,v.review_id DESC LIMIT sqlc.arg(page_size)::int;

-- name: CreateDraft :one
INSERT INTO core.review_drafts(author_id,school_id,kind,target_kind,target_id,root_id,parent_id,payload,expires_at)
VALUES (sqlc.arg(uid)::text::uuid,sqlc.arg(sid)::text::uuid,sqlc.arg(kind),sqlc.arg(target_kind),sqlc.arg(target)::text::uuid,
 nullif(sqlc.arg(root)::text,'')::uuid,nullif(sqlc.arg(parent)::text,'')::uuid,sqlc.arg(payload),now()+interval '30 days')
RETURNING id::text;

-- name: MyDrafts :many
SELECT (to_jsonb(d)-'author_id'||jsonb_build_object('school',s.slug,'target_name',coalesce(c.name,t.name,'')))::jsonb
FROM core.review_drafts d JOIN core.schools s ON s.id=d.school_id
LEFT JOIN core.visible_courses c ON d.target_kind='course' AND c.id=d.target_id AND c.school_id=d.school_id
LEFT JOIN core.visible_teachers t ON d.target_kind='teacher' AND t.id=d.target_id AND t.school_id=d.school_id
WHERE d.author_id = sqlc.arg(uid)::text::uuid AND d.expires_at>now()
 AND (sqlc.arg(last_id)::text='' OR (d.updated_at,d.id)<(sqlc.arg(last_updated)::timestamptz,nullif(sqlc.arg(last_id),'')::uuid))
ORDER BY d.updated_at DESC,d.id DESC LIMIT sqlc.arg(page_size)::int;

-- name: CountActiveDrafts :one
SELECT count(*) FROM core.review_drafts WHERE author_id=sqlc.arg(uid)::text::uuid AND expires_at>now();

-- name: MyDraft :one
SELECT (to_jsonb(d)-'author_id'||jsonb_build_object('school',s.slug,'target_name',coalesce(c.name,t.name,'')))::jsonb
FROM core.review_drafts d JOIN core.schools s ON s.id=d.school_id
LEFT JOIN core.visible_courses c ON d.target_kind='course' AND c.id=d.target_id AND c.school_id=d.school_id
LEFT JOIN core.visible_teachers t ON d.target_kind='teacher' AND t.id=d.target_id AND t.school_id=d.school_id
WHERE d.id=sqlc.arg(id)::text::uuid AND d.author_id=sqlc.arg(uid)::text::uuid AND d.expires_at>now();

-- name: ReviewSchoolByCode :one
SELECT s.slug
FROM core.reviews r
JOIN core.schools s ON s.id = r.school_id
WHERE r.short_code = sqlc.arg(code)::text;

-- name: DraftSchoolByID :one
SELECT s.slug
FROM core.review_drafts d
JOIN core.schools s ON s.id = d.school_id
WHERE d.id = sqlc.arg(id)::text::uuid AND d.author_id = sqlc.arg(uid)::text::uuid;

-- name: ResolveDraftSyncTarget :one
SELECT s.id::text AS school_id, s.slug AS school, d.kind, coalesce(d.payload->>'term_id', '')::text AS term_id
FROM core.review_drafts d
JOIN core.schools s ON s.id = d.school_id
WHERE d.id = sqlc.arg(id)::text::uuid AND d.author_id = sqlc.arg(uid)::text::uuid AND d.expires_at > now();

-- name: GetActiveSchoolIDBySlug :one
SELECT id::text AS id FROM core.schools WHERE slug = sqlc.arg(school)::text AND status = 'active';

-- name: LockDraft :one
SELECT (to_jsonb(d)-'author_id'||jsonb_build_object('school',s.slug,'target_name',coalesce(c.name,t.name,'')))::jsonb
FROM core.review_drafts d JOIN core.schools s ON s.id=d.school_id
LEFT JOIN core.visible_courses c ON d.target_kind='course' AND c.id=d.target_id AND c.school_id=d.school_id
LEFT JOIN core.visible_teachers t ON d.target_kind='teacher' AND t.id=d.target_id AND t.school_id=d.school_id
WHERE d.id = sqlc.arg(id)::text::uuid AND d.author_id = sqlc.arg(uid)::text::uuid AND d.expires_at>now() FOR UPDATE OF d;

-- name: UpdateDraft :exec
UPDATE core.review_drafts SET payload = sqlc.arg(payload),withdrawn = sqlc.arg(withdrawn),revision=revision+1,
 expires_at=now()+interval '30 days',updated_at=now() WHERE id = sqlc.arg(id)::text::uuid AND author_id = sqlc.arg(uid)::text::uuid;

-- name: DeleteDraft :one
WITH deleted AS (
    DELETE FROM core.review_drafts
    WHERE id = sqlc.arg(id)::text::uuid AND author_id = sqlc.arg(uid)::text::uuid
    RETURNING school_id
)
SELECT s.slug
FROM deleted d
JOIN core.schools s ON s.id = d.school_id;

-- name: LockReviewRoots :exec
-- Prelock all affected threads before applying any batch decision.
WITH targets AS (
    SELECT id,root_id FROM core.reviews WHERE id=ANY(sqlc.arg(ids)::text[]::uuid[])
)
SELECT r.id FROM core.reviews r
WHERE r.id IN (SELECT id FROM targets UNION SELECT root_id FROM targets)
ORDER BY r.root_id IS NOT NULL,r.id FOR UPDATE OF r;

-- name: LockReviewStats :exec
-- Run after all thread locks, including when a merge just changed target_id.
SELECT target_id FROM core.review_target_stats
WHERE (target_kind,target_id) IN (
    SELECT target_kind,target_id FROM core.reviews WHERE id=ANY(sqlc.arg(ids)::text[]::uuid[]) AND kind<>'reply'
    UNION SELECT 'teacher',teacher_id FROM core.review_teachers WHERE review_id=ANY(sqlc.arg(ids)::text[]::uuid[])
)
ORDER BY target_kind,target_id FOR UPDATE;

-- name: CanonicalDraftTeachers :many
-- Keep one empty sentinel for unknown, foreign or inactive references.
SELECT coalesce(dest.id::text,'')::text AS teacher_id
FROM unnest(sqlc.arg(teacher_ids)::text[]::uuid[]) WITH ORDINALITY AS req(id,pos)
LEFT JOIN core.teachers src ON src.school_id=sqlc.arg(school_id)::text::uuid AND src.id=req.id
LEFT JOIN core.visible_teachers dest ON dest.school_id=src.school_id AND dest.id=coalesce(src.canonical_id,src.id) AND dest.status='active'
GROUP BY dest.id ORDER BY min(req.pos);

-- name: ShareDraftSchool :one
SELECT s.id::text FROM core.schools s JOIN core.review_drafts d ON d.school_id=s.id
WHERE d.id=sqlc.arg(id)::text::uuid AND d.author_id=sqlc.arg(uid)::text::uuid FOR SHARE OF s;

-- name: ShareReviewSchool :exec
SELECT s.id FROM core.schools s JOIN core.reviews r ON r.school_id=s.id
WHERE r.short_code=sqlc.arg(code) FOR SHARE OF s;

-- name: ReviewDecisions :many
-- Keep the history scoped to the original task even if the review moves.
SELECT d.id::text AS id, t.ticket_no, d.content_kind, d.target_revision, d.action,
 d.category, d.reason, d.created_at
FROM platform.moderation_tasks t JOIN platform.moderation_decisions d ON d.task_id=t.id
WHERE t.module='reviews' AND t.target_id=sqlc.arg(target)::text::uuid
 AND t.school_id=sqlc.arg(school)::text::uuid
 AND t.campus_id IS NOT DISTINCT FROM nullif(sqlc.arg(campus)::text,'')::uuid
 AND (sqlc.arg(before_id)::text='' OR d.id<nullif(sqlc.arg(before_id),'')::uuid)
ORDER BY d.id DESC LIMIT sqlc.arg(page_size);

-- name: RetireReviewTasks :exec
UPDATE platform.moderation_tasks SET state='failed',updated_at=now(),revision=revision+1
WHERE module='reviews' AND target_id=sqlc.arg(target)::text::uuid AND state='waiting'
 AND (content_kind<>'review_append' OR EXISTS (
      SELECT FROM core.reviews root WHERE root.id=sqlc.arg(target)::text::uuid AND root.state='deleted'
 )) AND (sqlc.arg(keep_id)::text='' OR id<>nullif(sqlc.arg(keep_id),'')::uuid);

-- name: RefreshReviewSearch :exec
UPDATE platform.moderation_tasks t SET search_text=r.short_code || ' ' || r.title || ' ' || r.body
FROM core.reviews r WHERE r.id=sqlc.arg(target)::text::uuid AND t.target_id=r.id
 AND t.module='reviews' AND t.state='waiting';

-- name: ReplyPageIDs :many
SELECT r.id::text FROM core.reviews r
WHERE r.root_id=sqlc.arg(root)::text::uuid AND r.state='published'
  AND (sqlc.arg(last_id)::text='' OR r.id>nullif(sqlc.arg(last_id),'')::uuid)
ORDER BY r.id ASC LIMIT sqlc.arg(page_size)::int + 1;

-- name: FocusedReplyIDs :many
WITH RECURSIVE chain AS (
    SELECT r.id,r.parent_id,0 AS depth,ARRAY[r.id] AS visited FROM core.reviews r
    WHERE r.root_id=sqlc.arg(root)::text::uuid AND r.id=sqlc.arg(focus)::text::uuid AND r.state='published'
    UNION ALL
    SELECT p.id,p.parent_id,c.depth+1,array_append(c.visited,p.id) FROM chain c JOIN core.reviews p ON p.id=c.parent_id
    WHERE p.root_id=sqlc.arg(root)::text::uuid AND p.state='published' AND NOT (p.id=ANY(c.visited))
)
SELECT chain.id::text FROM chain
WHERE EXISTS (SELECT FROM chain ancestor WHERE ancestor.parent_id=sqlc.arg(root)::text::uuid)
ORDER BY depth DESC;

-- name: LockUserReviews :exec
SELECT id FROM core.reviews WHERE author_id = sqlc.arg(uid)::text::uuid OR id IN (
 SELECT root_id FROM core.reviews WHERE author_id = sqlc.arg(uid)::text::uuid AND teacher_reply
) ORDER BY root_id IS NOT NULL,id FOR UPDATE;

-- name: LockUserReviewStats :exec
SELECT target_id FROM core.review_target_stats WHERE (target_kind,target_id) IN (
 SELECT target_kind,target_id FROM core.reviews WHERE author_id=sqlc.arg(uid)::text::uuid AND kind<>'reply'
 UNION SELECT 'teacher',rt.teacher_id FROM core.review_teachers rt JOIN core.reviews r ON r.id=rt.review_id WHERE r.author_id = sqlc.arg(uid)::text::uuid
) ORDER BY target_kind,target_id FOR UPDATE;

-- name: RemoveUserReviewAppends :exec
UPDATE core.review_appends a SET state='removed' FROM core.reviews r WHERE a.review_id=r.id
    AND r.author_id=sqlc.arg(uid)::text::uuid AND a.state='pending';

-- name: WithdrawUserReviews :exec
WITH changed AS (
    UPDATE core.reviews SET state='withdrawn',revision=revision+1,updated_at=now()
    WHERE author_id = sqlc.arg(uid)::text::uuid AND (state IN ('pending','flagged') OR (state='hidden' AND NOT teacher_reply))
    RETURNING *
)
INSERT INTO core.review_histories(review_id,revision,title,body,ratings,grade,assessment_method,disclosures,signed,state,change_origin,target_id,term_id,teacher_ids)
SELECT id,revision,title,body,ratings,grade,assessment_method,disclosures,signed,state,'closure',target_id,term_id,
 ARRAY(SELECT teacher_id FROM core.review_teachers rt WHERE rt.review_id=changed.id ORDER BY teacher_id) FROM changed;

-- name: DeleteUserReviewDrafts :exec
WITH locked AS MATERIALIZED (
 SELECT id FROM core.review_drafts WHERE author_id=sqlc.arg(uid)::text::uuid ORDER BY id FOR UPDATE
) DELETE FROM core.review_drafts d USING locked l WHERE d.id=l.id;

-- name: ExpireReviewDrafts :execrows
DELETE FROM core.review_drafts WHERE id IN (
 SELECT id FROM core.review_drafts WHERE expires_at<=now() ORDER BY expires_at LIMIT 200 FOR UPDATE SKIP LOCKED);

-- name: CloseReviewTasks :exec
UPDATE platform.moderation_tasks t SET state='failed',revision=t.revision+1,updated_at=now()
 FROM core.reviews r WHERE t.target_id=r.id AND r.author_id=sqlc.arg(uid)::text::uuid AND t.module='reviews' AND t.state='waiting'
 AND (r.state<>'published' OR t.content_kind IN ('review_append','review_edit_request','review_delete_request','review_withdraw_request','review_appeal'));

-- name: InsertReviewHistory :exec
INSERT INTO core.review_histories(review_id,revision,title,body,ratings,grade,assessment_method,disclosures,signed,state,change_origin,target_id,term_id,teacher_ids)
SELECT id,revision,title,body,ratings,grade,assessment_method,disclosures,signed,state,sqlc.arg(origin)::text,target_id,term_id,
 ARRAY(SELECT teacher_id FROM core.review_teachers rt WHERE rt.review_id=r.id ORDER BY teacher_id)
FROM core.reviews r WHERE r.id = sqlc.arg(review_id)::text::uuid;

-- name: ListReviewHistories :many
SELECT review_id::text AS review_id, revision, title, body, ratings, grade, assessment_method,
    disclosures, signed, state, change_origin, created_at,coalesce(target_id::text,'')::text AS target_id,
    coalesce(term_id::text,'')::text AS term_id,teacher_ids::text[] AS teacher_ids
FROM core.review_histories
WHERE review_id = sqlc.arg(review_id)::text::uuid
ORDER BY revision DESC;

-- name: HideClosedTeacherReplies :exec
WITH changed AS (
    UPDATE core.reviews SET state='hidden',revision=revision+1,updated_at=now()
    WHERE author_id = sqlc.arg(uid)::text::uuid AND teacher_reply AND state='published'
    RETURNING *
), adjusted AS (
    UPDATE core.reviews r SET reply_count=r.reply_count-x.n,updated_at=now()
    FROM (SELECT root_id,count(*)::int AS n FROM changed GROUP BY root_id) x WHERE r.id=x.root_id
)
INSERT INTO core.review_histories(review_id,revision,title,body,ratings,grade,assessment_method,disclosures,signed,state,change_origin,target_id,term_id)
SELECT id,revision,title,body,ratings,grade,assessment_method,disclosures,signed,state,'closure',target_id,term_id FROM changed;

-- name: ReviewAppendAllowed :one
SELECT (count(*) < sqlc.arg(maximum)::int AND coalesce(max(created_at)<=clock_timestamp()-make_interval(secs => sqlc.arg(cooldown)::int),true))::bool AS allowed
FROM core.review_appends WHERE review_id = sqlc.arg(id)::text::uuid;

-- name: ReviewWithdrawalActive :one
SELECT coalesce(max(created_at)>clock_timestamp()-interval '24 hours',false)::bool AS active
FROM core.review_histories WHERE review_id = sqlc.arg(id)::text::uuid AND change_origin='withdraw';

-- name: ShareReviewSchoolByID :exec
SELECT s.id FROM core.schools s JOIN core.reviews r ON r.school_id=s.id WHERE r.id = sqlc.arg(id)::text::uuid FOR SHARE OF s;

-- name: LockReviewThread :exec
SELECT id FROM core.reviews
WHERE id = sqlc.arg(id)::text::uuid OR root_id = sqlc.arg(id)::text::uuid
ORDER BY root_id IS NOT NULL, id FOR UPDATE;

-- name: LockReassignmentStats :exec
SELECT target_id FROM core.review_target_stats
WHERE (target_kind = sqlc.arg(kind)::text AND target_id IN (sqlc.arg(source)::text::uuid,sqlc.arg(target)::text::uuid))
 OR (target_kind='teacher' AND target_id=ANY(sqlc.arg(teachers)::text[]::uuid[]))
ORDER BY target_kind,target_id FOR UPDATE;

-- name: UnlinkReviewTeachers :exec
DELETE FROM core.review_teachers WHERE review_id = sqlc.arg(id)::text::uuid;

-- name: ReassignReviewThread :exec
WITH moved AS (
    UPDATE core.reviews SET target_id = sqlc.arg(target)::text::uuid,term_id=nullif(sqlc.arg(term)::text,'')::uuid,
      campus_id=nullif(sqlc.arg(campus)::text,'')::uuid,updated_at=now(),
      enrollment_verified=CASE WHEN kind='course' AND (target_id<>sqlc.arg(target)::text::uuid OR term_id IS DISTINCT FROM nullif(sqlc.arg(term)::text,'')::uuid) THEN false ELSE enrollment_verified END,
      enrollment_status=CASE WHEN kind='course' AND (target_id<>sqlc.arg(target)::text::uuid OR term_id IS DISTINCT FROM nullif(sqlc.arg(term)::text,'')::uuid) THEN 'unknown' ELSE enrollment_status END,
      revision=revision+CASE WHEN root_id IS NULL THEN 1 ELSE 0 END
    WHERE id = sqlc.arg(id)::text::uuid OR root_id = sqlc.arg(id)::text::uuid
    RETURNING id,campus_id,revision
)
UPDATE platform.moderation_tasks t SET campus_id=m.campus_id,updated_at=now(),revision=t.revision+1,
 target_revision=CASE WHEN m.id=sqlc.arg(id)::text::uuid AND t.target_revision=m.revision-1 THEN m.revision ELSE t.target_revision END
FROM moved m WHERE t.module='reviews' AND t.target_id=m.id AND t.state='waiting';

-- name: ListTeacherNotes :many
SELECT
    n.id::text AS id, n.school_id::text AS school_id, n.course_id::text AS course_id,
    n.teacher_id::text AS teacher_id, t.name AS teacher_name, t.short_code AS teacher_short_code,
    n.assessment, n.references_text, n.office_hours, n.revision,
    (n.owner_id = nullif(sqlc.arg(uid)::text, '')::uuid)::boolean AS mine,
    n.created_at, n.updated_at
FROM core.review_teacher_notes n
JOIN core.visible_courses c ON c.id = n.course_id AND c.school_id = n.school_id AND c.status = 'active'
JOIN core.schools s ON s.id = n.school_id AND s.status = 'active'
JOIN core.visible_teachers t ON t.id = n.teacher_id AND t.school_id = n.school_id AND t.status = 'active'
JOIN core.directory_links ct ON ct.course_id = n.course_id AND ct.teacher_id = n.teacher_id
WHERE s.slug = sqlc.arg(school)::text
  AND c.short_code = sqlc.arg(short_code)::text
  AND NOT n.deleted
ORDER BY n.updated_at DESC, n.id DESC;

-- name: GetCourseForTeacherNote :one
SELECT c.id::text AS course_id, s.id::text AS school_id
FROM core.courses c
JOIN core.schools s ON s.id = c.school_id
WHERE s.slug = sqlc.arg(school)::text AND c.short_code = sqlc.arg(short_code)::text
  AND s.status = 'active' AND EXISTS (SELECT FROM core.visible_courses vc WHERE vc.id=c.id);

-- name: LockCourseForTeacherNote :one
SELECT c.id::text AS course_id, s.id::text AS school_id
FROM core.courses c
JOIN core.schools s ON s.id = c.school_id
WHERE s.slug = sqlc.arg(school)::text AND c.short_code = sqlc.arg(short_code)::text
  AND s.status = 'active' AND EXISTS (SELECT FROM core.visible_courses vc WHERE vc.id=c.id)
FOR SHARE OF c;

-- name: FindVerifiedCourseTeacher :one
SELECT t.id::text AS teacher_id
FROM core.directory_links ct
JOIN core.visible_teachers t ON t.id = ct.teacher_id
WHERE ct.course_id = sqlc.arg(course_id)::text::uuid
  AND t.school_id = sqlc.arg(school_id)::text::uuid
  AND t.status = 'active'
  AND t.id = ANY(sqlc.arg(teacher_ids)::text[]::uuid[])
ORDER BY t.id ASC
LIMIT 1;

-- name: UpsertTeacherNote :one
INSERT INTO core.review_teacher_notes(school_id, course_id, owner_id, teacher_id, assessment, references_text, office_hours, deleted)
VALUES (
    sqlc.arg(school_id)::text::uuid,
    sqlc.arg(course_id)::text::uuid,
    sqlc.arg(owner_id)::text::uuid,
    sqlc.arg(teacher_id)::text::uuid,
    sqlc.arg(assessment)::text,
    sqlc.arg(references_text)::text,
    sqlc.arg(office_hours)::text,
    false
)
ON CONFLICT (school_id, course_id, owner_id) DO UPDATE
SET teacher_id = excluded.teacher_id,
    assessment = excluded.assessment,
    references_text = excluded.references_text,
    office_hours = excluded.office_hours,
    deleted = false,
    revision = core.review_teacher_notes.revision + 1,
    updated_at = now()
RETURNING id::text AS id, teacher_id::text AS teacher_id, assessment, references_text, office_hours, revision, created_at, updated_at;

-- name: SoftDeleteTeacherNote :execrows
UPDATE core.review_teacher_notes
SET assessment = '', references_text = '', office_hours = '', deleted = true, revision = revision + 1, updated_at = now()
WHERE school_id = sqlc.arg(school_id)::text::uuid
  AND course_id = sqlc.arg(course_id)::text::uuid
  AND owner_id = sqlc.arg(owner_id)::text::uuid
  AND NOT deleted;

-- name: SoftDeleteUserTeacherNotes :exec
UPDATE core.review_teacher_notes
SET assessment = '', references_text = '', office_hours = '', deleted = true, revision = revision + 1, updated_at = now()
WHERE owner_id = sqlc.arg(uid)::text::uuid AND NOT deleted;

-- name: MoveTeacherNotesOnCourseMerge :exec
WITH duplicates AS (
    SELECT src.id FROM core.review_teacher_notes src
    JOIN core.review_teacher_notes dst ON dst.school_id = src.school_id AND dst.owner_id = src.owner_id AND dst.course_id = sqlc.arg(target)::text::uuid
    WHERE src.school_id = sqlc.arg(sid)::text::uuid AND src.course_id = sqlc.arg(source)::text::uuid
), soft_del AS (
    UPDATE core.review_teacher_notes SET assessment = '', references_text = '', office_hours = '', deleted = true, revision = revision + 1, updated_at = now()
    WHERE id IN (SELECT id FROM duplicates)
)
UPDATE core.review_teacher_notes
SET course_id = sqlc.arg(target)::text::uuid, revision = revision + 1, updated_at = now()
WHERE school_id = sqlc.arg(sid)::text::uuid AND course_id = sqlc.arg(source)::text::uuid
  AND id NOT IN (SELECT id FROM duplicates);

-- name: MoveTeacherNotesOnTeacherMerge :exec
UPDATE core.review_teacher_notes
SET teacher_id = sqlc.arg(target)::text::uuid, revision = revision + 1, updated_at = now()
WHERE school_id = sqlc.arg(sid)::text::uuid AND teacher_id = sqlc.arg(source)::text::uuid;

-- name: MoveTeacherRepliesOnTeacherMerge :exec
UPDATE core.reviews
SET teacher_id = sqlc.arg(target)::text::uuid, revision = revision + 1, updated_at = now()
WHERE school_id = sqlc.arg(sid)::text::uuid AND teacher_id = sqlc.arg(source)::text::uuid;

-- name: SearchReviews :many
WITH hits AS (
    SELECT 'review'::text AS kind,
           r.school_slug AS school,
           r.id::text AS id,
           coalesce(nullif(r.title, ''), left(r.body, 80))::text AS name,
           coalesce(course.name, teacher.name, '')::text AS title,
           r.short_code,
           coalesce(course.short_code, teacher.short_code, '')::text AS code,
           NULL::numeric AS credits,
           ''::text AS department,
           r.target_kind::text AS category_id,
           r.kind::text AS category,
           CASE WHEN lower(@query::text) IN (lower(r.title), r.short_code) THEN 0
                WHEN starts_with(lower(r.title), lower(@query)) OR starts_with(r.short_code, @query) THEN 1
                WHEN strpos(lower(r.title), lower(@query)) > 0 THEN 2
                ELSE 2000 - least(1000, (1000 * ts_rank_cd(r.search_tsv, plainto_tsquery('simple', @query)))::int)
                     - (500 * extensions.word_similarity(@query, core.join_text(ARRAY[r.short_code, r.title, r.body])))::int
           END::int AS relevance
    FROM core.visible_reviews r
    LEFT JOIN core.campuses p ON p.id = r.campus_id
    LEFT JOIN core.courses course ON r.target_kind = 'course' AND course.id = r.target_id
    LEFT JOIN core.teachers teacher ON r.target_kind = 'teacher' AND teacher.id = r.target_id
    WHERE @kind::text IN ('all', 'review')
      AND (r.school_slug || ':review') = ANY(@allowed_scopes::text[])
      AND r.kind <> 'reply'
      AND (@school::text = '' OR r.school_slug = @school)
      AND (@campus::text = '' OR (p.slug = @campus AND p.status = 'active'))
      AND @department::text = ''
      AND (
          (core.search_tokens(ARRAY[r.short_code, r.title, r.body]) @> core.search_query_tokens(@words::text[])
           AND NOT EXISTS (
               SELECT FROM unnest(@words::text[]) AS term
               WHERE strpos(lower(core.join_text(ARRAY[r.short_code, r.title, r.body])), lower(term)) = 0
           ))
          OR (length(@query) >= 3 AND @query::text OPERATOR(extensions.<%) core.join_text(ARRAY[r.short_code, r.title, r.body]))
          OR r.search_tsv @@ plainto_tsquery('simple', @query)
      )
)
SELECT * FROM hits
WHERE (relevance, name COLLATE "C", id, kind) > (@last_rank::int, @last_label::text, @last_id::text, @last_kind::text)
ORDER BY relevance, name COLLATE "C", id, kind
LIMIT @page_size;

-- name: ReconcileTeacherNotes :one
WITH notes AS MATERIALIZED (
    SELECT * FROM core.review_teacher_notes
    WHERE school_id=sqlc.arg(sid)::text::uuid AND course_id IN (sqlc.arg(source)::text::uuid,sqlc.arg(target)::text::uuid) ORDER BY id FOR UPDATE
), pairs AS MATERIALIZED (
    SELECT src.*,dst.id AS dst_id,dst.deleted AS restore,
      (src.teacher_id,src.assessment,src.references_text,src.office_hours)
      IS DISTINCT FROM (dst.teacher_id,dst.assessment,dst.references_text,dst.office_hours) AS different
    FROM notes src JOIN notes dst USING(owner_id)
    WHERE src.course_id=sqlc.arg(source)::text::uuid AND dst.course_id=sqlc.arg(target)::text::uuid AND NOT src.deleted
), restored AS (
    UPDATE core.review_teacher_notes n SET teacher_id=p.teacher_id,assessment=p.assessment,
      references_text=p.references_text,office_hours=p.office_hours,deleted=false,
      revision=n.revision+1,updated_at=now()
    FROM pairs p WHERE n.id=p.dst_id AND p.restore
)
SELECT EXISTS(SELECT FROM pairs WHERE NOT restore AND different)::boolean;

-- name: MoveOfficialReplies :many
UPDATE core.reviews SET teacher_id=sqlc.arg(target)::text::uuid,revision=revision+1,updated_at=now()
WHERE school_id=sqlc.arg(sid)::text::uuid AND teacher_id=sqlc.arg(source)::text::uuid RETURNING id::text AS id;

-- name: RefreshOfficialReplyTasks :exec
WITH changed AS (
    SELECT * FROM core.reviews WHERE id=ANY(sqlc.arg(ids)::text[]::uuid[])
), history AS (
    INSERT INTO core.review_histories(review_id,revision,title,body,ratings,grade,assessment_method,disclosures,signed,state,change_origin,target_id,term_id,teacher_ids)
    SELECT id,revision,title,body,ratings,grade,assessment_method,disclosures,signed,state,'reassign',target_id,term_id,ARRAY[teacher_id] FROM changed
)
UPDATE platform.moderation_tasks t SET target_revision=r.revision,revision=t.revision+1,updated_at=now()
FROM changed r WHERE t.module='reviews' AND t.target_id=r.id AND t.target_revision=r.revision-1 AND t.state='waiting';

-- name: CanAppealReview :one
SELECT EXISTS (
    SELECT FROM (
        SELECT id FROM platform.moderation_decisions
        WHERE module='reviews' AND target_id=sqlc.arg(id)::text::uuid AND school_id=sqlc.arg(sid)::text::uuid AND adverse AND applied_revision<=sqlc.arg(revision)::int
        ORDER BY applied_revision DESC,id DESC LIMIT 1
    ) d WHERE NOT EXISTS (SELECT FROM platform.moderation_tasks t WHERE t.appeal_decision_id=d.id)
)::boolean;

-- name: MoveReplyDrafts :exec
WITH locked AS MATERIALIZED (
 SELECT d.id FROM core.review_drafts d WHERE d.root_id=sqlc.arg(root_id)::text::uuid
   AND d.target_id<>sqlc.arg(target)::text::uuid ORDER BY d.id FOR UPDATE
)
UPDATE core.review_drafts d SET target_id=sqlc.arg(target)::text::uuid,revision=d.revision+1,updated_at=now()
FROM locked l WHERE d.id=l.id;

-- name: ReviewPresentationRows :many
SELECT scope_school,rating_texts,revision FROM core.review_presentation_settings
 WHERE scope_school IN ('',sqlc.arg(school)::text) ORDER BY scope_school;

-- name: SaveReviewPresentation :one
WITH changed AS (
 UPDATE core.review_presentation_settings SET revision=revision+1,updated_at=now(),rating_texts=sqlc.arg(texts)::jsonb
 WHERE scope_school=sqlc.arg(school)::text AND revision=sqlc.arg(expected)::bigint RETURNING revision
), created AS (
 INSERT INTO core.review_presentation_settings(scope_school,rating_texts)
 SELECT sqlc.arg(school)::text,sqlc.arg(texts)::jsonb WHERE sqlc.arg(expected)::bigint=0
 ON CONFLICT DO NOTHING RETURNING revision
)
SELECT revision FROM changed UNION ALL SELECT revision FROM created;
