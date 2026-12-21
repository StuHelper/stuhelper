package community

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/jackc/pgx/v5"
)

type Extension struct {
	Storage objectstore.Store
	api     *app.API
}

func (*Extension) Capability() string { return "community" }

var mode = app.StringSpec("community.default_moderation_mode", true, "published", "published", "pending")
var anonymous = app.BoolSpec("community.allow_anonymous", true, true)

func (*Extension) RegisterPolicies(r *app.Registry) {
	r.Add(attachment.PostsEnabled)
	r.Add(mode)
	r.Add(anonymous)
}

const (
	schoolPosts = "/api/v1/schools/{school}/community/posts"
	postPath    = "/api/v1/community/posts/{short_code}"
	commentPath = "/api/v1/community/comments/{id}"
	admin       = "/api/v1/admin/community"
	moderate    = "community.moderate"
	reveal      = "community.author.read"
)

var read = app.RoutePolicy{Auth: app.Member, Cache: app.CachePrivateETag, Guard: app.None, Consent: app.Required}
var write = app.RoutePolicy{Auth: app.Member, Cache: app.CacheNoStore, Guard: app.Protected, Consent: app.Required}

func op(m, p, id string) app.Operation { return app.Operation{Method: m, Path: p, OperationID: id} }
func scope(s, c string) app.Scope      { return app.ModuleScope(s, c, "community") }

type out[T any] struct{ Body T }

func reply[T any](v T, err error) (*out[T], error) { return &out[T]{v}, app.ResourceError(err) }

