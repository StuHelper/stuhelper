package app

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/StuHelper/stuhelper/backend/internal/domains/community"
	"github.com/StuHelper/stuhelper/backend/internal/domains/favorites"
	"github.com/StuHelper/stuhelper/backend/internal/domains/media"
	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const posts = "schools/east/community/posts"
const square = `{"zone":"square","channel":"campus","title":"Stargazing","body":"Bring a telescope"`
const rev1 = `{"expected_revision":1}`

func TestReviewReplyPage(t *testing.T) {
	f := reviewClients(t)
	r := f.post()
	root := "reviews/" + r.ShortCode
	url := root + "/replies"
	var ids []string
	for i := range 23 {
		parent := r.ID
		if i >= 21 {
			parent = ids[i-1]
		}
		reply := decode[reviews.Review](t, f.member.do("POST", url, fmt.Sprintf(`{"parent_id":%q,"body":"response %d"}`, parent, i), 200))
		ids = append(ids, reply.ID)
	}
	d := decode[reviews.ReviewDetail](t, f.member.do("GET", root, "", 200))
	if len(d.Replies) != 20 || d.RepliesNextCursor == "" {
		t.Fatal(len(d.Replies), d.RepliesNextCursor)
	}
	for i, r := range d.Replies {
		if r.ID != ids[i] {
			t.Fatal(i, r.ID)
		}
	}
	m := f.member
	var err error
	m.api, err = New(extraGuard{"guard-test"}).Build(m.api.Config(), m.api.Pool())
	if err != nil {
		t.Fatal(err)
	}
	m.headers = map[string]string{"X-Second-Guard": "block"}
	m.do("GET", root, "", 429)
	page := decode[reviews.ReviewReplyPage](t, m.do("GET", url+"?focus_id="+ids[22], "", 200))
	if page.NextCursor != d.RepliesNextCursor || len(page.FocusedChain) != 3 || page.FocusedChain[0].ID != ids[20] || page.FocusedChain[2].ID != ids[22] {
		t.Fatal(page.FocusedChain)
	}
	next := url + "?cursor=" + d.RepliesNextCursor
	last := decode[reviews.ReviewReplyPage](t, m.do("GET", next, "", 200))
	if len(last.Items) != 3 || last.Items[0].ID != ids[20] || last.NextCursor != "" {
		t.Fatal(last)
	}
	m.do("GET", next+"&limit=21", "", 422)
	f.root.do("GET", next, "", 422)
	f.exec("UPDATE core.reviews SET state='hidden' WHERE id=$1", ids[21])
	m.do("GET", url+"?focus_id="+ids[22], "", 404)
	f.exec("UPDATE core.reviews SET state='hidden' WHERE id=$1", ids[22])
	m.do("GET", url+"?focus_id="+ids[22], "", 404)
}

func TestCommunityModerationAndPrivacy(t *testing.T) {
	f := reviewClients(t)
	m, root := f.member, f.root
	p := decode[community.CommunityReceipt](t, m.do("POST", posts, `{"zone":"mutual_aid","channel":"errand","anonymous":true,"title":"Pickup","body":"Book","mutual_aid":{"contact_hint":"private"}}`, 200))
	url := "community/posts/" + p.Code
	manage := "admin/community/posts/" + p.ID
	got := decode[community.CommunityPost](t, root.do("GET", url, "", 200))
	if got.Author != nil || got.Label == "" || got.Aid == nil || got.Aid.ContactHint != "private" || got.Aid.Status != "open" {
		t.Fatal(got)
	}
	c := decode[community.CommunityReceipt](t, m.do("POST", url+"/comments", `{"body":"reply","anonymous":true}`, 200))
	m.do("POST", url+"/comments", fmt.Sprintf(`{"body":"second","parent_id":%q}`, c.ID), 200)
	rows := decode[community.CommunityPage[community.CommunityComment]](t, root.do("GET", url+"/comments", "", 200)).Items
	if len(rows) != 2 || !rows[0].OP || rows[0].Author != nil || rows[0].Label == got.Label || rows[1].OP || rows[1].Author == nil {
		t.Fatal(rows)
	}
	m.do("POST", manage+"/author-reveal", `{}`, 403)
	if who := decode[community.CommunityIdentity](t, root.do("POST", manage+"/author-reveal", `{}`, 200)); who.Username != "member" {
		t.Fatal(who)
	}
	f.count(1, "SELECT count(*) FROM platform.audit_logs WHERE action='community.author.read' AND target_id=$1", p.ID)
	root.do("PUT", "admin/policies/community.default_moderation_mode", `{"school":"east","value":"pending","expected_revision":0}`, 200)
	meta := decode[community.CommunityMeta](t, m.do("GET", "schools/east/community/meta", "", 200))
	if !meta.Enabled || !meta.Anonymous || meta.Mode != "pending" {
		t.Fatal(meta)
	}
	status := decode[community.CommunityReceipt](t, m.do("PATCH", url+"/mutual-aid-status", `{"expected_revision":1,"status":"in_progress"}`, 200))
	if status.State != "published" || status.Revision != 2 {
		t.Fatal(status)
	}
	f.count(0, "SELECT count(*) FROM platform.moderation_tasks WHERE target_id=$1", p.ID)
	pending := decode[community.CommunityReceipt](t, m.do("PATCH", url, `{"expected_revision":2,"body":"Changed"}`, 200))
	if pending.State != "pending" || pending.Task == "" {
		t.Fatal(pending)
	}
	root.do("GET", url, "", 404)
	if x := root.do("GET", manage, "", 200).Body.String(); !strings.Contains(x, `"contact_hint":"private"`) {
		t.Fatal(x)
	}
	task := decode[ModerationTaskDetail](t, root.do("GET", taskList+"/"+pending.Task, "", 200))
	if len(task.Preview.Fields) != 1 || task.Preview.Fields[0].Key != "contact_hint" || task.Preview.Fields[0].Value != "private" {
		t.Fatal(task.Preview.Fields)
	}
	if task.Preview.AuthorRevealPermission != "community.author.read" || task.Preview.AuthorRevealPath != "/api/v1/"+manage+"/author-reveal" {
		t.Fatal(task)
	}
	root.do("POST", decisionPath(pending.Task), `{"action":"approve","expected_revision":1}`, 200)
	root.headers = map[string]string{"Idempotency-Key": "moderate-lock-once"}
	for range 2 {
		root.do("POST", manage+"/moderate", `{"action":"lock","expected_revision":4}`, 200)
	}
	m.do("PATCH", url, `{"expected_revision":5,"title":"No"}`, 403)
	m.do("POST", url+"/comments", `{"body":"No"}`, 403)
	root.headers = nil
	f.count(1, "SELECT count(*) FROM platform.audit_logs WHERE action='community.moderate' AND target_id=$1", p.ID)
	root.do("POST", "admin/community/comments/"+c.ID+"/moderate", `{"expected_revision":1,"action":"hide"}`, 200)
	f.count(1, "SELECT count(*) FROM core.community_posts WHERE id=$1 AND comment_count=1", p.ID)
	mine := "me/posts/" + p.Code + "/moderated-comments"
	own := m.do("GET", mine, "", 200)
	if !strings.Contains(own.Header().Get("Cache-Control"), "no-store") || !strings.Contains(own.Body.String(), c.ID) ||
		strings.Contains(root.do("GET", mine, "", 200).Body.String(), c.ID) || strings.Contains(m.do("GET", url+"/comments", "", 200).Body.String(), `"id":"`+c.ID+`"`) {
		t.Fatal("moderated comment visibility")
	}
	root.do("POST", "admin/community/comments/"+c.ID+"/author-reveal", `{}`, 200)
	f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now() WHERE username='member'")
	if body := root.do("GET", url+"/comments", "", 200).Body.String(); !strings.Contains(body, `"author":null`) || strings.Contains(body, "Demo member") {
		t.Fatal(body)
	}
}

