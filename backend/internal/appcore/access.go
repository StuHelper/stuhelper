package appcore

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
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

var wikiGroup = regexp.MustCompile(`^wiki[.][0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// ValidBindingScope reserves the wiki. namespace for school-specific Wiki sections.
// Other modules retain their own group identifiers, including bare UUIDs.
func ValidBindingScope(s Scope) bool {
	if !s.Valid() {
		return false
	}
	if strings.HasPrefix(strings.ToLower(s.GroupID), "wiki.") || (s.Module == "wiki" && s.GroupID != "*") {
		return s.Module == "wiki" && s.School != "*" && wikiGroup.MatchString(s.GroupID)
	}
	return true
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

// PermissionProvider contributes permissions used outside Admin routes.
type PermissionProvider interface{ ExtraPermissions() []string }

func (a *API) Permissions() []string {
	var names []string
	for _, e := range a.extensions {
		if p, ok := e.(PermissionProvider); ok {
			names = append(names, p.ExtraPermissions()...)
		}
	}
	for _, entry := range a.adapter.routes {
		if entry.policy.Auth == Admin {
			names = append(names, entry.policy.Permission)
			names = append(names, entry.policy.AlternativePermissions...)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func (s *Session) loadGrants(ctx context.Context, a *API) error {
	return s.readGrants(ctx, a.store.queries)
}

// Refresh the principal from the transaction, discarding all request-time
// grants for an inactive account. Collections can then return an empty result.
func activeSessionInTx(ctx context.Context, tx pgx.Tx) (Session, bool, error) {
	s := CurrentSession(ctx)
	q := sqlc.New(tx)
	active, err := q.SessionUserActive(ctx, s.ID)
	if err != nil || !active {
		return Session{}, false, err
	}
	if err := s.readGrants(ctx, q); err != nil {
		return Session{}, false, err
	}
	return s, true, nil
}

// SessionGrantsInTx rechecks account status and grants after resource locks,
// including before returning an idempotent replay.
func SessionGrantsInTx(ctx context.Context, tx pgx.Tx) (Session, error) {
	s, active, err := activeSessionInTx(ctx, tx)
	if err == nil && !active {
		return Session{}, Forbidden()
	}
	return s, err
}

func SessionInTx(ctx context.Context, tx pgx.Tx, reason string) (Session, error) {
	s, err := SessionGrantsInTx(ctx, tx)
	if err != nil {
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
func RecusalRequired() *Problem {
	return NewError(403, "moderation_recusal_required", "Recusal required: another moderator must handle this item")
}
func NotFound() *Problem { return NewError(404, "not_found", "Resource not found") }

func ResourceError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return NotFound()
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "22P02":
			return Invalid()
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

func marshalAuditValue(v any) ([]byte, error) {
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
	err = sqlc.New(tx).InsertAuditLog(ctx, sqlc.InsertAuditLogParams{
		ActorID:     actorID,
		Action:      e.Action,
		TargetType:  e.Kind,
		TargetID:    e.Target,
		BeforeValue: before,
		AfterValue:  after,
		Reason:      e.Reason,
		School:      e.Scope.School,
		Campus:      e.Scope.Campus,
		Module:      e.Scope.Module,
		GroupID:     e.Scope.GroupID,
	})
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
	roleID, err := sqlc.New(tx).LockSuperAdminRole(ctx)
	if err != nil {
		return err
	}
	return GuardGlobalAdmin(ctx, tx, roleID, uid)
}

func GuardGlobalAdmin(ctx context.Context, tx pgx.Tx, roleID, uid string) error {
	protected, err := sqlc.New(tx).LastGlobalAdmin(ctx, sqlc.LastGlobalAdminParams{Uid: uid, RoleID: roleID})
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
	user, err := sqlc.New(tx).LockUserForWrite(ctx, uid)
	if errors.Is(err, pgx.ErrNoRows) {
		return Forbidden()
	}
	if err != nil {
		return err
	}
	if user.Status == "active" && (!user.Closing || user.Future) {
		return nil
	}
	if policy == UserAllowClosing && user.Status == "closing" && user.Closing && user.Future {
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

// MemberExempt retains authentication, request verification and the selected guard
// while allowing account exit and redress without accepting new terms.
func MemberExempt(guard GuardClass) RoutePolicy {
	return RoutePolicy{Auth: Member, Cache: CacheNoStore, Guard: guard, Consent: Exempt}
}
