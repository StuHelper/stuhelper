package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

type SchoolTermInput struct {
	SchoolPathInput
	TermID string `path:"term_id" format:"uuid"`
}

type putTimetableBody struct {
	appcore.ReasonInput
	ExpectedRevision int32             `json:"expected_revision" minimum:"0"`
	WeekOneStart     string            `json:"week_one_start" format:"date"`
	Timezone         string            `json:"timezone" minLength:"1" maxLength:"64"`
	Periods          []TimetablePeriod `json:"periods" minItems:"1" maxItems:"30" nullable:"false"`
}

type createTermCourseBody struct {
	appcore.ReasonInput
	CourseID     string  `json:"course_id" format:"uuid"`
	DepartmentID *string `json:"department_id,omitempty" format:"uuid"`
	CategoryID   *string `json:"category_id,omitempty" format:"uuid"`
	NatureID     *string `json:"nature_id,omitempty" format:"uuid"`
	ExternalRef  string  `json:"external_ref,omitempty" maxLength:"128"`
	Status       string  `json:"status,omitempty" enum:"active,inactive" default:"active"`
}

type updateTermCourseBody struct {
	appcore.ReasonInput
	appcore.ExpectedRevision
	DepartmentID optionalValue[string] `json:"department_id,omitempty" format:"uuid"`
	CategoryID   optionalValue[string] `json:"category_id,omitempty" format:"uuid"`
	NatureID     optionalValue[string] `json:"nature_id,omitempty" format:"uuid"`
	ExternalRef  *string               `json:"external_ref,omitempty" maxLength:"128"`
	Status       *string               `json:"status,omitempty" enum:"active,inactive"`
}

type createCourseClassBody struct {
	appcore.ReasonInput
	CampusID    *string                `json:"campus_id,omitempty" format:"uuid"`
	ClassCode   string                 `json:"class_code,omitempty" maxLength:"64"`
	Name        string                 `json:"name" minLength:"1" maxLength:"120"`
	Capacity    *int32                 `json:"capacity,omitempty" minimum:"0" maximum:"10000"`
	ExternalRef string                 `json:"external_ref,omitempty" maxLength:"128"`
	Status      string                 `json:"status,omitempty" enum:"active,inactive" default:"active"`
	Assignments []ClassAssignmentInput `json:"assignments,omitempty" maxItems:"50"`
	Schedules   []ClassScheduleInput   `json:"schedules,omitempty" maxItems:"100"`
}

type updateCourseClassBody struct {
	appcore.ReasonInput
	appcore.ExpectedRevision
	CampusID    optionalValue[string] `json:"campus_id,omitempty" format:"uuid"`
	ClassCode   *string               `json:"class_code,omitempty" maxLength:"64"`
	Name        *string               `json:"name,omitempty" minLength:"1" maxLength:"120"`
	Capacity    optionalValue[int32]  `json:"capacity,omitempty" minimum:"0" maximum:"10000"`
	ExternalRef *string               `json:"external_ref,omitempty" maxLength:"128"`
	Status      *string               `json:"status,omitempty" enum:"active,inactive"`
}

