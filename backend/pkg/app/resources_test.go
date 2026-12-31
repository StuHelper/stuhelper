package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/academic"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/StuHelper/stuhelper/backend/internal/domains/community"
	"github.com/StuHelper/stuhelper/backend/internal/domains/media"
	"github.com/StuHelper/stuhelper/backend/internal/domains/resources"
	"github.com/StuHelper/stuhelper/backend/internal/domains/storage"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type resourceResult struct {
	ID, State string
	Code      string `json:"short_code"`
	Task      string `json:"task_id"`
	Revision  int
}

func TestResourcesOpenAPI(t *testing.T) {
	var buf bytes.Buffer
	if err := New().ExportOpenAPI(&buf); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Paths map[string]struct {
			Post struct {
				RequestBody struct {
					Content map[string]struct {
						Schema struct {
							Ref string `json:"$ref"`
						}
					}
				}
			}
		}
		Components struct {
			Schemas map[string]struct {
				Properties struct{ Action struct{ Enum []string } }
			}
		}
	}
	if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if _, ok := doc.Paths["/api/v1/resources/{short_code}/files/{file_id}/preview"]; ok {
		t.Fatal("unexpected member preview")
	}
	actions := func(path string) []string {
		ref := doc.Paths[path].Post.RequestBody.Content["application/json"].Schema.Ref
		return doc.Components.Schemas[strings.TrimPrefix(ref, "#/components/schemas/")].Properties.Action.Enum
	}
	if got := actions("/api/v1/admin/resources/{id}/moderate"); !slices.Equal(got, []string{"hide", "remove", "restore"}) {
		t.Fatal("resource moderation actions", got)
	}
	if got := actions("/api/v1/admin/moderation/tasks/{id}/decisions"); !slices.Contains(got, "approve") {
		t.Fatal("task decisions lost approval", got)
	}
}

func TestResourceFlow(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m, root := f.member, f.root
	const path = "schools/east/resources"
	root.do("GET", "admin/storage/status", "", 200)
	cat := decode[resourceResult](t, root.do("POST", "admin/schools/east/resource-categories", `{"slug":"papers","names":{"zh-CN":"Papers"},"status":"active"}`, 200))
	dir := decode[resourceResult](t, root.do("POST", "admin/schools/east/resource-directories", fmt.Sprintf(`{"course_id":%q,"names":{"zh-CN":"June"},"status":"active"}`, f.course.ID), 200))
	if meta := decode[map[string]any](t, m.do("GET", path+"/meta", "", 200)); len(meta) != 4 || meta["categories"] == nil || meta["max_files"] == nil || meta["max_bytes"] == nil || meta["upload_enabled"] == nil {
		t.Fatal(meta)
	}
	create := func(c client, extra string) media.Upload {
		return decode[media.Upload](t, c.do("POST", "media/uploads?school=east", `{"purpose":"resource_file","filename":"lecture.txt","declared_size":6`+extra+"}", 200))
	}
	send := func(c client, id string, offset int, body string, want int) media.Upload {
		c.headers = map[string]string{"Content-Type": "application/octet-stream", "Upload-Offset": fmt.Sprint(offset)}
		resp := c.do("PATCH", "media/uploads/"+id+"/content", body, want)
		if want >= 400 {
			if !strings.HasPrefix(resp.Header().Get("Content-Type"), "application/problem+json") {
				t.Fatal(resp.Header())
			}
			return media.Upload{}
		}
		return decode[media.Upload](t, resp)
	}
	u := create(m, "")
	send(m, u.ID, 1, "x", 409)
	send(m, u.ID, 0, "abc", 200)
	// Reject the database advance after the staged write. Recovery needs the
	// claimed upload ID even though UPDATE RETURNING supplied no row.
	f.exec("ALTER TABLE core.media_uploads ADD CONSTRAINT reject_four_bytes CHECK (uploaded_bytes <> 4)")
	send(m, u.ID, 3, "x", 500)
	f.exec("ALTER TABLE core.media_uploads DROP CONSTRAINT reject_four_bytes")
	f.count(1, "SELECT count(*) FROM core.media_uploads WHERE id=$1 AND state='open' AND uploaded_bytes=3", u.ID)
	interrupted := m
	interrupted.headers = map[string]string{"Upload-Offset": "3", "Content-Type": "application/octet-stream"}
	interrupted.doReader("PATCH", "media/uploads/"+u.ID+"/content", io.MultiReader(strings.NewReader("xx"), iotest.ErrReader(io.ErrUnexpectedEOF)), 500)
	if got := decode[media.Upload](t, m.do("GET", "media/uploads/"+u.ID, "", 200)); got.State != "open" || got.Uploaded != 3 {
		t.Fatal(got)
	}
	if data, err := os.ReadFile(filepath.Join(m.api.Config().StorageRoot, "staging", u.ID)); err != nil || string(data) != "abc" {
		t.Fatal(string(data), err)
	}
	u = send(m, u.ID, 3, "def", 200)
	if u.Asset == "" || u.State != "ready" {
		t.Fatal(u)
	}
	send(m, create(m, "").ID, 0, "1234567", 413)
	send(m, create(m, "").ID, 0, "<svg/>", 415)
	extra := fmt.Sprintf(`,"expected_sha256":%q,"reuse_existing":true`, u.SHA)
	m.do("POST", "media/uploads?school=east", `{"purpose":"resource_file","filename":"lecture.SVG","declared_size":6`+extra+"}", 422)
	if create(m, extra).Asset == "" {
		t.Fatal("same owner reuse failed")
	}
	v := create(root, extra)
	if v.Asset != "" {
		t.Fatal("cross user oracle")
	}
	v = send(root, v.ID, 0, "abcdef", 200)
	f.count(1, "SELECT count(*) FROM core.media_blobs WHERE sha256=$1 AND ref_count=3", u.SHA)
	body := fmt.Sprintf(`{"title":"Integral calculus","tags":["Trigonometry"],"origin_kind":"unknown","category_id":%q,"directory_id":%q,"course_id":%q,"media_asset_ids":[%q]}`, cat.ID, dir.ID, f.course.ID, u.Asset)
	m.do("POST", path, strings.Replace(body, u.Asset, v.Asset, 1), 404)
	if bad := decode[struct{ Code string }](t, m.do("POST", path, strings.Replace(body, u.Asset, "malformed", 1), 422)); bad.Code != "invalid" {
		t.Fatal(bad)
	}
	m.do("POST", path+"/packages", `{"file_ids":["malformed"]}`, 422)
	r := decode[resourceResult](t, m.do("POST", path, body, 200))
	role := root.createRole("resource_preview", "resources.moderate")
	binding := root.grant("member", role, `,"school":"east","campus":"main","module":"resources"`)
	checkPrivateDraft := func(first bool) {
		t.Helper()
		mine := decode[resources.ResourcesPage](t, m.do("GET", "me/resources?short_code="+r.Code, "", 200)).Items
		if len(mine) != 1 || mine[0].Version.State != "draft" || mine[0].History != nil || len(mine[0].Version.Files) != 1 {
			t.Fatal(mine)
		}
		draft := mine[0].Version
		list := root.do("GET", "admin/resources?school=east&q="+r.Code, "", 200).Body.String()
		if strings.Contains(list, draft.ID) || strings.Contains(list, r.ID) == first {
			t.Fatal(list)
		}
		if first {
			root.do("GET", "admin/resources/"+r.ID, "", 404)
		} else if got := root.do("GET", "admin/resources/"+r.ID, "", 200).Body.String(); strings.Contains(got, draft.ID) || !strings.Contains(got, "Integral calculus") {
			t.Fatal(got)
		}
		preview := "/versions/" + draft.ID + "/files/" + draft.Files[0].ID + "/preview"
		root.do("GET", "admin/resources"+preview, "", 404)
		m.do("GET", "admin/resources/"+r.ID+preview, "", 404)
	}
	checkPrivateDraft(true)
	m.do("GET", "resources/"+r.Code, "", 404)
	r = decode[resourceResult](t, m.do("POST", "resources/"+r.ID+"/submit", `{"expected_revision":1}`, 200))
	detail := decode[ModerationTaskDetail](t, root.do("GET", "admin/moderation/tasks/"+r.Task, "", 200))
	if len(detail.Preview.Attachments) != 1 {
		t.Fatal(detail)
	}
	queue := strings.TrimPrefix(detail.Preview.Attachments[0].URL, "/api/v1/")
	root.do("GET", queue, "", 200)
	m.do("GET", queue, "", 403)
	managed := strings.Replace(queue, "resources/", "resources/"+r.ID+"/", 1)
	if got := m.do("GET", managed, "", 200); got.Body.String() != "abcdef" || got.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(got.Body, got.Header())
	}
	m.do("GET", strings.Replace(managed, r.ID, f.course.ID, 1), "", 404)
	root.do("POST", decisionPath(r.Task), `{"action":"approve","expected_revision":1}`, 200)
	m.do("GET", managed, "", 200)
	m.do("GET", path, "", 200)
	m.do("GET", path+"/duplicates?course_id="+f.course.ID+"&sha256="+u.SHA, "", 200)
	for _, query := range []string{"search?kind=resource&q=calclus", path + "?q=calclus", "search?kind=resource&q=trigonomtry", path + "?q=trigonomtry"} {
		if !strings.Contains(m.do("GET", query, "", 200).Body.String(), r.Code) {
			t.Fatal("fuzzy match missing", query)
		}
	}
	get := "resources/" + r.Code
	item := decode[struct {
		Version struct{ Files []resourceResult }
	}](t, m.do("GET", get, "", 200))
	file := item.Version.Files[0].ID
	download := get + "/files/" + file + "/download"
	m.headers = map[string]string{"Range": "bytes=1-3"}
	if got := m.do("GET", download, "", 206); got.Body.String() != "bcd" || got.Header().Get("Content-Range") != "bytes 1-3/6" {
		t.Fatal(got.Body, got.Header())
	}
	m.headers["Range"] = "bytes=99-"
	m.do("GET", download, "", 416)
	m.headers = nil
	p := decode[struct {
		Path string `json:"download_path"`
	}](t, m.do("POST", path+"/packages", fmt.Sprintf(`{"file_ids":[%q]}`, file), 200))
	z := strings.TrimPrefix(p.Path, "/api/v1/")
	root.do("GET", z, "", 404)
	data := m.do("GET", z, "", 200).Body.Bytes()
	if _, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err != nil {
		t.Fatal(err)
	}
	edit := strings.Replace(strings.Replace(body, "Integral", "Updated", 1), "{", `{"expected_revision":3,"description":"Proposed text",`, 1)
	m.do("PUT", "resources/"+r.ID, edit, 200)
	checkPrivateDraft(false)
	// Moderating the published version must never turn a private edit into review history.
	root.do("POST", "admin/resources/"+r.ID+"/moderate", `{"expected_revision":4,"action":"approve"}`, 422)
	root.do("POST", "admin/resources/"+r.ID+"/moderate", `{"expected_revision":4,"action":"hide"}`, 200)
	checkPrivateDraft(false)
	root.do("POST", "admin/resources/"+r.ID+"/moderate", `{"expected_revision":5,"action":"restore"}`, 200)
	checkPrivateDraft(false)
	pending := decode[resourceResult](t, m.do("POST", "resources/"+r.ID+"/submit", `{"expected_revision":6}`, 200))
	for _, result := range []string{
		m.do("GET", "me/resources?short_code="+r.Code, "", 200).Body.String(),
		root.do("GET", "admin/resources?q="+r.Code, "", 200).Body.String(),
	} {
		if strings.Contains(result, `"history"`) || !strings.Contains(result, "Updated calculus") {
			t.Fatal(result)
		}
	}
	versions := decode[struct{ History []struct{ Title string } }](t, root.do("GET", "admin/resources/"+r.ID, "", 200)).History
	if len(versions) != 2 || versions[0].Title != "Updated calculus" || versions[1].Title != "Integral calculus" {
		t.Fatal(versions)
	}
	proposal := decode[ModerationTaskDetail](t, root.do("GET", "admin/moderation/tasks/"+pending.Task, "", 200)).Preview
	if proposal.Body != "" || proposal.ProposedBody != "Proposed text" {
		t.Fatal(proposal)
	}
	if strings.Contains(m.do("GET", get, "", 200).Body.String(), "Updated") {
		t.Fatal("pending edit leaked")
	}
	m.do("GET", download, "", 200)
	root.do("POST", "admin/resources/"+r.ID+"/moderate", `{"expected_revision":7,"action":"hide"}`, 200)
	m.do("GET", download, "", 404)
	m.do("GET", z, "", 404)
	root.do("DELETE", "admin/bindings/"+binding, "", 204)
	root.grant("member", role, `,"school":"east","campus":"south","module":"resources"`)
	m.do("GET", managed, "", 403)
}

