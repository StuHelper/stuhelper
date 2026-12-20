package app

import (
	"context"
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
	LockTargets(context.Context, pgx.Tx, []string) error
	LoadPreview(context.Context, pgx.Tx, ModerationTask) (ModerationPreview, error)
	ApplyDecision(context.Context, pgx.Tx, ModerationTask, ModerationDecision) (targetRevision int32, targetState string, err error)
}

func (a *API) registerModeration(h ModerationHandler) error {
	if strings.TrimSpace(h.Module()) == "" || len(h.ContentKinds()) == 0 {
		return fmt.Errorf("invalid moderation handler")
	}
	for _, kind := range h.ContentKinds() {
		if strings.TrimSpace(kind) == "" || a.handlers[kind] != nil {
			return fmt.Errorf("duplicate or empty moderation content kind %q", kind)
		}
		a.handlers[kind] = h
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

func moderationScope(school, campus, module string) Scope {
	// Moderation tasks do not belong to a group. A group-only grant cannot see them.
	return Scope{School: dimension(school), Campus: dimension(campus), Module: dimension(module), GroupID: "*"}
}

type ModerationScope struct {
	School     string `query:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
	Campus     string `query:"campus" pattern:"^[a-z0-9][a-z0-9-]{0,47}$"`
	Module     string `query:"module" pattern:"^[a-z][a-z0-9_-]{0,63}$"`
	allModules bool
	modules    []string
}

func (in *ModerationScope) restrict(grants []Grant, permission string) bool {
	wantSchool, wantCampus := dimension(in.School), dimension(in.Campus)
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
	return moderationScope(in.School, in.Campus, in.Module)
}

type listTasksInput struct {
	ModerationScope
	State       string `query:"state" enum:"waiting,decided,failed"`
	ContentKind string `query:"content_kind" maxLength:"64"`
	Category    string `query:"category" maxLength:"80"`
	Keyword     string `query:"q" maxLength:"160"`
	AfterID     string `query:"after_id" format:"uuid"`
	Limit       int32  `query:"limit" default:"50" minimum:"1" maximum:"100"`
}
type moderationSummary struct {
	Waiting    int64            `json:"waiting"`
	Decided    int64            `json:"decided"`
	Failed     int64            `json:"failed"`
	ByCategory map[string]int64 `json:"by_category"`
	Modules    []string         `json:"modules" nullable:"false"`
}
type taskPage struct {
	Items  []moderation.Task `json:"items" nullable:"false"`
	NextID string            `json:"next_id,omitempty"`
}
type decideInput struct {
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
type decisionReceipt struct {
	TargetID       string `json:"target_id" format:"uuid"`
	TargetRevision int32  `json:"target_revision"`
	TargetState    string `json:"target_state"`
	ID             string `json:"id" format:"uuid"`
	Revision       int32  `json:"revision"`
	State          string `json:"state"`
}

func (a *API) authorizedTask(ctx context.Context, tx pgx.Tx, id string, filter Scope, actor session) (moderation.Task, error) {
	task, err := moderation.Get(ctx, tx, id)
	if err != nil {
		return task, err
	}
	scope := moderationScope(task.School, task.Campus, task.Module)
	h := a.handlers[task.ContentKind]
	if h == nil || h.Module() != task.Module || !covers(filter, scope) || !actor.allows(moderationPermission, scope) {
		return task, forbidden()
	}
	return task, nil
}

func (a *API) moderationRoutes() {
	const tasks = moderationPath + "/tasks"
	queueList := adminPolicy(moderationPermission, ScopeScoped)
	queueOne := adminPolicy(moderationPermission, ScopeResource)
	Register(a, op("GET", moderationPath+"/summary", "moderationSummary"), queueList, func(ctx context.Context, in *ModerationScope) (*output[moderationSummary], error) {
		rows, err := a.store.queries.ModerationSummary(ctx, sqlc.ModerationSummaryParams{School: in.School, Campus: in.Campus, AllModules: in.allModules, Modules: in.modules})
		summary := moderationSummary{ByCategory: make(map[string]int64), Modules: a.moderationModules(in.allModules, in.modules)}
		for _, row := range rows {
			summary.Waiting += row.Waiting
			summary.Decided += row.Decided
			summary.Failed += row.Failed
			if row.Category != "" && row.Waiting > 0 {
				summary.ByCategory[row.Category] = row.Waiting
			}
		}
		return contentOutput(summary, err)
	})
	Register(a, op("GET", tasks, "listModerationTasks"), queueList, func(ctx context.Context, in *listTasksInput) (*output[taskPage], error) {
		items, err := moderation.List(ctx, a.store.queries, sqlc.ModerationTasksParams{School: in.School, Campus: in.Campus, AllModules: in.allModules, Modules: in.modules, State: in.State, Kind: in.ContentKind, Category: in.Category, Keyword: strings.TrimSpace(in.Keyword), PageSize: in.Limit + 1, AfterID: in.AfterID})
		page := taskPage{Items: items}
		if len(items) > int(in.Limit) {
			page.Items = items[:in.Limit]
			page.NextID = items[in.Limit-1].ID
		}
		return contentOutput(page, err)
	})
	Register(a, op("GET", tasks+"/{id}", "getModerationTask"), queueOne, func(ctx context.Context, in *ResourceID) (*output[moderation.TaskDetail], error) {
		var detail moderation.TaskDetail
		err := pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			task, e := a.authorizedTask(ctx, tx, in.ID, globalScope, currentSession(ctx))
			if e != nil {
				return e
			}
			detail.Task = task
			detail.Preview, e = a.handlers[task.ContentKind].LoadPreview(ctx, tx, task)
			return e
		})
		return contentOutput(detail, err)
	})
	Register(a, op("POST", tasks+"/{id}/decisions", "decideModerationTask"), queueOne, func(ctx context.Context, in *decideInput) (*output[decisionReceipt], error) {
		return a.decideOne(ctx, in)
	})
	Register(a, op("POST", tasks+"/batch", "batchDecideModerationTasks"), queueList, func(ctx context.Context, in *batchInput) (*output[[]decisionReceipt], error) {
		return contentOutput(a.decide(ctx, in.Key, in.filterScope(), in.Body.Items, in.Body.Decision))
	})
}

func (a *API) decideOne(ctx context.Context, in *decideInput) (*output[decisionReceipt], error) {
	result, err := a.decide(ctx, in.Key, globalScope, []taskRef{{ID: in.ID, ExpectedRevision: in.Body.ExpectedRevision}}, in.Body.Decision)
	if err != nil {
		return nil, contentError(err)
	}
	return contentOutput(result[0], nil)
}

func (a *API) decide(ctx context.Context, key string, filter Scope, refs []taskRef, d moderation.Decision) ([]decisionReceipt, error) {
	s := currentSession(ctx)
	d.Reason = strings.TrimSpace(d.Reason)
	if d.Reason == "" && !s.IsSuperAdmin {
		return nil, invalid()
	}
	tasks := make([]moderation.Task, len(refs))
	action := moderationPermission
	opts := replayOptions{pool: a.Pool(), scope: action + ":" + s.ID, key: key, request: struct {
		Scope    Scope
		Items    []taskRef
		Decision moderation.Decision
	}{filter, refs, d}}
	// Re-resolve every resource even on replay. The idempotency table grants no access.
	opts.authorize = func(tx pgx.Tx) error {
		for i, ref := range refs {
			t, e := a.authorizedTask(ctx, tx, ref.ID, filter, s)
			if e != nil {
				return e
			}
			tasks[i] = t
		}
		if err := a.lockTargets(ctx, tx, tasks); err != nil {
			return err
		}
		actor, err := sessionInTx(ctx, tx, d.Reason)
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
	return run(ctx, opts, func(tx pgx.Tx) ([]decisionReceipt, error) {
		for i, t := range tasks {
			if t.State != "waiting" || t.Revision != refs[i].Expected {
				return nil, conflict()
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
		out := make([]decisionReceipt, 0, len(tasks))
		for _, t := range tasks {
			receipt, err := a.completeDecision(ctx, tx, t, d, action)
			if err != nil {
				return nil, err
			}
			out = append(out, receipt)
		}
		return out, nil
	})
}

func (a *API) lockTargets(ctx context.Context, tx pgx.Tx, tasks []moderation.Task) error {
	byKind := map[string][]string{}
	var kinds []string
	for _, t := range tasks {
		if _, ok := byKind[t.ContentKind]; !ok {
			kinds = append(kinds, t.ContentKind)
		}
		byKind[t.ContentKind] = append(byKind[t.ContentKind], t.TargetID)
	}
	slices.Sort(kinds)
	for _, kind := range kinds {
		h := a.handlers[kind]
		if h == nil {
			return forbidden()
		}
		ids := byKind[kind]
		slices.Sort(ids)
		if err := h.LockTargets(ctx, tx, slices.Compact(ids)); err != nil {
			return err
		}
	}
	return nil
}

func (a *API) completeDecision(ctx context.Context, tx pgx.Tx, t moderation.Task, d moderation.Decision, action string) (decisionReceipt, error) {
	s := Current(ctx)
	targetRev, targetState, err := a.handlers[t.ContentKind].ApplyDecision(ctx, tx, t, d)
	if err != nil {
		return decisionReceipt{}, err
	}
	if err := moderation.Complete(ctx, tx, t, d, s.ID); err != nil {
		return decisionReceipt{}, err
	}
	event := auditEvent{action: action, kind: "moderation_task", target: t.ID, scope: moderationScope(t.School, t.Campus, t.Module), reason: d.Reason,
		after: map[string]any{"target_id": t.TargetID, "target_revision": t.TargetRevision, "action": d.Action, "category": d.Category}}
	if err := insertAudit(ctx, tx, s.ID, event); err != nil {
		return decisionReceipt{}, err
	}
	return decisionReceipt{TargetID: t.TargetID, TargetRevision: targetRev, TargetState: targetState, ID: t.ID, Revision: t.Revision + 1, State: "decided"}, nil
}
