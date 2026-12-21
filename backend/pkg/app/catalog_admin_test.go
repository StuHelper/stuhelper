package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/jackc/pgx/v5"
)

func TestCatalogStructure(t *testing.T) {
	t.Parallel()
	root, member, owner := catalogClients(t)
	const path = "admin/schools/demo"
	root.headers = map[string]string{"Idempotency-Key": ""}
	root.do("POST", "admin/schools", `{"slug":"demo","name":"Demo"}`, 422)
	root.headers = nil
	root.do("POST", "admin/schools", `{"slug":"D","name":"Demo"}`, 422)
	root.do("POST", "admin/schools", `{"slug":"demo","name":"Demo","code":"test"}`, 200)
	root.do("POST", "admin/schools", `{"slug":"demo","name":"Duplicate"}`, 409)
	root.do("PATCH", path, `{"revision":1,"short_name":"New"}`, 200)
	root.do("PATCH", path, `{"revision":1,"short_name":"Old"}`, 409)
	campusA := decode[catalog.Campus](t, root.do("POST", path+"/campuses", `{"slug":"a","name":"A"}`, 200))
	root.do("POST", path+"/courses", fmt.Sprintf(`{"name":"CampusCourse","campus_id":%q}`, campusA.ID), 200)
	root.do("PATCH", path+"/campuses/a", `{"revision":1,"status":"inactive"}`, 200)
	root.do("PATCH", path+"/campuses/a", `{"revision":1,"name":"B"}`, 409)
	if page := decode[catalog.CoursesPage](t, member.do("GET", "schools/demo/courses?campus=a", "", 200)); len(page.Items) != 0 {
		t.Fatal("inactive campus leaked course", page)
	}
	if hits := decode[catalog.SearchPage](t, member.do("GET", "schools/demo/search?campus=a&q=CampusCourse", "", 200)); len(hits.Items) != 0 {
		t.Fatal("inactive campus leaked search hit", hits)
	}
	d := decode[catalog.Department](t, root.do("POST", path+"/departments", `{"name":"Demo department","code":"D"}`, 200))
	root.do("PATCH", path+"/departments/"+d.ID, `{"revision":1,"name":"Changed"}`, 200)
	root.do("PATCH", path+"/departments/"+d.ID, `{"revision":1,"status":"inactive"}`, 409)
	for _, kind := range []string{"nature", "category"} {
		tax := decode[catalog.Taxonomy](t, root.do("POST", path+"/taxonomies", fmt.Sprintf(`{"kind":%q,"name":"demo"}`, kind), 200))
		url := path + "/taxonomies/" + kind + "/" + tax.ID
		root.do("PATCH", url, `{"sort_order":5,"status":"inactive"}`, 422)
		const patch = `{"revision":1,"sort_order":5,"status":"inactive"}`
		updated := decode[catalog.Taxonomy](t, root.do("PATCH", url, patch, 200))
		if tax.Revision != 1 || updated.Revision != 2 || updated.Status != "inactive" {
			t.Fatalf("%s: %+v", kind, updated)
		}
		root.do("PATCH", url, patch, 409)
		root.do("PATCH", "admin/schools/east/taxonomies/"+kind+"/"+tax.ID, `{"revision":2,"name":"other"}`, 404)
	}
	public := decode[catalog.Structure](t, member.do("GET", "schools/demo", "", 200))
	if public.Code != "test" || public.ShortName != "New" || len(public.Campuses)+len(public.Categories)+len(public.Natures) != 0 || len(public.Departments) != 1 || public.Departments[0].Code != "D" {
		t.Fatal(public)
	}
	admin := decode[catalog.Structure](t, root.do("GET", path+"/structure", "", 200))
	if len(admin.Campuses) != 1 || len(admin.Categories) != 1 || len(admin.Natures) != 1 || admin.Natures[0].SortOrder != 5 || admin.Departments[0].Revision != 2 {
		t.Fatal(admin)
	}
	root.do("PATCH", path, `{"revision":2,"status":"inactive"}`, 200)
	member.do("GET", "schools/demo", "", 404)
	member.do("GET", "schools/demo/courses", "", 404)
	member.do("GET", "schools/demo/search?q=CampusCourse", "", 404)
	root.do("GET", path+"/structure", "", 200)
	if got := decode[[]catalog.SchoolSummary](t, member.do("GET", "schools", "", 200)); len(got) != 2 {
		t.Fatal(got)
	}
	if got := decode[catalog.SearchPage](t, member.do("GET", "search?q=test&kind=school", "", 200)); len(got.Items) != 0 {
		t.Fatal(got)
	}
	var count int
	if err := owner.QueryRow(t.Context(), "SELECT count(*) FROM platform.audit_logs WHERE module='catalog' AND school='demo'").Scan(&count); err != nil || count != 12 {
		t.Fatal(count, err)
	}
}

