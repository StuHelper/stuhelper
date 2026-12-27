package app

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/domains/media"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/StuHelper/stuhelper/backend/internal/domains/wiki"
)

const wikiApprove = `{"action":"approve","expected_revision":1,"reason":"reviewed"}`
const wikiHide = `{"action":"hide","expected_revision":1,"reason":"reviewed"}`
const wikiSections = "admin/" + wikiBase + "sections"

func (f wikiFixture) mode(mode string, rev int) {
	f.root.t.Helper()
	f.root.do("PUT", "admin/policies/wiki.edit_mode", fmt.Sprintf(`{"school":"east","value":%q,"expected_revision":%d}`, mode, rev), 200)
}
func (f wikiFixture) path() string { return wikiBase + "pages/" + f.rootPage.ShortCode }
func (f wikiFixture) grantWiki(permission string) string {
	role := f.root.createRole("wiki_"+strings.ReplaceAll(permission, ".", "_"), permission)
	return f.root.grant("member", role, wikiScope("east", "main", "wiki."+f.rootPage.Section.ID))
}
func (f wikiFixture) change(body string, rev int, base string) string {
	return fmt.Sprintf(`{"title":"Wiki edit","slug":"edit","markdown":%q,"summary":"Update","base_revision_id":%q,"expected_page_revision":%d}`, body, base, rev)
}
func (f wikiFixture) submit(c client, body string) wiki.WikiChange {
	c.t.Helper()
	return decode[wiki.WikiChange](c.t, c.do("POST", f.path()+"/submissions", body, 200))
}
func (f wikiFixture) draft() wiki.WikiDraft {
	f.root.t.Helper()
	return decode[wiki.WikiDraft](f.root.t, f.member.do("POST", f.path()+"/drafts", "", 200))
}
func wikiUpload(c client, data []byte, reuse bool, status int) media.Upload {
	c.t.Helper()
	body := fmt.Sprintf(`{"purpose":"wiki_image","filename":"guide.png","declared_size":%d,"expected_sha256":"%x","reuse_existing":%t}`, len(data), sha256.Sum256(data), reuse)
	u := decode[media.Upload](c.t, c.do("POST", "media/uploads?school=east", body, 200))
	if reuse {
		if u.State != "ready" {
			c.t.Fatal("not reused", u)
		}
		return u
	}
	c.headers = map[string]string{"Content-Type": "application/octet-stream", "Upload-Offset": "0"}
	w := c.do("PATCH", "media/uploads/"+u.ID+"/content", string(data), status)
	if status == 200 {
		return decode[media.Upload](c.t, w)
	}
	return u
}
func TestWiki2Edit(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	m, a := f.member, f.root
	p := f.rootPage
	path := f.path()
	get := func() wiki.WikiEditContext {
		return decode[wiki.WikiEditContext](t, m.do("GET", path+"/edit-context", "", 200))
	}
	if v := get(); !v.Edit || v.Direct || v.Mode != "review_required" || v.Revision.ID != p.Revision.ID {
		t.Fatal(v)
	}
	f.mode("read_only", 0)
	if v := get(); v.Edit || v.Review {
		t.Fatal(v)
	}
	m.do("POST", path+"/drafts", "", 403)
	m.do("POST", wikiBase+"preview", `{"markdown":"new page"}`, 403)
	m.do("POST", wikiBase+"preview", fmt.Sprintf(`{"short_code":%q,"markdown":"edit"}`, p.ShortCode), 403)
	m.do("POST", wikiBase+"pages", fmt.Sprintf(`{"section_id":%q}`, p.Section.ID), 403)
	m.do("POST", "media/uploads?school=east", `{"purpose":"wiki_image","filename":"guide.png","declared_size":10}`, 403)
	f.mode("review_required", 1)
	m.do("POST", wikiBase+"preview", `{"markdown":"new page"}`, 200)
	d := f.draft()
	if next := f.draft(); next.ID != d.ID || d.Revision != 1 || d.Base == nil || *d.Base != p.Revision.ID {
		t.Fatal(d)
	}
	mine := wikiBase + "me/drafts/" + d.ID
	a.do("GET", mine, "", 404)
	data := testPNGBytes(t, 16, 12, color.RGBA{G: 255, A: 255})
	asset := wikiUpload(m, data, false, 200)
	reuse := wikiUpload(m, data, true, 200)
	if reuse.Asset == asset.Asset || reuse.Asset == "" {
		t.Fatal(asset, reuse)
	}
	f.count(1, "SELECT count(*) FROM core.media_assets WHERE id=$1 AND staged_width=16 AND staged_height=12", reuse.Asset)
	apng := bytes.Join([][]byte{data[:33], {0, 0, 0, 8, 'a', 'c', 'T', 'L', 0, 0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0}, data[33:]}, nil)
	wikiUpload(m, apng, false, 415)
	wikiUpload(m, testPNGBytes(t, 8193, 1, color.RGBA{A: 255}), false, 415)
	md := "# Wiki\r\n![pic](wiki-asset://" + asset.Asset + ")\n[related](wiki://" + f.child.ShortCode + ")"
	preview := fmt.Sprintf(`{"short_code":%q,"markdown":%q}`, p.ShortCode, md)
	a.do("POST", wikiBase+"preview", preview, 422)
	pre := decode[wiki.WikiPreview](t, m.do("POST", wikiBase+"preview", preview, 200))
	if len(pre.Images) != 1 || pre.Images[0].Width != 16 || pre.Images[0].Height != 12 || len(pre.Links) != 1 || !pre.Links[0].Available || len(pre.TOC) != 1 {
		t.Fatal(pre)
	}
	m.do("POST", wikiBase+"preview", `{"markdown":"![x](https://example.org/x.png)"}`, 422)
	save := fmt.Sprintf(`{"expected_draft_revision":1,"markdown":%q,"title":"A proposal","summary":"edit"}`, md)
	m.do("PUT", mine, save, 200)
	if got := decode[Problem](t, m.do("PUT", mine, save, 409)); got.Code != "wiki_draft_changed" {
		t.Fatal(got)
	}
	if got := get(); got.Draft == nil || got.Draft.Revision != 2 || len(got.Draft.Images) != 1 || got.Draft.Images[0].Width != 16 || got.Draft.Images[0].Height != 12 {
		t.Fatal(got)
	}
	verify := func(c client, path string) {
		t.Helper()
		w := c.do("GET", path+"/images/"+asset.Asset, "", 200)
		if !bytes.Equal(w.Body.Bytes(), data) || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Header())
		}
	}
	verify(m, mine)
	a.do("GET", mine+"/images/"+asset.Asset, "", 404)
	draftBody := fmt.Sprintf(`{"base_revision_id":%q,"expected_page_revision":1,"draft_id":%q,"expected_draft_revision":2}`, p.Revision.ID, d.ID)
	m.do("POST", path+"/submissions", strings.TrimSuffix(draftBody, "}")+`,"slug":""}`, 422)
	first := f.submit(m, draftBody)
	m.do("GET", mine, "", 404)
	sub := wikiBase + "me/submissions/" + first.SubmissionID
	verify(m, sub)
	a.do("GET", sub, "", 404)
	if v := get(); v.Pending == nil || v.Pending.ID != first.SubmissionID || v.Draft != nil {
		t.Fatal(v)
	}
	otherBody := f.change("other", 1, p.Revision.ID)
	m.do("POST", path+"/submissions", otherBody, 409)
	second := f.submit(a, otherBody)
	detail := decode[moderation.TaskDetail](t, a.do("GET", taskList+"/"+first.TaskID, "", 200))
	if len(detail.Preview.Attachments) != 1 || detail.Preview.OriginalBody == "" || !strings.HasPrefix(detail.Preview.ProposedBody, "# Wiki\n") {
		t.Fatal(detail.Preview.Title)
	}
	task := "admin/" + wikiBase + "tasks/" + first.TaskID
	verify(a, task)
	m.do("GET", task+"/images/"+asset.Asset, "", 403)
	reviewer := a.createRole("wiki_image_reviewer", "moderation.decide")
	a.grant("member", reviewer, wikiScope("east", "*", "wiki."+f.child.Section.ID))
	m.do("GET", task+"/images/"+asset.Asset, "", 403)
	a.grant("member", reviewer, wikiScope("east", "south", "wiki."+p.Section.ID))
	m.do("GET", task+"/images/"+asset.Asset, "", 403)
	binding := a.grant("member", reviewer, wikiScope("east", "main", "wiki."+p.Section.ID))
	verify(m, task)
	m.do("POST", decisionPath(first.TaskID), wikiApprove, 403)
	a.do("DELETE", "admin/bindings/"+binding, "", 204)
	m.do("GET", task+"/images/"+asset.Asset, "", 403)
	a.do("POST", taskList+"/batch", strings.Replace(wikiBatch(first.TaskID), "reject", "approve", 1), 422)
	a.do("POST", decisionPath(first.TaskID), wikiApprove, 200)
	a.do("GET", task+"/images/"+asset.Asset, "", 404)
	if got := decode[Problem](t, a.do("POST", decisionPath(second.TaskID), wikiApprove, 409)); got.Code != "wiki_base_changed" {
		t.Fatal(got)
	}
	if got := decode[Problem](t, m.do("POST", path+"/submissions", otherBody, 409)); got.Code != "wiki_base_changed" {
		t.Fatal(got)
	}
	f.count(1, deliveryJobs+" AND args->>'title_key'='wiki.submission_superseded'")
	f.count(1, "SELECT count(*) FROM core.visible_wiki_evidence WHERE page_id=$1 AND title='A proposal'", p.ID)
	v := get().Revision
	if !v.Checked || v.Origin != "review" || v.Author == nil || v.Author.Username != "member" {
		t.Fatal(v)
	}
	verify(m, path+"/revisions/"+v.ID)
	history := decode[wiki.WikiHistory](t, m.do("GET", path+"/history?limit=1", "", 200))
	if len(history.Items) != 1 || history.Next == "" || history.Items[0].ID != v.ID {
		t.Fatal(history)
	}
	m.do("GET", path+"/history?limit=1&cursor="+history.Next, "", 200)
	diff := decode[wiki.WikiDiff](t, m.do("GET", path+"/diff?from="+p.Revision.ID+"&to="+v.ID, "", 200))
	if diff.Added == nil || *diff.Added != 3 || strings.Contains(diff.To.Markdown, "\r") {
		t.Fatal(diff.Added)
	}
	m.do("GET", path+"/diff?from="+f.child.Revision.ID+"&to="+v.ID, "", 404)
	f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now()-interval '1 second' WHERE username='member'")
	for _, suffix := range []string{"/history", "/revisions/" + v.ID, "/diff?from=" + p.Revision.ID + "&to=" + v.ID} {
		body := a.do("GET", path+suffix, "", 200).Body.String()
		if !strings.Contains(body, `"author":null`) || strings.Contains(body, `"username":"member"`) {
			t.Fatal(suffix)
		}
	}
}

