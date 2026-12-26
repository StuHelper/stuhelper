package app

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/domains/admin"
	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/StuHelper/stuhelper/backend/internal/domains/community"
	"github.com/StuHelper/stuhelper/backend/internal/domains/feedback"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
)

func (f reviewFixture) appealReviewer() client {
	f.root.t.Helper()
	reviewer, _ := addLocalUser(f.root.t, f.owner, f.root.api, "reviewer", "Independent Reviewer")
	f.root.grant("reviewer", f.root.createRole("appeal_review", "moderation.decide"), `,"school":"east"`)
	return reviewer
}
func (c client) decideAppeal(task, action string) {
	c.t.Helper()
	c.do("POST", decisionPath(task), fmt.Sprintf(`{"action":%q,"reason":"Independent review","expected_revision":1}`, action), 200)
}

func TestWave2WP11ContentPolicy(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	root, m := f.root, f.member
	const base = "admin/moderation/policies/"
	const east = base + "east/"
	const kind = "community_post"
	const globalRule = `{"content_kind":"*","action":"refer"}`
	m.do("POST", east+"rules", globalRule, 403)
	root.headers = map[string]string{"Idempotency-Key": "create-global-rule"}
	for range 2 {
		root.do("POST", base+"*/rules", globalRule, 200)
	}
	root.headers = nil
	root.do("POST", east+"rules", `{"content_kind":"*","action":"reject"}`, 200)
	local := decode[moderation.ContentPolicyEntry](t, root.do("POST", east+"rules", `{"content_kind":"community_post","action":"allow"}`, 200))
	if rules := decode[[]moderation.ContentPolicyEntry](t, root.do("GET", east+"rules", "", 200)); len(rules) != 2 {
		t.Fatal(rules)
	}
	root.do("POST", base+"*/terms", `{"content_kind":"*","term":"  HaZaRd  ","match_mode":"contains","action":"reject"}`, 200)
	term := decode[moderation.ContentPolicyEntry](t, root.do("POST", east+"terms", `{"content_kind":"community_post","term":"manual","match_mode":"exact","action":"refer"}`, 200))
	for _, tc := range []struct {
		school, kind, title, body, action, scope string
		matches                                  int
	}{
		{"west", kind, "", "manual", "refer", "*", 0},
		{"east", "community_comment", "", "clear", "reject", "east", 0},
		{"east", kind, "", "manual notes", "allow", "east", 0},
		{"east", kind, "", " MANUAL ", "refer", "east", 1},
		{"east", kind, "a Hazard!", "Manual", "reject", "east", 2},
	} {
		d, err := moderation.EvaluateContentPolicy(t.Context(), root.api.Queries(), tc.school, tc.kind, "published", tc.title, tc.body)
		if err != nil || d.Rule == nil || d.Rule.School != tc.scope || d.Action != tc.action || len(d.Matches) != tc.matches {
			t.Fatal(tc, d, err)
		}
	}
	const sample = `{"content_kind":"community_post","title":"hazard","body":"manual"}`
	preview := decode[moderation.ContentPolicyDecision](t, root.do("POST", east+"preview", sample, 200))
	if preview.Action != "reject" || preview.Reason != "term" || len(preview.Matches) != 2 || preview.Rule == nil || preview.Rule.ID != local.ID {
		t.Fatal(preview)
	}
	f.count(5, `SELECT count(*) FROM platform.audit_logs WHERE target_type IN ('moderation_rule','moderation_term')`)
	f.count(0, `SELECT count(*) FROM platform.moderation_tasks WHERE module='community'`)
	const create = `{"zone":"square","channel":"campus","title":"Notice","body":`
	m.do("POST", posts, create+`"HAZARD!"}`, 422)
	f.count(0, `SELECT count(*) FROM core.community_posts WHERE title='Notice'`)
	pending := decode[community.CommunityReceipt](t, m.do("POST", posts, create+`"manual"}`, 200))
	if pending.State != "pending" || pending.Task == "" {
		t.Fatal(pending)
	}
	ok := decode[community.CommunityReceipt](t, m.do("POST", posts, create+`"Clear"}`, 200))
	if ok.State != "published" {
		t.Fatal(ok)
	}
	m.do("POST", "community/posts/"+ok.Code+"/comments", `{"body":"clear"}`, 422)
	m.do("PATCH", "community/posts/"+ok.Code, `{"expected_revision":1,"title":"Hazard"}`, 422)
	const update = `{"content_kind":"community_post","action":"refer","expected_revision":1}`
	root.do("PUT", east+"rules/"+local.ID, update, 200)
	root.do("PUT", east+"rules/"+local.ID, update, 409)
	root.do("PUT", east+"terms/"+term.ID, `{"content_kind":"community_post","action":"reject","match_mode":"contains","term":"manual","expected_revision":1}`, 200)
	root.do("GET", east+"terms", "", 200)
	root.headers = map[string]string{"Idempotency-Key": "delete-once-rule"}
	for range 2 {
		root.do("DELETE", east+"rules/"+local.ID, `{"expected_revision":2}`, 200)
	}
	root.headers = nil
	root.do("DELETE", east+"terms/"+term.ID, `{"expected_revision":2}`, 200)
	f.count(9, `SELECT count(*) FROM platform.audit_logs WHERE target_type IN ('moderation_rule','moderation_term')`)
	root.grant("member", root.createRole("configure_east", "moderation.configure"), `,"school":"east"`)
	m.do("POST", east+"preview", sample, 200)
	m.do("GET", base+"*/rules", "", 403)
	m.do("POST", base+"west/preview", sample, 403)
	f.auditAccess(false)
	root.do("POST", east+"rules", `{"content_kind":"community_post","action":"refer"}`, 500)
	f.auditAccess(true)
	f.count(1, `SELECT count(*) FROM platform.moderation_rules WHERE school_slug='east'`)
}

