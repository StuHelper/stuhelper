package app

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/academic"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
	"github.com/StuHelper/stuhelper/backend/internal/number"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const reviewList = "schools/east/reviews"
const draftList = "me/review-drafts"
const sampleContent = `"body":"Synthetic review","ratings":{"recommendation":5,"quality":4,"difficulty":3,"workload":2,"grading":1},"grade":{"scale":"percent","value":90},"assessment_method":"mixed"`

type reviewFixture struct {
	root, member client
	owner        *pgxpool.Pool
	course       catalog.CourseItem
	terms        []academic.Term
}

func reviewClients(t *testing.T) reviewFixture {
	t.Helper()
	root, member, owner := catalogClients(t)
	courses := decode[catalog.CoursesPage](t, member.do("GET", "schools/east/courses?campus=main&sort=code", "", 200))
	terms := decode[[]academic.Term](t, member.do("GET", "schools/east/terms", "", 200))
	if len(terms) != 2 || terms[0].Code != "2026-spring" || terms[1].Code != "2025-fall" {
		t.Fatal(terms)
	}
	return reviewFixture{root, member, owner, courses.Items[0], terms}
}
func (f reviewFixture) body() string {
	return fmt.Sprintf(`{"kind":"course","target_kind":"course","target_id":%q,"term_id":%q,"teacher_ids":[%q],%s}`, f.course.ID, f.terms[0].ID, f.course.TeacherIDs[0], sampleContent)
}
func (f reviewFixture) post() reviews.Review {
	f.member.t.Helper()
	return decode[reviews.Review](f.member.t, f.member.do("POST", reviewList, f.body(), 200))
}
func (f reviewFixture) recommendation(value string, expected int) {
	f.root.t.Helper()
	f.root.do("PUT", "admin/policies/reviews.recommendation", fmt.Sprintf(`{"value":{"min_reviews":%s,"average_at":2.5,"recommended_at":3.5,"strongly_recommended_at":4.5},"expected_revision":%d}`, value, expected), 200)
}
func (f reviewFixture) policy(key, value string, expected int) {
	f.root.t.Helper()
	f.root.do("PUT", "admin/policies/reviews."+key, fmt.Sprintf(`{"school":"east","value":%s,"expected_revision":%d}`, value, expected), 200)
}
func (f reviewFixture) exec(query string, args ...any) {
	f.root.t.Helper()
	if _, err := f.owner.Exec(f.root.t.Context(), query, args...); err != nil {
		f.root.t.Fatal(err)
	}
}
func (f reviewFixture) count(expected int, query string, args ...any) {
	f.root.t.Helper()
	var n int
	if err := f.owner.QueryRow(f.root.t.Context(), query, args...).Scan(&n); err != nil || n != expected {
		f.root.t.Fatal(query, n, err)
	}
}

