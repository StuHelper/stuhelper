package app

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/StuHelper/stuhelper/backend/internal/domains/community"
	"github.com/StuHelper/stuhelper/backend/internal/domains/groups"
	"github.com/StuHelper/stuhelper/backend/internal/domains/resources"
	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
	"github.com/jackc/pgx/v5"
)

type wp04Gate struct {
	deny        string
	blockSchool bool
}

func (g *wp04Gate) CheckEligibility(_ context.Context, in EligibilityInput) (EligibilityDecision, error) {
	denied := in.School == "east" && in.Principal.Username == "member" && (g.deny == "*" || g.deny == in.Action)
	return EligibilityDecision{Allowed: !denied, MissingConditions: []string{in.Action}}, nil
}

func (g *wp04Gate) Check(_ context.Context, in GuardInput) *Problem {
	if g.blockSchool && in.School == "east" && in.Class == Protected {
		return Forbidden()
	}
	return nil
}

func TestWave1WP04ContentGates(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m, root := f.member, f.root
	if err := m.api.VerifyRoutes(); err != nil {
		t.Fatal(err)
	}
	teacher := decode[catalog.TeachersPage](t, m.do("GET", "schools/east/teachers", "", 200)).Items[0]
	root.do("PUT", "admin/schools/east/teachers/"+teacher.ID+"/homepage-controls", `{"expected_revision":0,"page_visibility":"visible","independent":true,"rules":[{"field":{"field":"position"},"hidden":false,"override":{"text":"Professor"}}]}`, 200)
	home := "schools/east/teachers/" + teacher.ShortCode + "/homepage"
	group := decode[groups.Group](t, m.do("GET", "groups/8511111111", "", 200))
	otherGroup := decode[groups.GroupReceipt](t, root.do("POST", "schools/east/groups", `{"kind":"club","name":"Campus club","join_mode":"open","visibility":"school"}`, 200))
	own := f.post()
	draft := decode[reviews.ReviewDraft](t, m.do("POST", draftList, fmt.Sprintf(`{"school":"east","kind":"course","target_kind":"course","target_id":%q,"payload":{"body":"Draft"}}`, f.course.ID), 200))
	rev := decode[reviews.Review](t, root.do("POST", reviewList, f.body(), 200))
	review := "reviews/" + rev.ShortCode
	root.do("POST", review+"/replies", `{"body":"Answer"}`, 200)
	asset := communityImage(t, root, png, 200)
	p := decode[community.CommunityReceipt](t, root.do("POST", posts, square+fmt.Sprintf(`,"media_asset_ids":[%q]}`, asset), 200))
	post := "community/posts/" + p.Code
	comment := decode[community.CommunityReceipt](t, root.do("POST", post+"/comments", `{"body":"Comment"}`, 200))
	course := "schools/east/courses/" + f.course.ShortCode
	query := "?target_kind=course&target_id=" + f.course.ID
	gate := &wp04Gate{}
	m.api.RegisterGuardHook(gate)
	m.api.RegisterEligibilityHook(gate)
	for _, tc := range []struct{ path, action string }{
		{reviewList, "read_full"},
		{review + "?school=west", "read_full"},
		{review + "/replies?school=west", "read_full"},
		{reviewList + "/summary" + query, "read_full"},
		{reviewList + "/summaries?target_kind=course&ids=" + f.course.ID, "read_full"},
		{reviewList + "/composer" + query, "read_full"},
		{"schools/east/courses", "content.enter"},
		{"schools/east/teachers", "content.enter"},
		{course, "content.enter"},
		{course + "/offerings", "content.enter"},
		{course + "/teacher-notes", "content.enter"},
		{"schools/east/teachers/" + teacher.ShortCode, "content.enter"},
		{home, "content.enter"},
		{"catalog/courses/" + f.course.ShortCode + "?school=west", "content.enter"},
		{"catalog/teachers/" + teacher.ShortCode + "?school=west", "content.enter"},
		{"schools/east/search?q=absent", "content.enter"},
		{"schools/east/search/popular", "content.enter"},
		{"schools/east/search/popular?kind=resource", "resources.discover"},
		{"search?school=east&kind=resource&q=Limits", "resources.discover"},
		{"search?school=east&q=absent", "content.enter"},
		{"search?school=east&kind=course&q=" + f.course.ShortCode, "content.enter"},
		{"search?school=east&kind=school&q=east", "content.enter"},
		{"search?school=east&kind=review&q=nonexistent", "read_full"},
		{"schools/east/search?kind=review&q=nonexistent", "read_full"},
		{"schools/east/search?kind=resource&q=nonexistent", "resources.discover"},
		{"schools/east/groups", "content.enter"},
		{"groups/" + otherGroup.Code, "content.enter"},
		{"groups/" + otherGroup.ID + "/members", "content.enter"},
		{"groups/" + otherGroup.ID + "/announcements", "content.enter"},
		{resourceList + "/duplicates?course_id=" + f.course.ID + "&sha256=" + strings.Repeat("a", 64), "resources.upload"},
		{resourceList + "/directories?course_id=" + f.course.ID, "resources.discover"},
		{"schools/east/search?kind=review&q=Synthetic", "read_full"},
		{"schools/east/terms", "content.enter"},
		{"schools/east/community/meta", "content.enter"},
		{posts, "content.enter"},
		{post + "?school=west", "content.enter"},
		{post + "/comments?school=west", "content.enter"},
		{post + "/images/" + asset + "?school=west", "content.enter"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			c := m
			c.t = t
			*gate = wp04Gate{}
			ok := c.do("GET", tc.path, "", 200)
			if etag := ok.Header().Get("ETag"); etag != "" {
				c.headers = map[string]string{"If-None-Match": etag}
			}
			gate.deny = tc.action
			denied := c.do("GET", tc.path, "", 403)
			if denied.Header().Get("X-Eligibility-Missing") != tc.action || !strings.Contains(denied.Body.String(), "eligibility_required") {
				t.Fatal(denied.Header(), denied.Body.String())
			}
			*gate = wp04Gate{blockSchool: true}
			if w := c.do("GET", tc.path, "", 403); !strings.Contains(w.Body.String(), "forbidden") {
				t.Fatal(w.Body.String())
			}
		})
	}

	const report = `{"kind":"report","reason":"Check content"}`
	for _, tc := range []struct{ method, path, body, action string }{
		{"POST", post + "/requests", report, "report"},
		{"POST", "community/comments/" + comment.ID + "/requests", report, "report"},
		{"POST", "groups/" + group.ID + "/report", `{"kind":"report","reason":"Check group","category":"spam"}`, "report"},
		{"PUT", post + "/like", "", "vote"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			c := m
			c.t = t
			c.headers = map[string]string{"Idempotency-Key": "interaction-test"}
			*gate = wp04Gate{blockSchool: true}
			c.do(tc.method, tc.path, tc.body, 403)
			for _, allowed := range []bool{false, true, true, false} {
				*gate = wp04Gate{deny: tc.action}
				if allowed {
					gate.deny = ""
					c.do(tc.method, tc.path, tc.body, 200)
				} else if w := c.do(tc.method, tc.path, tc.body, 403); w.Header().Get("X-Eligibility-Missing") != tc.action {
					t.Fatal(w.Body.String())
				}
			}
		})
	}
	*gate = wp04Gate{deny: "*"}
	// Existing membership confers access only to that group, including the ability to leave.
	for _, path := range []string{"groups/" + group.ShortCode, "groups/" + group.ID + "/members", "groups/" + group.ID + "/announcements"} {
		m.do("GET", path, "", 200)
		gate.blockSchool = true
		m.do("GET", path, "", 403)
		gate.blockSchool = false
	}
	m.do("POST", "groups/"+group.ID+"/leave", "", 200)
	m.do("GET", "groups/"+group.ShortCode, "", 403)
	m.do("GET", "groups/"+group.ID+"/members", "", 403)
	m.do("GET", "groups/"+group.ID+"/announcements", "", 403)
	m.do("GET", "me/reviews", "", 200)
	m.do("GET", "me/reviews/"+own.ID, "", 200)
	m.do("GET", "me/reviews/"+rev.ID, "", 404)
	m.do("GET", draftList, "", 200)
	m.do("GET", draftList+"/"+draft.ID, "", 200)
	m.do("GET", "search?kind=school&q=east", "", 200)
	m.do("GET", "schools/west/courses", "", 200)
	m.do("POST", home+"/complaints", `{"category":"wrong_info","reason":"Check homepage"}`, 200)
	m.do("DELETE", post+"/like", "", 200)
	f.count(1, "SELECT count(*) FROM core.community_posts WHERE id=$1 AND like_count=0", p.ID)
}