func TestWave2WP11RecusalAndSingleAppeal(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m, root, reviewer := f.member, f.root, f.appealReviewer()
	root.grant("member", root.createRole("post_decisions", "community.moderate", "moderation.decide"), `,"school":"east"`)
	root.do("POST", "admin/moderation/policies/east/rules", `{"content_kind":"community_post","action":"refer"}`, 200)
	p := decode[community.CommunityReceipt](t, m.do("POST", posts, square+"}", 200))
	req := "community/posts/" + p.Code + "/requests"
	direct := "admin/community/posts/" + p.ID + "/moderate"
	const self = `{"action":"approve","reason":"self","expected_revision":1}`
	m.do("POST", decisionPath(p.Task), self, 403)
	m.do("POST", taskList+"/batch?school=east", fmt.Sprintf(`{"items":[{"id":%q,"expected_revision":1}],"action":"approve","reason":"self"}`, p.Task), 403)
	f.count(0, `SELECT count(*) FROM platform.moderation_decisions WHERE target_id=$1`, p.ID)
	f.decision(p.Task, "approve")
	root.do("POST", direct, `{"action":"remove","expected_revision":2}`, 200)
	m.do("POST", direct, `{"action":"restore","expected_revision":3,"reason":"self"}`, 403)
	const appeal = `{"kind":"appeal","reason":"Reconsider"}`
	a := decode[community.CommunityReceipt](t, m.do("POST", req, appeal, 200))
	m.do("POST", req, appeal, 409)
	f.count(1, `SELECT count(*) FROM platform.moderation_tasks t JOIN platform.moderation_decisions d ON t.appeal_decision_id=d.id
        JOIN identity.users u ON u.id=d.actor_id WHERE t.id=$1 AND d.target_id=t.target_id AND d.action='remove'
        AND d.applied_revision=3 AND u.username='admin' AND d.adverse`, a.Task)
	root.do("POST", decisionPath(a.Task), approve, 403)
	root.do("POST", taskList+"/batch", fmt.Sprintf(`{"items":[{"id":%q,"expected_revision":1}],"action":"reject"}`, a.Task), 403)
	root.do("POST", direct, `{"action":"restore","expected_revision":3}`, 403)
	msg := "moderation/appeals/" + a.Task + "/messages"
	const evidence = `{"body":"Additional evidence"}`
	reviewer.do("POST", msg, evidence, 404)
	replay := m
	replay.headers = map[string]string{"Idempotency-Key": "single-appeal-message"}
	for range 2 {
		replay.do("POST", msg, evidence, 200)
	}
	detail := decode[moderation.TaskDetail](t, reviewer.do("GET", taskList+"/"+a.Task, "", 200))
	if detail.AppealDecisionID == "" || len(detail.Messages) != 1 || detail.Messages[0].Body != "Additional evidence" || detail.Revision != 2 {
		t.Fatal(detail)
	}
	reviewer.do("POST", decisionPath(a.Task), self, 409)
	reviewer.do("POST", decisionPath(a.Task), `{"action":"reject","reason":"Insufficient evidence","expected_revision":2}`, 200)
	m.do("POST", msg, evidence, 409)
	m.do("POST", req, appeal, 409)
	root.do("POST", direct, `{"action":"restore","expected_revision":3}`, 200)
	const report = `{"kind":"report","reason":"Report content"}`
	first := decode[community.CommunityReceipt](t, root.do("POST", req, report, 200))
	m.do("POST", decisionPath(first.Task), `{"action":"reject","expected_revision":1,"reason":"self"}`, 403)
	root.do("POST", req, report, 409)
	f.decision(first.Task, "reject")
	root.do("POST", req, report, 409)
	edit := decode[community.CommunityReceipt](t, m.do("PATCH", "community/posts/"+p.Code, `{"body":"Changed","expected_revision":4}`, 200))
	f.decision(edit.Task, "approve")
	second := decode[community.CommunityReceipt](t, root.do("POST", req, report, 200))
	f.decision(second.Task, "approve")
	a2 := decode[community.CommunityReceipt](t, m.do("POST", req, appeal, 200))
	root.do("POST", decisionPath(a2.Task), approve, 403)
	reviewer.decideAppeal(a2.Task, "approve")
	f.count(2, `SELECT count(DISTINCT appeal_decision_id) FROM platform.moderation_tasks WHERE target_id=$1`, p.ID)
}

