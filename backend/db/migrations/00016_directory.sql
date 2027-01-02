-- +goose Up
ALTER TABLE core.course_categories DROP CONSTRAINT course_categories_school_id_name_key,
 ADD source_discriminator text NOT NULL DEFAULT '', ADD UNIQUE(school_id,name,source_discriminator);
ALTER TABLE core.course_natures DROP CONSTRAINT course_natures_school_id_name_key,
 ADD source_discriminator text NOT NULL DEFAULT '', ADD UNIQUE(school_id,name,source_discriminator);
ALTER TABLE core.departments DROP CONSTRAINT departments_school_id_name_key,
 ADD source_discriminator text NOT NULL DEFAULT '', ADD UNIQUE(school_id,name,source_discriminator);
-- +goose StatementBegin
CREATE FUNCTION core.term_order(code text) RETURNS integer LANGUAGE sql IMMUTABLE STRICT AS $$
 SELECT CASE WHEN code ~ '^[0-9]{4}-[0-9]{4}-[123]$' THEN
   CASE WHEN left(code,4)::int+1=substr(code,6,4)::int THEN
    left(code,4)::int*10 + CASE right(code,1) WHEN '1' THEN 3 WHEN '2' THEN 11 ELSE 12 END
   ELSE 0 END ELSE 0 END
$$;
-- +goose StatementEnd
ALTER TABLE core.terms ADD order_key integer NOT NULL DEFAULT 0;
UPDATE core.terms SET order_key=core.term_order(code);
CREATE INDEX terms_by_order ON core.terms(school_id,order_key DESC) WHERE status='active';
ALTER TABLE core.courses
 ADD course_kind text NOT NULL DEFAULT 'standard' CHECK(course_kind IN ('standard','sports_project')),
 ADD sports_project_key text,
 ADD localized_names jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(localized_names)='object'),
 ADD CHECK ((course_kind='sports_project')=(sports_project_key IS NOT NULL));
CREATE UNIQUE INDEX courses_project ON core.courses(school_id,sports_project_key) WHERE sports_project_key IS NOT NULL;
ALTER TABLE core.course_categories ADD localized_names jsonb NOT NULL DEFAULT '{}' CHECK(jsonb_typeof(localized_names)='object');
ALTER TABLE core.course_classes ADD department_id uuid, ADD category_id uuid, ADD nature_id uuid,
 ADD sports_project_code text NOT NULL DEFAULT '',
 ADD FOREIGN KEY(school_id,department_id) REFERENCES core.departments(school_id,id),
 ADD FOREIGN KEY(school_id,category_id) REFERENCES core.course_categories(school_id,id),
 ADD FOREIGN KEY(school_id,nature_id) REFERENCES core.course_natures(school_id,id);
CREATE INDEX classes_project ON core.course_classes(school_id,sports_project_code) WHERE sports_project_code<>'';
-- Keep existing editorial links. Governed teaching links live exclusively in the edition.
ALTER TABLE core.course_teachers ADD manual boolean NOT NULL DEFAULT true, ADD projected boolean NOT NULL DEFAULT false;
ALTER TABLE core.class_assignments RENAME COLUMN role TO sync_role;
ALTER TABLE core.class_assignments ALTER COLUMN sync_role DROP NOT NULL,
 ADD manual_role text CHECK(manual_role IN ('instructor','assistant','exclude')),
 ADD CHECK(coalesce(manual_role,sync_role) IS NOT NULL);
CREATE VIEW core.effective_class_assignments AS
 SELECT school_id,class_id,teacher_id,coalesce(manual_role,sync_role) AS role,created_at
 FROM core.class_assignments WHERE manual_role IS DISTINCT FROM 'exclude';
ALTER TABLE core.teachers ADD official_matched boolean NOT NULL DEFAULT false,
 ADD official_matched_name text NOT NULL DEFAULT '', ADD official_matched_department_id uuid,
 ADD official_match_source text NOT NULL DEFAULT '',
 ADD FOREIGN KEY(school_id,official_matched_department_id) REFERENCES core.departments(school_id,id);
ALTER TABLE core.teacher_homepage_profiles ADD matched_name text NOT NULL DEFAULT '', ADD matched_department_id uuid,
 ADD FOREIGN KEY(school_id,matched_department_id) REFERENCES core.departments(school_id,id);
UPDATE core.teacher_homepage_profiles p SET matched_name=t.name,matched_department_id=t.department_id
 FROM core.teachers t WHERE (p.school_id,p.auto_teacher_id)=(t.school_id,t.id) AND p.match_reason='';
