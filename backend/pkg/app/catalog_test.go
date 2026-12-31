package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/jackc/pgx/v5/pgxpool"
)

func catalogClients(t *testing.T) (client, client, *pgxpool.Pool) {
	t.Helper()
	api, owner := testAPI(t, Config{LocalAuth: true, DevSeed: true})
	root, member := client{t: t, api: api}, client{t: t, api: api}
	root.login("admin")
	member.login("member")
	member.do("GET", "schools/east/courses", "", 403)
	for _, c := range []client{root, member} {
		c.do("POST", "auth/consents", defaultConsentsBody, 200)
	}
	return root, member, owner
}

func TestCatalogOpenAPI(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"catalog", "search"} {
		if _, err := New(extraGuard{name}).Build(Config{}, nil); err == nil {
			t.Fatalf("extension claimed %s", name)
		}
	}
	var buf bytes.Buffer
	if err := New().ExportOpenAPI(&buf); err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]struct {
			Parameters  []struct{ Name, In string }
			OperationID string
			Permission  string `json:"x-permission"`
			Scope       string `json:"x-scope"`
		}
		Components struct {
			Schemas map[string]struct{ Properties map[string]any }
		}
	}
	if err := json.Unmarshal(buf.Bytes(), &spec); err != nil {
		t.Fatal(err)
	}
	count := 0
	for path, methods := range spec.Paths {
		if strings.Contains(path, "/resource") || strings.Contains(path, "/community") {
			continue
		}
		if !strings.HasPrefix(path, schoolsPath) && !strings.HasPrefix(path, adminSchoolsPath) && !strings.HasPrefix(path, "/api/v1/catalog/") && path != "/api/v1/search" {
			continue
		}
		for method, op := range methods {
			count++
			if op.OperationID == "" {
				t.Errorf("missing operation ID for %s %s", method, path)
			}
			if strings.HasPrefix(path, adminSchoolsPath) && (op.Permission == "" || op.Scope == "") {
				t.Fatal("missing scope", path)
			}
			for _, name := range []string{"school", "short_code", "campus", "id", "kind", "Idempotency-Key"} {
				// Read-only previews have no replay entry, even though they accept a POST body.
				if name == "Idempotency-Key" && (op.OperationID == "previewSchoolWikiMarkdown" || op.OperationID == "previewAdminWikiDelegation") {
					for _, p := range op.Parameters {
						if p.Name == name {
							t.Fatalf("unexpected replay key for %s", op.OperationID)
						}
					}
					continue
				}
				if !strings.Contains(path, "{"+name+"}") && (method != "post" || name != "Idempotency-Key") {
					continue
				}
				found := false
				for _, p := range op.Parameters {
					if p.Name == name {
						found = true
					}
				}
				if !found {
					t.Fatalf("missing %s for %s", name, op.OperationID)
				}
			}
		}
	}
	const delegationPath = adminSchoolsPath + "/{school}/wiki/delegations"
	for _, tc := range []struct{ method, suffix, id string }{
		{"get", "", "listAdminWikiDelegations"},
		{"post", "/preview", "previewAdminWikiDelegation"},
		{"post", "", "createAdminWikiDelegations"},
		{"post", "/revoke", "revokeAdminWikiDelegation"},
	} {
		op := spec.Paths[delegationPath+tc.suffix][tc.method]
		if op.OperationID != tc.id || op.Permission != "wiki.delegate" || op.Scope != "resource" {
			t.Fatalf("%s: unexpected operation %+v", tc.id, op)
		}
	}
	if count == 0 {
		t.Fatal("no catalog operations")
	}
	for _, tc := range []struct{ method, path, id string }{
		{"get", schoolsPath, "listSchools"},
		{"get", schoolsPath + "/{school}/courses", "listSchoolCourses"},
		{"get", schoolsPath + "/{school}/teachers", "listSchoolTeachers"},
		{"get", schoolsPath + "/{school}/terms", "listTerms"},
		{"get", "/api/v1/search", "searchCatalog"},
		{"post", adminSchoolsPath + "/{school}/courses", "createCourse"},
		{"patch", adminSchoolsPath + "/{school}/teachers/{id}", "updateTeacher"},
	} {
		if op := spec.Paths[tc.path][tc.method]; op.OperationID != tc.id {
			t.Errorf("%s %s: got %q, want %q", tc.method, tc.path, op.OperationID, tc.id)
		}
	}
	for _, name := range []string{"CreateCourse", "PatchCourse", "CreateTeacher", "PatchTeacher"} {
		props := spec.Components.Schemas[name].Properties
		for _, key := range []string{"name", "campus_id", "department_id", "status", "aliases", "reason"} {
			if props[key] == nil {
				t.Fatal(name, key)
			}
		}
	}
}

