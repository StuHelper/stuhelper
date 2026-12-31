package app

import (
	"context"
	"crypto/sha256"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/academic"
	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
	"github.com/jackc/pgx/v5"
)

func wp10Fixture(t *testing.T, ext ...Extension) (reviewFixture, string) {
	t.Helper()
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true}, ext...)
	root, member := client{t: t, api: api}, client{t: t, api: api}
	root.login("admin")
	who := member.login("member")
	root.do("POST", "auth/consents", defaultConsentsBody, 200)
	member.do("POST", "auth/consents", defaultConsentsBody, 200)
	course := decode[catalog.CoursesPage](t, member.do("GET", "schools/east/courses?campus=main&sort=code", "", 200)).Items[0]
	terms := decode[[]academic.Term](t, member.do("GET", "schools/east/terms", "", 200))
	return reviewFixture{root, member, owner, course, terms}, who.ID
}

func TestWave2WP10KindsAndFAQ(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m := f.member
	for _, method := range []string{"closed_book", "open_book", "project_or_paper", "presentation", "mixed"} {
		r := decode[reviews.Review](t, m.do("POST", reviewList, strings.Replace(f.body(), "mixed", method, 1), 200))
		if r.AssessmentMethod != method {
			t.Fatal(r)
		}
	}
	m.do("POST", reviewList, strings.Replace(f.body(), "mixed", "custom", 1), 422)
	m.do("POST", reviewList, strings.Replace(f.body(), fmt.Sprintf(`"term_id":%q,`, f.terms[0].ID), "", 1), 422)
	m.do("POST", reviewList, strings.Replace(f.body(), sampleContent, `"body":"incomplete"`, 1), 422)
	m.do("POST", reviewList, strings.Replace(f.body(), `"body":`, `"disclosures":["unknown"],"body":`, 1), 422)
	r := f.post()
	if _, err := f.owner.Exec(t.Context(), "UPDATE core.reviews SET assessment_method='custom' WHERE id=$1", r.ID); err == nil {
		t.Fatal("database accepted unknown assessment")
	}
	path := "reviews/" + r.ShortCode + "/actions"
	m.do("POST", path, `{"action":"withdraw","expected_revision":1}`, 200)
	publishLegalVersion(t, f.root, "review-faq", "v1", true)
	m.do("POST", reviewList, f.body(), 403)
	m.do("POST", path, `{"action":"republish","expected_revision":2}`, 403)
	body := fmt.Sprintf(`{"kind":"mentor","target_kind":"teacher","target_id":%q,"body":"Supervision"}`, f.course.TeacherIDs[0])
	mentor := decode[reviews.Review](t, m.do("POST", reviewList, body, 200))
	if mentor.State != "published" || mentor.TermID != "" || mentor.Ratings != nil || mentor.Grade != nil || mentor.AssessmentMethod != "" {
		t.Fatal(mentor)
	}
	if _, err := f.owner.Exec(t.Context(), "UPDATE core.reviews SET assessment_method='mixed' WHERE id=$1", mentor.ID); err == nil {
		t.Fatal("mentor accepted an assessment")
	}
	m.do("POST", reviewList, strings.Replace(body, `"body":`, `"assessment_method":"mixed","body":`, 1), 422)
	path = "reviews/" + mentor.ShortCode + "/actions"
	m.do("POST", path, `{"action":"withdraw"}`, 200)
	m.do("POST", path, `{"action":"save_withdrawn","input":{"body":"New feedback"}}`, 200)
	m.do("POST", path, `{"action":"republish","expected_revision":3}`, 200)
	summary := decode[reviews.ReviewSummary](t, m.do("GET", reviewList+"/summary?target_kind=teacher&target_id="+mentor.TargetID, "", 200))
	if summary.ReviewCount != 6 || summary.RatedCount != 5 || summary.Averages.Recommendation != 5 {
		t.Fatal(summary)
	}
}

type wp10Teacher struct {
	*mockVerifiedTeacherExt
	deny bool
}

func (p *wp10Teacher) CanTeacherReply(ctx context.Context, tx Tx, uid, sid string, teachers []string) (bool, error) {
	if p.deny {
		return false, nil
	}
	return p.mockVerifiedTeacherExt.CanTeacherReply(ctx, tx, uid, sid, teachers)
}