func TestWave1WP04SearchScopes(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m := f.member
	f.post()
	f.root.do("POST", posts, `{"zone":"square","channel":"campus","title":"Limits discussion","body":"Limits examples"}`, 200)
	f.exec("UPDATE core.courses SET aliases=array_append(aliases,'Limits') WHERE course_code='MATH101'")
	gate := &wp04Gate{}
	m.api.RegisterGuardHook(gate)
	m.api.RegisterEligibilityHook(gate)
	page := func(path string) catalog.SearchPage {
		t.Helper()
		return decode[catalog.SearchPage](t, m.do("GET", path, "", 200))
	}
	// Only east has these fixtures. A restricted match must be indistinguishable from a miss.
	for _, query := range []string{"kind=course&q=" + f.course.ShortCode, "kind=review&q=Synthetic", "kind=resource&q=Limits", "kind=post&q=Limits", "q=Limits"} {
		*gate = wp04Gate{}
		if len(page("search?"+query).Items) == 0 {
			t.Fatalf("missing search fixture: %s", query)
		}
		gate.deny = "content.enter"
		hit := m.do("GET", "search?"+query, "", 200)
		miss := m.do("GET", "search?q=unmatched8675309", "", 200)
		if got := decode[catalog.SearchPage](t, hit); len(got.Items) != 0 || got.NextCursor != "" || hit.Body.String() != miss.Body.String() {
			t.Fatalf("restricted hit %s: %s vs %s", query, hit.Body, miss.Body)
		}
	}
	// Put multiple restricted rows before the accessible row in the same SQL provider.
	f.exec(`UPDATE core.courses SET name=CASE WHEN course_code='SCI101' THEN 'Shared Z' ELSE 'Shared A ' || course_code END`)
	for _, deny := range []wp04Gate{{deny: "content.enter"}, {blockSchool: true}} {
		*gate = deny
		got := page("search?q=Shared&limit=1")
		if len(got.Items) != 1 || got.Items[0].School != "west" || got.NextCursor != "" {
			t.Fatalf("cross-school page: %+v", got)
		}
	}
	gate.deny, gate.blockSchool = "read_full", false
	if got := page("search?kind=review&q=Synthetic"); len(got.Items) != 0 {
		t.Fatalf("review hit without read_full: %+v", got)
	}
	gate.deny = "resources.discover"
	for _, prefix := range []string{"schools/east/search?", "search?school=east&", "search?"} {
		got := page(prefix + "kind=all&q=Limits")
		seen := map[string]bool{}
		for _, item := range got.Items {
			seen[item.Kind] = true
		}
		if !seen["course"] || !seen["post"] || seen["resource"] {
			t.Fatalf("%s mixed page: %+v", prefix, got)
		}
	}
}