type createManualEnrollmentBody struct {
	School     string   `json:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
	TermID     string   `json:"term_id" format:"uuid"`
	CourseID   string   `json:"course_id" format:"uuid"`
	ClassID    *string  `json:"class_id,omitempty" format:"uuid"`
	TeacherIDs []string `json:"teacher_ids,omitempty" maxItems:"50"`
}

func (a *routes) scheduleRoutes() {
	memberETag := catalogContent(appcore.CachePrivateETag)
	memberNoStore := appcore.RoutePolicy{Auth: appcore.Member, Cache: appcore.CacheNoStore, Guard: appcore.None, Consent: appcore.Required}
	memberProtected := appcore.RoutePolicy{Auth: appcore.Member, Cache: appcore.CacheNoStore, Guard: appcore.Protected, Consent: appcore.Required}
	adminRead := appcore.AdminPolicy(catalogRead, appcore.ScopeScoped)
	adminManage := appcore.AdminPolicy(catalogManage, appcore.ScopeScoped)

	// 1. Member read-only course offerings.
	appcore.Register(a.API, op("GET", schoolPath+"/courses/{short_code}/offerings", "listCourseOfferings"), memberETag, func(ctx context.Context, in *struct {
		SchoolPathInput
		ShortCodeInput
		TermID string `query:"term_id" format:"uuid"`
	}) (*output[[]TermOffering], error) {
		if _, err := a.Queries().CourseDetail(ctx, sqlc.CourseDetailParams{School: in.School, ShortCode: in.Code}); err != nil {
			return nil, catalogError(err)
		}
		rows, err := a.Queries().ListCourseOfferings(ctx, sqlc.ListCourseOfferingsParams{
			School:    in.School,
			ShortCode: in.Code,
			TermID:    in.TermID,
		})
		items, err := decodeRows[TermOffering](rows, err)
		if items == nil {
			items = []TermOffering{}
		}
		return catalogOutput(items, err)
	})

	// 2. Member enrollments CRUD (manual add/delete, synced read-only).
	appcore.Register(a.API, op("GET", "/api/v1/me/enrollments", "listMyEnrollments"), memberNoStore, func(ctx context.Context, in *struct {
		School string `query:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
		TermID string `query:"term_id" format:"uuid"`
	}) (*output[[]UserEnrollment], error) {
		rows, err := a.Queries().ListMyEnrollments(ctx, sqlc.ListMyEnrollmentsParams{
			Uid:    appcore.Current(ctx).ID,
			School: in.School,
			TermID: in.TermID,
		})
		items, err := decodeRows[UserEnrollment](rows, err)
		if items == nil {
			items = []UserEnrollment{}
		}
		return catalogOutput(items, err)
	})

	appcore.Register(a.API, op("POST", "/api/v1/me/enrollments", "createMyEnrollment"), memberProtected, func(ctx context.Context, in *struct {
		Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
		Body createManualEnrollmentBody
	}) (*output[UserEnrollment], error) {
		uid := appcore.Current(ctx).ID
		if prob := a.CheckGuardScope(ctx, "createMyEnrollment", in.Body.School); prob != nil {
			return nil, prob
		}
		res, err := appcore.RunAuthorized(ctx, appcore.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "enrollment.create:" + uid,
			Key:     in.Key,
			Request: in.Body,
			Authorize: func(tx pgx.Tx) error {
				if err := appcore.LockUserInTx(ctx, tx, uid, appcore.UserActiveOnly); err != nil {
					return err
				}
				if _, err := sqlc.New(tx).LockSchoolShare(ctx, in.Body.School); err != nil {
					return err
				}
				return nil
			},
		}, func(tx pgx.Tx) (UserEnrollment, error) {
			q := sqlc.New(tx)
			classID := ""
			if in.Body.ClassID != nil {
				classID = *in.Body.ClassID
			}
			ref, err := q.ValidateManualEnrollmentTarget(ctx, sqlc.ValidateManualEnrollmentTargetParams{
				School:   in.Body.School,
				TermID:   in.Body.TermID,
				CourseID: in.Body.CourseID,
				ClassID:  classID,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return UserEnrollment{}, ErrInvalid
			}
			if err != nil {
				return UserEnrollment{}, err
			}
			teachers := make([]string, 0, len(in.Body.TeacherIDs))
			for _, tid := range in.Body.TeacherIDs {
				tid = strings.TrimSpace(tid)
				if tid != "" && !slices.Contains(teachers, tid) {
					teachers = append(teachers, tid)
				}
			}
			if len(teachers) > 0 {
				valid, err := q.ValidateSchoolActiveTeachers(ctx, sqlc.ValidateSchoolActiveTeachersParams{
					SchoolID:   ref.SchoolID,
					TeacherIds: teachers,
				})
				if err != nil {
					return UserEnrollment{}, err
				}
				if !valid {
					return UserEnrollment{}, ErrInvalid
				}
			}
			id, err := q.CreateManualEnrollment(ctx, sqlc.CreateManualEnrollmentParams{
				UserID:     uid,
				SchoolID:   ref.SchoolID,
				TermID:     ref.TermID,
				CourseID:   ref.CourseID,
				ClassID:    ref.ClassID,
				TeacherIds: teachers,
			})
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return UserEnrollment{}, ErrConflict
			}
			if err != nil {
				return UserEnrollment{}, err
			}
			rows, err := q.ListMyEnrollments(ctx, sqlc.ListMyEnrollmentsParams{
				Uid:          uid,
				EnrollmentID: id,
			})
			items, err := decodeRows[UserEnrollment](rows, err)
			if err != nil || len(items) == 0 {
				return UserEnrollment{}, err
			}
			return items[0], nil
		})
		return catalogOutput(res, err)
	})

	appcore.Register(a.API, op("DELETE", "/api/v1/me/enrollments/{id}", "deleteMyEnrollment"), memberProtected, func(ctx context.Context, in *appcore.ResourceID) (*struct{}, error) {
		uid := appcore.Current(ctx).ID
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			if err := appcore.LockUserInTx(ctx, tx, uid, appcore.UserAllowClosing); err != nil {
				return err
			}
			q := sqlc.New(tx)
			row, err := q.LockUserEnrollment(ctx, sqlc.LockUserEnrollmentParams{ID: in.ID, Uid: uid})
			if err != nil {
				return err
			}
			if prob := a.CheckGuardScope(ctx, "deleteMyEnrollment", row.School); prob != nil {
				return prob
			}
			if row.Source != "manual" {
				return appcore.Forbidden()
			}
			n, err := q.DeleteManualEnrollment(ctx, sqlc.DeleteManualEnrollmentParams{ID: in.ID, Uid: uid})
			if err != nil {
				return err
			}
			if n == 0 {
				return pgx.ErrNoRows
			}
			return nil
		})
		return &struct{}{}, catalogError(err)
	})

	appcore.Register(a.API, op("GET", "/api/v1/me/next-class-day", "getMyNextClassDay"), catalogContent(appcore.CacheNoStore), a.nextClassDay)

	// 3. Personal weekly schedule & RFC 5545 .ics export.
	appcore.Register(a.API, op("GET", "/api/v1/me/schedule", "getMySchedule"), memberProtected, func(ctx context.Context, in *struct {
		School string `query:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
		TermID string `query:"term_id" format:"uuid"`
	}) (*output[ScheduleResponse], error) {
		uid := appcore.Current(ctx).ID
		if in.School != "" {
			if prob := a.CheckGuardScope(ctx, "getMySchedule", in.School); prob != nil {
				return nil, prob
			}
			if err := refreshEnrollments(ctx, a.API, uid, in.School, in.TermID); err != nil {
				return nil, catalogError(err)
			}
		}
		resp, err := loadScheduleForUser(ctx, a.Queries(), uid, in.School, in.TermID)
		return catalogOutput(resp, err)
	})

	icsOp := huma.Operation{
		Method:      "GET",
		Path:        "/api/v1/me/schedule/terms/{term_id}/calendar.ics",
		OperationID: "exportMyScheduleIcs",
		Responses: map[string]*huma.Response{
			"200": {
				Description: "RFC 5545 iCalendar schedule",
				Content: map[string]*huma.MediaType{
					"text/calendar": {Schema: &huma.Schema{Type: "string", Format: "binary"}},
				},
			},
			"default": {
				Description: "Error",
				Content: map[string]*huma.MediaType{
					"application/problem+json": {Schema: &huma.Schema{Ref: "#/components/schemas/Problem"}},
				},
			},
		},
	}
	appcore.Register(a.API, appcore.MediaOperation(icsOp, appcore.DeliveryExplicitExport), memberProtected, func(ctx context.Context, in *struct {
		TermID string `path:"term_id" format:"uuid"`
		Ticket string `query:"ticket" maxLength:"1024"`
	}) (*attachment.StreamResponse, error) {
		uid := appcore.Current(ctx).ID
		trow, err := a.Queries().GetTermTimetableByTermID(ctx, in.TermID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, appcore.NotFound()
		}
		if err != nil {
			return nil, catalogError(err)
		}
		if prob := a.CheckGuardScope(ctx, "exportMyScheduleIcs", trow.School); prob != nil {
			return nil, prob
		}
		if err := refreshEnrollments(ctx, a.API, uid, trow.School, in.TermID); err != nil {
			return nil, catalogError(err)
		}
		if trow.Revision == 0 {
			return nil, appcore.NewError(409, "schedule_incomplete", "Term timetable is not configured")
		}
		tb, err := decodeTimetableRow(trow.SchoolID, trow.TermID, trow.WeekOneStart, trow.Timezone, trow.Periods, trow.Revision, nil)
		if err != nil {
			return nil, appcore.NewError(409, "schedule_incomplete", "Term timetable is incomplete")
		}
		sched, err := loadScheduleForUser(ctx, a.Queries(), uid, trow.School, in.TermID)
		if err != nil {
			return nil, catalogError(err)
		}
		data, err := BuildScheduleICS(uid, sched.Items, &tb, time.Now().UTC())
		if errors.Is(err, ErrScheduleIncomplete) {
			return nil, appcore.NewError(409, "schedule_incomplete", "Schedule contains unresolved or ambiguous entries")
		}
		if err != nil {
			return nil, err
		}
		return attachment.StreamNoRange("schedule.ics", "text/calendar; charset=utf-8", false, int64(len(data)), func(w io.Writer) error {
			_, err := w.Write(data)
			return err
		}), nil
	})

	// 4. Admin timetable management.
	const adminTermPath = adminSchoolPath + "/terms/{term_id}"
	appcore.Register(a.API, op("GET", adminTermPath+"/timetable", "getAdminTimetable"), adminRead, func(ctx context.Context, in *SchoolTermInput) (*output[Timetable], error) {
		termRow, err := a.Queries().ResolveSchoolTerm(ctx, sqlc.ResolveSchoolTermParams{
			School: in.School,
			TermID: in.TermID,
			Admin:  true,
		})
		if err != nil {
			return nil, catalogError(err)
		}
		tbRow, err := a.Queries().GetTimetable(ctx, sqlc.GetTimetableParams{
			SchoolID: termRow.SchoolID,
			TermID:   termRow.TermID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return catalogOutput(Timetable{
				SchoolID:     termRow.SchoolID,
				TermID:       termRow.TermID,
				WeekOneStart: "",
				Timezone:     "Asia/Shanghai",
				Periods:      []TimetablePeriod{},
				Revision:     0,
			}, nil)
		}
		if err != nil {
			return nil, catalogError(err)
		}
		u := tbRow.UpdatedAt.Time
		tb, err := decodeTimetableRow(tbRow.SchoolID, tbRow.TermID, tbRow.WeekOneStart, tbRow.Timezone, tbRow.Periods, tbRow.Revision, &u)
		return catalogOutput(tb, err)
	})

	appcore.Register(a.API, op("PUT", adminTermPath+"/timetable", "putAdminTimetable"), adminManage, func(ctx context.Context, in *struct {
		SchoolTermInput
		Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
		Body putTimetableBody
	}) (*output[Timetable], error) {
		b := in.Body
		reason := strings.TrimSpace(b.Reason)
		if reason == "" && !appcore.Current(ctx).IsSuperAdmin {
			return nil, appcore.Invalid()
		}
		if err := validateTimetableConfig(b.WeekOneStart, b.Timezone, b.Periods); err != nil {
			return nil, catalogError(err)
		}
		periodsJSON, err := json.Marshal(b.Periods)
		if err != nil {
			return nil, err
		}
		uid := appcore.Current(ctx).ID
		var termRow sqlc.ResolveSchoolTermRow
		var cur sqlc.LockTimetableRow
		res, err := appcore.RunAuthorized(ctx, appcore.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "timetable.put:" + uid + ":" + in.School + ":" + in.TermID,
			Key:     in.Key,
			Request: b,
			Authorize: func(tx pgx.Tx) error {
				if _, err := sqlc.New(tx).LockSchoolShare(ctx, in.School); err != nil {
					return err
				}
				var err error
				termRow, err = sqlc.New(tx).ResolveSchoolTerm(ctx, sqlc.ResolveSchoolTermParams{
					School: in.School,
					TermID: in.TermID,
					Admin:  true,
				})
				if err != nil {
					return err
				}
				q := sqlc.New(tx)
				if _, err := q.LockTerm(ctx, sqlc.LockTermParams{School: in.School, ID: termRow.TermID}); err != nil {
					return err
				}
				cur, err = q.LockTimetable(ctx, sqlc.LockTimetableParams{
					SchoolID: termRow.SchoolID,
					TermID:   termRow.TermID,
				})
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return err
				}
				_, err = appcore.AuthorizeInTx(ctx, tx, catalogManage, in.AuthorizationScope(), reason)
				return err
			},
		}, func(tx pgx.Tx) (Timetable, error) {
			q := sqlc.New(tx)
			var before any
			if cur.Revision != b.ExpectedRevision {
				return Timetable{}, ErrConflict
			}
			if cur.Revision != 0 {
				u := cur.UpdatedAt.Time
				if prev, derr := decodeTimetableRow(cur.SchoolID, cur.TermID, cur.WeekOneStart, cur.Timezone, cur.Periods, cur.Revision, &u); derr == nil {
					before = prev
				}
			}
			saved, err := q.UpsertTimetable(ctx, sqlc.UpsertTimetableParams{
				SchoolID:     termRow.SchoolID,
				TermID:       termRow.TermID,
				WeekOneStart: b.WeekOneStart,
				Timezone:     strings.TrimSpace(b.Timezone),
				Periods:      periodsJSON,
				ActorID:      uid,
			})
			if err != nil {
				return Timetable{}, err
			}
			u := saved.UpdatedAt.Time
			out, err := decodeTimetableRow(saved.SchoolID, saved.TermID, saved.WeekOneStart, saved.Timezone, saved.Periods, saved.Revision, &u)
			if err != nil {
				return Timetable{}, err
			}
			return out, appcore.InsertAudit(ctx, tx, uid, appcore.AuditEvent{
				Action: "catalog.timetable.put",
				Kind:   "timetable",
				Target: termRow.TermID,
				Scope:  in.AuthorizationScope(),
				Reason: reason,
				Before: before,
				After:  out,
			})
		})
		return catalogOutput(res, err)
	})

	// 5. Admin term offerings, classes, assignments, schedules.
	appcore.Register(a.API, op("GET", adminTermPath+"/offerings", "listAdminTermOfferings"), adminRead, func(ctx context.Context, in *struct {
		SchoolTermInput
		CourseID string `query:"course_id" format:"uuid"`
		Q        string `query:"q" maxLength:"128"`
		Cursor   string `query:"cursor" format:"uuid"`
		Limit    int32  `query:"limit" default:"30" minimum:"1" maximum:"100"`
	}) (*output[AdminOfferingsPage], error) {
		if _, err := a.Queries().ResolveSchoolTerm(ctx, sqlc.ResolveSchoolTermParams{
			School: in.School,
			TermID: in.TermID,
			Admin:  true,
		}); err != nil {
			return nil, catalogError(err)
		}
		rows, err := a.Queries().ListAdminTermOfferings(ctx, sqlc.ListAdminTermOfferingsParams{
			School:   in.School,
			TermID:   in.TermID,
			CourseID: in.CourseID,
			Q:        strings.TrimSpace(in.Q),
			AfterID:  in.Cursor,
			PageSize: in.Limit + 1,
		})
		if err != nil {
			return nil, catalogError(err)
		}
		page := AdminOfferingsPage{Items: make([]TermOffering, 0, min(len(rows), int(in.Limit)))}
		for i, r := range rows {
			if i == int(in.Limit) {
				page.NextCursor = rows[i-1].ID
				break
			}
			item, derr := decode[TermOffering](r.Item, nil)
			if derr != nil {
				return nil, derr
			}
			page.Items = append(page.Items, item)
		}
		return catalogOutput(page, nil)
	})

	appcore.Register(a.API, op("POST", adminTermPath+"/offerings", "createAdminTermCourse"), adminManage, func(ctx context.Context, in *struct {
		SchoolTermInput
		Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
		Body createTermCourseBody
	}) (*output[TermOffering], error) {
		b := in.Body
		reason := strings.TrimSpace(b.Reason)
		if reason == "" && !appcore.Current(ctx).IsSuperAdmin {
			return nil, appcore.Invalid()
		}
		status := b.Status
		if status == "" {
			status = "active"
		}
		uid := appcore.Current(ctx).ID
		var termRow sqlc.ResolveSchoolTermRow
		res, err := appcore.RunAuthorized(ctx, appcore.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "offering.create:" + uid + ":" + in.School + ":" + in.TermID,
			Key:     in.Key,
			Request: b,
			Authorize: func(tx pgx.Tx) error {
				if _, err := sqlc.New(tx).LockSchoolShare(ctx, in.School); err != nil {
					return err
				}
				var err error
				termRow, err = sqlc.New(tx).ResolveSchoolTerm(ctx, sqlc.ResolveSchoolTermParams{
					School: in.School,
					TermID: in.TermID,
					Admin:  true,
				})
				if err != nil {
					return err
				}
				_, err = appcore.AuthorizeInTx(ctx, tx, catalogManage, in.AuthorizationScope(), reason)
				return err
			},
		}, func(tx pgx.Tx) (TermOffering, error) {
			q := sqlc.New(tx)
			valid, err := q.ValidateTermCourseRefs(ctx, sqlc.ValidateTermCourseRefsParams{
				SchoolID:     termRow.SchoolID,
				TermID:       termRow.TermID,
				CourseID:     b.CourseID,
				DepartmentID: value(b.DepartmentID),
				CategoryID:   value(b.CategoryID),
				NatureID:     value(b.NatureID),
			})
			if err != nil {
				return TermOffering{}, err
			}
			if !valid {
				return TermOffering{}, ErrInvalid
			}
			id, err := q.CreateTermCourse(ctx, sqlc.CreateTermCourseParams{
				SchoolID:     termRow.SchoolID,
				TermID:       termRow.TermID,
				CourseID:     b.CourseID,
				DepartmentID: value(b.DepartmentID),
				CategoryID:   value(b.CategoryID),
				NatureID:     value(b.NatureID),
				ExternalRef:  strings.TrimSpace(b.ExternalRef),
				Status:       status,
			})
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return TermOffering{}, ErrConflict
			}
			if err != nil {
				return TermOffering{}, err
			}
			out, err := decode[TermOffering](q.GetTermCourseDetail(ctx, sqlc.GetTermCourseDetailParams{SchoolID: termRow.SchoolID, ID: id}))
			if err != nil {
				return TermOffering{}, err
			}
			return out, appcore.InsertAudit(ctx, tx, uid, appcore.AuditEvent{
				Action: "catalog.offering.create",
				Kind:   "term_course",
				Target: out.ID,
				Scope:  in.AuthorizationScope(),
				Reason: reason,
				After:  out,
			})
		})
		return catalogOutput(res, err)
	})

	appcore.Register(a.API, op("PATCH", adminSchoolPath+"/offerings/{id}", "updateAdminTermCourse"), adminManage, func(ctx context.Context, in *patchInput[updateTermCourseBody]) (*output[TermOffering], error) {
		b := in.Body
		var out TermOffering
		err := a.Audited(ctx, b.Reason, func(tx pgx.Tx) (appcore.AuditEvent, error) {
			q := sqlc.New(tx)
			if _, err := q.LockSchoolShare(ctx, in.School); err != nil {
				return appcore.AuditEvent{}, err
			}
			cur, err := q.LockTermCourse(ctx, sqlc.LockTermCourseParams{School: in.School, ID: in.ID})
			if err != nil {
				return appcore.AuditEvent{}, err
			}
			if _, err := appcore.AuthorizeInTx(ctx, tx, catalogManage, in.AuthorizationScope(), b.Reason); err != nil {
				return appcore.AuditEvent{}, err
			}
			if cur.Revision != b.Expected {
				return appcore.AuditEvent{}, ErrConflict
			}
			before := cur
			dept, cat, nat, ext, st := cur.DepartmentID, cur.CategoryID, cur.NatureID, cur.ExternalRef, cur.Status
			if b.DepartmentID.Sent {
				dept = value(b.DepartmentID.Value)
			}
			if b.CategoryID.Sent {
				cat = value(b.CategoryID.Value)
			}
			if b.NatureID.Sent {
				nat = value(b.NatureID.Value)
			}
			if b.ExternalRef != nil {
				ext = strings.TrimSpace(*b.ExternalRef)
			}
			if b.Status != nil {
				st = *b.Status
			}
			valid, err := q.ValidateTermCourseRefs(ctx, sqlc.ValidateTermCourseRefsParams{
				SchoolID:     cur.SchoolID,
				TermID:       cur.TermID,
				CourseID:     cur.CourseID,
				DepartmentID: dept,
				CategoryID:   cat,
				NatureID:     nat,
			})
			if err != nil {
				return appcore.AuditEvent{}, err
			}
			if !valid {
				return appcore.AuditEvent{}, ErrInvalid
			}
			if err := q.UpdateTermCourse(ctx, sqlc.UpdateTermCourseParams{
				SchoolID:     cur.SchoolID,
				ID:           cur.ID,
				DepartmentID: dept,
				CategoryID:   cat,
				NatureID:     nat,
				ExternalRef:  ext,
				Status:       st,
			}); err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "23505" {
					return appcore.AuditEvent{}, ErrConflict
				}
				return appcore.AuditEvent{}, err
			}
			out, err = decode[TermOffering](q.GetTermCourseDetail(ctx, sqlc.GetTermCourseDetailParams{SchoolID: cur.SchoolID, ID: cur.ID}))
			return appcore.AuditEvent{
				Action: "catalog.offering.update",
				Kind:   "term_course",
				Target: cur.ID,
				Scope:  in.AuthorizationScope(),
				Before: before,
				After:  out,
			}, err
		})
		return catalogOutput(out, err)
	})

	appcore.Register(a.API, op("POST", adminSchoolPath+"/offerings/{offering_id}/classes", "createAdminCourseClass"), adminManage, func(ctx context.Context, in *struct {
		SchoolPathInput
		OfferingID string `path:"offering_id" format:"uuid"`
		Key        string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
		Body       createCourseClassBody
	}) (*output[CourseClass], error) {
		b := in.Body
		reason := strings.TrimSpace(b.Reason)
		if reason == "" && !appcore.Current(ctx).IsSuperAdmin {
			return nil, appcore.Invalid()
		}
		name := strings.TrimSpace(b.Name)
		if name == "" {
			return nil, appcore.Invalid()
		}
		status := b.Status
		if status == "" {
			status = "active"
		}
		uid := appcore.Current(ctx).ID
		var offering sqlc.LockTermCourseRow
		res, err := appcore.RunAuthorized(ctx, appcore.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "class.create:" + uid + ":" + in.School + ":" + in.OfferingID,
			Key:     in.Key,
			Request: b,
			Authorize: func(tx pgx.Tx) error {
				if _, err := sqlc.New(tx).LockSchoolShare(ctx, in.School); err != nil {
					return err
				}
				var err error
				offering, err = sqlc.New(tx).LockTermCourse(ctx, sqlc.LockTermCourseParams{School: in.School, ID: in.OfferingID})
				if err != nil {
					return err
				}
				_, err = appcore.AuthorizeInTx(ctx, tx, catalogManage, in.AuthorizationScope(), reason)
				return err
			},
		}, func(tx pgx.Tx) (CourseClass, error) {
			q := sqlc.New(tx)
			if b.CampusID != nil && *b.CampusID != "" {
				refs, err := q.CatalogReferences(ctx, sqlc.CatalogReferencesParams{SchoolID: offering.SchoolID, Campus: *b.CampusID})
				if err != nil {
					return CourseClass{}, err
				}
				if refs.CampusSlug == "" {
					return CourseClass{}, ErrInvalid
				}
			}
			var capVal pgtype.Int4
			if b.Capacity != nil {
				capVal = pgtype.Int4{Int32: *b.Capacity, Valid: true}
			}
			classID, err := q.CreateCourseClass(ctx, sqlc.CreateCourseClassParams{
				SchoolID:     offering.SchoolID,
				TermCourseID: offering.ID,
				CampusID:     value(b.CampusID),
				ClassCode:    strings.TrimSpace(b.ClassCode),
				Name:         name,
				Capacity:     capVal,
				ExternalRef:  strings.TrimSpace(b.ExternalRef),
				Status:       status,
			})
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return CourseClass{}, ErrConflict
			}
			if err != nil {
				return CourseClass{}, err
			}
			if len(b.Assignments) > 0 {
				if err := replaceClassAssignmentsTx(ctx, q, offering.SchoolID, classID, b.Assignments); err != nil {
					return CourseClass{}, err
				}
			}
			if len(b.Schedules) > 0 {
				if err := replaceClassSchedulesTx(ctx, q, offering.SchoolID, classID, b.Schedules); err != nil {
					return CourseClass{}, err
				}
			}
			out, err := decode[CourseClass](q.GetCourseClassDetail(ctx, sqlc.GetCourseClassDetailParams{SchoolID: offering.SchoolID, ID: classID}))
			if err != nil {
				return CourseClass{}, err
			}
			return out, appcore.InsertAudit(ctx, tx, uid, appcore.AuditEvent{
				Action: "catalog.class.create",
				Kind:   "course_class",
				Target: out.ID,
				Scope:  in.AuthorizationScope(),
				Reason: reason,
				After:  out,
			})
		})
		return catalogOutput(res, err)
	})

	appcore.Register(a.API, op("PATCH", adminSchoolPath+"/classes/{id}", "updateAdminCourseClass"), adminManage, func(ctx context.Context, in *patchInput[updateCourseClassBody]) (*output[CourseClass], error) {
		b := in.Body
		var out CourseClass
		err := a.Audited(ctx, b.Reason, func(tx pgx.Tx) (appcore.AuditEvent, error) {
			q := sqlc.New(tx)
			if _, err := q.LockSchoolShare(ctx, in.School); err != nil {
				return appcore.AuditEvent{}, err
			}
			cur, err := q.LockCourseClass(ctx, sqlc.LockCourseClassParams{School: in.School, ID: in.ID})
			if err != nil {
				return appcore.AuditEvent{}, err
			}
			if _, err := appcore.AuthorizeInTx(ctx, tx, catalogManage, in.AuthorizationScope(), b.Reason); err != nil {
				return appcore.AuditEvent{}, err
			}
			if cur.Revision != b.Expected {
				return appcore.AuditEvent{}, ErrConflict
			}
			before := cur
			campus, code, name, capVal, ext, st := cur.CampusID, cur.ClassCode, cur.Name, cur.Capacity, cur.ExternalRef, cur.Status
			if b.CampusID.Sent {
				campus = value(b.CampusID.Value)
				if campus != "" {
					refs, err := q.CatalogReferences(ctx, sqlc.CatalogReferencesParams{SchoolID: cur.SchoolID, Campus: campus})
					if err != nil {
						return appcore.AuditEvent{}, err
					}
					if refs.CampusSlug == "" {
						return appcore.AuditEvent{}, ErrInvalid
					}
				}
			}
			if b.ClassCode != nil {
				code = strings.TrimSpace(*b.ClassCode)
			}
			if b.Name != nil {
				name = strings.TrimSpace(*b.Name)
				if name == "" {
					return appcore.AuditEvent{}, ErrInvalid
				}
			}
			if b.Capacity.Sent {
				capVal = pgtype.Int4{}
				if b.Capacity.Value != nil {
					capVal = pgtype.Int4{Int32: *b.Capacity.Value, Valid: true}
				}
			}
			if b.ExternalRef != nil {
				ext = strings.TrimSpace(*b.ExternalRef)
			}
			if b.Status != nil {
				st = *b.Status
			}
			if err := q.UpdateCourseClass(ctx, sqlc.UpdateCourseClassParams{
				SchoolID:    cur.SchoolID,
				ID:          cur.ID,
				CampusID:    campus,
				ClassCode:   code,
				Name:        name,
				Capacity:    capVal,
				ExternalRef: ext,
				Status:      st,
			}); err != nil {
				var pgErr *pgconn.PgError
				if errors.As(err, &pgErr) && pgErr.Code == "23505" {
					return appcore.AuditEvent{}, ErrConflict
				}
				return appcore.AuditEvent{}, err
			}
			out, err = decode[CourseClass](q.GetCourseClassDetail(ctx, sqlc.GetCourseClassDetailParams{SchoolID: cur.SchoolID, ID: cur.ID}))
			return appcore.AuditEvent{
				Action: "catalog.class.update",
				Kind:   "course_class",
				Target: cur.ID,
				Scope:  in.AuthorizationScope(),
				Before: before,
				After:  out,
			}, err
		})
		return catalogOutput(out, err)
	})

	appcore.Register(a.API, op("PUT", adminSchoolPath+"/classes/{id}/assignments", "replaceAdminClassAssignments"), adminManage, func(ctx context.Context, in *struct {
		SchoolPathInput
		ID   string `path:"id" format:"uuid"`
		Body struct {
			appcore.ReasonInput
			appcore.ExpectedRevision
			Assignments []ClassAssignmentInput `json:"assignments" maxItems:"50" nullable:"false"`
		}
	}) (*output[CourseClass], error) {
		var out CourseClass
		err := a.Audited(ctx, in.Body.Reason, func(tx pgx.Tx) (appcore.AuditEvent, error) {
			q := sqlc.New(tx)
			if _, err := q.LockSchoolShare(ctx, in.School); err != nil {
				return appcore.AuditEvent{}, err
			}
			cur, err := q.LockCourseClass(ctx, sqlc.LockCourseClassParams{School: in.School, ID: in.ID})
			if err != nil {
				return appcore.AuditEvent{}, err
			}
			if _, err := appcore.AuthorizeInTx(ctx, tx, catalogManage, in.AuthorizationScope(), in.Body.Reason); err != nil {
				return appcore.AuditEvent{}, err
			}
			if cur.Revision != in.Body.Expected {
				return appcore.AuditEvent{}, ErrConflict
			}
			if err := replaceClassAssignmentsTx(ctx, q, cur.SchoolID, cur.ID, in.Body.Assignments); err != nil {
				return appcore.AuditEvent{}, err
			}
			out, err = advanceClassRevision(ctx, q, cur)
			return appcore.AuditEvent{
				Action: "catalog.class.assignments.replace",
				Kind:   "course_class",
				Target: cur.ID,
				Scope:  in.AuthorizationScope(),
				After:  out.Teachers,
			}, err
		})
		return catalogOutput(out, err)
	})

	appcore.Register(a.API, op("PUT", adminSchoolPath+"/classes/{id}/schedules", "replaceAdminClassSchedules"), adminManage, func(ctx context.Context, in *struct {
		SchoolPathInput
		ID   string `path:"id" format:"uuid"`
		Body struct {
			appcore.ReasonInput
			appcore.ExpectedRevision
			Schedules []ClassScheduleInput `json:"schedules" maxItems:"100" nullable:"false"`
		}
	}) (*output[CourseClass], error) {
		var out CourseClass
		err := a.Audited(ctx, in.Body.Reason, func(tx pgx.Tx) (appcore.AuditEvent, error) {
			q := sqlc.New(tx)
			if _, err := q.LockSchoolShare(ctx, in.School); err != nil {
				return appcore.AuditEvent{}, err
			}
			cur, err := q.LockCourseClass(ctx, sqlc.LockCourseClassParams{School: in.School, ID: in.ID})
			if err != nil {
				return appcore.AuditEvent{}, err
			}
			if _, err := appcore.AuthorizeInTx(ctx, tx, catalogManage, in.AuthorizationScope(), in.Body.Reason); err != nil {
				return appcore.AuditEvent{}, err
			}
			if cur.Revision != in.Body.Expected {
				return appcore.AuditEvent{}, ErrConflict
			}
			if err := replaceClassSchedulesTx(ctx, q, cur.SchoolID, cur.ID, in.Body.Schedules); err != nil {
				return appcore.AuditEvent{}, err
			}
			out, err = advanceClassRevision(ctx, q, cur)
			return appcore.AuditEvent{
				Action: "catalog.class.schedules.replace",
				Kind:   "course_class",
				Target: cur.ID,
				Scope:  in.AuthorizationScope(),
				After:  out.Schedules,
			}, err
		})
		return catalogOutput(out, err)
	})
}

// OpenDataProvider implementation for schedule:read (never allowed for client_credentials).
func (*Extension) OpenScopes() []appcore.OpenScopeSpec {
	return []appcore.OpenScopeSpec{
		{Scope: "schedule:read", ClientCredentials: false},
	}
}

func (*Extension) RegisterOpenRoutes(a *appcore.API, requireBearer func(ctx context.Context, tx pgx.Tx, authHeader, scope string) (appcore.OpenBearerContext, error)) {
	openPolicy := appcore.RoutePolicy{
		Auth:          appcore.Public,
		Cache:         appcore.CacheNoStore,
		Guard:         appcore.Protected,
		Consent:       appcore.Exempt,
		AllowNoOrigin: true,
	}
	appcore.Register(a, op("GET", "/api/v1/open/schedule", "openMySchedule"), openPolicy, func(ctx context.Context, in *struct {
		Authorization string `header:"Authorization"`
		School        string `query:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
		TermID        string `query:"term_id" format:"uuid"`
	}) (*output[ScheduleResponse], error) {
		var resp ScheduleResponse
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			bearer, err := requireBearer(ctx, tx, in.Authorization, "schedule:read")
			if err != nil {
				return err
			}
			if bearer.SubjectUserID == "" {
				return appcore.Forbidden()
			}
			resp, err = loadScheduleForUser(ctx, sqlc.New(tx), bearer.SubjectUserID, in.School, in.TermID)
			return err
		})
		return catalogOutput(resp, err)
	})
}
