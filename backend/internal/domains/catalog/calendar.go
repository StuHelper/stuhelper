package catalog

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/emersion/go-ical"
)

var ErrScheduleIncomplete = errors.New("schedule_incomplete")

const maxCalendarEvents = 10000

type TimetablePeriod struct {
	Number int    `json:"number" minimum:"1" maximum:"30"`
	Start  string `json:"start" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$"`
	End    string `json:"end" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$"`
}

type Timetable struct {
	SchoolID     string            `json:"school_id" format:"uuid"`
	TermID       string            `json:"term_id" format:"uuid"`
	WeekOneStart string            `json:"week_one_start"`
	Timezone     string            `json:"timezone"`
	Periods      []TimetablePeriod `json:"periods" nullable:"false"`
	Revision     int32             `json:"revision"`
	UpdatedAt    *time.Time        `json:"updated_at,omitempty"`
}

type ParsedSchedule struct {
	Weekday     int16
	StartPeriod int16
	EndPeriod   int16
	Weeks       []int16
}

type CalendarOccurrence struct {
	StartPeriod, EndPeriod int16
	UID                    string
	Start                  time.Time
	End                    time.Time
	Summary                string
	Location               string
	Description            string
}

var schedulePattern = regexp.MustCompile(`^周([一二三四五六日天])\s*第([0-9]+)(?:-([0-9]+))?节\s*第([0-9]+(?:-[0-9]+)?(?:,[0-9]+(?:-[0-9]+)?)*)周(?:\(([单双])\)|（([单双])）)?$`)

// ParseSchedule parses canonical Chinese schedule strings such as
// "周一 第1-2节 第1-16周(单)" into structured fields. Returns nil when ambiguous.
func ParseSchedule(text string) *ParsedSchedule {
	m := schedulePattern.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return nil
	}
	startPeriod, err := strconv.Atoi(m[2])
	if err != nil {
		return nil
	}
	endPeriod := startPeriod
	if m[3] != "" {
		endPeriod, err = strconv.Atoi(m[3])
		if err != nil {
			return nil
		}
	}
	days := map[string]int16{"一": 1, "二": 2, "三": 3, "四": 4, "五": 5, "六": 6, "日": 7, "天": 7}
	parity := m[5]
	if parity == "" {
		parity = m[6]
	}
	var weeks []int16
	prevEnd := 0
	for _, seg := range strings.Split(m[4], ",") {
		parts := strings.Split(seg, "-")
		startWeek, err := strconv.Atoi(parts[0])
		if err != nil {
			return nil
		}
		endWeek := startWeek
		if len(parts) == 2 {
			endWeek, err = strconv.Atoi(parts[1])
			if err != nil {
				return nil
			}
		}
		if startWeek < 1 || endWeek > 60 || startWeek > endWeek || startWeek <= prevEnd {
			return nil
		}
		prevEnd = endWeek
		for w := startWeek; w <= endWeek; w++ {
			if (parity == "单" && w%2 == 0) || (parity == "双" && w%2 == 1) {
				continue
			}
			weeks = append(weeks, int16(w))
		}
	}
	out := &ParsedSchedule{
		Weekday:     days[m[1]],
		StartPeriod: int16(startPeriod),
		EndPeriod:   int16(endPeriod),
		Weeks:       weeks,
	}
	if !validParsedSchedule(out) {
		return nil
	}
	return out
}

func validParsedSchedule(v *ParsedSchedule) bool {
	if v == nil {
		return false
	}
	if v.Weekday < 1 || v.Weekday > 7 || v.StartPeriod < 1 || v.EndPeriod < v.StartPeriod || v.EndPeriod > 30 || len(v.Weeks) < 1 || len(v.Weeks) > 60 {
		return false
	}
	seen := make(map[int16]bool, len(v.Weeks))
	for _, w := range v.Weeks {
		if w < 1 || w > 60 || seen[w] {
			return false
		}
		seen[w] = true
	}
	return true
}

