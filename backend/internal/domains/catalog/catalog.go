package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/StuHelper/stuhelper/backend/internal/appcore"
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

func catalogScope(school, campus string) appcore.Scope {
	return appcore.Scope{School: appcore.Dimension(school), Campus: appcore.Dimension(campus), Module: "catalog", GroupID: "*"}
}

type SchoolPathInput struct {
	School string `path:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
}

func (in SchoolPathInput) AuthorizationScope() appcore.Scope { return catalogScope(in.School, "") }

type ShortCodeInput struct {
	Code string `path:"short_code" pattern:"^[1-9][0-9]{9}$"`
}

// Resolve canonical redirects once and return only the exact detail that was authorized.
type courseLookup struct {
	ShortCodeInput
	detail CourseDetail
}

func (in *courseLookup) EligibilitySchool(ctx context.Context, a *appcore.API) (string, error) {
	detail, err := (Reader{Q: a.Queries()}).Course(ctx, "", in.Code)
	in.detail = detail
	return detail.School.Slug, err
}

type teacherLookup struct {
	ShortCodeInput
	detail TeacherDetail
}

func (in *teacherLookup) EligibilitySchool(ctx context.Context, a *appcore.API) (string, error) {
	detail, err := (Reader{Q: a.Queries()}).Teacher(ctx, "", in.Code)
	in.detail = detail
	return detail.School.Slug, err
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

func (in BrowseInput) AuthorizationScope() appcore.Scope { return catalogScope(in.School, in.Campus) }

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
	Kind       string `query:"kind" enum:"all,course,teacher,resource,post,review,wiki" default:"all"`
}

type globalSearchInput struct {
	SearchInput
	School string `query:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
	Kind   string `query:"kind" enum:"all,school,course,teacher,resource,post,review,wiki" default:"all"`
}

func catalogError(err error) error {
	var pg *pgconn.PgError
	switch {
	case errors.Is(err, ErrInvalid), errors.As(err, &pg) && (pg.Code == "22P02" || pg.Code == "23514"):
		return appcore.Invalid()
	case errors.Is(err, ErrConflict):
		return appcore.Conflict()
	case errors.Is(err, ErrDenied):
		return appcore.Forbidden()
	}
	return appcore.ResourceError(err)
}

func catalogOutput[T any](v T, err error) (*output[T], error) {
	return &output[T]{v}, catalogError(err)
}

type paging struct {
	operation, cursor string
	filter            Filter
}

func (a *routes) catalogCursor(ctx context.Context, p paging) (appcore.Codec[Position], Position, error) {
	signature, err := json.Marshal(p.filter)
	codec := appcore.Codec[Position]{Key: []byte(a.Config().CursorKey), Scope: "catalog:" + p.operation + "\x00" + appcore.Current(ctx).ID + "\x00" + string(signature), MaxBytes: 3072}
	if err != nil || p.cursor == "" {
		return codec, Position{}, err
	}
	pos, err := codec.Decode(p.cursor)
	return codec, pos, err
}

func browseDirectory[T CoursesPage | TeachersPage](ctx context.Context, a *routes, p paging, read func(context.Context, Filter, Position) (T, *Position, error)) (*output[T], error) {
	minimum, err := a.MinimumReviews(ctx, a.Queries(), p.filter.School)
	if err != nil {
		return nil, err
	}
	p.filter.MinimumReviews = int32(minimum)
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
		case *CoursesPage:
			v.NextCursor = cursor
		case *TeachersPage:
			v.NextCursor = cursor
		}
	}
	return catalogOutput(page, err)
}

