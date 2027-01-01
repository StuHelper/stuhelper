package appcore_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
	"github.com/StuHelper/stuhelper/backend/internal/testdb"
	"github.com/StuHelper/stuhelper/backend/pkg/app"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Exercise the assembled HTTP contract against the runtime role of a freshly
// migrated database. Fixtures use synthetic data only.
type domainClient struct {
	api     *appcore.API
	cookies []*http.Cookie
}

func (c domainClient) request(method, path, body, key string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
	r.Header.Set("Origin", "http://localhost:5173")
	r.Header.Set("Content-Type", "application/json")
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	for _, cookie := range c.cookies {
		r.AddCookie(cookie)
		if cookie.Name == "stuhelper_csrf" {
			r.Header.Set("X-CSRF-Token", cookie.Value)
		}
	}
	w := httptest.NewRecorder()
	c.api.ServeHTTP(w, r)
	return w
}
func (c domainClient) check(t *testing.T, method, path, body string, status int) *httptest.ResponseRecorder {
	t.Helper()
	w := c.request(method, path, body, rand.Text())
	if w.Code != status {
		t.Fatalf("%s %s: got %d, want %d, %s", method, path, w.Code, status, w.Body)
	}
	return w
}
func (c *domainClient) login(t *testing.T, user string) {
	t.Helper()
	c.cookies = c.check(t, "POST", "auth/login", fmt.Sprintf(`{"username":"%[1]s","password":"demo-%[1]s"}`, user), 204).Result().Cookies()
	c.check(t, "POST", "auth/consents", `{"documents":[{"document_key":"terms","version":"v2026-01"},{"document_key":"privacy","version":"v2026-01"}]}`, 200)
}
func resultID(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var result struct{ ID string }
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.ID == "" {
		t.Fatal(w.Body, err)
	}
	return result.ID
}

type liveExtension struct{ api *appcore.API }

func (*liveExtension) Capability() string          { return "test.live" }
func (e *liveExtension) Register(api *appcore.API) { e.api = api }