func TestReviewLifecycle(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m, other := f.member, f.root
	m.headers = map[string]string{"Idempotency-Key": "create-once"}
	created := decode[reviews.Review](t, m.do("POST", reviewList, f.body(), 200))
	if created.ID != decode[reviews.Review](t, m.do("POST", reviewList, f.body(), 200)).ID || created.State != "published" || !created.Mine || created.Author != nil || created.Campus != "main" || !regexp.MustCompile(`^[1-9][0-9]{9}$`).MatchString(created.ShortCode) {
		t.Fatal(created)
	}
	m.do("POST", reviewList, strings.Replace(f.body(), "Synthetic", "Other", 1), 409)
	m.headers = nil
	path := "reviews/" + created.ShortCode
	m.do("GET", "me/reviews/"+created.ID, "", 200)
	other.do("GET", "me/reviews/"+created.ID, "", 404)
	if page := decode[reviews.ReviewPage](t, m.do("GET", "me/reviews", "", 200)); len(page.Items) != 1 || !page.Items[0].Mine {
		t.Fatal(page)
	}
	etag := m.do("GET", path, "", 200).Header().Get("ETag")
	if etag == "" {
		t.Fatal("missing ETag")
	}
	cached := m
	cached.headers = map[string]string{"If-None-Match": etag}
	cached.do("GET", path, "", 304)
	other.headers = cached.headers
	other.do("GET", path, "", 200)
	cached.headers = map[string]string{"If-None-Match": etag, "Accept-Language": "ja-JP"}
	cached.do("GET", path, "", 200)
	cached.headers = other.headers
	other.headers = nil
	patch := `{"expected_revision":1,"body":"edited"}`
	other.do("PATCH", path, patch, 403)
	m.do("PATCH", path, patch, 200)
	m.do("PATCH", path, patch, 409)
	if got := decode[reviews.ReviewDetail](t, cached.do("GET", path, "", 200)); got.Body != "edited" || got.Revision != 2 {
		t.Fatal(got)
	}
	f.policy("edit_window_minutes", "0", 0)
	m.do("PATCH", path, `{"expected_revision":2,"body":"late"}`, 403)
	other.do("POST", path+"/actions", `{"action":"append","body":"bad"}`, 403)
	m.do("POST", path+"/actions", `{"action":"append","body":"new note"}`, 200)
	reply := decode[reviews.Review](t, other.do("POST", path+"/replies", `{"body":"answer","signed":true}`, 200))
	if reply.Author == nil || reply.Author.Username != "admin" || reply.RootID != created.ID || reply.ParentID != created.ID || reply.Ratings != nil {
		t.Fatal(reply)
	}
	for _, v := range []int{1, 1, -1, -1, 0, 0, 1} {
		counts := decode[reviews.VoteResult](t, other.do("PUT", path+"/vote", fmt.Sprintf(`{"vote":%d}`, v), 200))
		if int(counts.Upvotes-counts.Downvotes) != v || counts.Upvotes+counts.Downvotes > 1 {
			t.Fatal(counts)
		}
	}
	other.do("PUT", path+"/vote", `{"vote":2}`, 422)
	if !strings.Contains(other.do("GET", "me/review-votes", "", 200).Body.String(), created.ID) {
		t.Fatal("missing vote")
	}
	d := decode[reviews.ReviewDetail](t, m.do("GET", path, "", 200))
	if d.ReplyCount != 1 || len(d.Replies) != 1 || len(d.Appends) != 1 || d.Appends[0].Body != "new note" || d.Upvotes != 1 || d.Revision != 2 {
		t.Fatal(d)
	}
	f.policy("edit_window_minutes", "30", 1)
	other.do("POST", "reviews/"+reply.ShortCode+"/actions", `{"action":"withdraw"}`, 200)
	if d = decode[reviews.ReviewDetail](t, m.do("GET", path, "", 200)); d.ReplyCount != 0 || len(d.Replies) != 0 {
		t.Fatal(d)
	}
	m.do("POST", path+"/actions", `{"action":"withdraw"}`, 200)
	if strings.Contains(other.do("GET", "me/review-votes", "", 200).Body.String(), created.ID) {
		t.Fatal("vote for withdrawn review exposed")
	}
	m.do("GET", path, "", 404)
	if d := decode[reviews.Review](t, m.do("GET", "me/reviews/"+created.ID, "", 200)); d.State != "withdrawn" {
		t.Fatal(d)
	}
}

func TestReviewDraftsAndTerms(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m, root := f.member, f.root
	const adminTerms = "admin/schools/east/terms"
	root.do("GET", adminTerms, "", 200)
	term := decode[academic.Term](t, root.do("POST", adminTerms, `{"code":"summer","name":"Summer","starts_on":"2026-07-01","ends_on":"2026-08-31"}`, 200))
	root.do("PATCH", adminTerms+"/"+term.ID, `{"expected_revision":1,"status":"inactive"}`, 200)
	root.do("PATCH", adminTerms+"/"+term.ID, `{"expected_revision":1,"name":"old"}`, 409)
	if len(decode[[]academic.Term](t, m.do("GET", "schools/east/terms", "", 200))) != 2 {
		t.Fatal("inactive term")
	}
	f.count(2, "SELECT count(*) FROM platform.audit_logs WHERE target_id=$1", term.ID)
	draft := fmt.Sprintf(`{"school":"east","kind":"course","target_kind":"course","target_id":%q,"payload":{"body":"draft"}}`, f.course.ID)
	d := decode[reviews.ReviewDraft](t, m.do("POST", draftList, draft, 200))
	path := draftList + "/" + d.ID
	root.do("DELETE", path, "", 404)
	root.do("PATCH", path, `{"expected_revision":1,"withdrawn":true}`, 404)
	m.do("POST", path+"/publish", `{"expected_revision":1}`, 422)
	patch := fmt.Sprintf(`{"expected_revision":1,"payload":{"term_id":%q,%s}}`, f.terms[0].ID, sampleContent)
	m.do("PATCH", path, patch, 200)
	m.do("PATCH", path, patch, 409)
	m.do("POST", path+"/publish", `{"expected_revision":1}`, 409)
	composerPath := reviewList + "/composer?target_kind=course&target_code=" + f.course.ShortCode
	c := decode[reviews.Composer](t, m.do("GET", composerPath, "", 200))
	if !c.Eligible || len(c.Teachers) != 1 || len(c.Terms) != 2 || len(c.DraftIDs) != 1 || c.DraftIDs[0] != d.ID {
		t.Fatal(c)
	}
	f.exec("REVOKE DELETE ON core.review_drafts FROM " + m.api.Config().RuntimeRole)
	m.do("POST", path+"/publish", `{"expected_revision":2}`, 500)
	f.count(0, "SELECT count(*) FROM core.reviews")
	f.exec("GRANT DELETE ON core.review_drafts TO " + m.api.Config().RuntimeRole)
	if drafts := decode[reviews.ReviewDraftPage](t, m.do("GET", draftList, "", 200)).Items; len(drafts) != 1 || drafts[0].Revision != 2 {
		t.Fatal(drafts)
	}
	r := decode[reviews.Review](t, m.do("POST", path+"/publish", `{"expected_revision":2}`, 200))
	if drafts := decode[reviews.ReviewDraftPage](t, m.do("GET", draftList, "", 200)).Items; len(drafts) != 0 {
		t.Fatal(drafts)
	}
	c = decode[reviews.Composer](t, m.do("GET", composerPath, "", 200))
	if len(c.EntryIDs) != 1 || c.EntryIDs[0] != r.ID || len(c.DraftIDs) != 0 {
		t.Fatal(c)
	}
	d = decode[reviews.ReviewDraft](t, m.do("POST", draftList, draft, 200))
	m.do("DELETE", draftList+"/"+d.ID, "", 204)
}

