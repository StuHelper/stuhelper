package app

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/wiki"
	"github.com/jackc/pgx/v5"
)

const (
	delegations       = "admin/" + wikiBase + "delegations"
	previewGrant      = delegations + "/preview"
	revokeGrant       = delegations + "/revoke"
	moderatorTemplate = "section_moderator"
	editorTemplate    = "trusted_editor"
)

func (f wikiFixture) delegator(campus string, permissions ...string) (client, string) {
	t := f.root.t
	t.Helper()
	c, _ := addLocalUser(t, f.owner, f.root.api, "wiki_operator", "Operator")
	role := f.root.createRole("wiki_operator", append([]string{"wiki.delegate"}, permissions...)...)
	return c, f.root.grant("wiki_operator", role, wikiScope("east", campus, "*"))
}

func wikiGrantRequest(template, campus string, ids ...string) string {
	raw, _ := json.Marshal(wiki.WikiDelegationRequest{Username: "member", Template: template, Campus: campus, Sections: ids})
	return string(raw)
}
func grantReason(body string) string {
	return strings.TrimSuffix(body, "}") + `,"reason":"delegate selected sections"}`
}
func revokeRequest(id string) string {
	return fmt.Sprintf(`{"binding_id":%q,"reason":"remove scope"}`, id)
}
func delegationKey(c client, key string) client {
	c.headers = map[string]string{"Idempotency-Key": key}
	return c
}

func TestWiki2bReservedRoles(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	a := f.root
	regular := a.createRole("ordinary", "wiki.manage")
	for code, permissions := range map[string][]string{
		"wiki_section_moderator": {"moderation.decide", "wiki.moderate"},
		"wiki_trusted_editor":    {"wiki.edit.trusted"},
	} {
		roleBody := fmt.Sprintf(`{"code":%q,"permissions":["wiki.manage"]}`, code)
		a.do("POST", "admin/roles", roleBody, 403)
		roleBody = fmt.Sprintf(`{"expected_revision":1,"code":%q,"permissions":["wiki.manage"]}`, code)
		a.do("PUT", "admin/roles/"+regular, roleBody, 403)
		roles := decode[[]sqlc.RolesRow](t, a.do("GET", "admin/roles", "", 200))
		idx := slices.IndexFunc(roles, func(r sqlc.RolesRow) bool { return r.Code == code })
		if idx < 0 || roles[idx].IsSystem || !slices.Equal(roles[idx].Permissions, permissions) {
			t.Fatal(roles)
		}
		role := roles[idx]
		a.do("PUT", "admin/roles/"+role.ID, roleBody, 403)
		a.do("PUT", "admin/roles/"+role.ID, `{"expected_revision":1,"code":"renamed","permissions":["wiki.delegate"]}`, 403)
		a.do("DELETE", "admin/roles/"+role.ID, `{"expected_revision":1}`, 403)
		binding := a.grant("member", role.ID, wikiScope("east", "main", "wiki."+f.rootPage.Section.ID))
		a.do("DELETE", "admin/bindings/"+binding, "", 204)
	}
	// Synchronize a pre-existing role with a stale permission set, under lock.
	f.exec(`INSERT INTO platform.role_permissions SELECT id,'wiki.manage' FROM platform.roles WHERE code='wiki_trusted_editor'`)
	a.do("POST", delegations, wikiGrantRequest(editorTemplate, "", f.rootPage.Section.ID), 200)
	f.count(1, `SELECT count(*) FROM platform.role_permissions p JOIN platform.roles r ON p.role_id=r.id WHERE r.code='wiki_trusted_editor'`)
	f.member.do("GET", wikiSections, "", 403)
}

func (f wikiFixture) extraWikiPage(key string) wiki.WikiPage {
	t := f.root.t
	t.Helper()
	in := f.in
	in.Sections = []WikiImportSection{{Slug: key, Names: map[string]string{"zh-CN": key}}}
	in.Pages = []WikiImportPage{{SourceKey: key, SourcePath: key + ".md", SectionSlug: key, Title: key, Summary: key, Markdown: "Extra text"}}
	in.Images = nil
	if _, err := ImportWikiSnapshot(t.Context(), f.root.api, in); err != nil {
		t.Fatal(err)
	}
	tree := decode[wiki.WikiTree](t, f.root.do("GET", wikiBase+"tree", "", 200))
	for _, p := range tree.Pages {
		if p.Title == key {
			return decode[wiki.WikiPage](t, f.root.do("GET", wikiBase+"pages/"+p.ShortCode, "", 200))
		}
	}
	t.Fatal("not imported", key)
	return wiki.WikiPage{}
}

