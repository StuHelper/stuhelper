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
	CourseID    string       `json:"course_id" format:"uuid"`
	CourseName  string       `json:"course_name"`
	Teachers    []TeacherRef `json:"teachers" nullable:"false"`
	Location    string       `json:"location"`
	StartsAt    time.Time    `json:"starts_at"`
	EndsAt      time.Time    `json:"ends_at"`
	StartPeriod int16        `json:"start_period"`
	EndPeriod   int16        `json:"end_period"`
}
type NextClassDay struct {
	State    string       `json:"state" enum:"available,empty,unavailable"`
	Reason   string       `json:"reason"`
	Date     *string      `json:"date" nullable:"true"`
	TimeZone string       `json:"time_zone"`
	Items    []NextLesson `json:"items" nullable:"false"`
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
			if stats.Upserted != len(res.Items) {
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
			day = NextClassDay{State: "unavailable", Reason: "enrollment_unavailable", Items: []NextLesson{}}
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

func projectNextClassDay(uid string, rows []ScheduleItem, now time.Time) NextClassDay {
	incomplete := NextClassDay{State: "unavailable", Reason: "schedule_incomplete", Items: []NextLesson{}}
	type candidate struct {
		lesson NextLesson
		zone   string
	}
	var upcoming []candidate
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
		for _, event := range events {
			if !event.End.After(now) || seen[event.UID] {
				continue
			}
			if len(upcoming) >= maxCalendarEvents {
				return incomplete
			}
			seen[event.UID] = true
			upcoming = append(upcoming, candidate{zone: row.Timetable.Timezone, lesson: NextLesson{
				CourseID: row.Enrollment.CourseID, CourseName: row.CourseName, Teachers: row.Enrollment.Teachers,
				StartsAt: event.Start, EndsAt: event.End, Location: event.Location, StartPeriod: event.StartPeriod, EndPeriod: event.EndPeriod,
			}})
		}
	}
	if len(upcoming) == 0 {
		if unscheduled {
			return incomplete
		}
		return NextClassDay{State: "empty", Items: []NextLesson{}}
	}
	slices.SortFunc(upcoming, func(a, b candidate) int {
		if cmp := a.lesson.StartsAt.Compare(b.lesson.StartsAt); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.lesson.CourseID, b.lesson.CourseID)
	})
	zone := upcoming[0].zone
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return incomplete
	}
	date := upcoming[0].lesson.StartsAt.In(loc).Format(time.DateOnly)
	out := NextClassDay{State: "available", Date: &date, TimeZone: zone, Items: []NextLesson{}}
	for _, v := range upcoming {
		if v.lesson.StartsAt.In(loc).Format(time.DateOnly) != date {
			break
		}
		if v.zone != zone || len(out.Items) >= 100 {
			return incomplete
		}
		out.Items = append(out.Items, v.lesson)
	}
	return out
}