func TestWave2WP11OwnerRequestRecusal(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"review_withdraw_request", "review_delete_request", "resource_delete_request"} {
		t.Run(kind, func(t *testing.T) {
			f := reviewClients(t)
			m, reviewer := f.member, f.appealReviewer()
			f.root.grant("member", f.root.createRole("owner_decisions", "moderation.decide"), `,"school":"east"`)
			var id, task string
			if kind == "resource_delete_request" {
				draft, _ := f.resourceDraft(m)
				id = draft.ID
				sub := decode[resourceResult](t, m.do("POST", "resources/"+id+"/submit", rev1, 200))
				f.decision(sub.Task, "approve")
				task = decode[resourceResult](t, m.do("POST", "resources/"+id+"/requests", `{"kind":"delete_request","reason":"Duplicate"}`, 200)).Task
			} else {
				r := f.post()
				id = r.ID
				f.exec("UPDATE core.reviews SET published_at=now()-interval '31 minutes' WHERE id=$1", id)
				action := "delete"
				if kind == "review_withdraw_request" {
					action = "withdraw"
				}
				task = decode[reviews.ActionResult](t, m.do("POST", "reviews/"+r.ShortCode+"/actions", fmt.Sprintf(`{"action":%q,"expected_revision":1}`, action), 200)).TaskID
			}
			m.do("POST", decisionPath(task), `{"action":"approve","reason":"Self","expected_revision":1}`, 403)
			m.do("POST", taskList+"/batch?school=east", fmt.Sprintf(`{"items":[{"id":%q,"expected_revision":1}],"action":"approve","reason":"Self"}`, task), 403)
			f.count(1, "SELECT count(*) FROM platform.moderation_tasks WHERE id=$1 AND content_kind=$2 AND state='waiting' AND revision=1", task, kind)
			reviewer.decideAppeal(task, "approve")
			f.count(1, "SELECT count(*) FROM platform.moderation_tasks WHERE id=$1 AND state='decided'", task)
			switch kind {
			case "review_withdraw_request":
				f.count(1, "SELECT count(*) FROM core.reviews WHERE id=$1 AND state='withdrawn'", id)
			case "review_delete_request":
				f.count(1, "SELECT count(*) FROM core.reviews WHERE id=$1 AND state='removed'", id)
			case "resource_delete_request":
				f.count(1, "SELECT count(*) FROM core.resources WHERE id=$1 AND state='removed'", id)
			}
		})
	}
}

