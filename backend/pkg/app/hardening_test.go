package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/admin"
	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/StuHelper/stuhelper/backend/internal/domains/identity"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
	"github.com/jackc/pgx/v5"
)

func TestClosureBatchIsolation(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	f.member.do("PATCH", "profile/me", `{"expected_revision":1,"username":"deleted_name"}`, 422)
	f.exec(`INSERT INTO identity.users(id,username,display_name,status,closure_effective_at)
 SELECT ('01999999-9999-7000-8000-00000000000'||i)::uuid,'candidate'||i,'Example','closing',now()
 FROM generate_series(1,3) i;
 INSERT INTO identity.users(username,display_name) VALUES ('deleted_01999999999970008000000000000001','Collision');
 INSERT INTO platform.role_bindings(user_id,role_id)
 SELECT u.id,r.id FROM identity.users u,platform.roles r WHERE u.username='candidate2' AND r.is_system;
 INSERT INTO core.review_drafts(author_id,school_id,kind,target_kind,target_id,payload,expires_at)
 SELECT u.id,c.school_id,'course','course',c.id,'{}',now()+interval '1 day'
 FROM identity.users u,core.courses c WHERE u.username='candidate2' LIMIT 1`)
	n, err := f.root.api.FinalizeExpiredClosures(t.Context())
	if err == nil || n != 2 {
		t.Fatal(n, err)
	}
	f.count(2, "SELECT count(*) FROM identity.users WHERE status='disabled' AND username='deleted_'||replace(id::text,'-','')")
	f.count(1, "SELECT count(*) FROM identity.users WHERE username='candidate1' AND status='closing'")
	f.count(0, "SELECT count(*) FROM core.review_drafts")
	f.count(0, "SELECT count(*) FROM platform.role_bindings b JOIN identity.users u ON u.id=b.user_id WHERE u.status='disabled'")
}

func TestDraftReapingAndReplay(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m := f.member
	m.headers = map[string]string{"Idempotency-Key": "create-draft-once"}
	body := fmt.Sprintf(`{"school":"east","kind":"course","target_kind":"course","target_id":%q,"payload":{"body":"draft"}}`, f.course.ID)
	first := decode[reviews.ReviewDraft](t, m.do("POST", draftList, body, 200))
	if decode[reviews.ReviewDraft](t, m.do("POST", draftList, body, 200)).ID != first.ID {
		t.Fatal("duplicate draft")
	}
	m.do("POST", draftList, strings.Replace(body, "draft", "changed", 1), 409)
	f.count(1, "SELECT count(*) FROM core.review_drafts")
	f.exec(`INSERT INTO core.review_drafts(author_id,school_id,kind,target_kind,target_id,payload,expires_at)
 SELECT author_id,school_id,kind,target_kind,target_id,payload,now() FROM core.review_drafts,generate_series(1,201)`)
	if err := reviews.ReapDrafts(t.Context(), m.api.Pool()); err != nil {
		t.Fatal(err)
	}
	f.count(1, "SELECT count(*) FROM core.review_drafts")
	f.count(1, "SELECT count(*) FROM core.review_drafts WHERE id=$1", first.ID)
}

func TestExpiredSignedAuthor(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	r := decode[reviews.Review](t, f.member.do("POST", reviewList, strings.Replace(f.body(), "{", `{"signed":true,`, 1), 200))
	if r.Author == nil {
		t.Fatal("missing active author")
	}
	f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now() WHERE username='member'")
	for _, url := range []string{reviewList, "reviews/" + r.ShortCode} {
		body := f.root.do("GET", url, "", 200).Body.String()
		if !strings.Contains(body, `"author":null`) || !strings.Contains(body, `"signed":true`) {
			t.Fatal(body)
		}
	}
}