func TestDomainTransactions(t *testing.T) {
	ctx := t.Context()
	probe := &liveExtension{}
	b := app.New(probe)
	f := testdb.Open(t, b, appcore.Config{DevSeed: true, LocalAuth: true, Origins: "http://localhost:5173", CursorKey: rand.Text() + rand.Text()}, nil)
	api, err := b.Build(f.Config, f.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.ExportOpenAPI(io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := b.ExportI18nKeys(io.Discard); err != nil {
		t.Fatal(err)
	}
	if probe.api != api || probe.api.Pool() != f.Runtime {
		t.Fatal("offline export rebound live extension")
	}
	root, member := domainClient{api: api}, domainClient{api: api}
	root.login(t, "admin")
	member.login(t, "member")
	var uid, sid, term, course, code, teacher string
	if err := f.Owner.QueryRow(ctx, `SELECT u.id::text,s.id::text,t.id::text,c.id::text,c.short_code,p.id::text
  FROM identity.users u, core.schools s JOIN core.terms t ON t.school_id=s.id
  JOIN core.courses c ON c.school_id=s.id JOIN core.teachers p ON p.school_id=s.id
  WHERE s.slug='east' AND u.username='member' AND c.status='active' AND p.status='active'
  ORDER BY t.starts_on DESC,c.id,p.id LIMIT 1`).Scan(&uid, &sid, &term, &course, &code, &teacher); err != nil {
		t.Fatal(err)
	}

	t.Run("first writes serialize and replay", func(t *testing.T) {
		for _, tc := range []struct{ path, body string }{
			{"admin/schools/east/terms/" + term + "/timetable", `{"expected_revision":0,"week_one_start":"2026-03-02","timezone":"Asia/Shanghai","periods":[{"number":1,"start":"08:00","end":"08:45"}]}`},
			{"admin/schools/east/teachers/" + teacher + "/homepage-controls", `{"expected_revision":0,"page_visibility":"visible","rules":[]}`},
		} {
			type answer struct {
				code      int
				key, body string
			}
			done := make(chan answer, 2)
			for range 2 {
				go func() {
					key := rand.Text()
					w := root.request("PUT", tc.path, tc.body, key)
					done <- answer{w.Code, key, w.Body.String()}
				}()
			}
			x, y := <-done, <-done
			if x.code != 200 {
				x, y = y, x
			}
			if x.code != 200 || y.code != 409 {
				t.Fatal(tc.path, x, y)
			}
			if w := root.request("PUT", tc.path, tc.body, x.key); w.Code != 200 {
				t.Fatal(w.Code, w.Body)
			}
		}
		root.check(t, "PUT", "admin/policies/catalog.my_schedule_enabled", `{"school":"east","value":true,"expected_revision":0}`, 200)
		w := member.check(t, "GET", "me/schedule/terms/"+term+"/calendar.ics", "", 200)
		if !strings.HasPrefix(w.Header().Get("Content-Type"), "text/calendar") || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get(appcore.DeliveryHeader) != "explicit_export" || !strings.Contains(w.Body.String(), "END:VCALENDAR\r\n") || strings.Contains(w.Body.String(), "VEVENT") {
			t.Fatal(w.Header(), w.Body)
		}
	})

	t.Run("first flag cannot appeal", func(t *testing.T) {
		draft := member.check(t, "POST", "me/review-drafts", fmt.Sprintf(`{"school":"east","kind":"course","target_kind":"course","target_id":%q,"payload":{"body":"original"}}`, course), 200)
		path := "me/review-drafts/" + resultID(t, draft)
		member.check(t, "PATCH", path, `{"expected_revision":1,"payload":{"body":"changed"}}`, 200)
		member.check(t, "DELETE", path, "", 204)
		var id string
		if err := f.Owner.QueryRow(ctx, `INSERT INTO core.reviews(short_code,school_id,author_id,target_kind,target_id,term_id,kind,state,body,ratings,enrollment_status)
   VALUES ('9172635411',$1,$2,'course',$3,$4,'course','flagged','Test','{"recommendation":1,"quality":3,"difficulty":2,"workload":4,"grading":5}','unknown') RETURNING id::text`, sid, uid, course, term).Scan(&id); err != nil {
			t.Fatal(err)
		}
		w := member.check(t, "GET", "me/reviews/"+id, "", 200)
		if !strings.Contains(w.Body.String(), `"can_appeal":false`) {
			t.Fatal(w.Body)
		}
		member.check(t, "POST", "reviews/9172635411/actions", `{"action":"appeal","expected_revision":1,"reason":"Test"}`, 422)
		member.check(t, "POST", "reviews/9172635411/actions", `{"action":"withdraw","expected_revision":1}`, 200)
	})

	t.Run("visits count once per key", func(t *testing.T) {
		path := "schools/east/courses/" + code + "/visit"
		for _, key := range []string{"visit-once", "visit-once", "", ""} {
			if w := member.request("POST", path, "", key); w.Code != 200 {
				t.Fatal(w.Code, w.Body)
			}
		}
		var n int
		if err := f.Owner.QueryRow(ctx, `SELECT views FROM core.target_daily_activity WHERE target_kind='course' AND target_id=$1 AND day=(now() AT TIME ZONE 'Asia/Shanghai')::date`, course).Scan(&n); err != nil || n != 3 {
			t.Fatal(n, err)
		}
	})

	t.Run("member follow-up and staff replay", func(t *testing.T) {
		id := resultID(t, member.check(t, "POST", "feedback/tickets", `{"category":"bug","subject":"Test","body":"Initial"}`, 200))
		member.check(t, "POST", "me/feedback/tickets/"+id+"/messages", `{"body":"More"}`, 200)
		detail := member.check(t, "GET", "me/feedback/tickets/"+id, "", 200)
		if !strings.Contains(detail.Body.String(), `"state":"new"`) {
			t.Fatal(detail.Body)
		}
		path := "admin/feedback/tickets/" + id + "/replies"
		first := root.request("POST", path, `{"body":"Response","reason":"test"}`, "reply-once")
		replay := root.request("POST", path, `{"body":" Response ","reason":"test"}`, "reply-once")
		if first.Code != 200 || replay.Code != 200 || resultID(t, first) != resultID(t, replay) {
			t.Fatal(first.Body, replay.Body)
		}
		for _, body := range []string{`{"body":"Different","reason":"test"}`, `{"body":"Response","reason":"different"}`, fmt.Sprintf(`{"body":"Response","reason":"test","reply_to_message_id":%q}`, id)} {
			if w := root.request("POST", path, body, "reply-once"); w.Code != 409 {
				t.Fatal(w.Code, w.Body)
			}
		}
	})

	t.Run("inbound persistence is atomic", func(t *testing.T) {
		rejected := errors.New("reject")
		in := appcore.FeedbackEmailInbound{DedupeKey: "message-1", SenderEmail: "test@example.org", Subject: "message", Body: "test", Attachments: []appcore.FeedbackEmailAttachment{{Filename: "one", MimeType: "text/plain", Content: []byte("data")}}}
		calls := 0
		in.PersistInTx = func(ctx context.Context, tx pgx.Tx, ticket, msg string, ids []string) error {
			calls++
			if len(ids) != 1 {
				return errors.New("missing attachment")
			}
			var name string
			if err := tx.QueryRow(ctx, `SELECT filename FROM platform.feedback_attachments WHERE ticket_id=$1 AND message_id=$2 AND id=$3`, ticket, msg, ids[0]).Scan(&name); err != nil {
				return err
			}
			if name != "one" {
				return errors.New("wrong order")
			}
			if calls == 1 {
				return rejected
			}
			return nil
		}
		if _, created, err := appcore.IngestFeedbackEmail(ctx, api, in); !errors.Is(err, rejected) || created {
			t.Fatal(created, err)
		}
		id, created, err := appcore.IngestFeedbackEmail(ctx, api, in)
		if err != nil || !created {
			t.Fatal(id, created, err)
		}
		id2, again, err := appcore.IngestFeedbackEmail(ctx, api, in)
		if err != nil || again || id2 != id || calls != 2 {
			t.Fatal(id2, again, calls, err)
		}
	})

	t.Run("older snapshots cannot revive after empty full snapshot", func(t *testing.T) {
		err := pgx.BeginFunc(ctx, f.Runtime, func(tx pgx.Tx) error {
			if err := appcore.LockUserInTx(ctx, tx, uid, appcore.UserActiveOnly); err != nil {
				return err
			}
			if _, err := sqlc.New(tx).LockSchoolShare(ctx, "east"); err != nil {
				return err
			}
			res := appcore.EnrollmentSyncResult{SourceID: "test-empty", Complete: true, SourceRevision: 2, FetchedAt: time.Now(), Authorized: true}
			if _, err := appcore.SyncUserEnrollments(ctx, tx, uid, sid, res); err != nil {
				return err
			}
			res.SourceRevision = 1
			res.Items = []appcore.SyncedEnrollmentItem{{ExternalRef: "A", TermID: term, CourseID: course}}
			stats, err := appcore.SyncUserEnrollments(ctx, tx, uid, sid, res)
			if err != nil {
				return err
			}
			if !stats.Superseded || stats.Upserted != 0 {
				return fmt.Errorf("stale result %+v", stats)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})

	t.Run("linked post advances waiting tasks", func(t *testing.T) {
		var id string
		if err := f.Owner.QueryRow(ctx, `INSERT INTO core.community_posts(short_code,school_id,zone,channel,author_id,state,title,body,linked_kind,linked_id,linked_ext_available)
  VALUES('9172635412',$1,'square','test_channel',$2,'pending','Title','Test','test_link',$3,true) RETURNING id::text`, sid, uid, course).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if _, err := f.Owner.Exec(ctx, `INSERT INTO platform.moderation_tasks(ticket_no,school_id,module,content_kind,target_id)
    VALUES('RV260101000001',$1,'community','community_post',$2)`, sid, id); err != nil {
			t.Fatal(err)
		}
		if err := pgx.BeginFunc(ctx, f.Runtime, func(tx pgx.Tx) error {
			return appcore.SyncCommunityExtLinkAvailability(ctx, tx, "test_link", course, false)
		}); err != nil {
			t.Fatal(err)
		}
		var updated bool
		if err := f.Owner.QueryRow(ctx, `SELECT p.revision=2 AND t.target_revision=p.revision AND t.revision=2 FROM platform.moderation_tasks t JOIN core.community_posts p ON p.id=t.target_id WHERE p.id=$1`, id).Scan(&updated); err != nil || !updated {
			t.Fatal(updated, err)
		}
	})

	t.Run("course merge retains manual teachers and live note", func(t *testing.T) {
		src := resultID(t, root.check(t, "POST", "admin/schools/east/courses", `{"name":"Merge source"}`, 200))
		dst := resultID(t, root.check(t, "POST", "admin/schools/east/courses", `{"name":"Merge destination"}`, 200))
		var other string
		if err := f.Owner.QueryRow(ctx, `SELECT id::text FROM core.teachers WHERE school_id=$1 AND id<>$2 LIMIT 1`, sid, teacher).Scan(&other); err != nil {
			t.Fatal(err)
		}
		if _, err := f.Owner.Exec(ctx, `INSERT INTO core.user_enrollments(user_id,school_id,term_id,course_id,teacher_ids,source)
   VALUES($1,$2,$3,$4,ARRAY[$5::uuid,$6::uuid],'manual'),($1,$2,$3,$7,ARRAY[$6::uuid],'manual')`, uid, sid, term, src, teacher, other, dst); err != nil {
			t.Fatal(err)
		}
		if _, err := f.Owner.Exec(ctx, `INSERT INTO core.review_teacher_notes(school_id,owner_id,course_id,teacher_id,assessment,deleted)
    VALUES($1,$2,$3,$4,'original',false),($1,$2,$5,$6,'other',false)`, sid, uid, src, teacher, dst, other); err != nil {
			t.Fatal(err)
		}
		merge := "admin/schools/east/courses/" + src + "/merge"
		body := fmt.Sprintf(`{"target_id":%q,"source_revision":1,"target_revision":1}`, dst)
		root.check(t, "POST", merge, body, 409)
		if _, err := f.Owner.Exec(ctx, `UPDATE core.review_teacher_notes SET deleted=true,assessment='' WHERE course_id=$1`, dst); err != nil {
			t.Fatal(err)
		}
		root.check(t, "POST", merge, body, 200)
		var ok bool
		if err := f.Owner.QueryRow(ctx, `SELECT cardinality(e.teacher_ids)=2 AND e.teacher_ids @> ARRAY[$3::uuid,$4::uuid]
    AND n.teacher_id=$3 AND n.assessment='original' AND NOT n.deleted AND n.revision>1
    FROM core.user_enrollments e JOIN core.review_teacher_notes n ON n.course_id=e.course_id AND n.owner_id=e.user_id
    WHERE e.user_id=$1 AND e.course_id=$2`, uid, dst, teacher, other).Scan(&ok); err != nil || !ok {
			t.Fatal(ok, err)
		}
		for _, action := range []string{"set", "remove"} {
			member.check(t, "POST", "favorites/targets/"+action, fmt.Sprintf(`{"target_kind":"course","target_id":%q}`, src), 200)
		}
	})
	t.Run("official reply locks its course root and advances only current tasks", func(t *testing.T) {
		var rid, reply, other string
		if err := f.Owner.QueryRow(ctx, `SELECT id::text FROM core.teachers WHERE school_id=$1 AND id<>$2 LIMIT 1`, sid, teacher).Scan(&other); err != nil {
			t.Fatal(err)
		}
		if err := f.Owner.QueryRow(ctx, `INSERT INTO core.reviews(short_code,school_id,author_id,target_kind,target_id,term_id,kind,state,body,ratings,enrollment_status)
   VALUES ('9172635421',$1,$2,'course',$3,$4,'course','published','Root','{"recommendation":1,"quality":3,"difficulty":2,"workload":4,"grading":5}','unknown') RETURNING id::text`, sid, uid, course, term).Scan(&rid); err != nil {
			t.Fatal(err)
		}
		if err := f.Owner.QueryRow(ctx, `INSERT INTO core.reviews(short_code,school_id,author_id,target_kind,target_id,kind,state,body,root_id,parent_id,signed,teacher_reply,teacher_id,revision)
   VALUES ('9172635422',$1,$2,'course',$3,'reply','pending','Reply',$4,$4,true,true,$5,2) RETURNING id::text`, sid, uid, course, rid, teacher).Scan(&reply); err != nil {
			t.Fatal(err)
		}
		if _, err := f.Owner.Exec(ctx, `INSERT INTO platform.moderation_tasks(ticket_no,school_id,module,content_kind,target_id,target_revision) VALUES
   ('RV260101000002',$1,'reviews','review_reply',$2,2),('RV260101000003',$1,'reviews','review_report',$2,1)`, sid, reply); err != nil {
			t.Fatal(err)
		}
		gate, err := f.Owner.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = gate.Rollback(ctx) }()
		if _, err := gate.Exec(ctx, "SELECT id FROM core.reviews WHERE id=$1 FOR UPDATE", rid); err != nil {
			t.Fatal(err)
		}
		err = pgx.BeginFunc(ctx, f.Runtime, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout='100ms'"); err != nil {
				return err
			}
			return sqlc.New(tx).LockCatalogReviews(ctx, sqlc.LockCatalogReviewsParams{Sid: sid, Kind: "teacher", Source: teacher, Target: other})
		})
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "55P03" {
			t.Fatal("missing root lock", err)
		}
		if err := gate.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
		if err := pgx.BeginFunc(ctx, f.Runtime, func(tx pgx.Tx) error {
			return (reviews.Handler{}).MoveCatalog(ctx, tx, sqlc.MoveReviewTargetsParams{Sid: sid, Kind: "teacher", Source: teacher, Target: other})
		}); err != nil {
			t.Fatal(err)
		}
		var ok bool
		if err := f.Owner.QueryRow(ctx, `SELECT r.teacher_id=$2 AND r.revision=3 AND current_task.target_revision=3 AND current_task.revision=2 AND stale.target_revision=1
    AND EXISTS(SELECT FROM core.review_histories WHERE review_id=r.id AND revision=3 AND change_origin='reassign')
    FROM core.reviews r JOIN platform.moderation_tasks current_task ON current_task.target_id=r.id AND current_task.content_kind='review_reply'
    JOIN platform.moderation_tasks stale ON stale.target_id=r.id AND stale.content_kind='review_report' WHERE r.id=$1`, reply, other).Scan(&ok); err != nil || !ok {
			t.Fatal(ok, err)
		}
	})
	t.Run("authorization rechecked after profile lock", func(t *testing.T) {
		var profile string
		if err := f.Owner.QueryRow(ctx, `WITH site AS (
   INSERT INTO core.teacher_homepage_sites(school_id,code,name,base_url) VALUES ($1,'fixture','Fixture','https://example.org') RETURNING id)
   INSERT INTO core.teacher_homepage_profiles(school_id,site_id,source_key,source_url,name)
   SELECT $1,id,'profile','https://example.org/profile','Test' FROM site RETURNING id::text`, sid).Scan(&profile); err != nil {
			t.Fatal(err)
		}
		gate, err := f.Owner.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = gate.Rollback(ctx) }()
		if _, err := gate.Exec(ctx, "SELECT id FROM core.teacher_homepage_profiles WHERE id=$1 FOR UPDATE", profile); err != nil {
			t.Fatal(err)
		}
		done := make(chan int, 1)
		go func() {
			done <- root.request("PUT", "admin/schools/east/teacher-homepage/matches/"+profile+"/decision", `{"expected_revision":0,"action":"reject","reason":"test"}`, rand.Text()).Code
		}()
		deadline := time.Now().Add(10 * time.Second)
		for {
			var waiting bool
			if err := gate.QueryRow(ctx, `SELECT EXISTS(SELECT FROM pg_stat_activity WHERE pg_backend_pid()=ANY(pg_blocking_pids(pid)))`).Scan(&waiting); err != nil {
				t.Fatal(err)
			}
			if waiting {
				break
			}
			select {
			case code := <-done:
				t.Fatalf("request did not wait on profile: %d", code)
			default:
			}
			if time.Now().After(deadline) {
				t.Fatal("profile lock not reached")
			}
			time.Sleep(10 * time.Millisecond)
		}
		if _, err := gate.Exec(ctx, `DELETE FROM platform.role_bindings WHERE user_id=(SELECT id FROM identity.users WHERE username='admin')`); err != nil {
			t.Fatal(err)
		}
		if err := gate.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if code := <-done; code != 403 {
			t.Fatalf("revoked administrator got %d", code)
		}
	})
}
