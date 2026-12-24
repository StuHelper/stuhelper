package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/groups"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5/pgxpool"
)

func addLocalUser(t *testing.T, owner *pgxpool.Pool, api *API, username, displayName string) (client, string) {
	t.Helper()
	var uid string
	if err := owner.QueryRow(t.Context(), `INSERT INTO identity.users(username,display_name,avatar_url,password_hash,status)
		SELECT $1, $2, 'https://example.org/' || $1 || '.png', password_hash, 'active' FROM identity.users WHERE username='member' RETURNING id::text`, username, displayName).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	c := client{t: t, api: api}
	w := c.do("POST", "auth/login", fmt.Sprintf(`{"username":%q,"password":"demo-member"}`, username), 204)
	c.cookies = w.Result().Cookies()
	c.do("POST", "auth/consents", `{"version":"2026-01"}`, 200)
	return c, uid
}

func TestGroupsLifecyclePoliciesModerationAndTasks(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	root, member := f.root, f.member

	// H08: PeriodicJobRegistrar interface and expire_group_invites periodic registration.
	var registrar PeriodicJobRegistrar = &groups.Extension{}
	pjobs, _ := registrar.PeriodicJobs()
	if len(pjobs) != 1 {
		t.Fatalf("expected 1 periodic job, got %d", len(pjobs))
	}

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

	// H07: getGroup MUST return Cache-Control: no-store and no ETag.
	detRes := member.do("GET", "groups/8511111111", "", 200)
	if !strings.Contains(detRes.Header().Get("Cache-Control"), "no-store") || detRes.Header().Get("ETag") != "" {
		t.Fatalf("getGroup caching violation: cc=%q etag=%q", detRes.Header().Get("Cache-Control"), detRes.Header().Get("ETag"))
	}

	// Disable groups.enabled for east -> creation blocked.
	root.do("PUT", "admin/policies/groups.enabled", `{"school":"east","value":false,"expected_revision":0}`, 200)
	member.do("POST", "schools/east/groups", `{"kind":"club","name":"Robotics Club","join_mode":"open","visibility":"school"}`, 403)
	root.do("PUT", "admin/policies/groups.enabled", `{"school":"east","value":true,"expected_revision":1}`, 200)

	// Enable pre-moderation mode -> newly created group starts pending and enqueues group_submit.
	root.do("PUT", "admin/policies/groups.default_moderation_mode", `{"school":"east","value":"pending","expected_revision":0}`, 200)
	rec := decode[groups.GroupReceipt](t, member.do("POST", "schools/east/groups", `{"kind":"project","name":"Compiler Lab","description":"Build a tiny compiler","tags":["compilers","go"],"join_mode":"open","visibility":"school","member_limit":50}`, 200))
	if rec.State != "pending" || rec.Task == "" || rec.Revision != 1 {
		t.Fatal(rec)
	}

	// B04: Owner CANNOT archive a pending group (409).
	member.do("PATCH", "groups/"+rec.ID, `{"expected_revision":1,"archive":true}`, 409)

	// Pending group hidden from non-owner, visible to owner in me/groups & getGroup (no-store).
	root.do("GET", "groups/"+rec.Code, "", 404)
	own := decode[groups.Group](t, member.do("GET", "groups/"+rec.Code, "", 200))
	if !own.Mine || own.MyRole != "owner" || own.State != "pending" {
		t.Fatal(own)
	}

	// B03: Editing a pending group increments BOTH group revision AND moderation task revision!
	edited := decode[groups.GroupReceipt](t, member.do("PATCH", "groups/"+rec.ID, `{"expected_revision":1,"name":"Compiler Craft Lab","tags":["compilers","llvm"]}`, 200))
	if edited.Revision != 2 || edited.State != "pending" {
		t.Fatal(edited)
	}
	// Stale group revision rejected with 409.
	member.do("PATCH", "groups/"+rec.ID, `{"expected_revision":1,"name":"Stale"}`, 409)
	// Stale moderation task revision (1) MUST return 409 Conflict!
	root.do("POST", decisionPath(rec.Task), `{"action":"approve","expected_revision":1}`, 409)

	// Re-fetch moderation task -> revision is now 2, preview shows updated title -> approve succeeds!
	task := decode[moderation.TaskDetail](t, root.do("GET", taskList+"/"+rec.Task, "", 200))
	if task.Revision != 2 || task.Preview.Title != "Compiler Craft Lab" || task.Preview.ShortCode != rec.Code {
		t.Fatal(task)
	}
	root.do("POST", decisionPath(rec.Task), `{"action":"approve","expected_revision":2}`, 200)

	// Now visible in school browse.
	pub := decode[groups.Group](t, root.do("GET", "groups/"+rec.Code, "", 200))
	if pub.State != "published" || pub.Mine {
		t.Fatal(pub)
	}

	// M02: Report published group, then edit text while default_moderation_mode=pending ->
	// open group_report task is synced (not stuck at stale target_revision!) AND group_submit is enqueued.
	rep := decode[groups.GroupReceipt](t, root.do("POST", "groups/"+rec.ID+"/report", `{"kind":"report","category":"spam","reason":"Check text"}`, 200))
	requeued := decode[groups.GroupReceipt](t, member.do("PATCH", "groups/"+rec.ID, fmt.Sprintf(`{"expected_revision":%d,"description":"Updated syllabus"}`, pub.Revision), 200))
	if requeued.State != "pending" || requeued.Task == "" {
		t.Fatal(requeued)
	}
	// Old report revision 1 fails with 409; refreshed revision 2 can be dismissed cleanly!
	root.do("POST", decisionPath(rep.Task), `{"action":"reject","expected_revision":1}`, 409)
	repTask := decode[moderation.TaskDetail](t, root.do("GET", taskList+"/"+rep.Task, "", 200))
	if repTask.Revision != 2 {
		t.Fatalf("expected synced report task revision 2, got %d", repTask.Revision)
	}
	root.do("POST", decisionPath(rep.Task), `{"action":"reject","expected_revision":2}`, 200)
	// Approve re-queued submission -> published again, then archive published group.
	root.do("POST", decisionPath(requeued.Task), `{"action":"approve","expected_revision":1}`, 200)
	pub2 := decode[groups.Group](t, root.do("GET", "groups/"+rec.Code, "", 200))
	// Report published group, then archive it -> B04: open report stays actionable on archived group!
	repArch := decode[groups.GroupReceipt](t, root.do("POST", "groups/"+rec.ID+"/report", `{"kind":"report","category":"spam","reason":"Report before archive"}`, 200))
	root.do("PUT", "admin/policies/groups.default_moderation_mode", `{"school":"east","value":"published","expected_revision":1}`, 200)
	arch := decode[groups.GroupReceipt](t, member.do("PATCH", "groups/"+rec.ID, fmt.Sprintf(`{"expected_revision":%d,"archive":true}`, pub2.Revision), 200))
	if arch.State != "archived" {
		t.Fatal(arch)
	}
	repArchDetail := decode[moderation.TaskDetail](t, root.do("GET", taskList+"/"+repArch.Task, "", 200))
	if repArchDetail.Revision != 2 {
		t.Fatalf("expected archived report synced to revision 2, got %d", repArchDetail.Revision)
	}
	// Uphold report on archived group -> transitions archived -> hidden!
	root.do("POST", decisionPath(repArch.Task), `{"action":"approve","category":"spam","reason":"Hidden even after archive","expected_revision":2}`, 200)
	hidView := decode[groups.Group](t, member.do("GET", "groups/"+rec.Code, "", 200))
	if hidView.State != "hidden" {
		t.Fatal(hidView)
	}
	// B04: Owner CANNOT archive a hidden group to bypass moderation!
	member.do("PATCH", "groups/"+rec.ID, fmt.Sprintf(`{"expected_revision":%d,"archive":true}`, hidView.Revision), 409)

	// Members-only group excluded from school browse and 404 to non-members on all read endpoints.
	priv := decode[groups.GroupReceipt](t, member.do("POST", "schools/east/groups", `{"kind":"interest","name":"Secret Chess Club","join_mode":"invite_only","visibility":"members_only"}`, 200))
	browsePriv := decode[groups.GroupPage](t, root.do("GET", "schools/east/groups?q=Secret", "", 200))
	if len(browsePriv.Items) != 0 {
		t.Fatal("members_only leaked into school browse", browsePriv)
	}
	root.do("GET", "groups/"+priv.Code, "", 404)
	root.do("GET", "groups/"+priv.ID+"/members", "", 404)
	root.do("GET", "groups/"+priv.ID+"/announcements", "", 404)
	root.do("POST", "groups/"+priv.ID+"/join", `{}`, 404)
}