// Return the status to the test goroutine without calling Fatal from a worker.
func requestStatus(c client, method, path, body string) <-chan int {
	done := make(chan int, 1)
	go func() {
		r := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
		r.Header.Set("Origin", localOrigin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", rand.Text())
		for _, cookie := range c.cookies {
			r.AddCookie(cookie)
			if cookie.Name == "stuhelper_csrf" {
				r.Header.Set("X-CSRF-Token", cookie.Value)
			}
		}
		w := httptest.NewRecorder()
		c.api.ServeHTTP(w, r)
		done <- w.Code
	}()
	return done
}

// Use actual lock waiters as the barrier. No assumptions about request timing.
func (f reviewFixture) waitBlocked(tx pgx.Tx, n int) {
	t := f.root.t
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		if _, err := tx.Exec(ctx, "SELECT pg_stat_clear_snapshot()"); err != nil {
			t.Fatal(err)
		}
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND cardinality(pg_blocking_pids(pid))>0`).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count >= n {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-tick.C:
		}
	}
}

func TestActiveAdminGuard(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	ctx := t.Context()
	root := f.root
	b := decode[[]identity.BindingView](t, root.do("GET", "admin/bindings", "", 200))[0]
	root.do("POST", "profile/closure", "", 409)
	for _, state := range []string{"closing", "disabled", "active"} {
		f.exec("UPDATE identity.users SET status=$1,closure_effective_at=now() WHERE username='member'", state)
		root.do("POST", "admin/bindings", fmt.Sprintf(`{"username":"member","role_id":%q}`, b.RoleID), 409)
	}
	f.exec("UPDATE identity.users SET closure_effective_at=NULL WHERE username='member'")
	other := root.grant("member", b.RoleID, "")
	f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now()+interval '1 day' WHERE username='member'")
	root.do("DELETE", "admin/bindings/"+b.ID, "", 409)
	root.do("DELETE", "admin/bindings/"+other, "", 204)
	f.exec("UPDATE identity.users SET status='active',closure_effective_at=NULL WHERE username='member'")
	other = root.grant("member", b.RoleID, "")
	var closing, removing <-chan int
	err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT id FROM platform.roles WHERE id=$1 FOR UPDATE", b.RoleID); err != nil {
			return err
		}
		closing = requestStatus(root, "POST", "profile/closure", "")
		removing = requestStatus(f.member, "DELETE", "admin/bindings/"+other, "")
		f.waitBlocked(tx, 2)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	a, bStatus := <-closing, <-removing
	valid := a == 200 && bStatus == 409 || a == 409 && bStatus == 204
	if !valid {
		t.Fatal(a, bStatus)
	}
	f.count(1, "SELECT count(*) FROM platform.role_bindings b JOIN identity.users u ON b.user_id=u.id WHERE u.status='active'")
	f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now() WHERE status='active' AND id IN (SELECT user_id FROM platform.role_bindings)")
	if n, err := root.api.FinalizeExpiredClosures(ctx); err == nil || n != 0 {
		t.Fatal(n, err)
	}
}

func TestRevokeDuringReveal(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	ctx := t.Context()
	r := f.post()
	binding := f.root.grant("member", f.root.createRole("review_reader", revealPermission), "")
	var status <-chan int
	err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT id FROM core.reviews WHERE id=$1 FOR UPDATE", r.ID); err != nil {
			return err
		}
		status = requestStatus(f.member, "POST", reviewAdmin+r.ID+"/author-reveal", `{"reason":"check"}`)
		f.waitBlocked(tx, 1)
		_, err := tx.Exec(ctx, "DELETE FROM platform.role_bindings WHERE id=$1", binding)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := <-status; got != 403 {
		t.Fatal(got)
	}
	f.count(0, "SELECT count(*) FROM platform.audit_logs WHERE action='reviews.author.read'")
}

func TestReviewCampusMigration(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	south := decode[catalog.CoursesPage](t, f.member.do("GET", "schools/east/courses?campus=south", "", 200)).Items[0]
	f.root.grant("member", f.root.createRole("single_auditor", "platform.audit.read"), `,"school":"east","campus":"south","module":"catalog"`)
	f.policy(modePolicy, `"pending"`, 0)
	for _, kind := range []string{"course", "teacher"} {
		body := f.body()
		if kind == "teacher" {
			body = fmt.Sprintf(`{"kind":"mentor","target_kind":"teacher","target_id":%q,"body":"Mentor feedback"}`, f.course.TeacherIDs[0])
		}
		r := decode[reviews.Review](t, f.member.do("POST", reviewList, body, 200))
		for _, task := range f.waiting() {
			if task.TargetID == r.ID {
				f.decision(task.ID, "approve")
			}
		}
		f.root.do("POST", "reviews/"+r.ShortCode+"/actions", `{"action":"report","reason":"issue","category":"spam"}`, 200)
		base := "admin/schools/east/" + kind + "s"
		target := decode[struct {
			ID string `json:"id"`
		}](t, f.root.do("POST", base, `{"name":"Canonical"}`, 200))
		f.root.do("PATCH", base+"/"+r.TargetID, fmt.Sprintf(`{"revision":1,"campus_id":%q}`, *south.CampusID), 200)
		check := func(id, campus string) {
			t.Helper()
			f.count(1, `SELECT count(*) FROM core.reviews r JOIN platform.moderation_tasks t ON t.target_id=r.id
 WHERE r.id=$1 AND r.target_id=$2 AND r.campus_id IS NOT DISTINCT FROM t.campus_id AND t.state='waiting'
 AND coalesce(t.campus_id::text,'')=$3`, r.ID, id, campus)
			f.count(1, "SELECT count(*) FROM platform.moderation_tasks WHERE target_id=$1 AND state='decided' AND campus_id IS NOT DISTINCT FROM nullif($2,'')::uuid", r.ID, r.CampusID)
		}
		check(r.TargetID, *south.CampusID)
		f.root.do("POST", base+"/"+r.TargetID+"/merge", mergeBody(target.ID, 2, 1), 200)
		check(target.ID, "")
		f.count(2, "SELECT count(*) FROM platform.audit_logs WHERE target_id=$1 AND school='east' AND campus='*' AND module='catalog' AND group_id='*' AND before_value IS NOT NULL", r.TargetID)
		page := decode[admin.Page](t, f.member.do("GET", "admin/audit-logs?school=east&campus=south&module=catalog", "", 200))
		for _, item := range page.Items {
			if item.Target == r.TargetID {
				t.Fatal("cross-campus snapshot leaked")
			}
		}
	}
}

type kindHandler struct {
	notesHandler
	module string
	kinds  []string
	kind   string
	calls  *[]string
}

func (h *kindHandler) Module() string {
	if h.module != "" {
		return h.module
	}
	return "notes"
}

func (h *kindHandler) ContentKinds() []string {
	if len(h.kinds) > 0 {
		return h.kinds
	}
	return []string{h.kind}
}

func (h *kindHandler) LockTargets(_ context.Context, _ pgx.Tx, ids []string) error {
	label := h.kind
	if label == "" {
		label = h.Module()
	}
	*h.calls = append(*h.calls, label+":"+strings.Join(ids, ","))
	return nil
}

func TestModerationKindLocks(t *testing.T) {
	t.Parallel()
	var calls []string
	a := appcore.NewAPI(Config{})
	for _, k := range []string{"beta", "alpha"} {
		if err := a.RegisterModeration(&kindHandler{kind: k, calls: &calls}); err != nil {
			t.Fatal(err)
		}
	}
	tasks := []moderation.Task{{ContentKind: "beta", TargetID: "2"}, {ContentKind: "alpha", TargetID: "2"}, {ContentKind: "alpha", TargetID: "1"}, {ContentKind: "alpha", TargetID: "2"}}
	if err := a.LockTargets(t.Context(), nil, tasks); err != nil || !slices.Equal(calls, []string{"alpha:1,2", "beta:2"}) {
		t.Fatal(err, calls)
	}
}

func TestModerationCrossModuleLockOrder(t *testing.T) {
	t.Parallel()
	var calls []string
	a := appcore.NewAPI(Config{})
	// Register in reverse of expected lock order so registration order cannot mask bugs.
	for _, h := range []*kindHandler{
		{module: "reviews", kinds: []string{"review", "review_report"}, calls: &calls},
		{module: "resources", kinds: []string{"resource", "resource_report"}, calls: &calls},
		{module: "groups", kinds: []string{"group_submit", "group_report"}, calls: &calls},
		{module: "community", kinds: []string{"community_post", "community_comment_report"}, calls: &calls},
		{module: "custom", kinds: []string{"aaa_custom"}, calls: &calls},
		{module: "teacher_homepage", kinds: []string{"teacher_homepage_request", "teacher_homepage_complaint"}, calls: &calls},
		{module: "profiles", kinds: []string{"profile_avatar", "profile_nickname"}, calls: &calls},
	} {
		if err := a.RegisterModeration(h); err != nil {
			t.Fatal(err)
		}
	}
	tasks := []moderation.Task{
		{Module: "reviews", ContentKind: "review_report", TargetID: "r2"},
		{Module: "reviews", ContentKind: "review", TargetID: "r1"},
		{Module: "resources", ContentKind: "resource_report", TargetID: "res1"},
		{Module: "groups", ContentKind: "group_report", TargetID: "g1"},
		{Module: "community", ContentKind: "community_post", TargetID: "c2"},
		{Module: "community", ContentKind: "community_comment_report", TargetID: "c1"},
		{Module: "custom", ContentKind: "aaa_custom", TargetID: "a1"},
		{Module: "teacher_homepage", ContentKind: "teacher_homepage_complaint", TargetID: "t2"},
		{Module: "teacher_homepage", ContentKind: "teacher_homepage_request", TargetID: "t1"},
		{Module: "teacher_homepage", ContentKind: "teacher_homepage_complaint", TargetID: "t2"},
		{Module: "profiles", ContentKind: "profile_nickname", TargetID: "u2"},
		{Module: "profiles", ContentKind: "profile_avatar", TargetID: "u1"},
	}
	want := []string{
		"profiles:u1,u2",
		"teacher_homepage:t1,t2",
		"custom:a1",
		"community:c1,c2",
		"groups:g1",
		"resources:res1",
		"reviews:r1,r2",
	}
	if err := a.LockTargets(t.Context(), nil, tasks); err != nil || !slices.Equal(calls, want) {
		t.Fatalf("unexpected lock order: err=%v got=%v want=%v", err, calls, want)
	}
	// Verify rank resolution also holds when direct callers omit task.Module.
	calls = nil
	omittedModule := make([]moderation.Task, len(tasks))
	for i, task := range tasks {
		task.Module = ""
		omittedModule[i] = task
	}
	if err := a.LockTargets(t.Context(), nil, omittedModule); err != nil || !slices.Equal(calls, want) {
		t.Fatalf("unexpected lock order with empty task.Module: err=%v got=%v want=%v", err, calls, want)
	}
}

// Inspect SQL tokens rather than Go comments, documentation or SQL examples
// in comments. Quoted identifiers and whitespace around the dot are valid.
var sqlTrivia = regexp.MustCompile(`(?s)'(?:''|[^'])*'|--[^\n]*|/\*.*?\*/`)
var contentTable = regexp.MustCompile(`(?i)\bcore"?\s*\.\s*"?(reviews|resources|(?:review|resource|community|wiki|visible_wiki)_\w+)\b`)