CREATE VIEW core.directory_homepages AS
 SELECT p.school_id,m.teacher_id,true AS manual,p.matched_name,p.matched_department_id
 FROM core.teacher_homepage_match_decisions m
 JOIN core.teacher_homepage_profiles p ON p.id=m.profile_id AND p.school_id=m.school_id
 JOIN core.teacher_homepage_sites s ON s.id=p.site_id AND s.school_id=p.school_id AND s.enabled
 LEFT JOIN core.teacher_homepage_controls c ON c.school_id=p.school_id AND c.teacher_id=m.teacher_id
 WHERE m.action='bind' AND p.present AND coalesce(c.page_visibility,'visible')='visible'
 UNION ALL
 SELECT p.school_id,p.auto_teacher_id AS teacher_id,false AS manual,p.matched_name,p.matched_department_id
 FROM core.teacher_homepage_profiles p
 JOIN core.teacher_homepage_sites s ON s.id=p.site_id AND s.school_id=p.school_id AND s.enabled
 LEFT JOIN core.teacher_homepage_controls c ON c.school_id=p.school_id AND c.teacher_id=p.auto_teacher_id
 WHERE p.present AND p.match_reason='' AND p.auto_teacher_id IS NOT NULL
 AND coalesce(c.page_visibility,'visible')='visible'
 AND NOT EXISTS (SELECT FROM core.teacher_homepage_match_decisions m WHERE m.profile_id=p.id AND m.school_id=p.school_id);