func TestWave2WP11AdminReasonRequired(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	root, m := f.root, f.member
	role := root.createRole("content_operator", "reviews.moderate", "resources.moderate", "moderation.configure")
	root.grant("member", role, `,"school":"east"`)
	r := f.post()
	draft, _ := f.resourceDraft(m)
	sub := decode[resourceResult](t, m.do("POST", "resources/"+draft.ID+"/submit", rev1, 200))
	f.decision(sub.Task, "approve")
	for _, tc := range []struct{ path, body string }{
		{reviewAdmin + r.ID + "/reassign", fmt.Sprintf(`{"target_id":%q,"term_id":%q,"expected_revision":1,"reason":"  "}`, r.TargetID, r.TermID)},
		{"admin/moderation/policies/east/rules", `{"content_kind":"review","action":"refer","reason":"  "}`},
		{"admin/moderation/policies/east/terms", `{"content_kind":"review","action":"reject","term":"example","match_mode":"exact"}`},
		{"admin/resources/" + draft.ID + "/moderate", `{"action":"hide","expected_revision":3,"reason":"  "}`},
	} {
		m.do("POST", tc.path, tc.body, 422)
		root.do("POST", tc.path, tc.body, 200)
	}
}

func TestWave2WP11TeacherRecusal(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	teacher := decode[catalog.Teacher](t, f.root.do("POST", "admin/schools/east/teachers", `{"name":"Instructor"}`, 200))
	f.root.do("PUT", "admin/schools/east/teachers/"+teacher.ID+"/homepage-controls", `{"expected_revision":0,"page_visibility":"visible","independent":true,"rules":[{"field":{"field":"position"},"hidden":false,"override":{"text":"Professor"}}]}`, 200)
	uid := decode[Principal](t, f.root.do("GET", "auth/session", "", 200)).ID
	if err := f.root.api.RegisterVerifiedTeacherHook(&mockVerifiedTeacherExt{byUser: map[string]VerifiedTeacherInfo{uid: {Verified: true, TeacherIDs: []string{teacher.ID}}}}); err != nil {
		t.Fatal(err)
	}
	complaint := decode[catalog.TeacherHomepageSubmissionReceipt](t, f.member.do("POST", "schools/east/teachers/"+teacher.ShortCode+"/homepage/complaints", `{"category":"wrong_info","reason":"Incorrect title"}`, 200))
	for _, action := range []string{"approve", "reject", "hide"} {
		f.root.do("POST", decisionPath(complaint.TaskID), fmt.Sprintf(`{"expected_revision":1,"action":%q}`, action), 403)
	}
	f.appealReviewer().decideAppeal(complaint.TaskID, "reject")
}

func TestWave2WP11ReviewScreening(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	const rules = "admin/moderation/policies/east/"
	f.root.do("POST", rules+"terms", `{"content_kind":"review","term":"synthetic","match_mode":"contains","action":"reject"}`, 200)
	f.member.do("POST", reviewList, f.body(), 422)
	post := decode[reviews.Review](t, f.member.do("POST", reviewList, strings.Replace(f.body(), "Synthetic", "Other", 1), 200))
	f.root.do("POST", rules+"rules", `{"content_kind":"review_reply","action":"refer"}`, 200)
	reply := decode[reviews.Review](t, f.root.do("POST", "reviews/"+post.ShortCode+"/replies", `{"body":"reply"}`, 200))
	if reply.State != "pending" {
		t.Fatal(reply)
	}
	task := f.waiting()[0]
	f.root.do("POST", decisionPath(task.ID), approve, 403)
	f.appealReviewer().decideAppeal(task.ID, "approve")
}

