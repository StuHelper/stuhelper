package app

import (
	"context"
	"slices"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/jackc/pgx/v5"
)

type roleChange struct {
	Code        string   `json:"code" pattern:"^[a-z][a-z0-9_]{0,63}$"`
	Permissions []string `json:"permissions" nullable:"false" minItems:"1" uniqueItems:"true"`
	ReasonInput
}

type roleInput struct{ Body roleChange }

type replaceRoleInput struct {
	ID   string `path:"id" format:"uuid"`
	Body roleChange
}

type deleteInput struct {
	ID   string `path:"id" format:"uuid"`
	Body *ReasonInput
}

func (s session) canDelegate(role sqlc.RolesRow, scope Scope) bool {
	if s.IsSuperAdmin {
		return true
	}
	if role.IsSystem || role.Code == "super_admin" {
		return false
	}
	for _, permission := range role.Permissions {
		if strings.HasPrefix(permission, "platform.") || !s.allows(permission, scope) {
			return false
		}
	}
	return true
}

// Serialize permission replacement with binding changes for this role.
func lockRole(ctx context.Context, tx pgx.Tx, id string) (sqlc.RolesRow, error) {
	var r sqlc.RolesRow
	err := tx.QueryRow(ctx, `SELECT id::text,code,is_system FROM platform.roles WHERE id=$1 FOR UPDATE`, id).Scan(&r.ID, &r.Code, &r.IsSystem)
	if err != nil {
		return r, err
	}
	err = tx.QueryRow(ctx, `SELECT ARRAY(SELECT permission FROM platform.role_permissions WHERE role_id=$1 ORDER BY permission)`, id).Scan(&r.Permissions)
	return r, err
}

// Serialize both closure and binding changes on the system role before locking a user.
// Use a separate statement after the lock so READ COMMITTED sees the previous holder's commit.
func guardClosure(ctx context.Context, tx pgx.Tx, uid string) error {
	var roleID string
	if err := tx.QueryRow(ctx, "SELECT id::text FROM platform.roles WHERE code='super_admin' AND is_system FOR UPDATE").Scan(&roleID); err != nil {
		return err
	}
	return guardGlobalAdmin(ctx, tx, roleID, uid)
}

func guardGlobalAdmin(ctx context.Context, tx pgx.Tx, roleID, uid string) error {
	var protected bool
	err := tx.QueryRow(ctx, `WITH admins AS (
 SELECT u.id, (`+activeUserSQL+`) AS active FROM platform.role_bindings b JOIN identity.users u ON u.id=b.user_id
 WHERE b.role_id=$1 AND b.school='*' AND b.campus='*' AND b.module='*' AND b.group_id='*'
 )
 SELECT EXISTS(SELECT FROM admins WHERE id=$2) AND NOT EXISTS(SELECT FROM admins WHERE id<>$2 AND active)`, roleID, uid).Scan(&protected)
	if err != nil {
		return err
	}
	if protected {
		return conflict()
	}
	return nil
}

func (a *API) saveRole(ctx context.Context, id string, in roleChange) (*output[sqlc.RolesRow], error) {
	registered := a.permissions()
	for _, p := range in.Permissions {
		if !slices.Contains(registered, p) {
			return nil, invalid()
		}
	}
	role := sqlc.RolesRow{ID: id, Code: in.Code, Permissions: in.Permissions}
	actor := currentSession(ctx)
	if in.Code == "super_admin" || !actor.canDelegate(role, globalScope) {
		return nil, forbidden()
	}
	err := a.audited(ctx, in.Reason, func(tx pgx.Tx) (auditEvent, error) {
		event := auditEvent{action: "role.create", kind: "role", scope: globalScope}
		var old sqlc.RolesRow
		var err error
		if id != "" {
			old, err = lockRole(ctx, tx, id)
			if err != nil {
				return event, err
			}
		}
		actor, err := authorizeInTx(ctx, tx, "platform.roles.manage", globalScope, in.Reason)
		if err != nil {
			return event, err
		}
		if !actor.canDelegate(role, globalScope) {
			return event, forbidden()
		}
		if id == "" {
			if err := tx.QueryRow(ctx, "INSERT INTO platform.roles(code) VALUES ($1) RETURNING id::text", in.Code).Scan(&role.ID); err != nil {
				return event, err
			}
		} else {
			if old.IsSystem || !actor.canDelegate(old, globalScope) {
				return event, forbidden()
			}
			event.action, event.before = "role.update", old
			if _, err = tx.Exec(ctx, "UPDATE platform.roles SET code=$2,updated_at=now() WHERE id=$1", id, in.Code); err != nil {
				return event, err
			}
			if _, err = tx.Exec(ctx, "DELETE FROM platform.role_permissions WHERE role_id=$1", id); err != nil {
				return event, err
			}
		}
		event.target, event.after = role.ID, role
		_, err = tx.Exec(ctx, "INSERT INTO platform.role_permissions(role_id,permission) SELECT $1,unnest($2::text[])", role.ID, in.Permissions)
		return event, err
	})
	return &output[sqlc.RolesRow]{role}, err
}

