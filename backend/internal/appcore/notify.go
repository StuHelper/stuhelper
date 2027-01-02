package appcore

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
)

// ActorID is used only for self-suppression. In particular it must not survive
// serialization to River, even when the interaction is anonymous.
type NotificationEvent struct {
	OwnerID      string             `json:"owner_id"`
	ActorID      string             `json:"-"`
	Box          string             `json:"box"`
	Kind         string             `json:"kind"`
	SourceModule string             `json:"source_module"`
	TargetKind   string             `json:"target_kind"`
	TargetID     string             `json:"target_id,omitempty"`
	TitleKey     string             `json:"title_key"`
	ReasonCode   string             `json:"reason_code,omitempty"`
	Params       NotificationParams `json:"params"`
	DedupKey     string             `json:"dedup_key,omitempty"`
}

type NotificationParams struct {
	RoleCode string `json:"role_code,omitempty"`
	School   string `json:"school,omitempty"`
	Module   string `json:"module,omitempty"`
}

type NotificationJobArgs struct{ NotificationEvent }

func (NotificationJobArgs) Kind() string { return "deliver_notification" }

type NotificationTitle string
type classification struct{ box, kind string }

var (
	notificationRegistryMu          sync.RWMutex
	schoolScopedNotificationTargets = make(map[string]struct{})
	notificationTitles              = map[string]classification{
		"wiki.submission_approved":          {"review", "business"},
		"wiki.submission_rejected":          {"review", "business"},
		"wiki.submission_superseded":        {"review", "business"},
		"wiki.revision_reverted":            {"review", "business"},
		"wiki.patrol_pending":               {"review", "business"},
		"wiki.report_resolved":              {"review", "business"},
		"interaction.reply":                 {"interaction", "interaction"},
		"interaction.like":                  {"interaction", "interaction"},
		"content.approved":                  {"review", "business"},
		"review.withdraw_approved":          {"review", "business"},
		"review.withdraw_rejected":          {"review", "business"},
		"review.delete_rejected":            {"review", "business"},
		"content.rejected":                  {"review", "business"},
		"content.hidden":                    {"review", "business"},
		"content.removed":                   {"review", "business"},
		"content.restored":                  {"review", "business"},
		"content.draft_expiring":            {"review", "business"},
		"group_membership.grace_expiring":   {"verification", "account"},
		"report.content_reviewed":           {"review", "business"},
		"resource_removal.approved":         {"review", "business"},
		"resource_removal.rejected":         {"review", "business"},
		"system.notice":                     {"system", "business"},
		"system.security":                   {"system", "security"},
		"report.resolved":                   {"review", "business"},
		"appeal.approved":                   {"review", "business"},
		"appeal.rejected":                   {"review", "business"},
		"profile.avatar_approved":           {"review", "business"},
		"profile.avatar_rejected":           {"review", "business"},
		"profile.nickname_approved":         {"review", "business"},
		"profile.nickname_rejected":         {"review", "business"},
		"feedback.replied":                  {"system", "business"},
		"system.account":                    {"system", "account"},
		"system.role_granted":               {"system", "security"},
		"system.role_revoked":               {"system", "security"},
		"account.closure_requested":         {"system", "account"},
		"account.closure_cancelled":         {"system", "account"},
		"groups.archived":                   {"system", "business"},
		"groups.join_request":               {"interaction", "business"},
		"groups.join_approved":              {"system", "business"},
		"groups.join_rejected":              {"system", "business"},
		"groups.role_changed":               {"system", "business"},
		"groups.announcement":               {"interaction", "business"},
		"open_platform.app_approved":        {"system", "business"},
		"open_platform.app_suspended":       {"system", "security"},
		"open_platform.app_restored":        {"system", "business"},
		"open_platform.app_revoked":         {"system", "security"},
		"teacher_homepage.request_approved": {"review", "business"},
		"teacher_homepage.request_rejected": {"review", "business"},
	}
	notificationTitlePattern  = regexp.MustCompile(`^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)
	notificationTargetPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,63}$`)
)

// RegisterNotificationTitle registers an extension notification title key with its box and kind.
// Rejects duplicates and invalid box/kind classifications.
func RegisterNotificationTitle(key, box, kind string) error {
	if !notificationTitlePattern.MatchString(key) {
		return fmt.Errorf("invalid notification title key %q", key)
	}
	switch box {
	case "interaction", "review", "verification", "system":
	default:
		return fmt.Errorf("invalid notification box %q", box)
	}
	switch kind {
	case "interaction", "business", "security", "account":
	default:
		return fmt.Errorf("invalid notification kind %q", kind)
	}
	notificationRegistryMu.Lock()
	defer notificationRegistryMu.Unlock()
	if _, exists := notificationTitles[key]; exists {
		return fmt.Errorf("duplicate notification title key %q", key)
	}
	notificationTitles[key] = classification{box: box, kind: kind}
	return nil
}

