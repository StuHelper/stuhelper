package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/admin"
)

func (c client) createRole(code string, permissions ...string) string {
	c.t.Helper()
	body := fmt.Sprintf(`{"code":%q,"permissions":["%s"]}`, code, strings.Join(permissions, `","`))
	return decode[sqlc.RolesRow](c.t, c.do("POST", "admin/roles", body, 200)).ID
}

func (c client) grant(uid, role, scope string) string {
	c.t.Helper()
	body := fmt.Sprintf(`{"user_id":%q,"role_id":%q%s}`, uid, role, scope)
	return decode[sqlc.BindingsRow](c.t, c.do("POST", "admin/bindings", body, 200)).ID
}

func TestDelegation(t *testing.T) {
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	root, operator := client{t: t, api: api}, client{t: t, api: api}
	super := root.login("admin")
	user := operator.login("member")
	if !super.IsSuperAdmin || len(super.Permissions) != 8 || len(super.Grants) != 8 {
		t.Fatal(super)
	}
	if len(user.Grants) != 0 {
		t.Fatal(user.Grants)
	}
	roles := decode[[]sqlc.RolesRow](t, root.do("GET", "admin/roles", "", 200))
	if len(roles) != 1 || !roles[0].IsSystem || len(roles[0].Permissions) != 8 {
		t.Fatal(roles)
	}
	// Stale permissions on super_admin are pruned on re-sync.
	if _, err := owner.Exec(t.Context(), `INSERT INTO platform.role_permissions(role_id,permission) VALUES ($1,'legacy.obsolete.read')`, roles[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := sqlc.New(owner).SeedPermissions(t.Context(), roles[0].Permissions); err != nil {
		t.Fatal(err)
	}
	if refreshed := decode[[]sqlc.RolesRow](t, root.do("GET", "admin/roles", "", 200)); len(refreshed[0].Permissions) != 8 {
		t.Fatal(refreshed)
	}
	// Deleting the last super_admin binding must fail with 409 conflict to prevent lockout.
	superBindings := decode[[]sqlc.BindingsRow](t, root.do("GET", "admin/bindings", "", 200))
	if len(superBindings) != 1 || superBindings[0].Username != "admin" || superBindings[0].RoleCode != "super_admin" {
		t.Fatal(superBindings)
	}
	root.do("DELETE", "admin/bindings/"+superBindings[0].ID, "", 409)

	root.do("DELETE", "admin/roles/"+roles[0].ID, "", 403)
	root.do("PUT", "admin/roles/"+roles[0].ID, `{"code":"other","permissions":["profiles.pii.read"]}`, 403)
	root.do("POST", "admin/roles", `{"code":"empty","permissions":[]}`, 422)
	root.do("POST", "admin/roles", `{"code":"empty","permissions":null}`, 422)
	root.do("POST", "admin/roles", `{"code":"bad","permissions":["unknown"]}`, 422)

	const scope = `,"school":"east","campus":"north","module":"reviews","group_id":"editors"`
	const query = "?school=east&campus=north&module=reviews&group_id=editors"
	manager := root.createRole("manager", "platform.bindings.manage", "platform.bindings.read", "platform.audit.read")
	reviewer := root.createRole("reviewer", "profiles.pii.read")
	platform := root.createRole("observer", "platform.audit.read")
	binding := root.grant(user.ID, manager, scope)
	user = decode[Principal](t, operator.do("GET", "auth/session", "", 200))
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
	// X-School-ID header must not override missing query parameters on scoped binding/audit lists.
	operator.school = "east"
	operator.do("GET", "admin/bindings?campus=north&module=reviews&group_id=editors", "", 403)
	operator.school = ""

	if assignable := decode[[]sqlc.RolesRow](t, operator.do("GET", "admin/assignable-roles"+query, "", 200)); len(assignable) != 0 {
		t.Fatal("expected no assignable roles before reviewer grant", assignable)
	}
	bindings := decode[[]sqlc.BindingsRow](t, operator.do("GET", "admin/bindings"+query, "", 200))
	if len(bindings) != 1 || bindings[0].ID != binding || bindings[0].Username != "member" || bindings[0].RoleCode != "manager" {
		t.Fatal(bindings)
	}
	page := decode[admin.Page](t, operator.do("GET", "admin/audit-logs"+query, "", 200))
	if len(page.Items) != 1 || page.Items[0].Target != binding || page.Items[0].TargetType != "binding" || page.Items[0].School != "east" || page.Items[0].Module != "reviews" {
		t.Fatal(page)
	}
	delegate := func(role, scope string, status int) {
		t.Helper()
		body := fmt.Sprintf(`{"user_id":%q,"role_id":%q,"reason":"delegate"%s}`, super.ID, role, scope)
		operator.do("POST", "admin/bindings", body, status)
	}
	delegate(reviewer, scope, 403)
	delegate(platform, scope, 403)
	delegate(roles[0].ID, scope, 403)
	root.grant(user.ID, reviewer, scope)
	assignable := decode[[]sqlc.RolesRow](t, operator.do("GET", "admin/assignable-roles"+query, "", 200))
	if len(assignable) != 1 || assignable[0].ID != reviewer {
		t.Fatal("expected only reviewer assignable", assignable)
	}
	operator.do("POST", "admin/users/member/pii", `{"reason":"check"}`, 403)
	delegate(reviewer, strings.Replace(scope, "east", "other", 1), 403)
	delegate(reviewer, strings.Replace(scope, "reviews", "*", 1), 403)
	body := fmt.Sprintf(`{"user_id":%q,"role_id":%q%s}`, super.ID, reviewer, scope)
	operator.do("POST", "admin/bindings", body, 422)
	delegated := operator.grant(super.ID, reviewer, scope+`,"reason":"valid"`)
	operator.do("DELETE", "admin/bindings/"+delegated, "", 422)
	operator.do("DELETE", "admin/bindings/"+delegated, `{"reason":"end"}`, 204)
	operator.do("DELETE", "admin/bindings/"+binding, `{"reason":"platform"}`, 403)
	root.do("DELETE", "admin/bindings/"+binding, "", 204)
	operator.do("GET", "admin/bindings"+query, "", 403)

	global := root.grant(user.ID, reviewer, "")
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
	root.do("PUT", "admin/roles/"+reviewer, `{"code":"reader","permissions":["platform.roles.read"]}`, 200)
	operator.do("GET", "admin/roles", "", 403)
	root.do("DELETE", "admin/roles/"+reviewer, "", 204)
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
	api, _ := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	root, operator := client{t: t, api: api}, client{t: t, api: api}
	root.login("admin")
	user := operator.login("member")
	role := root.createRole("school", "platform.policies.read", "platform.policies.manage", "platform.audit.read")
	root.grant(user.ID, role, `,"school":"east"`)
	const path = "admin/policies"
	const key = path + "/reviews.default_moderation_mode"
	operator.do("GET", path, "", 403)
	operator.school = "west"
	operator.do("GET", path, "", 403)
	operator.school = "east"
	if got := decode[[]Policy](t, operator.do("GET", path, "", 200)); len(got) != 1 || !got[0].School {
		t.Fatal(got)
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