func TestWave2WP11CommunityImageRetention(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	job, queues := (&community.Extension{}).PeriodicJobs()
	if len(job) != 1 || job[0] == nil || len(queues) != 0 {
		t.Fatal("missing image reaper")
	}
	var assets []string
	for i, days := range []int{30, 29, 45} {
		asset := communityImage(t, f.member, fmt.Sprintf("%s-retention-%d", png, i), 200)
		assets = append(assets, asset)
		p := decode[community.CommunityReceipt](t, f.member.do("POST", posts, square+fmt.Sprintf(`,"media_asset_ids":[%q]}`, asset), 200))
		f.root.do("POST", "admin/community/posts/"+p.ID+"/moderate", `{"action":"remove","expected_revision":1}`, 200)
		f.count(1, `SELECT count(*) FROM core.community_posts WHERE id=$1 AND removed_at IS NOT NULL`, p.ID)
		f.exec(`UPDATE core.community_posts SET removed_at=now()-make_interval(days=>$2::int) WHERE id=$1`, p.ID, days)
		if i == 2 {
			f.member.do("POST", "community/posts/"+p.Code+"/requests", `{"kind":"appeal","reason":"Check image"}`, 200)
		}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	jobs := f.root.api.River()
	queued, err := jobs.Insert(ctx, community.PruneCommunityImages{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.startNotifications()
	for {
		var status string
		var failures int
		if err := f.owner.QueryRow(ctx, `SELECT state,coalesce(cardinality(errors),0) FROM platform.river_job WHERE id=$1`, queued.Job.ID).Scan(&status, &failures); err != nil {
			t.Fatal(err)
		}
		if failures != 0 {
			t.Fatal(status, failures)
		}
		if status == "completed" {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err(), status)
		case <-time.After(20 * time.Millisecond):
		}
	}
	for i, asset := range assets {
		want, state := 1, "active"
		if i == 0 {
			want, state = 0, "deleted"
		}
		f.count(want, `SELECT count(*) FROM core.community_post_images WHERE media_asset_id=$1`, asset)
		f.count(1, `SELECT count(*) FROM core.media_assets a JOIN core.media_blobs b ON b.id=a.blob_id
            WHERE a.id=$1 AND a.state=$2 AND b.ref_count=$3`, asset, state, want)
	}
}

type wp11Mail struct {
	ticket, attachment string
	content            []byte
	reads, sends       int
	replyTo            string
}

func (*wp11Mail) Capability() string { return "test.wp11.mail" }
func (*wp11Mail) Register(*API)      {}
func (m *wp11Mail) ReadFeedbackAttachment(ctx context.Context, tx Tx, ticket, attachment string) ([]byte, error) {
	m.reads++
	if tx == nil || ctx.Err() != nil || ticket != m.ticket || attachment != m.attachment {
		return nil, fmt.Errorf("wrong attachment dispatch")
	}
	return m.content, nil
}
func (m *wp11Mail) SendReply(_ context.Context, msg FeedbackMailOutbound) (string, error) {
	m.sends++
	m.replyTo = msg.InReplyTo
	return "sent", nil
}
func TestWave2WP11Feedback(t *testing.T) {
	t.Parallel()
	mail := &wp11Mail{content: []byte("inbound evidence\x00")}
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true}, mail)
	root, m := client{t: t, api: api}, client{t: t, api: api}
	root.login("admin")
	m.login("member")
	m.do("POST", "auth/consents", defaultConsentsBody, 200)
	const base = "admin/feedback/tickets/"
	ingest := func(key string) feedback.AdminFeedbackDetail {
		t.Helper()
		id, created, err := IngestFeedbackEmail(t.Context(), api, FeedbackEmailInbound{DedupeKey: key, SenderEmail: "m@example.org", ExternalMessageID: "<" + key + "@example.org>", Subject: "Help", Body: "See file", Attachments: []FeedbackEmailAttachment{
			{Filename: "proof.txt", MimeType: "text/plain", Content: mail.content},
			{Filename: "blocked.txt", MimeType: "text/plain", Content: mail.content, Rejected: true},
		}})
		if err != nil || !created {
			t.Fatal(err)
		}
		return decode[feedback.AdminFeedbackDetail](t, root.do("GET", base+id, "", 200))
	}
	a, b := ingest("one"), ingest("two")
	mail.ticket, mail.attachment = a.ID, a.Messages[0].Attachments[0].ID
	path := base + a.ID
	att := "/attachments/" + mail.attachment
	m.do("GET", path+att, "", 403)
	root.do("GET", base+b.ID+att, "", 404)
	root.do("GET", path+"/attachments/"+a.Messages[0].Attachments[1].ID, "", 404)
	if mail.reads != 0 {
		t.Fatal("reader called before access and ownership checks")
	}
	w := root.do("GET", path+att, "", 200)
	if w.Body.String() != string(mail.content) || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment;") || mail.reads != 1 {
		t.Fatal(w.Header(), w.Body, mail.reads)
	}
	f := reviewFixture{root: root, owner: owner}
	f.count(0, `SELECT count(*) FROM core.media_assets WHERE module='feedback'`)
	asset := uploadAsset(t, m, "feedback_attachment", "note.txt", []byte("local"))
	local := decode[feedback.MemberFeedbackDetail](t, m.do("POST", "feedback/tickets", fmt.Sprintf(`{"category":"bug","subject":"Local","body":"Evidence","media_asset_ids":[%q]}`, asset), 200))
	if body := root.do("GET", base+local.ID+"/attachments/"+local.Messages[0].Attachments[0].ID, "", 200).Body.String(); body != "local" || mail.reads != 1 {
		t.Fatal(body, mail.reads)
	}
	replies := path + "/replies"
	replyBody := func(id string) string { return fmt.Sprintf(`{"body":"Thanks","reply_to_message_id":%q}`, id) }
	root.do("POST", replies, replyBody(b.Messages[0].ID), 404)
	opts := root
	opts.headers = map[string]string{"Idempotency-Key": "email-reply-once"}
	send := func() feedback.FeedbackMessage {
		return decode[feedback.FeedbackMessage](t, opts.do("POST", replies, replyBody(a.Messages[0].ID), 200))
	}
	original := send()
	if mail.replyTo != a.Messages[0].ID || original.DeliveryState != "sent" {
		t.Fatal(mail.replyTo, original)
	}
	root.do("POST", replies, replyBody(original.ID), 404)
	root.do("PATCH", path, `{"expected_revision":2,"state":"spam"}`, 200)
	root.do("POST", replies, `{"body":"new"}`, 409)
	if replay := send(); replay.ID != original.ID || replay.DeliveryState != "sent" || mail.sends != 1 {
		t.Fatal(replay, mail.sends)
	}
	f.count(1, `SELECT count(*) FROM platform.feedback_messages WHERE ticket_id=$1 AND direction='outbound'`, a.ID)
	f.count(1, `SELECT count(*) FROM platform.audit_logs WHERE action='feedback.ticket.reply' AND target_id=$1`, a.ID)
}