// RegisterSchoolScopedNotificationTarget allows an extension target to carry
// the school slug resolved from its server-side object. Register once at startup.
func RegisterSchoolScopedNotificationTarget(targetKind string) error {
	if !notificationTargetPattern.MatchString(targetKind) {
		return fmt.Errorf("invalid school-scoped notification target %q", targetKind)
	}
	notificationRegistryMu.Lock()
	defer notificationRegistryMu.Unlock()
	if _, exists := schoolScopedNotificationTargets[targetKind]; exists {
		return fmt.Errorf("duplicate school-scoped notification target %q", targetKind)
	}
	schoolScopedNotificationTargets[targetKind] = struct{}{}
	return nil
}

func NotificationTitleKeys() []string {
	notificationRegistryMu.RLock()
	defer notificationRegistryMu.RUnlock()
	return slices.Sorted(maps.Keys(notificationTitles))
}

func (NotificationTitle) Schema(huma.Registry) *huma.Schema {
	s := &huma.Schema{Type: "string"}
	for _, key := range NotificationTitleKeys() {
		s.Enum = append(s.Enum, key)
	}
	return s
}

// Bindings accept free-form scope dimensions. Only forward code-shaped values.
var notificationCode = regexp.MustCompile(`^(\*|[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,99})$`)

func scopeCode(value string) string {
	if notificationCode.MatchString(value) {
		return value
	}
	return ""
}

// Normalize applies the same closed catalog on both sides of the queue.
func (ev *NotificationEvent) Normalize() error {
	notificationRegistryMu.RLock()
	c, ok := notificationTitles[ev.TitleKey]
	_, schoolScoped := schoolScopedNotificationTargets[ev.TargetKind]
	notificationRegistryMu.RUnlock()
	if !ok || ev.SourceModule == "" || (ev.TargetID == "" && ev.TargetKind != "account" && ev.TargetKind != "profile") {
		return errors.New("invalid notification event")
	}
	if strings.HasPrefix(ev.TitleKey, "wiki.") && ev.TargetKind != "wiki_page" {
		return errors.New("invalid wiki target")
	}
	switch ev.TargetKind {
	case "account":
		if c.kind != "account" || ev.TargetID != "" {
			return errors.New("invalid account notice")
		}
	case "role_binding":
		if c.kind != "security" {
			return errors.New("invalid role notice")
		}
	case "review", "review_reply", "resource", "community_post", "community_comment", "group":
		if c.kind != "business" && c.kind != "interaction" {
			return errors.New("invalid content notice")
		}
	case "oauth_app":
		if c.kind != "business" && c.kind != "security" {
			return errors.New("invalid oauth_app notice")
		}
	case "wiki_page":
		if c.kind != "business" || ev.SourceModule != "wiki" || !strings.HasPrefix(ev.TitleKey, "wiki.") {
			return errors.New("invalid wiki notice")
		}
		ev.ReasonCode = ""
	case "profile", "feedback_ticket", "teacher_homepage":
		if c.kind != "business" {
			return errors.New("invalid target notice")
		}
	default:
		if !notificationTargetPattern.MatchString(ev.TargetKind) {
			return errors.New("invalid notification target")
		}
	}
	ev.Box, ev.Kind = c.box, c.kind
	ev.ActorID = ""
	ev.ReasonCode = moderation.CategoryCode(ev.ReasonCode)
	if c.kind == "security" || ev.Box == "verification" {
		ev.Params = NotificationParams{RoleCode: scopeCode(ev.Params.RoleCode), School: scopeCode(ev.Params.School), Module: scopeCode(ev.Params.Module)}
	} else if schoolScoped && ValidSchoolSlug(ev.Params.School) {
		ev.Params = NotificationParams{School: ev.Params.School}
	} else {
		ev.Params = NotificationParams{}
	}
	return nil
}

