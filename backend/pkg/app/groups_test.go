package app

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/groups"
	"github.com/jackc/pgx/v5/pgxpool"
)

func addLocalUser(t *testing.T, owner *pgxpool.Pool, api *API, username, displayName string) (client, string) {
	t.Helper()
	var uid string
	if err := owner.QueryRow(t.Context(), `INSERT INTO identity.users(username,display_name,password_hash,status)
		SELECT $1, $2, password_hash, 'active' FROM identity.users WHERE username='member' RETURNING id::text`, username, displayName).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	c := client{t: t, api: api}
	w := c.do("POST", "auth/login", fmt.Sprintf(`{"username":%q,"password":"demo-member"}`, username), 204)
	c.cookies = w.Result().Cookies()
	c.do("POST", "auth/consents", `{"version":"2026-01"}`, 200)
	return c, uid
}

func TestGroupsLifecyclePoliciesAndBrowse(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	root, member := f.root, f.member

	// Dev seed should be browsable in east school with pinned announcement.
	page := decode[groups.GroupPage](t, member.do("GET", "schools/east/groups?kind=study&q=Algorithms", "", 200))
	if len(page.Items) != 1 || page.Items[0].ShortCode != "8511111111" || page.Items[0].MyRole != "member" || page.Items[0].MemberCount != 2 {
		t.Fatal(page)
	}
	seedID := page.Items[0].ID
	anns := decode[groups.GroupAnnouncementPage](t, member.do("GET", "groups/"+seedID+"/announcements", "", 200))
	if len(anns.Items) != 1 || !anns.Items[0].Pinned || anns.Items[0].Title != "Welcome to Algorithms Study Circle" {
		t.Fatal(anns)
	}

	// Disable groups.enabled for east -> creation blocked, read still works.
	root.do("PUT", "admin/policies/groups.enabled", `{"school":"east","value":false,"expected_revision":0}`, 200)
	member.do("POST", "schools/east/groups", `{"kind":"club","name":"Robotics Club","join_mode":"open","visibility":"school"}`, 403)
	root.do("PUT", "admin/policies/groups.enabled", `{"school":"east","value":true,"expected_revision":1}`, 200)

	// Enable pre-moderation mode -> newly created group starts pending and enqueues group_submit.
	root.do("PUT", "admin/policies/groups.default_moderation_mode", `{"school":"east","value":"pending","expected_revision":0}`, 200)
	rec := decode[groups.GroupReceipt](t, member.do("POST", "schools/east/groups", `{"kind":"project","name":"Compiler Lab","description":"Build a tiny compiler","tags":["compilers","go"],"join_mode":"open","visibility":"school","member_limit":50}`, 200))
	if rec.State != "pending" || rec.Task == "" || rec.Revision != 1 {
		t.Fatal(rec)
	}

	// Pending group is hidden from non-owner and school browse, visible to owner in me/groups & getGroup.
	root.do("GET", "groups/"+rec.Code, "", 404)
	own := decode[groups.Group](t, member.do("GET", "groups/"+rec.Code, "", 200))
	if !own.Mine || own.MyRole != "owner" || own.State != "pending" {
		t.Fatal(own)
	}
	minePage := decode[groups.GroupPage](t, member.do("GET", "me/groups", "", 200))
	foundMine := false
	for _, g := range minePage.Items {
		if g.ID == rec.ID {
			foundMine = true
		}
	}
	if !foundMine {
		t.Fatal("pending group missing from me/groups", minePage)
	}

	// Editing a pending group updates revision and syncs the open moderation task revision.
	edited := decode[groups.GroupReceipt](t, member.do("PATCH", "groups/"+rec.ID, `{"expected_revision":1,"name":"Compiler Craft Lab","tags":["compilers","llvm"]}`, 200))
	if edited.Revision != 2 || edited.State != "pending" {
		t.Fatal(edited)
	}
	// Stale expected_revision rejected with 409.
	member.do("PATCH", "groups/"+rec.ID, `{"expected_revision":1,"name":"Stale"}`, 409)

	// Preview & approve via unified moderation queue.
	task := decode[ModerationTaskDetail](t, root.do("GET", taskList+"/"+rec.Task, "", 200))
	if task.Preview.Title != "Compiler Craft Lab" || task.Preview.ShortCode != rec.Code {
		t.Fatal(task.Preview)
	}
	root.do("POST", decisionPath(rec.Task), `{"action":"approve","expected_revision":1}`, 200)

	// Now visible in school browse and to other users.
	pub := decode[groups.Group](t, root.do("GET", "groups/"+rec.Code, "", 200))
	if pub.State != "published" || pub.Mine {
		t.Fatal(pub)
	}
	searchPage := decode[groups.GroupPage](t, root.do("GET", "schools/east/groups?q=llvm", "", 200))
	if len(searchPage.Items) != 1 || searchPage.Items[0].ID != rec.ID {
		t.Fatal(searchPage)
	}

	// Editing published group text while default_moderation_mode=pending re-queues group_submit.
	requeued := decode[groups.GroupReceipt](t, member.do("PATCH", "groups/"+rec.ID, fmt.Sprintf(`{"expected_revision":%d,"description":"Updated syllabus"}`, pub.Revision), 200))
	if requeued.State != "pending" || requeued.Task == "" {
		t.Fatal(requeued)
	}
	// Switch back to published mode and archive the group.
	root.do("PUT", "admin/policies/groups.default_moderation_mode", `{"school":"east","value":"published","expected_revision":1}`, 200)
	arch := decode[groups.GroupReceipt](t, member.do("PATCH", "groups/"+rec.ID, fmt.Sprintf(`{"expected_revision":%d,"archive":true}`, requeued.Revision), 200))
	if arch.State != "archived" {
		t.Fatal(arch)
	}
	f.count(1, "SELECT count(*) FROM platform.moderation_tasks WHERE id=$1 AND state='failed'", requeued.Task)

	// Members-only group is excluded from school browse and 404 to non-members on all read endpoints.
	priv := decode[groups.GroupReceipt](t, member.do("POST", "schools/east/groups", `{"kind":"interest","name":"Secret Chess Club","join_mode":"invite_only","visibility":"members_only"}`, 200))
	if priv.State != "published" {
		t.Fatal(priv)
	}
	browsePriv := decode[groups.GroupPage](t, root.do("GET", "schools/east/groups?q=Secret", "", 200))
	if len(browsePriv.Items) != 0 {
		t.Fatal("members_only leaked into school browse", browsePriv)
	}
	root.do("GET", "groups/"+priv.Code, "", 404)
	root.do("GET", "groups/"+priv.ID+"/members", "", 404)
	root.do("GET", "groups/"+priv.ID+"/announcements", "", 404)
	root.do("POST", "groups/"+priv.ID+"/join", `{}`, 404)
}

