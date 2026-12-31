package catalog

import (
	"bytes"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/emersion/go-ical"
)

func TestParseSchedule(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in      string
		wantNil bool
		weekday int16
		start   int16
		end     int16
		weeks   []int16
	}{
		{in: "周一 第1-2节 第1-4周", weekday: 1, start: 1, end: 2, weeks: []int16{1, 2, 3, 4}},
		{in: "周三 第3节 第1-6周(单)", weekday: 3, start: 3, end: 3, weeks: []int16{1, 3, 5}},
		{in: "周日 第5-6节 第2-8周（双）", weekday: 7, start: 5, end: 6, weeks: []int16{2, 4, 6, 8}},
		{in: "周天 第7-8节 第1-2,5,7-8周", weekday: 7, start: 7, end: 8, weeks: []int16{1, 2, 5, 7, 8}},
		{in: "自由安排时间", wantNil: true},
		{in: "周一 第4-2节 第1-4周", wantNil: true},
		{in: "周一 第1-2节 第5-3周", wantNil: true},
	}
	for _, tc := range cases {
		got := ParseSchedule(tc.in)
		if tc.wantNil {
			if got != nil {
				t.Fatalf("ParseSchedule(%q) = %+v, want nil", tc.in, got)
			}
			continue
		}
		if got == nil {
			t.Fatalf("ParseSchedule(%q) = nil", tc.in)
		}
		if got.Weekday != tc.weekday || got.StartPeriod != tc.start || got.EndPeriod != tc.end || !slices.Equal(got.Weeks, tc.weeks) {
			t.Fatalf("ParseSchedule(%q) = %+v, want (%d,%d,%d,%v)", tc.in, got, tc.weekday, tc.start, tc.end, tc.weeks)
		}
	}
}

func TestBuildScheduleICSRoundTrip(t *testing.T) {
	t.Parallel()
	w1, s1, e1 := int16(1), int16(1), int16(2)
	w3, s3, e3 := int16(3), int16(3), int16(4)
	classID := "01950000-0000-7000-8000-000000000010"
	tb := &Timetable{
		SchoolID:     "01950000-0000-7000-8000-000000000001",
		TermID:       "01950000-0000-7000-8000-000000000002",
		WeekOneStart: "2026-03-02", // Monday
		Timezone:     "Asia/Shanghai",
		Periods: []TimetablePeriod{
			{Number: 1, Start: "08:00", End: "08:45"},
			{Number: 2, Start: "08:55", End: "09:40"},
			{Number: 3, Start: "10:00", End: "10:45"},
			{Number: 4, Start: "10:55", End: "11:40"},
		},
		Revision: 1,
	}
	items := []ScheduleItem{
		{
			Enrollment: UserEnrollment{
				SchoolID: tb.SchoolID,
				TermID:   tb.TermID,
				ClassID:  &classID,
				Teachers: []TeacherRef{{Name: "张教授"}},
			},
			CourseName: "高等数学（上）, 线性代数; 微积分",
			ClassName:  "01班",
			Meetings: []ClassSchedule{
				{
					ID:          "m1",
					Weekday:     &w1,
					StartPeriod: &s1,
					EndPeriod:   &e1,
					Weeks:       []int16{1, 3}, // odd weeks
					Location:    "主楼A101, 东区; 二层\n报告厅",
				},
				{
					ID:          "m2",
					Weekday:     &w3,
					StartPeriod: &s3,
					EndPeriod:   &e3,
					Weeks:       []int16{2, 4}, // even weeks
					Location:    "教学楼B202",
				},
			},
			Timetable: tb,
		},
	}

	now := time.Date(2026, 2, 20, 12, 0, 0, 0, time.UTC)
	raw1, err := BuildScheduleICS("user-1", items, tb, now)
	if err != nil {
		t.Fatalf("BuildScheduleICS failed: %v", err)
	}
	// Replacing an identical timetable allocates fresh meeting IDs.
	items[0].Meetings[0].ID = "replacement-1"
	items[0].Meetings[1].ID = "replacement-2"
	raw2, err := BuildScheduleICS("user-1", items, tb, now)
	if err != nil {
		t.Fatalf("second BuildScheduleICS failed: %v", err)
	}
	if !bytes.Equal(raw1, raw2) {
		t.Fatal("expected deterministic ICS bytes for identical input")
	}

	cal, err := ical.NewDecoder(bytes.NewReader(raw1)).Decode()
	if err != nil {
		t.Fatalf("ical decode failed: %v\n%s", err, string(raw1))
	}
	if v, _ := cal.Props.Text(ical.PropVersion); v != "2.0" {
		t.Fatalf("VERSION=%q, want 2.0", v)
	}
	if cs, _ := cal.Props.Text(ical.PropCalendarScale); cs != "GREGORIAN" {
		t.Fatalf("CALSCALE=%q, want GREGORIAN", cs)
	}
	events := cal.Events()
	if len(events) != 4 {
		t.Fatalf("got %d events, want 4", len(events))
	}

	// Verify first event (Week 1 Monday 2026-03-02 08:00-09:40 Asia/Shanghai => 00:00-01:40 UTC)
	ev0 := events[0]
	summary, err := ev0.Props.Text(ical.PropSummary)
	if err != nil || summary != "高等数学（上）, 线性代数; 微积分" {
		t.Fatalf("summary=%q err=%v", summary, err)
	}
	locText, err := ev0.Props.Text(ical.PropLocation)
	if err != nil || locText != "主楼A101, 东区; 二层\n报告厅" {
		t.Fatalf("location=%q err=%v", locText, err)
	}
	dtStart, err := ev0.DateTimeStart(time.UTC)
	if err != nil || !dtStart.Equal(time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("DTSTART=%v err=%v", dtStart, err)
	}
	dtEnd, err := ev0.DateTimeEnd(time.UTC)
	if err != nil || !dtEnd.Equal(time.Date(2026, 3, 2, 1, 40, 0, 0, time.UTC)) {
		t.Fatalf("DTEND=%v err=%v", dtEnd, err)
	}
	uids := map[string]bool{}
	for _, ev := range events {
		uid, _ := ev.Props.Text(ical.PropUID)
		if uid == "" || uids[uid] {
			t.Fatalf("invalid or duplicate UID %q", uid)
		}
		uids[uid] = true
	}
}

