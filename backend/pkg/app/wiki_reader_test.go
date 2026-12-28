package app

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

func (f wikiFixture) publishedReader() (PublishedWikiReader, PublishedWikiScope) {
	t := f.root.t
	t.Helper()
	pool := f.root.api.Pool()
	var scope PublishedWikiScope
	if err := pool.QueryRow(t.Context(), "SELECT school_id::text FROM core.wiki_pages WHERE id=$1", f.rootPage.ID).Scan(&scope.SchoolID); err != nil {
		t.Fatal(err)
	}
	return NewPublishedWikiReader(pool), scope
}

func TestPublishedWikiProjection(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	ctx := t.Context()
	reader, scope := f.publishedReader()
	parent := f.rootPage
	f.exec("UPDATE core.wiki_controls SET checked_at=NULL WHERE revision_id=$1", parent.Revision.ID)
	f.rootPage = f.child
	asset := f.child.Images[0].AssetID
	body := "# Intro\n\n# Intro\n\n3. first\n4. second\n\n- [x] checked\n\n" +
		"|When|Where|\n|---|---|\n|day<br>night|office|\n\n" +
		"[label](wiki://" + parent.ShortCode + "#intro) ![map](wiki-asset://" + asset + ")\n\n" +
		"[site](https://example.org/hidden-href) <https://example.org/visible-autolink>\n\n```go\nexample()\n```"
	sub := f.submit(f.member, f.change(body, 1, f.child.Revision.ID))
	f.root.do("POST", decisionPath(sub.TaskID), wikiApprove, 200)
	entries, fingerprint, err := reader.ListPublishedWiki(ctx, scope)
	if err != nil || len(entries) != 2 || len(fingerprint) != 64 || entries[0].PageID >= entries[1].PageID {
		t.Fatal(entries, fingerprint, err)
	}
	v := entries[0]
	if v.PageID != f.child.ID || v.ParentID != parent.ID || v.ShortCode != f.child.ShortCode || v.Title != "Wiki edit" ||
		!slices.Equal(v.Aliases, []string{"edit"}) || v.SectionID != f.child.Section.ID || v.SectionNames["zh-CN"] != "生活" ||
		v.CampusSlug != "" || v.PublishedAt.IsZero() || len(v.ContentHash) != 64 || v.ParserVersion < 1 {
		t.Fatalf("incorrect metadata: %+v", v)
	}
	scope.Fingerprint = fingerprint
	other := entries[1].WikiRevisionRef
	if ok, got, err := reader.CheckPublishedWiki(ctx, scope, []WikiEvidenceRef{entries[1].WikiEvidenceRef, v.WikiEvidenceRef}); err != nil || !ok || got != fingerprint {
		t.Fatal("batch verification disagrees with manifest", ok, got, err)
	}
	pages, err := reader.LookupPublishedWiki(ctx, scope, []WikiRevisionRef{
		other, v.WikiRevisionRef, {PageID: parent.ID, RevisionID: parent.Revision.ID}, {PageID: v.PageID, RevisionID: f.child.Revision.ID},
	})
	if err != nil || len(pages) != 2 || pages[0].WikiEvidenceRef != v.WikiEvidenceRef || pages[1].WikiRevisionRef != other {
		t.Fatal("batch or stale revision", len(pages), err)
	}
	if crossed, err := reader.LookupPublishedWiki(ctx, scope, []WikiRevisionRef{
		{PageID: v.PageID, RevisionID: other.RevisionID}, {PageID: other.PageID, RevisionID: v.RevisionID},
	}); err != nil || len(crossed) != 0 {
		t.Fatal("cross-paired revisions", err)
	}
	page := pages[0]
	if !slices.Equal(page.TOC, []PublishedWikiHeading{{Level: 1, Anchor: "intro", Text: "Intro"}, {Level: 1, Anchor: "intro-2", Text: "Intro"}}) {
		t.Fatal(page.TOC)
	}
	kinds := map[string]int{}
	for i, n := range page.Nodes {
		if n.Index != i || n.ParentIndex >= i || (i == 0) != (n.ParentIndex == -1) {
			t.Fatal("invalid node coordinate", n)
		}
		kinds[n.Type]++
		switch n.Type {
		case "heading":
			if n.Anchor != page.TOC[kinds[n.Type]-1].Anchor || n.Level != 1 {
				t.Fatal(n)
			}
		case "line_break":
			if page.Nodes[n.ParentIndex].Type != "table_cell" {
				t.Fatal(n)
			}
		case "wiki_link":
			if n.ShortCode != parent.ShortCode || n.Fragment != "intro" {
				t.Fatal(n)
			}
		case "image":
			if n.Alt != "map" {
				t.Fatal(n)
			}
		case "list":
			if kinds[n.Type] == 1 && (!n.Ordered || n.Start != 3) {
				t.Fatal(n)
			}
		case "task":
			if n.Checked == nil || !*n.Checked {
				t.Fatal(n)
			}
		case "code_block":
			if n.Language != "go" || n.Text != "example()\n" {
				t.Fatal(n)
			}
		}
	}
	for kind, want := range map[string]int{"heading": 2, "table": 1, "table_header": 1, "table_row": 1, "table_cell": 4, "line_break": 1, "list": 2, "list_item": 3, "task": 1, "code_block": 1, "wiki_link": 1, "image": 1} {
		if kinds[kind] != want {
			t.Fatal(kind, kinds)
		}
	}
	raw, err := json.Marshal(page)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(page.Nodes, func(n PublishedWikiNode) bool {
		return n.Type == "link" && n.Text == "https://example.org/visible-autolink"
	}) {
		t.Fatal("missing visible autolink text")
	}
	if _, ok := reflect.TypeFor[PublishedWikiNode]().FieldByName("Href"); ok {
		t.Fatal("projected nodes expose Href")
	}
	if !slices.ContainsFunc(page.Nodes, func(n PublishedWikiNode) bool { return n.Text == "site" }) {
		t.Fatal("missing visible link label")
	}
	for _, secret := range []string{"Markdown", "# Intro", "wiki-asset://", "AssetID", asset, "hidden-href", "Href", wikiTitle, "assets/map.png", "wiki://"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("unsafe projection contains %q", secret)
		}
	}
}

