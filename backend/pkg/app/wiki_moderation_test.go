package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/StuHelper/stuhelper/backend/internal/domains/overview"
	"github.com/jackc/pgx/v5"
)

const (
	wikiA        = "wiki.12345678-1234-5678-90ab-123456789abc"
	wikiB        = "wiki.12345678-1234-5678-90ab-123456789def"
	wikiSummary  = "admin/moderation/summary"
	wikiDecision = `{"action":"reject","reason":"reviewed","expected_revision":1}`
)

// The test adapter has no production capability, routes or content tables.
// It goes through the same dispatch, enqueue, authorization and audit as other modules.
type wikiTestHandler struct{}

func (wikiTestHandler) Capability() string     { return "test_wiki_moderation" }
func (wikiTestHandler) Register(*API)          {}
func (wikiTestHandler) Module() string         { return "wiki" }
func (wikiTestHandler) ContentKinds() []string { return []string{"wiki_submit", "wiki_report"} }
func (wikiTestHandler) KindSpecs() []ModerationKindSpec {
	return []ModerationKindSpec{
		{Kind: "wiki_submit", Module: "wiki", Actions: []string{"approve", "reject"}, BatchActions: []string{"reject"}},
		{Kind: "wiki_report", Module: "wiki", Actions: []string{"reject", "hide"}, BatchActions: []string{}},
	}
}
func (wikiTestHandler) LockTargets(context.Context, pgx.Tx, []string) error { return nil }
func (wikiTestHandler) LoadPreview(_ context.Context, _ pgx.Tx, task moderation.Task) (moderation.Preview, error) {
	return moderation.Preview{Title: task.Reason, State: task.State}, nil
}
func (wikiTestHandler) ApplyDecision(_ context.Context, _ pgx.Tx, task moderation.Task, _ moderation.Decision) (int32, string, error) {
	return task.TargetRevision + 1, "reviewed", nil
}

type wikiQueue struct {
	root, mod client
	uid       string
}

func wikiClients(t *testing.T) wikiQueue {
	t.Helper()
	api, _ := testAPI(t, Config{DevSeed: true, LocalAuth: true}, wikiTestHandler{})
	f := wikiQueue{root: client{t: t, api: api}, mod: client{t: t, api: api}}
	f.root.login("admin")
	f.uid = f.mod.login("member").ID
	return f
}

func (f wikiQueue) task(school, campus, group string) sqlc.QueueTaskParams {
	t := f.root.t
	t.Helper()
	arg := sqlc.QueueTaskParams{Module: "wiki", Kind: "wiki_submit", GroupID: group, Revision: 1, Reason: "submitted", Category: "spam"}
	if err := f.root.api.Pool().QueryRow(t.Context(), `SELECT s.id::text,coalesce(c.id::text,''),uuidv7()::text
 FROM core.schools s LEFT JOIN core.campuses c ON c.school_id=s.id AND c.slug=$2 WHERE s.slug=$1`, school, campus).Scan(&arg.Sid, &arg.Campus, &arg.Target); err != nil || (arg.Campus == "") != (campus == "") {
		t.Fatalf("location %s %s: %v", school, campus, err)
	}
	return arg
}

func (f wikiQueue) enqueue(arg sqlc.QueueTaskParams) (string, error) {
	ctx := f.root.t.Context()
	var id string
	err := pgx.BeginFunc(ctx, f.root.api.Pool(), func(tx pgx.Tx) error {
		var err error
		id, err = moderation.Enqueue(ctx, tx, arg)
		return err
	})
	return id, err
}

func (f wikiQueue) add(arg sqlc.QueueTaskParams) string {
	f.root.t.Helper()
	id, err := f.enqueue(arg)
	if err != nil {
		f.root.t.Fatal(err)
	}
	return id
}