func TestReviewSummaryAndCatalog(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m := f.member
	west := decode[catalog.CoursesPage](t, m.do("GET", "schools/west/courses", "", 200)).Items[0]
	westTerm := decode[[]academic.Term](t, m.do("GET", "schools/west/terms", "", 200))[0]
	for _, bad := range [][2]string{{f.course.ID, west.ID}, {f.course.TeacherIDs[0], west.TeacherIDs[0]}, {f.terms[0].ID, westTerm.ID}, {`"value":90`, `"value":101`}, {`"difficulty":3`, `"difficulty":0`}} {
		m.do("POST", reviewList, strings.Replace(f.body(), bad[0], bad[1], 1), 422)
	}
	r := f.post()
	sURL := reviewList + "/summary?target_kind=course&target_id=" + f.course.ID
	if got := decode[reviews.ReviewSummary](t, m.do("GET", sURL, "", 200)); got.ReviewCount != 1 || got.Recommendation != "unrated" {
		t.Fatal(got)
	}
	if got := decode[catalog.CoursesPage](t, m.do("GET", "schools/east/courses?sort=reviews", "", 200)).Items[0]; got.ReviewCount != 1 || got.Recommendation != "unrated" {
		t.Fatal(got)
	}
	f.recommendation("2", 0)
	r2 := decode[reviews.Review](t, m.do("POST", reviewList, strings.Replace(f.body(), f.terms[0].ID, f.terms[1].ID, 1), 200))
	if r.ShortCode == r2.ShortCode {
		t.Fatal("duplicate code")
	}
	s := decode[reviews.ReviewSummary](t, m.do("GET", sURL, "", 200))
	if s.ReviewCount != 2 || len(s.Terms) != 2 || s.AssessmentMethods["mixed"] != 2 || s.Recommendation != "strongly_recommended" {
		t.Fatal(s)
	}
	if s.Averages != (reviews.Dimensions[float64]{Recommendation: 5, Quality: 4, Difficulty: 3, Workload: 2, Grading: 1}) ||
		s.Distribution != (reviews.Dimensions[[5]int64]{Recommendation: [5]int64{4: 20}, Quality: [5]int64{3: 20}, Difficulty: [5]int64{2: 20}, Workload: [5]int64{1: 20}, Grading: [5]int64{0: 20}}) {
		t.Fatal(s)
	}
	batch := decode[reviews.ReviewSummaries](t, m.do("GET", reviewList+"/summaries?target_kind=course&ids="+f.course.ID+","+west.ID, "", 200))
	if len(batch.Items) != 2 || batch.Items[0].ReviewCount != 2 || batch.Items[1].ReviewCount != 0 {
		t.Fatal(batch)
	}
	m.do("GET", reviewList+"/summaries?target_kind=course&ids="+strings.Repeat(f.course.ID+",", 100)+west.ID, "", 422)
	path := reviewList + "?target_kind=course&target_code=" + f.course.ShortCode + "&teacher_id=" + f.course.TeacherIDs[0] + "&limit=1"
	first := decode[reviews.ReviewPage](t, m.do("GET", path, "", 200))
	if len(first.Items) != 1 || first.NextCursor == "" {
		t.Fatal(first)
	}
	next := path + "&cursor=" + first.NextCursor
	if second := decode[reviews.ReviewPage](t, m.do("GET", next, "", 200)); len(second.Items) != 1 || first.Items[0].ID == second.Items[0].ID {
		t.Fatal(second)
	}
	f.root.do("GET", next, "", 422)
	m.do("GET", next+"&sort=rating", "", 422)
	m.do("GET", next+"x", "", 422)
	for _, sort := range []string{"reviews", "recommend"} {
		url := "schools/east/courses?sort=" + sort + "&limit=1"
		page := decode[catalog.CoursesPage](t, m.do("GET", url, "", 200))
		if page.Items[0].ID != f.course.ID || page.Items[0].ReviewCount != 2 || page.Items[0].Recommendation != s.Recommendation {
			t.Fatal(page)
		}
		if second := decode[catalog.CoursesPage](t, m.do("GET", url+"&cursor="+page.NextCursor, "", 200)); second.Items[0].ID == f.course.ID {
			t.Fatal(second)
		}
	}
	mentor := fmt.Sprintf(`{"kind":"mentor","target_kind":"teacher","target_id":%q,"body":"Mentor feedback"}`, f.course.TeacherIDs[0])
	m.do("POST", reviewList, mentor, 200)
	f.recommendation("1", 1)
	for _, sort := range []string{"reviews", "recommend"} {
		teacher := decode[catalog.TeachersPage](t, m.do("GET", "schools/east/teachers?sort="+sort, "", 200)).Items[0]
		if teacher.ID != f.course.TeacherIDs[0] || teacher.ReviewCount != 3 || teacher.Recommendation != "strongly_recommended" {
			t.Fatal(teacher)
		}
	}
}

