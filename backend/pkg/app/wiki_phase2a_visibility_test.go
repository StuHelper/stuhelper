package app

import (
	"bytes"
	"fmt"
	"image/color"
	"reflect"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/StuHelper/stuhelper/backend/internal/domains/wiki"
)

func TestWikiModerationSections(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	a, m := f.root, f.member
	const path = "admin/" + wikiBase + "moderation/sections"
	m.api.RegisterEligibilityHook(&wp04Gate{deny: "content.enter"})
	m.do("GET", wikiBase+"sections", "", 403)
	m.do("GET", path, "", 403)
	check := func(want ...wiki.WikiSection) {
		t.Helper()
		w := m.do("GET", path, "", 200)
		items := decode[struct{ Items []map[string]any }](t, w).Items
		if w.Header().Get("Cache-Control") != "no-store" || len(items) != len(want) {
			t.Fatal(w.Header(), items)
		}
		for i, section := range want {
			names := make(map[string]any)
			for locale, name := range section.Names {
				names[locale] = name
			}
			if !reflect.DeepEqual(items[i], map[string]any{"id": section.ID, "slug": section.Slug, "names": names}) {
				t.Fatal("unexpected section metadata", items[i])
			}
		}
	}
	binding := f.grantWiki("moderation.decide")
	check(f.rootPage.Section)
	m.do("GET", wikiSections, "", 403)
	m.do("GET", "admin/schools/west/wiki/moderation/sections", "", 403)
	a.do("DELETE", "admin/bindings/"+binding, "", 204)
	other := a.createRole("other_wiki_reviewer", "moderation.decide")
	a.grant("member", other, wikiScope("west", "*", "*"))
	m.do("GET", path, "", 403)
	moderator := f.grantWiki("wiki.moderate")
	check(f.rootPage.Section)
	a.do("DELETE", "admin/bindings/"+moderator, "", 204)
	for _, permission := range []string{"wiki.manage", "wiki.moderate", "moderation.decide"} {
		role := a.createRole("all_"+strings.ReplaceAll(permission, ".", "_"), permission)
		binding := a.grant("member", role, wikiScope("east", "*", "*"))
		check(f.child.Section, f.rootPage.Section)
		a.do("DELETE", "admin/bindings/"+binding, "", 204)
		m.do("GET", path, "", 403)
	}
}

func TestWikiModerationPreviewKeepsOriginalSection(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	a, m, page := f.root, f.member, f.rootPage
	sub := f.submit(a, f.change("proposed change", 1, page.Revision.ID))
	f.grantWiki("moderation.decide")
	m.api.RegisterEligibilityHook(&wp04Gate{deny: "content.enter"})
	preview := func() moderation.Preview {
		t.Helper()
		v := decode[moderation.TaskDetail](t, m.do("GET", taskList+"/"+sub.TaskID, "", 200)).Preview
		if v.Section == nil || v.Section.ID != page.Section.ID || v.Section.Slug != "guide" || v.Section.Names["en-US"] != "Guide" {
			t.Fatal("missing or out-of-scope section", v.Section)
		}
		return v
	}
	if preview().ProposedBody != "proposed change" {
		t.Fatal("missing waiting task preview")
	}
	m.do("POST", decisionPath(sub.TaskID), wikiDecision, 200)
	a.do("POST", f.admin()+"/move", fmt.Sprintf(`{"section_id":%q,"sort_order":1,"expected_page_revision":1}`, f.child.Section.ID), 200)
	a.do("PATCH", wikiSections+"/"+page.Section.ID, `{"expected_section_revision":1,"status":"archived"}`, 200)
	if v := preview(); v.Title+v.Body+v.ShortCode+v.ProposedBody+v.OriginalBody != "" || len(v.Fields)+len(v.Attachments) != 0 {
		t.Fatal("historical scope exposed page content")
	}
}

