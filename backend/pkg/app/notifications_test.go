package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/domains/community"
	"github.com/StuHelper/stuhelper/backend/internal/domains/media"
	"github.com/StuHelper/stuhelper/backend/internal/domains/notifications"
	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
	"github.com/jackc/pgx/v5"
)

const inbox = "notifications"
const unread = inbox + "/unread-count"
const prefs = inbox + "/preferences"

func notificationClients(t *testing.T) reviewFixture {
	t.Helper()
	f := reviewClients(t)
	jobs := f.root.api.River()
	if err := jobs.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := jobs.Stop(ctx); err != nil {
			t.Error(err)
		}
	})
	return f
}

// Wait for finalization, including jobs discarded by preference or dedup checks.
func (f reviewFixture) drainNotifications() {
	t := f.root.t
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		var pending string
		err := f.owner.QueryRow(ctx, `SELECT coalesce(string_agg(state::text||':'||coalesce(errors::text,''),','),'')
            FROM platform.river_job WHERE kind='deliver_notification' AND state<>'completed'`).Scan(&pending)
		if err != nil {
			t.Fatal(err)
		}
		if pending == "" {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal(pending)
		case <-tick.C:
		}
	}
}
func (f reviewFixture) notices(c client, filter string) []notifications.Notification {
	c.t.Helper()
	f.drainNotifications()
	w := c.do("GET", inbox+filter, "", 200)
	if !strings.Contains(w.Header().Get("Cache-Control"), "no-store") {
		c.t.Fatal(w.Header())
	}
	return decode[notifications.NotificationPage](c.t, w).Items
}

func findNotice(t *testing.T, items []notifications.Notification, key string, want int) notifications.Notification {
	t.Helper()
	var found notifications.Notification
	n := 0
	for _, item := range items {
		if string(item.TitleKey) == key {
			n++
			found = item
		}
	}
	if n != want {
		t.Fatalf("%s: got %d, want %d: %+v", key, n, want, items)
	}
	return found
}

func (f reviewFixture) reporter() client {
	c := client{t: f.root.t, api: f.root.api}
	f.exec(`INSERT INTO identity.users(username,display_name,password_hash) SELECT 'reporter','Reporter',password_hash FROM identity.users WHERE username='member'`)
	c.cookies = c.do("POST", "auth/login", `{"username":"reporter","password":"demo-member"}`, 204).Result().Cookies()
	c.do("POST", "auth/consents", `{"version":"2026-01"}`, 200)
	return c
}

