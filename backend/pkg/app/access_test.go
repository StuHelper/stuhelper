package app

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/admin"
	"github.com/StuHelper/stuhelper/backend/internal/domains/identity"
)

func (c client) createRole(code string, permissions ...string) string {
	c.t.Helper()
	body := fmt.Sprintf(`{"code":%q,"permissions":["%s"]}`, code, strings.Join(permissions, `","`))
	return decode[sqlc.RolesRow](c.t, c.do("POST", "admin/roles", body, 200)).ID
}

func (c client) grant(username, role, scope string) string {
	c.t.Helper()
	body := fmt.Sprintf(`{"username":%q,"role_id":%q%s}`, username, role, scope)
	return decode[identity.BindingView](c.t, c.do("POST", "admin/bindings", body, 200)).ID
}

func TestDelegation(t *testing.T) {
	t.Parallel()
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	root, operator := client{t: t, api: api}, client{t: t, api: api}
	super := root.login("admin")
	user := operator.login("member")
	permissions := api.Permissions()
	if !super.IsSuperAdmin || !slices.Equal(super.Permissions, permissions) || len(super.Grants) != len(permissions) {
		t.Fatal(super)
	}
	if len(user.Grants) != 0 {
		t.Fatal(user.Grants)
	}
	roles := decode[[]sqlc.RolesRow](t, root.do("GET", "admin/roles", "", 200))
	if len(roles) != 3 || !roles[0].IsSystem || !slices.Equal(roles[0].Permissions, permissions) {
		t.Fatal(roles)
	}
	// Stale permissions on super_admin are pruned on re-sync.
	if _, err := owner.Exec(t.Context(), `INSERT INTO platform.role_permissions(role_id,permission) VALUES ($1,'legacy.obsolete.read')`, roles[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := sqlc.New(owner).SeedPermissions(t.Context(), roles[0].Permissions); err != nil {
		t.Fatal(err)
	}
	if refreshed := decode[[]sqlc.RolesRow](t, root.do("GET", "admin/roles", "", 200)); !slices.Equal(refreshed[0].Permissions, permissions) {
		t.Fatal(refreshed)
	}
	// Deleting the last super_admin binding must fail with 409 Conflict to prevent lockout.
	superBindings := decode[[]identity.BindingView](t, root.do("GET", "admin/bindings", "", 200))
	if len(superBindings) != 1 || superBindings[0].Username != "admin" || superBindings[0].RoleCode != "super_admin" || !superBindings[0].CanRevoke {
		t.Fatal(superBindings)
	}
	root.do("DELETE", "admin/bindings/"+superBindings[0].ID, "", 409)

	root.do("DELETE", "admin/roles/"+roles[0].ID, `{"expected_revision":1}`, 403)
	root.do("PUT", "admin/roles/"+roles[0].ID, `{"expected_revision":1,"code":"other","permissions":["profiles.pii.read"]}`, 403)
	root.do("POST", "admin/roles", `{"code":"empty","permissions":[]}`, 422)
	root.do("POST", "admin/roles", `{"code":"empty","permissions":null}`, 422)
	root.do("POST", "admin/roles", `{"code":"bad","permissions":["unknown"]}`, 422)

	const scope = `,"school":"east","campus":"north","module":"reviews","group_id":"editors"`
	const query = "?school=east&campus=north&module=reviews&group_id=editors"
	manager := root.createRole("manager", "platform.bindings.manage", "platform.bindings.read", "platform.audit.read")
	reviewer := root.createRole("reviewer", "profiles.pii.read")
	platform := root.createRole("observer", "platform.audit.read")
	binding := root.grant("member", manager, scope)
	user = decode[appcore.Principal](t, operator.do("GET", "auth/session", "", 200))
	if len(user.Grants) != 3 || user.Grants[0].Module != "reviews" {
		t.Fatal(user.Grants)
	}
	for _, path := range []string{"admin/bindings", "admin/audit-logs", "admin/assignable-roles"} {
		operator.do("GET", path, "", 403)
		for _, dim := range []string{"east", "north", "reviews", "editors"} {
			operator.do("GET", path+strings.Replace(query, dim, "other", 1), "", 403)
			operator.do("GET", path+strings.Replace(query, dim, "*", 1), "", 403)
		}
	}
	// X-School-ID header must not override missing query parameters on scoped binding/audit/policy lists.
	operator.school = "east"
	operator.do("GET", "admin/bindings?campus=north&module=reviews&group_id=editors", "", 403)
	operator.school = ""

	if assignable := decode[[]sqlc.RolesRow](t, operator.do("GET", "admin/assignable-roles"+query, "", 200)); len(assignable) != 0 {
		t.Fatal("expected no assignable roles before reviewer grant", assignable)
	}
	bindings := decode[[]identity.BindingView](t, operator.do("GET", "admin/bindings"+query, "", 200))
	if len(bindings) != 1 || bindings[0].ID != binding || bindings[0].Username != "member" || bindings[0].RoleCode != "manager" || bindings[0].CanRevoke {
		t.Fatal(bindings)
	}
	page := decode[admin.Page](t, operator.do("GET", "admin/audit-logs"+query, "", 200))
	if len(page.Items) != 1 || page.Items[0].Target != binding || page.Items[0].TargetType != "binding" || page.Items[0].School != "east" || page.Items[0].Module != "reviews" {
		t.Fatal(page)
	}
	delegate := func(role, scope string, status int) {
		t.Helper()
		body := fmt.Sprintf(`{"username":"admin","role_id":%q,"reason":"delegate"%s}`, role, scope)
		operator.do("POST", "admin/bindings", body, status)
	}
	delegate(reviewer, scope, 403)
	delegate(platform, scope, 403)
	delegate(roles[0].ID, scope, 403)
	root.grant("member", reviewer, scope)
	assignable := decode[[]sqlc.RolesRow](t, operator.do("GET", "admin/assignable-roles"+query, "", 200))
	if len(assignable) != 1 || assignable[0].ID != reviewer {
		t.Fatal("expected only reviewer assignable", assignable)
	}
	operator.do("POST", "admin/users/member/pii", `{"reason":"check"}`, 403)
	delegate(reviewer, strings.Replace(scope, "east", "other", 1), 403)
	delegate(reviewer, strings.Replace(scope, "reviews", "*", 1), 403)
	body := fmt.Sprintf(`{"username":"admin","role_id":%q%s}`, reviewer, scope)
	operator.do("POST", "admin/bindings", body, 422)
	delegated := operator.grant("admin", reviewer, scope+`,"reason":"valid"`)
	operator.do("POST", "admin/bindings", fmt.Sprintf(`{"username":"missing_user","role_id":%q,"reason":"valid"%s}`, reviewer, scope), 404)
	withDelegated := decode[[]identity.BindingView](t, operator.do("GET", "admin/bindings"+query, "", 200))
	var sawRevokable, sawPlatform bool
	for _, item := range withDelegated {
		if item.ID == delegated {
			sawRevokable = item.CanRevoke
		}
		if item.ID == binding {
			sawPlatform = !item.CanRevoke
		}
	}
	if !sawRevokable || !sawPlatform {
		t.Fatal("unexpected can_revoke flags", withDelegated)
	}
	operator.do("DELETE", "admin/bindings/"+delegated, "", 422)
	operator.do("DELETE", "admin/bindings/"+delegated, `{"reason":"end"}`, 204)
	operator.do("DELETE", "admin/bindings/"+binding, `{"reason":"platform"}`, 403)
	root.do("DELETE", "admin/bindings/"+binding, "", 204)
	operator.do("GET", "admin/bindings"+query, "", 403)

	// Per-row can_revoke remains true when the actor holds read broadly (east/*) and manage narrowly (east/north).
	readerRole := root.createRole("broad_reader", "platform.bindings.read")
	narrowManager := root.createRole("narrow_mgr", "platform.bindings.manage", "profiles.pii.read")
	bRead := root.grant("member", readerRole, `,"school":"east"`)
	bMgr := root.grant("member", narrowManager, `,"school":"east","campus":"north"`)
	bNarrow := root.grant("admin", reviewer, `,"school":"east","campus":"north"`)
	broadList := decode[[]identity.BindingView](t, operator.do("GET", "admin/bindings?school=east", "", 200))
	var narrowCanRevoke bool
	for _, item := range broadList {
		if item.ID == bNarrow {
			narrowCanRevoke = item.CanRevoke
		}
	}
	if !narrowCanRevoke {
		t.Fatal("expected narrow binding to report can_revoke=true in broad list", broadList)
	}
	root.do("DELETE", "admin/bindings/"+bNarrow, "", 204)
	root.do("DELETE", "admin/bindings/"+bMgr, "", 204)
	root.do("DELETE", "admin/bindings/"+bRead, "", 204)

	global := root.grant("member", reviewer, "")
	const pii = "admin/users/member/pii"
	operator.do("POST", pii, "{}", 422)
	operator.do("POST", pii, `{"reason":"   "}`, 422)
	summary := operator.do("POST", pii, `{"reason":"ticket"}`, 200)
	if summary.Header().Get("Cache-Control") != "no-store" || decode[sqlc.IdentitySummaryRow](t, summary).ID != user.ID {
		t.Fatal(summary.Body)
	}
	root.do("POST", pii, "", 200)
	var ok bool
	err := owner.QueryRow(t.Context(), `SELECT count(*)=2 AND bool_or(actor_id=$1 AND reason='ticket')
        AND bool_or(actor_id=$2 AND reason='') AND bool_and(before_value IS NULL AND after_value='null'::jsonb)
        FROM platform.audit_logs WHERE action='profiles.pii.read' AND target_id=$1::uuid::text`, user.ID, super.ID).Scan(&ok)
	if err != nil || !ok {
		t.Fatal("PII audit", err)
	}
	root.do("DELETE", "admin/bindings/"+global, "", 204)
	operator.do("POST", pii, `{"reason":"ticket"}`, 403)
	root.do("PUT", "admin/roles/"+reviewer, `{"expected_revision":1,"code":"reader","permissions":["platform.roles.read"]}`, 200)
	operator.do("GET", "admin/roles", "", 403)
	root.do("DELETE", "admin/roles/"+reviewer, `{"expected_revision":2}`, 204)
	if _, err = owner.Exec(t.Context(), "REVOKE INSERT ON platform.audit_logs FROM "+api.Config().RuntimeRole); err != nil {
		t.Fatal(err)
	}
	root.do("POST", pii, "{}", 500)
	root.do("POST", "admin/roles", `{"code":"rollback","permissions":["platform.audit.read"]}`, 500)
	if strings.Contains(root.do("GET", "admin/roles", "", 200).Body.String(), "rollback") {
		t.Fatal("unaudited role persisted")
	}
}

func TestSchoolPolicies(t *testing.T) {
	t.Parallel()
	api, _ := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	root, operator := client{t: t, api: api}, client{t: t, api: api}
	root.login("admin")
	operator.login("member")
	role := root.createRole("school", "platform.policies.read", "platform.policies.manage", "platform.audit.read")
	root.grant("member", role, `,"school":"east"`)
	const path = "admin/policies"
	const key = path + "/reviews.default_moderation_mode"
	operator.do("GET", path, "", 403)
	operator.school = "east"
	operator.do("GET", path, "", 403)
	operator.school = ""
	operator.do("GET", path+"?school=west", "", 403)
	got := decode[[]Policy](t, operator.do("GET", path+"?school=east", "", 200))
	want := []string{"catalog.my_schedule_enabled", "community.allow_anonymous", "community.default_moderation_mode", "community.posts_enabled", "groups.default_moderation_mode", "groups.enabled", "resources.allowed_file_groups", "resources.default_moderation_mode", "resources.max_file_size_mb", "resources.max_files_per_resource", "resources.upload_enabled", "reviews.default_moderation_mode", "reviews.edit_window_minutes", "reviews.low_score_fold_threshold", "reviews.min_reviews_for_rating", "wiki.edit_mode"}
	if len(got) != len(want) {
		t.Fatal(got)
	}
	for i, p := range got {
		if !p.School || p.Key != want[i] {
			t.Fatal(p)
		}
	}
	operator.do("PUT", key, `{"value":"pending","expected_revision":0,"school":"west","reason":"cross"}`, 403)
	operator.do("PUT", key, `{"value":"pending","expected_revision":0,"reason":"global"}`, 403)
	operator.do("PUT", key, `{"value":"pending","expected_revision":0,"school":"east"}`, 422)
	operator.do("PUT", key, `{"value":"pending","expected_revision":0,"school":"east","reason":"change"}`, 200)
	operator.do("GET", "admin/audit-logs?school=west", "", 403)
	log := operator.do("GET", "admin/audit-logs?school=east", "", 200)
	if !strings.Contains(log.Body.String(), "policy.update") || strings.Contains(log.Body.String(), "role.create") {
		t.Fatal(log.Body)
	}
}
