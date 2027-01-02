// Package app assembles the built-in domains and exposes the Open-Core SDK.
package app

import (
	"context"
	"io"
	"sync"

	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/StuHelper/stuhelper/backend/internal/domains/community"
	"github.com/StuHelper/stuhelper/backend/internal/domains/favorites"
	"github.com/StuHelper/stuhelper/backend/internal/domains/feedback"
	"github.com/StuHelper/stuhelper/backend/internal/domains/groups"
	"github.com/StuHelper/stuhelper/backend/internal/domains/identity"
	"github.com/StuHelper/stuhelper/backend/internal/domains/legal"
	"github.com/StuHelper/stuhelper/backend/internal/domains/media"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/StuHelper/stuhelper/backend/internal/domains/notifications"
	"github.com/StuHelper/stuhelper/backend/internal/domains/openplatform"
	"github.com/StuHelper/stuhelper/backend/internal/domains/overview"
	"github.com/StuHelper/stuhelper/backend/internal/domains/resources"
	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
	"github.com/StuHelper/stuhelper/backend/internal/domains/storage"
	"github.com/StuHelper/stuhelper/backend/internal/domains/wiki"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

func New(ext ...Extension) *Builder { return appcore.New(builtins, ext...) }

func builtins(c Config) []Extension {
	s := storage.NewAt(c.StorageRoot)
	// Capability order is part of the offline export. Closure and catalog hooks
	// lock moderated domains in the same extension order as API.LockTargets.
	return []Extension{
		&identity.Extension{Storage: s},
		&appcore.PolicyExtension{},
		&appcore.AuditExtension{},
		&catalog.Extension{Recommendation: reviews.Recommendation, Storage: s},
		&catalog.SearchExtension{},
		&appcore.ModerationExtension{},
		&appcore.LocalAuthExtension{},
		&identity.OIDC{},
		&identity.Wechat{},
		s,
		&community.Extension{Storage: s},
		&groups.Extension{},
		&resources.Extension{Storage: s},
		&reviews.Extension{},
		&wiki.Extension{Storage: s},
		&favorites.Extension{},
		&media.Extension{Storage: s},
		&notifications.Extension{Push: c.Push},
		&openplatform.Extension{},
		&legal.Extension{},
		&feedback.Extension{Storage: s},
		&overview.Extension{},
	}
}

func Register[I, O any](a *API, op huma.Operation, p RoutePolicy, fn func(context.Context, *I) (*O, error)) {
	appcore.Register(a, op, p, fn)
}

const (
	DeliveryPublicCacheable = appcore.DeliveryPublicCacheable
	DeliveryExplicitExport  = appcore.DeliveryExplicitExport
	DeliveryMemoryOnly      = appcore.DeliveryMemoryOnly
	DeliveryHeader          = appcore.DeliveryHeader
	StreamStatusHeader      = appcore.StreamStatusHeader
)

// ModerationEnqueueInput describes a moderation task enqueued inside a caller's transaction.
type ModerationEnqueueInput = moderation.EnqueueParams

// EnqueueModeration shares the transactional ticket allocator and appeal checks.
func EnqueueModeration(ctx context.Context, tx Tx, args ModerationEnqueueInput) (id, ticket string, err error) {
	return moderation.EnqueueInput(ctx, tx, args)
}

func FullStreamHeader() *huma.Param { return appcore.FullStreamHeader() }

type DeliveryPurpose = appcore.DeliveryPurpose
type PushGateway = appcore.PushGateway
type PushEnvelope = appcore.PushEnvelope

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
	ScopeScoped      = appcore.ScopeScoped
	ScopeResource    = appcore.ScopeResource
)

var GlobalScope = appcore.GlobalScope

