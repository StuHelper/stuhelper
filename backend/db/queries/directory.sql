-- name: ReadDirectory :one
SELECT jsonb_build_object('policy',coalesce(to_jsonb(p),'{"mode":"unrestricted"}'),'policy_revision',coalesce(p.policy_revision,0),
 'active_edition_id',coalesce(p.active_edition_id,0),'previous_edition_id',coalesce(p.previous_edition_id,0),'current',coalesce(e.summary,'{}'),'prior',coalesce(b.summary,'{}'))::jsonb
 FROM core.schools s LEFT JOIN core.catalog_directory_policies p ON p.school_id=s.id
 LEFT JOIN core.directory_editions e ON e.edition_id=p.active_edition_id
 LEFT JOIN core.directory_editions b ON b.edition_id=p.previous_edition_id WHERE s.id=sqlc.arg(school_id)::text::uuid;

-- name: LockDirectoryBuilder :exec
-- Match the admin writer's lock order. The edition FK also needs this school key.
WITH school AS MATERIALIZED (
 SELECT id FROM core.schools WHERE id=sqlc.arg(school_id)::text::uuid FOR KEY SHARE
)
SELECT pg_advisory_xact_lock(hashtextextended(id::text,1771)) FROM school;

-- name: CreateFilterCategories :exec
INSERT INTO core.course_categories(school_id,name) SELECT sqlc.arg(school_id)::text::uuid,unnest(sqlc.arg(names)::text[]) ON CONFLICT DO NOTHING;

-- name: CheckFilterCategories :one
SELECT NOT EXISTS(SELECT FROM unnest(sqlc.arg(names)::text[]) n WHERE
 (SELECT count(*) FROM core.course_categories WHERE school_id=sqlc.arg(school_id)::text::uuid AND source_discriminator='' AND status='active' AND lower(btrim(name))=lower(n))<>1)::bool;

-- name: SetDirectoryPolicy :exec
INSERT INTO core.catalog_directory_policies AS p(school_id,mode,cutoff_year,cutoff_season,cutoff_order_key,excluded_course_names,excluded_category_names,hidden_category_names,category_aliases,sports_category_name,sports_course_names)
 VALUES(sqlc.arg(school_id)::text::uuid,sqlc.arg(mode)::text,sqlc.arg(cutoff_year)::int,sqlc.arg(cutoff_season)::text,sqlc.arg(cutoff_order_key)::int,sqlc.arg(excluded_course_names)::text[],sqlc.arg(excluded_category_names)::text[],sqlc.arg(hidden_category_names)::text[],sqlc.arg(category_aliases)::jsonb,sqlc.arg(sports_category_name)::text,sqlc.arg(sports_course_names)::text[])
 ON CONFLICT(school_id) DO UPDATE SET mode=excluded.mode,cutoff_year=excluded.cutoff_year,cutoff_season=excluded.cutoff_season,
 cutoff_order_key=excluded.cutoff_order_key,excluded_course_names=excluded.excluded_course_names,excluded_category_names=excluded.excluded_category_names,
 hidden_category_names=excluded.hidden_category_names,category_aliases=excluded.category_aliases,sports_category_name=excluded.sports_category_name,
 sports_course_names=excluded.sports_course_names,policy_revision=p.policy_revision+1,updated_at=now();

-- name: ClearProjectCodes :exec
DELETE FROM core.catalog_sports_codes WHERE school_id=sqlc.arg(school_id)::text::uuid;

-- name: EnsureProjectCourse :one
INSERT INTO core.courses(school_id,short_code,name,course_kind,sports_project_key,category_id,localized_names,aliases,english_name)
 SELECT sqlc.arg(school_id)::text::uuid,sqlc.arg(short_code)::text,sqlc.arg(name)::text,'sports_project',sqlc.arg(project_key)::text,k.id,sqlc.arg(labels)::jsonb,sqlc.arg(aliases)::text[],sqlc.arg(english_name)::text FROM core.course_categories k WHERE k.school_id=sqlc.arg(school_id)::text::uuid AND k.source_discriminator='' AND k.name=sqlc.arg(category)::text
 ON CONFLICT(school_id,sports_project_key) WHERE sports_project_key IS NOT NULL DO UPDATE SET
 name=excluded.name,category_id=excluded.category_id,localized_names=excluded.localized_names,aliases=excluded.aliases,english_name=excluded.english_name
 RETURNING id::text;

-- name: EnsureSportsProject :exec
INSERT INTO core.catalog_sports_projects(school_id,project_id,project_key,name,localized_names) VALUES(sqlc.arg(school_id)::text::uuid,sqlc.arg(project_id)::text::uuid,sqlc.arg(key)::text,sqlc.arg(name)::text,sqlc.arg(localized_names)::jsonb)
 ON CONFLICT(school_id,project_id) DO UPDATE SET name=excluded.name,localized_names=excluded.localized_names;

