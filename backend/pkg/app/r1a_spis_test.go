package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/StuHelper/stuhelper/backend/internal/domains/community"
	"github.com/StuHelper/stuhelper/backend/internal/domains/feedback"
	"github.com/StuHelper/stuhelper/backend/internal/domains/overview"
	"github.com/StuHelper/stuhelper/backend/internal/domains/reviews"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
)

// --- Mock SPI Extensions for R1a Conformance Testing ---

type mockEligibilityExt struct {
	cap     string
	blocked map[string][]string
}

func (m *mockEligibilityExt) Capability() string { return m.cap }
func (m *mockEligibilityExt) Register(a *API)    { a.RegisterEligibilityHook(m) }
func (m *mockEligibilityExt) CheckEligibility(_ context.Context, in EligibilityInput) (EligibilityDecision, error) {
	if missing, ok := m.blocked[in.Action]; ok && len(missing) > 0 {
		return EligibilityDecision{Allowed: false, MissingConditions: missing}, nil
	}
	return EligibilityDecision{Allowed: true}, nil
}

type mockEntitlementExt struct {
	cap     string
	allowed bool
	feature string
}

func (m *mockEntitlementExt) Capability() string { return m.cap }
func (m *mockEntitlementExt) Register(*API)      {}
func (m *mockEntitlementExt) CheckEntitlement(_ context.Context, _ EntitlementInput) (EntitlementDecision, error) {
	if m.allowed {
		return EntitlementDecision{Allowed: true, CoveredByPlan: true}, nil
	}
	pts := int64(50)
	return EntitlementDecision{Allowed: false, RequiredFeature: m.feature, PricePoints: &pts}, nil
}
func (m *mockEntitlementExt) DescribeEntitlements(_ context.Context, _ Principal, _ string, ids []string) (map[string]EntitlementStatus, error) {
	out := make(map[string]EntitlementStatus, len(ids))
	pts := int64(50)
	for _, id := range ids {
		out[id] = EntitlementStatus{Unlocked: m.allowed, PricePoints: &pts, CoveredByPlan: m.allowed}
	}
	return out, nil
}

type mockVerifiedTeacherExt struct {
	cap    string
	byUser map[string]VerifiedTeacherInfo
}

func (m *mockVerifiedTeacherExt) Capability() string { return m.cap }
func (m *mockVerifiedTeacherExt) Register(*API)      {}
func (m *mockVerifiedTeacherExt) VerifiedTeacher(_ context.Context, _ Tx, userID, _ string) (VerifiedTeacherInfo, error) {
	if info, ok := m.byUser[userID]; ok {
		return info, nil
	}
	return VerifiedTeacherInfo{}, nil
}

func (m *mockVerifiedTeacherExt) CanTeacherReply(_ context.Context, _ Tx, uid, _ string, ids []string) (bool, error) {
	info := m.byUser[uid]
	return info.Verified && slices.ContainsFunc(ids, func(id string) bool { return slices.Contains(info.TeacherIDs, id) }), nil
}

type mockCommunityExt struct {
	cap       string
	channel   CommunityChannelSpec
	validIDs  map[string]bool
	available map[string]bool
}

func (m *mockCommunityExt) Capability() string { return m.cap }
func (m *mockCommunityExt) Register(*API)      {}
func (m *mockCommunityExt) Channels() []CommunityChannelSpec {
	return []CommunityChannelSpec{m.channel}
}
func (m *mockCommunityExt) ValidateLink(_ context.Context, _ Tx, _, _, _, _, linkedID string) (bool, error) {
	if !m.validIDs[linkedID] {
		return false, NotFound()
	}
	return m.available[linkedID], nil
}
func (m *mockCommunityExt) HydrateLinks(_ context.Context, _ Tx, _ string, refs []CommunityLinkedRef) (map[CommunityLinkedRef]CommunityLinkedCard, error) {
	out := make(map[CommunityLinkedRef]CommunityLinkedCard, len(refs))
	for _, ref := range refs {
		if m.validIDs[ref.ID] {
			out[ref] = CommunityLinkedCard{
				Kind:      ref.Kind,
				ID:        ref.ID,
				Code:      "EXT-001",
				Title:     "External Entity",
				Subtitle:  "Subtitle",
				Available: m.available[ref.ID],
				RouteHint: "/ext/" + ref.ID,
			}
		}
	}
	return out, nil
}