CREATE TABLE core.directory_editions(
 edition_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 school_id uuid NOT NULL REFERENCES core.schools(id), status text NOT NULL CHECK(status IN ('building','ready')),
 policy_revision bigint NOT NULL, policy jsonb NOT NULL, summary jsonb NOT NULL DEFAULT '{}',
 created_at timestamptz NOT NULL DEFAULT now(), published_at timestamptz,
 UNIQUE(edition_id,school_id)
);
CREATE TABLE core.catalog_directory_policies(
 school_id uuid PRIMARY KEY REFERENCES core.schools(id),
 mode text NOT NULL DEFAULT 'unrestricted' CHECK(mode IN ('unrestricted','governed')),
 cutoff_year int NOT NULL DEFAULT 0, cutoff_season text NOT NULL DEFAULT '', cutoff_order_key int NOT NULL DEFAULT 0,
 excluded_course_names text[] NOT NULL DEFAULT '{}', excluded_category_names text[] NOT NULL DEFAULT '{}',
 hidden_category_names text[] NOT NULL DEFAULT '{}', category_aliases jsonb NOT NULL DEFAULT '[]' CHECK(jsonb_typeof(category_aliases)='array'),
 sports_category_name text NOT NULL DEFAULT '', sports_course_names text[] NOT NULL DEFAULT '{}',
 active_edition_id bigint, previous_edition_id bigint, policy_revision bigint NOT NULL DEFAULT 1,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
 FOREIGN KEY(active_edition_id,school_id) REFERENCES core.directory_editions(edition_id,school_id),
 FOREIGN KEY(previous_edition_id,school_id) REFERENCES core.directory_editions(edition_id,school_id),
 CHECK(active_edition_id<>previous_edition_id)
);
CREATE TABLE core.catalog_sports_projects(
 school_id uuid NOT NULL REFERENCES core.schools(id),project_id uuid NOT NULL,
 project_key text NOT NULL,name text NOT NULL,localized_names jsonb NOT NULL DEFAULT '{}',
 PRIMARY KEY(school_id,project_id), UNIQUE(school_id,project_key),
 FOREIGN KEY(school_id,project_id) REFERENCES core.courses(school_id,id)
);
CREATE TABLE core.catalog_sports_codes(
 school_id uuid NOT NULL,source_code text NOT NULL CHECK(btrim(source_code)<>''),project_id uuid NOT NULL,
 PRIMARY KEY(school_id,source_code), FOREIGN KEY(school_id,project_id) REFERENCES core.catalog_sports_projects(school_id,project_id)
);
CREATE TABLE core.directory_courses(
 edition_id bigint NOT NULL,school_id uuid NOT NULL,course_id uuid NOT NULL,department_id uuid,category_id uuid,nature_id uuid,
 latest_order_key integer NOT NULL, PRIMARY KEY(edition_id,school_id,course_id),
 FOREIGN KEY(edition_id,school_id) REFERENCES core.directory_editions(edition_id,school_id) ON DELETE CASCADE
);
CREATE TABLE core.directory_teachers(
 edition_id bigint NOT NULL,school_id uuid NOT NULL,teacher_id uuid NOT NULL,visible_by_teaching boolean NOT NULL,
 visible_by_official boolean NOT NULL,visible_by_homepage boolean NOT NULL,
 CHECK(visible_by_teaching OR visible_by_official OR visible_by_homepage),
 PRIMARY KEY(edition_id,school_id,teacher_id),
 FOREIGN KEY(edition_id,school_id) REFERENCES core.directory_editions(edition_id,school_id) ON DELETE CASCADE
);
CREATE TABLE core.directory_variants(
 edition_id bigint NOT NULL,school_id uuid NOT NULL,course_id uuid NOT NULL,
 department_id uuid,category_id uuid,filter_category_id uuid,nature_id uuid,teacher_id uuid,
 term_ids uuid[] NOT NULL, class_ids uuid[] NOT NULL,
 UNIQUE NULLS NOT DISTINCT(edition_id,school_id,course_id,department_id,category_id,filter_category_id,nature_id,teacher_id),
 FOREIGN KEY(edition_id,school_id) REFERENCES core.directory_editions(edition_id,school_id) ON DELETE CASCADE
);
CREATE INDEX directory_variant_teacher ON core.directory_variants(edition_id,school_id,teacher_id,course_id) WHERE teacher_id IS NOT NULL;
CREATE INDEX directory_variant_filter ON core.directory_variants(edition_id,school_id,filter_category_id,department_id,nature_id,course_id);
CREATE TABLE core.teaching_history(
 edition_id bigint NOT NULL,school_id uuid NOT NULL,teacher_id uuid NOT NULL,course_id uuid NOT NULL,
 PRIMARY KEY(edition_id,school_id,teacher_id,course_id),
 FOREIGN KEY(edition_id,school_id) REFERENCES core.directory_editions(edition_id,school_id) ON DELETE CASCADE
);
CREATE TABLE core.public_addresses(
 school_id uuid NOT NULL REFERENCES core.schools(id),entity_kind text NOT NULL CHECK(entity_kind IN ('course','teacher','resource','profile')),
 entity_id uuid NOT NULL,namespace text NOT NULL CHECK(namespace IN ('address','reference')),
 address text COLLATE "C" NOT NULL CHECK(length(address) BETWEEN 1 AND 256),is_primary boolean NOT NULL DEFAULT false,
 retired boolean NOT NULL DEFAULT false,created_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(school_id,entity_kind,namespace,address),CHECK(NOT (retired AND is_primary)),
 CHECK(entity_kind<>'teacher' OR address !~ '^[0-9]{5}$')
);
CREATE UNIQUE INDEX public_addresses_primary ON core.public_addresses(school_id,entity_kind,entity_id,namespace) WHERE is_primary;
-- +goose StatementBegin
CREATE FUNCTION core.analyze_directory_projection() RETURNS void LANGUAGE plpgsql SECURITY DEFINER SET search_path = core, pg_temp AS $$
BEGIN
 ANALYZE core.directory_courses;
 ANALYZE core.directory_teachers;
 ANALYZE core.directory_variants;
END
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION core.analyze_directory_projection() FROM PUBLIC;

CREATE VIEW core.directory_categories AS
 SELECT k.school_id,k.id,k.name,k.localized_names,
 CASE WHEN NOT (lower(btrim(k.name))=ANY(p.hidden_category_names)) THEN coalesce(dest.id,peer.id,k.id) END AS filter_id,
 coalesce((a.rule->>'retire_source')::boolean,false) AS retired
 FROM core.course_categories k
 JOIN core.catalog_directory_policies p ON p.school_id=k.school_id AND p.mode='governed'
 LEFT JOIN LATERAL jsonb_array_elements(p.category_aliases) a(rule) ON lower(btrim(a.rule->>'from'))=lower(btrim(k.name))
 LEFT JOIN core.course_categories dest ON dest.school_id=k.school_id AND lower(btrim(dest.name))=lower(btrim(a.rule->>'to')) AND dest.status='active' AND dest.source_discriminator=''
 LEFT JOIN core.course_categories peer ON peer.school_id=k.school_id AND lower(btrim(peer.name))=lower(btrim(k.name)) AND peer.status='active' AND peer.source_discriminator=''
  AND EXISTS(SELECT FROM jsonb_array_elements(p.category_aliases) x WHERE lower(btrim(x->>'to'))=lower(btrim(k.name)))
 WHERE k.status='active';