func TestNotificationDelivery(t *testing.T) {
	f := notificationClients(t)
	m, root := f.member, f.root
	ctx := t.Context()
	uid := decode[Principal](t, m.do("GET", "auth/session", "", 200)).ID
	ev := NotificationEvent{OwnerID: uid, TitleKey: "account.closure_cancelled", TargetKind: "account", SourceModule: "identity", DedupKey: "closure:test"}
	rollback := errors.New("rollback")
	enqueue := func(e NotificationEvent, after error) error {
		return pgx.BeginFunc(ctx, m.api.Pool(), func(tx pgx.Tx) error {
			if err := m.api.NotifyTx(ctx, tx, e); err != nil {
				return err
			}
			return after
		})
	}
	if err := enqueue(ev, rollback); !errors.Is(err, rollback) {
		t.Fatal(err)
	}
	self := ev
	self.ActorID = strings.ToUpper(uid)
	if err := enqueue(self, nil); err != nil {
		t.Fatal(err)
	}
	f.count(0, "SELECT count(*) FROM platform.river_job WHERE kind='deliver_notification'")
	for range 2 {
		if err := enqueue(ev, nil); err != nil {
			t.Fatal(err)
		}
	}
	items := f.notices(m, "")
	n := findNotice(t, items, ev.TitleKey, 1)
	if n.TargetID != nil || n.TargetStatus != "accessible" || n.Box != "system" {
		t.Fatal(n)
	}
	f.count(2, "SELECT count(*) FROM platform.river_job WHERE kind='deliver_notification' AND queue='notifications' AND max_attempts=5 AND state='completed'")
	id := inbox + "/" + n.ID
	root.do("POST", id+"/read", "", 404)
	root.do("DELETE", id, "", 404)
	if len(f.notices(root, "")) != 0 {
		t.Fatal("cross-account list")
	}
	before := m.do("GET", unread, "", 200)
	summary := decode[notifications.UnreadSummary](t, before)
	if summary.Count != 1 || summary.ByBox.System != 1 || before.Header().Get("ETag") == "" {
		t.Fatal(summary, before.Header())
	}
	cached := m
	cached.headers = map[string]string{"If-None-Match": before.Header().Get("ETag")}
	cached.do("GET", unread, "", 304)
	if decode[notifications.UnreadSummary](t, m.do("POST", id+"/read", "", 200)).Count != 0 {
		t.Fatal("read")
	}
	m.do("POST", id+"/read", "", 200)
	cached.do("GET", unread, "", 200)
	if len(f.notices(m, "?unread_only=true")) != 0 {
		t.Fatal("read leaked")
	}
	once := m
	once.headers = map[string]string{"Idempotency-Key": "delete-once"}
	for range 2 {
		once.do("DELETE", id, "", 200)
	}
	m.do("DELETE", id, "", 404)

	if p := decode[notifications.NotificationPreferences](t, m.do("GET", prefs, "", 200)); !p.LikeEnabled || !p.ReplyEnabled || p.Revision != 0 {
		t.Fatal(p)
	}
	body := `{"reply_enabled":false,"like_enabled":false,"expected_revision":0}`
	m.do("PUT", prefs, body, 200)
	m.do("PUT", prefs, body, 409)
	if p := decode[notifications.NotificationPreferences](t, m.do("GET", prefs, "", 200)); p.Revision != 1 || p.ReplyEnabled || p.LikeEnabled {
		t.Fatal(p)
	}
	post := decode[community.CommunityReceipt](t, m.do("POST", posts, square+"}", 200))
	path := "community/posts/" + post.Code
	root.do("POST", path+"/comments", `{"body":"muted"}`, 200)
	root.do("PUT", path+"/like", "", 200)
	root.do("POST", "admin/community/posts/"+post.ID+"/moderate", `{"action":"hide","expected_revision":1}`, 200)
	findNotice(t, f.notices(m, ""), "content.hidden", 1)
	m.do("POST", "profile/closure", "", 200)
	ev.DedupKey = "closure:other"
	if err := enqueue(ev, nil); err != nil {
		t.Fatal(err)
	}
	findNotice(t, f.notices(m, ""), "account.closure_requested", 1)
	f.count(0, "SELECT count(*) FROM core.notification_dedup WHERE dedup_key='closure:other'")
	m.do("DELETE", "profile/closure", "", 204)
	items = f.notices(m, "")
	findNotice(t, items, "interaction.reply", 0)
	findNotice(t, items, "interaction.like", 0)
	findNotice(t, items, "account.closure_cancelled", 1)
	f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now() WHERE id=$1", uid)
	ev.DedupKey = "closure:after"
	ev.TitleKey = "account.closure_requested"
	if err := enqueue(ev, nil); err != nil {
		t.Fatal(err)
	}
	f.drainNotifications()
	f.count(0, "SELECT count(*) FROM core.notification_dedup WHERE dedup_key='closure:after'")
	if total, err := FinalizeExpiredClosures(ctx, m.api.Pool()); err != nil || total != 1 {
		t.Fatal(total, err)
	}
	f.count(0, `SELECT (SELECT count(*) FROM core.notifications WHERE owner_id=$1)
        +(SELECT count(*) FROM core.notification_preferences WHERE owner_id=$1)
        +(SELECT count(*) FROM core.notification_dedup WHERE owner_id=$1)`, uid)
}