func TestWiki2Governance(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	m, a := f.member, f.root
	p := f.rootPage
	path, admin := f.path(), f.admin()
	f.mode("trusted_publish", 0)
	trust := f.grantWiki("wiki.edit.trusted")
	op := m
	op.headers = map[string]string{"Idempotency-Key": "trusted-publish-key"}
	body := f.change("trusted draft", 1, p.Revision.ID)
	v := f.submit(op, body)
	if v.State != "published" || v.RevisionID == "" {
		t.Fatal(v)
	}
	if got := f.submit(op, body); got != v {
		t.Fatal(got)
	}
	a.do("DELETE", "admin/bindings/"+trust, "", 204)
	op.do("POST", path+"/submissions", body, 403)
	f.count(0, "SELECT count(*) FROM core.visible_wiki_evidence WHERE page_id=$1", p.ID)
	f.count(1, deliveryJobs+" AND args->>'title_key'='wiki.patrol_pending'")
	role := a.createRole("wiki_patrol", "wiki.moderate")
	a.grant("member", role, wikiScope("east", "*", "wiki."+f.child.Section.ID))
	patrol := "admin/" + wikiBase + "patrol"
	if got := decode[wiki.WikiPatrol](t, m.do("GET", patrol, "", 200)); len(got.Items)+len(got.Sections) != 0 {
		t.Fatal(got)
	}
	m.do("GET", patrol+"?section_id="+p.Section.ID, "", 403)
	check := fmt.Sprintf(`{"revision_id":%q,"expected_page_revision":2,"reason":"review"}`, v.RevisionID)
	m.do("POST", admin+"/checks", check, 403)
	a.grant("member", role, wikiScope("east", "main", "wiki."+p.Section.ID))
	got := decode[wiki.WikiPatrol](t, m.do("GET", patrol+"?campus=main", "", 200))
	if len(got.Items) != 1 || got.Items[0].RevisionID != v.RevisionID || !got.Items[0].Own || len(got.Sections) != 1 || got.Sections[0].Count != 1 {
		t.Fatal(got)
	}
	m.do("POST", admin+"/checks", check, 403)
	a.do("POST", admin+"/checks", check, 200)
	f.count(1, "SELECT count(*) FROM core.visible_wiki_evidence WHERE revision_id=$1", v.RevisionID)
	rollback := func(target string, expected int) wiki.WikiGovernanceResult {
		t.Helper()
		b := fmt.Sprintf(`{"target_revision_id":%q,"summary":"recover","reason":"review","expected_page_revision":%d}`, target, expected)
		return decode[wiki.WikiGovernanceResult](t, a.do("POST", admin+"/rollbacks", b, 200))
	}
	first := rollback(p.Revision.ID, 3)
	second := rollback(first.RevisionID, 4)
	if first.CheckedFrom != p.Revision.ID || second.CheckedFrom != p.Revision.ID {
		t.Fatal(first, second)
	}
	f.count(1, "SELECT count(*) FROM core.visible_wiki_evidence WHERE revision_id=$1", second.RevisionID)
	f.count(1, "SELECT count(*) FROM core.wiki_revision_images WHERE revision_id=$1", second.RevisionID)
	f.count(1, deliveryJobs+" AND args->>'title_key'='wiki.revision_reverted' AND args->>'owner_id'=(SELECT id::text FROM identity.users WHERE username='member')")
	a.do("POST", admin+"/visibility", fmt.Sprintf(`{"action":"suppress","revision_id":%q,"expected_page_revision":5}`, p.Revision.ID), 200)
	f.count(0, "SELECT count(*) FROM core.wiki_controls WHERE checked_from_revision_id=$1", p.Revision.ID)
	f.count(0, "SELECT count(*) FROM core.visible_wiki_evidence WHERE page_id=$1", p.ID)
	m.do("GET", path+"/revisions/"+p.Revision.ID, "", 404)
	m.do("GET", path+"/diff?from="+p.Revision.ID+"&to="+second.RevisionID, "", 404)
	f.count(1, "SELECT count(*) FROM core.wiki_controls WHERE revision_id=$1 AND checked_at IS NOT NULL", v.RevisionID)
	for i, protection := range []string{"reviewers", "trusted", "open"} {
		a.do("PUT", admin+"/protection", fmt.Sprintf(`{"protection":%q,"expected_page_revision":%d}`, protection, 6+i), 200)
		if i == 0 {
			f.exec("DELETE FROM platform.role_bindings WHERE role_id=$1", role)
		}
		if i < 2 {
			m.do("POST", path+"/drafts", "", 403)
		}
	}
	d := f.draft()
	sub := f.submit(m, f.change("proposed", 9, second.RevisionID))
	m.do("GET", wikiBase+"me/drafts/"+d.ID, "", 200)
	a.do("POST", decisionPath(sub.TaskID), wikiDecision, 200)
	m.do("GET", wikiBase+"me/submissions/"+sub.SubmissionID, "", 200)
	f.count(1, deliveryJobs+" AND args->>'title_key'='wiki.submission_rejected'")
	sub = f.submit(m, f.change("next", 9, second.RevisionID))
	f.mode("read_only", 1)
	f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now()+interval '2 days' WHERE username='member'")
	work := decode[wiki.WikiWorkspace](t, m.do("GET", wikiBase+"me/workspace", "", 200))
	if work.Mode != "read_only" ||
		!slices.ContainsFunc(work.Items, func(item wiki.WikiWork) bool {
			return item.ShortCode == p.ShortCode && item.Draft == d.ID && item.Title == d.Title && item.DraftRevision == d.Revision && item.Updated.Equal(d.Updated)
		}) ||
		!slices.ContainsFunc(work.Items, func(item wiki.WikiWork) bool {
			return item.ShortCode == p.ShortCode && item.Submission == sub.SubmissionID && item.Title == "Wiki edit" && !item.Updated.IsZero() && item.DraftRevision == 0
		}) {
		t.Fatal(work)
	}
	m.do("DELETE", wikiBase+"me/drafts/"+d.ID, fmt.Sprintf(`{"expected_draft_revision":%d}`, d.Revision), 204)
	m.do("POST", wikiBase+"me/submissions/"+sub.SubmissionID+"/withdraw", "", 200)
	work = decode[wiki.WikiWorkspace](t, m.do("GET", wikiBase+"me/workspace", "", 200))
	if slices.ContainsFunc(work.Items, func(item wiki.WikiWork) bool { return item.Draft == d.ID }) ||
		!slices.ContainsFunc(work.Items, func(item wiki.WikiWork) bool {
			return item.ShortCode == p.ShortCode && item.Submission == sub.SubmissionID && item.Decision == "withdrawn"
		}) {
		t.Fatal(work)
	}
	f.count(1, `SELECT count(*) FROM platform.moderation_tasks WHERE id=$1 AND state='failed' AND search_text='' AND payload='{}'`, sub.TaskID)
}