func TestCatalogReferencesAndPatch(t *testing.T) {
	t.Parallel()
	root, member, _ := catalogClients(t)
	const east = "admin/schools/east/"
	const west = "admin/schools/west/"
	wc := decode[catalog.CoursesPage](t, root.do("GET", west+"courses", "", 200)).Items[0]
	wt := decode[catalog.TeachersPage](t, root.do("GET", west+"teachers", "", 200)).Items[0]
	cat := decode[catalog.Taxonomy](t, root.do("POST", west+"taxonomies", `{"kind":"category","name":"C"}`, 200))
	nature := decode[catalog.Taxonomy](t, root.do("POST", west+"taxonomies", `{"kind":"nature","name":"N"}`, 200))
	teacher := decode[catalog.Teacher](t, root.do("POST", east+"teachers", `{"name":"Teacher","title":"T","aliases":["Test"],"homepage_url":"https://example.org/t"}`, 200))
	c := decode[catalog.CourseItem](t, root.do("POST", east+"courses", fmt.Sprintf(`{"name":"Course","credits":3.5,"hours":48,"teacher_ids":[%q],"aliases":["alias"]}`, teacher.ID), 200))
	if c.Credits == nil || *c.Credits != 3.5 || !slices.Equal(c.TeacherIDs, []string{teacher.ID}) {
		t.Fatal(c)
	}
	for key, id := range map[string]string{"campus_id": *wc.CampusID, "department_id": *wc.DepartmentID, "category_id": cat.ID, "nature_id": nature.ID, "teacher_ids": wt.ID} {
		value := fmt.Sprintf("%q", id)
		if key == "teacher_ids" {
			value = "[" + value + "]"
		}
		create := fmt.Sprintf(`{"name":"new",%q:%s}`, key, value)
		update := fmt.Sprintf(`{"revision":1,%q:%s}`, key, value)
		root.do("POST", east+"courses", create, 422)
		root.do("PATCH", east+"courses/"+c.ID, update, 422)
		if key == "campus_id" || key == "department_id" {
			root.do("POST", east+"teachers", create, 422)
			root.do("PATCH", east+"teachers/"+teacher.ID, update, 422)
		}
	}
	root.do("PATCH", east+"departments/"+*wc.DepartmentID, `{"revision":1,"name":"Other"}`, 404)
	root.do("POST", east+"courses/"+c.ID+"/merge", mergeBody(wc.ID, 1, 1), 404)
	root.do("POST", east+"teachers/"+teacher.ID+"/merge", mergeBody(wt.ID, 1, 1), 404)
	root.do("POST", east+"courses", `{"name":"A","credits":101}`, 422)
	root.do("POST", east+"teachers", `{"name":"T","homepage_url":"javascript:alert()"}`, 422)
	root.do("PATCH", east+"teachers/"+teacher.ID, `{"revision":1,"status":"inactive"}`, 200)
	root.do("PATCH", east+"teachers/"+teacher.ID, `{"revision":1,"name":"fail"}`, 409)
	member.do("GET", "catalog/teachers/"+teacher.ShortCode, "", 404)
	if detail := decode[catalog.CourseDetail](t, member.do("GET", "catalog/courses/"+c.ShortCode, "", 200)); len(detail.Teachers) != 0 {
		t.Fatal(detail)
	}
	updated := decode[catalog.CourseItem](t, root.do("PATCH", east+"courses/"+c.ID, `{"revision":1,"credits":null,"name":"Edited"}`, 200))
	if updated.Credits != nil || updated.Hours == nil || *updated.Hours != 48 || updated.Revision != 2 || len(updated.TeacherIDs) != 1 || updated.Aliases[0] != "alias" {
		t.Fatal(updated)
	}
	updated = decode[catalog.CourseItem](t, root.do("PATCH", east+"courses/"+c.ID, `{"revision":2,"teacher_ids":[],"aliases":[],"status":"inactive"}`, 200))
	if len(updated.TeacherIDs) != 0 || len(updated.Aliases) != 0 {
		t.Fatal(updated)
	}
	member.do("GET", "catalog/courses/"+c.ShortCode, "", 404)
}

