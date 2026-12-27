package app

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
	"github.com/jackc/pgx/v5"
)

// Capture the actual account and school used for catalog projections.
type p03CatalogGate struct {
	uid, denied, failed string
	checks              map[string]int
}

func (g *p03CatalogGate) CheckEligibility(_ context.Context, in EligibilityInput) (EligibilityDecision, error) {
	if in.Action != "content.enter" || in.Principal.ID != g.uid || in.School == "" {
		return EligibilityDecision{}, fmt.Errorf("unexpected catalog check %+v", in)
	}
	g.checks[in.School]++
	if in.School == g.failed {
		return EligibilityDecision{}, errors.New("catalog unavailable")
	}
	return EligibilityDecision{Allowed: in.School != g.denied}, nil
}

func TestP03SchoolScopedDelivery(t *testing.T) {
	t.Parallel()
	target := "campus_event_" + strings.ToLower(rand.Text())
	if err := RegisterSchoolScopedNotificationTarget(target); err != nil {
		t.Fatal(err)
	}
	if err := RegisterSchoolScopedNotificationTarget(target); err == nil {
		t.Fatal("duplicate target accepted")
	}
	f, uid := wp10Fixture(t)
	ctx := t.Context()
	ev := NotificationEvent{
		OwnerID: uid, ActorID: "actor", SourceModule: "campus", TargetKind: target, TargetID: f.course.ID,
		TitleKey: "content.approved", DedupKey: "event:one",
		Params: NotificationParams{School: "east", RoleCode: "admin", Module: "catalog"},
	}
	enqueue := func() {
		t.Helper()
		if err := pgx.BeginFunc(ctx, f.member.api.Pool(), func(tx pgx.Tx) error {
			return f.member.api.NotifyTx(ctx, tx, ev)
		}); err != nil {
			t.Fatal(err)
		}
	}
	enqueue()
	f.count(1, deliveryJobs+` AND args->'params'='{"school":"east"}'::jsonb AND NOT (args ? 'actor_id')`)
	// Exercise the consumer independently of the producer's filtering.
	f.exec(`UPDATE platform.river_job SET args=jsonb_set(args, '{params,module}', '"ignored"') WHERE kind='deliver_notification'`)
	f.startNotifications()
	f.drainNotifications()
	enqueue()
	// A different target sharing the same title has no school projection.
	ev.TargetKind, ev.DedupKey = "campus_notice", "event:two"
	enqueue()
	items := f.notices(f.member, "")
	if len(items) != 2 {
		t.Fatal(items)
	}
	seen := make(map[string]NotificationParams)
	for _, n := range items {
		if n.TitleKey != "content.approved" || n.TargetStatus != "accessible" || n.TargetCode != "" || n.TargetTitle != "" || n.TargetID == nil || *n.TargetID != f.course.ID {
			t.Fatal(n)
		}
		seen[n.TargetKind] = n.Params
	}
	if len(seen) != 2 || seen[target] != (NotificationParams{School: "east"}) || seen["campus_notice"] != (NotificationParams{}) {
		t.Fatal(seen)
	}
}

func TestP03TeacherHomepageNotifications(t *testing.T) {
	t.Parallel()
	vt := &mockVerifiedTeacherExt{cap: "test.p03.teacher", byUser: map[string]VerifiedTeacherInfo{}}
	f, uid := wp10Fixture(t, vt)
	m := f.member
	teacher := decode[catalog.TeachersPage](t, m.do("GET", "schools/east/teachers", "", 200)).Items[0]
	vt.byUser[uid] = VerifiedTeacherInfo{Verified: true, TeacherIDs: []string{teacher.ID}, DisplayName: teacher.Name}
	f.startNotifications()
	for _, action := range []string{"approve", "reject"} {
		request := decode[catalog.TeacherHomepageSubmissionReceipt](t, m.do("POST", "schools/east/teachers/"+teacher.ShortCode+"/homepage/requests",
			`{"kind":"supplement","rules":[{"field":{"field":"position"},"hidden":false,"override":{"text":"Lecturer"}}],"reason":"Update profile"}`, 200))
		f.root.do("POST", decisionPath(request.TaskID), fmt.Sprintf(`{"expected_revision":1,"action":%q,"reason":"Reviewed"}`, action), 200)
	}
	f.drainNotifications()
	f.count(2, `SELECT count(*) FROM core.notifications WHERE target_kind='teacher_homepage' AND target_id=$1`, teacher.ID)
	// Neither saved parameters nor the viewer's current school can override a UUID target.
	f.exec(`UPDATE core.notifications SET params='{"school":"west","module":"ignored"}' WHERE target_kind='teacher_homepage'`)
	m.school = "west"
	gate := &p03CatalogGate{uid: uid, checks: map[string]int{}}
	m.api.RegisterEligibilityHook(gate)
	guard := &wp04Gate{}
	m.api.RegisterGuardHook(guard)
	check := func(visible bool) {
		t.Helper()
		clear(gate.checks)
		items := f.notices(m, "?box=review")
		if len(items) != 2 {
			t.Fatalf("unexpected fan-out: %+v", items)
		}
		for _, title := range []string{"teacher_homepage.request_approved", "teacher_homepage.request_rejected"} {
			n := findNotice(t, items, title, 1)
			if n.TargetID == nil || *n.TargetID != teacher.ID {
				t.Fatal(n)
			}
			if visible {
				if n.TargetStatus != "accessible" || n.TargetTitle != teacher.Name || n.TargetCode != teacher.ShortCode || n.Params != (NotificationParams{School: "east"}) {
					t.Fatal(n)
				}
			} else if n.TargetStatus != "unavailable" || n.TargetTitle != "" || n.TargetCode != "" || n.Params != (NotificationParams{}) {
				t.Fatal(n)
			}
		}
		if visible && (len(gate.checks) != 1 || gate.checks["east"] != 1) {
			t.Fatal(gate.checks)
		}
	}
	check(true)
	gate.denied = "east"
	check(false)
	gate.denied = ""
	guard.blockSchool = true
	check(false)
	guard.blockSchool = false
	gate.failed = "east"
	m.do("GET", inbox, "", 503)
	gate.failed = ""
	check(true)
	f.exec("UPDATE core.teachers SET status='inactive' WHERE id=$1", teacher.ID)
	check(false)
}