-- name: MapSportsCodes :exec
INSERT INTO core.catalog_sports_codes(school_id,project_id,source_code) SELECT sqlc.arg(school_id)::text::uuid,sqlc.arg(project_id)::text::uuid,unnest(sqlc.arg(codes)::text[]);

-- name: PreviousPolicy :one
SELECT policy FROM core.directory_editions WHERE school_id=sqlc.arg(school_id)::text::uuid AND edition_id=sqlc.arg(edition_id)::bigint AND status='ready';

-- name: StartEdition :one
INSERT INTO core.directory_editions(school_id,policy_revision,status,policy)
 SELECT school_id,policy_revision,'building',to_jsonb(p) FROM core.catalog_directory_policies p WHERE school_id=sqlc.arg(school_id)::text::uuid RETURNING edition_id;

-- name: FinishEdition :exec
UPDATE core.directory_editions SET status='ready',published_at=clock_timestamp(),summary=jsonb_build_object(
 'courses',(SELECT count(*) FROM core.directory_courses WHERE edition_id=sqlc.arg(edition_id)::bigint),
 'teachers',(SELECT count(*) FROM core.directory_teachers WHERE edition_id=sqlc.arg(edition_id)::bigint),
 'sports',(SELECT count(*) FROM core.directory_courses d JOIN core.courses c ON c.id=d.course_id WHERE d.edition_id=sqlc.arg(edition_id)::bigint AND c.course_kind='sports_project'),
 'variants',(SELECT count(*) FROM core.directory_variants WHERE edition_id=sqlc.arg(edition_id)::bigint)) WHERE edition_id=sqlc.arg(edition_id)::bigint;

-- name: ActivateEdition :exec
UPDATE core.catalog_directory_policies SET previous_edition_id=active_edition_id,active_edition_id=sqlc.arg(edition_id)::bigint,updated_at=clock_timestamp() WHERE school_id=sqlc.arg(school_id)::text::uuid;

-- name: PruneEditions :exec
DELETE FROM core.directory_editions WHERE school_id=sqlc.arg(school_id)::text::uuid AND edition_id NOT IN (sqlc.arg(active)::bigint,sqlc.arg(previous)::bigint);

-- name: NotifyEdition :exec
SELECT pg_notify('catalog_directory',sqlc.arg(payload)::text);