type ModerationTaskDetail struct {
	Preview ModerationPreview `json:"preview"`
}

func TestResourceScopeAndClosure(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m, root := f.member, f.root
	const path = "schools/east/resources"
	const upload = "media/uploads?school=east"
	const body = `{"purpose":"resource_file","filename":"notes.md","declared_size":5}`
	const categories = "admin/schools/east/resource-categories"
	const directories = "admin/schools/east/resource-directories"
	var category string
	if err := f.owner.QueryRow(t.Context(), "SELECT id::text FROM core.resource_categories WHERE school_id=(SELECT id FROM core.schools WHERE slug='east') AND slug='slides'").Scan(&category); err != nil {
		t.Fatal(err)
	}
	for _, order := range []int64{-1000001, 1000001, 2147483648} {
		root.do("POST", categories, fmt.Sprintf(`{"slug":"overflow","names":{"zh-CN":"Example"},"status":"active","sort_order":%d}`, order), 422)
	}
	root.do("POST", categories, `{"slug":"other","names":{"zh-CN":"Example"},"status":"active","group_by_field":"missing"}`, 422)
	parent := ""
	var first string
	for i := range 17 {
		parentField := ""
		if parent != "" {
			parentField = fmt.Sprintf(`,"parent_id":%q`, parent)
		}
		data := fmt.Sprintf(`{"names":{"zh-CN":"Folder"},"course_id":%q,"status":"active"%s}`, f.course.ID, parentField)
		if i == 16 {
			root.do("POST", directories, data, 422)
			break
		}
		parent = decode[resourceResult](t, root.do("POST", directories, data, 200)).ID
		if first == "" {
			first = parent
		}
	}
	root.do("PUT", directories+"/"+first, fmt.Sprintf(`{"names":{"zh-CN":"Root"},"course_id":%q,"status":"active","parent_id":%q,"revision":1}`, f.course.ID, parent), 422)
	m.do("POST", upload, strings.Replace(body, "notes.md", "../notes", 1), 422)
	m.do("POST", upload, strings.Replace(body, ":5", ":104857601", 1), 413)
	u := decode[media.Upload](t, m.do("POST", upload, body, 200))
	m.headers = map[string]string{"Upload-Offset": "0", "Content-Type": "application/octet-stream"}
	u = decode[media.Upload](t, m.do("PUT", "media/uploads/"+u.ID+"/content", "hello", 200))
	m.headers = nil
	draft := fmt.Sprintf(`{"title":"Draft","origin_kind":"unknown","category_id":%q,"course_id":%q,"media_asset_ids":[%q],"attributes":{"year":2026}}`, category, f.course.ID, u.Asset)
	teacher := f.course.TeacherIDs[0]
	draft = strings.Replace(draft, "{", fmt.Sprintf(`{"teacher_id":%q,`, teacher), 1)
	r := decode[resourceResult](t, m.do("POST", path, draft, 200))
	m.do("POST", path, draft, 404)
	firstSubmission := decode[resourceResult](t, m.do("POST", "resources/"+r.ID+"/submit", `{"expected_revision":1}`, 200))
	root.do("POST", decisionPath(firstSubmission.Task), `{"action":"feature","expected_revision":1}`, 422)
	f.decision(firstSubmission.Task, "approve")
	r = decode[resourceResult](t, m.do("GET", "resources/"+r.Code, "", 200))
	edit := strings.Replace(strings.Replace(draft, "Draft", "Revised", 1), "{", `{"expected_revision":3,`, 1)
	m.do("PUT", "resources/"+r.ID, edit, 200)
	update := decode[resourceResult](t, m.do("POST", "resources/"+r.ID+"/submit", `{"expected_revision":4}`, 200))
	f.decision(update.Task, "approve")
	if !strings.Contains(root.do("GET", "resources/"+r.Code, "", 200).Body.String(), "Revised") {
		t.Fatal("edit not published")
	}
	root.do("POST", "resources/"+r.ID+"/requests", `{"kind":"report","reason":"review","category":"spam"}`, 200)
	south := decode[catalog.CoursesPage](t, m.do("GET", "schools/east/courses?campus=south", "", 200)).Items[0]
	const teachers = "admin/schools/east/teachers"
	root.do("PATCH", teachers+"/"+teacher, fmt.Sprintf(`{"revision":1,"campus_id":%q}`, *south.CampusID), 200)
	const intact = `SELECT count(*) FROM core.resources r JOIN platform.moderation_tasks t ON t.target_id=r.id
 WHERE r.id=$1 AND r.teacher_id=$2 AND r.campus_id=$3 AND t.campus_id=$3 AND t.state='waiting' AND r.revision=$4 AND t.target_revision=r.revision`
	f.count(1, intact, r.ID, teacher, *f.course.CampusID, 6)
	target := decode[catalog.Teacher](t, root.do("POST", teachers, fmt.Sprintf(`{"name":"Other","campus_id":%q}`, *south.CampusID), 200))
	root.do("POST", teachers+"/"+teacher+"/merge", mergeBody(target.ID, 2, 1), 200)
	f.count(1, intact, r.ID, target.ID, *f.course.CampusID, 7)
	root.do("PATCH", "admin/schools/east/courses/"+f.course.ID, fmt.Sprintf(`{"revision":1,"campus_id":%q}`, *south.CampusID), 200)
	f.count(1, "SELECT count(*) FROM platform.moderation_tasks WHERE target_id=$1 AND state='waiting' AND campus_id=$2", r.ID, *south.CampusID)
	f.count(2, "SELECT count(*) FROM platform.moderation_tasks WHERE target_id=$1 AND state='decided' AND campus_id=$2", r.ID, *f.course.CampusID)
	role := root.createRole("resource_moderator", "resources.moderate")
	root.grant("member", role, `,"school":"east","campus":"main","module":"resources"`)
	m.do("GET", "admin/resources/"+r.ID, "", 403)
	m.do("GET", "admin/resources?school=east&campus=south", "", 403)
	m.do("GET", "admin/resources?school=east&campus=main", "", 200)
	partial := decode[media.Upload](t, m.do("POST", upload, body, 200))
	m.headers = map[string]string{"Upload-Offset": "0", "Content-Type": "application/octet-stream"}
	m.do("PATCH", "media/uploads/"+partial.ID+"/content", "he", 200)
	m.headers = nil
	for range 19 {
		m.do("POST", upload, body, 200)
	}
	m.do("POST", upload, body, 429)
	f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now() WHERE username='member'")
	if !strings.Contains(root.do("GET", "resources/"+r.Code, "", 200).Body.String(), `"uploader":null`) {
		t.Fatal("expired uploader visible")
	}
	if n, err := root.api.FinalizeExpiredClosures(t.Context()); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	f.count(0, "SELECT count(*) FROM core.media_uploads WHERE state='open' OR (state='aborted' AND NOT cleaned)")
	if _, err := os.Stat(filepath.Join(m.api.Config().StorageRoot, "staging", partial.ID)); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	f.count(1, "SELECT count(*) FROM core.media_blobs WHERE sha256=$1 AND ref_count=1", u.SHA)
}

