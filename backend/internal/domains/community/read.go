package community

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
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

var mode = app.Field("community.posting", "moderation", app.StringSpec("community.default_moderation_mode", true, "published", "published", "pending"))
var anonymous = app.Field("community.posting", "allow_anonymous", app.BoolSpec("community.allow_anonymous", true, true))

func (*Extension) RegisterPolicies(r *app.Registry) {
	r.AddGroup(nil, attachment.PostsEnabled, mode, anonymous)
}

const (
	schoolPosts = "/api/v1/schools/{school}/community/posts"
	postPath    = "/api/v1/community/posts/{short_code}"
	commentPath = "/api/v1/community/comments/{id}"
	admin       = "/api/v1/admin/community"
	moderate    = "community.moderate"
	reveal      = "community.author.read"
)

var read = app.RoutePolicy{Auth: app.Member, Cache: app.CachePrivateETag, Guard: app.Protected, Consent: app.Required, EligibilityAction: "content.enter"}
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

func (p PostPath) EligibilitySchool(ctx context.Context, a *app.API) (string, error) {
	return a.Queries().CommunityTargetSchool(ctx, sqlc.CommunityTargetSchoolParams{Code: p.Code})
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
	Enabled           bool                       `json:"posts_enabled"`
	Anonymous         bool                       `json:"allow_anonymous"`
	Mode              string                     `json:"moderation_mode" enum:"published,pending"`
	ExtensionChannels []app.CommunityChannelSpec `json:"extension_channels" nullable:"false"`
}
type CommunityPost struct {
	CommunityEntry
	Code        string                   `json:"short_code"`
	Zone        string                   `json:"zone" enum:"square,mutual_aid"`
	Channel     string                   `json:"channel"`
	Pinned      bool                     `json:"pinned"`
	Locked      bool                     `json:"locked"`
	Title       string                   `json:"title"`
	Tags        []string                 `json:"tags" nullable:"false"`
	LinkedKind  string                   `json:"linked_kind,omitempty"`
	LinkedID    string                   `json:"linked_id,omitempty"`
	LinkedCode  string                   `json:"linked_short_code,omitempty"`
	LinkedTitle string                   `json:"linked_title,omitempty"`
	LinkedCard  *app.CommunityLinkedCard `json:"linked_card,omitempty"`
	Aid         *MutualAid               `json:"mutual_aid,omitempty"`
	Images      []CommunityImage         `json:"images" nullable:"false"`
	Likes       int                      `json:"like_count"`
	Comments    int                      `json:"comment_count"`
	Liked       bool                     `json:"liked"`
	Unavailable string                   `json:"unavailable_reason,omitempty" enum:"linked_target_unavailable"`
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
	Channel    string `query:"channel" pattern:"^[a-z][a-z0-9_]{1,31}$"`
	LinkedKind string `query:"linked_kind" pattern:"^[a-z][a-z0-9_]{1,31}$"`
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

func page[T any](ctx context.Context, a *app.API, p Paging, view string, filters []any, load func(position) ([][]byte, error), key func(T) position) (*out[CommunityPage[T]], error) {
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
	items, err := app.DecodeRows[T](load(pos))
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

func hydrateExtensionLinks(ctx context.Context, a *app.API, items []CommunityPost) error {
	if a == nil || len(items) == 0 || len(a.CommunityExtensions()) == 0 {
		return nil
	}
	type extBatch struct {
		ext    app.CommunityExtensionHook
		school string
		refs   []app.CommunityLinkedRef
		idx    []int
	}
	batches := map[string]*extBatch{}
	for idx := range items {
		p := &items[idx]
		if p.LinkedKind == "" || p.LinkedID == "" || p.LinkedKind == "course" || p.LinkedKind == "teacher" || p.LinkedKind == "resource" {
			continue
		}
		ext := a.CommunityExtensionForKind(p.LinkedKind)
		if ext == nil {
			continue
		}
		key := p.School + "\x00" + p.LinkedKind
		b := batches[key]
		if b == nil {
			b = &extBatch{ext: ext, school: p.School}
			batches[key] = b
		}
		b.refs = append(b.refs, app.CommunityLinkedRef{Kind: p.LinkedKind, ID: p.LinkedID})
		b.idx = append(b.idx, idx)
	}
	if len(batches) == 0 {
		return nil
	}
	return pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		for _, b := range batches {
			cards, err := b.ext.HydrateLinks(ctx, tx, b.school, b.refs)
			if err != nil {
				return err
			}
			for _, i := range b.idx {
				p := &items[i]
				if card, ok := cards[app.CommunityLinkedRef{Kind: p.LinkedKind, ID: p.LinkedID}]; ok {
					c := card
					p.LinkedCard = &c
					if p.LinkedTitle == "" {
						p.LinkedTitle = c.Title
					}
					if p.LinkedCode == "" {
						p.LinkedCode = c.Code
					}
				}
			}
		}
		return nil
	})
}