func TestReviewCodeAndTicketSavepoints(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	f.policy(modePolicy, `"pending"`, 0)
	// The moderation insert is part of creating content, even if an INSERT grant is lost.
	role := f.member.api.Config().RuntimeRole
	f.exec("REVOKE INSERT ON platform.moderation_tasks FROM " + role)
	f.member.do("POST", reviewList, f.body(), 500)
	f.count(0, "SELECT count(*) FROM core.reviews")
	f.exec("GRANT INSERT ON platform.moderation_tasks TO " + role)
	r := f.post()
	task := f.waiting()[0]
	ctx := t.Context()
	tx, err := f.member.api.Pool().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, tc := range []struct {
		constraint, existing, query string
		generate                    func() (string, error)
	}{
		{"reviews_short_code_key", r.ShortCode, `INSERT INTO core.reviews
   (short_code,school_id,campus_id,kind,target_kind,target_id,term_id,author_id,enrollment_status,enrollment_verified,state,body,ratings)
   SELECT $1,school_id,campus_id,kind,target_kind,target_id,term_id,author_id,enrollment_status,enrollment_verified,state,body,ratings
   FROM core.reviews WHERE id=$2 RETURNING id::text`, number.ShortCode},
		{"moderation_tasks_ticket_no_key", task.TicketNo, `INSERT INTO platform.moderation_tasks
   (ticket_no,school_id,campus_id,module,content_kind,target_id)
   SELECT $1,school_id,campus_id,'reviews','review',id FROM core.reviews WHERE id=$2 RETURNING id::text`, number.Ticket},
	} {
		attempts := 0
		generate := func() (string, error) {
			attempts++
			if attempts == 1 {
				return tc.existing, nil
			}
			return tc.generate()
		}
		id, e := number.Insert(ctx, tx, tc.constraint, generate, func(sp pgx.Tx, code string) (string, error) {
			var id string
			e := sp.QueryRow(ctx, tc.query, code, r.ID).Scan(&id)
			return id, e
		})
		if e != nil || id == "" || attempts < 2 {
			t.Fatal(tc.constraint, id, attempts, e)
		}
	}
}

func TestReviewReplyDraftAndIdempotency(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	r := f.post()
	m := f.member
	draft := fmt.Sprintf(`{"kind":"reply","school":"east","target_kind":"course","target_id":%q,"parent_id":%q,"payload":{"body":"first"}}`, r.TargetID, r.ID)
	d := decode[reviews.ReviewDraft](t, m.do("POST", draftList, draft, 200))
	if d.RootID != r.ID {
		t.Fatal(d)
	}
	path := "reviews/" + r.ShortCode
	child := decode[reviews.Review](t, m.do("POST", draftList+"/"+d.ID+"/publish", `{"expected_revision":1}`, 200))
	m.headers = map[string]string{"Idempotency-Key": "repeat-reply"}
	for range 2 {
		nested := decode[reviews.Review](t, m.do("POST", path+"/replies", fmt.Sprintf(`{"body":"nested","parent_id":%q}`, child.ID), 200))
		if nested.ParentID != child.ID || nested.RootID != r.ID || nested.Author != nil {
			t.Fatal(nested)
		}
	}
	if got := decode[reviews.ReviewDetail](t, f.root.do("GET", path, "", 200)); got.ReplyCount != 2 || len(got.Replies) != 2 {
		t.Fatal(got)
	}
	f.root.do("POST", reviewAdmin+r.ID+"/moderate", `{"action":"hide","expected_revision":1}`, 200)
	f.root.do("GET", "reviews/"+child.ShortCode, "", 404)
	f.root.do("PUT", "reviews/"+child.ShortCode+"/vote", `{"vote":1}`, 404)
	f.root.do("POST", "reviews/"+child.ShortCode+"/replies", `{"body":"should fail"}`, 404)
}