func TestWiki2bDelegationLifecycle(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	a, m := f.root, f.member
	operator, binding := f.delegator("*", "wiki.moderate", "moderation.decide", "wiki.edit.trusted")
	f.startNotifications()
	unselected := f.extraWikiPage("unselected")
	ids := []string{f.child.Section.ID, f.rootPage.Section.ID}
	var grants []wiki.WikiDelegation
	for _, template := range []string{moderatorTemplate, editorTemplate} {
		request := wikiGrantRequest(template, "", ids...)
		preview := operator.do("POST", previewGrant, request, 200)
		plan := decode[wiki.WikiDelegationPreview](t, preview)
		if preview.Header().Get("Cache-Control") != "no-store" || plan.Target.Username != "member" || len(plan.ToCreate) != 2 || len(plan.AlreadyGranted) != 0 || len(plan.Existing) != len(grants) {
			t.Fatal(plan)
		}
		f.count(len(grants), `SELECT count(*) FROM platform.audit_logs WHERE action='wiki.delegation.grant'`)
		f.count(len(grants), `SELECT count(*) FROM platform.role_bindings WHERE user_id=$1`, plan.Target.UserID)
		key := delegationKey(operator, "create-"+template)
		result := decode[wiki.WikiDelegationResult](t, key.do("POST", delegations, grantReason(request), 200))
		if len(result.Created) != 2 || len(result.Bindings) != len(grants)+2 {
			t.Fatal(result)
		}
		grants = append(grants, result.Created...)
		replay := decode[wiki.WikiDelegationResult](t, key.do("POST", delegations, grantReason(request), 200))
		if len(replay.Created) != 2 || replay.Created[0].ID != result.Created[0].ID {
			t.Fatal(replay)
		}
		overlap := decode[wiki.WikiDelegationPreview](t, operator.do("POST", previewGrant, request, 200))
		if len(overlap.AlreadyGranted) != 2 || len(overlap.ToCreate) != 0 {
			t.Fatal(overlap)
		}
		duplicate := decode[wiki.WikiDelegationResult](t, operator.do("POST", delegations, grantReason(request), 200))
		if len(duplicate.Created) != 0 || len(duplicate.Bindings) != len(grants) {
			t.Fatal(duplicate)
		}
	}
	filtered := operator.do("GET", delegations+"?template=trusted_editor&section_id="+ids[0], "", 200)
	list := decode[wiki.WikiDelegations](t, filtered)
	if filtered.Header().Get("Cache-Control") != "no-store" || len(list.Templates) != 2 || len(list.Sections) != 3 || len(list.Bindings) != 1 || !list.Bindings[0].CanRevoke || list.Bindings[0].SectionID != ids[0] || list.Bindings[0].Template != editorTemplate {
		t.Fatal(list)
	}
	m.do("GET", delegations, "", 403)
	m.do("GET", wikiSections, "", 403)
	future := f.extraWikiPage("future")
	for _, p := range []wiki.WikiPage{unselected, future} {
		path := wikiBase + "pages/" + p.ShortCode
		sub := decode[wiki.WikiChange](t, a.do("POST", path+"/submissions", f.change("other", 1, p.Revision.ID), 200))
		m.do("POST", decisionPath(sub.TaskID), wikiApprove, 403)
		m.do("GET", "admin/"+path, "", 403)
		a.do("PUT", "admin/"+path+"/protection", `{"expected_page_revision":1,"protection":"trusted"}`, 200)
		m.do("POST", path+"/submissions", f.change("outside", 2, p.Revision.ID), 403)
	}
	sub := f.submit(a, f.change("approve me", 1, f.rootPage.Revision.ID))
	m.do("POST", decisionPath(sub.TaskID), wikiApprove, 200)
	f.mode("trusted_publish", 0)
	childPath := wikiBase + "pages/" + f.child.ShortCode
	published := decode[wiki.WikiChange](t, m.do("POST", childPath+"/submissions", f.change("direct", 1, f.child.Revision.ID), 200))
	if published.State != "published" {
		t.Fatal(published)
	}
	revoke := delegationKey(operator, "revoke-one-section")
	remove := revokeRequest(list.Bindings[0].ID)
	for range 2 {
		after := decode[wiki.WikiDelegationRevoked](t, revoke.do("POST", revokeGrant, remove, 200))
		if len(after.Remaining) != 3 || slices.ContainsFunc(after.Remaining, func(b wiki.WikiDelegation) bool { return b.ID == list.Bindings[0].ID }) {
			t.Fatal(after)
		}
	}
	if decode[wiki.WikiEditContext](t, m.do("GET", childPath+"/edit-context", "", 200)).Direct || !decode[wiki.WikiEditContext](t, m.do("GET", f.path()+"/edit-context", "", 200)).Direct {
		t.Fatal("incorrect remaining trust")
	}
	grant := delegationKey(operator, "create-"+editorTemplate)
	grant.do("POST", delegations, grantReason(wikiGrantRequest(editorTemplate, "", ids...)), 403)
	for _, row := range grants {
		f.count(1, `SELECT count(*) FROM platform.audit_logs WHERE action='wiki.delegation.grant' AND target_id=$1 AND school='east' AND campus='*' AND module='wiki' AND group_id=$2 AND reason='delegate selected sections'`, row.ID, "wiki."+row.SectionID)
	}
	f.count(1, `SELECT count(*) FROM platform.audit_logs WHERE action='wiki.delegation.revoke' AND target_id=$1 AND school='east' AND campus='*' AND module='wiki' AND group_id=$2`, list.Bindings[0].ID, "wiki."+ids[0])
	notices := f.notices(m, "")
	findNotice(t, notices, "system.role_granted", 4)
	findNotice(t, notices, "system.role_revoked", 1)
	a.do("DELETE", "admin/bindings/"+binding, "", 204)
	delegationKey(operator, "create-"+moderatorTemplate).do("POST", delegations, grantReason(wikiGrantRequest(moderatorTemplate, "", ids...)), 403)
	revoke.do("POST", revokeGrant, remove, 403)
}

