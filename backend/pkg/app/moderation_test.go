package app

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
)

const taskList = "admin/moderation/tasks"
const reviewAdmin = "admin/reviews/"
const modePolicy = "default_moderation_mode"
const approve = `{"action":"approve","expected_revision":1}`

type duplicateHandler struct{ reviews.Handler }

func (duplicateHandler) Capability() string { return "duplicate" }
func (duplicateHandler) Register(*API)      {}
func TestModerationDuplicateHandler(t *testing.T) {
	if _, err := New(duplicateHandler{}).Build(Config{}, nil); err == nil || !strings.Contains(err.Error(), "duplicate or empty moderation content kind") {
		t.Fatal(err)
	}
}
func (f reviewFixture) waiting() []moderation.Task {
	return decode[taskPage](f.root.t, f.root.do("GET", taskList+"?state=waiting", "", 200)).Items
}
func decisionPath(id string) string { return taskList + "/" + id + "/decisions" }
func (f reviewFixture) decision(id, action string) {
	f.root.t.Helper()
	f.root.do("POST", decisionPath(id), fmt.Sprintf(`{"expected_revision":1,"action":%q}`, action), 200)
}
func (f reviewFixture) auditAccess(enabled bool) {
	role := f.root.api.cfg.RuntimeRole
	if enabled {
		f.exec("GRANT INSERT ON platform.audit_logs TO " + role)
	} else {
		f.exec("REVOKE INSERT ON platform.audit_logs FROM " + role)
	}
}

func TestModerationModesAndAtomicity(t *testing.T) {
	f := reviewClients(t)
	m, root := f.member, f.root
	published := f.post()
	if len(f.waiting()) != 0 {
		t.Fatal("unexpected task")
	}
	f.policy(modePolicy, `"pending"`, 0)
	pending := f.post()
	if pending.State != "pending" {
		t.Fatal(pending)
	}
	m.do("GET", "reviews/"+pending.ShortCode, "", 404)
	tasks := f.waiting()
	if len(tasks) != 1 || tasks[0].TargetID != pending.ID || tasks[0].ContentKind != "review" || !regexp.MustCompile(`^RV[0-9]{12}$`).MatchString(tasks[0].TicketNo) {
		t.Fatal(tasks)
	}
	task := tasks[0]
	path := decisionPath(task.ID)
	root.do("POST", path, `{"expected_revision":2,"action":"approve"}`, 409)
	root.do("POST", path, `{"expected_revision":1,"action":"unknown"}`, 422)
	root.headers = map[string]string{"Idempotency-Key": "decision-key"}
	f.auditAccess(false)
	root.do("POST", path, approve, 500)
	f.count(1, "SELECT count(*) FROM core.reviews WHERE id=$1 AND state='pending' AND revision=1", pending.ID)
	f.count(1, "SELECT count(*) FROM platform.moderation_tasks WHERE id=$1 AND state='waiting' AND revision=1", task.ID)
	f.count(0, "SELECT count(*) FROM platform.moderation_decisions")
	f.count(0, "SELECT count(*) FROM platform.idempotency_replays WHERE idempotency_key='decision-key'")
	f.auditAccess(true)
	root.do("POST", path, approve, 200)
	root.do("POST", path, approve, 200)
	root.do("POST", path, `{"expected_revision":1,"action":"hide"}`, 409)
	root.headers = nil
	root.do("POST", path, approve, 409)
	f.count(1, "SELECT count(*) FROM platform.moderation_decisions WHERE task_id=$1 AND action='approve'", task.ID)
	f.count(1, "SELECT count(*) FROM platform.audit_logs WHERE target_id=$1 AND action='moderation.decide'", task.ID)
	if err := testpg.VerifyAuditImmutability(t.Context(), m.api.Pool()); err != nil {
		t.Fatal(err)
	}
	m.do("GET", "reviews/"+pending.ShortCode, "", 200)
	f.policy(modePolicy, `"flagged"`, 1)
	flagged := f.post()
	if flagged.State != "flagged" {
		t.Fatal(flagged)
	}
	m.do("GET", "reviews/"+flagged.ShortCode, "", 404)
	post := "reviews/" + published.ShortCode
	reply := decode[reviews.Review](t, m.do("POST", post+"/replies", `{"body":"held reply"}`, 200))
	app := decode[reviews.ActionResult](t, m.do("POST", post+"/actions", `{"action":"append","body":"held append"}`, 200))
	if reply.State != "flagged" || app.State != "pending" || app.TaskID == "" {
		t.Fatal(reply, app)
	}
	before := m.do("GET", post, "", 200)
	if strings.Contains(before.Body.String(), "held") {
		t.Fatal(before.Body)
	}
	tasks = f.waiting()
	if len(tasks) != 3 || tasks[1].ContentKind != "review_reply" || tasks[2].ContentKind != "review_append" {
		t.Fatal(tasks)
	}
	preview := decode[moderation.TaskDetail](t, root.do("GET", taskList+"/"+app.TaskID, "", 200))
	if preview.Preview.Body != "held append" {
		t.Fatal(preview)
	}
	summary := decode[moderationSummary](t, root.do("GET", "admin/moderation/summary", "", 200))
	if summary.Waiting != 3 || summary.Decided != 1 {
		t.Fatal(summary)
	}
	batch := fmt.Sprintf(`{"items":[{"id":%q,"expected_revision":1},{"id":%q,"expected_revision":1},{"id":%q,"expected_revision":1}],"action":"approve"}`, tasks[0].ID, tasks[1].ID, tasks[2].ID)
	root.do("POST", taskList+"/batch", strings.Replace(batch, `"expected_revision":1`, `"expected_revision":2`, 1), 409)
	if len(f.waiting()) != 3 {
		t.Fatal("partial decision")
	}
	root.do("POST", taskList+"/batch", batch, 200)
	if len(f.waiting()) != 0 {
		t.Fatal("queue not drained")
	}
	m.headers = map[string]string{"If-None-Match": before.Header().Get("ETag")}
	d := decode[reviews.ReviewDetail](t, m.do("GET", post, "", 200))
	if d.ReplyCount != 1 || len(d.Replies) != 1 || len(d.Appends) != 1 {
		t.Fatal(d)
	}
	root.do("POST", reviewAdmin+reply.ID+"/moderate", `{"action":"hide","expected_revision":2}`, 200)
	d = decode[reviews.ReviewDetail](t, m.do("GET", post, "", 200))
	if d.ReplyCount != 0 || len(d.Replies) != 0 {
		t.Fatal(d)
	}
}

