package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/admin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type Scope = admin.Scope

var globalScope = Scope{School: "*", Campus: "*", Module: "*", GroupID: "*"}

// ScopedInput resolves the resource scope directly from request inputs.
type ScopedInput interface {
	AuthorizationScope() Scope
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
	School  string `query:"school" maxLength:"100"`
	Campus  string `query:"campus" maxLength:"100"`
	Module  string `query:"module" maxLength:"100"`
	GroupID string `query:"group_id" maxLength:"100"`
}

func (f ScopeFilter) scope() Scope {
	return Scope{School: dimension(f.School), Campus: dimension(f.Campus), Module: dimension(f.Module), GroupID: dimension(f.GroupID)}
}

func (f *ScopeFilter) AuthorizationScope() Scope { return f.scope() }

func (in *policiesInput) AuthorizationScope() Scope {
	return schoolScope(in.School)
}

func (in *updateInput) AuthorizationScope() Scope {
	return schoolScope(in.Body.School)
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
	return slices.ContainsFunc(s.Grants, func(g Grant) bool {
		return g.Permission == permission && covers(g.Scope, target)
	})
}

func (a *API) permissions() []string {
	var names []string
	for _, entry := range a.adapter.routes {
		if entry.policy.Auth == Admin {
			names = append(names, entry.policy.Permission)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func (s *session) loadGrants(ctx context.Context, a *API) error {
	return s.readGrants(ctx, a.store.queries)
}

const activeUserSQL = "status='active' AND (closure_effective_at IS NULL OR closure_effective_at > now())"

// Recheck after acquiring resource locks, including before returning an idempotent replay.
func sessionInTx(ctx context.Context, tx pgx.Tx, reason string) (session, error) {
	s := currentSession(ctx)
	var active bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM identity.users WHERE id=$1 AND "+activeUserSQL+")", s.ID).Scan(&active); err != nil {
		return session{}, err
	}
	if !active {
		return session{}, forbidden()
	}
	if err := s.readGrants(ctx, sqlc.New(tx)); err != nil {
		return session{}, err
	}
	if !s.IsSuperAdmin && strings.TrimSpace(reason) == "" {
		return session{}, forbidden()
	}
	return s, nil
}

func authorizeInTx(ctx context.Context, tx pgx.Tx, permission string, scope Scope, reason string) (session, error) {
	s, err := sessionInTx(ctx, tx, reason)
	if err == nil && !s.allows(permission, scope) {
		return session{}, forbidden()
	}
	return s, err
}

func (s *session) readGrants(ctx context.Context, q *sqlc.Queries) error {
	rows, err := q.Grants(ctx, s.ID)
	if err != nil {
		return err
	}
	s.Grants = make([]Grant, 0, len(rows))
	s.Permissions = make([]string, 0, len(rows))
	s.IsSuperAdmin = false
	for _, row := range rows {
		scope := Scope{School: row.School, Campus: row.Campus, Module: row.Module, GroupID: row.GroupID}
		if row.IsSystem && row.Code == "super_admin" && scope == globalScope {
			s.IsSuperAdmin = true
		}
		s.Grants = append(s.Grants, Grant{row.Permission, scope})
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

func marshalAuditValue(v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	if raw, ok := v.([]byte); ok {
		if len(raw) == 0 {
			return nil, nil
		}
		return raw, nil
	}
	return json.Marshal(v)
}

func insertAudit(ctx context.Context, tx pgx.Tx, actorID string, e auditEvent) error {
	before, err := marshalAuditValue(e.before)
	if err != nil {
		return err
	}
	after, err := marshalAuditValue(e.after)
	if err != nil {
		return err
	}
	if after == nil {
		after = []byte("null")
	}
	_, err = tx.Exec(ctx, `INSERT INTO platform.audit_logs
        (actor_id,action,target_type,target_id,before_value,after_value,reason,school,campus,module,group_id)
        VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, actorID, e.action, e.kind, e.target, before, after, e.reason,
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
		return insertAudit(ctx, tx, Current(ctx).ID, event)
	})
	return resourceError(err)
}
