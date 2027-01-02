-- name: CreateDirectoryInput :exec
CREATE TEMP TABLE directory_input (
 kind text NOT NULL,k text NOT NULL,label text NOT NULL,code text NOT NULL,term text NOT NULL,course text NOT NULL,class text NOT NULL,teacher text NOT NULL,
 department text NOT NULL,category text NOT NULL,nature text NOT NULL,sport text NOT NULL,ord int NOT NULL,starts text NOT NULL,ends text NOT NULL,day smallint NOT NULL,
 first_period smallint NOT NULL,last_period smallint NOT NULL,weeks smallint[],location text NOT NULL,short_code text NOT NULL,
 target uuid,PRIMARY KEY(kind,k)
) ON COMMIT DROP;

-- name: StageDirectoryInput :copyfrom
INSERT INTO pg_temp.directory_input (kind,k,label,code,term,course,class,teacher,department,category,nature,sport,ord,starts,ends,day,first_period,last_period,weeks,location,short_code)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21);

-- name: ImportResolveCourses :exec
UPDATE pg_temp.directory_input f SET target=(
 SELECT DISTINCT coalesce(c.canonical_id,c.id) FROM core.courses c WHERE c.school_id=sqlc.arg(sid)::text::uuid AND c.course_kind='standard'
 AND (c.course_code=f.k OR f.k=ANY(c.former_codes))) WHERE kind='course';

-- name: ImportResolveTeachers :exec
UPDATE pg_temp.directory_input f SET target=(
 SELECT id FROM core.teachers t WHERE t.school_id=sqlc.arg(sid)::text::uuid AND t.source_ref=f.k) WHERE kind='teacher';

-- name: ImportEnsurePolicy :exec
INSERT INTO core.catalog_directory_policies(school_id) VALUES(sqlc.arg(sid)::text::uuid) ON CONFLICT DO NOTHING;

-- name: ImportTerms :exec
INSERT INTO core.terms(school_id,code,name,starts_on,ends_on,order_key)
 SELECT sqlc.arg(sid)::text::uuid,k,label,starts::date,ends::date,ord FROM pg_temp.directory_input WHERE kind='term'
 ON CONFLICT(school_id,code) DO UPDATE SET name=excluded.name,starts_on=excluded.starts_on,ends_on=excluded.ends_on,
 order_key=excluded.order_key,updated_at=now(),revision=core.terms.revision+1;

-- name: ImportDepartments :exec
INSERT INTO core.departments(school_id,code,name,source_discriminator)
 SELECT sqlc.arg(sid)::text::uuid,k,label,CASE WHEN row_number() OVER(PARTITION BY label ORDER BY k)=1 AND NOT EXISTS(
  SELECT FROM core.departments d WHERE d.school_id=sqlc.arg(sid)::text::uuid AND d.name=f.label AND d.code<>'' AND d.code<>f.k AND d.source_discriminator='')
 THEN '' ELSE k END FROM pg_temp.directory_input f WHERE kind='department'
 AND NOT EXISTS (SELECT FROM core.departments d WHERE d.school_id=sqlc.arg(sid)::text::uuid AND d.code=f.k)
 ON CONFLICT(school_id,name,source_discriminator) DO UPDATE SET code=excluded.code WHERE core.departments.code='';

-- name: ImportDepartmentIDs :exec
UPDATE pg_temp.directory_input f SET target=(SELECT id FROM core.departments WHERE school_id=sqlc.arg(sid)::text::uuid AND code=f.k) WHERE kind='department';

-- name: ImportCategories :exec
INSERT INTO core.course_categories(school_id,name) SELECT DISTINCT sqlc.arg(sid)::text::uuid,label FROM pg_temp.directory_input WHERE kind='category' ON CONFLICT DO NOTHING;

-- name: ImportCategoryIDs :exec
UPDATE pg_temp.directory_input f SET target=(SELECT id FROM core.course_categories WHERE school_id=sqlc.arg(sid)::text::uuid AND name=f.label AND source_discriminator='') WHERE kind='category';

-- name: ImportNatures :exec
INSERT INTO core.course_natures(school_id,name) SELECT DISTINCT sqlc.arg(sid)::text::uuid,label FROM pg_temp.directory_input WHERE kind='nature' ON CONFLICT DO NOTHING;

-- name: ImportNatureIDs :exec
UPDATE pg_temp.directory_input f SET target=(SELECT id FROM core.course_natures WHERE school_id=sqlc.arg(sid)::text::uuid AND name=f.label AND source_discriminator='') WHERE kind='nature';

-- name: ImportCourses :exec
INSERT INTO core.courses(school_id,short_code,course_code,name,department_id,imported)
 SELECT sqlc.arg(sid)::text::uuid,f.short_code,f.k,f.label,d.target,true FROM pg_temp.directory_input f
 LEFT JOIN pg_temp.directory_input d ON d.kind='department' AND d.k=f.department WHERE f.kind='course' AND f.target IS NULL;