func TestWave2WP10TeacherDisclosureAndHistory(t *testing.T) {
	t.Parallel()
	vt := &wp10Teacher{mockVerifiedTeacherExt: &mockVerifiedTeacherExt{cap: "test.wp10", byUser: map[string]VerifiedTeacherInfo{}}}
	f, uid := wp10Fixture(t, vt)
	m, root := f.member, f.root
	reader, _ := addLocalUser(t, f.owner, m.api, "wp10_reader", "Reader")
	info := VerifiedTeacherInfo{Verified: true, TeacherIDs: f.course.TeacherIDs, DisplayName: "Professor Example", Department: "Science", Gender: "F", ShowTeacherBadge: true}
	vt.byUser[uid] = info
	r := decode[reviews.Review](t, root.do("POST", reviewList, f.body(), 200))
	path := "reviews/" + r.ShortCode
	if !decode[reviews.Review](t, m.do("GET", path, "", 200)).CanTeacherReply || decode[reviews.Review](t, reader.do("GET", path, "", 200)).CanTeacherReply {
		t.Fatal("capability mismatch")
	}
	composer := reviewList + "/composer?target_kind=course&target_id=" + r.TargetID
	preview := composer + "&teacher_reply=true"
	if decode[reviews.Composer](t, m.do("GET", composer, "", 200)).TeacherReplySignature != "" ||
		decode[reviews.Composer](t, reader.do("GET", preview, "", 200)).TeacherReplySignature != "" {
		t.Fatal("signature returned outside the teacher's own reply editor")
	}
	if got := decode[reviews.Composer](t, m.do("GET", preview, "", 200)).TeacherReplySignature; got != "Professor Example · Science · F" {
		t.Fatal(got)
	}
	vt.deny = true
	m.do("POST", path+"/replies", `{"body":"No anonymous bypass"}`, 403)
	m.do("POST", path+"/replies", `{"body":"Denied teacher","teacher_reply":true,"signed":true}`, 403)
	f.count(0, "SELECT count(*) FROM core.reviews WHERE root_id=$1", r.ID)
	vt.deny = false
	rep := decode[reviews.Review](t, m.do("POST", path+"/replies", `{"body":"Faculty answer"}`, 200))
	if !rep.TeacherReply || !rep.Signed || rep.TeacherID != info.TeacherIDs[0] || rep.TeacherName != info.DisplayName || rep.TeacherDepartment != info.Department || rep.TeacherGender != "F" || !rep.ShowTeacherBadge || rep.Author == nil || rep.Author.DisplayName != info.DisplayName {
		t.Fatal(rep)
	}
	m.do("PATCH", "reviews/"+rep.ShortCode, `{"expected_revision":1,"signed":false}`, 422)
	m.do("PATCH", "reviews/"+rep.ShortCode, `{"expected_revision":1,"body":"Updated"}`, 200)
	for _, c := range []client{reader, m} {
		c.do("GET", reviewAdmin+rep.ID+"/history", "", 403)
		c.do("GET", "reviews/"+rep.ShortCode+"/history", "", 404)
		c.do("GET", "me/reviews/"+rep.ID+"/history", "", 404)
		if strings.Contains(c.do("GET", path, "", 200).Body.String(), "Faculty answer") {
			t.Fatal("edit history leaked")
		}
	}
	hist := decode[[]reviews.ReviewHistoryEntry](t, root.do("GET", reviewAdmin+rep.ID+"/history", "", 200))
	if len(hist) != 2 || hist[1].Body != "Faculty answer" {
		t.Fatal(hist)
	}
	info.Department = ""
	info.ShowTeacherBadge = false
	vt.byUser[uid] = info
	if got := decode[reviews.Composer](t, m.do("GET", preview, "", 200)).TeacherReplySignature; got != "Professor Example · F" {
		t.Fatal(got)
	}
	for _, got := range []reviews.Review{
		decode[reviews.ReviewDetail](t, reader.do("GET", path, "", 200)).Replies[0],
		decode[reviews.ReviewPage](t, reader.do("GET", reviewList+"?kind=reply", "", 200)).Items[0],
		decode[reviews.ReviewReplyPage](t, reader.do("GET", path+"/replies", "", 200)).Items[0],
	} {
		if !got.TeacherReply || got.TeacherDepartment != "" || got.TeacherGender != "F" || got.TeacherName != info.DisplayName || got.ShowTeacherBadge {
			t.Fatal(got)
		}
	}
	info.DisplayName = ""
	info.Gender = ""
	vt.byUser[uid] = info
	got := decode[reviews.ReviewDetail](t, m.do("GET", path, "", 200))
	hidden := got.Replies[0]
	if got.CanTeacherReply || hidden.TeacherName != "" || hidden.TeacherID != "" || hidden.TeacherGender != "" || hidden.TeacherDepartment != "" || hidden.ShowTeacherBadge || hidden.Author == nil || hidden.Author.DisplayName != "" {
		t.Fatal(got)
	}
	m.do("POST", path+"/replies", `{"body":"Cannot disclose"}`, 403)
	f.count(1, "SELECT count(*) FROM core.reviews WHERE root_id=$1", r.ID)
}