-- name: ProjectCourses :exec
-- Each statement takes (school UUID, unpublished edition). No lock on catalog facts.
WITH policy AS MATERIALIZED (
 SELECT p.*,k.id AS sports_id FROM core.catalog_directory_policies p
 LEFT JOIN core.course_categories k ON k.school_id=p.school_id AND k.source_discriminator='' AND k.name=p.sports_category_name AND k.status='active'
 WHERE p.school_id=sqlc.arg(school_id)::text::uuid
), categories AS MATERIALIZED (
 SELECT k.id,k.filter_id,lower(btrim(k.name))=ANY(p.excluded_category_names) AS excluded
 FROM core.directory_categories k JOIN policy p USING(school_id)
), base AS MATERIALIZED (
 SELECT c.id AS source_id,tc.term_id,tm.order_key,cl.id AS class_id,cl.sports_project_code,
 coalesce(cl.department_id,tc.department_id,c.department_id) AS department_id,
 coalesce(cl.category_id,tc.category_id,c.category_id) AS category_id,
 coalesce(cl.nature_id,tc.nature_id,c.nature_id) AS nature_id,
 lower(btrim(c.name))=ANY(p.excluded_course_names) OR coalesce(k.excluded,false)
  OR coalesce(ok.excluded,false) OR coalesce(ck.excluded,false) AS excluded,
 lower(btrim(c.name))=ANY(p.sports_course_names) OR coalesce(p.sports_id IN (k.filter_id,ok.filter_id,ck.filter_id),false) AS sports
 FROM policy p JOIN core.terms tm ON tm.school_id=p.school_id AND tm.status='active' AND tm.order_key>=p.cutoff_order_key
 JOIN core.term_courses tc ON tc.school_id=p.school_id AND tc.term_id=tm.id AND tc.status='active'
 JOIN core.courses c ON c.school_id=p.school_id AND c.id=tc.course_id AND c.status='active' AND c.course_kind='standard'
 LEFT JOIN core.course_classes cl ON cl.school_id=p.school_id AND cl.term_course_id=tc.id AND cl.status='active'
 LEFT JOIN categories k ON k.id=c.category_id LEFT JOIN categories ok ON ok.id=tc.category_id
 LEFT JOIN categories ck ON ck.id=cl.category_id
), eligible AS (
 SELECT source_id,bool_or(sports) AS sports FROM base GROUP BY source_id HAVING NOT bool_or(excluded)
), instructors AS (
 SELECT a.class_id,t.id FROM (SELECT DISTINCT class_id FROM base WHERE class_id IS NOT NULL) bc
 JOIN core.class_assignments a ON a.class_id=bc.class_id AND a.school_id=sqlc.arg(school_id)::text::uuid
 JOIN core.teachers t ON t.id=a.teacher_id AND t.school_id=a.school_id
 WHERE t.status='active' AND (a.manual_role='instructor' OR (a.manual_role IS NULL AND a.sync_role='instructor'))
), mapped AS MATERIALIZED (
 SELECT CASE WHEN e.sports THEN project.id ELSE b.source_id END AS course_id,
 b.department_id,CASE WHEN e.sports THEN p.sports_id ELSE b.category_id END AS category_id,b.nature_id,
 i.id AS teacher_id,b.term_id,b.class_id,b.order_key
 FROM base b JOIN eligible e USING(source_id) CROSS JOIN policy p
 LEFT JOIN instructors i ON i.class_id=b.class_id
 LEFT JOIN core.catalog_sports_codes sc ON sc.school_id=p.school_id AND sc.source_code=b.sports_project_code
 LEFT JOIN core.courses project ON project.school_id=p.school_id AND project.id=sc.project_id AND project.status='active' AND project.course_kind='sports_project'
 WHERE NOT e.sports OR (project.id IS NOT NULL AND i.id IS NOT NULL)
), metadata AS (
 SELECT course_id,max(order_key) AS latest, CASE WHEN count(DISTINCT department_id)=1 THEN min(department_id::text)::uuid END AS department_id
 FROM mapped GROUP BY course_id
), courses AS (
 INSERT INTO core.directory_courses(edition_id,school_id,course_id,department_id,category_id,nature_id,latest_order_key)
 SELECT sqlc.arg(edition_id)::bigint,sqlc.arg(school_id)::text::uuid,c.id,CASE WHEN c.course_kind='sports_project' THEN m.department_id ELSE c.department_id END,
 c.category_id,c.nature_id,m.latest
 FROM metadata m JOIN core.courses c ON c.id=m.course_id AND c.school_id=sqlc.arg(school_id)::text::uuid
 RETURNING course_id,department_id,category_id,nature_id
), variants AS (
 SELECT course_id,department_id,category_id,nature_id,teacher_id,term_id,class_id FROM mapped
 UNION ALL SELECT course_id,department_id,category_id,nature_id,NULL,NULL,NULL FROM courses
)
INSERT INTO core.directory_variants(edition_id,school_id,course_id,department_id,category_id,filter_category_id,nature_id,teacher_id,term_ids,class_ids)
SELECT sqlc.arg(edition_id)::bigint,sqlc.arg(school_id)::text::uuid,v.course_id,v.department_id,v.category_id,k.filter_id,v.nature_id,v.teacher_id,
 array_remove(array_agg(DISTINCT v.term_id),NULL),array_remove(array_agg(DISTINCT v.class_id),NULL)
FROM variants v LEFT JOIN categories k ON k.id=v.category_id
GROUP BY v.course_id,v.department_id,v.category_id,k.filter_id,v.nature_id,v.teacher_id;

-- name: ProjectTeachers :exec
WITH evidence AS (
 SELECT DISTINCT t.id,teach.teacher_id IS NOT NULL AS teaching,
 t.official_matched AND (t.official_match_source='manual' OR (t.official_matched_name=t.name AND t.official_matched_department_id IS NOT DISTINCT FROM t.department_id)) AS official,
 hp.teacher_id IS NOT NULL AS homepage
 FROM core.teachers t LEFT JOIN (
 SELECT DISTINCT teacher_id FROM core.directory_variants WHERE school_id=sqlc.arg(school_id)::text::uuid AND edition_id=sqlc.arg(edition_id)::bigint AND teacher_id IS NOT NULL
 ) teach ON teach.teacher_id=t.id
 LEFT JOIN core.directory_homepages hp ON hp.school_id=t.school_id AND hp.teacher_id=t.id AND (hp.manual OR (t.name=hp.matched_name AND t.department_id IS NOT DISTINCT FROM hp.matched_department_id))
 WHERE t.status='active' AND t.school_id=sqlc.arg(school_id)::text::uuid
)
INSERT INTO core.directory_teachers(edition_id,school_id,teacher_id,visible_by_teaching,visible_by_official,visible_by_homepage)
SELECT sqlc.arg(edition_id)::bigint,sqlc.arg(school_id)::text::uuid,id,teaching,official,homepage FROM evidence WHERE teaching OR official OR homepage;

