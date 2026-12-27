package app

import (
	"bytes"
	"context"
	"fmt"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/domains/wiki"
)

func (f wikiFixture) waitCleanup() {
	t := f.root.t
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		var pending string
		err := f.owner.QueryRow(ctx, `SELECT coalesce(string_agg(kind||':'||state::text||':'||coalesce(errors::text,''),','),'')
  FROM platform.river_job WHERE kind IN ('wiki_orphan_image_cleanup','wiki_expire_private_content') AND state<>'completed'`).Scan(&pending)
		if err != nil {
			t.Fatal(err)
		}
		if pending == "" {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal(pending)
		case <-tick.C:
		}
	}
}
func TestWiki2ClosureAndImageLifecycle(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	p := f.rootPage
	m, a := f.member, f.root
	data := testPNGBytes(t, 20, 20, color.RGBA{B: 255, A: 255})
	asset := wikiUpload(m, data, false, 200)
	orphan1 := wikiUpload(m, data, true, 200)
	orphan2 := wikiUpload(m, data, true, 200)
	pending := wikiUpload(m, data, true, 200)
	md := func(id string) string { return "![test](wiki-asset://" + id + ")" }
	f.mode("trusted_publish", 0)
	f.grantWiki("wiki.edit.trusted")
	pub := f.submit(m, f.change(md(asset.Asset), 1, p.Revision.ID))
	d := f.draft()
	m.do("PUT", wikiBase+"me/drafts/"+d.ID, fmt.Sprintf(`{"markdown":%q,"expected_draft_revision":1}`, md(orphan1.Asset)), 200)
	shell := decode[wiki.WikiCreated](t, m.do("POST", wikiBase+"pages", fmt.Sprintf(`{"section_id":%q,"markdown":%q}`, p.Section.ID, md(orphan2.Asset)), 200))
	body := strings.TrimSuffix(f.change(md(pending.Asset), 2, pub.RevisionID), "}") + `,"request_review":true}`
	sub := f.submit(m, body)
	if sub.State != "waiting" {
		t.Fatal(sub)
	}
	report := decode[wiki.WikiReportReceipt](t, m.do("POST", f.path()+"/reports", fmt.Sprintf(`{"revision_id":%q,"category":"spam","reason":"secret"}`, pub.RevisionID), 200))
	f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now()-interval '1 minute' WHERE username='member'")
	if n, err := a.api.FinalizeExpiredClosures(t.Context()); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	f.count(0, "SELECT count(*) FROM core.wiki_drafts")
	f.count(0, "SELECT count(*) FROM core.wiki_submissions")
	f.count(0, "SELECT count(*) FROM core.wiki_credits")
	f.count(1, "SELECT count(*) FROM core.wiki_pages WHERE id=$1 AND state='removed' AND creator_id IS NULL", shell.Page.ID)
	f.count(2, `SELECT count(*) FROM platform.moderation_tasks WHERE id IN ($1,$2) AND state='failed' AND decision_action='account_closed' AND reporter_id IS NULL AND search_text='' AND reason='' AND payload='{}'`, sub.TaskID, report.ID)
	f.count(1, "SELECT count(*) FROM core.media_blobs WHERE sha256=$1 AND ref_count=4", asset.SHA)
	f.startNotifications()
	f.waitCleanup()
	f.count(1, "SELECT count(*) FROM core.media_blobs WHERE sha256=$1 AND ref_count=1", asset.SHA)
	f.count(3, "SELECT count(*) FROM core.media_assets WHERE sha256=$1 AND state='deleted'", asset.SHA)
	f.count(0, "SELECT count(*) FROM core.media_blobs b WHERE b.ref_count<>(SELECT count(*) FROM core.media_assets a WHERE a.blob_id=b.id AND a.state<>'deleted')")
	history := f.path() + "/revisions/" + pub.RevisionID
	v := decode[wiki.WikiVersionDetail](t, a.do("GET", history, "", 200))
	if v.Author != nil || v.Markdown != md(asset.Asset) || len(v.Images) != 1 {
		t.Fatal(v)
	}
	if !bytes.Equal(a.do("GET", history+"/images/"+asset.Asset, "", 200).Body.Bytes(), data) {
		t.Fatal("retained image changed")
	}
}
func TestWiki2PrivateExpiry(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	m, a := f.member, f.root
	data := testPNGBytes(t, 21, 21, color.RGBA{B: 120, A: 255})
	asset := wikiUpload(m, data, false, 200)
	draft := f.draft()
	md := "![draft](wiki-asset://" + asset.Asset + ")"
	m.do("PUT", wikiBase+"me/drafts/"+draft.ID, fmt.Sprintf(`{"markdown":%q,"expected_draft_revision":1}`, md), 200)
	sub := f.submit(m, f.change(md, 1, f.rootPage.Revision.ID))
	a.do("POST", taskList+"/batch", wikiBatch(sub.TaskID), 200)
	f.exec(`UPDATE core.wiki_drafts SET updated_at=now()-interval '32 days',expires_at=now()-interval '1 day' WHERE id=$1`, draft.ID)
	f.exec(`UPDATE platform.moderation_tasks SET updated_at=now()-interval '31 days' WHERE id=$1`, sub.TaskID)
	m.do("GET", wikiBase+"me/drafts/"+draft.ID, "", 404)
	m.do("GET", wikiBase+"me/submissions/"+sub.SubmissionID, "", 404)
	jobs := a.api.River()
	if _, err := jobs.Insert(t.Context(), cleanupJob{"wiki_expire_private_content"}, nil); err != nil {
		t.Fatal(err)
	}
	f.startNotifications()
	f.waitCleanup()
	f.count(0, "SELECT count(*) FROM core.wiki_drafts")
	f.count(0, "SELECT count(*) FROM core.wiki_submissions")
	f.count(0, "SELECT count(*) FROM core.wiki_images WHERE asset_id=$1", asset.Asset)
	f.count(1, "SELECT count(*) FROM core.media_blobs WHERE sha256=$1 AND ref_count=0", asset.SHA)
}
func TestWiki2DraftAndSubmissionLimits(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	m := f.member
	payload := fmt.Sprintf(`{"section_id":%q,"title":"new","summary":"new","markdown":"body"}`, f.rootPage.Section.ID)
	for i := range 50 {
		created := decode[wiki.WikiCreated](t, m.do("POST", wikiBase+"pages", payload, 200))
		if i <= 20 {
			status := 200
			if i == 20 {
				status = 409
			}
			m.do("POST", wikiBase+"pages/"+created.Page.ShortCode+"/submissions", `{"title":"one","summary":"new","markdown":"edit","base_revision_id":null,"expected_page_revision":1}`, status)
		}
	}
	m.do("POST", wikiBase+"pages", payload, 409)
	f.count(50, "SELECT count(*) FROM core.wiki_drafts")
	f.count(50, "SELECT count(*) FROM core.wiki_pages WHERE state='new'")
	f.count(20, "SELECT count(*) FROM core.wiki_submissions")
}
