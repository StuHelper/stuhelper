package app

import (
	"context"
	"io"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"

	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/community"
	"github.com/StuHelper/stuhelper/backend/internal/domains/favorites"
	"github.com/StuHelper/stuhelper/backend/internal/domains/media"
	"github.com/StuHelper/stuhelper/backend/internal/domains/notifications"
	"github.com/StuHelper/stuhelper/backend/internal/domains/resources"
	"github.com/StuHelper/stuhelper/backend/internal/domains/storage"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type routes struct {
	*API
	oidc *oidcClient
}

func setup(api *API) error {
	a := &routes{API: api}

	if err := a.configureOIDC(); err != nil {
		return err
	}
	a.oidcRoutes()
	a.profileRoutes()
	a.accessRoutes()
	a.catalogRoutes()
	return nil
}
func New(ext ...Extension) *Builder { return appcore.New(setup, builtins(ext)...) }

func (reviewHandler) Capability() string { return "reviews" }
func (h reviewHandler) WithNotifier(notify NotifyFunc) Extension {
	h.notify = notify
	return h
}
func (reviewHandler) Register(api *API) {
	a := &routes{API: api}
	a.reviewRoutes()
	a.adminReviewRoutes()
}
func builtins(ext []Extension) []Extension {
	s := storage.New()
	// Closure and catalog hooks take row locks in registration order. Keep
	// moderated domains in the same ContentKind order as API.LockTargets.
	return append([]Extension{
		s,
		&community.Extension{Storage: s},
		&resources.Extension{Storage: s},
		reviewHandler{},
		&favorites.Extension{},
		&media.Extension{Storage: s},
		&notifications.Extension{},
	}, ext...)
}
func Migrate(ctx context.Context, c Config) error { return New().Migrate(ctx, c) }
func PrintGrants(c Config) string                 { return New().PrintGrants(c) }
func Register[I, O any](a *API, op huma.Operation, p RoutePolicy, fn func(context.Context, *I) (*O, error)) {
	appcore.Register(a, op, p, fn)
}
func op(method, path, id string) huma.Operation {
	return huma.Operation{Method: method, Path: path, OperationID: id}
}

type output[T any] struct{ Body T }

const Public = appcore.Public
const Member = appcore.Member
const Admin = appcore.Admin
const CacheNoStore = appcore.CacheNoStore
const CachePrivateETag = appcore.CachePrivateETag
const CachePublicETag = appcore.CachePublicETag
const None = appcore.None
const Protected = appcore.Protected
const Exempt = appcore.Exempt
const Required = appcore.Required
const ScopeNone = appcore.ScopeNone
const ScopeGlobal = appcore.ScopeGlobal
const ScopeScoped = appcore.ScopeScoped
const ScopeResource = appcore.ScopeResource

type UserWritePolicy = appcore.UserWritePolicy

const UserActiveOnly = appcore.UserActiveOnly
const UserAllowClosing = appcore.UserAllowClosing

func LockUserInTx(ctx context.Context, tx pgx.Tx, uid string, policy UserWritePolicy) error {
	return appcore.LockUserInTx(ctx, tx, uid, policy)
}

const ActiveUserSQL = appcore.ActiveUserSQL

type Session = appcore.Session
type Scope = appcore.Scope
type ScopedInput = appcore.ScopedInput
type Grant = appcore.Grant
type ScopeFilter = appcore.ScopeFilter
type ReasonInput = appcore.ReasonInput
type AuditEvent = appcore.AuditEvent

func Dimension(v string) string                  { return appcore.Dimension(v) }
func SchoolScope(school string) Scope            { return appcore.SchoolScope(school) }
func ScopeKey(s Scope) string                    { return appcore.ScopeKey(s) }
func Covers(own, target Scope) bool              { return appcore.Covers(own, target) }
func CurrentSession(ctx context.Context) Session { return appcore.CurrentSession(ctx) }
func SessionInTx(ctx context.Context, tx pgx.Tx, reason string) (Session, error) {
	return appcore.SessionInTx(ctx, tx, reason)
}
func AuthorizeInTx(ctx context.Context, tx pgx.Tx, permission string, scope Scope, reason string) (Session, error) {
	return appcore.AuthorizeInTx(ctx, tx, permission, scope, reason)
}
func Forbidden() *Problem           { return appcore.Forbidden() }
func NotFound() *Problem            { return appcore.NotFound() }
func ResourceError(err error) error { return appcore.ResourceError(err) }
func AdminPolicy(permission string, scope ScopeMode) RoutePolicy {
	return appcore.AdminPolicy(permission, scope)
}
func InsertAudit(ctx context.Context, tx pgx.Tx, actorID string, e AuditEvent) error {
	return appcore.InsertAudit(ctx, tx, actorID, e)
}
func GuardClosure(ctx context.Context, tx pgx.Tx, uid string) error {
	return appcore.GuardClosure(ctx, tx, uid)
}
func GuardGlobalAdmin(ctx context.Context, tx pgx.Tx, roleID, uid string) error {
	return appcore.GuardGlobalAdmin(ctx, tx, roleID, uid)
}

type Terms = appcore.Terms
type Codec[T any] = appcore.Codec[T]
type Config = appcore.Config
type GrantSpec = appcore.GrantSpec

func Env() Config { return appcore.Env() }
func ValidateConfig(c Config) error {
	if err := appcore.ValidateConfig(c); err != nil {
		return err
	}
	return storage.New().Validate()
}
func Open(ctx context.Context, dsn string) (*pgxpool.Pool, error) { return appcore.Open(ctx, dsn) }

type Problem = appcore.Problem

func RegisteredErrorCodes() []string { return appcore.RegisteredErrorCodes() }
func NewError(status int, code, detail string) *Problem {
	return appcore.NewError(status, code, detail)
}
func ServerError(ctx context.Context, status int, operation string, cause error) *Problem {
	return appcore.ServerError(ctx, status, operation, cause)
}
func Invalid() *Problem  { return appcore.Invalid() }
func Conflict() *Problem { return appcore.Conflict() }

type NotificationEvent = appcore.NotificationEvent
type NotificationParams = appcore.NotificationParams
type NotificationJobArgs = appcore.NotificationJobArgs
type NotifyFunc = appcore.NotifyFunc
type API = appcore.API
type ScopedCollection = appcore.ScopedCollection

func NewAPI(c Config) *API                  { return appcore.NewAPI(c) }
func Current(ctx context.Context) Principal { return appcore.Current(ctx) }

type ReplayOptions = appcore.ReplayOptions

func ValidKey(k string) bool { return appcore.ValidKey(k) }
func FinalizeExpiredClosures(ctx context.Context, pool *pgxpool.Pool, ext ...Extension) (int, error) {
	return appcore.FinalizeExpiredClosures(ctx, pool, builtins(ext)...)
}
func ReapDrafts(ctx context.Context, pool *pgxpool.Pool) error { return appcore.ReapDrafts(ctx, pool) }

type ModerationTask = appcore.ModerationTask
type ModerationPreview = appcore.ModerationPreview
type ModerationDecision = appcore.ModerationDecision
type ModerationHandler = appcore.ModerationHandler
type ModerationScope = appcore.ModerationScope
type DecideInput = appcore.DecideInput
type DecisionReceipt = appcore.DecisionReceipt
type ResourceID = appcore.ResourceID
type ExpectedRevision = appcore.ExpectedRevision
type Descriptor = appcore.Descriptor
type Definition = appcore.Definition
type Spec[T any] = appcore.Spec[T]
type Registry = appcore.Registry

func BoolSpec(key string, school, def bool) Spec[bool] { return appcore.BoolSpec(key, school, def) }
func IntSpec(key string, school bool, def, min, max int) Spec[int] {
	return appcore.IntSpec(key, school, def, min, max)
}
func StringSpec(key string, school bool, def string, choices ...string) Spec[string] {
	return appcore.StringSpec(key, school, def, choices...)
}
func StringListSpec(key string, school bool, def []string, choices ...string) Spec[[]string] {
	return appcore.StringListSpec(key, school, def, choices...)
}
func NewRegistry() *Registry { return appcore.NewRegistry() }

type Cookies = appcore.Cookies
type Builder = appcore.Builder

func ConfigureLogging(w io.Writer) { appcore.ConfigureLogging(w) }

type AuthMode = appcore.AuthMode
type CacheMode = appcore.CacheMode
type GuardClass = appcore.GuardClass
type ConsentMode = appcore.ConsentMode
type ScopeMode = appcore.ScopeMode
type RoutePolicy = appcore.RoutePolicy
type Principal = appcore.Principal
type Extension = appcore.Extension
type DevSeeder = appcore.DevSeeder
type PolicyRegistrar = appcore.PolicyRegistrar
type MigrationProvider = appcore.MigrationProvider
type GrantProvider = appcore.GrantProvider
type WorkerRegistrar = appcore.WorkerRegistrar
type AuthProvider = appcore.AuthProvider
type GuardInput = appcore.GuardInput
type GuardHook = appcore.GuardHook
type ConsentHook = appcore.ConsentHook
type VerificationHook = appcore.VerificationHook
type Policy = appcore.Policy
type Store = appcore.Store
type Change = appcore.Change
type Revision = appcore.Revision
type UpdateOptions = appcore.UpdateOptions

func NewStore(p *pgxpool.Pool, r *Registry) *Store { return appcore.NewStore(p, r) }
func ResolvePolicies(rows []sqlc.SettingsRow, school string, specs []Definition) ([]Policy, error) {
	return appcore.ResolvePolicies(rows, school, specs)
}

var GlobalScope = appcore.GlobalScope
var ErrConsentRequired = appcore.ErrConsentRequired
var Registration = appcore.Registration
var ReviewMode = appcore.ReviewMode
var MinReviews = appcore.MinReviews
var EditMinutes = appcore.EditMinutes
var ClosureDays = appcore.ClosureDays
var TermsVersion = appcore.TermsVersion
var RenameDays = appcore.RenameDays

func Run[T any](ctx context.Context, p *pgxpool.Pool, scope, key string, request any, fn func(pgx.Tx) (T, error)) (T, error) {
	return appcore.Run(ctx, p, scope, key, request, fn)
}
func RunAuthorized[T any](ctx context.Context, opt ReplayOptions, fn func(pgx.Tx) (T, error)) (T, error) {
	return appcore.RunAuthorized(ctx, opt, fn)
}
func GlobalPolicy[T any](ctx context.Context, store *Store, spec Spec[T]) (T, error) {
	return appcore.GlobalPolicy(ctx, store, spec)
}
func PolicyValue[T any](snapshot []Policy, spec Spec[T]) (T, bool) {
	return appcore.PolicyValue(snapshot, spec)
}

type taskPage = appcore.TaskPage
type moderationSummary = appcore.ModerationSummary

const moderationPermission = "moderation.decide"

func moderationScope(s, c, m string) Scope { return appcore.ModuleScope(s, c, m) }

type ModerationKindSpec = appcore.ModerationKindSpec
type PeriodicJobRegistrar = appcore.PeriodicJobRegistrar
type ConfigValidator = appcore.ConfigValidator
type LifecycleRegistrar = appcore.LifecycleRegistrar
type ClosureFinalizer = appcore.ClosureFinalizer
type ClosureCleaner = appcore.ClosureCleaner
type SearchProvider = appcore.SearchProvider
type CatalogListener = appcore.CatalogListener