func TestCommunityContactVisibility(t *testing.T) {
	f := reviewClients(t)
	m, other := f.member, f.root
	p := decode[community.CommunityReceipt](t, m.do("POST", posts, `{"zone":"mutual_aid","channel":"errand","title":"Pickup","body":"Book","mutual_aid":{"contact_hint":"desk"}}`, 200))
	url := "community/posts/" + p.Code
	type aidPost struct {
		ID  string            `json:"id"`
		Aid map[string]string `json:"mutual_aid"`
	}
	check := func(c client, path, status, contact string) {
		t.Helper()
		response := c.do("GET", path, "", 200)
		if path == url && (response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("ETag") != "") {
			t.Errorf("cacheable detail: %v", response.Header())
		}
		result := decode[struct {
			aidPost
			Items []aidPost `json:"items"`
		}](t, response)
		post := result.aidPost
		for _, item := range result.Items {
			if item.ID == p.ID {
				post = item
				break
			}
		}
		hint, present := post.Aid["contact_hint"]
		if post.ID != p.ID || post.Aid["status"] != status || present != (contact != "") || hint != contact {
			t.Fatal(path, status, post)
		}
	}
	for _, status := range []string{"open", "in_progress", "completed", "closed"} {
		if status != "open" {
			p = decode[community.CommunityReceipt](t, m.do("PATCH", url+"/mutual-aid-status", fmt.Sprintf(`{"expected_revision":%d,"status":%q}`, p.Revision, status), 200))
		}
		public := ""
		if status == "open" || status == "in_progress" {
			public = "desk"
		}
		check(other, posts, status, "")
		check(other, url, status, public)
		check(m, posts, status, "desk")
		check(m, "me/posts", status, "desk")
		check(m, url, status, "desk")
		check(other, "admin/community/posts?school=east", status, "desk")
		check(other, "admin/community/posts/"+p.ID, status, "desk")
		if status == "open" {
			// The hourly closure job has not withdrawn the post yet.
			f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now() WHERE username='member'")
			check(other, url, status, "")
			check(other, "admin/community/posts/"+p.ID, status, "desk")
			f.exec("UPDATE identity.users SET status='active',closure_effective_at=NULL WHERE username='member'")
		}
	}
	guarded := other
	var err error
	guarded.api, err = New(extraGuard{"guard-test"}).Build(other.api.Config(), other.api.Pool())
	if err != nil {
		t.Fatal(err)
	}
	guarded.headers = map[string]string{"X-Second-Guard": "block"}
	guarded.do("GET", url, "", 429)
	other.do("PUT", "admin/policies/community.default_moderation_mode", `{"school":"east","value":"pending","expected_revision":0}`, 200)
	p = decode[community.CommunityReceipt](t, m.do("PATCH", url, fmt.Sprintf(`{"expected_revision":%d,"body":"Changed"}`, p.Revision), 200))
	check(m, "me/posts", "closed", "desk")
	m.do("PATCH", url, fmt.Sprintf(`{"expected_revision":%d,"mutual_aid":{"contact_hint":"updated"}}`, p.Revision), 200)
	check(m, "me/posts", "closed", "updated")
	check(other, "admin/community/posts?school=east", "closed", "updated")
	other.do("GET", url, "", 404)
}

func TestCommunityRevokeDuringReveal(t *testing.T) {
	f := reviewClients(t)
	p := decode[community.CommunityReceipt](t, f.root.do("POST", posts, square+`,"anonymous":true}`, 200))
	binding := f.root.grant("member", f.root.createRole("author_reader", "community.author.read"), `,"school":"east","module":"community"`)
	ctx := t.Context()
	path := "admin/community/posts/" + p.ID + "/author-reveal"
	f.member.do("POST", path, `{}`, 422)
	f.member.do("POST", path, `{"reason":"granted"}`, 200)
	var status <-chan int
	err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT id FROM core.community_posts WHERE id=$1 FOR UPDATE", p.ID); err != nil {
			return err
		}
		status = requestStatus(f.member, "POST", path, `{"reason":"revoked"}`)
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
	f.count(1, "SELECT count(*) FROM platform.audit_logs WHERE action='community.author.read'")
}