func TestReviewCatalogMerge(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	f.recommendation("1", 0)
	const admin = "admin/schools/east/"
	course := decode[catalog.CourseItem](t, f.root.do("POST", admin+"courses", `{"name":"Canonical"}`, 200))
	teacher := decode[catalog.Teacher](t, f.root.do("POST", admin+"teachers", `{"name":"Canonical"}`, 200))
	old := f.course.TeacherIDs[0]
	f.assignInstructor(teacher.ID)
	linked := fmt.Sprintf(`[%q,%q]`, old, teacher.ID)
	body := strings.Replace(f.body(), fmt.Sprintf(`[%q]`, old), linked, 1)
	r := decode[reviews.Review](t, f.member.do("POST", reviewList, body, 200))
	f.member.do("POST", "reviews/"+r.ShortCode+"/replies", `{"body":"reply"}`, 200)
	f.member.do("POST", reviewList, fmt.Sprintf(`{"kind":"mentor","target_kind":"teacher","target_id":%q,"body":"Mentor feedback"}`, old), 200)
	draftTeachers := fmt.Sprintf(`[%q,%q]`, strings.ToUpper(old), strings.ToUpper(teacher.ID))
	for _, tc := range []struct{ kind, review, source, target string }{{"course", "course", f.course.ID, course.ID}, {"teacher", "mentor", old, teacher.ID}} {
		draft := fmt.Sprintf(`{"school":"east","kind":%q,"target_kind":%q,"target_id":%q,"payload":{"teacher_ids":%s,"term_id":%q,%s}}`, tc.review, tc.kind, tc.source, draftTeachers, f.terms[0].ID, sampleContent)
		if tc.kind == "teacher" {
			draft = fmt.Sprintf(`{"school":"east","kind":"mentor","target_kind":"teacher","target_id":%q,"payload":{"body":"Mentor feedback"}}`, tc.source)
		}
		f.member.do("POST", draftList, draft, 200)
		f.root.do("POST", admin+tc.kind+"s/"+tc.source+"/merge", mergeBody(tc.target, 1, 1), 200)
		url := reviewList + "/summary?target_kind=" + tc.kind + "&target_id=" + tc.target
		count := 1
		if tc.kind == "teacher" {
			count = 2
		}
		if summary := decode[reviews.ReviewSummary](t, f.member.do("GET", url, "", 200)); summary.ReviewCount != int64(count) || summary.Recommendation != "strongly_recommended" {
			t.Fatal(summary)
		}
		f.stats(tc.kind, tc.source, 0, 0)
		f.stats(tc.kind, tc.target, count, 5)
		f.count(0, "SELECT count(*) FROM core.reviews WHERE target_id=$1", tc.source)
		f.count(1, "SELECT count(*) FROM core.review_drafts WHERE target_id=$1", tc.target)
	}
	f.count(1, "SELECT count(*) FROM core.review_teachers WHERE review_id=$1 AND teacher_id=$2", r.ID, teacher.ID)
	f.count(0, "SELECT count(*) FROM core.review_teachers WHERE teacher_id=$1", old)
	got := decode[catalog.CoursesPage](t, f.member.do("GET", "schools/east/courses?sort=reviews", "", 200)).Items[0]
	if got.ID != course.ID || got.ReviewCount != 1 || got.Recommendation != "strongly_recommended" {
		t.Fatal(got)
	}
	gotTeacher := decode[catalog.TeachersPage](t, f.member.do("GET", "schools/east/teachers?sort=reviews", "", 200)).Items[0]
	if gotTeacher.ID != teacher.ID || gotTeacher.ReviewCount != 2 || gotTeacher.Recommendation != "strongly_recommended" {
		t.Fatal(gotTeacher)
	}
	drafts := decode[reviews.ReviewDraftPage](t, f.member.do("GET", draftList, "", 200)).Items
	if len(drafts) != 2 {
		t.Fatalf("expected both merged drafts, got %d", len(drafts))
	}
	for _, d := range drafts {
		f.member.do("PATCH", draftList+"/"+d.ID, `{"expected_revision":1,"withdrawn":true}`, 409)
		if d.Kind == "course" && (len(d.Payload.TeacherIDs) != 1 || d.Payload.TeacherIDs[0] != teacher.ID) {
			t.Fatal(d)
		}
		f.member.do("POST", draftList+"/"+d.ID+"/publish", fmt.Sprintf(`{"expected_revision":%d}`, d.Revision), 200)
	}
}