func TestP03DraftCatalogProjection(t *testing.T) {
	t.Parallel()
	f, uid := wp10Fixture(t)
	m := f.member
	teacher := decode[catalog.TeachersPage](t, m.do("GET", "schools/east/teachers", "", 200)).Items[0]
	west := decode[catalog.CoursesPage](t, m.do("GET", "schools/west/courses", "", 200)).Items[0]
	m.school = "west"
	gate := &p03CatalogGate{uid: uid, checks: map[string]int{}}
	m.api.RegisterEligibilityHook(gate)
	guard := &wp04Gate{}
	m.api.RegisterGuardHook(guard)
	once := m
	once.headers = map[string]string{"Idempotency-Key": "p03-create-once"}
	create := func() reviews.ReviewDraft {
		t.Helper()
		return decode[reviews.ReviewDraft](t, once.do("POST", draftList, f.newDraftBody(), 200))
	}
	first := create()
	path := draftList + "/" + first.ID
	get := func() reviews.ReviewDraft {
		t.Helper()
		return decode[reviews.ReviewDraft](t, m.do("GET", path, "", 200))
	}
	if first.TargetName != f.course.Name || first.School != "east" || first.Payload.Body != "draft" || get().TargetName != f.course.Name {
		t.Fatal(first)
	}
	f.root.do("GET", path, "", 404)
	f.count(1, `SELECT count(*) FROM platform.idempotency_replays WHERE idempotency_key='p03-create-once' AND response_body->>'target_name'=''`)
	updated := decode[reviews.ReviewDraft](t, m.do("PATCH", path, `{"expected_revision":1,"payload":{"body":"updated"}}`, 200))
	if updated.Revision != 2 || updated.TargetName != f.course.Name || updated.Payload.Body != "updated" {
		t.Fatal(updated)
	}
	for _, body := range []string{
		strings.Replace(f.newDraftBody(), `"school":`, `"target_name":"injected","school":`, 1),
		strings.Replace(f.newDraftBody(), `"body":`, `"target_name":"injected","body":`, 1),
	} {
		m.do("POST", draftList, body, 422)
	}
	m.do("PATCH", path, `{"expected_revision":2,"payload":{"target_name":"injected"}}`, 422)
	m.do("PATCH", path, `{"expected_revision":2,"target_name":"injected","withdrawn":true}`, 422)
	mentor := decode[reviews.ReviewDraft](t, m.do("POST", draftList, fmt.Sprintf(`{"school":"east","kind":"mentor","target_kind":"teacher","target_id":%q,"payload":{}}`, teacher.ID), 200))
	other := decode[reviews.ReviewDraft](t, m.do("POST", draftList, fmt.Sprintf(`{"school":"west","kind":"course","target_kind":"course","target_id":%q,"payload":{}}`, west.ID), 200))
	if mentor.TargetName != teacher.Name || other.TargetName != west.Name {
		t.Fatal(mentor, other)
	}
	page := func(filter string) reviews.ReviewDraftPage {
		t.Helper()
		res := m.do("GET", draftList+filter, "", 200)
		if res.Header().Get("Cache-Control") != "no-store" || strings.Contains(res.Body.String(), `"author_id"`) {
			t.Fatal(res.Header(), res.Body.String())
		}
		return decode[reviews.ReviewDraftPage](t, res)
	}
	clear(gate.checks)
	p := page("?limit=1")
	if len(p.Items) != 1 || p.Items[0].ID != other.ID || p.NextCursor == "" || len(gate.checks) != 1 || gate.checks["west"] != 1 {
		t.Fatal(p, gate.checks)
	}
	next := "?limit=2&cursor=" + p.NextCursor
	f.root.do("GET", draftList+next, "", 422)
	m.do("GET", draftList+next+"x", "", 422)
	p = page(next)
	if len(p.Items) != 2 || p.Items[0].ID != mentor.ID || p.Items[0].TargetName != teacher.Name || p.Items[1].ID != first.ID || p.Items[1].TargetName != f.course.Name || p.NextCursor != "" || gate.checks["east"] != 1 {
		t.Fatal(p, gate.checks)
	}

	// A school denial only removes its optional catalog fields, even on replay.
	gate.denied = "east"
	clear(gate.checks)
	p = page("")
	if len(p.Items) != 3 || p.Items[0].TargetName != west.Name || p.Items[1].TargetName != "" || p.Items[2].TargetName != "" || p.Items[2].Payload.Body != "updated" || gate.checks["east"] != 1 || gate.checks["west"] != 1 {
		t.Fatal(p, gate.checks)
	}
	if d := create(); d.ID != first.ID || d.TargetName != "" || d.Revision != 1 || d.Payload.Body != "draft" || get().TargetName != "" {
		t.Fatal(d)
	}
	if d := decode[reviews.ReviewDraft](t, m.do("POST", draftList, f.newDraftBody(), 200)); d.TargetName != "" {
		t.Fatal(d)
	}
	if d := decode[reviews.ReviewDraft](t, m.do("PATCH", path, `{"expected_revision":2,"withdrawn":true}`, 200)); d.TargetName != "" || !d.Withdrawn {
		t.Fatal(d)
	}
	gate.denied = ""
	guard.blockSchool = true
	for _, d := range page("").Items {
		if d.School == "east" && d.TargetName != "" {
			t.Fatal(d)
		}
	}
	m.do("GET", path, "", 403)
	guard.blockSchool = false
	gate.failed = "east"
	m.do("GET", draftList, "", 503)
	m.do("GET", path, "", 503)
	once.do("POST", draftList, f.newDraftBody(), 503)
	m.do("POST", draftList, f.newDraftBody(), 503)
	m.do("PATCH", path, `{"expected_revision":3,"withdrawn":false}`, 503)
	f.count(4, "SELECT count(*) FROM core.review_drafts")
	gate.failed = ""
	f.exec("UPDATE core.courses SET name='Renamed course' WHERE id=$1", f.course.ID)
	if d := get(); !d.Withdrawn || d.Revision != 3 || d.TargetName != "Renamed course" || create().TargetName != "Renamed course" {
		t.Fatal(d)
	}
	f.exec("UPDATE core.courses SET status='inactive' WHERE id=$1", f.course.ID)
	if get().TargetName != "" || create().TargetName != "" {
		t.Fatal("inactive course name disclosed")
	}
	if d := decode[reviews.ReviewDraft](t, m.do("PATCH", path, `{"expected_revision":3,"withdrawn":false}`, 200)); d.TargetName != "" || d.Withdrawn {
		t.Fatal(d)
	}
	f.exec("UPDATE core.teachers SET status='inactive' WHERE id=$1", teacher.ID)
	for _, d := range page("").Items {
		if d.School == "east" && d.TargetName != "" {
			t.Fatal(d)
		}
	}
	f.exec("UPDATE core.review_drafts SET expires_at=now() WHERE id=$1", first.ID)
	m.do("GET", path, "", 404)
	m.do("PATCH", path, `{"expected_revision":4,"withdrawn":true}`, 404)
	if p = page(""); len(p.Items) != 3 {
		t.Fatal(p)
	}
}

