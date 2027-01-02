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

type EligibilityBypass struct {
	Module      string
	Permissions []string
}

type RoutePolicy struct {
	Permission    string
	Scope         ScopeMode
	Auth          AuthMode
	Cache         CacheMode
	Guard         GuardClass
	Consent       ConsentMode
	AllowNoOrigin bool
	// Member routes resolve school from {school}, or require EligibilitySchoolResolver.
	EligibilityAction EligibilityAction
	// EligibilityBypass allows callers whose active admin grants cover the route's
	// school (and optional Module) with any listed permission to bypass student-side
	// EligibilityAction checks when Admin views reuse a Member read route.
	EligibilityBypass *EligibilityBypass
	// AlternativePermissions only admit additional callers to a resource-scoped
	// admin GET. The handler must recheck the matching grant for each resource.
	AlternativePermissions []string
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
	Request       *http.Request
	Principal     Principal
	Class         GuardClass
	Operation     string
	ClientIP      string
	School        string
	ScopeOnly     bool
	Preauthorized bool
}

type GuardHook interface {
	Check(context.Context, GuardInput) *Problem
}

type FileTransferInput struct {
	DeliveryPurpose DeliveryPurpose
	School          string
	ResourceCode    string
	FileID          string
	FileName        string
	MimeType        string
	Size            int64
	InPackage       bool
	Principal       Principal
	// CancelTransfer interrupts the caller's transfer context, including a pending open.
	CancelTransfer context.CancelFunc
}

type FileTransferOutcome struct {
	Completed    bool
	Aborted      bool
	BytesWritten int64
	Status       int
}

type FileTransferResult struct {
	// Empty preserves the authorized purpose. Hooks may only restrict delivery.
	DeliveryPurpose DeliveryPurpose
	Body            io.ReadSeekCloser
	Size            int64
	OnFinish        func(context.Context, FileTransferOutcome)
}

// FileTransferHook optionally transforms a member download or ZIP entry.
// Moderators always preview the unmodified upload.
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

// --- R1a Public Core SPIs ---

type EligibilityAction = string

// EligibilitySchoolResolver is implemented by a route input when a trusted school
// slug must be looked up from a resource. Do not return a caller-supplied hint.
type EligibilitySchoolResolver interface {
	EligibilitySchool(context.Context, *API) (string, error)
}

// ClosurePrechecker runs under the account lock, before scheduling and at expiry.
// Return a 409 Problem for a business blocker. Do not mutate external state.
type ClosurePrechecker interface {
	ClosurePrecheck(ctx context.Context, tx pgx.Tx, userID string) error
}

// EligibilityInput describes a gated user action checked by registered EligibilityHooks.
type EligibilityInput struct {
	Action    string
	School    string
	Principal Principal
	Operation string
}

type EligibilityDecision struct {
	Allowed           bool     `json:"allowed"`
	MissingConditions []string `json:"missing_conditions,omitempty"`
}

// EligibilityHook evaluates whether a principal satisfies campus/account prerequisites.
// Registered hooks run in order; every hook must allow the action.
type EligibilityHook interface {
	CheckEligibility(ctx context.Context, in EligibilityInput) (EligibilityDecision, error)
}

type EntitlementInput struct {
	Action       string
	School       string
	ResourceID   string
	ResourceCode string
	FileIDs      []string
	Principal    Principal
}

type EntitlementDecision struct {
	Allowed         bool   `json:"allowed"`
	RequiredFeature string `json:"required_feature,omitempty"`
	PricePoints     *int64 `json:"price_points,omitempty"`
	PriceCnyMinor   *int64 `json:"price_cny_minor,omitempty"`
	CoveredByPlan   bool   `json:"covered_by_plan"`
}

type EntitlementStatus struct {
	Unlocked      bool   `json:"unlocked"`
	PricePoints   *int64 `json:"price_points,omitempty"`
	PriceCnyMinor *int64 `json:"price_cny_minor,omitempty"`
	CoveredByPlan bool   `json:"covered_by_plan"`
}

