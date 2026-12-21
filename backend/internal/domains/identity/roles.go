package identity

import (
	"context"
	"slices"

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
	var r sqlc.RolesRow
	err := tx.QueryRow(ctx, `SELECT id::text,code,is_system FROM platform.roles WHERE id=$1 FOR UPDATE`, id).Scan(&r.ID, &r.Code, &r.IsSystem)
	if err != nil {
		return r, err
	}
	err = tx.QueryRow(ctx, `SELECT ARRAY(SELECT permission FROM platform.role_permissions WHERE role_id=$1 ORDER BY permission)`, id).Scan(&r.Permissions)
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
			if err := tx.QueryRow(ctx, "INSERT INTO platform.roles(code) VALUES ($1) RETURNING id::text", in.Code).Scan(&role.ID); err != nil {
				return event, err
			}
		} else {
			if old.IsSystem || !actor.CanDelegate(old, appcore.GlobalScope) {
				return event, appcore.Forbidden()
			}
			event.Action, event.Before = "role.update", old
			if _, err = tx.Exec(ctx, "UPDATE platform.roles SET code=$2,updated_at=now() WHERE id=$1", id, in.Code); err != nil {
				return event, err
			}
			if _, err = tx.Exec(ctx, "DELETE FROM platform.role_permissions WHERE role_id=$1", id); err != nil {
				return event, err
			}
		}
		event.Target, event.After = role.ID, role
		_, err = tx.Exec(ctx, "INSERT INTO platform.role_permissions(role_id,permission) SELECT $1,unnest($2::text[])", role.ID, in.Permissions)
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
		rows, err := tx.Query(ctx, `DELETE FROM platform.role_bindings WHERE role_id=$1
			RETURNING id::text, user_id::text, school, module`, in.ID)
		if err != nil {
			return event, err
		}
		bindings, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (BindingRecord, error) {
			b := BindingRecord{RoleCode: old.Code}
			err := row.Scan(&b.ID, &b.UserID, &b.School, &b.Module)
			return b, err
		})
		if err != nil {
			return event, err
		}
		for _, b := range bindings {
			if err = a.notifyBinding(ctx, tx, b, "system.role_revoked"); err != nil {
				return event, err
			}
		}
		_, err = tx.Exec(ctx, "DELETE FROM platform.roles WHERE id=$1", in.ID)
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
	var b BindingRecord
	err := a.Audited(ctx, v.Reason, func(tx pgx.Tx) (appcore.AuditEvent, error) {
		event := appcore.AuditEvent{Action: "binding.create", Kind: "binding", Scope: v.Scope}
		role, err := lockRole(ctx, tx, v.RoleID)
		if err != nil {
			return event, err
		}
		var userID string
		var active bool
		// Reciprocal grants need KEY SHARE on each other's target for the audit actor FK.
		if err = tx.QueryRow(ctx, "SELECT id::text,"+appcore.ActiveUserSQL+" FROM identity.users WHERE username=$1 FOR NO KEY UPDATE", v.Username).Scan(&userID, &active); err != nil {
			return event, err
		}
		actor, err := appcore.AuthorizeInTx(ctx, tx, "platform.bindings.manage", v.Scope, v.Reason)
		if err != nil {
			return event, err
		}
		if !actor.CanDelegate(role, v.Scope) || (role.IsSystem && v.Scope != appcore.GlobalScope) {
			return event, appcore.Forbidden()
		}
		if !active {
			return event, appcore.Conflict()
		}
		err = tx.QueryRow(ctx, `WITH inserted AS (
            INSERT INTO platform.role_bindings(user_id,role_id,school,campus,module,group_id)
            VALUES ($1,$2,$3,$4,$5,$6) RETURNING id,user_id,role_id,school,campus,module,group_id
        )
        SELECT b.id::text,b.user_id::text,u.username,u.display_name,b.role_id::text,r.code,b.school,b.campus,b.module,b.group_id
        FROM inserted b JOIN identity.users u ON u.id=b.user_id JOIN platform.roles r ON r.id=b.role_id`,
			userID, v.RoleID, v.School, v.Campus, v.Module, v.GroupID).Scan(
			&b.ID, &b.UserID, &b.Username, &b.DisplayName, &b.RoleID, &b.RoleCode, &b.School, &b.Campus, &b.Module, &b.GroupID)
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
		var b BindingRecord
		event := appcore.AuditEvent{Action: "binding.delete", Kind: "binding", Target: in.ID}
		err := tx.QueryRow(ctx, `SELECT b.id::text,b.user_id::text,u.username,u.display_name,b.role_id::text,r.code,b.school,b.campus,b.module,b.group_id
            FROM platform.role_bindings b
            JOIN identity.users u ON u.id=b.user_id
            JOIN platform.roles r ON r.id=b.role_id
            WHERE b.id=$1`, in.ID).Scan(
			&b.ID, &b.UserID, &b.Username, &b.DisplayName, &b.RoleID, &b.RoleCode, &b.School, &b.Campus, &b.Module, &b.GroupID)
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
		tag, err := tx.Exec(ctx, "DELETE FROM platform.role_bindings WHERE id=$1", b.ID)
		if err == nil && tag.RowsAffected() == 0 {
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