func TestWikiTaskConstraints(t *testing.T) {
	t.Parallel()
	f := wikiClients(t)
	arg := f.task("east", "", wikiA)
	for _, group := range []string{"", "*", strings.TrimPrefix(wikiA, "wiki."), strings.ToUpper(wikiA), wikiA + "f", "wiki.invalid"} {
		bad := arg
		bad.GroupID = group
		_, err := f.enqueue(bad)
		wikiExpectConstraint(t, err, "23514", "moderation_task_group_shape")
	}
	bad := arg
	bad.Sid = ""
	_, err := f.enqueue(bad)
	wikiExpectConstraint(t, err, "23514", "moderation_task_group_shape")
	bad = arg
	bad.Module, bad.Kind = "reviews", "review"
	_, err = f.enqueue(bad)
	wikiExpectConstraint(t, err, "23514", "moderation_task_group_shape")

	arg.Kind = "wiki_report"
	arg.Payload = []byte(`{"revision_id":"one"}`)
	_, err = f.enqueue(arg)
	wikiExpectConstraint(t, err, "23514", "wiki_report_waiting")
	arg.Reporter = f.uid
	for _, payload := range []string{`{}`, `{"revision_id":""}`, `{"revision_id":"    "}`, `{"revision_id":null}`, `{"revision_id":3}`, `{"revision_id":{}}`} {
		bad = arg
		bad.Payload = []byte(payload)
		_, err = f.enqueue(bad)
		wikiExpectConstraint(t, err, "23514", "wiki_report_waiting")
	}
	id := f.add(arg)
	_, err = f.enqueue(arg)
	wikiExpectConstraint(t, err, "23505", "wiki_one_report_per_revision")
	other := arg
	other.Payload = []byte(`{"revision_id":"two"}`)
	f.add(other)
	other = arg
	other.Reporter = decode[appcore.Principal](t, f.root.do("GET", "auth/session", "", 200)).ID
	f.add(other)
	// Terminal reports may be redacted and no longer block another report.
	wikiExec(t, f.root.api.Pool(), "UPDATE platform.moderation_tasks SET state='failed',reporter_id=NULL,payload='{}' WHERE id=$1", id)
	f.add(arg)
}

func wikiScope(school, campus, group string) string {
	return fmt.Sprintf(`,"school":%q,"campus":%q,"module":"wiki","group_id":%q`, school, campus, group)
}

func TestWikiBindingShape(t *testing.T) {
	t.Parallel()
	f := wikiClients(t)
	role := f.root.createRole("test_wiki_bindings", moderationPermission)
	bare := strings.TrimPrefix(wikiA, "wiki.")
	for _, scope := range []string{
		wikiScope("*", "*", wikiA), wikiScope("east", "*", bare), wikiScope("east", "*", "editors"),
		wikiScope("east", "*", strings.ToUpper(wikiA)), wikiScope("east", "*", "wiki."+strings.ToUpper(bare)),
		wikiScope("east", "*", "wiki."+strings.ReplaceAll(bare, "-", "")),
		`,"module":"reviews","school":"east","group_id":"` + wikiA + `"`,
		`,"module":"*","school":"east","group_id":"` + wikiA + `"`,
		`,"module":"groups","school":"east","group_id":"wiki.bad"`,
		`,"module":"groups","school":"east","group_id":"WIKI.12345678-1234-5678-90ab-123456789abc"`,
	} {
		f.root.do("POST", "admin/bindings", fmt.Sprintf(`{"username":"member","role_id":%q%s}`, role, scope), 422)
	}
	for _, scope := range []string{`,"module":"*","group_id":"` + bare + `"`, `,"module":"groups","group_id":"` + bare + `"`, `,"module":"reviews","group_id":"editors"`} {
		f.root.grant("member", role, scope)
		f.mod.do("GET", taskList, "", 403)
		f.mod.do("GET", wikiSummary, "", 403)
	}
	f.root.grant("member", role, wikiScope("east", "*", wikiA))
	f.checkWiki("", 0)
	f.root.grant("member", role, wikiScope("*", "*", "*"))
	f.checkWiki("?school=west", 0)
}

