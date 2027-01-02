package app

import (
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	fsys "io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/StuHelper/stuhelper/backend/internal/domains/community"
	"github.com/StuHelper/stuhelper/backend/internal/domains/media"
	"github.com/StuHelper/stuhelper/backend/internal/domains/notifications"
	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func (f reviewFixture) newDraftBody() string {
	return fmt.Sprintf(`{"school":"east","kind":"course","target_kind":"course","target_id":%q,"payload":{"body":"draft"}}`, f.course.ID)
}

const uploadText = `{"purpose":"resource_file","filename":"notes.txt","declared_size":5}`
const uploadPath = "media/uploads?school=east"
const resourceList = "schools/east/resources"

func (f reviewFixture) resourceDraft(m client) (resourceResult, string) {
	t := m.t
	t.Helper()
	u := decode[media.Upload](t, m.do("POST", uploadPath, uploadText, 200))
	m.headers = map[string]string{"Upload-Offset": "0", "Content-Type": "application/octet-stream"}
	u = decode[media.Upload](t, m.do("PATCH", "media/uploads/"+u.ID+"/content", "hello", 200))
	m.headers = nil
	var cat string
	if err := f.owner.QueryRow(t.Context(), `SELECT k.id::text FROM core.resource_categories k JOIN core.schools s ON k.school_id=s.id WHERE s.slug='east' AND k.slug='slides'`).Scan(&cat); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"title":"Notes","origin_kind":"unknown","category_id":%q,"course_id":%q,"media_asset_ids":[%q]}`, cat, f.course.ID, u.Asset)
	return decode[resourceResult](t, m.do("POST", resourceList, body, 200)), body
}

func TestConformanceClosing(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m := f.member
	r := f.post()
	review := "reviews/" + r.ShortCode
	draft := decode[reviews.ReviewDraft](t, m.do("POST", draftList, f.newDraftBody(), 200))
	postBody := `{"zone":"mutual_aid","channel":"errand","title":"Pickup","body":"Book","mutual_aid":{"contact_hint":"private"}}`
	p := decode[community.CommunityReceipt](t, m.do("POST", posts, postBody, 200))
	post := "community/posts/" + p.Code
	c := decode[community.CommunityReceipt](t, m.do("POST", post+"/comments", `{"body":"reply"}`, 200))
	resource, body := f.resourceDraft(f.member)
	path := "resources/" + resource.ID
	m.do("POST", path+"/submit", rev1, 200)
	m.headers = map[string]string{"Idempotency-Key": "upload-replay"}
	u := decode[media.Upload](t, m.do("POST", uploadPath, uploadText, 200))
	m.headers = nil
	m.do("POST", "profile/closure", "", 200)
	for _, tc := range []struct{ method, path, body string }{
		{"PATCH", "profile/me", `{"expected_revision":1,"bio":"late"}`}, {"POST", "favorites/folders", `{"name":"new"}`},
		{"POST", posts, square + "}"}, {"POST", post + "/comments", `{"body":"late"}`}, {"PUT", post + "/like", ""},
		{"POST", draftList, f.newDraftBody()}, {"POST", reviewList, f.body()}, {"POST", review + "/replies", `{"body":"late"}`},
		{"POST", review + "/actions", `{"action":"append","body":"late"}`}, {"PUT", review + "/vote", `{"vote":1}`},
		{"PATCH", review, `{"expected_revision":1,"body":"late"}`}, {"POST", draftList + "/" + draft.ID + "/publish", rev1},
		{"POST", resourceList, body}, {"PUT", path, strings.Replace(body, "{", `{"expected_revision":2,`, 1)}, {"POST", path + "/submit", rev1},
		{"POST", uploadPath, uploadText},
	} {
		if err := decode[Problem](t, m.do(tc.method, tc.path, tc.body, 403)); err.Code != "forbidden" {
			t.Fatalf("%s: %v", tc.path, err)
		}
	}
	m.headers = map[string]string{"Idempotency-Key": "upload-replay"}
	m.do("POST", uploadPath, uploadText, 403)
	m.headers = map[string]string{"Upload-Offset": "0", "Content-Type": "application/octet-stream"}
	m.do("PATCH", "media/uploads/"+u.ID+"/content", "hello", 403)
	m.headers = nil
	if got := m.do("GET", "favorites/folders", "", 200).Body.String(); !strings.Contains(got, `"items":[]`) {
		t.Fatal(got)
	}
	f.count(0, "SELECT count(*) FROM core.favorite_folders")
	if got := f.root.do("GET", post, "", 200).Body.String(); strings.Contains(got, "contact_hint") {
		t.Fatal(got)
	}
	if got := f.root.do("GET", post+"/comments", "", 200).Body.String(); strings.Contains(got, `"is_post_author":true`) {
		t.Fatal(got)
	}
	if u := decode[media.Upload](t, m.do("DELETE", "media/uploads/"+u.ID, "", 200)); u.State != "aborted" {
		t.Fatal(u)
	}
	publishLegalVersion(t, f.root, "terms", "v2", false)
	if !decode[appcore.Terms](t, m.do("POST", "auth/consents", `{"document_key":"terms","version":"v2"}`, 200)).Accepted {
		t.Fatal("closing user could not accept the new terms")
	}
	m.do("GET", inbox, "", 200)
	m.do("POST", inbox+"/read-all", "", 200)
	m.do("DELETE", "community/comments/"+c.ID, rev1, 200)
	m.do("DELETE", post, rev1, 200)
	m.do("DELETE", draftList+"/"+draft.ID, "", 204)
	m.do("POST", review+"/actions", `{"action":"withdraw"}`, 200)
	m.do("POST", path+"/withdraw", `{"expected_revision":2}`, 200)
	m.do("DELETE", path, `{"expected_revision":3}`, 200)
	m.do("DELETE", "profile/closure", "", 204)
	m.do("GET", "favorites/folders", "", 200)
	f.count(1, "SELECT count(*) FROM core.favorite_folders")
}

func TestConformanceLateWrites(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	ctx := t.Context()
	var profile, draft <-chan int
	err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
		// An uncommitted tombstone is invisible to the request's session lookup.
		var uid string
		if err := tx.QueryRow(ctx, `UPDATE identity.users SET status='closing',closure_effective_at=now() WHERE username='member' RETURNING id::text`).Scan(&uid); err != nil {
			return err
		}
		n, err := sqlc.New(tx).FinalizeClosure(ctx, uid)
		if err != nil || n != 1 {
			return fmt.Errorf("finalize %d: %w", n, err)
		}
		profile = requestStatus(f.member, "PATCH", "profile/me", `{"expected_revision":1,"display_name":"late","bio":"late"}`)
		draft = requestStatus(f.member, "POST", draftList, f.newDraftBody())
		f.waitBlocked(tx, 2)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if a, b := <-profile, <-draft; a != 403 || b != 403 {
		t.Fatalf("profile %d draft %d", a, b)
	}
	f.count(1, `SELECT count(*) FROM identity.users WHERE status='disabled' AND display_name='Deleted User' AND bio=''`)
	f.count(0, "SELECT count(*) FROM core.review_drafts")
}

func TestConformanceLateConsent(t *testing.T) {
	t.Parallel()
	for _, status := range []string{"closing", "disabled"} {
		t.Run(status, func(t *testing.T) {
			f := reviewClients(t)
			publishLegalVersion(t, f.root, "terms", "v2", false)
			ctx := t.Context()
			var response <-chan int
			err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
				// Session lookup still sees an active account until this transaction commits.
				if _, err := tx.Exec(ctx, `UPDATE identity.users SET status=$1,closure_effective_at=CASE WHEN $1='closing' THEN now() END WHERE username='member'`, status); err != nil {
					return err
				}
				response = requestStatus(f.member, "POST", "auth/consents", `{"document_key":"terms","version":"v2"}`)
				f.waitBlocked(tx, 1)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := <-response; got != 403 {
				t.Fatal(got)
			}
			f.count(0, `SELECT count(*) FROM identity.legal_consents WHERE version='v2'`)
		})
	}
}

func (f reviewFixture) startClosure() <-chan error {
	ctx := f.member.t.Context()
	done := make(chan error, 1)
	go func() {
		n, err := f.member.api.FinalizeExpiredClosures(ctx)
		if err == nil && n != 1 {
			err = fmt.Errorf("finalized %d accounts", n)
		}
		done <- err
	}()
	return done
}

func TestConformanceCommunityClosureOrder(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	ctx := t.Context()
	// The post belongs to another user. Only the like and comment belong to the closing account.
	const post = "community/posts/8111111111"
	f.member.do("PUT", post+"/like", "", 200)
	f.root.do("PUT", "admin/policies/community.default_moderation_mode", `{"school":"east","value":"pending","expected_revision":0}`, 200)
	c := decode[community.CommunityReceipt](t, f.member.do("POST", post+"/comments", `{"body":"pending"}`, 200))
	f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now() WHERE username='member'")
	var closed <-chan error
	err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT id FROM core.community_posts WHERE short_code='8111111111' FOR UPDATE"); err != nil {
			return err
		}
		closed = f.startClosure()
		f.waitBlocked(tx, 1)
		_, err := tx.Exec(ctx, "SELECT id FROM core.community_comments WHERE id=$1 FOR UPDATE NOWAIT", c.ID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-closed; err != nil {
		t.Fatal(err)
	}
	f.count(1, "SELECT count(*) FROM core.community_posts WHERE short_code='8111111111' AND like_count=0")
	f.count(1, "SELECT count(*) FROM core.community_comments WHERE id=$1 AND state='withdrawn'", c.ID)
	f.count(1, "SELECT count(*) FROM platform.moderation_tasks WHERE target_id=$1 AND state='failed'", c.ID)
}

// Hold the first review so the writer has to stop between community and
// reviews. The closer must queue behind the writer on the post, not on us.
func (f reviewFixture) writeDuringClosure(reviewID, path, body string, check func(pgx.Tx) error) {
	t := f.root.t
	t.Helper()
	ctx := t.Context()
	f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now() WHERE username='member'")
	var closed <-chan error
	var written <-chan int
	err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT id FROM core.reviews WHERE id=$1 FOR UPDATE", reviewID); err != nil {
			return err
		}
		written = requestStatus(f.root, "POST", path, body)
		f.waitBlocked(tx, 1)
		closed = f.startClosure()
		f.waitBlocked(tx, 2)
		f.count(1, `SELECT count(*) FROM pg_stat_activity closer
 JOIN pg_stat_activity writer ON writer.pid=ANY(pg_blocking_pids(closer.pid))
 WHERE closer.datname=current_database() AND closer.query LIKE '%core.community_posts%'
 AND $1=ANY(pg_blocking_pids(writer.pid))`, tx.Conn().PgConn().PID())
		return check(tx)
	})
	if err != nil {
		t.Fatal(err)
	}
	if status, closeErr := <-written, <-closed; status != 200 || closeErr != nil {
		t.Fatalf("%s: %d closure: %v", path, status, closeErr)
	}
	f.count(1, "SELECT count(*) FROM identity.users WHERE status='disabled' AND username='deleted_'||replace(id::text,'-','')")
}

func (f reviewFixture) pendingBatch() (reviews.Review, community.CommunityReceipt, string) {
	t := f.root.t
	t.Helper()
	f.policy(modePolicy, `"pending"`, 0)
	f.root.do("PUT", "admin/policies/community.default_moderation_mode", `{"school":"east","value":"pending","expected_revision":0}`, 200)
	r := f.post()
	tasks := f.waiting()
	if len(tasks) != 1 || tasks[0].ContentKind != "review" {
		t.Fatal(tasks)
	}
	post := decode[community.CommunityReceipt](t, f.member.do("POST", posts, square+fmt.Sprintf(`,"linked_kind":"course","linked_id":%q}`, f.course.ID), 200))
	// Reverse the request order so only LockTargets can put the post first.
	body := fmt.Sprintf(`{"items":[{"id":%q,"expected_revision":1},{"id":%q,"expected_revision":1}],"action":"approve"}`, tasks[0].ID, post.Task)
	return r, post, body
}

func TestConformanceBatchModerationDuringClosure(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	r, post, body := f.pendingBatch()
	f.writeDuringClosure(r.ID, taskList+"/batch", body, func(tx pgx.Tx) error {
		_, err := tx.Exec(t.Context(), "SELECT id FROM platform.moderation_tasks FOR UPDATE NOWAIT")
		return err
	})
	f.count(2, "SELECT count(*) FROM platform.moderation_tasks WHERE target_id IN ($1,$2) AND state='decided'", post.ID, r.ID)
	f.count(1, "SELECT count(*) FROM core.community_posts WHERE id=$1 AND state='published'", post.ID)
	f.count(1, "SELECT count(*) FROM core.reviews WHERE id=$1 AND state='published'", r.ID)
}

// Completing a task inserts a decision referencing the school. That FK must
// not wait on a merge that is itself waiting on the moderated post.
func TestConformanceBatchModerationDuringCourseMerge(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	const courses = "admin/schools/east/courses"
	dst := decode[catalog.CourseItem](t, f.root.do("POST", courses, `{"name":"Canonical"}`, 200))
	r, post, body := f.pendingBatch()
	var decided, merged <-chan int
	ctx := t.Context()
	err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT id FROM core.reviews WHERE id=$1 FOR UPDATE", r.ID); err != nil {
			return err
		}
		decided = requestStatus(f.root, "POST", taskList+"/batch", body)
		f.waitBlocked(tx, 1)
		merged = requestStatus(f.root, "POST", courses+"/"+f.course.ID+"/merge", mergeBody(dst.ID, 1, 1))
		f.waitBlocked(tx, 2)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if decision, merge := <-decided, <-merged; decision != 200 || merge != 200 {
		t.Fatalf("batch: %d merge: %d", decision, merge)
	}
	f.stats("course", f.course.ID, 0, 0)
	f.stats("course", dst.ID, 1, 5)
	f.count(2, "SELECT count(*) FROM platform.moderation_decisions WHERE target_id IN ($1,$2)", post.ID, r.ID)
	f.count(1, "SELECT count(*) FROM core.community_posts WHERE id=$1 AND linked_id=$2 AND state='published'", post.ID, dst.ID)
	f.count(1, "SELECT count(*) FROM core.reviews WHERE id=$1 AND target_id=$2 AND state='published'", r.ID, dst.ID)
}

type concurrentWrite struct {
	client             client
	method, path, body string
}

// Stop the first request after it has acquired the contested row. Release it
// only once the second request is waiting on the first, not on the test gate.
func (f reviewFixture) blockedWrites(first, second concurrentWrite, gate string, args ...any) {
	t := f.root.t
	t.Helper()
	ctx := t.Context()
	var a, b <-chan int
	err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, gate, args...); err != nil {
			return err
		}
		a = requestStatus(first.client, first.method, first.path, first.body)
		f.waitBlocked(tx, 1)
		b = requestStatus(second.client, second.method, second.path, second.body)
		f.waitBlocked(tx, 2)
		f.count(1, `SELECT count(*) FROM pg_stat_activity waiter
 JOIN pg_stat_activity holder ON holder.pid=ANY(pg_blocking_pids(waiter.pid))
 WHERE waiter.datname=current_database() AND $1=ANY(pg_blocking_pids(holder.pid))`, tx.Conn().PgConn().PID())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if x, y := <-a, <-b; x != 200 || y != 200 {
		t.Fatalf("%s: %d, %s: %d", first.path, x, second.path, y)
	}
}

func (f reviewFixture) courseMerge() (concurrentWrite, string) {
	const courses = "admin/schools/east/courses"
	dst := decode[catalog.CourseItem](f.root.t, f.root.do("POST", courses, `{"name":"Canonical"}`, 200))
	return concurrentWrite{f.root, "POST", courses + "/" + f.course.ID + "/merge", mergeBody(dst.ID, 1, 1)}, dst.ID
}

func (f reviewFixture) publishedResource(author client) (string, string) {
	r, body := f.resourceDraft(author)
	path := "resources/" + r.ID
	pending := decode[resourceResult](author.t, author.do("POST", path+"/submit", rev1, 200))
	f.decision(pending.Task, "approve")
	return path, strings.Replace(body, "{", `{"expected_revision":3,`, 1)
}

func TestConformanceSameAdminWrites(t *testing.T) {
	t.Parallel()
	t.Run("merge and create post", func(t *testing.T) {
		f := reviewClients(t)
		merge, dst := f.courseMerge()
		// The merge holds the school and will need the actor FK for its audit.
		f.blockedWrites(merge, concurrentWrite{f.root, "POST", posts, square + "}"},
			"SELECT id FROM core.courses WHERE id=$1 FOR UPDATE", f.course.ID)
		f.count(1, "SELECT count(*) FROM core.courses WHERE id=$1 AND canonical_id=$2", f.course.ID, dst)
		f.count(1, "SELECT count(*) FROM core.community_posts p JOIN identity.users u ON u.id=p.author_id WHERE u.username='admin' AND p.title='Stargazing'")
	})
	t.Run("decide and edit resource", func(t *testing.T) {
		f := reviewClients(t)
		reviewer := f.appealReviewer()
		r, body := f.resourceDraft(f.root)
		path := "resources/" + r.ID
		pending := decode[resourceResult](t, f.root.do("POST", path+"/submit", rev1, 200))
		f.root.do("POST", decisionPath(pending.Task), approve, 403)
		reviewer.decideAppeal(pending.Task, "approve")
		edit := strings.Replace(body, "{", `{"expected_revision":3,`, 1)
		report := decode[resourceResult](t, f.member.do("POST", path+"/requests", `{"kind":"report","category":"spam","reason":"test"}`, 200))
		// Rejecting the report keeps the resource revision valid for the edit.
		f.root.do("POST", decisionPath(report.Task), `{"action":"reject","expected_revision":1}`, 403)
		f.blockedWrites(concurrentWrite{reviewer, "POST", decisionPath(report.Task), `{"action":"reject","reason":"Independent review","expected_revision":1}`},
			concurrentWrite{f.root, "PUT", path, edit}, "SELECT id FROM platform.moderation_tasks WHERE id=$1 FOR UPDATE", report.Task)
		f.count(1, "SELECT count(*) FROM platform.moderation_decisions WHERE task_id=$1 AND action='reject'", report.Task)
		f.count(1, "SELECT count(*) FROM core.resources WHERE id=$1 AND revision=4 AND pending_version_id IS NOT NULL", report.ID)
	})
}

func TestConformanceReciprocalBindings(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	manager := f.root.createRole("manager", "platform.bindings.manage", "profiles.pii.read")
	f.root.grant("member", manager, "")
	reader := f.root.createRole("reader", "profiles.pii.read")
	reviewer := f.root.createRole("reviewer", "profiles.pii.read")
	ctx := t.Context()
	var a, b <-chan int
	err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
		// Both administrators hold their target user before the actor FK check.
		if _, err := tx.Exec(ctx, "LOCK TABLE platform.audit_logs IN SHARE MODE"); err != nil {
			return err
		}
		a = requestStatus(f.root, "POST", "admin/bindings", fmt.Sprintf(`{"username":"member","role_id":%q}`, reader))
		b = requestStatus(f.member, "POST", "admin/bindings", fmt.Sprintf(`{"username":"admin","role_id":%q,"reason":"delegate"}`, reviewer))
		f.waitBlocked(tx, 2)
		f.count(2, `SELECT count(*) FROM pg_stat_activity WHERE datname=current_database()
 AND $1=ANY(pg_blocking_pids(pid)) AND query LIKE '%INSERT INTO platform.audit_logs%'`, tx.Conn().PgConn().PID())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if x, y := <-a, <-b; x != 200 || y != 200 {
		t.Fatalf("reciprocal bindings: %d and %d", x, y)
	}
	f.count(2, "SELECT count(*) FROM platform.role_bindings WHERE role_id IN ($1,$2)", reader, reviewer)
}

func TestConformanceResourceCategoryDuringApproval(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	const categories = "admin/schools/east/resource-categories"
	cat := decode[resourceResult](t, f.root.do("POST", categories, `{"slug":"papers","names":{"zh-CN":"Papers"},"status":"active"}`, 200))
	path, edit := f.publishedResource(f.member)
	var old string
	if err := f.owner.QueryRow(t.Context(), "SELECT category_id::text FROM core.resources WHERE id=$1", strings.TrimPrefix(path, "resources/")).Scan(&old); err != nil {
		t.Fatal(err)
	}
	f.member.do("PUT", path, strings.Replace(edit, old, cat.ID, 1), 200)
	pending := decode[resourceResult](t, f.member.do("POST", path+"/submit", `{"expected_revision":4}`, 200))
	// Publication has taken KEY SHARE on the new category. Its decision
	// must still be able to reference the school held by the category writer.
	f.blockedWrites(concurrentWrite{f.root, "POST", decisionPath(pending.Task), approve},
		concurrentWrite{f.root, "PUT", categories + "/" + cat.ID, `{"slug":"papers","names":{"zh-CN":"Updated"},"status":"active","revision":1}`},
		"LOCK TABLE platform.moderation_decisions IN SHARE MODE")
	f.count(1, "SELECT count(*) FROM platform.moderation_decisions WHERE task_id=$1 AND content_kind='resource_edit' AND action='approve'", pending.Task)
	f.count(1, "SELECT count(*) FROM core.resources r JOIN core.resource_categories c ON c.id=r.category_id WHERE r.id=$1 AND c.id=$2 AND c.revision=2", pending.ID, cat.ID)
}

func TestConformanceEditDuringCourseMerge(t *testing.T) {
	t.Parallel()
	t.Run("resource", func(t *testing.T) {
		f := reviewClients(t)
		merge, dst := f.courseMerge()
		r, body := f.resourceDraft(f.member)
		edit := strings.Replace(body, "{", `{"expected_revision":1,`, 1)
		f.blockedWrites(concurrentWrite{f.member, "PUT", "resources/" + r.ID, edit}, merge,
			"SELECT id FROM core.resources WHERE id=$1 FOR UPDATE", r.ID)
		f.count(1, "SELECT count(*) FROM core.resources WHERE id=$1 AND course_id=$2 AND revision=3", r.ID, dst)
	})
	t.Run("linked post", func(t *testing.T) {
		f := reviewClients(t)
		merge, dst := f.courseMerge()
		post := decode[community.CommunityReceipt](t, f.member.do("POST", posts, square+fmt.Sprintf(`,"linked_kind":"course","linked_id":%q}`, f.course.ID), 200))
		edit := fmt.Sprintf(`{"expected_revision":1,"linked_kind":"course","linked_id":%q}`, dst)
		f.blockedWrites(concurrentWrite{f.member, "PATCH", "community/posts/" + post.Code, edit}, merge,
			"SELECT id FROM core.community_posts WHERE id=$1 FOR UPDATE", post.ID)
		f.count(1, "SELECT count(*) FROM core.community_posts WHERE id=$1 AND linked_id=$2 AND revision=2", post.ID, dst)
	})
}

func TestConformanceBlobReleaseOrder(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	ctx := t.Context()
	// Two owners share the same three blobs, inserted in reverse UUID order.
	const prefix = "11111111-1111-7111-8111-11111111111"
	f.exec(`WITH blobs AS (
 INSERT INTO core.media_blobs(id,storage_driver,object_key,sha256,size_bytes,stored_size_bytes,mime_type,ref_count,state)
 SELECT ($1::text||i)::uuid,'local','blobs/00/'||$1||i,lpad(i::text,64,'0'),1,1,'text/plain',2,'ready'
 FROM generate_series(3,1,-1) i ORDER BY i DESC RETURNING id,sha256)
 INSERT INTO core.media_assets(owner_id,blob_id,purpose,filename,mime_type,size_bytes,sha256,state)
 SELECT u.id,b.id,'resource_file','test.txt','text/plain',1,b.sha256,'staging'
 FROM blobs b,identity.users u WHERE u.username IN ('admin','member')`, prefix)
	done := make(chan error, 2)
	err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
		const lock = "SELECT id FROM core.media_blobs WHERE id=$1 FOR UPDATE"
		if _, err := tx.Exec(ctx, lock, prefix+"2"); err != nil {
			return err
		}
		for i, name := range []string{"admin", "member"} {
			var uid string
			if err := tx.QueryRow(ctx, "SELECT id::text FROM identity.users WHERE username=$1", name).Scan(&uid); err != nil {
				return err
			}
			go func() {
				done <- pgx.BeginFunc(ctx, f.root.api.Pool(), func(tx pgx.Tx) error {
					return attachment.Release(ctx, tx, uid, "")
				})
			}()
			f.waitBlocked(tx, i+1)
		}
		tag, err := tx.Exec(ctx, "SELECT id FROM core.media_blobs WHERE id=$1 FOR KEY SHARE SKIP LOCKED", prefix+"1")
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 0 {
			return fmt.Errorf("first blob was not prelocked for update")
		}
		_, err = tx.Exec(ctx, lock+" NOWAIT", prefix+"3")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	f.count(3, "SELECT count(*) FROM core.media_blobs WHERE ref_count=0 AND id::text LIKE $1", prefix+"%")
}

func TestConformanceCatalogCommentOrder(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	ctx := t.Context()
	const courses = "admin/schools/east/courses"
	dst := decode[catalog.CourseItem](t, f.root.do("POST", courses, `{"name":"Canonical"}`, 200))
	body := square + fmt.Sprintf(`,"linked_kind":"course","linked_id":%q,"campus_id":%q}`, f.course.ID, *f.course.CampusID)
	post := decode[community.CommunityReceipt](t, f.member.do("POST", posts, body, 200))
	f.root.do("POST", "community/posts/"+post.Code+"/requests", `{"kind":"report","reason":"review"}`, 200)
	// Put the largest ID first on disk. Block the middle comment while the
	// post has a waiting task that must remain untouched until all are locked.
	const prefix = "11111111-1111-7111-8111-11111111111"
	f.exec(`INSERT INTO core.community_comments(id,post_id,school_id,campus_id,author_id,state,body)
 SELECT ($1::text||i)::uuid,id,school_id,campus_id,author_id,'pending','Comment'
 FROM core.community_posts,generate_series(3,1,-1)i WHERE id=$2 ORDER BY i DESC`, prefix, post.ID)
	var merged <-chan int
	err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
		const lock = "SELECT id FROM core.community_comments WHERE id=$1 FOR UPDATE"
		if _, err := tx.Exec(ctx, lock, prefix+"2"); err != nil {
			return err
		}
		merged = requestStatus(f.root, "POST", courses+"/"+f.course.ID+"/merge", mergeBody(dst.ID, 1, 1))
		f.waitBlocked(tx, 1)
		tag, err := tx.Exec(ctx, lock+" SKIP LOCKED", prefix+"1")
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 0 {
			return fmt.Errorf("first comment was not locked")
		}
		if _, err = tx.Exec(ctx, lock+" NOWAIT", prefix+"3"); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, "SELECT id FROM platform.moderation_tasks WHERE target_id=$1 FOR UPDATE NOWAIT", post.ID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if status := <-merged; status != 200 {
		t.Fatal(status)
	}
	f.count(3, "SELECT count(*) FROM core.community_comments WHERE post_id=$1 AND campus_id IS NULL AND revision=2", post.ID)
	f.count(1, "SELECT count(*) FROM platform.moderation_tasks WHERE target_id=$1 AND campus_id IS NULL AND target_revision=2", post.ID)
}

func TestConformanceTeacherMergeDuringClosure(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	const teachers = "admin/schools/east/teachers"
	src := f.course.TeacherIDs[0]
	dst := decode[catalog.Teacher](t, f.root.do("POST", teachers, `{"name":"Canonical"}`, 200))
	course := f.post()
	mentor := decode[reviews.Review](t, f.member.do("POST", reviewList, fmt.Sprintf(`{"kind":"mentor","target_kind":"teacher","target_id":%q,"body":"Mentor feedback"}`, src), 200))
	f.member.do("POST", draftList, fmt.Sprintf(`{"school":"east","kind":"course","target_kind":"course","target_id":%q,"payload":{"teacher_ids":[%q],"term_id":%q}}`, f.course.ID, src, f.terms[0].ID), 200)
	f.member.do("POST", draftList, fmt.Sprintf(`{"school":"east","kind":"mentor","target_kind":"teacher","target_id":%q,"payload":{}}`, src), 200)
	post := decode[community.CommunityReceipt](t, f.member.do("POST", posts, square+fmt.Sprintf(`,"linked_kind":"teacher","linked_id":%q}`, src), 200))
	resource, _ := f.resourceDraft(f.member)
	f.exec("UPDATE core.resources SET teacher_id=$1 WHERE id=$2", src, resource.ID)
	favorite(t, f.member, "teacher", src)

	f.writeDuringClosure(course.ID, teachers+"/"+src+"/merge", mergeBody(dst.ID, 1, 1), func(tx pgx.Tx) error {
		// The earlier course review is linked only via review_teachers. At its
		// lock barrier resources must be held, but the later mentor review,
		// both kinds of draft and favorites must still be free.
		tag, err := tx.Exec(t.Context(), "SELECT id FROM core.resources WHERE id=$1 FOR UPDATE SKIP LOCKED", resource.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 0 {
			return fmt.Errorf("teacher merge reached reviews before resources")
		}
		_, err = tx.Exec(t.Context(), `SELECT id FROM core.reviews FOR UPDATE NOWAIT;
 SELECT id FROM core.review_drafts FOR UPDATE NOWAIT;
 SELECT id FROM core.favorite_items FOR UPDATE NOWAIT;
 SELECT id FROM platform.moderation_tasks FOR UPDATE NOWAIT`)
		return err
	})
	f.count(1, "SELECT count(*) FROM core.community_posts WHERE id=$1 AND linked_id=$2", post.ID, dst.ID)
	f.count(1, "SELECT count(*) FROM core.resources WHERE id=$1 AND teacher_id=$2 AND state='removed'", resource.ID, dst.ID)
	f.count(1, "SELECT count(*) FROM core.media_assets a JOIN core.media_blobs b ON b.id=a.blob_id WHERE a.target_id=$1 AND a.state='deleted' AND b.ref_count=0", resource.ID)
	f.count(1, "SELECT count(*) FROM core.review_teachers WHERE review_id=$1 AND teacher_id=$2", course.ID, dst.ID)
	f.count(1, "SELECT count(*) FROM core.reviews WHERE id=$1 AND target_id=$2", mentor.ID, dst.ID)
	f.count(0, "SELECT count(*) FROM core.review_drafts")
	f.count(0, "SELECT count(*) FROM core.favorite_items")
}

func TestConformanceMergeDuringClosure(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	ctx := t.Context()
	r := f.post()
	f.member.do("POST", draftList, f.newDraftBody(), 200)
	var target string
	if err := f.owner.QueryRow(ctx, `SELECT id::text FROM core.courses WHERE id<>$1 AND school_id=(SELECT school_id FROM core.courses WHERE id=$1) AND status='active' LIMIT 1`, f.course.ID).Scan(&target); err != nil {
		t.Fatal(err)
	}
	f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now() WHERE username='member'")
	var closed <-chan error
	var merged <-chan int
	err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT id FROM core.reviews WHERE id=$1 FOR UPDATE", r.ID); err != nil {
			return err
		}
		merged = requestStatus(f.root, "POST", "admin/schools/east/courses/"+f.course.ID+"/merge",
			fmt.Sprintf(`{"source_revision":1,"target_revision":1,"target_id":%q,"reason":"test"}`, target))
		f.waitBlocked(tx, 1)
		closed = f.startClosure()
		f.waitBlocked(tx, 2)
		// Both operations must be waiting on reviews without owning the draft.
		_, err := tx.Exec(ctx, "SELECT id FROM core.review_drafts FOR UPDATE NOWAIT")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if status, closeErr := <-merged, <-closed; status != 200 || closeErr != nil {
		t.Fatalf("merge: %d closure: %v", status, closeErr)
	}
	f.count(1, "SELECT count(*) FROM core.reviews WHERE id=$1 AND target_id=$2", r.ID, target)
	f.count(0, "SELECT count(*) FROM core.review_drafts")
}

func TestConformanceClosureCleaner(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m := f.member
	published := f.post()
	path := "reviews/" + published.ShortCode
	m.do("POST", draftList, f.newDraftBody(), 200)
	f.policy(modePolicy, `"pending"`, 0)
	pending := f.post()
	f.exec("UPDATE core.reviews SET published_at=now()-interval '1 hour' WHERE id=$1", published.ID)
	m.do("POST", path+"/actions", `{"action":"append","body":"held"}`, 200)
	f.policy(modePolicy, `"flagged"`, 1)
	m.do("POST", path+"/replies", `{"body":"held reply"}`, 200)
	hidden := f.post()
	f.exec("UPDATE core.reviews SET state='hidden' WHERE id=$1", hidden.ID)
	resource, _ := f.resourceDraft(f.member)
	sub := decode[resourceResult](t, m.do("POST", "resources/"+resource.ID+"/submit", rev1, 200))
	f.decision(sub.Task, "approve")
	m.do("POST", "resources/"+resource.ID+"/requests", `{"kind":"delete_request","reason":"remove"}`, 200)
	appealed, _ := f.resourceDraft(f.member)
	pendingResource := decode[resourceResult](t, m.do("POST", "resources/"+appealed.ID+"/submit", rev1, 200))
	f.decision(pendingResource.Task, "hide")
	m.do("POST", "resources/"+appealed.ID+"/requests", `{"kind":"appeal","reason":"Reconsider"}`, 200)
	f.count(6, "SELECT count(*) FROM platform.moderation_tasks WHERE state='waiting' AND module IN ('reviews','resources')")
	f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now() WHERE username='member'")
	if n, err := m.api.FinalizeExpiredClosures(t.Context()); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	f.count(0, "SELECT count(*) FROM core.review_drafts")
	f.stats("course", f.course.ID, 1, 5)
	f.count(3, "SELECT count(*) FROM core.reviews WHERE state='withdrawn'")
	f.count(1, "SELECT count(*) FROM core.review_appends WHERE state='removed'")
	f.count(6, "SELECT count(*) FROM platform.moderation_tasks WHERE state='failed'")
	f.count(1, "SELECT count(*) FROM core.resources WHERE id=$1 AND state='published'", resource.ID)
	f.root.do("GET", path, "", 200)
	f.root.do("GET", "reviews/"+pending.ShortCode, "", 404)
}

func TestConformanceRevokeDuringWrite(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	ctx := t.Context()
	f.policy(modePolicy, `"published"`, 0)
	role := f.root.createRole("operator", "platform.policies.manage", catalogManage)
	var target string
	if err := f.owner.QueryRow(ctx, `SELECT id::text FROM core.courses WHERE id<>$1 AND school_id=(SELECT school_id FROM core.courses WHERE id=$1) LIMIT 1`, f.course.ID).Scan(&target); err != nil {
		t.Fatal(err)
	}
	const prefix = "admin/schools/east/"
	for _, tc := range []struct{ name, lock, arg, method, path, body string }{
		{"policy", "SELECT 1 FROM platform.policies WHERE key=$1 FOR UPDATE", "reviews." + modePolicy, "PUT", "admin/policies/reviews." + modePolicy, `{"value":"pending","school":"east","reason":"test","expected_revision":1}`},
		{"term", "SELECT 1 FROM core.terms WHERE id=$1 FOR UPDATE", f.terms[0].ID, "PATCH", prefix + "terms/" + f.terms[0].ID, `{"expected_revision":1,"name":"new","reason":"test"}`},
		{"course", "SELECT 1 FROM core.courses WHERE id=$1 FOR UPDATE", f.course.ID, "PATCH", prefix + "courses/" + f.course.ID, `{"revision":1,"name":"new","reason":"test"}`},
		{"merge", "SELECT 1 FROM core.schools WHERE slug=$1 FOR UPDATE", "east", "POST", prefix + "courses/" + f.course.ID + "/merge", fmt.Sprintf(`{"source_revision":1,"target_revision":1,"target_id":%q,"reason":"test"}`, target)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			binding := f.root.grant("member", role, "")
			var status <-chan int
			err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, tc.lock, tc.arg); err != nil {
					return err
				}
				status = requestStatus(f.member, tc.method, tc.path, tc.body)
				f.waitBlocked(tx, 1)
				_, err := tx.Exec(ctx, "DELETE FROM platform.role_bindings WHERE id=$1", binding)
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := <-status; got != 403 {
				t.Fatal(got)
			}
		})
	}
}

func TestConformanceModerationCategories(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	root, m := f.root, f.member
	r := f.post()
	path := "reviews/" + r.ShortCode
	p := decode[community.CommunityReceipt](t, m.do("POST", posts, square+"}", 200))
	resource, _ := f.resourceDraft(f.member)
	m.do("POST", "resources/"+resource.ID+"/submit", rev1, 200)
	const bad = `{"kind":"report","category":"SECRET-CATEGORY","reason":"test"}`
	root.do("POST", "resources/"+resource.ID+"/requests", bad, 422)
	root.do("POST", "community/posts/"+p.Code+"/requests", bad, 422)
	root.do("POST", path+"/actions", strings.Replace(bad, "kind", "action", 1), 422)
	summary := decode[appcore.ModerationSummary](t, root.do("GET", "admin/moderation/summary", "", 200))
	if len(summary.Kinds) == 0 {
		t.Fatal("missing moderation registry")
	}
	const invalid = `{"action":"approve","expected_revision":1,"category":"SECRET-CATEGORY"}`
	for i, spec := range summary.Kinds {
		var id string
		err := f.owner.QueryRow(t.Context(), `WITH target AS (
    SELECT school_id,uuidv7() AS id,author_id FROM core.reviews WHERE id=$4
 ), prior AS (
    INSERT INTO platform.moderation_decisions(school_id,module,content_kind,target_id,target_revision,action,actor_id,applied_revision,adverse)
    SELECT school_id,$2,replace($3::text,'_appeal',''),id,1,'hide',author_id,2,true FROM target WHERE right($3::text,7)='_appeal'
    RETURNING id
 )
 INSERT INTO platform.moderation_tasks(ticket_no,school_id,module,content_kind,target_id,target_revision,reporter_id,appeal_decision_id,group_id,payload)
 SELECT $1,school_id,$2,$3,id,2,author_id,(SELECT id FROM prior),
 CASE WHEN $2='wiki' THEN 'wiki.'||uuidv7() ELSE '*' END,
 CASE WHEN $3='wiki_report' THEN jsonb_build_object('revision_id',uuidv7()) ELSE '{}'::jsonb END FROM target RETURNING id::text`, fmt.Sprintf("RV%012d", i+1), spec.Module, spec.Kind, r.ID).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		if got := decode[Problem](t, root.do("POST", decisionPath(id), invalid, 422)); got.Code != "invalid" {
			t.Fatal(spec.Kind, got)
		}
	}
	root.do("POST", reviewAdmin+r.ID+"/moderate", invalid, 422)
	root.do("POST", reviewAdmin+r.ID+"/moderate", `{"action":"hide","expected_revision":1,"category":"spam"}`, 200)
	root.do("POST", reviewAdmin+r.ID+"/moderate", `{"action":"restore","expected_revision":2,"category":"spam"}`, 200)
	for _, url := range []string{path, reviewList} {
		got := m.do("GET", url, "", 200).Body.String()
		if strings.Contains(got, "SECRET-CATEGORY") || strings.Contains(got, `"moderation_reason_code":"spam"`) {
			t.Fatal(got)
		}
	}
	f.count(0, "SELECT count(*) FROM platform.moderation_tasks WHERE category='SECRET-CATEGORY'")
}

func TestConformanceVotes(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	r := f.post()
	reply := decode[reviews.Review](t, f.root.do("POST", "reviews/"+r.ShortCode+"/replies", `{"body":"response"}`, 200))
	f.member.do("PUT", "reviews/"+reply.ShortCode+"/vote", `{"vote":1}`, 200)
	check := func(visible bool) {
		got := decode[reviews.ReviewVotesPage](t, f.member.do("GET", "me/review-votes", "", 200))
		if got.Items == nil || slices.ContainsFunc(got.Items, func(v reviews.MyReviewVote) bool { return v.ReviewID == reply.ID }) != visible {
			t.Fatal(got)
		}
	}
	check(true)
	f.exec("UPDATE core.reviews SET state='hidden' WHERE id=$1", r.ID)
	check(false)
	f.exec("UPDATE core.reviews SET state='published' WHERE id=$1", r.ID)
	f.exec("UPDATE core.schools SET status='inactive' WHERE slug='east'")
	check(false)
}

func TestConformanceUnreadTimestamp(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	get := func() notifications.UnreadSummary {
		return decode[notifications.UnreadSummary](t, f.member.do("GET", unread, "", 200))
	}
	if get().LatestUpdatedAt != nil {
		t.Fatal("empty inbox")
	}
	f.exec(`INSERT INTO core.notifications(owner_id,box,kind,source_module,target_kind,title_key,updated_at)
 SELECT id,'interaction','interaction','community','community_post','interaction.like',now()-interval '1 hour' FROM identity.users WHERE username='member'`)
	first := get()
	f.exec("UPDATE core.notifications SET updated_at=now(),actor_count=actor_count+1")
	second := get()
	if first.Count != 1 || second.Count != first.Count || first.LatestUpdatedAt == nil || second.LatestUpdatedAt == nil || !second.LatestUpdatedAt.After(*first.LatestUpdatedAt) {
		t.Fatal(first, second)
	}
}

func TestConformanceZeroRatingThreshold(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	ctx := t.Context()
	q := sqlc.New(f.owner)
	// JSON null decodes to the zero value of a float64. Check the raw queries
	// with pointers so an unrated target must actually return a numeric zero.
	check := func(id string, data []byte, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		var result struct {
			Score  *float64
			Scores map[string]*float64
		}
		if err := json.Unmarshal(data, &result); err != nil {
			t.Fatal(err)
		}
		score := result.Score
		if id != "" {
			score = result.Scores[id]
		}
		if score == nil || *score != 0 {
			t.Errorf("expected numeric zero for %q, got %s", id, data)
		}
	}
	course, teacher := f.course.ID, f.course.TeacherIDs[0]
	data, err := q.BrowseCourses(ctx, sqlc.BrowseCoursesParams{School: "east", CourseID: course, Ordering: "recommend", PageSize: 1})
	check(course, data, err)
	data, err = q.BrowseTeachers(ctx, sqlc.BrowseTeachersParams{School: "east", TeacherID: teacher, Ordering: "recommend", PageSize: 1})
	check(teacher, data, err)
	var sid string
	if err := f.owner.QueryRow(ctx, "SELECT id::text FROM core.schools WHERE slug='east'").Scan(&sid); err != nil {
		t.Fatal(err)
	}
	data, err = q.LockCourse(ctx, sqlc.LockCourseParams{SchoolID: sid, ID: course})
	check("", data, err)
}

type planNode struct {
	Type          string     `json:"Node Type"`
	Relation      string     `json:"Relation Name"`
	Index         string     `json:"Index Name"`
	OneTimeFilter string     `json:"One-Time Filter"`
	Children      []planNode `json:"Plans"`
}

// pgx uses the simple protocol for statements without arguments. Capture the
// generated purge statements for EXPLAIN without executing a deletion.
type purgePlan struct {
	sqlc.DBTX
	statement string
}

func (p *purgePlan) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	p.statement = sql
	return pgconn.CommandTag{}, nil
}

func TestConformanceGenericPlans(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	f.post()
	// Use multiple schools and authors to exercise both scope and author
	// indexes with sequential scans available to the planner.
	f.exec(`INSERT INTO core.courses(short_code,school_id,course_code,name)
 SELECT (8000000000+i)::text,id,'TEST'||i,'Catalog '||i FROM core.schools CROSS JOIN generate_series(1,3500) i WHERE slug='east';
 INSERT INTO core.teachers(short_code,school_id,name)
 SELECT (8000000000+i)::text,id,'Faculty '||i FROM core.schools CROSS JOIN generate_series(1,1500) i WHERE slug='east';
 INSERT INTO core.schools(slug,name) SELECT 'school-'||i,'School '||i FROM generate_series(1,32)i;
 INSERT INTO core.courses(short_code,school_id,name)
 SELECT (9000000000+row_number() OVER ())::text,id,'Course' FROM core.schools WHERE slug LIKE 'school-%';
 INSERT INTO core.resource_categories(school_id,slug,names)
 SELECT id,'notes','{}' FROM core.schools WHERE slug LIKE 'school-%';
 INSERT INTO core.community_posts(short_code,school_id,zone,channel,author_id,state,title,body)
 SELECT (8000000000+row_number() OVER ())::text,s.id,'square','campus',u.id,'published','Title','Body'
 FROM core.schools s,identity.users u,generate_series(1,120)i WHERE s.slug LIKE 'school-%' AND u.username='member';
 INSERT INTO core.resources(short_code,school_id,course_id,uploader_id,category_id,title,origin_kind,state,published_at)
 SELECT (8000000000+row_number() OVER ())::text,k.school_id,c.id,u.id,k.id,'File','original','published',now()-i*interval '1 minute'
 FROM core.resource_categories k JOIN core.courses c USING(school_id),identity.users u,generate_series(1,120)i
 WHERE k.slug='notes' AND u.username='member';
 WITH versions AS (INSERT INTO core.resource_versions(resource_id,version_no,state,category_id,title,origin_kind)
 SELECT id,1,state,category_id,title,origin_kind FROM core.resources WHERE title='File' RETURNING id,resource_id)
 UPDATE core.resources r SET active_version_id=v.id FROM versions v WHERE r.id=v.resource_id;
 INSERT INTO core.notifications(owner_id,box,kind,source_module,target_kind,title_key,updated_at)
 SELECT id,'system','account','identity','account','account.closure_requested',now()-i*interval '1 hour' FROM identity.users CROSS JOIN generate_series(1,3500)i;
 WITH authors AS (INSERT INTO identity.users(username,display_name)
 SELECT 'reviewer'||i,'Reviewer' FROM generate_series(0,99)i RETURNING id,username)
 INSERT INTO core.reviews(short_code,school_id,kind,target_kind,target_id,author_id,term_id,enrollment_status,enrollment_verified,body,state,ratings)
 SELECT c.short_code,r.school_id,r.kind,r.target_kind,c.id,u.id,r.term_id,r.enrollment_status,r.enrollment_verified,'Review','published',r.ratings
 FROM core.reviews r JOIN core.courses c ON c.school_id=r.school_id AND c.course_code LIKE 'TEST%'
 JOIN authors u ON u.username='reviewer'||(c.short_code::bigint % 100);
 WITH fixture_grants AS (INSERT INTO identity.session_grants(user_id,idle_until,absolute_until) SELECT id,now()+interval '30 days',now()+interval '90 days' FROM identity.users RETURNING grant_id,user_id)
 INSERT INTO identity.sessions(grant_id,user_id,token_hash,csrf_token,expires_at)
 SELECT (SELECT grant_id FROM fixture_grants WHERE user_id=id),id,i::text::bytea,'test',now()+i*interval '1 hour' FROM identity.users CROSS JOIN generate_series(1,4000)i WHERE username='member';
 INSERT INTO platform.idempotency_replays(scope,idempotency_key,request_hash,status_code,response_body,expires_at)
 SELECT 'test',i::text,''::bytea,200,'{}',now()+i*interval '1 hour' FROM generate_series(1,4000)i;
 INSERT INTO core.community_posts(short_code,school_id,zone,channel,author_id,state,title,body)
 SELECT (8300000000+row_number() OVER ())::text,s.id,'square','campus',u.id,'published','Title','Body'
 FROM core.schools s,identity.users u WHERE s.slug='school-1' AND u.username LIKE 'reviewer%';
 INSERT INTO core.favorite_folders(owner_id,is_default) SELECT id,true FROM identity.users WHERE username LIKE 'reviewer%';
 INSERT INTO core.favorite_items(owner_id,folder_id,target_kind,target_id,target_code,school_slug,title_snapshot)
 SELECT f.owner_id,f.id,'course',c.id,c.short_code,'east',c.name FROM core.favorite_folders f
 CROSS JOIN (SELECT id,short_code,name FROM core.courses WHERE course_code LIKE 'TEST%' LIMIT 50) c;
 UPDATE core.community_posts SET title='张伟 Calculus 观星 望远镜' WHERE short_code='8111111111'`)
	f.exec("VACUUM ANALYZE core.favorite_items,core.schools,core.notifications,core.courses,core.teachers,core.review_target_stats,core.reviews,core.resources,core.community_posts,identity.sessions,platform.idempotency_replays")

	// Inspect the statements prepared by real route requests on a single session.
	ctx := t.Context()
	m := f.member
	cfg := m.api.Pool().Config()
	cfg.MaxConns = 1
	cfg.ConnConfig.RuntimeParams["plan_cache_mode"] = "force_generic_plan"
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	m.api, err = New().Build(m.api.Config(), pool)
	if err != nil {
		t.Fatal(err)
	}
	m.do("GET", unread, "", 200)
	m.do("GET", inbox+"?unread_only=true", "", 200)
	m.do("GET", "favorites/items", "", 200)
	m.do("GET", "favorites/items?sort=name", "", 200)
	m.do("GET", "schools/east/courses?sort=recommend", "", 200)
	m.do("GET", "schools/east/teachers?sort=recommend", "", 200)
	m.do("GET", reviewList+"/summary?target_kind=course&target_id="+f.course.ID, "", 200)
	m.do("GET", reviewList, "", 200)
	m.do("GET", resourceList, "", 200)
	m.do("GET", resourceList+"?sort=title", "", 200)
	m.do("GET", posts, "", 200)
	m.do("GET", "me/posts", "", 200)
	admin := f.root
	admin.api = m.api
	admin.do("GET", "admin/community/posts?q=calculus", "", 200)
	m.do("GET", "schools/east/search?q=calculus", "", 200)
	for _, tc := range []struct {
		query string
		want  []string
	}{
		{"张", []string{"张"}},
		{"C", []string{"c"}},
		{"calculus", []string{"ca", "al", "lc", "cu", "ul", "lu", "us"}},
		{"观星 望远镜", []string{"观星", "望远", "远镜"}},
	} {
		f.count(1, `SELECT count(*) FROM core.search_query_tokens(ARRAY[$1::text]) t
 WHERE t @> $2::text[] AND cardinality(t)=cardinality($2) AND core.search_tokens(ARRAY['张伟 Calculus 观星 望远镜']) @> t`, tc.query, tc.want)
		hits := decode[catalog.SearchPage](t, m.do("GET", "schools/east/search?kind=post&q="+url.QueryEscape(tc.query), "", 200))
		if !slices.ContainsFunc(hits.Items, func(hit catalog.SearchHit) bool { return hit.ShortCode == "8111111111" }) {
			t.Fatalf("%q: %+v", tc.query, hits)
		}
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var capture purgePlan
	purge := sqlc.New(&capture)
	if _, err := purge.ExpireSessions(ctx); err != nil {
		t.Fatal(err)
	}
	sessions := capture.statement
	if _, err := purge.ExpireReplays(ctx); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, table, index, sql string }{
		{"NotificationUnreadCount", "notifications", "notifications_owner_unread", ""},
		{"ListUnreadNotificationIDs", "notifications", "notifications_owner_unread", ""},
		{"ReviewStats", "reviews", "reviews_target", ""},
		{"BrowseReviews", "", "reviews_author", ""},
		{"BrowseCourses", "reviews", "", ""},
		{"BrowseTeachers", "reviews", "", ""},
		{"ListFavoriteItemsNewest", "favorite_items", "favorite_items_owner", ""},
		{"ListFavoriteItemsName", "favorite_items", "favorite_items_owner", ""},
		{"SearchCatalog", "courses", "courses_search", ""},
		{"SearchResources", "resources", "resources_search", ""},
		{"SearchPosts", "community_posts", "community_posts_tokens", ""},
		{"BrowseResourcesRecent", "resources", "resources_school_browse", ""},
		{"BrowseResourcesTitle", "resources", "resources_school_browse", ""},
		{"ListCommunityPostsPublic", "community_posts", "community_school_browse", ""},
		{"ListCommunityPostsMine", "community_posts", "community_posts_author", ""},
		{"ListCommunityPostsAdminSearch", "community_posts", "community_posts_tokens", ""},
		{"expireSessions", "sessions", "sessions_effective_expiry", sessions},
		{"expireReplays", "idempotency_replays", "replays_expiry", capture.statement},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var result []struct{ Plan planNode }
			explain := "EXPLAIN (FORMAT JSON) "
			if tc.sql != "" {
				explain += tc.sql
			} else {
				match := "-- name: " + tc.name + " "
				var name string
				var count int
				if err := tx.QueryRow(ctx, `SELECT name,cardinality(parameter_types) FROM pg_prepared_statements
 WHERE strpos(statement,$1)>0 AND generic_plans>0`, match).Scan(&name, &count); err != nil {
					t.Fatal(err)
				}
				explain += "EXECUTE " + pgx.Identifier{name}.Sanitize() + "(" + strings.Repeat("NULL,", count-1) + "NULL)"
			}
			if err := tx.QueryRow(ctx, explain).Scan(&result); err != nil {
				t.Fatal(err)
			}
			indexed := false
			seen := map[string]bool{}
			var gates []string
			var visit func(planNode)
			visit = func(n planNode) {
				seen[n.Relation] = true
				if n.Type == "Result" && n.OneTimeFilter != "" {
					gates = append(gates, n.OneTimeFilter)
				}
				if tc.index == "" && tc.table == "reviews" && n.Relation == "reviews" {
					t.Error("catalog read queried reviews")
				}
				if n.Relation == tc.table && tc.table != "" && n.Type == "Seq Scan" {
					t.Errorf("sequential scan on %s", n.Relation)
				}
				if strings.HasPrefix(tc.name, "ListFavoriteItems") && n.Type == "Seq Scan" && slices.Contains([]string{"courses", "teachers", "resources", "community_posts", "reviews"}, n.Relation) {
					t.Errorf("favorites scanned %s", n.Relation)
				}
				if n.Index == tc.index && tc.index != "" {
					indexed = true
					t.Log(n.Index)
				}
				for _, child := range n.Children {
					visit(child)
				}
			}
			visit(result[0].Plan)
			if tc.name == "BrowseReviews" {
				for _, audience := range []string{"member", "admin", "mine"} {
					if !slices.Contains(gates, "($1 = '"+audience+"'::text)") {
						t.Errorf("missing one-time filter for %s: %v", audience, gates)
					}
				}
			}
			if strings.HasPrefix(tc.name, "ListFavoriteItems") {
				for _, table := range []string{"courses", "teachers", "resources", "community_posts", "reviews"} {
					if !seen[table] {
						t.Errorf("missing target %s", table)
					}
				}
			} else if tc.index == "" && !seen["review_target_stats"] {
				t.Error("missing materialized stats")
			}
			if tc.index != "" && !indexed {
				t.Errorf("missing %s: %+v", tc.index, result)
			}
		})
	}
}

type cleanupJob struct{ kind string }

func (j cleanupJob) Kind() string { return j.kind }

func TestConformanceRiver(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	f.exec(`WITH fixture_grants AS (INSERT INTO identity.session_grants(user_id,idle_until,absolute_until) SELECT id,now()+interval '30 days',now()+interval '90 days' FROM identity.users RETURNING grant_id,user_id)
 INSERT INTO identity.sessions(grant_id,user_id,token_hash,csrf_token,expires_at,revoked_at)
 SELECT (SELECT grant_id FROM fixture_grants WHERE user_id=id),id,i::text::bytea,'fixture',CASE WHEN i>1001 THEN now()+interval '1 day' ELSE now()-interval '8 days' END,
 CASE WHEN i=1002 THEN now()-interval '8 days' END FROM identity.users,generate_series(1,1003)i WHERE username='member';
 INSERT INTO identity.auth_exchange_codes(user_id,code_hash,client_kind,purpose,code_challenge,expires_at,used_at)
 SELECT id,i::text::bytea,'miniprogram','wechat_bind','',
 CASE WHEN i<1002 THEN now()-interval '25 hours' ELSE now() END,
 CASE WHEN i=1002 THEN now()-interval '25 hours' END
 FROM identity.users,generate_series(1,1003)i WHERE username='member';
 WITH fixture_grants AS (INSERT INTO identity.session_grants(user_id,idle_until,absolute_until) SELECT id,now()+interval '30 days',now()+interval '90 days' FROM identity.users RETURNING grant_id,user_id)
 INSERT INTO identity.sessions(grant_id,user_id,token_hash,csrf_token,expires_at,auth_kind,client_kind,refresh_token_hash,
 refresh_expires_at,token_family_id,revoked_at,rotated_at)
 SELECT (SELECT grant_id FROM fixture_grants WHERE user_id=id),id,('bearer'||i)::bytea,'',now()-interval '8 days','bearer','native',i::text::bytea,now()+interval '1 day',uuidv7(),
 CASE WHEN i=2 THEN now()-interval '8 days' END,CASE WHEN i=2 THEN now()-interval '8 days' END
 FROM identity.users,generate_series(1,2)i WHERE username='member';
 INSERT INTO platform.idempotency_replays(scope,idempotency_key,request_hash,status_code,response_body,expires_at)
 SELECT 'fixture',i::text,''::bytea,200,'{}',now()-interval '1 day' FROM generate_series(1,1001)i;
 INSERT INTO core.resource_packages(owner_id,school_id,file_ids,expires_at)
 SELECT u.id,s.id,'{}',now()+i*interval '1 day' FROM identity.users u,core.schools s,generate_series(-1,1)i WHERE username='member' AND slug='east';
 INSERT INTO core.media_uploads(id,owner_id,filename,purpose,declared_size,staging_key,cleaned,state,updated_at)
 SELECT x.id,u.id,'a.txt','resource_file',1,x.id::text,true,'aborted',now()-interval '2 days'
 FROM identity.users u CROSS JOIN (SELECT uuidv7() id)x WHERE username='member';
 CREATE SEQUENCE core.delivery_attempt;
 CREATE FUNCTION core.fail_once() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog AS $$
 BEGIN IF nextval('core.delivery_attempt')=1 THEN RAISE EXCEPTION 'test transient' USING ERRCODE='40001';END IF;RETURN NEW;END $$;
 CREATE TRIGGER transient BEFORE INSERT ON core.notifications FOR EACH ROW EXECUTE FUNCTION core.fail_once()`)
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	jobs := f.root.api.River()
	for _, kind := range []string{"expire_replays", "expire_sessions", "expire_resource_packages", "expire_media_uploads"} {
		if _, err := jobs.Insert(ctx, cleanupJob{kind}, nil); err != nil {
			t.Fatal(err)
		}
	}
	var uid string
	if err := f.owner.QueryRow(ctx, "SELECT id::text FROM identity.users WHERE username='member'").Scan(&uid); err != nil {
		t.Fatal(err)
	}
	ev := appcore.NotificationEvent{OwnerID: uid, SourceModule: "identity", TargetKind: "account", TitleKey: "account.closure_requested", DedupKey: "test-dedup"}
	if err := pgx.BeginFunc(ctx, f.root.api.Pool(), func(tx pgx.Tx) error { return f.root.api.NotifyTx(ctx, tx, ev) }); err != nil {
		t.Fatal(err)
	}
	f.startNotifications()
	tick := time.NewTicker(25 * time.Millisecond)
	defer tick.Stop()
	for {
		var n int
		if err := f.owner.QueryRow(ctx, `SELECT count(*) FROM platform.river_job WHERE state='completed' AND kind IN ('expire_replays','expire_sessions','expire_resource_packages','expire_media_uploads','deliver_notification')`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == 5 {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-tick.C:
		}
	}
	f.count(1, "SELECT count(*) FROM platform.river_job WHERE kind='deliver_notification' AND attempt=2 AND state='completed'")
	f.count(1, "SELECT count(*) FROM core.notifications")
	f.count(1, "SELECT count(*) FROM core.notification_dedup WHERE dedup_key='test-dedup'")
	f.count(1, "SELECT count(*) FROM identity.sessions WHERE csrf_token='fixture'")
	f.count(2, "SELECT count(*) FROM identity.sessions WHERE auth_kind='bearer'")
	f.count(1, "SELECT count(*) FROM identity.auth_exchange_codes WHERE used_at IS NULL AND expires_at>now()-interval '24 hours'")
	f.count(1, "SELECT count(*) FROM identity.auth_exchange_codes")
	f.count(0, "SELECT count(*) FROM platform.idempotency_replays WHERE scope='fixture'")
	f.count(1, "SELECT count(*) FROM core.resource_packages")
	f.count(0, "SELECT count(*) FROM core.media_uploads")
}

func TestConformanceFavoriteReadDoesNotLock(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	f.member.do("GET", "favorites/folders", "", 200)
	ctx := t.Context()
	// With a default folder in place, the list must finish before the account
	// lock is released. Deny INSERT as an independent check for hidden writes.
	role := pgx.Identifier{f.member.api.Config().RuntimeRole}.Sanitize()
	f.exec("REVOKE INSERT ON core.favorite_folders FROM " + role)
	err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT id FROM identity.users WHERE username='member' FOR UPDATE"); err != nil {
			return err
		}
		response := requestStatus(f.member, "GET", "favorites/folders", "")
		select {
		case status := <-response:
			if status != 200 {
				return fmt.Errorf("favorite read status %d", status)
			}
		case <-time.After(3 * time.Second):
			return fmt.Errorf("favorite read waited for user lock")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Review IDs on the two batches sort in opposite target order. Pause the first
// batch on the last stats row and prove the second queues behind it.
func TestConcurrentReviewStatsBatches(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	f.policy(modePolicy, `"pending"`, 0)
	course := decode[catalog.CourseItem](t, f.root.do("POST", "admin/schools/east/courses", `{"name":"Other"}`, 200))
	teacher := decode[catalog.Teacher](t, f.root.do("POST", "admin/schools/east/teachers", `{"name":"Other"}`, 200))
	f.root.do("POST", "admin/schools/east/terms/"+f.terms[0].ID+"/offerings", fmt.Sprintf(`{"course_id":%q}`, course.ID), 200)
	type target struct{ kind, id string }
	targets := []target{{"course", f.course.ID}, {"course", course.ID}, {"teacher", f.course.TeacherIDs[0]}, {"teacher", teacher.ID}}
	batch := func() concurrentWrite {
		items := make([]string, 0, len(targets))
		for _, v := range targets {
			body := fmt.Sprintf(`{"kind":"course","target_kind":"course","target_id":%q,"term_id":%q,%s}`, v.id, f.terms[0].ID, sampleContent)
			if v.kind == "teacher" {
				body = fmt.Sprintf(`{"kind":"mentor","target_kind":"teacher","target_id":%q,"body":"Mentor feedback"}`, v.id)
			}
			r := decode[reviews.Review](t, f.member.do("POST", reviewList, body, 200))
			var task string
			if err := f.owner.QueryRow(t.Context(), "SELECT id::text FROM platform.moderation_tasks WHERE target_id=$1", r.ID).Scan(&task); err != nil {
				t.Fatal(err)
			}
			items = append(items, fmt.Sprintf(`{"id":%q,"expected_revision":1}`, task))
		}
		return concurrentWrite{f.root, "POST", taskList + "/batch", `{"items":[` + strings.Join(items, ",") + `],"action":"approve"}`}
	}
	first := batch()
	slices.Reverse(targets)
	f.blockedWrites(first, batch(), "SELECT target_id FROM core.review_target_stats WHERE target_kind='teacher' AND target_id=$1 FOR UPDATE", max(teacher.ID, f.course.TeacherIDs[0]))
	for _, v := range targets {
		points := 10
		if v.kind == "teacher" {
			points = 0
		}
		// The course review without an explicit teacher is attributed to every
		// instructor of this term, in addition to the two mentor reviews.
		if v.kind == "teacher" && v.id == f.course.TeacherIDs[0] {
			f.stats(v.kind, v.id, 4, 10)
			continue
		}
		f.stats(v.kind, v.id, 2, points)
	}
}

// Check method selections (including method values), not just direct calls.
// Identical signatures ignore the receiver, so a narrow local interface or
// an embedded DBTX cannot hide a database operation.
func TestNoInlineProductionSQL(t *testing.T) {
	fs := token.NewFileSet()
	// Use the build cache for dependencies, but parse the production tree
	// ourselves so a build tag cannot silently remove a file from this check.
	cmd := exec.CommandContext(t.Context(), "go", "list", "-deps", "-export", "-f", "{{.ImportPath}} {{.Export}}", "./cmd/...", "./db", "./internal/...", "./pkg/...", "database/sql", "os/exec")
	cmd.Dir = "../.."
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	exports := map[string]string{}
	for line := range strings.Lines(string(out)) {
		path, file, _ := strings.Cut(strings.TrimSpace(line), " ")
		exports[path] = file
	}
	cfg := types.Config{Importer: importer.ForCompiler(fs, "gc", func(path string) (io.ReadCloser, error) { return os.Open(exports[path]) })}
	pg, err := cfg.Importer.Import("github.com/jackc/pgx/v5")
	if err != nil {
		t.Fatal(err)
	}
	sqlPkg, err := cfg.Importer.Import("database/sql")
	if err != nil {
		t.Fatal(err)
	}
	tx := pg.Scope().Lookup("Tx").Type().Underlying().(*types.Interface)
	connPtr := types.NewPointer(pg.Scope().Lookup("Conn").Type())
	txMethods := map[string]types.Type{}
	for m := range tx.Methods() {
		switch m.Name() {
		case "Exec", "Query", "QueryRow", "SendBatch", "CopyFrom", "Prepare":
			txMethods[m.Name()] = m.Type()
		}
	}
	if len(txMethods) != 6 {
		t.Fatal("unexpected pgx.Tx method set")
	}
	pgxNames := map[string]bool{
		"Exec": true, "Query": true, "QueryRow": true, "SendBatch": true, "CopyFrom": true,
		"Prepare": true, "ExecParams": true, "ExecPrepared": true, "ExecStatement": true,
		"ExecBatch": true, "CopyTo": true, "PgConn": true, "StartPipeline": true,
	}
	sqlNames := map[string]bool{
		"Exec": true, "ExecContext": true, "Query": true, "QueryContext": true,
		"QueryRow": true, "QueryRowContext": true, "Prepare": true, "PrepareContext": true,
	}
	sqlMethods := map[string]types.Type{}
	dbSet := types.NewMethodSet(types.NewPointer(sqlPkg.Scope().Lookup("DB").Type()))
	for i := range dbSet.Len() {
		m := dbSet.At(i).Obj()
		if sqlNames[m.Name()] {
			sqlMethods[m.Name()] = m.Type()
		}
	}
	if len(sqlMethods) != len(sqlNames) {
		t.Fatal("unexpected database/sql.DB method set")
	}
	check := func(path string, files []*ast.File, report func(token.Position, string)) {
		t.Helper()
		info := types.Info{Selections: map[*ast.SelectorExpr]*types.Selection{}}
		if _, err := cfg.Check(path, fs, files, &info); err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			filename := fs.PositionFor(file.Pos(), false).Filename
			listenExecs := 0
			var walk func(ast.Node, bool, bool)
			walk = func(n ast.Node, inListen, inVerifyCatalog bool) {
				if n == nil {
					return
				}
				switch node := n.(type) {
				case *ast.FuncDecl:
					nextListen := filename == "internal/appcore/store.go" && node.Recv == nil && node.Name.Name == "Listen"
					nextVerify := filename == "db/grants.go" && node.Recv == nil && node.Name.Name == "VerifyCatalog"
					if node.Body != nil {
						walk(node.Body, nextListen, nextVerify)
					}
					return
				case *ast.FuncLit:
					// Closures do not inherit the enclosing function's narrow exemption.
					walk(node.Body, false, false)
					return
				case *ast.SelectorExpr:
					name := node.Sel.Name
					method := info.Selections[node]
					if method != nil && method.Kind() != types.FieldVal {
						pkg := method.Obj().Pkg()
						pkgPath := ""
						if pkg != nil {
							pkgPath = pkg.Path()
						}
						blocked := false
						if sig := txMethods[name]; sig != nil && types.Identical(method.Obj().Type(), sig) {
							blocked = true
						} else if sig := sqlMethods[name]; sig != nil && types.Identical(method.Obj().Type(), sig) {
							blocked = true
						} else if pgxNames[name] && strings.HasPrefix(pkgPath, "github.com/jackc/pgx/v5") {
							blocked = true
						} else if sqlNames[name] && pkgPath == "database/sql" {
							blocked = true
						}
						if blocked {
							allowed := false
							if inVerifyCatalog {
								allowed = true
							} else if inListen && name == "Exec" && types.Identical(method.Recv(), connPtr) {
								listenExecs++
								allowed = listenExecs == 1
							}
							if !allowed {
								report(fs.PositionFor(node.Pos(), false), name)
							}
						}
					}
				}
				ast.Inspect(n, func(child ast.Node) bool {
					if child == n {
						return true
					}
					if child != nil {
						walk(child, inListen, inVerifyCatalog)
					}
					return false
				})
			}
			walk(file, false, false)
		}
	}
	// The Listen exception covers only one direct (*pgx.Conn).Exec, not closures
	// or extra statements. Exercise helper interfaces, pgconn, Prepare, stdlib,
	// bound methods, expressions and unrelated names in the same file.
	probe, err := parser.ParseFile(fs, "internal/appcore/store.go", `package appcore
import (
 "context"
 "database/sql"
 "net/url"
 "os/exec"
 "github.com/jackc/pgx/v5"
 "github.com/StuHelper/stuhelper/backend/db/sqlc"
)
type reader interface { QueryRow(context.Context, string, ...any) pgx.Row }
func Listen(ctx context.Context, c *pgx.Conn) {
    func() { c.Exec(ctx, "LISTEN z") }()
    // Keep a distinct selector between the two Exec calls to detect a misplaced exemption.
    func() { c.QueryRow(ctx, "SELECT 1") }()
    c.Exec(ctx, "LISTEN x")
    c.Exec(ctx, "LISTEN y")
}
func probe(ctx context.Context, db sqlc.DBTX, r reader, tx pgx.Tx, sdb *sql.DB, u *url.URL) {
    u.Query()
    exec.Command("true")
    db.Exec(ctx, "")
    tx.Query(ctx, "")
    r.QueryRow(ctx, "")
    _ = tx.SendBatch
    _ = pgx.Tx.CopyFrom
    _, _ = tx.Prepare(ctx, "q", "SELECT 1")
    conn := tx.Conn().PgConn()
    _ = conn.ExecParams(ctx, "SELECT 1", nil, nil, nil, nil)
    _ = conn.StartPipeline(ctx)
    _, _ = sdb.ExecContext(ctx, "SELECT 1")
}`, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	check("probe", []*ast.File{probe}, func(_ token.Position, name string) { got = append(got, name) })
	want := []string{"Exec", "QueryRow", "Exec", "Exec", "Query", "QueryRow", "SendBatch", "CopyFrom", "Prepare", "PgConn", "ExecParams", "StartPipeline", "ExecContext"}
	if !slices.Equal(got, want) {
		t.Fatalf("gate probe: got %v want %v", got, want)
	}
	packages := map[string][]*ast.File{}
	for _, root := range []string{"cmd", "db", "internal", "pkg"} {
		err := fsys.WalkDir(os.DirFS("../.."), root, func(path string, d fsys.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if path == "db/sqlc" || path == "internal/testdb" || path == "pkg/testpg" {
				return fsys.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			src, err := os.ReadFile(filepath.Join("../..", path))
			if err != nil {
				return err
			}
			f, err := parser.ParseFile(fs, path, src, 0)
			if err != nil {
				return err
			}
			dir := filepath.Dir(path)
			packages[dir] = append(packages[dir], f)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for dir, files := range packages {
		check("github.com/StuHelper/stuhelper/backend/"+filepath.ToSlash(dir), files, func(pos token.Position, name string) {
			t.Fatalf("%s: database method %s is reserved for sqlc. Define a query in backend/db/queries", pos, name)
		})
	}
}

func TestConformanceRevokeAfterDownstreamLock(t *testing.T) {
	for _, action := range []string{"moderate", "move", "merge"} {
		t.Run(action, func(t *testing.T) {
			t.Parallel()
			f := reviewClients(t)
			ctx := t.Context()
			review := f.post()
			south := decode[catalog.CoursesPage](t, f.member.do("GET", "schools/east/courses?campus=south", "", 200)).Items[0]
			role := f.root.createRole("operator", moderatePermission, catalogManage)
			mainGrant := f.root.grant("member", role, `,"school":"east","campus":"main"`)
			southGrant := f.root.grant("member", role, `,"school":"east","campus":"south"`)
			revoke := mainGrant
			lock := "SELECT 1 FROM core.reviews WHERE id=$1 FOR UPDATE"
			method, path, body := "PATCH", "admin/schools/east/courses/"+f.course.ID, fmt.Sprintf(`{"revision":1,"campus_id":%q,"reason":"test"}`, *south.CampusID)
			switch action {
			case "moderate":
				lock = "SELECT 1 FROM core.review_target_stats WHERE target_kind='course' AND target_id=(SELECT target_id FROM core.reviews WHERE id=$1) FOR UPDATE"
				method, path, body = "POST", reviewAdmin+review.ID+"/moderate", `{"action":"hide","expected_revision":1,"reason":"test"}`
			case "merge":
				revoke = southGrant
				method, path, body = "POST", path+"/merge", fmt.Sprintf(`{"source_revision":1,"target_revision":1,"target_id":%q,"reason":"test"}`, south.ID)
			}
			var status <-chan int
			err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, lock, review.ID); err != nil {
					return err
				}
				status = requestStatus(f.member, method, path, body)
				f.waitBlocked(tx, 1)
				_, err := tx.Exec(ctx, "DELETE FROM platform.role_bindings WHERE id=$1", revoke)
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := <-status; got != 403 {
				t.Fatal(got)
			}
			f.count(1, "SELECT count(*) FROM core.reviews WHERE id=$1 AND revision=1 AND state='published' AND campus_id=$2 AND target_id=$3", review.ID, *f.course.CampusID, f.course.ID)
			f.count(2, "SELECT count(*) FROM core.courses WHERE id IN ($1,$2) AND revision=1 AND canonical_id IS NULL", f.course.ID, south.ID)
			f.count(1, "SELECT count(*) FROM core.courses WHERE id=$1 AND campus_id=$2", f.course.ID, *f.course.CampusID)
			f.count(0, "SELECT count(*) FROM platform.moderation_tasks WHERE target_id=$1", review.ID)
			f.count(0, "SELECT count(*) FROM platform.moderation_decisions")
			f.count(0, "SELECT count(*) FROM platform.idempotency_replays WHERE scope LIKE 'reviews.moderate:%' OR scope LIKE 'catalog.course.merge:%'")
			f.count(0, "SELECT count(*) FROM platform.audit_logs WHERE action IN ('catalog.course.update','catalog.course.merge','reviews.moderate')")
			f.stats("course", f.course.ID, 1, 5)
		})
	}
}

func TestConformanceLoginDuringClosure(t *testing.T) {
	t.Parallel()
	issuer := provider(t)
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true, OIDCIssuer: issuer, OIDCClientID: "client", OIDCClientSecret: "test-only", OIDCRedirectURL: redirectURL})
	c := client{t: t, api: api}
	f := reviewFixture{root: c, owner: owner}
	f.exec("INSERT INTO identity.user_identities(user_id,issuer,subject) SELECT id,$1,'external' FROM identity.users WHERE username='member'", issuer)
	start := c.do("GET", "auth/oidc/login", "", 302)
	c.cookies = start.Result().Cookies()
	browser := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	result, err := browser.Get(start.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = result.Body.Close() }()
	callback := strings.TrimPrefix(result.Header.Get("Location"), localOrigin+"/api/v1/")
	ctx := t.Context()
	var uid string
	var local, oidc <-chan int
	err = pgx.BeginFunc(ctx, owner, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, "UPDATE identity.users SET status='closing',closure_effective_at=now() WHERE username='member' RETURNING id::text").Scan(&uid); err != nil {
			return err
		}
		q := sqlc.New(tx)
		if n, err := q.FinalizeClosure(ctx, uid); err != nil || n != 1 {
			return fmt.Errorf("finalize %d: %w", n, err)
		}
		if err := q.RevokeUserSessions(ctx, uid); err != nil {
			return err
		}
		local = requestStatus(f.root, "POST", "auth/login", `{"username":"member","password":"demo-member"}`)
		oidc = requestStatus(c, "GET", callback, "")
		f.waitBlocked(tx, 2)
		f.count(2, "SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND cardinality(pg_blocking_pids(pid))>0 AND (query LIKE '%-- name: Login %' OR query LIKE '%-- name: LockUserForWrite %')")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if a, b := <-local, <-oidc; a != 401 || b != 403 {
		t.Fatalf("local %d oidc %d", a, b)
	}
	f.count(0, "SELECT count(*) FROM identity.sessions WHERE user_id=$1", uid)
}