CREATE OR REPLACE VIEW core.visible_courses AS
 SELECT c.id,c.short_code,c.school_id,c.campus_id,
 CASE WHEN d.course_id IS NOT NULL THEN d.department_id ELSE c.department_id END AS department_id,
 CASE WHEN d.course_id IS NOT NULL THEN d.category_id ELSE c.category_id END AS category_id,
 CASE WHEN d.course_id IS NOT NULL THEN d.nature_id ELSE c.nature_id END AS nature_id,
 c.course_code,c.name,c.english_name,c.credits,c.hours,c.description,c.aliases,c.former_codes,c.former_names,
 c.status,c.canonical_id,c.revision,c.created_at,c.updated_at,s.slug AS school_slug
 FROM core.courses c JOIN core.schools s ON s.id=c.school_id
 LEFT JOIN core.catalog_directory_policies p ON p.school_id=s.id AND p.mode='governed'
 LEFT JOIN core.directory_courses d ON d.edition_id=p.active_edition_id AND d.school_id=c.school_id AND d.course_id=c.id
 WHERE c.status='active' AND s.status='active' AND (p.school_id IS NULL OR d.course_id IS NOT NULL);
CREATE OR REPLACE VIEW core.visible_teachers AS
 SELECT t.id,t.short_code,t.school_id,t.campus_id,t.department_id,t.name,t.title,t.bio,t.avatar_url,t.homepage_url,
 t.aliases,t.status,t.canonical_id,t.revision,t.created_at,t.updated_at,s.slug AS school_slug
 FROM core.teachers t JOIN core.schools s ON s.id=t.school_id
 LEFT JOIN core.catalog_directory_policies p ON p.school_id=s.id AND p.mode='governed'
 LEFT JOIN core.directory_teachers d ON d.edition_id=p.active_edition_id AND d.school_id=t.school_id AND d.teacher_id=t.id
 WHERE t.status='active' AND s.status='active' AND (p.school_id IS NULL OR d.visible_by_teaching
 OR (d.visible_by_official AND t.official_matched AND (t.official_match_source='manual' OR
 (t.name=t.official_matched_name AND t.department_id IS NOT DISTINCT FROM t.official_matched_department_id)))
 OR (d.visible_by_homepage IS TRUE AND EXISTS (SELECT FROM core.directory_homepages hp WHERE hp.school_id=t.school_id AND hp.teacher_id=t.id AND (hp.manual OR (t.name=hp.matched_name AND t.department_id IS NOT DISTINCT FROM hp.matched_department_id)))));
CREATE VIEW core.directory_links AS
 SELECT DISTINCT v.course_id,v.teacher_id FROM core.directory_variants v JOIN core.catalog_directory_policies p
 ON p.school_id=v.school_id AND v.edition_id=p.active_edition_id AND p.mode='governed' WHERE v.teacher_id IS NOT NULL
 UNION ALL SELECT ct.course_id,ct.teacher_id FROM core.course_teachers ct JOIN core.courses c ON c.id=ct.course_id
 WHERE NOT EXISTS (SELECT FROM core.catalog_directory_policies p WHERE p.school_id=c.school_id AND p.mode='governed');

CREATE OR REPLACE VIEW core.visible_resources AS
 SELECT r.id,r.short_code,r.school_id,r.campus_id,r.course_id,r.teacher_id,r.term_id,r.directory_id,r.uploader_id,r.state,r.category_id,r.title,r.description,r.tags,r.attributes,r.origin_kind,r.origin_source,r.origin_author,r.origin_license,r.active_version_id,r.pending_version_id,r.search_tsv,r.revision,r.published_at,r.created_at,r.updated_at,c.school_slug FROM core.resources r JOIN core.visible_courses c ON c.id=r.course_id AND c.school_id=r.school_id
 WHERE r.state='published' AND r.active_version_id IS NOT NULL AND (r.teacher_id IS NULL OR EXISTS(
 SELECT FROM core.visible_teachers t WHERE t.id=r.teacher_id AND t.school_id=r.school_id));