func TestPublishedWikiEmptyLookup(t *testing.T) {
	pages, err := NewPublishedWikiReader(nil).LookupPublishedWiki(t.Context(), PublishedWikiScope{}, nil)
	if err != nil || pages != nil {
		t.Fatal(pages, err)
	}
}

func TestPublishedWikiApplicableCampus(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	ctx := t.Context()
	reader, school := f.publishedReader()
	var south string
	if err := f.owner.QueryRow(ctx, "SELECT id::text FROM core.campuses WHERE school_id=$1 AND slug='south'", school.SchoolID).Scan(&south); err != nil {
		t.Fatal(err)
	}
	before, _, err := reader.ListPublishedWiki(ctx, school)
	if err != nil || len(before) != 3 {
		t.Fatal(before, err)
	}
	moveSouth := func(entry PublishedWikiEntry) PublishedWikiEntry {
		t.Helper()
		f.root.do("POST", "admin/"+wikiBase+"pages/"+entry.ShortCode+"/move",
			fmt.Sprintf(`{"section_id":%q,"campus_id":%q,"expected_page_revision":1,"sort_order":3}`, entry.SectionID, south), 200)
		if ok, _, err := reader.CheckPublishedWiki(ctx, school, []WikiEvidenceRef{entry.WikiEvidenceRef}); err != nil || ok {
			t.Fatal("old evidence survived a move to south", entry.CampusSlug, ok, err)
		}
		entry.CampusSlug = "south"
		if ok, _, err := reader.CheckPublishedWiki(ctx, school, []WikiEvidenceRef{entry.WikiEvidenceRef}); err != nil || !ok {
			t.Fatal("updated evidence rejected", ok, err)
		}
		return entry
	}
	// Move the third page from school-wide to south. Keep one page of each kind.
	var main, shared, other PublishedWikiEntry
	for _, entry := range before {
		switch entry.PageID {
		case f.rootPage.ID:
			main = entry
		case f.child.ID:
			shared = entry
		default:
			other = entry
		}
	}
	other = moveSouth(other)
	all := []PublishedWikiEntry{main, shared, other}
	refs := []WikiRevisionRef{main.WikiRevisionRef, shared.WikiRevisionRef, other.WikiRevisionRef}
	cases := []struct {
		campus string
		codes  []string
	}{
		{"", []string{main.ShortCode, shared.ShortCode, other.ShortCode}},
		{"main", []string{main.ShortCode, shared.ShortCode}},
		{"south", []string{shared.ShortCode, other.ShortCode}},
	}
	_, fingerprint, err := reader.ListPublishedWiki(ctx, school)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		scope := school
		scope.CampusSlug = tc.campus
		list, got, err := reader.ListPublishedWiki(ctx, scope)
		if err != nil || got != fingerprint || len(list) != len(tc.codes) {
			t.Fatal("scoped manifest", scope, list, got, err)
		}
		pages, err := reader.LookupPublishedWiki(ctx, scope, refs)
		if err != nil || len(pages) != len(tc.codes) {
			t.Fatal("scoped lookup", scope, len(pages), err)
		}
		for _, v := range all {
			want := slices.Contains(tc.codes, v.ShortCode)
			listed := slices.ContainsFunc(list, func(e PublishedWikiEntry) bool { return e.WikiEvidenceRef == v.WikiEvidenceRef })
			found := slices.ContainsFunc(pages, func(p PublishedWikiPage) bool { return p.WikiEvidenceRef == v.WikiEvidenceRef })
			valid, got, err := reader.CheckPublishedWiki(ctx, scope, []WikiEvidenceRef{v.WikiEvidenceRef})
			if err != nil || listed != want || found != want || valid != want || got != "" {
				t.Fatalf("scope %q page %q: list=%t lookup=%t check=%t want=%t fingerprint=%s err=%v", tc.campus, v.CampusSlug, listed, found, valid, want, got, err)
			}
		}
	}
	f.exec("UPDATE core.wiki_controls SET checked_at=NULL")
	for _, tc := range cases {
		scope := school
		scope.CampusSlug = tc.campus
		items, err := reader.ListUnverifiedRelatedPages(ctx, scope, "")
		if err != nil || len(items) != len(tc.codes) {
			t.Fatal("related", scope, items, err)
		}
		for _, code := range tc.codes {
			if !slices.ContainsFunc(items, func(p UnverifiedRelatedPage) bool { return p.ShortCode == code }) {
				t.Fatalf("scope %q missing related page %q: %+v", tc.campus, code, items)
			}
		}
	}
	f.exec("UPDATE core.wiki_controls SET checked_at=now() WHERE page_id=$1", main.PageID)
	moveSouth(main)
}