func TestCatalogReads(t *testing.T) {
	t.Parallel()
	root, member, owner := catalogClients(t)
	anon := client{t: t, api: root.api}
	anon.do("GET", "schools/east/courses", "", 401)
	anon.do("GET", "search?q=math", "", 401)
	anon.do("GET", "schools/absent", "", 404)
	if err := catalog.Seed(t.Context(), owner); err != nil {
		t.Fatal(err)
	}
	w := anon.do("GET", "schools", "", 200)
	schools := decode[[]catalog.SchoolSummary](t, w)
	if len(schools) != 2 || schools[0].Code != "90001" || schools[1].Code != "90002" || len(schools[0].Campuses) != 2 || len(schools[1].Campuses) != 1 {
		t.Fatal(schools)
	}
	if !strings.HasPrefix(w.Header().Get("Cache-Control"), "public") {
		t.Fatal(w.Header())
	}
	anon.headers = map[string]string{"If-None-Match": w.Header().Get("ETag")}
	anon.do("GET", "schools", "", 304)
	east := decode[catalog.Structure](t, anon.do("GET", "schools/east", "", 200))
	if len(east.Departments) != 2 || len(east.Categories) != 2 || len(east.Natures) != 2 {
		t.Fatal(east)
	}
	const courses = "schools/east/courses"
	list := decode[catalog.CoursesPage](t, member.do("GET", courses+"?sort=code", "", 200))
	if len(list.Items) != 3 || list.Total != 3 || len(list.Facets.Campuses) != 2 || list.Facets.Campuses[0].Count != 2 || len(list.Facets.Categories) != 2 || len(list.Facets.Natures) != 2 || len(list.Facets.Departments) != 2 {
		t.Fatal(list)
	}
	math := list.Items[1]
	if math.CourseCode != "MATH101" || !regexp.MustCompile(`^[1-9][0-9]{9}$`).MatchString(math.ShortCode) || len(math.Teachers) != 1 || math.Teachers[0].Name == "" {
		t.Fatal(math)
	}
	if math.Credits == nil || *math.Credits != 5 || math.Hours == nil || *math.Hours != 80 || math.Description == "" {
		t.Fatal("missing seeded course metadata", math)
	}
	detail := decode[catalog.CourseDetail](t, member.do("GET", courses+"/"+math.ShortCode, "", 200))
	if detail.Course.ID != math.ID || len(detail.Teachers) != 1 || detail.School.Slug != "east" || detail.Campus == nil || detail.Campus.Slug != "main" || detail.Department == nil || detail.Category == nil || detail.Nature == nil {
		t.Fatal(detail)
	}
	teacher := detail.Teachers[0]
	byID := decode[catalog.TeachersPage](t, member.do("GET", "schools/east/teachers?id="+teacher.ID, "", 200))
	if len(byID.Items) != 1 || byID.Items[0].ID != teacher.ID || byID.Total != 1 {
		t.Fatal(byID)
	}
	member.do("GET", "schools/east/teachers?id=bad", "", 422)
	member.do("GET", "schools/west/courses/"+math.ShortCode, "", 404)
	member.do("GET", "schools/west/teachers/"+teacher.ShortCode, "", 404)
	member.do("GET", "catalog/courses/"+math.ShortCode, "", 200)
	member.do("GET", "catalog/teachers/"+teacher.ShortCode, "", 200)
	member.do("GET", "schools/absent/teachers", "", 404)
	member.do("GET", "schools/absent/search?q=math", "", 404)
	member.do("GET", "schools/east/courses?limit=101", "", 422)
	member.do("GET", "schools/east/teachers?sort=code", "", 422)
	member.do("GET", "schools/east/search?kind=school&q=x", "", 422)
	member.do("GET", "search?q=%20", "", 422)
	member.do("GET", "search?q=x&limit=51", "", 422)
	teachers := decode[catalog.TeachersPage](t, member.do("GET", "schools/east/teachers?campus=main&department_id="+*math.DepartmentID, "", 200))
	if len(teachers.Items) != 1 || teachers.Items[0].CourseCount != 2 || teachers.Total != 1 || len(teachers.Facets.Campuses) != 1 {
		t.Fatal(teachers)
	}
	td := decode[catalog.TeacherDetail](t, member.do("GET", "schools/east/teachers/"+teacher.ShortCode, "", 200))
	if len(td.Courses) != 2 || td.Campus == nil || td.Campus.Slug != "main" || td.Department == nil {
		t.Fatal(td)
	}
	filters := "campus=main&department_id=" + *math.DepartmentID + "&category_id=" + *math.CategoryID + "&nature_id=" + *math.NatureID + "&teacher_code=" + teacher.ShortCode
	filtered := decode[catalog.CoursesPage](t, member.do("GET", courses+"?"+filters, "", 200))
	if filtered.Total != 2 || len(filtered.Facets.Campuses) != 1 || filtered.Facets.Campuses[0].Count != 2 {
		t.Fatal(filtered)
	}
	for _, q := range []string{"高", "高数", "高等", "MatHEma", "ADVanced 高数", "MATH101", math.ShortCode} {
		for _, path := range []string{"search?school=east&kind=course&q=", "schools/east/search?q="} {
			got := decode[catalog.SearchPage](t, member.do("GET", path+url.QueryEscape(q), "", 200))
			if len(got.Items) != 1 || got.Items[0].ID != math.ID {
				t.Fatal(path, q, got)
			}
			hit := got.Items[0]
			if hit.Credits == nil || *hit.Credits != 5 || hit.Department != "数学系" || hit.CategoryID == "" || hit.Category != "基础课" {
				t.Fatal("missing enriched course search hit fields", hit)
			}
		}
		rows := decode[catalog.CoursesPage](t, member.do("GET", courses+"?q="+url.QueryEscape(q), "", 200))
		if rows.Total != 1 || rows.Items[0].ID != math.ID {
			t.Fatal(q, rows)
		}
	}
	for path, want := range map[string]int{
		"search?q=张": 1, "search?q=east&kind=school": 1, "search?q=90002&kind=school": 1, "search?q=" + teacher.ShortCode: 1,
		"schools/east/search?q=东部示例": 0, "search?school=east&q=东部示例": 1,
		"schools/east/search?q=物理": 0, "search?q=高数&school=west": 0, "search?q=高数&campus=south": 0,
		"schools/east/search?q=张&kind=teacher&department_id=" + *math.DepartmentID: 1,
		"schools/east/search?q=高等数学&kind=teacher":                                  0,
	} {
		page := decode[catalog.SearchPage](t, member.do("GET", path, "", 200))
		if len(page.Items) != want {
			t.Fatal(path, page)
		}
		if strings.Contains(path, "kind=teacher") && want == 1 && (page.Items[0].Title == "" || page.Items[0].Department != "数学系") {
			t.Fatal("missing teacher title or department", page.Items[0])
		}
	}
	root.do("POST", "admin/schools/east/courses", `{"name":"abc","aliases":["bcde"]}`, 200)
	for _, path := range []string{"search?q=abcde", "schools/east/courses?q=abcde"} {
		if strings.Contains(member.do("GET", path, "", 200).Body.String(), "abc") {
			t.Fatal("n-gram false positive")
		}
	}
	for _, body := range []string{`{"name":"math101x"}`, `{"name":"A","aliases":["math101"]}`} {
		root.do("POST", "admin/schools/east/courses", body, 200)
	}
	got := decode[catalog.SearchPage](t, member.do("GET", "search?q=math101", "", 200))
	if len(got.Items) != 3 || got.Items[0].ID != math.ID || got.Items[1].Name != "math101x" || got.Items[2].Name != "A" {
		t.Fatal(got)
	}
}

