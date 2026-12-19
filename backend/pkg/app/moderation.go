package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
	"github.com/jackc/pgx/v5"
)

const (
	moderationPermission = "moderation.decide"
	moderatePermission   = "reviews.moderate"
	revealPermission     = "reviews.author.read"
	moderationPath       = "/api/v1/admin/moderation"
	adminReviews         = "/api/v1/admin/reviews"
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

func (a *API) moduleHandler(module string) ModerationHandler {
	for _, h := range a.handlers {
		if h.Module() == module {
			return h
		}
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

func reviewsScope(school, campus string) Scope {
	return moderationScope(school, campus, "reviews")
}

type ReviewScope struct {
	School string `query:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
	Campus string `query:"campus" pattern:"^[a-z0-9][a-z0-9-]{0,47}$"`
}

func (in ReviewScope) AuthorizationScope() Scope { return reviewsScope(in.School, in.Campus) }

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
type reviewHistoryInput struct {
	ReviewID
	BeforeID string `query:"before_id" format:"uuid"`
	Limit    int32  `query:"limit" default:"25" minimum:"1" maximum:"100"`
}
type reviewDecision struct {
	ID             string    `json:"id" format:"uuid"`
	TicketNo       string    `json:"ticket_no"`
	ContentKind    string    `json:"content_kind"`
	TargetRevision int32     `json:"target_revision"`
	Action         string    `json:"action"`
	Category       string    `json:"category"`
	Reason         string    `json:"reason"`
	CreatedAt      time.Time `json:"created_at"`
}
type decisionPage struct {
	Items  []reviewDecision `json:"items" nullable:"false"`
	NextID string           `json:"next_id,omitempty"`
}
type taskPage struct {
	Items  []moderation.Task `json:"items" nullable:"false"`
	NextID string            `json:"next_id,omitempty"`
}
type adminReviewList struct {
	ReviewScope
	ReviewPaging
	Keyword string `query:"q" maxLength:"160"`
	State   string `query:"state" enum:"published,pending,flagged,hidden,removed,withdrawn"`
}
type revealAuthorInput struct {
	ReviewID
	Body *ReasonInput
}
type decideInput struct {
	ReviewID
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

func (a *API) authorizedTask(ctx context.Context, tx pgx.Tx, id string, filter Scope) (moderation.Task, error) {
	task, err := moderation.Get(ctx, tx, id)
	if err != nil {
		return task, err
	}
	scope := moderationScope(task.School, task.Campus, task.Module)
	h := a.handlers[task.ContentKind]
	if h == nil || h.Module() != task.Module || !covers(filter, scope) || !currentSession(ctx).allows(moderationPermission, scope) {
		return task, forbidden()
	}
	return task, nil
}

func (a *API) moderationRoutes() {
	const tasks = moderationPath + "/tasks"
	queueList := adminPolicy(moderationPermission, ScopeScoped)
	queueOne := adminPolicy(moderationPermission, ScopeResource)
	list := adminPolicy(moderatePermission, ScopeScoped)
	one := adminPolicy(moderatePermission, ScopeResource)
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
		return reviewOutput(summary, err)
	})
	Register(a, op("GET", tasks, "listModerationTasks"), queueList, func(ctx context.Context, in *listTasksInput) (*output[taskPage], error) {
		items, err := moderation.List(ctx, a.store.queries, sqlc.ModerationTasksParams{School: in.School, Campus: in.Campus, AllModules: in.allModules, Modules: in.modules, State: in.State, Kind: in.ContentKind, Category: in.Category, Keyword: strings.TrimSpace(in.Keyword), PageSize: in.Limit + 1, AfterID: in.AfterID})
		page := taskPage{Items: items}
		if len(items) > int(in.Limit) {
			page.Items = items[:in.Limit]
			page.NextID = items[in.Limit-1].ID
		}
		return reviewOutput(page, err)
	})
	Register(a, op("GET", tasks+"/{id}", "getModerationTask"), queueOne, func(ctx context.Context, in *ReviewID) (*output[moderation.TaskDetail], error) {
		var detail moderation.TaskDetail
		err := pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			task, e := a.authorizedTask(ctx, tx, in.ID, globalScope)
			if e != nil {
				return e
			}
			detail.Task = task
			detail.Preview, e = a.handlers[task.ContentKind].LoadPreview(ctx, tx, task)
			return e
		})
		return reviewOutput(detail, err)
	})
	Register(a, op("POST", tasks+"/{id}/decisions", "decideModerationTask"), queueOne, func(ctx context.Context, in *decideInput) (*output[decisionReceipt], error) {
		return a.decideOne(ctx, in, false)
	})
	Register(a, op("POST", tasks+"/batch", "batchDecideModerationTasks"), queueList, func(ctx context.Context, in *batchInput) (*output[[]decisionReceipt], error) {
		return reviewOutput(a.decide(ctx, in.Key, in.filterScope(), in.Body.Items, in.Body.Decision, false))
	})
	Register(a, op("GET", adminReviews, "listAdminReviews"), list, func(ctx context.Context, in *adminReviewList) (*output[reviews.ReviewPage], error) {
		return a.reviewPage(ctx, sqlc.BrowseReviewsParams{Audience: "admin", School: in.School, Campus: in.Campus, State: in.State, Keyword: strings.TrimSpace(in.Keyword)}, in.ReviewPaging)
	})
	Register(a, op("GET", adminReviews+"/{id}", "getAdminReview"), one, func(ctx context.Context, in *ReviewID) (*output[reviews.Review], error) {
		return reviewOutput(a.adminReview(ctx, in.ID))
	})
	Register(a, op("GET", adminReviews+"/{id}/decisions", "listReviewDecisions"), one, func(ctx context.Context, in *reviewHistoryInput) (*output[decisionPage], error) {
		r, err := a.adminReview(ctx, in.ID)
		if err != nil {
			return nil, reviewError(err)
		}
		rows, err := a.store.queries.ReviewDecisions(ctx, sqlc.ReviewDecisionsParams{Target: r.ID, School: r.SchoolID, Campus: r.CampusID, BeforeID: in.BeforeID, PageSize: in.Limit + 1})
		page := decisionPage{Items: make([]reviewDecision, 0, len(rows))}
		if len(rows) > int(in.Limit) {
			rows = rows[:in.Limit]
			page.NextID = rows[in.Limit-1].ID
		}
		for _, row := range rows {
			page.Items = append(page.Items, reviewDecision{
				ID: row.ID, TicketNo: row.TicketNo, ContentKind: row.ContentKind, TargetRevision: row.TargetRevision,
				Action: row.Action, Category: row.Category, Reason: row.Reason, CreatedAt: row.CreatedAt.Time,
			})
		}
		return reviewOutput(page, err)
	})
	Register(a, op("POST", adminReviews+"/{id}/moderate", "moderateReview"), one, func(ctx context.Context, in *decideInput) (*output[decisionReceipt], error) {
		return a.decideOne(ctx, in, true)
	})
	Register(a, op("POST", adminReviews+"/{id}/author-reveal", "revealReviewAuthor"), adminPolicy(revealPermission, ScopeResource), a.revealAuthor)
}

func (a *API) adminReview(ctx context.Context, id string) (reviews.Review, error) {
	r, err := reviewService(ctx, a.store.queries).One(ctx, "admin", id, "")
	if err == nil && !currentSession(ctx).allows(moderatePermission, reviewsScope(r.School, r.Campus)) {
		return reviews.Review{}, forbidden()
	}
	return r, err
}

func (a *API) revealAuthor(ctx context.Context, in *revealAuthorInput) (*output[sqlc.RevealReviewAuthorRow], error) {
	var author sqlc.RevealReviewAuthorRow
	err := a.audited(ctx, in.Body.value(), func(tx pgx.Tx) (auditEvent, error) {
		w := reviews.Writer{Tx: tx, Service: reviewService(ctx, sqlc.New(tx))}
		r, e := w.Lock(ctx, in.ID, "", true)
		if e != nil {
			return auditEvent{}, e
		}
		scope := reviewsScope(r.School, r.Campus)
		if !currentSession(ctx).allows(revealPermission, scope) {
			return auditEvent{}, forbidden()
		}
		author, e = w.Q.RevealReviewAuthor(ctx, r.ID)
		return auditEvent{action: "reviews.author.read", kind: "review", target: r.ID, scope: scope}, e
	})
	return reviewOutput(author, err)
}

func (a *API) decideOne(ctx context.Context, in *decideInput, direct bool) (*output[decisionReceipt], error) {
	result, err := a.decide(ctx, in.Key, globalScope, []taskRef{{ID: in.ID, ExpectedRevision: in.Body.ExpectedRevision}}, in.Body.Decision, direct)
	if err != nil {
		return nil, reviewError(err)
	}
	return reviewOutput(result[0], nil)
}

func (a *API) decide(ctx context.Context, key string, filter Scope, refs []taskRef, d moderation.Decision, direct bool) ([]decisionReceipt, error) {
	s := currentSession(ctx)
	d.Reason = strings.TrimSpace(d.Reason)
	if d.Reason == "" && !s.IsSuperAdmin {
		return nil, invalid()
	}
	tasks := make([]moderation.Task, len(refs))
	action := "moderation.decide"
	if direct {
		action = "reviews.moderate"
	}
	opts := replayOptions{pool: a.Pool(), scope: action + ":" + s.ID, key: key, request: struct {
		Scope    Scope
		Items    []taskRef
		Decision moderation.Decision
	}{filter, refs, d}}
	// Re-resolve every resource even on replay. The idempotency table grants no access.
	var review reviews.Review
	opts.authorize = func(tx pgx.Tx) error {
		if direct {
			w := reviews.Writer{Tx: tx, Service: reviewService(ctx, sqlc.New(tx))}
			var err error
			review, err = w.Lock(ctx, refs[0].ID, "", true)
			if err != nil {
				return err
			}
			if !s.allows(moderatePermission, reviewsScope(review.School, review.Campus)) {
				return forbidden()
			}
			return nil
		}
		for i, ref := range refs {
			t, e := a.authorizedTask(ctx, tx, ref.ID, filter)
			if e != nil {
				return e
			}
			tasks[i] = t
		}
		return nil
	}
	return run(ctx, opts, func(tx pgx.Tx) ([]decisionReceipt, error) {
		if direct {
			if refs[0].Expected != review.Revision {
				return nil, conflict()
			}
			kind := "review"
			if review.Kind == "reply" {
				kind = "review_reply"
			}
			id, e := moderation.Enqueue(ctx, tx, sqlc.QueueTaskParams{Module: "reviews", Sid: review.SchoolID, Campus: review.CampusID, Kind: kind, Target: review.ID, Revision: review.Revision})
			if e != nil {
				return nil, e
			}
			tasks[0], e = moderation.Get(ctx, tx, id)
			if e != nil {
				return nil, e
			}
		}
		for i, t := range tasks {
			if t.State != "waiting" || !direct && t.Revision != refs[i].Expected {
				return nil, conflict()
			}
		}
		if len(tasks) > 1 {
			byModule := map[string][]string{}
			modules := []string{}
			for _, t := range tasks {
				if _, exists := byModule[t.Module]; !exists {
					modules = append(modules, t.Module)
				}
				if !slices.Contains(byModule[t.Module], t.TargetID) {
					byModule[t.Module] = append(byModule[t.Module], t.TargetID)
				}
			}
			slices.Sort(modules)
			for _, mod := range modules {
				h := a.moduleHandler(mod)
				if h == nil {
					return nil, forbidden()
				}
				ids := byModule[mod]
				slices.Sort(ids)
				if err := h.LockTargets(ctx, tx, ids); err != nil {
					return nil, err
				}
			}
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
			targetRev, targetState, err := a.handlers[t.ContentKind].ApplyDecision(ctx, tx, t, d)
			if err != nil {
				return nil, err
			}
			if err := moderation.Complete(ctx, tx, t, d, s.ID); err != nil {
				return nil, err
			}
			event := auditEvent{action: action, kind: "moderation_task", target: t.ID, scope: moderationScope(t.School, t.Campus, t.Module), reason: d.Reason,
				after: map[string]any{"target_id": t.TargetID, "target_revision": t.TargetRevision, "action": d.Action, "category": d.Category}}
			if err := insertAudit(ctx, tx, s.ID, event); err != nil {
				return nil, err
			}
			out = append(out, decisionReceipt{TargetID: t.TargetID, TargetRevision: targetRev, TargetState: targetState, ID: t.ID, Revision: t.Revision + 1, State: "decided"})
		}
		return out, nil
	})
}
