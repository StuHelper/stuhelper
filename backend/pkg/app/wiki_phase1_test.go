package app

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image/color"
	"net/url"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/StuHelper/stuhelper/backend/internal/domains/favorites"
	"github.com/StuHelper/stuhelper/backend/internal/domains/wiki"
)

const wikiBase = "schools/east/wiki/"
const wikiTitle = "校园通行指南"

type wikiFixture struct {
	reviewFixture
	in              WikiSnapshotInput
	rootPage, child wiki.WikiPage
}

func wikiPages(t *testing.T) wikiFixture {
	t.Helper()
	f := wikiFixture{reviewFixture: reviewClients(t)}
	var actor string
	if err := f.owner.QueryRow(t.Context(), "SELECT id::text FROM identity.users WHERE username='admin'").Scan(&actor); err != nil {
		t.Fatal(err)
	}
	f.in = WikiSnapshotInput{SchoolSlug: "east", ActorID: actor, Reason: "seed wiki", MarkChecked: true,
		Sections: []WikiImportSection{
			{Slug: "guide", Names: map[string]string{"zh-CN": "指南", "en-US": "Guide"}, SortOrder: 10},
			{Slug: "life", Names: map[string]string{"zh-CN": "生活"}, SortOrder: 5},
		},
		Images: map[string]WikiImportImage{"assets/map.png": {Filename: "map.png", Data: testPNGBytes(t, 12, 8, color.RGBA{R: 127, A: 255})}},
		Pages: []WikiImportPage{
			{SourceKey: "child", SourcePath: "docs/b.md", SectionSlug: "life", ParentSourceKey: "root", SortOrder: 2, Title: "分区说明", Summary: "子页", Markdown: "# 分区页\n\n[父级](./a.md#intro) [重复](./a.md) ![图片](../assets/map.png)"},
			{SourceKey: "root", SourcePath: "docs/a.md", SectionSlug: "guide", CampusSlug: "main", SortOrder: 1, Title: wikiTitle, Slug: "pass", Summary: "摘要", Markdown: "# Intro\n\n[子级](./b.md) [自链](./a.md) ![示意图](../assets/map.png)\n\n|时间|地点|\n|---|---|\n|早<br>晚|北门|\n\n" + strings.Repeat("长文阅读 ", 3500) + "精确检索尾词 specialmarker"},
			{SourceKey: "third", SourcePath: "docs/c.md", SectionSlug: "life", ParentSourceKey: "child", SortOrder: 3, Title: "第三页", Summary: "末页", Markdown: "[祖先](./a.md)"},
		}}
	s, err := ImportWikiSnapshot(t.Context(), f.root.api, f.in)
	if err != nil || s.PagesCreated != 3 || s.SectionsCreated != 2 || s.PageImageAssets != 2 || s.UniqueBlobs != 1 || s.ParentEdges != 2 || s.CrossSectionParentEdges != 1 || s.LinksCreated != 5 || s.TablesRendered != 1 || s.TableLineBreaks != 1 {
		t.Fatalf("%+v %v", s, err)
	}
	pages := decode[wiki.WikiTree](t, f.member.do("GET", wikiBase+"tree", "", 200))
	if len(pages.Pages) != 3 || pages.Pages[0].Title != wikiTitle || pages.Pages[1].ParentID != pages.Pages[0].ID {
		t.Fatal(pages)
	}
	f.rootPage = decode[wiki.WikiPage](t, f.member.do("GET", wikiBase+"pages/"+pages.Pages[0].ShortCode, "", 200))
	f.child = decode[wiki.WikiPage](t, f.member.do("GET", wikiBase+"pages/"+pages.Pages[1].ShortCode, "", 200))
	return f
}
func (f wikiFixture) admin() string { return "admin/" + wikiBase + "pages/" + f.rootPage.ShortCode }

