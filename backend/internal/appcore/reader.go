package appcore

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	builtinCommunityChannels = map[string]map[string]bool{
		"square":     {"course": true, "resource": true, "campus": true, "market": true, "team": true},
		"mutual_aid": {"errand": true, "agency": true},
	}
	builtinCommunityLinkKinds = map[string]bool{
		"course": true, "teacher": true, "resource": true,
	}
	builtinOpenScopes = []string{"profile:read", "catalog:read", "groups:read", "public_reviews:read", "offline_access"}
	extIdentPattern   = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)
	openScopePattern  = regexp.MustCompile(`^[a-z][a-z0-9_:-]{2,63}$`)
	adapterKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_.-]{1,63}$`)
)

func (a *API) RegisterEligibilityHook(h EligibilityHook) {
	if h != nil {
		a.eligibilityHooks = append(a.eligibilityHooks, h)
	}
}

func (a *API) RegisterEntitlementHook(h EntitlementHook) error {
	if h == nil {
		return nil
	}
	if a.entitlementHook != nil {
		return errors.New("duplicate EntitlementHook registration")
	}
	a.entitlementHook = h
	return nil
}

func (a *API) RegisterVerifiedTeacherHook(h VerifiedTeacherHook) error {
	if h == nil {
		return nil
	}
	if a.verifiedTeacherHook != nil {
		return errors.New("duplicate VerifiedTeacherHook registration")
	}
	a.verifiedTeacherHook = h
	return nil
}

func (a *API) RegisterCommunityExtension(h CommunityExtensionHook) error {
	if h == nil {
		return nil
	}
	specs := h.Channels()
	channels := make(map[string]CommunityChannelSpec, len(specs))
	kinds := make(map[string]bool)
	for _, spec := range specs {
		if spec.Zone != "square" && spec.Zone != "mutual_aid" {
			return fmt.Errorf("invalid community extension zone %q", spec.Zone)
		}
		if !extIdentPattern.MatchString(spec.Channel) {
			return fmt.Errorf("invalid community extension channel %q", spec.Channel)
		}
		if builtinCommunityChannels[spec.Zone][spec.Channel] {
			return fmt.Errorf("community extension channel %s/%s collides with built-in channel", spec.Zone, spec.Channel)
		}
		key := spec.Zone + "\x00" + spec.Channel
		if _, dup := a.communityChannels[key]; dup {
			return fmt.Errorf("duplicate community extension channel %s/%s", spec.Zone, spec.Channel)
		}
		if _, dup := channels[key]; dup {
			return fmt.Errorf("duplicate community extension channel %s/%s", spec.Zone, spec.Channel)
		}
		channels[key] = spec
		for _, kind := range spec.LinkedKinds {
			if !extIdentPattern.MatchString(kind) {
				return fmt.Errorf("invalid community extension linked_kind %q", kind)
			}
			if builtinCommunityLinkKinds[kind] {
				return fmt.Errorf("community extension linked_kind %q collides with built-in kind", kind)
			}
			if _, dup := a.communityLinkKinds[kind]; dup {
				return fmt.Errorf("duplicate community extension linked_kind %q", kind)
			}
			kinds[kind] = true
		}
	}
	for key, spec := range channels {
		a.communityChannels[key] = spec
	}
	for kind := range kinds {
		a.communityLinkKinds[kind] = h
	}
	a.communityExtensions = append(a.communityExtensions, h)
	return nil
}

func (a *API) RegisterFeedbackMailHook(h FeedbackMailHook) error {
	if h == nil {
		return nil
	}
	if a.feedbackMailHook != nil {
		return errors.New("duplicate FeedbackMailHook registration")
	}
	a.feedbackMailHook = h
	return nil
}

func (a *API) RegisterFeedbackIngester(fn func(context.Context, *API, FeedbackEmailInbound) (string, bool, error)) {
	a.feedbackIngester = fn
}

func (a *API) RegisterOverviewProvider(p OverviewProvider) {
	if p != nil {
		a.overviewProviders = append(a.overviewProviders, p)
	}
}

func (a *API) RegisterContentEventObserver(o ContentEventObserver) {
	if o != nil {
		a.contentObservers = append(a.contentObservers, o)
	}
}

func BuiltinOpenScopes() []string { return slices.Clone(builtinOpenScopes) }

func (a *API) RegisterOpenDataProvider(p OpenDataProvider) error {
	if p == nil {
		return nil
	}
	for _, spec := range p.OpenScopes() {
		if !openScopePattern.MatchString(spec.Scope) {
			return fmt.Errorf("invalid open data scope %q", spec.Scope)
		}
		if slices.Contains(builtinOpenScopes, spec.Scope) {
			return fmt.Errorf("open data scope %q collides with built-in scope", spec.Scope)
		}
		if _, dup := a.openDataScopes[spec.Scope]; dup {
			return fmt.Errorf("duplicate open data scope %q", spec.Scope)
		}
		a.openDataScopes[spec.Scope] = spec
	}
	a.openDataProviders = append(a.openDataProviders, p)
	return nil
}

func (a *API) RegisterTeacherHomepageScraper(h TeacherHomepageScraperHook) error {
	if h == nil {
		return nil
	}
	keys := h.AdapterKeys()
	if len(keys) == 0 {
		return errors.New("teacher homepage scraper must declare at least one adapter key")
	}
	for _, raw := range keys {
		key := strings.TrimSpace(raw)
		if !adapterKeyPattern.MatchString(key) {
			return fmt.Errorf("invalid teacher homepage adapter key %q", raw)
		}
		if _, dup := a.teacherHomepageScrapers[key]; dup {
			return fmt.Errorf("duplicate teacher homepage adapter key %q", key)
		}
		a.teacherHomepageScrapers[key] = h
	}
	return nil
}

func RegisterProfileAvatarStore(a *API, store func(context.Context, *API, string, string, []byte) (string, error)) {
	a.profileAvatarStore = store
}

func StoreProfileAvatar(ctx context.Context, a *API, userID, filename string, data []byte) (string, error) {
	if a.Pool() == nil || a.profileAvatarStore == nil {
		return "", errors.New("media domain unavailable")
	}
	return a.profileAvatarStore(ctx, a, userID, filename, data)
}

func (a *API) RegisterTeacherHomepageSnapshotUpserter(fn func(context.Context, *API, TeacherHomepageSnapshotInput) (TeacherHomepageSnapshotStats, error)) {
	a.teacherHomepageSnapshotUpserter = fn
}

func (a *API) TeacherHomepageScraper(adapterKey string) TeacherHomepageScraperHook {
	if a == nil || adapterKey == "" {
		return nil
	}
	return a.teacherHomepageScrapers[adapterKey]
}

func (a *API) TeacherHomepageAdapterKeys() []string {
	if a == nil || len(a.teacherHomepageScrapers) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(a.teacherHomepageScrapers))
	for k := range a.teacherHomepageScrapers {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func UpsertTeacherHomepageSnapshot(ctx context.Context, a *API, in TeacherHomepageSnapshotInput) (TeacherHomepageSnapshotStats, error) {
	if a == nil || a.teacherHomepageSnapshotUpserter == nil {
		return TeacherHomepageSnapshotStats{}, errors.New("catalog teacher homepage domain not registered")
	}
	return a.teacherHomepageSnapshotUpserter(ctx, a, in)
}

func (a *API) RegisterAcademicEnrollmentSyncer(s AcademicEnrollmentSyncer) error {
	if s == nil {
		return nil
	}
	if a.enrollmentSyncer != nil {
		return errors.New("duplicate AcademicEnrollmentSyncer registration")
	}
	a.enrollmentSyncer = s
	return nil
}

func (a *API) AcademicEnrollmentSyncer() AcademicEnrollmentSyncer {
	if a == nil {
		return nil
	}
	return a.enrollmentSyncer
}

// FetchAcademicEnrollments invokes the registered syncer outside a DB transaction with a 5s timeout.
func (a *API) FetchAcademicEnrollments(ctx context.Context, userID, schoolID, termID string) (EnrollmentSyncResult, bool, error) {
	if a == nil || a.enrollmentSyncer == nil || userID == "" || schoolID == "" {
		return EnrollmentSyncResult{}, false, nil
	}
	syncCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	res, err := a.enrollmentSyncer.SyncUserEnrollments(syncCtx, userID, schoolID, termID)
	return res, true, err
}

// SyncUserEnrollments idempotently persists synced enrollments inside a caller-managed transaction
// (lock order: LockUserInTx -> LockSchoolShare -> user_enrollments). Never mutates manual rows.
func SyncUserEnrollments(ctx context.Context, tx pgx.Tx, userID, schoolID string, res EnrollmentSyncResult) (SyncUserEnrollmentsStats, error) {
	var stats SyncUserEnrollmentsStats
	if !res.Authorized {
		return stats, nil
	}
	sourceID := strings.TrimSpace(res.SourceID)
	if userID == "" || schoolID == "" || sourceID == "" || len(sourceID) > 128 || res.SourceRevision < 1 || res.FetchedAt.IsZero() {
		return stats, Invalid()
	}
	if res.VerifyInTx != nil {
		if err := res.VerifyInTx(ctx, tx); err != nil {
			return stats, err
		}
	}
	q := sqlc.New(tx)
	snapshotRev, err := q.LockEnrollmentSnapshot(ctx, sqlc.LockEnrollmentSnapshotParams{Uid: userID, SchoolID: schoolID, SourceID: sourceID})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return stats, err
	}
	if res.SourceRevision < snapshotRev {
		stats.Superseded = true
		return stats, nil
	}
	rows, err := q.LockUserSyncedEnrollments(ctx, sqlc.LockUserSyncedEnrollmentsParams{
		Uid:      userID,
		SchoolID: schoolID,
		SourceID: sourceID,
	})
	if err != nil {
		return stats, err
	}
	if res.Complete {
		for _, row := range rows {
			if row.SourceRevision > res.SourceRevision {
				stats.Superseded = true
				return stats, nil
			}
		}
	}
	fetchedAt := pgtype.Timestamptz{Time: res.FetchedAt.UTC(), Valid: true}
	keepRefs := make([]string, 0, len(res.Items))
	for _, item := range res.Items {
		ref := strings.TrimSpace(item.ExternalRef)
		if ref == "" || len(ref) > 160 || item.TermID == "" || item.CourseID == "" || len(item.TeacherIDs) > 50 {
			return stats, Invalid()
		}
		teachers := make([]string, 0, len(item.TeacherIDs))
		for _, tid := range item.TeacherIDs {
			tid = strings.TrimSpace(tid)
			if tid != "" && !slices.Contains(teachers, tid) {
				teachers = append(teachers, tid)
			}
		}
		_, err := q.UpsertSyncedEnrollment(ctx, sqlc.UpsertSyncedEnrollmentParams{
			Uid:            userID,
			SchoolID:       schoolID,
			TermID:         item.TermID,
			CourseID:       item.CourseID,
			ClassID:        strings.TrimSpace(item.ClassID),
			TeacherIds:     teachers,
			SourceID:       sourceID,
			ExternalRef:    ref,
			SourceRevision: res.SourceRevision,
			FetchedAt:      fetchedAt,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			stats.Superseded = true
			keepRefs = append(keepRefs, ref)
			continue
		}
		if err != nil {
			return stats, err
		}
		stats.Upserted++
		keepRefs = append(keepRefs, ref)
	}
	if res.Complete {
		n, err := q.DeactivateMissingSyncedEnrollments(ctx, sqlc.DeactivateMissingSyncedEnrollmentsParams{
			Uid:            userID,
			SchoolID:       schoolID,
			SourceID:       sourceID,
			SourceRevision: res.SourceRevision,
			FetchedAt:      fetchedAt,
			KeepRefs:       keepRefs,
		})
		if err != nil {
			return stats, err
		}
		if err := q.AdvanceEnrollmentSnapshot(ctx, sqlc.AdvanceEnrollmentSnapshotParams{
			Uid: userID, SchoolID: schoolID, SourceID: sourceID, SourceRevision: res.SourceRevision,
		}); err != nil {
			return stats, err
		}
		stats.Deactivated = int(n)
	}
	return stats, nil
}

// EvaluateEligibility checks all registered EligibilityHooks without returning an HTTP error.
func (a *API) EvaluateEligibility(ctx context.Context, in EligibilityInput) (EligibilityDecision, error) {
	if a == nil || len(a.eligibilityHooks) == 0 {
		return EligibilityDecision{Allowed: true}, nil
	}
	var missing []string
	allowed := true
	for _, hook := range a.eligibilityHooks {
		dec, err := hook.CheckEligibility(ctx, in)
		if err != nil {
			return EligibilityDecision{}, err
		}
		if !dec.Allowed {
			allowed = false
			for _, cond := range dec.MissingConditions {
				cond = strings.TrimSpace(cond)
				if cond != "" && !slices.Contains(missing, cond) {
					missing = append(missing, cond)
				}
			}
		}
	}
	if allowed {
		return EligibilityDecision{Allowed: true}, nil
	}
	return EligibilityDecision{Allowed: false, MissingConditions: missing}, nil
}

// CheckEligibility returns a 403 eligibility_required Problem (with X-Eligibility-Missing) when denied.
func (a *API) CheckEligibility(ctx context.Context, in EligibilityInput) *Problem {
	dec, err := a.EvaluateEligibility(ctx, in)
	if err != nil {
		return TransientError(ctx, "eligibility", err)
	}
	if dec.Allowed {
		return nil
	}
	prob := NewError(403, "eligibility_required", "Eligibility requirements not met")
	if len(dec.MissingConditions) > 0 {
		prob.Headers.Set("X-Eligibility-Missing", strings.Join(dec.MissingConditions, ","))
	}
	return prob
}

// CheckEntitlement returns a 403 entitlement_required Problem (with X-Entitlement-Feature) when denied.
func (a *API) CheckEntitlement(ctx context.Context, in EntitlementInput) *Problem {
	if a == nil || a.entitlementHook == nil {
		return nil
	}
	dec, err := a.entitlementHook.CheckEntitlement(ctx, in)
	if err != nil {
		return TransientError(ctx, "entitlement", err)
	}
	if dec.Allowed {
		return nil
	}
	prob := NewError(403, "entitlement_required", "Entitlement required")
	if dec.RequiredFeature != "" {
		prob.Headers.Set("X-Entitlement-Feature", dec.RequiredFeature)
	}
	return prob
}

func (a *API) DescribeEntitlements(ctx context.Context, p Principal, school string, resourceIDs []string) (map[string]EntitlementStatus, error) {
	if a == nil || a.entitlementHook == nil || len(resourceIDs) == 0 {
		return map[string]EntitlementStatus{}, nil
	}
	return a.entitlementHook.DescribeEntitlements(ctx, p, school, resourceIDs)
}

func (a *API) VerifiedTeacher(ctx context.Context, tx pgx.Tx, userID, schoolID string) (VerifiedTeacherInfo, error) {
	if a == nil || a.verifiedTeacherHook == nil {
		return VerifiedTeacherInfo{Verified: false}, nil
	}
	return a.verifiedTeacherHook.VerifiedTeacher(ctx, tx, userID, schoolID)
}

func (a *API) CommunityChannels() []CommunityChannelSpec {
	out := make([]CommunityChannelSpec, 0, len(a.communityChannels))
	for _, spec := range a.communityChannels {
		out = append(out, spec)
	}
	slices.SortFunc(out, func(x, y CommunityChannelSpec) int {
		if x.Zone != y.Zone {
			return strings.Compare(x.Zone, y.Zone)
		}
		return strings.Compare(x.Channel, y.Channel)
	})
	return out
}

func (a *API) ValidateCommunityChannel(zone, channel string) bool {
	if builtinCommunityChannels[zone][channel] {
		return true
	}
	if a == nil {
		return false
	}
	_, ok := a.communityChannels[zone+"\x00"+channel]
	return ok
}

func (a *API) CommunityExtensionForKind(kind string) CommunityExtensionHook {
	if a == nil {
		return nil
	}
	return a.communityLinkKinds[kind]
}

func (a *API) CommunityExtensions() []CommunityExtensionHook {
	if a == nil {
		return nil
	}
	return slices.Clone(a.communityExtensions)
}

// ClosingCommunityLinks captures visible links after the caller has locked
// the author's posts and before withdrawal. Order by linked target so content
// observers can refresh shared targets in a stable order.
func ClosingCommunityLinks(ctx context.Context, tx pgx.Tx, uid string) ([]ContentLifecycleEvent, error) {
	rows, err := sqlc.New(tx).ClosingCommunityLinks(ctx, uid)
	if err != nil {
		return nil, err
	}
	events := make([]ContentLifecycleEvent, 0, len(rows))
	for _, row := range rows {
		events = append(events, ContentLifecycleEvent{
			Module: "community", Action: "withdrawn", TargetKind: "community_post", AuthorID: uid,
			TargetID: row.ID, SchoolID: row.SchoolID, PreviousLinkedKind: row.LinkedKind, PreviousLinkedID: row.LinkedID,
		})
	}
	return events, nil
}

// SyncCommunityExtLinkAvailability updates linked_ext_available for posts pointing to an extension entity.
func SyncCommunityExtLinkAvailability(ctx context.Context, tx pgx.Tx, linkedKind, linkedID string, available bool) error {
	if !extIdentPattern.MatchString(linkedKind) || builtinCommunityLinkKinds[linkedKind] || linkedID == "" {
		return Invalid()
	}
	// Lock content before tasks, matching batch moderation. Do not revive
	// tasks which were already stale before the link changed.
	_, err := sqlc.New(tx).SyncCommunityExtLinkAvailability(ctx, sqlc.SyncCommunityExtLinkAvailabilityParams{
		Kind: linkedKind, TargetID: linkedID, Available: available,
	})
	return err
}

func (a *API) HasFeedbackMailHook() bool {
	return a != nil && a.feedbackMailHook != nil
}

// FeedbackMailPersistsDeliveryState identifies transports that atomically
// record the delivery state together with their own transmission log.
func (a *API) FeedbackMailPersistsDeliveryState() bool {
	h, ok := a.feedbackMailHook.(interface{ PersistsDeliveryState() bool })
	return ok && h.PersistsDeliveryState()
}

func (a *API) SendFeedbackMail(ctx context.Context, msg FeedbackMailOutbound) (string, error) {
	if a == nil || a.feedbackMailHook == nil {
		return "", ServerError(ctx, 503, "feedbackMail", errors.New("feedback mail transport not configured"))
	}
	return a.feedbackMailHook.SendReply(ctx, msg)
}

func IngestFeedbackEmail(ctx context.Context, a *API, in FeedbackEmailInbound) (string, bool, error) {
	if a == nil || a.feedbackIngester == nil {
		return "", false, errors.New("feedback domain not registered")
	}
	return a.feedbackIngester(ctx, a, in)
}

func (a *API) OverviewProviders() []OverviewProvider {
	if a == nil {
		return nil
	}
	return slices.Clone(a.overviewProviders)
}

func (a *API) NotifyContentLifecycle(ctx context.Context, tx pgx.Tx, ev ContentLifecycleEvent) error {
	if a == nil || len(a.contentObservers) == 0 {
		return nil
	}
	for _, obs := range a.contentObservers {
		if err := obs.OnContentLifecycle(ctx, tx, ev); err != nil {
			return err
		}
	}
	return nil
}

func (a *API) OpenDataProviders() []OpenDataProvider {
	if a == nil {
		return nil
	}
	return slices.Clone(a.openDataProviders)
}

func (a *API) OpenDataScopes() []OpenScopeSpec {
	if a == nil {
		return nil
	}
	out := make([]OpenScopeSpec, 0, len(a.openDataScopes))
	for _, spec := range a.openDataScopes {
		out = append(out, spec)
	}
	slices.SortFunc(out, func(x, y OpenScopeSpec) int {
		return strings.Compare(x.Scope, y.Scope)
	})
	return out
}

// ReadAccountCoreSummary returns a cross-domain read-only summary for the specified user.
func ReadAccountCoreSummary(ctx context.Context, tx pgx.Tx, userID string) (AccountCoreSummary, error) {
	row, err := sqlc.New(tx).ReadAccountCoreSummary(ctx, userID)
	if err != nil {
		return AccountCoreSummary{}, ResourceError(err)
	}
	out := AccountCoreSummary{
		UserID:              row.UserID,
		Username:            row.Username,
		DisplayName:         row.DisplayName,
		Status:              row.Status,
		PreferredSchool:     row.PreferredSchool,
		CreatedAt:           row.CreatedAt.Time,
		ReviewCount:         row.ReviewCount,
		ResourceCount:       row.ResourceCount,
		PostCount:           row.PostCount,
		CommentCount:        row.CommentCount,
		GroupCount:          row.GroupCount,
		FavoriteCount:       row.FavoriteCount,
		ActiveSessionCount:  row.ActiveSessionCount,
		OAuthGrantCount:     row.OauthGrantCount,
		FeedbackTicketCount: row.FeedbackTicketCount,
	}
	if row.ClosureEffectiveAt.Valid {
		t := row.ClosureEffectiveAt.Time
		out.ClosureEffectiveAt = &t
	}
	return out, nil
}

// CheckReadingRequired enforces mandatory reading confirmation for a help/legal document (e.g. "review-faq").
// When no published version exists for slug, or requires_reading is false, access is allowed.
func CheckReadingRequired(ctx context.Context, q *sqlc.Queries, uid, slug string) *Problem {
	doc, err := ResolveLegalDocument(ctx, q, uid, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return TransientError(ctx, "readingCheck", err)
	}
	if !doc.RequiresReading || doc.Version == "" || doc.Confirmed {
		return nil
	}
	prob := NewError(403, "reading_required", "Mandatory reading confirmation required")
	prob.Headers.Set("X-Reading-Slug", slug)
	return prob
}

func (a *API) RegisterStorageReplicaProvider(p StorageReplicaProvider) error {
	if p == nil {
		return nil
	}
	if a.storageReplicaProvider != nil {
		return errors.New("duplicate StorageReplicaProvider registration")
	}
	a.storageReplicaProvider = p
	return nil
}

func (a *API) StorageReplicaProvider() StorageReplicaProvider {
	if a == nil {
		return nil
	}
	return a.storageReplicaProvider
}

func (a *API) RegisterStorageNodeDrainer(fn func(context.Context, *API, string) error) {
	a.storageNodeDrainer = fn
}

// StorageNodeReplicaStats reports remaining active, draining, and corrupt managed
// replicas on nodeID inside a caller-managed transaction.
func StorageNodeReplicaStats(ctx context.Context, tx pgx.Tx, nodeID string) (StorageNodeStats, error) {
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" || len(nodeID) > 128 {
		return StorageNodeStats{}, Invalid()
	}
	row, err := sqlc.New(tx).StorageNodeReplicaStats(ctx, nodeID)
	if err != nil {
		return StorageNodeStats{}, err
	}
	return StorageNodeStats{
		ActiveReplicas:   row.ActiveReplicas,
		DrainingReplicas: row.DrainingReplicas,
		CorruptReplicas:  row.CorruptReplicas,
		ActiveBytes:      row.ActiveBytes,
	}, nil
}

// TriggerStorageNodeDrain marks all non-deleted managed replicas on nodeID as
// draining and idempotently enqueues a River storage_drain_node job.
func TriggerStorageNodeDrain(ctx context.Context, a *API, nodeID string) error {
	nodeID = strings.TrimSpace(nodeID)
	if nodeID == "" || len(nodeID) > 128 {
		return Invalid()
	}
	if a == nil || a.storageNodeDrainer == nil {
		return errors.New("storage domain not registered")
	}
	return a.storageNodeDrainer(ctx, a, nodeID)
}

// ReadStoragePoolSummary returns global read-only health counts for managed
// replicas and restricted blobs inside a caller-managed transaction.
func ReadStoragePoolSummary(ctx context.Context, tx pgx.Tx) (StoragePoolSummary, error) {
	row, err := sqlc.New(tx).ReadStoragePoolSummary(ctx)
	if err != nil {
		return StoragePoolSummary{}, err
	}
	return StoragePoolSummary{
		HealthyManagedReplicas:  row.HealthyManagedReplicas,
		CorruptManagedReplicas:  row.CorruptManagedReplicas,
		DrainingManagedReplicas: row.DrainingManagedReplicas,
		TotalRestrictedBlobs:    row.TotalRestrictedBlobs,
	}, nil
}

// RegisterReviewMark supplies a viewer-bound presentation hint for a school.
func (a *API) RegisterReviewMark(fn func(context.Context, string, string) (string, error)) {
	if a.reviewMark != nil || fn == nil {
		panic("invalid review mark registration")
	}
	a.reviewMark = fn
}
func (a *API) ReviewMark(ctx context.Context, school string) (string, error) {
	if a.reviewMark == nil {
		return "", nil
	}
	return a.reviewMark(ctx, school, Current(ctx).ID)
}