func TestReviewInputAndDecisionReceipt(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	r := f.post()
	other := f.post()
	path := "reviews/" + r.ShortCode
	reply := decode[reviews.Review](t, f.member.do("POST", path+"/replies", `{"body":"nested"}`, 200))
	f.member.do("POST", "reviews/"+other.ShortCode+"/replies", fmt.Sprintf(`{"body":"cross-root","parent_id":%q}`, reply.ID), 422)
	f.member.do("PATCH", "reviews/"+reply.ShortCode, `{"title":"not allowed","expected_revision":1}`, 422)
	f.member.do("PATCH", path, fmt.Sprintf(`{"disclosures":[%q],"expected_revision":1}`, strings.Repeat("x", 81)), 422)
	f.member.do("GET", reviewList+"/summaries?target_kind=course&ids="+strings.ReplaceAll(r.ID, "-", ""), "", 422)
	a := decode[appcore.DecisionReceipt](t, f.root.do("POST", reviewAdmin+r.ID+"/moderate", `{"action":"hide","expected_revision":1}`, 200))
	if a.TargetID != r.ID || a.TargetRevision != 2 || a.TargetState != "hidden" {
		t.Fatal(a)
	}
	b := decode[appcore.DecisionReceipt](t, f.root.do("POST", reviewAdmin+r.ID+"/moderate", fmt.Sprintf(`{"action":"restore","expected_revision":%d}`, a.TargetRevision), 200))
	if b.TargetRevision != 3 || b.TargetState != "published" {
		t.Fatal(b)
	}
}

func TestReviewReplyPage(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	r := f.post()
	root := "reviews/" + r.ShortCode
	url := root + "/replies"
	var ids []string
	for i := range 23 {
		parent := r.ID
		if i >= 21 {
			parent = ids[i-1]
		}
		reply := decode[reviews.Review](t, f.member.do("POST", url, fmt.Sprintf(`{"parent_id":%q,"body":"response %d"}`, parent, i), 200))
		ids = append(ids, reply.ID)
	}
	d := decode[reviews.ReviewDetail](t, f.member.do("GET", root, "", 200))
	if len(d.Replies) != 20 || d.RepliesNextCursor == "" {
		t.Fatal(len(d.Replies), d.RepliesNextCursor)
	}
	for i, r := range d.Replies {
		if r.ID != ids[i] {
			t.Fatal(i, r.ID)
		}
	}
	m := f.member
	var err error
	m.api, err = New(extraGuard{"guard-test"}).Build(m.api.Config(), m.api.Pool())
	if err != nil {
		t.Fatal(err)
	}
	m.headers = map[string]string{"X-Second-Guard": "block"}
	focus := url + "?focus_id=" + ids[22]
	for _, path := range []string{root, focus} {
		if p := decode[Problem](t, m.do("GET", path, "", 429)); p.Code != "rate_limited" {
			t.Fatal(path, p)
		}
	}
	m.headers = nil
	page := decode[reviews.ReviewReplyPage](t, m.do("GET", focus, "", 200))
	if page.NextCursor != d.RepliesNextCursor || len(page.FocusedChain) != 3 || page.FocusedChain[0].ID != ids[20] || page.FocusedChain[2].ID != ids[22] {
		t.Fatal(page.FocusedChain)
	}
	next := url + "?cursor=" + d.RepliesNextCursor
	last := decode[reviews.ReviewReplyPage](t, m.do("GET", next, "", 200))
	if len(last.Items) != 3 || last.Items[0].ID != ids[20] || last.NextCursor != "" {
		t.Fatal(last)
	}
	m.do("GET", next+"&limit=21", "", 422)
	f.root.do("GET", next, "", 422)
	f.exec("UPDATE core.reviews SET state='hidden' WHERE id=$1", ids[21])
	m.do("GET", url+"?focus_id="+ids[22], "", 404)
	f.exec("UPDATE core.reviews SET state='hidden' WHERE id=$1", ids[22])
	m.do("GET", url+"?focus_id="+ids[22], "", 404)
}