-- name: ImportCourseIDs :exec
UPDATE pg_temp.directory_input f SET target=c.id FROM core.courses c WHERE f.kind='course' AND f.target IS NULL AND c.school_id=sqlc.arg(sid)::text::uuid AND c.course_code=f.k;

-- name: ImportTeachers :exec
INSERT INTO core.teachers(school_id,short_code,name,source_ref,department_id)
 SELECT sqlc.arg(sid)::text::uuid,f.short_code,f.label,f.k,d.target FROM pg_temp.directory_input f
 LEFT JOIN pg_temp.directory_input d ON d.kind='department' AND d.k=f.department WHERE f.kind='teacher'
 ON CONFLICT(school_id,source_ref) DO UPDATE SET name=excluded.name,department_id=excluded.department_id,revision=core.teachers.revision+1,updated_at=now()
 WHERE NOT core.teachers.official_matched AND core.teachers.status='active';

-- name: ImportTeacherIDs :exec
UPDATE pg_temp.directory_input f SET target=coalesce(t.canonical_id,t.id) FROM core.teachers t WHERE f.kind='teacher' AND t.school_id=sqlc.arg(sid)::text::uuid AND t.source_ref=f.k;

-- name: ImportClearOfferings :exec
UPDATE core.term_courses o SET status='inactive' WHERE o.school_id=sqlc.arg(sid)::text::uuid AND o.external_ref LIKE 'offering.v1.%';

-- name: ImportOfferings :exec
INSERT INTO core.term_courses(school_id,term_id,course_id,external_ref)
 SELECT DISTINCT sqlc.arg(sid)::text::uuid,t.id,c.target,'offering.v1.'||c.target FROM pg_temp.directory_input f
 JOIN core.terms t ON t.school_id=sqlc.arg(sid)::text::uuid AND t.code=f.term JOIN pg_temp.directory_input c ON c.kind='course' AND c.k=f.course
 WHERE f.kind='class'
 ON CONFLICT(school_id,term_id,course_id) DO UPDATE SET status='active' WHERE core.term_courses.external_ref LIKE 'offering.v1.%';

-- name: ImportClearClasses :exec
UPDATE core.course_classes x SET status='inactive',revision=revision+1,updated_at=now()
 WHERE x.school_id=sqlc.arg(sid)::text::uuid AND x.external_ref LIKE 'class.v1.%' AND x.status='active'
 AND NOT EXISTS(SELECT FROM pg_temp.directory_input f WHERE f.kind='class' AND f.k=x.external_ref);

-- name: ImportClasses :exec
INSERT INTO core.course_classes(school_id,term_course_id,class_code,name,external_ref,department_id,category_id,nature_id,sports_project_code)
 SELECT sqlc.arg(sid)::text::uuid,o.id,f.code,f.label,f.k,d.target,g.target,n.target,f.sport FROM pg_temp.directory_input f
 JOIN core.terms t ON t.school_id=sqlc.arg(sid)::text::uuid AND t.code=f.term JOIN pg_temp.directory_input c ON c.kind='course' AND c.k=f.course
 JOIN core.term_courses o ON o.school_id=sqlc.arg(sid)::text::uuid AND o.term_id=t.id AND o.course_id=c.target AND o.status='active'
 LEFT JOIN pg_temp.directory_input d ON d.kind='department' AND d.k=f.department
 LEFT JOIN pg_temp.directory_input g ON g.kind='category' AND g.k=f.category
 LEFT JOIN pg_temp.directory_input n ON n.kind='nature' AND n.k=f.nature WHERE f.kind='class'
 ON CONFLICT(school_id,external_ref) WHERE external_ref LIKE 'class.v1.%' DO UPDATE SET status='active',name=excluded.name,
 class_code=excluded.class_code,department_id=excluded.department_id,category_id=excluded.category_id,nature_id=excluded.nature_id,
 sports_project_code=excluded.sports_project_code,revision=core.course_classes.revision+1,updated_at=now()
 WHERE core.course_classes.term_course_id=excluded.term_course_id;

-- name: ImportClassIDs :exec
UPDATE pg_temp.directory_input f SET target=x.id FROM core.course_classes x JOIN core.term_courses o ON o.id=x.term_course_id JOIN core.terms t ON t.id=o.term_id
 WHERE f.kind='class' AND x.school_id=sqlc.arg(sid)::text::uuid AND x.external_ref=f.k AND x.status='active' AND o.status='active' AND t.code=f.term
 AND o.course_id=(SELECT target FROM pg_temp.directory_input WHERE kind='course' AND k=f.course);