type (
	API                           = appcore.API
	Builder                       = appcore.Builder
	Config                        = appcore.Config
	RoutePolicy                   = appcore.RoutePolicy
	Problem                       = appcore.Problem
	Principal                     = appcore.Principal
	Session                       = appcore.Session
	Scope                         = appcore.Scope
	AuditEvent                    = appcore.AuditEvent
	ReasonInput                   = appcore.ReasonInput
	ReplayOptions                 = appcore.ReplayOptions
	Codec[T any]                  = appcore.Codec[T]
	Tx                            = appcore.Tx
	Conn                          = appcore.Conn
	GuardInput                    = appcore.GuardInput
	FileTransferInput             = appcore.FileTransferInput
	FileTransferOutcome           = appcore.FileTransferOutcome
	FileTransferResult            = appcore.FileTransferResult
	RequestObservation            = appcore.RequestObservation
	ErrorObservation              = appcore.ErrorObservation
	EligibilityInput              = appcore.EligibilityInput
	EligibilityDecision           = appcore.EligibilityDecision
	EntitlementInput              = appcore.EntitlementInput
	EntitlementDecision           = appcore.EntitlementDecision
	EntitlementStatus             = appcore.EntitlementStatus
	VerifiedTeacherInfo           = appcore.VerifiedTeacherInfo
	CommunityChannelSpec          = appcore.CommunityChannelSpec
	CommunityLinkedRef            = appcore.CommunityLinkedRef
	CommunityLinkedCard           = appcore.CommunityLinkedCard
	FeedbackMailOutbound          = appcore.FeedbackMailOutbound
	FeedbackEmailAttachment       = appcore.FeedbackEmailAttachment
	FeedbackEmailInbound          = appcore.FeedbackEmailInbound
	OverviewCard                  = appcore.OverviewCard
	ContentLifecycleEvent         = appcore.ContentLifecycleEvent
	OpenScopeSpec                 = appcore.OpenScopeSpec
	OpenBearerContext             = appcore.OpenBearerContext
	AccountCoreSummary            = appcore.AccountCoreSummary
	NotificationEvent             = appcore.NotificationEvent
	NotificationParams            = appcore.NotificationParams
	NotificationTitle             = appcore.NotificationTitle
	TeacherHomepageField          = appcore.TeacherHomepageField
	TeacherHomepageSection        = appcore.TeacherHomepageSection
	TeacherHomepageScrapedImage   = appcore.TeacherHomepageScrapedImage
	TeacherHomepageScrapedMedia   = appcore.TeacherHomepageScrapedMedia
	TeacherHomepageScrapedProfile = appcore.TeacherHomepageScrapedProfile
	TeacherHomepageScrapeRequest  = appcore.TeacherHomepageScrapeRequest
	TeacherHomepageScrapeResult   = appcore.TeacherHomepageScrapeResult
	TeacherHomepageSnapshotInput  = appcore.TeacherHomepageSnapshotInput
	TeacherHomepageSnapshotStats  = appcore.TeacherHomepageSnapshotStats
	SyncedEnrollmentItem          = appcore.SyncedEnrollmentItem
	EnrollmentSyncResult          = appcore.EnrollmentSyncResult
	SyncUserEnrollmentsStats      = appcore.SyncUserEnrollmentsStats
	ReplicaNode                   = appcore.ReplicaNode
	ReplicaPutResult              = appcore.ReplicaPutResult
	StorageNodeStats              = appcore.StorageNodeStats
	StoragePoolSummary            = appcore.StoragePoolSummary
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
	Extension                  = appcore.Extension
	GuardHook                  = appcore.GuardHook
	FileTransferHook           = appcore.FileTransferHook
	RequestObserver            = appcore.RequestObserver
	ErrorObserver              = appcore.ErrorObserver
	PolicyRegistrar            = appcore.PolicyRegistrar
	MigrationProvider          = appcore.MigrationProvider
	GrantProvider              = appcore.GrantProvider
	WorkerRegistrar            = appcore.WorkerRegistrar
	PeriodicJobRegistrar       = appcore.PeriodicJobRegistrar
	DevSeeder                  = appcore.DevSeeder
	ConfigValidator            = appcore.ConfigValidator
	LifecycleRegistrar         = appcore.LifecycleRegistrar
	ModerationHandler          = appcore.ModerationHandler
	ClosureCleaner             = appcore.ClosureCleaner
	ClosureFinalizer           = appcore.ClosureFinalizer
	SearchProvider             = appcore.SearchProvider
	CatalogListener            = appcore.CatalogListener
	EligibilityHook            = appcore.EligibilityHook
	EntitlementHook            = appcore.EntitlementHook
	VerifiedTeacherHook        = appcore.VerifiedTeacherHook
	CommunityExtensionHook     = appcore.CommunityExtensionHook
	FeedbackMailHook           = appcore.FeedbackMailHook
	OverviewProvider           = appcore.OverviewProvider
	OpenDataProvider           = appcore.OpenDataProvider
	AccountActivityReader      = appcore.AccountActivityReader
	TeacherHomepageScraperHook = appcore.TeacherHomepageScraperHook
	AcademicEnrollmentSyncer   = appcore.AcademicEnrollmentSyncer
	StorageReplicaProvider     = appcore.StorageReplicaProvider
	ContentEventObserver       = appcore.ContentEventObserver
)