func validateTimetableConfig(weekOneStart, timezone string, periods []TimetablePeriod) error {
	if len(periods) < 1 || len(periods) > 30 {
		return ErrInvalid
	}
	d, err := time.Parse("2006-01-02", weekOneStart)
	if err != nil || d.Weekday() != time.Monday {
		return ErrInvalid
	}
	tz := strings.TrimSpace(timezone)
	if tz == "" || tz == "Local" || len(tz) > 64 {
		return ErrInvalid
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return ErrInvalid
	}
	lastNum := 0
	lastEnd := ""
	for _, p := range periods {
		a, e1 := time.Parse("15:04", p.Start)
		b, e2 := time.Parse("15:04", p.End)
		if e1 != nil || e2 != nil || p.Start != a.Format("15:04") || p.End != b.Format("15:04") ||
			!a.Before(b) || p.Number <= lastNum || p.Number > 30 || p.Start < lastEnd {
			return ErrInvalid
		}
		lastNum = p.Number
		lastEnd = p.End
	}
	return nil
}

// localInstant rejects DST gaps (skipped wall-clock times) and folds (ambiguous repeated wall-clock times).
func localInstant(date, clock string, loc *time.Location) (time.Time, error) {
	text := date + " " + clock
	v, err := time.ParseInLocation("2006-01-02 15:04", text, loc)
	if err != nil || v.Format("2006-01-02 15:04") != text {
		return time.Time{}, ErrScheduleIncomplete
	}
	for _, delta := range []time.Duration{-2 * time.Hour, -time.Hour, -30 * time.Minute, 30 * time.Minute, time.Hour, 2 * time.Hour} {
		if v.Add(delta).Format("2006-01-02 15:04") == text {
			return time.Time{}, ErrScheduleIncomplete
		}
	}
	return v, nil
}

func deterministicEventUID(parts ...string) string {
	h := sha256.New()
	for i, part := range parts {
		if i > 0 {
			_, _ = h.Write([]byte{0})
		}
		_, _ = h.Write([]byte(part))
	}
	return hex.EncodeToString(h.Sum(nil))[:32] + "@schedule.stuhelper"
}

func ExpandScheduleItem(userID string, row ScheduleItem) ([]CalendarOccurrence, error) {
	return expandScheduleItem(userID, row, false)
}

func expandScheduleItem(userID string, row ScheduleItem, export bool) ([]CalendarOccurrence, error) {
	if row.Timetable == nil || validateTimetableConfig(row.Timetable.WeekOneStart, row.Timetable.Timezone, row.Timetable.Periods) != nil {
		return nil, ErrScheduleIncomplete
	}
	if len(row.Meetings) == 0 {
		return nil, ErrScheduleIncomplete
	}
	loc, err := time.LoadLocation(row.Timetable.Timezone)
	if err != nil {
		return nil, ErrScheduleIncomplete
	}
	weekOne, err := time.Parse("2006-01-02", row.Timetable.WeekOneStart)
	if err != nil {
		return nil, ErrScheduleIncomplete
	}
	periods := make(map[int]TimetablePeriod, len(row.Timetable.Periods))
	for _, p := range row.Timetable.Periods {
		periods[p.Number] = p
	}
	var descParts []string
	if row.ClassName != "" {
		descParts = append(descParts, row.ClassName)
	}
	if len(row.Enrollment.Teachers) > 0 {
		names := make([]string, 0, len(row.Enrollment.Teachers))
		for _, t := range row.Enrollment.Teachers {
			if t.Name != "" {
				names = append(names, t.Name)
			}
		}
		if len(names) > 0 {
			descParts = append(descParts, strings.Join(names, ", "))
		}
	}
	description := strings.Join(descParts, " / ")

	classRef := ""
	if row.Enrollment.ClassID != nil {
		classRef = *row.Enrollment.ClassID
	}

	out := make([]CalendarOccurrence, 0, len(row.Meetings)*16)
	duplicates := make(map[string]int)
	for _, m := range row.Meetings {
		if m.Weekday == nil || m.StartPeriod == nil || m.EndPeriod == nil || len(m.Weeks) == 0 {
			return nil, ErrScheduleIncomplete
		}
		parsed := &ParsedSchedule{
			Weekday:     *m.Weekday,
			StartPeriod: *m.StartPeriod,
			EndPeriod:   *m.EndPeriod,
			Weeks:       m.Weeks,
		}
		if !validParsedSchedule(parsed) {
			return nil, ErrScheduleIncomplete
		}
		for n := int(parsed.StartPeriod); n <= int(parsed.EndPeriod); n++ {
			if _, ok := periods[n]; !ok {
				return nil, ErrScheduleIncomplete
			}
		}
		weeks := slices.Clone(parsed.Weeks)
		slices.Sort(weeks)
		for _, week := range weeks {
			dayDate := weekOne.AddDate(0, 0, (int(week)-1)*7+int(parsed.Weekday)-1).Format("2006-01-02")
			start, err := localInstant(dayDate, periods[int(parsed.StartPeriod)].Start, loc)
			if err != nil {
				return nil, err
			}
			end, err := localInstant(dayDate, periods[int(parsed.EndPeriod)].End, loc)
			if err != nil || !end.After(start) {
				return nil, ErrScheduleIncomplete
			}
			// Full schedule saves replace database rows. Identify an occurrence by
			// its class and actual slot, independent of the transient row ID.
			slot := m.ID
			if export {
				key := fmt.Sprintf("%s/%d/%d/%d/%d/%s", row.Enrollment.CourseID, parsed.Weekday, parsed.StartPeriod, parsed.EndPeriod, week, m.Location)
				duplicates[key]++
				slot = fmt.Sprintf("%d/%s", duplicates[key], key)
			}
			uid := deterministicEventUID(userID, row.Enrollment.SchoolID, row.Enrollment.TermID, classRef, slot, strconv.Itoa(int(week)))
			out = append(out, CalendarOccurrence{
				UID: uid, StartPeriod: parsed.StartPeriod, EndPeriod: parsed.EndPeriod,
				Start:       start.UTC(),
				End:         end.UTC(),
				Summary:     row.CourseName,
				Location:    m.Location,
				Description: description,
			})
		}
	}
	return out, nil
}