func TestReviewPrivatePages(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m := f.member
	const votes = "me/review-votes"
	for _, path := range []string{votes, draftList} {
		if !strings.Contains(m.do("GET", path, "", 200).Body.String(), `"items":[]`) {
			t.Fatal(path)
		}
		for _, q := range []string{"?limit=101", "?limit=0", "?cursor=broken"} {
			m.do("GET", path+q, "", 422)
		}
	}
	var ids []string
	for range 3 {
		r := f.post()
		f.root.do("PUT", "reviews/"+r.ShortCode+"/vote", `{"vote":1}`, 200)
		ids = append(ids, r.ID)
	}
	f.exec("UPDATE core.review_votes SET updated_at=now()")
	cursor := ""
	for i := range ids {
		got := decode[reviews.ReviewVotesPage](t, f.root.do("GET", votes+"?limit=1&cursor="+cursor, "", 200))
		if len(got.Items) != 1 || got.Items[0].ReviewID != ids[2-i] || (got.NextCursor == "") != (i == 2) {
			t.Fatal(got)
		}
		cursor = got.NextCursor
		if i == 0 {
			m.do("GET", votes+"?cursor="+cursor, "", 422)
			f.root.do("GET", draftList+"?cursor="+cursor, "", 422)
		}
	}
	first := decode[reviews.ReviewDraft](t, m.do("POST", draftList, f.newDraftBody(), 200))
	f.exec(`INSERT INTO core.review_drafts(author_id,school_id,kind,target_kind,target_id,payload,expires_at)
 SELECT author_id,school_id,kind,target_kind,target_id,payload,expires_at FROM core.review_drafts CROSS JOIN generate_series(1,48)`)
	// Two concurrent creates must compete for the last slot.
	a, b := requestStatus(m, "POST", draftList, f.newDraftBody()), requestStatus(m, "POST", draftList, f.newDraftBody())
	if x, y := <-a, <-b; min(x, y) != 200 || max(x, y) != 409 {
		t.Fatal(x, y)
	}
	if err := decode[Problem](t, m.do("POST", draftList, f.newDraftBody(), 409)); err.Code != "conflict" {
		t.Fatal(err)
	}
	f.exec("UPDATE core.review_drafts SET updated_at=now()")
	page := decode[reviews.ReviewDraftPage](t, m.do("GET", draftList, "", 200))
	if len(page.Items) != 30 || page.NextCursor == "" {
		t.Fatal(len(page.Items))
	}
	next := draftList + "?cursor=" + page.NextCursor
	f.root.do("GET", next, "", 422)
	m.do("GET", next+"x", "", 422)
	last := decode[reviews.ReviewDraftPage](t, m.do("GET", next, "", 200))
	if len(last.Items) != 20 || last.NextCursor != "" || last.Items[19].ID != first.ID {
		t.Fatal(last)
	}
	all := append(page.Items, last.Items...)
	for i := 1; i < len(all); i++ {
		if all[i-1].ID <= all[i].ID {
			t.Fatal("draft order", i)
		}
	}
	path := draftList + "/" + first.ID
	if d := decode[reviews.ReviewDraft](t, m.do("GET", path, "", 200)); d.ID != first.ID || d.Payload.Body != "draft" {
		t.Fatal(d)
	}
	f.root.do("GET", path, "", 404)
	m.do("GET", draftList+"/"+f.course.ID, "", 404)
	f.exec("UPDATE core.review_drafts SET expires_at=now() WHERE id=$1", first.ID)
	m.do("GET", path, "", 404)
	m.do("POST", draftList, f.newDraftBody(), 200)
}

func (f reviewFixture) stats(kind, id string, count, points int) {
	f.root.t.Helper()
	f.count(1, `SELECT count(*) FROM core.review_target_stats WHERE target_kind=$1 AND target_id=$2 AND review_count=$3 AND recommendation_sum=$4`, kind, id, count, points)
}

func TestMaterializedReviewStats(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	f.recommendation("1", 0)
	check := func(count, points int, band string) {
		t.Helper()
		f.stats("course", f.course.ID, count, points)
		item := decode[catalog.CoursesPage](t, f.member.do("GET", "schools/east/courses?id="+f.course.ID, "", 200)).Items[0]
		summary := decode[reviews.ReviewSummary](t, f.member.do("GET", reviewList+"/summary?target_kind=course&target_id="+f.course.ID, "", 200))
		if item.ReviewCount != int64(count) || item.Recommendation != band || summary.Recommendation != band || count > 0 && summary.Averages.Recommendation != float64(points)/float64(count) {
			t.Fatal(item, summary)
		}
	}
	check(0, 0, "unrated")
	a, b := f.post(), f.post()
	check(2, 10, "strongly_recommended")
	f.member.do("PATCH", "reviews/"+a.ShortCode, `{"expected_revision":1,"ratings":{"recommendation":1,"quality":2,"difficulty":3,"workload":4,"grading":5}}`, 200)
	check(2, 6, "average")
	path := reviewAdmin + b.ID + "/moderate"
	f.root.do("POST", path, `{"action":"hide","expected_revision":1,"category":""}`, 200)
	check(1, 1, "not_recommended")
	f.root.do("POST", path, `{"action":"restore","expected_revision":2}`, 200)
	check(2, 6, "average")
	f.member.do("POST", "reviews/"+a.ShortCode+"/actions", `{"action":"withdraw"}`, 200)
	check(1, 5, "strongly_recommended")
	f.exec("DELETE FROM core.reviews WHERE id IN ($1,$2)", a.ID, b.ID)
	check(0, 0, "unrated")
}