func TestWikiSnapshot(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	ctx := t.Context()
	f.count(3, "SELECT count(*) FROM core.visible_wiki_evidence")
	f.count(1, "SELECT count(*) FROM core.media_blobs WHERE id IN (SELECT blob_id FROM core.media_assets WHERE purpose='wiki_image') AND ref_count=2")
	f.count(1, "SELECT count(*) FROM platform.audit_logs WHERE action='wiki.import' AND school='east'")
	stats, err := ImportWikiSnapshot(ctx, f.root.api, f.in)
	if err != nil || stats.PagesSkipped != 3 || stats.PagesCreated+stats.PageImageAssets+stats.UniqueBlobs+stats.SectionsCreated != 0 {
		t.Fatal(stats, err)
	}
	f.in.Pages[1].Markdown = "changed"
	if _, err = ImportWikiSnapshot(ctx, f.root.api, f.in); err == nil {
		t.Fatal("overwrote import")
	}
	f.count(3, "SELECT count(*) FROM core.wiki_revisions")
	f.in.Pages = f.in.Pages[:1]
	p := &f.in.Pages[0]
	p.SourceKey = "new"
	p.ParentSourceKey = ""
	p.Markdown = "![](../assets/map.png)"
	pic := f.in.Images["assets/map.png"]
	pic.Filename = "fake.jpg"
	f.in.Images["assets/map.png"] = pic
	if _, err = ImportWikiSnapshot(ctx, f.root.api, f.in); err == nil {
		t.Fatal("accepted spoofed extension")
	}
	pic.Filename = "map.png"
	pic.Data = testPNGBytes(t, 8193, 8, color.RGBA{G: 32, A: 255})
	f.in.Images["assets/map.png"] = pic
	if _, err = ImportWikiSnapshot(ctx, f.root.api, f.in); err == nil {
		t.Fatal("oversized input accepted without opt-in")
	}
	f.in.DownscaleOversizedImages = true
	f.in.SchoolSlug = "west"
	f.in.MarkChecked = false
	s, err := ImportWikiSnapshot(ctx, f.root.api, f.in)
	if err != nil || s.DownscaledImages != 1 || s.PagesCreated != 1 || len(s.Derivatives) != 1 || s.Derivatives[0].Width != 8192 || s.Derivatives[0].DerivedSHA256 == s.Derivatives[0].OriginalSHA256 {
		t.Fatal(s, err)
	}
	f.count(0, "SELECT count(*) FROM core.visible_wiki_evidence WHERE school_slug='west'")
	f.count(1, "SELECT count(*) FROM core.visible_wiki_pages WHERE school_slug='west'")
}

