package wiki

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
)

const delegate = "wiki.delegate"

func (r routes) registerDelegations() {
	const path = adminBase + "/delegations"
	policy := app.AdminPolicy(delegate, app.ScopeResource)
	app.Register(r.API, app.Operation{Method: "GET", Path: path, OperationID: "listAdminWikiDelegations"}, policy, r.delegations)
	app.Register(r.API, app.Operation{Method: "POST", Path: path + "/preview", OperationID: "previewAdminWikiDelegation"}, policy, r.previewDelegation)
	app.Register(r.API, app.Operation{Method: "POST", Path: path, OperationID: "createAdminWikiDelegations"}, policy, r.createDelegations)
	app.Register(r.API, app.Operation{Method: "POST", Path: path + "/revoke", OperationID: "revokeAdminWikiDelegation"}, policy, r.revokeDelegation)
}

type delegationsInput struct {
	SchoolPath
	Template string `query:"template" enum:"section_moderator,trusted_editor"`
	Section  string `query:"section_id" format:"uuid"`
}

type WikiDelegationRequest struct {
	Username string   `json:"username" pattern:"^[a-z][a-z0-9_]{2,31}$"`
	Template string   `json:"template" enum:"section_moderator,trusted_editor"`
	Sections []string `json:"section_ids" format:"uuid" minItems:"1" maxItems:"50" uniqueItems:"true" nullable:"false"`
	Campus   string   `json:"campus,omitempty" pattern:"^([a-z0-9][a-z0-9-]{0,47})?$"`
}
type previewDelegationInput struct {
	SchoolPath
	Body WikiDelegationRequest
}
type createDelegationsInput struct {
	SchoolPath
	WikiKey
	Body struct {
		WikiDelegationRequest
		app.ReasonInput
	}
}
type revokeDelegationInput struct {
	SchoolPath
	WikiKey
	Body struct {
		BindingID string `json:"binding_id" format:"uuid"`
		app.ReasonInput
	}
}