func TestWave1WP04ReplyPagingGuard(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m := f.member
	path := "reviews/" + f.post().ShortCode
	replies := path + "/replies"
	m.do("POST", replies, `{"body":"First"}`, 200)
	second := decode[reviews.Review](t, m.do("POST", replies, `{"body":"Second"}`, 200))
	first := decode[reviews.ReviewReplyPage](t, m.do("GET", replies+"?limit=1", "", 200))
	if first.NextCursor == "" {
		t.Fatal("expected a second page")
	}
	next := replies + "?limit=1&cursor=" + first.NextCursor
	focus := replies + "?focus_id=" + second.ID
	m.api.RegisterGuardHook(extraGuard{"wp04-paging"})
	m.headers = map[string]string{"X-Second-Guard": "block"}
	for _, url := range []string{path, replies, focus, next} {
		m.do("GET", url, "", 429)
	}
	m.headers = nil
	m.do("GET", focus, "", 200)
	last := decode[reviews.ReviewReplyPage](t, m.do("GET", next, "", 200))
	if len(last.Items) != 1 || last.Items[0].ID != second.ID || last.NextCursor != "" {
		t.Fatal(last)
	}
}

func wp04Enrollments(t *testing.T, f reviewFixture) *mockEnrollmentSyncerExt {
	t.Helper()
	syncer := &mockEnrollmentSyncerExt{result: EnrollmentSyncResult{
		Authorized: true, Complete: true, SourceID: "test-enrollments", SourceRevision: 1, FetchedAt: time.Now(),
		Items: []SyncedEnrollmentItem{{ExternalRef: "first", CourseID: f.course.ID, TermID: f.terms[0].ID, TeacherIDs: f.course.TeacherIDs}},
	}}
	if err := f.member.api.RegisterAcademicEnrollmentSyncer(syncer); err != nil {
		t.Fatal(err)
	}
	return syncer
}

