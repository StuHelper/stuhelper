package appcore

import (
	"context"
	"io"
	"io/fs"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

type Tx = pgx.Tx
type Conn = pgx.Conn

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

// ScopeGlobal requires a grant covering all four dimensions. ScopeScoped uses ScopedInput.
// ScopeResource verifies the resource scope inside the handler transaction.
type ScopeMode uint8

const (
	ScopeNone ScopeMode = iota
	ScopeGlobal
	ScopeScoped
	ScopeResource
)

type RoutePolicy struct {
	Permission          string
	Scope               ScopeMode
	Auth                AuthMode
	Cache               CacheMode
	Guard               GuardClass
	Consent             ConsentMode
	DeferredSchoolScope bool
	AllowNoOrigin       bool
}

type Principal struct {
	ID                 string     `json:"id"`
	Username           string     `json:"username"`
	DisplayName        string     `json:"display_name"`
	IsSuperAdmin       bool       `json:"is_super_admin"`
	Permissions        []string   `json:"permissions" nullable:"false"`
	Grants             []Grant    `json:"grants" nullable:"false"`
	ConsentRequired    bool       `json:"consent_required"`
	ClosureEffectiveAt *time.Time `json:"closure_effective_at" nullable:"true"`
}

type Extension interface {
	Capability() string
	Register(*API)
}

// Optional contributions are collected from the same extensions for every CLI command.
type DevSeeder interface {
	Seed(context.Context, *pgxpool.Pool) error
}
type PolicyRegistrar interface{ RegisterPolicies(*Registry) }
type MigrationProvider interface {
	// Migrations returns a stable, distinct history table and a directory of Goose SQL files.
	Migrations() (historyTable string, source fs.FS)
}
type GrantProvider interface{ Grants() []GrantSpec }
type WorkerRegistrar interface {
	RegisterWorkers(*river.Workers, *pgxpool.Pool) error
}

// Pool and River are nil during offline OpenAPI export or storeless unit tests.
func (a *API) Pool() *pgxpool.Pool {
	if a == nil || a.store == nil {
		return nil
	}
	return a.store.pool
}
func (a *API) Store() *Store                { return a.store }
func (a *API) River() *river.Client[pgx.Tx] { return a.river }
func (a *API) Config() Config               { return a.cfg }

type GuardInput struct {
	Request             *http.Request
	Principal           Principal
	Class               GuardClass
	Operation           string
	ClientIP            string
	School              string
	ScopeOnly           bool
	Preauthorized       bool
	DeferredSchoolScope bool
	DeferredFinalize    bool
	Tx                  Tx
}

type GuardHook interface {
	Check(context.Context, GuardInput) *Problem
}

type FileTransferInput struct {
	School       string
	ResourceCode string
	FileID       string
	FileName     string
	MimeType     string
	Size         int64
	Inline       bool
	InPackage    bool
	Principal    Principal
}

type FileTransferOutcome struct {
	Completed    bool
	Aborted      bool
	BytesWritten int64
	Status       int
}

type FileTransferResult struct {
	Body     io.ReadSeekCloser
	Size     int64
	OnFinish func(context.Context, FileTransferOutcome)
}

// FileTransferHook optionally transforms a member file stream before delivery
// (for example, stamping downloads or previews). Admin moderation previews
// bypass this hook so reviewers always inspect the unmodified upload.
type FileTransferHook interface {
	TransformFile(ctx context.Context, in FileTransferInput, open func() (io.ReadCloser, error)) (*FileTransferResult, bool, error)
}

type RequestObservation struct {
	Operation string
	Method    string
	Status    int
	Duration  time.Duration
}

type RequestObserver interface {
	ObserveRequest(context.Context, RequestObservation)
}

type ErrorObservation struct {
	RequestID  string
	Operation  string
	Method     string
	Status     int
	CauseType  string
	SQLState   string
	Table      string
	Constraint string
	Panic      bool
}

type ErrorObserver interface {
	ObserveError(context.Context, ErrorObservation)
}

// ConditionalCapability reserves its name even when disabled. Routes are
// registered for all configurations so offline contracts stay identical.
type ConditionalCapability interface{ Enabled(Config) bool }