func (f wikiQueue) checkWiki(query string, decided int64, ids ...string) {
	t := f.mod.t
	t.Helper()
	page := decode[appcore.TaskPage](t, f.mod.do("GET", taskList+query, "", 200))
	if len(page.Items) != len(ids) || page.NextID != "" {
		t.Fatalf("queue %q: %+v want %v", query, page, ids)
	}
	for _, task := range page.Items {
		if !slices.Contains(ids, task.ID) || task.Module != "wiki" || (task.GroupID != wikiA && task.GroupID != wikiB) {
			t.Fatalf("unauthorized task: %+v", task)
		}
	}
	s := decode[appcore.ModerationSummary](t, f.mod.do("GET", wikiSummary+query, "", 200))
	if s.Waiting != int64(len(ids))-decided || s.Decided != decided || s.Failed != 0 || s.ByCategory["spam"] != s.Waiting || s.ByCategory["other"] != 0 ||
		!slices.Equal(s.Modules, []string{"wiki"}) || len(s.Kinds) != 2 || s.Kinds[0].Kind != "wiki_report" || s.Kinds[1].Kind != "wiki_submit" {
		t.Fatalf("summary %q: %+v", query, s)
	}
}

func (f wikiQueue) checkOverview(query string, want int64) {
	t := f.mod.t
	t.Helper()
	resp := decode[overview.OverviewResponse](t, f.mod.do("GET", "admin/overview"+query, "", 200))
	if want == 0 && (len(resp.Cards) != 0 || resp.OldestPendingAt != nil) ||
		want != 0 && (len(resp.Cards) != 1 || resp.Cards[0].Key != "moderation.wiki" || resp.Cards[0].Count != want || resp.OldestPendingAt == nil) {
		t.Fatalf("overview %q: %+v want %d", query, resp, want)
	}
}

func wikiBatch(ids ...string) string {
	var items []string
	for _, id := range ids {
		items = append(items, fmt.Sprintf(`{"id":%q,"expected_revision":1}`, id))
	}
	return fmt.Sprintf(`{"items":[%s],"action":"reject","reason":"reviewed"}`, strings.Join(items, ","))
}

func TestWikiModerationScopes(t *testing.T) {
	t.Parallel()
	f := wikiClients(t)
	role := f.root.createRole("test_wiki_queue", moderationPermission)
	f.root.grant("member", f.root.createRole("test_overview", "admin.overview.read"), "")
	f.root.grant("member", role, wikiScope("east", "main", wikiA))
	f.checkWiki("", 0)
	f.checkOverview("", 0)
	first := f.add(f.task("east", "main", wikiA))
	var denied []string
	for _, arg := range []sqlc.QueueTaskParams{
		f.task("east", "main", wikiB), f.task("east", "south", wikiA), f.task("east", "", wikiA),
		f.task("west", "north", wikiA), f.task("east", "south", wikiB),
	} {
		arg.Category, arg.SearchText = "other", "outside"
		denied = append(denied, f.add(arg))
	}
	second := f.add(f.task("west", "north", wikiB))
	f.checkWiki("", 0, first)
	f.checkOverview("", 1)
	f.root.grant("member", role, wikiScope("west", "north", wikiB))
	f.checkWiki("", 0, first, second)
	f.checkWiki("?group_id="+wikiB, 0, second)
	f.checkWiki("?school=east", 0, first)
	f.checkOverview("", 2)
	f.checkOverview("?school=east", 1)
	for _, query := range []string{"?school=east&group_id=" + wikiB, "?school=west&campus=main", "?campus=south", "?module=reviews", "?group_id=editors"} {
		f.mod.do("GET", taskList+query, "", 403)
		f.mod.do("GET", wikiSummary+query, "", 403)
	}
	for _, query := range []string{"?q=outside", "?category=other", "?target_id=" + decode[moderation.TaskDetail](t, f.root.do("GET", taskList+"/"+denied[0], "", 200)).TargetID} {
		if got := decode[appcore.TaskPage](t, f.mod.do("GET", taskList+query, "", 200)); len(got.Items) != 0 || got.NextID != "" {
			t.Fatal(got)
		}
	}
	page := decode[appcore.TaskPage](t, f.mod.do("GET", taskList+"?limit=1", "", 200))
	if len(page.Items) != 1 || page.Items[0].ID != first || page.NextID != first {
		t.Fatal(page)
	}
	page = decode[appcore.TaskPage](t, f.mod.do("GET", taskList+"?limit=1&after_id="+page.NextID, "", 200))
	if len(page.Items) != 1 || page.Items[0].ID != second || page.NextID != "" {
		t.Fatal(page)
	}
	for _, id := range denied {
		f.mod.do("GET", taskList+"/"+id, "", 403)
		f.mod.do("POST", decisionPath(id), wikiDecision, 403)
		f.mod.do("POST", taskList+"/batch", wikiBatch(first, id), 403)
	}
	f.mod.do("POST", taskList+"/batch?group_id="+wikiA, wikiBatch(first, second), 403)
	f.checkWiki("", 0, first, second)
	f.mod.do("POST", taskList+"/batch", wikiBatch(first, second), 200)
	f.checkWiki("", 2, first, second)
	f.checkOverview("", 0)
}