func TestWiki2ImageTakedown(t *testing.T) {
	for _, action := range []string{"suppress", "hide", "remove"} {
		t.Run(action, func(t *testing.T) {
			t.Parallel()
			f := wikiPages(t)
			m, a, p := f.member, f.root, f.rootPage
			image := p.Images[0]
			f.count(1, "SELECT count(*) FROM core.media_assets WHERE id=$1 AND owner_id IS DISTINCT FROM (SELECT id FROM identity.users WHERE username='member')", image.AssetID)
			md := "![map](wiki-asset://" + image.AssetID + ")"
			draft := f.draft() // The imported image was copied without uploading it.
			f.mode("trusted_publish", 0)
			base, revision := p.Revision.ID, 1
			if action == "suppress" {
				// Keep the page editable and the proposal waiting when only the
				// historical revision containing the image is suppressed.
				next := f.submit(a, f.change("no image", 1, base))
				base, revision = next.RevisionID, 2
			}
			sub := f.submit(m, f.change(md, revision, base))
			mine := wikiBase + "me/drafts/" + draft.ID
			images := []string{
				strings.TrimPrefix(image.URL, "/api/v1/"),
				mine + "/images/" + image.AssetID,
				wikiBase + "me/submissions/" + sub.SubmissionID + "/images/" + image.AssetID,
			}
			preview := fmt.Sprintf(`{"short_code":%q,"markdown":%q}`, p.ShortCode, md)
			for _, path := range images {
				m.do("GET", path, "", 200)
			}
			m.do("POST", wikiBase+"preview", preview, 200)
			switch action {
			case "suppress":
				a.do("POST", f.admin()+"/visibility", fmt.Sprintf(`{"action":"suppress","revision_id":%q,"expected_page_revision":2}`, p.Revision.ID), 200)
				a.do("GET", "admin/"+wikiBase+"tasks/"+sub.TaskID+"/images/"+image.AssetID, "", 200)
				a.do("POST", decisionPath(sub.TaskID), wikiDecision, 200)
			case "hide":
				a.do("POST", f.admin()+"/visibility", `{"action":"hide","expected_page_revision":1}`, 200)
			case "remove":
				a.do("POST", f.admin()+"/remove", `{"expected_page_revision":1}`, 200)
			}
			for _, path := range images {
				m.do("GET", path, "", 404)
			}
			m.do("POST", wikiBase+"preview", preview, 422)
			m.do("PUT", mine, fmt.Sprintf(`{"expected_draft_revision":1,"markdown":%q}`, md), 422)
			body := f.change(md, revision+1, base)
			m.do("POST", f.path()+"/submissions", body, 422)
			f.grantWiki("wiki.edit.trusted")
			m.do("POST", f.path()+"/submissions", body, 422)
			f.count(1, "SELECT count(*) FROM core.wiki_drafts WHERE id=$1 AND revision=1", draft.ID)
			f.count(1, "SELECT count(*) FROM core.wiki_submissions WHERE page_id=$1", p.ID)
			f.count(1, "SELECT count(*) FROM core.wiki_revision_images WHERE asset_id=$1", image.AssetID)
			f.count(0, "SELECT count(*) FROM core.wiki_revision_images i JOIN core.visible_wiki_revisions r ON r.id=i.revision_id WHERE i.asset_id=$1", image.AssetID)
			if action != "suppress" {
				// No private reference: keep the page indistinguishable from an unknown code.
				a.do("POST", wikiBase+"preview", preview, 404)
				m.do("POST", f.path()+"/submissions", fmt.Sprintf(`{"draft_id":%q,"expected_draft_revision":1,"base_revision_id":%q,"expected_page_revision":2}`, draft.ID, base), 422)
			}
			if action == "hide" {
				a.do("POST", f.admin()+"/visibility", `{"action":"restore","expected_page_revision":2}`, 200)
				for _, path := range images {
					m.do("GET", path, "", 200)
				}
			} else {
				// A retained submission alone must not restore access either.
				m.do("DELETE", mine, `{"expected_draft_revision":1}`, 204)
				m.do("POST", wikiBase+"preview", preview, 422)
				m.do("POST", f.path()+"/submissions", body, 422)
			}
		})
	}
}