func TestPublishedWikiScopeAndVerification(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	ctx := t.Context()
	reader, school := f.publishedReader()
	filter := school
	filter.SchoolID = strings.ToUpper(school.SchoolID)
	filter.CampusSlug, filter.SectionID = "main", strings.ToUpper(f.rootPage.Section.ID)
	list, fingerprint, err := reader.ListPublishedWiki(ctx, filter)
	if err != nil || len(list) != 1 || list[0].CampusSlug != "main" || list[0].PageID != f.rootPage.ID {
		t.Fatal(list, err)
	}
	ref := list[0].WikiEvidenceRef
	check := func(scope PublishedWikiScope, want bool, refs ...WikiEvidenceRef) string {
		t.Helper()
		ok, got, err := reader.CheckPublishedWiki(ctx, scope, refs)
		if err != nil || ok != want || got != "" {
			t.Fatal(ok, got, err, refs)
		}
		_, scope.Fingerprint, err = reader.ListPublishedWiki(ctx, scope)
		if err != nil {
			t.Fatal(err)
		}
		ok, got, err = reader.CheckPublishedWiki(ctx, scope, refs)
		if err != nil || ok != want || got != scope.Fingerprint {
			t.Fatal(ok, got, err, refs)
		}
		return got
	}
	if check(school, true, ref) != fingerprint || check(filter, true) != fingerprint {
		t.Fatal("filter changed the school fingerprint")
	}
	upper := ref
	upper.PageID, upper.RevisionID, upper.SectionID = strings.ToUpper(ref.PageID), strings.ToUpper(ref.RevisionID), strings.ToUpper(ref.SectionID)
	if check(filter, true, upper, ref) != fingerprint || ref.SectionID != f.rootPage.Section.ID {
		t.Fatal("UUID casing changed verification or the manifest")
	}
	bad := ref
	bad.ContentHash = strings.Repeat("0", 64)
	check(school, false, ref, bad)
	bad = ref
	bad.ParserVersion++
	check(school, false, bad)
	f.exec(`UPDATE core.wiki_sections SET names='{"zh-CN":"Renamed"}' WHERE id=$1`, f.child.Section.ID)
	renamed := check(filter, true, ref)
	if renamed == fingerprint {
		t.Fatal("out-of-scope section rename missed")
	}
	// A new eligible page outside the filter must invalidate the school's manifest.
	f.extraWikiPage("added")
	expanded := check(filter, true, ref)
	stale := filter
	stale.Fingerprint = renamed
	if ok, got, err := reader.CheckPublishedWiki(ctx, stale, []WikiEvidenceRef{ref}); err != nil || ok || got != expanded {
		t.Fatal("stale school fingerprint", ok, got, err)
	}
	if expanded == renamed {
		t.Fatal("new publication missed")
	}
	f.in.MarkChecked = false
	added := f.extraWikiPage("pending")
	if check(school, true, ref) != expanded {
		t.Fatal("unchecked publication changed the manifest")
	}
	f.root.do("POST", "admin/"+wikiBase+"pages/"+added.ShortCode+"/checks", fmt.Sprintf(`{"expected_page_revision":1,"revision_id":%q}`, added.Revision.ID), 200)
	checked := check(filter, true, ref)
	if checked == expanded {
		t.Fatal("new check missed")
	}
	// No new revision is created by either placement change.
	f.root.do("POST", f.admin()+"/move", fmt.Sprintf(`{"section_id":%q,"expected_page_revision":1,"sort_order":1}`, ref.SectionID), 200)
	moved := check(school, false, ref)
	if moved == checked {
		t.Fatal("campus change missed")
	}
	check(filter, false, ref)
	if pages, err := reader.LookupPublishedWiki(ctx, filter, []WikiRevisionRef{ref.WikiRevisionRef}); err != nil || len(pages) != 1 || pages[0].CampusSlug != "" {
		t.Fatal(pages, err)
	}
	ref.CampusSlug = ""
	check(school, true, ref)
	check(filter, true, ref)
	f.root.do("POST", f.admin()+"/move", fmt.Sprintf(`{"section_id":%q,"expected_page_revision":2,"sort_order":1}`, f.child.Section.ID), 200)
	if check(school, false, ref) == moved {
		t.Fatal("section change missed")
	}
	ref.SectionID = f.child.Section.ID
	check(school, true, ref)

	// A writer holding the page lock cannot delay a fresh read of the last commit.
	tx, err := f.owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err = tx.Exec(ctx, "UPDATE core.wiki_pages SET ai_hold=true WHERE id=$1", ref.PageID); err != nil {
		t.Fatal(err)
	}
	short, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if ok, _, err := reader.CheckPublishedWiki(short, school, []WikiEvidenceRef{ref}); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	check(school, false, ref)
	f.exec("UPDATE core.wiki_pages SET ai_hold=false WHERE id=$1", ref.PageID)
	sub := f.submit(f.member, f.change("new version", 3, ref.RevisionID))
	f.root.do("POST", decisionPath(sub.TaskID), wikiApprove, 200)
	check(school, false, ref)
}