func TestWiki2Structure(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	a, m := f.root, f.member
	role := a.createRole("wiki_structure", "wiki.manage")
	a.grant("member", role, wikiScope("east", "*", "wiki."+f.rootPage.Section.ID))
	m.do("GET", wikiSections, "", 403)
	m.do("POST", wikiSections, `{"slug":"test","names":{"zh-CN":"demo"},"reason":"test"}`, 403)
	a.grant("member", role, wikiScope("east", "*", "*"))
	created := decode[wiki.WikiSectionResult](t, m.do("POST", wikiSections, `{"slug":"editorial","names":{"zh-CN":"Editorial"},"reason":"setup"}`, 200))
	sections := decode[wiki.WikiAdminSections](t, a.do("GET", wikiSections, "", 200))
	if len(sections.Items) != 3 {
		t.Fatal(sections)
	}
	a.do("PATCH", wikiSections+"/"+created.ID, `{"expected_section_revision":1,"status":"archived","nav_group":"old"}`, 200)
	a.do("PATCH", wikiSections+"/"+f.rootPage.Section.ID, `{"expected_section_revision":1,"status":"archived"}`, 409)
	for _, id := range []string{created.ID, strings.TrimPrefix(wikiA, "wiki.")} {
		a.do("POST", "admin/bindings", fmt.Sprintf(`{"username":"member","role_id":%q%s}`, role, wikiScope("east", "*", "wiki."+id)), 422)
	}
	a.do("POST", "admin/bindings", fmt.Sprintf(`{"username":"member","role_id":%q%s}`, role, wikiScope("west", "*", "wiki."+f.child.Section.ID)), 422)
	p := f.rootPage
	makePage := func(parent string, want int) wiki.WikiCreated {
		t.Helper()
		w := m.do("POST", wikiBase+"pages", fmt.Sprintf(`{"section_id":%q,"parent_id":%q,"title":"new","markdown":"text","summary":"first"}`, p.Section.ID, parent), want)
		return decode[wiki.WikiCreated](t, w)
	}
	m.do("POST", wikiBase+"pages", fmt.Sprintf(`{"section_id":%q}`, created.ID), 422)
	a.do("POST", f.admin()+"/move", fmt.Sprintf(`{"section_id":%q,"parent_id":%q,"sort_order":1,"expected_page_revision":1}`, p.Section.ID, f.child.ID), 422)
	parent := p.ID
	for i := 2; i <= 6; i++ {
		page := makePage(parent, 200)
		parent = page.Page.ID
		if page.Draft.PageID != parent || page.Draft.Base != nil {
			t.Fatal(page)
		}
		path := wikiBase + "pages/" + page.Page.ShortCode
		body := fmt.Sprintf(`{"draft_id":%q,"expected_draft_revision":1,"expected_page_revision":1,"base_revision_id":null}`, page.Draft.ID)
		sub := decode[wiki.WikiChange](t, m.do("POST", path+"/submissions", body, 200))
		a.do("POST", decisionPath(sub.TaskID), wikiApprove, 200)
		m.do("GET", path, "", 200)
	}
	makePage(parent, 422)
	a.do("POST", "admin/"+wikiBase+"pages/"+f.child.ShortCode+"/move", fmt.Sprintf(`{"section_id":%q,"parent_id":%q,"sort_order":1,"expected_page_revision":1}`, p.Section.ID, parent), 422)
	sub := f.submit(m, f.change("proposal", 1, p.Revision.ID))
	for _, id := range []string{p.Section.ID, f.child.Section.ID} {
		a.do("POST", f.admin()+"/move", fmt.Sprintf(`{"section_id":%q,"sort_order":1,"expected_page_revision":1}`, id), 409)
	}
	a.do("POST", decisionPath(sub.TaskID), wikiDecision, 200)
	a.do("POST", f.admin()+"/move", fmt.Sprintf(`{"section_id":%q,"sort_order":1,"expected_page_revision":1}`, f.child.Section.ID), 200)
	current := f.submit(m, f.change("pending", 2, p.Revision.ID))
	out := decode[wiki.WikiGovernanceResult](t, a.do("POST", f.admin()+"/remove", `{"expected_page_revision":2}`, 200))
	if out.Impact == nil || out.Impact.Direct != 2 || out.Impact.Descendants != 7 {
		t.Fatal(out)
	}
	f.count(1, `SELECT count(*) FROM platform.moderation_tasks WHERE id=$1 AND state='failed' AND decision_action='removed' AND search_text='' AND payload='{}'`, current.TaskID)
	m.do("GET", f.path(), "", 404)
	m.do("GET", wikiBase+"pages/"+f.child.ShortCode, "", 200)
	f.count(0, "SELECT count(*) FROM core.wiki_search WHERE page_id=$1", p.ID)
}
func TestWiki2Reports(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	a, m := f.root, f.member
	f.startNotifications()
	sub := f.submit(m, f.change("first", 1, f.rootPage.Revision.ID))
	a.do("POST", decisionPath(sub.TaskID), wikiApprove, 200)
	notice := findNotice(t, f.notices(m, ""), "wiki.submission_approved", 1)
	if notice.TargetTitle != "Wiki edit" || notice.TargetCode != f.rootPage.ShortCode || notice.Params.School != "east" {
		t.Fatal(notice)
	}
	f.mode("read_only", 0)
	path := f.path() + "/reports"
	body := fmt.Sprintf(`{"revision_id":%q,"category":"spam","reason":"private detail"}`, f.rootPage.Revision.ID)
	m.do("POST", path, strings.Replace(body, "spam", "invalid", 1), 422)
	for _, action := range []string{wikiDecision, wikiHide} {
		report := decode[wiki.WikiReportReceipt](t, m.do("POST", path, body, 200))
		m.do("POST", path, body, 409)
		a.do("POST", taskList+"/batch", wikiBatch(report.ID), 422)
		detail := decode[moderation.TaskDetail](t, a.do("GET", taskList+"/"+report.ID, "", 200))
		if detail.Preview.Title != wikiTitle {
			t.Fatal(detail)
		}
		a.do("POST", decisionPath(report.ID), action, 200)
	}
	list := decode[wiki.WikiReports](t, m.do("GET", wikiBase+"me/reports?limit=1", "", 200))
	if len(list.Items) != 1 || list.Items[0].Title != "" || list.Next == "" {
		t.Fatal(list)
	}
	notices := f.notices(m, "")
	notice = findNotice(t, notices, "wiki.submission_approved", 1)
	if notice.TargetTitle != "" || notice.TargetCode != "" || notice.TargetStatus != "unavailable" || notice.Params.School != "" {
		t.Fatal(notice)
	}
	findNotice(t, notices, "wiki.report_resolved", 2)
	f.count(0, deliveryJobs+" AND args::text LIKE '%private detail%'")
}