func TestWikiReadAndSearch(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	m, p := f.member, f.rootPage
	if len(p.Images) != 1 || len(f.child.Images) != 1 || len(p.Links) != 2 || len(f.child.Links) != 1 || !f.child.Links[0].Available || f.child.Links[0].Title != wikiTitle || len(p.Nodes) < 10 || len(p.TOC) != 1 || p.TOC[0].Anchor != "intro" ||
		len(f.child.Breadcrumbs) != 1 || f.child.Breadcrumbs[0].ID != p.ID || p.Revision.Version != 1 || p.Revision.Origin != "import" {
		t.Fatal("page contract")
	}
	sections := decode[wiki.WikiSections](t, m.do("GET", wikiBase+"sections", "", 200))
	if len(sections.Items) != 2 || sections.Items[0].PageCount != 2 || sections.Items[1].ID != p.Section.ID {
		t.Fatal(sections)
	}
	tree := decode[wiki.WikiTree](t, m.do("GET", wikiBase+"tree?campus=main&section_id="+p.Section.ID, "", 200))
	if len(tree.Pages) != 1 || tree.Pages[0].ID != p.ID || len(tree.Sections) != 1 || tree.Sections[0].PageCount != 1 {
		t.Fatal(tree)
	}
	page := wikiBase + "pages/" + p.ShortCode
	w := m.do("GET", page, "", 200)
	if w.Header().Get("ETag") == "" || !strings.Contains(w.Header().Get("Cache-Control"), "private") || strings.Contains(w.Body.String(), `"markdown"`) {
		t.Fatal(w.Header())
	}
	cached := m
	cached.headers = map[string]string{"If-None-Match": w.Header().Get("ETag")}
	cached.do("GET", page, "", 304)
	m.do("GET", strings.Replace(page, "east", "west", 1), "", 404)
	for _, path := range []string{wikiBase + "recent", page + "/backlinks"} {
		first := decode[wiki.WikiEntries](t, m.do("GET", path+"?limit=1", "", 200))
		if len(first.Items) != 1 || first.Next == "" {
			t.Fatal(first)
		}
		next := path + "?limit=1&cursor=" + url.QueryEscape(first.Next)
		second := decode[wiki.WikiEntries](t, m.do("GET", next, "", 200))
		if len(second.Items) != 1 || second.Items[0].ID == first.Items[0].ID {
			t.Fatal(second)
		}
		if strings.Contains(path, "backlinks") && (second.Next != "" || first.Items[0].ID == p.ID || second.Items[0].ID == p.ID) {
			t.Fatal(first, second)
		}
		f.root.do("GET", next, "", 422)
		m.do("GET", strings.Replace(next, "limit=1", "limit=2", 1), "", 422)
	}
	for _, term := range []string{wikiTitle, "尾词", "精确检索", "specialmarker", p.ShortCode} {
		hits := decode[wiki.WikiSearchResults](t, m.do("GET", wikiBase+"search?campus=main&section_id="+p.Section.ID+"&q="+url.QueryEscape(term), "", 200))
		if len(hits.Items) != 1 || hits.Items[0].ID != p.ID {
			t.Fatal(term, hits)
		}
	}
	query := wikiBase + "search?q=" + url.QueryEscape("页") + "&limit=1"
	first := decode[wiki.WikiSearchResults](t, m.do("GET", query, "", 200))
	if len(first.Items) != 1 || first.Next == "" {
		t.Fatal(first)
	}
	next := query + "&cursor=" + first.Next
	second := decode[wiki.WikiSearchResults](t, m.do("GET", next, "", 200))
	if len(second.Items) != 1 || first.Items[0].ID == second.Items[0].ID {
		t.Fatal(second)
	}
	m.do("GET", next+"&section_id="+p.Section.ID, "", 422)
	f.root.do("GET", next, "", 422)
	gate := &wp04Gate{}
	m.api.RegisterEligibilityHook(gate)
	for _, path := range []string{"search", "schools/east/search"} {
		for _, kind := range []string{"all", "wiki"} {
			path := path + "?q=" + url.QueryEscape(wikiTitle) + "&kind=" + kind
			hit := decode[catalog.SearchPage](t, m.do("GET", path, "", 200))
			if len(hit.Items) != 1 || hit.Items[0].Kind != "wiki" || hit.Items[0].ID != p.ID || hit.Items[0].Category != "指南" {
				t.Fatal(hit)
			}
			gate.deny = "content.enter"
			if strings.HasPrefix(path, "search?") {
				// Global search omits denied schools before pagination. An
				// explicit school still reports the eligibility denial.
				denied := m.do("GET", path, "", 200)
				miss := m.do("GET", "search?kind="+kind+"&q=unmatched8675309", "", 200)
				if denied.Body.String() != miss.Body.String() {
					t.Fatal("restricted Wiki hit differs from a miss", denied.Body)
				}
				m.do("GET", path+"&school=east", "", 403)
			} else {
				m.do("GET", path, "", 403)
			}
			gate.deny = ""
		}
	}
	if p.Images[0].Width != 12 || p.Images[0].Height != 8 {
		t.Fatal(p.Images)
	}
	img := strings.TrimPrefix(p.Images[0].URL, "/api/v1/")
	stream := m.do("GET", img, "", 200)
	if !bytes.Equal(stream.Body.Bytes(), f.in.Images["assets/map.png"].Data) || stream.Header().Get("Cache-Control") != "no-store" || stream.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(stream.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatal(stream.Header())
	}
	m.do("GET", strings.Replace(img, "east", "west", 1), "", 404)
	m.do("GET", strings.Replace(img, p.Images[0].AssetID, f.child.Images[0].AssetID, 1), "", 404)
	m.do("GET", strings.Replace(img, p.Revision.ID, f.child.Revision.ID, 1), "", 404)
	gate.deny = "content.enter"
	for _, path := range []string{wikiBase + "sections", wikiBase + "tree", wikiBase + "recent", page, page + "/backlinks", wikiBase + "search?q=abc", img} {
		cached.do("GET", path, "", 403)
	}
}