type mockFeedbackMailExt struct {
	cap   string
	mu    sync.Mutex
	calls int
	state string
	err   error
	last  FeedbackMailOutbound
}

func (m *mockFeedbackMailExt) Capability() string { return m.cap }
func (m *mockFeedbackMailExt) Register(*API)      {}
func (m *mockFeedbackMailExt) SendReply(_ context.Context, msg FeedbackMailOutbound) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	m.last = msg
	return m.state, m.err
}

type mockOverviewExt struct {
	cap   string
	cards []OverviewCard
}

func (m *mockOverviewExt) Capability() string { return m.cap }
func (m *mockOverviewExt) Register(*API)      {}
func (m *mockOverviewExt) OverviewCards(_ context.Context, _ Tx, _ Session, _ string) ([]OverviewCard, *time.Time, error) {
	t := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	return m.cards, &t, nil
}

type mockContentObserverExt struct {
	cap    string
	mu     sync.Mutex
	events []ContentLifecycleEvent
}

func (m *mockContentObserverExt) Capability() string { return m.cap }
func (m *mockContentObserverExt) Register(*API)      {}
func (m *mockContentObserverExt) OnContentLifecycle(_ context.Context, _ Tx, ev ContentLifecycleEvent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = append(m.events, ev)
	return nil
}

type mockOpenDataExt struct {
	cap   string
	scope OpenScopeSpec
}

func (m *mockOpenDataExt) Capability() string          { return m.cap }
func (m *mockOpenDataExt) Register(*API)               {}
func (m *mockOpenDataExt) OpenScopes() []OpenScopeSpec { return []OpenScopeSpec{m.scope} }
func (m *mockOpenDataExt) RegisterOpenRoutes(a *API, requireBearer func(context.Context, Tx, string, string) (OpenBearerContext, error)) {
	Register(a, huma.Operation{Method: "GET", Path: "/api/v1/open/ext-ping", OperationID: "openExtPing"}, RoutePolicy{
		Auth: Public, Cache: CacheNoStore, Guard: Protected, Consent: Exempt, AllowNoOrigin: true,
	}, func(ctx context.Context, in *struct {
		Authorization string `header:"Authorization"`
	}) (*output[map[string]string], error) {
		var res map[string]string
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			b, err := requireBearer(ctx, tx, in.Authorization, m.scope.Scope)
			if err != nil {
				return err
			}
			res = map[string]string{"client_id": b.ClientID, "scope": m.scope.Scope}
			return nil
		})
		return &output[map[string]string]{Body: res}, ResourceError(err)
	})
}

func TestR1aCorePolicyCountAndSingleInstanceSPIs(t *testing.T) {
	t.Parallel()
	// 1. Standalone core policy center count MUST be exactly 22 (legal.current_terms_version removed).
	api, _ := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	root := client{t: t, api: api}
	root.login("admin")
	root.do("POST", "auth/consents", defaultConsentsBody, 200)
	policies := decode[[]Policy](t, root.do("GET", "admin/policies", "", 200))
	if len(policies) != 22 {
		t.Fatalf("expected exactly 22 core policies, got %d", len(policies))
	}
	for _, p := range policies {
		if p.Key == "legal.current_terms_version" {
			t.Fatal("legal.current_terms_version must be removed from Policy Center")
		}
	}

	// 2. Single-instance SPI duplicate registration MUST fail Builder.Build.
	if _, err := New(&mockEntitlementExt{cap: "ent.a"}, &mockEntitlementExt{cap: "ent.b"}).Build(Config{}, nil); err == nil {
		t.Fatal("duplicate EntitlementHook accepted")
	}
	if _, err := New(&mockVerifiedTeacherExt{cap: "vt.a"}, &mockVerifiedTeacherExt{cap: "vt.b"}).Build(Config{}, nil); err == nil {
		t.Fatal("duplicate VerifiedTeacherHook accepted")
	}
	if _, err := New(&mockFeedbackMailExt{cap: "fm.a"}, &mockFeedbackMailExt{cap: "fm.b"}).Build(Config{}, nil); err == nil {
		t.Fatal("duplicate FeedbackMailHook accepted")
	}

	// 3. Colliding community channel or open data scope MUST fail Builder.Build.
	if _, err := New(&mockCommunityExt{
		cap:     "comm.collide",
		channel: CommunityChannelSpec{Zone: "square", Channel: "campus", LabelKey: "x"},
	}).Build(Config{}, nil); err == nil {
		t.Fatal("colliding community channel accepted")
	}
	if _, err := New(&mockOpenDataExt{
		cap:   "open.collide",
		scope: OpenScopeSpec{Scope: "catalog:read", ClientCredentials: true},
	}).Build(Config{}, nil); err == nil {
		t.Fatal("colliding open data scope accepted")
	}

	// 4. RegisterNotificationTitle validation.
	if err := RegisterNotificationTitle("BAD-KEY", "verification", "business"); err == nil {
		t.Fatal("invalid notification title accepted")
	}
	if err := RegisterNotificationTitle("custom_ext.verified", "invalid_box", "business"); err == nil {
		t.Fatal("invalid notification box accepted")
	}
	if err := RegisterNotificationTitle("interaction.reply", "interaction", "interaction"); err == nil {
		t.Fatal("duplicate notification title accepted")
	}
}