type SchoolPath struct {
	School string `path:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
}
type PostPath struct {
	Code string `path:"short_code" pattern:"^[1-9][0-9]{9}$"`
}
type CommunityAuthor struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Avatar      string `json:"avatar_url"`
}
type CommunityEntry struct {
	ID        string           `json:"id" format:"uuid"`
	State     string           `json:"state" enum:"published,pending,hidden,removed,withdrawn"`
	Revision  int32            `json:"revision"`
	School    string           `json:"school"`
	Campus    string           `json:"campus"`
	Anonymous bool             `json:"anonymous"`
	Label     string           `json:"anonymous_label,omitempty"`
	Author    *CommunityAuthor `json:"author"`
	Mine      bool             `json:"mine"`
	Body      string           `json:"body"`
	Created   time.Time        `json:"created_at"`
	Updated   time.Time        `json:"updated_at"`
	Published *time.Time       `json:"published_at,omitempty"`
}
type MutualAid struct {
	Status      string `json:"status,omitempty" enum:"open,in_progress,completed,closed"`
	Location    string `json:"location,omitempty" maxLength:"200"`
	TimeHint    string `json:"time_hint,omitempty" maxLength:"200"`
	ContactHint string `json:"contact_hint,omitempty" maxLength:"200"`
}
type CommunityImage struct {
	ID   string `json:"media_asset_id" format:"uuid"`
	MIME string `json:"mime_type"`
	Size int64  `json:"size_bytes"`
}
type CommunityMeta struct {
	Enabled   bool   `json:"posts_enabled"`
	Anonymous bool   `json:"allow_anonymous"`
	Mode      string `json:"moderation_mode" enum:"published,pending"`
}
type CommunityPost struct {
	CommunityEntry
	Code        string           `json:"short_code"`
	Zone        string           `json:"zone" enum:"square,mutual_aid"`
	Channel     string           `json:"channel"`
	Pinned      bool             `json:"pinned"`
	Locked      bool             `json:"locked"`
	Title       string           `json:"title"`
	Tags        []string         `json:"tags" nullable:"false"`
	LinkedKind  string           `json:"linked_kind,omitempty"`
	LinkedID    string           `json:"linked_id,omitempty"`
	LinkedCode  string           `json:"linked_short_code,omitempty"`
	LinkedTitle string           `json:"linked_title,omitempty"`
	Aid         *MutualAid       `json:"mutual_aid,omitempty"`
	Images      []CommunityImage `json:"images" nullable:"false"`
	Likes       int              `json:"like_count"`
	Comments    int              `json:"comment_count"`
	Liked       bool             `json:"liked"`
	Unavailable string           `json:"unavailable_reason,omitempty" enum:"linked_target_unavailable"`
}

type UnavailablePost struct {
	ID     string `json:"id" format:"uuid"`
	Code   string `json:"short_code"`
	Reason string `json:"unavailable_reason" enum:"linked_target_unavailable"`
}

func (p CommunityPost) MarshalJSON() ([]byte, error) {
	type full CommunityPost
	if p.Unavailable == "" || p.Title != "" {
		return json.Marshal(full(p))
	}
	return json.Marshal(UnavailablePost{p.ID, p.Code, p.Unavailable})
}

type CommunityComment struct {
	CommunityEntry
	PostID   string `json:"post_id"`
	Code     string `json:"short_code"`
	ParentID string `json:"parent_id,omitempty"`
	OP       bool   `json:"is_post_author"`
}
type Paging struct {
	Limit  int    `query:"limit" default:"20" minimum:"1" maximum:"100"`
	Cursor string `query:"cursor" maxLength:"4096"`
}
type Filters struct {
	Paging
	Campus     string `query:"campus"`
	Q          string `query:"q" maxLength:"150"`
	Zone       string `query:"zone" enum:"square,mutual_aid"`
	Channel    string `query:"channel" enum:"course,resource,campus,market,team,errand,agency"`
	LinkedKind string `query:"linked_kind" enum:"course,teacher,resource"`
	LinkedID   string `query:"linked_id" format:"uuid"`
}
type adminList struct {
	Filters
	School string `query:"school"`
	State  string `query:"state"`
	Post   string `query:"post_id" format:"uuid"`
}

func (i *adminList) AuthorizationScope() app.Scope { return scope(i.School, i.Campus) }

type CommunityPage[T any] struct {
	Items []T    `json:"items" nullable:"false"`
	Next  string `json:"next_cursor,omitempty"`
}
type position struct {
	ID     string
	Pinned bool
}

func page[T any](ctx context.Context, a *app.API, p Paging, view string, filters []any, query string, key func(T) position) (*out[CommunityPage[T]], error) {
	uid := app.Current(ctx).ID
	sig, err := json.Marshal([]any{uid, view, p.Limit, filters})
	if err != nil {
		return nil, err
	}
	codec := app.Codec[position]{Key: []byte(a.Config().CursorKey), MaxBytes: 128, Scope: "community:" + string(sig)}
	var pos position
	if p.Cursor != "" {
		pos, err = codec.Decode(p.Cursor)
		if err != nil {
			return nil, err
		}
	}
	args := []any{uid, pos.ID, p.Limit + 1}
	if view != "comments" {
		args = append(args, pos.Pinned)
	}
	args = append(args, filters...)
	rows, err := a.Pool().Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowTo[T])
	if err != nil {
		return nil, err
	}
	result := CommunityPage[T]{Items: items}
	if len(items) > p.Limit {
		result.Items = items[:p.Limit]
		result.Next, err = codec.Encode(key(items[p.Limit-1]))
	}
	return reply(result, err)
}

const available = `core.community_link_available(p.school_id,p.linked_kind,p.linked_id)`
const published = `p.state='published' AND s.status='active'`
const visible = `EXISTS(SELECT FROM core.visible_community_posts vp WHERE vp.id=p.id)`

const activeAuthor = `u.status='active' AND (u.closure_effective_at IS NULL OR u.closure_effective_at>now())`

// Labels depend on the entry alone. Never send author IDs to ordinary or moderation clients.
const author = `'school',s.slug,'campus',coalesce(c.slug,''),'mine',x.author_id=$1::uuid,
 'anonymous_label',CASE WHEN x.anonymous THEN right(x.id::text,8) END,
 'author',CASE WHEN NOT x.anonymous AND ` + activeAuthor + `
 THEN jsonb_build_object('username',u.username,'display_name',u.display_name,'avatar_url',
 CASE WHEN u.privacy_settings->>'show_avatar'='true' THEN u.avatar_url ELSE '' END) END`
const joins = ` JOIN core.schools s ON s.id=x.school_id LEFT JOIN core.campuses c ON c.id=x.campus_id JOIN identity.users u ON u.id=x.author_id WHERE `

// Both callers bind the viewer at $1 and the admin endpoint flag at $5.
func selectPost(view string) string {
	source := "core.community_posts"
	if view == "public" {
		source = "core.visible_community_posts"
	}
	contact := `$5::boolean OR p.author_id=$1::uuid`
	if view == "detail" {
		contact += ` OR (p.state='published' AND coalesce(p.mutual_aid->>'status','open') IN ('open','in_progress') AND ` + activeAuthor + `)`
	}
	return `SELECT CASE WHEN NOT $5::boolean AND p.author_id<>$1::uuid AND NOT ` + available + ` THEN
 jsonb_build_object('id',p.id,'short_code',p.short_code,'unavailable_reason','linked_target_unavailable')
 ELSE to_jsonb(p)-'school_slug'-'author_id'-'search_tsv'||jsonb_build_object(` + author + `,
 'unavailable_reason',CASE WHEN NOT ` + available + ` THEN 'linked_target_unavailable' END,
 'mutual_aid',CASE WHEN ` + contact + ` THEN p.mutual_aid ELSE p.mutual_aid-'contact_hint' END,
 'linked_title',CASE p.linked_kind
   WHEN 'course' THEN (SELECT name FROM core.courses WHERE id=p.linked_id)
   WHEN 'teacher' THEN (SELECT name FROM core.teachers WHERE id=p.linked_id)
   WHEN 'resource' THEN (SELECT title FROM core.resources WHERE id=p.linked_id) END,
 'linked_short_code',CASE p.linked_kind
   WHEN 'course' THEN (SELECT short_code FROM core.courses WHERE id=p.linked_id)
   WHEN 'teacher' THEN (SELECT short_code FROM core.teachers WHERE id=p.linked_id)
   WHEN 'resource' THEN (SELECT short_code FROM core.resources WHERE id=p.linked_id) END,
 'liked',EXISTS(SELECT FROM core.community_post_likes l WHERE l.post_id=p.id AND l.user_id=$1),
 'images',ARRAY(SELECT jsonb_build_object('media_asset_id',m.id,'mime_type',m.mime_type,'size_bytes',m.size_bytes)
 FROM core.community_post_images i JOIN core.media_assets m ON m.id=i.media_asset_id WHERE i.post_id=p.id AND m.state='active' ORDER BY i.sort_order)) END
 FROM ` + source + ` p CROSS JOIN LATERAL (SELECT p.*) x ` + joins
}

const selectComment = `SELECT to_jsonb(x)-'author_id'||jsonb_build_object(` + author + `,'short_code',p.short_code,
 'is_post_author',x.author_id=p.author_id AND x.anonymous=p.anonymous AND ` + activeAuthor + `)
 FROM core.community_comments x JOIN core.community_posts p ON p.id=x.post_id ` + joins

func posts(ctx context.Context, a *app.API, i adminList, view string) (*out[CommunityPage[CommunityPost]], error) {
	where := map[string]string{"public": "true", "mine": "p.author_id=$1", "admin": "true"}[view]
	i.Q = strings.TrimSpace(i.Q)
	filters := []any{view == "admin", i.School, i.Campus, i.Zone, i.Channel, i.LinkedKind, i.LinkedID, i.State, i.Post}
	where += `
 AND ($6='' OR s.slug=$6)
 AND ($7='' OR c.slug=$7) AND ($8='' OR p.zone=$8) AND ($9='' OR p.channel=$9)
 AND ($10='' OR p.linked_kind=$10) AND ($11='' OR p.linked_id=nullif($11,'')::uuid) AND ($12='' OR p.state=$12)
 AND ($13='' OR p.id=nullif($13,'')::uuid)`
	if i.Q != "" {
		filters = append(filters, i.Q)
		where += " AND " + app.HybridSearchSQL("ARRAY[p.short_code,p.title,p.body] || p.tags", "p.search_tsv", "$14")
	}
	return page(ctx, a, i.Paging, view, filters, selectPost(view)+where+`
 AND ($2='' OR (p.pinned,p.id)<($4::bool,nullif($2,'')::uuid)) ORDER BY p.pinned DESC,p.id DESC LIMIT $3`,
		func(p CommunityPost) position { return position{p.ID, p.Pinned} })
}
func detail(ctx context.Context, a *app.API, code, id string) (*out[CommunityPost], error) {
	var p CommunityPost
	err := a.Pool().QueryRow(ctx, selectPost("detail")+`(($5 AND p.id=nullif($2,'')::uuid) OR (NOT $5 AND p.short_code=$3 AND p.state='published' AND s.status=$4))`, app.Current(ctx).ID, id, code, "active", id != "").Scan(&p)
	if err == nil && id != "" && !app.CurrentSession(ctx).Allows(moderate, scope(p.School, p.Campus)) {
		return nil, app.Forbidden()
	}
	return reply(p, err)
}
func comments(ctx context.Context, a *app.API, i adminList, code string, moderated bool) (*out[CommunityPage[CommunityComment]], error) {
	return page(ctx, a, i.Paging, "comments", []any{code, i.School, i.Campus, i.State, i.Q, i.Post, i.Zone, i.Channel, i.LinkedKind, i.LinkedID, moderated}, selectComment+`
 ($4='' OR (p.short_code=$4 AND (CASE WHEN $14 THEN x.author_id=$1 AND x.state IN ('hidden','removed') ELSE x.state='published' END) AND `+visible+`))
 AND ($5='' OR s.slug=$5) AND ($6='' OR c.slug=$6) AND ($7='' OR x.state=$7)
 AND ($8='' OR strpos(lower(x.body),lower($8))>0) AND ($9='' OR x.post_id=nullif($9,'')::uuid)
 AND ($10='' OR p.zone=$10) AND ($11='' OR p.channel=$11) AND ($12='' OR p.linked_kind=$12)
 AND ($13='' OR p.linked_id=nullif($13,'')::uuid)
 AND ($2='' OR x.id>nullif($2,'')::uuid) ORDER BY x.id ASC LIMIT $3`,
		func(c CommunityComment) position { return position{ID: c.ID} })
}
func (e *Extension) Register(a *app.API) {
	e.api = a
	e.writes(a)
	e.admin(a)
	e.images(a)
	app.Register(a, op("GET", schoolPosts, "listCommunityPosts"), read, func(ctx context.Context, i *struct {
		SchoolPath
		Filters
	}) (*out[CommunityPage[CommunityPost]], error) {
		return posts(ctx, a, adminList{Filters: i.Filters, School: i.School}, "public")
	})
	app.Register(a, op("GET", postPath, "getCommunityPost"), write, func(ctx context.Context, i *PostPath) (*out[CommunityPost], error) { return detail(ctx, a, i.Code, "") })
	app.Register(a, op("GET", postPath+"/comments", "listCommunityComments"), read, func(ctx context.Context, i *struct {
		PostPath
		Paging
	}) (*out[CommunityPage[CommunityComment]], error) {
		return comments(ctx, a, adminList{Filters: Filters{Paging: i.Paging}}, i.Code, false)
	})
	private := read
	private.Cache = app.CacheNoStore
	app.Register(a, op("GET", "/api/v1/schools/{school}/community/meta", "communityMeta"), read, func(ctx context.Context, i *SchoolPath) (*out[CommunityMeta], error) {
		var active bool
		if err := a.Pool().QueryRow(ctx, "SELECT status='active' FROM core.schools WHERE slug=$1", i.School).Scan(&active); err != nil {
			return nil, app.ResourceError(err)
		}
		if !active {
			return nil, app.NotFound()
		}
		values, err := a.Store().Snapshot(ctx, i.School, attachment.PostsEnabled, anonymous, mode)
		if err != nil {
			return nil, err
		}
		var m CommunityMeta
		m.Enabled, _ = app.PolicyValue(values, attachment.PostsEnabled)
		m.Anonymous, _ = app.PolicyValue(values, anonymous)
		m.Mode, _ = app.PolicyValue(values, mode)
		return reply(m, nil)
	})
	// Keep author-only appeal candidates out of the public, ETag-cached thread.
	app.Register(a, op("GET", "/api/v1/me/posts/{short_code}/moderated-comments", "myModeratedComments"), private, func(ctx context.Context, i *struct {
		PostPath
		Paging
	}) (*out[CommunityPage[CommunityComment]], error) {
		return comments(ctx, a, adminList{Filters: Filters{Paging: i.Paging}}, i.Code, true)
	})
	app.Register(a, op("GET", "/api/v1/me/posts", "listMyPosts"), private, func(ctx context.Context, i *Filters) (*out[CommunityPage[CommunityPost]], error) {
		return posts(ctx, a, adminList{Filters: *i}, "mine")
	})
	list := app.AdminPolicy(moderate, app.ScopeScoped)
	app.Register(a, op("GET", admin+"/posts", "adminCommunityPosts"), list, func(ctx context.Context, i *adminList) (*out[CommunityPage[CommunityPost]], error) {
		return posts(ctx, a, *i, "admin")
	})
	app.Register(a, op("GET", admin+"/posts/{id}", "adminCommunityPost"), app.AdminPolicy(moderate, app.ScopeResource), func(ctx context.Context, i *app.ResourceID) (*out[CommunityPost], error) {
		return detail(ctx, a, "", i.ID)
	})
	app.Register(a, op("GET", admin+"/comments", "adminCommunityComments"), list, func(ctx context.Context, i *adminList) (*out[CommunityPage[CommunityComment]], error) {
		return comments(ctx, a, *i, "", false)
	})
	communitySchema(a)
}
