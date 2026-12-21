package app

import (
	"fmt"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/notifications"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestNotificationIndexes(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	ctx := t.Context()
	// Mix read and unread rows in each box across multiple accounts.
	f.exec(`INSERT INTO identity.users(username,display_name)
 SELECT 'reader_'||i,'Reader' FROM generate_series(1,8) i;
 INSERT INTO core.notifications(owner_id,box,kind,source_module,target_kind,target_id,title_key,read_at,updated_at)
 SELECT u.id, (ARRAY['interaction','review','system'])[1+i%3],
   (ARRAY['interaction','business','security'])[1+i%3], 'community','community_post',uuidv7(),
   (ARRAY['interaction.like','content.approved','system.role_granted'])[1+i%3],
   CASE WHEN i%10<>0 THEN now()-i*interval '1 hour' END, now()-i*interval '1 hour'
 FROM identity.users u CROSS JOIN generate_series(1,6000) i;
 INSERT INTO core.notification_dedup(owner_id,dedup_key,created_at)
 SELECT owner_id,id::text,updated_at FROM core.notifications;
 INSERT INTO identity.users(username,display_name)
 SELECT 'recipient_'||i,'Recipient' FROM generate_series(1,4000) i;
 INSERT INTO core.notification_preferences(owner_id) SELECT id FROM identity.users`)
	f.exec("VACUUM ANALYZE core.notifications, core.notification_dedup, identity.users, core.notification_preferences")

	// Inspect statements prepared by the actual routes and sqlc workers on one session.
	m := f.member
	cfg := m.api.Pool().Config()
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	m.api, err = New().Build(m.api.Config(), pool)
	if err != nil {
		t.Fatal(err)
	}
	for _, filter := range []string{"", "&box=interaction", "&unread_only=true", "&box=interaction&unread_only=true"} {
		path := inbox + "?limit=20" + filter
		first := decode[notifications.NotificationPage](t, m.do("GET", path, "", 200))
		if len(first.Items) != 20 || first.Next == "" {
			t.Fatal("missing cursor", filter)
		}
		next := decode[notifications.NotificationPage](t, m.do("GET", path+"&cursor="+first.Next, "", 200))
		if len(next.Items) != 20 || !next.Items[0].UpdatedAt.Before(first.Items[19].UpdatedAt) {
			t.Fatal("invalid second page", filter)
		}
	}
	m.do("GET", unread, "", 200)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err = tx.Exec(ctx, "SET LOCAL plan_cache_mode = force_generic_plan"); err != nil {
		t.Fatal(err)
	}
	q := sqlc.New(tx)
	if _, err = q.NotificationDeliverable(ctx, sqlc.NotificationDeliverableParams{
		Uid: f.course.ID, TitleKey: "interaction.like", DedupKey: "like:test",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = q.AggregateNotification(ctx, sqlc.AggregateNotificationParams{
		Uid: f.course.ID, Target: f.course.ID, SourceModule: "community", TargetKind: "community_post", TitleKey: "interaction.like", Seconds: 600,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err = q.ExpireReadNotifications(ctx, 180); err != nil {
		t.Fatal(err)
	}
	if _, err = q.ExpireUnreadNotifications(ctx, 180); err != nil {
		t.Fatal(err)
	}
	if _, err = q.ExpiredNotificationKeys(ctx, 180); err != nil {
		t.Fatal(err)
	}

	check := func(query string, want ...string) {
		t.Helper()
		var name string
		var count int
		if err := tx.QueryRow(ctx, `SELECT name,cardinality(parameter_types) FROM pg_prepared_statements
 WHERE starts_with(statement,$1)`, "-- name: "+query+" ").Scan(&name, &count); err != nil {
			t.Fatal(query, err)
		}
		explain := fmt.Sprintf("EXPLAIN (COSTS OFF) EXECUTE %s(%sNULL)", pgx.Identifier{name}.Sanitize(), strings.Repeat("NULL,", count-1))
		rows, err := tx.Query(ctx, explain)
		if err != nil {
			t.Fatal(err)
		}
		lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		plan := strings.Join(lines, "\n")
		if strings.Contains(plan, "Seq Scan") {
			t.Errorf("%s full scan:\n%s", query, plan)
		}
		if query == "NotificationDeliverable" && strings.Contains(plan, "LockRows") {
			t.Errorf("%s locks recipients before enqueue:\n%s", query, plan)
		}
		if query != "ExpiredNotificationKeys" && strings.Contains(plan, "Sort Key:") {
			t.Errorf("%s cannot use the index order:\n%s", query, plan)
		}
		if strings.HasSuffix(query, "After") {
			indexed := false
			for _, line := range lines {
				if strings.Contains(line, "Index Cond:") && strings.Contains(line, "ROW(updated_at, id) < ROW(") {
					indexed = true
				}
			}
			if !indexed {
				t.Errorf("%s cursor not in index condition:\n%s", query, plan)
			}
		}
		t.Log(query, want)
		for _, part := range want {
			if !strings.Contains(plan, part) {
				t.Errorf("%s missing %s in plan:\n%s", query, part, plan)
			}
		}
	}
	for _, tc := range []struct{ query, index string }{
		{"ListNotificationIDs", "notifications_owner_browse"},
		{"ListNotificationIDsByBox", "notifications_owner_box"},
		{"ListUnreadNotificationIDs", "notifications_owner_unread"},
		{"ListUnreadNotificationIDsByBox", "notifications_owner_unread"},
	} {
		check(tc.query, tc.index, "Index Cond:")
		check(tc.query+"After", tc.index, "Index Cond:")
	}
	check("NotificationDeliverable", "users_pkey", "notification_preferences_pkey", "notification_dedup_pkey")
	check("NotificationUnreadCount", "Index Only Scan using notifications_owner_unread")
	check("AggregateNotification", "notifications_interaction_agg")
	check("ExpireReadNotifications", "notifications_expire_read", "Tid Scan")
	check("ExpireUnreadNotifications", "notifications_expire_unread", "Tid Scan")
	check("ExpiredNotificationKeys", "notification_dedup_created", "Sort Key: notification_dedup.owner_id, notification_dedup.dedup_key")
}