func moderationTable(sql string) string {
	return contentTable.FindString(sqlTrivia.ReplaceAllString(sql, " "))
}

func TestModerationBoundary(t *testing.T) {
	t.Parallel()
	files := token.NewFileSet()
	var domain []string
	err := filepath.WalkDir("../../internal/domains/moderation", func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type().IsRegular() && strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			domain = append(domain, path)
		}
		return nil
	})
	if err != nil || len(domain) == 0 {
		t.Fatalf("enumerating moderation sources: %v", err)
	}
	for _, name := range append(domain, "../../internal/appcore/moderation.go") {
		file, err := parser.ParseFile(files, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range file.Imports {
			path, err := strconv.Unquote(item.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			for _, domain := range []string{"reviews", "community", "resources", "wiki"} {
				forbidden := "github.com/StuHelper/stuhelper/backend/internal/domains/" + domain
				if path == forbidden || strings.HasPrefix(path, forbidden+"/") {
					t.Errorf("%s imports %s", name, path)
				}
			}
		}
		ast.Inspect(file, func(node ast.Node) bool {
			lit, ok := node.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			sql, err := strconv.Unquote(lit.Value)
			if err != nil {
				t.Fatal(err)
			}
			if table := moderationTable(sql); table != "" {
				t.Errorf("%s references %s", files.Position(lit.Pos()), table)
			}
			return true
		})
	}
	sql, err := os.ReadFile("../../db/queries/moderation.sql")
	if err != nil {
		t.Fatal(err)
	}
	if table := moderationTable(string(sql)); table != "" {
		t.Errorf("moderation.sql references %s", table)
	}
}

func TestModerationSQLReferences(t *testing.T) {
	t.Parallel()
	for sql, want := range map[string]bool{
		"SELECT * FROM core.wiki_pages":                              true,
		`SELECT * FROM "CORE" . "visible_wiki_evidence"`:             true,
		"SELECT 'core.wiki_controls' /* core.visible_wiki_search */": false,
		"-- core.reviews\nSELECT 1 /* core.resources */":             false,
		"SELECT 'core.community_posts'":                              false,
		"SELECT * FROM core.review_drafts":                           true,
		`SELECT * FROM "core" . "resource_versions"`:                 true,
		"SELECT * FROM core.community_post_images":                   true,
		"SELECT * FROM core.reviews_archive":                         false,
		"SELECT * FROM core /* note */ .community_comments":          true,
		`SELECT * FROM "CORE"."reviews"`:                             true,
	} {
		if got := moderationTable(sql) != ""; got != want {
			t.Errorf("%s: got %t", sql, got)
		}
	}
}

func TestPaginationOpenAPI(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	if err := New().ExportOpenAPI(&buf); err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]struct {
			Parameters []struct {
				Name, In string
				Schema   struct{ Maximum float64 }
			}
		}
	}
	if err := json.Unmarshal(buf.Bytes(), &spec); err != nil {
		t.Fatal(err)
	}
	for path, methods := range spec.Paths {
		for method, op := range methods {
			for _, p := range op.Parameters {
				if p.In == "query" && (p.Name == "offset" || p.Name == "limit" && (p.Schema.Maximum <= 0 || p.Schema.Maximum > 100)) {
					t.Errorf("%s %s: invalid pagination parameter %s", method, path, p.Name)
				}
			}
		}
	}
}