func TestWikiDraftPreviewUnsavedRevisionImage(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	m, a, p := f.member, f.root, f.rootPage
	d := f.draft()
	f.mode("trusted_publish", 0)
	data := testPNGBytes(t, 19, 12, color.RGBA{B: 127, A: 255})
	asset := wikiUpload(a, data, false, 200).Asset
	md := "![new](wiki-asset://" + asset + ")"
	next := f.submit(a, f.change(md, 1, p.Revision.ID))
	preview := fmt.Sprintf(`{"short_code":%q,"markdown":%q}`, p.ShortCode, md)
	v := decode[wiki.WikiPreview](t, m.do("POST", wikiBase+"preview", preview, 200))
	if len(v.Images) != 1 || v.Images[0].AssetID != asset {
		t.Fatal(v.Images)
	}
	base := wikiBase + "me/drafts/" + d.ID + "/images/"
	f.count(0, "SELECT count(*) FROM core.wiki_draft_images WHERE draft_id=$1 AND asset_id=$2", d.ID, asset)
	if got := m.do("GET", base+asset, "", 200); !bytes.Equal(got.Body.Bytes(), data) || got.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("expected the unsaved image from the concurrent revision")
	}
	a.do("GET", base+asset, "", 404)
	m.do("GET", base+f.child.Images[0].AssetID, "", 404)

	// A visible historical revision still qualifies until it is suppressed.
	f.submit(a, f.change("no image", 2, next.RevisionID))
	m.do("GET", base+asset, "", 200)
	a.do("POST", f.admin()+"/visibility", fmt.Sprintf(`{"action":"suppress","revision_id":%q,"expected_page_revision":3}`, next.RevisionID), 200)
	m.do("GET", base+asset, "", 404)
	m.do("POST", wikiBase+"preview", preview, 422)
	f.exec("UPDATE core.wiki_drafts SET updated_at=now()-interval '2 days',expires_at=now()-interval '1 day' WHERE id=$1", d.ID)
	m.do("GET", base+p.Images[0].AssetID, "", 404)
}

func TestWiki2ImageStillVisibleInAnotherRevision(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	m, a, p := f.member, f.root, f.rootPage
	md := "![same](wiki-asset://" + p.Images[0].AssetID + ")"
	d := f.draft()
	f.mode("trusted_publish", 0)
	next := f.submit(a, f.change(md, 1, p.Revision.ID))
	sub := f.submit(m, f.change(md, 2, next.RevisionID))
	a.do("POST", f.admin()+"/visibility", fmt.Sprintf(`{"action":"suppress","revision_id":%q,"expected_page_revision":2}`, p.Revision.ID), 200)
	m.do("GET", strings.TrimPrefix(p.Images[0].URL, "/api/v1/"), "", 404)
	m.do("GET", wikiBase+"me/drafts/"+d.ID+"/images/"+p.Images[0].AssetID, "", 200)
	m.do("GET", wikiBase+"me/submissions/"+sub.SubmissionID+"/images/"+p.Images[0].AssetID, "", 200)
	m.do("PUT", wikiBase+"me/drafts/"+d.ID, fmt.Sprintf(`{"expected_draft_revision":1,"markdown":%q}`, md), 200)
}

func TestWiki2SuppressUppercaseCurrentRevision(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	p := f.rootPage
	f.count(1, "SELECT count(*) FROM core.wiki_search WHERE page_id=$1", p.ID)
	f.count(2, "SELECT count(*) FROM core.wiki_links WHERE page_id=$1", p.ID)
	body := fmt.Sprintf(`{"action":"suppress","revision_id":%q,"expected_page_revision":1}`, strings.ToUpper(p.Revision.ID))
	v := decode[wiki.WikiVisibility](t, f.root.do("POST", f.admin()+"/visibility", body, 200))
	if v.State != "hidden" || !v.AIHold {
		t.Fatal(v)
	}
	f.count(1, "SELECT count(*) FROM core.wiki_pages WHERE id=$1 AND state='hidden' AND active_revision_id=$2", p.ID, p.Revision.ID)
	f.count(0, "SELECT count(*) FROM core.wiki_search WHERE page_id=$1", p.ID)
	f.count(0, "SELECT count(*) FROM core.wiki_links WHERE page_id=$1", p.ID)
}