func TestWave1WP04EnrollmentFence(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	ctx, m := t.Context(), f.member
	if ok, err := m.api.Queries().IsPostgres18(ctx); err != nil || !ok {
		t.Fatalf("expected PostgreSQL 18, got %t, %v", ok, err)
	}
	syncer := wp04Enrollments(t, f)
	const schedule = "me/schedule?school=east"
	draft := decode[reviews.ReviewDraft](t, m.do("POST", draftList, fmt.Sprintf(`{"school":"east","kind":"course","target_kind":"course","target_id":%q,"payload":{"term_id":%q,%s}}`, f.course.ID, f.terms[0].ID, sampleContent), 200))
	for _, tc := range []struct{ method, path, body string }{
		{"GET", schedule, ""},
		{"GET", "me/schedule/terms/" + f.terms[0].ID + "/calendar.ics", ""},
		{"GET", reviewList + "/composer?target_kind=course&target_id=" + f.course.ID, ""},
		{"POST", reviewList, f.body()},
		{"POST", draftList + "/" + draft.ID + "/publish", rev1},
	} {
		syncer.result.VerifyInTx = nil
		m.do("GET", schedule, "", 200)
		f.count(1, "SELECT count(*) FROM core.user_enrollments WHERE source_id=$1", syncer.result.SourceID)
		// The user lock holds the request between fetch and persistence. Revoke
		// and clear the prior generation on another connection before releasing it.
		checks := 0
		syncer.result.VerifyInTx = func(ctx context.Context, tx Tx) error {
			checks++
			var n int
			if err := tx.QueryRow(ctx, "SELECT count(*) FROM core.user_enrollments WHERE source_id=$1", syncer.result.SourceID).Scan(&n); err != nil {
				return err
			}
			if n != 0 {
				return fmt.Errorf("sync wrote %d rows before verification", n)
			}
			return Conflict()
		}
		var done <-chan int
		err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "SELECT id FROM identity.users WHERE username='member' FOR UPDATE"); err != nil {
				return err
			}
			done = requestStatus(m, tc.method, tc.path, tc.body)
			f.waitBlocked(tx, 1)
			// Revoke the entire generation. Reauthorization may import the same
			// published revision again, including an empty full snapshot.
			_, err := tx.Exec(ctx, `WITH revoked AS (
				DELETE FROM core.enrollment_snapshots
				WHERE user_id=(SELECT id FROM identity.users WHERE username='member')
				  AND school_id=$1 AND source_id=$2 RETURNING user_id,school_id,source_id
			)
			DELETE FROM core.user_enrollments e USING revoked r
			WHERE (e.user_id,e.school_id,e.source_id)=(r.user_id,r.school_id,r.source_id) AND e.source='synced'`, f.terms[0].SchoolID, syncer.result.SourceID)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		if got := <-done; got != 409 || checks != 1 {
			t.Fatalf("%s: status %d, fence checks %d", tc.path, got, checks)
		}
		f.count(0, "SELECT count(*) FROM core.user_enrollments WHERE source_id=$1", syncer.result.SourceID)
		f.count(0, "SELECT count(*) FROM core.enrollment_snapshots WHERE source_id=$1", syncer.result.SourceID)
		f.count(0, "SELECT count(*) FROM core.reviews WHERE author_id=(SELECT id FROM identity.users WHERE username='member') AND target_id=$1", f.course.ID)
		m.do("GET", draftList+"/"+draft.ID, "", 200)
	}
}

