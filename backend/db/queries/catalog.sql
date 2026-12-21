-- name: CatalogSchools :many
SELECT (to_jsonb(s) || jsonb_build_object('campuses', ARRAY(
    SELECT to_jsonb(c) FROM core.campuses c
    WHERE c.school_id=s.id AND c.status='active' ORDER BY c.slug
)))::jsonb AS school
FROM core.schools s WHERE s.status='active' ORDER BY s.slug;

-- name: AdminSchools :many
SELECT to_jsonb(s)::jsonb FROM core.schools s
WHERE '*'=ANY(@slugs::text[]) OR s.slug=ANY(@slugs::text[])
ORDER BY s.slug;

-- name: SchoolStructure :one
SELECT (to_jsonb(s) || jsonb_build_object(
    'campuses', ARRAY(SELECT to_jsonb(c) FROM core.campuses c
        WHERE c.school_id=s.id AND (@admin::bool OR c.status='active') ORDER BY c.slug),
    'departments', ARRAY(SELECT to_jsonb(d) FROM core.departments d
        WHERE d.school_id=s.id AND (@admin::bool OR d.status='active') ORDER BY d.name),
    'categories', ARRAY(SELECT to_jsonb(k) FROM core.course_categories k
        WHERE k.school_id=s.id AND (@admin::bool OR k.status='active') ORDER BY k.sort_order,k.name),
    'natures', ARRAY(SELECT to_jsonb(n) FROM core.course_natures n
        WHERE n.school_id=s.id AND (@admin::bool OR n.status='active') ORDER BY n.sort_order,n.name)
))::jsonb AS structure
FROM core.schools s WHERE s.slug = @school AND (@admin::bool OR s.status='active');

-- name: ActiveSchoolExists :one
SELECT EXISTS(SELECT 1 FROM core.schools WHERE slug = @school AND status = 'active')::bool;

-- name: CourseDetail :one
SELECT jsonb_build_object(
    'school', s, 'course', c,
    'campus', CASE WHEN p.id IS NOT NULL THEN jsonb_build_object('id', p.id, 'slug', p.slug, 'name', p.name) END,
    'department', CASE WHEN d.id IS NOT NULL THEN jsonb_build_object('id', d.id, 'name', d.name) END,
    'category', CASE WHEN k.id IS NOT NULL THEN jsonb_build_object('id', k.id, 'name', k.name) END,
    'nature', CASE WHEN n.id IS NOT NULL THEN jsonb_build_object('id', n.id, 'name', n.name) END,
    'redirected_from', CASE WHEN original.id<>c.id THEN original.short_code ELSE '' END,
    'teachers', ARRAY(SELECT to_jsonb(t) FROM core.course_teachers ct
        JOIN core.teachers t ON t.id=ct.teacher_id
        WHERE ct.course_id=c.id AND t.school_id=s.id AND t.status='active' ORDER BY t.name,t.id)
)::jsonb AS detail
FROM core.courses original
JOIN core.courses c ON c.id=coalesce(original.canonical_id,original.id)
JOIN core.schools s ON s.id=c.school_id
LEFT JOIN core.campuses p ON p.id=c.campus_id AND p.school_id=s.id AND p.status='active'
LEFT JOIN core.departments d ON d.id=c.department_id AND d.school_id=s.id
LEFT JOIN core.course_categories k ON k.id=c.category_id AND k.school_id=s.id
LEFT JOIN core.course_natures n ON n.id=c.nature_id AND n.school_id=s.id
WHERE original.short_code = @short_code AND (@school::text='' OR s.slug = @school)
  AND s.status='active' AND c.status='active';

-- name: TeacherDetail :one
SELECT jsonb_build_object(
    'school', s, 'teacher', t,
    'campus', CASE WHEN p.id IS NOT NULL THEN jsonb_build_object('id', p.id, 'slug', p.slug, 'name', p.name) END,
    'department', CASE WHEN d.id IS NOT NULL THEN jsonb_build_object('id', d.id, 'name', d.name) END,
    'redirected_from', CASE WHEN original.id<>t.id THEN original.short_code ELSE '' END,
    'courses', ARRAY(SELECT to_jsonb(c) FROM core.course_teachers ct
        JOIN core.courses c ON c.id=ct.course_id
        WHERE ct.teacher_id=t.id AND c.school_id=s.id AND c.status='active' ORDER BY c.name,c.id)
)::jsonb AS detail
FROM core.teachers original
JOIN core.teachers t ON t.id=coalesce(original.canonical_id,original.id)
JOIN core.schools s ON s.id=t.school_id
LEFT JOIN core.campuses p ON p.id=t.campus_id AND p.school_id=s.id AND p.status='active'
LEFT JOIN core.departments d ON d.id=t.department_id AND d.school_id=s.id
WHERE original.short_code = @short_code AND (@school::text='' OR s.slug = @school)
  AND s.status='active' AND t.status='active';

