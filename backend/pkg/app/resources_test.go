package app

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/StuHelper/stuhelper/backend/internal/domains/media"
)

type resourceResult struct {
	ID, State string
	Code      string `json:"short_code"`
	Task      string `json:"task_id"`
	Revision  int
}

func TestResourceFlow(t *testing.T) {
	f := reviewClients(t)
	m, root := f.member, f.root
	const path = "schools/east/resources"
	root.do("GET", "admin/storage/status", "", 200)
	cat := decode[resourceResult](t, root.do("POST", "admin/schools/east/resource-categories", `{"slug":"papers","names":{"zh-CN":"Papers"},"status":"active"}`, 200))
	dir := decode[resourceResult](t, root.do("POST", "admin/schools/east/resource-directories", fmt.Sprintf(`{"course_id":%q,"names":{"zh-CN":"June"},"status":"active"}`, f.course.ID), 200))
	m.do("GET", path+"/meta", "", 200)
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
	interrupted := m
	interrupted.headers = map[string]string{"Upload-Offset": "3", "Content-Type": "application/octet-stream"}
	interrupted.doReader("PATCH", "media/uploads/"+u.ID+"/content", io.MultiReader(strings.NewReader("xx"), iotest.ErrReader(io.ErrUnexpectedEOF)), 500)
	if got := decode[media.Upload](t, m.do("GET", "media/uploads/"+u.ID, "", 200)); got.State != "open" || got.Uploaded != 3 {
		t.Fatal(got)
	}
	if data, err := os.ReadFile(filepath.Join(os.Getenv("STUHELPER_STORAGE_ROOT"), "staging", u.ID)); err != nil || string(data) != "abc" {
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
	body := fmt.Sprintf(`{"title":"Integral calculus","tags":["Trigonometry"],"origin_kind":"original","category_id":%q,"directory_id":%q,"course_id":%q,"media_asset_ids":[%q]}`, cat.ID, dir.ID, f.course.ID, u.Asset)
	m.do("POST", path, strings.Replace(body, u.Asset, v.Asset, 1), 404)
	if bad := decode[struct{ Code string }](t, m.do("POST", path, strings.Replace(body, u.Asset, "malformed", 1), 422)); bad.Code != "invalid" {
		t.Fatal(bad)
	}
	m.do("POST", path+"/packages", `{"file_ids":["malformed"]}`, 422)
	r := decode[resourceResult](t, m.do("POST", path, body, 200))
	checkPrivateDraft := func(first bool) {
		t.Helper()
		mine := decode[[]struct {
			Version struct {
				ID, State string
				Files     []resourceResult
			}
			History []resourceResult
		}](t, m.do("GET", "me/resources?short_code="+r.Code, "", 200))
		if len(mine) != 1 || mine[0].Version.State != "draft" || len(mine[0].History) == 0 || mine[0].History[0].State != "draft" || len(mine[0].Version.Files) != 1 {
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
		root.do("GET", "admin/resources/versions/"+draft.ID+"/files/"+draft.Files[0].ID+"/preview", "", 404)
	}
	checkPrivateDraft(true)
	m.do("GET", "resources/"+r.Code, "", 404)
	r = decode[resourceResult](t, m.do("POST", "resources/"+r.ID+"/submit", `{"expected_revision":1}`, 200))
	detail := decode[ModerationTaskDetail](t, root.do("GET", "admin/moderation/tasks/"+r.Task, "", 200))
	if len(detail.Preview.Attachments) != 1 {
		t.Fatal(detail)
	}
	root.do("GET", strings.TrimPrefix(detail.Preview.Attachments[0].URL, "/api/v1/"), "", 200)
	root.do("POST", decisionPath(r.Task), `{"action":"approve","expected_revision":1}`, 200)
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
	root.do("POST", "admin/resources/"+r.ID+"/moderate", `{"expected_revision":4,"action":"hide"}`, 200)
	checkPrivateDraft(false)
	root.do("POST", "admin/resources/"+r.ID+"/moderate", `{"expected_revision":5,"action":"restore"}`, 200)
	checkPrivateDraft(false)
	pending := decode[resourceResult](t, m.do("POST", "resources/"+r.ID+"/submit", `{"expected_revision":6}`, 200))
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
}

type ModerationTaskDetail struct {
	Preview ModerationPreview `json:"preview"`
}

func TestResourceScopeAndClosure(t *testing.T) {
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
	draft := fmt.Sprintf(`{"title":"Draft","origin_kind":"original","category_id":%q,"course_id":%q,"media_asset_ids":[%q],"attributes":{"year":2026}}`, category, f.course.ID, u.Asset)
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
	if n, err := FinalizeExpiredClosures(t.Context(), root.api.Pool()); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	f.count(0, "SELECT count(*) FROM core.media_uploads WHERE state='open' OR (state='aborted' AND NOT cleaned)")
	if _, err := os.Stat(filepath.Join(os.Getenv("STUHELPER_STORAGE_ROOT"), "staging", partial.ID)); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	f.count(1, "SELECT count(*) FROM core.media_blobs WHERE sha256=$1 AND ref_count=1", u.SHA)
}

func TestResourceCourseOptions(t *testing.T) {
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
}
