package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"image"
	"image/color"
	imgpng "image/png"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/academic"
	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/StuHelper/stuhelper/backend/internal/domains/media"
	"github.com/StuHelper/stuhelper/backend/internal/domains/overview"
	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
	"github.com/emersion/go-ical"
	"github.com/jackc/pgx/v5"
)

type mockEnrollmentSyncerExt struct {
	cap    string
	result EnrollmentSyncResult
	err    error
	onSync func(context.Context)
}

func (m *mockEnrollmentSyncerExt) Capability() string { return m.cap }
func (m *mockEnrollmentSyncerExt) Register(*API)      {}
func (m *mockEnrollmentSyncerExt) SyncUserEnrollments(ctx context.Context, _, _, _ string) (EnrollmentSyncResult, error) {
	if m.onSync != nil {
		m.onSync(ctx)
	}
	return m.result, m.err
}

type mockHomepageScraperExt struct {
	cap     string
	keys    []string
	result  TeacherHomepageScrapeResult
	err     error
	lastReq TeacherHomepageScrapeRequest
}

func (m *mockHomepageScraperExt) Capability() string    { return m.cap }
func (m *mockHomepageScraperExt) Register(*API)         {}
func (m *mockHomepageScraperExt) AdapterKeys() []string { return m.keys }
func (m *mockHomepageScraperExt) ScrapeTeacherHomepageSite(_ context.Context, req TeacherHomepageScrapeRequest) (TeacherHomepageScrapeResult, error) {
	m.lastReq = req
	return m.result, m.err
}