func TestWiki2bConstraints(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	op, _ := f.delegator("*", "wiki.edit.trusted")
	a := f.root
	section := f.rootPage.Section.ID
	archived := decode[wiki.WikiSectionResult](t, a.do("POST", wikiSections, `{"slug":"archive","names":{"zh-CN":"Closed"}}`, 200))
	a.do("PATCH", wikiSections+"/"+archived.ID, `{"expected_section_revision":1,"status":"archived"}`, 200)
	west := decode[wiki.WikiSectionResult](t, a.do("POST", strings.Replace(wikiSections, "east", "west", 1), `{"slug":"other","names":{"zh-CN":"Other"}}`, 200))
	valid := wikiGrantRequest(editorTemplate, "", section)
	both := func(body string, status int) {
		t.Helper()
		op.do("POST", previewGrant, body, status)
		op.do("POST", delegations, grantReason(body), status)
	}
	both(strings.Replace(valid, "member", "wiki_operator", 1), 403)
	both(strings.Replace(valid, "member", "missing_user", 1), 404)
	both(wikiGrantRequest(moderatorTemplate, "", section), 403)
	both(wikiGrantRequest(editorTemplate, "invalid", section), 422)
	both(wikiGrantRequest(editorTemplate, "*", section), 422)
	both(wikiGrantRequest("wiki.manage", "", section), 422)
	both(wikiGrantRequest(editorTemplate, ""), 422)
	many := make([]string, 51)
	for i := range many {
		many[i] = fmt.Sprintf("01950000-0000-7000-8000-%012d", i)
	}
	both(wikiGrantRequest(editorTemplate, "", many...), 422)
	both(wikiGrantRequest(editorTemplate, "", section+"\x00"), 422)
	f.exec("UPDATE core.campuses SET status='inactive' WHERE slug='main'")
	both(wikiGrantRequest(editorTemplate, "main", section), 422)
	f.exec("UPDATE core.schools SET status='inactive' WHERE slug='east'")
	both(valid, 422)
	f.exec("UPDATE core.schools SET status='active' WHERE slug='east'")
	for _, bad := range []string{"*", "invalid", archived.ID, west.ID, section, strings.ToUpper(section), strings.TrimPrefix(wikiB, "wiki.")} {
		both(wikiGrantRequest(editorTemplate, "", section, bad), 422)
	}
	op.do("POST", delegations, valid, 422)
	op.do("GET", strings.Replace(delegations, "east", "west", 1), "", 403)
	f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now()+interval '1 hour' WHERE username='member'")
	both(valid, 409)
	f.exec("UPDATE identity.users SET status='disabled',closure_effective_at=NULL WHERE username='member'")
	both(valid, 409)
	f.count(0, `SELECT count(*) FROM platform.audit_logs WHERE action='wiki.delegation.grant'`)
	f.count(0, `SELECT count(*) FROM platform.role_bindings WHERE module='wiki' AND group_id<>'*'`)
}