func TestR1aEligibilityAndEntitlementSPIs(t *testing.T) {
	t.Parallel()
	eligA := &mockEligibilityExt{cap: "test.elig.a", blocked: map[string][]string{"reviews.create": {"campus_verify"}, "groups.create": {"campus_verify"}}}
	eligB := &mockEligibilityExt{cap: "test.elig.b", blocked: map[string][]string{"reviews.create": {"phone_bind"}}}
	ent := &mockEntitlementExt{cap: "test.ent", allowed: false, feature: "resource_download"}
	obs := &mockContentObserverExt{cap: "test.obs"}

	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true}, eligA, eligB, ent, obs)
	root, member := client{t: t, api: api}, client{t: t, api: api}
	root.login("admin")
	root.do("POST", "auth/consents", defaultConsentsBody, 200)
	member.login("member")
	member.do("POST", "auth/consents", defaultConsentsBody, 200)

	// Eligibility query merges multiple hooks and deduplicates missing conditions.
	elResp := member.do("GET", "schools/east/eligibility?actions=reviews.create,groups.create,bookmark", "", 200)
	if elResp.Header().Get("ETag") == "" {
		t.Fatal("missing ETag on eligibility endpoint")
	}
	elBatch := decode[appcore.EligibilityBatch](t, elResp)
	decisions := map[string]appcore.EligibilityItem{}
	for _, it := range elBatch.Items {
		decisions[it.Action] = it
	}
	if decisions["reviews.create"].Allowed || len(decisions["reviews.create"].MissingConditions) != 2 {
		t.Fatalf("unexpected reviews.create eligibility: %+v", decisions["reviews.create"])
	}
	if !decisions["bookmark"].Allowed {
		t.Fatalf("expected bookmark allowed: %+v", decisions["bookmark"])
	}

	// Blocked action returns 403 eligibility_required + X-Eligibility-Missing.
	grpErr := member.do("POST", "schools/east/groups", `{"kind":"study","name":"Blocked Group","join_mode":"open","visibility":"school"}`, 403)
	if decode[Problem](t, grpErr).Code != "eligibility_required" || grpErr.Header().Get("X-Eligibility-Missing") != "campus_verify" {
		t.Fatalf("unexpected group eligibility error: %s hdr=%v", grpErr.Body.String(), grpErr.Header())
	}

	// Publish a resource and verify EntitlementHook blocks download with 403 entitlement_required + X-Entitlement-Feature.
	courses := decode[catalog.CoursesPage](t, member.do("GET", "schools/east/courses?campus=main&sort=code", "", 200))
	f := reviewFixture{root: root, member: member, owner: owner, course: courses.Items[0]}
	r, _ := f.resourceDraft(member)
	sub := decode[resourceResult](t, member.do("POST", "resources/"+r.ID+"/submit", rev1, 200))
	root.do("POST", decisionPath(sub.Task), `{"action":"approve","expected_revision":1}`, 200)
	det := decode[struct {
		Entitlement *EntitlementStatus `json:"entitlement"`
		Version     struct {
			Files []struct {
				ID string `json:"id"`
			} `json:"files"`
		} `json:"version"`
	}](t, member.do("GET", "resources/"+r.Code, "", 200))
	if det.Entitlement == nil || det.Entitlement.Unlocked || det.Entitlement.PricePoints == nil || *det.Entitlement.PricePoints != 50 {
		t.Fatalf("expected entitlement status on resource detail: %+v", det.Entitlement)
	}
	dlErr := member.do("GET", "resources/"+r.Code+"/files/"+det.Version.Files[0].ID+"/download", "", 403)
	if decode[Problem](t, dlErr).Code != "entitlement_required" || dlErr.Header().Get("X-Entitlement-Feature") != "resource_download" {
		t.Fatalf("unexpected entitlement error: %s hdr=%v", dlErr.Body.String(), dlErr.Header())
	}
	// ContentEventObserver observed resource publication!
	obs.mu.Lock()
	gotPub := false
	for _, ev := range obs.events {
		if ev.Module == "resources" && ev.Action == "published" && ev.TargetID == r.ID {
			gotPub = true
		}
	}
	obs.mu.Unlock()
	if !gotPub {
		t.Fatalf("expected ContentEventObserver to receive resource published event, got %+v", obs.events)
	}
	// Unlock entitlement -> download now succeeds.
	ent.allowed = true
	member.do("GET", "resources/"+r.Code+"/files/"+det.Version.Files[0].ID+"/download", "", 200)
}