-- name: BrowseCourses :one
WITH school AS (
    SELECT sc.id FROM core.schools sc WHERE sc.slug = @school AND (@admin::bool OR sc.status='active')
),
ratings AS (
    SELECT r.target_id,count(*) AS review_count,
        CASE WHEN count(*)>= @minimum_reviews::int THEN avg((r.ratings->>'recommendation')::int)::float8 ELSE 0 END AS score
    FROM core.reviews r JOIN school s ON s.id=r.school_id
    WHERE r.state='published' AND r.kind<>'reply' AND r.target_kind='course'
    GROUP BY r.target_id
), matches AS (
    SELECT c.id,c.campus_id,c.department_id,c.category_id,c.nature_id,
           CASE WHEN @ordering::text='code' THEN c.course_code ELSE c.name END AS label,c.updated_at,
           coalesce(r.review_count,0) AS review_count,coalesce(r.score,0) AS score,
           CASE @ordering::text WHEN 'reviews' THEN coalesce(r.review_count,0)::float8
               WHEN 'recommend' THEN coalesce(r.score,0) ELSE 0 END AS metric
    FROM core.courses c JOIN school s ON s.id=c.school_id
    LEFT JOIN ratings r ON r.target_id=c.id
    LEFT JOIN core.campuses p ON p.id=c.campus_id
    WHERE ((NOT @admin::bool AND c.status='active') OR (@admin::bool AND (@status::text IN ('','all') OR c.status = @status)))
      AND (@course_id::text='' OR c.id=nullif(@course_id,'')::uuid)
      AND (@campus::text='' OR (p.slug = @campus AND (@admin::bool OR p.status='active')))
      AND (@department::text='' OR c.department_id=nullif(@department,'')::uuid)
      AND (@category::text='' OR c.category_id=nullif(@category,'')::uuid)
      AND (@nature::text='' OR c.nature_id=nullif(@nature,'')::uuid)
      AND (@teacher_code::text='' OR EXISTS (
          SELECT FROM core.course_teachers ct JOIN core.teachers t ON ct.teacher_id=t.id
          WHERE ct.course_id=c.id AND t.school_id=c.school_id AND t.short_code = @teacher_code
            AND (@admin::bool OR t.status='active')
      ))
      AND (cardinality(@words::text[])=0 OR (
          core.search_tokens(ARRAY[c.short_code,c.course_code,c.name,c.english_name] || c.aliases || c.former_codes || c.former_names) @> core.search_query_tokens(@words::text[])
          AND NOT EXISTS (
              SELECT FROM unnest(@words::text[]) AS term
              WHERE strpos(lower(array_to_string(ARRAY[c.short_code,c.course_code,c.name,c.english_name] || c.aliases || c.former_codes || c.former_names, E'\n')), lower(term))=0
          )
      ))
), page AS (
    SELECT m.* FROM matches m
    WHERE @last_id::text='' OR CASE WHEN @ordering::text='recent'
        THEN (m.updated_at,m.id)<(@last_time::timestamptz,nullif(@last_id,'')::uuid)
        WHEN @ordering::text IN ('reviews','recommend')
        THEN (m.metric,m.id)<(@last_metric::float8,nullif(@last_id,'')::uuid)
        ELSE (m.label,m.id)>(@last_label::text,nullif(@last_id,'')::uuid) END
    ORDER BY m.metric DESC, CASE WHEN @ordering::text='recent' THEN m.updated_at END DESC,
        CASE WHEN @ordering::text IN ('recent','reviews','recommend') THEN m.id END DESC, m.label,m.id
    LIMIT @page_size
)
SELECT jsonb_build_object(
    'scores', (SELECT jsonb_object_agg(id,score) FROM page),
    'items', ARRAY(
        SELECT to_jsonb(c) || jsonb_build_object(
            'review_count',p.review_count,
            'teacher_ids', ARRAY(
                SELECT t.id FROM core.course_teachers ct JOIN core.teachers t ON t.id=ct.teacher_id
                WHERE ct.course_id=c.id AND t.school_id=c.school_id AND (@admin::bool OR t.status='active')
                ORDER BY t.id
            ),
            'teachers', ARRAY(
                SELECT jsonb_build_object('id', t.id, 'short_code', t.short_code, 'name', t.name, 'title', t.title)
                FROM core.course_teachers ct JOIN core.teachers t ON t.id=ct.teacher_id
                WHERE ct.course_id=c.id AND t.school_id=c.school_id AND (@admin::bool OR t.status='active')
                ORDER BY t.name, t.id
            )
        )
        FROM page p JOIN core.courses c ON c.id=p.id
        ORDER BY p.metric DESC, CASE WHEN @ordering::text='recent' THEN p.updated_at END DESC,
            CASE WHEN @ordering::text IN ('recent','reviews','recommend') THEN p.id END DESC, p.label,p.id
    ),
    'total', (SELECT count(*) FROM matches),
    'facets', jsonb_build_object(
        'campuses', ARRAY(
            SELECT jsonb_build_object('id',d.id,'name',d.name,'slug',d.slug,'count',g.n)
            FROM (SELECT campus_id,count(*) n FROM matches GROUP BY campus_id) g
            JOIN core.campuses d ON d.id=g.campus_id
            WHERE @admin::bool OR d.status='active' ORDER BY d.name,d.id
        ),
        'departments', ARRAY(
            SELECT jsonb_build_object('id',d.id,'name',d.name,'count',g.n)
            FROM (SELECT department_id,count(*) n FROM matches GROUP BY department_id) g
            JOIN core.departments d ON d.id=g.department_id
            WHERE @admin::bool OR d.status='active' ORDER BY d.name,d.id
        ),
        'categories', ARRAY(
            SELECT jsonb_build_object('id',d.id,'name',d.name,'count',g.n)
            FROM (SELECT category_id,count(*) n FROM matches GROUP BY category_id) g
            JOIN core.course_categories d ON d.id=g.category_id
            WHERE @admin::bool OR d.status='active' ORDER BY d.sort_order,d.name,d.id
        ),
        'natures', ARRAY(
            SELECT jsonb_build_object('id',d.id,'name',d.name,'count',g.n)
            FROM (SELECT nature_id,count(*) n FROM matches GROUP BY nature_id) g
            JOIN core.course_natures d ON d.id=g.nature_id
            WHERE @admin::bool OR d.status='active' ORDER BY d.sort_order,d.name,d.id
        )
    )
)::jsonb AS result FROM school;