func TestWiki2bRevocationWhileWaiting(t *testing.T) {
	for _, barrier := range []string{"role", "user", "section", "binding"} {
		t.Run(barrier, func(t *testing.T) {
			t.Parallel()
			f := wikiPages(t)
			op, binding := f.delegator("*", "wiki.edit.trusted")
			section := f.rootPage.Section.ID
			path, body := delegations, grantReason(wikiGrantRequest(editorTemplate, "", section))
			want := 0
			var lock string
			switch barrier {
			case "role":
				lock = "SELECT id FROM platform.roles WHERE code='wiki_trusted_editor' FOR UPDATE"
			case "user":
				lock = "SELECT id FROM identity.users WHERE username='member' FOR NO KEY UPDATE"
			case "section":
				lock = "SELECT id FROM core.wiki_sections WHERE slug='guide' FOR UPDATE"
			case "binding":
				created := decode[wiki.WikiDelegationResult](t, f.root.do("POST", path, body, 200))
				path, body = revokeGrant, revokeRequest(created.Created[0].ID)
				lock = "SELECT id FROM platform.role_bindings WHERE group_id<>'*' FOR UPDATE"
				want = 1
			}
			ctx := t.Context()
			var result <-chan int
			err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, lock); err != nil {
					return err
				}
				result = requestStatus(op, "POST", path, body)
				f.waitBlocked(tx, 1)
				_, err := tx.Exec(ctx, "DELETE FROM platform.role_bindings WHERE id=$1", binding)
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := <-result; got != 403 {
				t.Fatal("revoked during "+barrier, got)
			}
			f.count(want, "SELECT count(*) FROM platform.role_bindings WHERE module='wiki' AND group_id<>'*'")
			f.count(want, "SELECT count(*) FROM platform.audit_logs WHERE action LIKE 'wiki.delegation.%'")
		})
	}
}