func (a *API) deleteRole(ctx context.Context, in *deleteInput) (*struct{}, error) {
	err := a.audited(ctx, in.Body.value(), func(tx pgx.Tx) (auditEvent, error) {
		event := auditEvent{action: "role.delete", kind: "role", target: in.ID, scope: globalScope}
		old, err := lockRole(ctx, tx, in.ID)
		if err != nil {
			return event, err
		}
		actor, err := authorizeInTx(ctx, tx, "platform.roles.manage", globalScope, in.Body.value())
		if err != nil {
			return event, err
		}
		if old.IsSystem || !actor.canDelegate(old, globalScope) {
			return event, forbidden()
		}
		event.before = old
		_, err = tx.Exec(ctx, "DELETE FROM platform.roles WHERE id=$1", in.ID)
		return event, err
	})
	return &struct{}{}, err
}

type bindingInput struct {
	Body struct {
		Username string `json:"username" pattern:"^[a-z][a-z0-9_]{2,31}$"`
		RoleID   string `json:"role_id" format:"uuid"`
		Scope
		ReasonInput
	}
}

func (in *bindingInput) AuthorizationScope() Scope {
	return in.Body.Scope
}

type unbindInput struct {
	ID   string `path:"id" format:"uuid"`
	Body *ReasonInput
}

