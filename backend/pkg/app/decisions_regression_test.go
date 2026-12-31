package app

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/StuHelper/stuhelper/backend/internal/domains/groups"
)

type schoolEligibilityExt struct {
	mu      sync.Mutex
	blocked map[string]bool
}

func (*schoolEligibilityExt) Capability() string { return "test.school_eligibility" }
func (e *schoolEligibilityExt) Register(a *API)  { a.RegisterEligibilityHook(e) }
func (e *schoolEligibilityExt) CheckEligibility(_ context.Context, in EligibilityInput) (EligibilityDecision, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if in.Action == "content.enter" && e.blocked[in.School] {
		return EligibilityDecision{Allowed: false, MissingConditions: []string{"school_access"}}, nil
	}
	return EligibilityDecision{Allowed: true}, nil
}

func TestBossDecisionsRegressions(t *testing.T) {
	t.Parallel()
	elig := &schoolEligibilityExt{blocked: map[string]bool{}}
	api, owner := testAPI(t, Config{DevSeed: true, LocalAuth: true}, elig)
	root := client{t: t, api: api}
	root.login("admin")
	root.do("POST", "auth/consents", defaultConsentsBody, 200)
	member := client{t: t, api: api}
	member.login("member")
	member.do("POST", "auth/consents", defaultConsentsBody, 200)
	other, _ := addLocalUser(t, owner, api, "group_peer", "Group Peer")

	// H-07 & H-23: Archived group sole owner can leave even with member_count > 1,
	// and hiding + restoring/approving appeal of an archived group returns to 'archived'.
	t.Run("H07_H23_archived_group_leave_and_restore", func(t *testing.T) {
		root, member, other := root, member, other
		root.t, member.t, other.t = t, t, t
		mod2, _ := addLocalUser(t, owner, api, "group_mod2", "Group Mod 2")
		mod2.t = t
		modRole := root.createRole("group_appeal_mod", "moderation.decide")
		root.grant("group_mod2", modRole, `,"module":"groups"`)

		g := decode[groups.Group](t, member.do("POST", "schools/east/groups", `{
			"kind":"study","name":"Archived Study Group","description":"Desc","join_mode":"open","visibility":"school","member_limit":50
		}`, 200))
		other.do("POST", "groups/"+g.ID+"/join", `{}`, 200)

		// Owner archives the published group.
		arch := decode[groups.GroupReceipt](t, member.do("PATCH", "groups/"+g.ID, `{"expected_revision":1,"archive":true}`, 200))
		if arch.State != "archived" {
			t.Fatalf("expected archived, got %+v", arch)
		}

		// H-23 (appeal path): Admin hides archived group (super_admin omits reason!),
		// owner appeals, another moderator approves -> must return to 'archived', NOT 'published'!
		hidden := decode[groups.GroupReceipt](t, root.do("POST", "admin/groups/"+g.ID+"/moderate",
			fmt.Sprintf(`{"expected_revision":%d,"action":"hide"}`, arch.Revision), 200))
		if hidden.State != "hidden" {
			t.Fatalf("expected hidden, got %+v", hidden)
		}
		appeal := decode[groups.GroupReceipt](t, member.do("POST", "groups/"+g.ID+"/report",
			`{"kind":"appeal","reason":"Please restore archived record"}`, 200))
		mod2.do("POST", decisionPath(appeal.Task), `{"expected_revision":1,"action":"approve","reason":"restore archive"}`, 200)
		afterAppeal := decode[groups.Group](t, root.do("GET", "admin/groups/"+g.ID, "", 200))
		if afterAppeal.State != "archived" {
			t.Fatalf("H-23 appeal restore expected archived, got %+v", afterAppeal)
		}

		// H-23 (direct admin restore path): Hide again -> direct restore -> stays 'archived'.
		hidden2 := decode[groups.GroupReceipt](t, root.do("POST", "admin/groups/"+g.ID+"/moderate",
			fmt.Sprintf(`{"expected_revision":%d,"action":"hide"}`, afterAppeal.Revision), 200))
		restored := decode[groups.GroupReceipt](t, root.do("POST", "admin/groups/"+g.ID+"/moderate",
			fmt.Sprintf(`{"expected_revision":%d,"action":"restore"}`, hidden2.Revision), 200))
		if restored.State != "archived" {
			t.Fatalf("H-23 direct restore expected archived, got %+v", restored)
		}

		// H-07: Sole owner of archived group with member_count=2 can leave directly without 409.
		left := decode[groups.GroupReceipt](t, member.do("POST", "groups/"+g.ID+"/leave", `{}`, 200))
		if left.State != "archived" {
			t.Fatalf("H-07 archived sole owner leave expected state archived, got %+v", left)
		}
	})

	// H-26: Recent courses visit enforces content.enter, list filters by accessible schools, delete remains open.
	t.Run("H26_recent_courses_permission_boundary", func(t *testing.T) {
		root, member := root, member
		root.t, member.t = t, t
		eastCourses := decode[catalog.CoursesPage](t, member.do("GET", "schools/east/courses", "", 200)).Items
		if len(eastCourses) == 0 {
			t.Fatal("missing east courses")
		}
		member.do("POST", "schools/east/courses/"+eastCourses[0].ShortCode+"/visit", "", 200)
		before := decode[[]catalog.RecentCourse](t, member.do("GET", "me/recent-courses", "", 200))
		if len(before) != 1 || before[0].School != "east" {
			t.Fatalf("expected 1 recent course in east, got %+v", before)
		}

		elig.mu.Lock()
		elig.blocked["east"] = true
		elig.mu.Unlock()
		defer func() {
			elig.mu.Lock()
			elig.blocked["east"] = false
			elig.mu.Unlock()
		}()

		// Visit is blocked by content.enter eligibility.
		member.do("POST", "schools/east/courses/"+eastCourses[0].ShortCode+"/visit", "", 403)
		// Listing filters out inaccessible school (both unfiltered and explicit ?school=east).
		if got := decode[[]catalog.RecentCourse](t, member.do("GET", "me/recent-courses", "", 200)); len(got) != 0 {
			t.Fatalf("expected blocked school filtered from recent courses, got %+v", got)
		}
		if got := decode[[]catalog.RecentCourse](t, member.do("GET", "me/recent-courses?school=east", "", 200)); len(got) != 0 {
			t.Fatalf("expected blocked ?school=east filtered, got %+v", got)
		}
		// Clear endpoint remains available.
		member.do("DELETE", "me/recent-courses", "", 204)
	})

	// H-27: Popularity ranking window includes exact N natural days (including today, Asia/Shanghai).
	t.Run("H27_popular_window_exact_natural_days", func(t *testing.T) {
		root, member := root, member
		root.t, member.t = t, t
		courses := decode[catalog.CoursesPage](t, member.do("GET", "schools/east/courses", "", 200)).Items
		if len(courses) < 2 {
			t.Fatal("need at least 2 seeded east courses")
		}
		var sid string
		if err := owner.QueryRow(t.Context(), `SELECT id::text FROM core.schools WHERE slug='east'`).Scan(&sid); err != nil {
			t.Fatal(err)
		}
		// Configure window_days=3, min_samples=1, view_weight=1 (super_admin omits reason).
		root.do("PUT", "admin/search/heat-weights", `{
			"expected_revision":1,"view_weight":1,"favorite_weight":1,"review_weight":1,"interaction_weight":1,"window_days":3,"min_samples":1
		}`, 200)
		// Course 0 has activity on today - 2 (inside 3-day window: today, today-1, today-2).
		// Course 1 has activity ONLY on today - 3 (outside 3-day window; old off-by-one included it!).
		if _, err := owner.Exec(t.Context(), `DELETE FROM core.target_daily_activity WHERE school_id=$1`, sid); err != nil {
			t.Fatal(err)
		}
		if _, err := owner.Exec(t.Context(), `
			INSERT INTO core.target_daily_activity(school_id,target_kind,target_id,day,views) VALUES
				($1,'course',$2,(now() AT TIME ZONE 'Asia/Shanghai')::date - 2, 10),
				($1,'course',$3,(now() AT TIME ZONE 'Asia/Shanghai')::date - 3, 99)
		`, sid, courses[0].ID, courses[1].ID); err != nil {
			t.Fatal(err)
		}
		if err := sqlc.New(api.Pool()).RefreshPopularRankings(t.Context()); err != nil {
			t.Fatal(err)
		}
		pop := decode[catalog.PopularResponse](t, member.do("GET", "schools/east/search/popular?kind=course", "", 200))
		if len(pop.Items) != 1 || pop.Items[0].ID != courses[0].ID {
			t.Fatalf("H-27 expected only today-2 course %s in 3-day window, got %+v", courses[0].ID, pop.Items)
		}
	})

	// H-47: Closure status returns effective account.closure_cooling_days.
	t.Run("H47_closure_status_cooling_days", func(t *testing.T) {
		root, member := root, member
		root.t, member.t = t, t
		type closureResp struct {
			Status      string `json:"status"`
			CoolingDays int    `json:"cooling_days"`
		}
		got := decode[closureResp](t, member.do("GET", "profile/closure", "", 200))
		if got.Status != "active" || got.CoolingDays != 15 {
			t.Fatalf("expected default cooling_days=15, got %+v", got)
		}
		root.do("PUT", "admin/policies/account.closure_cooling_days", `{"school":"","value":21,"expected_revision":0}`, 200)
		updated := decode[closureResp](t, member.do("GET", "profile/closure", "", 200))
		if updated.CoolingDays != 21 {
			t.Fatalf("expected updated cooling_days=21, got %+v", updated)
		}
	})
}
