// Package wiki implements the school-scoped knowledge base.
package wiki

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Extension struct {
	Storage objectstore.Store
	api     *app.API
}

func (*Extension) Capability() string { return "wiki" }

const base = "/api/v1/schools/{school}/wiki"
const pagePath = base + "/pages/{short_code}"
const imagePath = pagePath + "/revisions/{revision_id}/images/{asset_id}"

type SchoolPath struct {
	School string `path:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
}
type PagePath struct {
	SchoolPath
	Code string `path:"short_code" pattern:"^[1-9][0-9]{9}$"`
}
type imageInput struct {
	PagePath
	Revision string `path:"revision_id" format:"uuid"`
	Asset    string `path:"asset_id" format:"uuid"`
}
type Filters struct {
	SchoolPath
	Section string `query:"section_id" format:"uuid"`
	Campus  string `query:"campus" maxLength:"100"`
}
type Paging struct {
	Cursor string `query:"cursor" maxLength:"4096"`
	Limit  int    `query:"limit" default:"30" minimum:"1" maximum:"100"`
}
type RecentInput struct {
	Filters
	Paging
}
type backlinksInput struct {
	PagePath
	Paging
}
type searchInput struct {
	RecentInput
	Q string `query:"q" required:"true" minLength:"1" maxLength:"150"`
}

type WikiSection struct {
	ID        string            `json:"id" format:"uuid"`
	Slug      string            `json:"slug"`
	Names     map[string]string `json:"names"`
	NavGroup  string            `json:"nav_group"`
	SortOrder int               `json:"sort_order"`
}
type WikiSectionCount struct {
	WikiSection
	PageCount int `json:"page_count"`
}
type WikiSections struct {
	Items []WikiSectionCount `json:"items" nullable:"false"`
}
type WikiReference struct {
	ID        string `json:"id" format:"uuid"`
	ShortCode string `json:"short_code"`
	Title     string `json:"title"`
	Slug      string `json:"slug"`
}
type WikiEntry struct {
	WikiReference
	SectionID   string    `json:"section_id" format:"uuid"`
	ParentID    string    `json:"parent_id,omitempty" format:"uuid"`
	Campus      string    `json:"campus"`
	SortOrder   int       `json:"sort_order"`
	PublishedAt time.Time `json:"published_at"`
}
type WikiTree struct {
	Sections []WikiSectionCount `json:"sections" nullable:"false"`
	Pages    []WikiEntry        `json:"pages" nullable:"false"`
}
type WikiEntries struct {
	Items []WikiEntry `json:"items" nullable:"false"`
	Next  string      `json:"next_cursor,omitempty"`
}
type WikiRevision struct {
	ID          string    `json:"id" format:"uuid"`
	Version     int       `json:"version_no"`
	Title       string    `json:"title"`
	Slug        string    `json:"slug"`
	Summary     string    `json:"summary"`
	Origin      string    `json:"origin"`
	PublishedAt time.Time `json:"published_at"`
	Added       *int      `json:"added_lines,omitempty"`
	Removed     *int      `json:"removed_lines,omitempty"`
}
type WikiResolvedLink struct {
	ShortCode string `json:"short_code"`
	Title     string `json:"title,omitempty"`
	Slug      string `json:"slug,omitempty"`
	Available bool   `json:"available"`
}
type WikiImage struct {
	Width    int32  `json:"width,omitempty"`
	Height   int32  `json:"height,omitempty"`
	AssetID  string `json:"asset_id" format:"uuid"`
	Filename string `json:"filename"`
	Mime     string `json:"mime_type"`
	Size     int64  `json:"size_bytes"`
	URL      string `json:"url"`
}
type WikiPage struct {
	ID          string             `json:"id" format:"uuid"`
	ShortCode   string             `json:"short_code"`
	School      string             `json:"school"`
	Section     WikiSection        `json:"section"`
	Campus      string             `json:"campus"`
	ParentID    string             `json:"parent_id,omitempty" format:"uuid"`
	Breadcrumbs []WikiReference    `json:"breadcrumbs" nullable:"false"`
	Protection  string             `json:"protection"`
	AIHold      bool               `json:"ai_hold"`
	Revision    WikiRevision       `json:"revision"`
	TOC         []WikiHeading      `json:"toc" nullable:"false"`
	Nodes       []WikiNode         `json:"nodes" nullable:"false"`
	Links       []WikiResolvedLink `json:"resolved_links" nullable:"false"`
	Images      []WikiImage        `json:"images" nullable:"false"`
}

type output[T any] struct{ Body T }

func reply[T any](body T, err error) (*output[T], error) {
	return &output[T]{body}, app.ResourceError(err)
}

type routes struct {
	*app.API
	*Extension
}

func (e *Extension) Register(api *app.API) {
	e.api = api
	r := routes{api, e}
	read := app.RoutePolicy{Auth: app.Member, Cache: app.CachePrivateETag, Guard: app.Protected, Consent: app.Required, EligibilityAction: "content.enter"}
	adminRead := read
	adminRead.EligibilityBypass = &app.EligibilityBypass{Module: "wiki", Permissions: []string{moderate, manage}}
	get := func(path, id string) app.Operation { return app.Operation{Method: "GET", Path: path, OperationID: id} }
	app.Register(api, get(base+"/sections", "listSchoolWikiSections"), read, r.sections)
	app.Register(api, get(base+"/tree", "getSchoolWikiTree"), adminRead, r.tree)
	app.Register(api, get(base+"/recent", "listSchoolWikiRecent"), read, r.recent)
	app.Register(api, get(pagePath, "getSchoolWikiPage"), read, r.page)
	app.Register(api, get(pagePath+"/backlinks", "listSchoolWikiBacklinks"), read, r.backlinks)
	app.Register(api, get(base+"/search", "searchSchoolWiki"), adminRead, r.search)
	read.Cache = app.CacheNoStore
	app.Register(api, imageOperation(imagePath, "getSchoolWikiRevisionImage"), read, r.image)
	r.registerEditing(read)
	r.registerAdmin()
	r.registerGovernance()
	r.registerDelegations()
}

func imageOperation(path, id string) app.Operation {
	op := attachment.ImageOperation(path, id)
	for mime := range op.Responses["200"].Content {
		if mime != "image/jpeg" && mime != "image/png" {
			delete(op.Responses["200"].Content, mime)
		}
	}
	return op
}

func (r routes) snapshot(ctx context.Context, fn func(pgx.Tx) error) error {
	return pgx.BeginTxFunc(ctx, r.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, fn)
}

func (r routes) sections(ctx context.Context, in *SchoolPath) (*output[WikiSections], error) {
	items, err := app.DecodeRows[WikiSectionCount](r.Queries().WikiSections(ctx, sqlc.WikiSectionsParams{School: in.School}))
	return reply(WikiSections{items}, err)
}
func (r routes) tree(ctx context.Context, in *Filters) (*output[WikiTree], error) {
	var result WikiTree
	err := r.snapshot(ctx, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		var err error
		result.Sections, err = app.DecodeRows[WikiSectionCount](q.WikiSections(ctx, sqlc.WikiSectionsParams{School: in.School, Section: in.Section, Campus: in.Campus}))
		if err != nil {
			return err
		}
		result.Pages, err = app.DecodeRows[WikiEntry](q.WikiTree(ctx, sqlc.WikiTreeParams{School: in.School, Section: in.Section, Campus: in.Campus}))
		return err
	})
	return reply(result, err)
}
func (r routes) page(ctx context.Context, in *PagePath) (*output[WikiPage], error) {
	var page WikiPage
	err := r.snapshot(ctx, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		row, err := q.WikiPage(ctx, sqlc.WikiPageParams{School: in.School, Code: in.Code})
		if err != nil {
			return err
		}
		if err = json.Unmarshal(row.Detail, &page); err != nil {
			return err
		}
		doc, err := render(row.Markdown)
		if err != nil {
			return err
		}
		page.Nodes, page.TOC = doc.Nodes, doc.TOC
		page.Breadcrumbs, err = app.DecodeRows[WikiReference](q.WikiAncestors(ctx, sqlc.WikiAncestorsParams{School: in.School, Page: page.ID}))
		if err != nil {
			return err
		}
		if n := len(page.Breadcrumbs); n > 0 {
			page.ParentID = page.Breadcrumbs[n-1].ID
		}
		page.Links, err = resolveLinks(ctx, q, in.School, doc)
		if err != nil {
			return err
		}
		page.Images, err = revisionImages(ctx, q, sqlc.WikiImagesParams{School: in.School, Code: in.Code, Revision: page.Revision.ID})
		return err
	})
	return reply(page, err)
}

func resolveLinks(ctx context.Context, q *sqlc.Queries, school string, doc document) ([]WikiResolvedLink, error) {
	targets, err := q.WikiResolve(ctx, sqlc.WikiResolveParams{School: school, Codes: doc.Codes})
	if err != nil {
		return nil, err
	}
	visible := make(map[string]sqlc.WikiResolveRow, len(targets))
	for _, v := range targets {
		visible[v.ShortCode] = v
	}
	links := make([]WikiResolvedLink, 0, len(doc.Codes))
	for _, code := range doc.Codes {
		v, ok := visible[code]
		links = append(links, WikiResolvedLink{code, v.Title, v.Slug, ok})
	}

	return links, nil
}
func revisionImages(ctx context.Context, q *sqlc.Queries, p sqlc.WikiImagesParams) ([]WikiImage, error) {
	images, err := q.WikiImages(ctx, p)
	if err != nil {
		return nil, err
	}
	out := make([]WikiImage, 0, len(images))
	for _, v := range images {
		path := fmt.Sprintf("/api/v1/schools/%s/wiki/pages/%s/revisions/%s/images/%s", p.School, p.Code, p.Revision, v.AssetID)
		out = append(out, WikiImage{v.Width, v.Height, v.AssetID, v.Filename, v.MimeType, v.SizeBytes, path})
	}
	return out, nil
}
func (r routes) image(ctx context.Context, in *imageInput) (*attachment.StreamResponse, error) {
	rows, err := r.Queries().WikiImages(ctx, sqlc.WikiImagesParams{School: in.School, Code: in.Code, Revision: in.Revision, Asset: in.Asset})
	if err != nil {
		return nil, err
	}
	if len(rows) != 1 {
		return nil, app.NotFound()
	}
	return r.stream(ctx, rows[0])
}
func (r routes) stream(ctx context.Context, v sqlc.WikiImagesRow) (*attachment.StreamResponse, error) {
	f, err := r.Storage.OpenBlob(ctx, r.Pool(), v.BlobID)
	if errors.Is(err, objectstore.ErrNotFound) {
		return nil, app.NotFound()
	}
	if err != nil {
		return nil, err
	}
	return attachment.Stream(v.Filename, v.MimeType, true, 0, v.SizeBytes, v.SizeBytes, false, func(w io.Writer) error {
		defer func() { _ = f.Close() }()
		_, err := io.CopyN(w, f, v.SizeBytes)
		return err
	}), nil
}

type position struct {
	ID, Label string
	Time      time.Time
	Rank      int32
}

func (r routes) cursor(ctx context.Context, in RecentInput, operation, code, query string) (app.Codec[position], position, error) {
	scope, err := json.Marshal([]any{app.Current(ctx).ID, operation, in.Filters, in.Limit, code, query})
	c := app.Codec[position]{Key: []byte(r.Config().CursorKey), Scope: "wiki:" + string(scope), MaxBytes: 2900}
	pos := position{Rank: -1}
	if err == nil && in.Cursor != "" {
		pos, err = c.Decode(in.Cursor)
		if err == nil {
			switch operation {
			case "history":
				if pos.Rank < 1 {
					err = app.Invalid()
				}
			case "search":
				if pos.ID == "" || pos.Rank < 0 || pos.Label == "" {
					err = app.Invalid()
				}
			case "reports":
				if pos.ID == "" {
					err = app.Invalid()
				}
			default:
				if pos.ID == "" || pos.Time.IsZero() {
					err = app.Invalid()
				}
			}
		}
	}
	return c, pos, err
}
func (r routes) recent(ctx context.Context, in *RecentInput) (*output[WikiEntries], error) {
	return r.entries(ctx, *in, "")
}
func (r routes) backlinks(ctx context.Context, in *backlinksInput) (*output[WikiEntries], error) {
	return r.entries(ctx, RecentInput{Filters: Filters{SchoolPath: in.SchoolPath}, Paging: in.Paging}, in.Code)
}
func (r routes) entries(ctx context.Context, in RecentInput, code string) (*output[WikiEntries], error) {
	operation := "recent"
	if code != "" {
		operation = "backlinks"
	}
	c, pos, err := r.cursor(ctx, in, operation, code, "")
	if err != nil {
		return nil, err
	}
	var page WikiEntries
	err = r.snapshot(ctx, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		arg := sqlc.WikiRecentParams{School: in.School, Campus: in.Campus, Section: in.Section, LastID: pos.ID,
			LastTime: pgtype.Timestamptz{Time: pos.Time, Valid: pos.ID != ""}, PageSize: int32(in.Limit + 1)}
		var err error
		if code != "" {
			arg.Target, err = q.WikiVisibleID(ctx, sqlc.WikiVisibleIDParams{School: in.School, Code: code})
			if err != nil {
				return err
			}
		}
		page.Items, err = app.DecodeRows[WikiEntry](q.WikiRecent(ctx, arg))
		return err
	})
	if err == nil && len(page.Items) > in.Limit {
		page.Items = page.Items[:in.Limit]
		last := page.Items[in.Limit-1]
		page.Next, err = c.Encode(position{ID: last.ID, Time: last.PublishedAt})
	}
	return reply(page, err)
}

type WikiSearchHit struct {
	ID          string `json:"id" format:"uuid"`
	Title       string `json:"title"`
	ShortCode   string `json:"short_code"`
	SectionID   string `json:"section_id" format:"uuid"`
	SectionName string `json:"section_name"`
}
type WikiSearchResults struct {
	Items []WikiSearchHit `json:"items" nullable:"false"`
	Next  string          `json:"next_cursor,omitempty"`
}

func (r routes) search(ctx context.Context, in *searchInput) (*output[WikiSearchResults], error) {
	words := strings.Fields(in.Q)
	if len(words) == 0 {
		return nil, app.Invalid()
	}
	query := strings.Join(words, " ")
	c, pos, err := r.cursor(ctx, in.RecentInput, "search", "", query)
	if err != nil {
		return nil, err
	}
	items, err := r.Queries().SearchWiki(ctx, sqlc.SearchWikiParams{Locale: app.RequestLocale(ctx), AllowedScopes: []string{in.School + ":wiki"}, School: in.School, Section: in.Section, Campus: in.Campus,
		Query: query, Words: words, LastID: pos.ID, LastKind: "wiki", LastLabel: pos.Label, LastRank: pos.Rank, PageSize: int32(in.Limit + 1)})
	if err != nil {
		return nil, err
	}
	page := WikiSearchResults{Items: []WikiSearchHit{}}
	for i, v := range items {
		if i == in.Limit {
			last := items[i-1]
			page.Next, err = c.Encode(position{ID: last.ID, Label: last.Name, Rank: last.Relevance})
			break
		}
		page.Items = append(page.Items, WikiSearchHit{v.ID, v.Name, v.ShortCode, v.CategoryID, v.Category})
	}
	return reply(page, err)
}
func (*Extension) Search(ctx context.Context, q *sqlc.Queries, p sqlc.SearchCatalogParams) ([]sqlc.SearchCatalogRow, error) {
	if p.Department != "" || p.Kind != "all" && p.Kind != "wiki" {
		return nil, nil
	}
	rows, err := q.SearchWiki(ctx, sqlc.SearchWikiParams{Locale: app.RequestLocale(ctx), AllowedScopes: p.AllowedScopes, School: p.School, Campus: p.Campus, Query: p.Query, Words: p.Words,
		LastID: p.LastID, LastKind: p.LastKind, LastLabel: p.LastLabel, LastRank: p.LastRank, PageSize: p.PageSize})
	hits := make([]sqlc.SearchCatalogRow, len(rows))
	for i, v := range rows {
		hits[i] = sqlc.SearchCatalogRow(v)
	}
	return hits, err
}