func TestWiki2RejectInvalidReusableImage(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	m := f.member
	data := testPNGBytes(t, 15, 15, color.RGBA{G: 200, A: 255})
	u := wikiUpload(m, data, false, 200)
	var key string
	if err := f.owner.QueryRow(t.Context(), `SELECT object_key FROM core.media_blobs WHERE sha256=$1`, u.SHA).Scan(&key); err != nil {
		t.Fatal(err)
	}
	// The original metadata is still plausible. Reuse must inspect the stored bytes.
	copy(data[37:41], "acTL")
	if err := os.WriteFile(filepath.Join(m.api.Config().StorageRoot, key), data, 0600); err != nil {
		t.Fatal(err)
	}
	input := fmt.Sprintf(`{"purpose":"wiki_image","filename":"guide.png","declared_size":%d,"expected_sha256":%q,"reuse_existing":true}`, len(data), u.SHA)
	m.do("POST", "media/uploads?school=east", input, 415)
	f.count(1, "SELECT count(*) FROM core.media_blobs WHERE sha256=$1 AND ref_count=1", u.SHA)
	f.count(1, "SELECT count(*) FROM core.media_assets WHERE sha256=$1", u.SHA)
}
func TestWiki2PrivateImagesAndReplay(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	a, m := f.root, f.member
	p := f.rootPage
	keyed := m
	keyed.headers = map[string]string{"Idempotency-Key": "wiki-create-replay"}
	body := fmt.Sprintf(`{"section_id":%q,"title":"private draft","markdown":"draft only"}`, p.Section.ID)
	first := decode[wiki.WikiCreated](t, keyed.do("POST", wikiBase+"pages", body, 200))
	again := decode[wiki.WikiCreated](t, keyed.do("POST", wikiBase+"pages", body, 200))
	if first.Page != again.Page || first.Draft.ID != again.Draft.ID {
		t.Fatal(again)
	}
	f.count(0, `SELECT count(*) FROM platform.idempotency_replays WHERE response_body::text LIKE '%draft only%'`)
	a.do("GET", wikiBase+"pages/"+first.Page.ShortCode+"/edit-context", "", 404)
	m.do("DELETE", wikiBase+"me/drafts/"+first.Draft.ID, `{"expected_draft_revision":1}`, 204)
	keyed.do("POST", wikiBase+"pages", body, 404)
	asset := wikiUpload(m, testPNGBytes(t, 17, 17, color.RGBA{B: 150, A: 255}), false, 200)
	d := f.draft()
	input := fmt.Sprintf(`{"expected_draft_revision":1,"markdown":"![map](wiki-asset://%s)"}`, asset.Asset)
	mine := wikiBase + "me/drafts/" + d.ID
	saved := decode[wiki.WikiDraft](t, m.do("PUT", mine, input, 200))
	m.do("DELETE", mine, "{}", 422)
	got := m.do("DELETE", mine, `{"expected_draft_revision":1}`, 409)
	if !strings.Contains(got.Body.String(), "wiki_draft_changed") {
		t.Fatal(got.Body.String())
	}
	if current := decode[wiki.WikiDraft](t, m.do("GET", mine, "", 200)); current.Revision != 2 || current.Markdown != saved.Markdown {
		t.Fatal(current)
	}
	m.do("GET", mine+"/images/"+asset.Asset, "", 200)
	f.count(1, "SELECT count(*) FROM core.wiki_draft_images WHERE draft_id=$1 AND asset_id=$2", d.ID, asset.Asset)
	preview := func(c client, code string) {
		t.Helper()
		c.do("POST", wikiBase+"preview", fmt.Sprintf(`{"short_code":%q,"markdown":"![map](wiki-asset://%s)"}`, code, asset.Asset), 422)
	}
	preview(m, f.child.ShortCode)
	preview(a, p.ShortCode)
	m.do("PUT", wikiBase+"me/drafts/"+d.ID, `{"expected_draft_revision":2,"markdown":"plain"}`, 200)
	f.startNotifications()
	f.waitCleanup()
	f.count(0, "SELECT count(*) FROM core.wiki_images WHERE asset_id=$1", asset.Asset)
	f.count(1, "SELECT count(*) FROM core.media_blobs WHERE sha256=$1 AND ref_count=0", asset.SHA)
	f.count(1, "SELECT count(*) FROM core.wiki_revision_images WHERE revision_id=$1", p.Revision.ID)
}

