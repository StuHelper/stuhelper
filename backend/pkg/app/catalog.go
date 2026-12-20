package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	schoolsPath      = "/api/v1/schools"
	schoolPath       = schoolsPath + "/{school}"
	adminSchoolsPath = "/api/v1/admin/schools"
	adminSchoolPath  = adminSchoolsPath + "/{school}"
	catalogRead      = "catalog.read"
	catalogManage    = "catalog.manage"
)

func catalogScope(school, campus string) Scope {
	return Scope{School: Dimension(school), Campus: Dimension(campus), Module: "catalog", GroupID: "*"}
}

type SchoolPathInput struct {
	School string `path:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
}

func (in SchoolPathInput) AuthorizationScope() Scope { return catalogScope(in.School, "") }

type ShortCodeInput struct {
	Code string `path:"short_code" pattern:"^[1-9][0-9]{9}$"`
}

type schoolCodeInput struct {
	SchoolPathInput
	ShortCodeInput
}

type BrowseInput struct {
	SchoolPathInput
	Campus     string `query:"campus" pattern:"^[a-z0-9][a-z0-9-]{0,47}$"`
	Department string `query:"department_id" format:"uuid"`
	Query      string `query:"q" maxLength:"128"`
	Limit      int32  `query:"limit" default:"30" minimum:"1" maximum:"100"`
	Cursor     string `query:"cursor" maxLength:"4096"`
}

func (in BrowseInput) AuthorizationScope() Scope { return catalogScope(in.School, in.Campus) }

type coursesInput struct {
	BrowseInput
	ID          string `query:"id" format:"uuid"`
	Category    string `query:"category_id" format:"uuid"`
	Nature      string `query:"nature_id" format:"uuid"`
	TeacherCode string `query:"teacher_code" pattern:"^[1-9][0-9]{9}$"`
	Sort        string `query:"sort" enum:"name,code,recent,reviews,recommend" default:"name"`
}

type teachersInput struct {
	BrowseInput
	ID   string `query:"id" format:"uuid"`
	Sort string `query:"sort" enum:"name,recent,reviews,recommend" default:"name"`
}

type adminCoursesInput struct {
	BrowseInput
	Category    string `query:"category_id" format:"uuid"`
	Nature      string `query:"nature_id" format:"uuid"`
	TeacherCode string `query:"teacher_code" pattern:"^[1-9][0-9]{9}$"`
	Sort        string `query:"sort" enum:"name,code,recent,reviews,recommend" default:"name"`
	Status      string `query:"status" enum:"all,active,inactive,merged" default:"all"`
}

type adminTeachersInput struct {
	BrowseInput
	Sort   string `query:"sort" enum:"name,recent,reviews,recommend" default:"name"`
	Status string `query:"status" enum:"all,active,inactive,merged" default:"all"`
}

type SearchInput struct {
	Query  string `query:"q" required:"true" minLength:"1" maxLength:"128"`
	Campus string `query:"campus" pattern:"^[a-z0-9][a-z0-9-]{0,47}$"`
	Cursor string `query:"cursor" maxLength:"4096"`
	Limit  int32  `query:"limit" default:"20" minimum:"1" maximum:"50"`
}

type schoolSearchInput struct {
	SchoolPathInput
	SearchInput
	Department string `query:"department_id" format:"uuid"`
	Kind       string `query:"kind" enum:"all,course,teacher,resource,post" default:"all"`
}

type globalSearchInput struct {
	SearchInput
	School string `query:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
	Kind   string `query:"kind" enum:"all,school,course,teacher,resource,post" default:"all"`
}

func catalogError(err error) error {
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, catalog.ErrInvalid), errors.As(err, &pg) && (pg.Code == "22P02" || pg.Code == "23514"):
		return Invalid()
	case errors.Is(err, catalog.ErrConflict):
		return Conflict()
	case errors.Is(err, catalog.ErrDenied):
		return Forbidden()
	}
	return ResourceError(err)
}

func catalogOutput[T any](v T, err error) (*output[T], error) {
	return &output[T]{v}, catalogError(err)
}

type paging struct {
	operation, cursor string
	filter            catalog.Filter
}