func TestHybridSearchIndexes(t *testing.T) {
	f := reviewClients(t)
	// With empty tables the browse indexes win on cost even for selective searches.
	f.exec(`INSERT INTO core.community_posts(short_code,school_id,author_id,state,zone,channel,title,body)
 SELECT (9000000000+i)::text,s.id,u.id,'published','square','campus','Campus','News'
 FROM generate_series(1,512) i,core.schools s,identity.users u WHERE s.slug='east' AND u.username='member';
 INSERT INTO core.resources(short_code,school_id,course_id,uploader_id,category_id,title,origin_kind,state)
 SELECT (9000000000+i)::text,c.school_id,c.id,u.id,k.id,'Notes','original','published'
 FROM generate_series(1,512) i,core.courses c,identity.users u,core.resource_categories k
 WHERE c.course_code='MATH101' AND u.username='member' AND k.school_id=c.school_id AND k.slug='slides';
 WITH v AS (INSERT INTO core.resource_versions(resource_id,version_no,state,category_id,title,origin_kind)
 SELECT id,1,state,category_id,title,origin_kind FROM core.resources WHERE title='Notes' RETURNING id,resource_id)
 UPDATE core.resources r SET active_version_id=v.id FROM v WHERE r.id=v.resource_id`)
	f.exec("VACUUM ANALYZE core.community_posts, core.resources")
	m := f.member
	ctx := t.Context()
	// Prepared statements are session-local. Inspect the actual list requests on one connection.
	cfg := m.api.Pool().Config()
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	m.api, err = New().Build(m.api.Config(), pool)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, table string
		indexes     []string
	}{
		{posts, "community_posts p", []string{"community_posts_tokens", "community_posts_trgm", "community_posts_fts"}},
		{"schools/east/resources", "resources r", []string{"resources_search", "resources_trgm", "resources_tsv"}},
	} {
		m.do("GET", tc.path+"?q=%20%20%20", "", 200)
		const prepared = `SELECT name, cardinality(parameter_types) FROM pg_prepared_statements
 WHERE strpos(statement, $1)>0 AND strpos(statement,'core.search_tokens(')>0`
		from := "FROM core." + tc.table + " "
		var name string
		var n int
		if err := pool.QueryRow(ctx, prepared, from).Scan(&name, &n); err != pgx.ErrNoRows {
			t.Fatalf("%s: whitespace prepared search %q: %v", tc.table, name, err)
		}
		m.do("GET", tc.path+"?q=Stargazng", "", 200)
		err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
			// EXPLAIN EXECUTE must plan without specializing on the argument values.
			if _, err := tx.Exec(ctx, "SET LOCAL plan_cache_mode = force_generic_plan"); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, prepared, from).Scan(&name, &n); err != nil {
				return err
			}
			query := fmt.Sprintf("EXPLAIN (FORMAT JSON, COSTS OFF) EXECUTE %s(%s'Stargazng')",
				pgx.Identifier{name}.Sanitize(), strings.Repeat("NULL,", n-1))
			var plan string
			if err := tx.QueryRow(ctx, query).Scan(&plan); err != nil {
				return err
			}
			for _, index := range tc.indexes {
				if !strings.Contains(plan, `"`+index+`"`) {
					return fmt.Errorf("missing %s in %s", index, plan)
				}
			}
			t.Log(tc.table, tc.indexes)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func checkHybridSearch(t *testing.T, m client, path, code string) {
	t.Helper()
	type result struct {
		Items []struct {
			Code string `json:"short_code"`
		} `json:"items"`
		Next string `json:"next_cursor"`
	}
	for _, q := range []string{"观星 望远镜", "高数 习题", "观星 ", " 观星\t 望远镜 "} {
		page := decode[result](t, m.do("GET", path+"?q="+url.QueryEscape(q), "", 200))
		if len(page.Items) != 1 || page.Items[0].Code != code {
			t.Errorf("%s q=%q: got %v, want only %s", path, q, page.Items, code)
		}
	}
	first := decode[result](t, m.do("GET", path+"?limit=1", "", 200))
	if first.Next == "" {
		t.Fatal("expected another page", path)
	}
	for _, q := range []string{"%20", "%20%20%20"} {
		page := decode[result](t, m.do("GET", path+"?q="+q+"&limit=1", "", 200))
		if !slices.Equal(page.Items, first.Items) || page.Next != first.Next {
			t.Errorf("%s q=%s: whitespace changed the first page or cursor", path, q)
		}
	}
}

func TestCommunitySearch(t *testing.T) {
	m := reviewClients(t).member
	m.do("POST", posts, square+"}", 200)
	p := decode[community.CommunityReceipt](t, m.do("POST", posts, `{"zone":"square","channel":"campus","title":"校园观星活动与高数复习","body":"借用望远镜并整理习题集"}`, 200))
	checkHybridSearch(t, m, posts, p.Code)
}

