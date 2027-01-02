package resources

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgtype"
)

type Extension struct {
	Storage objectstore.Store
	api     *app.API
}

func (*Extension) Capability() string { return "resources" }

var mode = app.StringSpec("resources.default_moderation_mode", true, "pending", "published", "pending")
var bundleBytes = app.IntSpec("resources.bundle_max_bytes", false, 1<<30, 1<<20, 4<<30)
var files = app.Field("resources.upload", "max_files_per_resource", app.IntSpec("resources.max_files_per_resource", true, 10, 1, 20))

func (*Extension) RegisterPolicies(r *app.Registry) {
	r.Add(mode)
	r.AddGroup(nil, attachment.Enabled, attachment.Size, attachment.Groups, files)
	r.Add(bundleBytes)
}

const (
	schoolPath = "/api/v1/schools/{school}/resources"
	base       = "/api/v1/resources"
	adminPath  = "/api/v1/admin/resources"
	manage     = "resources.manage"
	moderate   = "resources.moderate"
)

var read = app.RoutePolicy{Auth: app.Member, Cache: app.CachePrivateETag, Guard: app.None, Consent: app.Required}
var private = app.RoutePolicy{Auth: app.Member, Cache: app.CacheNoStore, Guard: app.None, Consent: app.Required}
var write = app.RoutePolicy{Auth: app.Member, Cache: app.CacheNoStore, Guard: app.Protected, Consent: app.Required}

func op(m, p, id string) huma.Operation { return huma.Operation{Method: m, Path: p, OperationID: id} }

type out[T any] struct{ Body T }

func reply[T any](v T, err error) (*out[T], error) { return &out[T]{v}, app.ResourceError(err) }