func TestWikiModerationAccountAndRevocation(t *testing.T) {
	t.Parallel()
	f := wikiClients(t)
	ctx, p := t.Context(), f.root.api.Pool()
	role := f.root.createRole("wiki_reviewer", moderationPermission)
	f.root.grant("member", f.root.createRole("wiki_overview", "admin.overview.read"), "")
	binding := f.root.grant("member", role, wikiScope("east", "main", wikiA))
	done := f.add(f.task("east", "main", wikiA))
	waiting := f.add(f.task("east", "main", wikiA))
	f.checkWiki("", 0, done, waiting)
	f.checkOverview("", 2)
	detail := decode[moderation.TaskDetail](t, f.mod.do("GET", taskList+"/"+waiting, "", 200))
	if detail.GroupID != wikiA || detail.Preview.Title != "submitted" {
		t.Fatal(detail)
	}
	replay := f.mod
	replay.headers = map[string]string{"Idempotency-Key": "wiki-decision-once"}
	replay.do("POST", decisionPath(done), wikiDecision, 200)
	replay.do("POST", decisionPath(done), wikiDecision, 200)
	f.checkWiki("", 1, done, waiting)
	f.checkOverview("", 1)
	var count int
	if err := p.QueryRow(ctx, `SELECT count(*) FROM platform.audit_logs WHERE target_id=$1 AND actor_id=$2
 AND action='moderation.decide' AND module='wiki' AND school='east' AND campus='main' AND group_id=$3`, done, f.uid, wikiA).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}

	denied := func(status int) {
		t.Helper()
		f.mod.do("GET", taskList+"/"+waiting, "", status)
		f.mod.do("POST", decisionPath(waiting), wikiDecision, status)
		f.mod.do("POST", taskList+"/batch", wikiBatch(waiting), status)
		replay.do("POST", decisionPath(done), wikiDecision, status)
		// Exercise the SQL fence independent of cookie rejection, the Go scope
		// filter and any grants that might already have been read by middleware.
		q := sqlc.New(p)
		if rows, err := q.ModerationTasks(ctx, sqlc.ModerationTasksParams{ActorID: f.uid, AllModules: true, PageSize: 100}); err != nil || len(rows) != 0 {
			t.Fatal(rows, err)
		}
		if rows, err := q.ModerationSummary(ctx, sqlc.ModerationSummaryParams{ActorID: f.uid, AllModules: true}); err != nil || len(rows) != 0 {
			t.Fatal(rows, err)
		}
		if rows, err := q.CoreOverviewModerationStats(ctx, sqlc.CoreOverviewModerationStatsParams{ActorID: f.uid}); err != nil || len(rows) != 0 {
			t.Fatal(rows, err)
		}
	}
	wikiExec(t, p, "UPDATE identity.users SET status='closing',closure_effective_at=now()+interval '1 day' WHERE id=$1", f.uid)
	if page := decode[appcore.TaskPage](t, f.mod.do("GET", taskList, "", 200)); len(page.Items) != 0 || page.NextID != "" {
		t.Fatal(page)
	}
	if s := decode[appcore.ModerationSummary](t, f.mod.do("GET", wikiSummary, "", 200)); s.Waiting != 0 || s.Decided != 0 || len(s.ByCategory)+len(s.Modules)+len(s.Kinds) != 0 {
		t.Fatal(s)
	}
	f.checkOverview("", 0)
	denied(403)

	// Once the deadline passes the existing authentication layer rejects the
	// cookie, even if the finalizer hasn't removed the bindings yet.
	wikiExec(t, p, "UPDATE identity.users SET closure_effective_at=now()-interval '1 second' WHERE id=$1", f.uid)
	for _, path := range []string{taskList, wikiSummary, "admin/overview"} {
		f.mod.do("GET", path, "", 401)
	}
	denied(401)
	wikiExec(t, p, "UPDATE identity.users SET status='active',closure_effective_at=NULL WHERE id=$1", f.uid)

	other := f.root.grant("member", role, `,"module":"reviews"`)
	f.root.do("DELETE", "admin/bindings/"+binding, "", 204)
	denied(403)
	if page := decode[appcore.TaskPage](t, f.mod.do("GET", taskList, "", 200)); len(page.Items) != 0 {
		t.Fatal(page)
	}
	if s := decode[appcore.ModerationSummary](t, f.mod.do("GET", wikiSummary, "", 200)); s.Waiting+s.Decided != 0 || !slices.Equal(s.Modules, []string{"reviews"}) || slices.ContainsFunc(s.Kinds, func(k ModerationKindSpec) bool { return k.Module != "reviews" }) {
		t.Fatal(s)
	}
	f.checkOverview("", 0)
	f.mod.do("GET", taskList+"?group_id="+wikiA, "", 403)
	f.mod.do("GET", wikiSummary+"?module=wiki", "", 403)
	f.root.do("DELETE", "admin/bindings/"+other, "", 204)
	denied(403)
	f.mod.do("GET", taskList, "", 403)
	f.mod.do("GET", wikiSummary, "", 403)
	f.checkOverview("", 0)
}

