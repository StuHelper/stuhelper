package appcore

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
)

const (
	moderationPermission = "moderation.decide"
	moderationPath       = "/api/v1/admin/moderation"
)

type ModerationKindSpec = moderation.KindSpec
type ModerationTask = moderation.Task
type ModerationPreview = moderation.Preview
type ModerationDecision = moderation.Decision

// Extensions implementing ModerationHandler are registered during Build.
// ApplyDecision must use tx for all writes and return the updated target revision and state.
// LockTargets must lock all referenced targets in deterministic order to avoid batch deadlocks.
// Only LoadPreview returns display data.
type ModerationHandler interface {
	Module() string
	ContentKinds() []string
	KindSpecs() []ModerationKindSpec
	LockTargets(context.Context, pgx.Tx, []string) error
	LoadPreview(context.Context, pgx.Tx, ModerationTask) (ModerationPreview, error)
	ApplyDecision(context.Context, pgx.Tx, ModerationTask, ModerationDecision) (targetRevision int32, targetState string, err error)
}

// Each registration has a stable identity, even for non-comparable handler values.
type registeredHandler struct{ ModerationHandler }

func (a *API) RegisterModeration(h ModerationHandler) error {
	if strings.TrimSpace(h.Module()) == "" || len(h.ContentKinds()) == 0 {
		return fmt.Errorf("Invalid moderation handler")
	}
	specs := h.KindSpecs()
	if len(specs) != len(h.ContentKinds()) {
		return fmt.Errorf("missing moderation specs")
	}
	handler := &registeredHandler{h}
	for _, spec := range specs {
		kind := spec.Kind
		if spec.Module != h.Module() || !slices.Contains(h.ContentKinds(), kind) || len(spec.Actions) == 0 {
			return fmt.Errorf("invalid moderation spec")
		}
		for _, action := range append(slices.Clone(spec.BatchActions), spec.QuickApprove, spec.QuickReject, spec.QuickHide) {
			if action != "" && !slices.Contains(spec.Actions, action) {
				return fmt.Errorf("invalid moderation action")
			}
		}
		if strings.TrimSpace(kind) == "" || a.handlers[kind] != nil {
			return fmt.Errorf("duplicate or empty moderation content kind %q", kind)
		}
		a.handlers[kind] = handler
		a.specs[kind] = spec
	}
	return nil
}

func (a *API) moderationModules(all bool, allowed []string) []string {
	seen := map[string]bool{}
	var modules []string
	for _, h := range a.handlers {
		m := h.Module()
		if seen[m] || (!all && !slices.Contains(allowed, m)) {
			continue
		}
		seen[m] = true
		modules = append(modules, m)
	}
	slices.Sort(modules)
	if modules == nil {
		modules = []string{}
	}
	return modules
}

func ModuleScope(school, campus, module string) Scope {
	// Moderation tasks do not belong to a group. A group-only grant cannot see them.
	return Scope{School: Dimension(school), Campus: Dimension(campus), Module: Dimension(module), GroupID: "*"}
}

