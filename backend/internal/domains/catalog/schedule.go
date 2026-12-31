package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type ClassTeacher struct {
	ID        string `json:"id" format:"uuid"`
	ShortCode string `json:"short_code"`
	Name      string `json:"name"`
	Title     string `json:"title,omitempty"`
	Role      string `json:"role" enum:"instructor,assistant"`
}

type ClassSchedule struct {
	ID          string  `json:"id" format:"uuid"`
	Weekday     *int16  `json:"weekday,omitempty" minimum:"1" maximum:"7"`
	StartPeriod *int16  `json:"start_period,omitempty" minimum:"1" maximum:"30"`
	EndPeriod   *int16  `json:"end_period,omitempty" minimum:"1" maximum:"30"`
	Weeks       []int16 `json:"weeks" nullable:"false"`
	Location    string  `json:"location"`
	TimeText    string  `json:"time_text"`
	Revision    int32   `json:"revision"`
}

type CourseClass struct {
	ID           string          `json:"id" format:"uuid"`
	TermCourseID string          `json:"term_course_id" format:"uuid"`
	CampusID     *string         `json:"campus_id,omitempty" format:"uuid"`
	CampusName   string          `json:"campus_name,omitempty"`
	ClassCode    string          `json:"class_code"`
	Name         string          `json:"name"`
	Capacity     *int32          `json:"capacity,omitempty"`
	ExternalRef  string          `json:"external_ref"`
	Status       string          `json:"status" enum:"active,inactive"`
	Revision     int32           `json:"revision"`
	Teachers     []ClassTeacher  `json:"teachers" nullable:"false"`
	Schedules    []ClassSchedule `json:"schedules" nullable:"false"`
}

type TermOffering struct {
	ID              string        `json:"id" format:"uuid"`
	SchoolID        string        `json:"school_id" format:"uuid"`
	TermID          string        `json:"term_id" format:"uuid"`
	TermCode        string        `json:"term_code"`
	TermName        string        `json:"term_name"`
	TermStartsOn    string        `json:"term_starts_on"`
	TermEndsOn      string        `json:"term_ends_on"`
	CourseID        string        `json:"course_id" format:"uuid"`
	CourseShortCode string        `json:"course_short_code,omitempty"`
	CourseCode      string        `json:"course_code,omitempty"`
	CourseName      string        `json:"course_name,omitempty"`
	DepartmentID    *string       `json:"department_id,omitempty" format:"uuid"`
	CategoryID      *string       `json:"category_id,omitempty" format:"uuid"`
	NatureID        *string       `json:"nature_id,omitempty" format:"uuid"`
	ExternalRef     string        `json:"external_ref"`
	Status          string        `json:"status" enum:"active,inactive"`
	Revision        int32         `json:"revision"`
	Classes         []CourseClass `json:"classes" nullable:"false"`
}

type AdminOfferingsPage struct {
	Items      []TermOffering `json:"items" nullable:"false"`
	NextCursor string         `json:"next_cursor,omitempty"`
}

// UserEnrollment.Source records how the row was added. Retained synced rows
// are schedule snapshots and do not attest to a current authorization.
type UserEnrollment struct {
	ID              string       `json:"id" format:"uuid"`
	SchoolID        string       `json:"school_id" format:"uuid"`
	School          string       `json:"school"`
	TermID          string       `json:"term_id" format:"uuid"`
	TermName        string       `json:"term_name"`
	CourseID        string       `json:"course_id" format:"uuid"`
	CourseShortCode string       `json:"course_short_code"`
	CourseCode      string       `json:"course_code"`
	CourseName      string       `json:"course_name"`
	ClassID         *string      `json:"class_id,omitempty" format:"uuid"`
	ClassCode       string       `json:"class_code"`
	ClassName       string       `json:"class_name"`
	TeacherIDs      []string     `json:"teacher_ids" nullable:"false"`
	Teachers        []TeacherRef `json:"teachers" nullable:"false"`
	Source          string       `json:"source" enum:"manual,synced"`
	ExternalRef     string       `json:"external_ref"`
	FetchedAt       *time.Time   `json:"fetched_at,omitempty"`
	CreatedAt       time.Time    `json:"created_at"`
	UpdatedAt       time.Time    `json:"updated_at"`
}

type ScheduleItem struct {
	Enrollment      UserEnrollment  `json:"enrollment"`
	CourseName      string          `json:"course_name"`
	CourseShortCode string          `json:"course_short_code"`
	CourseCode      string          `json:"course_code"`
	ClassName       string          `json:"class_name"`
	Meetings        []ClassSchedule `json:"meetings" nullable:"false"`
	Timetable       *Timetable      `json:"timetable,omitempty"`
}