func TestNotificationReviews(t *testing.T) {
	f := notificationClients(t)
	m, root, other := f.member, f.root, f.reporter()
	r := decode[reviews.Review](t, m.do("POST", reviewList, strings.Replace(f.body(), "{", `{"title":"Astronomy",`, 1), 200))
	path := "reviews/" + r.ShortCode
	reply := decode[reviews.Review](t, root.do("POST", path+"/replies", `{"body":"SECRET-REPLY"}`, 200))
	first := findNotice(t, f.notices(m, ""), "interaction.reply", 1)
	if first.ActorCount != 1 || first.TargetTitle != "Astronomy" || first.TargetCode != r.ShortCode {
		t.Fatal(first)
	}
	draft := decode[reviews.ReviewDraft](t, other.do("POST", draftList, fmt.Sprintf(`{"school":"east","kind":"reply","target_kind":"course","target_id":%q,"parent_id":%q,"payload":{"body":"SECRET-DRAFT"}}`, f.course.ID, reply.ID), 200))
	other.do("POST", draftList+"/"+draft.ID+"/publish", rev1, 200)
	second := findNotice(t, f.notices(m, ""), "interaction.reply", 1)
	if first.ID != second.ID || second.ActorCount != 2 || !first.UpdatedAt.Before(second.UpdatedAt) {
		t.Fatal(first, second)
	}
	if n := findNotice(t, f.notices(root, ""), "interaction.reply", 1); n.TargetKind != "review_reply" || n.TargetStatus != "accessible" {
		t.Fatal(n)
	}
	for i, mode := range []string{"pending", "flagged"} {
		f.policy(modePolicy, fmt.Sprintf("%q", mode), i)
		other.do("POST", path+"/replies", `{"body":"SECRET-PENDING"}`, 200)
		if findNotice(t, f.notices(m, ""), "interaction.reply", 1).ActorCount != int32(2+i) {
			t.Fatal("premature delivery")
		}
		f.decision(f.waiting()[0].ID, "approve")
		if findNotice(t, f.notices(m, ""), "interaction.reply", 1).ActorCount != int32(3+i) {
			t.Fatal("deferred delivery")
		}
	}
	findNotice(t, f.notices(other, ""), "content.approved", 2)
	ticket := decode[reviews.ActionResult](t, other.do("POST", path+"/actions", `{"action":"report","category":"spam","reason":"SECRET-REPORT"}`, 200))
	root.do("POST", decisionPath(ticket.TaskID), `{"action":"approve","expected_revision":1,"reason":"SECRET-MODERATOR"}`, 200)
	hidden := findNotice(t, f.notices(m, ""), "content.hidden", 1)
	if hidden.TargetStatus != "owner_only" || hidden.TargetTitle != "Astronomy" || hidden.ReasonCode != "spam" {
		t.Fatal(hidden)
	}
	report := findNotice(t, f.notices(other, ""), "report.resolved", 1)
	if report.TargetStatus != "unavailable" || report.TargetTitle != "" || report.TargetCode != "" {
		t.Fatal(report)
	}
	root.do("POST", reviewAdmin+r.ID+"/moderate", `{"expected_revision":2,"action":"restore","category":"SECRET-CATEGORY"}`, 200)
	findNotice(t, f.notices(m, ""), "content.restored", 1)
	if findNotice(t, f.notices(other, ""), "report.resolved", 1).TargetStatus != "accessible" {
		t.Fatal("stale projection")
	}
	f.count(0, `SELECT count(*) FROM platform.river_job WHERE kind='deliver_notification' AND (args::text LIKE '%SECRET-%' OR args ? 'actor_id' OR args::text LIKE '%Astronomy%')`)
	f.count(0, `SELECT count(*) FROM core.notifications n WHERE n::text LIKE '%SECRET-%' OR n::text LIKE '%Astronomy%'`)
}

