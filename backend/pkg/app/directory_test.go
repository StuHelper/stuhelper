package app

import (
	"fmt"
	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
	"github.com/StuHelper/stuhelper/backend/pkg/directory"
	"github.com/jackc/pgx/v5"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestGovernedDirectory(t *testing.T) {
	f := reviewClients(t)
	const admin = "admin/schools/east/catalog/directory"
	f.member.do("GET", admin, "", 403)
	f.root.do("GET", admin, "", 200)
	var sid string
	if err := f.owner.QueryRow(t.Context(), "SELECT school_id::text FROM core.courses WHERE id=$1", f.course.ID).Scan(&sid); err != nil {
		t.Fatal(err)
	}
	f.exec("UPDATE core.course_classes SET sports_project_code='01' WHERE term_course_id IN (SELECT id FROM core.term_courses WHERE course_id=$1)", f.course.ID)
	var project string
	err := pgx.BeginFunc(t.Context(), f.owner, func(tx pgx.Tx) error {
		ids, e := directory.Provision(t.Context(), tx, sid, directory.Policy{Mode: "governed", Year: 2025, Season: "autumn", SportsCategory: "Sports", SportsCourses: []string{f.course.Name}}, []directory.Project{{Key: "ball", Name: "Ball", Codes: []string{"01"}, Labels: map[string]string{"fr-FR": "Ballon"}}})
		project = ids["ball"]
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	f.member.do("GET", "schools/east/courses/"+f.course.ShortCode, "", 404)
	first := decode[directory.State](t, f.root.do("POST", admin, `{"action":"rebuild","expected_revision":1}`, 200))
	if first.Current.Sports != 1 {
		t.Fatal(first)
	}
	page := decode[catalog.CoursesPage](t, f.member.do("GET", "schools/east/courses?limit=1", "", 200))
	if page.NextCursor == "" {
		t.Fatal("missing cursor")
	}
	f.exec("INSERT INTO core.public_addresses(school_id,entity_kind,entity_id,namespace,address) VALUES($1,'course',$2,'address','legacy'),($1,'course',$3,'address','source')", sid, project, f.course.ID)
	const link = "schools/east/catalog/addresses/course/address/"
	f.member.do("GET", link+"source", "", 404)
	f.member.do("GET", link+"legacy", "", 200)
	f.exec("UPDATE core.public_addresses SET retired=true WHERE address='legacy'")
	f.member.do("GET", link+"legacy", "", 404)
	c := decode[reviews.Composer](t, f.member.do("GET", reviewList+"/composer?target_kind=course&target_id="+project, "", 200))
	if len(c.Terms) == 0 || len(c.TermTeacherIDs[c.Terms[0].ID]) == 0 {
		t.Fatal(c)
	}
	r := decode[reviews.Review](t, f.member.do("POST", reviewList, fmt.Sprintf(`{"kind":"course","target_kind":"course","target_id":%q,"term_id":%q,%s}`, project, c.Terms[0].ID, sampleContent), 200))
	if len(r.TeacherIDs) != len(c.TermTeacherIDs[c.Terms[0].ID]) {
		t.Fatal(r.TeacherIDs)
	}
	path := "reviews/" + r.ShortCode
	f.member.do("PATCH", path, `{"expected_revision":1,"body":"Revised"}`, 200)
	f.member.do("POST", path+"/actions", `{"action":"withdraw"}`, 200)
	f.member.do("POST", path+"/actions", `{"action":"republish","expected_revision":3}`, 200)
	f.root.do("POST", admin, `{"action":"rebuild","expected_revision":1}`, 200)
	response := f.member.do("GET", "schools/east/courses?limit=1&cursor="+url.QueryEscape(page.NextCursor), "", 409)
	if !strings.Contains(response.Body.String(), "directory_cursor_stale") {
		t.Fatal(response.Body.String())
	}
	previous := decode[directory.State](t, f.root.do("POST", admin, `{"action":"rollback","expected_revision":1}`, 200))
	if previous.Active != first.Active {
		t.Fatal(previous)
	}
	f.root.do("POST", "admin/schools/east/teachers", `{"name":"New instructor"}`, 200)
	f.root.do("POST", "admin/schools/east/teachers", `{"name":"Other instructor"}`, 200)
	f.count(1, "SELECT count(*) FROM platform.river_job WHERE kind='catalog.rebuild_directory'")
}

func TestSportsEnrollmentAndTeacherScope(t *testing.T) {
	syncer := &mockEnrollmentSyncerExt{cap: "test.sports.sync"}
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true}, syncer)
	m := client{t: t, api: api}
	m.login("member")
	m.do("POST", "auth/consents", defaultConsentsBody, 200)
	ctx := t.Context()
	var sid, source, term, class, mine string
	err := owner.QueryRow(ctx, `SELECT tc.school_id::text,tc.course_id::text,tc.term_id::text,cl.id::text,ca.teacher_id::text
 FROM core.term_courses tc JOIN core.courses c ON c.id=tc.course_id JOIN core.schools s ON s.id=tc.school_id
 JOIN core.terms tm ON tm.id=tc.term_id JOIN core.course_classes cl ON cl.term_course_id=tc.id
 JOIN core.class_assignments ca ON ca.class_id=cl.id WHERE s.slug='east' AND c.course_code='MATH101' ORDER BY tm.order_key DESC LIMIT 1`).Scan(&sid, &source, &term, &class, &mine)
	if err != nil {
		t.Fatal(err)
	}
	f := reviewFixture{root: m, member: m, owner: owner}
	f.exec("UPDATE core.courses SET name='Source' WHERE id=$1", source)
	f.exec("UPDATE core.course_classes SET sports_project_code='0001' WHERE id=$1", class)
	f.exec("DELETE FROM core.class_assignments WHERE class_id=$1 AND teacher_id<>$2", class, mine)
	var other string
	if err = owner.QueryRow(ctx, `WITH other AS (INSERT INTO core.teachers(school_id,name,short_code) VALUES($1,'Other coach','9123456789') RETURNING id),
 cl AS (INSERT INTO core.course_classes(school_id,term_course_id,name,sports_project_code)
 SELECT school_id,term_course_id,'Other section','0002' FROM core.course_classes WHERE id=$2 RETURNING id)
 INSERT INTO core.class_assignments(school_id,class_id,teacher_id) SELECT $1,cl.id,other.id FROM cl,other RETURNING teacher_id::text`, sid, class).Scan(&other); err != nil {
		t.Fatal(err)
	}
	var project string
	err = pgx.BeginFunc(ctx, owner, func(tx pgx.Tx) error {
		ids, e := directory.Provision(ctx, tx, sid, directory.Policy{Mode: "governed", Year: 2026, Season: "spring", SportsCategory: "Sports", SportsCourses: []string{"Source"}}, []directory.Project{{Key: "sport", Name: "Sport", Codes: []string{"0001", "0002"}}})
		if e != nil {
			return e
		}
		project = ids["sport"]
		_, e = directory.Publish(ctx, tx, sid, -1, nil, false)
		return e
	})
	if err != nil {
		t.Fatal(err)
	}
	syncer.result = EnrollmentSyncResult{Authorized: true, Complete: true, SourceID: "sports-sync", SourceRevision: 1, FetchedAt: time.Now().UTC(), Items: []SyncedEnrollmentItem{{CourseID: source, TermID: term, ClassID: class, ExternalRef: "section"}}}
	c := decode[reviews.Composer](t, m.do("GET", reviewList+"/composer?target_kind=course&target_id="+project, "", 200))
	if len(c.Terms) != 1 || len(c.TermTeacherIDs[term]) != 2 || len(c.EnrolledTeacherIDs) != 1 || c.EnrolledTeacherIDs[0] != mine || c.EnrolledTermID != term {
		t.Fatalf("composer: %+v", c)
	}
	r := decode[reviews.Review](t, m.do("POST", reviewList, fmt.Sprintf(`{"kind":"course","target_kind":"course","target_id":%q,"term_id":%q,"teacher_ids":[%q],%s}`, project, term, other, sampleContent), 200))
	if !r.EnrollmentVerified || r.EnrollmentStatus != "enrolled" || len(r.TeacherIDs) != 1 || r.TeacherIDs[0] != other {
		t.Fatal(r)
	}
	syncer.result = EnrollmentSyncResult{}
	m.do("PATCH", "reviews/"+r.ShortCode, `{"expected_revision":1,"body":"Adjusted"}`, 200)
	m.do("POST", "reviews/"+r.ShortCode+"/actions", `{"action":"withdraw"}`, 200)
	m.do("POST", "reviews/"+r.ShortCode+"/actions", `{"action":"republish","expected_revision":3}`, 200)
	f.count(1, `SELECT count(*) FROM core.reviews WHERE id=$1 AND enrollment_verified AND enrollment_status='enrolled'`, r.ID)
}

func TestHomepageEvidenceRevocation(t *testing.T) {
	f := reviewClients(t)
	var sid, code, id string
	if err := f.owner.QueryRow(t.Context(), `INSERT INTO core.teachers(school_id,name,short_code)
 SELECT id,'Homepage only','9012345678' FROM core.schools WHERE slug='east'
 RETURNING school_id::text,short_code,id::text`).Scan(&sid, &code, &id); err != nil {
		t.Fatal(err)
	}
	f.exec(`WITH site AS (INSERT INTO core.teacher_homepage_sites(school_id,code,name,base_url)
 VALUES($1,'demo','Demo','https://example.org') RETURNING id)
 INSERT INTO core.teacher_homepage_profiles(school_id,site_id,source_key,source_url,name,matched_name,auto_teacher_id)
 SELECT $1,id,'demo','https://example.org/profile','Homepage only','Homepage only',$2 FROM site`, sid, id)
	const admin = "admin/schools/east/catalog/directory"
	const save = `{"action":"publish","expected_revision":0,"policy":{"mode":"governed","cutoff_year":2025,"cutoff_season":"autumn","hidden_category_names":[],"category_aliases":[],"excluded_course_names":[],"excluded_category_names":[],"sports_course_names":[],"sports_category_name":""}}`
	f.root.do("POST", admin, save, 200)
	f.root.do("POST", admin, save, 409)
	path := "schools/east/teachers/" + code
	f.member.do("GET", path, "", 200)
	f.exec("UPDATE core.teachers SET name='Drift' WHERE id=$1", id)
	f.member.do("GET", path, "", 404)
	f.exec("UPDATE core.teachers SET name='Homepage only' WHERE id=$1", id)
	f.exec("INSERT INTO core.teacher_homepage_controls(school_id,teacher_id,page_visibility) VALUES($1,$2,'hidden')", sid, id)
	f.member.do("GET", path, "", 404)
	f.exec("UPDATE core.teacher_homepage_controls SET page_visibility='visible' WHERE teacher_id=$1", id)
	f.member.do("GET", path, "", 200)
	f.exec(`INSERT INTO core.teacher_homepage_match_decisions(school_id,profile_id,action,decided_by)
 SELECT school_id,id,'revoke',(SELECT id FROM identity.users WHERE username='admin') FROM core.teacher_homepage_profiles WHERE auto_teacher_id=$1`, id)
	f.member.do("GET", path, "", 404)
}

func TestDirectoryReferenceVisibility(t *testing.T) {
	f := reviewClients(t)
	anon := client{t: t, api: f.member.api}
	review := f.post()
	f.exec(`INSERT INTO core.public_addresses(school_id,entity_kind,entity_id,namespace,address)
 SELECT s.id,'profile',u.id,'reference','old-account' FROM identity.users u,core.schools s WHERE s.slug='east' AND username='member'
 UNION ALL SELECT school_id,'resource',id,'reference','old-item' FROM core.resources WHERE title='Limits and continuity'
 UNION ALL SELECT school_id,'teacher',id,'reference','old-teacher' FROM core.teachers WHERE id=$1`, f.course.TeacherIDs[0])
	const profile = "schools/east/profiles/old-account"
	const resource = "schools/east/catalog/addresses/resource/reference/old-item"
	const teacher = "schools/east/catalog/addresses/teacher/reference/old-teacher"
	anon.do("GET", profile, "", 200)
	anon.do("GET", "schools/west/profiles/old-account", "", 404)
	f.member.do("GET", resource, "", 200)
	f.member.do("GET", teacher, "", 200)
	f.exec("UPDATE core.teachers SET status='inactive' WHERE id=$1", f.course.TeacherIDs[0])
	f.member.do("GET", teacher, "", 404)
	if r := decode[reviews.Review](t, f.member.do("GET", "reviews/"+review.ShortCode, "", 200)); len(r.TeacherIDs) != 0 {
		t.Fatal("hidden teacher in review metadata")
	}
	// A governed school with no published edition has no public targets.
	f.exec(`INSERT INTO core.catalog_directory_policies(school_id,mode) SELECT id,'governed' FROM core.schools WHERE slug='east'`)
	f.member.do("GET", resource, "", 404)
	f.member.do("GET", "reviews/"+review.ShortCode, "", 404)
	if body := f.member.do("GET", "search?school=east&kind=resource&q=Limits", "", 200).Body.String(); strings.Contains(body, "Limits and continuity") {
		t.Fatal("hidden resource in search")
	}
	anon.do("GET", profile, "", 200)
	f.exec("UPDATE identity.users SET status='disabled' WHERE username='member'")
	anon.do("GET", profile, "", 404)
}

func TestHiddenTargetsBlockedInDraftsAndManualEnrollments(t *testing.T) {
	f := reviewClients(t)
	var sid, hiddenCourseID, hiddenTeacherID, visibleTermID string
	if err := f.owner.QueryRow(t.Context(), `SELECT c.school_id::text, tm.id::text
 FROM core.courses c JOIN core.terms tm ON tm.school_id=c.school_id
 WHERE c.id=$1 ORDER BY tm.order_key DESC LIMIT 1`, f.course.ID).Scan(&sid, &visibleTermID); err != nil {
		t.Fatal(err)
	}
	if err := f.owner.QueryRow(t.Context(), `INSERT INTO core.courses(school_id,short_code,name,english_name) VALUES($1,'9876543210','Hidden course','Advanced Mathematics') RETURNING id::text`, sid).Scan(&hiddenCourseID); err != nil {
		t.Fatal(err)
	}
	if err := f.owner.QueryRow(t.Context(), `INSERT INTO core.teachers(school_id,short_code,name) VALUES($1,'9876543211','Hidden teacher') RETURNING id::text`, sid).Scan(&hiddenTeacherID); err != nil {
		t.Fatal(err)
	}
	const admin = "admin/schools/east/catalog/directory"
	const publish = `{"action":"publish","expected_revision":0,"policy":{"mode":"governed","cutoff_year":2025,"cutoff_season":"autumn","hidden_category_names":[],"category_aliases":[],"excluded_course_names":[],"excluded_category_names":[],"sports_course_names":[],"sports_category_name":""}}`
	f.root.do("POST", admin, publish, 200)
	// Enable my_schedule so manual enrollment target checks execute.
	f.root.do("PUT", "admin/policies/catalog.my_schedule_enabled", `{"school":"east","value":true,"expected_revision":0}`, 200)
	// Hidden course and hidden teacher must fail closed in manual enrollments.
	f.member.do("POST", "me/enrollments", fmt.Sprintf(`{"school":"east","term_id":%q,"course_id":%q}`, visibleTermID, hiddenCourseID), 422)
	f.member.do("POST", "me/enrollments", fmt.Sprintf(`{"school":"east","term_id":%q,"course_id":%q,"teacher_ids":[%q]}`, visibleTermID, f.course.ID, hiddenTeacherID), 422)
	// Hidden course and hidden teacher must fail closed in review drafts.
	f.member.do("POST", "me/review-drafts", fmt.Sprintf(`{"kind":"course","school":"east","target_kind":"course","target_id":%q,"payload":{"body":"draft"}}`, hiddenCourseID), 404)
	f.member.do("POST", "me/review-drafts", fmt.Sprintf(`{"kind":"course","school":"east","target_kind":"course","target_id":%q,"payload":{"body":"draft","teacher_ids":[%q]}}`, f.course.ID, hiddenTeacherID), 422)
	// Fuzzy search still works via trigram fallback when exact tokens miss, without leaking hidden courses.
	fuzzy := f.member.do("GET", "schools/east/search?kind=course&q=Advanced+Mathematiks", "", 200)
	if body := fuzzy.Body.String(); !strings.Contains(body, f.course.ShortCode) || strings.Contains(body, "9876543210") {
		t.Fatalf("expected fuzzy hit for visible course only, got %s", body)
	}
}