func TestR1aVerifiedTeacherNotesAndReplies(t *testing.T) {
	t.Parallel()
	vt := &mockVerifiedTeacherExt{cap: "test.vt", byUser: map[string]VerifiedTeacherInfo{}}
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true}, vt)
	root, member := client{t: t, api: api}, client{t: t, api: api}
	root.login("admin")
	root.do("POST", "auth/consents", defaultConsentsBody, 200)
	mPrincipal := member.login("member")
	member.do("POST", "auth/consents", defaultConsentsBody, 200)

	courses := decode[catalog.CoursesPage](t, member.do("GET", "schools/east/courses?campus=main&sort=code", "", 200))
	course := courses.Items[0]
	var teacherID string
	if err := owner.QueryRow(t.Context(), `SELECT teacher_id::text FROM core.course_teachers WHERE course_id=$1 LIMIT 1`, course.ID).Scan(&teacherID); err != nil {
		t.Fatal(err)
	}

	// Unverified member cannot upsert teacher notes.
	member.do("PUT", "schools/east/courses/"+course.ShortCode+"/teacher-notes", `{"assessment":"Syllabus v1"}`, 403)

	// Bind member as verified teacher for teacherID.
	vt.byUser[mPrincipal.ID] = VerifiedTeacherInfo{Verified: true, DisplayName: "Prof. Verified", TeacherIDs: []string{teacherID}}
	notesBefore := decode[reviews.TeacherNotesResponse](t, member.do("GET", "schools/east/courses/"+course.ShortCode+"/teacher-notes", "", 200))
	if !notesBefore.CanEdit || len(notesBefore.Items) != 0 {
		t.Fatalf("expected can_edit=true and empty notes: %+v", notesBefore)
	}

	// Upsert teacher note.
	note := decode[reviews.TeacherNote](t, member.do("PUT", "schools/east/courses/"+course.ShortCode+"/teacher-notes", `{"assessment":"Official grading rubric","office_hours":"Tue 14:00"}`, 200))
	if note.Assessment != "Official grading rubric" || note.TeacherID != teacherID {
		t.Fatalf("unexpected note: %+v", note)
	}
	notesAfter := decode[reviews.TeacherNotesResponse](t, root.do("GET", "schools/east/courses/"+course.ShortCode+"/teacher-notes", "", 200))
	if notesAfter.CanEdit || len(notesAfter.Items) != 1 {
		t.Fatalf("expected 1 note visible to non-teacher: %+v", notesAfter)
	}

	// Create a course review and post an official teacher_reply (anonymous rejected with 422, signed=true succeeds!).
	terms := decode[[]struct {
		ID string `json:"id"`
	}](t, member.do("GET", "schools/east/terms", "", 200))
	rev := decode[reviews.Review](t, root.do("POST", "schools/east/reviews", fmt.Sprintf(`{"kind":"course","target_kind":"course","target_id":%q,"term_id":%q,"teacher_ids":[%q],"title":"Great","body":"Very clear lectures","ratings":{"recommendation":5,"quality":5,"difficulty":3,"workload":3,"grading":5}}`, course.ID, terms[0].ID, teacherID), 200))
	member.do("POST", "reviews/"+rev.ShortCode+"/replies", `{"body":"Anonymous official reply forbidden","signed":false,"teacher_reply":true}`, 422)
	rep := decode[reviews.Review](t, member.do("POST", "reviews/"+rev.ShortCode+"/replies", `{"body":"Thank you for the feedback!","signed":true,"teacher_reply":true}`, 200))
	if rep.State != "published" {
		t.Fatalf("expected published teacher reply: %+v", rep)
	}
	replies := decode[reviews.ReviewReplyPage](t, root.do("GET", "reviews/"+rev.ShortCode+"/replies", "", 200))
	if len(replies.Items) != 1 || !replies.Items[0].TeacherReply || replies.Items[0].TeacherID != teacherID || !replies.Items[0].Signed {
		t.Fatalf("expected official signed teacher reply: %+v", replies.Items)
	}

	// Delete teacher note works.
	member.do("DELETE", "schools/east/courses/"+course.ShortCode+"/teacher-notes", "", 204)
	if len(decode[reviews.TeacherNotesResponse](t, root.do("GET", "schools/east/courses/"+course.ShortCode+"/teacher-notes", "", 200)).Items) != 0 {
		t.Fatal("expected teacher note soft-deleted")
	}

	// Re-create note and finalize account closure -> note deleted & teacher_reply hidden with closure history!
	member.do("PUT", "schools/east/courses/"+course.ShortCode+"/teacher-notes", `{"assessment":"Will close"}`, 200)
	member.do("POST", "profile/closure", "", 200)
	if _, err := owner.Exec(t.Context(), `UPDATE identity.users SET closure_effective_at=now()-interval '1 second' WHERE id=$1`, mPrincipal.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := api.FinalizeExpiredClosures(t.Context()); err != nil || n != 1 {
		t.Fatalf("finalize closure: n=%d err=%v", n, err)
	}
	if len(decode[reviews.TeacherNotesResponse](t, root.do("GET", "schools/east/courses/"+course.ShortCode+"/teacher-notes", "", 200)).Items) != 0 {
		t.Fatal("expected teacher notes cleaned on closure")
	}
	if len(decode[reviews.ReviewReplyPage](t, root.do("GET", "reviews/"+rev.ShortCode+"/replies", "", 200)).Items) != 0 {
		t.Fatal("expected official teacher reply hidden on closure")
	}
	hist := decode[[]reviews.ReviewHistoryEntry](t, root.do("GET", "admin/reviews/"+rep.ID+"/history", "", 200))
	if len(hist) == 0 || hist[0].ChangeOrigin != "closure" {
		t.Fatalf("expected closure history entry on hidden teacher reply, got %+v", hist)
	}
}

