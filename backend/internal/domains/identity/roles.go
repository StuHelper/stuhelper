package identity

import (
	"context"
	"slices"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
)

type roleChange struct {
	Code        string   `json:"code" pattern:"^[a-z][a-z0-9_]{0,63}$"`
	Permissions []string `json:"permissions" nullable:"false" minItems:"1" uniqueItems:"true"`
	appcore.ReasonInput
}

type roleInput struct{ Body roleChange }

type replaceRoleInput struct {
	ID   string `path:"id" format:"uuid"`
	Body roleChange
}

type deleteInput struct {
	ID   string `path:"id" format:"uuid"`
	Body *appcore.ReasonInput
}

// Serialize permission replacement with binding changes for this role.
func lockRole(ctx context.Context, tx pgx.Tx, id string) (sqlc.RolesRow, error) {
	q := sqlc.New(tx)
	var r sqlc.RolesRow
	row, err := q.LockRole(ctx, id)
	r.ID, r.Code, r.IsSystem = row.ID, row.Code, row.IsSystem
	if err != nil {
		return r, err
	}
	r.Permissions, err = q.RolePermissions(ctx, id)
	return r, err
}

func (a *routes) saveRole(ctx context.Context, id string, in roleChange) (*output[sqlc.RolesRow], error) {
	registered := a.Permissions()
	for _, p := range in.Permissions {
		if !slices.Contains(registered, p) {
			return nil, appcore.Invalid()
		}
	}
	role := sqlc.RolesRow{ID: id, Code: in.Code, Permissions: in.Permissions}
	actor := appcore.CurrentSession(ctx)
	if in.Code == "super_admin" || !actor.CanDelegate(role, appcore.GlobalScope) {
		return nil, appcore.Forbidden()
	}
	err := a.Audited(ctx, in.Reason, func(tx pgx.Tx) (appcore.AuditEvent, error) {
		event := appcore.AuditEvent{Action: "role.create", Kind: "role", Scope: appcore.GlobalScope}
		var old sqlc.RolesRow
		var err error
		if id != "" {
			old, err = lockRole(ctx, tx, id)
			if err != nil {
				return event, err
			}
		}
		actor, err := appcore.AuthorizeInTx(ctx, tx, "platform.roles.manage", appcore.GlobalScope, in.Reason)
		if err != nil {
			return event, err
		}
		if !actor.CanDelegate(role, appcore.GlobalScope) {
			return event, appcore.Forbidden()
		}
		if id == "" {
			role.ID, err = sqlc.New(tx).CreateRole(ctx, in.Code)
			if err != nil {
				return event, err
			}
		} else {
			if old.IsSystem || !actor.CanDelegate(old, appcore.GlobalScope) {
				return event, appcore.Forbidden()
			}
			event.Action, event.Before = "role.update", old
			if err = sqlc.New(tx).RenameRole(ctx, sqlc.RenameRoleParams{Code: in.Code, ID: id}); err != nil {
				return event, err
			}
			if err = sqlc.New(tx).DeleteRolePermissions(ctx, id); err != nil {
				return event, err
			}
		}
		event.Target, event.After = role.ID, role
		err = sqlc.New(tx).AddRolePermissions(ctx, sqlc.AddRolePermissionsParams{RoleID: role.ID, Permissions: in.Permissions})
		return event, err
	})
	return &output[sqlc.RolesRow]{role}, err
}

func (a *routes) deleteRole(ctx context.Context, in *deleteInput) (*struct{}, error) {
	err := a.Audited(ctx, in.Body.Value(), func(tx pgx.Tx) (appcore.AuditEvent, error) {
		event := appcore.AuditEvent{Action: "role.delete", Kind: "role", Target: in.ID, Scope: appcore.GlobalScope}
		old, err := lockRole(ctx, tx, in.ID)
		if err != nil {
			return event, err
		}
		actor, err := appcore.AuthorizeInTx(ctx, tx, "platform.roles.manage", appcore.GlobalScope, in.Body.Value())
		if err != nil {
			return event, err
		}
		if old.IsSystem || !actor.CanDelegate(old, appcore.GlobalScope) {
			return event, appcore.Forbidden()
		}
		event.Before = old
		rows, err := sqlc.New(tx).DeleteRoleBindings(ctx, in.ID)
		if err != nil {
			return event, err
		}
		for _, row := range rows {
			b := BindingRecord{RoleCode: old.Code, ID: row.ID, UserID: row.UserID, School: row.School, Module: row.Module}
			if err = a.notifyBinding(ctx, tx, b, "system.role_revoked"); err != nil {
				return event, err
			}
		}
		err = sqlc.New(tx).DeleteRole(ctx, in.ID)
		return event, err
	})
	return &struct{}{}, err
}