func TestGroupsInvitesReplaySecurityRolesAndConcurrency(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	root, member := f.root, f.member
	alice, aliceID := addLocalUser(t, f.owner, root.api, "alice_grp", "Alice")
	bob, bobID := addLocalUser(t, f.owner, root.api, "bob_grp", "Bob")
	carol, _ := addLocalUser(t, f.owner, root.api, "carol_grp", "Carol")

	// Approval group with room for 50 members so invite exhaustion is tested independently of member_limit.
	g := decode[groups.GroupReceipt](t, member.do("POST", "schools/east/groups", `{"kind":"study","name":"Math Seminar","join_mode":"approval","visibility":"school","member_limit":50}`, 200))
	jr := decode[groups.JoinGroupResult](t, alice.do("POST", "groups/"+g.ID+"/join", `{"message":"Love real analysis"}`, 200))
	if jr.Status != "pending" || jr.RequestID == "" {
		t.Fatal(jr)
	}
	// L01: Decide returns clean JoinRequestDecisionReceipt.
	decided := decode[groups.JoinRequestDecisionReceipt](t, member.do("POST", "groups/"+g.ID+"/requests/"+jr.RequestID+"/decide", `{"decision":"approve","note":"Welcome!"}`, 200))
	if decided.State != "approved" || decided.ApplicantID != aliceID || decided.UpdatedAt.IsZero() {
		t.Fatal(decided)
	}

	// M01: Switching join_mode to invite_only cancels pending join requests in the same transaction.
	jrBob := decode[groups.JoinGroupResult](t, bob.do("POST", "groups/"+g.ID+"/join", `{"message":"Pending bob"}`, 200))
	member.do("PATCH", "groups/"+g.ID, `{"expected_revision":1,"join_mode":"invite_only"}`, 200)
	member.do("POST", "groups/"+g.ID+"/requests/"+jrBob.RequestID+"/decide", `{"decision":"approve"}`, 409)
	f.count(1, "SELECT count(*) FROM core.group_join_requests WHERE id=$1 AND state='canceled'", jrBob.RequestID)

	// Promote Alice to admin -> Alice creates invite with explicit Idempotency-Key.
	member.do("PATCH", "groups/"+g.ID+"/members/"+aliceID, `{"action":"set_admin"}`, 200)
	alice.headers = map[string]string{"Idempotency-Key": "alice-inv-key-1"}
	inv := decode[groups.GroupInvite](t, alice.do("POST", "groups/"+g.ID+"/invites", `{"max_uses":1,"expires_days":5}`, 200))
	if !strings.HasPrefix(inv.Code, "grp_") || len(inv.CodePrefix) != 10 {
		t.Fatal(inv)
	}
	// B02: Plaintext invite code MUST NOT exist in platform.idempotency_replays!
	f.count(0, "SELECT count(*) FROM platform.idempotency_replays WHERE response_body::text LIKE $1", "%"+inv.Code+"%")
	// B02: Idempotent replay by same active admin returns receipt WITHOUT plaintext code!
	replayed := decode[groups.GroupInvite](t, alice.do("POST", "groups/"+g.ID+"/invites", `{"max_uses":1,"expires_days":5}`, 200))
	if replayed.ID != inv.ID || replayed.Code != "" {
		t.Fatalf("replay leaked invite code or mismatched ID: %+v", replayed)
	}
	// B02: Demote Alice -> replaying the exact same Idempotency-Key MUST return 403 Forbidden!
	member.do("PATCH", "groups/"+g.ID+"/members/"+aliceID, `{"action":"set_member"}`, 200)
	alice.do("POST", "groups/"+g.ID+"/invites", `{"max_uses":1,"expires_days":5}`, 403)
	alice.headers = nil

	// Concurrency: Bob and Carol race on the single-use invite (max_uses=1, member_limit=50) -> EXACTLY 1 succeeds!
	var wg sync.WaitGroup
	results := make([]int, 2)
	for idx, c := range []client{bob, carol} {
		wg.Add(1)
		go func(i int, cl client) {
			defer wg.Done()
			results[i] = <-requestStatus(cl, "POST", "groups/join-by-invite", fmt.Sprintf(`{"code":%q}`, inv.Code))
		}(idx, c)
	}
	wg.Wait()
	slices.Sort(results)
	if !slices.Equal(results, []int{200, 409}) {
		t.Fatalf("expected exactly one 200 and one 409 on single-use invite race, got %v", results)
	}
	f.count(3, "SELECT member_count FROM core.groups WHERE id=$1", g.ID)
	f.count(3, "SELECT count(*) FROM core.group_members WHERE group_id=$1 AND status='active'", g.ID)

	// M03: Active invite stays on page 1 even with >50 historical revoked/expired invites!
	activeInv := decode[groups.GroupInvite](t, member.do("POST", "groups/"+g.ID+"/invites", `{"max_uses":10,"expires_days":7}`, 200))
	f.exec(`INSERT INTO core.group_invites(group_id,created_by,code_prefix,code_hash,max_uses,used_count,expires_at,revoked_at,created_at)
		SELECT $1::uuid, u.id, 'grp_hist' || lpad(i::text,2,'0'), decode(md5('hist-'||i::text),'hex'), 5, 0, now()+interval '1 day', now(), now()+i*interval '1 second'
		FROM generate_series(1,55) i, identity.users u WHERE u.username='member'`, g.ID)
	invPage1 := decode[groups.GroupInvitePage](t, member.do("GET", "groups/"+g.ID+"/invites?limit=30", "", 200))
	if len(invPage1.Items) != 30 || invPage1.Items[0].ID != activeInv.ID || invPage1.Items[0].Code != "" || invPage1.NextCursor == "" {
		t.Fatalf("active invite not prioritized on page 1: first=%+v next=%q", invPage1.Items[0], invPage1.NextCursor)
	}
	invPage2 := decode[groups.GroupInvitePage](t, member.do("GET", "groups/"+g.ID+"/invites?limit=30&cursor="+invPage1.NextCursor, "", 200))
	if len(invPage2.Items) == 0 {
		t.Fatal("expected second page of historical invites")
	}

	// H02: Self-transfer using uppercase UUID representation MUST return 422 Invalid!
	var memberUID string
	if err := f.owner.QueryRow(t.Context(), `SELECT id::text FROM identity.users WHERE username='member'`).Scan(&memberUID); err != nil {
		t.Fatal(err)
	}
	member.do("PATCH", "groups/"+g.ID+"/members/"+strings.ToUpper(memberUID), `{"action":"transfer_owner"}`, 422)
	f.count(1, "SELECT count(*) FROM core.group_members WHERE group_id=$1 AND status='active' AND role='owner'", g.ID)

	// Concurrency: Open group with member_limit=2 -> Alice and Bob race for the 1 remaining slot -> exactly 1 wins!
	capGrp := decode[groups.GroupReceipt](t, member.do("POST", "schools/east/groups", `{"kind":"club","name":"Small Cap","join_mode":"open","visibility":"school","member_limit":2}`, 200))
	capResults := make([]int, 2)
	for idx, c := range []client{alice, bob} {
		wg.Add(1)
		go func(i int, cl client) {
			defer wg.Done()
			capResults[i] = <-requestStatus(cl, "POST", "groups/"+capGrp.ID+"/join", `{}`)
		}(idx, c)
	}
	wg.Wait()
	slices.Sort(capResults)
	if !slices.Equal(capResults, []int{200, 409}) {
		t.Fatalf("expected exactly one 200 and one 409 on member_limit race, got %v", capResults)
	}
	f.count(2, "SELECT member_count FROM core.groups WHERE id=$1", capGrp.ID)
	f.count(2, "SELECT count(*) FROM core.group_members WHERE group_id=$1 AND status='active'", capGrp.ID)

	// H03: Departed solo owner cannot view/appeal abandoned group or see future admin decision_reason!
	soloGrp := decode[groups.GroupReceipt](t, member.do("POST", "schools/east/groups", `{"kind":"interest","name":"Solo Exit","join_mode":"open","visibility":"members_only"}`, 200))
	leftRec := decode[groups.GroupReceipt](t, member.do("POST", "groups/"+soloGrp.ID+"/leave", "", 200))
	if leftRec.State != "archived" {
		t.Fatal(leftRec)
	}
	member.do("GET", "groups/"+soloGrp.Code, "", 404)
	root.do("POST", "admin/groups/"+soloGrp.ID+"/moderate", fmt.Sprintf(`{"action":"remove","reason":"ADMIN-ONLY-REASON","expected_revision":%d}`, leftRec.Revision), 200)
	member.do("GET", "groups/"+soloGrp.Code, "", 404)
	member.do("POST", "groups/"+soloGrp.ID+"/report", `{"kind":"appeal","reason":"Abandoned appeal"}`, 403)
	if body := member.do("GET", "me/groups", "", 200).Body.String(); strings.Contains(body, "ADMIN-ONLY-REASON") {
		t.Fatal("departed owner saw decision_reason in me/groups")
	}

	// H08: Verify invite expiry cleanup removes >7d revoked/expired invites via runtime role.
	f.exec("UPDATE core.group_invites SET revoked_at = now() - interval '8 days' WHERE id=$1", activeInv.ID)
	deleted, err := sqlc.New(f.root.api.Pool()).ExpireGroupInvites(t.Context())
	if err != nil || deleted != 1 {
		t.Fatalf("ExpireGroupInvites deleted=%d err=%v", deleted, err)
	}

	// Verify Bob ID wasn't unused
	_ = bobID
}