func TestModerationSearchTracksEdits(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	r := f.post()
	f.policy(modePolicy, `"pending"`, 0)
	path := "reviews/" + r.ShortCode
	f.policy("edit_window_minutes", "0", 0)
	f.member.do("POST", path+"/actions", `{"action":"append","body":"held append"}`, 200)
	f.policy("edit_window_minutes", "30", 1)
	matches := func(q string) int {
		return len(decode[appcore.TaskPage](t, f.root.do("GET", taskList+"?state=waiting&q="+q, "", 200)).Items)
	}
	if matches("synthetic") != 1 || matches(r.ShortCode) != 1 {
		t.Fatal("missing search text")
	}
	f.member.do("PATCH", path, `{"expected_revision":1,"body":"NewBody","title":"NewTitle"}`, 200)
	if matches("synthetic") != 0 || matches("newbody") != 2 || matches("newtitle") != 2 {
		t.Fatal("stale search text")
	}
}
func (h *kindHandler) KindSpecs() []ModerationKindSpec {
	kinds := h.ContentKinds()
	specs := make([]ModerationKindSpec, 0, len(kinds))
	for _, k := range kinds {
		specs = append(specs, ModerationKindSpec{Kind: k, Module: h.Module(), Actions: []string{"approve"}})
	}
	return specs
}

func TestViolationCategoryExports(t *testing.T) {
	t.Parallel()
	var spec struct {
		Components struct {
			Schemas map[string]struct{ Enum []string }
		}
	}
	var doc, keys bytes.Buffer
	builder := New()
	if err := builder.ExportOpenAPI(&doc); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(doc.Bytes(), &spec); err != nil {
		t.Fatal(err)
	}
	codes := spec.Components.Schemas["ViolationCategory"].Enum
	if len(codes) != 24 || !slices.Equal(codes, moderation.ViolationCategories) {
		t.Fatal(codes)
	}
	if err := builder.ExportI18nKeys(&keys); err != nil {
		t.Fatal(err)
	}
	var dynamic map[string][]string
	if err := json.Unmarshal(keys.Bytes(), &dynamic); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, code := range codes {
		if code == "" || seen[code] || moderation.CategoryCode(code) != code ||
			!slices.Contains(dynamic["moderation"], "page.moderation.categories."+code) ||
			!slices.Contains(dynamic["violation"], "violation.categories."+code+".name") ||
			!slices.Contains(dynamic["violation"], "violation.categories."+code+".hint") {
			t.Fatal(code)
		}
		seen[code] = true
	}
}