func TestWave2WP10Closure(t *testing.T) {
	t.Parallel()
	vt := &mockVerifiedTeacherExt{cap: "test.wp10.closure", byUser: map[string]VerifiedTeacherInfo{}}
	f, uid := wp10Fixture(t, vt)
	vt.byUser[uid] = VerifiedTeacherInfo{Verified: true, TeacherIDs: f.course.TeacherIDs, DisplayName: "Instructor"}
	var roots, answers []string
	for n := 1; n <= 2; n++ {
		r := decode[reviews.Review](t, f.root.do("POST", reviewList, f.body(), 200))
		roots = append(roots, r.ID)
		path := "reviews/" + r.ShortCode + "/replies"
		f.root.do("POST", path, `{"body":"Keep"}`, 200)
		for i := 0; i < n; i++ {
			answers = append(answers, decode[reviews.Review](t, f.member.do("POST", path, `{"body":"Answer"}`, 200)).ID)
		}
	}
	f.policy(modePolicy, `"pending"`, 0)
	pending := f.post()
	f.member.do("POST", "profile/closure", "", 200)
	f.exec("UPDATE identity.users SET closure_effective_at=now()-interval '1 second' WHERE id=$1", uid)
	if n, err := f.member.api.FinalizeExpiredClosures(t.Context()); err != nil || n != 1 {
		t.Fatalf("closure %d %v", n, err)
	}
	for _, id := range roots {
		f.count(1, "SELECT count(*) FROM core.reviews WHERE id=$1 AND reply_count=1", id)
	}
	for _, id := range append(answers, pending.ID) {
		state := "hidden"
		if id == pending.ID {
			state = "withdrawn"
		}
		f.count(1, `SELECT count(*) FROM core.reviews r JOIN core.review_histories h ON h.review_id=r.id AND h.revision=r.revision
    WHERE r.id=$1 AND r.state=$2 AND r.revision=2 AND h.state=r.state AND h.change_origin='closure'`, id, state)
		f.count(2, "SELECT count(*) FROM core.review_histories WHERE review_id=$1", id)
	}
}

func TestWave2WP10PublicationWindow(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	f.policy(modePolicy, `"pending"`, 0)
	r := f.post()
	path := "reviews/" + r.ShortCode
	m := f.member
	f.exec("UPDATE core.reviews SET created_at=now()-interval '8 days' WHERE id=$1", r.ID)
	m.do("PATCH", path, `{"expected_revision":1,"body":"Not live"}`, 403)
	f.decision(f.waiting()[0].ID, "approve")
	f.policy(modePolicy, `"published"`, 1)
	live := decode[reviews.Review](t, m.do("PATCH", path, `{"expected_revision":2,"body":"Live"}`, 200))
	if live.PublishedAt == nil || live.EditUntil == nil || live.EditUntil.Sub(*live.PublishedAt) != 30*time.Minute {
		t.Fatal(live)
	}
	action := func(body string, status int) reviews.ActionResult {
		t.Helper()
		w := m.do("POST", path+"/actions", body, status)
		if status != 200 {
			return reviews.ActionResult{}
		}
		return decode[reviews.ActionResult](t, w)
	}
	action(`{"action":"append","body":"Too early"}`, 409)
	action(`{"action":"withdraw","expected_revision":3}`, 200)
	action(`{"action":"save_withdrawn","expected_revision":4,"input":{"assessment_method":"mixed","body":"Saved"}}`, 200)
	action(`{"action":"republish","expected_revision":4}`, 409)
	action(`{"action":"republish","expected_revision":5}`, 200)
	current := decode[reviews.Review](t, m.do("GET", path, "", 200))
	if current.ID != r.ID || current.Revision != 6 || current.Body != "Saved" || !current.PublishedAt.Equal(*live.PublishedAt) {
		t.Fatal(current)
	}
	f.exec("UPDATE core.reviews SET published_at=now()-interval '31 minutes' WHERE id=$1", r.ID)
	m.do("PATCH", path, `{"expected_revision":6,"body":"Late edit"}`, 403)
	action(`{"action":"append","body":"First"}`, 200)
	action(`{"action":"append","body":"Too soon"}`, 409)
	for i := 1; i <= 5; i++ {
		f.exec("UPDATE core.review_appends SET created_at=now()-interval '61 minutes' WHERE review_id=$1", r.ID)
		status := 200
		if i == 5 {
			status = 409
		}
		action(`{"action":"append","body":"Later"}`, status)
	}
	request := action(`{"action":"withdraw","expected_revision":6}`, 200)
	if request.TaskID == "" || request.State != "published" {
		t.Fatal(request)
	}
	f.count(1, "SELECT count(*) FROM platform.moderation_tasks WHERE id=$1 AND content_kind='review_withdraw_request' AND state='waiting'", request.TaskID)
	f.decision(request.TaskID, "approve")
	f.count(1, "SELECT count(*) FROM core.reviews WHERE id=$1 AND state='withdrawn' AND revision=7", r.ID)
	f.exec("UPDATE core.review_histories SET created_at=now()-interval '25 hours' WHERE review_id=$1 AND change_origin='withdraw'", r.ID)
	action(`{"action":"republish","expected_revision":7}`, 409)
}