func TestResourceCourseOptions(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	const options = "admin/schools/east/resource-courses"
	f.root.grant("member", f.root.createRole("directory_manager", "resources.manage"), `,"school":"east","module":"resources"`)
	f.member.do("GET", "admin/schools/east/courses", "", 403)
	f.member.do("GET", "admin/schools/west/resource-courses", "", 403)
	f.exec("UPDATE core.courses SET status='inactive' WHERE school_id=(SELECT id FROM core.schools WHERE slug='east') AND id<>$1", f.course.ID)
	resp := f.member.do("GET", options, "", 200)
	rows := decode[[]map[string]string](t, resp)
	if resp.Header().Get("ETag") == "" || len(rows) != 1 || len(rows[0]) != 4 || rows[0]["id"] != f.course.ID || rows[0]["short_code"] != f.course.ShortCode || rows[0]["name"] != f.course.Name || rows[0]["course_code"] == "" {
		t.Fatal(resp.Header(), rows)
	}
	f.exec(`INSERT INTO core.courses(school_id,short_code,course_code,name,aliases)
 SELECT school_id,'8000000'||(100+i),'OPT'||i,'Option '||i,ARRAY[CASE WHEN i=60 THEN 'BiochemicalEngineeringLaboratory' ELSE 'Other' END]
 FROM core.courses, generate_series(1,60) i WHERE id=$1`, f.course.ID)
	for query, want := range map[string]int{"": 30, "?limit=50": 50, "?q=Option&limit=3": 3} {
		if got := decode[[]resourceResult](t, f.member.do("GET", options+query, "", 200)); len(got) != want {
			t.Fatal(query, len(got))
		}
	}
	f.member.do("GET", options+"?limit=51", "", 422)
	for query, code := range map[string]string{"?id=" + f.course.ID: f.course.ShortCode, "?q=Advanced+MATH101": f.course.ShortCode, "?q=BiochemicalEngineeringLabratory": "8000000160"} {
		got := decode[[]resourceResult](t, f.member.do("GET", options+query, "", 200))
		if len(got) != 1 || got[0].Code != code {
			t.Fatal(query, got)
		}
	}
	if got := decode[catalog.CoursesPage](t, f.member.do("GET", "schools/east/courses?id="+f.course.ID, "", 200)); len(got.Items) != 1 || got.Items[0].ID != f.course.ID || got.NextCursor != "" {
		t.Fatal(got)
	}
}

func TestResourceDirectories(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	f.exec(`INSERT INTO core.resource_directories(school_id,course_id,names,status)
 SELECT school_id,id,'{}',CASE WHEN id=$1 THEN 'inactive' ELSE 'active' END FROM core.courses`, f.course.ID)
	routes := []struct {
		c    client
		path string
		want int
	}{
		{f.member, "schools/east/resources/directories", 1},
		{f.root, "admin/schools/east/resource-directories", 2},
	}
	for _, tc := range routes {
		tc.c.do("GET", tc.path, "", 422)
		tc.c.do("GET", tc.path+"?course_id=bad", "", 422)
		path := tc.path + "?course_id=" + f.course.ID
		resp := tc.c.do("GET", path, "", 200)
		dirs := decode[[]resources.TaxonomyItem](t, resp)
		if len(dirs) != tc.want || resp.Header().Get("ETag") == "" {
			t.Fatal(tc.path, dirs)
		}
		for _, dir := range dirs {
			if dir.Course != f.course.ID || (tc.want == 1 && dir.Status != "active") {
				t.Fatal(tc.path, dir)
			}
		}
	}
	f.exec(`INSERT INTO core.resource_directories(school_id,course_id,names)
 SELECT school_id,id,'{}' FROM core.courses, generate_series(1,500) WHERE id=$1`, f.course.ID)
	for _, tc := range routes {
		if dirs := decode[[]resources.TaxonomyItem](t, tc.c.do("GET", tc.path+"?course_id="+f.course.ID, "", 200)); len(dirs) != 500 {
			t.Fatal(tc.path, len(dirs))
		}
	}
}