func TestGroupsPrivacy4DRBACAndSubresourceIsolation(t *testing.T) {
	t.Parallel()
	f := notificationClients(t)
	root, member := f.root, f.member
	alice, aliceID := addLocalUser(t, f.owner, root.api, "alice_priv", "Alice Priv")
	expiredUser, expiredID := addLocalUser(t, f.owner, root.api, "exp_member", "Expired Member")
	scopedAdmin, scopedAdminID := addLocalUser(t, f.owner, root.api, "grp_scoped_admin", "Scoped Admin")

	// H01: Hide Alice's avatar via privacy_settings; expire expiredUser's closure_effective_at before finalizer runs.
	f.exec(`UPDATE identity.users SET privacy_settings = jsonb_set(privacy_settings, '{show_avatar}', 'false'::jsonb) WHERE id = $1::uuid`, aliceID)
	gA := decode[groups.GroupReceipt](t, member.do("POST", "schools/east/groups", `{"kind":"club","name":"Group Alpha","join_mode":"open","visibility":"school"}`, 200))
	gB := decode[groups.GroupReceipt](t, member.do("POST", "schools/east/groups", `{"kind":"club","name":"Group Beta","join_mode":"open","visibility":"school"}`, 200))
	gC := decode[groups.GroupReceipt](t, member.do("POST", "schools/east/groups", `{"kind":"club","name":"Group Gamma","join_mode":"open","visibility":"school"}`, 200))
	alice.do("POST", "groups/"+gA.ID+"/join", `{}`, 200)
	expiredUser.do("POST", "groups/"+gA.ID+"/join", `{}`, 200)
	member.do("PATCH", "groups/"+gA.ID+"/members/"+expiredID, `{"action":"set_admin"}`, 200)
	expiredUser.do("POST", "groups/"+gA.ID+"/announcements", `{"title":"Before Expiry","body":"Visible body"}`, 200)
	f.exec(`UPDATE identity.users SET status='closing', closure_effective_at = now() - interval '1 minute' WHERE id = $1::uuid`, expiredID)

	// Verify H01: Alice's avatar is blank, expiredUser's username/display_name/avatar are blank in members AND announcements!
	memPage := decode[groups.GroupMemberPage](t, root.do("GET", "groups/"+gA.ID+"/members", "", 200))
	for _, m := range memPage.Items {
		if m.UserID == aliceID && m.AvatarURL != "" {
			t.Fatalf("leaked private avatar_url for alice: %+v", m)
		}
		if m.UserID == expiredID && (m.Username != "" || m.DisplayName != "" || m.AvatarURL != "") {
			t.Fatalf("leaked identity of closure-expired member: %+v", m)
		}
	}
	annPage := decode[groups.GroupAnnouncementPage](t, root.do("GET", "groups/"+gA.ID+"/announcements", "", 200))
	if len(annPage.Items) != 1 || annPage.Items[0].AuthorUsername != "" || annPage.Items[0].AuthorDisplayName != "" {
		t.Fatalf("leaked closure-expired announcement author: %+v", annPage.Items)
	}

	// H04: Promote Alice to admin, hide gA -> non-owner admin Alice MUST get 404 on requests, invites, revoke, delete!
	member.do("PATCH", "groups/"+gA.ID+"/members/"+aliceID, `{"action":"set_admin"}`, 200)
	invA := decode[groups.GroupInvite](t, member.do("POST", "groups/"+gA.ID+"/invites", `{"max_uses":5,"expires_days":7}`, 200))
	rep := decode[groups.GroupReceipt](t, root.do("POST", "groups/"+gA.ID+"/report", `{"kind":"report","category":"spam","reason":"Hidden test"}`, 200))
	root.do("POST", decisionPath(rep.Task), `{"action":"approve","category":"spam","reason":"INTERNAL-MOD-REASON-XYZ","expected_revision":1}`, 200)

	alice.do("GET", "groups/"+gA.Code, "", 404)
	alice.do("GET", "groups/"+gA.ID+"/members", "", 404)
	alice.do("GET", "groups/"+gA.ID+"/requests", "", 404)
	alice.do("GET", "groups/"+gA.ID+"/invites", "", 404)
	alice.do("GET", "groups/"+gA.ID+"/announcements", "", 404)
	alice.do("DELETE", "groups/"+gA.ID+"/invites/"+invA.ID, "", 404)
	alice.do("DELETE", "groups/"+gA.ID+"/announcements/"+annPage.Items[0].ID, "", 404)

	// B01: Control-character / delimiter binding rejected at write time (422).
	roleID := root.createRole("group_mod_4d", "groups.moderate")
	root.do("POST", "admin/bindings", fmt.Sprintf(`{"username":"grp_scoped_admin","role_id":%q,"school":"east\u001f*\u001f*","module":"groups","group_id":%q}`, roleID, gA.ID), 422)

	// B01: Even if a legacy DB row contained \x1f, structured JSONB query + Valid() default-denies it!
	f.exec(`INSERT INTO platform.role_bindings(user_id,role_id,school,campus,module,group_id) VALUES ($1::uuid,$2::uuid,$3,'*','groups',$4)`,
		scopedAdminID, roleID, "east\x1f*\x1f*", gA.ID)
	w := scopedAdmin.do("POST", "auth/login", `{"username":"grp_scoped_admin","password":"demo-member"}`, 204)
	scopedAdmin.cookies = w.Result().Cookies()
	scopedAdmin.do("GET", "admin/groups", "", 403)
	f.exec(`DELETE FROM platform.role_bindings WHERE user_id=$1::uuid`, scopedAdminID)

	// B01 + M05: Multi-grant union for Group A and Group B -> listAdminGroups returns BOTH A & B, NEVER C!
	root.grant("grp_scoped_admin", roleID, fmt.Sprintf(`,"school":"east","module":"groups","group_id":%q`, gA.ID))
	root.grant("grp_scoped_admin", roleID, fmt.Sprintf(`,"school":"east","module":"groups","group_id":%q`, gB.ID))
	w = scopedAdmin.do("POST", "auth/login", `{"username":"grp_scoped_admin","password":"demo-member"}`, 204)
	scopedAdmin.cookies = w.Result().Cookies()

	adminList := decode[groups.GroupPage](t, scopedAdmin.do("GET", "admin/groups", "", 200))
	if len(adminList.Items) != 2 {
		t.Fatalf("expected 2 groups in multi-grant union, got %+v", adminList.Items)
	}
	// H03: Collection list MUST NOT expose decision_reason!
	for _, it := range adminList.Items {
		if it.ID == gC.ID {
			t.Fatal("leaked unauthorized group C")
		}
		if it.DecisionReason != "" {
			t.Fatalf("decision_reason leaked in listAdminGroups: %+v", it)
		}
	}
	// H03: Dedicated detail endpoint returns decision_reason with Cache-Control: no-store for authorized group only!
	detRes := scopedAdmin.do("GET", "admin/groups/"+gA.ID, "", 200)
	if !strings.Contains(detRes.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("admin group detail missing no-store")
	}
	det := decode[groups.Group](t, detRes)
	if det.DecisionReason != "INTERNAL-MOD-REASON-XYZ" {
		t.Fatalf("expected decision_reason on admin detail, got %+v", det)
	}
	scopedAdmin.do("GET", "admin/groups/"+gC.ID, "", 403)
	scopedAdmin.do("GET", "admin/groups?group_id="+gC.ID, "", 403)
	scopedAdmin.do("POST", "admin/groups/"+gC.ID+"/moderate", fmt.Sprintf(`{"action":"hide","reason":"Out of scope","expected_revision":%d}`, gC.Revision), 403)

	// Restore Group A via scopedAdmin with reason -> audit logged with exact 4D scope!
	restored := decode[groups.GroupReceipt](t, scopedAdmin.do("POST", "admin/groups/"+gA.ID+"/moderate", fmt.Sprintf(`{"action":"restore","reason":"Verified clean","expected_revision":%d}`, det.Revision), 200))
	if restored.State != "published" {
		t.Fatal(restored)
	}
	f.count(1, "SELECT count(*) FROM platform.audit_logs WHERE action='groups.moderate' AND target_type='group' AND target_id=$1 AND group_id=$1", gA.ID)

	// Revocation snapshot consistency: revoking scopedAdmin's bindings immediately blocks BOTH getAdminGroup and listAdminGroups (403)
	// even if a subsequent moderation sets a new private decision_reason!
	f.exec(`DELETE FROM platform.role_bindings WHERE user_id=$1::uuid`, scopedAdminID)
	root.do("POST", "admin/groups/"+gA.ID+"/moderate", fmt.Sprintf(`{"action":"hide","reason":"POST-REVOKE-SECRET","expected_revision":%d}`, restored.Revision), 200)
	scopedAdmin.do("GET", "admin/groups/"+gA.ID, "", 403)
	scopedAdmin.do("GET", "admin/groups", "", 403)

	// Notifications delivered and target_code resolved.
	notifs := f.notices(member, "")
	found := false
	for _, n := range notifs {
		if n.TargetKind == "group" && n.TargetID != nil && *n.TargetID == gA.ID && n.TargetCode == gA.Code {
			found = true
		}
	}
	if !found {
		t.Fatal("expected group moderation notification", notifs)
	}
}