func TestWave2WP11AuditFilters(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	actor := decode[Principal](t, f.root.do("GET", "auth/session", "", 200)).ID
	member := decode[Principal](t, f.member.do("GET", "auth/session", "", 200)).ID
	// One timestamp spans page boundaries. The time interval is [from,until).
	f.exec(`INSERT INTO platform.audit_logs(actor_id,action,target_type,target_id,after_value,reason,school,created_at)
        SELECT CASE n WHEN 48 THEN $2::uuid ELSE $1::uuid END,
        CASE n WHEN 49 THEN 'other' ELSE 'fixture.action' END,
        CASE n WHEN 50 THEN 'other' ELSE 'fixture' END,
        CASE n WHEN 51 THEN 'other' ELSE 'record' END,'{}','fixture',
        CASE n WHEN 52 THEN 'west' ELSE 'east' END,
        '2026-01-01 00:00Z'::timestamptz+ CASE n WHEN 53 THEN interval '-1 second' WHEN 54 THEN interval '1 day' ELSE interval '0' END
        FROM generate_series(1,54) n`, actor, member)
	var want []string
	if err := f.owner.QueryRow(t.Context(), `SELECT array_agg(id::text ORDER BY created_at DESC,id DESC) FROM platform.audit_logs
        WHERE action='fixture.action' AND actor_id=$1 AND target_type='fixture' AND target_id='record'
        AND school='east' AND created_at='2026-01-01 00:00Z'`, actor).Scan(&want); err != nil || len(want) != 47 {
		t.Fatal(err, len(want))
	}
	const base = "admin/audit-logs?"
	q := url.Values{"school": {"east"}, "actor": {actor}, "action": {"fixture.action"}, "target_type": {"fixture"}, "target_id": {"record"}, "from": {"2026-01-01T00:00:00Z"}, "until": {"2026-01-02T00:00:00Z"}}
	f.member.do("GET", base+q.Encode(), "", 403)
	var got []string
	for i := 0; i < 4; i++ {
		page := decode[admin.Page](t, f.root.do("GET", base+q.Encode(), "", 200))
		for _, entry := range page.Items {
			got = append(got, entry.ID)
		}
		if page.Cursor == "" {
			break
		}
		q.Set("cursor", page.Cursor)
		if i == 0 {
			for k, v := range map[string]string{"actor": member, "target_type": "other", "target_id": "other", "action": "other", "school": "west", "from": "2025-01-01T00:00:00Z", "until": "2027-01-01T00:00:00Z"} {
				old := q.Get(k)
				q.Set(k, v)
				f.root.do("GET", base+q.Encode(), "", 422)
				q.Set(k, old)
			}
			q.Set("from", "2026-01-01T08:00:00+08:00")
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("unstable audit pages: got %v want %v", got, want)
	}
	f.root.do("GET", base+"from=2026-01-02T00:00:00Z&until=2026-01-01T00:00:00Z", "", 422)
	f.root.do("GET", base+"actor=bad", "", 422)
}