func TestWikiSectionLocale(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	for locale, want := range map[string]string{"en-US": "Guide", "fr-FR": "指南"} {
		m := f.member
		m.headers = map[string]string{"Accept-Language": locale}
		query := "search?q=" + url.QueryEscape(wikiTitle)
		hits := decode[wiki.WikiSearchResults](t, m.do("GET", wikiBase+query, "", 200))
		if len(hits.Items) != 1 || hits.Items[0].SectionName != want {
			t.Errorf("%s wiki: %+v", locale, hits)
		}
		global := decode[catalog.SearchPage](t, m.do("GET", query+"&kind=wiki", "", 200))
		if len(global.Items) != 1 || global.Items[0].Category != want || global.Items[0].Title != want {
			t.Errorf("%s global: %+v", locale, global)
		}
	}
}

func TestWikiDescendantsStopAtHiddenPage(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	f.root.do("POST", "admin/"+wikiBase+"pages/"+f.child.ShortCode+"/visibility",
		`{"action":"hide","expected_page_revision":1,"reason":"privacy"}`, 200)
	tree := decode[wiki.WikiTree](t, f.member.do("GET", wikiBase+"tree", "", 200))
	if len(tree.Pages) != 2 || tree.Pages[1].ParentID != "" || tree.Pages[1].SectionID != f.child.Section.ID {
		t.Fatal(tree)
	}
	info := decode[wiki.AdminWikiPage](t, f.root.do("GET", f.admin(), "", 200))
	if info.Direct != 0 || info.Descendants != 0 {
		t.Fatalf("hidden branch counted: %+v", info)
	}
}