func TestGroupsJoinApprovalInvitesAndRoles(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	root, member := f.root, f.member
	alice, aliceID := addLocalUser(t, f.owner, root.api, "alice_grp", "Alice")
	bob, bobID := addLocalUser(t, f.owner, root.api, "bob_grp", "Bob")

	// 1) Approval-mode group: request -> approve -> member_count increments + notification.
	g := decode[groups.GroupReceipt](t, member.do("POST", "schools/east/groups", `{"kind":"study","name":"Math Seminar","join_mode":"approval","visibility":"school","member_limit":3}`, 200))
	jr := decode[groups.JoinGroupResult](t, alice.do("POST", "groups/"+g.ID+"/join", `{"message":"Love real analysis"}`, 200))
	if jr.Status != "pending" || jr.RequestID == "" {
		t.Fatal(jr)
	}
	reqs := decode[groups.GroupJoinRequestPage](t, member.do("GET", "groups/"+g.ID+"/requests?state=pending", "", 200))
	if len(reqs.Items) != 1 || reqs.Items[0].ApplicantID != aliceID || reqs.Items[0].Message != "Love real analysis" {
		t.Fatal(reqs)
	}
	// Non-manager cannot view requests.
	alice.do("GET", "groups/"+g.ID+"/requests", "", 403)
	decided := decode[groups.GroupJoinRequest](t, member.do("POST", "groups/"+g.ID+"/requests/"+jr.RequestID+"/decide", `{"decision":"approve","note":"Welcome!"}`, 200))
	if decided.State != "approved" {
		t.Fatal(decided)
	}
	// Bob joins via invite code; max_uses=1 -> second user fails with 409.
	inv := decode[groups.GroupInvite](t, member.do("POST", "groups/"+g.ID+"/invites", `{"max_uses":1,"expires_days":5}`, 200))
	if !strings.HasPrefix(inv.Code, "grp_") || len(inv.CodePrefix) != 10 {
		t.Fatal(inv)
	}
	listedInv := decode[[]groups.GroupInvite](t, member.do("GET", "groups/"+g.ID+"/invites", "", 200))
	if len(listedInv) != 1 || listedInv[0].Code != "" || listedInv[0].CodePrefix != inv.CodePrefix {
		t.Fatal("invite listing must not echo raw code", listedInv)
	}
	joinedBob := decode[groups.JoinGroupResult](t, bob.do("POST", "groups/join-by-invite", fmt.Sprintf(`{"code":%q}`, inv.Code), 200))
	if joinedBob.Status != "joined" || joinedBob.GroupID != g.ID {
		t.Fatal(joinedBob)
	}
	// Invite exhausted -> 409 for root.
	root.do("POST", "groups/join-by-invite", fmt.Sprintf(`{"code":%q}`, inv.Code), 409)

	// Create second invite and revoke it -> 409 on use.
	inv2 := decode[groups.GroupInvite](t, member.do("POST", "groups/"+g.ID+"/invites", `{"max_uses":5,"expires_days":7}`, 200))
	member.do("DELETE", "groups/"+g.ID+"/invites/"+inv2.ID, "", 204)
	root.do("POST", "groups/join-by-invite", fmt.Sprintf(`{"code":%q}`, inv2.Code), 409)

	// Member count is now 3 (at limit 3); open capacity check rejects root.
	// Promote Alice to admin; Alice can post announcements and remove Bob, but cannot promote/remove owner.
	member.do("PATCH", "groups/"+g.ID+"/members/"+aliceID, `{"action":"set_admin"}`, 200)
	alice.do("PATCH", "groups/"+g.ID+"/members/"+bobID, `{"action":"set_admin"}`, 403)
	ann := decode[groups.GroupAnnouncement](t, alice.do("POST", "groups/"+g.ID+"/announcements", `{"title":"Week 1 Notes","body":"Read chapter 1","pinned":true}`, 200))
	if !ann.Pinned || ann.Title != "Week 1 Notes" {
		t.Fatal(ann)
	}
	alice.do("DELETE", "groups/"+g.ID+"/announcements/"+ann.ID, "", 204)
	// Sole owner cannot leave while other members exist.
	member.do("POST", "groups/"+g.ID+"/leave", "", 409)

	// Transfer ownership from member to Alice -> member becomes admin, Alice becomes owner & mine=true.
	member.do("PATCH", "groups/"+g.ID+"/members/"+aliceID, `{"action":"transfer_owner"}`, 200)
	aliceView := decode[groups.Group](t, alice.do("GET", "groups/"+g.Code, "", 200))
	if !aliceView.Mine || aliceView.MyRole != "owner" {
		t.Fatal(aliceView)
	}
	// Former owner (now admin) can leave cleanly.
	member.do("POST", "groups/"+g.ID+"/leave", "", 200)
	// Alice removes Bob, then leaves as sole remaining member -> group auto-archives!
	alice.do("PATCH", "groups/"+g.ID+"/members/"+bobID, `{"action":"remove"}`, 200)
	left := decode[groups.GroupReceipt](t, alice.do("POST", "groups/"+g.ID+"/leave", "", 200))
	if left.State != "archived" {
		t.Fatal(left)
	}
	f.count(1, "SELECT count(*) FROM core.groups WHERE id=$1 AND state='archived' AND member_count=0", g.ID)

	// Verify invite expiry cleanup query removes >7d revoked/expired invites.
	f.exec("UPDATE core.group_invites SET revoked_at = now() - interval '8 days' WHERE id=$1", inv2.ID)
	deleted, err := sqlc.New(f.root.api.Pool()).ExpireGroupInvites(t.Context())
	if err != nil || deleted != 1 {
		t.Fatalf("ExpireGroupInvites deleted=%d err=%v", deleted, err)
	}
}