func TestWiki2UnavailableProposalPreview(t *testing.T) {
	for _, reason := range []string{"inactive_campus", "suppressed_base"} {
		t.Run(reason, func(t *testing.T) {
			t.Parallel()
			f := wikiPages(t)
			a, p := f.root, f.rootPage
			sub := f.submit(f.member, f.change("proposal", 1, p.Revision.ID))
			if reason == "inactive_campus" {
				f.exec("UPDATE core.campuses SET status='inactive' WHERE id=(SELECT campus_id FROM core.wiki_pages WHERE id=$1)", p.ID)
			} else {
				// A previously suppressed base with a stale published page pointer.
				f.exec("UPDATE core.wiki_controls SET suppressed=true,checked_at=NULL WHERE revision_id=$1", p.Revision.ID)
			}
			detail := decode[moderation.TaskDetail](t, a.do("GET", taskList+"/"+sub.TaskID, "", 200))
			v := detail.Preview
			if detail.State != "waiting" || v.ShortCode != p.ShortCode || v.Title+v.Body+v.OriginalBody+v.ProposedBody != "" || len(v.Fields)+len(v.Attachments) != 0 {
				t.Fatal(detail.State, v.Title, v.ShortCode)
			}
			if reason == "inactive_campus" {
				if got := decode[Problem](t, a.do("POST", decisionPath(sub.TaskID), wikiApprove, 409)); got.Code != "wiki_task_stale" {
					t.Fatal(got)
				}
			}
			a.do("POST", decisionPath(sub.TaskID), wikiDecision, 200)
			f.count(1, "SELECT count(*) FROM platform.moderation_tasks WHERE id=$1 AND decision_action='reject'", sub.TaskID)
		})
	}
}

func TestWiki2SuppressedReportTarget(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	a, m, p := f.root, f.member, f.rootPage
	f.mode("trusted_publish", 0)
	next := f.submit(a, f.change("new revision", 1, p.Revision.ID))
	body := fmt.Sprintf(`{"revision_id":%q,"category":"spam","reason":"review"}`, p.Revision.ID)
	report := decode[wiki.WikiReportReceipt](t, m.do("POST", f.path()+"/reports", body, 200))
	a.do("POST", f.admin()+"/visibility", fmt.Sprintf(`{"action":"suppress","revision_id":%q,"expected_page_revision":2}`, p.Revision.ID), 200)
	if got := decode[Problem](t, a.do("POST", decisionPath(report.ID), wikiHide, 409)); got.Code != "wiki_task_stale" {
		t.Fatal(got)
	}
	f.count(1, "SELECT count(*) FROM core.visible_wiki_search WHERE page_id=$1 AND revision_id=$2", p.ID, next.RevisionID)
	a.do("POST", decisionPath(report.ID), wikiDecision, 200)
}

func TestWiki2TaskImageChecksSessionBeforeLookup(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	binding := f.grantWiki("moderation.decide")
	path := "admin/" + wikiBase + "tasks/" + f.rootPage.Revision.ID + "/images/" + f.rootPage.Images[0].AssetID
	f.member.do("GET", path, "", 404)
	f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now()+interval '1 day' WHERE username='member'")
	f.member.do("GET", path, "", 403)
	f.exec("UPDATE identity.users SET status='active',closure_effective_at=NULL WHERE username='member'")
	f.root.do("DELETE", "admin/bindings/"+binding, "", 204)
	f.member.do("GET", path, "", 403)
	other := f.root.createRole("other_school_reviewer", "moderation.decide")
	f.root.grant("member", other, wikiScope("west", "*", "*"))
	f.member.do("GET", path, "", 403)
}