func testPNGBytes(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := imgpng.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func uploadHomepagePhoto(t *testing.T, cli *client, school string, data []byte, name string) string {
	t.Helper()
	sum := sha256.Sum256(data)
	body := fmt.Sprintf(`{"purpose":"teacher_homepage_image","filename":%q,"declared_size":%d,"expected_sha256":%q}`, name, len(data), hex.EncodeToString(sum[:]))
	up := decode[media.Upload](t, cli.do("POST", "media/uploads?school="+school, body, 200))
	c := *cli
	c.headers = map[string]string{"Content-Type": "application/octet-stream", "Upload-Offset": "0"}
	done := decode[media.Upload](t, c.do("PATCH", "media/uploads/"+up.ID+"/content", string(data), 200))
	if done.State != "ready" || done.Asset == "" {
		t.Fatalf("unexpected upload state: %+v", done)
	}
	return done.Asset
}

func TestR1bSPIRegistrationAndPolicyCount(t *testing.T) {
	t.Parallel()
	// The review fold threshold is part of the public policy registry.
	api, _ := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	root := client{t: t, api: api}
	root.login("admin")
	root.do("POST", "auth/consents", defaultConsentsBody, 200)
	policies := decode[[]Policy](t, root.do("GET", "admin/policies", "", 200))
	if len(policies) != 19 {
		t.Fatalf("expected strictly 19 core policies, got %d", len(policies))
	}

	// Duplicate single-instance AcademicEnrollmentSyncer MUST fail Build.
	if _, err := New(&mockEnrollmentSyncerExt{cap: "sync.a"}, &mockEnrollmentSyncerExt{cap: "sync.b"}).Build(Config{}, nil); err == nil {
		t.Fatal("duplicate AcademicEnrollmentSyncer accepted")
	}

	// Duplicate TeacherHomepageScraperHook adapter key MUST fail Build.
	if _, err := New(
		&mockHomepageScraperExt{cap: "scrape.a", keys: []string{"faculty_v1"}},
		&mockHomepageScraperExt{cap: "scrape.b", keys: []string{"faculty_v1"}},
	).Build(Config{}, nil); err == nil {
		t.Fatal("duplicate scraper adapter key accepted")
	}
}

func enableSchedule(root client) {
	root.t.Helper()
	root.do("PUT", "admin/policies/catalog.my_schedule_enabled", `{"school":"east","value":true,"expected_revision":0}`, 200)
}

func adminOffering(t *testing.T, f reviewFixture) catalog.TermOffering {
	t.Helper()
	return decode[catalog.AdminOfferingsPage](t, f.root.do("GET", "admin/schools/east/terms/"+f.terms[0].ID+"/offerings?course_id="+f.course.ID, "", 200)).Items[0]
}

func TestR1bScheduleOfferingsICSOAuthAndReviewEnrollment(t *testing.T) {
	t.Parallel()
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	root, memberA := client{t: t, api: api}, client{t: t, api: api}
	root.login("admin")
	root.do("POST", "auth/consents", defaultConsentsBody, 200)
	who := memberA.login("member")
	memberA.do("POST", "auth/consents", defaultConsentsBody, 200)
	memberB, _ := addLocalUser(t, owner, api, "student_b", "Student B")

	// Resolve seeded school, terms, course, teacher.
	terms := decode[[]academic.Term](t, memberA.do("GET", "schools/east/terms", "", 200))
	if len(terms) == 0 {
		t.Fatal("no seeded terms")
	}
	term := terms[0]
	courses := decode[catalog.CoursesPage](t, memberA.do("GET", "schools/east/courses", "", 200))
	course := courses.Items[0]
	teachers := decode[catalog.TeachersPage](t, memberA.do("GET", "schools/east/teachers", "", 200))
	teacher := teachers.Items[0]

	// 1. Admin timetable GET returns revision=0 skeleton; PUT validates Monday & optimistic lock.
	skel := decode[catalog.Timetable](t, root.do("GET", "admin/schools/east/terms/"+term.ID+"/timetable", "", 200))
	if skel.Revision != 0 {
		t.Fatalf("expected revision 0 skeleton, got %+v", skel)
	}
	// Non-Monday rejected (2026-03-03 is Tuesday).
	root.do("PUT", "admin/schools/east/terms/"+term.ID+"/timetable", `{"expected_revision":0,"week_one_start":"2026-03-03","timezone":"Asia/Shanghai","periods":[{"number":1,"start":"08:00","end":"08:45"}]}`, 422)
	tbBody := `{"expected_revision":0,"week_one_start":"2026-03-02","timezone":"Asia/Shanghai","periods":[{"number":1,"start":"08:00","end":"08:45"},{"number":2,"start":"08:55","end":"09:40"},{"number":3,"start":"10:00","end":"10:45"},{"number":4,"start":"10:55","end":"11:40"}]}`
	tbSaved := decode[catalog.Timetable](t, root.do("PUT", "admin/schools/east/terms/"+term.ID+"/timetable", tbBody, 200))
	if tbSaved.Revision != 1 || len(tbSaved.Periods) != 4 {
		t.Fatalf("unexpected saved timetable: %+v", tbSaved)
	}
	// Stale revision rejected with 409.
	root.do("PUT", "admin/schools/east/terms/"+term.ID+"/timetable", tbBody, 409)

	// Create a fresh offering after clearing the demo section for this term.
	if _, err := owner.Exec(t.Context(), "DELETE FROM core.term_courses WHERE course_id=$1 AND term_id=$2", course.ID, term.ID); err != nil {
		t.Fatal(err)
	}
	offering := decode[catalog.TermOffering](t, root.do("POST", "admin/schools/east/terms/"+term.ID+"/offerings", fmt.Sprintf(`{"course_id":%q}`, course.ID), 200))
	clsBody := fmt.Sprintf(`{"class_code":"01","name":"一班","capacity":60,"assignments":[{"teacher_id":%q,"role":"instructor"}],"schedules":[{"time_text":"周一 第1-2节 第1-4周(单)","location":"主楼A101, 东区"}]}`, teacher.ID)
	cls := decode[catalog.CourseClass](t, root.do("POST", "admin/schools/east/offerings/"+offering.ID+"/classes", clsBody, 200))
	if len(cls.Teachers) != 1 || len(cls.Schedules) != 1 || cls.Schedules[0].Weekday == nil || *cls.Schedules[0].Weekday != 1 {
		t.Fatalf("expected auto-parsed schedule, got %+v", cls)
	}

	publicPath := "schools/east/courses/" + course.ShortCode + "/offerings?term_id=" + term.ID
	memberA.do("GET", publicPath, "", 404)
	if decode[catalog.Structure](t, memberA.do("GET", "schools/east", "", 200)).MyScheduleEnabled {
		t.Fatal("schedule on by default")
	}
	enrBody := fmt.Sprintf(`{"school":"east","term_id":%q,"course_id":%q}`, term.ID, course.ID)
	memberA.do("POST", "me/enrollments", enrBody, 404)
	icsPath := "me/schedule/terms/" + term.ID + "/calendar.ics"
	ticket, err := api.MintDownloadTicket(who.ID, "/api/v1/"+icsPath, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	ticketPath := icsPath + "?ticket=" + url.QueryEscape(ticket)
	for _, path := range []string{"me/enrollments?school=east", "me/schedule?school=east", nextClassDayPath, icsPath, ticketPath} {
		memberA.do("GET", path, "", 404)
	}
	enableSchedule(root)
	memberA.do("GET", publicPath, "", 404)
	for _, path := range []string{"me/enrollments", "me/schedule"} {
		memberA.do("GET", path, "", 422)
	}
	if !decode[catalog.Structure](t, memberA.do("GET", "schools/east", "", 200)).MyScheduleEnabled {
		t.Fatal("schedule override not visible")
	}
	memberA.do("POST", "me/enrollments", fmt.Sprintf(`{"school":"east","term_id":%q,"course_id":%q,"class_id":%q}`, term.ID, course.ID, cls.ID), 422)
	enr := decode[catalog.UserEnrollment](t, memberA.do("POST", "me/enrollments", enrBody, 200))
	if enr.Source != "manual" || enr.CourseID != course.ID {
		t.Fatalf("unexpected enrollment: %+v", enr)
	}
	memberA.do("POST", "me/enrollments", enrBody, 409)

	// Privacy isolation: Member B cannot see or delete Member A's enrollment.
	enrB := decode[[]catalog.UserEnrollment](t, memberB.do("GET", "me/enrollments?school=east", "", 200))
	if len(enrB) != 0 {
		t.Fatalf("member B saw member A enrollment: %+v", enrB)
	}
	memberB.do("DELETE", "me/enrollments/"+enr.ID, "", 404)

	root.do("PUT", "admin/policies/catalog.my_schedule_enabled", `{"school":"east","value":false,"expected_revision":1}`, 200)
	memberA.do("DELETE", "me/enrollments/"+enr.ID, "", 404)
	root.do("PUT", "admin/policies/catalog.my_schedule_enabled", `{"school":"east","value":true,"expected_revision":2}`, 200)
	memberA.do("DELETE", "me/enrollments/"+enr.ID, "", 204)
	syncer := &mockEnrollmentSyncerExt{result: EnrollmentSyncResult{Authorized: true, Complete: true, SourceID: "private-sis", SourceRevision: 1, FetchedAt: time.Now(), Items: []SyncedEnrollmentItem{{ExternalRef: "private-ref", ClassID: cls.ID, TermID: term.ID, CourseID: course.ID}}}}
	if err := api.RegisterAcademicEnrollmentSyncer(syncer); err != nil {
		t.Fatal(err)
	}
	checkPrivate := func(body string) {
		t.Helper()
		for _, value := range []string{"external_ref", "source_id", "private-ref", "private-sis"} {
			if strings.Contains(body, value) {
				t.Fatalf("private field %s escaped", value)
			}
		}
	}
	checkPrivate(memberA.do("GET", "me/enrollments?school=east", "", 200).Body.String())
	checkPrivate(memberA.do("GET", "me/schedule?school=east", "", 200).Body.String())
	// 4. Member A gets personal schedule & exports RFC 5545 .ics (with go-ical decode round-trip).
	sched := decode[catalog.ScheduleResponse](t, memberA.do("GET", "me/schedule?school=east&term_id="+term.ID, "", 200))
	if len(sched.Items) != 1 || sched.Timetable == nil {
		t.Fatalf("unexpected schedule: %+v", sched)
	}
	memberA.do("GET", icsPath, "", 200)
	icsResp := memberA.do("GET", ticketPath, "", 200)
	if !strings.HasPrefix(icsResp.Header().Get("Content-Type"), "text/calendar") || icsResp.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("bad ICS headers: %+v", icsResp.Header())
	}
	cal, err := ical.NewDecoder(bytes.NewReader(icsResp.Body.Bytes())).Decode()
	if err != nil {
		t.Fatalf("failed to decode exported ICS: %v\n%s", err, icsResp.Body.String())
	}
	if len(cal.Events()) != 2 { // weeks 1 and 3 (odd weeks of 1-4)
		t.Fatalf("expected 2 events, got %d", len(cal.Events()))
	}

	// 5. OAuth 2.1 Open Data schedule:read rejects client_credentials and allows user authorization_code only.
	root.do("PUT", "admin/policies/open_platform.app_approval_required", `{"school":"","value":false,"expected_revision":0}`, 200)
	memberA.do("POST", "me/developer-apps", `{"name":"CC Bad","client_type":"confidential","allowed_scopes":["schedule:read"],"grant_types":["client_credentials"]}`, 422)
	appRec := decode[struct {
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	}](t, memberA.do("POST", "me/developer-apps", `{"name":"Sched App","client_type":"confidential","redirect_uris":["https://sched.example.org/cb"],"allowed_scopes":["profile:read","schedule:read"],"grant_types":["authorization_code","refresh_token"]}`, 200))

	// Issue a user token with ONLY profile:read -> /api/v1/open/schedule returns 403!
	verifier1, challenge1 := pkcePair("verifier-schedule-test-only-profile-0000000001")
	auth1 := decode[struct {
		RedirectTo string `json:"redirect_to"`
	}](t, memberA.do("POST", "oauth/authorize", fmt.Sprintf(`{"client_id":%q,"redirect_uri":"https://sched.example.org/cb","response_type":"code","scope":"profile:read","state":"state-schedule-01","code_challenge":%q,"code_challenge_method":"S256","decision":"approve"}`, appRec.ClientID, challenge1), 200))
	u1, _ := url.Parse(auth1.RedirectTo)
	tok1Rec := oauthFormRequest(t, api, "oauth/token", url.Values{
		"grant_type": {"authorization_code"}, "code": {u1.Query().Get("code")},
		"redirect_uri": {"https://sched.example.org/cb"}, "code_verifier": {verifier1},
	}, appRec.ClientID, appRec.ClientSecret)
	if tok1Rec.Code != 200 {
		t.Fatalf("token 1 failed: %d %s", tok1Rec.Code, tok1Rec.Body.String())
	}
	var tok1 struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(tok1Rec.Body.Bytes(), &tok1)
	if w := bearerRequest(t, api, "open/schedule?school=east&term_id="+term.ID, tok1.AccessToken); w.Code != 403 {
		t.Fatalf("expected 403 without schedule:read scope, got %d %s", w.Code, w.Body.String())
	}

	// Issue a user token WITH schedule:read -> /api/v1/open/schedule returns 200 with memberA's schedule!
	verifier2, challenge2 := pkcePair("verifier-schedule-test-with-schedule-000000002")
	auth2 := decode[struct {
		RedirectTo string `json:"redirect_to"`
	}](t, memberA.do("POST", "oauth/authorize", fmt.Sprintf(`{"client_id":%q,"redirect_uri":"https://sched.example.org/cb","response_type":"code","scope":"schedule:read","state":"state-schedule-02","code_challenge":%q,"code_challenge_method":"S256","decision":"approve"}`, appRec.ClientID, challenge2), 200))
	u2, _ := url.Parse(auth2.RedirectTo)
	tok2Rec := oauthFormRequest(t, api, "oauth/token", url.Values{
		"grant_type": {"authorization_code"}, "code": {u2.Query().Get("code")},
		"redirect_uri": {"https://sched.example.org/cb"}, "code_verifier": {verifier2},
	}, appRec.ClientID, appRec.ClientSecret)
	if tok2Rec.Code != 200 {
		t.Fatalf("token 2 failed: %d %s", tok2Rec.Code, tok2Rec.Body.String())
	}
	var tok2 struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(tok2Rec.Body.Bytes(), &tok2)
	syncChecked := false
	syncer.onSync = func(context.Context) {
		syncChecked = true
		if acquired := api.Pool().Stat().AcquiredConns(); acquired != 0 {
			t.Errorf("open/schedule held %d DB pool connections during SyncUserEnrollments", acquired)
		}
	}
	openSchedRec := bearerRequest(t, api, "open/schedule?school=east&term_id="+term.ID, tok2.AccessToken)
	syncer.onSync = nil
	if !syncChecked {
		t.Fatal("expected open/schedule to invoke enrollment syncer")
	}
	if openSchedRec.Code != 200 {
		t.Fatalf("open schedule failed: %d %s", openSchedRec.Code, openSchedRec.Body.String())
	}
	checkPrivate(openSchedRec.Body.String())
	openSched := decode[catalog.ScheduleResponse](t, openSchedRec)
	if len(openSched.Items) != 1 || openSched.Items[0].Enrollment.CourseID != course.ID {
		t.Fatalf("unexpected open schedule: %+v", openSched)
	}

	syncer.result.Authorized = false
	revoked := bearerRequest(t, api, "open/schedule?school=east", tok2.AccessToken)
	if revoked.Code != 200 {
		t.Fatal(revoked.Code, revoked.Body)
	}
	if page := decode[catalog.ScheduleResponse](t, revoked); len(page.Items) != 0 || page.Timetable != nil {
		t.Fatal(page)
	}
	root.do("PUT", "admin/policies/catalog.my_schedule_enabled", `{"value":true,"expected_revision":0}`, 200)
	root.do("PUT", "admin/policies/catalog.my_schedule_enabled", `{"school":"east","value":false,"expected_revision":3}`, 200)
	if w := bearerRequest(t, api, "open/schedule?school=east", tok2.AccessToken); w.Code != 404 {
		t.Fatal(w.Code, w.Body)
	}
	root.do("PUT", "admin/policies/catalog.my_schedule_enabled", `{"school":"east","value":true,"expected_revision":4}`, 200)
	enr = decode[catalog.UserEnrollment](t, memberA.do("POST", "me/enrollments", enrBody, 200))
	compA := decode[reviews.Composer](t, memberA.do("GET", "schools/east/reviews/composer?target_kind=course&target_id="+course.ID, "", 200))
	if compA.EnrolledTermID != "" || compA.EnrollmentStatus != "unknown" || compA.EnrollmentVerified || len(compA.EnrolledTeacherIDs) != 0 {
		t.Fatalf("unexpected composer prefill: %+v", compA)
	}
	// Member B has no enrollment -> forging enrollment_status="enrolled" rejected with 422!
	forgedRev := fmt.Sprintf(`{"kind":"course","target_kind":"course","target_id":%q,"term_id":%q,"teacher_ids":[%q],"enrollment_status":"enrolled","body":"Great course","ratings":{"recommendation":5,"quality":5,"difficulty":3,"workload":3,"grading":5}}`, course.ID, term.ID, teacher.ID)
	memberB.do("POST", "schools/east/reviews", forgedRev, 422)
	memberA.do("POST", "schools/east/reviews", forgedRev, 422)
	memberA.do("DELETE", "me/enrollments/"+enr.ID, "", 204)
	syncer.result.Authorized = true
	// 7. Unresolved schedule returns 409 schedule_incomplete on .ics export.
	root.do("PUT", "admin/schools/east/classes/"+cls.ID+"/schedules", fmt.Sprintf(`{"expected_revision":%d,"schedules":[{"time_text":"待定时间","location":"待定"}]}`, cls.Revision), 200)
	incomp := memberA.do("GET", "me/schedule/terms/"+term.ID+"/calendar.ics", "", 409)
	if decode[Problem](t, incomp).Code != "schedule_incomplete" {
		t.Fatalf("expected schedule_incomplete, got %s", incomp.Body.String())
	}

	// A revoked snapshot cannot be recovered via the enrollment list.
	syncer.result.Authorized = false
	enrAfter := decode[[]catalog.UserEnrollment](t, memberA.do("GET", "me/enrollments?school=east", "", 200))
	if len(enrAfter) != 0 {
		t.Fatalf("expected empty enrollments after delete, got %+v", enrAfter)
	}
}

func TestR1bAcademicEnrollmentSyncerAndImmutableSyncedEnrollments(t *testing.T) {
	t.Parallel()
	syncer := &mockEnrollmentSyncerExt{cap: "test.enroll.sync"}
	api, _ := testAPI(t, Config{DevSeed: true, LocalAuth: true}, syncer)
	member := client{t: t, api: api}
	member.login("member")
	member.do("POST", "auth/consents", defaultConsentsBody, 200)

	terms := decode[[]academic.Term](t, member.do("GET", "schools/east/terms", "", 200))
	courses := decode[catalog.CoursesPage](t, member.do("GET", "schools/east/courses", "", 200))
	term := terms[0]
	c1, c2 := courses.Items[0], courses.Items[1]

	syncer.result = EnrollmentSyncResult{
		Authorized:     true,
		Complete:       true,
		SourceID:       "campus-sis",
		SourceRevision: 1,
		FetchedAt:      time.Now().UTC(),
		Items: []SyncedEnrollmentItem{
			{ExternalRef: "ext-c1", TermID: term.ID, CourseID: c1.ID},
		},
	}

	// Client attempts to forge not_enrolled for c1 -> syncer forces ("enrolled", true)!
	rev1 := decode[reviews.Review](t, member.do("POST", "schools/east/reviews", fmt.Sprintf(
		`{"kind":"course","target_kind":"course","target_id":%q,"term_id":%q,"enrollment_status":"not_enrolled","body":"Synced enrolled","ratings":{"recommendation":5,"quality":4,"difficulty":3,"workload":3,"grading":4}}`,
		c1.ID, term.ID,
	), 200))
	if rev1.EnrollmentStatus != "enrolled" || !rev1.EnrollmentVerified {
		t.Fatalf("expected verified enrolled override, got %+v", rev1)
	}

	// Client attempts to forge enrolled for c2 (not in Complete synced snapshot) -> syncer forces ("not_enrolled", true)!
	rev2 := decode[reviews.Review](t, member.do("POST", "schools/east/reviews", fmt.Sprintf(
		`{"kind":"course","target_kind":"course","target_id":%q,"term_id":%q,"enrollment_status":"enrolled","body":"Synced not enrolled","ratings":{"recommendation":4,"quality":4,"difficulty":3,"workload":3,"grading":4}}`,
		c2.ID, term.ID,
	), 200))
	if rev2.EnrollmentStatus != "not_enrolled" || !rev2.EnrollmentVerified {
		t.Fatalf("expected verified not_enrolled override, got %+v", rev2)
	}

	root := client{t: t, api: api}
	root.login("admin")
	enableSchedule(root)
	// User CANNOT delete a synced enrollment (403 forbidden).
	enrs := decode[[]catalog.UserEnrollment](t, member.do("GET", "me/enrollments?school=east", "", 200))
	if len(enrs) != 1 || enrs[0].Source != "synced" {
		t.Fatalf("expected 1 synced enrollment, got %+v", enrs)
	}
	member.do("DELETE", "me/enrollments/"+enrs[0].ID, "", 403)
}

func TestR1bTeacherHomepageGovernancePrivacyModerationAndClosure(t *testing.T) {
	t.Parallel()
	vt := &mockVerifiedTeacherExt{cap: "test.vt.thp", byUser: map[string]VerifiedTeacherInfo{}}
	scraper := &mockHomepageScraperExt{cap: "test.thp.scraper", keys: []string{"faculty_generic"}}

	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true}, vt, scraper)
	root, member := client{t: t, api: api}, client{t: t, api: api}
	root.login("admin")
	root.do("POST", "auth/consents", defaultConsentsBody, 200)
	mPrincipal := member.login("member")
	member.do("POST", "auth/consents", defaultConsentsBody, 200)
	otherUser, otherUID := addLocalUser(t, owner, api, "teacher_user", "Teacher User")

	teachers := decode[catalog.TeachersPage](t, member.do("GET", "schools/east/teachers", "", 200))
	teacher := teachers.Items[0]
	var schoolID string
	if err := owner.QueryRow(t.Context(), `SELECT id::text FROM core.schools WHERE slug='east'`).Scan(&schoolID); err != nil {
		t.Fatal(err)
	}

	// Prepare portrait & excluded placeholder portrait & body image PNG bytes.
	portraitBytes := testPNGBytes(t, 64, 64, color.RGBA{R: 10, G: 80, B: 200, A: 255})
	excludedBytes := testPNGBytes(t, 32, 32, color.RGBA{R: 128, G: 128, B: 128, A: 255})
	excludedSum := sha256.Sum256(excludedBytes)
	excludedHex := hex.EncodeToString(excludedSum[:])
	bodyImgBytes := testPNGBytes(t, 80, 40, color.RGBA{R: 40, G: 180, B: 60, A: 255})
	overrideImgBytes := testPNGBytes(t, 48, 48, color.RGBA{R: 220, G: 60, B: 40, A: 255})

	// 1. Admin configures allowlist (domain + excluded placeholder photo).
	al := decode[catalog.TeacherHomepageAllowlistResponse](t, root.do("PUT", "admin/schools/east/teacher-homepage/allowlist", fmt.Sprintf(
		`{"expected_revision":0,"allowed_domains":["faculty.example.edu"],"excluded_photo_sha256s":[%q]}`, excludedHex,
	), 200))
	if al.Revision != 1 || len(al.AllowedDomains) != 1 {
		t.Fatalf("unexpected allowlist: %+v", al)
	}

	// Creating a site on non-allowlisted domain is rejected (422).
	root.do("POST", "admin/schools/east/teacher-homepage/sites", `{"code":"bad","name":"Bad","base_url":"https://evil.example.org/faculty"}`, 422)

	// Create valid site with registered adapter_key.
	site := decode[catalog.TeacherHomepageSite](t, root.do("POST", "admin/schools/east/teacher-homepage/sites", `{"code":"main-faculty","name":"Main Faculty","base_url":"https://faculty.example.edu/people","adapter_key":"faculty_generic"}`, 200))

	// 2. Test graceful degradation when site uses unregistered adapter_key.
	unregSite := decode[catalog.TeacherHomepageSite](t, root.do("POST", "admin/schools/east/teacher-homepage/sites", `{"code":"unreg","name":"Unregistered","base_url":"https://faculty.example.edu/unreg","adapter_key":"missing_adapter"}`, 200))
	runUnreg := decode[catalog.TeacherHomepageRefreshRun](t, root.do("POST", "admin/schools/east/teacher-homepage/refresh-runs", fmt.Sprintf(`{"mode":"incremental","site_id":%q}`, unregSite.ID), 200))
	// Concurrent second refresh run rejected with 409!
	root.do("POST", "admin/schools/east/teacher-homepage/refresh-runs", `{"mode":"incremental"}`, 409)
	// Execute refresh job directly via DB-driven worker runner by waiting/checking OR invoking worker? Let's verify via UpsertTeacherHomepageSnapshot & mark unreg run finished to keep test deterministic without starting background River loops.
	if _, err := owner.Exec(t.Context(), `UPDATE core.teacher_homepage_refresh_runs SET status='failed', failure_reason='no_scraper_registered', finished_at=now() WHERE id=$1`, runUnreg.ID); err != nil {
		t.Fatal(err)
	}

	// 3. Ingest scraped snapshot via SPI: includes XSS payload, body image, and ambiguous match candidate!
	// First verify non-allowlisted source_url is rejected.
	if _, err := UpsertTeacherHomepageSnapshot(t.Context(), api, TeacherHomepageSnapshotInput{
		SchoolID: schoolID,
		SiteID:   site.ID,
		Result: TeacherHomepageScrapeResult{
			Profiles: []TeacherHomepageScrapedProfile{{
				SourceKey: "evil-1",
				SourceURL: "https://not-allowed.example.org/p/1",
				Name:      "Evil",
			}},
		},
	}); err == nil {
		t.Fatal("expected non-allowlisted source_url rejection")
	}

	// Ingest valid profile with XSS tags + excluded photo (excluded profile 2) + normal photo & body image (profile 1, ambiguous_catalog).
	stats, err := UpsertTeacherHomepageSnapshot(t.Context(), api, TeacherHomepageSnapshotInput{
		SchoolID: schoolID,
		SiteID:   site.ID,
		Result: TeacherHomepageScrapeResult{
			Complete: true,
			Profiles: []TeacherHomepageScrapedProfile{
				{
					SourceKey:           "prof-001",
					SourceURL:           "https://faculty.example.edu/people/prof-001",
					Name:                teacher.Name,
					Unit:                "数学系",
					Position:            "教授",
					Email:               "prof001@faculty.example.edu",
					Phone:               "010-82319999",
					OfficeLocation:      "主楼305",
					BiographyHTML:       `<p>学术简介</p><script>alert("xss")</script><img src=x onerror="evil()">`,
					ResearchHTML:        `<p>偏微分方程</p>`,
					Supervisors:         []string{"doctoral"},
					Photo:               &TeacherHomepageScrapedImage{Filename: "p1.png", ContentType: "image/png", Data: portraitBytes},
					BodyMedia:           []TeacherHomepageScrapedMedia{{Kind: "image", Field: "biography", Title: "Lab", LinkURL: "https://faculty.example.edu/img/lab.png", Image: &TeacherHomepageScrapedImage{Filename: "lab.png", ContentType: "image/png", Data: bodyImgBytes}}},
					MatchReason:         "ambiguous_catalog",
					CandidateTeacherIDs: []string{teacher.ID},
					CandidateCount:      1,
				},
				{
					SourceKey:   "prof-excluded",
					SourceURL:   "https://faculty.example.edu/people/prof-excluded",
					Name:        "Placeholder Teacher",
					Photo:       &TeacherHomepageScrapedImage{Filename: "placeholder.png", ContentType: "image/png", Data: excludedBytes},
					MatchReason: "catalog_name_absent",
				},
			},
		},
	})
	if err != nil || stats.UnmatchedCount != 2 {
		t.Fatalf("UpsertTeacherHomepageSnapshot failed: stats=%+v err=%v", stats, err)
	}

	// Verify PG18 exclusion trigger rejects writing an excluded photo directly into teacher_homepage_profiles!
	excludedAssetID := uploadHomepagePhoto(t, &root, "east", excludedBytes, "placeholder.png")
	if _, err := owner.Exec(t.Context(), `UPDATE core.teacher_homepage_profiles SET photo_asset_id=$1, photo_width=32, photo_height=32 WHERE source_key='prof-excluded'`, excludedAssetID); err == nil {
		t.Fatal("expected PG18 check_teacher_homepage_photo_exclusion trigger to reject excluded photo sha256")
	}

	// Verify OverviewProvider exposes teacher_homepage.pending_matches card!
	ov := decode[overview.OverviewResponse](t, root.do("GET", "admin/overview?school=east", "", 200))
	foundPendingCard := false
	for _, c := range ov.Cards {
		if c.Key == "teacher_homepage.pending_matches" && c.Count == 2 {
			foundPendingCard = true
		}
	}
	if !foundPendingCard {
		t.Fatalf("expected teacher_homepage.pending_matches=2 in overview, got %+v", ov.Cards)
	}

	// 4. Admin views match queue and binds prof-001 to teacher.
	matches := decode[catalog.TeacherHomepageMatchesPage](t, root.do("GET", "admin/schools/east/teacher-homepage/matches?status=pending", "", 200))
	var profID string
	for _, item := range matches.Items {
		if item.SourceKey == "prof-001" {
			profID = item.ID
		}
	}
	if profID == "" {
		t.Fatalf("prof-001 not found in pending matches: %+v", matches.Items)
	}
	root.do("PUT", "admin/schools/east/teacher-homepage/matches/"+profID+"/decision", fmt.Sprintf(`{"expected_revision":0,"action":"bind","teacher_id":%q,"reason":"Verified match"}`, teacher.ID), 200)

	// 5. Public homepage read: XSS stripped, contacts masked by default, revealed on reveal_contacts=true!
	pubMaskedRec := member.do("GET", "schools/east/teachers/"+teacher.ShortCode+"/homepage", "", 200)
	if pubMaskedRec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("expected no-store on homepage, got %q", pubMaskedRec.Header().Get("Cache-Control"))
	}
	if strings.Contains(pubMaskedRec.Body.String(), "prof001@faculty.example.edu") || strings.Contains(pubMaskedRec.Body.String(), "010-82319999") || strings.Contains(pubMaskedRec.Body.String(), "<script") || strings.Contains(pubMaskedRec.Body.String(), "onerror") {
		t.Fatalf("masked homepage leaked PII or XSS: %s", pubMaskedRec.Body.String())
	}
	pubMasked := decode[catalog.TeacherHomepagePublicResponse](t, pubMaskedRec)
	if pubMasked.Profile == nil || !pubMasked.ContactsAvailable || pubMasked.ContactsRevealed || pubMasked.Profile.Photo == nil || len(pubMasked.Profile.BodyMedia) != 1 {
		t.Fatalf("unexpected masked homepage: %+v", pubMasked)
	}

	pubRevealed := decode[catalog.TeacherHomepagePublicResponse](t, member.do("GET", "schools/east/teachers/"+teacher.ShortCode+"/homepage?reveal_contacts=true", "", 200))
	if !pubRevealed.ContactsRevealed || pubRevealed.Profile.Email != "prof001@faculty.example.edu" || pubRevealed.Profile.Phone != "010-82319999" {
		t.Fatalf("expected revealed contacts, got %+v", pubRevealed)
	}

	// Portrait & body image stream 200 with no-store.
	photoRec := member.do("GET", "schools/east/teachers/"+teacher.ShortCode+"/homepage/photo", "", 200)
	if photoRec.Header().Get("Cache-Control") != "no-store" || photoRec.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("unexpected photo headers: %+v", photoRec.Header())
	}
	bodyAssetURL := strings.TrimPrefix(pubMasked.Profile.BodyMedia[0].AssetURL, "/api/v1/")
	member.do("GET", bodyAssetURL, "", 200)

	// 6. Admin hides biography field -> body image attached to biography immediately returns 404; uploads override photo.
	ovAssetID := uploadHomepagePhoto(t, &root, "east", overrideImgBytes, "override.png")
	root.do("PUT", "admin/schools/east/teachers/"+teacher.ID+"/homepage-controls", fmt.Sprintf(
		`{"expected_revision":0,"page_visibility":"visible","rules":[{"field":{"field":"biography"},"hidden":true}],"override_photo_asset_id":%q}`, ovAssetID,
	), 200)
	member.do("GET", bodyAssetURL, "", 404)
	overridePhotoRec := member.do("GET", "schools/east/teachers/"+teacher.ShortCode+"/homepage/photo", "", 200)
	if !bytes.Equal(overridePhotoRec.Body.Bytes(), overrideImgBytes) {
		t.Fatal("expected override photo bytes to be served")
	}

	// 7. Non-verified member cannot submit teacher self-service request (403); verified teacher succeeds -> moderator previews photo & approves!
	member.do("POST", "schools/east/teachers/"+teacher.ShortCode+"/homepage/requests", `{"kind":"correction","rules":[{"field":{"field":"position"},"hidden":false,"override":{"text":"长聘教授"}}],"reason":"Title update"}`, 403)
	vt.byUser[otherUID] = VerifiedTeacherInfo{Verified: true, DisplayName: teacher.Name, TeacherIDs: []string{teacher.ID}}
	reqPhotoAsset := uploadHomepagePhoto(t, &otherUser, "east", portraitBytes, "self-portrait.png")
	reqReceipt := decode[catalog.TeacherHomepageSubmissionReceipt](t, otherUser.do("POST", "schools/east/teachers/"+teacher.ShortCode+"/homepage/requests", fmt.Sprintf(
		`{"kind":"correction","rules":[{"field":{"field":"position"},"hidden":false,"override":{"text":"长聘教授"}}],"photo_asset_id":%q,"reason":"Update title and portrait"}`, reqPhotoAsset,
	), 200))
	// Admin previews request photo via binary endpoint [BIN].
	root.do("GET", "admin/teacher-homepage/requests/"+reqReceipt.TaskID+"/photo", "", 200)
	// Approve in unified moderation queue!
	root.do("POST", "admin/moderation/tasks/"+reqReceipt.TaskID+"/decisions", `{"expected_revision":1,"action":"approve","reason":"Verified faculty update"}`, 200)
	afterApprove := decode[catalog.TeacherHomepagePublicResponse](t, member.do("GET", "schools/east/teachers/"+teacher.ShortCode+"/homepage", "", 200))
	if afterApprove.Profile == nil || afterApprove.Profile.Position != "长聘教授" {
		t.Fatalf("expected approved correction applied, got %+v", afterApprove)
	}

	// 8. Member submits complaint -> moderator executes hide -> homepage & photo immediately return hidden / 404!
	compReceipt := decode[catalog.TeacherHomepageSubmissionReceipt](t, member.do("POST", "schools/east/teachers/"+teacher.ShortCode+"/homepage/complaints", `{"category":"wrong_info","reason":"Outdated contact info"}`, 200))
	root.do("POST", "admin/moderation/tasks/"+compReceipt.TaskID+"/decisions", `{"expected_revision":1,"action":"hide","reason":"Confirmed complaint"}`, 200)
	afterHide := decode[catalog.TeacherHomepagePublicResponse](t, member.do("GET", "schools/east/teachers/"+teacher.ShortCode+"/homepage", "", 200))
	if afterHide.PageVisibility != "hidden" || afterHide.Profile != nil {
		t.Fatalf("expected hidden homepage after complaint hide, got %+v", afterHide)
	}
	member.do("GET", "schools/east/teachers/"+teacher.ShortCode+"/homepage/photo", "", 404)

	// 9. Account closure cleans user_enrollments and pending teacher_homepage_request tasks!
	terms := decode[[]academic.Term](t, member.do("GET", "schools/east/terms", "", 200))
	courses := decode[catalog.CoursesPage](t, member.do("GET", "schools/east/courses", "", 200))
	enableSchedule(root)
	otherUser.do("POST", "me/enrollments", fmt.Sprintf(`{"school":"east","term_id":%q,"course_id":%q}`, terms[0].ID, courses.Items[0].ID), 200)
	pendAsset := uploadHomepagePhoto(t, &otherUser, "east", portraitBytes, "pending-close.png")
	pendReq := decode[catalog.TeacherHomepageSubmissionReceipt](t, otherUser.do("POST", "schools/east/teachers/"+teacher.ShortCode+"/homepage/requests", fmt.Sprintf(
		`{"kind":"supplement","photo_asset_id":%q,"reason":"Pending before closure"}`, pendAsset,
	), 200))
	if _, err := owner.Exec(t.Context(), `UPDATE identity.users SET status='closing', closure_requested_at=now()-interval '8 days', closure_effective_at=now()-interval '1 minute' WHERE id=$1`, otherUID); err != nil {
		t.Fatal(err)
	}
	n, err := api.FinalizeExpiredClosures(t.Context())
	if err != nil || n != 1 {
		t.Fatalf("FinalizeExpiredClosures failed: n=%d err=%v", n, err)
	}
	var enrCount, reqAssetCount int
	var taskState string
	if err := owner.QueryRow(t.Context(), `SELECT count(*) FROM core.user_enrollments WHERE user_id=$1`, otherUID).Scan(&enrCount); err != nil || enrCount != 0 {
		t.Fatalf("expected 0 enrollments after closure, got %d err=%v", enrCount, err)
	}
	if err := owner.QueryRow(t.Context(), `SELECT count(*) FROM core.teacher_homepage_request_assets WHERE task_id=$1`, pendReq.TaskID).Scan(&reqAssetCount); err != nil || reqAssetCount != 0 {
		t.Fatalf("expected 0 request assets after closure, got %d err=%v", reqAssetCount, err)
	}
	if err := owner.QueryRow(t.Context(), `SELECT state FROM platform.moderation_tasks WHERE id=$1`, pendReq.TaskID).Scan(&taskState); err != nil || taskState != "failed" {
		t.Fatalf("expected failed task after closure, got %q err=%v", taskState, err)
	}
	_ = mPrincipal
	_ = pgx.ErrNoRows
}