func TestWiki2bCampusAndBindingBoundary(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	a := f.root
	op, _ := f.delegator("main", "wiki.edit.trusted")
	id := f.rootPage.Section.ID
	req := wikiGrantRequest(editorTemplate, "main", id)
	general := decode[wiki.WikiDelegationResult](t, a.do("POST", delegations, wikiGrantRequest(editorTemplate, "", id), 200))
	other := decode[wiki.WikiDelegationResult](t, a.do("POST", delegations, wikiGrantRequest(moderatorTemplate, "main", id), 200))
	list := decode[wiki.WikiDelegations](t, op.do("GET", delegations, "", 200))
	if len(list.Bindings) != 1 || list.Bindings[0].CanRevoke || list.Bindings[0].Campus != "main" {
		t.Fatal(list)
	}
	view := decode[wiki.WikiDelegationPreview](t, op.do("POST", previewGrant, req, 200))
	if len(view.Existing) != 1 || view.Existing[0].Campus != "main" {
		t.Fatal(view)
	}
	created := decode[wiki.WikiDelegationResult](t, op.do("POST", delegations, grantReason(req), 200))
	if len(created.Bindings) != 2 || len(created.Created) != 1 || !created.Created[0].CanRevoke {
		t.Fatal(created)
	}
	op.do("POST", previewGrant, wikiGrantRequest(editorTemplate, "", id), 403)
	op.do("POST", delegations, grantReason(wikiGrantRequest(editorTemplate, "south", id)), 403)
	op.do("POST", revokeGrant, revokeRequest(general.Created[0].ID), 403)
	op.do("POST", revokeGrant, revokeRequest(other.Created[0].ID), 403)
	op.do("POST", revokeGrant, fmt.Sprintf(`{"binding_id":%q}`, created.Created[0].ID), 422)
	remaining := decode[wiki.WikiDelegationRevoked](t, op.do("POST", revokeGrant, revokeRequest(created.Created[0].ID), 200))
	if len(remaining.Remaining) != 1 || remaining.Remaining[0].ID != other.Created[0].ID {
		t.Fatal(remaining)
	}
	var role string
	if err := f.owner.QueryRow(t.Context(), "SELECT id::text FROM platform.roles WHERE code='wiki_trusted_editor'").Scan(&role); err != nil {
		t.Fatal(err)
	}
	wild := a.grant("member", role, wikiScope("east", "*", "*"))
	ordinary := a.grant("member", a.createRole("other_editor", "wiki.edit.trusted"), wikiScope("east", "*", "wiki."+id))
	west := decode[wiki.WikiSectionResult](t, a.do("POST", strings.Replace(wikiSections, "east", "west", 1), `{"slug":"west","names":{"zh-CN":"Other"}}`, 200))
	cross := a.grant("member", role, wikiScope("west", "*", "wiki."+west.ID))
	var missing string
	if err := f.owner.QueryRow(t.Context(), "SELECT uuidv7()::text").Scan(&missing); err != nil {
		t.Fatal(err)
	}
	westRevoke := strings.Replace(revokeGrant, "east", "west", 1)
	op.do("POST", westRevoke, revokeRequest(cross), 403)
	op.do("POST", westRevoke, revokeRequest(missing), 403)
	op.do("POST", revokeGrant, revokeRequest(missing), 404)
	for _, denied := range []string{wild, ordinary, cross} {
		a.do("POST", revokeGrant, revokeRequest(denied), 403)
		f.count(1, "SELECT count(*) FROM platform.role_bindings WHERE id=$1", denied)
	}
	if got := decode[wiki.WikiDelegations](t, a.do("GET", delegations, "", 200)); len(got.Bindings) != 2 {
		t.Fatal(got)
	}
}

func TestWiki2bRevokeAuthorizationBeforeReplay(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	op, east := f.delegator("*", "wiki.edit.trusted")
	grant := wikiGrantRequest(editorTemplate, "", f.rootPage.Section.ID, f.child.Section.ID)
	result := decode[wiki.WikiDelegationResult](t, f.root.do("POST", delegations, grant, 200))
	revoke := delegationKey(op, "revoke-changed-body")
	revoke.do("POST", revokeGrant, revokeRequest(result.Created[0].ID), 200)
	changed := revokeRequest(result.Created[1].ID)
	revoke.do("POST", revokeGrant, changed, 409)

	f.exec("UPDATE identity.users SET status='closing', closure_effective_at=now()+interval '1 hour' WHERE username='wiki_operator'")
	revoke.do("POST", revokeGrant, changed, 403)
	f.exec("UPDATE identity.users SET status='active', closure_effective_at=NULL WHERE username='wiki_operator'")
	// Retain the route permission in another school so the handler must recheck east.
	f.root.grant("wiki_operator", f.root.createRole("west_delegate", "wiki.delegate"), wikiScope("west", "*", "*"))
	f.root.do("DELETE", "admin/bindings/"+east, "", 204)
	revoke.do("POST", revokeGrant, changed, 403)
	f.count(1, "SELECT count(*) FROM platform.role_bindings WHERE id=$1", result.Created[1].ID)
	f.count(1, "SELECT count(*) FROM platform.audit_logs WHERE action='wiki.delegation.revoke'")
}