func TestR1aCommunityExtensionAndAvailabilitySync(t *testing.T) {
	t.Parallel()
	extID := "01999999-9999-7000-8000-000000000777"
	ce := &mockCommunityExt{
		cap:       "test.comm.ext",
		channel:   CommunityChannelSpec{Zone: "square", Channel: "ext_events", LabelKey: "community.channel.ext_events", LinkedKinds: []string{"ext_event"}},
		validIDs:  map[string]bool{extID: true},
		available: map[string]bool{extID: true},
	}
	api, _ := testAPI(t, Config{DevSeed: true, LocalAuth: true}, ce)
	root, member := client{t: t, api: api}, client{t: t, api: api}
	root.login("admin")
	root.do("POST", "auth/consents", defaultConsentsBody, 200)
	member.login("member")
	member.do("POST", "auth/consents", defaultConsentsBody, 200)

	// Extension channels are exposed via /api/v1/schools/east/community/meta.
	meta := decode[community.CommunityMeta](t, member.do("GET", "schools/east/community/meta", "", 200))
	if len(meta.ExtensionChannels) != 1 || meta.ExtensionChannels[0].Channel != "ext_events" {
		t.Fatalf("unexpected extension channels in meta: %+v", meta.ExtensionChannels)
	}

	// Post linked to ext_event succeeds and hydrates linked_card.
	body := fmt.Sprintf(`{"zone":"square","channel":"ext_events","title":"Event discussion","body":"Great talk","linked_kind":"ext_event","linked_id":%q}`, extID)
	created := decode[community.CommunityReceipt](t, member.do("POST", posts, body, 200))
	detail := decode[community.CommunityPost](t, root.do("GET", "community/posts/"+created.Code, "", 200))
	if detail.LinkedCard == nil || detail.LinkedCard.Code != "EXT-001" || !detail.LinkedCard.Available {
		t.Fatalf("expected hydrated LinkedCard: %+v", detail.LinkedCard)
	}

	// SyncCommunityExtLinkAvailability(false) hides from public feed and returns unavailable skeleton for non-author!
	ce.available[extID] = false
	if err := pgx.BeginFunc(t.Context(), api.Pool(), func(tx pgx.Tx) error {
		return SyncCommunityExtLinkAvailability(t.Context(), tx, "ext_event", extID, false)
	}); err != nil {
		t.Fatal(err)
	}
	feed := decode[community.CommunityPage[community.CommunityPost]](t, root.do("GET", posts+"?zone=square&channel=ext_events", "", 200))
	if len(feed.Items) != 0 {
		t.Fatalf("expected hidden post in feed when linked_ext_available=false, got %+v", feed.Items)
	}
	unavail := root.do("GET", "community/posts/"+created.Code, "", 200)
	if !strings.Contains(unavail.Body.String(), `"unavailable_reason":"linked_target_unavailable"`) || strings.Contains(unavail.Body.String(), "Great talk") {
		t.Fatalf("expected unavailable skeleton for non-author, got %s", unavail.Body.String())
	}
}