func TestWave2WP10VoteAndThreshold(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	r := f.post()
	path := "reviews/" + r.ShortCode
	f.root.do("PUT", path+"/vote", `{"vote":-1}`, 200)
	if r.LowScoreFoldThreshold != -10 || r.Folded {
		t.Fatal(r)
	}
	for _, v := range []int{-101, 0, 1} {
		f.root.do("PUT", "admin/policies/reviews.low_score_fold_threshold", fmt.Sprintf(`{"school":"east","value":%d,"expected_revision":0}`, v), 422)
	}
	f.policy("low_score_fold_threshold", "-1", 0)
	page := decode[reviews.ReviewPage](t, f.member.do("GET", reviewList, "", 200))
	if page.LowScoreFoldThreshold != -1 || !page.Items[0].Folded || !decode[reviews.Review](t, f.member.do("GET", path, "", 200)).Folded {
		t.Fatal(page)
	}
	f.member.do("POST", path+"/actions", `{"action":"withdraw"}`, 200)
	f.root.api.RegisterEligibilityHook(&mockEligibilityExt{blocked: map[string][]string{"vote": {"denied"}}})
	f.root.do("PUT", path+"/vote", `{"vote":1}`, 403)
	f.member.do("PUT", path+"/vote", `{"vote":0}`, 403)
	f.root.do("PUT", path+"/vote", `{"vote":0}`, 200)
	f.count(0, "SELECT count(*) FROM core.review_votes WHERE review_id=$1", r.ID)
	f.count(1, "SELECT count(*) FROM core.reviews WHERE id=$1 AND downvotes=0", r.ID)
}

func TestWave2WP10Reassign(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	r := f.post()
	reply := decode[reviews.Review](t, f.root.do("POST", "reviews/"+r.ShortCode+"/replies", `{"body":"Reply"}`, 200))
	south := decode[catalog.CoursesPage](t, f.member.do("GET", "schools/east/courses?campus=south", "", 200)).Items[0]
	teacher := south.TeacherIDs[0]
	term := f.terms[1].ID
	f.member.do("POST", reviewList, strings.Replace(f.body(), f.course.TeacherIDs[0], teacher, 1), 422)
	f.exec("UPDATE core.term_courses SET status='inactive' WHERE course_id=$1 AND term_id=$2", f.course.ID, term)
	f.member.do("POST", reviewList, strings.Replace(f.body(), f.terms[0].ID, term, 1), 422)
	comp := decode[reviews.Composer](t, f.member.do("GET", reviewList+"/composer?target_kind=course&target_id="+r.TargetID, "", 200))
	if len(comp.Terms) != 1 || !slices.Equal(comp.TermTeacherIDs[r.TermID], r.TeacherIDs) {
		t.Fatal(comp)
	}
	path := reviewAdmin + r.ID + "/reassign"
	body := fmt.Sprintf(`{"target_id":%q,"teacher_ids":[%q],"term_id":%q,"expected_revision":1,"reason":"Correct attribution"}`, south.ID, teacher, term)
	f.member.do("POST", path, body, 403)
	f.root.do("POST", path, strings.Replace(body, teacher, r.TeacherIDs[0], 1), 422)
	f.auditAccess(false)
	f.root.do("POST", path, body, 500)
	f.auditAccess(true)
	f.stats("course", r.TargetID, 1, 5)
	f.stats("teacher", teacher, 0, 0)
	moved := decode[reviews.Review](t, f.root.do("POST", path, body, 200))
	if moved.TargetID != south.ID || moved.Revision != 2 || moved.TermID != term || moved.Campus != "south" || !slices.Equal(moved.TeacherIDs, []string{teacher}) {
		t.Fatal(moved)
	}
	f.root.do("POST", path, body, 409)
	f.count(1, "SELECT count(*) FROM core.reviews WHERE id=$1 AND target_id=$2 AND term_id=$3", reply.ID, south.ID, term)
	f.stats("course", r.TargetID, 0, 0)
	f.stats("course", south.ID, 1, 5)
	f.stats("teacher", r.TeacherIDs[0], 0, 0)
	f.stats("teacher", teacher, 1, 5)
	hist := decode[[]reviews.ReviewHistoryEntry](t, f.root.do("GET", reviewAdmin+r.ID+"/history", "", 200))
	if len(hist) != 2 || hist[0].ChangeOrigin != "reassign" || hist[0].TargetID != south.ID || hist[1].TargetID != r.TargetID || !slices.Equal(hist[1].TeacherIDs, r.TeacherIDs) {
		t.Fatal(hist)
	}
	f.count(1, `SELECT count(*) FROM platform.audit_logs WHERE action='reviews.reassign' AND target_id=$1 AND before_value->>'target_id'=$2 AND after_value->>'target_id'=$3`, r.ID, r.TargetID, south.ID)
}