func TestCommunityLinkedSearch(t *testing.T) {
	f := reviewClients(t)
	m := f.member
	asset := communityImage(t, m, png, 200)
	body := fmt.Sprintf(`{"zone":"square","channel":"course","title":"Stargazing","body":"Bring a telescope","campus_id":%q,"linked_kind":"course","linked_id":%q`, *f.course.CampusID, f.course.ID)
	p := decode[community.CommunityReceipt](t, m.do("POST", posts, body+fmt.Sprintf(`,"tags":["sky"],"media_asset_ids":[%q]}`, asset), 200))
	url := "community/posts/" + p.Code
	if got := decode[community.CommunityPost](t, m.do("GET", url, "", 200)); got.LinkedCode != f.course.ShortCode || got.LinkedTitle != f.course.Name {
		t.Fatal(got)
	}
	public := []string{"search?kind=post&q=Stargazing", "schools/east/search?kind=post&q=Stargazing", posts}
	mine := []string{"me/posts"}
	for _, filter := range []string{"q=Stargazing", "q=Stargazng", "q=telescope+stargazing", "zone=square", "channel=course", "campus=main"} {
		public = append(public, posts+"?"+filter)
		mine = append(mine, "me/posts?"+filter)
	}
	var linked []string
	for _, filter := range []string{"linked_kind=course", "linked_id=" + f.course.ID, "linked_kind=course&linked_id=" + f.course.ID} {
		linked = append(linked, posts+"?"+filter)
		mine = append(mine, "me/posts?"+filter)
	}
	checkPublic := func(paths []string, want bool) {
		t.Helper()
		for _, path := range paths {
			for _, viewer := range []client{f.root, m} {
				if result := viewer.do("GET", path, "", 200).Body.String(); strings.Contains(result, p.Code) != want {
					t.Errorf("%s: want visible=%t, got %s", path, want, result)
				}
			}
		}
	}
	checkPublic(public, true)
	checkPublic(linked, true)
	second := decode[community.CommunityReceipt](t, m.do("POST", posts, body+"}", 200))
	f.exec("UPDATE core.courses SET status='inactive' WHERE id=$1", f.course.ID)
	checkPublic(public, false)
	checkPublic(linked, false)
	stub := decode[map[string]any](t, f.root.do("GET", url, "", 200))
	if len(stub) != 3 || stub["id"] != p.ID || stub["short_code"] != p.Code || stub["unavailable_reason"] != "linked_target_unavailable" {
		t.Fatal(stub)
	}
	checkFull := func(post community.CommunityPost) {
		t.Helper()
		if post.ID != p.ID || post.Title != "Stargazing" || post.Body != "Bring a telescope" ||
			post.State != "published" || post.Revision != p.Revision || post.Unavailable != "linked_target_unavailable" ||
			post.LinkedTitle != f.course.Name || !slices.Equal(post.Tags, []string{"sky"}) ||
			len(post.Images) != 1 || post.Images[0].ID != asset {
			t.Fatal(post)
		}
	}
	checkFull(decode[community.CommunityPost](t, m.do("GET", url, "", 200)))
	checkFull(decode[community.CommunityPost](t, f.root.do("GET", "admin/community/posts/"+p.ID, "", 200)))
	for _, path := range append(mine, "admin/community/posts?school=east&linked_id="+f.course.ID) {
		c := m
		if strings.HasPrefix(path, "admin/") {
			c = f.root
		}
		r := c.do("GET", path, "", 200)
		if !strings.Contains(r.Header().Get("Cache-Control"), "no-store") {
			t.Fatal(path, r.Header())
		}
		items := decode[community.CommunityPage[community.CommunityPost]](t, r).Items
		i := slices.IndexFunc(items, func(item community.CommunityPost) bool { return item.ID == p.ID })
		if i < 0 {
			t.Fatal(path, items)
		}
		checkFull(items[i])
	}
	image := url + "/images/" + asset
	f.root.do("GET", image, "", 404)
	m.do("GET", image, "", 200)
	m.do("POST", url+"/comments", `{"body":"blocked"}`, 404)
	m.do("PUT", url+"/like", "", 404)
	m.do("DELETE", "community/posts/"+second.Code, rev1, 200)
	m.do("PATCH", url, fmt.Sprintf(`{"expected_revision":%d,"linked_kind":""}`, p.Revision), 200)
	checkPublic(public, true)
	checkPublic(linked, false)
	f.root.do("GET", image, "", 200)
	if got := decode[community.CommunityPost](t, f.root.do("GET", url, "", 200)); got.Title != "Stargazing" || got.Unavailable != "" || got.LinkedID != "" || got.LinkedTitle != "" {
		t.Fatal(got)
	}
}

func TestCommunityModerationReason(t *testing.T) {
	f := reviewClients(t)
	f.root.grant("member", f.root.createRole("community_operator", "community.moderate"), `,"school":"east","module":"community"`)
	p := decode[community.CommunityReceipt](t, f.root.do("POST", posts, square+"}", 200))
	c := decode[community.CommunityReceipt](t, f.root.do("POST", "community/posts/"+p.Code+"/comments", `{"body":"reply"}`, 200))
	for _, target := range []string{"comments/" + c.ID, "posts/" + p.ID} {
		path := "admin/community/" + target + "/moderate"
		for _, reason := range []string{"", `,"reason":""`, `,"reason":" \t "`} {
			f.member.do("POST", path, `{"action":"hide","expected_revision":1`+reason+"}", 422)
		}
		f.root.do("POST", path, `{"action":"hide","expected_revision":1}`, 200)
		f.member.do("POST", path, `{"action":"restore","expected_revision":2,"reason":"  reviewed  "}`, 200)
	}
	f.count(2, "SELECT count(*) FROM platform.audit_logs WHERE action='community.moderate' AND reason='reviewed'")
}

func TestCommunityTags(t *testing.T) {
	f := reviewClients(t)
	m := f.member
	limit := strings.Repeat("星", 64)
	for _, tags := range []string{`[""]`, `[" \t "]`, `["sky"," sky "]`, fmt.Sprintf(`["%s星"]`, limit)} {
		m.do("POST", posts, square+`,"tags":`+tags+"}", 422)
	}
	p := decode[community.CommunityReceipt](t, m.do("POST", posts, square+fmt.Sprintf(`,"tags":[" sky "," %s "]}`, limit), 200))
	url := "community/posts/" + p.Code
	m.do("PATCH", url, `{"expected_revision":1,"tags":["  "]}`, 422)
	if got := decode[community.CommunityPost](t, m.do("GET", url, "", 200)); !slices.Equal(got.Tags, []string{"sky", limit}) {
		t.Fatal(got.Tags)
	}
}