func (a *routes) catalogCursor(ctx context.Context, p paging) (Codec[catalog.Position], catalog.Position, error) {
	signature, err := json.Marshal(p.filter)
	codec := Codec[catalog.Position]{Key: []byte(a.Config().CursorKey), Scope: "catalog:" + p.operation + "\x00" + Current(ctx).ID + "\x00" + string(signature), MaxBytes: 3072}
	if err != nil || p.cursor == "" {
		return codec, catalog.Position{}, err
	}
	pos, err := codec.Decode(p.cursor)
	return codec, pos, err
}

func browseDirectory[T catalog.CoursesPage | catalog.TeachersPage](ctx context.Context, a *routes, p paging, read func(context.Context, catalog.Filter, catalog.Position) (T, *catalog.Position, error)) (*output[T], error) {
	settings, err := reviewService(ctx, a.Queries()).Policy(ctx, p.filter.School)
	if err != nil {
		return nil, err
	}
	p.filter.MinimumReviews = int32(settings.MinReviews)
	codec, pos, err := a.catalogCursor(ctx, p)
	if err != nil {
		return nil, err
	}
	page, next, err := read(ctx, p.filter, pos)
	if next != nil {
		cursor, e := codec.Encode(*next)
		if e != nil {
			return nil, e
		}
		switch v := any(&page).(type) {
		case *catalog.CoursesPage:
			v.NextCursor = cursor
		case *catalog.TeachersPage:
			v.NextCursor = cursor
		}
	}
	return catalogOutput(page, err)
}

func (a *routes) browseRoutes(r catalog.Reader, policy RoutePolicy, path string) {
	if policy.Auth == Admin {
		Register(a.API, op("GET", path+"/courses", "listAdminCourses"), policy, func(ctx context.Context, in *adminCoursesInput) (*output[catalog.CoursesPage], error) {
			f := catalog.Filter{
				Admin: true, Status: in.Status, School: in.School, Campus: in.Campus, Department: in.Department,
				Category: in.Category, Nature: in.Nature, TeacherCode: in.TeacherCode,
				Query: in.Query, Limit: in.Limit, Sort: in.Sort,
			}
			return browseDirectory(ctx, a, paging{"listAdminCourses", in.Cursor, f}, r.Courses)
		})
		Register(a.API, op("GET", path+"/teachers", "listAdminTeachers"), policy, func(ctx context.Context, in *adminTeachersInput) (*output[catalog.TeachersPage], error) {
			f := catalog.Filter{Admin: true, Status: in.Status, School: in.School, Campus: in.Campus, Department: in.Department, Query: in.Query, Limit: in.Limit, Sort: in.Sort}
			return browseDirectory(ctx, a, paging{"listAdminTeachers", in.Cursor, f}, r.Teachers)
		})
		return
	}
	Register(a.API, op("GET", path+"/courses", "listSchoolCourses"), policy, func(ctx context.Context, in *coursesInput) (*output[catalog.CoursesPage], error) {
		f := catalog.Filter{
			ID: in.ID, School: in.School, Campus: in.Campus, Department: in.Department,
			Category: in.Category, Nature: in.Nature, TeacherCode: in.TeacherCode,
			Query: in.Query, Limit: in.Limit, Sort: in.Sort,
		}
		return browseDirectory(ctx, a, paging{"listSchoolCourses", in.Cursor, f}, r.Courses)
	})
	Register(a.API, op("GET", path+"/teachers", "listSchoolTeachers"), policy, func(ctx context.Context, in *teachersInput) (*output[catalog.TeachersPage], error) {
		f := catalog.Filter{ID: in.ID, School: in.School, Campus: in.Campus, Department: in.Department, Query: in.Query, Limit: in.Limit, Sort: in.Sort}
		return browseDirectory(ctx, a, paging{"listSchoolTeachers", in.Cursor, f}, r.Teachers)
	})
}

