package catalog

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
)

type nextClassDayInput struct {
	School string `query:"school" required:"true" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
}

func (in *nextClassDayInput) EligibilitySchool(context.Context, *appcore.API) (string, error) {
	return in.School, nil
}

type NextLesson struct {
	CourseID        string       `json:"course_id" format:"uuid"`
	CourseShortCode string       `json:"course_short_code"`
	CourseName      string       `json:"course_name"`
	Teachers        []TeacherRef `json:"teachers" nullable:"false"`
	Location        string       `json:"location"`
	StartsAt        time.Time    `json:"starts_at"`
	EndsAt          time.Time    `json:"ends_at"`
	StartPeriod     int16        `json:"start_period"`
	EndPeriod       int16        `json:"end_period"`
}

// NextClassDay includes complete school-local days alongside the first day
// with unfinished lessons. State and Date describe only that last projection.
type NextClassDay struct {
	State         string       `json:"state" enum:"available,empty,unavailable"`
	Reason        string       `json:"reason"`
	Date          *string      `json:"date" nullable:"true"`
	TimeZone      string       `json:"time_zone"`
	Items         []NextLesson `json:"items" nullable:"false"`
	TodayDate     string       `json:"today_date,omitempty"`
	TodayItems    []NextLesson `json:"today_items" nullable:"false"`
	TomorrowDate  string       `json:"tomorrow_date,omitempty"`
	TomorrowItems []NextLesson `json:"tomorrow_items" nullable:"false"`
}

func (a *routes) nextClassDay(ctx context.Context, in *nextClassDayInput) (*output[NextClassDay], error) {
	uid := appcore.Current(ctx).ID
	sid, err := a.Queries().GetActiveSchoolIDBySlug(ctx, in.School)
	if err != nil {
		return nil, catalogError(err)
	}
	res, ok, fetchErr := a.FetchAcademicEnrollments(ctx, uid, sid, "")
	authorized := ok && fetchErr == nil && res.Authorized
	var day NextClassDay
	err = pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		filter := sqlc.NextClassEnrollmentIDsParams{Uid: uid, Sid: sid}
		if err := appcore.LockUserInTx(ctx, tx, uid, appcore.UserAllowClosing); err != nil {
			return err
		}
		if _, err := q.LockSchoolShare(ctx, in.School); err != nil {
			return err
		}
		if authorized {
			stats, err := appcore.SyncUserEnrollments(ctx, tx, uid, sid, res)
			if err != nil {
				return err
			}
			if stats.Superseded || stats.Upserted != len(res.Items) {
				return appcore.Conflict()
			}
			filter.Provider, filter.Revision = strings.TrimSpace(res.SourceID), res.SourceRevision
			for _, item := range res.Items {
				filter.Refs = append(filter.Refs, strings.TrimSpace(item.ExternalRef))
			}
		}
		ids, err := q.NextClassEnrollmentIDs(ctx, filter)
		if err != nil {
			return err
		}
		if len(ids) == 0 && !authorized && a.AcademicEnrollmentSyncer() != nil {
			day = newNextClassDay("unavailable", "enrollment_unavailable")
			return nil
		}
		allowed := map[string]bool{}
		for _, id := range ids {
			allowed[id] = true
		}
		schedule, err := loadScheduleForUser(ctx, q, uid, in.School, "")
		if err != nil {
			return err
		}
		rows := slices.DeleteFunc(schedule.Items, func(row ScheduleItem) bool { return !allowed[row.Enrollment.ID] })
		day = projectNextClassDay(uid, rows, time.Now())
		return nil
	})
	return catalogOutput(day, err)
}

func newNextClassDay(state, reason string) NextClassDay {
	return NextClassDay{
		State: state, Reason: reason,
		Items: []NextLesson{}, TodayItems: []NextLesson{}, TomorrowItems: []NextLesson{},
	}
}

func projectNextClassDay(uid string, rows []ScheduleItem, now time.Time) NextClassDay {
	incomplete := newNextClassDay("unavailable", "schedule_incomplete")
	out := newNextClassDay("empty", "")
	var lessons []NextLesson
	seen := map[string]bool{}
	unscheduled := false
	for _, row := range rows {
		if len(row.Meetings) == 0 {
			unscheduled = true
			continue
		}
		events, err := ExpandScheduleItem(uid, row)
		if err != nil {
			return incomplete
		}
		// Ended classes still establish the school day, even on the last evening.
		if out.TimeZone != "" && out.TimeZone != row.Timetable.Timezone {
			return incomplete
		}
		out.TimeZone = row.Timetable.Timezone
		for _, event := range events {
			if seen[event.UID] {
				continue
			}
			if len(lessons) >= maxCalendarEvents {
				return incomplete
			}
			seen[event.UID] = true
			lessons = append(lessons, NextLesson{
				CourseID: row.Enrollment.CourseID, CourseShortCode: row.CourseShortCode,
				CourseName: row.CourseName, Teachers: row.Enrollment.Teachers,
				StartsAt: event.Start, EndsAt: event.End, Location: event.Location,
				StartPeriod: event.StartPeriod, EndPeriod: event.EndPeriod,
			})
		}
	}
	if out.TimeZone == "" {
		if unscheduled {
			return incomplete
		}
		return out
	}
	loc, err := time.LoadLocation(out.TimeZone)
	if err != nil {
		return incomplete
	}
	today := now.In(loc)
	out.TodayDate = today.Format(time.DateOnly)
	out.TomorrowDate = today.AddDate(0, 0, 1).Format(time.DateOnly)
	slices.SortFunc(lessons, func(a, b NextLesson) int {
		if cmp := a.StartsAt.Compare(b.StartsAt); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.CourseID, b.CourseID)
	})
	for _, lesson := range lessons {
		date := lesson.StartsAt.In(loc).Format(time.DateOnly)
		switch date {
		case out.TodayDate:
			out.TodayItems = append(out.TodayItems, lesson)
		case out.TomorrowDate:
			out.TomorrowItems = append(out.TomorrowItems, lesson)
		}
		if !lesson.EndsAt.After(now) {
			continue
		}
		if out.Date == nil {
			out.State, out.Date = "available", &date
		}
		if date == *out.Date {
			out.Items = append(out.Items, lesson)
		}
	}
	if out.Date == nil && unscheduled {
		out.State, out.Reason = incomplete.State, incomplete.Reason
	}
	return out
}
