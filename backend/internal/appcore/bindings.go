package appcore

import (
	"context"
	"slices"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/jackc/pgx/v5"
)

// Serialize permission replacement with binding changes for this role.
func LockRoleInTx(ctx context.Context, tx pgx.Tx, id string) (sqlc.RolesRow, error) {
	q := sqlc.New(tx)
	var r sqlc.RolesRow
	row, err := q.LockRole(ctx, id)
	r.ID, r.Code, r.IsSystem, r.Revision = row.ID, row.Code, row.IsSystem, row.Revision
	if err != nil {
		return r, err
	}
	r.Permissions, err = q.RolePermissions(ctx, id)
	return r, err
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

func (b BindingRecord) Scope() Scope {
	return Scope{School: b.School, Campus: b.Campus, Module: b.Module, GroupID: b.GroupID}
}

func (a *API) NotifyBindingTx(ctx context.Context, tx pgx.Tx, b BindingRecord, key string) error {
	return a.NotifyTx(ctx, tx, NotificationEvent{OwnerID: b.UserID, ActorID: Current(ctx).ID, SourceModule: "platform",
		TargetKind: "role_binding", TargetID: b.ID, TitleKey: key, DedupKey: "binding:" + b.ID + ":" + key,
		Params: NotificationParams{RoleCode: b.RoleCode, School: b.School, Module: b.Module}})
}

// Both entry points acquire the role and target user before granting. The
// notification is part of the same transaction as the binding and its audit.
func (a *API) CreateBindingTx(ctx context.Context, tx pgx.Tx, params sqlc.CreateBindingParams) (BindingRecord, error) {
	row, err := sqlc.New(tx).CreateBinding(ctx, params)
	b := BindingRecord(row)
	if err == nil {
		err = a.NotifyBindingTx(ctx, tx, b, "system.role_granted")
	}
	return b, err
}

func (a *API) DeleteBindingTx(ctx context.Context, tx pgx.Tx, b BindingRecord) error {
	n, err := sqlc.New(tx).DeleteBinding(ctx, b.ID)
	if err != nil {
		return err
	}
	if n == 0 {
		return NotFound()
	}
	return a.NotifyBindingTx(ctx, tx, b, "system.role_revoked")
}

type WikiRoleTemplate struct {
	Template    string   `json:"template" enum:"section_moderator,trusted_editor"`
	RoleCode    string   `json:"role_code"`
	Permissions []string `json:"permissions" nullable:"false"`
}

// Return a fresh copy. These roles are assignable at limited scopes but never
// editable through role management, including before they have been seeded.
func WikiRoleTemplates() []WikiRoleTemplate {
	return []WikiRoleTemplate{
		{"section_moderator", "wiki_section_moderator", []string{"moderation.decide", "wiki.moderate"}},
		{"trusted_editor", "wiki_trusted_editor", []string{"wiki.edit.trusted"}},
	}
}

func ReservedRole(code string) bool {
	return code == "super_admin" || slices.ContainsFunc(WikiRoleTemplates(), func(t WikiRoleTemplate) bool { return code == t.RoleCode })
}

// Lock the canonical role before reading its permissions in a fresh statement.
func LockWikiTemplate(ctx context.Context, tx pgx.Tx, name string) (sqlc.RolesRow, error) {
	q := sqlc.New(tx)
	for _, t := range WikiRoleTemplates() {
		if t.Template != name {
			continue
		}
		role := sqlc.RolesRow{Code: t.RoleCode, Permissions: t.Permissions}
		if err := q.EnsureTemplateRole(ctx, role.Code); err != nil {
			return role, err
		}
		var err error
		role.ID, err = q.LockTemplateRole(ctx, role.Code)
		if err != nil {
			return role, err
		}
		permissions, err := q.RolePermissions(ctx, role.ID)
		if err != nil || slices.Equal(permissions, role.Permissions) {
			return role, err
		}
		if err = q.DeleteRolePermissions(ctx, role.ID); err != nil {
			return role, err
		}
		return role, q.AddRolePermissions(ctx, sqlc.AddRolePermissionsParams{RoleID: role.ID, Permissions: role.Permissions})
	}
	return sqlc.RolesRow{}, Invalid()
}