func Open(ctx context.Context, dsn string) (*pgxpool.Pool, error) { return appcore.Open(ctx, dsn) }

func Field[T any](group, name string, s Spec[T]) Spec[T] { return appcore.Field(group, name, s) }
func BoolSpec(key string, school, def bool) Spec[bool]   { return appcore.BoolSpec(key, school, def) }

func IntSpec(key string, school bool, def, min, max int) Spec[int] {
	return appcore.IntSpec(key, school, def, min, max)
}

func StringSpec(key string, school bool, def string, choices ...string) Spec[string] {
	return appcore.StringSpec(key, school, def, choices...)
}

func ConfigureLogging(w io.Writer) { appcore.ConfigureLogging(w) }

func PolicyValue[T any](snapshot []Policy, spec Spec[T]) (T, bool) {
	return appcore.PolicyValue(snapshot, spec)
}

func GlobalPolicy[T any](ctx context.Context, store *appcore.Store, spec Spec[T]) (T, error) {
	return appcore.GlobalPolicy(ctx, store, spec)
}

func AdminPolicy(permission string, scope appcore.ScopeMode) RoutePolicy {
	return appcore.AdminPolicy(permission, scope)
}

func SchoolScope(school string) Scope { return appcore.SchoolScope(school) }

func Current(ctx context.Context) Principal      { return appcore.Current(ctx) }
func CurrentSession(ctx context.Context) Session { return appcore.CurrentSession(ctx) }
func ClientIP(ctx context.Context) string        { return appcore.ClientIP(ctx) }
func RequestMemo(ctx context.Context) *sync.Map  { return appcore.RequestMemo(ctx) }
func NewError(status int, code, detail string) *Problem {
	return appcore.NewError(status, code, detail)
}
func Invalid() *Problem             { return appcore.Invalid() }
func Conflict() *Problem            { return appcore.Conflict() }
func Forbidden() *Problem           { return appcore.Forbidden() }
func NotFound() *Problem            { return appcore.NotFound() }
func ResourceError(err error) error { return appcore.ResourceError(err) }
func ServerError(ctx context.Context, status int, op string, cause error) *Problem {
	return appcore.ServerError(ctx, status, op, cause)
}
func TransientError(ctx context.Context, op string, err error) *Problem {
	return appcore.TransientError(ctx, op, err)
}

type UserWritePolicy = appcore.UserWritePolicy

const (
	UserActiveOnly   = appcore.UserActiveOnly
	UserAllowClosing = appcore.UserAllowClosing
)

func SessionGrantsInTx(ctx context.Context, tx Tx) (Session, error) {
	return appcore.SessionGrantsInTx(ctx, tx)
}

func LockUserInTx(ctx context.Context, tx Tx, uid string, policy UserWritePolicy) error {
	return appcore.LockUserInTx(ctx, tx, uid, policy)
}

func UserReplay(ctx context.Context, opt ReplayOptions, policy UserWritePolicy) ReplayOptions {
	return appcore.UserReplay(ctx, opt, policy)
}

func ReservedRole(code string) bool { return appcore.ReservedRole(code) }

func AuthorizeInTx(ctx context.Context, tx Tx, permission string, scope Scope, reason string) (Session, error) {
	return appcore.AuthorizeInTx(ctx, tx, permission, scope, reason)
}

func InsertAudit(ctx context.Context, tx Tx, actorID string, event AuditEvent) error {
	return appcore.InsertAudit(ctx, tx, actorID, event)
}

func RunAuthorized[T any](ctx context.Context, opt ReplayOptions, fn func(Tx) (T, error)) (T, error) {
	return appcore.RunAuthorized(ctx, opt, fn)
}

func Listen(ctx context.Context, conn *Conn, channel string) error {
	return appcore.Listen(ctx, conn, channel)
}

func RegisterNotificationTitle(key, box, kind string) error {
	return appcore.RegisterNotificationTitle(key, box, kind)
}

// RegisterSchoolScopedNotificationTarget permits only the target object's school slug
// in ordinary notification parameters. Register each target once during assembly.
func RegisterSchoolScopedNotificationTarget(targetKind string) error {
	return appcore.RegisterSchoolScopedNotificationTarget(targetKind)
}

func SyncCommunityExtLinkAvailability(ctx context.Context, tx Tx, linkedKind, linkedID string, available bool) error {
	return appcore.SyncCommunityExtLinkAvailability(ctx, tx, linkedKind, linkedID, available)
}