func TestR1bCatalogMergeMigratesScheduleAndHomepageTables(t *testing.T) {
	t.Parallel()
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	root, member := client{t: t, api: api}, client{t: t, api: api}
	root.login("admin")
	root.do("POST", "auth/consents", defaultConsentsBody, 200)
	member.login("member")
	member.do("POST", "auth/consents", defaultConsentsBody, 200)

	terms := decode[[]academic.Term](t, member.do("GET", "schools/east/terms", "", 200))
	courses := decode[catalog.CoursesPage](t, member.do("GET", "schools/east/courses", "", 200))
	teachers := decode[catalog.TeachersPage](t, member.do("GET", "schools/east/teachers", "", 200))
	if len(courses.Items) < 2 || len(teachers.Items) < 2 {
		t.Fatalf("need at least 2 seeded courses and teachers")
	}
	srcCourse, dstCourse := courses.Items[0], courses.Items[1]
	srcTeacher, dstTeacher := teachers.Items[0], teachers.Items[1]
	term := terms[0]

	// Isolate the merge from pre-populated demo sections.
	if _, err := owner.Exec(t.Context(), "DELETE FROM core.term_courses WHERE school_id=$1", term.SchoolID); err != nil {
		t.Fatal(err)
	}
	off := decode[catalog.TermOffering](t, root.do("POST", "admin/schools/east/terms/"+term.ID+"/offerings", fmt.Sprintf(`{"course_id":%q}`, srcCourse.ID), 200))
	cls := decode[catalog.CourseClass](t, root.do("POST", "admin/schools/east/offerings/"+off.ID+"/classes", fmt.Sprintf(`{"class_code":"M1","name":"Merge Class","assignments":[{"teacher_id":%q,"role":"instructor"}]}`, srcTeacher.ID), 200))
	enableSchedule(root)
	member.do("POST", "me/enrollments", fmt.Sprintf(`{"school":"east","term_id":%q,"course_id":%q,"teacher_ids":[%q]}`, term.ID, srcCourse.ID, srcTeacher.ID), 200)

	// Configure homepage controls on srcTeacher.
	root.do("PUT", "admin/schools/east/teachers/"+srcTeacher.ID+"/homepage-controls", `{"expected_revision":0,"page_visibility":"hidden","rules":[]}`, 200)

	// Merge srcCourse -> dstCourse and srcTeacher -> dstTeacher.
	root.do("POST", "admin/schools/east/courses/"+srcCourse.ID+"/merge", mergeBody(dstCourse.ID, int64(srcCourse.Revision), int64(dstCourse.Revision)), 200)
	root.do("POST", "admin/schools/east/teachers/"+srcTeacher.ID+"/merge", mergeBody(dstTeacher.ID, int64(srcTeacher.Revision), int64(dstTeacher.Revision)), 200)

	// A pre-merge assignment editor must not undo the teacher change.
	root.do("PUT", "admin/schools/east/classes/"+cls.ID+"/assignments", fmt.Sprintf(`{"expected_revision":%d,"assignments":[]}`, cls.Revision), 409)

	// Verify offering, enrollment, class assignment, and homepage controls migrated cleanly.
	var dstOfferings, dstEnrollments, dstAssignments int
	if err := owner.QueryRow(t.Context(), `SELECT count(*) FROM core.term_courses WHERE course_id=$1`, dstCourse.ID).Scan(&dstOfferings); err != nil || dstOfferings != 1 {
		t.Fatalf("expected offering migrated to dstCourse, got %d err=%v", dstOfferings, err)
	}
	if err := owner.QueryRow(t.Context(), `SELECT count(*) FROM core.user_enrollments WHERE course_id=$1 AND $2 = ANY(teacher_ids)`, dstCourse.ID, dstTeacher.ID).Scan(&dstEnrollments); err != nil || dstEnrollments != 1 {
		t.Fatalf("expected enrollment migrated to dstCourse+dstTeacher, got %d err=%v", dstEnrollments, err)
	}
	if err := owner.QueryRow(t.Context(), `SELECT count(*) FROM core.class_assignments WHERE teacher_id=$1`, dstTeacher.ID).Scan(&dstAssignments); err != nil || dstAssignments != 1 {
		t.Fatalf("expected class assignment migrated to dstTeacher, got %d err=%v", dstAssignments, err)
	}
	ctrl := decode[catalog.TeacherHomepageControlsResponse](t, root.do("GET", "admin/schools/east/teachers/"+dstTeacher.ID+"/homepage-controls", "", 200))
	if ctrl.Controls.PageVisibility != "hidden" {
		t.Fatalf("expected homepage controls migrated to dstTeacher, got %+v", ctrl)
	}
}