-- name: ProjectHistory :exec
WITH policy AS MATERIALIZED (
 SELECT p.school_id,p.sports_course_names,k.id AS sports_id
 FROM core.catalog_directory_policies p
 LEFT JOIN core.course_categories k ON k.school_id=p.school_id AND k.source_discriminator='' AND k.name=p.sports_category_name AND k.status='active'
 WHERE p.school_id=sqlc.arg(school_id)::text::uuid
), categories AS MATERIALIZED (
 SELECT k.id,k.filter_id FROM core.directory_categories k JOIN policy p USING(school_id)
), standard_classes AS (
 SELECT cl.id AS class_id,dc.course_id
 FROM core.directory_courses dc
 JOIN core.courses c ON c.id=dc.course_id AND c.school_id=dc.school_id AND c.status='active' AND c.course_kind='standard'
 JOIN core.term_courses tc ON tc.school_id=dc.school_id AND tc.course_id=dc.course_id AND tc.status='active'
 JOIN core.course_classes cl ON cl.school_id=dc.school_id AND cl.term_course_id=tc.id AND cl.status='active'
 WHERE dc.edition_id=sqlc.arg(edition_id)::bigint AND dc.school_id=sqlc.arg(school_id)::text::uuid
), sports_classes AS (
 SELECT cl.id AS class_id,sc.project_id AS course_id
 FROM policy p
 JOIN core.course_classes cl ON cl.school_id=p.school_id AND cl.status='active' AND cl.sports_project_code<>''
 JOIN core.catalog_sports_codes sc ON sc.school_id=p.school_id AND sc.source_code=cl.sports_project_code
 JOIN core.directory_courses dc ON dc.edition_id=sqlc.arg(edition_id)::bigint AND dc.school_id=p.school_id AND dc.course_id=sc.project_id
 JOIN core.term_courses tc ON tc.id=cl.term_course_id AND tc.school_id=p.school_id AND tc.status='active'
 JOIN core.courses c ON c.id=tc.course_id AND c.school_id=p.school_id AND c.status='active' AND c.course_kind='standard'
 LEFT JOIN categories k ON k.id=coalesce(cl.category_id,tc.category_id,c.category_id)
 WHERE lower(btrim(c.name))=ANY(p.sports_course_names) OR (p.sports_id IS NOT NULL AND k.filter_id=p.sports_id)
), target_classes AS (
 SELECT class_id,course_id FROM standard_classes
 UNION ALL
 SELECT class_id,course_id FROM sports_classes
)
INSERT INTO core.teaching_history(edition_id,school_id,teacher_id,course_id)
SELECT DISTINCT sqlc.arg(edition_id)::bigint,sqlc.arg(school_id)::text::uuid,a.teacher_id,tc.course_id
FROM target_classes tc
JOIN core.class_assignments a ON a.class_id=tc.class_id AND a.school_id=sqlc.arg(school_id)::text::uuid
JOIN core.teachers t ON t.id=a.teacher_id AND t.school_id=a.school_id AND t.status='active'
WHERE a.manual_role='instructor' OR (a.manual_role IS NULL AND a.sync_role='instructor');

-- name: GovernedSchool :one
SELECT s.id::text FROM core.schools s JOIN core.catalog_directory_policies p ON p.school_id=s.id
 WHERE (s.slug=sqlc.arg(school)::text OR s.id::text=sqlc.arg(school)::text) AND p.mode='governed';

-- name: CurrentEdition :one
SELECT coalesce(active_edition_id,0)::bigint FROM core.catalog_directory_policies WHERE school_id=sqlc.arg(school)::text::uuid;

-- name: ResolveDirectoryAddress :one
SELECT v.short_code FROM core.public_addresses a JOIN core.schools s ON s.id=a.school_id
 LEFT JOIN core.courses c ON a.entity_kind='course' AND c.id=a.entity_id AND c.school_id=a.school_id
 LEFT JOIN core.teachers t ON a.entity_kind='teacher' AND t.id=a.entity_id AND t.school_id=a.school_id
 JOIN core.visible_targets v ON v.school_id=s.id AND v.target_kind=a.entity_kind AND v.target_id=coalesce(c.canonical_id,t.canonical_id,a.entity_id)
 WHERE s.slug=sqlc.arg(school)::text AND a.entity_kind=sqlc.arg(kind)::text AND a.namespace=sqlc.arg(namespace)::text AND a.address=sqlc.arg(address)::text AND NOT a.retired;

-- name: ResolveProfileAddress :one
SELECT u.username FROM core.public_addresses a JOIN identity.users u ON u.id=a.entity_id
 JOIN core.schools s ON s.id=a.school_id AND s.status='active'
 WHERE s.slug=sqlc.arg(school)::text AND a.entity_kind='profile' AND a.namespace='reference' AND a.address=sqlc.arg(address)::text AND NOT a.retired FOR SHARE OF u;

-- name: DirectorySchool :one
SELECT id::text FROM core.schools WHERE slug=sqlc.arg(school)::text;

-- name: AnalyzeDirectory :exec
SELECT core.analyze_directory_projection();