func (a *API) NotifyTx(ctx context.Context, tx pgx.Tx, ev NotificationEvent) error {
	if a == nil || a.river == nil || ev.OwnerID == "" || (ev.ActorID != "" && strings.EqualFold(ev.OwnerID, ev.ActorID)) {
		return nil
	}
	if err := ev.Normalize(); err != nil {
		return err
	}
	// This snapshot only filters the queue. The worker rechecks under the owner
	// lock before claiming a key, so muted events never consume it.
	deliverable, err := sqlc.New(tx).NotificationDeliverable(ctx, sqlc.NotificationDeliverableParams{
		Uid: ev.OwnerID, TitleKey: ev.TitleKey, DedupKey: ev.DedupKey,
	})
	if err != nil || !deliverable {
		return err
	}
	opts := &river.InsertOpts{Queue: "notifications", MaxAttempts: 5}
	if ev.DedupKey != "" {
		opts.UniqueOpts = river.UniqueOpts{ByArgs: true, ByQueue: true, ByState: []rivertype.JobState{
			rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
			rivertype.JobStateRetryable, rivertype.JobStateScheduled,
		}}
	}
	_, err = a.river.InsertTx(ctx, tx, NotificationJobArgs{ev}, opts)
	return err
}

type DecisionNotice struct {
	Task                ModerationTask
	Decision            ModerationDecision
	OwnerID, TargetKind string
	Revision            int32
}

// NotifyDecision is called by the content adapter after a successful transition.
// Reports have two independent audiences; a dismissal only concerns the reporter.
func (a *API) NotifyDecision(ctx context.Context, tx pgx.Tx, n DecisionNotice) error {
	t, d := n.Task, n.Decision
	category := d.Category
	if category == "" {
		category = t.Category
	}
	send := func(owner, key string) error {
		dedup := "task:" + t.ID + ":" + key + ":" + owner
		if t.Direct {
			dedup = fmt.Sprintf("direct:%s:%s:r%d:%s", n.TargetKind, t.TargetID, n.Revision, key)
		}
		return a.NotifyTx(ctx, tx, NotificationEvent{OwnerID: owner, ActorID: Current(ctx).ID, SourceModule: t.Module,
			TargetKind: n.TargetKind, TargetID: t.TargetID, TitleKey: key, ReasonCode: category, DedupKey: dedup})
	}
	if strings.HasSuffix(t.ContentKind, "_report") || strings.HasSuffix(t.ContentKind, "_complaint") {
		reporter, err := sqlc.New(tx).NotificationReporter(ctx, t.ID)
		if err != nil {
			return err
		}
		if err = send(reporter, "report.resolved"); err != nil {
			return err
		}
		if n.OwnerID == "" {
			return nil
		}
		switch d.Action {
		case "approve", "hide":
			return send(n.OwnerID, "content.hidden")
		case "remove":
			return send(n.OwnerID, "content.removed")
		default:
			return nil
		}
	}
	if strings.HasSuffix(t.ContentKind, "_appeal") {
		if d.Action == "approve" || d.Action == "restore" {
			return send(n.OwnerID, "appeal.approved")
		}
		return send(n.OwnerID, "appeal.rejected")
	}
	if t.ContentKind == "review_withdraw_request" {
		if d.Action == "approve" {
			return send(n.OwnerID, "review.withdraw_approved")
		}
		if d.Action == "reject" {
			return send(n.OwnerID, "review.withdraw_rejected")
		}
	}
	if t.ContentKind == "review_delete_request" && d.Action == "reject" {
		return send(n.OwnerID, "review.delete_rejected")
	}
	if strings.HasSuffix(t.ContentKind, "_delete_request") && d.Action == "approve" {
		return send(n.OwnerID, "content.removed")
	}
	if t.ContentKind == "review_append" && d.Action != "approve" {
		// Only the proposal was rejected. The original review stays published.
		return send(n.OwnerID, "content.rejected")
	}
	key := map[string]string{"approve": "content.approved", "reject": "content.rejected", "hide": "content.hidden", "remove": "content.removed", "restore": "content.restored"}[d.Action]
	if key == "" {
		return nil
	}
	return send(n.OwnerID, key)
}

// CatalogTargetVisibility checks optional catalog fields on account-wide lists.
// Cache both outcomes only for this request. A denied school must not hide the
// user's own records, but a failed check must still fail the request.
func CatalogTargetVisibility(ctx context.Context, a *API, operation string) func(string) (bool, error) {
	allowed := make(map[string]bool)
	return func(school string) (bool, error) {
		if school == "" {
			return false, nil
		}
		if ok, checked := allowed[school]; checked {
			return ok, nil
		}
		prob := a.CheckGuardScope(ctx, operation, school)
		if prob == nil {
			prob = a.CheckEligibility(ctx, EligibilityInput{
				Action: "content.enter", School: school, Principal: Current(ctx), Operation: operation,
			})
		}
		if prob != nil && prob.Status != 403 {
			return false, prob
		}
		allowed[school] = prob == nil
		return allowed[school], nil
	}
}