func TestResourcePagination(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	f.root.grant("member", f.root.createRole("resource_moderator", "resources.moderate"), `,"school":"east","campus":"main","module":"resources"`)
	f.exec(`INSERT INTO core.resources(id,short_code,school_id,campus_id,course_id,uploader_id,category_id,title,origin_kind,state,published_at,updated_at)
 SELECT ('00000000-0000-4000-8000-00000000000'||i)::uuid,'900000000'||i,c.school_id,c.campus_id,c.id,u.id,k.id,
 'Cursor '||(ARRAY['b','A','A','A','b','A','b'])[i],'original','published',
 CASE WHEN i<5 THEN now()+((i-1)/3)*interval '1 microsecond' END, now()-((i-1)/3)*interval '1 microsecond'
 FROM generate_series(1,7) i,core.courses c,identity.users u,core.resource_categories k
 WHERE c.course_code='MATH101' AND u.username='member' AND k.school_id=c.school_id AND k.slug='slides';
 WITH v AS (INSERT INTO core.resource_versions(resource_id,version_no,state,category_id,title,origin_kind)
 SELECT id,1,state,category_id,title,origin_kind FROM core.resources WHERE title LIKE 'Cursor %' RETURNING id,resource_id)
 UPDATE core.resources r SET active_version_id=v.id FROM v WHERE r.id=v.resource_id`)
	f.exec(`UPDATE core.resources SET description='校园观星活动与高数复习', tags=ARRAY['借用望远镜','整理习题集'] WHERE short_code='9000000004'`)
	checkHybridSearch(t, f.member, "schools/east/resources", "9000000004")
	const byID = "schools/east/resources?id=00000000-0000-4000-8000-000000000004"
	if result := decode[resources.ResourcesPage](t, f.member.do("GET", byID, "", 200)); len(result.Items) != 1 || result.Items[0].Code != "9000000004" {
		t.Fatal(result)
	}
	f.member.do("GET", "schools/east/resources?id=bad", "", 422)
	for _, tc := range []struct{ path, change, want string }{
		{"schools/east/resources?q=Cursor&sort=recent", "&field=year", "7654321"},
		{"schools/east/resources?q=Cursor&sort=title", "&course_id=" + f.course.ID, "2346157"},
		{"me/resources?", "&short_code=9000000001", "3216547"},
		{"admin/resources?school=east&campus=main&q=Cursor", "&state=published", "3216547"},
	} {
		base := tc.path + "&limit=2"
		cursor, got := "", ""
		for {
			page := decode[resources.ResourcesPage](t, f.member.do("GET", base+"&cursor="+cursor, "", 200))
			if len(page.Items) != min(2, len(tc.want)-len(got)) || len(page.Items) == 0 {
				t.Fatal(tc.path, got, page)
			}
			if cursor == "" {
				token := "&cursor=" + page.NextCursor
				if strings.Contains(base, "sort=title") {
					f.member.do("GET", strings.Replace(base, "sort=title", "sort=recent", 1)+token, "", 422)
				}
				f.root.do("GET", base+token, "", 422)
				f.member.do("GET", base+tc.change+token, "", 422)
				if err := decode[struct{ Code string }](t, f.member.do("GET", base+token+"x", "", 422)); err.Code != "invalid" {
					t.Fatal(err)
				}
			}
			for _, item := range page.Items {
				got += strings.TrimPrefix(item.Code, "900000000")
			}
			cursor = page.NextCursor
			if cursor == "" {
				break
			}
		}
		if got != tc.want {
			t.Fatal(tc.path, got, tc.want)
		}
		f.member.do("GET", tc.path+"&limit=0", "", 422)
		f.member.do("GET", tc.path+"&limit=101", "", 422)
	}
}

func TestResourceModerationMode(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	f.root.do("PUT", "admin/policies/resources.default_moderation_mode", `{"school":"east","value":"flagged","expected_revision":0}`, 422)
}

func TestUploadAbortAndDigestMismatch(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m := f.member
	m.do("POST", uploadPath, strings.Replace(uploadText, "resource_file", "avatar", 1), 422)
	u := decode[media.Upload](t, m.do("POST", uploadPath, uploadText, 200))
	f.root.do("DELETE", "media/uploads/"+u.ID, "", 404)
	m.do("DELETE", "media/uploads/"+u.ID, "", 200)
	body := strings.Replace(uploadText, "}", `,"expected_sha256":"`+strings.Repeat("0", 64)+`"}`, 1)
	bad := decode[media.Upload](t, m.do("POST", uploadPath, body, 200))
	m.headers = map[string]string{"Upload-Offset": "0", "Content-Type": "application/octet-stream"}
	m.do("PATCH", "media/uploads/"+bad.ID+"/content", "hello", 422)
	f.count(2, "SELECT count(*) FROM core.media_uploads WHERE id IN ($1,$2) AND cleaned AND state='aborted' AND asset_id IS NULL", u.ID, bad.ID)
}

func TestResourceDirectoryLimit(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	f.exec(`INSERT INTO core.resource_directories(school_id,course_id,names)
 SELECT school_id,id,jsonb_build_object('zh-CN','Directory '||i) FROM core.courses,
 generate_series(1,499-(SELECT count(*) FROM core.resource_directories WHERE course_id=$1))i WHERE id=$1`, f.course.ID)
	const path = "admin/schools/east/resource-directories"
	body := fmt.Sprintf(`{"course_id":%q,"names":{"zh-CN":"Last"},"status":"active"}`, f.course.ID)
	f.root.do("POST", path, body, 200)
	f.root.do("POST", path, strings.Replace(body, "Last", "Overflow", 1), 422)
	f.count(500, "SELECT count(*) FROM core.resource_directories WHERE course_id=$1", f.course.ID)
}

type packageDriver struct {
	storage.Driver
	stats, opens, failAt int
	afterStat            func()
}

func (d *packageDriver) Stat(ctx context.Context, k string) (int64, error) {
	d.stats++
	size, err := d.Driver.Stat(ctx, k)
	if d.afterStat != nil {
		d.afterStat()
	}
	return size, err
}
func (d *packageDriver) Open(ctx context.Context, k string) (io.ReadCloser, error) {
	d.opens++
	if d.opens == d.failAt {
		return nil, storage.ErrNotFound
	}
	return d.Driver.Open(ctx, k)
}
func TestPackageStatReleasesConnectionAndRechecksPublication(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m := f.member
	ctx := t.Context()
	cfg := m.api.Pool().Config()
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	extensions := builtins(m.api.Config())
	var s *storage.Extension
	for _, e := range extensions {
		if v, ok := e.(*storage.Extension); ok {
			s = v
			break
		}
	}
	driver := &packageDriver{Driver: s.Driver}
	s.Driver = driver
	m.api, err = appcore.New(nil, extensions...).Build(m.api.Config(), pool)
	if err != nil {
		t.Fatal(err)
	}
	var file string
	if err := f.owner.QueryRow(ctx, `SELECT f.id::text FROM core.resource_files f JOIN core.resources r ON r.active_version_id=f.version_id WHERE r.state='published' LIMIT 1`).Scan(&file); err != nil {
		t.Fatal(err)
	}
	driver.afterStat = func() {
		// A writer using this same single-connection pool must finish before Stat returns.
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		tag, err := pool.Exec(ctx, "UPDATE identity.users SET bio='concurrent' WHERE username='member'")
		if err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("user write blocked during Stat: %v", err)
		}
		switch driver.stats {
		case 2:
			f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now()+interval '1 hour' WHERE username='member'")
		case 3:
			f.exec("UPDATE core.resources SET state='hidden'")
		}
	}
	body := fmt.Sprintf(`{"file_ids":[%q]}`, file)
	m.do("POST", resourceList+"/packages", body, 200)
	m.do("POST", resourceList+"/packages", body, 403)
	f.exec("UPDATE identity.users SET status='active',closure_effective_at=NULL WHERE username='member'")
	m.do("POST", resourceList+"/packages", body, 404)
	f.count(1, "SELECT count(*) FROM core.resource_packages")
}

func TestPackageReplayQuotaAndDisconnect(t *testing.T) {
	f := reviewClients(t)
	m := f.member
	extensions := builtins(m.api.Config())
	var s *storage.Extension
	for _, e := range extensions {
		if v, ok := e.(*storage.Extension); ok {
			s = v
			break
		}
	}
	driver := &packageDriver{Driver: s.Driver}
	s.Driver = driver
	var err error
	m.api, err = appcore.New(nil, extensions...).Build(m.api.Config(), m.api.Pool())
	if err != nil {
		t.Fatal(err)
	}
	var file string
	if err = f.owner.QueryRow(t.Context(), `SELECT f.id::text FROM core.resource_files f JOIN core.resources r ON r.active_version_id=f.version_id WHERE r.state='published' LIMIT 1`).Scan(&file); err != nil {
		t.Fatal(err)
	}
	const path = resourceList + "/packages"
	body := fmt.Sprintf(`{"file_ids":[%q]}`, file)
	m.headers = map[string]string{"Idempotency-Key": ""}
	m.do("POST", path, body, 422)
	m.headers["Idempotency-Key"] = "package-once"
	type receipt struct {
		ID   string
		Path string `json:"download_path"`
	}
	first := decode[receipt](t, m.do("POST", path, body, 200))
	got := decode[receipt](t, m.do("POST", path, body, 200))
	firstPath, _, _ := strings.Cut(first.Path, "?")
	replayPath, _, _ := strings.Cut(got.Path, "?")
	if got.ID != first.ID || replayPath != firstPath || firstPath == "" || driver.stats != 1 {
		t.Fatal(got, driver.stats)
	}
	m.do("POST", path, fmt.Sprintf(`{"file_ids":[%q]}`, f.course.ID), 409)
	f.exec(`INSERT INTO core.resource_packages(owner_id,school_id,file_ids)
 SELECT owner_id,school_id,file_ids FROM core.resource_packages,generate_series(1,19) WHERE id=$1`, first.ID)
	m.do("POST", path, body, 200)
	m.headers = nil
	m.do("POST", path, body, 429)
	f.count(20, "SELECT count(*) FROM core.resource_packages")
	download := strings.TrimPrefix(first.Path, "/api/v1/")
	driver.stats = 0
	m.do("GET", download, "", 200)
	if driver.stats != 1 || driver.opens != 1 {
		t.Fatal(driver.stats, driver.opens)
	}
	var logs bytes.Buffer
	previous := slog.Default()
	defer slog.SetDefault(previous)
	ConfigureLogging(&logs)
	abort := func(stats, opens int) {
		t.Helper()
		logs.Reset()
		driver.stats, driver.opens = 0, 0
		defer func() {
			if v := recover(); v != http.ErrAbortHandler || driver.stats != stats || driver.opens != opens {
				t.Fatalf("abort=%v stats=%d opens=%d", v, driver.stats, driver.opens)
			}
			var event map[string]any
			if err := json.Unmarshal(logs.Bytes(), &event); err != nil || event["operation"] != "downloadResourcePackage" || event["request_id"] == "" {
				t.Fatal(logs.String(), err)
			}
		}()
		m.do("GET", download, "", 200)
	}
	// A second object disappears after the complete manifest was validated.
	f.exec("UPDATE core.resource_packages SET file_ids=file_ids||file_ids WHERE id=$1", first.ID)
	driver.failAt = 2
	abort(2, 2)
	// No bytes may be read after authorization is revoked during preflight.
	driver.failAt = 0
	driver.afterStat = func() {
		if driver.stats == 2 {
			f.exec("UPDATE core.resources SET state='hidden'")
		}
	}
	driver.stats, driver.opens = 0, 0
	resp := m.do("GET", download, "", 404)
	if driver.stats != 2 || driver.opens != 0 || !strings.HasPrefix(resp.Header().Get("Content-Type"), "application/problem+json") {
		t.Fatalf("revoked manifest: stats=%d opens=%d headers=%v", driver.stats, driver.opens, resp.Header())
	}
}