func TestPublishedWikiVisibility(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	ctx := t.Context()
	reader, scope := f.publishedReader()
	scope.SectionID, scope.CampusSlug = f.rootPage.Section.ID, "main"
	list, _, err := reader.ListPublishedWiki(ctx, scope)
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	ref := list[0].WikiEvidenceRef
	verify := func(scope PublishedWikiScope, checked, related bool) {
		t.Helper()
		pages, err := reader.LookupPublishedWiki(ctx, scope, []WikiRevisionRef{ref.WikiRevisionRef})
		if err != nil || (len(pages) == 1) != checked {
			t.Fatal("lookup", len(pages), err)
		}
		ok, _, err := reader.CheckPublishedWiki(ctx, scope, []WikiEvidenceRef{ref})
		if err != nil || ok != checked {
			t.Fatal("check", ok, err)
		}
		items, err := reader.ListUnverifiedRelatedPages(ctx, scope, "  通行  ")
		if err != nil || len(items) > 1 || (len(items) == 1) != related {
			t.Fatal("related", items, err)
		}
		if related {
			v := items[0]
			if v.Title != wikiTitle || v.ShortCode != f.rootPage.ShortCode || v.PublishedAt.IsZero() {
				t.Fatal(v)
			}
			raw, err := json.Marshal(v)
			var fields map[string]any
			if err != nil || json.Unmarshal(raw, &fields) != nil || len(fields) != 3 || fields["title"] == nil || fields["short_code"] == nil || fields["published_at"] == nil {
				t.Fatal(string(raw), err)
			}
		}
	}
	verify(scope, true, false)
	west := PublishedWikiScope{}
	if err := f.owner.QueryRow(ctx, "SELECT id::text FROM core.schools WHERE slug='west'").Scan(&west.SchoolID); err != nil {
		t.Fatal(err)
	}
	verify(west, false, false)
	f.exec("UPDATE core.wiki_controls SET checked_at=NULL WHERE revision_id=$1", ref.RevisionID)
	verify(scope, false, true)
	verify(west, false, false)
	verify(PublishedWikiScope{SchoolID: scope.SchoolID, CampusSlug: "south"}, false, false)
	verify(PublishedWikiScope{SchoolID: scope.SchoolID, SectionID: f.child.Section.ID}, false, false)
	if hits, err := reader.ListUnverifiedRelatedPages(ctx, scope, "unmatched"); err != nil || len(hits) != 0 {
		t.Fatal(hits, err)
	}
	for _, change := range []struct{ off, on string }{
		{"UPDATE core.wiki_pages SET ai_hold=true", "UPDATE core.wiki_pages SET ai_hold=false"},
		{"UPDATE core.wiki_pages SET state='hidden'", "UPDATE core.wiki_pages SET state='published'"},
		{"UPDATE core.wiki_pages SET state='removed'", "UPDATE core.wiki_pages SET state='published'"},
		{"UPDATE core.wiki_sections SET status='archived'", "UPDATE core.wiki_sections SET status='active'"},
		{"UPDATE core.campuses SET status='inactive'", "UPDATE core.campuses SET status='active'"},
		{"UPDATE core.schools SET status='inactive'", "UPDATE core.schools SET status='active'"},
	} {
		f.exec(change.off)
		verify(scope, false, false)
		f.exec("UPDATE core.wiki_controls SET checked_at=now() WHERE revision_id=$1", ref.RevisionID)
		verify(scope, false, false)
		f.exec(change.on)
		verify(scope, true, false)
		f.exec("UPDATE core.wiki_controls SET checked_at=NULL WHERE revision_id=$1", ref.RevisionID)
	}
	f.exec("UPDATE core.wiki_controls SET suppressed=true WHERE revision_id=$1", ref.RevisionID)
	verify(scope, false, false)
}