type bindingInput struct {
	Body struct {
		Username string `json:"username" pattern:"^[a-z][a-z0-9_]{2,31}$"`
		RoleID   string `json:"role_id" format:"uuid"`
		appcore.Scope
		appcore.ReasonInput
	}
}

func (in *bindingInput) AuthorizationScope() appcore.Scope {
	return in.Body.Scope
}

type unbindInput struct {
	ID   string `path:"id" format:"uuid"`
	Body *appcore.ReasonInput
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

func bindingScope(b BindingRecord) appcore.Scope {
	return appcore.Scope{School: b.School, Campus: b.Campus, Module: b.Module, GroupID: b.GroupID}
}

func (a *routes) notifyBinding(ctx context.Context, tx pgx.Tx, b BindingRecord, key string) error {
	return a.NotifyTx(ctx, tx, appcore.NotificationEvent{OwnerID: b.UserID, ActorID: appcore.Current(ctx).ID, SourceModule: "platform",
		TargetKind: "role_binding", TargetID: b.ID, TitleKey: key, DedupKey: "binding:" + b.ID + ":" + key,
		Params: appcore.NotificationParams{RoleCode: b.RoleCode, School: b.School, Module: b.Module}})
}

func (a *routes) bind(ctx context.Context, in *bindingInput) (*output[BindingView], error) {
	v := in.Body
	if !appcore.ValidBindingScope(v.Scope) {
		return nil, appcore.Invalid()
	}
	var b BindingRecord
	err := a.Audited(ctx, v.Reason, func(tx pgx.Tx) (appcore.AuditEvent, error) {
		event := appcore.AuditEvent{Action: "binding.create", Kind: "binding", Scope: v.Scope}
		role, err := lockRole(ctx, tx, v.RoleID)
		if err != nil {
			return event, err
		}

		// Reciprocal grants need KEY SHARE on each other's target for the audit actor FK.
		user, err := sqlc.New(tx).LockBindingUser(ctx, v.Username)
		if err != nil {
			return event, err
		}
		actor, err := appcore.AuthorizeInTx(ctx, tx, "platform.bindings.manage", v.Scope, v.Reason)
		if err != nil {
			return event, err
		}
		if !actor.CanDelegate(role, v.Scope) || (role.IsSystem && v.Scope != appcore.GlobalScope) {
			return event, appcore.Forbidden()
		}
		if v.Module == "wiki" && v.GroupID != "*" {
			valid, err := sqlc.New(tx).WikiActiveSection(ctx, sqlc.WikiActiveSectionParams{School: v.School, Section: strings.TrimPrefix(v.GroupID, "wiki.")})
			if err != nil {
				return event, err
			}
			if !valid {
				return event, appcore.Invalid()
			}
		}
		if !user.Active {
			return event, appcore.Conflict()
		}
		row, err := sqlc.New(tx).CreateBinding(ctx, sqlc.CreateBindingParams{
			Uid:     user.ID,
			RoleID:  v.RoleID,
			School:  v.School,
			Campus:  v.Campus,
			Module:  v.Module,
			GroupID: v.GroupID,
		})
		b = BindingRecord(row)
		event.Target, event.After = b.ID, b
		if err == nil {
			err = a.notifyBinding(ctx, tx, b, "system.role_granted")
		}
		return event, err
	})
	return &output[BindingView]{BindingView{BindingRecord: b, CanRevoke: true}}, err
}

func (a *routes) unbind(ctx context.Context, in *unbindInput) (*struct{}, error) {
	actor := appcore.CurrentSession(ctx)
	err := a.Audited(ctx, in.Body.Value(), func(tx pgx.Tx) (appcore.AuditEvent, error) {
		event := appcore.AuditEvent{Action: "binding.delete", Kind: "binding", Target: in.ID}
		row, err := sqlc.New(tx).FindBinding(ctx, in.ID)
		b := BindingRecord(row)
		if err != nil {
			return event, err
		}
		event.Scope = bindingScope(b)
		event.Before = b
		if !actor.Allows("platform.bindings.manage", event.Scope) {
			return event, appcore.Forbidden()
		}
		role, err := lockRole(ctx, tx, b.RoleID)
		if err != nil {
			return event, err
		}
		actor, err := appcore.AuthorizeInTx(ctx, tx, "platform.bindings.manage", event.Scope, in.Body.Value())
		if err != nil {
			return event, err
		}
		if !actor.CanDelegate(role, event.Scope) {
			return event, appcore.Forbidden()
		}
		if role.IsSystem && role.Code == "super_admin" && event.Scope == appcore.GlobalScope {
			if err = appcore.GuardGlobalAdmin(ctx, tx, b.RoleID, b.UserID); err != nil {
				return event, err
			}
		}
		affected, err := sqlc.New(tx).DeleteBinding(ctx, b.ID)
		if err == nil && affected == 0 {
			return event, appcore.NotFound()
		}
		if err == nil {
			err = a.notifyBinding(ctx, tx, b, "system.role_revoked")
		}
		return event, err
	})
	return &struct{}{}, err
}

func (a *routes) accessRoutes() {
	const base = "/api/v1/admin/"
	appcore.Register(a.API, op("GET", base+"roles", "roles"), appcore.AdminPolicy("platform.roles.read", appcore.ScopeGlobal), func(ctx context.Context, _ *struct{}) (*output[[]sqlc.RolesRow], error) {
		roles, err := a.Queries().Roles(ctx)
		return &output[[]sqlc.RolesRow]{roles}, err
	})
	appcore.Register(a.API, op("GET", base+"assignable-roles", "assignableRoles"), appcore.AdminPolicy("platform.bindings.read", appcore.ScopeScoped), func(ctx context.Context, in *appcore.ScopeFilter) (*output[[]sqlc.RolesRow], error) {
		scope := in.FilterScope()
		actor := appcore.CurrentSession(ctx)
		roles, err := a.Queries().Roles(ctx)
		if err != nil {
			return nil, err
		}
		allowed := make([]sqlc.RolesRow, 0, len(roles))
		for _, role := range roles {
			if actor.CanDelegate(role, scope) && (!role.IsSystem || scope == appcore.GlobalScope) {
				allowed = append(allowed, role)
			}
		}
		return &output[[]sqlc.RolesRow]{allowed}, nil
	})
	manage := appcore.AdminPolicy("platform.roles.manage", appcore.ScopeGlobal)
	appcore.Register(a.API, op("POST", base+"roles", "createRole"), manage, func(ctx context.Context, in *roleInput) (*output[sqlc.RolesRow], error) {
		return a.saveRole(ctx, "", in.Body)
	})
	appcore.Register(a.API, op("PUT", base+"roles/{id}", "replaceRole"), manage, func(ctx context.Context, in *replaceRoleInput) (*output[sqlc.RolesRow], error) {
		return a.saveRole(ctx, in.ID, in.Body)
	})
	appcore.Register(a.API, op("DELETE", base+"roles/{id}", "deleteRole"), manage, a.deleteRole)
	appcore.Register(a.API, op("GET", base+"bindings", "bindings"), appcore.AdminPolicy("platform.bindings.read", appcore.ScopeScoped), func(ctx context.Context, in *appcore.ScopeFilter) (*output[[]BindingView], error) {
		scope := in.FilterScope()
		actor := appcore.CurrentSession(ctx)
		rows, err := a.Queries().Bindings(ctx, sqlc.BindingsParams{School: scope.School, Campus: scope.Campus, Module: scope.Module, GroupID: scope.GroupID})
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
				CanRevoke:     actor.Allows("platform.bindings.manage", rowScope) && actor.CanDelegate(role, rowScope),
			})
		}
		return &output[[]BindingView]{views}, nil
	})
	appcore.Register(a.API, op("POST", base+"bindings", "createBinding"), appcore.AdminPolicy("platform.bindings.manage", appcore.ScopeScoped), a.bind)
	appcore.Register(a.API, op("DELETE", base+"bindings/{id}", "deleteBinding"), appcore.AdminPolicy("platform.bindings.manage", appcore.ScopeResource), a.unbind)
	appcore.Register(a.API, op("POST", base+"users/{username}/pii", "readPII"), appcore.AdminPolicy("profiles.pii.read", appcore.ScopeGlobal), a.readPII)
}