func TestResourceSearchLocaleAndAvailability(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	f.exec(`UPDATE core.resource_categories SET names='{"zh-CN":"Base","fr-FR":"Cours"}' WHERE slug='slides'`)
	m := f.member
	const query = "search?school=east&kind=resource&q=Limits"
	for locale, want := range map[string]string{"fr-FR": "Cours", "ru-RU": "Base"} {
		m.headers = map[string]string{"Accept-Language": locale}
		if s := m.do("GET", query, "", 200).Body.String(); !strings.Contains(s, want) {
			t.Fatal(locale, s)
		}
	}
	f.exec("UPDATE core.resources SET active_version_id=NULL WHERE title='Limits and continuity'")
	if s := m.do("GET", query, "", 200).Body.String(); strings.Contains(s, "Limits and continuity") {
		t.Fatal(s)
	}
}

// Use an empty, separate object directory as the new primary.
type migrationDriver struct{ storage.Driver }

func (migrationDriver) Kind() string { return "s3" }

func TestMigrationReadRouting(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m := f.member
	r, _ := f.resourceDraft(m)
	pending := decode[resourceResult](t, m.do("POST", "resources/"+r.ID+"/submit", rev1, 200))
	f.decision(pending.Task, "approve")
	asset := communityImage(t, m, png, 200)
	post := decode[community.CommunityReceipt](t, m.do("POST", posts, square+fmt.Sprintf(`,"media_asset_ids":[%q]}`, asset), 200))
	image := "community/posts/" + post.Code + "/images/" + asset
	var file string
	if err := f.owner.QueryRow(t.Context(), `SELECT f.id::text FROM core.resource_files f JOIN core.resources r ON r.active_version_id=f.version_id WHERE r.id=$1`, r.ID).Scan(&file); err != nil {
		t.Fatal(err)
	}
	base := "resources/" + r.Code + "/files/" + file + "/"
	config, pool := m.api.Config(), m.api.Pool()
	for _, enabled := range []bool{false, true} {
		extensions := builtins(config)
		for _, ext := range extensions {
			if s, ok := ext.(*storage.Extension); ok {
				old := s.Driver
				s.Driver = migrationDriver{storage.NewAt(t.TempDir()).Driver}
				if enabled {
					s.WithReadDrivers(old)
				}
			}
		}
		var err error
		m.api, err = appcore.New(nil, extensions...).Build(config, pool)
		if err != nil {
			t.Fatal(err)
		}
		if !enabled {
			for _, path := range []string{base + "download", image} {
				resp := decode[Problem](t, m.do("GET", path, "", 500))
				if resp.Code != "internal" || strings.Contains(resp.Detail, "local") {
					t.Fatal(resp)
				}
			}
			continue
		}
		if got := m.do("GET", base+"download", "", 200).Body.String(); got != "hello" {
			t.Fatal(got)
		}
		if got := m.do("GET", image, "", 200).Body.String(); got != png {
			t.Fatal("incorrect image")
		}
		m.headers = map[string]string{"Range": "bytes=1-3"}
		if got := m.do("GET", base+"download", "", 206).Body.String(); got != "ell" {
			t.Fatal(got)
		}
		m.headers = nil
		pkg := decode[struct {
			Path string `json:"download_path"`
		}](t, m.do("POST", resourceList+"/packages", fmt.Sprintf(`{"file_ids":[%q]}`, file), 200))
		data := m.do("GET", strings.TrimPrefix(pkg.Path, "/api/v1/"), "", 200).Body.Bytes()
		z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil || len(z.File) != 1 {
			t.Fatal(err)
		}
		entry, err := z.File[0].Open()
		if err != nil {
			t.Fatal(err)
		}
		contents, err := io.ReadAll(entry)
		_ = entry.Close()
		if err != nil || string(contents) != "hello" {
			t.Fatal(err)
		}
	}
}

func TestResourceAppealReasonPrivate(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	reader := f.reporter()
	r, _ := f.resourceDraft(f.member)
	path := "resources/" + r.ID
	submission := decode[resourceResult](t, f.member.do("POST", path+"/submit", rev1, 200))
	const reason = "PRIVATE-MODERATION-REASON"
	f.root.do("POST", decisionPath(submission.Task), `{"action":"hide","reason":"`+reason+`","expected_revision":1}`, 200)
	if !strings.Contains(f.member.do("GET", "me/resources?short_code="+r.Code, "", 200).Body.String(), reason) {
		t.Fatal("missing rejection reason for author")
	}
	appeal := decode[resourceResult](t, f.member.do("POST", path+"/requests", `{"kind":"appeal","reason":"please review"}`, 200))
	f.appealReviewer().decideAppeal(appeal.Task, "approve")
	f.count(1, "SELECT count(*) FROM platform.moderation_decisions WHERE task_id=$1 AND reason=$2", submission.Task, reason)
	f.count(1, "SELECT count(*) FROM core.resource_versions WHERE resource_id=$1 AND state='published' AND decision_reason=''", r.ID)
	var digest string
	if err := f.owner.QueryRow(t.Context(), "SELECT sha256 FROM core.media_assets a JOIN core.resource_files f ON f.media_asset_id=a.id JOIN core.resources r ON f.version_id=r.active_version_id WHERE r.id=$1", r.ID).Scan(&digest); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		for _, url := range []string{resourceList, resourceList + "?q=" + r.Code, resourceList + "?sort=title", resourceList + "?sort=title&q=" + r.Code, "resources/" + r.Code, resourceList + "/duplicates?course_id=" + f.course.ID + "&sha256=" + digest} {
			body := reader.do("GET", url, "", 200).Body.String()
			if !strings.Contains(body, r.Code) || strings.Contains(body, reason) || strings.Contains(body, "decision_reason") {
				t.Fatal(url, body)
			}
		}
	}
	check()
	// Independently exercise projections for rows published before the fix.
	f.exec("UPDATE core.resource_versions SET decision_reason=$1 WHERE resource_id=$2", reason, r.ID)
	check()
}