func TestWikiWorkspaceIsolationAndMerge(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	d := f.draft()
	workspace := wikiBase + "me/workspace"
	mine := decode[wiki.WikiWorkspace](t, f.member.do("GET", workspace, "", 200))
	if len(mine.Items) != 1 || mine.Items[0].Draft != d.ID || mine.Mode != "review_required" {
		t.Fatal(mine)
	}
	if got := decode[wiki.WikiWorkspace](t, f.root.do("GET", workspace, "", 200)); len(got.Items) != 0 {
		t.Fatal(got)
	}
	f.grantWiki("wiki.moderate")
	f.member.do("GET", f.admin()+"/placement", "", 403)
	place := decode[wiki.WikiPlacement](t, f.root.do("GET", f.admin()+"/placement", "", 200))
	if place.Section != f.rootPage.Section.ID || place.Revision != 1 || place.Direct != 1 {
		t.Fatal(place)
	}
	f.mode("trusted_publish", 0)
	live := f.submit(f.root, f.change("latest", 1, f.rootPage.Revision.ID))
	if live.State != "published" {
		t.Fatal(live)
	}
	save := func(id, markdown string, status int) string {
		t.Helper()
		body := fmt.Sprintf(`{"rebase_revision_id":%q,"expected_draft_revision":1,"title":"Merge","markdown":%q,"summary":"revision"}`, id, markdown)
		return f.member.do("PUT", wikiBase+"me/drafts/"+d.ID, body, status).Body.String()
	}
	// A stale base must fail before checking or locking referenced assets.
	missing := "![missing](wiki-asset://" + d.ID + ")"
	stale := save(f.rootPage.Revision.ID, missing, 409)
	if !strings.Contains(stale, "wiki_base_changed") {
		t.Fatal(stale)
	}
	save(live.RevisionID, missing, 422)
	save(live.RevisionID, "combined", 200)
	sub := f.submit(f.member, fmt.Sprintf(`{"base_revision_id":%q,"expected_page_revision":2,"draft_id":%q,"expected_draft_revision":2}`, live.RevisionID, d.ID))
	if sub.State != "waiting" {
		t.Fatal(sub)
	}
	mine = decode[wiki.WikiWorkspace](t, f.member.do("GET", workspace, "", 200))
	if len(mine.Items) != 1 || mine.Items[0].Submission != sub.SubmissionID {
		t.Fatal(mine)
	}
}

