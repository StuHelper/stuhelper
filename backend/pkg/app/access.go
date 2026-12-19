package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/StuHelper/stuhelper/backend/internal/domains/admin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Scope = admin.Scope

var globalScope = Scope{School: "*", Campus: "*", Module: "*", GroupID: "*"}

// ScopedInput resolves the resource being accessed. Without a resolver a
// scoped operation requires a global grant.
type ScopedInput interface {
	AuthorizationScope(context.Context, *API) (Scope, error)
}

type Grant struct {
	Permission string `json:"permission"`
	Scope
}

func dimension(v string) string {
	if v == "" {
		return "*"
	}
	return v
}

func schoolScope(school string) Scope {
	scope := globalScope
	scope.School = dimension(school)
	return scope
}

func scopeKey(s Scope) string {
	return strings.Join([]string{"", s.School, s.Campus, s.Module, s.GroupID}, "\x00")
}

type ScopeFilter struct {
	School       string `query:"school" maxLength:"100"`
	HeaderSchool string `header:"X-School-ID" maxLength:"100"`
	Campus       string `query:"campus" maxLength:"100"`
	Module       string `query:"module" maxLength:"100"`
	GroupID      string `query:"group_id" maxLength:"100"`
}

func (f ScopeFilter) scope() Scope {
	school := f.School
	if school == "" {
		school = f.HeaderSchool
	}
	return Scope{School: dimension(school), Campus: dimension(f.Campus), Module: dimension(f.Module), GroupID: dimension(f.GroupID)}
}

func (f ScopeFilter) AuthorizationScope(context.Context, *API) (Scope, error) { return f.scope(), nil }

func (in *policiesInput) AuthorizationScope(context.Context, *API) (Scope, error) {
	return schoolScope(in.School), nil
}

func (in *updateInput) AuthorizationScope(context.Context, *API) (Scope, error) {
	return schoolScope(in.Body.School), nil
}

func covers(own, target Scope) bool {
	match := func(a, b string) bool { return a == "*" || a == b }
	return match(own.School, target.School) && match(own.Campus, target.Campus) &&
		match(own.Module, target.Module) && match(own.GroupID, target.GroupID)
}

func currentSession(ctx context.Context) session {
	s, _ := ctx.Value(requestKey{}).(session)
	return s
}

func (s session) allows(permission string, target Scope) bool {
	return slices.ContainsFunc(s.grants, func(g Grant) bool {
		return g.Permission == permission && covers(g.Scope, target)
	})
}

func (a *API) permissions() []string {
	var names []string
	for _, p := range a.adapter.routes {
		if p.Auth == Admin {
			names = append(names, p.Permission)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func (s *session) loadGrants(ctx context.Context, a *API) error {
	rows, err := a.store.queries.Grants(ctx, s.ID)
	if err != nil {
		return err
	}
	s.grants = make([]Grant, 0, len(rows))
	s.Permissions = make([]string, 0, len(rows))
	s.IsSuperAdmin = false
	for _, row := range rows {
		scope := Scope{School: row.School, Campus: row.Campus, Module: row.Module, GroupID: row.GroupID}
		if row.IsSystem && row.Code == "super_admin" && scope == globalScope {
			s.IsSuperAdmin = true
		}
		s.grants = append(s.grants, Grant{row.Permission, scope})
		s.Permissions = append(s.Permissions, row.Permission)
	}
	s.Permissions = slices.Compact(s.Permissions)
	return nil
}

func forbidden() *Problem { return NewError(403, "forbidden", "Access denied") }
func notFound() *Problem  { return NewError(404, "not_found", "Resource not found") }

func resourceError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound()
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			return conflict()
		case "23503":
			return notFound()
		}
	}
	return err
}

func adminPolicy(permission string, scope ScopeMode) RoutePolicy {
	return RoutePolicy{Auth: Admin, Permission: permission, Scope: scope, Cache: CacheNoStore, Guard: None, Consent: Exempt}
}

type ReasonInput struct {
	Reason string `json:"reason,omitempty" maxLength:"500"`
}

func (in *ReasonInput) value() string {
	if in == nil {
		return ""
	}
	return in.Reason
}

type auditEvent struct {
	action, kind, target, reason string
	before, after                any
	scope                        Scope
}

func (e auditEvent) record(ctx context.Context, tx pgx.Tx) error {
	before, err := json.Marshal(e.before)
	if err != nil {
		return err
	}
	after, err := json.Marshal(e.after)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO platform.audit_logs
        (actor_id,action,target_type,target_id,before_value,after_value,reason,school,campus,module,group_id)
        VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, Current(ctx).ID, e.action, e.kind, e.target, before, after, e.reason,
		e.scope.School, e.scope.Campus, e.scope.Module, e.scope.GroupID)
	return err
}

func (a *API) audited(ctx context.Context, reason string, fn func(pgx.Tx) (auditEvent, error)) error {
	reason = strings.TrimSpace(reason)
	if reason == "" && !Current(ctx).IsSuperAdmin {
		return invalid()
	}
	err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		event, err := fn(tx)
		if err != nil {
			return err
		}
		event.reason = reason
		return event.record(ctx, tx)
	})
	return resourceError(err)
}