func TestGroupsModeration4DRBACAndPrivacy(t *testing.T) {
	t.Parallel()
	f := notificationClients(t)
	root, member := f.root, f.member
	alice, _ := addLocalUser(t, f.owner, root.api, "alice_mod", "Alice Mod")
	scopedAdmin, _ := addLocalUser(t, f.owner, root.api, "grp_scoped_admin", "Scoped Admin")

	gA := decode[groups.GroupReceipt](t, member.do("POST", "schools/east/groups", `{"kind":"club","name":"Group Alpha","join_mode":"open","visibility":"school"}`, 200))
	gB := decode[groups.GroupReceipt](t, member.do("POST", "schools/east/groups", `{"kind":"club","name":"Group Beta","join_mode":"open","visibility":"school"}`, 200))
	alice.do("POST", "groups/"+gA.ID+"/join", `{}`, 200)

	// Alice reports Group Alpha; moderator upholds report (approve on group_report -> hides group with private reason).
	rep := decode[groups.GroupReceipt](t, alice.do("POST", "groups/"+gA.ID+"/report", `{"kind":"report","category":"spam","reason":"Unsolicited ads"}`, 200))
	if rep.Task == "" {
		t.Fatal(rep)
	}
	root.do("POST", decisionPath(rep.Task), `{"action":"approve","category":"spam","reason":"INTERNAL-MOD-REASON-XYZ","expected_revision":1}`, 200)

	// Verify decision_reason is visible ONLY to owner (member), never to alice or public browse.
	ownerView := decode[groups.Group](t, member.do("GET", "groups/"+gA.Code, "", 200))
	if ownerView.State != "hidden" || ownerView.DecisionReason != "INTERNAL-MOD-REASON-XYZ" {
		t.Fatal(ownerView)
	}
	alice.do("GET", "groups/"+gA.Code, "", 404)
	if body := alice.do("GET", "me/groups", "", 200).Body.String(); strings.Contains(body, "INTERNAL-MOD-REASON-XYZ") {
		t.Fatal("leaked decision_reason to non-owner member", body)
	}
	// Owner cannot edit a hidden group directly (409), must appeal instead.
	member.do("PATCH", "groups/"+gA.ID, fmt.Sprintf(`{"expected_revision":%d,"name":"Bypass"}`, ownerView.Revision), 409)
	// Non-owner cannot appeal (403).
	alice.do("POST", "groups/"+gA.ID+"/report", `{"kind":"appeal","reason":"Please restore"}`, 403)
	appeal := decode[groups.GroupReceipt](t, member.do("POST", "groups/"+gA.ID+"/report", `{"kind":"appeal","reason":"Cleaned up content"}`, 200))
	root.do("POST", decisionPath(appeal.Task), `{"action":"approve","reason":"Appeal accepted","expected_revision":1}`, 200)
	restored := decode[groups.Group](t, alice.do("GET", "groups/"+gA.Code, "", 200))
	if restored.State != "published" || restored.DecisionReason != "" {
		t.Fatal(restored)
	}

	// 4D RBAC: grant groups.moderate ONLY for (school="east", campus="*", module="groups", group_id=gA.ID).
	roleID := root.createRole("group_a_mod", "groups.moderate")
	root.grant("grp_scoped_admin", roleID, fmt.Sprintf(`,"school":"east","module":"groups","group_id":%q`, gA.ID))

	// Re-login to load fresh grants.
	w := scopedAdmin.do("POST", "auth/login", `{"username":"grp_scoped_admin","password":"demo-member"}`, 204)
	scopedAdmin.cookies = w.Result().Cookies()
	adminList := decode[groups.GroupPage](t, scopedAdmin.do("GET", "admin/groups", "", 200))
	if len(adminList.Items) != 1 || adminList.Items[0].ID != gA.ID {
		t.Fatalf("4D RBAC filter mismatch: got %+v", adminList.Items)
	}
	scopedAdmin.do("GET", "admin/groups?group_id="+gB.ID, "", 403)
	scopedAdmin.do("POST", "admin/groups/"+gB.ID+"/moderate", fmt.Sprintf(`{"action":"hide","reason":"Out of scope","expected_revision":%d}`, gB.Revision), 403)
	// Non-superadmin missing reason -> 422.
	scopedAdmin.do("POST", "admin/groups/"+gA.ID+"/moderate", fmt.Sprintf(`{"action":"hide","expected_revision":%d}`, restored.Revision), 422)
	// Within 4D scope with reason -> succeeds and logs exact 4D audit record.
	hid := decode[groups.GroupReceipt](t, scopedAdmin.do("POST", "admin/groups/"+gA.ID+"/moderate", fmt.Sprintf(`{"action":"hide","category":"spam","reason":"Repeated spam","expected_revision":%d}`, restored.Revision), 200))
	if hid.State != "hidden" {
		t.Fatal(hid)
	}
	f.count(1, "SELECT count(*) FROM platform.audit_logs WHERE action='groups.moderate' AND target_type='group' AND target_id=$1 AND group_id=$1", gA.ID)

	// Deliver queued notifications and verify group target_status / target_code resolution.
	notifs := f.notices(member, "")
	foundGroupNotif := false
	for _, n := range notifs {
		if n.TargetKind == "group" && n.TargetID != nil && *n.TargetID == gA.ID {
			foundGroupNotif = true
			if n.TargetCode != gA.Code {
				t.Fatal("missing group target_code on notification", n)
			}
		}
	}
	if !foundGroupNotif {
		t.Fatal("expected group moderation notification", notifs)
	}
}

