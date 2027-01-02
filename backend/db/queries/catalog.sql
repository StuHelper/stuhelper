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
    'categories', ARRAY(SELECT to_jsonb(k)||jsonb_build_object('filter_hidden',dc.id IS NOT NULL AND dc.filter_id IS NULL,'filter_category_id',coalesce(dc.filter_id,k.id)) FROM core.course_categories k
        LEFT JOIN core.directory_categories dc ON dc.id=k.id AND NOT @admin::bool
        WHERE k.school_id=s.id AND (@admin::bool OR (k.status='active' AND (dc.id IS NULL OR EXISTS (
          SELECT FROM core.directory_variants v JOIN core.catalog_directory_policies pol ON pol.school_id=v.school_id AND pol.active_edition_id=v.edition_id
          WHERE v.school_id=k.school_id AND k.id IN (v.category_id,v.filter_category_id)
        )))) ORDER BY k.sort_order,k.name),
    'natures', ARRAY(SELECT to_jsonb(n) FROM core.course_natures n
        WHERE n.school_id=s.id AND (@admin::bool OR n.status='active') ORDER BY n.sort_order,n.name)
))::jsonb AS structure
FROM core.schools s WHERE s.slug = @school AND (@admin::bool OR s.status='active');

-- name: ActiveSchoolExists :one
SELECT EXISTS(SELECT 1 FROM core.schools WHERE slug = @school AND status = 'active')::bool;

-- name: CourseDetail :one
SELECT jsonb_build_object(
    'school', s, 'course', to_jsonb(c)||jsonb_build_object('course_kind',src.course_kind,'localized_names',src.localized_names),
    'campus', CASE WHEN p.id IS NOT NULL THEN jsonb_build_object('id', p.id, 'slug', p.slug, 'name', p.name) END,
    'department', CASE WHEN d.id IS NOT NULL THEN jsonb_build_object('id', d.id, 'name', d.name) END,
    'category', CASE WHEN k.id IS NOT NULL THEN jsonb_build_object('id', k.id, 'name', k.name,'filter_hidden',dc.id IS NOT NULL AND dc.filter_id IS NULL,'filter_category_id',coalesce(dc.filter_id,k.id),'localized_names',k.localized_names) END,
    'nature', CASE WHEN n.id IS NOT NULL THEN jsonb_build_object('id', n.id, 'name', n.name) END,
    'redirected_from', CASE WHEN original.id<>c.id THEN original.short_code ELSE '' END,
    'teachers', ARRAY(SELECT to_jsonb(t) FROM core.directory_links ct
        JOIN core.visible_teachers t ON t.id=ct.teacher_id
        WHERE ct.course_id=c.id AND t.school_id=s.id AND t.status='active' ORDER BY t.name,t.id)
)::jsonb AS detail
FROM core.courses original
JOIN core.visible_courses c ON c.id=coalesce(original.canonical_id,original.id)
JOIN core.courses src ON src.id=c.id
JOIN core.schools s ON s.id=c.school_id
LEFT JOIN core.campuses p ON p.id=c.campus_id AND p.school_id=s.id AND p.status='active'
LEFT JOIN core.departments d ON d.id=c.department_id AND d.school_id=s.id AND d.status='active'
LEFT JOIN core.course_categories k ON k.id=c.category_id AND k.school_id=s.id AND k.status='active'
LEFT JOIN core.directory_categories dc ON dc.id=k.id
LEFT JOIN core.course_natures n ON n.id=c.nature_id AND n.school_id=s.id AND n.status='active'
WHERE original.short_code = @short_code AND (@school::text='' OR s.slug = @school)
  AND s.status='active' AND c.status='active';

-- name: TeacherDetail :one
SELECT jsonb_build_object(
    'school', s, 'teacher', t,
    'campus', CASE WHEN p.id IS NOT NULL THEN jsonb_build_object('id', p.id, 'slug', p.slug, 'name', p.name) END,
    'department', CASE WHEN d.id IS NOT NULL THEN jsonb_build_object('id', d.id, 'name', d.name) END,
    'redirected_from', CASE WHEN original.id<>t.id THEN original.short_code ELSE '' END,
    'courses', ARRAY(SELECT to_jsonb(c)||jsonb_build_object('localized_names',src.localized_names,'course_kind',src.course_kind) FROM core.directory_links ct
        JOIN core.visible_courses c ON c.id=ct.course_id JOIN core.courses src ON src.id=c.id
        WHERE ct.teacher_id=t.id AND c.school_id=s.id AND c.status='active' ORDER BY c.name,c.id)
)::jsonb AS detail
FROM core.teachers original
JOIN core.visible_teachers t ON t.id=coalesce(original.canonical_id,original.id)
JOIN core.schools s ON s.id=t.school_id
LEFT JOIN core.campuses p ON p.id=t.campus_id AND p.school_id=s.id AND p.status='active'
LEFT JOIN core.departments d ON d.id=t.department_id AND d.school_id=s.id AND d.status='active'
WHERE original.short_code = @short_code AND (@school::text='' OR s.slug = @school)
  AND s.status='active' AND t.status='active';

