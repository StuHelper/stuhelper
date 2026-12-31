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
type registeredHandler struct {
	ModerationHandler
	order int
}

func (a *API) RegisterModeration(h ModerationHandler) error {
	if strings.TrimSpace(h.Module()) == "" || len(h.ContentKinds()) == 0 {
		return fmt.Errorf("Invalid moderation handler")
	}
	specs := h.KindSpecs()
	if len(specs) != len(h.ContentKinds()) {
		return fmt.Errorf("missing moderation specs")
	}
	// When assembled by Builder, registration traverses the very same list as
	// closure and catalog hooks. Standalone handlers have no cleanup hooks.
	order := 0
	if len(a.extensions) > 0 {
		order = len(a.handlers) + 1
	}
	handler := &registeredHandler{ModerationHandler: h, order: order}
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
		if spec.BatchActions == nil {
			spec.BatchActions = []string{}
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
	return Scope{School: Dimension(school), Campus: Dimension(campus), Module: Dimension(module), GroupID: "*"}
}

func TaskScope(t ModerationTask) Scope {
	return Scope{School: Dimension(t.School), Campus: Dimension(t.Campus), Module: t.Module, GroupID: Dimension(t.GroupID)}
}

type ModerationScope struct {
	GroupID    string `query:"group_id" maxLength:"100"`
	School     string `query:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
	Campus     string `query:"campus" pattern:"^[a-z0-9][a-z0-9-]{0,47}$"`
	Module     string `query:"module" pattern:"^[a-z][a-z0-9_-]{0,63}$"`
	allModules bool
	modules    []string
}

// Collections may intersect a narrower grant. SQL checks all four dimensions
// against one binding per row before pagination or aggregation.
func (in *ModerationScope) Restrict(grants []Grant, permission string) bool {
	in.allModules, in.modules = false, nil
	want := in.filterScope()
	overlap := func(a, b string) bool { return a == "*" || b == "*" || a == b }
	if want.GroupID != "*" {
		if !wikiGroup.MatchString(want.GroupID) || !overlap(want.Module, "wiki") {
			return false
		}
		want.Module = "wiki"
	}
	for _, g := range grants {
		if g.Permission != permission || !overlap(g.School, want.School) || !overlap(g.Campus, want.Campus) ||
			!overlap(g.Module, want.Module) || !overlap(g.GroupID, want.GroupID) {
			continue
		}
		// Non-Wiki tasks always carry "*", including community group tasks.
		if g.GroupID != "*" && (g.Module != "wiki" || !ValidBindingScope(g.Scope)) {
			continue
		}
		module := g.Module
		if module == "*" {
			module = want.Module
		}
		if module == "*" {
			in.allModules, in.modules = true, nil
			return true
		}
		if !slices.Contains(in.modules, module) {
			in.modules = append(in.modules, module)
		}
	}
	return len(in.modules) != 0
}

func (in ModerationScope) filterScope() Scope {
	return Scope{School: Dimension(in.School), Campus: Dimension(in.Campus), Module: Dimension(in.Module), GroupID: Dimension(in.GroupID)}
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
	scope := TaskScope(task)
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
		summary := ModerationSummary{ByCategory: make(map[string]int64), Kinds: []ModerationKindSpec{}, Modules: []string{}}
		// A valid empty queue still has module metadata. Resolve that metadata
		// and the counts from one snapshot so a stale grant cannot supply it.
		var rows []sqlc.ModerationSummaryRow
		err := pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			actor, active, err := activeSessionInTx(ctx, tx)
			if err != nil || !active {
				return err
			}
			if !in.Restrict(actor.Grants, moderationPermission) {
				return Forbidden()
			}
			summary.Modules = a.moderationModules(in.allModules, in.modules)
			rows, err = sqlc.New(tx).ModerationSummary(ctx, sqlc.ModerationSummaryParams{
				ActorID: actor.ID, School: in.School, Campus: in.Campus, GroupID: in.GroupID,
				AllModules: in.allModules, Modules: in.modules,
			})
			return err
		})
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
		items, err := moderation.List(ctx, a.store.queries, sqlc.ModerationTasksParams{
			ActorID: Current(ctx).ID, School: in.School, Campus: in.Campus, GroupID: in.GroupID,
			AllModules: in.allModules, Modules: in.modules, State: in.State, Kind: in.ContentKind,
			Category: in.Category, Keyword: strings.TrimSpace(in.Keyword), PageSize: in.Limit + 1,
			TargetID: in.TargetID, AfterID: in.AfterID,
		})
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
			actor, e := SessionGrantsInTx(ctx, tx)
			if e != nil {
				return e
			}
			task, e := a.authorizedTask(ctx, tx, in.ID, GlobalScope, actor)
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
		changed := make(map[[3]string]bool)
		for i, ref := range refs {
			t, e := a.authorizedTask(ctx, tx, ref.ID, filter, s)
			if e != nil {
				return e
			}
			spec := a.specs[t.ContentKind]
			actions := spec.Actions
			if batch {
				if i > 0 && (t.Module == "wiki") != (tasks[0].Module == "wiki") {
					return Invalid()
				}
				// Rejecting a report leaves its target unchanged. Other report
				// decisions can supersede the remaining reports for this target.
				if strings.HasSuffix(t.ContentKind, "_report") && d.Action != "reject" {
					target := [3]string{t.Module, t.ContentKind, t.TargetID}
					if changed[target] {
						return Invalid()
					}
					changed[target] = true
				}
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
				if t.Module == "wiki" {
					if t.DecisionAction == "superseded" {
						return nil, NewError(409, "wiki_base_changed", "The base revision has changed")
					}
					return nil, NewError(409, "wiki_task_stale", "The task is no longer current")
				}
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
	// Use the composition order for every content hook. Only standalone
	// registrations need the fallback ordering below.
	ordered := slices.Clone(tasks)
	slices.SortFunc(ordered, func(x, y moderation.Task) int {
		hx, hy := a.handlers[x.ContentKind], a.handlers[y.ContentKind]
		if hx != nil && hy != nil && hx.order != hy.order {
			return cmp.Compare(hx.order, hy.order)
		}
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
		return RecusalRequired()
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
		return DecisionReceipt{}, RecusalRequired()
	}
	if t.Module == "profiles" && s.ID == t.TargetID && moderation.Favorable(t.ContentKind, d.Action) {
		return DecisionReceipt{}, RecusalRequired()
	}
	if t.Module == "teacher_homepage" && (t.ContentKind == "teacher_homepage_complaint" || moderation.Favorable(t.ContentKind, d.Action)) {
		teacher, err := a.VerifiedTeacher(ctx, tx, s.ID, t.SchoolID)
		if err != nil {
			return DecisionReceipt{}, err
		}
		if teacher.Verified && slices.ContainsFunc(teacher.TeacherIDs, func(id string) bool { return strings.EqualFold(id, t.TargetID) }) {
			return DecisionReceipt{}, RecusalRequired()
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
	event := AuditEvent{Action: action, Kind: "moderation_task", Target: t.ID, Scope: TaskScope(t), Reason: d.Reason,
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