func TestWikiVisibilityAndFavoriteRedaction(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	ctx := t.Context()
	m, p := f.member, f.rootPage
	admin := f.admin()
	w := f.root.do("GET", admin, "", 200)
	info := decode[wiki.AdminWikiPage](t, w)
	if info.Direct != 1 || info.Descendants != 2 || len(info.Revisions) != 1 || info.ActiveRevisionID != p.Revision.ID || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "markdown") {
		t.Fatal(info, w.Header())
	}
	m.do("GET", admin, "", 403)
	role := f.root.createRole("wiki_emergency", "wiki.moderate")
	f.root.grant("member", role, wikiScope("east", "main", "wiki."+f.child.Section.ID))
	m.do("GET", admin, "", 403)
	f.root.grant("member", role, wikiScope("east", "north", "wiki."+p.Section.ID))
	m.do("GET", admin, "", 403)
	binding := f.root.grant("member", role, wikiScope("east", "main", "wiki."+p.Section.ID))
	m.do("GET", admin, "", 200)
	m.do("GET", "admin/"+wikiBase+"pages/"+f.child.ShortCode, "", 403)
	const set = "favorites/targets/set"
	body := fmt.Sprintf(`{"target_kind":"wiki","target_id":%q}`, p.ID)
	key := m
	key.headers = map[string]string{"Idempotency-Key": "wiki-favorite-replay"}
	item := decode[favorites.FavoriteItem](t, key.do("POST", set, body, 200))
	if !item.Available || item.Title != wikiTitle {
		t.Fatal(item)
	}
	refresh := "favorites/items/" + item.ID + "/refresh"
	key.do("POST", refresh, "", 200)
	exp := decode[favorites.FavoriteExport](t, m.do("GET", "favorites/export", "", 200))
	if len(exp.Items) != 1 || exp.Items[0].RoutePath != "/schools/east/wiki/p/"+p.ShortCode {
		t.Fatal(exp)
	}
	m.do("POST", set, fmt.Sprintf(`{"target_kind":"wiki","target_id":%q}`, f.child.ID), 200)
	m.do("POST", admin+"/visibility", `{"action":"hide","expected_page_revision":1}`, 403)
	const hide = `{"action":"hide","expected_page_revision":1,"reason":"privacy"}`
	replay := m
	replay.headers = map[string]string{"Idempotency-Key": "wiki-hide-replay"}
	reply := decode[wiki.WikiVisibility](t, replay.do("POST", admin+"/visibility", hide, 200))
	if reply.State != "hidden" || reply.Revision != 2 || !reply.AIHold || reply.Direct != 1 || reply.Descendants != 2 {
		t.Fatal(reply)
	}
	replay.do("POST", admin+"/visibility", hide, 200)
	m.do("POST", admin+"/visibility", hide, 409)
	f.count(1, "SELECT count(*) FROM platform.audit_logs WHERE action='wiki.hide' AND school='east' AND campus='main' AND module='wiki' AND group_id=$1 AND reason='privacy' AND target_id=$2", "wiki."+p.Section.ID, p.ID)
	f.count(0, "SELECT count(*) FROM core.wiki_search WHERE page_id=$1", p.ID)
	f.count(0, "SELECT count(*) FROM core.wiki_links WHERE page_id=$1", p.ID)
	f.root.do("DELETE", "admin/bindings/"+binding, "", 204)
	replay.do("POST", admin+"/visibility", hide, 403)
	m.do("GET", wikiBase+"pages/"+p.ShortCode, "", 404)
	m.do("GET", wikiBase+"pages/"+p.ShortCode+"/backlinks", "", 404)
	m.do("GET", strings.TrimPrefix(p.Images[0].URL, "/api/v1/"), "", 404)
	tree := m.do("GET", wikiBase+"tree", "", 200)
	if strings.Contains(tree.Body.String(), p.ID) || strings.Contains(tree.Body.String(), wikiTitle) {
		t.Fatal("hidden ancestor leaked")
	}
	entries := decode[wiki.WikiTree](t, tree)
	if len(entries.Pages) != 2 || entries.Pages[0].ParentID != "" || entries.Pages[1].ParentID != f.child.ID {
		t.Fatal(entries)
	}
	child := decode[wiki.WikiPage](t, m.do("GET", wikiBase+"pages/"+f.child.ShortCode, "", 200))
	if len(child.Breadcrumbs) > 0 || child.ParentID != "" || len(child.Links) != 1 || child.Links[0].Available || child.Links[0].Title != "" || child.Links[0].Slug != "" {
		t.Fatal(child.Links)
	}
	for _, path := range []string{"search?kind=all&", "schools/east/search?kind=wiki&", wikiBase + "search?", "favorites/items?kind=wiki&sort=name&", "favorites/items?sort=newest&"} {
		w := m.do("GET", path+"q="+url.QueryEscape(wikiTitle), "", 200)
		if !strings.Contains(w.Body.String(), `"items":[]`) {
			t.Fatal(path, w.Body.String())
		}
	}
	for _, sort := range []string{"name", "newest"} {
		path := "favorites/items?kind=wiki&limit=1&sort=" + sort
		a := decode[favorites.FavoritePage](t, m.do("GET", path, "", 200))
		if len(a.Items) != 1 || a.Next == "" {
			t.Fatal(a)
		}
		raw, err := base64.RawURLEncoding.DecodeString(a.Next)
		if err != nil || strings.Contains(string(raw), wikiTitle) {
			t.Fatal("cursor retained title")
		}
		b := decode[favorites.FavoritePage](t, m.do("GET", path+"&cursor="+a.Next, "", 200))
		if len(b.Items) != 1 || a.Items[0].ID == b.Items[0].ID {
			t.Fatal(a, b)
		}
		if sort == "name" && a.Items[0].Target != p.ID {
			t.Fatal("hidden title used in ordering")
		}
		for _, it := range []favorites.FavoriteItem{a.Items[0], b.Items[0]} {
			if it.Target == p.ID && (it.Title != "" || it.Available) {
				t.Fatal(it)
			}
		}
	}
	if v := decode[favorites.FavoriteItem](t, m.do("POST", refresh, "", 200)); v.Title != "" || v.Available {
		t.Fatal(v)
	}
	key.do("POST", set, body, 404)
	key.do("POST", refresh, "", 404)
	exp = decode[favorites.FavoriteExport](t, m.do("GET", "favorites/export", "", 200))
	if len(exp.Items) != 2 {
		t.Fatal(exp)
	}
	for _, v := range exp.Items {
		if v.TargetID == p.ID && (v.TitleSnapshot != "" || v.CurrentTitle != "" || v.RoutePath != "" || v.Available) {
			t.Fatal(v)
		}
	}
	stats, err := ImportWikiSnapshot(ctx, f.root.api, f.in)
	if err != nil || stats.PagesSkipped != 3 {
		t.Fatal(stats, err)
	}
	m.do("GET", wikiBase+"pages/"+p.ShortCode, "", 404)
	restored := decode[wiki.WikiVisibility](t, f.root.do("POST", admin+"/visibility", `{"action":"restore","expected_page_revision":2}`, 200))
	if !restored.AIHold || restored.State != "published" || restored.Revision != 3 {
		t.Fatal(restored)
	}
	f.count(1, "SELECT count(*) FROM core.visible_wiki_search WHERE page_id=$1", p.ID)
	f.count(2, "SELECT count(*) FROM core.wiki_links WHERE page_id=$1", p.ID)
	f.count(0, "SELECT count(*) FROM core.visible_wiki_evidence WHERE page_id=$1", p.ID)
	m.do("POST", "favorites/targets/remove", body, 200)
	f.count(0, "SELECT count(*) FROM core.favorite_items WHERE target_kind='wiki' AND target_id=$1", p.ID)
}