type SchoolPath struct {
	School string `path:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
}

func scope(s, c string) app.Scope                   { return app.ModuleScope(s, c, "resources") }
func (i *SchoolPath) AuthorizationScope() app.Scope { return scope(i.School, "") }

type resourceFile struct {
	ID    string `json:"id"`
	Asset string `json:"media_asset_id,omitempty"`
	Name  string `json:"display_name"`
	MIME  string `json:"mime_type"`
	Size  int64  `json:"size_bytes"`
	SHA   string `json:"sha256"`
}
type Metadata struct {
	UploadLicenseVersion string         `json:"upload_license_version,omitempty" maxLength:"64"`
	UploadLicenseDigest  string         `json:"upload_license_digest,omitempty" pattern:"^[0-9a-f]{64}$"`
	Title                string         `json:"title" minLength:"1" maxLength:"200"`
	Description          string         `json:"description,omitempty" maxLength:"5000"`
	Tags                 []string       `json:"tags,omitempty" maxItems:"20"`
	Category             string         `json:"category_id" format:"uuid"`
	Attributes           map[string]any `json:"attributes,omitempty"`
	Origin               string         `json:"origin_kind" enum:"original,known,unknown"`
	Source               string         `json:"origin_source,omitempty" maxLength:"500"`
	Author               string         `json:"origin_author,omitempty" maxLength:"200"`
	License              string         `json:"origin_license,omitempty" maxLength:"100"`
}
type Association struct {
	Course    string `json:"course_id" format:"uuid"`
	Directory string `json:"directory_id,omitempty" format:"uuid"`
	Teacher   string `json:"teacher_id,omitempty" format:"uuid"`
	Term      string `json:"term_id,omitempty" format:"uuid"`
}
type version struct {
	Metadata
	Access string         `json:"access" enum:"public,restricted"`
	ID     string         `json:"id"`
	Number int            `json:"version_no"`
	State  string         `json:"state"`
	Reason string         `json:"decision_reason,omitempty"`
	Files  []resourceFile `json:"files" nullable:"false"`
}
type resource struct {
	Association
	Access      string                 `json:"access" enum:"public,restricted"`
	ID          string                 `json:"id"`
	Code        string                 `json:"short_code"`
	School      string                 `json:"school"`
	Campus      string                 `json:"campus"`
	CourseName  string                 `json:"course_name"`
	State       string                 `json:"state"`
	Revision    int32                  `json:"revision"`
	Uploader    *string                `json:"uploader" nullable:"true"`
	Mine        bool                   `json:"mine"`
	Version     version                `json:"version"`
	History     []version              `json:"history,omitempty"`
	Entitlement *app.EntitlementStatus `json:"entitlement,omitempty"`
	title       string
	orderedAt   *time.Time
}
type ResourcePaging struct {
	Cursor string `query:"cursor" maxLength:"4096"`
	Limit  int    `query:"limit" default:"30" minimum:"1" maximum:"100"`
}
type ResourcesPage struct {
	Items      []resource `json:"items" nullable:"false"`
	NextCursor string     `json:"next_cursor,omitempty"`
}
type position struct {
	ID    string
	At    *time.Time `json:",omitempty"`
	Title string     `json:",omitempty"`
}
type browse struct {
	SchoolPath
	ResourcePaging
	ID        string `query:"id" format:"uuid"`
	Course    string `query:"course_id" format:"uuid"`
	Directory string `query:"directory_id" format:"uuid"`
	Category  string `query:"category_id" format:"uuid"`
	Q         string `query:"q" maxLength:"150"`
	Field     string `query:"field" maxLength:"50"`
	Value     string `query:"value" maxLength:"200"`
	Sort      string `query:"sort" enum:"recent,title" default:"recent"`
}
type Detail struct {
	Code   string `path:"short_code" pattern:"^[1-9][0-9]{9}$"`
	School string `query:"school"`
}
type duplicates struct {
	SchoolPath
	Course string `query:"course_id" format:"uuid" required:"true"`
	SHA    string `query:"sha256" pattern:"^[0-9a-f]{64}$" required:"true"`
}
type adminList struct {
	ResourcePaging
	School string `query:"school"`
	Campus string `query:"campus"`
	State  string `query:"state"`
	Q      string `query:"q" maxLength:"150"`
}

func (i *adminList) AuthorizationScope() app.Scope { return scope(i.School, i.Campus) }

type versionView string

const (
	publicVersion   versionView = "published"
	ownerLatest     versionView = "owner"
	submittedLatest versionView = "latest"
)

func decodeResources(history bool, data [][]byte, err error) ([]resource, error) {
	if err != nil {
		return nil, err
	}
	items := make([]resource, len(data))
	for j, raw := range data {
		var row struct {
			resource
			Title     string     `json:"title"`
			OrderedAt *time.Time `json:"ordered_at"`
			Versions  []version  `json:"versions"`
		}
		if err = json.Unmarshal(raw, &row); err != nil {
			return nil, err
		}
		if len(row.Versions) == 0 {
			return nil, errors.New("missing version")
		}
		r := row.resource
		r.title, r.orderedAt, r.Version = row.Title, row.OrderedAt, row.Versions[0]
		r.Access = r.Version.Access
		if history {
			r.History = row.Versions
		}
		items[j] = r
	}
	return items, nil
}

func (p position) timestamp() pgtype.Timestamptz {
	if p.At == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *p.At, Valid: true}
}

// The view identifies the endpoint. Sign the same filters passed to the query.
func page(ctx context.Context, a *app.API, view versionView, p ResourcePaging, sort string, filters []any, load func(position) ([][]byte, error)) (*out[ResourcesPage], error) {
	signature, err := json.Marshal([]any{app.Current(ctx).ID, view, sort, p.Limit, filters})
	if err != nil {
		return nil, err
	}
	codec := app.Codec[position]{Key: []byte(a.Config().CursorKey), Scope: "resources:" + string(signature), MaxBytes: 2048}
	var pos position
	if p.Cursor != "" {
		pos, err = codec.Decode(p.Cursor)
		if err != nil {
			return nil, err
		}
	}
	rows, err := load(pos)
	items, err := decodeResources(false, rows, err)
	result := ResourcesPage{Items: items}
	if err == nil && len(items) > p.Limit {
		result.Items = items[:p.Limit]
		last := result.Items[p.Limit-1]
		next := position{ID: last.ID, At: last.orderedAt}
		if sort == "title" {
			next.Title, next.At = last.title, nil
		}
		result.NextCursor, err = codec.Encode(next)
	}
	return reply(result, err)
}

func one(rs []resource, err error) (*out[resource], error) {
	if err != nil {
		return nil, err
	}
	if len(rs) != 1 {
		return nil, app.NotFound()
	}
	return reply(rs[0], nil)
}
func (e *Extension) Register(a *app.API) {
	e.api = a
	e.taxonomy(a)
	e.writes(a)
	e.transfers(a)
	app.Register(a, op("GET", schoolPath, "browseResources"), read, func(ctx context.Context, i *browse) (*out[ResourcesPage], error) {
		if prob := a.CheckEligibility(ctx, app.EligibilityInput{
			Action:    "resources.discover",
			School:    i.School,
			Principal: app.Current(ctx),
			Operation: "browseResources",
		}); prob != nil {
			return nil, prob
		}
		i.Q = strings.TrimSpace(i.Q)
		filters := []any{i.School, i.Course, i.Category, i.Directory, i.Field, i.Value, i.ID}
		if i.Q != "" {
			filters = append(filters, i.Q)
		}
		res, err := page(ctx, a, publicVersion, i.ResourcePaging, i.Sort, filters, func(pos position) ([][]byte, error) {
			switch {
			case i.Sort == "title" && i.Q != "":
				return a.Queries().BrowseResourcesTitleSearch(ctx, sqlc.BrowseResourcesTitleSearchParams{
					Viewer:    app.Current(ctx).ID,
					School:    i.School,
					Course:    i.Course,
					Category:  i.Category,
					Directory: i.Directory,
					Field:     i.Field,
					Value:     i.Value,
					ID:        i.ID,
					Query:     i.Q,
					LastID:    pos.ID,
					LastTitle: pos.Title,
					PageSize:  int32(i.Limit + 1),
				})
			case i.Sort == "title":
				return a.Queries().BrowseResourcesTitle(ctx, sqlc.BrowseResourcesTitleParams{
					Viewer:    app.Current(ctx).ID,
					School:    i.School,
					Course:    i.Course,
					Category:  i.Category,
					Directory: i.Directory,
					Field:     i.Field,
					Value:     i.Value,
					ID:        i.ID,
					LastID:    pos.ID,
					LastTitle: pos.Title,
					PageSize:  int32(i.Limit + 1),
				})
			case i.Q != "":
				return a.Queries().BrowseResourcesRecentSearch(ctx, sqlc.BrowseResourcesRecentSearchParams{
					Viewer:    app.Current(ctx).ID,
					School:    i.School,
					Course:    i.Course,
					Category:  i.Category,
					Directory: i.Directory,
					Field:     i.Field,
					Value:     i.Value,
					ID:        i.ID,
					Query:     i.Q,
					LastID:    pos.ID,
					LastTime:  pos.timestamp(),
					PageSize:  int32(i.Limit + 1),
				})
			default:
				return a.Queries().BrowseResourcesRecent(ctx, sqlc.BrowseResourcesRecentParams{
					Viewer:    app.Current(ctx).ID,
					School:    i.School,
					Course:    i.Course,
					Category:  i.Category,
					Directory: i.Directory,
					Field:     i.Field,
					Value:     i.Value,
					ID:        i.ID,
					LastID:    pos.ID,
					LastTime:  pos.timestamp(),
					PageSize:  int32(i.Limit + 1),
				})
			}
		})
		if err == nil && res != nil && len(res.Body.Items) > 0 {
			ids := make([]string, len(res.Body.Items))
			for idx, item := range res.Body.Items {
				ids[idx] = item.ID
			}
			if statuses, serr := a.DescribeEntitlements(ctx, app.Current(ctx), i.School, ids); serr == nil && len(statuses) > 0 {
				for idx := range res.Body.Items {
					if st, ok := statuses[res.Body.Items[idx].ID]; ok {
						c := st
						res.Body.Items[idx].Entitlement = &c
					}
				}
			}
		}
		return res, err
	})
	upload := write
	upload.EligibilityAction = "resources.upload"
	app.Register(a, op("GET", schoolPath+"/duplicates", "duplicateResources"), upload, func(ctx context.Context, i *duplicates) (*out[[]resource], error) {
		rows, err := a.Queries().DuplicateResources(ctx, sqlc.DuplicateResourcesParams{Viewer: app.Current(ctx).ID, School: i.School, Course: i.Course, Sha: i.SHA})
		return reply(decodeResources(false, rows, err))
	})
	app.Register(a, op("GET", base+"/{short_code}", "resourceDetail"), read, func(ctx context.Context, i *Detail) (*out[resource], error) {
		rows, err := a.Queries().PublicResource(ctx, sqlc.PublicResourceParams{Viewer: app.Current(ctx).ID, Code: i.Code, School: i.School})
		res, err := one(decodeResources(false, rows, err))
		if err == nil && res != nil {
			if prob := a.CheckEligibility(ctx, app.EligibilityInput{
				Action:    "resources.discover",
				School:    res.Body.School,
				Principal: app.Current(ctx),
				Operation: "resourceDetail",
			}); prob != nil {
				return nil, prob
			}
			if statuses, serr := a.DescribeEntitlements(ctx, app.Current(ctx), res.Body.School, []string{res.Body.ID}); serr == nil {
				if st, ok := statuses[res.Body.ID]; ok {
					c := st
					res.Body.Entitlement = &c
				}
			}
		}
		return res, err
	})
	app.Register(a, op("GET", "/api/v1/me/resources", "myResources"), private, func(ctx context.Context, i *struct {
		ResourcePaging
		Code string `query:"short_code"`
	}) (*out[ResourcesPage], error) {
		return page(ctx, a, ownerLatest, i.ResourcePaging, "", []any{i.Code}, func(pos position) ([][]byte, error) {
			return a.Queries().ListMyResources(ctx, sqlc.ListMyResourcesParams{
				Viewer:   app.Current(ctx).ID,
				Code:     i.Code,
				LastID:   pos.ID,
				LastTime: pos.timestamp(),
				PageSize: int32(i.Limit + 1),
			})
		})
	})
	app.Register(a, op("GET", adminPath, "adminResources"), app.AdminPolicy(moderate, app.ScopeScoped), func(ctx context.Context, i *adminList) (*out[ResourcesPage], error) {
		return page(ctx, a, submittedLatest, i.ResourcePaging, "", []any{i.School, i.Campus, i.State, i.Q}, func(pos position) ([][]byte, error) {
			return a.Queries().ListAdminResources(ctx, sqlc.ListAdminResourcesParams{
				Viewer:   app.Current(ctx).ID,
				School:   i.School,
				Campus:   i.Campus,
				State:    i.State,
				Query:    i.Q,
				LastID:   pos.ID,
				LastTime: pos.timestamp(),
				PageSize: int32(i.Limit + 1),
			})
		})
	})
	app.Register(a, op("GET", adminPath+"/{id}", "adminResource"), app.AdminPolicy(moderate, app.ScopeResource), func(ctx context.Context, i *app.ResourceID) (*out[resource], error) {
		rows, err := a.Queries().AdminResource(ctx, sqlc.AdminResourceParams{Viewer: app.Current(ctx).ID, ID: i.ID})
		r, err := one(decodeResources(true, rows, err))
		if err == nil && !app.CurrentSession(ctx).Allows(moderate, scope(r.Body.School, r.Body.Campus)) {
			return nil, app.Forbidden()
		}
		return r, err
	})
}
func (*Extension) Search(ctx context.Context, q *sqlc.Queries, p sqlc.SearchCatalogParams) ([]sqlc.SearchCatalogRow, error) {
	if p.Kind != "all" && p.Kind != "resource" {
		return nil, nil
	}
	rows, err := q.SearchResources(ctx, sqlc.SearchResourcesParams{
		Locale:        app.RequestLocale(ctx),
		AllowedScopes: p.AllowedScopes, School: p.School, Campus: p.Campus, Department: p.Department,
		Query: p.Query, Words: p.Words, Kind: p.Kind, PageSize: p.PageSize,
		LastRank: p.LastRank, LastLabel: p.LastLabel, LastID: p.LastID, LastKind: p.LastKind,
	})
	hits := make([]sqlc.SearchCatalogRow, len(rows))
	for i, row := range rows {
		hits[i] = sqlc.SearchCatalogRow(row)
	}
	return hits, err
}