// EntitlementHook checks membership/unlock entitlements. Single instance only.
type EntitlementHook interface {
	CheckEntitlement(ctx context.Context, in EntitlementInput) (EntitlementDecision, error)
	DescribeEntitlements(ctx context.Context, p Principal, school string, resourceIDs []string) (map[string]EntitlementStatus, error)
}

// Report only disclosed values. Hidden text fields stay empty independently of Verified.
type VerifiedTeacherInfo struct {
	Verified         bool
	DisplayName      string
	TeacherIDs       []string
	Department       string
	Gender           string
	ShowTeacherBadge bool
}

// TeacherReplyCapabilityProvider resolves reply eligibility for the target teachers.
type TeacherReplyCapabilityProvider interface {
	CanTeacherReply(ctx context.Context, tx pgx.Tx, userID, schoolID string, teacherIDs []string) (bool, error)
}

type PublicProfileFacts struct {
	Badge      string `json:"badge,omitempty"`
	Department string `json:"department,omitempty"`
	Grade      string `json:"grade,omitempty"`
}

// PublicProfileFactsProvider returns public facts for the specified school only.
type PublicProfileFactsProvider interface {
	PublicProfileFacts(ctx context.Context, tx pgx.Tx, userID, schoolSlug string) (PublicProfileFacts, error)
}

// FeedbackAttachmentReader handles externally stored attachments after the
// caller authorizes the ticket. Always check that the attachment belongs to it.
type FeedbackAttachmentReader interface {
	ReadFeedbackAttachment(ctx context.Context, tx pgx.Tx, ticketID, attachmentID string) ([]byte, error)
}

// VerifiedTeacherHook resolves verified faculty bindings for a user in a school. Single instance only.
type VerifiedTeacherHook interface {
	VerifiedTeacher(ctx context.Context, tx pgx.Tx, userID, schoolID string) (VerifiedTeacherInfo, error)
}

type CommunityChannelSpec struct {
	Zone        string   `json:"zone"`
	Channel     string   `json:"channel"`
	LabelKey    string   `json:"label_key"`
	LinkedKinds []string `json:"linked_kinds,omitempty"`
}

type CommunityLinkedRef struct {
	Kind string
	ID   string
}

type CommunityLinkedCard struct {
	Kind      string         `json:"kind"`
	ID        string         `json:"id"`
	Code      string         `json:"code,omitempty"`
	Title     string         `json:"title"`
	Subtitle  string         `json:"subtitle,omitempty"`
	Available bool           `json:"available"`
	RouteHint string         `json:"route_hint,omitempty"`
	Meta      map[string]any `json:"meta,omitempty"`
}

// CommunityExtensionHook mounts additional community channels and external linked targets.
type CommunityExtensionHook interface {
	Channels() []CommunityChannelSpec
	ValidateLink(ctx context.Context, tx pgx.Tx, schoolID, zone, channel, linkedKind, linkedID string) (available bool, err error)
	HydrateLinks(ctx context.Context, tx pgx.Tx, schoolSlug string, refs []CommunityLinkedRef) (map[CommunityLinkedRef]CommunityLinkedCard, error)
}

type FeedbackMailOutbound struct {
	MessageID string
	ToEmail   string
	Subject   string
	InReplyTo string
	Body      string
}

type FeedbackEmailAttachment struct {
	Filename string
	MimeType string
	Content  []byte
	Rejected bool
}

type FeedbackEmailInbound struct {
	DedupeKey         string
	SenderEmail       string
	ExternalMessageID string
	AuthResults       string
	Suspicious        bool
	Category          string
	Subject           string
	Body              string
	ReceivedAt        time.Time
	Attachments       []FeedbackEmailAttachment
	// PersistInTx runs only for a new ticket. Attachment IDs follow the
	// original order, including rejected entries. An error rolls back intake.
	PersistInTx func(ctx context.Context, tx pgx.Tx, ticketID, messageID string, attachmentIDs []string) error
}