func TestCatalogCursorAndCache(t *testing.T) {
	t.Parallel()
	root, member, _ := catalogClients(t)
	for _, path := range []string{"schools/east/courses?sort=name", "schools/east/courses?sort=code", "schools/east/courses?sort=recent", "schools/east/teachers?sort=recent", "search?q=示例", "schools/east/search?q=示例"} {
		type page struct {
			Items []struct{ ID string }
			Next  string `json:"next_cursor"`
		}
		full := decode[page](t, member.do("GET", path, "", 200))
		if len(full.Items) < 2 {
			t.Fatal(path, full)
		}
		next := ""
		for i, want := range full.Items {
			got := decode[page](t, member.do("GET", path+"&limit=1&cursor="+next, "", 200))
			if len(got.Items) != 1 || got.Items[0] != want {
				t.Fatal(path, got, want)
			}
			next = got.Next
			if i == 0 {
				if next == "" {
					t.Fatal("no next page")
				}
				root.do("GET", path+"&limit=1&cursor="+next, "", 422)
				member.do("GET", path+"&limit=1&campus=main&cursor="+next, "", 422)
				member.do("GET", path+"&limit=1&cursor="+next+"x", "", 422)
				if strings.Contains(path, "east") {
					member.do("GET", strings.Replace(path, "east", "west", 1)+"&limit=1&cursor="+next, "", 422)
				}
			}
		}
		if next != "" {
			t.Fatal("unexpected next page")
		}
	}
	const path = "schools/east/courses"
	w := member.do("GET", path, "", 200)
	tag := w.Header().Get("ETag")
	if len(tag) != 66 || w.Header().Get("Cache-Control") != "private, no-cache" {
		t.Fatal(w.Header())
	}
	member.headers = map[string]string{"If-None-Match": tag, "X-School-ID": "ignored"}
	if r := member.do("GET", path, "", 304); r.Body.Len() != 0 {
		t.Fatal(r.Body)
	}
	root.headers = member.headers
	if root.do("GET", path, "", 200).Header().Get("ETag") == tag {
		t.Fatal("subject leak")
	}
	member.headers["Accept-Language"] = "fr-FR"
	member.do("GET", path, "", 200)
	delete(member.headers, "Accept-Language")
	c := decode[catalog.CoursesPage](t, w).Items[0]
	root.do("PATCH", "admin/"+path+"/"+c.ID, fmt.Sprintf(`{"name":"changed","revision":%d}`, c.Revision), 200)
	if !strings.Contains(member.do("GET", path, "", 200).Body.String(), "changed") {
		t.Fatal("stale body")
	}
	empty := member.do("GET", path+"?q=absent", "", 200)
	member.headers["If-None-Match"] = empty.Header().Get("ETag")
	if got := member.do("GET", "schools/west/courses?q=absent", "", 200); got.Body.String() != empty.Body.String() {
		t.Fatal("school binding test requires identical bodies")
	}
	eastSearch := member.do("GET", "search?school=east&q=absent", "", 200)
	member.headers["If-None-Match"] = eastSearch.Header().Get("ETag")
	if got := member.do("GET", "search?school=west&q=absent", "", 200); got.Body.String() != eastSearch.Body.String() || got.Header().Get("ETag") == eastSearch.Header().Get("ETag") {
		t.Fatal("query school ETag leak")
	}
}