-- name: BrowseTeachers :one
WITH school AS (
    SELECT sc.id FROM core.schools sc WHERE sc.slug = @school AND (@admin::bool OR sc.status='active')
),
ratings AS (
    SELECT r.target_id,count(*) AS review_count,
        CASE WHEN count(*)>= @minimum_reviews::int THEN avg((r.ratings->>'recommendation')::int)::float8 ELSE 0 END AS score
    FROM core.reviews r JOIN school s ON s.id=r.school_id
    WHERE r.state='published' AND r.kind<>'reply' AND r.target_kind='teacher'
    GROUP BY r.target_id
), matches AS (
    SELECT t.id,t.campus_id,t.department_id,
           t.name AS label,t.updated_at,
           coalesce(r.review_count,0) AS review_count,coalesce(r.score,0) AS score,
           CASE @ordering::text WHEN 'reviews' THEN coalesce(r.review_count,0)::float8
               WHEN 'recommend' THEN coalesce(r.score,0) ELSE 0 END AS metric
    FROM core.teachers t JOIN school s ON s.id=t.school_id
    LEFT JOIN ratings r ON r.target_id=t.id
    LEFT JOIN core.campuses p ON p.id=t.campus_id
    WHERE ((NOT @admin::bool AND t.status='active') OR (@admin::bool AND (@status::text IN ('','all') OR t.status = @status)))
      AND (@teacher_id::text='' OR t.id=nullif(@teacher_id,'')::uuid)
      AND (@campus::text='' OR (p.slug = @campus AND (@admin::bool OR p.status='active')))
      AND (@department::text='' OR t.department_id=nullif(@department,'')::uuid)
      AND (cardinality(@words::text[])=0 OR (
          core.search_tokens(ARRAY[t.short_code,t.name,t.title] || t.aliases) @> core.search_query_tokens(@words::text[])
          AND NOT EXISTS (
              SELECT FROM unnest(@words::text[]) AS term
              WHERE strpos(lower(array_to_string(ARRAY[t.short_code,t.name,t.title] || t.aliases, E'\n')), lower(term))=0
          )
      ))
), page AS (
    SELECT m.* FROM matches m
    WHERE @last_id::text='' OR CASE WHEN @ordering::text='recent'
        THEN (m.updated_at,m.id)<(@last_time::timestamptz,nullif(@last_id,'')::uuid)
        WHEN @ordering::text IN ('reviews','recommend')
        THEN (m.metric,m.id)<(@last_metric::float8,nullif(@last_id,'')::uuid)
        ELSE (m.label,m.id)>(@last_label::text,nullif(@last_id,'')::uuid) END
    ORDER BY m.metric DESC, CASE WHEN @ordering::text='recent' THEN m.updated_at END DESC,
        CASE WHEN @ordering::text IN ('recent','reviews','recommend') THEN m.id END DESC, m.label,m.id
    LIMIT @page_size
)
SELECT jsonb_build_object(
    'scores', (SELECT jsonb_object_agg(id,score) FROM page),
    'items', ARRAY(
        SELECT to_jsonb(t) || jsonb_build_object(
            'review_count',p.review_count,'course_count', (
                SELECT count(*) FROM core.course_teachers ct JOIN core.courses c ON c.id=ct.course_id
                WHERE ct.teacher_id=t.id AND c.school_id=t.school_id AND c.status='active'
            ))
        FROM page p JOIN core.teachers t ON t.id=p.id
        ORDER BY p.metric DESC, CASE WHEN @ordering::text='recent' THEN p.updated_at END DESC,
            CASE WHEN @ordering::text IN ('recent','reviews','recommend') THEN p.id END DESC, p.label,p.id
    ),
    'total', (SELECT count(*) FROM matches),
    'facets', jsonb_build_object(
        'campuses', ARRAY(
            SELECT jsonb_build_object('id',d.id,'name',d.name,'slug',d.slug,'count',g.n)
            FROM (SELECT campus_id,count(*) n FROM matches GROUP BY campus_id) g
            JOIN core.campuses d ON d.id=g.campus_id
            WHERE @admin::bool OR d.status='active' ORDER BY d.name,d.id
        ),
        'departments', ARRAY(
            SELECT jsonb_build_object('id',d.id,'name',d.name,'count',g.n)
            FROM (SELECT department_id,count(*) n FROM matches GROUP BY department_id) g
            JOIN core.departments d ON d.id=g.department_id
            WHERE @admin::bool OR d.status='active' ORDER BY d.name,d.id
        )
    )
)::jsonb AS result FROM school;