type ScheduleResponse struct {
	Items     []ScheduleItem `json:"items" nullable:"false"`
	Timetable *Timetable     `json:"timetable,omitempty"`
}

type ClassAssignmentInput struct {
	TeacherID string `json:"teacher_id" format:"uuid"`
	Role      string `json:"role,omitempty" enum:"instructor,assistant" default:"instructor"`
}

type ClassScheduleInput struct {
	Weekday     *int16  `json:"weekday,omitempty" minimum:"1" maximum:"7"`
	StartPeriod *int16  `json:"start_period,omitempty" minimum:"1" maximum:"30"`
	EndPeriod   *int16  `json:"end_period,omitempty" minimum:"1" maximum:"30"`
	Weeks       []int16 `json:"weeks,omitempty" maxItems:"60"`
	Location    string  `json:"location,omitempty" maxLength:"200"`
	TimeText    string  `json:"time_text,omitempty" maxLength:"256"`
}

func normalizeScheduleInput(in ClassScheduleInput) (sqlc.InsertClassScheduleParams, error) {
	loc := strings.TrimSpace(in.Location)
	text := strings.TrimSpace(in.TimeText)
	if utf8.RuneCountInString(loc) > 200 || utf8.RuneCountInString(text) > 256 {
		return sqlc.InsertClassScheduleParams{}, ErrInvalid
	}
	hasAnyStructured := in.Weekday != nil || in.StartPeriod != nil || in.EndPeriod != nil || len(in.Weeks) > 0
	var parsed *ParsedSchedule
	if hasAnyStructured {
		if in.Weekday == nil || in.StartPeriod == nil || in.EndPeriod == nil || len(in.Weeks) == 0 {
			return sqlc.InsertClassScheduleParams{}, ErrInvalid
		}
		weeks := slices.Clone(in.Weeks)
		slices.Sort(weeks)
		weeks = slices.Compact(weeks)
		parsed = &ParsedSchedule{
			Weekday:     *in.Weekday,
			StartPeriod: *in.StartPeriod,
			EndPeriod:   *in.EndPeriod,
			Weeks:       weeks,
		}
		if !validParsedSchedule(parsed) {
			return sqlc.InsertClassScheduleParams{}, ErrInvalid
		}
	} else if text != "" {
		parsed = ParseSchedule(text)
	} else {
		return sqlc.InsertClassScheduleParams{}, ErrInvalid
	}

	out := sqlc.InsertClassScheduleParams{
		Location: loc,
		TimeText: text,
		Weeks:    []int16{},
	}
	if parsed != nil {
		out.Weekday = pgtype.Int2{Int16: parsed.Weekday, Valid: true}
		out.StartPeriod = pgtype.Int2{Int16: parsed.StartPeriod, Valid: true}
		out.EndPeriod = pgtype.Int2{Int16: parsed.EndPeriod, Valid: true}
		out.Weeks = parsed.Weeks
	}
	return out, nil
}

func normalizeAssignments(items []ClassAssignmentInput) ([]ClassAssignmentInput, []string, error) {
	if len(items) > 50 {
		return nil, nil, ErrInvalid
	}
	out := make([]ClassAssignmentInput, 0, len(items))
	ids := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		tid := strings.TrimSpace(item.TeacherID)
		if tid == "" || seen[tid] {
			return nil, nil, ErrInvalid
		}
		role := item.Role
		if role == "" {
			role = "instructor"
		}
		if role != "instructor" && role != "assistant" {
			return nil, nil, ErrInvalid
		}
		seen[tid] = true
		ids = append(ids, tid)
		out = append(out, ClassAssignmentInput{TeacherID: tid, Role: role})
	}
	return out, ids, nil
}

func decodeTimetableRow(schoolID, termID string, weekOne pgtype.Date, tz string, rawPeriods []byte, rev int32, updatedAt *time.Time) (Timetable, error) {
	periods := []TimetablePeriod{}
	if len(rawPeriods) > 0 {
		if err := json.Unmarshal(rawPeriods, &periods); err != nil {
			return Timetable{}, err
		}
	}
	wStart := ""
	if weekOne.Valid {
		wStart = weekOne.Time.Format("2006-01-02")
	}
	if tz == "" {
		tz = "Asia/Shanghai"
	}
	return Timetable{
		SchoolID:     schoolID,
		TermID:       termID,
		WeekOneStart: wStart,
		Timezone:     tz,
		Periods:      periods,
		Revision:     rev,
		UpdatedAt:    updatedAt,
	}, nil
}

