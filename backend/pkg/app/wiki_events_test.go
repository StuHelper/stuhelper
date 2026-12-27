package app

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/domains/wiki"
)

type wikiEventProbe struct {
	actor  string
	events []ContentLifecycleEvent
	reject bool
}

func (o *wikiEventProbe) OnContentLifecycle(ctx context.Context, tx Tx, ev ContentLifecycleEvent) error {
	o.events = append(o.events, ev)
	// Use an actual runtime grant and a transaction-local read of the result.
	var state, active string
	var hold, suppressed bool
	err := tx.QueryRow(ctx, `SELECT p.state,p.active_revision_id::text,p.ai_hold,x.suppressed
 FROM core.wiki_pages p JOIN core.wiki_controls x ON x.page_id=p.id
 WHERE p.school_id=$1 AND p.id=$2 AND x.revision_id=$3`, ev.SchoolID, ev.TargetID, ev.RevisionID).Scan(&state, &active, &hold, &suppressed)
	if err != nil {
		return err
	}
	if ev.Action == "suppress" && (!suppressed || !hold) ||
		ev.Action == "hide" && state != "hidden" || ev.Action == "remove" && state != "removed" ||
		ev.Action == "restore" && state != "published" ||
		ev.Action != "suppress" && ev.Action != "check" && active != ev.RevisionID {
		return fmt.Errorf("observer saw inconsistent transaction state for %s", ev.Action)
	}
	if err = InsertAudit(ctx, tx, o.actor, AuditEvent{Action: "probe.wiki." + ev.Action, Kind: ev.TargetKind, Target: ev.TargetID, Scope: GlobalScope}); err != nil {
		return err
	}
	if o.reject {
		return Forbidden()
	}
	return nil
}

func TestWikiShellGovernanceSkipsEvents(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	probe := &wikiEventProbe{actor: f.in.ActorID}
	f.root.api.RegisterContentEventObserver(probe)
	shell := decode[wiki.WikiCreated](t, f.member.do("POST", wikiBase+"pages", fmt.Sprintf(`{"section_id":%q}`, f.rootPage.Section.ID), 200)).Page
	path := "admin/" + wikiBase + "pages/" + shell.ShortCode
	f.root.do("POST", path+"/move", fmt.Sprintf(`{"section_id":%q,"expected_page_revision":%d,"sort_order":1}`, f.child.Section.ID, shell.Revision), 200)
	f.count(1, "SELECT count(*) FROM core.wiki_pages WHERE id=$1 AND section_id=$2 AND state='new' AND active_revision_id IS NULL", shell.ID, f.child.Section.ID)
	f.root.do("POST", path+"/remove", fmt.Sprintf(`{"expected_page_revision":%d}`, shell.Revision+1), 200)
	f.count(1, "SELECT count(*) FROM core.wiki_pages WHERE id=$1 AND state='removed' AND active_revision_id IS NULL", shell.ID)
	f.count(2, "SELECT count(DISTINCT action) FROM platform.audit_logs WHERE target_id=$1 AND action IN ('wiki.move','wiki.remove')", shell.ID)
	if len(probe.events) != 0 {
		t.Fatalf("unpublished shell produced revision events: %+v", probe.events)
	}
}