-- name: SearchCatalog :many
WITH hits AS (
    SELECT 'school'::text AS kind,s.slug AS school,s.id::text AS id,s.name,
           ''::text AS title,''::text AS short_code,s.code AS code,
           NULL::numeric AS credits,''::text AS department,''::text AS category_id,''::text AS category,
           CASE WHEN lower(@query::text)=ANY(ARRAY[lower(s.slug),lower(s.code),lower(s.name)]) THEN 0
                WHEN starts_with(lower(s.slug),lower(@query)) OR starts_with(lower(s.code),lower(@query)) OR starts_with(lower(s.name),lower(@query)) THEN 1
                ELSE 2 END::int AS relevance
    FROM core.schools s
    WHERE @include_schools::bool AND @kind::text IN ('all','school') AND s.status='active' AND (@school::text='' OR s.slug = @school)
      AND @department::text='' AND (@campus::text='' OR EXISTS (
          SELECT FROM core.campuses p WHERE p.school_id=s.id AND p.slug = @campus AND p.status='active'
      ))
      AND ((core.search_tokens(ARRAY[s.slug,s.code,s.name,s.short_name,s.english_name]) @> core.search_query_tokens(@words::text[])
      AND NOT EXISTS (
          SELECT FROM unnest(@words::text[]) AS term
          WHERE strpos(lower(array_to_string(ARRAY[s.slug,s.code,s.name,s.short_name,s.english_name], E'\n')), lower(term))=0
      )) OR (length(@query::text)>=3 AND @query::text OPERATOR(extensions.<%) core.join_text(ARRAY[s.slug,s.code,s.name,s.short_name,s.english_name]) AND extensions.word_similarity(@query,core.join_text(ARRAY[s.slug,s.code,s.name,s.short_name,s.english_name]))>0.8))
    UNION ALL
    SELECT 'course'::text AS kind,s.slug AS school,c.id::text AS id,c.name,
           ''::text AS title,c.short_code AS short_code,c.course_code AS code,
           c.credits,coalesce(d.name,'')::text AS department,coalesce(k.id::text,'')::text AS category_id,coalesce(k.name,'')::text AS category,
           CASE WHEN lower(@query::text)=ANY(ARRAY[lower(c.short_code),lower(c.course_code),lower(c.name)]) THEN 0
                WHEN starts_with(lower(c.short_code),lower(@query)) OR starts_with(lower(c.course_code),lower(@query)) OR starts_with(lower(c.name),lower(@query)) THEN 1
                ELSE 2 END::int AS relevance
    FROM core.courses c
    JOIN core.schools s ON s.id=c.school_id
    LEFT JOIN core.campuses p ON p.id=c.campus_id
    LEFT JOIN core.departments d ON d.id=c.department_id AND d.school_id=s.id
    LEFT JOIN core.course_categories k ON k.id=c.category_id AND k.school_id=s.id
    WHERE @kind::text IN ('all','course') AND s.status='active' AND (@school::text='' OR s.slug = @school)
      AND c.status='active' AND (@campus='' OR (p.slug = @campus AND p.status='active'))
      AND (@department='' OR c.department_id=nullif(@department,'')::uuid)
      AND ((core.search_tokens(ARRAY[c.short_code,c.course_code,c.name,c.english_name] || c.aliases || c.former_codes || c.former_names) @> core.search_query_tokens(@words::text[])
      AND NOT EXISTS (
          SELECT FROM unnest(@words::text[]) AS term
          WHERE strpos(lower(array_to_string(ARRAY[c.short_code,c.course_code,c.name,c.english_name] || c.aliases || c.former_codes || c.former_names, E'\n')), lower(term))=0
      )) OR (length(@query::text)>=3 AND @query::text OPERATOR(extensions.<%) core.join_text(ARRAY[c.short_code,c.course_code,c.name,c.english_name] || c.aliases || c.former_codes || c.former_names) AND extensions.word_similarity(@query,core.join_text(ARRAY[c.short_code,c.course_code,c.name,c.english_name] || c.aliases || c.former_codes || c.former_names))>0.8))
    UNION ALL
    SELECT 'teacher'::text AS kind,s.slug AS school,t.id::text AS id,t.name,
           t.title AS title,t.short_code AS short_code,''::text AS code,
           NULL::numeric AS credits,coalesce(d.name,'')::text AS department,''::text AS category_id,''::text AS category,
           CASE WHEN lower(@query::text)=ANY(ARRAY[lower(t.short_code),lower(t.name)]) THEN 0
                WHEN starts_with(lower(t.short_code),lower(@query)) OR starts_with(lower(t.name),lower(@query)) THEN 1
                ELSE 2 END::int AS relevance
    FROM core.teachers t
    JOIN core.schools s ON s.id=t.school_id
    LEFT JOIN core.campuses p ON p.id=t.campus_id
    LEFT JOIN core.departments d ON d.id=t.department_id AND d.school_id=s.id
    WHERE @kind::text IN ('all','teacher') AND s.status='active' AND (@school::text='' OR s.slug = @school)
      AND t.status='active' AND (@campus='' OR (p.slug = @campus AND p.status='active'))
      AND (@department='' OR t.department_id=nullif(@department,'')::uuid)
      AND ((core.search_tokens(ARRAY[t.short_code,t.name,t.title] || t.aliases) @> core.search_query_tokens(@words::text[])
      AND NOT EXISTS (
          SELECT FROM unnest(@words::text[]) AS term
          WHERE strpos(lower(array_to_string(ARRAY[t.short_code,t.name,t.title] || t.aliases, E'\n')), lower(term))=0
      )) OR (length(@query::text)>=3 AND @query::text OPERATOR(extensions.<%) core.join_text(ARRAY[t.short_code,t.name,t.title] || t.aliases) AND extensions.word_similarity(@query,core.join_text(ARRAY[t.short_code,t.name,t.title] || t.aliases))>0.8))
)
SELECT * FROM hits
WHERE (relevance,name COLLATE "C",id,kind) > (@last_rank::int,@last_label::text,@last_id::text,@last_kind::text)
ORDER BY relevance,name COLLATE "C",id,kind
LIMIT @page_size;