func TestWikiProposalAfterPatrol(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	f.mode("trusted_publish", 0)
	trust := f.grantWiki("wiki.edit.trusted")
	v := f.submit(f.member, f.change("current", 1, f.rootPage.Revision.ID))
	f.root.do("DELETE", "admin/bindings/"+trust, "", 204)
	sub := f.submit(f.member, f.change("proposed", 2, v.RevisionID))
	f.root.do("POST", f.admin()+"/checks", fmt.Sprintf(`{"revision_id":%q,"expected_page_revision":2,"reason":"review"}`, v.RevisionID), 200)
	loc := decode[wiki.WikiPlacement](t, f.root.do("GET", f.admin()+"/placement", "", 200))
	f.root.do("POST", f.admin()+"/move", fmt.Sprintf(`{"section_id":%q,"campus_id":%q,"sort_order":10,"expected_page_revision":3}`, loc.Section, loc.Campus), 200)
	f.root.do("POST", decisionPath(sub.TaskID), wikiApprove, 200)
	f.count(1, "SELECT count(*) FROM core.visible_wiki_revisions WHERE page_id=$1 AND markdown='proposed'", f.rootPage.ID)
}

func TestWikiProposalAfterImageSuppression(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	p, admin := f.rootPage, f.root
	first := f.submit(f.member, f.change("no image", 1, p.Revision.ID))
	admin.do("POST", decisionPath(first.TaskID), wikiApprove, 200)
	v2 := decode[wiki.WikiPage](t, f.member.do("GET", f.path(), "", 200))
	asset := p.Images[0].AssetID
	sub := f.submit(f.member, f.change("![map](wiki-asset://"+asset+")", 2, v2.Revision.ID))
	f.count(1, "SELECT count(*) FROM core.wiki_submission_images WHERE submission_id=$1 AND asset_id=$2", sub.SubmissionID, asset)
	admin.do("POST", f.admin()+"/visibility", fmt.Sprintf(`{"action":"suppress","revision_id":%q,"expected_page_revision":2}`, p.Revision.ID), 200)
	if got := decode[Problem](t, admin.do("POST", decisionPath(sub.TaskID), wikiApprove, 409)); got.Code != "wiki_task_stale" {
		t.Fatal(got)
	}
	f.count(2, "SELECT count(*) FROM core.wiki_revisions WHERE page_id=$1", p.ID)
	f.count(1, "SELECT count(*) FROM core.wiki_pages WHERE id=$1 AND active_revision_id=$2 AND ai_hold AND revision=3", p.ID, v2.Revision.ID)
	f.count(1, "SELECT count(*) FROM platform.moderation_tasks WHERE id=$1 AND state='waiting' AND search_text<>''", sub.TaskID)
}

