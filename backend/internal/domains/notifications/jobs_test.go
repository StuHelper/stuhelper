package notifications

import (
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/testdb"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
)

func notificationDB(t *testing.T) (*pgxpool.Pool, string) {
	t.Helper()
	ctx := t.Context()
	p := testdb.Open(t, app.New(nil, &Extension{}), app.Config{}, &notificationTemplate).Runtime
	var uid string
	if err := p.QueryRow(ctx, "INSERT INTO identity.users(username,display_name) VALUES ('recipient','Recipient') RETURNING id::text").Scan(&uid); err != nil {
		t.Fatal(err)
	}
	return p, uid
}

func TestCompletionFailureRollsBackDelivery(t *testing.T) {
	p, uid := notificationDB(t)
	ctx := t.Context()
	w := DeliverNotificationWorker{pool: p}
	event := app.NotificationEvent{OwnerID: uid, Box: "system", Kind: "account", SourceModule: "identity", TargetKind: "account", TitleKey: "account.closure_requested", DedupKey: "test"}
	// A non-running job fails JobCompleteTx after the claim and insert.
	job := &river.Job[app.NotificationJobArgs]{JobRow: &rivertype.JobRow{State: rivertype.JobStateAvailable}, Args: app.NotificationJobArgs{NotificationEvent: event}}
	if err := w.Work(ctx, job); err == nil || err.Error() != "job must be running" {
		t.Fatalf("unexpected completion result: %v", err)
	}
	var total int
	if err := p.QueryRow(ctx, "SELECT (SELECT count(*) FROM core.notifications)+(SELECT count(*) FROM core.notification_dedup)").Scan(&total); err != nil || total != 0 {
		t.Fatal(total, err)
	}
}

func TestExpireNotifications(t *testing.T) {
	p, uid := notificationDB(t)
	ctx := t.Context()
	q := sqlc.New(p)
	if got, err := policies(ctx, q); err != nil || got != (settings{180, 365, 600}) {
		t.Fatal(got, err)
	}
	for _, query := range []string{
		`INSERT INTO platform.policies(scope_school,key,value,revision,updated_by)
         VALUES ('','notifications.lifecycle','{"read_days":1,"unread_days":3}',1,$1)`,
		`INSERT INTO core.notifications(owner_id,box,kind,source_module,target_kind,title_key,read_at,updated_at,created_at)
         SELECT $1,'system','account','identity','account','account.closure_requested',
             CASE WHEN i%2=0 THEN now()-interval '2 days' END,
             CASE WHEN i=4003 THEN now() ELSE now()-interval '4 days' END,now()-interval '5 days'
         FROM generate_series(1,4003) i`,
		`INSERT INTO core.notification_dedup(owner_id,dedup_key,created_at)
         SELECT $1,i::text,CASE WHEN i=2002 THEN now()-interval '2 days' ELSE now()-interval '4 days' END
         FROM generate_series(1,2002) i`,
	} {
		if _, err := p.Exec(ctx, query, uid); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := q.ExpireReadNotifications(ctx, 1); err != nil || n != 1000 {
		t.Fatal(n, err)
	}
	if n, err := q.ExpireUnreadNotifications(ctx, 3); err != nil || n != 1000 {
		t.Fatal(n, err)
	}
	keys, err := q.ExpiredNotificationKeys(ctx, 3)
	if err != nil || len(keys) != 1000 {
		t.Fatal(len(keys), err)
	}
	for i := 1; i < len(keys); i++ {
		if keys[i-1].DedupKey >= keys[i].DedupKey {
			t.Fatal("dedup keys out of order")
		}
	}
	worker := ExpireNotificationsWorker{pool: p}
	if err := worker.Work(ctx, nil); err != nil {
		t.Fatal(err)
	}
	var items, claims int
	if err := p.QueryRow(ctx, "SELECT (SELECT count(*) FROM core.notifications),(SELECT count(*) FROM core.notification_dedup)").Scan(&items, &claims); err != nil || items != 1 || claims != 1 {
		t.Fatal(items, claims, err)
	}
}

func TestNotificationCatalog(t *testing.T) {
	titles := app.NotificationTitle("").Schema(nil).Enum
	if len(titles) != 48 {
		t.Fatalf("unexpected catalog: %v", titles)
	}
	for _, title := range titles {
		ev := app.NotificationEvent{ActorID: "anonymous", TitleKey: title.(string), TargetKind: "community_post", TargetID: "01999999-9999-7000-8000-000000000001", SourceModule: "community", ReasonCode: "SECRET-CATEGORY", Params: app.NotificationParams{School: "private text"}}
		switch {
		case ev.TitleKey == "system.notice":
			ev.TargetKind, ev.SourceModule = "notice", "platform"
		case ev.TitleKey == "group_membership.grace_expiring":
			ev.TargetKind, ev.SourceModule = "group_membership", "groups"
		case ev.TitleKey == "system.account", strings.HasPrefix(ev.TitleKey, "account."):
			ev.TargetKind, ev.TargetID, ev.SourceModule = "account", "", "identity"
		case strings.HasPrefix(ev.TitleKey, "profile."):
			ev.TargetKind, ev.SourceModule = "profile", "identity"
		case strings.HasPrefix(ev.TitleKey, "feedback."):
			ev.TargetKind, ev.SourceModule = "feedback_ticket", "feedback"
		case strings.HasPrefix(ev.TitleKey, "system."):
			ev.TargetKind, ev.SourceModule = "role_binding", "platform"
		case strings.HasPrefix(ev.TitleKey, "review."):
			ev.TargetKind, ev.SourceModule = "review", "reviews"
		case strings.HasPrefix(ev.TitleKey, "groups."):
			ev.TargetKind, ev.SourceModule = "group", "groups"
		case strings.HasPrefix(ev.TitleKey, "open_platform."):
			ev.TargetKind, ev.SourceModule = "oauth_app", "open_platform"
		case strings.HasPrefix(ev.TitleKey, "wiki."):
			ev.TargetKind, ev.SourceModule = "wiki_page", "wiki"
			ev.ReasonCode = "spam"
		case strings.HasPrefix(ev.TitleKey, "teacher_homepage."):
			ev.TargetKind, ev.SourceModule = "teacher_homepage", "teacher_homepage"
		}
		if err := ev.Normalize(); err != nil || ev.ActorID != "" || ev.ReasonCode != "" || ev.Params != (app.NotificationParams{}) || ev.Box == "" || ev.Kind == "" {
			t.Fatal(ev, err)
		}
		if ev.TitleKey == "system.account" && (ev.Box != "system" || ev.Kind != "account") {
			t.Fatalf("unexpected account notice classification: %+v", ev)
		}
	}
	ev := app.NotificationEvent{TitleKey: "unknown", TargetKind: "account", SourceModule: "identity"}
	if ev.Normalize() == nil {
		t.Fatal("open title catalog")
	}
}

var notificationTemplate testpg.Template

func TestMain(m *testing.M) { testpg.Run(m) }