-- name: SearchResources :many
WITH hits AS (
 SELECT 'resource'::text AS kind,s.slug AS school,r.id::text AS id,r.title AS name,
 c.name AS title,r.short_code,c.course_code AS code,NULL::numeric AS credits,
 coalesce(d.name,'')::text AS department,r.category_id::text AS category_id,coalesce(k.names->>(@locale::text),k.names->>'zh-CN',k.names->>'en-US','')::text AS category,
 CASE WHEN lower(@query::text) IN (lower(r.title),r.short_code) THEN 0
 WHEN starts_with(lower(r.title),lower(@query)) OR starts_with(r.short_code,@query) THEN 1
 WHEN strpos(lower(r.title),lower(@query))>0 THEN 2
 ELSE 2000-least(1000,(1000*ts_rank_cd(r.search_tsv,plainto_tsquery('simple',@query)))::int)
 - (500*extensions.word_similarity(@query,core.join_text(ARRAY[r.short_code,r.title,r.description] || r.tags)))::int END::int AS relevance
 FROM core.resources r JOIN core.schools s ON s.id=r.school_id JOIN core.courses c ON c.id=r.course_id
 JOIN core.resource_categories k ON k.id=r.category_id
 LEFT JOIN core.departments d ON d.id=c.department_id LEFT JOIN core.campuses p ON p.id=r.campus_id
 WHERE @kind::text IN ('all','resource') AND r.state='published' AND r.active_version_id IS NOT NULL AND s.status='active' AND c.status='active'
 AND (@school::text='' OR s.slug = @school) AND (@campus::text='' OR (p.slug = @campus AND p.status='active'))
 AND (@department::text='' OR c.department_id=nullif(@department,'')::uuid)
 AND ((core.search_tokens(ARRAY[r.short_code,r.title,r.description] || r.tags) @> core.search_query_tokens(@words::text[])
 AND NOT EXISTS (SELECT FROM unnest(@words::text[]) AS term WHERE strpos(lower(core.join_text(ARRAY[r.short_code,r.title,r.description] || r.tags)),lower(term))=0))
 OR (length(@query)>=3 AND @query::text OPERATOR(extensions.<%) core.join_text(ARRAY[r.short_code,r.title,r.description] || r.tags))
 OR r.search_tsv @@ plainto_tsquery('simple',@query))
)
SELECT * FROM hits WHERE (relevance,name COLLATE "C",id,kind) > (@last_rank::int,@last_label::text,@last_id::text,@last_kind::text)
ORDER BY relevance,name COLLATE "C",id,kind LIMIT @page_size;