func TestModerationRequestsAndReports(t *testing.T) {
	f := reviewClients(t)
	r := f.post()
	path := "reviews/" + r.ShortCode
	adminPath := reviewAdmin + r.ID + "/moderate"
	action := func(c client, payload string) string {
		return decode[reviews.ActionResult](t, c.do("POST", path+"/actions", payload, 200)).TaskID
	}
	f.root.do("POST", path+"/actions", `{"action":"report","reason":"why"}`, 422)
	id := action(f.root, `{"action":"report","category":"spam","reason":"rule"}`)
	summary := decode[moderationSummary](t, f.root.do("GET", "admin/moderation/summary?school=east&campus=main", "", 200))
	if summary.ByCategory["spam"] != 1 {
		t.Fatal(summary)
	}
	for query, want := range map[string]int{"category=spam&q=RULE": 1, "category=other": 0, "q=unknown": 0, "q=" + r.ShortCode: 1} {
		if page := decode[taskPage](t, f.root.do("GET", taskList+"?"+query, "", 200)); len(page.Items) != want {
			t.Fatal(query, page)
		}
	}
	f.decision(id, "hide")
	f.member.do("GET", path, "", 404)
	id = action(f.member, `{"action":"appeal","reason":"please check"}`)
	f.decision(id, "restore")
	f.member.do("GET", path, "", 200)
	id = action(f.member, `{"action":"request_edit","body":"proposal"}`)
	if got := decode[moderation.TaskDetail](t, f.root.do("GET", taskList+"/"+id, "", 200)); got.Preview.ProposedBody != "proposal" {
		t.Fatal(got)
	}
	f.decision(id, "approve")
	if got := decode[reviews.ReviewDetail](t, f.member.do("GET", path, "", 200)); got.Body != "proposal" {
		t.Fatal(got)
	}
	id = action(f.member, `{"action":"request_delete","reason":"test"}`)
	f.decision(id, "approve")
	f.member.do("GET", path, "", 404)
	f.root.do("POST", adminPath, `{"action":"restore","expected_revision":1}`, 409)
	f.root.do("POST", adminPath, `{"action":"restore","expected_revision":5}`, 200)
	id = action(f.root, `{"action":"report","category":"other","reason":"rule"}`)
	f.decision(id, "remove")
	f.member.do("GET", path, "", 404)
	f.count(6, "SELECT count(*) FROM platform.moderation_decisions WHERE target_id=$1", r.ID)
	history := reviewAdmin + r.ID + "/decisions?limit=3"
	first := decode[decisionPage](t, f.root.do("GET", history, "", 200))
	if len(first.Items) != 3 || first.Items[0].Action != "remove" || first.NextID == "" {
		t.Fatal(first)
	}
	second := decode[decisionPage](t, f.root.do("GET", history+"&before_id="+first.NextID, "", 200))
	if len(second.Items) != 3 || second.Items[2].Category != "spam" || second.NextID != "" || second.Items[0].ID >= first.NextID {
		t.Fatal(second)
	}
}