// FeedbackMailHook sends outbound email replies for email-sourced feedback tickets.
// SendReply must return "sent", "failed", or "unknown". Single instance only.
type FeedbackMailHook interface {
	SendReply(ctx context.Context, msg FeedbackMailOutbound) (deliveryState string, err error)
}

type OverviewCard struct {
	Key       string `json:"key"`
	Count     int64  `json:"count"`
	RoutePath string `json:"route_path"`
	Danger    bool   `json:"danger"`
}

// OverviewProvider supplies additional cards for the admin overview dashboard.
type OverviewProvider interface {
	OverviewCards(ctx context.Context, tx pgx.Tx, actor Session, school string) ([]OverviewCard, *time.Time, error)
}

// PublishedWikiReader reads current, checked revisions. Missing or stale pairs
// are omitted by Lookup. List fingerprints the whole school. Check verifies
// only the exact dependencies and returns an empty fingerprint unless the
// caller supplies a fingerprint, in which case it also checks the manifest.
// All UUID fields use canonical lowercase text. UUID inputs are case-insensitive.
type PublishedWikiReader interface {
	ListPublishedWiki(ctx context.Context, scope PublishedWikiScope) (entries []PublishedWikiEntry, fingerprint string, err error)
	LookupPublishedWiki(ctx context.Context, scope PublishedWikiScope, refs []WikiRevisionRef) ([]PublishedWikiPage, error)
	CheckPublishedWiki(ctx context.Context, scope PublishedWikiScope, refs []WikiEvidenceRef) (valid bool, fingerprint string, err error)
	ListUnverifiedRelatedPages(ctx context.Context, scope PublishedWikiScope, keyword string) ([]UnverifiedRelatedPage, error)
}

// PublishedWikiScope requires SchoolID. An empty CampusSlug covers the entire
// school. A named campus includes both its own pages and school-wide pages
// (CampusSlug == ""), excluding other campuses. An empty SectionID covers all sections.
type PublishedWikiScope struct {
	SchoolID, CampusSlug, SectionID string
	Fingerprint                     string // Optional expected school fingerprint for CheckPublishedWiki.
}

type WikiRevisionRef struct {
	PageID, RevisionID string
}

// WikiEvidenceRef records the exact placement, including an empty CampusSlug
// for a school-wide page. Check rejects campus or section changes even within
// the requested scope and without a new revision. ContentHash is lowercase hex.
type WikiEvidenceRef struct {
	WikiRevisionRef
	ContentHash, CampusSlug, SectionID string
	ParserVersion                      int32
}

type PublishedWikiEntry struct {
	WikiEvidenceRef
	ShortCode, Title string
	// ParentID is only a UUID (empty at the root). Resolve parent titles solely
	// from eligible entries in scope. Never fetch an unchecked or hidden parent.
	ParentID     string
	Aliases      []string // The optional revision slug is the only current alias.
	SectionNames map[string]string
	PublishedAt  time.Time
}

type PublishedWikiPage struct {
	PublishedWikiEntry
	Nodes []PublishedWikiNode
	TOC   []PublishedWikiHeading
}

// PublishedWikiNode preserves literal visible text from the checked revision,
// including the visible label of an *ast.AutoLink. It omits hidden Href
// attributes, image asset_id values and internal paths.
type PublishedWikiNode struct {
	Index, ParentIndex   int
	Type, Text           string
	Level                int
	Anchor               string
	Ordered              bool
	Start                int
	Checked              *bool
	Align, Language, Alt string
	ShortCode, Fragment  string
}

type PublishedWikiHeading struct {
	Level        int
	Anchor, Text string
}

type UnverifiedRelatedPage struct {
	ShortCode   string    `json:"short_code"`
	Title       string    `json:"title"`
	PublishedAt time.Time `json:"published_at"`
}