type ModerationScope struct {
	School     string `query:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
	Campus     string `query:"campus" pattern:"^[a-z0-9][a-z0-9-]{0,47}$"`
	Module     string `query:"module" pattern:"^[a-z][a-z0-9_-]{0,63}$"`
	allModules bool
	modules    []string
}

func (in *ModerationScope) Restrict(grants []Grant, permission string) bool {
	wantSchool, wantCampus := Dimension(in.School), Dimension(in.Campus)
	seen := map[string]bool{}
	in.allModules = false
	in.modules = nil
	for _, g := range grants {
		if g.Permission != permission || g.GroupID != "*" {
			continue
		}
		if (g.School != "*" && g.School != wantSchool) || (g.Campus != "*" && g.Campus != wantCampus) {
			continue
		}
		if in.Module != "" {
			if g.Module == "*" || g.Module == in.Module {
				in.modules = []string{in.Module}
				return true
			}
			continue
		}
		if g.Module == "*" {
			in.allModules = true
			in.modules = nil
			return true
		}
		if !seen[g.Module] {
			seen[g.Module] = true
			in.modules = append(in.modules, g.Module)
		}
	}
	return in.allModules || len(in.modules) > 0
}

func (in ModerationScope) filterScope() Scope {
	return ModuleScope(in.School, in.Campus, in.Module)
}

type listTasksInput struct {
	ModerationScope
	State       string `query:"state" enum:"waiting,decided,failed"`
	ContentKind string `query:"content_kind" maxLength:"64"`
	Category    string `query:"category" maxLength:"80"`
	Keyword     string `query:"q" maxLength:"160"`
	TargetID    string `query:"target_id" format:"uuid"`
	AfterID     string `query:"after_id" format:"uuid"`
	Limit       int32  `query:"limit" default:"50" minimum:"1" maximum:"100"`
}
type ModerationSummary struct {
	Kinds      []ModerationKindSpec `json:"kinds" nullable:"false"`
	Waiting    int64                `json:"waiting"`
	Decided    int64                `json:"decided"`
	Failed     int64                `json:"failed"`
	ByCategory map[string]int64     `json:"by_category"`
	Modules    []string             `json:"modules" nullable:"false"`
}
type TaskPage struct {
	Items  []moderation.Task `json:"items" nullable:"false"`
	NextID string            `json:"next_id,omitempty"`
}
type DecideInput struct {
	ResourceID
	Key  string `header:"Idempotency-Key" required:"true"`
	Body struct {
		ExpectedRevision
		moderation.Decision
	}
}
type taskRef struct {
	ID string `json:"id" format:"uuid"`
	ExpectedRevision
}
type batchInput struct {
	ModerationScope
	Key  string `header:"Idempotency-Key" required:"true"`
	Body struct {
		Items []taskRef `json:"items" nullable:"false" minItems:"1" maxItems:"100"`
		moderation.Decision
	}
}
type DecisionReceipt struct {
	DecisionID     string `json:"decision_id" format:"uuid"`
	TargetID       string `json:"target_id" format:"uuid"`
	TargetRevision int32  `json:"target_revision"`
	TargetState    string `json:"target_state"`
	ID             string `json:"id" format:"uuid"`
	Revision       int32  `json:"revision"`
	State          string `json:"state"`
}

func (a *API) authorizedTask(ctx context.Context, tx pgx.Tx, id string, filter Scope, actor Session) (moderation.Task, error) {
	task, err := moderation.Get(ctx, tx, id)
	if err != nil {
		return task, err
	}
	scope := ModuleScope(task.School, task.Campus, task.Module)
	h := a.handlers[task.ContentKind]
	if h == nil || h.Module() != task.Module || !Covers(filter, scope) || !actor.Allows(moderationPermission, scope) {
		return task, Forbidden()
	}
	return task, nil
}

type ModerationExtension struct{}

func (*ModerationExtension) Capability() string { return "moderation" }
func (*ModerationExtension) Register(a *API) {
	registerModerationPolicy(a)
	registerAppealMessages(a)
	const tasks = moderationPath + "/tasks"
	queueList := AdminPolicy(moderationPermission, ScopeScoped)
	queueOne := AdminPolicy(moderationPermission, ScopeResource)
	Register(a, op("GET", moderationPath+"/summary", "moderationSummary"), queueList, func(ctx context.Context, in *ModerationScope) (*output[ModerationSummary], error) {
		rows, err := a.store.queries.ModerationSummary(ctx, sqlc.ModerationSummaryParams{School: in.School, Campus: in.Campus, AllModules: in.allModules, Modules: in.modules})
		summary := ModerationSummary{ByCategory: make(map[string]int64), Modules: a.moderationModules(in.allModules, in.modules)}
		summary.Kinds = []ModerationKindSpec{}
		for _, spec := range a.specs {
			if slices.Contains(summary.Modules, spec.Module) {
				summary.Kinds = append(summary.Kinds, spec)
			}
		}
		slices.SortFunc(summary.Kinds, func(a, b ModerationKindSpec) int { return strings.Compare(a.Kind, b.Kind) })
		for _, row := range rows {
			summary.Waiting += row.Waiting
			summary.Decided += row.Decided
			summary.Failed += row.Failed
			if row.Category != "" && row.Waiting > 0 {
				summary.ByCategory[row.Category] = row.Waiting
			}
		}
		return moderationOutput(summary, err)
	})
	Register(a, op("GET", tasks, "listModerationTasks"), queueList, func(ctx context.Context, in *listTasksInput) (*output[TaskPage], error) {
		items, err := moderation.List(ctx, a.store.queries, sqlc.ModerationTasksParams{School: in.School, Campus: in.Campus, AllModules: in.allModules, Modules: in.modules, State: in.State, Kind: in.ContentKind, Category: in.Category, Keyword: strings.TrimSpace(in.Keyword), PageSize: in.Limit + 1, TargetID: in.TargetID, AfterID: in.AfterID})
		page := TaskPage{Items: items}
		if len(items) > int(in.Limit) {
			page.Items = items[:in.Limit]
			page.NextID = items[in.Limit-1].ID
		}
		return moderationOutput(page, err)
	})
	Register(a, op("GET", tasks+"/{id}", "getModerationTask"), queueOne, func(ctx context.Context, in *ResourceID) (*output[moderation.TaskDetail], error) {
		var detail moderation.TaskDetail
		err := pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			task, e := a.authorizedTask(ctx, tx, in.ID, GlobalScope, CurrentSession(ctx))
			if e != nil {
				return e
			}
			detail.Task = task
			if task.AppealDecisionID != "" {
				messages, err := sqlc.New(tx).AppealMessages(ctx, task.ID)
				if err != nil {
					return err
				}
				for _, m := range messages {
					detail.Messages = append(detail.Messages, moderation.ModerationAppealMessage{ID: m.ID, Body: m.Body, CreatedAt: m.CreatedAt.Time})
				}
			}
			detail.Preview, e = a.handlers[task.ContentKind].LoadPreview(ctx, tx, task)
			return e
		})
		return moderationOutput(detail, err)
	})
	Register(a, op("POST", tasks+"/{id}/decisions", "decideModerationTask"), queueOne, func(ctx context.Context, in *DecideInput) (*output[DecisionReceipt], error) {
		return a.decideOne(ctx, in)
	})
	Register(a, op("POST", tasks+"/batch", "batchDecideModerationTasks"), queueList, func(ctx context.Context, in *batchInput) (*output[[]DecisionReceipt], error) {
		return moderationOutput(a.decide(ctx, in.Key, in.filterScope(), in.Body.Items, in.Body.Decision, true))
	})
}

func (a *API) decideOne(ctx context.Context, in *DecideInput) (*output[DecisionReceipt], error) {
	result, err := a.decide(ctx, in.Key, GlobalScope, []taskRef{{ID: in.ID, ExpectedRevision: in.Body.ExpectedRevision}}, in.Body.Decision, false)
	if err != nil {
		return nil, moderationError(err)
	}
	return moderationOutput(result[0], nil)
}

func (a *API) decide(ctx context.Context, key string, filter Scope, refs []taskRef, d moderation.Decision, batch bool) ([]DecisionReceipt, error) {
	s := CurrentSession(ctx)
	d.Reason = strings.TrimSpace(d.Reason)
	if d.Category != "" && moderation.CategoryCode(d.Category) == "" {
		return nil, Invalid()
	}
	if d.Reason == "" && !s.IsSuperAdmin {
		return nil, Invalid()
	}
	tasks := make([]moderation.Task, len(refs))
	action := moderationPermission
	opts := ReplayOptions{Pool: a.Pool(), Scope: action + ":" + s.ID, Key: key, Request: struct {
		Scope    Scope
		Items    []taskRef
		Decision moderation.Decision
	}{filter, refs, d}}
	// Re-resolve every resource even on replay. The idempotency table grants no access.
	opts.Authorize = func(tx pgx.Tx) error {
		ids := make([]string, len(refs))
		for i, ref := range refs {
			t, e := a.authorizedTask(ctx, tx, ref.ID, filter, s)
			if e != nil {
				return e
			}
			spec := a.specs[t.ContentKind]
			actions := spec.Actions
			if batch {
				actions = spec.BatchActions
			}
			if !slices.Contains(actions, d.Action) {
				return Invalid()
			}
			tasks[i] = t
			ids[i] = t.ID
		}
		if err := a.LockTargets(ctx, tx, tasks); err != nil {
			return err
		}
		// Lock the whole batch before any adapter changes a dependent row.
		if err := sqlc.New(tx).LockModerationTasks(ctx, ids); err != nil {
			return err
		}
		actor, err := SessionInTx(ctx, tx, d.Reason)
		if err != nil {
			return err
		}
		// The target or its campus may have changed while we waited.
		for i, ref := range refs {
			task, err := a.authorizedTask(ctx, tx, ref.ID, filter, actor)
			if err != nil {
				return err
			}
			tasks[i] = task
		}
		return nil
	}
	return RunAuthorized(ctx, opts, func(tx pgx.Tx) ([]DecisionReceipt, error) {
		for i, t := range tasks {
			if t.State != "waiting" || t.Revision != refs[i].Expected {
				return nil, Conflict()
			}
		}
		if len(tasks) > 1 {
			slices.SortFunc(tasks, func(x, y moderation.Task) int {
				if x.Module != y.Module {
					return strings.Compare(x.Module, y.Module)
				}
				if x.TargetID != y.TargetID {
					return strings.Compare(x.TargetID, y.TargetID)
				}
				return strings.Compare(x.ID, y.ID)
			})
		}
		out := make([]DecisionReceipt, 0, len(tasks))
		for _, t := range tasks {
			receipt, err := a.CompleteDecision(ctx, tx, t, d, action)
			if err != nil {
				return nil, err
			}
			out = append(out, receipt)
		}
		return out, nil
	})
}

func moderationLockRank(module string) int {
	switch module {
	case "profiles":
		return 0
	case "teacher_homepage":
		return 1
	default:
		return 2
	}
}

func (a *API) LockTargets(ctx context.Context, tx pgx.Tx, tasks []moderation.Task) error {
	// Lock identity.users ("profiles") and catalog rows ("teacher_homepage") before
	// content modules to match LockUserInTx, FinalizeExpiredClosures, and catalog
	// move/merge lock order, then order remaining modules by ContentKind.
	ordered := slices.Clone(tasks)
	slices.SortFunc(ordered, func(x, y moderation.Task) int {
		xm, ym := x.Module, y.Module
		if h := a.handlers[x.ContentKind]; h != nil {
			xm = h.Module()
		}
		if h := a.handlers[y.ContentKind]; h != nil {
			ym = h.Module()
		}
		if c := cmp.Compare(moderationLockRank(xm), moderationLockRank(ym)); c != 0 {
			return c
		}
		return strings.Compare(x.ContentKind, y.ContentKind)
	})
	byHandler := map[*registeredHandler][]string{}
	var handlers []*registeredHandler
	for _, t := range ordered {
		h := a.handlers[t.ContentKind]
		if h == nil {
			return Forbidden()
		}
		if _, ok := byHandler[h]; !ok {
			handlers = append(handlers, h)
		}
		byHandler[h] = append(byHandler[h], t.TargetID)
	}
	for _, h := range handlers {
		ids := byHandler[h]
		slices.Sort(ids)
		if err := h.LockTargets(ctx, tx, slices.Compact(ids)); err != nil {
			return err
		}
	}
	return nil
}

// CheckDirectModeration runs under the content lock. A direct transition
// must not let the original decision maker close a waiting appeal indirectly.
func CheckDirectModeration(ctx context.Context, tx pgx.Tx, module, target string) error {
	conflict, err := sqlc.New(tx).OwnDecisionUnderAppeal(ctx, sqlc.OwnDecisionUnderAppealParams{Module: module, Target: target, Actor: Current(ctx).ID})
	if err != nil {
		return err
	}
	if conflict {
		return Forbidden()
	}
	return nil
}

func (a *API) CompleteDecision(ctx context.Context, tx pgx.Tx, t moderation.Task, d moderation.Decision, action string) (DecisionReceipt, error) {
	if d.Category != "" && moderation.CategoryCode(d.Category) == "" {
		return DecisionReceipt{}, Invalid()
	}
	s := Current(ctx)
	if t.Direct {
		if err := CheckDirectModeration(ctx, tx, t.Module, t.TargetID); err != nil {
			return DecisionReceipt{}, err
		}
	}
	if t.AppealDecisionID != "" && (t.OriginalActor == "" || t.OriginalActor == s.ID) {
		return DecisionReceipt{}, Forbidden()
	}
	if t.Module == "profiles" && s.ID == t.TargetID && moderation.Favorable(t.ContentKind, d.Action) {
		return DecisionReceipt{}, Forbidden()
	}
	if t.Module == "teacher_homepage" && (t.ContentKind == "teacher_homepage_complaint" || moderation.Favorable(t.ContentKind, d.Action)) {
		teacher, err := a.VerifiedTeacher(ctx, tx, s.ID, t.SchoolID)
		if err != nil {
			return DecisionReceipt{}, err
		}
		if teacher.Verified && slices.ContainsFunc(teacher.TeacherIDs, func(id string) bool { return strings.EqualFold(id, t.TargetID) }) {
			return DecisionReceipt{}, Forbidden()
		}
	}
	targetRev, targetState, err := a.handlers[t.ContentKind].ApplyDecision(ctx, tx, t, d)
	if err != nil {
		return DecisionReceipt{}, err
	}
	decisionID, err := moderation.Complete(ctx, tx, t, d, s.ID, targetRev, targetState)
	if err != nil {
		return DecisionReceipt{}, err
	}
	event := AuditEvent{Action: action, Kind: "moderation_task", Target: t.ID, Scope: ModuleScope(t.School, t.Campus, t.Module), Reason: d.Reason,
		After: map[string]any{"decision_id": decisionID, "target_id": t.TargetID, "target_revision": t.TargetRevision, "action": d.Action, "category": d.Category}}
	if err := InsertAudit(ctx, tx, s.ID, event); err != nil {
		return DecisionReceipt{}, err
	}
	return DecisionReceipt{DecisionID: decisionID, TargetID: t.TargetID, TargetRevision: targetRev, TargetState: targetState, ID: t.ID, Revision: t.Revision + 1, State: "decided"}, nil
}

type ResourceID struct {
	ID string `path:"id" format:"uuid"`
}
type ExpectedRevision struct {
	Expected int32 `json:"expected_revision" minimum:"1"`
}

func moderationError(err error) error {
	if errors.Is(err, moderation.ErrConflict) {
		return Conflict()
	}
	return ResourceError(err)
}
func moderationOutput[T any](v T, err error) (*output[T], error) {
	return &output[T]{v}, moderationError(err)
}