// An unavailable provider leaves the personal schedule readable. Once a result
// is supplied, propagate transaction failures, including a rejected VerifyInTx.
func refreshEnrollments(ctx context.Context, a *appcore.API, uid, schoolSlug, termID string) error {
	if a.AcademicEnrollmentSyncer() == nil {
		return nil
	}
	schoolID, err := a.Queries().GetActiveSchoolIDBySlug(ctx, schoolSlug)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	res, ok, syncErr := a.FetchAcademicEnrollments(ctx, uid, schoolID, termID)
	if !ok || syncErr != nil || !res.Authorized {
		return nil
	}
	return pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		if err := appcore.LockUserInTx(ctx, tx, uid, appcore.UserAllowClosing); err != nil {
			return err
		}
		if _, err := sqlc.New(tx).LockSchoolShare(ctx, schoolSlug); err != nil {
			return err
		}
		_, err := appcore.SyncUserEnrollments(ctx, tx, uid, schoolID, res)
		return err
	})
}

func loadScheduleForUser(ctx context.Context, q *sqlc.Queries, uid, school, termID string) (ScheduleResponse, error) {
	rows, err := q.GetMyScheduleItems(ctx, sqlc.GetMyScheduleItemsParams{
		Uid:    uid,
		School: school,
		TermID: termID,
	})
	if err != nil {
		return ScheduleResponse{}, err
	}
	items, err := decodeRows[ScheduleItem](rows, nil)
	if err != nil {
		return ScheduleResponse{}, err
	}
	if items == nil {
		items = []ScheduleItem{}
	}
	var tb *Timetable
	if termID != "" {
		trow, terr := q.GetTermTimetableByTermID(ctx, termID)
		if terr == nil && trow.Revision > 0 && (school == "" || school == trow.School) {
			decoded, derr := decodeTimetableRow(trow.SchoolID, trow.TermID, trow.WeekOneStart, trow.Timezone, trow.Periods, trow.Revision, nil)
			if derr == nil {
				tb = &decoded
			}
		} else if terr != nil && !errors.Is(terr, pgx.ErrNoRows) {
			return ScheduleResponse{}, terr
		}
	} else if len(items) > 0 && items[0].Timetable != nil {
		tb = items[0].Timetable
	}
	return ScheduleResponse{Items: items, Timetable: tb}, nil
}

// Replacements share the class revision with metadata edits. Initial assignments
// and schedules are part of class creation and must leave its revision at one.
func advanceClassRevision(ctx context.Context, q *sqlc.Queries, cur sqlc.LockCourseClassRow) (CourseClass, error) {
	if err := q.AdvanceCourseClassRevision(ctx, sqlc.AdvanceCourseClassRevisionParams{SchoolID: cur.SchoolID, ID: cur.ID}); err != nil {
		return CourseClass{}, err
	}
	return decode[CourseClass](q.GetCourseClassDetail(ctx, sqlc.GetCourseClassDetailParams{SchoolID: cur.SchoolID, ID: cur.ID}))
}

func replaceClassAssignmentsTx(ctx context.Context, q *sqlc.Queries, schoolID, classID string, items []ClassAssignmentInput) error {
	norm, ids, err := normalizeAssignments(items)
	if err != nil {
		return err
	}
	if len(ids) > 0 {
		valid, err := q.ValidateSchoolActiveTeachers(ctx, sqlc.ValidateSchoolActiveTeachersParams{
			SchoolID:   schoolID,
			TeacherIds: ids,
		})
		if err != nil {
			return err
		}
		if !valid {
			return ErrInvalid
		}
	}
	if err := q.DeleteClassAssignments(ctx, sqlc.DeleteClassAssignmentsParams{
		SchoolID: schoolID,
		ClassID:  classID,
	}); err != nil {
		return err
	}
	for _, a := range norm {
		if err := q.InsertClassAssignment(ctx, sqlc.InsertClassAssignmentParams{
			SchoolID:  schoolID,
			ClassID:   classID,
			TeacherID: a.TeacherID,
			Role:      a.Role,
		}); err != nil {
			return err
		}
	}
	return nil
}

func replaceClassSchedulesTx(ctx context.Context, q *sqlc.Queries, schoolID, classID string, items []ClassScheduleInput) error {
	if len(items) > 100 {
		return ErrInvalid
	}
	normalized := make([]sqlc.InsertClassScheduleParams, 0, len(items))
	for _, item := range items {
		p, err := normalizeScheduleInput(item)
		if err != nil {
			return err
		}
		p.SchoolID = schoolID
		p.ClassID = classID
		normalized = append(normalized, p)
	}
	if err := q.DeleteClassSchedules(ctx, sqlc.DeleteClassSchedulesParams{
		SchoolID: schoolID,
		ClassID:  classID,
	}); err != nil {
		return err
	}
	for _, p := range normalized {
		if _, err := q.InsertClassSchedule(ctx, p); err != nil {
			return err
		}
	}
	return nil
}