func TestWikiSuppressionAndAuditedHistory(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	p, m := f.rootPage, f.member
	path := f.admin()
	arg := fmt.Sprintf(`{"revision_id":%q,"reason":"investigate"}`, p.Revision.ID)
	m.do("POST", path+"/history-access", arg, 403)
	role := f.root.createRole("wiki_history", "wiki.moderate")
	binding := f.root.grant("member", role, wikiScope("east", "main", "wiki."+p.Section.ID))
	m.do("POST", path+"/history-access", fmt.Sprintf(`{"revision_id":%q}`, p.Revision.ID), 403)
	m.do("POST", path+"/history-access", fmt.Sprintf(`{"revision_id":%q,"reason":"test"}`, f.child.Revision.ID), 404)
	m.do("POST", path+"/visibility", `{"action":"suppress","expected_page_revision":1,"reason":"test"}`, 422)
	m.do("POST", path+"/visibility", fmt.Sprintf(`{"action":"suppress","revision_id":%q,"expected_page_revision":1,"reason":"test"}`, f.child.Revision.ID), 409)
	// The same text can be reviewed independently or inherit approval from
	// the suppressed revision. Only the inherited approval should be lost.
	f.exec(`WITH versions AS (
 INSERT INTO core.wiki_revisions(page_id,version_no,origin,title,markdown,summary,content_hash,base_revision_id)
 SELECT page_id,v,'review',title,markdown,summary,content_hash,id FROM core.wiki_revisions CROSS JOIN generate_series(2,3) v WHERE id=$1
 RETURNING id,page_id,version_no,base_revision_id)
 INSERT INTO core.wiki_controls(revision_id,page_id,checked_at,checked_from_revision_id)
 SELECT id,page_id,now(),CASE WHEN version_no=2 THEN base_revision_id END FROM versions`, p.Revision.ID)
	f.exec(`UPDATE core.wiki_pages SET active_revision_id=(SELECT id FROM core.wiki_revisions WHERE page_id=$1 AND version_no=2) WHERE id=$1`, p.ID)
	f.exec(`UPDATE core.wiki_search SET revision_id=p.active_revision_id FROM core.wiki_pages p WHERE page_id=p.id AND p.id=$1`, p.ID)
	f.exec(`UPDATE core.wiki_links SET revision_id=p.active_revision_id FROM core.wiki_pages p WHERE page_id=p.id AND p.id=$1`, p.ID)
	img := strings.TrimPrefix(p.Images[0].URL, "/api/v1/")
	m.do("GET", img, "", 200)
	suppress := func(id string, rev int) wiki.WikiVisibility {
		body := fmt.Sprintf(`{"action":"suppress","reason":"test","revision_id":%q,"expected_page_revision":%d}`, id, rev)
		return decode[wiki.WikiVisibility](t, m.do("POST", path+"/visibility", body, 200))
	}
	result := suppress(p.Revision.ID, 1)
	if result.State != "published" || !result.AIHold {
		t.Fatal(result)
	}
	m.do("GET", img, "", 404)
	f.count(1, "SELECT count(*) FROM core.visible_wiki_search WHERE page_id=$1", p.ID)
	f.count(1, "SELECT count(*) FROM core.wiki_controls WHERE page_id=$1 AND checked_at IS NOT NULL", p.ID)
	f.count(0, "SELECT count(*) FROM core.wiki_controls WHERE checked_from_revision_id=$1", p.Revision.ID)
	retry := m
	retry.headers = map[string]string{"Idempotency-Key": "restricted-history-once"}
	w := retry.do("POST", path+"/history-access", arg, 200)
	retry.do("POST", path+"/history-access", arg, 200)
	f.count(1, "SELECT count(*) FROM platform.idempotency_replays WHERE idempotency_key='restricted-history-once' AND response_body=to_jsonb($1::text)", p.Revision.ID)
	history := decode[wiki.WikiRestrictedHistory](t, w)
	if !history.Suppressed || !strings.Contains(history.Markdown, "wiki-asset://") || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("history response")
	}
	f.count(2, `SELECT count(*) FROM platform.audit_logs WHERE action='wiki.history.read' AND target_id=$1 AND reason='investigate' AND after_value->>'revision_id'=$2 AND after_value::text NOT LIKE '%markdown%'`, p.ID, p.Revision.ID)
	info := decode[wiki.AdminWikiPage](t, m.do("GET", path, "", 200))
	if len(info.Revisions) != 3 || !info.Revisions[2].Suppressed || info.Revisions[1].CheckedAt != nil || info.Revisions[0].CheckedAt == nil {
		t.Fatal(info)
	}
	m.do("POST", "favorites/targets/set", fmt.Sprintf(`{"target_kind":"wiki","target_id":%q}`, p.ID), 200)
	if v := suppress(info.ActiveRevisionID, 2); v.State != "hidden" || v.Revision != 3 || !v.AIHold {
		t.Fatal(v)
	}
	f.count(0, "SELECT count(*) FROM core.wiki_search WHERE page_id=$1", p.ID)
	f.count(0, "SELECT count(*) FROM core.wiki_links WHERE page_id=$1", p.ID)
	m.do("GET", wikiBase+"pages/"+p.ShortCode, "", 404)
	m.do("POST", path+"/visibility", `{"action":"restore","expected_page_revision":3,"reason":"test"}`, 409)
	for _, path := range []string{"favorites/items?kind=wiki", "favorites/export", wikiBase + "tree"} {
		if strings.Contains(m.do("GET", path, "", 200).Body.String(), wikiTitle) {
			t.Fatal("suppressed title", path)
		}
	}
	f.exec("UPDATE core.wiki_pages SET state='removed' WHERE id=$1", p.ID)
	m.do("POST", f.admin()+"/history-access", arg, 200)
	f.root.do("DELETE", "admin/bindings/"+binding, "", 204)
	retry.do("POST", path+"/history-access", arg, 403)
	if strings.Contains(m.do("GET", wikiBase+"tree", "", 200).Body.String(), p.ID) {
		t.Fatal("removed parent exposed")
	}
}