type WikiDelegationUser struct {
	UserID      string `json:"user_id" format:"uuid"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
}
type WikiDelegationScope struct {
	Template     string            `json:"template" enum:"section_moderator,trusted_editor"`
	RoleCode     string            `json:"role_code"`
	Campus       string            `json:"campus"`
	SectionID    string            `json:"section_id" format:"uuid"`
	SectionSlug  string            `json:"section_slug"`
	SectionNames map[string]string `json:"section_names"`
}
type WikiDelegation struct {
	ID string `json:"id" format:"uuid"`
	WikiDelegationUser
	WikiDelegationScope
	CanRevoke bool `json:"can_revoke"`
}
type WikiDelegations struct {
	Templates []app.WikiRoleTemplate `json:"templates" nullable:"false"`
	Sections  []WikiSection          `json:"sections" nullable:"false"`
	Bindings  []WikiDelegation       `json:"bindings" nullable:"false"`
}
type WikiDelegationPreview struct {
	Target         WikiDelegationUser    `json:"target"`
	ToCreate       []WikiDelegationScope `json:"to_create" nullable:"false"`
	AlreadyGranted []WikiDelegation      `json:"already_granted" nullable:"false"`
	Existing       []WikiDelegation      `json:"existing_bindings" nullable:"false"`
}
type WikiDelegationResult struct {
	Created  []WikiDelegation `json:"created_bindings" nullable:"false"`
	Bindings []WikiDelegation `json:"bindings" nullable:"false"`
}
type WikiDelegationRevoked struct {
	Remaining []WikiDelegation `json:"remaining_bindings" nullable:"false"`
}

func delegationScope(school, campus, section string) app.Scope {
	target := app.ModuleScope(school, campus, "wiki")
	target.GroupID = "wiki." + section
	return target
}

func templateForCode(code string) (app.WikiRoleTemplate, bool) {
	for _, t := range app.WikiRoleTemplates() {
		if t.RoleCode == code {
			return t, true
		}
	}
	return app.WikiRoleTemplate{}, false
}

// A section-specific grant of wiki.delegate never confers school administration.
func delegationGrant(g app.Grant, school string) bool {
	return g.Permission == delegate && app.Covers(g.Scope, app.ModuleScope(school, g.Campus, "wiki"))
}

// Filter even the target's other bindings and replay responses by the same grants.
func delegationBindings(ctx context.Context, q *sqlc.Queries, actor app.Session, filter sqlc.WikiDelegationsParams, template string) ([]WikiDelegation, error) {
	for _, grant := range actor.Grants {
		if delegationGrant(grant, filter.School) {
			filter.Campuses = append(filter.Campuses, grant.Campus)
		}
	}
	if len(filter.Campuses) == 0 {
		return nil, app.Forbidden()
	}
	for _, t := range app.WikiRoleTemplates() {
		if template == "" || t.Template == template {
			filter.Codes = append(filter.Codes, t.RoleCode)
		}
	}
	rows, err := q.WikiDelegations(ctx, filter)
	if err != nil {
		return nil, err
	}
	out := make([]WikiDelegation, 0, len(rows))
	for _, row := range rows {
		t, ok := templateForCode(row.RoleCode)
		if !ok {
			return nil, app.Forbidden()
		}
		role := sqlc.RolesRow{Code: t.RoleCode, Permissions: t.Permissions}
		b := WikiDelegation{
			ID: row.ID, WikiDelegationUser: WikiDelegationUser{row.UserID, row.Username, row.DisplayName},
			WikiDelegationScope: WikiDelegationScope{t.Template, row.RoleCode, row.Campus, row.SectionID, row.SectionSlug, nil},
			CanRevoke:           actor.CanDelegate(role, delegationScope(filter.School, row.Campus, row.SectionID)),
		}
		if err = json.Unmarshal(row.SectionNames, &b.SectionNames); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

func (r routes) delegations(ctx context.Context, in *delegationsInput) (*output[WikiDelegations], error) {
	out := WikiDelegations{Templates: app.WikiRoleTemplates()}
	err := r.snapshot(ctx, func(tx pgx.Tx) error {
		actor, err := app.SessionGrantsInTx(ctx, tx)
		if err != nil {
			return err
		}
		q := sqlc.New(tx)
		out.Bindings, err = delegationBindings(ctx, q, actor, sqlc.WikiDelegationsParams{School: in.School, Section: in.Section}, in.Template)
		if err != nil {
			return err
		}
		out.Sections, err = app.DecodeRows[WikiSection](q.WikiDelegationSections(ctx, sqlc.WikiDelegationSectionsParams{School: in.School, Sections: []string{}}))
		return err
	})
	return reply(out, err)
}

type delegationPlan struct {
	WikiDelegationPreview
	role  sqlc.RolesRow
	actor app.Session
}

func (b WikiDelegationRequest) check(actor app.Session, role sqlc.RolesRow, school string) error {
	if !actor.Allows(delegate, app.ModuleScope(school, b.Campus, "wiki")) {
		return app.Forbidden()
	}
	for _, id := range b.Sections {
		scope := delegationScope(school, b.Campus, strings.ToLower(id))
		if !app.ValidBindingScope(scope) {
			return app.Invalid()
		}
		if !actor.CanDelegate(role, scope) {
			return app.Forbidden()
		}
	}
	return nil
}

// A nil reason selects the read-only preview. The writer locks the template,
// user, school and ordered sections, then refreshes permissions after waiting.
func (b WikiDelegationRequest) plan(ctx context.Context, tx pgx.Tx, school string, reason *string) (delegationPlan, error) {
	var plan delegationPlan
	for _, t := range app.WikiRoleTemplates() {
		if t.Template == b.Template {
			plan.role = sqlc.RolesRow{Code: t.RoleCode, Permissions: t.Permissions}
		}
	}
	if plan.role.Code == "" {
		return plan, app.Invalid()
	}
	q := sqlc.New(tx)
	var err error
	if reason == nil {
		plan.actor, err = app.SessionGrantsInTx(ctx, tx)
	} else {
		if err = b.check(app.CurrentSession(ctx), plan.role, school); err != nil {
			return plan, err
		}
		plan.role, err = app.LockWikiTemplate(ctx, tx, b.Template)
		if err != nil {
			return plan, err
		}
		user, err := q.LockBindingUser(ctx, b.Username)
		if err != nil {
			return plan, err
		}
		authorize := func() error {
			actor, err := app.AuthorizeInTx(ctx, tx, delegate, app.ModuleScope(school, b.Campus, "wiki"), *reason)
			if err != nil {
				return err
			}
			if user.ID == actor.ID {
				return app.Forbidden()
			}
			plan.actor = actor
			return b.check(actor, plan.role, school)
		}
		if err = authorize(); err != nil {
			return plan, err
		}
		if !user.Active {
			return plan, app.Conflict()
		}
		if _, err = q.LockSchoolShare(ctx, school); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return plan, app.Invalid()
			}
			return plan, err
		}
		if err = q.LockWikiDelegationSections(ctx, sqlc.LockWikiDelegationSectionsParams{School: school, Sections: b.Sections}); err != nil {
			return plan, err
		}
		if err = authorize(); err != nil {
			return plan, err
		}
	}
	if err != nil {
		return plan, err
	}
	if err = b.check(plan.actor, plan.role, school); err != nil {
		return plan, err
	}
	target, err := q.WikiDelegationTarget(ctx, b.Username)
	if err != nil {
		return plan, err
	}
	if target.ID == plan.actor.ID {
		return plan, app.Forbidden()
	}
	if !target.Active {
		return plan, app.Conflict()
	}
	sections, err := app.DecodeRows[WikiSection](q.WikiDelegationSections(ctx, sqlc.WikiDelegationSectionsParams{School: school, Campus: b.Campus, Sections: b.Sections}))
	if err != nil {
		return plan, err
	}
	// The database also collapses UUIDs that differ only by case.
	if len(sections) != len(b.Sections) {
		return plan, app.Invalid()
	}
	plan.Target = WikiDelegationUser{target.ID, target.Username, target.DisplayName}
	plan.Existing, err = delegationBindings(ctx, q, plan.actor, sqlc.WikiDelegationsParams{School: school, Uid: target.ID}, "")
	if err != nil {
		return plan, err
	}
	existing := make(map[string]WikiDelegation)
	campus := app.Dimension(b.Campus)
	for _, row := range plan.Existing {
		if row.Template == b.Template && row.Campus == campus {
			existing[row.SectionID] = row
		}
	}
	plan.ToCreate = []WikiDelegationScope{}
	plan.AlreadyGranted = []WikiDelegation{}
	for _, w := range sections {
		if row, ok := existing[w.ID]; ok {
			plan.AlreadyGranted = append(plan.AlreadyGranted, row)
		} else {
			plan.ToCreate = append(plan.ToCreate, WikiDelegationScope{b.Template, plan.role.Code, campus, w.ID, w.Slug, w.Names})
		}
	}
	return plan, nil
}

func (r routes) previewDelegation(ctx context.Context, in *previewDelegationInput) (*output[WikiDelegationPreview], error) {
	var plan delegationPlan
	err := r.snapshot(ctx, func(tx pgx.Tx) error {
		var err error
		plan, err = in.Body.plan(ctx, tx, in.School, nil)
		return err
	})
	return reply(plan.WikiDelegationPreview, err)
}

// Persist only identifiers. Rebuild the response from live, authorized bindings
// instead of replaying old user details or grants in a no-longer-visible campus.
type delegationReceipt struct {
	UserID  string   `json:"user_id"`
	Created []string `json:"created"`
}

func (r routes) createDelegations(ctx context.Context, in *createDelegationsInput) (*output[WikiDelegationResult], error) {
	reason := strings.TrimSpace(in.Body.Reason)
	if reason == "" && !app.Current(ctx).IsSuperAdmin {
		return nil, app.Invalid()
	}
	opts := r.replay(ctx, "delegation.grant", in.Key, in)
	var plan delegationPlan
	opts.Authorize = func(tx pgx.Tx) error {
		var err error
		plan, err = in.Body.plan(ctx, tx, in.School, &reason)
		return err
	}
	opts.AuthorizeReplay = func(_ pgx.Tx, raw []byte) error {
		var prior delegationReceipt
		if err := json.Unmarshal(raw, &prior); err != nil {
			return err
		}
		if plan.Target.UserID != prior.UserID || len(plan.ToCreate) != 0 {
			return app.Forbidden()
		}
		for _, id := range prior.Created {
			if !slices.ContainsFunc(plan.AlreadyGranted, func(b WikiDelegation) bool { return b.ID == id }) {
				return app.Forbidden()
			}
		}
		return nil
	}
	receipt, err := app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (delegationReceipt, error) {
		result := delegationReceipt{UserID: plan.Target.UserID}
		for _, item := range plan.ToCreate {
			scope := delegationScope(in.School, item.Campus, item.SectionID)
			b, err := r.CreateBindingTx(ctx, tx, sqlc.CreateBindingParams{
				Uid: result.UserID, RoleID: plan.role.ID, School: scope.School, Campus: scope.Campus, Module: scope.Module, GroupID: scope.GroupID,
			})
			if err != nil {
				return result, err
			}
			if err = app.InsertAudit(ctx, tx, plan.actor.ID, app.AuditEvent{
				Action: "wiki.delegation.grant", Kind: "binding", Target: b.ID, Scope: scope, Reason: reason, After: item,
			}); err != nil {
				return result, err
			}
			result.Created = append(result.Created, b.ID)
			plan.Existing = append(plan.Existing, WikiDelegation{b.ID, plan.Target, item, true})
		}
		return result, nil
	})
	out := WikiDelegationResult{Created: []WikiDelegation{}, Bindings: plan.Existing}
	for _, item := range plan.Existing {
		if slices.Contains(receipt.Created, item.ID) {
			out.Created = append(out.Created, item)
		}
	}
	return reply(out, err)
}

type revokedReceipt struct {
	UserID   string `json:"user_id"`
	RoleCode string `json:"role_code"`
	Campus   string `json:"campus"`
	GroupID  string `json:"group_id"`
}

func (r routes) revokeDelegation(ctx context.Context, in *revokeDelegationInput) (*output[WikiDelegationRevoked], error) {
	reason := strings.TrimSpace(in.Body.Reason)
	if reason == "" && !app.Current(ctx).IsSuperAdmin {
		return nil, app.Invalid()
	}
	opts := r.replay(ctx, "delegation.revoke", in.Key, in)
	// Check the school before looking up either the replay key or the binding.
	opts.Authorize = func(tx pgx.Tx) error {
		actor, err := app.SessionInTx(ctx, tx, reason)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(actor.Grants, func(g app.Grant) bool {
			return delegationGrant(g, in.School)
		}) {
			return app.Forbidden()
		}
		return nil
	}
	var out WikiDelegationRevoked
	authorize := func(tx pgx.Tx, receipt revokedReceipt) (app.Session, error) {
		scope := app.ModuleScope(in.School, receipt.Campus, "wiki")
		actor, err := app.AuthorizeInTx(ctx, tx, delegate, scope, reason)
		if err != nil {
			return actor, err
		}
		scope.GroupID = receipt.GroupID
		t, ok := templateForCode(receipt.RoleCode)
		if !ok || scope.GroupID == "*" || !app.ValidBindingScope(scope) || !actor.CanDelegate(sqlc.RolesRow{Code: t.RoleCode, Permissions: t.Permissions}, scope) {
			return actor, app.Forbidden()
		}
		return actor, nil
	}
	remaining := func(tx pgx.Tx, actor app.Session, uid string) error {
		var err error
		out.Remaining, err = delegationBindings(ctx, sqlc.New(tx), actor, sqlc.WikiDelegationsParams{School: in.School, Uid: uid}, "")
		return err
	}
	opts.AuthorizeReplay = func(tx pgx.Tx, raw []byte) error {
		var prior revokedReceipt
		if err := json.Unmarshal(raw, &prior); err != nil {
			return err
		}
		actor, err := authorize(tx, prior)
		if err != nil {
			return err
		}
		return remaining(tx, actor, prior.UserID)
	}
	_, err := app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (revokedReceipt, error) {
		var receipt revokedReceipt
		q := sqlc.New(tx)
		hint, err := q.FindBinding(ctx, in.Body.BindingID)
		if err != nil {
			return receipt, err
		}
		t, ok := templateForCode(hint.RoleCode)
		hintScope := app.Scope{School: in.School, Campus: hint.Campus, Module: "wiki", GroupID: hint.GroupID}
		current := app.CurrentSession(ctx)
		if !ok || hint.School != in.School || hint.Module != "wiki" || hint.GroupID == "*" ||
			!app.ValidBindingScope(hintScope) || !current.Allows(delegate, app.ModuleScope(in.School, hint.Campus, "wiki")) ||
			!current.CanDelegate(sqlc.RolesRow{Code: t.RoleCode, Permissions: t.Permissions}, hintScope) {
			return receipt, app.Forbidden()
		}
		role, err := app.LockRoleInTx(ctx, tx, hint.RoleID)
		if err != nil {
			return receipt, err
		}
		if role.Code != t.RoleCode || role.IsSystem || !slices.Equal(role.Permissions, t.Permissions) {
			return receipt, app.Forbidden()
		}
		// Serialize with account finalization before locking the exact binding.
		if _, err = q.LockUserForWrite(ctx, hint.UserID); err != nil {
			return receipt, err
		}
		receipt = revokedReceipt{hint.UserID, role.Code, hint.Campus, hint.GroupID}
		if _, err = authorize(tx, receipt); err != nil {
			return receipt, err
		}
		row, err := q.DeleteWikiDelegation(ctx, sqlc.DeleteWikiDelegationParams{
			ID: hint.ID, School: in.School, RoleID: role.ID, Uid: hint.UserID, Campus: hint.Campus, GroupID: hint.GroupID,
		})
		if err != nil {
			return receipt, err
		}
		b := app.BindingRecord{ID: row.ID, UserID: row.UserID, RoleCode: role.Code, School: row.School, Campus: row.Campus, Module: row.Module, GroupID: row.GroupID}
		actor, err := authorize(tx, receipt)
		if err != nil {
			return receipt, err
		}
		if err = r.NotifyBindingTx(ctx, tx, b, "system.role_revoked"); err != nil {
			return receipt, err
		}
		if err = app.InsertAudit(ctx, tx, actor.ID, app.AuditEvent{
			Action: "wiki.delegation.revoke", Kind: "binding", Target: b.ID, Scope: b.Scope(), Reason: reason, Before: receipt,
		}); err != nil {
			return receipt, err
		}
		return receipt, remaining(tx, actor, b.UserID)
	})
	return reply(out, err)
}
