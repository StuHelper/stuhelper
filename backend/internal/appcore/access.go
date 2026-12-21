package appcore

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

var GlobalScope = Scope{School: "*", Campus: "*", Module: "*", GroupID: "*"}

// ScopedInput resolves the resource scope directly from request inputs.
type ScopedInput interface {
	AuthorizationScope() Scope
}

type Grant struct {
	Permission string `json:"permission"`
	Scope
}

func Dimension(v string) string {
	if v == "" {
		return "*"
	}
	return v
}

func SchoolScope(school string) Scope {
	scope := GlobalScope
	scope.School = Dimension(school)
	return scope
}

func ScopeKey(s Scope) string {
	return strings.Join([]string{"", s.School, s.Campus, s.Module, s.GroupID}, "\x00")
}

type ScopeFilter struct {
	School  string `query:"school" maxLength:"100"`
	Campus  string `query:"campus" maxLength:"100"`
	Module  string `query:"module" maxLength:"100"`
	GroupID string `query:"group_id" maxLength:"100"`
}

func (f ScopeFilter) FilterScope() Scope {
	return Scope{School: Dimension(f.School), Campus: Dimension(f.Campus), Module: Dimension(f.Module), GroupID: Dimension(f.GroupID)}
}

func (f *ScopeFilter) AuthorizationScope() Scope { return f.FilterScope() }

func (in *policiesInput) AuthorizationScope() Scope {
	return SchoolScope(in.School)
}

func (in *updateInput) AuthorizationScope() Scope {
	return SchoolScope(in.Body.School)
}

func Covers(own, target Scope) bool {
	match := func(a, b string) bool { return a == "*" || a == b }
	return match(own.School, target.School) && match(own.Campus, target.Campus) &&
		match(own.Module, target.Module) && match(own.GroupID, target.GroupID)
}

func CurrentSession(ctx context.Context) Session {
	s, _ := ctx.Value(requestKey{}).(Session)
	return s
}

func (s Session) Allows(permission string, target Scope) bool {
	return slices.ContainsFunc(s.Grants, func(g Grant) bool {
		return g.Permission == permission && Covers(g.Scope, target)
	})
}

func (a *API) Permissions() []string {
	var names []string
	for _, entry := range a.adapter.routes {
		if entry.policy.Auth == Admin {
			names = append(names, entry.policy.Permission)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func (s *Session) loadGrants(ctx context.Context, a *API) error {
	return s.readGrants(ctx, a.store.queries)
}

const ActiveUserSQL = "status='active' AND (closure_effective_at IS NULL OR closure_effective_at > now())"

// Recheck after acquiring resource locks, including before returning an idempotent replay.
func SessionInTx(ctx context.Context, tx pgx.Tx, reason string) (Session, error) {
	s := CurrentSession(ctx)
	var active bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM identity.users WHERE id=$1 AND "+ActiveUserSQL+")", s.ID).Scan(&active); err != nil {
		return Session{}, err
	}
	if !active {
		return Session{}, Forbidden()
	}
	if err := s.readGrants(ctx, sqlc.New(tx)); err != nil {
		return Session{}, err
	}
	if !s.IsSuperAdmin && strings.TrimSpace(reason) == "" {
		return Session{}, Forbidden()
	}
	return s, nil
}

func AuthorizeInTx(ctx context.Context, tx pgx.Tx, permission string, scope Scope, reason string) (Session, error) {
	s, err := SessionInTx(ctx, tx, reason)
	if err == nil && !s.Allows(permission, scope) {
		return Session{}, Forbidden()
	}
	return s, err
}

func (s *Session) readGrants(ctx context.Context, q *sqlc.Queries) error {
	rows, err := q.Grants(ctx, s.ID)
	if err != nil {
		return err
	}
	s.Grants = make([]Grant, 0, len(rows))
	s.Permissions = make([]string, 0, len(rows))
	s.IsSuperAdmin = false
	for _, row := range rows {
		scope := Scope{School: row.School, Campus: row.Campus, Module: row.Module, GroupID: row.GroupID}
		if row.IsSystem && row.Code == "super_admin" && scope == GlobalScope {
			s.IsSuperAdmin = true
		}
		s.Grants = append(s.Grants, Grant{row.Permission, scope})
		s.Permissions = append(s.Permissions, row.Permission)
	}
	s.Permissions = slices.Compact(s.Permissions)
	return nil
}

func Forbidden() *Problem { return NewError(403, "forbidden", "Access denied") }
func NotFound() *Problem  { return NewError(404, "not_found", "Resource not found") }

func ResourceError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return NotFound()
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "23505":
			return Conflict()
		case "23503":
			return NotFound()
		}
	}
	return err
}

func AdminPolicy(permission string, scope ScopeMode) RoutePolicy {
	return RoutePolicy{Auth: Admin, Permission: permission, Scope: scope, Cache: CacheNoStore, Guard: None, Consent: Exempt}
}