func TestR1aFeedbackMailUnknownNoDoubleSendAndOverviewAndOpenData(t *testing.T) {
	t.Parallel()
	mailHook := &mockFeedbackMailExt{cap: "test.feedback.mail", state: "unknown"}
	ovExt := &mockOverviewExt{cap: "test.overview", cards: []OverviewCard{{Key: "ext.pending", Count: 7, RoutePath: "/ext", Danger: true}}}
	openExt := &mockOpenDataExt{cap: "test.opendata", scope: OpenScopeSpec{Scope: "ext_data:read", ClientCredentials: true}}

	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true}, mailHook, ovExt, openExt)
	root, member := client{t: t, api: api}, client{t: t, api: api}
	root.login("admin")
	root.do("POST", "auth/consents", defaultConsentsBody, 200)
	mPrincipal := member.login("member")
	member.do("POST", "auth/consents", defaultConsentsBody, 200)

	// 1. Ingest inbound email feedback ticket (idempotent on DedupeKey).
	tid1, created1, err := IngestFeedbackEmail(t.Context(), api, FeedbackEmailInbound{
		DedupeKey:         "imap-msg-001",
		SenderEmail:       "student@example.edu",
		ExternalMessageID: "<msg001@example.edu>",
		AuthResults:       "spf=pass dkim=pass",
		Category:          "general",
		Subject:           "Need help",
		Body:              "Cannot login",
		ReceivedAt:        time.Now().UTC(),
	})
	if err != nil || !created1 || tid1 == "" {
		t.Fatalf("ingest email failed: id=%q created=%v err=%v", tid1, created1, err)
	}
	tid2, created2, err := IngestFeedbackEmail(t.Context(), api, FeedbackEmailInbound{
		DedupeKey: "imap-msg-001", SenderEmail: "student@example.edu", Subject: "Dup", Body: "Dup", ReceivedAt: time.Now().UTC(),
	})
	if err != nil || created2 || tid2 != tid1 {
		t.Fatalf("expected dedup on email ingest: id=%q created=%v err=%v", tid2, created2, err)
	}

	// 2. Admin reply when FeedbackMailHook returns "unknown" MUST NOT double-send on Idempotency-Key replay!
	idemKey := "feedback-reply-idem-001"
	root.headers = map[string]string{"Idempotency-Key": idemKey}
	reply1 := decode[feedback.FeedbackMessage](t, root.do("POST", "admin/feedback/tickets/"+tid1+"/replies", `{"body":"We are looking into this"}`, 200))
	if reply1.DeliveryState != "unknown" {
		t.Fatalf("expected unknown delivery_state, got %+v", reply1)
	}
	reply2 := decode[feedback.FeedbackMessage](t, root.do("POST", "admin/feedback/tickets/"+tid1+"/replies", `{"body":"We are looking into this"}`, 200))
	root.headers = nil
	if reply2.ID != reply1.ID || reply2.DeliveryState != "unknown" {
		t.Fatalf("expected idempotent replay without re-creating message: %+v", reply2)
	}
	if mailHook.calls != 1 {
		t.Fatalf("FeedbackMailHook MUST NOT be invoked twice on unknown replay, calls=%d", mailHook.calls)
	}

	// 3. Admin Overview Dashboard aggregates core counts + OverviewProvider custom cards.
	ov := decode[overview.OverviewResponse](t, root.do("GET", "admin/overview", "", 200))
	foundExtCard, foundFeedbackCard := false, false
	for _, c := range ov.Cards {
		if c.Key == "ext.pending" && c.Count == 7 && c.Danger {
			foundExtCard = true
		}
		if c.Key == "feedback.open" && c.Count >= 1 {
			foundFeedbackCard = true
		}
	}
	if !foundExtCard || !foundFeedbackCard || ov.OldestPendingAt == nil {
		t.Fatalf("unexpected overview dashboard: %+v", ov)
	}

	// 4. OpenDataProvider custom scope + route with shared Bearer & quota check.
	root.do("PUT", "admin/policies/open_platform.app_approval_required", `{"school":"","value":false,"expected_revision":0}`, 200)
	createdApp := decode[struct {
		ID           string `json:"id"`
		ClientID     string `json:"client_id"`
		ClientSecret string `json:"client_secret"`
	}](t, member.do("POST", "me/developer-apps", `{"name":"Ext Client","client_type":"confidential","allowed_scopes":["ext_data:read"],"grant_types":["client_credentials"]}`, 200))
	form := url.Values{"grant_type": {"client_credentials"}, "scope": {"ext_data:read"}}
	tokReq := httptest.NewRequest(http.MethodPost, "/api/v1/oauth/token", strings.NewReader(form.Encode()))
	tokReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tokReq.SetBasicAuth(createdApp.ClientID, createdApp.ClientSecret)
	tokRec := httptest.NewRecorder()
	api.ServeHTTP(tokRec, tokReq)
	if tokRec.Code != 200 {
		t.Fatalf("token exchange failed: %d %s", tokRec.Code, tokRec.Body.String())
	}
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(tokRec.Body.Bytes(), &tok)
	extReq := httptest.NewRequest(http.MethodGet, "/api/v1/open/ext-ping", nil)
	extReq.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	extRec := httptest.NewRecorder()
	api.ServeHTTP(extRec, extReq)
	if extRec.Code != 200 || !strings.Contains(extRec.Body.String(), createdApp.ClientID) {
		t.Fatalf("open ext route failed: %d %s", extRec.Code, extRec.Body.String())
	}

	// 5. ReadAccountCoreSummary reads cross-domain counts.
	var summary AccountCoreSummary
	if err := pgx.BeginFunc(t.Context(), api.Pool(), func(tx pgx.Tx) error {
		var err error
		summary, err = ReadAccountCoreSummary(t.Context(), tx, mPrincipal.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if summary.UserID != mPrincipal.ID || summary.Username != "member" || summary.ActiveSessionCount < 1 {
		t.Fatalf("unexpected account core summary: %+v", summary)
	}
	_ = owner
}

func TestR1aFeedbackMailUnconfiguredReturns503(t *testing.T) {
	t.Parallel()
	// Zero FeedbackMailHook registered -> replying to email ticket returns 503 cleanly.
	api, _ := testAPI(t, Config{DevSeed: true, LocalAuth: true})
	root := client{t: t, api: api}
	root.login("admin")
	root.do("POST", "auth/consents", defaultConsentsBody, 200)
	tid, created, err := IngestFeedbackEmail(t.Context(), api, FeedbackEmailInbound{
		DedupeKey: "imap-no-hook", SenderEmail: "u@example.edu", Subject: "Hi", Body: "Help", ReceivedAt: time.Now().UTC(),
	})
	if err != nil || !created {
		t.Fatal(err)
	}
	w := root.do("POST", "admin/feedback/tickets/"+tid+"/replies", `{"body":"Reply"}`, 503)
	if decode[Problem](t, w).Status != 503 {
		t.Fatalf("expected 503 when FeedbackMailHook not configured, got %s", w.Body.String())
	}
	// Verify the transaction rolled back cleanly (no stuck sending message).
	det := decode[feedback.AdminFeedbackDetail](t, root.do("GET", "admin/feedback/tickets/"+tid, "", 200))
	if len(det.Messages) != 1 {
		t.Fatalf("expected only initial inbound message, got %d", len(det.Messages))
	}
	_ = appcore.GlobalScope
}
