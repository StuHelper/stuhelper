package appcore

import (
	"strings"
	"testing"
)

func TestSchoolScopedNotificationTarget(t *testing.T) {
	const target = "campus_event"
	for _, invalid := range []string{"", "*", "a", "1event", "Event", "campus.event", "campus-event", "event ", strings.Repeat("a", 65)} {
		if err := RegisterSchoolScopedNotificationTarget(invalid); err == nil {
			t.Fatalf("accepted target %q", invalid)
		}
	}
	if err := RegisterSchoolScopedNotificationTarget(target); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		notificationRegistryMu.Lock()
		defer notificationRegistryMu.Unlock()
		delete(schoolScopedNotificationTargets, target)
		delete(notificationTitles, "campus.verified")
	})
	if err := RegisterSchoolScopedNotificationTarget(target); err == nil {
		t.Fatal("accepted duplicate target")
	}
	if err := RegisterNotificationTitle("campus.verified", "verification", "business"); err != nil {
		t.Fatal(err)
	}

	scope := NotificationParams{School: "*", RoleCode: "campus.admin", Module: "catalog"}
	for _, tc := range []struct {
		title, kind, school string
		want                NotificationParams
	}{
		{"content.approved", target, "east-1", NotificationParams{School: "east-1"}},
		{"content.rejected", target, strings.Repeat("x", 48), NotificationParams{School: strings.Repeat("x", 48)}},
		{"content.approved", target, "*", NotificationParams{}},
		{"content.approved", target, "", NotificationParams{}},
		{"content.approved", target, "Xx", NotificationParams{}},
		{"content.approved", target, "x", NotificationParams{}},
		{"content.approved", target, "bad_school", NotificationParams{}},
		{"content.approved", target, strings.Repeat("x", 49), NotificationParams{}},
		{"content.approved", "other_event", "east-1", NotificationParams{}},
		{"content.approved", "review", "east-1", NotificationParams{}},
		{"teacher_homepage.request_approved", "teacher_homepage", "east-1", NotificationParams{}},
		{"system.role_granted", "role_binding", "*", scope},
		{"campus.verified", target, "*", scope},
	} {
		ev := NotificationEvent{
			ActorID: "actor", SourceModule: "campus", TargetID: "01999999-9999-7000-8000-000000000001",
			TitleKey: tc.title, TargetKind: tc.kind, ReasonCode: "spam", Params: scope,
		}
		ev.Params.School = tc.school
		if err := ev.Normalize(); err != nil || ev.ActorID != "" || ev.Params != tc.want || ev.ReasonCode != "spam" {
			t.Fatalf("%+v: first normalization %+v, error %v", tc, ev, err)
		}
		first := ev
		if err := ev.Normalize(); err != nil || ev != first {
			t.Fatalf("%+v: second normalization %+v, error %v", tc, ev, err)
		}
	}
	ev := NotificationEvent{SourceModule: "campus", TargetKind: target, TargetID: "01999999-9999-7000-8000-000000000001", TitleKey: "notifications.content.approved"}
	if err := ev.Normalize(); err == nil {
		t.Fatal("accepted three-part title key")
	}
}