type ReasonInput struct {
	Reason string `json:"reason,omitempty" maxLength:"500"`
}

func (in *ReasonInput) Value() string {
	if in == nil {
		return ""
	}
	return in.Reason
}

type AuditEvent struct {
	Action, Kind, Target, Reason string
	Before, After                any
	Scope                        Scope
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

func InsertAudit(ctx context.Context, tx pgx.Tx, actorID string, e AuditEvent) error {
	before, err := marshalAuditValue(e.Before)
	if err != nil {
		return err
	}
	after, err := marshalAuditValue(e.After)
	if err != nil {
		return err
	}
	if after == nil {
		after = []byte("null")
	}
	_, err = tx.Exec(ctx, `INSERT INTO platform.audit_logs
        (actor_id,action,target_type,target_id,before_value,after_value,reason,school,campus,module,group_id)
        VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, actorID, e.Action, e.Kind, e.Target, before, after, e.Reason,
		e.Scope.School, e.Scope.Campus, e.Scope.Module, e.Scope.GroupID)
	return err
}

func (a *API) Audited(ctx context.Context, reason string, fn func(pgx.Tx) (AuditEvent, error)) error {
	reason = strings.TrimSpace(reason)
	if reason == "" && !Current(ctx).IsSuperAdmin {
		return Invalid()
	}
	err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		event, err := fn(tx)
		if err != nil {
			return err
		}
		event.Reason = reason
		return InsertAudit(ctx, tx, Current(ctx).ID, event)
	})
	return ResourceError(err)
}
func (s Session) CanDelegate(role sqlc.RolesRow, scope Scope) bool {
	if s.IsSuperAdmin {
		return true
	}
	if role.IsSystem || role.Code == "super_admin" {
		return false
	}
	for _, permission := range role.Permissions {
		if strings.HasPrefix(permission, "platform.") || !s.Allows(permission, scope) {
			return false
		}
	}
	return true
}

// Serialize both closure and binding changes on the system role before locking a user.
// Use a separate statement after the lock so READ COMMITTED sees the previous holder's commit.
func GuardClosure(ctx context.Context, tx pgx.Tx, uid string) error {
	var roleID string
	if err := tx.QueryRow(ctx, "SELECT id::text FROM platform.roles WHERE code='super_admin' AND is_system FOR UPDATE").Scan(&roleID); err != nil {
		return err
	}
	return GuardGlobalAdmin(ctx, tx, roleID, uid)
}

func GuardGlobalAdmin(ctx context.Context, tx pgx.Tx, roleID, uid string) error {
	var protected bool
	err := tx.QueryRow(ctx, `WITH admins AS (
 SELECT u.id, (`+ActiveUserSQL+`) AS active FROM platform.role_bindings b JOIN identity.users u ON u.id=b.user_id
 WHERE b.role_id=$1 AND b.school='*' AND b.campus='*' AND b.module='*' AND b.group_id='*'
 )
 SELECT EXISTS(SELECT FROM admins WHERE id=$2) AND NOT EXISTS(SELECT FROM admins WHERE id<>$2 AND active)`, roleID, uid).Scan(&protected)
	if err != nil {
		return err
	}
	if protected {
		return Conflict()
	}
	return nil
}

type UserWritePolicy uint8

const (
	UserActiveOnly UserWritePolicy = iota
	UserAllowClosing
)

// Take the user lock before any content locks, in the same order as finalization.
// Leave KEY SHARE available for audit and moderation foreign keys.
// Evaluate the deadline against the database clock after waiting for the row.
func LockUserInTx(ctx context.Context, tx pgx.Tx, uid string, policy UserWritePolicy) error {
	var status string
	var future *bool
	err := tx.QueryRow(ctx, `WITH locked AS MATERIALIZED (
 SELECT status,closure_effective_at FROM identity.users WHERE id=$1 FOR NO KEY UPDATE
 ) SELECT status,closure_effective_at>clock_timestamp() FROM locked`, uid).Scan(&status, &future)
	if errors.Is(err, pgx.ErrNoRows) {
		return Forbidden()
	}
	if err != nil {
		return err
	}
	if status == "active" && (future == nil || *future) {
		return nil
	}
	if policy == UserAllowClosing && status == "closing" && future != nil && *future {
		return nil
	}
	return Forbidden()
}

func UserReplay(ctx context.Context, opt ReplayOptions, policy UserWritePolicy) ReplayOptions {
	authorize := opt.Authorize
	opt.Authorize = func(tx pgx.Tx) error {
		if err := LockUserInTx(ctx, tx, Current(ctx).ID, policy); err != nil {
			return err
		}
		if authorize != nil {
			return authorize(tx)
		}
		return nil
	}
	return opt
}