-- name: BrowseCourses :one
WITH school AS MATERIALIZED (
    SELECT sc.id,pol.active_edition_id AS epoch,pol.school_id IS NOT NULL AS governed FROM core.schools sc
    LEFT JOIN core.catalog_directory_policies pol ON pol.school_id=sc.id AND pol.mode='governed' AND NOT @admin::bool WHERE sc.slug = @school AND (@admin::bool OR sc.status='active')
), variants AS MATERIALIZED (
    SELECT v.course_id,v.department_id,v.filter_category_id AS category_id,v.nature_id
    FROM school s JOIN core.directory_variants v ON s.governed AND v.school_id=s.id AND v.edition_id=s.epoch
    WHERE @teacher_code::text=''
      AND (@department::text='' OR v.department_id=nullif(@department,'')::uuid)
      AND (@category::text='' OR v.filter_category_id=(SELECT dc.filter_id FROM core.directory_categories dc WHERE dc.id=nullif(@category,'')::uuid AND NOT dc.retired))
      AND (@nature::text='' OR v.nature_id=nullif(@nature,'')::uuid)
    UNION
    SELECT v.course_id,v.department_id,v.filter_category_id AS category_id,v.nature_id
    FROM school s JOIN core.directory_variants v ON s.governed AND v.school_id=s.id AND v.edition_id=s.epoch
    WHERE @teacher_code::text<>''
      AND (@department::text='' OR v.department_id=nullif(@department,'')::uuid)
      AND (@category::text='' OR v.filter_category_id=(SELECT dc.filter_id FROM core.directory_categories dc WHERE dc.id=nullif(@category,'')::uuid AND NOT dc.retired))
      AND (@nature::text='' OR v.nature_id=nullif(@nature,'')::uuid)
      AND v.teacher_id IN (
         SELECT t.id FROM core.teachers orig JOIN core.visible_teachers t ON t.id=coalesce(orig.canonical_id,orig.id)
         WHERE orig.short_code = @teacher_code)
), candidate_courses AS (
    SELECT c.id,c.school_id,c.campus_id,c.department_id,c.category_id,c.nature_id,c.course_code,c.name,c.english_name,
           c.short_code,c.aliases,c.former_codes,c.former_names,c.updated_at
    FROM school s
    JOIN (SELECT DISTINCT course_id FROM variants) vc ON s.governed
    JOIN core.courses c ON c.id=vc.course_id AND c.school_id=s.id
    WHERE c.status='active'
    UNION ALL
    SELECT c.id,c.school_id,c.campus_id,c.department_id,c.category_id,c.nature_id,c.course_code,c.name,c.english_name,
           c.short_code,c.aliases,c.former_codes,c.former_names,c.updated_at
    FROM school s
    JOIN core.courses c ON NOT s.governed AND c.school_id=s.id
    WHERE ((NOT @admin::bool AND c.status='active') OR (@admin::bool AND (@status::text IN ('','all') OR c.status = @status)))
      AND (@department::text='' OR c.department_id=nullif(@department,'')::uuid)
      AND (@category::text='' OR c.category_id=nullif(@category,'')::uuid)
      AND (@nature::text='' OR c.nature_id=nullif(@nature,'')::uuid)
      AND (@teacher_code::text='' OR EXISTS (
          SELECT FROM core.course_teachers ct JOIN core.teachers t ON ct.teacher_id=t.id
          WHERE ct.course_id=c.id AND t.school_id=c.school_id AND EXISTS (
            SELECT FROM core.teachers original WHERE original.school_id=t.school_id
              AND original.short_code = @teacher_code AND coalesce(original.canonical_id,original.id)=t.id
          )
            AND (NOT @admin::bool OR ct.manual) AND (@admin::bool OR t.status='active')
      ))
), matches AS MATERIALIZED (
    SELECT c.id,c.campus_id,c.department_id,c.category_id,c.nature_id,
           CASE WHEN @ordering::text='code' THEN c.course_code ELSE c.name END AS label,c.updated_at,
           CASE @ordering::text WHEN 'reviews' THEN coalesce(stats.review_count,0)::float8
               WHEN 'recommend' THEN CASE WHEN stats.review_count > 0 AND stats.review_count >= @minimum_reviews::int
                   THEN stats.recommendation_sum::float8/stats.review_count ELSE 0 END ELSE 0 END AS metric
    FROM candidate_courses c
    LEFT JOIN core.review_target_stats stats ON @ordering::text IN ('reviews','recommend') AND stats.target_kind='course' AND stats.target_id=c.id
    LEFT JOIN core.campuses p ON @campus::text<>'' AND p.id=c.campus_id
    WHERE (@course_id::text='' OR c.id=nullif(@course_id,'')::uuid)
      AND (@campus::text='' OR (p.slug = @campus AND (@admin::bool OR p.status='active')))
      AND (cardinality(@words::text[])=0 OR (
          core.search_tokens(ARRAY[c.short_code,c.course_code,c.name,c.english_name] || c.aliases || c.former_codes || c.former_names) @> core.search_query_tokens(@words::text[])
          AND NOT EXISTS (
              SELECT FROM unnest(@words::text[]) AS term
              WHERE strpos(lower(array_to_string(ARRAY[c.short_code,c.course_code,c.name,c.english_name] || c.aliases || c.former_codes || c.former_names, E'\n')), lower(term))=0
          )
      ))
), facets AS MATERIALIZED (
    SELECT v.course_id,v.department_id,v.category_id,v.nature_id FROM variants v WHERE EXISTS (SELECT FROM matches m WHERE m.id=v.course_id)
    UNION ALL SELECT m.id,m.department_id,m.category_id,m.nature_id FROM matches m,school s WHERE NOT s.governed
), page AS MATERIALIZED (
    SELECT m.id,m.label,m.updated_at,m.metric,
           coalesce(stats.review_count,0) AS review_count,
           CASE WHEN stats.review_count > 0 AND stats.review_count >= @minimum_reviews::int
                THEN stats.recommendation_sum::float8/stats.review_count ELSE 0 END AS score
    FROM (
        SELECT m.id,m.label,m.updated_at,m.metric FROM matches m
        WHERE @last_id::text='' OR CASE WHEN @ordering::text='recent'
            THEN (m.updated_at,m.id)<(@last_time::timestamptz,nullif(@last_id,'')::uuid)
            WHEN @ordering::text IN ('reviews','recommend')
            THEN (m.metric,m.id)<(@last_metric::float8,nullif(@last_id,'')::uuid)
            ELSE (m.label,m.id)>(@last_label::text,nullif(@last_id,'')::uuid) END
        ORDER BY m.metric DESC, CASE WHEN @ordering::text='recent' THEN m.updated_at END DESC,
            CASE WHEN @ordering::text IN ('recent','reviews','recommend') THEN m.id END DESC, m.label,m.id
        LIMIT @page_size
    ) m
    LEFT JOIN core.review_target_stats stats ON stats.target_kind='course' AND stats.target_id=m.id
)
SELECT jsonb_build_object(
    'epoch',coalesce(school.epoch,0), 'scores', (SELECT jsonb_object_agg(id,score) FROM page),
    'items', ARRAY(
        SELECT to_jsonb(c) || jsonb_build_object(
            'review_count',p.review_count,'department_id',case when d.course_id is null then c.department_id else d.department_id end,
            'teacher_ids', tl.teacher_ids,
            'teachers', tl.teachers
        )
        FROM page p JOIN core.courses c ON c.id=p.id
        LEFT JOIN core.directory_courses d ON d.course_id=c.id AND d.school_id=c.school_id AND d.edition_id=(SELECT epoch FROM school)
        LEFT JOIN LATERAL (
            SELECT coalesce(array_agg(t.id ORDER BY t.id), '{}'::uuid[]) AS teacher_ids,
                   coalesce(jsonb_agg(jsonb_build_object('id', t.id, 'short_code', t.short_code, 'name', t.name, 'title', t.title) ORDER BY t.name, t.id), '[]'::jsonb) AS teachers
            FROM (
                SELECT DISTINCT v.teacher_id FROM school s JOIN core.directory_variants v ON s.governed AND v.school_id=s.id AND v.edition_id=s.epoch AND v.course_id=c.id AND v.teacher_id IS NOT NULL
                UNION ALL
                SELECT ct.teacher_id FROM school s JOIN core.course_teachers ct ON NOT s.governed AND ct.course_id=c.id WHERE NOT @admin::bool OR ct.manual
            ) l
            JOIN core.teachers t ON t.id=l.teacher_id AND t.school_id=c.school_id AND (@admin::bool OR t.status='active')
        ) tl ON true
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
            FROM (SELECT department_id,count(DISTINCT course_id) n FROM facets GROUP BY department_id) g
            JOIN core.departments d ON d.id=g.department_id
            WHERE @admin::bool OR d.status='active' ORDER BY d.name,d.id
        ),
        'categories', ARRAY(
            SELECT jsonb_build_object('id',d.id,'name',d.name,'localized_names',d.localized_names,'count',g.n)
            FROM (SELECT category_id,count(DISTINCT course_id) n FROM facets GROUP BY category_id) g
            JOIN core.course_categories d ON d.id=g.category_id
            WHERE @admin::bool OR d.status='active' ORDER BY d.sort_order,d.name,d.id
        ),
        'natures', ARRAY(
            SELECT jsonb_build_object('id',d.id,'name',d.name,'count',g.n)
            FROM (SELECT nature_id,count(DISTINCT course_id) n FROM facets GROUP BY nature_id) g
            JOIN core.course_natures d ON d.id=g.nature_id
            WHERE @admin::bool OR d.status='active' ORDER BY d.sort_order,d.name,d.id
        )
    )
)::jsonb AS result FROM school
WHERE NOT school.governed OR @category::text='' OR EXISTS (
 SELECT FROM core.directory_categories k WHERE k.school_id=school.id AND k.id=nullif(@category,'')::uuid AND NOT k.retired AND k.filter_id IS NOT NULL
);

