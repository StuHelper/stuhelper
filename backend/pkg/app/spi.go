package app

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

type AuthMode uint8

const (
	Public AuthMode = iota + 1
	Member
	Admin
)

type CacheMode uint8

const (
	CacheNoStore CacheMode = iota + 1
	CachePrivateETag
	CachePublicETag
)

type GuardClass uint8

const (
	None GuardClass = iota + 1
	Protected
)

type ConsentMode uint8

const (
	Exempt ConsentMode = iota + 1
	Required
)

type RoutePolicy struct {
	Auth                AuthMode
	Cache               CacheMode
	Guard               GuardClass
	Consent             ConsentMode
	RequireVerification bool
}

type Principal struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

type Extension interface {
	Capability() string
	Register(*API)
}

// Optional contributions are collected from the same extensions for every CLI command.
type PolicyRegistrar interface{ RegisterPolicies(*Registry) }
type MigrationProvider interface {
	// Migrations returns a stable, distinct history table and a directory of Goose SQL files.
	Migrations() (historyTable string, source fs.FS)
}
type GrantProvider interface{ Grants() []GrantSpec }
type WorkerRegistrar interface {
	RegisterWorkers(*river.Workers, *pgxpool.Pool) error
}

// Pool and River are nil during offline OpenAPI export.
func (a *API) Pool() *pgxpool.Pool          { return a.store.pool }
func (a *API) Store() *Store                { return a.store }
func (a *API) River() *river.Client[pgx.Tx] { return a.river }
func (a *API) Config() Config               { return a.cfg }

// AuthProvider authenticates external identities, e.g. verified OIDC sessions.
type AuthProvider interface {
	Authenticate(*http.Request) (Principal, string, error)
}

type GuardInput struct {
	Request   *http.Request
	Principal Principal
	Class     GuardClass
}

type GuardHook interface {
	Check(context.Context, GuardInput) *Problem
}

type ConsentHook interface {
	CheckConsent(context.Context, Principal) error
}

// Required consent fails closed until a consent source has been installed.
type noConsent struct{}

func (noConsent) CheckConsent(context.Context, Principal) error {
	return errors.New("no consent recorded")
}

type VerificationHook interface {
	Verify(context.Context, Principal) error
}

type EntitlementHook interface {
	Allowed(context.Context, Principal, string) bool
}

type ContentScreenHook interface {
	Screen(context.Context, Principal, string) error
}

type StorageDriver interface {
	Open(context.Context, string) (io.ReadCloser, error)
}

type NoopGuard struct{}

func (NoopGuard) Check(context.Context, GuardInput) *Problem { return nil }

type FreeEntitlement struct{}

func (FreeEntitlement) Allowed(context.Context, Principal, string) bool { return true }

type LocalStorageDriver struct{ Root string }

func (d LocalStorageDriver) Open(_ context.Context, key string) (io.ReadCloser, error) {
	if !filepath.IsLocal(key) {
		return nil, os.ErrInvalid
	}
	return os.OpenInRoot(d.Root, key)
}