func posts(ctx context.Context, a *app.API, i adminList, view string) (*out[CommunityPage[CommunityPost]], error) {
	i.Q = strings.TrimSpace(i.Q)
	filters := []any{view == "admin", i.School, i.Campus, i.Zone, i.Channel, i.LinkedKind, i.LinkedID, i.State, i.Post}
	if i.Q != "" {
		filters = append(filters, i.Q)
	}
	uid, q := app.Current(ctx).ID, a.Queries()
	res, err := page(ctx, a, i.Paging, view, filters, func(pos position) ([][]byte, error) {
		switch view {
		case "public":
			if i.Q != "" {
				return q.ListCommunityPostsPublicSearch(ctx, sqlc.ListCommunityPostsPublicSearchParams{
					Viewer:     uid,
					School:     i.School,
					Campus:     i.Campus,
					Zone:       i.Zone,
					Channel:    i.Channel,
					LinkedKind: i.LinkedKind,
					LinkedID:   i.LinkedID,
					Query:      i.Q,
					LastID:     pos.ID,
					Pinned:     pos.Pinned,
					PageSize:   int32(i.Limit + 1),
				})
			}
			return q.ListCommunityPostsPublic(ctx, sqlc.ListCommunityPostsPublicParams{
				Viewer:     uid,
				School:     i.School,
				Campus:     i.Campus,
				Zone:       i.Zone,
				Channel:    i.Channel,
				LinkedKind: i.LinkedKind,
				LinkedID:   i.LinkedID,
				LastID:     pos.ID,
				Pinned:     pos.Pinned,
				PageSize:   int32(i.Limit + 1),
			})
		case "mine":
			if i.Q != "" {
				return q.ListCommunityPostsMineSearch(ctx, sqlc.ListCommunityPostsMineSearchParams{
					Viewer:     uid,
					Campus:     i.Campus,
					Zone:       i.Zone,
					Channel:    i.Channel,
					LinkedKind: i.LinkedKind,
					LinkedID:   i.LinkedID,
					Query:      i.Q,
					LastID:     pos.ID,
					Pinned:     pos.Pinned,
					PageSize:   int32(i.Limit + 1),
				})
			}
			return q.ListCommunityPostsMine(ctx, sqlc.ListCommunityPostsMineParams{
				Viewer:     uid,
				Campus:     i.Campus,
				Zone:       i.Zone,
				Channel:    i.Channel,
				LinkedKind: i.LinkedKind,
				LinkedID:   i.LinkedID,
				LastID:     pos.ID,
				Pinned:     pos.Pinned,
				PageSize:   int32(i.Limit + 1),
			})
		case "admin":
			if i.Q != "" {
				return q.ListCommunityPostsAdminSearch(ctx, sqlc.ListCommunityPostsAdminSearchParams{
					Viewer:     uid,
					School:     i.School,
					Campus:     i.Campus,
					Zone:       i.Zone,
					Channel:    i.Channel,
					LinkedKind: i.LinkedKind,
					LinkedID:   i.LinkedID,
					State:      i.State,
					Post:       i.Post,
					Query:      i.Q,
					LastID:     pos.ID,
					Pinned:     pos.Pinned,
					PageSize:   int32(i.Limit + 1),
				})
			}
			return q.ListCommunityPostsAdmin(ctx, sqlc.ListCommunityPostsAdminParams{
				Viewer:     uid,
				School:     i.School,
				Campus:     i.Campus,
				Zone:       i.Zone,
				Channel:    i.Channel,
				LinkedKind: i.LinkedKind,
				LinkedID:   i.LinkedID,
				State:      i.State,
				Post:       i.Post,
				LastID:     pos.ID,
				Pinned:     pos.Pinned,
				PageSize:   int32(i.Limit + 1),
			})

		default:
			return nil, app.Invalid()
		}
	}, func(p CommunityPost) position { return position{p.ID, p.Pinned} })
	if err == nil && res != nil {
		if herr := hydrateExtensionLinks(ctx, a, res.Body.Items); herr != nil {
			return nil, app.ResourceError(herr)
		}
	}
	return res, err
}
func detail(ctx context.Context, a *app.API, code, id string) (*out[CommunityPost], error) {
	var p CommunityPost
	var err error
	uid := app.Current(ctx).ID
	if id != "" {
		p, err = app.DecodeRow[CommunityPost](a.Queries().AdminCommunityPostDetail(ctx, sqlc.AdminCommunityPostDetailParams{Viewer: uid, ID: id}))
	} else {
		p, err = app.DecodeRow[CommunityPost](a.Queries().CommunityPostDetail(ctx, sqlc.CommunityPostDetailParams{Viewer: uid, Code: code}))
	}
	if err == nil && id != "" && !app.CurrentSession(ctx).Allows(moderate, scope(p.School, p.Campus)) {
		return nil, app.Forbidden()
	}
	if err == nil {
		slice := []CommunityPost{p}
		if herr := hydrateExtensionLinks(ctx, a, slice); herr != nil {
			return nil, app.ResourceError(herr)
		}
		p = slice[0]
	}
	return reply(p, err)
}
func comments(ctx context.Context, a *app.API, i adminList, code string, moderated bool) (*out[CommunityPage[CommunityComment]], error) {
	return page(ctx, a, i.Paging, "comments", []any{code, i.School, i.Campus, i.State, i.Q, i.Post, i.Zone, i.Channel, i.LinkedKind, i.LinkedID, moderated}, func(pos position) ([][]byte, error) {
		q, uid := a.Queries(), app.Current(ctx).ID
		if code == "" {
			return q.ListCommunityCommentsAdmin(ctx, sqlc.ListCommunityCommentsAdminParams{
				Viewer:     uid,
				School:     i.School,
				Campus:     i.Campus,
				State:      i.State,
				Query:      i.Q,
				Post:       i.Post,
				Zone:       i.Zone,
				Channel:    i.Channel,
				LinkedKind: i.LinkedKind,
				LinkedID:   i.LinkedID,
				LastID:     pos.ID,
				PageSize:   int32(i.Limit + 1),
			})
		}
		if moderated {
			return q.ListCommunityCommentsModerated(ctx, sqlc.ListCommunityCommentsModeratedParams{Viewer: uid, Code: code, LastID: pos.ID, PageSize: int32(i.Limit + 1)})
		}
		return q.ListCommunityCommentsPublic(ctx, sqlc.ListCommunityCommentsPublicParams{Viewer: uid, Code: code, LastID: pos.ID, PageSize: int32(i.Limit + 1)})
	}, func(c CommunityComment) position { return position{ID: c.ID} })
}
func (e *Extension) Register(a *app.API) {
	e.api = a
	e.writes(a)
	e.admin(a)
	uncached := read
	uncached.Cache = app.CacheNoStore
	e.images(a, uncached)
	app.Register(a, op("GET", schoolPosts, "listCommunityPosts"), read, func(ctx context.Context, i *struct {
		SchoolPath
		Filters
	}) (*out[CommunityPage[CommunityPost]], error) {
		return posts(ctx, a, adminList{Filters: i.Filters, School: i.School}, "public")
	})
	app.Register(a, op("GET", postPath, "getCommunityPost"), uncached, func(ctx context.Context, i *PostPath) (*out[CommunityPost], error) {
		return detail(ctx, a, i.Code, "")
	})
	app.Register(a, op("GET", postPath+"/comments", "listCommunityComments"), read, func(ctx context.Context, i *struct {
		PostPath
		Paging
	}) (*out[CommunityPage[CommunityComment]], error) {
		return comments(ctx, a, adminList{Filters: Filters{Paging: i.Paging}}, i.Code, false)
	})
	private := app.RoutePolicy{Auth: app.Member, Cache: app.CacheNoStore, Guard: app.None, Consent: app.Required}
	app.Register(a, op("GET", "/api/v1/schools/{school}/community/meta", "communityMeta"), read, func(ctx context.Context, i *SchoolPath) (*out[CommunityMeta], error) {
		active, err := a.Queries().CommunitySchoolActive(ctx, i.School)
		if err != nil {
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
		m.ExtensionChannels = a.CommunityChannels()
		if m.ExtensionChannels == nil {
			m.ExtensionChannels = []app.CommunityChannelSpec{}
		}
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