func TestWave1WP04EnrollmentEvidence(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m := f.member
	syncer := wp04Enrollments(t, f)
	composer := func() reviews.Composer {
		t.Helper()
		return decode[reviews.Composer](t, m.do("GET", reviewList+"/composer?target_kind=course&target_id="+f.course.ID, "", 200))
	}
	if c := composer(); !c.EnrollmentVerified || !c.EnrollmentSyncActive || c.EnrollmentStatus != "enrolled" || c.EnrolledTermID != f.terms[0].ID {
		t.Fatalf("current sync not reflected: %+v", c)
	}
	syncer.err = context.DeadlineExceeded
	if c := composer(); c.EnrollmentVerified || c.EnrollmentSyncActive || c.EnrollmentStatus != "unknown" {
		t.Fatalf("failed fetch used prior evidence: %+v", c)
	}
	syncer.err = nil
	syncer.result.Authorized = false
	page := decode[catalog.ScheduleResponse](t, m.do("GET", "me/schedule?school=east", "", 200))
	if len(page.Items) != 1 || page.Items[0].Enrollment.Source != "synced" {
		t.Fatal("retained schedule missing", page)
	}
	if c := composer(); c.EnrollmentVerified || c.EnrollmentSyncActive || c.EnrollmentStatus != "unknown" || c.EnrolledTermID != "" || len(c.EnrolledTeacherIDs) != 0 {
		t.Fatalf("retained snapshot used as evidence: %+v", c)
	}
	syncer.result.Authorized = true
	syncer.result.Complete = false
	syncer.result.SourceID = "another-source"
	syncer.result.Items = nil
	if c := composer(); c.EnrollmentVerified || c.EnrollmentStatus != "unknown" {
		t.Fatalf("unrelated partial sync upgraded historical evidence: %+v", c)
	}
	syncer.result.Complete = true
	if c := composer(); !c.EnrollmentVerified || c.EnrollmentStatus != "not_enrolled" {
		t.Fatalf("historical row overrode current complete sync: %+v", c)
	}
	syncer.result.Authorized = false
	if r := f.post(); r.EnrollmentVerified || r.EnrollmentStatus != "unknown" {
		t.Fatalf("unauthorized review marked verified: %+v", r)
	}
	m.do("POST", "me/enrollments", fmt.Sprintf(`{"school":"east","term_id":%q,"course_id":%q}`, f.terms[1].ID, f.course.ID), 200)
	if c := composer(); c.EnrollmentVerified || c.EnrollmentStatus != "enrolled" || c.EnrolledTermID != f.terms[1].ID {
		t.Fatalf("manual schedule shadowed by retained snapshot: %+v", c)
	}
	body := strings.Replace(f.body(), f.terms[0].ID, f.terms[1].ID, 1)
	if r := decode[reviews.Review](t, m.do("POST", reviewList, body, 200)); r.EnrollmentVerified || r.EnrollmentStatus != "enrolled" {
		t.Fatalf("manual review should remain unverified: %+v", r)
	}
}