func mergeBody(id string, source, target int64) string {
	return fmt.Sprintf(`{"target_id":%q,"source_revision":%d,"target_revision":%d}`, id, source, target)
}

func TestCatalogMerge(t *testing.T) {
	t.Parallel()
	root, member, owner := catalogClients(t)
	const courses = "admin/schools/east/courses"
	const teachers = "admin/schools/east/teachers"
	entries := decode[catalog.CoursesPage](t, root.do("GET", courses+"?sort=code", "", 200)).Items
	a, b, c := entries[0], entries[1], entries[2]
	path := courses + "/" + a.ID + "/merge"
	root.do("POST", path, mergeBody(a.ID, 1, 1), 422)
	root.do("POST", path, mergeBody(b.ID, 2, 1), 409)
	root.do("POST", path, mergeBody(b.ID, 1, 2), 409)
	root.do("PATCH", courses+"/"+b.ID, `{"revision":1,"status":"inactive"}`, 200)
	root.do("POST", path, mergeBody(b.ID, 1, 2), 422)
	root.do("PATCH", courses+"/"+b.ID, `{"revision":2,"status":"active"}`, 200)

	// A real audit privilege failure must roll back both links and canonical pointers.
	role := pgx.Identifier{root.api.Config().RuntimeRole}.Sanitize()
	ctx := t.Context()
	if _, err := owner.Exec(ctx, "REVOKE INSERT ON platform.audit_logs FROM "+role); err != nil {
		t.Fatal(err)
	}
	root.headers = map[string]string{"Idempotency-Key": "course-merge"}
	body := mergeBody(b.ID, 1, 3)
	root.do("POST", path, body, 500)
	unchanged := decode[catalog.CourseDetail](t, member.do("GET", "catalog/courses/"+a.ShortCode, "", 200))
	if unchanged.Course.Revision != 1 || len(unchanged.Teachers) != 1 || unchanged.Teachers[0].ID != a.TeacherIDs[0] {
		t.Fatal(unchanged)
	}
	if _, err := owner.Exec(ctx, "GRANT INSERT ON platform.audit_logs TO "+role); err != nil {
		t.Fatal(err)
	}
	w := root.do("POST", path, body, 200)
	if root.do("POST", path, body, 200).Body.String() != w.Body.String() {
		t.Fatal("merge replay")
	}
	merged := decode[catalog.CourseItem](t, w)
	if merged.ID != b.ID || merged.Revision != 4 || len(merged.TeacherIDs) != 2 || !slices.Contains(merged.FormerCodes, a.CourseCode) || !slices.Contains(merged.FormerNames, a.Name) || !slices.Contains(merged.Aliases, a.Aliases[0]) {
		t.Fatal(merged)
	}
	root.headers = nil
	root.do("PATCH", courses+"/"+a.ID, `{"revision":2,"status":"active"}`, 422)
	root.do("POST", courses+"/"+b.ID+"/merge", mergeBody(c.ID, 4, 1), 200)
	for _, prefix := range []string{"schools/east/courses/", "catalog/courses/"} {
		detail := decode[catalog.CourseDetail](t, member.do("GET", prefix+a.ShortCode, "", 200))
		if detail.RedirectedFrom != a.ShortCode || detail.Course.ID != c.ID || len(detail.Teachers) != 2 || !slices.Contains(detail.Course.FormerCodes, a.CourseCode) {
			t.Fatal(detail)
		}
	}
	if hits := decode[catalog.SearchPage](t, member.do("GET", "search?q="+a.CourseCode, "", 200)); len(hits.Items) != 1 || hits.Items[0].ID != c.ID {
		t.Fatal(hits)
	}
	tt := decode[catalog.TeachersPage](t, root.do("GET", teachers, "", 200)).Items
	x, y := tt[0], tt[1]
	z := decode[catalog.Teacher](t, root.do("POST", teachers, `{"name":"Final"}`, 200))
	root.do("POST", teachers+"/"+x.ID+"/merge", mergeBody(y.ID, 1, 2), 409)
	root.do("POST", teachers+"/"+x.ID+"/merge", mergeBody(y.ID, 1, 1), 200)
	root.do("POST", teachers+"/"+y.ID+"/merge", mergeBody(z.ID, 2, 1), 200)
	td := decode[catalog.TeacherDetail](t, member.do("GET", "catalog/teachers/"+x.ShortCode, "", 200))
	if td.Teacher.ID != z.ID || td.RedirectedFrom != x.ShortCode || !slices.Contains(td.Teacher.Aliases, x.Name) || len(td.Courses) != 1 || td.Courses[0].ID != c.ID {
		t.Fatal(td)
	}
	for table, id := range map[string]string{"courses": c.ID, "teachers": z.ID} {
		var n int
		if err := owner.QueryRow(ctx, "SELECT count(*) FROM core."+table+" WHERE status='merged' AND canonical_id=$1 AND revision>=2", id).Scan(&n); err != nil || n != 2 {
			t.Fatalf("%s %d %v", table, n, err)
		}
	}
	var audit int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM platform.audit_logs WHERE action LIKE 'catalog.%.merge' AND before_value ? 'source' AND after_value ? 'target'`).Scan(&audit); err != nil || audit != 4 {
		t.Fatal(audit, err)
	}
	root.do("PATCH", courses+"/"+c.ID, `{"revision":2,"status":"inactive"}`, 200)
	member.do("GET", "schools/east/courses/"+a.ShortCode, "", 404)
	if strings.Contains(member.do("GET", "catalog/teachers/"+z.ShortCode, "", 200).Body.String(), c.ShortCode) {
		t.Fatal("inactive course visible")
	}
	if got := decode[catalog.CoursesPage](t, root.do("GET", courses+"?status=merged", "", 200)); got.Total != 2 {
		t.Fatal("merged filter", got.Total)
	}
	if got := decode[catalog.CoursesPage](t, root.do("GET", courses+"?status=inactive", "", 200)); got.Total != 1 || got.Items[0].ID != c.ID {
		t.Fatal("inactive filter", got)
	}
	if got := decode[catalog.CoursesPage](t, root.do("GET", courses+"?status=active", "", 200)); got.Total != 0 {
		t.Fatal("active filter", got.Total)
	}
	if got := decode[catalog.TeachersPage](t, root.do("GET", teachers+"?status=merged", "", 200)); got.Total != 2 {
		t.Fatal("merged teachers", got.Total)
	}
	if got := decode[catalog.TeachersPage](t, root.do("GET", teachers+"?status=active", "", 200)); got.Total != 1 || got.Items[0].ID != z.ID {
		t.Fatal("active teachers", got)
	}
	dupSrc := decode[catalog.CourseItem](t, root.do("POST", courses, `{"name":"Same","course_code":"SAME1","english_name":"Same Eng"}`, 200))
	dupDst := decode[catalog.CourseItem](t, root.do("POST", courses, `{"name":"Same","course_code":"SAME1","english_name":"Same Eng"}`, 200))
	dupMerged := decode[catalog.CourseItem](t, root.do("POST", courses+"/"+dupSrc.ID+"/merge", mergeBody(dupDst.ID, 1, 1), 200))
	if len(dupMerged.FormerNames) != 0 || len(dupMerged.FormerCodes) != 0 || len(dupMerged.Aliases) != 0 {
		t.Fatal("self-polluted merge", dupMerged)
	}
	tSrc := decode[catalog.Teacher](t, root.do("POST", teachers, `{"name":"SameT"}`, 200))
	tDst := decode[catalog.Teacher](t, root.do("POST", teachers, `{"name":"SameT"}`, 200))
	tMerged := decode[catalog.Teacher](t, root.do("POST", teachers+"/"+tSrc.ID+"/merge", mergeBody(tDst.ID, 1, 1), 200))
	if len(tMerged.Aliases) != 0 {
		t.Fatal("self-polluted teacher merge", tMerged)
	}
}