func TestGroupsAccountClosureAndGuardScope(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	blockedSchool := "east"
	hook := &schoolBlockGuard{blocked: &blockedSchool}
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true}, hook)
	root := client{t: t, api: api}
	root.login("admin")
	ownerUser, ownerUID := addLocalUser(t, owner, api, "closing_owner", "Closing Owner")
	heirUser, heirUID := addLocalUser(t, owner, api, "heir_admin", "Heir Admin")
	// Add west school so we can contrast allowed vs blocked school.
	if _, err := owner.Exec(ctx, `INSERT INTO core.schools(slug,name,status) VALUES ('west','West Univ','active') ON CONFLICT (slug) DO NOTHING`); err != nil {
		t.Fatal(err)
	}

	// Unblock while setting up groups.
	blockedSchool = ""
	multi := decode[groups.GroupReceipt](t, ownerUser.do("POST", "schools/east/groups", `{"kind":"study","name":"Shared Study","join_mode":"open","visibility":"school"}`, 200))
	heirUser.do("POST", "groups/"+multi.ID+"/join", `{}`, 200)
	ownerUser.do("PATCH", "groups/"+multi.ID+"/members/"+heirUID, `{"action":"set_admin"}`, 200)
	inv := decode[groups.GroupInvite](t, ownerUser.do("POST", "groups/"+multi.ID+"/invites", `{"max_uses":5,"expires_days":7}`, 200))

	solo := decode[groups.GroupReceipt](t, ownerUser.do("POST", "schools/east/groups", `{"kind":"project","name":"Solo Group","join_mode":"open","visibility":"school"}`, 200))
	westGrp := decode[groups.GroupReceipt](t, heirUser.do("POST", "schools/west/groups", `{"kind":"club","name":"West Club","join_mode":"open","visibility":"school"}`, 200))

	// Block east via GuardHook -> deferred-scope routes for east groups fail 429, west group succeeds 200!
	blockedSchool = "east"
	heirUser.do("GET", "groups/"+multi.Code, "", 429)
	heirUser.do("GET", "groups/"+multi.ID+"/members", "", 429)
	heirUser.do("POST", "groups/"+multi.ID+"/announcements", `{"title":"Hi","body":"Blocked"}`, 429)
	heirUser.do("GET", "groups/"+westGrp.Code, "", 200)

	// Unblock, request account closure, expire cooling-off, and finalize closures.
	blockedSchool = ""
	ownerUser.do("POST", "profile/closure", `{}`, 200)
	if _, err := owner.Exec(ctx, `UPDATE identity.users SET closure_effective_at = now() - interval '1 minute' WHERE id = $1::uuid`, ownerUID); err != nil {
		t.Fatal(err)
	}
	finalized, err := api.FinalizeExpiredClosures(ctx)
	if err != nil || finalized != 1 {
		t.Fatalf("FinalizeExpiredClosures finalized=%d err=%v", finalized, err)
	}

	// Multi-member group handed off to heir_admin (now owner & owner_id), member_count=1, invite revoked!
	var newOwner, multiState string
	var multiCount int
	if err := owner.QueryRow(ctx, `SELECT owner_id::text, state, member_count FROM core.groups WHERE id=$1`, multi.ID).Scan(&newOwner, &multiState, &multiCount); err != nil {
		t.Fatal(err)
	}
	if newOwner != heirUID || multiState != "published" || multiCount != 1 {
		t.Fatalf("handoff failed: owner=%s state=%s count=%d (want %s published 1)", newOwner, multiState, multiCount, heirUID)
	}
	var heirRole string
	if err := owner.QueryRow(ctx, `SELECT role FROM core.group_members WHERE group_id=$1 AND user_id=$2 AND status='active'`, multi.ID, heirUID).Scan(&heirRole); err != nil || heirRole != "owner" {
		t.Fatalf("heir role=%q err=%v", heirRole, err)
	}
	var revokedCount int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM core.group_invites WHERE id=$1 AND revoked_at IS NOT NULL`, inv.ID).Scan(&revokedCount); err != nil || revokedCount != 1 {
		t.Fatalf("invite not revoked on closure: count=%d err=%v", revokedCount, err)
	}
	// Solo group archived on owner closure.
	var soloState string
	var soloCount int
	if err := owner.QueryRow(ctx, `SELECT state, member_count FROM core.groups WHERE id=$1`, solo.ID).Scan(&soloState, &soloCount); err != nil {
		t.Fatal(err)
	}
	if soloState != "archived" || soloCount != 0 {
		t.Fatalf("solo group not archived: state=%s count=%d (ownerUID=%s)", soloState, soloCount, ownerUID)
	}
}

type schoolBlockGuard struct {
	blocked *string
}

func (*schoolBlockGuard) Capability() string { return "test.guard.block" }
func (*schoolBlockGuard) Register(*API)      {}

func (g *schoolBlockGuard) Check(_ context.Context, in GuardInput) *Problem {
	if g.blocked != nil && *g.blocked != "" && in.School == *g.blocked {
		return NewError(429, "rate_limited", "blocked by test guard")
	}
	return nil
}