func TestReviewStatsIgnoreUnrelatedUpdates(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	r := f.post()
	reply := decode[reviews.Review](t, f.root.do("POST", "reviews/"+r.ShortCode+"/replies", `{"body":"response"}`, 200))
	ctx := t.Context()
	err := pgx.BeginFunc(ctx, f.owner, func(lock pgx.Tx) error {
		if _, err := lock.Exec(ctx, "SELECT target_id FROM core.review_target_stats FOR UPDATE"); err != nil {
			return err
		}
		return pgx.BeginFunc(ctx, f.member.api.Pool(), func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout='250ms'"); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE core.reviews SET upvotes=upvotes+1,downvotes=downvotes+1,reply_count=reply_count+1,featured=true,title='edited',body='changed' WHERE id=$1`, r.ID); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, "UPDATE core.reviews SET state='hidden' WHERE id=$1", reply.ID)
			return err
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	f.stats("course", f.course.ID, 1, 5)
}

func TestReviewDraftCanonicalTeachers(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	const teachers = "admin/schools/east/teachers"
	old := f.course.TeacherIDs[0]
	target := decode[catalog.Teacher](t, f.root.do("POST", teachers, `{"name":"Canonical"}`, 200))
	payload := fmt.Sprintf(`{"teacher_ids":[%q],"term_id":%q,%s}`, old, f.terms[0].ID, sampleContent)
	create := fmt.Sprintf(`{"school":"east","kind":"course","target_kind":"course","target_id":%q,"payload":%s}`, f.course.ID, payload)
	d := decode[reviews.ReviewDraft](t, f.member.do("POST", draftList, create, 200))
	f.root.do("POST", teachers+"/"+old+"/merge", mergeBody(target.ID, 1, 1), 200)
	path := draftList + "/" + d.ID
	update := `{"expected_revision":2,"payload":` + payload + "}"
	f.member.do("PATCH", path, strings.Replace(update, old, f.course.ID, 1), 422)
	d = decode[reviews.ReviewDraft](t, f.member.do("PATCH", path, update, 200))
	if len(d.Payload.TeacherIDs) != 1 || d.Payload.TeacherIDs[0] != target.ID {
		t.Fatal(d)
	}
	f.member.do("POST", path+"/publish", `{"expected_revision":3}`, 200)
	other := decode[catalog.Teacher](t, f.root.do("POST", teachers, `{"name":"Other"}`, 200))
	foreign := decode[catalog.Teacher](t, f.root.do("POST", "admin/schools/west/teachers", `{"name":"Foreign"}`, 200))
	f.assignInstructor(other.ID)
	ids := fmt.Sprintf(`%q,%q,%q,%q`, other.ID, old, target.ID, other.ID)
	d = decode[reviews.ReviewDraft](t, f.member.do("POST", draftList, strings.Replace(create, fmt.Sprintf("%q", old), ids, 1), 200))
	if len(d.Payload.TeacherIDs) != 2 || d.Payload.TeacherIDs[0] != other.ID || d.Payload.TeacherIDs[1] != target.ID {
		t.Fatal(d)
	}
	f.exec("UPDATE core.teachers SET status='inactive' WHERE id=$1", target.ID)
	for _, invalid := range []string{f.course.ID, "malformed", foreign.ID, old, target.ID} {
		mixed := fmt.Sprintf(`%q,%q`, other.ID, invalid)
		f.member.do("POST", draftList, strings.Replace(create, fmt.Sprintf("%q", old), mixed, 1), 422)
	}
}

func (f reviewFixture) assignInstructor(id string) {
	f.exec(`INSERT INTO core.class_assignments(school_id,class_id,teacher_id)
 SELECT tc.school_id,cc.id,$1 FROM core.term_courses tc JOIN core.course_classes cc ON cc.term_course_id=tc.id
 WHERE tc.course_id=$2 AND tc.term_id=$3`, id, f.course.ID, f.terms[0].ID)
}