func TestModerationPrivacyAndRevocation(t *testing.T) {
	f := reviewClients(t)
	root, operator := f.root, f.member
	identity := decode[Principal](t, operator.do("GET", "auth/session", "", 200))
	r := f.post()
	path := "reviews/" + r.ShortCode
	report := decode[reviews.ActionResult](t, root.do("POST", path+"/actions", `{"action":"report","category":"spam","reason":"test"}`, 200))
	taskPath := taskList + "/" + report.TaskID
	for _, endpoint := range []string{path, reviewList, reviewAdmin + r.ID, "admin/reviews", taskList, taskPath} {
		data := root.do("GET", endpoint, "", 200).Body.String()
		for _, secret := range []string{"author_id", "username", "display_name", "avatar_url", "reporter_id", identity.ID, identity.Username, identity.DisplayName, `"author":`} {
			if strings.Contains(data, secret) {
				t.Fatal(endpoint, secret, data)
			}
		}
	}
	reveal := reviewAdmin + r.ID + "/author-reveal"
	operator.do("POST", reveal, `{"reason":"check"}`, 403)
	const scope = `,"school":"east","campus":"main","module":"reviews"`
	const filter = "?school=east&campus=main"
	role := root.createRole("moderator", moderatePermission)
	binding := root.grant("member", role, scope)
	operator.do("POST", reveal, `{"reason":"check"}`, 403)
	operator.do("GET", taskList, "", 403)
	operator.do("GET", taskList+filter, "", 200)
	operator.do("GET", taskPath, "", 200)
	operator.do("GET", "admin/reviews"+filter, "", 200)
	operator.do("GET", "admin/reviews?school=east&campus=south", "", 403)
	operator.do("GET", taskList+"?school=west&campus=main", "", 403)
	operator.do("POST", decisionPath(report.TaskID), approve, 422)
	revealRole := root.createRole("auditor", revealPermission)
	root.grant("member", revealRole, scope+`,"group_id":"group"`)
	operator.do("POST", reveal, `{"reason":"test"}`, 403)
	root.grant("member", revealRole, scope)
	operator.do("POST", reveal, `{"reason":" "}`, 422)
	f.auditAccess(false)
	blocked := operator.do("POST", reveal, `{"reason":"test"}`, 500)
	if strings.Contains(blocked.Body.String(), identity.ID) {
		t.Fatal(blocked.Body)
	}
	f.auditAccess(true)
	for i, c := range []client{root, operator} {
		body := `{"reason":"investigation"}`
		if i == 0 {
			body = "{}"
		}
		w := c.do("POST", reveal, body, 200)
		author := decode[sqlc.RevealReviewAuthorRow](t, w)
		if w.Header().Get("Cache-Control") != "no-store" || author.UserID != identity.ID || author.Username != identity.Username || author.DisplayName != identity.DisplayName {
			t.Fatal(author)
		}
	}
	f.count(2, "SELECT count(*) FROM platform.audit_logs WHERE action='reviews.author.read' AND school='east' AND campus='main' AND module='reviews' AND group_id='*' AND target_id=$1", r.ID)
	for _, location := range []struct{ school, campus string }{{"east", "south"}, {"west", "north"}} {
		page := decode[catalog.CoursesPage](t, root.do("GET", "schools/"+location.school+"/courses?campus="+location.campus, "", 200))
		terms := decode[[]reviews.Term](t, root.do("GET", "schools/"+location.school+"/terms", "", 200))
		other := reviewFixture{root: root, member: operator, course: page.Items[0], terms: terms}
		target := decode[reviews.Review](t, operator.do("POST", "schools/"+location.school+"/reviews", other.body(), 200))
		bad := reviewAdmin + target.ID
		operator.do("GET", bad, "", 403)
		operator.do("GET", bad+"/decisions", "", 403)
		operator.do("POST", bad+"/author-reveal", `{"reason":"bad"}`, 403)
		operator.do("POST", bad+"/moderate", `{"action":"hide","expected_revision":1,"reason":"bad"}`, 403)
		ticket := decode[reviews.ActionResult](t, root.do("POST", "reviews/"+target.ShortCode+"/actions", `{"action":"report","reason":"bad","category":"spam"}`, 200))
		operator.do("GET", taskList+"/"+ticket.TaskID, "", 403)
		operator.do("POST", decisionPath(ticket.TaskID), `{"action":"hide","expected_revision":1,"reason":"bad"}`, 403)
		operator.do("POST", taskList+"/batch"+filter, fmt.Sprintf(`{"items":[{"id":%q,"expected_revision":1}],"action":"hide","reason":"bad"}`, ticket.TaskID), 403)
	}
	operator.headers = map[string]string{"Idempotency-Key": "auth-before-replay"}
	const decide = `{"action":"hide","expected_revision":1,"reason":"valid"}`
	operator.do("POST", decisionPath(report.TaskID), decide, 200)
	// Keep the permission on another campus, forcing replay to recheck the resource.
	root.grant("member", role, `,"school":"east","campus":"south","module":"reviews"`)
	root.do("DELETE", "admin/bindings/"+binding, "", 204)
	operator.do("POST", decisionPath(report.TaskID), decide, 403)
	operator.do("GET", taskPath, "", 403)
	operator.do("GET", reviewAdmin+r.ID, "", 403)
	operator.do("GET", reviewAdmin+r.ID+"/decisions", "", 403)
}
