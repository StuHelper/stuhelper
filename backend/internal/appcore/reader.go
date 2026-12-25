package appcore

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/jackc/pgx/v5"
)

var (
	builtinCommunityChannels = map[string]map[string]bool{
		"square":     {"course": true, "resource": true, "campus": true, "market": true, "team": true},
		"mutual_aid": {"errand": true, "agency": true},
	}
	builtinCommunityLinkKinds = map[string]bool{
		"course": true, "teacher": true, "resource": true,
	}
	builtinOpenScopes = map[string]bool{
		"profile:read":        true,
		"catalog:read":        true,
		"groups:read":         true,
		"public_reviews:read": true,
		"offline_access":      true,
	}
	extIdentPattern  = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)
	openScopePattern = regexp.MustCompile(`^[a-z][a-z0-9_:-]{2,63}$`)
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
		a.communityChannels[key] = spec
		for _, kind := range spec.LinkedKinds {
			if !extIdentPattern.MatchString(kind) {
				return fmt.Errorf("invalid community extension linked_kind %q", kind)
			}
			if builtinCommunityLinkKinds[kind] {
				return fmt.Errorf("community extension linked_kind %q collides with built-in kind", kind)
			}
			if existing, dup := a.communityLinkKinds[kind]; dup && existing != h {
				return fmt.Errorf("duplicate community extension linked_kind %q", kind)
			}
			a.communityLinkKinds[kind] = h
		}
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

func (a *API) RegisterOpenDataProvider(p OpenDataProvider) error {
	if p == nil {
		return nil
	}
	for _, spec := range p.OpenScopes() {
		if !openScopePattern.MatchString(spec.Scope) {
			return fmt.Errorf("invalid open data scope %q", spec.Scope)
		}
		if builtinOpenScopes[spec.Scope] {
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

// SyncCommunityExtLinkAvailability updates linked_ext_available for posts pointing to an extension entity.
func SyncCommunityExtLinkAvailability(ctx context.Context, tx pgx.Tx, linkedKind, linkedID string, available bool) error {
	if !extIdentPattern.MatchString(linkedKind) || builtinCommunityLinkKinds[linkedKind] || linkedID == "" {
		return Invalid()
	}
	_, err := sqlc.New(tx).SyncCommunityExtLinkAvailability(ctx, sqlc.SyncCommunityExtLinkAvailabilityParams{
		Kind:      linkedKind,
		TargetID:  linkedID,
		Available: available,
	})
	return err
}

func (a *API) HasFeedbackMailHook() bool {
	return a != nil && a.feedbackMailHook != nil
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
	doc, err := q.GetLegalDocument(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !doc.RequiresReading) {
		return nil
	}
	if err != nil {
		return TransientError(ctx, "readingCheck", err)
	}
	latest, err := q.GetLatestPublishedLegalVersion(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return TransientError(ctx, "readingCheck", err)
	}
	confirmed, err := q.CheckReadingConfirmed(ctx, sqlc.CheckReadingConfirmedParams{
		Uid:           uid,
		Slug:          slug,
		LatestVersion: latest.Version,
		RequireReread: latest.RequireReread,
	})
	if err != nil {
		return TransientError(ctx, "readingCheck", err)
	}
	if confirmed {
		return nil
	}
	prob := NewError(403, "reading_required", "Mandatory reading confirmation required")
	prob.Headers.Set("X-Reading-Slug", slug)
	return prob
}