func TestWikiContentEvents(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	ctx := t.Context()
	reader, scope := f.publishedReader()
	admin, member, p := f.root, f.member, f.rootPage
	uid := decode[Principal](t, member.do("GET", "auth/session", "", 200)).ID
	probe := &wikiEventProbe{actor: f.in.ActorID}
	admin.api.RegisterContentEventObserver(probe)
	expect := func(action, page, revision, author string) {
		t.Helper()
		want := ContentLifecycleEvent{Module: "wiki", Action: action, SchoolID: scope.SchoolID, TargetKind: "wiki_page", TargetID: page, RevisionID: revision, AuthorID: author}
		if action == "suppress" {
			want.AffectedRevisionIDs = []string{revision}
		}
		if len(probe.events) != 1 || !reflect.DeepEqual(probe.events[0], want) {
			t.Fatalf("got %+v, want %+v", probe.events, want)
		}
		probe.events = nil
	}
	current := func() WikiEvidenceRef {
		t.Helper()
		list, _, err := reader.ListPublishedWiki(ctx, scope)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range list {
			if item.PageID == p.ID {
				return item.WikiEvidenceRef
			}
		}
		t.Fatal("missing eligible page")
		return WikiEvidenceRef{}
	}
	verify := func(ref WikiEvidenceRef, want bool) {
		t.Helper()
		valid, _, err := reader.CheckPublishedWiki(ctx, scope, []WikiEvidenceRef{ref})
		if err != nil || valid != want {
			t.Fatal(valid, err)
		}
		original := PublishedWikiScope{SchoolID: scope.SchoolID, CampusSlug: ref.CampusSlug, SectionID: ref.SectionID}
		pages, err := reader.LookupPublishedWiki(ctx, original, []WikiRevisionRef{ref.WikiRevisionRef})
		if err != nil || (len(pages) == 1) != want {
			t.Fatal("lookup after change", len(pages), err)
		}
	}
	extra := f.extraWikiPage("additional")
	expect("import", extra.ID, extra.Revision.ID, f.in.ActorID)
	if _, err := ImportWikiSnapshot(ctx, admin.api, f.in); err != nil || len(probe.events) != 0 {
		t.Fatal(err, probe.events)
	}
	initial := current()
	hide := `{"action":"hide","expected_page_revision":1}`
	probe.reject = true
	admin.do("POST", f.admin()+"/visibility", hide, 403)
	expect("hide", p.ID, p.Revision.ID, "")
	f.count(0, "SELECT count(*) FROM platform.audit_logs WHERE action='probe.wiki.hide'")
	verify(initial, true)
	probe.reject = false
	admin.do("POST", f.admin()+"/visibility", hide, 200)
	expect("hide", p.ID, p.Revision.ID, "")
	verify(initial, false)
	admin.do("POST", f.admin()+"/visibility", `{"action":"restore","expected_page_revision":2}`, 200)
	expect("restore", p.ID, p.Revision.ID, "")
	verify(initial, false) // restore retains the hold until another check
	f.mode("trusted_publish", 0)
	f.grantWiki("wiki.edit.trusted")
	member.headers = map[string]string{"Idempotency-Key": "wiki-reader-publish-once"}
	body := f.change("trusted", 3, p.Revision.ID)
	v := f.submit(member, body)
	f.submit(member, body)
	expect("publish", p.ID, v.RevisionID, uid)
	admin.do("POST", f.admin()+"/checks", fmt.Sprintf(`{"expected_page_revision":4,"revision_id":%q}`, v.RevisionID), 200)
	expect("check", p.ID, v.RevisionID, uid)
	trusted := current()
	admin.do("POST", f.admin()+"/move", fmt.Sprintf(`{"expected_page_revision":5,"section_id":%q,"sort_order":1}`, f.child.Section.ID), 200)
	expect("move", p.ID, v.RevisionID, uid)
	verify(trusted, false)
	rolled := decode[wiki.WikiGovernanceResult](t, admin.do("POST", f.admin()+"/rollbacks", fmt.Sprintf(`{"expected_page_revision":6,"target_revision_id":%q,"summary":"restore"}`, p.Revision.ID), 200))
	expect("rollback", p.ID, rolled.RevisionID, f.in.ActorID)
	rollback := current()
	admin.do("POST", f.admin()+"/visibility", fmt.Sprintf(`{"action":"suppress","revision_id":%q,"expected_page_revision":7}`, v.RevisionID), 200)
	expect("suppress", p.ID, v.RevisionID, uid)
	verify(rollback, false)
	sub := f.submit(f.member, f.change("approved", 8, rolled.RevisionID))
	admin.do("POST", decisionPath(sub.TaskID), wikiApprove, 200)
	approved := current()
	expect("publish", p.ID, approved.RevisionID, uid)
	report := decode[wiki.WikiReportReceipt](t, f.member.do("POST", f.path()+"/reports", fmt.Sprintf(`{"revision_id":%q,"category":"spam","reason":"test"}`, approved.RevisionID), 200))
	admin.do("POST", decisionPath(report.ID), wikiHide, 200)
	expect("hide", p.ID, approved.RevisionID, uid)
	verify(approved, false)
	admin.do("POST", f.admin()+"/visibility", `{"action":"restore","expected_page_revision":10}`, 200)
	expect("restore", p.ID, approved.RevisionID, uid)
	admin.do("POST", f.admin()+"/checks", fmt.Sprintf(`{"expected_page_revision":11,"revision_id":%q}`, approved.RevisionID), 200)
	expect("check", p.ID, approved.RevisionID, uid)
	verify(approved, true)
	admin.do("POST", f.admin()+"/remove", `{"expected_page_revision":12}`, 200)
	expect("remove", p.ID, approved.RevisionID, uid)
	verify(approved, false)
	f.count(13, "SELECT count(*) FROM platform.audit_logs WHERE action LIKE 'probe.wiki.%'")
}