func (a *routes) browseRoutes(r Reader, policy appcore.RoutePolicy, path string) {
	if policy.Auth == appcore.Admin {
		appcore.Register(a.API, op("GET", path+"/courses", "listAdminCourses"), policy, func(ctx context.Context, in *adminCoursesInput) (*output[CoursesPage], error) {
			f := Filter{
				Admin: true, Status: in.Status, School: in.School, Campus: in.Campus, Department: in.Department,
				Category: in.Category, Nature: in.Nature, TeacherCode: in.TeacherCode,
				Query: in.Query, Limit: in.Limit, Sort: in.Sort,
			}
			return browseDirectory(ctx, a, paging{"listAdminCourses", in.Cursor, f}, r.Courses)
		})
		appcore.Register(a.API, op("GET", path+"/teachers", "listAdminTeachers"), policy, func(ctx context.Context, in *adminTeachersInput) (*output[TeachersPage], error) {
			f := Filter{Admin: true, Status: in.Status, School: in.School, Campus: in.Campus, Department: in.Department, Query: in.Query, Limit: in.Limit, Sort: in.Sort}
			return browseDirectory(ctx, a, paging{"listAdminTeachers", in.Cursor, f}, r.Teachers)
		})
		return
	}
	appcore.Register(a.API, op("GET", path+"/courses", "listSchoolCourses"), policy, func(ctx context.Context, in *coursesInput) (*output[CoursesPage], error) {
		f := Filter{
			ID: in.ID, School: in.School, Campus: in.Campus, Department: in.Department,
			Category: in.Category, Nature: in.Nature, TeacherCode: in.TeacherCode,
			Query: in.Query, Limit: in.Limit, Sort: in.Sort,
		}
		return browseDirectory(ctx, a, paging{"listSchoolCourses", in.Cursor, f}, r.Courses)
	})
	appcore.Register(a.API, op("GET", path+"/teachers", "listSchoolTeachers"), policy, func(ctx context.Context, in *teachersInput) (*output[TeachersPage], error) {
		f := Filter{ID: in.ID, School: in.School, Campus: in.Campus, Department: in.Department, Query: in.Query, Limit: in.Limit, Sort: in.Sort}
		return browseDirectory(ctx, a, paging{"listSchoolTeachers", in.Cursor, f}, r.Teachers)
	})
}

func catalogContent(cache appcore.CacheMode) appcore.RoutePolicy {
	return appcore.RoutePolicy{Auth: appcore.Member, Cache: cache, Guard: appcore.Protected, Consent: appcore.Required, EligibilityAction: "content.enter"}
}

func (a *routes) catalogRoutes() {
	r := Reader{Q: a.Queries()}
	public := appcore.RoutePolicy{Auth: appcore.Public, Cache: appcore.CachePublicETag, Guard: appcore.None, Consent: appcore.Exempt}
	member := catalogContent(appcore.CachePrivateETag)
	appcore.Register(a.API, op("GET", schoolsPath, "listSchools"), public, func(ctx context.Context, _ *struct{}) (*output[[]SchoolSummary], error) {
		return catalogOutput(r.Schools(ctx))
	})
	appcore.Register(a.API, op("GET", schoolPath, "getSchool"), public, func(ctx context.Context, in *SchoolPathInput) (*output[Structure], error) {
		return catalogOutput(r.Structure(ctx, in.School, false))
	})
	a.browseRoutes(r, member, schoolPath)
	appcore.Register(a.API, op("GET", schoolPath+"/courses/{short_code}", "getSchoolCourse"), member, func(ctx context.Context, in *schoolCodeInput) (*output[CourseDetail], error) {
		return catalogOutput(r.Course(ctx, in.School, in.Code))
	})
	appcore.Register(a.API, op("GET", schoolPath+"/teachers/{short_code}", "getSchoolTeacher"), member, func(ctx context.Context, in *schoolCodeInput) (*output[TeacherDetail], error) {
		return catalogOutput(r.Teacher(ctx, in.School, in.Code))
	})
	appcore.Register(a.API, op("GET", "/api/v1/catalog/courses/{short_code}", "getCourseByShortCode"), member, func(ctx context.Context, in *courseLookup) (*output[CourseDetail], error) {
		return catalogOutput(in.detail, nil)
	})
	appcore.Register(a.API, op("GET", "/api/v1/catalog/teachers/{short_code}", "getTeacherByShortCode"), member, func(ctx context.Context, in *teacherLookup) (*output[TeacherDetail], error) {
		return catalogOutput(in.detail, nil)
	})
	a.termRoutes(member)
	read := appcore.AdminPolicy(catalogRead, appcore.ScopeScoped)
	a.browseRoutes(r, read, adminSchoolPath)
	appcore.Register(a.API, op("GET", adminSchoolsPath, "listAdminSchools"), read, func(ctx context.Context, in *adminSchoolList) (*output[[]School], error) {
		return catalogOutput(r.AdminSchools(ctx, in.slugs))
	})
	appcore.Register(a.API, op("GET", adminSchoolPath+"/structure", "getAdminSchoolStructure"), read, func(ctx context.Context, in *adminStructureInput) (*output[Structure], error) {
		st, err := r.Structure(ctx, in.School, true)
		if err == nil && !slices.Contains(in.campuses, "*") {
			st.Campuses = slices.DeleteFunc(st.Campuses, func(c Campus) bool {
				return !slices.Contains(in.campuses, c.Slug)
			})
		}
		return catalogOutput(st, err)
	})
	a.structureRoutes()
	a.entryRoutes()
	a.recentCourseRoutes()
}

// A collection spanning several scopes must use the filtered grants in its query.
type adminSchoolList struct{ slugs []string }