func TestWiki2bPartialRevocationAndReplay(t *testing.T) {
	t.Parallel()
	f := wikiPages(t)
	a := f.root
	op, _ := f.delegator("main")
	id := f.rootPage.Section.ID
	body := wikiGrantRequest(moderatorTemplate, "main", id)
	// wiki.delegate alone, or only one of the two moderator permissions, is insufficient.
	op.do("POST", previewGrant, body, 403)
	op.do("POST", delegations, grantReason(body), 403)
	a.grant("wiki_operator", a.createRole("moderate", "wiki.moderate"), wikiScope("east", "main", "*"))
	op.do("POST", previewGrant, body, 403)
	decision := a.grant("wiki_operator", a.createRole("decide", "moderation.decide"), wikiScope("east", "main", "wiki."+id))
	op.do("POST", previewGrant, wikiGrantRequest(moderatorTemplate, "main", id, f.child.Section.ID), 403)
	first := delegationKey(op, "partial-grant")
	grant := decode[wiki.WikiDelegationResult](t, first.do("POST", delegations, grantReason(body), 200))
	// The actor retains wiki.delegate and can still list the binding, but cannot
	// replay the grant or revoke it without the full template permission set.
	a.do("DELETE", "admin/bindings/"+decision, "", 204)
	first.do("POST", delegations, grantReason(body), 403)
	// Missing a template permission must fail without waiting for either lock.
	ctx := t.Context()
	err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT id FROM platform.roles WHERE code='wiki_section_moderator' FOR UPDATE"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT id FROM identity.users WHERE username='member' FOR NO KEY UPDATE"); err != nil {
			return err
		}
		select {
		case got := <-requestStatus(op, "POST", revokeGrant, revokeRequest(grant.Created[0].ID)):
			if got != 403 {
				return fmt.Errorf("expected 403 before locking, got %d", got)
			}
			return nil
		case <-time.After(5 * time.Second):
			return fmt.Errorf("unauthorized revoke waited for the role or target user lock")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	list := decode[wiki.WikiDelegations](t, op.do("GET", delegations, "", 200))
	if len(list.Bindings) != 1 || list.Bindings[0].CanRevoke {
		t.Fatal(list)
	}
	a.grant("wiki_operator", a.createRole("decide_again", "moderation.decide"), wikiScope("east", "main", "*"))
	remove := delegationKey(op, "partial-revoke")
	request := revokeRequest(grant.Created[0].ID)
	remove.do("POST", revokeGrant, request, 200)
	f.exec(`DELETE FROM platform.role_bindings b USING platform.roles r WHERE r.id=b.role_id AND r.code='decide_again'`)
	remove.do("POST", revokeGrant, request, 403)
	f.count(1, "SELECT count(*) FROM platform.audit_logs WHERE action='wiki.delegation.revoke'")
}

func TestWiki2bConcurrentDuplicateAndClosure(t *testing.T) {
	for _, closing := range []bool{false, true} {
		t.Run(fmt.Sprintf("closing_%t", closing), func(t *testing.T) {
			t.Parallel()
			f := wikiPages(t)
			op, _ := f.delegator("*", "wiki.edit.trusted")
			body := grantReason(wikiGrantRequest(editorTemplate, "", f.child.Section.ID, f.rootPage.Section.ID))
			ctx := t.Context()
			var first, second <-chan int
			err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, "SELECT id FROM identity.users WHERE username='member' FOR NO KEY UPDATE"); err != nil {
					return err
				}
				first = requestStatus(op, "POST", delegations, body)
				f.waitBlocked(tx, 1)
				second = requestStatus(op, "POST", delegations, body)
				f.waitBlocked(tx, 2)
				if closing {
					_, err := tx.Exec(ctx, "UPDATE identity.users SET status='closing',closure_effective_at=now()+interval '1 hour' WHERE username='member'")
					return err
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			want, rows := 200, 2
			if closing {
				want, rows = 409, 0
			}
			if x, y := <-first, <-second; x != want || y != want {
				t.Fatal(x, y)
			}
			f.count(rows, "SELECT count(*) FROM platform.role_bindings WHERE module='wiki' AND group_id<>'*'")
			f.count(rows, "SELECT count(*) FROM platform.audit_logs WHERE action='wiki.delegation.grant'")
			f.count(rows, deliveryJobs+" AND args->>'title_key'='system.role_granted' AND args->>'owner_id'=(SELECT id::text FROM identity.users WHERE username='member')")
		})
	}
}