func TestP03DraftTargetIdentity(t *testing.T) {
	t.Parallel()
	f := reviewClients(t)
	m := f.member
	west := decode[catalog.TeachersPage](t, m.do("GET", "schools/west/teachers", "", 200)).Items[0]
	teacher := decode[catalog.Teacher](t, f.root.do("POST", "admin/schools/east/teachers", `{"name":"Temporary teacher"}`, 200))
	d := decode[reviews.ReviewDraft](t, m.do("POST", draftList, fmt.Sprintf(`{"school":"east","kind":"mentor","target_kind":"teacher","target_id":%q,"payload":{}}`, teacher.ID), 200))
	if d.TargetName != teacher.Name {
		t.Fatal(d)
	}
	f.exec("DELETE FROM core.teachers WHERE id=$1", teacher.ID)
	// A deleted teacher, an ID from another school, and a course ID in
	// a teacher draft must all preserve the author's draft without a name.
	for _, id := range []string{teacher.ID, west.ID, f.course.ID} {
		f.exec("UPDATE core.review_drafts SET target_id=$2 WHERE id=$1", d.ID, id)
		path := draftList + "/" + d.ID
		res := m.do("GET", path, "", 200)
		if !strings.Contains(res.Body.String(), `"target_name":""`) {
			t.Fatal(res.Body.String())
		}
		p := decode[reviews.ReviewDraftPage](t, m.do("GET", draftList, "", 200))
		if len(p.Items) != 1 || p.Items[0].ID != d.ID || p.Items[0].TargetName != "" || p.Items[0].TargetID != id {
			t.Fatal(p)
		}
		d = decode[reviews.ReviewDraft](t, m.do("PATCH", path, fmt.Sprintf(`{"expected_revision":%d,"withdrawn":true}`, d.Revision), 200))
		if d.TargetName != "" {
			t.Fatal(d)
		}
	}
}