type ContentLifecycleEvent struct {
	PreviousLinkedKind  string
	PreviousLinkedID    string
	LinkedKind          string
	LinkedID            string
	Module              string
	Action              string
	SchoolID            string
	TargetKind          string
	TargetID            string
	AuthorID            string
	RevisionID          string   // Wiki revision affected by the action, possibly historical.
	AffectedRevisionIDs []string // On suppression, includes the target and revisions whose checks were revoked.
}

// ContentEventObserver observes content publication/moderation transitions inside the write transaction.
type ContentEventObserver interface {
	OnContentLifecycle(ctx context.Context, tx pgx.Tx, ev ContentLifecycleEvent) error
}

type OpenScopeSpec struct {
	Scope             string
	ClientCredentials bool
}

type OpenBearerContext struct {
	AppID           string
	ClientID        string
	SubjectUserID   string
	Scopes          []string
	PairwiseSubject string
}

// OpenDataProvider registers additional read-only OAuth Bearer scopes and routes.
type OpenDataProvider interface {
	OpenScopes() []OpenScopeSpec
	RegisterOpenRoutes(a *API, requireBearer func(ctx context.Context, tx pgx.Tx, authHeader, scope string) (OpenBearerContext, error))
}

type AccountCoreSummary struct {
	UserID              string     `json:"user_id"`
	Username            string     `json:"username"`
	DisplayName         string     `json:"display_name"`
	Status              string     `json:"status"`
	PreferredSchool     string     `json:"preferred_school"`
	CreatedAt           time.Time  `json:"created_at"`
	ClosureEffectiveAt  *time.Time `json:"closure_effective_at,omitempty"`
	ReviewCount         int64      `json:"review_count"`
	ResourceCount       int64      `json:"resource_count"`
	PostCount           int64      `json:"post_count"`
	CommentCount        int64      `json:"comment_count"`
	GroupCount          int64      `json:"group_count"`
	FavoriteCount       int64      `json:"favorite_count"`
	ActiveSessionCount  int64      `json:"active_session_count"`
	OAuthGrantCount     int64      `json:"oauth_grant_count"`
	FeedbackTicketCount int64      `json:"feedback_ticket_count"`
}

// AccountActivityReader reads a cross-domain read-only summary for an account.
type AccountActivityReader interface {
	ReadAccountCoreSummary(ctx context.Context, tx pgx.Tx, userID string) (AccountCoreSummary, error)
}

// --- R1b Public Core SPIs ---

type TeacherHomepageField struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

type TeacherHomepageSection struct {
	Title string `json:"title"`
	HTML  string `json:"html"`
}

type TeacherHomepageScrapedImage struct {
	bodyStamp   [32]byte
	Filename    string
	ContentType string
	Width       int
	Height      int
	Data        []byte
}

type TeacherHomepageScrapedMedia struct {
	Kind         string
	Field        string
	SectionTitle string
	Title        string
	LinkURL      string
	Image        *TeacherHomepageScrapedImage
}

type TeacherHomepageScrapedProfile struct {
	SourceKey           string
	SourceURL           string
	Name                string
	Unit                string
	Position            string
	Education           string
	Degree              string
	Discipline          string
	BiographyHTML       string
	ResearchHTML        string
	Email               string
	Phone               string
	OfficeLocation      string
	HireDate            string
	Supervisors         []string
	ExtraFields         []TeacherHomepageField
	Sections            []TeacherHomepageSection
	Photo               *TeacherHomepageScrapedImage
	BodyMedia           []TeacherHomepageScrapedMedia
	AutoTeacherID       string
	MatchReason         string
	CandidateTeacherIDs []string
	CandidateCount      int32
	SourceDigest        string
}

type TeacherHomepageScrapeRequest struct {
	RunID          string
	SchoolID       string
	SchoolSlug     string
	SiteID         string
	SiteCode       string
	BaseURL        string
	AdapterKey     string
	Mode           string
	AllowedDomains []string
	ExcludedPhotos []string
}