func (a *routes) catalogRoutes() {
	r := catalog.Reader{Q: a.Queries()}
	public := RoutePolicy{Auth: Public, Cache: CachePublicETag, Guard: None, Consent: Exempt}
	member := RoutePolicy{Auth: Member, Cache: CachePrivateETag, Guard: Protected, Consent: Required}
	Register(a.API, op("GET", schoolsPath, "listSchools"), public, func(ctx context.Context, _ *struct{}) (*output[[]catalog.SchoolSummary], error) {
		return catalogOutput(r.Schools(ctx))
	})
	Register(a.API, op("GET", schoolPath, "getSchool"), public, func(ctx context.Context, in *SchoolPathInput) (*output[catalog.Structure], error) {
		return catalogOutput(r.Structure(ctx, in.School, false))
	})
	a.browseRoutes(r, member, schoolPath)
	Register(a.API, op("GET", schoolPath+"/courses/{short_code}", "getSchoolCourse"), member, func(ctx context.Context, in *schoolCodeInput) (*output[catalog.CourseDetail], error) {
		return catalogOutput(r.Course(ctx, in.School, in.Code))
	})
	Register(a.API, op("GET", schoolPath+"/teachers/{short_code}", "getSchoolTeacher"), member, func(ctx context.Context, in *schoolCodeInput) (*output[catalog.TeacherDetail], error) {
		return catalogOutput(r.Teacher(ctx, in.School, in.Code))
	})
	Register(a.API, op("GET", "/api/v1/catalog/courses/{short_code}", "getCourseByShortCode"), member, func(ctx context.Context, in *ShortCodeInput) (*output[catalog.CourseDetail], error) {
		return catalogOutput(r.Course(ctx, "", in.Code))
	})
	Register(a.API, op("GET", "/api/v1/catalog/teachers/{short_code}", "getTeacherByShortCode"), member, func(ctx context.Context, in *ShortCodeInput) (*output[catalog.TeacherDetail], error) {
		return catalogOutput(r.Teacher(ctx, "", in.Code))
	})
	search := func(ctx context.Context, p paging) (*output[catalog.SearchPage], error) {
		codec, pos, err := a.catalogCursor(ctx, p)
		if err != nil {
			return nil, err
		}
		page, next, err := r.Search(ctx, p.filter, pos, a.Search)
		if next != nil {
			page.NextCursor, err = codec.Encode(*next)
		}
		return catalogOutput(page, err)
	}
	Register(a.API, op("GET", schoolPath+"/search", "searchSchoolCatalog"), member, func(ctx context.Context, in *schoolSearchInput) (*output[catalog.SearchPage], error) {
		return search(ctx, paging{"school", in.Cursor, catalog.Filter{School: in.School, Campus: in.Campus, Department: in.Department, Query: in.Query, Kind: in.Kind, Limit: in.Limit}})
	})
	Register(a.API, op("GET", "/api/v1/search", "searchCatalog"), member, func(ctx context.Context, in *globalSearchInput) (*output[catalog.SearchPage], error) {
		return search(ctx, paging{"global", in.Cursor, catalog.Filter{IncludeSchools: true, School: in.School, Campus: in.Campus, Query: in.Query, Kind: in.Kind, Limit: in.Limit}})
	})
	read := AdminPolicy(catalogRead, ScopeScoped)
	a.browseRoutes(r, read, adminSchoolPath)
	Register(a.API, op("GET", adminSchoolsPath, "listAdminSchools"), read, func(ctx context.Context, in *adminSchoolList) (*output[[]catalog.School], error) {
		return catalogOutput(r.AdminSchools(ctx, in.slugs))
	})
	Register(a.API, op("GET", adminSchoolPath+"/structure", "getAdminSchoolStructure"), read, func(ctx context.Context, in *adminStructureInput) (*output[catalog.Structure], error) {
		st, err := r.Structure(ctx, in.School, true)
		if err == nil && !slices.Contains(in.campuses, "*") {
			st.Campuses = slices.DeleteFunc(st.Campuses, func(c catalog.Campus) bool {
				return !slices.Contains(in.campuses, c.Slug)
			})
		}
		return catalogOutput(st, err)
	})
	a.structureRoutes()
	a.entryRoutes()
}

// A collection spanning several scopes must use the filtered grants in its query.
type adminSchoolList struct{ slugs []string }

func (in *adminSchoolList) Restrict(grants []Grant, permission string) bool {
	for _, g := range grants {
		if g.Permission == permission && Covers(g.Scope, catalogScope(g.School, g.Campus)) {
			in.slugs = append(in.slugs, g.School)
		}
	}
	return len(in.slugs) > 0
}

type adminStructureInput struct {
	School   string `path:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
	campuses []string
}

func (in *adminStructureInput) Restrict(grants []Grant, permission string) bool {
	for _, g := range grants {
		if g.Permission == permission && (g.School == "*" || g.School == in.School) && (g.Module == "*" || g.Module == "catalog") && g.GroupID == "*" {
			in.campuses = append(in.campuses, g.Campus)
		}
	}
	return len(in.campuses) > 0
}