func TestBuildScheduleICSIncompleteErrors(t *testing.T) {
	t.Parallel()
	tb := &Timetable{
		SchoolID:     "01950000-0000-7000-8000-000000000001",
		TermID:       "01950000-0000-7000-8000-000000000002",
		WeekOneStart: "2026-03-02",
		Timezone:     "America/New_York",
		Periods: []TimetablePeriod{
			{Number: 1, Start: "02:15", End: "02:45"}, // hits US spring-forward gap on Sunday 2026-03-08!
		},
		Revision: 1,
	}

	// 1. Missing timetable
	if _, err := BuildScheduleICS("u1", nil, nil, time.Now()); !errors.Is(err, ErrScheduleIncomplete) {
		t.Fatalf("missing timetable: got %v, want ErrScheduleIncomplete", err)
	}

	// 2. Unresolved meeting (weekday nil)
	unresolved := []ScheduleItem{{
		CourseName: "Seminar",
		Meetings:   []ClassSchedule{{ID: "u1", TimeText: "待定"}},
		Timetable:  tb,
	}}
	if _, err := BuildScheduleICS("u1", unresolved, tb, time.Now()); !errors.Is(err, ErrScheduleIncomplete) {
		t.Fatalf("unresolved meeting: got %v, want ErrScheduleIncomplete", err)
	}

	// 3. DST spring-forward gap (Sunday of week 1 = 2026-03-08 02:15 America/New_York does not exist)
	sun, p1 := int16(7), int16(1)
	dstGap := []ScheduleItem{{
		CourseName: "DST Gap Class",
		Meetings: []ClassSchedule{{
			ID: "gap1", Weekday: &sun, StartPeriod: &p1, EndPeriod: &p1, Weeks: []int16{1},
		}},
		Timetable: tb,
	}}
	if _, err := BuildScheduleICS("u1", dstGap, tb, time.Now()); !errors.Is(err, ErrScheduleIncomplete) {
		t.Fatalf("DST gap: got %v, want ErrScheduleIncomplete", err)
	}

	// 4. DST fall-back fold (Sunday 2026-11-01 01:30 America/New_York occurs twice)
	tbFold := &Timetable{
		SchoolID:     tb.SchoolID,
		TermID:       tb.TermID,
		WeekOneStart: "2026-10-26", // Monday before 2026-11-01
		Timezone:     "America/New_York",
		Periods:      []TimetablePeriod{{Number: 1, Start: "01:15", End: "01:45"}},
		Revision:     1,
	}
	dstFold := []ScheduleItem{{
		CourseName: "DST Fold Class",
		Meetings: []ClassSchedule{{
			ID: "fold1", Weekday: &sun, StartPeriod: &p1, EndPeriod: &p1, Weeks: []int16{1},
		}},
		Timetable: tbFold,
	}}
	if _, err := BuildScheduleICS("u1", dstFold, tbFold, time.Now()); !errors.Is(err, ErrScheduleIncomplete) {
		t.Fatalf("DST fold: got %v, want ErrScheduleIncomplete", err)
	}
}