func IngestFeedbackEmail(ctx context.Context, a *API, in FeedbackEmailInbound) (string, bool, error) {
	return appcore.IngestFeedbackEmail(ctx, a, in)
}

func ReadAccountCoreSummary(ctx context.Context, tx Tx, userID string) (AccountCoreSummary, error) {
	return appcore.ReadAccountCoreSummary(ctx, tx, userID)
}

// NewPublishedWikiReader uses the primary runtime pool, independently of any caller transaction.
func NewPublishedWikiReader(pool *pgxpool.Pool) PublishedWikiReader {
	return wiki.PublishedReader{Pool: pool}
}

type (
	PublishedWikiReader   = appcore.PublishedWikiReader
	PublishedWikiScope    = appcore.PublishedWikiScope
	WikiRevisionRef       = appcore.WikiRevisionRef
	WikiEvidenceRef       = appcore.WikiEvidenceRef
	PublishedWikiEntry    = appcore.PublishedWikiEntry
	PublishedWikiPage     = appcore.PublishedWikiPage
	PublishedWikiNode     = appcore.PublishedWikiNode
	PublishedWikiHeading  = appcore.PublishedWikiHeading
	UnverifiedRelatedPage = appcore.UnverifiedRelatedPage

	WikiSnapshotInput   = appcore.WikiSnapshotInput
	WikiImportSection   = appcore.WikiImportSection
	WikiImportPage      = appcore.WikiImportPage
	WikiImportImage     = appcore.WikiImportImage
	WikiImageDerivative = appcore.WikiImageDerivative
	WikiSnapshotStats   = appcore.WikiSnapshotStats
)

// ImportWikiSnapshot imports one offline school snapshot in a single transaction.
func ImportWikiSnapshot(ctx context.Context, a *API, in WikiSnapshotInput) (WikiSnapshotStats, error) {
	return appcore.ImportWikiSnapshot(ctx, a, in)
}

func UpsertTeacherHomepageSnapshot(ctx context.Context, a *API, in TeacherHomepageSnapshotInput) (TeacherHomepageSnapshotStats, error) {
	return appcore.UpsertTeacherHomepageSnapshot(ctx, a, in)
}

func SyncUserEnrollments(ctx context.Context, tx Tx, userID, schoolID string, res EnrollmentSyncResult) (SyncUserEnrollmentsStats, error) {
	return appcore.SyncUserEnrollments(ctx, tx, userID, schoolID, res)
}

func StorageNodeReplicaStats(ctx context.Context, tx Tx, nodeID string) (StorageNodeStats, error) {
	return appcore.StorageNodeReplicaStats(ctx, tx, nodeID)
}

func TriggerStorageNodeDrain(ctx context.Context, a *API, nodeID string) error {
	return appcore.TriggerStorageNodeDrain(ctx, a, nodeID)
}

func ReadStoragePoolSummary(ctx context.Context, tx Tx) (StoragePoolSummary, error) {
	return appcore.ReadStoragePoolSummary(ctx, tx)
}

type (
	EligibilityAction              = appcore.EligibilityAction
	EligibilitySchoolResolver      = appcore.EligibilitySchoolResolver
	TeacherReplyCapabilityProvider = appcore.TeacherReplyCapabilityProvider
	PublicProfileFactsProvider     = appcore.PublicProfileFactsProvider
	PublicProfileFacts             = appcore.PublicProfileFacts
	FeedbackAttachmentReader       = appcore.FeedbackAttachmentReader
	ClosurePrechecker              = appcore.ClosurePrechecker
	EffectiveLegalVersion          = legal.EffectiveLegalVersion
	ProfileCandidate               = identity.ProfileCandidate
)

func ResolveLegalVersion(ctx context.Context, tx Tx, slug string) (EffectiveLegalVersion, error) {
	return legal.ResolveLegalVersion(ctx, tx, slug)
}

// StoreProfileAvatar stages an immutable, user-owned avatar. Call it before
// opening the transaction that passes the asset ID to ApplyProfileCandidate.
// Unused assets expire through the normal media cleanup job.
func StoreProfileAvatar(ctx context.Context, a *API, userID, filename string, data []byte) (string, error) {
	return appcore.StoreProfileAvatar(ctx, a, userID, filename, data)
}

func ApplyProfileCandidate(ctx context.Context, tx Tx, userID string, c ProfileCandidate) (int32, error) {
	return identity.ApplyProfileCandidate(ctx, tx, userID, c)
}

func ClosureBlocked(reason string) error { return appcore.ClosureBlocked(reason) }