func TestWave2WP10ReassignDuringClosure(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	root := decode[reviews.Review](t, f.root.do("POST", reviewList, f.body(), 200))
	reply := decode[reviews.Review](t, f.member.do("POST", "reviews/"+root.ShortCode+"/replies", `{"body":"Ordinary reply"}`, 200))
	own := f.post()
	south := decode[catalog.CoursesPage](t, f.member.do("GET", "schools/east/courses?campus=south", "", 200)).Items[0]
	body := fmt.Sprintf(`{"target_id":%q,"term_id":%q,"teacher_ids":[%q],"expected_revision":1,"reason":"Correct attribution"}`, south.ID, own.TermID, south.TeacherIDs[0])
	f.exec("UPDATE identity.users SET status='closing',closure_effective_at=now() WHERE username='member'")

	// Queue closure first on the ordinary reply. It needs the shared source
	// stats for its own root, so taking those before the reply creates a cycle.
	var closed <-chan error
	var moved <-chan int
	err := pgx.BeginFunc(t.Context(), f.owner, func(tx pgx.Tx) error {
		if _, err := tx.Exec(t.Context(), "SELECT id FROM core.reviews WHERE id=$1 FOR UPDATE", reply.ID); err != nil {
			return err
		}
		closed = f.startClosure()
		f.waitBlocked(tx, 1)
		moved = requestStatus(f.root, "POST", reviewAdmin+root.ID+"/reassign", body)
		f.waitBlocked(tx, 2)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if status, closeErr := <-moved, <-closed; status != 200 || closeErr != nil {
		t.Fatalf("reassign: %d closure: %v", status, closeErr)
	}
	f.count(1, "SELECT count(*) FROM identity.users WHERE status='disabled' AND username='deleted_'||replace(id::text,'-','')")
	f.count(1, "SELECT count(*) FROM core.reviews WHERE id=$1 AND state='published' AND target_id=$2 AND revision=1", own.ID, own.TargetID)
	f.count(1, "SELECT count(*) FROM core.reviews WHERE id=$1 AND state='published' AND target_id=$2 AND revision=2 AND reply_count=1", root.ID, south.ID)
	f.count(1, `SELECT count(*) FROM core.reviews r JOIN core.reviews p ON p.id=r.root_id
 WHERE r.id=$1 AND p.id=$2 AND r.state='published' AND NOT r.teacher_reply AND r.revision=1
 AND r.target_id=p.target_id AND r.term_id=p.term_id AND r.campus_id=p.campus_id`, reply.ID, root.ID)
	f.stats("course", own.TargetID, 1, 5)
	f.stats("course", south.ID, 1, 5)
	f.stats("teacher", own.TeacherIDs[0], 1, 5)
	f.stats("teacher", south.TeacherIDs[0], 1, 5)
}

func TestWave2WP10PhotoExclusion(t *testing.T) {
	t.Parallel()
	scraper := &mockHomepageScraperExt{cap: "test.wp10.photo", keys: []string{"faculty_generic"}}
	f, _ := wp10Fixture(t, scraper)
	root, m := f.root, f.member
	teacher := decode[catalog.TeachersPage](t, m.do("GET", "schools/east/teachers?campus=main", "", 200)).Items[0]
	sid := f.terms[0].SchoolID
	const admin = "admin/schools/east/teacher-homepage"
	const rules = admin + "/allowlist"
	root.do("PUT", rules, `{"expected_revision":0,"allowed_domains":["faculty.example.edu"],"excluded_photo_sha256s":[]}`, 200)
	site := decode[catalog.TeacherHomepageSite](t, root.do("POST", admin+"/sites", `{"code":"faculty","name":"Faculty","base_url":"https://faculty.example.edu/","adapter_key":"faculty_generic"}`, 200))
	data := testPNGBytes(t, 64, 64, color.RGBA{R: 50, B: 240, A: 255})
	override := testPNGBytes(t, 72, 72, color.RGBA{R: 200, G: 190, A: 255})
	_, err := UpsertTeacherHomepageSnapshot(t.Context(), m.api, TeacherHomepageSnapshotInput{SchoolID: sid, SiteID: site.ID, Result: TeacherHomepageScrapeResult{Complete: true, Profiles: []TeacherHomepageScrapedProfile{{
		SourceKey: "teacher", SourceURL: "https://faculty.example.edu/teacher", Name: teacher.Name, Position: "Instructor", AutoTeacherID: teacher.ID,
		Photo: &TeacherHomepageScrapedImage{Filename: "portrait.png", ContentType: "image/png", Data: data},
	}}}})
	if err != nil {
		t.Fatal(err)
	}
	var photoID string
	if err := f.owner.QueryRow(t.Context(), "SELECT photo_asset_id::text FROM core.teacher_homepage_profiles WHERE source_key='teacher'").Scan(&photoID); err != nil {
		t.Fatal(err)
	}
	controls := "admin/schools/east/teachers/" + teacher.ID + "/homepage-controls"
	home := "schools/east/teachers/" + teacher.ShortCode + "/homepage"
	m.do("GET", home+"/photo", "", 200)
	aid := uploadHomepagePhoto(t, &root, "east", override, "override.png")
	root.do("PUT", controls, fmt.Sprintf(`{"expected_revision":0,"page_visibility":"visible","rules":[],"override_photo_asset_id":%q}`, aid), 200)
	digests := []string{fmt.Sprintf("%x", sha256.Sum256(data)), fmt.Sprintf("%x", sha256.Sum256(override))}
	blocked := fmt.Sprintf(`{"expected_revision":1,"allowed_domains":["faculty.example.edu"],"excluded_photo_sha256s":[%q,%q]}`, digests[0], digests[1])
	checkHidden := func() {
		t.Helper()
		m.do("GET", home+"/photo", "", 404)
		profile := decode[catalog.TeacherHomepagePublicResponse](t, m.do("GET", home, "", 200)).Profile
		if profile == nil || profile.Photo != nil {
			t.Fatal(profile)
		}
		ctrl := decode[catalog.TeacherHomepageControlsResponse](t, root.do("GET", controls, "", 200))
		if ctrl.Controls.OverridePhotoAssetID != "" || ctrl.Controls.OverridePhotoWidth != 0 || ctrl.Controls.OverridePhotoHeight != 0 {
			t.Fatal(ctrl.Controls)
		}
		for _, item := range decode[catalog.TeachersPage](t, m.do("GET", "schools/east/teachers", "", 200)).Items {
			if item.ID == teacher.ID && item.HomepagePhotoURL != "" {
				t.Fatal(item)
			}
		}
	}
	// A stale reference must not render, even before the maintenance write.
	f.exec("UPDATE core.teacher_homepage_allowlists SET excluded_photo_sha256s=$1 WHERE school_id=$2", digests, sid)
	checkHidden()
	f.exec("UPDATE core.teacher_homepage_allowlists SET excluded_photo_sha256s='{}' WHERE school_id=$1", sid)
	f.auditAccess(false)
	root.do("PUT", rules, blocked, 500)
	f.auditAccess(true)
	f.count(2, "SELECT count(*) FROM core.media_assets WHERE id IN ($1,$2) AND state='active'", aid, photoID)
	m.do("GET", home+"/photo", "", 200)
	root.do("PUT", rules, blocked, 200)
	checkHidden()
	f.count(1, "SELECT count(*) FROM core.teacher_homepage_profiles WHERE source_key='teacher' AND photo_asset_id IS NULL AND photo_width IS NULL AND photo_height IS NULL")
	f.count(1, "SELECT count(*) FROM core.teacher_homepage_controls WHERE teacher_id=$1 AND override_photo_asset_id IS NULL AND revision=2", teacher.ID)
	f.count(2, `SELECT count(*) FROM core.media_assets a JOIN core.media_blobs b ON b.id=a.blob_id WHERE a.id IN ($1,$2) AND a.state='deleted' AND b.ref_count=0`, aid, photoID)
}

const nextClassDayPath = "me/next-class-day?school=east"

func readNextClassDay(t *testing.T, c client) catalog.NextClassDay {
	t.Helper()
	w := c.do("GET", nextClassDayPath, "", 200)
	d := decode[catalog.NextClassDay](t, w)
	if w.Header().Get("Cache-Control") != "no-store" || d.Items == nil || d.TodayItems == nil || d.TomorrowItems == nil {
		t.Fatal(w.Header(), w.Body)
	}
	return d
}

func TestWave2WP10RecentAndNextClassDay(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m, root := f.member, f.root
	const recent = "me/recent-courses"
	for _, c := range []client{m, root} {
		c.do("POST", "schools/east/courses/"+f.course.ShortCode+"/visit", "", 200)
	}
	if w := m.do("DELETE", recent, "", 204); w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(w.Header())
	}
	m.do("DELETE", recent, "", 204)
	if len(decode[[]catalog.RecentCourse](t, m.do("GET", recent, "", 200))) != 0 || len(decode[[]catalog.RecentCourse](t, root.do("GET", recent, "", 200))) != 1 {
		t.Fatal("wrong recent course owner")
	}
	if d := readNextClassDay(t, m); d.State != "empty" || len(d.Items) != 0 {
		t.Fatal(d)
	}
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().In(loc)
	monday := now.AddDate(0, 0, 7-(int(now.Weekday())+6)%7)
	term := f.terms[0].ID
	f.exec("UPDATE core.terms SET starts_on=$2::text::date,ends_on=$2::text::date+100 WHERE id=$1", term, monday.Format(time.DateOnly))
	root.do("PUT", "admin/schools/east/terms/"+term+"/timetable", fmt.Sprintf(`{"expected_revision":0,"week_one_start":%q,"timezone":"Asia/Shanghai","periods":[{"number":1,"start":"08:00","end":"08:45"},{"number":2,"start":"09:00","end":"09:45"}]}`, monday.Format(time.DateOnly)), 200)
	offering := decode[[]catalog.TermOffering](t, m.do("GET", "schools/east/courses/"+f.course.ShortCode+"/offerings?term_id="+term, "", 200))[0]
	class := offering.Classes[0]
	m.do("POST", "me/enrollments", fmt.Sprintf(`{"school":"east","course_id":%q,"term_id":%q,"class_id":%q}`, f.course.ID, term, class.ID), 200)
	if d := readNextClassDay(t, m); d.State != "unavailable" || d.Reason != "schedule_incomplete" {
		t.Fatal(d)
	}
	root.do("PUT", "admin/schools/east/classes/"+class.ID+"/schedules", fmt.Sprintf(`{"expected_revision":%d,"schedules":[{"weekday":1,"weeks":[1,2],"start_period":2,"end_period":2,"location":"B"},{"weekday":1,"weeks":[1],"start_period":1,"end_period":1,"location":"A"},{"weekday":2,"weeks":[1],"start_period":1,"end_period":1,"location":"C"}]}`, class.Revision), 200)
	d := readNextClassDay(t, m)
	if d.State != "available" || d.Date == nil || *d.Date != monday.Format(time.DateOnly) || d.TimeZone != "Asia/Shanghai" || len(d.Items) != 2 {
		t.Fatal(d)
	}
	first := d.Items[0]
	if first.CourseID != f.course.ID || first.CourseShortCode != f.course.ShortCode || first.CourseName != f.course.Name || first.Location != "A" || first.StartsAt.In(loc).Hour() != 8 || first.EndsAt.In(loc).Minute() != 45 || first.StartPeriod != 1 || len(first.Teachers) != 1 || first.Teachers[0].ID != f.course.TeacherIDs[0] || d.Items[1].Location != "B" {
		t.Fatal(d)
	}
	if other := readNextClassDay(t, root); other.State != "empty" {
		t.Fatal(other)
	}
}

func TestNextClassDayCurrentEnrollments(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m, root := f.member, f.root
	if ok, err := m.api.Queries().IsPostgres18(t.Context()); err != nil || !ok {
		t.Fatalf("expected PostgreSQL 18, got %t, %v", ok, err)
	}
	// Keep school time between 06:00 and 18:00 so the fixture cannot cross a
	// period or date boundary while requests run, including on Sundays.
	now := time.Now().UTC()
	zone := "UTC"
	if now.Hour() < 6 || now.Hour() >= 18 {
		zone = "Etc/GMT+12"
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	today := now.In(loc)
	weekday := (int(today.Weekday())+6)%7 + 1
	monday := today.AddDate(0, 0, 1-weekday).Format(time.DateOnly)
	term := f.terms[0].ID
	f.exec("UPDATE core.terms SET starts_on=$2::text::date,ends_on=$2::text::date+14 WHERE id=$1", term, monday)
	offering := decode[[]catalog.TermOffering](t, m.do("GET", "schools/east/courses/"+f.course.ShortCode+"/offerings?term_id="+term, "", 200))[0]
	manual := offering.Classes[0].ID
	schedules := "admin/schools/east/classes/" + manual + "/schedules"
	updated := decode[catalog.CourseClass](t, root.do("PUT", schedules, fmt.Sprintf(`{"expected_revision":%[2]d,"schedules":[{"weekday":%[1]d,"weeks":[1],"start_period":3,"end_period":3},{"weekday":%[1]d,"weeks":[1],"start_period":1,"end_period":1}]}`, weekday, offering.Classes[0].Revision), 200))
	enrolled := decode[catalog.UserEnrollment](t, m.do("POST", "me/enrollments", fmt.Sprintf(`{"school":"east","course_id":%q,"term_id":%q,"class_id":%q}`, f.course.ID, term, manual), 200))
	if d := readNextClassDay(t, m); d.State != "unavailable" || d.Reason != "schedule_incomplete" {
		t.Fatal(d)
	}
	root.do("PUT", "admin/schools/east/terms/"+term+"/timetable", fmt.Sprintf(`{"expected_revision":0,"week_one_start":%q,"timezone":%q,"periods":[{"number":1,"start":"01:00","end":"02:00"},{"number":2,"start":"03:00","end":"19:00"},{"number":3,"start":"20:00","end":"21:00"}]}`, monday, zone), 200)
	synced := decode[catalog.CourseClass](t, root.do("POST", "admin/schools/east/offerings/"+offering.ID+"/classes", fmt.Sprintf(`{"name":"Synced","schedules":[{"weekday":%d,"weeks":[1],"start_period":2,"end_period":2},{"weekday":%d,"weeks":[%d],"start_period":1,"end_period":1}]}`, weekday, weekday%7+1, weekday/7+1), 200))
	syncer := wp04Enrollments(t, f)
	syncer.result.Items[0].ClassID = synced.ID
	checks := 0
	syncer.result.VerifyInTx = func(context.Context, Tx) error {
		checks++
		return nil
	}
	d := readNextClassDay(t, m)
	if checks != 1 || d.State != "available" || d.Date == nil || *d.Date != d.TodayDate || d.TimeZone != zone ||
		d.TodayDate != today.Format(time.DateOnly) || d.TomorrowDate != today.AddDate(0, 0, 1).Format(time.DateOnly) ||
		len(d.TodayItems) != 3 || d.TodayItems[0].StartPeriod != 1 || d.TodayItems[1].StartPeriod != 2 || d.TodayItems[2].StartPeriod != 3 ||
		len(d.Items) != 2 || d.Items[0].StartPeriod != 2 || d.Items[1].StartPeriod != 3 || len(d.TomorrowItems) != 1 {
		t.Fatalf("checks=%d day=%+v", checks, d)
	}
	for _, lessons := range [][]catalog.NextLesson{d.TodayItems, d.TomorrowItems, d.Items} {
		for _, lesson := range lessons {
			if lesson.CourseShortCode != f.course.ShortCode {
				t.Fatal(lesson)
			}
		}
	}
	syncer.result.VerifyInTx = func(context.Context, Tx) error { return Conflict() }
	m.do("GET", nextClassDayPath, "", 409)
	syncer.result.Authorized = false
	if d := readNextClassDay(t, m); len(d.TodayItems) != 2 || len(d.TomorrowItems) != 0 || len(d.Items) != 1 || d.Items[0].StartPeriod != 3 {
		t.Fatal(d)
	}
	f.exec("UPDATE core.terms SET ends_on=$2::text::date WHERE id=$1", term, today.Format(time.DateOnly))
	root.do("PUT", schedules, fmt.Sprintf(`{"expected_revision":%d,"schedules":[{"weekday":%d,"weeks":[1],"start_period":1,"end_period":1}]}`, updated.Revision, weekday), 200)
	if d := readNextClassDay(t, m); d.State != "empty" || d.Date != nil || len(d.Items) != 0 || d.TimeZone != zone ||
		d.TodayDate != today.Format(time.DateOnly) || len(d.TodayItems) != 1 ||
		d.TomorrowDate != today.AddDate(0, 0, 1).Format(time.DateOnly) || len(d.TomorrowItems) != 0 {
		t.Fatal(d)
	}
	m.do("DELETE", "me/enrollments/"+enrolled.ID, "", 204)
	if d := readNextClassDay(t, m); d.State != "unavailable" || d.Reason != "enrollment_unavailable" || len(d.TodayItems)+len(d.TomorrowItems)+len(d.Items) != 0 {
		t.Fatal(d)
	}
	history := decode[catalog.ScheduleResponse](t, m.do("GET", "me/schedule?school=east", "", 200))
	if len(history.Items) != 1 || history.Items[0].Enrollment.Source != "synced" || len(history.Items[0].Meetings) != 2 {
		t.Fatal(history)
	}
}