func TestWikiImportReusedParentDepth(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	for i := 1; i <= 4; i++ {
		key := fmt.Sprintf("level%d", i)
		parent := ""
		if i > 1 {
			parent = fmt.Sprintf("level%d", i-1)
		}
		f.in.Pages = append(f.in.Pages, WikiImportPage{SourceKey: key, ParentSourceKey: parent, SectionSlug: "life", Title: key, Summary: key, Markdown: "line\r\nnext\rlast"})
	}
	if _, err := ImportWikiSnapshot(t.Context(), f.root.api, f.in); err != nil {
		t.Fatal(err)
	}
	f.count(4, "SELECT count(*) FROM core.wiki_revisions WHERE markdown=$1", "line\nnext\nlast")
	f.exec("UPDATE core.wiki_pages SET parent_id=(SELECT page_id FROM core.wiki_revisions WHERE title='level4') WHERE id=$1", f.rootPage.ID)
	f.in.Pages = append(f.in.Pages[:2], WikiImportPage{SourceKey: "deep", ParentSourceKey: "child", SectionSlug: "life", Title: "deep", Summary: "deep", Markdown: "deep"})
	if _, err := ImportWikiSnapshot(t.Context(), f.root.api, f.in); err == nil {
		t.Fatal("accepted a seventh level under a moved parent")
	}
	f.count(0, "SELECT count(*) FROM core.wiki_revisions WHERE title='deep'")
}