func TestGroupsAccountClosureHandoffAndGuardScope(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	blockedSchool := ""
	hook := &schoolBlockGuard{blocked: &blockedSchool}
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true}, hook)
	root := client{t: t, api: api}
	root.login("admin")
	ownerUser, ownerUID := addLocalUser(t, owner, api, "closing_owner", "Closing Owner")
	heirUser, heirUID := addLocalUser(t, owner, api, "heir_admin", "Heir Admin")
	if _, err := owner.Exec(ctx, `INSERT INTO core.schools(slug,name,status) VALUES ('west','West Univ','active') ON CONFLICT (slug) DO NOTHING`); err != nil {
		t.Fatal(err)
	}

	multi := decode[groups.GroupReceipt](t, ownerUser.do("POST", "schools/east/groups", `{"kind":"study","name":"Shared Study","join_mode":"open","visibility":"school"}`, 200))
	heirUser.do("POST", "groups/"+multi.ID+"/join", `{}`, 200)
	ownerUser.do("PATCH", "groups/"+multi.ID+"/members/"+heirUID, `{"action":"set_admin"}`, 200)
	inv := decode[groups.GroupInvite](t, ownerUser.do("POST", "groups/"+multi.ID+"/invites", `{"max_uses":5,"expires_days":7}`, 200))

	// Hide a second multi-member group to verify H03: CloseAccount handoff clears previous owner's decision_reason!
	hiddenMulti := decode[groups.GroupReceipt](t, ownerUser.do("POST", "schools/east/groups", `{"kind":"study","name":"Hidden Shared","join_mode":"open","visibility":"school"}`, 200))
	heirUser.do("POST", "groups/"+hiddenMulti.ID+"/join", `{}`, 200)
	root.do("POST", "admin/groups/"+hiddenMulti.ID+"/moderate", `{"action":"hide","reason":"PREV-OWNER-PRIVATE-NOTE","expected_revision":1}`, 200)

	solo := decode[groups.GroupReceipt](t, ownerUser.do("POST", "schools/east/groups", `{"kind":"project","name":"Solo Group","join_mode":"open","visibility":"school"}`, 200))
	westGrp := decode[groups.GroupReceipt](t, heirUser.do("POST", "schools/west/groups", `{"kind":"club","name":"West Club","join_mode":"open","visibility":"school"}`, 200))

	// H06: Block east via GuardHook -> getGroup, members, announcements, AND unfiltered listMyGroups blocked (429),
	// while west group and listMyGroups?school=west succeed (200)!
	blockedSchool = "east"
	heirUser.do("GET", "groups/"+multi.Code, "", 429)
	heirUser.do("GET", "groups/"+multi.ID+"/members", "", 429)
	heirUser.do("POST", "groups/"+multi.ID+"/announcements", `{"title":"Hi","body":"Blocked"}`, 429)
	heirUser.do("GET", "me/groups", "", 429)
	heirUser.do("GET", "me/groups?school=east", "", 429)
	westMine := decode[groups.GroupPage](t, heirUser.do("GET", "me/groups?school=west", "", 200))
	if len(westMine.Items) != 1 || westMine.Items[0].ID != westGrp.ID {
		t.Fatalf("expected west group only, got %+v", westMine.Items)
	}
	heirUser.do("GET", "groups/"+westGrp.Code, "", 200)

	// Unblock, request account closure, expire cooling-off, and finalize.
	blockedSchool = ""
	ownerUser.do("POST", "profile/closure", `{}`, 200)
	if _, err := owner.Exec(ctx, `UPDATE identity.users SET closure_effective_at = now() - interval '1 minute' WHERE id = $1::uuid`, ownerUID); err != nil {
		t.Fatal(err)
	}
	finalized, err := api.FinalizeExpiredClosures(ctx)
	if err != nil || finalized != 1 {
		t.Fatalf("FinalizeExpiredClosures finalized=%d err=%v", finalized, err)
	}

	// Multi-member group handed off to heir_admin, invite revoked!
	var newOwner, multiState string
	var multiCount int
	if err := owner.QueryRow(ctx, `SELECT owner_id::text, state, member_count FROM core.groups WHERE id=$1`, multi.ID).Scan(&newOwner, &multiState, &multiCount); err != nil {
		t.Fatal(err)
	}
	if newOwner != heirUID || multiState != "published" || multiCount != 1 {
		t.Fatalf("handoff failed: owner=%s state=%s count=%d", newOwner, multiState, multiCount)
	}
	// H03: Successor of hiddenMulti does NOT inherit previous owner's decision_reason!
	heirHidden := decode[groups.Group](t, heirUser.do("GET", "groups/"+hiddenMulti.Code, "", 200))
	if !heirHidden.Mine || heirHidden.MyRole != "owner" || heirHidden.DecisionReason != "" {
		t.Fatalf("decision_reason leaked to successor owner on closure handoff: %+v", heirHidden)
	}
	var revokedCount int
	if err := owner.QueryRow(ctx, `SELECT count(*) FROM core.group_invites WHERE id=$1 AND revoked_at IS NOT NULL`, inv.ID).Scan(&revokedCount); err != nil || revokedCount != 1 {
		t.Fatalf("invite not revoked on closure: count=%d err=%v", revokedCount, err)
	}
	// Published solo group archived on owner closure.
	var soloState string
	var soloCount int
	if err := owner.QueryRow(ctx, `SELECT state, member_count FROM core.groups WHERE id=$1`, solo.ID).Scan(&soloState, &soloCount); err != nil {
		t.Fatal(err)
	}
	if soloState != "archived" || soloCount != 0 {
		t.Fatalf("solo group not archived: state=%s count=%d", soloState, soloCount)
	}
}