-- name: ImportClearAssignments :exec
DELETE FROM core.class_assignments a USING core.course_classes x WHERE x.school_id=sqlc.arg(sid)::text::uuid AND x.id=a.class_id AND x.external_ref LIKE 'class.v1.%' AND a.manual_role IS NULL;

-- name: ImportKeepOverrides :exec
UPDATE core.class_assignments a SET sync_role=NULL FROM core.course_classes x WHERE x.school_id=sqlc.arg(sid)::text::uuid AND x.id=a.class_id AND x.external_ref LIKE 'class.v1.%' AND a.manual_role IS NOT NULL;

-- name: ImportAssignments :exec
INSERT INTO core.class_assignments(school_id,class_id,teacher_id,sync_role)
 SELECT DISTINCT sqlc.arg(sid)::text::uuid,c.target,t.target,'instructor' FROM pg_temp.directory_input f
 JOIN pg_temp.directory_input c ON c.kind='class' AND c.k=f.class JOIN pg_temp.directory_input t ON t.kind='teacher' AND t.k=f.teacher WHERE f.kind='assignment'
 ON CONFLICT(class_id,teacher_id) DO UPDATE SET sync_role=excluded.sync_role;

-- name: ImportClearSchedules :exec
DELETE FROM core.class_schedules WHERE school_id=sqlc.arg(sid)::text::uuid AND imported;

-- name: ImportSchedules :exec
INSERT INTO core.class_schedules(school_id,class_id,weekday,start_period,end_period,weeks,location,imported)
 SELECT sqlc.arg(sid)::text::uuid,c.target,f.day,f.first_period,f.last_period,f.weeks,f.location,true FROM pg_temp.directory_input f
 JOIN pg_temp.directory_input c ON c.kind='class' AND c.k=f.class WHERE f.kind='schedule';

-- name: ImportClearLinks :exec
DELETE FROM core.course_teachers ct USING core.courses c WHERE c.school_id=sqlc.arg(sid)::text::uuid AND c.id=ct.course_id AND ct.projected AND NOT ct.manual;

-- name: ImportResetManualProjected :exec
UPDATE core.course_teachers ct SET projected=false FROM core.courses c
 WHERE c.school_id=sqlc.arg(sid)::text::uuid AND c.id=ct.course_id AND ct.manual AND ct.projected;

-- name: ImportLinks :exec
INSERT INTO core.course_teachers(course_id,teacher_id,manual,projected)
 SELECT DISTINCT o.course_id,a.teacher_id,false,true FROM core.effective_class_assignments a
 JOIN core.course_classes x ON x.id=a.class_id JOIN core.term_courses o ON o.id=x.term_course_id
 WHERE x.school_id=sqlc.arg(sid)::text::uuid AND x.status='active' AND o.status='active' AND a.role='instructor'
 ON CONFLICT(course_id,teacher_id) DO UPDATE SET projected=true;

-- name: ImportCourseShortCodeCollisions :many
SELECT f.k FROM pg_temp.directory_input f
 WHERE f.kind='course' AND f.target IS NULL
 AND EXISTS(SELECT FROM core.courses c WHERE c.short_code=f.short_code);

-- name: ImportTeacherShortCodeCollisions :many
SELECT f.k FROM pg_temp.directory_input f
 WHERE f.kind='teacher' AND f.target IS NULL
 AND EXISTS(SELECT FROM core.teachers t WHERE t.short_code=f.short_code);

-- name: ImportSetShortCode :exec
UPDATE pg_temp.directory_input SET short_code=sqlc.arg(code)::text WHERE kind=sqlc.arg(kind)::text AND k=sqlc.arg(k)::text;

-- name: CheckDirectoryImport :one
SELECT (NOT EXISTS(SELECT FROM pg_temp.directory_input x WHERE x.kind NOT IN ('term','assignment','schedule') AND x.target IS NULL)
 AND NOT EXISTS(SELECT FROM pg_temp.directory_input f LEFT JOIN core.terms t ON t.school_id=sqlc.arg(sid)::text::uuid AND t.code=f.k
 WHERE f.kind='term' AND (t.order_key IS DISTINCT FROM f.ord OR f.ord<>core.term_order(f.k))))::boolean AS valid;

-- name: AnalyzeDirectoryInput :exec
ANALYZE pg_temp.directory_input;

-- name: ImportUpdateCourses :exec
UPDATE core.courses c SET name=f.label, department_id=d.target,revision=c.revision+1,updated_at=now()
 FROM pg_temp.directory_input f LEFT JOIN pg_temp.directory_input d ON d.kind='department' AND d.k=f.department
 WHERE c.school_id=sqlc.arg(sid)::text::uuid AND c.id=f.target AND c.imported AND c.status='active'
 AND f.kind='course' AND f.k=c.course_code AND (c.name,c.department_id) IS DISTINCT FROM (f.label,d.target);