// Probe the real handlers, including dynamically selected actions. The generic
// eligibility query alone cannot demonstrate that a business route enforces a rule.
func TestWave1WP04PublicActions(t *testing.T) {
	t.Setenv("STUHELPER_STORAGE_CONTENT_KEY", r5aKeyV1)
	t.Setenv("STUHELPER_STORAGE_CONTENT_KEYS_PREV", "")
	t.Setenv("STUHELPER_STORAGE_RESTRICTED_PURPOSES", "resource_file")
	t.Setenv("STUHELPER_STORAGE_MANAGED_REPLICAS", "0")
	teacher := &mockVerifiedTeacherExt{cap: "test.wp04.teacher", byUser: map[string]VerifiedTeacherInfo{}}
	f, uid := wp10Fixture(t, teacher)
	m, root := f.member, f.root
	rev := decode[reviews.Review](t, root.do("POST", reviewList, f.body(), 200))
	review := "reviews/" + rev.ShortCode
	p := decode[community.CommunityReceipt](t, root.do("POST", posts, square+"}", 200))
	post := "community/posts/" + p.Code
	const groupBody = `{"kind":"study","name":"Study Group","join_mode":"open","visibility":"school"}`
	group := decode[groups.GroupReceipt](t, root.do("POST", "schools/east/groups", groupBody, 200))
	mentor := fmt.Sprintf(`{"kind":"mentor","target_kind":"teacher","target_id":%q,"body":"Mentor feedback"}`, f.course.TeacherIDs[0])
	seed := decode[resources.ResourcesPage](t, root.do("GET", resourceList, "", 200)).Items[0]
	publicPath := "resources/" + seed.Code + "/files/" + seed.Version.Files[0].ID + "/download"
	upload := uploadResourceAsset(t, m, "example.txt", []byte("Course notes"))
	resourceBody := fmt.Sprintf(`{"title":"Course notes","origin_kind":"unknown","access":"restricted","category_id":%q,"course_id":%q,"media_asset_ids":[%q]}`, seed.Version.Category, f.course.ID, upload.Asset)
	r := decode[resourceResult](t, m.do("POST", resourceList, resourceBody, 200))
	sub := decode[resourceResult](t, m.do("POST", "resources/"+r.ID+"/submit", rev1, 200))
	f.decision(sub.Task, "approve")
	detail := decode[struct {
		Version struct{ Files []struct{ ID string } }
	}](t, m.do("GET", "resources/"+r.Code, "", 200))
	restrictedPath := "resources/" + r.Code + "/files/" + detail.Version.Files[0].ID + "/download"
	gate := &wp04Gate{}
	m.api.RegisterEligibilityHook(gate)
	for _, tc := range []struct{ action, method, path, body string }{
		{"content.enter", "GET", "schools/east/courses", ""},
		{"read_full", "GET", reviewList, ""},
		{"vote", "PUT", review + "/vote", `{"vote":1}`},
		{"bookmark", "POST", "favorites/targets/set", fmt.Sprintf(`{"target_kind":"course","target_id":%q}`, f.course.ID)},
		{"report", "POST", review + "/actions", `{"action":"report","category":"spam","reason":"Check review"}`},
		{"resources.discover", "GET", resourceList, ""},
		{"resources.download.public", "GET", publicPath, ""},
		{"resources.download.restricted", "GET", restrictedPath, ""},
		{"groups.join", "POST", "groups/" + group.ID + "/join", `{}`},
		{"publish_course", "POST", reviewList, f.body()},
		{"publish_mentor", "POST", reviewList, mentor},
		{"reply", "POST", review + "/replies", `{"body":"Reply"}`},
		{"resources.upload", "POST", resourceList, resourceBody},
		{"community.post", "POST", posts, square + "}"},
		{"community.comment", "POST", post + "/comments", `{"body":"Reply"}`},
		{"groups.create", "POST", "schools/east/groups", groupBody},
		{"reply_teacher", "POST", review + "/replies", `{"body":"Reply","signed":true,"teacher_reply":true}`},
	} {
		t.Run(tc.action, func(t *testing.T) {
			c := m
			c.t = t
			gate.deny = tc.action
			if tc.action == "reply_teacher" {
				teacher.byUser[uid] = VerifiedTeacherInfo{Verified: true, TeacherIDs: f.course.TeacherIDs, DisplayName: "Instructor", ShowTeacherBadge: true}
			}
			w := c.do(tc.method, tc.path, tc.body, 403)
			if w.Header().Get("X-Eligibility-Missing") != tc.action || decode[Problem](t, w).Code != "eligibility_required" {
				t.Fatal(tc.action, w.Body.String())
			}
		})
	}
}