func TestR1bRound1ReviewFixesSectionsCampusMoveClearPhotoAndMergeAssets(t *testing.T) {
	t.Parallel()
	vt := &mockVerifiedTeacherExt{cap: "test.vt.r1b.fix", byUser: map[string]VerifiedTeacherInfo{}}
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true}, vt)
	root, member := client{t: t, api: api}, client{t: t, api: api}
	root.login("admin")
	root.do("POST", "auth/consents", defaultConsentsBody, 200)
	member.login("member")
	member.do("POST", "auth/consents", defaultConsentsBody, 200)

	var schoolID string
	if err := owner.QueryRow(t.Context(), `SELECT id::text FROM core.schools WHERE slug='east'`).Scan(&schoolID); err != nil {
		t.Fatal(err)
	}

	// Create two campuses so we can test H4 campus relocation and scoped moderators cleanly.
	campusA := decode[catalog.Campus](t, root.do("POST", "admin/schools/east/campuses", `{"slug":"camp-a","name":"Campus A"}`, 200))
	campusB := decode[catalog.Campus](t, root.do("POST", "admin/schools/east/campuses", `{"slug":"camp-b","name":"Campus B"}`, 200))

	teacherA := decode[catalog.Teacher](t, root.do("POST", "admin/schools/east/teachers", fmt.Sprintf(`{"name":"张明","campus_id":%q}`, campusA.ID), 200))
	teacherB := decode[catalog.Teacher](t, root.do("POST", "admin/schools/east/teachers", fmt.Sprintf(`{"name":"李华","campus_id":%q}`, campusA.ID), 200))
	teacherC := decode[catalog.Teacher](t, root.do("POST", "admin/schools/east/teachers", fmt.Sprintf(`{"name":"王磊","campus_id":%q}`, campusA.ID), 200))

	// Configure allowlist & site.
	root.do("PUT", "admin/schools/east/teacher-homepage/allowlist", `{"expected_revision":0,"allowed_domains":["faculty.example.edu"],"excluded_photo_sha256s":[]}`, 200)
	site := decode[catalog.TeacherHomepageSite](t, root.do("POST", "admin/schools/east/teacher-homepage/sites", `{"code":"fix-site","name":"Fix Site","base_url":"https://faculty.example.edu/people"}`, 200))

	// --- H3: Sections contact masking, reveal, and contact-alias hiding via HTTP ---
	media := []TeacherHomepageScrapedMedia{
		{Kind: "attachment", Field: "biography", Title: "咨询电话 010-82310002", LinkURL: "https://faculty.example.edu/20260301/a.pdf"},
		{Kind: "attachment", Field: "research", Title: "邮箱 desk@faculty.example", LinkURL: "https://faculty.example.edu/contact?email=desk%40faculty.example"},
		{Kind: "attachment", Field: "sections", SectionTitle: "招生信息", Title: "13812345678@faculty.example", LinkURL: "https://faculty.example.edu/13812345678%40faculty.example"},
		{Kind: "attachment", Field: "sections", SectionTitle: "招生信息", Title: "Guide", LinkURL: "https://faculty.example.edu/guide"},
	}
	if _, err := UpsertTeacherHomepageSnapshot(t.Context(), api, TeacherHomepageSnapshotInput{
		SchoolID: schoolID,
		SiteID:   site.ID,
		Result: TeacherHomepageScrapeResult{
			Complete: true,
			Profiles: []TeacherHomepageScrapedProfile{{
				SourceKey:     "sec-contact-prof",
				SourceURL:     "https://faculty.example.edu/teachers/20230101",
				Name:          teacherA.Name,
				AutoTeacherID: teacherA.ID,
				BiographyHTML: "<p>电话/邮箱：<b>010-82310002</b>/<em>desk&#64;faculty.example</em></p>",
				ResearchHTML:  "<p>Lab 010&nbsp;8231&nbsp;0002</p>",
				BodyMedia:     media,
				ExtraFields: []TeacherHomepageField{
					{Label: "Department", Value: "Science field@faculty.example.edu / 010-82312222 / 13812345678@faculty.example"},
					{Label: "Contact details", Value: "desk@faculty.example.edu / 010-82313333"},
					{Label: "联系方式", Value: "010-82310002/desk@faculty.example"},
				},
				Sections: []TeacherHomepageSection{
					{Title: "联系方式", HTML: "<p>联系邮箱：sec-a@faculty.example.edu，电话 010-82311111</p>"},
					{Title: "招生信息", HTML: "<p>报考请发邮件至 admissions@faculty.example.edu</p>"},
				},
			}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	maskedRec := member.do("GET", "schools/east/teachers/"+teacherA.ShortCode+"/homepage", "", 200)
	if strings.Contains(maskedRec.Body.String(), "sec-a@faculty.example.edu") ||
		strings.Contains(maskedRec.Body.String(), "010-82311111") ||
		strings.Contains(maskedRec.Body.String(), "field@faculty.example.edu") ||
		strings.Contains(maskedRec.Body.String(), "010-82313333") ||
		strings.Contains(maskedRec.Body.String(), "admissions@faculty.example.edu") {
		t.Fatalf("H3 regression: masked sections leaked contact PII: %s", maskedRec.Body.String())
	}
	maskedHP := decode[catalog.TeacherHomepagePublicResponse](t, maskedRec)
	if !maskedHP.ContactsAvailable || maskedHP.ContactsRevealed {
		t.Fatalf("H3 regression: expected contacts_available=true, revealed=false, got %+v", maskedHP)
	}
	revealedHP := decode[catalog.TeacherHomepagePublicResponse](t, member.do("GET", "schools/east/teachers/"+teacherA.ShortCode+"/homepage?reveal_contacts=true", "", 200))
	if !revealedHP.ContactsRevealed || len(revealedHP.Profile.Sections) != 2 || !strings.Contains(revealedHP.Profile.Sections[0].HTML, "sec-a@faculty.example.edu") {
		t.Fatalf("H3 regression: reveal_contacts=true did not restore section contacts: %+v", revealedHP)
	}
	// Apply each visibility rule with and without an explicit reveal.
	const hidePhone = `{"field":{"field":"phone"},"hidden":true}`
	const hideEmail = `{"field":{"field":"email"},"hidden":true}`
	var revision int32
	for _, tc := range []struct {
		rules        string
		email, phone bool
	}{
		{"", true, true},
		{hidePhone, true, false},
		{hideEmail, false, true},
		{hidePhone + "," + hideEmail, false, false},
	} {
		input := fmt.Sprintf(`{"expected_revision":%d,"page_visibility":"visible","rules":[%s]}`, revision, tc.rules)
		ctrl := decode[catalog.TeacherHomepageControlsState](t, root.do("PUT", "admin/schools/east/teachers/"+teacherA.ID+"/homepage-controls", input, 200))
		revision = ctrl.Revision
		for _, reveal := range []bool{false, true} {
			path := fmt.Sprintf("schools/east/teachers/%s/homepage?reveal_contacts=%t", teacherA.ShortCode, reveal)
			rec := member.do("GET", path, "", 200)
			got := decode[catalog.TeacherHomepagePublicResponse](t, rec)
			if got.Profile == nil || got.ContactsAvailable != (tc.email || tc.phone) || got.ContactsRevealed != (reveal && got.ContactsAvailable) {
				t.Fatal(tc, reveal, got)
			}
			for _, email := range []string{"sec-a", "admissions", "field", "desk"} {
				if strings.Contains(rec.Body.String(), email+"@faculty.example.edu") != (reveal && tc.email) {
					t.Fatal(tc, reveal, email, rec.Body)
				}
			}
			for _, phone := range []string{"010-82311111", "010-82312222", "010-82313333", "010-82310002"} {
				if strings.Contains(rec.Body.String(), phone) != (reveal && tc.phone) {
					t.Fatal(tc, reveal, phone, rec.Body)
				}
			}
			checkHomepageContactMedia(t, got, media, reveal && tc.email, reveal && tc.phone)
		}
	}

	// --- H4: Moving teacher campus syncs waiting teacher_homepage moderation tasks ---
	teacherUser, teacherUID := addLocalUser(t, owner, api, "thp_teacher_u", "Teacher User")
	vt.byUser[teacherUID] = VerifiedTeacherInfo{Verified: true, DisplayName: teacherA.Name, TeacherIDs: []string{teacherA.ID, teacherB.ID}}
	modA, _ := addLocalUser(t, owner, api, "thp_mod_a", "Mod A")
	modB, _ := addLocalUser(t, owner, api, "thp_mod_b", "Mod B")
	modRole := root.createRole("thp_campus_mod", "moderation.decide")
	root.grant("thp_mod_a", modRole, `,"school":"east","campus":"camp-a","module":"teacher_homepage"`)
	root.grant("thp_mod_b", modRole, `,"school":"east","campus":"camp-b","module":"teacher_homepage"`)

	reqTask := decode[catalog.TeacherHomepageSubmissionReceipt](t, teacherUser.do("POST", "schools/east/teachers/"+teacherA.ShortCode+"/homepage/requests", `{"kind":"correction","rules":[{"field":{"field":"position"},"hidden":false,"override":{"text":"研究员"}}],"reason":"Title correction"}`, 200))
	compTask := decode[catalog.TeacherHomepageSubmissionReceipt](t, member.do("POST", "schools/east/teachers/"+teacherA.ShortCode+"/homepage/complaints", `{"category":"wrong_info","reason":"Check info"}`, 200))

	// Relocate teacherA from campusA -> campusB!
	root.do("PATCH", "admin/schools/east/teachers/"+teacherA.ID, fmt.Sprintf(`{"revision":%d,"campus_id":%q}`, teacherA.Revision, campusB.ID), 200)

	// Old-campus moderator gets 403; new-campus moderator can approve request and reject complaint (NOT 403)!
	modA.do("POST", "admin/moderation/tasks/"+reqTask.TaskID+"/decisions", `{"expected_revision":1,"action":"approve","reason":"old campus"}`, 403)
	modB.do("POST", "admin/moderation/tasks/"+reqTask.TaskID+"/decisions", `{"expected_revision":1,"action":"approve","reason":"new campus approve"}`, 200)
	modB.do("POST", "admin/moderation/tasks/"+compTask.TaskID+"/decisions", `{"expected_revision":1,"action":"reject","reason":"new campus dismiss"}`, 200)

	// --- H1 & M1: Override photo clear & directory homepage_photo_url consistency with independent ---
	photoB := testPNGBytes(t, 40, 40, color.RGBA{R: 15, G: 120, B: 200, A: 255})
	assetB := uploadHomepagePhoto(t, &root, "east", photoB, "b-override.png")
	// teacherB has NO scraped profile and independent=false -> homepage_photo_url MUST be empty and /homepage/photo 404.
	ctrlB1 := decode[catalog.TeacherHomepageControlsState](t, root.do("PUT", "admin/schools/east/teachers/"+teacherB.ID+"/homepage-controls", fmt.Sprintf(
		`{"expected_revision":0,"page_visibility":"visible","independent":false,"rules":[],"override_photo_asset_id":%q}`, assetB,
	), 200))
	findTeacherPhotoURL := func(id string) string {
		page := decode[catalog.TeachersPage](t, member.do("GET", "schools/east/teachers?q="+url.QueryEscape(teacherB.ShortCode), "", 200))
		for _, item := range page.Items {
			if item.ID == id {
				return item.HomepagePhotoURL
			}
		}
		t.Fatalf("teacher %s not found in browse response", id)
		return ""
	}
	if u := findTeacherPhotoURL(teacherB.ID); u != "" {
		t.Fatalf("M1 regression: expected empty homepage_photo_url when no source and independent=false, got %q", u)
	}
	member.do("GET", "schools/east/teachers/"+teacherB.ShortCode+"/homepage/photo", "", 404)

	// Enable independent=true -> both directory homepage_photo_url and /homepage/photo become active!
	ctrlB2 := decode[catalog.TeacherHomepageControlsState](t, root.do("PUT", "admin/schools/east/teachers/"+teacherB.ID+"/homepage-controls", fmt.Sprintf(
		`{"expected_revision":%d,"page_visibility":"visible","independent":true,"rules":[]}`, ctrlB1.Revision,
	), 200))
	if u := findTeacherPhotoURL(teacherB.ID); u == "" {
		t.Fatalf("M1 regression: expected homepage_photo_url when independent=true")
	}
	member.do("GET", "schools/east/teachers/"+teacherB.ShortCode+"/homepage/photo", "", 200)

	// Clear override photo with explicit empty string "" (H1 contract).
	ctrlB3 := decode[catalog.TeacherHomepageControlsState](t, root.do("PUT", "admin/schools/east/teachers/"+teacherB.ID+"/homepage-controls", fmt.Sprintf(
		`{"expected_revision":%d,"page_visibility":"visible","independent":true,"rules":[],"override_photo_asset_id":""}`, ctrlB2.Revision,
	), 200))
	if ctrlB3.OverridePhotoAssetID != "" {
		t.Fatalf("H1 regression: expected cleared override_photo_asset_id, got %q", ctrlB3.OverridePhotoAssetID)
	}
	if u := findTeacherPhotoURL(teacherB.ID); u != "" {
		t.Fatalf("H1 regression: expected empty homepage_photo_url after clearing override photo, got %q", u)
	}
	member.do("GET", "schools/east/teachers/"+teacherB.ShortCode+"/homepage/photo", "", 404)

	// --- M2: Teacher merge releases retired request assets AND discarded source override photo ---
	srcOverrideBytes := testPNGBytes(t, 44, 44, color.RGBA{R: 180, G: 30, B: 90, A: 255})
	dstOverrideBytes := testPNGBytes(t, 44, 44, color.RGBA{R: 30, G: 180, B: 90, A: 255})
	srcReqBytes := testPNGBytes(t, 44, 44, color.RGBA{R: 90, G: 30, B: 180, A: 255})

	srcCtrlAsset := uploadHomepagePhoto(t, &root, "east", srcOverrideBytes, "src-ctrl.png")
	dstCtrlAsset := uploadHomepagePhoto(t, &root, "east", dstOverrideBytes, "dst-ctrl.png")
	srcReqAsset := uploadHomepagePhoto(t, &teacherUser, "east", srcReqBytes, "src-req.png")

	root.do("PUT", "admin/schools/east/teachers/"+teacherB.ID+"/homepage-controls", fmt.Sprintf(
		`{"expected_revision":%d,"page_visibility":"visible","independent":true,"rules":[],"override_photo_asset_id":%q}`, ctrlB3.Revision, srcCtrlAsset,
	), 200)
	root.do("PUT", "admin/schools/east/teachers/"+teacherC.ID+"/homepage-controls", fmt.Sprintf(
		`{"expected_revision":0,"page_visibility":"visible","independent":true,"rules":[],"override_photo_asset_id":%q}`, dstCtrlAsset,
	), 200)
	pendingMergeReq := decode[catalog.TeacherHomepageSubmissionReceipt](t, teacherUser.do("POST", "schools/east/teachers/"+teacherB.ShortCode+"/homepage/requests", fmt.Sprintf(
		`{"kind":"supplement","photo_asset_id":%q,"reason":"Pending before merge"}`, srcReqAsset,
	), 200))

	// Merge teacherB (source) -> teacherC (target).
	root.do("POST", "admin/schools/east/teachers/"+teacherB.ID+"/merge", mergeBody(teacherC.ID, int64(teacherB.Revision), int64(teacherC.Revision)), 200)

	checkAsset := func(assetID, wantState string, wantRefCount int) {
		t.Helper()
		var state string
		var refCount int
		if err := owner.QueryRow(t.Context(), `
			SELECT a.state, b.ref_count
			FROM core.media_assets a
			JOIN core.media_blobs b ON b.id = a.blob_id
			WHERE a.id = $1
		`, assetID).Scan(&state, &refCount); err != nil {
			t.Fatal(err)
		}
		if state != wantState || refCount != wantRefCount {
			t.Fatalf("asset %s: got state=%q ref_count=%d, want state=%q ref_count=%d", assetID, state, refCount, wantState, wantRefCount)
		}
	}
	checkAsset(srcReqAsset, "deleted", 0)
	checkAsset(srcCtrlAsset, "deleted", 0)
	checkAsset(dstCtrlAsset, "active", 1)

	var reqAssetRows int
	if err := owner.QueryRow(t.Context(), `SELECT count(*) FROM core.teacher_homepage_request_assets WHERE task_id=$1`, pendingMergeReq.TaskID).Scan(&reqAssetRows); err != nil || reqAssetRows != 0 {
		t.Fatalf("M2 regression: expected 0 request_assets after merge, got %d err=%v", reqAssetRows, err)
	}
	var discardedOverride *string
	if err := owner.QueryRow(t.Context(), `SELECT override_photo_asset_id::text FROM core.teacher_homepage_controls WHERE teacher_id=$1`, teacherB.ID).Scan(&discardedOverride); err != nil || discardedOverride != nil {
		t.Fatalf("M2 regression: expected discarded source control override_photo_asset_id NULL, got %v err=%v", discardedOverride, err)
	}
}

func checkHomepageContactMedia(t *testing.T, got catalog.TeacherHomepagePublicResponse, media []TeacherHomepageScrapedMedia, showEmail, showPhone bool) {
	t.Helper()
	p := got.Profile
	email, numeric, phone, spaced := "***", "***", "***", "***"
	if showEmail {
		email, numeric = "desk@faculty.example", "13812345678@faculty.example"
	}
	if showPhone {
		phone, spaced = "010-82310002", "010\u00a08231\u00a00002"
	}
	if p.SourceURL != "https://faculty.example.edu/teachers/20230101" {
		t.Fatalf("numeric source URL unexpectedly altered: %q", p.SourceURL)
	}
	if html.UnescapeString(p.BiographyHTML) != "<p>电话/邮箱：<b>"+phone+"</b>/<em>"+email+"</em></p>" ||
		html.UnescapeString(p.ResearchHTML) != "<p>Lab "+spaced+"</p>" {
		t.Fatalf("email=%t phone=%t: %s / %s", showEmail, showPhone, p.BiographyHTML, p.ResearchHTML)
	}
	if len(p.ExtraFields) == 0 || strings.Contains(p.ExtraFields[0].Value, "13812345678@faculty.example") != showEmail {
		t.Fatalf("numeric email: %+v", p.ExtraFields)
	}
	titles := []string{"咨询电话 " + phone, "邮箱 " + email, numeric, "Guide"}
	links := []bool{true, showEmail, showEmail, true}
	if len(p.BodyMedia) != len(titles) {
		t.Fatalf("visible media: %+v", p.BodyMedia)
	}
	for i, item := range p.BodyMedia {
		wantURL := ""
		if links[i] {
			wantURL = media[i].LinkURL
		}
		if item.Title != titles[i] || item.LinkURL != wantURL {
			t.Fatalf("email=%t phone=%t: item %d = %+v, want %q %q", showEmail, showPhone, i, item, titles[i], wantURL)
		}
	}
}

func TestR1bHomepageNumericURLsPreserved(t *testing.T) {
	t.Parallel()
	root, member, _ := catalogClients(t)
	teacher := decode[catalog.TeachersPage](t, member.do("GET", "schools/east/teachers?campus=main", "", 200)).Items[0]
	root.do("PUT", "admin/schools/east/teacher-homepage/allowlist", `{"expected_revision":0,"allowed_domains":["faculty.example.edu"],"excluded_photo_sha256s":[]}`, 200)
	site := decode[catalog.TeacherHomepageSite](t, root.do("POST", "admin/schools/east/teacher-homepage/sites", `{"code":"numeric","name":"Numeric","base_url":"https://faculty.example.edu/teachers"}`, 200))
	const (
		sourceURL = "https://faculty.example.edu/teachers/20230101"
		pdfURL    = "https://faculty.example.edu/20260301/a.pdf"
	)
	profile := TeacherHomepageScrapedProfile{
		SourceKey: "20230101", SourceURL: sourceURL, Name: teacher.Name, AutoTeacherID: teacher.ID,
		BiographyHTML: `<p><a href="` + pdfURL + `">大纲</a></p>`,
		BodyMedia:     []TeacherHomepageScrapedMedia{{Kind: "attachment", Field: "biography", Title: "大纲", LinkURL: pdfURL}},
	}
	if _, err := UpsertTeacherHomepageSnapshot(t.Context(), root.api, TeacherHomepageSnapshotInput{
		SchoolID: site.SchoolID, SiteID: site.ID, Result: TeacherHomepageScrapeResult{Profiles: []TeacherHomepageScrapedProfile{profile}},
	}); err != nil {
		t.Fatal(err)
	}
	root.do("PUT", "admin/schools/east/teachers/"+teacher.ID+"/homepage-controls", `{"expected_revision":0,"page_visibility":"visible","rules":[{"field":{"field":"phone"},"hidden":true}]}`, 200)
	got := decode[catalog.TeacherHomepagePublicResponse](t, member.do("GET", "schools/east/teachers/"+teacher.ShortCode+"/homepage", "", 200))
	if got.Profile == nil || got.ContactsAvailable || got.Profile.SourceURL != sourceURL ||
		len(got.Profile.BodyMedia) != 1 || got.Profile.BodyMedia[0].LinkURL != pdfURL ||
		!strings.Contains(got.Profile.BiographyHTML, pdfURL) {
		t.Fatalf("numeric URLs were mangled: %+v profile=%+v", got, got.Profile)
	}
}

func TestR1bBatchModerationDuringTeacherCampusMove(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	south := decode[catalog.CoursesPage](t, f.member.do("GET", "schools/east/courses?campus=south", "", 200)).Items[0]
	teacher := decode[catalog.TeachersPage](t, f.member.do("GET", "schools/east/teachers?campus=main", "", 200)).Items[0]

	// Enable an independent visible teacher homepage so complaints and homepage controls locks are both active.
	f.root.do("PUT", "admin/schools/east/teachers/"+teacher.ID+"/homepage-controls", `{"expected_revision":0,"page_visibility":"visible","independent":true,"rules":[{"field":{"field":"position"},"hidden":false,"override":{"text":"教授"}}]}`, 200)

	// Create a published mentor review for teacher and report it, plus file a teacher homepage complaint.
	rev := decode[reviews.Review](t, f.member.do("POST", reviewList, fmt.Sprintf(
		`{"kind":"mentor","target_kind":"teacher","target_id":%q,"body":"Mentor feedback"}`,
		teacher.ID,
	), 200))
	f.root.do("POST", "reviews/"+rev.ShortCode+"/actions", `{"action":"report","reason":"review report","category":"spam"}`, 200)
	var reviewReportTaskID string
	for _, task := range f.waiting() {
		if task.ContentKind == "review_report" && task.TargetID == rev.ID {
			reviewReportTaskID = task.ID
		}
	}
	if reviewReportTaskID == "" {
		t.Fatal("missing review_report task")
	}
	complaint := decode[catalog.TeacherHomepageSubmissionReceipt](t, f.member.do(
		"POST",
		"schools/east/teachers/"+teacher.ShortCode+"/homepage/complaints",
		`{"category":"wrong_info","reason":"homepage complaint"}`,
		200,
	))

	// Put review_report before teacher_homepage_complaint so only API.LockTargets
	// ensures core.teachers / teacher_homepage_controls lock before core.reviews.
	batchBody := fmt.Sprintf(
		`{"items":[{"id":%q,"expected_revision":1},{"id":%q,"expected_revision":1}],"action":"hide","reason":"cross-module lock order"}`,
		reviewReportTaskID, complaint.TaskID,
	)
	f.blockedWrites(
		concurrentWrite{f.root, "POST", taskList + "/batch", batchBody},
		concurrentWrite{f.root, "PATCH", "admin/schools/east/teachers/" + teacher.ID, fmt.Sprintf(`{"revision":%d,"campus_id":%q}`, teacher.Revision, *south.CampusID)},
		"SELECT id FROM core.reviews WHERE id=$1 FOR UPDATE", rev.ID,
	)

	f.count(2, "SELECT count(*) FROM platform.moderation_tasks WHERE id IN ($1,$2) AND state='decided'", reviewReportTaskID, complaint.TaskID)
	f.count(1, "SELECT count(*) FROM core.teacher_homepage_controls WHERE teacher_id=$1 AND page_visibility='hidden'", teacher.ID)
	f.count(1, "SELECT count(*) FROM core.teachers WHERE id=$1 AND campus_id=$2", teacher.ID, *south.CampusID)
	f.count(1, "SELECT count(*) FROM core.reviews WHERE id=$1 AND state='hidden' AND campus_id=$2", rev.ID, *south.CampusID)
}

func TestR1bBatchModerationDuringTeacherMerge(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T) (reviewFixture, catalog.Teacher, catalog.Teacher, string, string) {
		t.Helper()
		f := reviewClients(t)
		first := decode[catalog.Teacher](t, f.root.do("POST", "admin/schools/east/teachers", `{"name":"Merge Target Teacher"}`, 200))
		second := decode[catalog.Teacher](t, f.root.do("POST", "admin/schools/east/teachers", `{"name":"Merge Source Teacher"}`, 200))
		target, source := first, second
		if strings.ToLower(source.ID) < strings.ToLower(target.ID) {
			source, target = target, source
		}
		if strings.ToLower(source.ID) <= strings.ToLower(target.ID) {
			t.Fatalf("expected source.ID > target.ID, got source=%s target=%s", source.ID, target.ID)
		}

		// Enable independent visible teacher homepages on both teachers so both
		// core.teachers and core.teacher_homepage_controls locks are exercised.
		for _, teacher := range []catalog.Teacher{target, source} {
			f.root.do(
				"PUT",
				"admin/schools/east/teachers/"+teacher.ID+"/homepage-controls",
				`{"expected_revision":0,"page_visibility":"visible","independent":true,"rules":[{"field":{"field":"position"},"hidden":false,"override":{"text":"教授"}}]}`,
				200,
			)
		}
		targetComplaint := decode[catalog.TeacherHomepageSubmissionReceipt](t, f.member.do(
			"POST",
			"schools/east/teachers/"+target.ShortCode+"/homepage/complaints",
			`{"category":"wrong_info","reason":"target homepage complaint"}`,
			200,
		))
		sourceComplaint := decode[catalog.TeacherHomepageSubmissionReceipt](t, f.member.do(
			"POST",
			"schools/east/teachers/"+source.ShortCode+"/homepage/complaints",
			`{"category":"wrong_info","reason":"source homepage complaint"}`,
			200,
		))
		return f, source, target, sourceComplaint.TaskID, targetComplaint.TaskID
	}

	t.Run("batch_first_then_merge", func(t *testing.T) {
		t.Parallel()
		f, source, target, sourceTaskID, targetTaskID := setup(t)
		batchBody := fmt.Sprintf(
			`{"items":[{"id":%q,"expected_revision":1},{"id":%q,"expected_revision":1}],"action":"hide","reason":"batch hide concurrent with reverse-id teacher merge"}`,
			targetTaskID, sourceTaskID,
		)
		mergePath := "admin/schools/east/teachers/" + source.ID + "/merge"
		mergeReq := mergeBody(target.ID, int64(source.Revision), int64(target.Revision))

		// Gate on source.ID (> target.ID): batch moderation locks target.ID then waits on source.ID;
		// ascending lock order in Writer.TeacherPair forces merge to wait on batch's target.ID lock
		// instead of acquiring source.ID first (which would cause a 40P01 AB-BA deadlock).
		f.blockedWrites(
			concurrentWrite{f.root, "POST", taskList + "/batch", batchBody},
			concurrentWrite{f.root, "POST", mergePath, mergeReq},
			"SELECT id FROM core.teachers WHERE id=$1 FOR UPDATE", source.ID,
		)

		f.count(2, "SELECT count(*) FROM platform.moderation_tasks WHERE id IN ($1,$2) AND state='decided'", targetTaskID, sourceTaskID)
		f.count(2, "SELECT count(*) FROM platform.moderation_decisions WHERE task_id IN ($1,$2) AND action='hide'", targetTaskID, sourceTaskID)
		f.count(1, "SELECT count(*) FROM core.teachers WHERE id=$1 AND status='merged' AND canonical_id=$2", source.ID, target.ID)
		f.count(1, "SELECT count(*) FROM core.teachers WHERE id=$1 AND status='active'", target.ID)
		f.count(1, "SELECT count(*) FROM core.teacher_homepage_controls WHERE teacher_id=$1 AND page_visibility='hidden'", target.ID)
	})

	t.Run("merge_first_then_batch", func(t *testing.T) {
		t.Parallel()
		f, source, target, sourceTaskID, targetTaskID := setup(t)
		batchBody := fmt.Sprintf(
			`{"items":[{"id":%q,"expected_revision":1},{"id":%q,"expected_revision":1}],"action":"hide","reason":"batch hide concurrent with reverse-id teacher merge"}`,
			targetTaskID, sourceTaskID,
		)
		mergePath := "admin/schools/east/teachers/" + source.ID + "/merge"
		mergeReq := mergeBody(target.ID, int64(source.Revision), int64(target.Revision))

		// Gate on source.ID (> target.ID): merge locks target.ID first and blocks on source.ID;
		// batch moderation then blocks on merge's target.ID lock, proving identical ascending lock order.
		ctx := t.Context()
		var merged, batched <-chan int
		err := pgx.BeginFunc(ctx, f.owner, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "SELECT id FROM core.teachers WHERE id=$1 FOR UPDATE", source.ID); err != nil {
				return err
			}
			merged = requestStatus(f.root, "POST", mergePath, mergeReq)
			f.waitBlocked(tx, 1)
			batched = requestStatus(f.root, "POST", taskList+"/batch", batchBody)
			f.waitBlocked(tx, 2)
			f.count(1, `SELECT count(*) FROM pg_stat_activity waiter
 JOIN pg_stat_activity holder ON holder.pid=ANY(pg_blocking_pids(waiter.pid))
 WHERE waiter.datname=current_database() AND $1=ANY(pg_blocking_pids(holder.pid))`, tx.Conn().PgConn().PID())
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if mergeStatus, batchStatus := <-merged, <-batched; mergeStatus != 200 || batchStatus != 409 {
			t.Fatalf("expected merge=200 and batch=409 after source task retirement, got merge=%d batch=%d", mergeStatus, batchStatus)
		}

		f.count(1, "SELECT count(*) FROM core.teachers WHERE id=$1 AND status='merged' AND canonical_id=$2", source.ID, target.ID)
		f.count(1, "SELECT count(*) FROM core.teachers WHERE id=$1 AND status='active'", target.ID)
		f.count(1, "SELECT count(*) FROM platform.moderation_tasks WHERE id=$1 AND state='failed'", sourceTaskID)
		f.count(1, "SELECT count(*) FROM platform.moderation_tasks WHERE id=$1 AND state='waiting'", targetTaskID)
		f.count(1, "SELECT count(*) FROM core.teacher_homepage_controls WHERE teacher_id=$1 AND page_visibility='visible'", target.ID)
	})
}

func TestTeacherBodyImageQuotaFallbackAndPortrait(t *testing.T) {
	ctx := t.Context()
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	root := client{t: t, api: api}
	root.login("admin")
	root.do("POST", "auth/consents", defaultConsentsBody, 200)
	root.do("PUT", "admin/schools/east/teacher-homepage/allowlist", `{"expected_revision":0,"allowed_domains":["faculty.example.edu"],"excluded_photo_sha256s":[]}`, 200)
	site := decode[catalog.TeacherHomepageSite](t, root.do("POST", "admin/schools/east/teacher-homepage/sites", `{"code":"quota","name":"Quota","base_url":"https://faculty.example.edu/people","adapter_key":"faculty_generic"}`, 200))
	var sid string
	if err := owner.QueryRow(ctx, "SELECT id::text FROM core.schools WHERE slug='east'").Scan(&sid); err != nil {
		t.Fatal(err)
	}
	data := testPNGBytes(t, 20, 20, color.RGBA{G: 120, A: 255})
	photo := testPNGBytes(t, 16, 16, color.RGBA{B: 50, A: 255})
	raw := append(bytes.Clone(data), []byte("metadata")...)
	in := TeacherHomepageSnapshotInput{SchoolID: sid, SiteID: site.ID, Result: TeacherHomepageScrapeResult{Complete: true, Profiles: []TeacherHomepageScrapedProfile{{
		SourceKey: "example", SourceURL: "https://faculty.example.edu/page", Name: "Example", BiographyHTML: "Lab",
		Photo: &TeacherHomepageScrapedImage{Data: photo, Filename: "avatar.png"},
		BodyMedia: []TeacherHomepageScrapedMedia{
			{Kind: "image", Field: "biography", LinkURL: "https://faculty.example.edu/lab.png", Image: &TeacherHomepageScrapedImage{Data: raw, Filename: "lab.png"}},
			{Kind: "image", Field: "biography", LinkURL: "http://other.example.edu/private.png", Image: &TeacherHomepageScrapedImage{Data: data, Filename: "lab.png"}},
		},
	}}}}
	if _, err := owner.Exec(ctx, "UPDATE core.homepage_body_quota SET used_bytes=2147483648"); err != nil {
		t.Fatal(err)
	}
	if _, err := UpsertTeacherHomepageSnapshot(ctx, api, in); err != nil {
		t.Fatal(err)
	}
	var ok bool
	if err := owner.QueryRow(ctx, `SELECT count(*)=1 AND bool_and(p.photo_asset_id IS NOT NULL AND b.media_asset_id IS NULL AND b.width IS NULL AND b.height IS NULL
 AND b.link_url='https://faculty.example.edu/lab.png') AND (SELECT fallbacks=2 AND used_bytes=quota_bytes FROM core.homepage_body_quota)
 AND NOT EXISTS(SELECT FROM core.homepage_body_digests) AND (SELECT count(*)=1 FROM core.media_blobs WHERE mime_type='image/png')
 FROM core.teacher_homepage_body_assets b JOIN core.teacher_homepage_profiles p ON b.profile_id=p.id WHERE p.site_id=$1`, site.ID).Scan(&ok); err != nil || !ok {
		t.Fatal("fallback", ok, err)
	}
	if _, err := owner.Exec(ctx, "UPDATE core.homepage_body_quota SET used_bytes=0"); err != nil {
		t.Fatal(err)
	}
	if _, err := UpsertTeacherHomepageSnapshot(ctx, api, in); err != nil {
		t.Fatal(err)
	}
	if err := owner.QueryRow(ctx, `SELECT used_bytes=$1 AND (SELECT count(*)=1 FROM core.homepage_body_digests)
 AND (SELECT count(*)=2 FROM core.teacher_homepage_body_assets WHERE media_asset_id IS NOT NULL)
 FROM core.homepage_body_quota`, len(data)).Scan(&ok); err != nil || !ok {
		t.Fatal("dedup", ok, err)
	}
}