func (in *adminSchoolList) Restrict(grants []appcore.Grant, permission string) bool {
	for _, g := range grants {
		if g.Permission == permission && appcore.Covers(g.Scope, catalogScope(g.School, g.Campus)) {
			in.slugs = append(in.slugs, g.School)
		}
	}
	return len(in.slugs) > 0
}

type adminStructureInput struct {
	School   string `path:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
	campuses []string
}

func (in *adminStructureInput) Restrict(grants []appcore.Grant, permission string) bool {
	for _, g := range grants {
		if g.Permission == permission && (g.School == "*" || g.School == in.School) && (g.Module == "*" || g.Module == "catalog") && g.GroupID == "*" {
			in.campuses = append(in.campuses, g.Campus)
		}
	}
	return len(in.campuses) > 0
}

// Global search has no single school resolver. Check each school represented on
// the page once, excluding public school listings. A hit can also reveal
// review text or resource metadata subject to a more specific policy.
func (a *routes) checkSearchHits(ctx context.Context, f Filter, hits []SearchHit) *appcore.Problem {
	operation := "searchSchoolCatalog"
	if f.IncludeSchools {
		operation = "searchCatalog"
	}
	checked := make(map[string]bool)
	type scope struct{ school, action string }
	authorized := make(map[scope]bool)
	for _, hit := range hits {
		if hit.Kind == "school" {
			continue
		}
		if !appcore.ValidSchoolSlug(hit.School) || f.School != "" && f.School != hit.School {
			return appcore.Forbidden()
		}
		if f.School == "" && !checked[hit.School] {
			if prob := a.checkSearchSchool(ctx, hit.School, hit.Kind); prob != nil {
				return prob
			}
			checked[hit.School] = true
		}
		var action string
		switch hit.Kind {
		case "review":
			action = "read_full"
		case "resource":
			action = "resources.discover"
		default:
			continue
		}
		key := scope{hit.School, action}
		if !authorized[key] {
			if prob := a.CheckEligibility(ctx, appcore.EligibilityInput{
				School: hit.School, Action: action, Principal: appcore.Current(ctx), Operation: operation,
			}); prob != nil {
				return prob
			}
			authorized[key] = true
		}
	}
	return nil
}

func (a *routes) checkSearchSchool(ctx context.Context, school, kind string) *appcore.Problem {
	if prob := a.CheckGuardScope(ctx, "searchCatalog", school); prob != nil || kind == "school" {
		return prob
	}
	return a.CheckEligibility(ctx, appcore.EligibilityInput{
		School: school, Action: "content.enter", Principal: appcore.Current(ctx), Operation: "searchCatalog",
	})
}

type SearchExtension struct{}

func (*SearchExtension) Capability() string { return "search" }
func (*SearchExtension) Register(api *appcore.API) {
	a := &routes{API: api}
	r := Reader{Q: a.Queries()}
	member := catalogContent(appcore.CachePrivateETag)
	search := func(ctx context.Context, p paging) (*output[SearchPage], error) {
		codec, pos, err := a.catalogCursor(ctx, p)
		if err != nil {
			return nil, err
		}
		page, next, err := r.Search(ctx, p.filter, pos, a.Search)
		if err != nil {
			return nil, catalogError(err)
		}
		if prob := a.checkSearchHits(ctx, p.filter, page.Items); prob != nil {
			return nil, prob
		}
		if next != nil {
			page.NextCursor, err = codec.Encode(*next)
		}
		return catalogOutput(page, err)
	}
	appcore.Register(a.API, op("GET", schoolPath+"/search", "searchSchoolCatalog"), member, func(ctx context.Context, in *schoolSearchInput) (*output[SearchPage], error) {
		return search(ctx, paging{"school", in.Cursor, Filter{School: in.School, Campus: in.Campus, Department: in.Department, Query: in.Query, Kind: in.Kind, Limit: in.Limit}})
	})
	global := member
	global.EligibilityAction = ""
	appcore.Register(a.API, op("GET", "/api/v1/search", "searchCatalog"), global, func(ctx context.Context, in *globalSearchInput) (*output[SearchPage], error) {
		if in.School != "" {
			exists, err := a.Queries().ActiveSchoolExists(ctx, in.School)
			if err != nil {
				return nil, catalogError(err)
			}
			if !exists {
				return catalogOutput(SearchPage{Items: []SearchHit{}}, nil)
			}
			if prob := a.checkSearchSchool(ctx, in.School, in.Kind); prob != nil {
				return nil, prob
			}
		}
		return search(ctx, paging{"global", in.Cursor, Filter{IncludeSchools: true, School: in.School, Campus: in.Campus, Query: in.Query, Kind: in.Kind, Limit: in.Limit}})
	})
	a.popularRoutes()
}
