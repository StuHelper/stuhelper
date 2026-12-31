package catalog

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
)

func TestEmptyScheduleICS(t *testing.T) {
	tb := &Timetable{WeekOneStart: "2026-03-02", Timezone: "Asia/Shanghai", Periods: []TimetablePeriod{{Number: 1, Start: "08:00", End: "08:45"}}}
	b, err := BuildScheduleICS("member", nil, tb, time.Now())
	if err != nil || !strings.HasPrefix(string(b), "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:") || !strings.HasSuffix(string(b), "\r\nEND:VCALENDAR\r\n") || strings.Contains(string(b), "VEVENT") {
		t.Fatal(string(b), err)
	}
	if _, err = BuildScheduleICS("member", nil, nil, time.Now()); err != ErrScheduleIncomplete {
		t.Fatal(err)
	}
}

func TestHomepageBodyContactMasking(t *testing.T) {
	p := &sqlc.GetEffectiveTeacherHomepageProfileRow{Name: "T", BiographyHtml: "<p>Write to <em>a&#64;faculty.example</em></p>", ResearchHtml: "<p>Lab <b>010-82310001</b></p>"}
	al := loadedAllowlist{FieldsCustomized: true, AllowedFields: []HomepageFieldSelector{{Field: "name"}, {Field: "biography"}, {Field: "research"}}}
	ctrl := loadedControls{PageVisibility: "visible"}
	masked := renderTeacherHomepage("east", "1000000001", p, nil, ctrl, al, false)
	if !masked.ContactsAvailable || masked.Profile == nil || strings.Contains(masked.Profile.BiographyHTML, "faculty") || strings.Contains(masked.Profile.ResearchHTML, "82310001") || !strings.Contains(masked.Profile.BiographyHTML, "Write to <em>***</em>") {
		t.Fatalf("%+v", masked.Profile)
	}
	visible := renderTeacherHomepage("east", "1000000001", p, nil, ctrl, al, true)
	if visible.Profile.BiographyHTML != p.BiographyHtml || visible.Profile.ResearchHTML != p.ResearchHtml {
		t.Fatalf("%+v", visible)
	}
	ctrl.Rules = []HomepageFieldRule{{Field: HomepageFieldSelector{Field: "email"}, Hidden: true}, {Field: HomepageFieldSelector{Field: "phone"}, Hidden: true}}
	hidden := renderTeacherHomepage("east", "1000000001", p, nil, ctrl, al, true)
	if hidden.ContactsAvailable || strings.Contains(hidden.Profile.BiographyHTML, "faculty") || strings.Contains(hidden.Profile.ResearchHTML, "82310001") {
		t.Fatalf("%+v", hidden)
	}
}

func TestHomepageModerationAndWorkerLimits(t *testing.T) {
	if timeout := (&runTeacherHomepageRefreshWorker{}).Timeout(nil); timeout <= 30*time.Minute {
		t.Fatal(timeout)
	}
	actor := appcore.Session{}
	actor.Grants = []appcore.Grant{{Permission: teacherHomepageRead, Scope: appcore.Scope{School: "east", Campus: "main", Module: "teacher_homepage", GroupID: "*"}}}
	for _, school := range []string{"", "east"} {
		cards, oldest, err := (&Extension{}).OverviewCards(t.Context(), nil, actor, school)
		if err != nil || len(cards) > 0 || oldest != nil {
			t.Fatal(cards, oldest, err)
		}
	}
	rules := make([]HomepageFieldRule, 256)
	for i := range rules {
		rules[i] = HomepageFieldRule{Field: HomepageFieldSelector{Field: "fields", Label: fmt.Sprint(i)}, Hidden: true}
	}
	if merged, err := mergeHomepageRules(rules, rules[:1]); err != nil || len(merged) != 256 {
		t.Fatal(len(merged), err)
	}
	if _, err := mergeHomepageRules(rules, []HomepageFieldRule{{Field: HomepageFieldSelector{Field: "phone"}, Hidden: true}}); err == nil {
		t.Fatal("accepted 257 distinct rules")
	}
}

func TestComplaintRevisionIgnoresFetchButTracksContent(t *testing.T) {
	first := homepageDisplayRevision("aaaa", 1, 2)
	if first <= 0 || first != homepageDisplayRevision("aaaa", 1, 2) {
		t.Fatal("same inputs changed revision")
	}
	if first == homepageDisplayRevision("bbbb", 1, 2) || first == homepageDisplayRevision("aaaa", 2, 2) || first == homepageDisplayRevision("aaaa", 1, 3) {
		t.Fatal("content/control/allowlist change did not advance display revision")
	}
}