func TestGroupsRound3Invariants(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	blockedSchool := ""
	hook := &schoolBlockGuard{blocked: &blockedSchool}
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true}, hook)
	root := client{t: t, api: api}
	root.login("admin")
	member := client{t: t, api: api}
	member.login("member")
	member.do("POST", "auth/consents", `{"version":"2026-01"}`, 200)
	alice, aliceID := addLocalUser(t, owner, api, "r3_alice", "Alice R3")
	bob, bobID := addLocalUser(t, owner, api, "r3_bob", "Bob R3")
	if _, err := owner.Exec(ctx, `INSERT INTO core.schools(slug,name,status) VALUES ('west','West Univ','active') ON CONFLICT (slug) DO NOTHING`); err != nil {
		t.Fatal(err)
	}

	// R01a + R01c: Solo group removed -> owner appeals -> owner leaves ->
	// open appeal task fails, admin restore returns 409 (no active owner), and departed owner getGroup never 500s.
	remSolo := decode[groups.GroupReceipt](t, member.do("POST", "schools/east/groups", `{"kind":"study","name":"Solo Appeal Exit","join_mode":"open","visibility":"school"}`, 200))
	modRem := decode[groups.GroupReceipt](t, root.do("POST", "admin/groups/"+remSolo.ID+"/moderate", `{"action":"remove","reason":"Policy violation","expected_revision":1}`, 200))
	appeal := decode[groups.GroupReceipt](t, member.do("POST", "groups/"+remSolo.ID+"/report", `{"kind":"appeal","reason":"Please reconsider"}`, 200))
	if appeal.Task == "" {
		t.Fatal("expected appeal task id")
	}
	leftRem := decode[groups.GroupReceipt](t, member.do("POST", "groups/"+remSolo.ID+"/leave", "", 200))
	if leftRem.State != "removed" {
		t.Fatalf("expected removed state after leaving removed solo group, got %+v", leftRem)
	}
	var appealState string
	if err := owner.QueryRow(ctx, `SELECT state FROM platform.moderation_tasks WHERE id=$1`, appeal.Task).Scan(&appealState); err != nil {
		t.Fatal(err)
	}
	if appealState != "failed" {
		t.Fatalf("expected appeal task to fail on solo owner leave, got %q", appealState)
	}
	root.do("POST", decisionPath(appeal.Task), `{"action":"approve","expected_revision":1,"reason":"Try approve"}`, 409)
	root.do("POST", "admin/groups/"+remSolo.ID+"/moderate", fmt.Sprintf(`{"action":"restore","reason":"Try restore ownerless","expected_revision":%d}`, modRem.Revision), 409)
	// Departed owner reading removed solo group gets 404 (not 500 NULL scan).
	member.do("GET", "groups/"+remSolo.Code, "", 404)

	// R01b + R01c: Departed solo owner reading a published school-visible group (handed off to another owner)
	// or a hidden solo group gets clean 200 (mine=false) / 404 and never 500!
	hidSolo := decode[groups.GroupReceipt](t, member.do("POST", "schools/east/groups", `{"kind":"club","name":"Hidden Solo Exit","join_mode":"open","visibility":"school"}`, 200))
	root.do("POST", "admin/groups/"+hidSolo.ID+"/moderate", `{"action":"hide","reason":"Temp hide","expected_revision":1}`, 200)
	leftHid := decode[groups.GroupReceipt](t, member.do("POST", "groups/"+hidSolo.ID+"/leave", "", 200))
	if leftHid.State != "removed" {
		t.Fatalf("expected hidden solo leave -> removed, got %+v", leftHid)
	}
	root.do("POST", "admin/groups/"+hidSolo.ID+"/moderate", fmt.Sprintf(`{"action":"restore","reason":"Cannot restore ownerless","expected_revision":%d}`, leftHid.Revision), 409)

	// School-visible group where original creator leaves after handing off ownership -> former owner gets 200 mine=false.
	pubHand := decode[groups.GroupReceipt](t, member.do("POST", "schools/east/groups", `{"kind":"club","name":"Public Handoff","join_mode":"open","visibility":"school"}`, 200))
	alice.do("POST", "groups/"+pubHand.ID+"/join", `{}`, 200)
	member.do("PATCH", "groups/"+pubHand.ID+"/members/"+aliceID, `{"action":"transfer_owner"}`, 200)
	member.do("POST", "groups/"+pubHand.ID+"/leave", "", 200)
	viewPub := decode[groups.Group](t, member.do("GET", "groups/"+pubHand.Code, "", 200))
	if viewPub.Mine || viewPub.MyRole != "" {
		t.Fatalf("expected departed former owner to see mine=false and empty my_role, got %+v", viewPub)
	}

	// F06a: Explicit TRUE AND NULL data state (g.owner_id still matches viewer, active member row absent)
	// on a school-visible published group MUST return 200 with mine=false, my_role="", decision_reason="" (never 500 NULL scan).
	nullScanGrp := decode[groups.GroupReceipt](t, member.do("POST", "schools/east/groups", `{"kind":"club","name":"Null Scan Edge","join_mode":"open","visibility":"school"}`, 200))
	if _, err := owner.Exec(ctx, `UPDATE core.group_members SET status='left' WHERE group_id=$1 AND user_id=(SELECT id FROM identity.users WHERE username='member')`, nullScanGrp.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `UPDATE core.groups SET decision_reason='HIDDEN-NOTE' WHERE id=$1`, nullScanGrp.ID); err != nil {
		t.Fatal(err)
	}
	nullView := decode[groups.Group](t, member.do("GET", "groups/"+nullScanGrp.Code, "", 200))
	if nullView.Mine || nullView.MyRole != "" || nullView.DecisionReason != "" {
		t.Fatalf("expected mine=false and empty role/reason on owner_id-without-active-member row, got %+v", nullView)
	}

	// F01: Account closure boundary — valid cooling-off owner MAY still be published,
	// whereas expired-closure owner (before FinalizeExpiredClosures runs) MUST get 409 on ALL 4 publish paths!
	coolUser, coolUID := addLocalUser(t, owner, api, "f01_cool_owner", "Cool Owner")
	root.do("PUT", "admin/policies/groups.default_moderation_mode", `{"school":"east","value":"pending","expected_revision":0}`, 200)
	coolPend := decode[groups.GroupReceipt](t, coolUser.do("POST", "schools/east/groups", `{"kind":"study","name":"Cooling Off Ok","join_mode":"open","visibility":"school"}`, 200))
	expDirectApprove := decode[groups.GroupReceipt](t, coolUser.do("POST", "schools/east/groups", `{"kind":"study","name":"Expired Direct Approve","join_mode":"open","visibility":"school"}`, 200))
	expQueueSubmit := decode[groups.GroupReceipt](t, coolUser.do("POST", "schools/east/groups", `{"kind":"study","name":"Expired Queue Submit","join_mode":"open","visibility":"school"}`, 200))
	root.do("PUT", "admin/policies/groups.default_moderation_mode", `{"school":"east","value":"published","expected_revision":1}`, 200)
	expDirectRestore := decode[groups.GroupReceipt](t, coolUser.do("POST", "schools/east/groups", `{"kind":"study","name":"Expired Direct Restore","join_mode":"open","visibility":"school"}`, 200))
	root.do("POST", "admin/groups/"+expDirectRestore.ID+"/moderate", `{"action":"hide","reason":"Hide for restore test","expected_revision":1}`, 200)
	expQueueAppeal := decode[groups.GroupReceipt](t, coolUser.do("POST", "schools/east/groups", `{"kind":"study","name":"Expired Queue Appeal","join_mode":"open","visibility":"school"}`, 200))
	root.do("POST", "admin/groups/"+expQueueAppeal.ID+"/moderate", `{"action":"remove","reason":"Remove for appeal test","expected_revision":1}`, 200)
	expAppealRec := decode[groups.GroupReceipt](t, coolUser.do("POST", "groups/"+expQueueAppeal.ID+"/report", `{"kind":"appeal","reason":"Appeal before closure"}`, 200))

	// Request closure -> still in valid cooling-off (closure_effective_at > now()): approving coolPend SUCCEEDS!
	coolUser.do("POST", "profile/closure", `{}`, 200)
	coolApproved := decode[groups.GroupReceipt](t, root.do("POST", "admin/groups/"+coolPend.ID+"/moderate", `{"action":"approve","reason":"Cooling-off still valid","expected_revision":1}`, 200))
	if coolApproved.State != "published" {
		t.Fatalf("expected valid cooling-off owner group to publish, got %+v", coolApproved)
	}

	// Expire closure_effective_at WITHOUT running FinalizeExpiredClosures -> ALL 4 publish paths MUST return 409!
	if _, err := owner.Exec(ctx, `UPDATE identity.users SET closure_effective_at = now() - interval '1 minute' WHERE id = $1::uuid`, coolUID); err != nil {
		t.Fatal(err)
	}
	root.do("POST", "admin/groups/"+expDirectApprove.ID+"/moderate", `{"action":"approve","reason":"Expired owner","expected_revision":1}`, 409)
	root.do("POST", "admin/groups/"+expDirectRestore.ID+"/moderate", `{"action":"restore","reason":"Expired owner","expected_revision":2}`, 409)
	root.do("POST", decisionPath(expQueueSubmit.Task), `{"action":"approve","expected_revision":1,"reason":"Expired owner"}`, 409)
	root.do("POST", decisionPath(expAppealRec.Task), `{"action":"approve","expected_revision":1,"reason":"Expired owner"}`, 409)
	for _, tc := range []struct {
		id    string
		state string
	}{
		{expDirectApprove.ID, "pending"},
		{expDirectRestore.ID, "hidden"},
		{expQueueSubmit.ID, "pending"},
		{expQueueAppeal.ID, "removed"},
	} {
		var st string
		if err := owner.QueryRow(ctx, `SELECT state FROM core.groups WHERE id=$1`, tc.id).Scan(&st); err != nil {
			t.Fatal(err)
		}
		if st != tc.state {
			t.Fatalf("expired-owner publish mutated group %s: want %q got %q", tc.id, tc.state, st)
		}
	}

	// R02: Admin archive on published group cancels pending join requests AND syncs open group_report tasks.
	archGrp := decode[groups.GroupReceipt](t, member.do("POST", "schools/east/groups", `{"kind":"study","name":"Admin Archive Sync","join_mode":"approval","visibility":"school"}`, 200))
	pendReq := decode[groups.JoinGroupResult](t, bob.do("POST", "groups/"+archGrp.ID+"/join", `{"message":"Please admit"}`, 200))
	repTaskRec := decode[groups.GroupReceipt](t, alice.do("POST", "groups/"+archGrp.ID+"/report", `{"kind":"report","category":"spam","reason":"Review this"}`, 200))
	archMod := decode[groups.GroupReceipt](t, root.do("POST", "admin/groups/"+archGrp.ID+"/moderate", `{"action":"archive","reason":"Semester ended","expected_revision":1}`, 200))
	if archMod.State != "archived" || archMod.Revision != 2 {
		t.Fatalf("expected archived rev 2, got %+v", archMod)
	}
	var reqState string
	if err := owner.QueryRow(ctx, `SELECT state FROM core.group_join_requests WHERE id=$1`, pendReq.RequestID).Scan(&reqState); err != nil {
		t.Fatal(err)
	}
	if reqState != "canceled" {
		t.Fatalf("expected pending join request canceled on admin archive, got %q", reqState)
	}
	repDetail := decode[moderation.TaskDetail](t, root.do("GET", taskList+"/"+repTaskRec.Task, "", 200))
	if repDetail.State != "waiting" || repDetail.Revision != 2 {
		t.Fatalf("expected open report synced to revision 2 waiting on admin archive, got %+v", repDetail)
	}
	root.do("POST", decisionPath(repTaskRec.Task), `{"action":"approve","category":"spam","reason":"Uphold on archived","expected_revision":2}`, 200)

	// R03 + R06 + F05: Approval group switching to open cancels pending join requests immediately,
	// AND operation-level Authorize blocks stale replays after state change or ownership transfer
	// while preserving legitimate immediate same-key network retries!
	r3Grp := decode[groups.GroupReceipt](t, member.do("POST", "schools/east/groups", `{"kind":"study","name":"Mode And Replay","join_mode":"approval","visibility":"school"}`, 200))
	jrAlice := decode[groups.JoinGroupResult](t, alice.do("POST", "groups/"+r3Grp.ID+"/join", `{"message":"Alice join"}`, 200))
	member.headers = map[string]string{"Idempotency-Key": "r3-decide-key"}
	member.do("POST", "groups/"+r3Grp.ID+"/requests/"+jrAlice.RequestID+"/decide", `{"decision":"approve"}`, 200)
	member.headers = nil

	// F05: Normal edit and single-use invite join immediate replays succeed while published,
	// then fail once the group is hidden/removed!
	f05Inv := decode[groups.GroupInvite](t, member.do("POST", "groups/"+r3Grp.ID+"/invites", `{"max_uses":1,"expires_days":7}`, 200))
	invJoiner, _ := addLocalUser(t, owner, api, "f05_inv_joiner", "Inv Joiner")
	invJoiner.headers = map[string]string{"Idempotency-Key": "grp-inv-key-1"}
	invJoin1 := decode[groups.JoinGroupResult](t, invJoiner.do("POST", "groups/join-by-invite", fmt.Sprintf(`{"code":%q}`, f05Inv.Code), 200))
	invJoin2 := decode[groups.JoinGroupResult](t, invJoiner.do("POST", "groups/join-by-invite", fmt.Sprintf(`{"code":%q}`, f05Inv.Code), 200))
	if invJoin1.Status != "joined" || invJoin2.Status != "joined" {
		t.Fatalf("legitimate single-use invite replay failed: %+v / %+v", invJoin1, invJoin2)
	}
	invJoiner.headers = nil

	// Bob submits pending request -> owner switches join_mode approval -> open -> Bob's request is canceled and Bob can join directly!
	jrBob := decode[groups.JoinGroupResult](t, bob.do("POST", "groups/"+r3Grp.ID+"/join", `{"message":"Bob pending"}`, 200))
	member.headers = map[string]string{"Idempotency-Key": "grp-edit-key-1"}
	ed1 := decode[groups.GroupReceipt](t, member.do("PATCH", "groups/"+r3Grp.ID, `{"expected_revision":1,"join_mode":"open"}`, 200))
	ed2 := decode[groups.GroupReceipt](t, member.do("PATCH", "groups/"+r3Grp.ID, `{"expected_revision":1,"join_mode":"open"}`, 200))
	if ed1.Revision != 2 || ed2.Revision != 2 {
		t.Fatalf("legitimate edit replay failed: %+v / %+v", ed1, ed2)
	}
	member.headers = nil
	var bobReqState string
	if err := owner.QueryRow(ctx, `SELECT state FROM core.group_join_requests WHERE id=$1`, jrBob.RequestID).Scan(&bobReqState); err != nil {
		t.Fatal(err)
	}
	if bobReqState != "canceled" {
		t.Fatalf("expected bob pending request canceled on approval->open, got %q", bobReqState)
	}
	bobView := decode[groups.Group](t, bob.do("GET", "groups/"+r3Grp.Code, "", 200))
	if bobView.MyRequestState != "" {
		t.Fatalf("expected empty my_request_state after approval->open, got %q", bobView.MyRequestState)
	}
	bobJoin := decode[groups.JoinGroupResult](t, bob.do("POST", "groups/"+r3Grp.ID+"/join", `{}`, 200))
	if bobJoin.Status != "joined" {
		t.Fatalf("expected bob direct join after approval->open, got %+v", bobJoin)
	}

	// F05: Hide group while member is still owner -> replaying old edit key returns 409 and old invite-join key returns 404!
	root.do("POST", "admin/groups/"+r3Grp.ID+"/moderate", `{"action":"hide","reason":"Hide before F05 replay","expected_revision":2}`, 200)
	member.headers = map[string]string{"Idempotency-Key": "grp-edit-key-1"}
	member.do("PATCH", "groups/"+r3Grp.ID, `{"expected_revision":1,"join_mode":"open"}`, 409)
	member.headers = nil
	invJoiner.headers = map[string]string{"Idempotency-Key": "grp-inv-key-1"}
	invJoiner.do("POST", "groups/join-by-invite", fmt.Sprintf(`{"code":%q}`, f05Inv.Code), 404)
	invJoiner.headers = nil
	// Restore group -> continue R03b & R03a assertions!
	root.do("POST", "admin/groups/"+r3Grp.ID+"/moderate", `{"action":"restore","reason":"Restore after F05 check","expected_revision":3}`, 200)

	// R03b: Owner promotes Bob with Idempotency-Key, then transfers ownership to Alice ->
	// former owner replaying set_admin MUST return 403 (not 200).
	member.headers = map[string]string{"Idempotency-Key": "r3-set-admin-key"}
	member.do("PATCH", "groups/"+r3Grp.ID+"/members/"+bobID, `{"action":"set_admin"}`, 200)
	member.headers = nil
	member.do("PATCH", "groups/"+r3Grp.ID+"/members/"+aliceID, `{"action":"transfer_owner"}`, 200)
	member.headers = map[string]string{"Idempotency-Key": "r3-set-admin-key"}
	member.do("PATCH", "groups/"+r3Grp.ID+"/members/"+bobID, `{"action":"set_admin"}`, 403)
	member.headers = nil

	// R03a: Admin hides group -> replaying earlier decideGroupJoinRequest key MUST return 409 (not 200).
	root.do("POST", "admin/groups/"+r3Grp.ID+"/moderate", `{"action":"hide","reason":"Hide before replay","expected_revision":4}`, 200)
	member.headers = map[string]string{"Idempotency-Key": "r3-decide-key"}
	member.do("POST", "groups/"+r3Grp.ID+"/requests/"+jrAlice.RequestID+"/decide", `{"decision":"approve"}`, 409)
	member.headers = nil

	// F05: Legitimate archive replay succeeds while archived, then fails (409) once hidden!
	archReplayGrp := decode[groups.GroupReceipt](t, member.do("POST", "schools/east/groups", `{"kind":"study","name":"Archive Replay Check","join_mode":"open","visibility":"school"}`, 200))
	member.headers = map[string]string{"Idempotency-Key": "grp-arch-key-1"}
	ar1 := decode[groups.GroupReceipt](t, member.do("PATCH", "groups/"+archReplayGrp.ID, `{"expected_revision":1,"archive":true}`, 200))
	ar2 := decode[groups.GroupReceipt](t, member.do("PATCH", "groups/"+archReplayGrp.ID, `{"expected_revision":1,"archive":true}`, 200))
	if ar1.State != "archived" || ar1.Revision != 2 || ar2.Revision != 2 {
		t.Fatalf("legitimate archive replay failed: %+v / %+v", ar1, ar2)
	}
	root.do("POST", "admin/groups/"+archReplayGrp.ID+"/moderate", `{"action":"hide","reason":"Hide archived","expected_revision":2}`, 200)
	member.do("PATCH", "groups/"+archReplayGrp.ID, `{"expected_revision":1,"archive":true}`, 409)
	member.headers = nil

	// R10 + F06b: Guard scope in listMyGroups only checks schools of rows actually returned on the page (not limit+1 peek row).
	// Explicitly set core.group_members.updated_at (the real sort key) with OPPOSITE core.groups.updated_at order!
	r10User, r10UID := addLocalUser(t, owner, api, "r10_user", "R10 User")
	eastGrp := decode[groups.GroupReceipt](t, r10User.do("POST", "schools/east/groups", `{"kind":"study","name":"Older East Group","join_mode":"open","visibility":"school"}`, 200))
	westGrp := decode[groups.GroupReceipt](t, r10User.do("POST", "schools/west/groups", `{"kind":"study","name":"Newer West Group","join_mode":"open","visibility":"school"}`, 200))
	if _, err := owner.Exec(ctx, `UPDATE core.group_members SET updated_at = now() - interval '1 hour' WHERE group_id=$1 AND user_id=$2::uuid`, eastGrp.ID, r10UID); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `UPDATE core.group_members SET updated_at = now() + interval '1 hour' WHERE group_id=$1 AND user_id=$2::uuid`, westGrp.ID, r10UID); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `UPDATE core.groups SET updated_at = now() + interval '2 hours' WHERE id=$1`, eastGrp.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `UPDATE core.groups SET updated_at = now() - interval '2 hours' WHERE id=$1`, westGrp.ID); err != nil {
		t.Fatal(err)
	}
	blockedSchool = "east"
	page1 := decode[groups.GroupPage](t, r10User.do("GET", "me/groups?limit=1", "", 200))
	if len(page1.Items) != 1 || page1.Items[0].ID != westGrp.ID || page1.NextCursor == "" {
		t.Fatalf("expected page 1 with west group only and next_cursor, got %+v", page1)
	}
	// Fetching page 2 (which actually contains the blocked east group) returns 429.
	r10User.do("GET", "me/groups?limit=1&cursor="+page1.NextCursor, "", 429)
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