func TestWikiMixedBatchAndRevocationWhileLocked(t *testing.T) {
	t.Parallel()
	f := wikiClients(t)
	arg := f.task("east", "main", wikiA)
	id := f.add(arg)
	review := f.task("east", "main", "")
	review.Module, review.Kind = "reviews", "review"
	rid := f.add(review)
	for _, body := range []string{wikiBatch(id, rid), wikiBatch(rid, id)} {
		f.root.do("POST", taskList+"/batch", body, 422)
	}
	scope := decode[appcore.ModerationSummary](t, f.root.do("GET", wikiSummary+"?group_id="+wikiA, "", 200))
	if !slices.Equal(scope.Modules, []string{"wiki"}) || len(scope.Kinds) != 2 || scope.Waiting != 1 {
		t.Fatal(scope)
	}
	role := f.root.createRole("wiki_lock", moderationPermission)
	binding := f.root.grant("member", role, wikiScope("east", "main", wikiA))
	f.root.grant("member", role, wikiScope("east", "main", wikiB))
	ctx := t.Context()
	var status <-chan int
	err := pgx.BeginFunc(ctx, f.root.api.Pool(), func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT id FROM platform.moderation_tasks WHERE id=$1 FOR UPDATE", id); err != nil {
			return err
		}
		status = requestStatus(f.mod, "POST", decisionPath(id), wikiDecision)
		reviewFixture{root: f.root}.waitBlocked(tx, 1)
		_, err := tx.Exec(ctx, "DELETE FROM platform.role_bindings WHERE id=$1", binding)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := <-status; got != 403 {
		t.Fatal(got)
	}
	if page := decode[appcore.TaskPage](t, f.root.do("GET", taskList+"?state=waiting", "", 200)); len(page.Items) != 2 {
		t.Fatal(page)
	}
	f.checkWiki("", 0)
}
