// Package app assembles the built-in domains and exposes the Open-Core SDK.
package app

import (
	"context"
	"io"

	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/StuHelper/stuhelper/backend/internal/domains/community"
	"github.com/StuHelper/stuhelper/backend/internal/domains/favorites"
	"github.com/StuHelper/stuhelper/backend/internal/domains/identity"
	"github.com/StuHelper/stuhelper/backend/internal/domains/media"
	"github.com/StuHelper/stuhelper/backend/internal/domains/notifications"
	"github.com/StuHelper/stuhelper/backend/internal/domains/resources"
	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
	"github.com/StuHelper/stuhelper/backend/internal/domains/storage"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

func New(ext ...Extension) *Builder { return appcore.New(builtins, ext...) }

func builtins(c Config) []Extension {
	s := storage.NewAt(c.StorageRoot)
	// Capability order is part of the offline export. Closure and catalog hooks
	// lock moderated domains in the same ContentKind order as API.LockTargets.
	return []Extension{
		&identity.Extension{},
		&appcore.PolicyExtension{},
		&appcore.AuditExtension{},
		&catalog.Extension{MinimumReviews: reviews.MinimumReviews},
		&catalog.SearchExtension{},
		&appcore.ModerationExtension{},
		&appcore.LocalAuthExtension{},
		&identity.OIDC{},
		s,
		&community.Extension{Storage: s},
		&resources.Extension{Storage: s},
		&reviews.Extension{},
		&favorites.Extension{},
		&media.Extension{Storage: s},
		&notifications.Extension{},
	}
}

func Register[I, O any](a *API, op huma.Operation, p RoutePolicy, fn func(context.Context, *I) (*O, error)) {
	appcore.Register(a, op, p, fn)
}

const (
	Public           = appcore.Public
	Member           = appcore.Member
	Admin            = appcore.Admin
	CacheNoStore     = appcore.CacheNoStore
	CachePrivateETag = appcore.CachePrivateETag
	CachePublicETag  = appcore.CachePublicETag
	None             = appcore.None
	Protected        = appcore.Protected
	Exempt           = appcore.Exempt
	Required         = appcore.Required
	ScopeGlobal      = appcore.ScopeGlobal
)

type (
	API                = appcore.API
	Builder            = appcore.Builder
	Config             = appcore.Config
	RoutePolicy        = appcore.RoutePolicy
	Problem            = appcore.Problem
	GuardInput         = appcore.GuardInput
	RequestObservation = appcore.RequestObservation
	ErrorObservation   = appcore.ErrorObservation
)

type (
	Spec[T any] = appcore.Spec[T]
	Registry    = appcore.Registry
	Policy      = appcore.Policy
	GrantSpec   = appcore.GrantSpec
)

type (
	ModerationTask     = appcore.ModerationTask
	ModerationPreview  = appcore.ModerationPreview
	ModerationDecision = appcore.ModerationDecision
	ModerationKindSpec = appcore.ModerationKindSpec
)

type (
	Extension            = appcore.Extension
	GuardHook            = appcore.GuardHook
	RequestObserver      = appcore.RequestObserver
	ErrorObserver        = appcore.ErrorObserver
	PolicyRegistrar      = appcore.PolicyRegistrar
	MigrationProvider    = appcore.MigrationProvider
	GrantProvider        = appcore.GrantProvider
	WorkerRegistrar      = appcore.WorkerRegistrar
	PeriodicJobRegistrar = appcore.PeriodicJobRegistrar
	DevSeeder            = appcore.DevSeeder
	ConfigValidator      = appcore.ConfigValidator
	LifecycleRegistrar   = appcore.LifecycleRegistrar
	ModerationHandler    = appcore.ModerationHandler
	ClosureCleaner       = appcore.ClosureCleaner
	ClosureFinalizer     = appcore.ClosureFinalizer
	SearchProvider       = appcore.SearchProvider
	CatalogListener      = appcore.CatalogListener
)

func Open(ctx context.Context, dsn string) (*pgxpool.Pool, error) { return appcore.Open(ctx, dsn) }

func BoolSpec(key string, school, def bool) Spec[bool] { return appcore.BoolSpec(key, school, def) }

func IntSpec(key string, school bool, def, min, max int) Spec[int] {
	return appcore.IntSpec(key, school, def, min, max)
}

func ConfigureLogging(w io.Writer) { appcore.ConfigureLogging(w) }

func PolicyValue[T any](snapshot []Policy, spec Spec[T]) (T, bool) {
	return appcore.PolicyValue(snapshot, spec)
}