type BindingRecord struct {
	ID          string `json:"id"`
	UserID      string `json:"user_id"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	RoleID      string `json:"role_id"`
	RoleCode    string `json:"role_code"`
	School      string `json:"school"`
	Campus      string `json:"campus"`
	Module      string `json:"module"`
	GroupID     string `json:"group_id"`
}

type BindingView struct {
	BindingRecord
	CanRevoke bool `json:"can_revoke"`
}

func bindingScope(b BindingRecord) Scope {
	return Scope{School: b.School, Campus: b.Campus, Module: b.Module, GroupID: b.GroupID}
}

func (a *API) bind(ctx context.Context, in *bindingInput) (*output[BindingView], error) {
	v := in.Body
	var b BindingRecord
	err := a.audited(ctx, v.Reason, func(tx pgx.Tx) (auditEvent, error) {
		event := auditEvent{action: "binding.create", kind: "binding", scope: v.Scope}
		role, err := lockRole(ctx, tx, v.RoleID)
		if err != nil {
			return event, err
		}
		var userID string
		var active bool
		if err = tx.QueryRow(ctx, "SELECT id::text,"+activeUserSQL+" FROM identity.users WHERE username=$1 FOR UPDATE", v.Username).Scan(&userID, &active); err != nil {
			return event, err
		}
		actor, err := authorizeInTx(ctx, tx, "platform.bindings.manage", v.Scope, v.Reason)
		if err != nil {
			return event, err
		}
		if !actor.canDelegate(role, v.Scope) || (role.IsSystem && v.Scope != globalScope) {
			return event, forbidden()
		}
		if !active {
			return event, conflict()
		}
		err = tx.QueryRow(ctx, `WITH inserted AS (
            INSERT INTO platform.role_bindings(user_id,role_id,school,campus,module,group_id)
            VALUES ($1,$2,$3,$4,$5,$6) RETURNING id,user_id,role_id,school,campus,module,group_id
        )
        SELECT b.id::text,b.user_id::text,u.username,u.display_name,b.role_id::text,r.code,b.school,b.campus,b.module,b.group_id
        FROM inserted b JOIN identity.users u ON u.id=b.user_id JOIN platform.roles r ON r.id=b.role_id`,
			userID, v.RoleID, v.School, v.Campus, v.Module, v.GroupID).Scan(
			&b.ID, &b.UserID, &b.Username, &b.DisplayName, &b.RoleID, &b.RoleCode, &b.School, &b.Campus, &b.Module, &b.GroupID)
		event.target, event.after = b.ID, b
		return event, err
	})
	return &output[BindingView]{BindingView{BindingRecord: b, CanRevoke: true}}, err
}

func (a *API) unbind(ctx context.Context, in *unbindInput) (*struct{}, error) {
	actor := currentSession(ctx)
	err := a.audited(ctx, in.Body.value(), func(tx pgx.Tx) (auditEvent, error) {
		var b BindingRecord
		event := auditEvent{action: "binding.delete", kind: "binding", target: in.ID}
		err := tx.QueryRow(ctx, `SELECT b.id::text,b.user_id::text,u.username,u.display_name,b.role_id::text,r.code,b.school,b.campus,b.module,b.group_id
            FROM platform.role_bindings b
            JOIN identity.users u ON u.id=b.user_id
            JOIN platform.roles r ON r.id=b.role_id
            WHERE b.id=$1`, in.ID).Scan(
			&b.ID, &b.UserID, &b.Username, &b.DisplayName, &b.RoleID, &b.RoleCode, &b.School, &b.Campus, &b.Module, &b.GroupID)
		if err != nil {
			return event, err
		}
		event.scope = bindingScope(b)
		event.before = b
		if !actor.allows("platform.bindings.manage", event.scope) {
			return event, forbidden()
		}
		role, err := lockRole(ctx, tx, b.RoleID)
		if err != nil {
			return event, err
		}
		actor, err := authorizeInTx(ctx, tx, "platform.bindings.manage", event.scope, in.Body.value())
		if err != nil {
			return event, err
		}
		if !actor.canDelegate(role, event.scope) {
			return event, forbidden()
		}
		if role.IsSystem && role.Code == "super_admin" && event.scope == globalScope {
			if err = guardGlobalAdmin(ctx, tx, b.RoleID, b.UserID); err != nil {
				return event, err
			}
		}
		tag, err := tx.Exec(ctx, "DELETE FROM platform.role_bindings WHERE id=$1", b.ID)
		if err == nil && tag.RowsAffected() == 0 {
			return event, notFound()
		}
		return event, err
	})
	return &struct{}{}, err
}

func (a *API) accessRoutes() {
	const base = "/api/v1/admin/"
	Register(a, op("GET", base+"roles", "roles"), adminPolicy("platform.roles.read", ScopeGlobal), func(ctx context.Context, _ *struct{}) (*output[[]sqlc.RolesRow], error) {
		roles, err := a.store.queries.Roles(ctx)
		return &output[[]sqlc.RolesRow]{roles}, err
	})
	Register(a, op("GET", base+"assignable-roles", "assignableRoles"), adminPolicy("platform.bindings.read", ScopeScoped), func(ctx context.Context, in *ScopeFilter) (*output[[]sqlc.RolesRow], error) {
		scope := in.scope()
		actor := currentSession(ctx)
		roles, err := a.store.queries.Roles(ctx)
		if err != nil {
			return nil, err
		}
		allowed := make([]sqlc.RolesRow, 0, len(roles))
		for _, role := range roles {
			if actor.canDelegate(role, scope) && (!role.IsSystem || scope == globalScope) {
				allowed = append(allowed, role)
			}
		}
		return &output[[]sqlc.RolesRow]{allowed}, nil
	})
	manage := adminPolicy("platform.roles.manage", ScopeGlobal)
	Register(a, op("POST", base+"roles", "createRole"), manage, func(ctx context.Context, in *roleInput) (*output[sqlc.RolesRow], error) {
		return a.saveRole(ctx, "", in.Body)
	})
	Register(a, op("PUT", base+"roles/{id}", "replaceRole"), manage, func(ctx context.Context, in *replaceRoleInput) (*output[sqlc.RolesRow], error) {
		return a.saveRole(ctx, in.ID, in.Body)
	})
	Register(a, op("DELETE", base+"roles/{id}", "deleteRole"), manage, a.deleteRole)
	Register(a, op("GET", base+"bindings", "bindings"), adminPolicy("platform.bindings.read", ScopeScoped), func(ctx context.Context, in *ScopeFilter) (*output[[]BindingView], error) {
		scope := in.scope()
		actor := currentSession(ctx)
		rows, err := a.store.queries.Bindings(ctx, sqlc.BindingsParams{School: scope.School, Campus: scope.Campus, Module: scope.Module, GroupID: scope.GroupID})
		if err != nil {
			return nil, err
		}
		views := make([]BindingView, 0, len(rows))
		for _, row := range rows {
			rec := BindingRecord{
				ID: row.ID, UserID: row.UserID, Username: row.Username, DisplayName: row.DisplayName,
				RoleID: row.RoleID, RoleCode: row.RoleCode,
				School: row.School, Campus: row.Campus, Module: row.Module, GroupID: row.GroupID,
			}
			role := sqlc.RolesRow{ID: row.RoleID, Code: row.RoleCode, IsSystem: row.RoleIsSystem, Permissions: row.RolePermissions}
			rowScope := bindingScope(rec)
			views = append(views, BindingView{
				BindingRecord: rec,
				CanRevoke:     actor.allows("platform.bindings.manage", rowScope) && actor.canDelegate(role, rowScope),
			})
		}
		return &output[[]BindingView]{views}, nil
	})
	Register(a, op("POST", base+"bindings", "createBinding"), adminPolicy("platform.bindings.manage", ScopeScoped), a.bind)
	Register(a, op("DELETE", base+"bindings/{id}", "deleteBinding"), adminPolicy("platform.bindings.manage", ScopeResource), a.unbind)
	Register(a, op("POST", base+"users/{username}/pii", "readPII"), adminPolicy("profiles.pii.read", ScopeGlobal), a.readPII)
}