-- name: SearchPosts :many
WITH hits AS (
 SELECT 'post'::text AS kind,s.slug AS school,r.id::text AS id,r.title AS name,
 r.channel AS title,r.short_code,''::text AS code,NULL::numeric AS credits,
 ''::text AS department,''::text AS category_id,''::text AS category,
 CASE WHEN lower(@query::text) IN (lower(r.title),r.short_code) THEN 0
 WHEN starts_with(lower(r.title),lower(@query)) OR starts_with(r.short_code,@query) THEN 1
 WHEN strpos(lower(r.title),lower(@query))>0 THEN 2
 ELSE 2000-least(1000,(1000*ts_rank_cd(r.search_tsv,plainto_tsquery('simple',@query)))::int)
 - (500*extensions.word_similarity(@query,core.join_text(ARRAY[r.short_code,r.title,r.body] || r.tags)))::int END::int AS relevance
 FROM core.community_posts r JOIN core.schools s ON s.id=r.school_id LEFT JOIN core.campuses p ON p.id=r.campus_id
 WHERE @kind::text IN ('all','post') AND r.state='published' AND s.status='active'
 AND core.community_link_available(r.school_id,r.linked_kind,r.linked_id)
 AND (@school::text='' OR s.slug = @school) AND (@campus::text='' OR (p.slug = @campus AND p.status='active'))
 AND @department::text=''
 AND ((core.search_tokens(ARRAY[r.short_code,r.title,r.body] || r.tags) @> core.search_query_tokens(@words::text[])
 AND NOT EXISTS (SELECT FROM unnest(@words::text[]) AS term WHERE strpos(lower(core.join_text(ARRAY[r.short_code,r.title,r.body] || r.tags)),lower(term))=0))
 OR (length(@query)>=3 AND @query::text OPERATOR(extensions.<%) core.join_text(ARRAY[r.short_code,r.title,r.body] || r.tags))
 OR r.search_tsv @@ plainto_tsquery('simple',@query))
)
SELECT * FROM hits WHERE (relevance,name COLLATE "C",id,kind) > (@last_rank::int,@last_label::text,@last_id::text,@last_kind::text)
ORDER BY relevance,name COLLATE "C",id,kind LIMIT @page_size;
