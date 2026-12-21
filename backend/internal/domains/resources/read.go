package resources

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
)

type Extension struct {
	Storage objectstore.Store
	api     *app.API
}

func (*Extension) Capability() string { return "resources" }

var mode = app.StringSpec("resources.default_moderation_mode", true, "pending", "published", "pending")
var files = app.IntSpec("resources.max_files_per_resource", true, 10, 1, 20)

func (*Extension) RegisterPolicies(r *app.Registry) { r.Add(mode); r.Add(files) }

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
	Title       string         `json:"title" minLength:"1" maxLength:"200"`
	Description string         `json:"description,omitempty" maxLength:"5000"`
	Tags        []string       `json:"tags,omitempty" maxItems:"20"`
	Category    string         `json:"category_id" format:"uuid"`
	Attributes  map[string]any `json:"attributes,omitempty"`
	Origin      string         `json:"origin_kind" enum:"original,known,unknown"`
	Source      string         `json:"origin_source,omitempty" maxLength:"500"`
	Author      string         `json:"origin_author,omitempty" maxLength:"200"`
	License     string         `json:"origin_license,omitempty" maxLength:"100"`
}
type Association struct {
	Course    string `json:"course_id" format:"uuid"`
	Directory string `json:"directory_id,omitempty" format:"uuid"`
	Teacher   string `json:"teacher_id,omitempty" format:"uuid"`
	Term      string `json:"term_id,omitempty" format:"uuid"`
}
type version struct {
	Metadata
	ID     string         `json:"id"`
	Number int            `json:"version_no"`
	State  string         `json:"state"`
	Reason string         `json:"decision_reason,omitempty"`
	Files  []resourceFile `json:"files" nullable:"false"`
}
type resource struct {
	Association
	ID         string    `json:"id"`
	Code       string    `json:"short_code"`
	School     string    `json:"school"`
	Campus     string    `json:"campus"`
	CourseName string    `json:"course_name"`
	State      string    `json:"state"`
	Revision   int32     `json:"revision"`
	Uploader   *string   `json:"uploader" nullable:"true"`
	Mine       bool      `json:"mine"`
	Version    version   `json:"version"`
	History    []version `json:"history,omitempty"`
	title      string
	orderedAt  *time.Time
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

type queryer interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

type versionView string

const (
	publicVersion    versionView = "published"
	ownerLatest      versionView = "owner"
	submittedLatest  versionView = "latest"
	submittedHistory versionView = "submitted"
)

const versions = `SELECT coalesce(jsonb_agg(to_jsonb(v)||jsonb_build_object('files',coalesce((
 SELECT jsonb_agg(jsonb_build_object('id',f.id,'display_name',f.display_name,'mime_type',a.mime_type,'size_bytes',a.size_bytes,'sha256',a.sha256,
 'media_asset_id',CASE WHEN r.uploader_id=$1::uuid THEN a.id END) ORDER BY f.sort_order)
 FROM core.resource_files f JOIN core.media_assets a ON a.id=f.media_asset_id WHERE f.version_id=v.id),'[]')) ORDER BY v.version_no DESC),'[]')
 FROM (SELECT v.* FROM core.resource_versions v WHERE v.resource_id=r.id
 AND ($2='owner' OR ($2 IN ('latest','submitted') AND v.state<>'draft') OR ($2='published' AND v.id=r.active_version_id))
 ORDER BY v.version_no DESC LIMIT CASE WHEN $2='submitted' THEN NULL ELSE 1 END) v`
const selectResources = `SELECT r.id::text,r.short_code,s.slug,coalesce(p.slug,''),r.course_id::text,c.name,coalesce(r.teacher_id::text,''),coalesce(r.term_id::text,''),coalesce(r.directory_id::text,''),
 r.state,r.revision,CASE WHEN u.status<>'disabled' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now()) THEN u.username END,
 r.uploader_id=$1::uuid,r.title,CASE WHEN $2='published' THEN r.published_at ELSE r.updated_at END,(` + versions + `) FROM `
const resourceJoins = ` r JOIN identity.users u ON u.id=r.uploader_id JOIN core.schools s ON s.id=r.school_id
 JOIN core.courses c ON c.id=r.course_id LEFT JOIN core.campuses p ON p.id=r.campus_id WHERE `
const published = `core.visible_resources`

func list(ctx context.Context, q queryer, view versionView, where string, args ...any) ([]resource, error) {
	source := "core.resources"
	if view == publicVersion {
		source = published
	}
	rows, err := q.Query(ctx, selectResources+source+resourceJoins+where, append([]any{app.Current(ctx).ID, view}, args...)...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (resource, error) {
		var r resource
		var vs []version
		err := row.Scan(&r.ID, &r.Code, &r.School, &r.Campus, &r.Course, &r.CourseName, &r.Teacher, &r.Term, &r.Directory, &r.State, &r.Revision, &r.Uploader, &r.Mine, &r.title, &r.orderedAt, &vs)
		if err == nil && len(vs) == 0 {
			return r, errors.New("missing version")
		}
		if err == nil {
			r.Version = vs[0]
			if view == submittedHistory {
				r.History = vs
			}
		}
		return r, err
	})
}

// The view identifies the endpoint. Sign the same filters passed to the query.
func page(ctx context.Context, a *app.API, view versionView, p ResourcePaging, sort, where string, filters ...any) (*out[ResourcesPage], error) {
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
	// $1 and $2 belong to list. Reserve $3-$5 for the cursor tuple and page size.
	var key any = pos.At
	order := ` AND ($3='' OR (r.updated_at,r.id)<($4::timestamptz,nullif($3,'')::uuid)) ORDER BY r.updated_at DESC,r.id DESC`
	if sort == "title" {
		key = pos.Title
		order = ` AND ($3='' OR (r.title COLLATE "C",r.id)>($4::text,nullif($3,'')::uuid)) ORDER BY r.title COLLATE "C" ASC,r.id ASC`
	} else if view == publicVersion {
		// DESC places null timestamps first. A null cursor must also reach dated rows.
		order = ` AND ($3='' OR (r.published_at,r.id)<($4::timestamptz,nullif($3,'')::uuid)
 OR ($4 IS NULL AND (r.published_at IS NOT NULL OR r.id<nullif($3,'')::uuid)))
 ORDER BY r.published_at DESC,r.id DESC`
	}
	args := append([]any{pos.ID, key, p.Limit + 1}, filters...)
	items, err := list(ctx, a.Pool(), view, where+order+" LIMIT $5", args...)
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
		i.Q = strings.TrimSpace(i.Q)
		filters := []any{i.School, i.Course, i.Category, i.Directory, i.Field, i.Value, i.ID}
		where := `s.slug=$6 AND ($7='' OR r.course_id=nullif($7,'')::uuid) AND ($8='' OR r.category_id=nullif($8,'')::uuid)
 AND ($9='' OR r.directory_id=nullif($9,'')::uuid)
 AND ($10::text='' OR r.attributes->>$10::text=$11) AND ($12='' OR r.id=nullif($12,'')::uuid)`
		if i.Q != "" {
			filters = append(filters, i.Q)
			where += " AND " + app.HybridSearchSQL("ARRAY[r.short_code,r.title,r.description] || r.tags", "r.search_tsv", fmt.Sprintf("$%d", 5+len(filters)))
		}
		return page(ctx, a, publicVersion, i.ResourcePaging, i.Sort, where, filters...)
	})
	app.Register(a, op("GET", schoolPath+"/duplicates", "duplicateResources"), private, func(ctx context.Context, i *duplicates) (*out[[]resource], error) {
		return reply(list(ctx, a.Pool(), publicVersion, `s.slug=$3 AND r.course_id=(SELECT coalesce(canonical_id,id) FROM core.courses WHERE school_id=s.id AND id=$4)
 AND EXISTS(SELECT FROM core.resource_files f JOIN core.media_assets a ON a.id=f.media_asset_id WHERE f.version_id=r.active_version_id AND a.sha256=$5) LIMIT 50`, i.School, i.Course, i.SHA))
	})
	app.Register(a, op("GET", base+"/{short_code}", "resourceDetail"), read, func(ctx context.Context, i *Detail) (*out[resource], error) {
		return one(list(ctx, a.Pool(), publicVersion, "r.short_code=$3 AND ($4='' OR s.slug=$4)", i.Code, i.School))
	})
	app.Register(a, op("GET", "/api/v1/me/resources", "myResources"), private, func(ctx context.Context, i *struct {
		ResourcePaging
		Code string `query:"short_code"`
	}) (*out[ResourcesPage], error) {
		return page(ctx, a, ownerLatest, i.ResourcePaging, "", "r.uploader_id=$1 AND (r.state<>'removed' OR r.active_version_id IS NOT NULL OR EXISTS(SELECT FROM core.resource_versions v WHERE v.resource_id=r.id AND v.state='rejected')) AND ($6='' OR r.short_code=$6)", i.Code)
	})
	app.Register(a, op("GET", adminPath, "adminResources"), app.AdminPolicy(moderate, app.ScopeScoped), func(ctx context.Context, i *adminList) (*out[ResourcesPage], error) {
		return page(ctx, a, submittedLatest, i.ResourcePaging, "", `r.state<>'draft' AND ($6='' OR s.slug=$6) AND ($7='' OR p.slug=$7) AND ($8='' OR r.state=$8) AND ($9='' OR strpos(lower(r.title||' '||r.short_code),lower($9))>0)`, i.School, i.Campus, i.State, i.Q)
	})
	app.Register(a, op("GET", adminPath+"/{id}", "adminResource"), app.AdminPolicy(moderate, app.ScopeResource), func(ctx context.Context, i *app.ResourceID) (*out[resource], error) {
		r, err := one(list(ctx, a.Pool(), submittedHistory, "r.state<>'draft' AND r.id=$3", i.ID))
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
	rows, err := q.SearchResources(ctx, sqlc.SearchResourcesParams{Locale: app.RequestLocale(ctx), LastRank: p.LastRank, LastLabel: p.LastLabel, LastID: p.LastID, LastKind: p.LastKind, PageSize: p.PageSize, Query: p.Query, Kind: p.Kind, School: p.School, Campus: p.Campus, Department: p.Department, Words: p.Words})
	hits := make([]sqlc.SearchCatalogRow, len(rows))
	for i, row := range rows {
		hits[i] = sqlc.SearchCatalogRow(row)
	}
	return hits, err
}