func TestCatalogPermissions(t *testing.T) {
	t.Parallel()
	root, op, _ := catalogClients(t)
	role := root.createRole("catalog_operator", catalogRead, catalogManage, "catalog.schools.manage")
	const prefix = "admin/schools/east/"
	for _, bad := range []string{`,"school":"east","module":"other"`, `,"school":"east","module":"catalog","group_id":"one"`} {
		id := root.grant("member", role, bad)
		op.do("GET", "admin/schools", "", 403)
		op.do("GET", prefix+"courses?campus=main", "", 403)
		op.do("POST", prefix+"teachers", `{"name":"T","reason":"test"}`, 403)
		root.do("DELETE", "admin/bindings/"+id, "", 204)
	}
	grant := root.grant("member", role, `,"school":"east","campus":"main","module":"catalog"`)
	schools := decode[[]catalog.School](t, op.do("GET", "admin/schools", "", 200))
	if len(schools) != 1 || schools[0].Slug != "east" {
		t.Fatal(schools)
	}
	st := decode[catalog.Structure](t, op.do("GET", prefix+"structure", "", 200))
	if len(st.Campuses) != 1 || st.Campuses[0].Slug != "main" {
		t.Fatal(st.Campuses)
	}
	op.do("POST", "admin/schools", `{"slug":"demo","name":"demo","reason":"test"}`, 403)
	op.do("GET", prefix+"courses", "", 403)
	op.do("GET", prefix+"teachers?campus=south", "", 403)
	op.do("GET", "admin/schools/west/courses?campus=main", "", 403)
	op.do("POST", "admin/schools/west/courses", `{"name":"X"}`, 403)
	op.do("POST", "admin/schools/absent/courses", `{"name":"X"}`, 403)
	op.do("PATCH", "admin/schools/west/courses/00000000-0000-0000-0000-000000000000", `{"revision":1}`, 403)
	op.headers = map[string]string{"Idempotency-Key": "bad"}
	op.do("POST", "admin/schools/west/courses", `{"name":"X","reason":"r"}`, 422)
	op.headers = map[string]string{"Idempotency-Key": "valid-request-key"}
	op.do("POST", "admin/schools/west/courses", `{"name":"X","reason":"r"}`, 403)
	op.headers = nil
	op.do("POST", prefix+"campuses", `{"slug":"new","name":"New","reason":"why"}`, 403)
	op.do("POST", prefix+"campuses", `{"slug":"main","name":"Main","reason":"why"}`, 403)
	op.do("PATCH", prefix+"campuses/main", `{"revision":1,"status":"inactive","reason":"why"}`, 403)
	op.do("POST", prefix+"departments", `{"name":"New","reason":"why"}`, 403)
	op.do("POST", prefix+"teachers", `{"name":"T","reason":"why"}`, 403)
	main := decode[catalog.CoursesPage](t, op.do("GET", prefix+"courses?campus=main", "", 200)).Items[0]
	south := decode[catalog.CoursesPage](t, root.do("GET", prefix+"courses?campus=south", "", 200)).Items[0]
	for _, pair := range [][2]catalog.CourseItem{{main, south}, {south, main}} {
		path := prefix + "courses/" + pair[0].ID
		op.do("PATCH", path, fmt.Sprintf(`{"revision":1,"reason":"move","campus_id":%q}`, *pair[1].CampusID), 403)
		teacherPath := prefix + "teachers/" + pair[0].TeacherIDs[0]
		op.do("PATCH", teacherPath, fmt.Sprintf(`{"revision":1,"reason":"move","campus_id":%q}`, *pair[1].CampusID), 403)
		op.do("POST", teacherPath+"/merge", fmt.Sprintf(`{"source_revision":1,"target_revision":1,"target_id":%q,"reason":"merge"}`, pair[1].TeacherIDs[0]), 403)
		op.do("POST", path+"/merge", fmt.Sprintf(`{"source_revision":1,"target_revision":1,"target_id":%q,"reason":"merge"}`, pair[1].ID), 403)
	}
	op.do("PATCH", prefix+"courses/"+main.ID, `{"revision":1,"campus_id":null,"reason":"move"}`, 403)
	op.do("PATCH", prefix+"courses/"+main.ID, `{"revision":1,"name":"test","reason":"  "}`, 422)
	op.do("PATCH", prefix+"courses/"+main.ID, `{"revision":1,"name":"test","reason":"fix"}`, 200)
	op.do("PATCH", prefix+"courses/"+main.ID, `{"revision":1,"name":"test","reason":"fix"}`, 409)
	body := fmt.Sprintf(`{"name":"T","campus_id":%q,"reason":"new"}`, *main.CampusID)
	op.headers = map[string]string{"Idempotency-Key": "replay-test"}
	w := op.do("POST", prefix+"teachers", body, 200)
	if w.Header().Get("Cache-Control") != "no-store" || op.do("POST", prefix+"teachers", body, 200).Body.String() != w.Body.String() {
		t.Fatal("replay mismatch")
	}
	op.do("POST", prefix+"teachers", strings.Replace(body, "new", "edit", 1), 409)
	root.do("DELETE", "admin/bindings/"+grant, "", 204)
	root.grant("member", role, `,"school":"east","campus":"south","module":"catalog"`)
	op.do("GET", prefix+"courses?campus=main", "", 403)
	op.do("POST", prefix+"teachers", body, 403)
	if !slices.Contains(root.api.Permissions(), catalogManage) {
		t.Fatal("missing permission")
	}
}