-- name: BrowseTeachers :one
WITH school AS MATERIALIZED (
    SELECT sc.id,pol.active_edition_id AS epoch,pol.school_id IS NOT NULL AS governed FROM core.schools sc
    LEFT JOIN core.catalog_directory_policies pol ON pol.school_id=sc.id AND pol.mode='governed' AND NOT @admin::bool WHERE sc.slug = @school AND (@admin::bool OR sc.status='active')
), candidate_teachers AS (
    SELECT t.id,t.school_id,t.campus_id,t.department_id,t.short_code,t.name,t.title,t.aliases,t.updated_at
    FROM school s
    JOIN core.directory_teachers d ON s.governed AND d.edition_id=s.epoch AND d.school_id=s.id
    JOIN core.teachers t ON t.id=d.teacher_id AND t.school_id=s.id
    WHERE NOT @admin::bool AND t.status='active'
      AND (d.visible_by_teaching
        OR (d.visible_by_official AND t.official_matched AND (t.official_match_source='manual' OR (t.name=t.official_matched_name AND t.department_id IS NOT DISTINCT FROM t.official_matched_department_id)))
        OR (d.visible_by_homepage AND EXISTS (SELECT FROM core.directory_homepages hp WHERE hp.school_id=t.school_id AND hp.teacher_id=t.id AND (hp.manual OR (t.name=hp.matched_name AND t.department_id IS NOT DISTINCT FROM hp.matched_department_id)))))
    UNION ALL
    SELECT t.id,t.school_id,t.campus_id,t.department_id,t.short_code,t.name,t.title,t.aliases,t.updated_at
    FROM school s
    JOIN core.teachers t ON NOT s.governed AND t.school_id=s.id
    WHERE ((NOT @admin::bool AND t.status='active') OR (@admin::bool AND (@status::text IN ('','all') OR t.status = @status)))
), matches AS MATERIALIZED (
    SELECT t.id,t.school_id,t.campus_id,t.department_id,
           t.name AS label,t.updated_at,
           CASE @ordering::text WHEN 'reviews' THEN coalesce(stats.review_count,0)::float8
               WHEN 'recommend' THEN CASE WHEN means.samples >= @minimum_reviews::int THEN means.mean ELSE 0 END ELSE 0 END AS metric
    FROM candidate_teachers t
    LEFT JOIN core.teacher_course_means means ON @ordering::text='recommend' AND means.teacher_id=t.id AND means.school_id=t.school_id
    LEFT JOIN core.review_target_stats stats ON @ordering::text='reviews' AND stats.target_kind='teacher' AND stats.target_id=t.id
    LEFT JOIN core.campuses p ON @campus::text<>'' AND p.id=t.campus_id
    WHERE (@teacher_id::text='' OR t.id=nullif(@teacher_id,'')::uuid)
      AND (@campus::text='' OR (p.slug = @campus AND (@admin::bool OR p.status='active')))
      AND (@department::text='' OR t.department_id=nullif(@department,'')::uuid)
      AND (cardinality(@words::text[])=0 OR (
          core.search_tokens(ARRAY[t.short_code,t.name,t.title] || t.aliases) @> core.search_query_tokens(@words::text[])
          AND NOT EXISTS (
              SELECT FROM unnest(@words::text[]) AS term
              WHERE strpos(lower(array_to_string(ARRAY[t.short_code,t.name,t.title] || t.aliases, E'\n')), lower(term))=0
          )
      ))
), page AS MATERIALIZED (
    SELECT m.id,m.label,m.updated_at,m.metric,
           coalesce(stats.review_count,0) AS review_count,
           CASE WHEN means.samples >= @minimum_reviews::int THEN means.mean ELSE 0 END AS score
    FROM (
        SELECT m.id,m.school_id,m.label,m.updated_at,m.metric FROM matches m
        WHERE @last_id::text='' OR CASE WHEN @ordering::text='recent'
            THEN (m.updated_at,m.id)<(@last_time::timestamptz,nullif(@last_id,'')::uuid)
            WHEN @ordering::text IN ('reviews','recommend')
            THEN (m.metric,m.id)<(@last_metric::float8,nullif(@last_id,'')::uuid)
            ELSE (m.label,m.id)>(@last_label::text,nullif(@last_id,'')::uuid) END
        ORDER BY m.metric DESC, CASE WHEN @ordering::text='recent' THEN m.updated_at END DESC,
            CASE WHEN @ordering::text IN ('recent','reviews','recommend') THEN m.id END DESC, m.label,m.id
        LIMIT @page_size
    ) m
    LEFT JOIN core.review_target_stats stats ON stats.target_kind='teacher' AND stats.target_id=m.id
    LEFT JOIN core.teacher_course_means means ON means.teacher_id=m.id AND means.school_id=m.school_id
)
SELECT jsonb_build_object(
    'epoch',coalesce(school.epoch,0), 'scores', (SELECT jsonb_object_agg(id,score) FROM page),
    'items', ARRAY(
        SELECT to_jsonb(t) || jsonb_build_object(
            'review_count',p.review_count,'course_count', (
                SELECT count(*) FROM (
                    SELECT DISTINCT v.course_id FROM school s JOIN core.directory_variants v ON s.governed AND v.edition_id=s.epoch AND v.school_id=s.id AND v.teacher_id=t.id
                    JOIN core.courses c ON c.id=v.course_id AND c.school_id=s.id AND c.status='active'
                    UNION ALL
                    SELECT ct.course_id FROM school s JOIN core.course_teachers ct ON NOT s.governed AND ct.teacher_id=t.id
                    JOIN core.courses c ON c.id=ct.course_id AND c.school_id=s.id AND c.status='active'
                ) cc
            ),
            'homepage_photo_url', CASE
                WHEN coalesce(ctrl.page_visibility, 'visible') = 'visible'
                 AND NOT EXISTS (
                     SELECT 1 FROM jsonb_array_elements(coalesce(ctrl.rules, '[]'::jsonb)) rule
                     WHERE rule->'field'->>'field' = 'photo' AND coalesce((rule->>'hidden')::bool, false)
                 )
                 AND (
                     (
                         ctrl.override_photo_asset_id IS NOT NULL
                         AND NOT EXISTS (SELECT FROM core.media_assets a WHERE a.id=ctrl.override_photo_asset_id AND a.sha256=ANY(al.excluded_photo_sha256s))
                         AND (
                             coalesce(ctrl.independent, false)
                             OR effective.id IS NOT NULL
                         )
                     )
                     OR (
                         (coalesce(al.fields_customized, false) = false OR coalesce(al.allowed_fields, '[]'::jsonb) @> '[{"field":"photo"}]'::jsonb)
                         AND effective.photo_asset_id IS NOT NULL
                         AND NOT EXISTS (SELECT FROM core.media_assets a WHERE a.id=effective.photo_asset_id AND a.sha256=ANY(al.excluded_photo_sha256s))
                     )
                 )
                THEN '/api/v1/schools/' || @school::text || '/teachers/' || t.short_code || '/homepage/photo'
                ELSE '' END)
        FROM page p JOIN core.teachers t ON t.id=p.id
        LEFT JOIN LATERAL (
            SELECT id,photo_asset_id FROM (
                SELECT 0 AS prio,hp.id,hp.photo_asset_id,hp.updated_at
                FROM core.teacher_homepage_match_decisions hmd
                JOIN core.teacher_homepage_profiles hp ON hp.school_id=hmd.school_id AND hp.id=hmd.profile_id
                WHERE hmd.school_id=t.school_id AND hmd.teacher_id=t.id AND hmd.action='bind' AND hp.present
                UNION ALL
                SELECT 1 AS prio,hp.id,hp.photo_asset_id,hp.updated_at
                FROM core.teacher_homepage_profiles hp
                WHERE hp.school_id=t.school_id AND hp.auto_teacher_id=t.id AND hp.present
                  AND NOT EXISTS (
                      SELECT FROM core.teacher_homepage_match_decisions hmd
                      WHERE hmd.school_id=hp.school_id AND hmd.profile_id=hp.id
                  )
            ) cand
            ORDER BY prio,updated_at DESC,id DESC LIMIT 1
        ) effective ON true
        LEFT JOIN core.teacher_homepage_controls ctrl ON ctrl.school_id=t.school_id AND ctrl.teacher_id=t.id
        LEFT JOIN core.teacher_homepage_allowlists al ON al.school_id=t.school_id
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

-- name: ActiveSearchSchools :many
SELECT slug FROM core.schools WHERE status='active' ORDER BY slug;

-- name: SearchCatalog :many
WITH token_page AS MATERIALIZED (
    SELECT * FROM (
        SELECT 'school'::text AS kind,s.slug AS school,s.id::text AS id,s.name,
               ''::text AS title,''::text AS short_code,s.code AS code,
               NULL::numeric AS credits,''::text AS department,''::text AS category_id,''::text AS category,
               CASE WHEN lower(@query::text)=ANY(ARRAY[lower(s.slug),lower(s.code),lower(s.name)]) THEN 0
                    WHEN starts_with(lower(s.slug),lower(@query)) OR starts_with(lower(s.code),lower(@query)) OR starts_with(lower(s.name),lower(@query)) THEN 1
                    ELSE 2 END::int AS relevance
        FROM core.schools s
        WHERE @include_schools::bool AND @kind::text IN ('all','school') AND s.status='active' AND (@school::text='' OR s.slug = @school)
          AND (s.slug || ':school') = ANY(@allowed_scopes::text[])
          AND @department::text='' AND (@campus::text='' OR EXISTS (
              SELECT FROM core.campuses p WHERE p.school_id=s.id AND p.slug = @campus AND p.status='active'
          ))
          AND core.search_tokens(ARRAY[s.slug,s.code,s.name,s.short_name,s.english_name]) @> core.search_query_tokens(@words::text[])
          AND NOT EXISTS (
              SELECT FROM unnest(@words::text[]) AS term
              WHERE strpos(lower(array_to_string(ARRAY[s.slug,s.code,s.name,s.short_name,s.english_name], E'\n')), lower(term))=0
          )
        UNION ALL
        SELECT 'course'::text AS kind,s.slug AS school,c.id::text AS id,c.name,
               ''::text AS title,c.short_code AS short_code,c.course_code AS code,
               c.credits,coalesce(d.name,'')::text AS department,coalesce(k.id::text,'')::text AS category_id,coalesce(k.name,'')::text AS category,
               CASE WHEN lower(@query::text)=ANY(ARRAY[lower(c.short_code),lower(c.course_code),lower(c.name)]) THEN 0
                    WHEN starts_with(lower(c.short_code),lower(@query)) OR starts_with(lower(c.course_code),lower(@query)) OR starts_with(lower(c.name),lower(@query)) THEN 1
                    ELSE 2 END::int AS relevance
        FROM core.visible_courses c
        JOIN core.schools s ON s.id=c.school_id
        LEFT JOIN core.campuses p ON p.id=c.campus_id
        LEFT JOIN core.departments d ON d.id=c.department_id AND d.school_id=s.id AND d.status='active'
        LEFT JOIN core.course_categories k ON k.id=c.category_id AND k.school_id=s.id AND k.status='active'
        WHERE @kind::text IN ('all','course') AND s.status='active' AND (@school::text='' OR s.slug = @school)
          AND (s.slug || ':course') = ANY(@allowed_scopes::text[])
          AND c.status='active' AND (@campus='' OR (p.slug = @campus AND p.status='active'))
          AND (@department='' OR c.department_id=nullif(@department,'')::uuid)
          AND core.search_tokens(ARRAY[c.short_code,c.course_code,c.name,c.english_name] || c.aliases || c.former_codes || c.former_names) @> core.search_query_tokens(@words::text[])
          AND NOT EXISTS (
              SELECT FROM unnest(@words::text[]) AS term
              WHERE strpos(lower(array_to_string(ARRAY[c.short_code,c.course_code,c.name,c.english_name] || c.aliases || c.former_codes || c.former_names, E'\n')), lower(term))=0
          )
        UNION ALL
        SELECT 'teacher'::text AS kind,s.slug AS school,t.id::text AS id,t.name,
               t.title AS title,t.short_code AS short_code,''::text AS code,
               NULL::numeric AS credits,coalesce(d.name,'')::text AS department,''::text AS category_id,''::text AS category,
               CASE WHEN lower(@query::text)=ANY(ARRAY[lower(t.short_code),lower(t.name)]) THEN 0
                    WHEN starts_with(lower(t.short_code),lower(@query)) OR starts_with(lower(t.name),lower(@query)) THEN 1
                    ELSE 2 END::int AS relevance
        FROM core.visible_teachers t
        JOIN core.schools s ON s.id=t.school_id
        LEFT JOIN core.campuses p ON p.id=t.campus_id
        LEFT JOIN core.departments d ON d.id=t.department_id AND d.school_id=s.id AND d.status='active'
        WHERE @kind::text IN ('all','teacher') AND s.status='active' AND (@school::text='' OR s.slug = @school)
          AND (s.slug || ':teacher') = ANY(@allowed_scopes::text[])
          AND t.status='active' AND (@campus='' OR (p.slug = @campus AND p.status='active'))
          AND (@department='' OR t.department_id=nullif(@department,'')::uuid)
          AND core.search_tokens(ARRAY[t.short_code,t.name,t.title] || t.aliases) @> core.search_query_tokens(@words::text[])
          AND NOT EXISTS (
              SELECT FROM unnest(@words::text[]) AS term
              WHERE strpos(lower(array_to_string(ARRAY[t.short_code,t.name,t.title] || t.aliases, E'\n')), lower(term))=0
          )
    ) th
    WHERE (th.relevance,th.name COLLATE "C",th.id,th.kind) > (@last_rank::int,@last_label::text,@last_id::text,@last_kind::text)
), need_fuzzy AS MATERIALIZED (
    SELECT (length(@query::text)>=3 AND (SELECT count(*) FROM (SELECT 1 FROM token_page WHERE relevance < 2 LIMIT @page_size) x) < @page_size) AS yes
), fuzzy_hits AS (
    SELECT * FROM (
        SELECT 'school'::text AS kind,s.slug AS school,s.id::text AS id,s.name,
               ''::text AS title,''::text AS short_code,s.code AS code,
               NULL::numeric AS credits,''::text AS department,''::text AS category_id,''::text AS category,
               CASE WHEN lower(@query::text)=ANY(ARRAY[lower(s.slug),lower(s.code),lower(s.name)]) THEN 0
                    WHEN starts_with(lower(s.slug),lower(@query)) OR starts_with(lower(s.code),lower(@query)) OR starts_with(lower(s.name),lower(@query)) THEN 1
                    ELSE 2 END::int AS relevance
        FROM need_fuzzy nf
        JOIN core.schools s ON nf.yes
        WHERE @include_schools::bool AND @kind::text IN ('all','school') AND s.status='active' AND (@school::text='' OR s.slug = @school)
          AND (s.slug || ':school') = ANY(@allowed_scopes::text[])
          AND @department::text='' AND (@campus::text='' OR EXISTS (
              SELECT FROM core.campuses p WHERE p.school_id=s.id AND p.slug = @campus AND p.status='active'
          ))
          AND @query::text OPERATOR(extensions.<%) core.join_text(ARRAY[s.slug,s.code,s.name,s.short_name,s.english_name])
          AND extensions.word_similarity(@query,core.join_text(ARRAY[s.slug,s.code,s.name,s.short_name,s.english_name]))>0.8
          AND NOT EXISTS (SELECT FROM token_page tp WHERE tp.kind='school' AND tp.id=s.id::text)
        UNION ALL
        SELECT 'course'::text AS kind,s.slug AS school,c.id::text AS id,c.name,
               ''::text AS title,c.short_code AS short_code,c.course_code AS code,
               c.credits,coalesce(d.name,'')::text AS department,coalesce(k.id::text,'')::text AS category_id,coalesce(k.name,'')::text AS category,
               CASE WHEN lower(@query::text)=ANY(ARRAY[lower(c.short_code),lower(c.course_code),lower(c.name)]) THEN 0
                    WHEN starts_with(lower(c.short_code),lower(@query)) OR starts_with(lower(c.course_code),lower(@query)) OR starts_with(lower(c.name),lower(@query)) THEN 1
                    ELSE 2 END::int AS relevance
        FROM need_fuzzy nf
        JOIN core.visible_courses c ON nf.yes
        JOIN core.schools s ON s.id=c.school_id
        LEFT JOIN core.campuses p ON p.id=c.campus_id
        LEFT JOIN core.departments d ON d.id=c.department_id AND d.school_id=s.id AND d.status='active'
        LEFT JOIN core.course_categories k ON k.id=c.category_id AND k.school_id=s.id AND k.status='active'
        WHERE @kind::text IN ('all','course') AND s.status='active' AND (@school::text='' OR s.slug = @school)
          AND (s.slug || ':course') = ANY(@allowed_scopes::text[])
          AND c.status='active' AND (@campus='' OR (p.slug = @campus AND p.status='active'))
          AND (@department='' OR c.department_id=nullif(@department,'')::uuid)
          AND @query::text OPERATOR(extensions.<%) core.join_text(ARRAY[c.short_code,c.course_code,c.name,c.english_name] || c.aliases || c.former_codes || c.former_names)
          AND extensions.word_similarity(@query,core.join_text(ARRAY[c.short_code,c.course_code,c.name,c.english_name] || c.aliases || c.former_codes || c.former_names))>0.8
          AND NOT EXISTS (SELECT FROM token_page tp WHERE tp.kind='course' AND tp.id=c.id::text)
        UNION ALL
        SELECT 'teacher'::text AS kind,s.slug AS school,t.id::text AS id,t.name,
               t.title AS title,t.short_code AS short_code,''::text AS code,
               NULL::numeric AS credits,coalesce(d.name,'')::text AS department,''::text AS category_id,''::text AS category,
               CASE WHEN lower(@query::text)=ANY(ARRAY[lower(t.short_code),lower(t.name)]) THEN 0
                    WHEN starts_with(lower(t.short_code),lower(@query)) OR starts_with(lower(t.name),lower(@query)) THEN 1
                    ELSE 2 END::int AS relevance
        FROM need_fuzzy nf
        JOIN core.visible_teachers t ON nf.yes
        JOIN core.schools s ON s.id=t.school_id
        LEFT JOIN core.campuses p ON p.id=t.campus_id
        LEFT JOIN core.departments d ON d.id=t.department_id AND d.school_id=s.id AND d.status='active'
        WHERE @kind::text IN ('all','teacher') AND s.status='active' AND (@school::text='' OR s.slug = @school)
          AND (s.slug || ':teacher') = ANY(@allowed_scopes::text[])
          AND t.status='active' AND (@campus='' OR (p.slug = @campus AND p.status='active'))
          AND (@department='' OR t.department_id=nullif(@department,'')::uuid)
          AND @query::text OPERATOR(extensions.<%) core.join_text(ARRAY[t.short_code,t.name,t.title] || t.aliases)
          AND extensions.word_similarity(@query,core.join_text(ARRAY[t.short_code,t.name,t.title] || t.aliases))>0.8
          AND NOT EXISTS (SELECT FROM token_page tp WHERE tp.kind='teacher' AND tp.id=t.id::text)
    ) fh
    WHERE (fh.relevance,fh.name COLLATE "C",fh.id,fh.kind) > (@last_rank::int,@last_label::text,@last_id::text,@last_kind::text)
), hits AS (
    SELECT * FROM token_page
    UNION ALL
    SELECT * FROM fuzzy_hits
)
SELECT * FROM hits
ORDER BY relevance,name COLLATE "C",id,kind
LIMIT @page_size;

-- name: SearchResources :many
WITH hits AS (
 SELECT 'resource'::text AS kind,r.school_slug AS school,r.id::text AS id,r.title AS name,
 c.name AS title,r.short_code,c.course_code AS code,NULL::numeric AS credits,
 coalesce(d.name,'')::text AS department,r.category_id::text AS category_id,coalesce(k.names->>(@locale::text),k.names->>'zh-CN',k.names->>'en-US','')::text AS category,
 CASE WHEN lower(@query::text) IN (lower(r.title),r.short_code) THEN 0
 WHEN starts_with(lower(r.title),lower(@query)) OR starts_with(r.short_code,@query) THEN 1
 WHEN strpos(lower(r.title),lower(@query))>0 THEN 2
 ELSE 2000-least(1000,(1000*ts_rank_cd(r.search_tsv,plainto_tsquery('simple',@query)))::int)
 - (500*extensions.word_similarity(@query,core.join_text(ARRAY[r.short_code,r.title,r.description] || r.tags)))::int END::int AS relevance
 FROM core.visible_resources r JOIN core.courses c ON c.id=r.course_id
 JOIN core.resource_categories k ON k.id=r.category_id
 LEFT JOIN core.departments d ON d.id=c.department_id AND d.status='active' LEFT JOIN core.campuses p ON p.id=r.campus_id
 WHERE @kind::text IN ('all','resource')
 AND (r.school_slug || ':resource') = ANY(@allowed_scopes::text[])
 AND (@school::text='' OR r.school_slug = @school) AND (@campus::text='' OR (p.slug = @campus AND p.status='active'))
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
 SELECT 'post'::text AS kind,r.school_slug AS school,r.id::text AS id,r.title AS name,
 r.channel AS title,r.short_code,''::text AS code,NULL::numeric AS credits,
 ''::text AS department,''::text AS category_id,''::text AS category,
 CASE WHEN lower(@query::text) IN (lower(r.title),r.short_code) THEN 0
 WHEN starts_with(lower(r.title),lower(@query)) OR starts_with(r.short_code,@query) THEN 1
 WHEN strpos(lower(r.title),lower(@query))>0 THEN 2
 ELSE 2000-least(1000,(1000*ts_rank_cd(r.search_tsv,plainto_tsquery('simple',@query)))::int)
 - (500*extensions.word_similarity(@query,core.join_text(ARRAY[r.short_code,r.title,r.body] || r.tags)))::int END::int AS relevance
 FROM core.visible_community_posts r LEFT JOIN core.campuses p ON p.id=r.campus_id
 WHERE @kind::text IN ('all','post')
 AND (r.school_slug || ':post') = ANY(@allowed_scopes::text[])
 AND (@school::text='' OR r.school_slug = @school) AND (@campus::text='' OR (p.slug = @campus AND p.status='active'))
 AND @department::text=''
 AND ((core.search_tokens(ARRAY[r.short_code,r.title,r.body] || r.tags) @> core.search_query_tokens(@words::text[])
 AND NOT EXISTS (SELECT FROM unnest(@words::text[]) AS term WHERE strpos(lower(core.join_text(ARRAY[r.short_code,r.title,r.body] || r.tags)),lower(term))=0))
 OR (length(@query)>=3 AND @query::text OPERATOR(extensions.<%) core.join_text(ARRAY[r.short_code,r.title,r.body] || r.tags))
 OR r.search_tsv @@ plainto_tsquery('simple',@query))
)
SELECT * FROM hits WHERE (relevance,name COLLATE "C",id,kind) > (@last_rank::int,@last_label::text,@last_id::text,@last_kind::text)
ORDER BY relevance,name COLLATE "C",id,kind LIMIT @page_size;

-- name: RecordCourseVisit :one
WITH target AS (
    SELECT c.id AS course_id, c.school_id, s.slug AS school_slug
    FROM core.courses original
    JOIN core.visible_courses c ON c.id = coalesce(original.canonical_id, original.id)
    JOIN core.schools s ON s.id = c.school_id
    WHERE s.slug = sqlc.arg(school)::text AND original.short_code = sqlc.arg(short_code)::text
      AND s.status = 'active' AND c.status = 'active'
), recent AS (
    INSERT INTO core.recent_courses(user_id, school_id, course_id, visited_at)
    SELECT sqlc.arg(uid)::text::uuid, t.school_id, t.course_id, now() FROM target t
    ON CONFLICT (user_id, course_id) DO UPDATE SET school_id = excluded.school_id, visited_at = now()
    RETURNING course_id
), activity AS (
    INSERT INTO core.target_daily_activity(school_id, target_kind, target_id, day, views)
    SELECT t.school_id, 'course', t.course_id, (now() AT TIME ZONE 'Asia/Shanghai')::date, 1 FROM target t
    ON CONFLICT (target_kind, target_id, day) DO UPDATE SET views = core.target_daily_activity.views + 1
    RETURNING target_id
)
SELECT t.course_id::text AS course_id FROM target t JOIN recent ON true JOIN activity ON true;

-- name: ListUserRecentCourseSchools :many
SELECT DISTINCT c.school_slug AS school
FROM core.recent_courses rc
JOIN core.visible_courses c ON c.id = rc.course_id
WHERE rc.user_id = sqlc.arg(uid)::text::uuid
ORDER BY c.school_slug ASC;

-- name: ListRecentCourses :many
SELECT
    rc.course_id::text AS course_id,
    c.short_code,
    c.course_code,
    c.name,
    c.english_name,
    c.credits,
    c.school_slug AS school,
    coalesce(d.name, '')::text AS department,
    rc.visited_at
FROM core.recent_courses rc
JOIN core.visible_courses c ON c.id = rc.course_id
LEFT JOIN core.departments d ON d.id = c.department_id AND d.status='active'
WHERE rc.user_id = sqlc.arg(uid)::text::uuid
  AND c.school_slug = ANY(sqlc.arg(schools)::text[])
ORDER BY rc.visited_at DESC, rc.course_id ASC
LIMIT sqlc.arg(page_size)::int;

-- name: DeleteUserRecentCourses :exec
DELETE FROM core.recent_courses WHERE user_id = sqlc.arg(uid)::text::uuid;

-- name: PruneRecentCourses :execrows
DELETE FROM core.recent_courses WHERE ctid = ANY(ARRAY(
    SELECT ctid FROM core.recent_courses
    WHERE visited_at <= now() - interval '180 days'
    ORDER BY visited_at ASC LIMIT 1000 FOR UPDATE SKIP LOCKED
));

-- name: MoveRecentCoursesOnMerge :exec
WITH activity AS (
    DELETE FROM core.target_daily_activity
    WHERE target_kind='course' AND target_id=sqlc.arg(source)::text::uuid AND school_id=sqlc.arg(sid)::text::uuid
    RETURNING school_id,day,views,favorites,reviews,interactions
), combined AS (
    INSERT INTO core.target_daily_activity AS d(school_id,target_kind,target_id,day,views,favorites,reviews,interactions)
    SELECT school_id,'course',sqlc.arg(target)::text::uuid,day,views,favorites,reviews,interactions FROM activity
    ORDER BY day ON CONFLICT (target_kind,target_id,day) DO UPDATE
    SET views=d.views+excluded.views, favorites=d.favorites+excluded.favorites,
        reviews=d.reviews+excluded.reviews, interactions=d.interactions+excluded.interactions
), moved AS (
    SELECT user_id, max(visited_at) AS visited_at
    FROM core.recent_courses
    WHERE course_id IN (sqlc.arg(source)::text::uuid, sqlc.arg(target)::text::uuid)
    GROUP BY user_id
), del AS (
    DELETE FROM core.recent_courses WHERE course_id = sqlc.arg(source)::text::uuid
)
INSERT INTO core.recent_courses(user_id, school_id, course_id, visited_at)
SELECT m.user_id, sqlc.arg(sid)::text::uuid, sqlc.arg(target)::text::uuid, m.visited_at FROM moved m
ON CONFLICT (user_id, course_id) DO UPDATE SET visited_at = GREATEST(core.recent_courses.visited_at, excluded.visited_at);

-- name: GetHeatSettings :one
SELECT view_weight, favorite_weight, review_weight, interaction_weight, window_days, min_samples, revision, updated_at
FROM core.search_heat_settings WHERE singleton = true;

-- name: LockHeatSettings :one
SELECT view_weight, favorite_weight, review_weight, interaction_weight, window_days, min_samples, revision, updated_at
FROM core.search_heat_settings WHERE singleton = true FOR UPDATE;

-- name: UpdateHeatSettings :one
UPDATE core.search_heat_settings
SET view_weight = sqlc.arg(view_weight)::float8,
    favorite_weight = sqlc.arg(favorite_weight)::float8,
    review_weight = sqlc.arg(review_weight)::float8,
    interaction_weight = sqlc.arg(interaction_weight)::float8,
    window_days = sqlc.arg(window_days)::int,
    min_samples = sqlc.arg(min_samples)::int,
    revision = revision + 1,
    updated_by = sqlc.arg(actor_id)::text::uuid,
    updated_at = now()
WHERE singleton = true AND revision = sqlc.arg(expected)::int
RETURNING view_weight, favorite_weight, review_weight, interaction_weight, window_days, min_samples, revision, updated_at;

-- name: RefreshPopularRankings :exec
WITH cfg AS MATERIALIZED (
    SELECT view_weight, favorite_weight, review_weight, interaction_weight, window_days, min_samples,
           ((now() AT TIME ZONE 'Asia/Shanghai')::date - (window_days - 1)) AS start_day,
           ((((now() AT TIME ZONE 'Asia/Shanghai')::date - (window_days - 1))::timestamp) AT TIME ZONE 'Asia/Shanghai') AS start_at
    FROM core.search_heat_settings WHERE singleton = true
    FOR UPDATE
), existing AS MATERIALIZED (
    SELECT school_id, target_kind, target_id
    FROM core.popular_rankings
    ORDER BY school_id ASC, target_kind ASC, target_id ASC
    FOR UPDATE
), signals AS (
    SELECT a.school_id, a.target_kind, a.target_id,
           sum(a.views)::bigint AS views, sum(a.favorites)::bigint AS favorites,
           sum(a.reviews)::bigint AS reviews, sum(a.interactions)::bigint AS interactions
    FROM core.target_daily_activity a, cfg
    WHERE a.day >= cfg.start_day
    GROUP BY a.school_id, a.target_kind, a.target_id
    UNION ALL
    SELECT vt.school_id, fi.target_kind, fi.target_id, 0::bigint, count(*)::bigint, 0::bigint, 0::bigint
    FROM core.favorite_items fi
    JOIN core.visible_targets vt ON vt.target_kind = fi.target_kind AND vt.target_id = fi.target_id
    CROSS JOIN cfg
    WHERE fi.target_kind IN ('course','teacher','resource')
      AND fi.created_at >= cfg.start_at
    GROUP BY vt.school_id, fi.target_kind, fi.target_id
    UNION ALL
    SELECT r.school_id, r.target_kind, r.target_id, 0::bigint, 0::bigint, count(*)::bigint, 0::bigint
    FROM core.visible_reviews r, cfg
    WHERE r.kind <> 'reply' AND r.created_at >= cfg.start_at
    GROUP BY r.school_id, r.target_kind, r.target_id
    UNION ALL
    SELECT r.school_id, r.target_kind, r.target_id, 0::bigint, 0::bigint, 0::bigint, count(*)::bigint
    FROM core.review_votes rv
    JOIN core.visible_reviews r ON r.id = rv.review_id
    CROSS JOIN cfg
    WHERE rv.created_at >= cfg.start_at
    GROUP BY r.school_id, r.target_kind, r.target_id
), agg AS (
    SELECT s.school_id, s.target_kind, s.target_id,
           (sum(s.views) * cfg.view_weight
            + sum(s.favorites) * cfg.favorite_weight
            + sum(s.reviews) * cfg.review_weight
            + sum(s.interactions) * cfg.interaction_weight)::float8 AS score,
           (sum(s.views) + sum(s.favorites) + sum(s.reviews) + sum(s.interactions))::bigint AS samples
    FROM signals s, cfg
    GROUP BY s.school_id, s.target_kind, s.target_id, cfg.view_weight, cfg.favorite_weight, cfg.review_weight, cfg.interaction_weight, cfg.min_samples
    HAVING (sum(s.views) + sum(s.favorites) + sum(s.reviews) + sum(s.interactions)) >= cfg.min_samples
), pruned AS (
    DELETE FROM core.popular_rankings p
    USING existing e
    WHERE p.school_id = e.school_id AND p.target_kind = e.target_kind AND p.target_id = e.target_id
      AND NOT EXISTS (
          SELECT FROM agg a WHERE a.school_id = e.school_id AND a.target_kind = e.target_kind AND a.target_id = e.target_id
      )
)
INSERT INTO core.popular_rankings(school_id, target_kind, target_id, score, samples, refreshed_at)
SELECT school_id, target_kind, target_id, score, samples, now()
FROM agg
ORDER BY school_id ASC, target_kind ASC, target_id ASC
ON CONFLICT (school_id, target_kind, target_id) DO UPDATE
SET score = excluded.score, samples = excluded.samples, refreshed_at = excluded.refreshed_at;

-- name: PruneOldDailyActivity :execrows
DELETE FROM core.target_daily_activity WHERE ctid = ANY(ARRAY(
    SELECT ctid FROM core.target_daily_activity
    WHERE day < (now() AT TIME ZONE 'Asia/Shanghai')::date - 366
    ORDER BY day ASC LIMIT 1000 FOR UPDATE SKIP LOCKED
));

-- name: ListPopularCourses :many
SELECT c.id::text AS id, c.short_code, c.course_code AS code, c.name, coalesce(d.name, '')::text AS subtitle,
       pr.score, pr.samples, pr.refreshed_at
FROM core.popular_rankings pr
JOIN core.visible_courses c ON c.id = pr.target_id AND c.school_id = pr.school_id
LEFT JOIN core.departments d ON d.id = c.department_id AND d.status='active'
WHERE c.school_slug = sqlc.arg(school)::text AND pr.target_kind = 'course'
ORDER BY pr.score DESC, pr.target_id ASC
LIMIT sqlc.arg(page_size)::int;

-- name: ListPopularTeachers :many
SELECT t.id::text AS id, t.short_code, ''::text AS code, t.name, coalesce(nullif(t.title,''), d.name, '')::text AS subtitle,
       pr.score, pr.samples, pr.refreshed_at
FROM core.popular_rankings pr
JOIN core.visible_teachers t ON t.id = pr.target_id AND t.school_id = pr.school_id
LEFT JOIN core.departments d ON d.id = t.department_id AND d.status='active'
WHERE t.school_slug = sqlc.arg(school)::text AND pr.target_kind = 'teacher'
ORDER BY pr.score DESC, pr.target_id ASC
LIMIT sqlc.arg(page_size)::int;

-- name: ListPopularResources :many
SELECT r.id::text AS id, r.short_code, c.course_code AS code, r.title AS name, c.name AS subtitle,
       pr.score, pr.samples, pr.refreshed_at
FROM core.popular_rankings pr
JOIN core.visible_resources r ON r.id = pr.target_id AND r.school_id = pr.school_id
JOIN core.courses c ON c.id = r.course_id
WHERE r.school_slug = sqlc.arg(school)::text AND pr.target_kind = 'resource'
ORDER BY pr.score DESC, pr.target_id ASC
LIMIT sqlc.arg(page_size)::int;

-- name: DetachExcludedTeacherPhotos :many
WITH profiles AS (
    UPDATE core.teacher_homepage_profiles p SET photo_asset_id=NULL,photo_width=NULL,photo_height=NULL,
        revision=p.revision+1,updated_at=now()
    FROM core.media_assets a WHERE p.school_id = sqlc.arg(sid)::text::uuid AND p.photo_asset_id=a.id AND a.sha256=ANY(sqlc.arg(hashes)::text[])
    RETURNING a.target_id
), overrides AS (
    UPDATE core.teacher_homepage_controls c SET override_photo_asset_id=NULL,override_photo_width=NULL,override_photo_height=NULL,
        revision=c.revision+1,updated_at=now(),updated_by = sqlc.arg(uid)::text::uuid
    FROM core.media_assets a WHERE c.school_id = sqlc.arg(sid)::text::uuid AND c.override_photo_asset_id=a.id AND a.sha256=ANY(sqlc.arg(hashes)::text[])
    RETURNING a.target_id
), requests AS (
    DELETE FROM core.teacher_homepage_request_assets ra USING core.media_assets a,platform.moderation_tasks t
    WHERE t.id=ra.task_id AND t.school_id=sqlc.arg(sid)::text::uuid AND a.id=ra.media_asset_id
      AND a.sha256=ANY(sqlc.arg(hashes)::text[])
    RETURNING ra.task_id AS target_id
)
SELECT target_id::text AS target FROM profiles UNION SELECT target_id::text FROM overrides
UNION SELECT target_id::text FROM requests;

-- name: TeacherPhotoExcluded :one
SELECT EXISTS(SELECT FROM core.media_assets a JOIN core.teacher_homepage_allowlists l ON l.school_id = sqlc.arg(sid)::text::uuid
    WHERE a.id = sqlc.arg(asset)::text::uuid AND a.sha256=ANY(l.excluded_photo_sha256s))::bool AS excluded;

-- name: SeedCatalogOfferings :exec
WITH offerings AS (
    INSERT INTO core.term_courses(school_id,term_id,course_id)
    SELECT c.school_id,t.id,c.id FROM core.courses c JOIN core.terms t ON t.school_id=c.school_id
    WHERE c.school_id = sqlc.arg(sid)::text::uuid RETURNING id,school_id,course_id
), classes AS (
    INSERT INTO core.course_classes(school_id,term_course_id,name)
    SELECT school_id,id,'Demo section' FROM offerings RETURNING id,school_id,term_course_id
)
INSERT INTO core.class_assignments(school_id,class_id,teacher_id)
SELECT c.school_id,c.id,ct.teacher_id FROM classes c JOIN offerings o ON o.id=c.term_course_id
JOIN core.course_teachers ct ON ct.course_id=o.course_id;

-- name: ShareHomepageSchools :exec
SELECT id FROM core.schools WHERE id IN (
    SELECT school_id FROM core.teachers WHERE id=ANY(sqlc.arg(ids)::text[]::uuid[])
) ORDER BY id FOR SHARE;

-- name: CurrentEnrollmentIDs :many
-- A retained snapshot is not proof that the current provider still permits display.
SELECT e.id::text FROM core.user_enrollments e
JOIN core.terms t ON t.id=e.term_id AND t.status='active'
LEFT JOIN core.timetables tb ON tb.term_id=t.id AND tb.school_id=e.school_id
WHERE e.school_id=sqlc.arg(sid)::text::uuid AND e.user_id=sqlc.arg(uid)::text::uuid AND e.active
 AND (NOT sqlc.arg(upcoming)::bool OR t.ends_on >= (now() AT TIME ZONE coalesce(tb.timezone,'UTC'))::date)
 AND ((e.source='manual' AND e.class_id IS NULL) OR (e.source='synced' AND e.source_id=sqlc.arg(provider)::text AND e.source_revision=sqlc.arg(revision)::bigint
      AND e.external_ref=ANY(sqlc.arg(refs)::text[])))
 AND (e.class_id IS NULL OR EXISTS (
     SELECT FROM core.course_classes cc JOIN core.term_courses tc ON tc.id=cc.term_course_id
     WHERE cc.id=e.class_id AND cc.status='active' AND tc.status='active'
       AND tc.course_id=e.course_id AND tc.term_id=e.term_id
 ));

-- name: CatalogPolicyValues :many
SELECT scope_school, value FROM platform.policies
WHERE key = @key AND (@school::text='' OR scope_school IN ('', @school::text))
ORDER BY scope_school;
