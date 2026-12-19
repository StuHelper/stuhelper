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
		if id == "" {
			if err := tx.QueryRow(ctx, "INSERT INTO platform.roles(code) VALUES ($1) RETURNING id::text", in.Code).Scan(&role.ID); err != nil {
				return event, err
			}
		} else {
			old, err := lockRole(ctx, tx, id)
			if err != nil {
				return event, err
			}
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
		_, err := tx.Exec(ctx, "INSERT INTO platform.role_permissions(role_id,permission) SELECT $1,unnest($2::text[])", role.ID, in.Permissions)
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
		if old.IsSystem || !currentSession(ctx).canDelegate(old, globalScope) {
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
		UserID string `json:"user_id" format:"uuid"`
		RoleID string `json:"role_id" format:"uuid"`
		Scope
		ReasonInput
	}
}

func (in *bindingInput) AuthorizationScope(context.Context, *API) (Scope, error) {
	return in.Body.Scope, nil
}

type unbindInput struct {
	ID      string `path:"id" format:"uuid"`
	Body    *ReasonInput
	binding sqlc.BindingsRow
}

func bindingScope(b sqlc.BindingsRow) Scope {
	return Scope{School: b.School, Campus: b.Campus, Module: b.Module, GroupID: b.GroupID}
}

func (in *unbindInput) AuthorizationScope(ctx context.Context, a *API) (Scope, error) {
	b := &in.binding
	err := a.Pool().QueryRow(ctx, `SELECT id::text,user_id::text,role_id::text,school,campus,module,group_id
        FROM platform.role_bindings WHERE id=$1`, in.ID).Scan(&b.ID, &b.UserID, &b.RoleID, &b.School, &b.Campus, &b.Module, &b.GroupID)
	return bindingScope(*b), resourceError(err)
}

func (a *API) bind(ctx context.Context, in *bindingInput) (*output[sqlc.BindingsRow], error) {
	v := in.Body
	b := sqlc.BindingsRow{UserID: v.UserID, RoleID: v.RoleID, School: v.School, Campus: v.Campus, Module: v.Module, GroupID: v.GroupID}
	err := a.audited(ctx, v.Reason, func(tx pgx.Tx) (auditEvent, error) {
		event := auditEvent{action: "binding.create", kind: "binding", scope: v.Scope}
		role, err := lockRole(ctx, tx, b.RoleID)
		if err != nil {
			return event, err
		}
		if !currentSession(ctx).canDelegate(role, v.Scope) || (role.IsSystem && v.Scope != globalScope) {
			return event, forbidden()
		}
		err = tx.QueryRow(ctx, `INSERT INTO platform.role_bindings(user_id,role_id,school,campus,module,group_id)
            VALUES ($1,$2,$3,$4,$5,$6) RETURNING id::text`, b.UserID, b.RoleID, b.School, b.Campus, b.Module, b.GroupID).Scan(&b.ID)
		event.target, event.after = b.ID, b
		return event, err
	})
	return &output[sqlc.BindingsRow]{b}, err
}

func (a *API) unbind(ctx context.Context, in *unbindInput) (*struct{}, error) {
	b := in.binding
	err := a.audited(ctx, in.Body.value(), func(tx pgx.Tx) (auditEvent, error) {
		event := auditEvent{action: "binding.delete", kind: "binding", scope: bindingScope(b), target: b.ID, before: b}
		role, err := lockRole(ctx, tx, b.RoleID)
		if err != nil {
			return event, err
		}
		if !currentSession(ctx).canDelegate(role, event.scope) {
			return event, forbidden()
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
	member := RoutePolicy{Auth: Member, Cache: CacheNoStore, Guard: None, Consent: Exempt}
	Register(a, op("GET", base+"me/navigation", "navigation"), member, func(ctx context.Context, _ *struct{}) (*output[[]Grant], error) {
		return &output[[]Grant]{currentSession(ctx).grants}, nil
	})
	Register(a, op("GET", base+"roles", "roles"), adminPolicy("platform.roles.read", ScopeGlobal), func(ctx context.Context, _ *struct{}) (*output[[]sqlc.RolesRow], error) {
		roles, err := a.store.queries.Roles(ctx)
		return &output[[]sqlc.RolesRow]{roles}, err
	})
	manage := adminPolicy("platform.roles.manage", ScopeGlobal)
	Register(a, op("POST", base+"roles", "createRole"), manage, func(ctx context.Context, in *roleInput) (*output[sqlc.RolesRow], error) {
		return a.saveRole(ctx, "", in.Body)
	})
	Register(a, op("PUT", base+"roles/{id}", "replaceRole"), manage, func(ctx context.Context, in *replaceRoleInput) (*output[sqlc.RolesRow], error) {
		return a.saveRole(ctx, in.ID, in.Body)
	})
	Register(a, op("DELETE", base+"roles/{id}", "deleteRole"), manage, a.deleteRole)
	Register(a, op("GET", base+"bindings", "bindings"), adminPolicy("platform.bindings.read", ScopeScoped), func(ctx context.Context, in *ScopeFilter) (*output[[]sqlc.BindingsRow], error) {
		scope := in.scope()
		rows, err := a.store.queries.Bindings(ctx, sqlc.BindingsParams{School: scope.School, Campus: scope.Campus, Module: scope.Module, GroupID: scope.GroupID})
		if rows == nil {
			rows = []sqlc.BindingsRow{}
		}
		return &output[[]sqlc.BindingsRow]{rows}, err
	})
	bind := adminPolicy("platform.bindings.manage", ScopeScoped)
	Register(a, op("POST", base+"bindings", "createBinding"), bind, a.bind)
	Register(a, op("DELETE", base+"bindings/{id}", "deleteBinding"), bind, a.unbind)
	Register(a, op("POST", base+"users/{username}/pii", "readPII"), adminPolicy("profiles.pii.read", ScopeGlobal), a.readPII)
}