CREATE OR REPLACE VIEW core.visible_reviews AS
 SELECT r.*,s.slug AS school_slug FROM core.reviews r JOIN core.schools s ON s.id=r.school_id
 WHERE r.state='published' AND s.status='active'
 AND (r.root_id IS NULL OR EXISTS(SELECT FROM core.reviews root WHERE root.id=r.root_id AND root.state='published'
 AND root.target_kind=r.target_kind AND root.target_id=r.target_id))
 AND ((r.target_kind='course' AND EXISTS(SELECT FROM core.visible_courses c WHERE c.school_id=r.school_id AND c.id=r.target_id))
 OR (r.target_kind='teacher' AND EXISTS(SELECT FROM core.visible_teachers t WHERE t.school_id=r.school_id AND t.id=r.target_id)));

-- +goose Down
CREATE OR REPLACE VIEW core.visible_resources AS
SELECT r.id,r.short_code,r.school_id,r.campus_id,r.course_id,r.teacher_id,r.term_id,r.directory_id,r.uploader_id,r.state,r.category_id,r.title,r.description,r.tags,r.attributes,r.origin_kind,r.origin_source,r.origin_author,r.origin_license,r.active_version_id,r.pending_version_id,r.search_tsv,r.revision,r.published_at,r.created_at,r.updated_at,s.slug AS school_slug FROM core.resources r JOIN core.schools s ON s.id=r.school_id
JOIN core.courses c ON c.id=r.course_id
WHERE r.state='published' AND r.active_version_id IS NOT NULL AND s.status='active' AND c.status='active';
CREATE OR REPLACE VIEW core.visible_reviews AS
SELECT r.*,s.slug AS school_slug FROM core.reviews r JOIN core.schools s ON s.id=r.school_id
WHERE r.state='published' AND s.status='active'
  AND (r.root_id IS NULL OR EXISTS(SELECT FROM core.reviews root WHERE root.id=r.root_id AND root.state='published'));
CREATE OR REPLACE VIEW core.visible_courses AS
SELECT c.id,c.short_code,c.school_id,c.campus_id,c.department_id,c.category_id,c.nature_id,c.course_code,c.name,c.english_name,c.credits,c.hours,c.description,c.aliases,c.former_codes,c.former_names,c.status,c.canonical_id,c.revision,c.created_at,c.updated_at,s.slug AS school_slug FROM core.courses c JOIN core.schools s ON s.id=c.school_id
WHERE c.status='active' AND s.status='active';
CREATE OR REPLACE VIEW core.visible_teachers AS
SELECT t.id,t.short_code,t.school_id,t.campus_id,t.department_id,t.name,t.title,t.bio,t.avatar_url,t.homepage_url,t.aliases,t.status,t.canonical_id,t.revision,t.created_at,t.updated_at,s.slug AS school_slug FROM core.teachers t JOIN core.schools s ON s.id=t.school_id
WHERE t.status='active' AND s.status='active';
DROP VIEW core.directory_links,core.directory_categories,core.directory_homepages,core.effective_class_assignments;
DROP FUNCTION core.analyze_directory_projection();
DROP TABLE core.public_addresses,core.teaching_history,core.directory_variants,core.directory_courses,core.directory_teachers,
 core.catalog_sports_codes,core.catalog_sports_projects,core.catalog_directory_policies,core.directory_editions;
ALTER TABLE core.teacher_homepage_profiles DROP matched_name,DROP matched_department_id;
ALTER TABLE core.teachers DROP official_matched,DROP official_matched_name,DROP official_matched_department_id,DROP official_match_source;
DELETE FROM core.class_assignments WHERE manual_role='exclude';
UPDATE core.class_assignments SET sync_role=manual_role WHERE manual_role IS NOT NULL;
ALTER TABLE core.class_assignments DROP manual_role, ALTER COLUMN sync_role SET NOT NULL;
ALTER TABLE core.class_assignments RENAME COLUMN sync_role TO role;
ALTER TABLE core.course_teachers DROP manual,DROP projected;
ALTER TABLE core.course_classes DROP department_id,DROP category_id,DROP nature_id,DROP sports_project_code;
ALTER TABLE core.course_categories DROP localized_names;
ALTER TABLE core.courses DROP course_kind,DROP sports_project_key,DROP localized_names;
ALTER TABLE core.terms DROP order_key;
ALTER TABLE core.departments DROP source_discriminator,ADD UNIQUE(school_id,name);
ALTER TABLE core.course_natures DROP source_discriminator,ADD UNIQUE(school_id,name);
ALTER TABLE core.course_categories DROP source_discriminator,ADD UNIQUE(school_id,name);
DROP FUNCTION core.term_order(text);