func TestWave1WP04AuthorAppeals(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m, root := f.member, f.root
	rev := f.post()
	root.do("POST", reviewAdmin+rev.ID+"/moderate", `{"action":"hide","expected_revision":1}`, 200)
	post := decode[community.CommunityReceipt](t, m.do("POST", posts, square+"}", 200))
	path := "community/posts/" + post.Code
	comment := decode[community.CommunityReceipt](t, m.do("POST", path+"/comments", `{"body":"Own comment"}`, 200))
	group := decode[groups.GroupReceipt](t, m.do("POST", "schools/east/groups", `{"kind":"study","name":"Appeal Group","join_mode":"open","visibility":"school"}`, 200))
	root.do("POST", "admin/groups/"+group.ID+"/moderate", `{"action":"hide","reason":"Check group","expected_revision":1}`, 200)
	m.api.RegisterEligibilityHook(&wp04Gate{deny: "*"})
	m.do("GET", "me/reviews/"+rev.ID, "", 200)
	m.do("POST", "reviews/"+rev.ShortCode+"/actions", `{"action":"appeal","reason":"Please check"}`, 200)
	const appeal = `{"kind":"appeal","reason":"Please check"}`
	m.do("POST", "groups/"+group.ID+"/report", appeal, 200)
	reviewer := f.appealReviewer()
	for _, target := range []string{"community/comments/" + comment.ID, path} {
		report := decode[community.CommunityReceipt](t, root.do("POST", target+"/requests", `{"kind":"report","reason":"Check content"}`, 200))
		f.decision(report.Task, "approve")
		response := decode[community.CommunityReceipt](t, m.do("POST", target+"/requests", appeal, 200))
		reviewer.decideAppeal(response.Task, "approve")
	}
}

func TestWave1WP04PartialEnrollment(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	offering := decode[[]catalog.TermOffering](t, f.member.do("GET", "schools/east/courses/"+f.course.ShortCode+"/offerings?term_id="+f.terms[0].ID, "", 200))[0]
	teacher := f.course.TeacherIDs[0]
	class := decode[catalog.CourseClass](t, f.root.do("POST", "admin/schools/east/offerings/"+offering.ID+"/classes", fmt.Sprintf(`{"class_code":"101","name":"Section","assignments":[{"teacher_id":%q,"role":"instructor"}]}`, teacher), 200))
	syncer := wp04Enrollments(t, f)
	syncer.result.Complete = false
	syncer.result.Items[0].TeacherIDs = nil
	syncer.result.Items[0].ClassID = class.ID
	c := decode[reviews.Composer](t, f.member.do("GET", reviewList+"/composer?target_kind=course&target_id="+f.course.ID, "", 200))
	if !c.EnrollmentVerified || c.EnrollmentStatus != "enrolled" || len(c.EnrolledTeacherIDs) != 1 || c.EnrolledTeacherIDs[0] != teacher {
		t.Fatal("missing class enrollment or assignment", c)
	}
	if r := f.post(); !r.EnrollmentVerified || r.EnrollmentStatus != "enrolled" {
		t.Fatal("missing partial sync evidence", r)
	}
}