func TestWikiProposalAfterProtection(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	p, admin := f.rootPage, f.root
	reviewer, _ := addLocalUser(t, f.owner, admin.api, "reviewer", "Reviewer")
	role := admin.createRole("wiki_decider", "moderation.decide")
	admin.grant("reviewer", role, wikiScope("east", "main", "wiki."+p.Section.ID))
	sub := f.submit(f.member, f.change("pending edit", 1, p.Revision.ID))
	for i, level := range []string{"trusted", "reviewers"} {
		admin.do("PUT", f.admin()+"/protection", fmt.Sprintf(`{"protection":%q,"expected_page_revision":%d}`, level, i+1), 200)
		if got := decode[Problem](t, reviewer.do("POST", decisionPath(sub.TaskID), wikiApprove, 409)); got.Code != "wiki_task_stale" {
			t.Fatal(got)
		}
		if level == "trusted" {
			f.grantWiki("wiki.edit.trusted")
		}
	}
	f.count(1, "SELECT count(*) FROM core.wiki_revisions WHERE page_id=$1", p.ID)
	reviewer.do("POST", decisionPath(sub.TaskID), wikiDecision, 200)
	f.grantWiki("wiki.moderate")
	allowed := f.submit(f.member, f.change("eligible edit", 3, p.Revision.ID))
	reviewer.do("POST", decisionPath(allowed.TaskID), wikiApprove, 200)
}

func TestWikiDraftImageDelta(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	d := f.draft()
	path := wikiBase + "me/drafts/" + d.ID
	f.member.do("PUT", path, fmt.Sprintf(`{"expected_draft_revision":1,"markdown":%q}`, d.Markdown+" edited"), 200)
	f.count(0, "SELECT count(*) FROM platform.river_job WHERE kind='wiki_orphan_image_cleanup'")
	f.member.do("PUT", path, `{"expected_draft_revision":2,"markdown":"plain"}`, 200)
	f.count(1, "SELECT count(*) FROM platform.river_job WHERE kind='wiki_orphan_image_cleanup'")
}

func TestWikiDraftRequiresReadyImage(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	d := f.draft()
	if len(d.Images) != 1 {
		t.Fatal(d.Images)
	}
	f.exec("UPDATE core.media_blobs SET state='deleting' WHERE id=(SELECT blob_id FROM core.media_assets WHERE id=$1)", d.Images[0].AssetID)
	got := decode[wiki.WikiDraft](t, f.member.do("GET", wikiBase+"me/drafts/"+d.ID, "", 200))
	if len(got.Images) != 0 {
		t.Fatal(got.Images)
	}
}