type TeacherHomepageScrapeResult struct {
	Profiles      []TeacherHomepageScrapedProfile
	Complete      bool
	RequestsCount int64
}

// TeacherHomepageScraperHook scrapes official faculty pages for registered adapter keys.
type TeacherHomepageScraperHook interface {
	AdapterKeys() []string
	ScrapeTeacherHomepageSite(ctx context.Context, req TeacherHomepageScrapeRequest) (TeacherHomepageScrapeResult, error)
}

type TeacherHomepageSnapshotInput struct {
	SchoolID string
	SiteID   string
	Result   TeacherHomepageScrapeResult
}

type TeacherHomepageSnapshotStats struct {
	SitesFetched   int32
	MatchedCount   int32
	UnmatchedCount int32
}

type SyncedEnrollmentItem struct {
	ExternalRef string
	TermID      string
	CourseID    string
	ClassID     string
	TeacherIDs  []string
}

type EnrollmentSyncResult struct {
	Authorized     bool
	Complete       bool
	SourceID       string
	SourceRevision int64
	FetchedAt      time.Time
	Items          []SyncedEnrollmentItem
	// VerifyInTx fences a previously fetched result against concurrent revocation.
	// The provider must keep the verified generation locked through commit.
	VerifyInTx func(context.Context, pgx.Tx) error `json:"-"`
}

// AcademicEnrollmentSyncer fetches authoritative course enrollments for a user. Single instance only.
type AcademicEnrollmentSyncer interface {
	SyncUserEnrollments(ctx context.Context, userID, schoolID, termID string) (EnrollmentSyncResult, error)
}

type SyncUserEnrollmentsStats struct {
	Superseded  bool
	Upserted    int
	Deactivated int
}

// --- R5a Storage Multi-Replica SPI ---

// ReplicaNode describes a schedulable node snapshot in an external managed replica pool.
type ReplicaNode struct {
	NodeID         string
	DriverKind     string
	AvailableBytes int64
	Priority       int
	Draining       bool
	ReadOnly       bool
}

type ReplicaPutResult struct {
	RemoteKey      string
	RemoteRevision string
}

// StorageReplicaProvider attaches an external managed multi-replica storage pool
// to the public core storage layer (single instance only; duplicates fail startup).
// Public core guarantees that objects written through this SPI are 100% restricted
// SHCE v1 1 MiB AES-256-GCM ciphertext streams.
type StorageReplicaProvider interface {
	ListWritableNodes(ctx context.Context, minFreeBytes int64, excludeNodes []string) ([]ReplicaNode, error)
	IsNodeDraining(ctx context.Context, nodeID string) (bool, error)
	PutReplica(ctx context.Context, nodeID, objectKey string, src io.ReadSeeker, size int64) (ReplicaPutResult, error)
	OpenReplica(ctx context.Context, nodeID, remoteKey string) (io.ReadCloser, error)
	OpenReplicaRange(ctx context.Context, nodeID, remoteKey string, offset, length int64) (io.ReadCloser, error)
	StatReplica(ctx context.Context, nodeID, remoteKey string) (int64, error)
	DeleteReplica(ctx context.Context, nodeID, remoteKey string) error
}

type StorageNodeStats struct {
	ActiveReplicas   int64
	DrainingReplicas int64
	CorruptReplicas  int64
	ActiveBytes      int64
}

type StoragePoolSummary struct {
	HealthyManagedReplicas  int64
	CorruptManagedReplicas  int64
	DrainingManagedReplicas int64
	TotalRestrictedBlobs    int64
}

// ProviderRoute returns only the selected zero-based upstream rank. Endpoints
// and credentials stay inside the identity transport.
func (a *API) ProviderRoute() int {
	if a.providerRoute == nil {
		return 0
	}
	return a.providerRoute()
}
func (a *API) RegisterProviderRoute(read func() int) { a.providerRoute = read }
