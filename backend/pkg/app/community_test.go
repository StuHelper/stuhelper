package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/domains/community"
	"github.com/StuHelper/stuhelper/backend/internal/domains/media"
	"github.com/jackc/pgx/v5"
)

func TestCommunityModerationAndPrivacy(t *testing.T) {
	t.Parallel()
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
	root.do("PUT", "admin/policies/community.posting", `{"school":"east","value":{"moderation":"pending"},"expected_revision":0}`, 200)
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
	t.Parallel()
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
	other.do("PUT", "admin/policies/community.posting", `{"school":"east","value":{"moderation":"pending"},"expected_revision":0}`, 200)
	p = decode[community.CommunityReceipt](t, m.do("PATCH", url, fmt.Sprintf(`{"expected_revision":%d,"body":"Changed"}`, p.Revision), 200))
	check(m, "me/posts", "closed", "desk")
	m.do("PATCH", url, fmt.Sprintf(`{"expected_revision":%d,"mutual_aid":{"contact_hint":"updated"}}`, p.Revision), 200)
	check(m, "me/posts", "closed", "updated")
	check(other, "admin/community/posts?school=east", "closed", "updated")
	other.do("GET", url, "", 404)
}

func TestCommunityRevokeDuringReveal(t *testing.T) {
	t.Parallel()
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

func TestCommunitySearch(t *testing.T) {
	t.Parallel()
	m := reviewClients(t).member
	m.do("POST", posts, square+"}", 200)
	p := decode[community.CommunityReceipt](t, m.do("POST", posts, `{"zone":"square","channel":"campus","title":"校园观星活动与高数复习","body":"借用望远镜并整理习题集"}`, 200))
	checkHybridSearch(t, m, posts, p.Code)
}

func TestCommunityLinkedSearch(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
	f := reviewClients(t)
	m, root := f.member, f.root
	root.do("PUT", "admin/policies/resources.upload", `{"school":"east","value":{"enabled":false},"expected_revision":0}`, 200)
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
	root.do("PUT", "admin/policies/community.posting", `{"school":"east","value":{"moderation":"pending"},"expected_revision":0}`, 200)
	m.do("POST", url+"/comments", `{"body":"Retire"}`, 200)
	m.do("POST", posts, square+"}", 200)
	f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now() WHERE username='member'")
	if n, err := m.api.FinalizeExpiredClosures(t.Context()); n != 1 || err != nil {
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
	t.Parallel()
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
	reviewer := f.appealReviewer()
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
		reviewer.decideAppeal(appeal.Task, "approve")
	}
	m.do("DELETE", "community/comments/"+c.ID, `{"expected_revision":3}`, 200)
	m.do("DELETE", url, `{"expected_revision":3}`, 200)
	m.do("GET", url, "", 404)
	root.do("PUT", "admin/policies/community.posting", `{"school":"east","value":{"allow_anonymous":false},"expected_revision":0}`, 200)
	m.do("POST", posts, square+`,"anonymous":true}`, 403)
	root.do("PUT", "admin/policies/community.posting", `{"school":"east","value":{"enabled":false,"allow_anonymous":false},"expected_revision":1}`, 200)
	m.do("POST", posts, square+"}", 403)
	m.do("POST", "media/uploads?school=east", `{"purpose":"community_image","filename":"image.jpg","declared_size":10}`, 403)
}

func TestCommunityWritesRecheckVisibilityAfterLock(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	reporter := f.reporter()
	body := square + fmt.Sprintf(`,"linked_kind":"course","linked_id":%q}`, f.course.ID)
	for _, state := range []string{"hidden", "withdrawn", "published"} {
		p := decode[community.CommunityReceipt](t, f.member.do("POST", posts, body, 200))
		path := "community/posts/" + p.Code
		c := decode[community.CommunityReceipt](t, f.member.do("POST", path+"/comments", `{"body":"existing"}`, 200))
		ctx := t.Context()
		var comment, like, report <-chan int
		err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "UPDATE core.community_posts SET state=$1,revision=revision+1 WHERE id=$2", state, p.ID); err != nil {
				return err
			}
			if state == "published" {
				// The post itself stays published, but its linked course disappears.
				if _, err := tx.Exec(ctx, "UPDATE core.courses SET status='inactive' WHERE id=$1", f.course.ID); err != nil {
					return err
				}
			}
			// Distinct actors let all three requests get past their account locks.
			comment = requestStatus(f.member, "POST", path+"/comments", `{"body":"late"}`)
			like = requestStatus(f.root, "PUT", path+"/like", "")
			report = requestStatus(reporter, "POST", "community/comments/"+c.ID+"/requests", `{"kind":"report","reason":"spam"}`)
			f.waitBlocked(tx, 3)
			f.count(3, `SELECT count(*) FROM pg_stat_activity WHERE datname=current_database()
 AND cardinality(pg_blocking_pids(pid))>0 AND query LIKE '%FOR UPDATE OF p%'`)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if commentStatus, likeStatus, reportStatus := <-comment, <-like, <-report; commentStatus != 404 || likeStatus != 404 || reportStatus != 404 {
			t.Fatalf("%s: comment %d, like %d, report %d", state, commentStatus, likeStatus, reportStatus)
		}
		f.count(0, "SELECT count(*) FROM core.community_comments WHERE post_id=$1 AND id<>$2", p.ID, c.ID)
		f.count(0, "SELECT count(*) FROM core.community_post_likes WHERE post_id=$1", p.ID)
		f.count(0, "SELECT count(*) FROM platform.moderation_tasks WHERE target_id IN ($1,$2)", p.ID, c.ID)
	}

	// Separate authors allow both writes to wait on their post locks concurrently.
	aid := decode[community.CommunityReceipt](t, reporter.do("POST", posts, `{"zone":"mutual_aid","channel":"errand","title":"Pickup","body":"Book"}`, 200))
	edit := decode[community.CommunityReceipt](t, f.member.do("POST", posts, square+"}", 200))
	ctx := t.Context()
	var editStatus, aidStatus <-chan int
	err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "UPDATE core.schools SET status='inactive' WHERE slug='east'"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT id FROM core.community_posts WHERE id IN ($1,$2) FOR UPDATE", edit.ID, aid.ID); err != nil {
			return err
		}
		editStatus = requestStatus(f.member, "PATCH", "community/posts/"+edit.Code, `{"expected_revision":1,"title":"late"}`)
		aidStatus = requestStatus(reporter, "PATCH", "community/posts/"+aid.Code+"/mutual-aid-status", `{"expected_revision":1,"status":"completed"}`)
		f.waitBlocked(tx, 2)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if a, b := <-editStatus, <-aidStatus; a != 404 || b != 404 {
		t.Fatalf("edit %d aid %d", a, b)
	}
	f.count(1, "SELECT count(*) FROM core.community_posts WHERE id=$1 AND revision=1 AND title='Stargazing'", edit.ID)
	f.count(1, "SELECT count(*) FROM core.community_posts WHERE id=$1 AND revision=1 AND mutual_aid->>'status'='open'", aid.ID)
}