func TestResourceWithdrawalAndClosureReports(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		submit, closeAccount bool
	}{
		{"withdraw edit", true, false}, {"withdraw publication", false, false}, {"close with edit", true, true}, {"close with draft", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := reviewClients(t)
			m, reader := f.member, f.reporter()
			r, body := f.resourceDraft(m)
			path := "resources/" + r.ID
			submit := func(expected string) string {
				return decode[resourceResult](t, m.do("POST", path+"/submit", expected, 200)).Task
			}
			f.decision(submit(rev1), "approve")
			report := decode[resourceResult](t, reader.do("POST", path+"/requests", `{"kind":"report","category":"spam","reason":"inspect"}`, 200))
			u2 := decode[media.Upload](t, m.do("POST", uploadPath, `{"purpose":"resource_file","filename":"draft-only.txt","declared_size":6}`, 200))
			m.headers = map[string]string{"Upload-Offset": "0", "Content-Type": "application/octet-stream"}
			u2 = decode[media.Upload](t, m.do("PATCH", "media/uploads/"+u2.ID+"/content", "draft2", 200))
			m.headers = nil
			v2Body := strings.Replace(strings.Replace(body, "Notes", "Private", 1), "{", `{"expected_revision":3,`, 1)
			v2Body = strings.Replace(v2Body, `"]}`, `","`+u2.Asset+`"]}`, 1)
			m.do("PUT", path, v2Body, 200)
			rev := 4
			if tc.submit {
				submit(`{"expected_revision":4}`)
				rev++
			}
			if tc.closeAccount {
				f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now() WHERE username='member'")
				if n, err := f.root.api.FinalizeExpiredClosures(t.Context()); n != 1 || err != nil {
					t.Fatal(n, err)
				}
				f.count(1, "SELECT count(*) FROM core.resource_versions WHERE resource_id=$1 AND version_no=2 AND state='removed'", r.ID)
				f.count(1, "SELECT count(*) FROM core.resources WHERE id=$1 AND pending_version_id IS NULL", r.ID)
				if !tc.submit {
					for _, adminPath := range []string{"admin/resources?school=east&q=" + r.Code, "admin/resources/" + r.ID} {
						if got := f.root.do("GET", adminPath, "", 200).Body.String(); !strings.Contains(got, `"title":"Notes"`) || strings.Contains(got, `"title":"-"`) || strings.Contains(got, "Private") {
							t.Fatal(adminPath, got)
						}
					}
				}
			} else {
				m.do("POST", path+"/withdraw", fmt.Sprintf(`{"expected_revision":%d}`, rev), 200)
				if !tc.submit {
					f.count(1, "SELECT count(*) FROM core.resources WHERE id=$1 AND state='withdrawn' AND pending_version_id IS NULL", r.ID)
					f.count(1, "SELECT count(*) FROM core.resource_versions WHERE resource_id=$1 AND version_no=2 AND state='removed'", r.ID)
					f.count(1, "SELECT count(*) FROM core.media_assets WHERE id=$1 AND state='deleted'", u2.Asset)
					f.count(1, "SELECT count(*) FROM core.media_assets WHERE target_id=$1 AND state='active'", r.ID)
					f.count(1, "SELECT count(*) FROM platform.moderation_tasks WHERE id=$1 AND state='failed'", report.Task)
					reader.do("GET", "resources/"+r.Code, "", 404)
					if mine := m.do("GET", "me/resources?short_code="+r.Code, "", 200).Body.String(); !strings.Contains(mine, `"title":"Notes"`) || strings.Contains(mine, `"title":"-"`) || strings.Contains(mine, "Private") {
						t.Fatal(mine)
					}
					for _, adminPath := range []string{"admin/resources?school=east&q=" + r.Code, "admin/resources/" + r.ID} {
						if got := f.root.do("GET", adminPath, "", 200).Body.String(); !strings.Contains(got, `"title":"Notes"`) || strings.Contains(got, `"title":"-"`) || strings.Contains(got, "Private") {
							t.Fatal(adminPath, got)
						}
					}
					return
				}
				f.count(1, "SELECT count(*) FROM core.resource_versions WHERE resource_id=$1 AND version_no=2 AND state='draft'", r.ID)
			}
			if tc.submit {
				f.count(1, "SELECT count(*) FROM platform.moderation_tasks WHERE target_id=$1 AND content_kind='resource_edit' AND state='failed'", r.ID)
			}
			if got := reader.do("GET", "resources/"+r.Code, "", 200).Body.String(); !strings.Contains(got, "Notes") || strings.Contains(got, "Private") {
				t.Fatal(got)
			}
			f.count(1, "SELECT count(*) FROM platform.moderation_tasks WHERE id=$1 AND state='waiting'", report.Task)
			f.decision(report.Task, "reject")
			f.count(1, "SELECT count(*) FROM platform.moderation_tasks WHERE id=$1 AND state='decided'", report.Task)
		})
	}
}

func TestResourceEditRejectionKeepsReport(t *testing.T) {
	t.Parallel()
	f := notificationClients(t)
	m, reader := f.member, f.reporter()
	r, body := f.resourceDraft(m)
	path := "resources/" + r.ID
	submit := func(expected string) string {
		return decode[resourceResult](t, m.do("POST", path+"/submit", expected, 200)).Task
	}
	f.decision(submit(rev1), "approve")
	report := decode[resourceResult](t, reader.do("POST", path+"/requests", `{"kind":"report","category":"spam","reason":"inspect"}`, 200))
	m.do("PUT", path, strings.Replace(strings.Replace(body, "Notes", "Edited", 1), "{", `{"expected_revision":3,`, 1), 200)
	editTask := submit(`{"expected_revision":4}`)
	f.decision(editTask, "reject")
	f.count(1, "SELECT count(*) FROM core.resource_versions WHERE resource_id=$1 AND version_no=2 AND state='rejected'", r.ID)
	f.count(1, "SELECT count(*) FROM core.resources WHERE id=$1 AND state='published' AND pending_version_id IS NULL", r.ID)
	f.count(1, "SELECT count(*) FROM platform.moderation_tasks WHERE id=$1 AND state='waiting'", report.Task)
	f.decision(report.Task, "approve")
	f.count(1, "SELECT count(*) FROM platform.moderation_tasks WHERE id=$1 AND state='decided'", report.Task)
	f.count(1, "SELECT count(*) FROM core.resources WHERE id=$1 AND state='hidden'", r.ID)
	findNotice(t, f.notices(reader, ""), "report.resolved", 1)
}

func TestResourceClosureRechecksRejectedEditAfterLock(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	ctx := t.Context()
	m := f.member
	r, body := f.resourceDraft(m)
	draftOnly, _ := f.resourceDraft(m)
	path := "resources/" + r.ID
	submit := func(expected string) string {
		return decode[resourceResult](t, m.do("POST", path+"/submit", expected, 200)).Task
	}
	f.decision(submit(rev1), "approve")
	u2 := decode[media.Upload](t, m.do("POST", uploadPath, `{"purpose":"resource_file","filename":"edit-only.txt","declared_size":6}`, 200))
	m.headers = map[string]string{"Upload-Offset": "0", "Content-Type": "application/octet-stream"}
	u2 = decode[media.Upload](t, m.do("PATCH", "media/uploads/"+u2.ID+"/content", "edit02", 200))
	m.headers = nil
	v2Body := strings.Replace(strings.Replace(body, "Notes", "EditOnly", 1), "{", `{"expected_revision":3,`, 1)
	v2Body = strings.Replace(v2Body, `"]}`, `","`+u2.Asset+`"]}`, 1)
	m.do("PUT", path, v2Body, 200)
	submit(`{"expected_revision":4}`)
	f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now() WHERE username='member'")

	done := make(chan error, 1)
	err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT 1 FROM core.resources WHERE id=$1 FOR UPDATE", r.ID); err != nil {
			return err
		}
		go func() {
			n, err := f.root.api.FinalizeExpiredClosures(ctx)
			if err == nil && n != 1 {
				err = fmt.Errorf("closed %d accounts", n)
			}
			done <- err
		}()
		f.waitBlocked(tx, 1)
		if _, err := tx.Exec(ctx, "UPDATE core.resource_versions SET state='rejected',decision_reason='nope' WHERE resource_id=$1 AND version_no=2 AND state='pending'", r.ID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "UPDATE core.resources SET pending_version_id=NULL,revision=revision+1,updated_at=now() WHERE id=$1", r.ID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	f.count(1, "SELECT count(*) FROM core.resource_versions WHERE resource_id=$1 AND version_no=2 AND state='removed'", r.ID)
	f.count(0, "SELECT count(*) FROM core.resource_files f JOIN core.resource_versions v ON v.id=f.version_id WHERE v.resource_id=$1 AND v.version_no=2", r.ID)
	f.count(1, "SELECT count(*) FROM core.media_assets WHERE id=$1 AND state='deleted'", u2.Asset)
	f.count(1, "SELECT count(*) FROM core.media_assets WHERE target_id=$1 AND state='active'", r.ID)
	f.count(1, "SELECT count(*) FROM core.resources WHERE id=$1 AND state='published' AND pending_version_id IS NULL", r.ID)
	// Admin queries exclude scrubbed drafts/tombstones and return 404 (not 500) for closed never-published drafts.
	f.root.do("GET", "admin/resources/"+draftOnly.ID, "", 404)
	if list := f.root.do("GET", "admin/resources?school=east&q="+draftOnly.Code, "", 200).Body.String(); strings.Contains(list, draftOnly.ID) {
		t.Fatal(list)
	}
	for _, adminPath := range []string{"admin/resources?school=east&q=" + r.Code, "admin/resources/" + r.ID} {
		if got := f.root.do("GET", adminPath, "", 200).Body.String(); !strings.Contains(got, `"title":"Notes"`) || strings.Contains(got, `"title":"-"`) || strings.Contains(got, "EditOnly") {
			t.Fatal(adminPath, got)
		}
	}
}