// BuildScheduleICS renders RFC 5545 iCalendar output via github.com/emersion/go-ical.
func BuildScheduleICS(userID string, items []ScheduleItem, timetable *Timetable, now time.Time) ([]byte, error) {
	if timetable == nil || validateTimetableConfig(timetable.WeekOneStart, timetable.Timezone, timetable.Periods) != nil {
		return nil, ErrScheduleIncomplete
	}
	events := make([]CalendarOccurrence, 0, len(items)*16)
	seen := make(map[string]bool)
	for _, row := range items {
		if row.Timetable == nil {
			row.Timetable = timetable
		}
		occ, err := expandScheduleItem(userID, row, true)
		if err != nil {
			return nil, err
		}
		for _, ev := range occ {
			if seen[ev.UID] {
				continue
			}
			seen[ev.UID] = true
			events = append(events, ev)
			if len(events) > maxCalendarEvents {
				return nil, ErrScheduleIncomplete
			}
		}
	}

	// go-ical rejects calendars without children. An empty subscription still
	// needs the same calendar headers, CRLF endings and no placeholder event.
	if len(events) == 0 {
		return []byte("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//StuHelper//Schedule//EN\r\nCALSCALE:GREGORIAN\r\nEND:VCALENDAR\r\n"), nil
	}
	cal := ical.NewCalendar()
	cal.Props.SetText(ical.PropVersion, "2.0")
	cal.Props.SetText(ical.PropProductID, "-//StuHelper//Schedule//EN")
	cal.Props.SetText(ical.PropCalendarScale, "GREGORIAN")

	stamp := now.UTC()
	for _, occ := range events {
		ev := ical.NewEvent()
		ev.Props.SetText(ical.PropUID, occ.UID)
		ev.Props.SetDateTime(ical.PropDateTimeStamp, stamp)
		ev.Props.SetDateTime(ical.PropDateTimeStart, occ.Start.UTC())
		ev.Props.SetDateTime(ical.PropDateTimeEnd, occ.End.UTC())
		ev.Props.SetText(ical.PropSummary, occ.Summary)
		if occ.Location != "" {
			ev.Props.SetText(ical.PropLocation, occ.Location)
		}
		if occ.Description != "" {
			ev.Props.SetText(ical.PropDescription, occ.Description)
		}
		cal.Children = append(cal.Children, ev.Component)
	}

	var buf bytes.Buffer
	if err := ical.NewEncoder(&buf).Encode(cal); err != nil {
		return nil, fmt.Errorf("encode ics: %w", err)
	}
	return buf.Bytes(), nil
}
