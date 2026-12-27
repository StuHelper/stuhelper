package catalog

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

func nextClassRow(course, start string, meetings ...ClassSchedule) ScheduleItem {
	return ScheduleItem{
		Enrollment:      UserEnrollment{CourseID: course, ClassID: &course, TermID: start, Teachers: []TeacherRef{}},
		CourseShortCode: "short-" + course,
		Timetable: &Timetable{
			WeekOneStart: start, Timezone: "Asia/Shanghai",
			Periods: []TimetablePeriod{
				{Number: 1, Start: "07:00", End: "07:45"},
				{Number: 2, Start: "08:00", End: "08:45"},
				{Number: 3, Start: "09:00", End: "09:45"},
			},
		},
		Meetings: meetings,
	}
}

func nextMeeting(id string, weekday, period int16, weeks ...int16) ClassSchedule {
	return ClassSchedule{ID: id, Weekday: &weekday, StartPeriod: &period, EndPeriod: &period, Weeks: weeks}
}

func TestNextClassDayProjection(t *testing.T) {
	t.Parallel()
	const monday = "2026-03-02"
	a := nextClassRow("A", monday,
		nextMeeting("late", 1, 3, 1), nextMeeting("early", 1, 1, 1),
		nextMeeting("ongoing", 1, 2, 1), nextMeeting("tomorrow", 2, 1, 1))
	b := nextClassRow("B", monday, nextMeeting("same", 1, 2, 1), nextMeeting("tomorrow", 2, 1, 1))
	odd := nextClassRow("odd", monday, nextMeeting("odd", 1, 1, 1, 3))
	even := nextClassRow("even", monday, nextMeeting("even", 1, 1, 2, 4))
	nextTerm := nextClassRow("new", "2026-08-31", nextMeeting("first", 1, 1, 1))
	check := func(t *testing.T, got []NextLesson, want []string) {
		t.Helper()
		ids := make([]string, len(got))
		for i, v := range got {
			if v.CourseShortCode != "short-"+v.CourseID {
				t.Fatalf("incorrect short code: %+v", v)
			}
			ids[i] = fmt.Sprintf("%s%d", v.CourseID, v.StartPeriod)
		}
		if got == nil || !slices.Equal(ids, want) {
			t.Fatalf("got %+v, want %v", got, want)
		}
	}
	for _, tc := range []struct {
		name, now                        string
		rows                             []ScheduleItem
		today, tomorrow, date            string
		allToday, allTomorrow, remaining []string
	}{
		{"partial and duplicate", "2026-03-02T00:20:00Z", []ScheduleItem{b, a, b, a},
			"2026-03-02", "2026-03-03", "2026-03-02", []string{"A1", "A2", "B2", "A3"}, []string{"A1", "B1"}, []string{"A2", "B2", "A3"}},
		{"end is exclusive", "2026-03-02T01:45:00Z", []ScheduleItem{b, a},
			"2026-03-02", "2026-03-03", "2026-03-03", []string{"A1", "A2", "B2", "A3"}, []string{"A1", "B1"}, []string{"A1", "B1"}},
		{"last evening", "2026-03-03T15:59:00Z", []ScheduleItem{b, a},
			"2026-03-03", "2026-03-04", "", []string{"A1", "B1"}, nil, nil},
		{"weekend", "2026-03-07T03:00:00Z", []ScheduleItem{odd, even},
			"2026-03-07", "2026-03-08", "2026-03-09", nil, nil, []string{"even1"}},
		{"school midnight and odd week", "2026-03-15T16:00:00Z", []ScheduleItem{even, odd},
			"2026-03-16", "2026-03-17", "2026-03-16", []string{"odd1"}, nil, []string{"odd1"}},
		{"next semester", "2026-03-23T14:00:00Z", []ScheduleItem{nextTerm, odd, even},
			"2026-03-23", "2026-03-24", "2026-08-31", []string{"even1"}, nil, []string{"new1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now, err := time.Parse(time.RFC3339, tc.now)
			if err != nil {
				t.Fatal(err)
			}
			d := projectNextClassDay("user", tc.rows, now)
			if d.TimeZone != "Asia/Shanghai" || d.TodayDate != tc.today || d.TomorrowDate != tc.tomorrow || d.Reason != "" {
				t.Fatal(d)
			}
			if tc.date == "" {
				if d.State != "empty" || d.Date != nil {
					t.Fatal(d)
				}
			} else if d.State != "available" || d.Date == nil || *d.Date != tc.date {
				t.Fatal(d)
			}
			check(t, d.TodayItems, tc.allToday)
			check(t, d.TomorrowItems, tc.allTomorrow)
			check(t, d.Items, tc.remaining)
		})
	}
}

func TestNextClassDayIncomplete(t *testing.T) {
	t.Parallel()
	ended := nextClassRow("A", "2026-03-02", nextMeeting("m", 1, 1, 1))
	future := nextClassRow("B", "2026-03-02", nextMeeting("m", 2, 1, 1))
	future.Timetable.Timezone = "UTC"
	missing := ended
	missing.Timetable = nil
	for _, rows := range [][]ScheduleItem{{missing}, {{}}, {ended, future}, {future, ended}} {
		d := projectNextClassDay("user", rows, time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC))
		if d.State != "unavailable" || d.Reason != "schedule_incomplete" || d.Date != nil ||
			d.TodayItems == nil || d.TomorrowItems == nil || d.Items == nil ||
			len(d.TodayItems)+len(d.TomorrowItems)+len(d.Items) != 0 {
			t.Fatal(d)
		}
	}
}

func TestNextClassDayEventLimitIncludesEndedClasses(t *testing.T) {
	t.Parallel()
	weeks := make([]int16, 50)
	for i := range weeks {
		weeks[i] = int16(i + 1)
	}
	row := nextClassRow("A", "2026-03-02")
	for i := range maxCalendarEvents / len(weeks) {
		row.Meetings = append(row.Meetings, nextMeeting(fmt.Sprint(i), 1, 1, weeks...))
	}
	now := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	extra := nextClassRow("A", "2026-03-02", nextMeeting("0", 1, 1, 1))
	if d := projectNextClassDay("user", []ScheduleItem{row, extra}, now); d.State != "empty" {
		t.Fatal(d)
	}
	extra.Meetings[0].ID = "new"
	if d := projectNextClassDay("user", []ScheduleItem{row, extra}, now); d.Reason != "schedule_incomplete" {
		t.Fatal(d)
	}
}