func TestUploadCancelDuringRecovery(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	for _, during := range []bool{true, false} {
		u := decode[media.Upload](t, f.member.do("POST", uploadPath, uploadText, 200))
		path := "media/uploads/" + u.ID
		staged := filepath.Join(f.member.api.Config().StorageRoot, "staging", u.ID)
		patch := f.member
		patch.headers = map[string]string{"Upload-Offset": "0", "Content-Type": "application/octet-stream"}
		reader, writer := io.Pipe()
		defer func() { _ = writer.Close() }()
		done := make(chan struct{})
		go func() {
			defer close(done)
			defer func() { _ = reader.Close() }()
			patch.doReader("PATCH", path+"/content", reader, 500)
		}()
		if _, err := writer.Write([]byte("he")); err != nil {
			t.Fatal(err)
		}
		f.count(1, "SELECT count(*) FROM core.media_uploads WHERE id=$1 AND state='completing'", u.ID)
		if !during {
			_ = writer.CloseWithError(io.ErrUnexpectedEOF)
			<-done
			f.count(1, "SELECT count(*) FROM core.media_uploads WHERE id=$1 AND state='open' AND uploaded_bytes=0", u.ID)
		}
		f.member.do("DELETE", path, "", 200)
		if during {
			if _, err := os.Stat(staged); err != nil {
				t.Fatal(err)
			}
			_ = writer.CloseWithError(io.ErrUnexpectedEOF)
			<-done
		}
		f.count(1, "SELECT count(*) FROM core.media_uploads WHERE id=$1 AND state='aborted' AND cleaned", u.ID)
		f.count(0, "SELECT count(*) FROM core.media_uploads WHERE state IN ('open','completing')")
		if _, err := os.Stat(staged); !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}

func TestWithdrawFirstResourceSubmission(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	r, _ := f.resourceDraft(f.member)
	path := "resources/" + r.ID
	submitted := decode[resourceResult](t, f.member.do("POST", path+"/submit", rev1, 200))
	f.member.do("POST", path+"/withdraw", `{"expected_revision":2}`, 200)
	f.count(1, `SELECT count(*) FROM core.resources r JOIN core.resource_versions v ON v.id=r.pending_version_id
WHERE r.id=$1 AND r.state='draft' AND r.active_version_id IS NULL AND v.state='draft'`, r.ID)
	f.count(1, "SELECT count(*) FROM platform.moderation_tasks WHERE id=$1 AND state='failed'", submitted.Task)
	f.member.do("POST", path+"/submit", `{"expected_revision":3}`, 200)
}

type stampTransferExt struct {
	purpose  DeliveryPurpose
	suffix   string
	calls    int
	inputs   []FileTransferInput
	outcomes []FileTransferOutcome
}

type bytesReadSeekCloser struct {
	*bytes.Reader
}

func (bytesReadSeekCloser) Close() error { return nil }

func (*stampTransferExt) Capability() string { return "test.transfer.stamp" }
func (*stampTransferExt) Register(*API)      {}
func (s *stampTransferExt) TransformFile(_ context.Context, in FileTransferInput, open func() (io.ReadCloser, error)) (*FileTransferResult, bool, error) {
	s.calls++
	s.inputs = append(s.inputs, in)
	if in.MimeType != "text/plain" || in.Principal.ID == "" {
		return nil, false, nil
	}
	rc, err := open()
	if err != nil {
		return nil, false, err
	}
	raw, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil {
		return nil, false, err
	}
	stamped := append(raw, []byte(s.suffix+":"+in.School)...)
	return &FileTransferResult{
		DeliveryPurpose: s.purpose,
		Body:            bytesReadSeekCloser{bytes.NewReader(stamped)},
		Size:            int64(len(stamped)),
		OnFinish: func(_ context.Context, outcome FileTransferOutcome) {
			s.outcomes = append(s.outcomes, outcome)
		},
	}, true, nil
}

func TestFileTransferHookIntegration(t *testing.T) {
	t.Parallel()
	hook := &stampTransferExt{suffix: "|STAMP"}
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true}, hook)
	root := client{t: t, api: api}
	root.login("admin")
	root.do("POST", "auth/consents", defaultConsentsBody, 200)
	member := client{t: t, api: api}
	member.login("member")
	member.do("POST", "auth/consents", defaultConsentsBody, 200)
	courses := decode[catalog.CoursesPage](t, member.do("GET", "schools/east/courses?campus=main&sort=code", "", 200))
	terms := decode[[]academic.Term](t, member.do("GET", "schools/east/terms", "", 200))
	f := reviewFixture{root, member, owner, courses.Items[0], terms}

	r, _ := f.resourceDraft(f.member)
	submitted := decode[resourceResult](t, f.member.do("POST", "resources/"+r.ID+"/submit", rev1, 200))
	f.root.do("POST", decisionPath(submitted.Task), `{"action":"approve","expected_revision":1}`, 200)
	detail := decode[struct {
		Version struct {
			ID    string `json:"id"`
			Files []struct {
				ID string `json:"id"`
			} `json:"files"`
		} `json:"version"`
	}](t, f.member.do("GET", "resources/"+r.Code, "", 200))
	fileID := detail.Version.Files[0].ID
	versionID := detail.Version.ID

	// 1. Ticket downloads are stamped with Accept-Ranges: none.
	ticket := decode[struct {
		Path string `json:"download_path"`
	}](t, f.member.do("POST", "resources/"+r.Code+"/files/"+fileID+"/download-ticket", "", 200))
	if !strings.Contains(ticket.Path, "?ticket=") {
		t.Fatalf("expected signed ticket in download_path, got %q", ticket.Path)
	}
	dl := f.member.do("GET", strings.TrimPrefix(ticket.Path, "/api/v1/"), "", 200)
	if dl.Body.String() != "hello|STAMP:east" || dl.Header().Get("Accept-Ranges") != "none" {
		t.Fatalf("download body=%q accept-ranges=%q", dl.Body.String(), dl.Header().Get("Accept-Ranges"))
	}
	if dl.Header().Get(DeliveryHeader) != "explicit_export" {
		t.Fatal("download purpose mismatch")
	}
	// 2. Dynamically transformed files serve full 200 with Accept-Ranges: none even if Range is sent.
	ranged := f.member
	ranged.headers = map[string]string{"Range": "bytes=5-10"}
	part := ranged.do("GET", "resources/"+r.Code+"/files/"+fileID+"/download", "", 200)
	if part.Body.String() != "hello|STAMP:east" || part.Header().Get("Accept-Ranges") != "none" {
		t.Fatalf("expected full 200 Accept-Ranges:none, got body=%q accept-ranges=%q", part.Body.String(), part.Header().Get("Accept-Ranges"))
	}
	// 3. ZIP package download also stamps each member entry, includes ResourceCode, and fires OnFinish.
	pkg := decode[struct {
		ID   string `json:"id"`
		Path string `json:"download_path"`
	}](t, f.member.do("POST", "schools/east/resources/packages", fmt.Sprintf(`{"file_ids":[%q]}`, fileID), 200))
	if !strings.Contains(pkg.Path, "?ticket=") {
		t.Fatalf("expected signed ticket in package download_path, got %q", pkg.Path)
	}
	hook.purpose = DeliveryMemoryOnly
	zipResp := f.member.do("GET", strings.TrimPrefix(pkg.Path, "/api/v1/"), "", 200)
	if zipResp.Header().Get(DeliveryHeader) != "memory_only" || zipResp.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("ZIP did not inherit strictest member purpose")
	}
	zr, err := zip.NewReader(bytes.NewReader(zipResp.Body.Bytes()), int64(zipResp.Body.Len()))
	if err != nil || len(zr.File) != 1 {
		t.Fatalf("zip err=%v len=%d", err, len(zr.File))
	}
	rc, err := zr.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	entryBytes, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(entryBytes) != "hello|STAMP:east" {
		t.Fatalf("zip entry=%q", string(entryBytes))
	}
	if len(hook.inputs) != 3 || hook.inputs[2].ResourceCode != r.Code || !hook.inputs[2].InPackage {
		t.Fatalf("expected ZIP input with ResourceCode=%q, got %+v", r.Code, hook.inputs)
	}
	if len(hook.outcomes) != 3 {
		t.Fatalf("expected 3 OnFinish outcomes, got %d", len(hook.outcomes))
	}
	for i, out := range hook.outcomes {
		if !out.Completed || out.BytesWritten != int64(len("hello|STAMP:east")) {
			t.Fatalf("outcome[%d] = %+v", i, out)
		}
	}
	// 4. Admin moderation preview bypasses the member transform hook and sees the unmodified upload.
	callsBeforeAdmin := hook.calls
	adminPv := f.root.do("GET", "admin/resources/versions/"+versionID+"/files/"+fileID+"/preview", "", 200)
	if adminPv.Body.String() != "hello" || hook.calls != callsBeforeAdmin {
		t.Fatalf("admin preview modified or invoked hook: body=%q calls=%d->%d", adminPv.Body.String(), callsBeforeAdmin, hook.calls)
	}
}