func TestCommunityInactiveSchool(t *testing.T) {
	f := reviewClients(t)
	m := f.member
	p := decode[community.CommunityReceipt](t, m.do("POST", posts, `{"zone":"mutual_aid","channel":"errand","title":"Pickup","body":"Book"}`, 200))
	url := "community/posts/" + p.Code
	c := decode[community.CommunityReceipt](t, m.do("POST", url+"/comments", `{"body":"reply"}`, 200))
	f.exec("UPDATE core.schools SET status='inactive' WHERE slug='east'")
	m.do("PATCH", url, `{"expected_revision":1,"title":"Edited"}`, 404)
	m.do("PATCH", url+"/mutual-aid-status", `{"expected_revision":1,"status":"completed"}`, 404)
	m.do("DELETE", "community/comments/"+c.ID, rev1, 200)
	m.do("DELETE", url, rev1, 200)
}

func TestCommunityMixedBatchLockOrder(t *testing.T) {
	f := reviewClients(t)
	ctx := t.Context()
	parent := decode[community.CommunityReceipt](t, f.member.do("POST", posts, square+"}", 200))
	post := decode[community.CommunityReceipt](t, f.member.do("POST", posts, square+"}", 200))
	if parent.ID > post.ID {
		parent, post = post, parent
	}
	comment := decode[community.CommunityReceipt](t, f.member.do("POST", "community/posts/"+parent.Code+"/comments", `{"body":"reply"}`, 200))
	report := func(path string) string {
		return decode[community.CommunityReceipt](t, f.root.do("POST", path+"/requests", `{"kind":"report","reason":"review"}`, 200)).Task
	}
	batch := fmt.Sprintf(`{"items":[{"id":%q,"expected_revision":1},{"id":%q,"expected_revision":1}],"action":"approve"}`,
		report("community/posts/"+post.Code), report("community/comments/"+comment.ID))
	var status <-chan int
	err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
		// Block the second post. The first (comment parent) must be locked, but the comment must still be free.
		if _, err := tx.Exec(ctx, "SELECT id FROM core.community_posts WHERE id=$1 FOR UPDATE", post.ID); err != nil {
			return err
		}
		status = requestStatus(f.root, "POST", taskList+"/batch", batch)
		f.waitBlocked(tx, 1)
		tag, err := tx.Exec(ctx, "SELECT id FROM core.community_posts WHERE id=$1 FOR UPDATE SKIP LOCKED", parent.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 0 {
			t.Error("comment parent not locked in ascending post order")
		}
		_, err = tx.Exec(ctx, "SELECT id FROM core.community_comments WHERE id=$1 FOR UPDATE NOWAIT", comment.ID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := <-status; got != 200 {
		t.Fatal(got)
	}
	f.count(1, "SELECT count(*) FROM core.community_posts WHERE id=$1 AND state='hidden'", post.ID)
	f.count(1, "SELECT count(*) FROM core.community_comments WHERE id=$1 AND state='hidden'", comment.ID)
	f.count(1, "SELECT count(*) FROM core.community_posts WHERE id=$1 AND comment_count=0", parent.ID)
}

func TestFavoritesVisibilityFoldersAndBatch(t *testing.T) {
	f := reviewClients(t)
	m, root := f.member, f.root
	folders := decode[favorites.FavoriteFolders](t, m.do("GET", "favorites/folders", "", 200)).Items
	if len(folders) != 1 || !folders[0].Default {
		t.Fatal(folders)
	}
	m.do("DELETE", "favorites/folders/"+folders[0].ID, "", 403)
	folder := decode[favorites.FavoriteFolder](t, m.do("POST", "favorites/folders", `{"name":"Cafe\u0301"}`, 200))
	if folder.Name != "Café" {
		t.Fatal(folder)
	}
	m.do("POST", "favorites/folders", `{"name":"Café"}`, 409)
	m.do("POST", "favorites/folders", `{"name":"123456789012345678901"}`, 422)
	m.do("PATCH", "favorites/folders/"+folder.ID, `{"name":"Stars","expected_revision":1}`, 200)
	p := decode[community.CommunityReceipt](t, m.do("POST", posts, square+"}", 200))
	bookmark := fmt.Sprintf(`{"target_kind":"post","target_id":%q,"folder_id":%q}`, p.ID, folder.ID)
	item := decode[favorites.FavoriteItem](t, m.do("POST", "favorites/targets/set", bookmark, 200))
	if !item.Available || item.Title != "Stargazing" || item.Folder != folder.ID {
		t.Fatal(item)
	}
	course := favorite(t, m, "course", f.course.ID)
	q := "favorites/items?kind=post&target_ids=" + p.ID + "," + course.Target
	list := decode[favorites.FavoritePage](t, m.do("GET", q, "", 200))
	if len(list.Items) != 1 || list.Items[0].ID != item.ID || !list.Items[0].Available {
		t.Fatal(list)
	}
	for _, sort := range []string{"name", "newest"} {
		url := "favorites/items?limit=1&sort=" + sort
		first := decode[favorites.FavoritePage](t, m.do("GET", url, "", 200))
		if len(first.Items) != 1 || first.Next == "" {
			t.Fatal(first)
		}
		last := decode[favorites.FavoritePage](t, m.do("GET", url+"&cursor="+first.Next, "", 200))
		if len(last.Items) != 1 || last.Items[0].ID == first.Items[0].ID || last.Next != "" {
			t.Fatal(last)
		}
		root.do("GET", url+"&cursor="+first.Next, "", 422)
	}
	m.do("POST", "favorites/items/batch-move", fmt.Sprintf(`{"item_ids":[%q,%q],"folder_id":%q}`, item.ID, course.ID, folder.ID), 200)
	m.do("DELETE", "favorites/folders/"+folder.ID, rev1, 409)
	m.do("DELETE", "favorites/folders/"+folder.ID, `{"expected_revision":2}`, 200)
	f.count(2, "SELECT count(*) FROM core.favorite_items WHERE folder_id=$1", folders[0].ID)
	m.do("POST", "favorites/items/batch-remove", fmt.Sprintf(`{"item_ids":[%q,%q]}`, item.ID, f.course.ID), 404)
	f.count(2, "SELECT count(*) FROM core.favorite_items WHERE folder_id=$1", folders[0].ID)
	refresh := "favorites/items/" + item.ID + "/refresh"
	for _, state := range []string{"hidden", "pending", "removed"} {
		f.exec("UPDATE core.community_posts SET state=$1,title='Unreleased title' WHERE id=$2", state, p.ID)
		got := decode[favorites.FavoriteItem](t, m.do("POST", refresh, "", 200))
		if got.Available || got.Title != "Stargazing" || got.Revision != 3 {
			t.Fatal(got)
		}
		if body := m.do("GET", q, "", 200).Body.String(); strings.Contains(body, "Unreleased") || !strings.Contains(body, `"available":false`) {
			t.Fatal(body)
		}
		root.do("POST", "favorites/targets/set", fmt.Sprintf(`{"target_kind":"post","target_id":%q}`, p.ID), 404)
	}
	f.exec("UPDATE core.community_posts SET state='published' WHERE id=$1", p.ID)
	got := decode[favorites.FavoriteItem](t, m.do("POST", refresh, "", 200))
	if !got.Available || got.Title != "Unreleased title" {
		t.Fatal(got)
	}
	m.do("POST", "favorites/items/batch-remove", fmt.Sprintf(`{"item_ids":[%q,%q]}`, item.ID, course.ID), 200)
	f.count(0, "SELECT count(*) FROM core.favorite_items")
}
func favorite(t *testing.T, c client, kind, id string) favorites.FavoriteItem {
	t.Helper()
	return decode[favorites.FavoriteItem](t, c.do("POST", "favorites/targets/set", fmt.Sprintf(`{"target_kind":%q,"target_id":%q}`, kind, id), 200))
}
func TestCommunityFavoriteCatalogMerge(t *testing.T) {
	f := reviewClients(t)
	root, m := f.root, f.member
	root.do("PUT", "admin/policies/community.default_moderation_mode", `{"school":"east","value":"pending","expected_revision":0}`, 200)
	const admin = "admin/schools/east/"
	course := decode[catalog.CourseItem](t, root.do("POST", admin+"courses", `{"name":"Canonical"}`, 200))
	teacher := decode[catalog.Teacher](t, root.do("POST", admin+"teachers", `{"name":"Canonical"}`, 200))
	for _, tc := range []struct{ kind, src, dst string }{{"course", f.course.ID, course.ID}, {"teacher", f.course.TeacherIDs[0], teacher.ID}} {
		favorite(t, m, tc.kind, tc.src)
		favorite(t, m, tc.kind, tc.dst)
		other := favorite(t, root, tc.kind, tc.src)
		p := decode[community.CommunityReceipt](t, m.do("POST", posts, square+fmt.Sprintf(`,"linked_kind":%q,"linked_id":%q,"campus_id":%q}`, tc.kind, tc.src, *f.course.CampusID), 200))
		root.do("POST", admin+tc.kind+"s/"+tc.src+"/merge", mergeBody(tc.dst, 1, 1), 200)
		f.count(2, "SELECT count(*) FROM core.favorite_items WHERE target_id=$1", tc.dst)
		f.count(1, "SELECT count(*) FROM core.favorite_items WHERE id=$1 AND target_id=$2 AND revision=2", other.ID, tc.dst)
		if x := favorite(t, m, tc.kind, tc.src); x.Target != tc.dst {
			t.Fatal(x)
		}
		f.count(1, `SELECT count(*) FROM core.community_posts p JOIN platform.moderation_tasks t ON t.target_id=p.id WHERE p.id=$1 AND linked_id=$2 AND p.revision=2 AND t.target_revision=2 AND t.campus_id IS NOT DISTINCT FROM p.campus_id`, p.ID, tc.dst)
		root.do("POST", decisionPath(p.Task), `{"action":"approve","expected_revision":2}`, 200)
	}
}
func communityImage(t *testing.T, m client, data string, want int) string {
	t.Helper()
	u := decode[media.Upload](t, m.do("POST", "media/uploads?school=east", fmt.Sprintf(`{"purpose":"community_image","filename":"photo.png","declared_size":%d}`, len(data)), 200))
	c := m
	c.headers = map[string]string{"Content-Type": "application/octet-stream", "Upload-Offset": "0"}
	w := c.do("PATCH", "media/uploads/"+u.ID+"/content", data, want)
	if want != 200 {
		return ""
	}
	return decode[media.Upload](t, w).Asset
}

const png = "\x89PNG\r\n\x1a\nsynthetic"

func TestCommunityImageLockOrder(t *testing.T) {
	f := reviewClients(t)
	m, ctx := f.member, t.Context()
	a, b := communityImage(t, m, png+"a", 200), communityImage(t, m, png+"b", 200)
	if a > b {
		a, b = b, a
	}
	create := func() string {
		return "community/posts/" + decode[community.CommunityReceipt](t, m.do("POST", posts, square+"}", 200)).Code
	}
	first, second := create(), create()
	edit := func(rev int, x, y string) string {
		return fmt.Sprintf(`{"expected_revision":%d,"media_asset_ids":[%q,%q]}`, rev, x, y)
	}
	var reversed, ordered <-chan int
	err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
		// Both posts compete for the same staging assets in opposite display orders.
		if _, err := tx.Exec(ctx, "SELECT id FROM core.media_assets WHERE id=$1 FOR UPDATE", a); err != nil {
			return err
		}
		reversed = requestStatus(m, "PATCH", first, edit(1, strings.ToUpper(b), a))
		f.waitBlocked(tx, 1)
		ordered = requestStatus(m, "PATCH", second, edit(1, a, b))
		f.waitBlocked(tx, 2)
		// Neither edit may hold the higher UUID while waiting for the lower one.
		_, err := tx.Exec(ctx, "SELECT id FROM core.media_assets WHERE id=$1 FOR UPDATE NOWAIT", b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	x, y := <-reversed, <-ordered
	if x == 404 && y == 200 {
		first, second, a, b = second, first, b, a
	} else if x != 200 || y != 404 {
		t.Fatal(x, y)
	}
	check := func(url string, ids ...string) {
		t.Helper()
		images := decode[community.CommunityPost](t, m.do("GET", url, "", 200)).Images
		if len(images) != len(ids) {
			t.Fatal(images)
		}
		for i, id := range ids {
			if images[i].ID != id {
				t.Fatal(images, ids)
			}
		}
	}
	check(first, b, a)
	check(second)
	m.do("PATCH", first, edit(2, a, strings.ToUpper(a)), 422)
	m.do("PATCH", first, edit(2, a, "invalid"), 422)
	m.do("PATCH", first, edit(2, a, b), 200)
	check(first, a, b)
}

func TestCommunityImagesAndClosure(t *testing.T) {
	f := reviewClients(t)
	m, root := f.member, f.root
	root.do("PUT", "admin/policies/resources.upload_enabled", `{"school":"east","value":false,"expected_revision":0}`, 200)
	const upload = "media/uploads?school=east"
	m.do("POST", upload, `{"purpose":"resource_file","filename":"file.txt","declared_size":7}`, 403)
	m.do("POST", upload, `{"purpose":"community_image","filename":"image.png","declared_size":10485761}`, 413)
	communityImage(t, m, "<svg></svg>", 415)
	communityImage(t, m, "not an image", 415)
	asset := communityImage(t, m, png, 200)
	body := square + fmt.Sprintf(`,"media_asset_ids":[%q]}`, asset)
	root.do("POST", posts, body, 404)
	p := decode[community.CommunityReceipt](t, m.do("POST", posts, body, 200))
	m.do("POST", posts, body, 404)
	part := "/images/" + asset
	url := "community/posts/" + p.Code
	resp := m.do("GET", url+part, "", 200)
	if resp.Body.String() != png || resp.Header().Get("Content-Security-Policy") != "default-src 'none'; sandbox" || resp.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(resp.Header().Get("Content-Disposition"), "inline") || resp.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(resp.Header())
	}
	queue := "admin/community/posts/" + p.ID + part + "/preview"
	managed := "admin/community/managed/" + p.ID + part + "/preview"
	bind := root.grant("member", root.createRole("post_preview", "community.moderate"), `,"school":"east","module":"community"`)
	m.do("GET", managed, "", 200)
	m.do("GET", queue, "", 403)
	f.exec("DELETE FROM platform.role_bindings WHERE id=$1", bind)
	root.grant("member", root.createRole("post_queue", "moderation.decide"), `,"school":"east","module":"community"`)
	m.do("GET", managed, "", 403)
	m.do("GET", queue, "", 200)
	m.do("PUT", url+"/like", "", 200)
	m.do("PUT", url+"/like", "", 200)
	f.count(1, "SELECT count(*) FROM core.community_posts WHERE id=$1 AND like_count=1", p.ID)
	favorite(t, m, "post", p.ID)
	m.do("POST", url+"/comments", `{"body":"Retain"}`, 200)
	m.do("POST", posts, strings.Replace(square, "campus", "market", 1)+"}", 200)
	m.do("POST", posts, `{"zone":"mutual_aid","channel":"agency","title":"Pickup","body":"Book","mutual_aid":{"contact_hint":"erase"}}`, 200)
	root.do("PUT", "admin/policies/community.default_moderation_mode", `{"school":"east","value":"pending","expected_revision":0}`, 200)
	m.do("POST", url+"/comments", `{"body":"Retire"}`, 200)
	m.do("POST", posts, square+"}", 200)
	f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now() WHERE username='member'")
	if n, err := FinalizeExpiredClosures(t.Context(), m.api.Pool()); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	f.count(1, "SELECT count(*) FROM core.community_posts WHERE id=$1 AND state='published' AND like_count=0", p.ID)
	f.count(3, "SELECT count(*) FROM core.community_posts WHERE state='withdrawn' AND NOT coalesce(mutual_aid ? 'contact_hint',false)")
	f.count(1, "SELECT count(*) FROM core.community_comments WHERE post_id=$1 AND state='withdrawn'", p.ID)
	f.count(1, "SELECT count(*) FROM core.community_comments WHERE post_id=$1 AND state='published'", p.ID)
	f.count(1, "SELECT count(*) FROM core.media_assets WHERE id=$1 AND state='deleted'", asset)
	f.count(0, "SELECT count(*) FROM core.favorite_items")
	f.count(0, "SELECT count(*) FROM core.favorite_folders")
	root.do("GET", url+part, "", 404)
}

func TestCommunityRequestsAndPagination(t *testing.T) {
	f := reviewClients(t)
	m, root := f.member, f.root
	p := decode[community.CommunityReceipt](t, m.do("POST", posts, square+"}", 200))
	url := "community/posts/" + p.Code
	for _, base := range []string{posts, "admin/community/posts?school=east"} {
		sep := "?"
		if strings.Contains(base, "?") {
			sep = "&"
		}
		first := decode[community.CommunityPage[community.CommunityPost]](t, root.do("GET", base+sep+"limit=1", "", 200))
		if len(first.Items) != 1 || first.Items[0].ID != p.ID || first.Next == "" {
			t.Fatal(first)
		}
		next := base + sep + "limit=1&cursor=" + first.Next
		second := decode[community.CommunityPage[community.CommunityPost]](t, root.do("GET", next, "", 200))
		if len(second.Items) != 1 || second.Items[0].ID == p.ID {
			t.Fatal(second)
		}
		root.do("GET", next+"&zone=square", "", 422)
	}
	c := decode[community.CommunityReceipt](t, m.do("POST", url+"/comments", `{"body":"First","anonymous":true}`, 200))
	root.do("POST", url+"/comments", `{"body":"Second"}`, 200)
	first := decode[community.CommunityPage[community.CommunityComment]](t, m.do("GET", url+"/comments?limit=1", "", 200))
	if len(first.Items) != 1 || first.Items[0].ID != c.ID || first.Next == "" {
		t.Fatal(first)
	}
	second := decode[community.CommunityPage[community.CommunityComment]](t, m.do("GET", url+"/comments?limit=1&cursor="+first.Next, "", 200))
	if len(second.Items) != 1 || second.Items[0].Body != "Second" {
		t.Fatal(second)
	}
	if body := root.do("GET", "admin/community/comments?school=east&post_id="+p.ID, "", 200).Body.String(); !strings.Contains(body, c.ID) {
		t.Fatal(body)
	}
	for _, path := range []string{"community/comments/" + c.ID, url} {
		report := decode[community.CommunityReceipt](t, root.do("POST", path+"/requests", `{"kind":"report","reason":"review"}`, 200))
		preview := decode[ModerationTaskDetail](t, root.do("GET", taskList+"/"+report.Task, "", 200)).Preview
		if path != url && preview.AuthorRevealPath != "/api/v1/admin/community/comments/"+c.ID+"/author-reveal" {
			t.Fatal(preview)
		}
		if path == url && preview.AuthorRevealPermission != "" {
			t.Fatal(preview)
		}
		f.decision(report.Task, "approve")
		appeal := decode[community.CommunityReceipt](t, m.do("POST", path+"/requests", `{"kind":"appeal","reason":"restore"}`, 200))
		f.decision(appeal.Task, "approve")
	}
	m.do("DELETE", "community/comments/"+c.ID, `{"expected_revision":3}`, 200)
	m.do("DELETE", url, `{"expected_revision":3}`, 200)
	m.do("GET", url, "", 404)
	root.do("PUT", "admin/policies/community.allow_anonymous", `{"school":"east","value":false,"expected_revision":0}`, 200)
	m.do("POST", posts, square+`,"anonymous":true}`, 403)
	root.do("PUT", "admin/policies/community.posts_enabled", `{"school":"east","value":false,"expected_revision":0}`, 200)
	m.do("POST", posts, square+"}", 403)
	m.do("POST", "media/uploads?school=east", `{"purpose":"community_image","filename":"image.jpg","declared_size":10}`, 403)
}

func TestFavoritesCapsAndOwnerIsolation(t *testing.T) {
	f := reviewClients(t)
	m, root := f.member, f.root
	foreign := decode[favorites.FavoriteFolders](t, root.do("GET", "favorites/folders", "", 200)).Items[0]
	m.do("POST", "favorites/targets/set", fmt.Sprintf(`{"target_kind":"course","target_id":%q,"folder_id":%q}`, f.course.ID, foreign.ID), 404)
	m.do("GET", "favorites/items?target_ids="+f.course.ID, "", 422)
	m.do("GET", "favorites/items?kind=course&target_ids="+strings.Repeat(f.course.ID+",", 100)+f.course.ID, "", 422)
	item := favorite(t, m, "review", f.post().ID)
	m.do("POST", "favorites/targets/remove", fmt.Sprintf(`{"target_kind":"review","target_id":%q}`, item.Target), 200)
	f.exec(`INSERT INTO core.favorite_folders(owner_id,name) SELECT id,'group-'||n FROM identity.users CROSS JOIN generate_series(1,199) n WHERE username='member'`)
	m.do("POST", "favorites/folders", `{"name":"Over limit"}`, 409)
	page := decode[favorites.FavoriteFolders](t, m.do("GET", "favorites/folders", "", 200))
	if len(page.Items) != 100 || !page.Items[0].Default || page.Next == "" {
		t.Fatal(len(page.Items))
	}
	last := decode[favorites.FavoriteFolders](t, m.do("GET", "favorites/folders?cursor="+page.Next, "", 200))
	if len(last.Items) != 100 || last.Items[0].Default || last.Next != "" {
		t.Fatal(len(last.Items))
	}
	f.exec(`INSERT INTO core.favorite_items(owner_id,folder_id,target_kind,target_id,target_code,school_slug,title_snapshot)
 SELECT owner_id,id,'post',uuidv7(),'1111111111','east','Snapshot' FROM core.favorite_folders CROSS JOIN generate_series(1,10000) WHERE id=$1`, item.Folder)
	var batch string
	if err := f.owner.QueryRow(t.Context(), "SELECT string_agg(target_id::text,',') FROM (SELECT target_id FROM core.favorite_items WHERE folder_id=$1 ORDER BY id LIMIT 100) items", item.Folder).Scan(&batch); err != nil {
		t.Fatal(err)
	}
	query := "favorites/items?kind=post&target_ids=" + batch
	for _, tc := range []struct {
		filter string
		want   int
	}{{"", 30}, {"&limit=30", 30}, {"&limit=100", 100}} {
		page := decode[favorites.FavoritePage](t, m.do("GET", query+tc.filter, "", 200))
		if len(page.Items) != tc.want {
			t.Fatal(tc.filter, len(page.Items))
		}
	}
	m.do("POST", "favorites/targets/set", fmt.Sprintf(`{"target_kind":"course","target_id":%q}`, f.course.ID), 409)
}