func TestNotificationCommunity(t *testing.T) {
	f := notificationClients(t)
	m, root, other := f.member, f.root, f.reporter()
	p := decode[community.CommunityReceipt](t, m.do("POST", posts, square+"}", 200))
	path := "community/posts/" + p.Code
	manage := "admin/community/posts/" + p.ID + "/moderate"
	for _, method := range []string{"PUT", "PUT", "DELETE", "PUT"} {
		other.do(method, path+"/like", "", 200)
	}
	c := decode[community.CommunityReceipt](t, root.do("POST", path+"/comments", `{"body":"PRIVATE-COMMENT","anonymous":true}`, 200))
	items := f.notices(m, "?box=interaction")
	if like := findNotice(t, items, "interaction.like", 1); like.ActorCount != 1 {
		t.Fatal(like)
	}
	f.count(2, "SELECT count(*) FROM platform.river_job WHERE args->>'title_key'='interaction.like'")
	f.count(1, `SELECT count(*) FROM core.notification_dedup WHERE dedup_key ~ '^like:[0-9a-f]{16}:community_post:'`)
	root.do("PUT", "admin/policies/community.default_moderation_mode", `{"school":"east","value":"pending","expected_revision":0}`, 200)
	pending := decode[community.CommunityReceipt](t, other.do("POST", path+"/comments", fmt.Sprintf(`{"parent_id":%q,"body":"PRIVATE-CHILD","anonymous":true}`, c.ID), 200))
	if findNotice(t, f.notices(m, ""), "interaction.reply", 1).ActorCount != 1 {
		t.Fatal("pending comment")
	}
	f.decision(pending.Task, "approve")
	if findNotice(t, f.notices(m, ""), "interaction.reply", 1).ActorCount != 2 {
		t.Fatal("missing comment")
	}
	if n := findNotice(t, f.notices(root, ""), "interaction.reply", 1); n.TargetKind != "community_comment" || n.TargetCode != p.Code || n.TargetStatus != "accessible" {
		t.Fatal(n)
	}
	findNotice(t, f.notices(other, ""), "content.approved", 1)
	f.count(0, `SELECT count(*) FROM platform.river_job j JOIN identity.users u ON u.username='admin'
        WHERE j.args->>'title_key'='interaction.reply' AND (j.args::text LIKE '%PRIVATE-%' OR (j.args->>'owner_id'<>u.id::text AND strpos(j.args::text,u.id::text)>0))`)
	direct := func(action string, rev int) {
		root.do("POST", manage, fmt.Sprintf(`{"action":%q,"expected_revision":%d,"reason":"PRIVATE-DECISION"}`, action, rev), 200)
	}
	for i, action := range []string{"pin", "lock", "unpin", "unlock"} {
		direct(action, i+1)
	}
	if len(f.notices(m, "?box=review")) != 0 {
		t.Fatal("administrative action notified")
	}
	for i, action := range []string{"hide", "restore", "hide", "restore", "remove", "restore"} {
		direct(action, i+5)
	}
	items = f.notices(m, "?box=review")
	findNotice(t, items, "content.hidden", 2)
	findNotice(t, items, "content.restored", 3)
	findNotice(t, items, "content.removed", 1)
	f.count(6, "SELECT count(*) FROM core.notification_dedup WHERE dedup_key LIKE 'direct:community_post:%'")
	ticket := decode[community.CommunityReceipt](t, other.do("POST", path+"/requests", `{"kind":"report","reason":"PRIVATE-REPORT","category":"spam"}`, 200))
	f.decision(ticket.Task, "hide")
	report := findNotice(t, f.notices(other, ""), "report.resolved", 1)
	if report.TargetStatus != "unavailable" || report.TargetTitle != "" || report.TargetCode != "" {
		t.Fatal(report)
	}
	hidden := findNotice(t, f.notices(m, ""), "content.hidden", 3)
	if hidden.TargetStatus != "owner_only" || hidden.TargetTitle != "Stargazing" {
		t.Fatal(hidden)
	}
	appeal := decode[community.CommunityReceipt](t, m.do("POST", path+"/requests", `{"kind":"appeal","reason":"PRIVATE-APPEAL"}`, 200))
	f.decision(appeal.Task, "reject")
	findNotice(t, f.notices(m, ""), "appeal.rejected", 1)
	f.count(0, "SELECT count(*) FROM core.notifications n WHERE n::text LIKE '%PRIVATE-%'")
	f.exec("UPDATE core.schools SET status='inactive' WHERE slug='east'")
	for _, n := range f.notices(m, "") {
		if n.TargetStatus != "unavailable" || n.TargetCode != "" || n.TargetTitle != "" {
			t.Fatal(n)
		}
	}
}

func TestNotificationResources(t *testing.T) {
	f := notificationClients(t)
	m, root, other := f.member, f.root, f.reporter()
	category := decode[resourceResult](t, root.do("POST", "admin/schools/east/resource-categories", `{"slug":"papers","names":{"zh-CN":"Papers"},"status":"active"}`, 200))
	submit := func(title string) resourceResult {
		u := decode[media.Upload](t, m.do("POST", "media/uploads?school=east", `{"purpose":"resource_file","filename":"file.txt","declared_size":5}`, 200))
		upload := m
		upload.headers = map[string]string{"Upload-Offset": "0", "Content-Type": "application/octet-stream"}
		u = decode[media.Upload](t, upload.do("PUT", "media/uploads/"+u.ID+"/content", title, 200))
		data := fmt.Sprintf(`{"title":%q,"origin_kind":"original","category_id":%q,"course_id":%q,"media_asset_ids":[%q]}`, title, category.ID, f.course.ID, u.Asset)
		r := decode[resourceResult](t, m.do("POST", "schools/east/resources", data, 200))
		return decode[resourceResult](t, m.do("POST", "resources/"+r.ID+"/submit", rev1, 200))
	}
	draft := submit("Atlas")
	f.decision(draft.Task, "reject")
	f.count(1, "SELECT count(*) FROM core.resources WHERE id=$1 AND state='draft'", draft.ID)
	n := findNotice(t, f.notices(m, ""), "content.rejected", 1)
	if n.TargetTitle != "Atlas" || n.TargetStatus != "owner_only" || n.TargetCode != draft.Code {
		t.Fatal(n)
	}
	live := submit("Notes")
	f.decision(live.Task, "approve")
	if n = findNotice(t, f.notices(m, ""), "content.approved", 1); n.TargetStatus != "accessible" {
		t.Fatal(n)
	}
	req := "resources/" + live.ID + "/requests"
	report := decode[resourceResult](t, other.do("POST", req, `{"kind":"report","category":"spam","reason":"example"}`, 200))
	f.decision(report.Task, "approve")
	if n = findNotice(t, f.notices(other, ""), "report.resolved", 1); n.TargetStatus != "unavailable" || n.TargetTitle != "" || n.TargetCode != "" {
		t.Fatal(n)
	}
	if n = findNotice(t, f.notices(m, ""), "content.hidden", 1); n.TargetStatus != "owner_only" || n.TargetTitle != "Notes" {
		t.Fatal(n)
	}
	appeal := decode[resourceResult](t, m.do("POST", req, `{"kind":"appeal","reason":"example"}`, 200))
	f.decision(appeal.Task, "approve")
	if n = findNotice(t, f.notices(m, ""), "appeal.approved", 1); n.TargetStatus != "accessible" {
		t.Fatal(n)
	}
	root.do("POST", "admin/resources/"+live.ID+"/moderate", `{"expected_revision":5,"action":"remove"}`, 200)
	if n = findNotice(t, f.notices(m, ""), "content.removed", 1); n.TargetStatus != "unavailable" || n.TargetTitle != "" {
		t.Fatal(n)
	}
}