type failingResponseWriter struct {
	header    http.Header
	status    int
	failAfter int64
	written   int64
}

func (f *failingResponseWriter) Header() http.Header {
	if f.header == nil {
		f.header = make(http.Header)
	}
	return f.header
}
func (f *failingResponseWriter) WriteHeader(code int) { f.status = code }
func (f *failingResponseWriter) Write(p []byte) (int, error) {
	if f.written >= f.failAfter {
		return 0, errors.New("simulated write failure")
	}
	remain := f.failAfter - f.written
	if int64(len(p)) <= remain {
		f.written += int64(len(p))
		return len(p), nil
	}
	f.written += remain
	return int(remain), errors.New("simulated mid-write failure")
}

type scopeRecordingExt struct {
	mu      sync.Mutex
	records []GuardInput
}

func (*scopeRecordingExt) Capability() string { return "test.scope.recorder" }
func (s *scopeRecordingExt) Register(a *API)  { a.RegisterGuardHook(s) }
func (s *scopeRecordingExt) Check(_ context.Context, in GuardInput) *Problem {
	s.mu.Lock()
	s.records = append(s.records, in)
	s.mu.Unlock()
	return nil
}

func TestZIPFailureDeliveryAccountingTicketReplayAndScopeChecks(t *testing.T) {
	t.Parallel()
	hook := &stampTransferExt{suffix: "|STAMP"}
	scopeRec := &scopeRecordingExt{}
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true}, hook, scopeRec)
	root := client{t: t, api: api}
	root.login("admin")
	root.do("POST", "auth/consents", defaultConsentsBody, 200)
	member := client{t: t, api: api}
	member.login("member")
	member.do("POST", "auth/consents", defaultConsentsBody, 200)
	courses := decode[catalog.CoursesPage](t, member.do("GET", "schools/east/courses?campus=main&sort=code", "", 200))
	terms := decode[[]academic.Term](t, member.do("GET", "schools/east/terms", "", 200))
	f := reviewFixture{root, member, owner, courses.Items[0], terms}

	// Publish two resources with files so we can test 1-file and 2-file ZIP failure scenarios.
	r1, _ := f.resourceDraft(f.member)
	sub1 := decode[resourceResult](t, f.member.do("POST", "resources/"+r1.ID+"/submit", rev1, 200))
	f.root.do("POST", decisionPath(sub1.Task), `{"action":"approve","expected_revision":1}`, 200)
	d1 := decode[struct {
		Version struct {
			Files []struct {
				ID string `json:"id"`
			} `json:"files"`
		} `json:"version"`
	}](t, f.member.do("GET", "resources/"+r1.Code, "", 200))
	file1 := d1.Version.Files[0].ID

	r2, _ := f.resourceDraft(f.member)
	sub2 := decode[resourceResult](t, f.member.do("POST", "resources/"+r2.ID+"/submit", rev1, 200))
	f.root.do("POST", decisionPath(sub2.Task), `{"action":"approve","expected_revision":1}`, 200)
	d2 := decode[struct {
		Version struct {
			Files []struct {
				ID string `json:"id"`
			} `json:"files"`
		} `json:"version"`
	}](t, f.member.do("GET", "resources/"+r2.Code, "", 200))
	file2 := d2.Version.Files[0].ID

	// R2-07: ZIP idempotent replay mints a fresh short-lived download ticket every time.
	idemKey := "zip-replay-ticket-key-1"
	cWithKey := f.member
	cWithKey.headers = map[string]string{"Idempotency-Key": idemKey}
	pkg1 := decode[struct {
		ID   string `json:"id"`
		Path string `json:"download_path"`
	}](t, cWithKey.do("POST", "schools/east/resources/packages", fmt.Sprintf(`{"file_ids":[%q]}`, file1), 200))
	time.Sleep(1100 * time.Millisecond)
	pkg1Replay := decode[struct {
		ID   string `json:"id"`
		Path string `json:"download_path"`
	}](t, cWithKey.do("POST", "schools/east/resources/packages", fmt.Sprintf(`{"file_ids":[%q]}`, file1), 200))
	if pkg1.ID != pkg1Replay.ID {
		t.Fatalf("expected idempotent replay same package id, got %q vs %q", pkg1.ID, pkg1Replay.ID)
	}
	if pkg1.Path == pkg1Replay.Path || !strings.Contains(pkg1Replay.Path, "?ticket=") {
		t.Fatalf("expected freshly minted ticket on replay, got first=%q replay=%q", pkg1.Path, pkg1Replay.Path)
	}

	// Helper to invoke ZIP download with a controlled failing ResponseWriter.
	runFailingZIP := func(dlPath string, failAfter int64) {
		req := httptest.NewRequest(http.MethodGet, dlPath, nil)
		for _, ck := range f.member.cookies {
			req.AddCookie(ck)
		}
		fw := &failingResponseWriter{failAfter: failAfter}
		defer func() {
			if rec := recover(); rec != nil && rec != http.ErrAbortHandler {
				t.Fatalf("unexpected panic: %v", rec)
			}
		}()
		api.ServeHTTP(fw, req)
	}

	// Scenario 1: First write failure (0 bytes sent) -> BytesWritten=0, Completed=false.
	hook.outcomes = nil
	runFailingZIP(pkg1Replay.Path, 0)
	if len(hook.outcomes) != 1 || hook.outcomes[0].BytesWritten != 0 || hook.outcomes[0].Completed || hook.outcomes[0].Status != 500 {
		t.Fatalf("scenario 1 (0 bytes): outcomes=%+v", hook.outcomes)
	}

	// Scenario 2: Successful 2-file ZIP download records Completed=true and full BytesWritten for both entries.
	pkg2 := decode[struct {
		ID   string `json:"id"`
		Path string `json:"download_path"`
	}](t, f.member.do("POST", "schools/east/resources/packages", fmt.Sprintf(`{"file_ids":[%q,%q]}`, file1, file2), 200))
	hook.outcomes = nil
	f.member.do("GET", strings.TrimPrefix(pkg2.Path, "/api/v1/"), "", 200)
	if len(hook.outcomes) != 2 || !hook.outcomes[0].Completed || !hook.outcomes[1].Completed || hook.outcomes[0].BytesWritten <= 0 || hook.outcomes[1].BytesWritten <= 0 {
		t.Fatalf("scenario 2 (2-file complete): outcomes=%+v", hook.outcomes)
	}

	// R2-02: Verify non-school-path Protected operations emit authoritative CheckGuardScope calls.
	scopeRec.mu.Lock()
	scopeRec.records = nil
	scopeRec.mu.Unlock()

	f.member.do("GET", "catalog/courses/"+f.course.ShortCode, "", 200)
	post := decode[struct {
		Code string `json:"short_code"`
	}](t, f.member.do("POST", "schools/east/community/posts", `{"zone":"square","channel":"campus","title":"Scope check","body":"Checking guard scope"}`, 200))
	f.member.do("GET", "community/posts/"+post.Code, "", 200)
	f.member.do("PUT", "community/posts/"+post.Code+"/like", "", 200)

	scopeRec.mu.Lock()
	records := append([]GuardInput(nil), scopeRec.records...)
	scopeRec.mu.Unlock()

	wantOps := map[string]bool{
		"getCourseByShortCode": false,
		"getCommunityPost":     false,
		"likeCommunityPost":    false,
	}
	for _, rec := range records {
		if rec.ScopeOnly && rec.School == "east" {
			if _, ok := wantOps[rec.Operation]; ok {
				wantOps[rec.Operation] = true
			}
		}
	}
	for opName, seen := range wantOps {
		if !seen {
			t.Fatalf("expected ScopeOnly guard check with school=east for %s; records=%+v", opName, records)
		}
	}
}