func TestNotificationBindingsAndPagination(t *testing.T) {
	f := notificationClients(t)
	m, root := f.member, f.root
	role := root.createRole("moderator", moderatePermission)
	const scope = `,"school":"east","campus":"main","module":"reviews"`
	id := root.grant("member", role, scope)
	root.do("DELETE", "admin/bindings/"+id, "", 204)
	if root.grant("member", role, scope) == id {
		t.Fatal("binding reused")
	}
	items := f.notices(m, "")
	findNotice(t, items, "system.role_granted", 2)
	revoked := findNotice(t, items, "system.role_revoked", 1)
	if *revoked.TargetID != id || revoked.Params != (NotificationParams{RoleCode: "moderator", School: "east", Module: "reviews"}) {
		t.Fatal(revoked)
	}
	for _, n := range items {
		if n.TargetStatus != "accessible" || n.TargetTitle != "" || n.TargetCode != "" {
			t.Fatal(n)
		}
	}
	m.do("GET", inbox+"?limit=101", "", 422)
	m.do("GET", inbox+"?limit=0", "", 422)
	const first = inbox + "?box=system&limit=2"
	page := decode[notifications.NotificationPage](t, m.do("GET", first, "", 200))
	if len(page.Items) != 2 || page.Next == "" {
		t.Fatal(page)
	}
	next := first + "&cursor=" + page.Next
	last := decode[notifications.NotificationPage](t, m.do("GET", next, "", 200))
	if last.Next != "" || len(last.Items) != 1 || last.Items[0].ID != items[2].ID {
		t.Fatal(last)
	}
	root.do("GET", next, "", 422)
	m.do("GET", next+"&unread_only=true", "", 422)
	m.do("GET", strings.Replace(next, "system", "review", 1), "", 422)
	m.do("GET", next+"a", "", 422)
	r := f.post()
	root.do("PUT", "admin/policies/notifications.aggregation_seconds", `{"value":0,"expected_revision":0}`, 200)
	for range 2 {
		root.do("POST", "reviews/"+r.ShortCode+"/replies", `{"body":"hello"}`, 200)
	}
	findNotice(t, f.notices(m, ""), "interaction.reply", 2)
	readAll := inbox + "/read-all"
	summary := decode[notifications.UnreadSummary](t, m.do("POST", readAll, `{"box":"system"}`, 200))
	if summary.Count != 2 || summary.ByBox.Interaction != 2 || summary.ByBox.System != 0 {
		t.Fatal(summary)
	}
	f.exec(`UPDATE core.notifications SET created_at=now()-interval '3 days',
        updated_at=CASE WHEN id=$1 THEN updated_at ELSE now()-interval '2 days' END,
        read_at=CASE WHEN read_at IS NOT NULL THEN now()-interval '2 days' END`, items[0].ID)
	if len(f.notices(m, "")) != 5 {
		t.Fatal("unexpected defaults")
	}
	for _, kind := range []string{"read", "unread"} {
		root.do("PUT", "admin/policies/notifications."+kind+"_retention_days", `{"value":1,"expected_revision":0}`, 200)
	}
	if len(f.notices(m, "")) != 0 || decode[notifications.UnreadSummary](t, m.do("GET", unread, "", 200)).Count != 0 {
		t.Fatal("expired notifications remain visible")
	}
	m.do("POST", inbox+"/"+items[0].ID+"/read", "", 404)
	m.do("POST", readAll, "", 200)
	f.count(2, "SELECT count(*) FROM core.notifications WHERE read_at IS NULL")
}
