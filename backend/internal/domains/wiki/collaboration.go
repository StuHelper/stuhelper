package wiki

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/aymanbagabas/go-udiff"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
)

const trusted = "wiki.edit.trusted"
const myDraftPath = base + "/me/drafts/{id}"
const mySubmissionPath = base + "/me/submissions/{id}"
const adminBase = "/api/v1/admin/schools/{school}/wiki"

func (*Extension) ExtraPermissions() []string         { return []string{trusted} }
func (*Extension) RegisterPolicies(reg *app.Registry) { reg.Add(attachment.WikiEditMode) }

func (r routes) registerEditing(p app.RoutePolicy) {
	op := func(method, path, id string) app.Operation {
		return app.Operation{Method: method, Path: path, OperationID: id}
	}
	patrolRead := p
	patrolRead.EligibilityBypass = &app.EligibilityBypass{Module: "wiki", Permissions: []string{moderate}}
	app.Register(r.API, op("GET", pagePath+"/history", "listSchoolWikiHistory"), patrolRead, r.historyList)
	app.Register(r.API, op("GET", pagePath+"/revisions/{revision_id}", "getSchoolWikiRevision"), patrolRead, r.revision)
	app.Register(r.API, op("GET", pagePath+"/diff", "getSchoolWikiDiff"), patrolRead, r.diff)
	app.Register(r.API, op("GET", pagePath+"/edit-context", "getSchoolWikiEditContext"), p, r.editContext)
	app.Register(r.API, op("POST", base+"/pages", "createSchoolWikiPage"), p, r.createPage)
	app.Register(r.API, op("POST", pagePath+"/drafts", "createSchoolWikiDraft"), p, r.createDraft)
	app.Register(r.API, op("GET", base+"/me/workspace", "getMyWikiWorkspace"), p, r.workspace)
	app.Register(r.API, op("GET", myDraftPath, "getMyWikiDraft"), p, r.getDraft)
	app.Register(r.API, op("PUT", myDraftPath, "saveMyWikiDraft"), p, r.saveDraft)
	app.Register(r.API, imageOperation(myDraftPath+"/images/{asset_id}", "getMyWikiDraftImage"), p, r.draftImage)
	app.Register(r.API, op("POST", base+"/preview", "previewSchoolWikiMarkdown"), p, r.preview)
	app.Register(r.API, op("POST", pagePath+"/submissions", "submitSchoolWikiChange"), p, r.submit)
	app.Register(r.API, op("GET", mySubmissionPath, "getMyWikiSubmission"), p, r.getSubmission)
	app.Register(r.API, imageOperation(mySubmissionPath+"/images/{asset_id}", "getMyWikiSubmissionImage"), p, r.submissionImage)
	app.Register(r.API, op("POST", pagePath+"/reports", "createSchoolWikiReport"), p, r.report)
	app.Register(r.API, op("GET", base+"/me/reports", "listMyWikiReports"), p, r.reports)
	p.Consent = app.Exempt
	p.EligibilityAction = ""
	app.Register(r.API, op("DELETE", myDraftPath, "deleteMyWikiDraft"), p, r.deleteDraft)
	app.Register(r.API, op("POST", mySubmissionPath+"/withdraw", "withdrawMyWikiSubmission"), p, r.withdraw)
	app.Register(r.API, imageOperation(adminBase+"/tasks/{id}/images/{asset_id}", "previewAdminWikiTaskImage"), app.AdminPolicy("moderation.decide", app.ScopeResource), r.taskImage)
	// Object references need an explicit null variant in the generated clients.
	registry := r.Huma().OpenAPI().Components.Schemas
	for _, t := range []reflect.Type{reflect.TypeFor[WikiVersion](), reflect.TypeFor[WikiVersionText](), reflect.TypeFor[WikiVersionDetail]()} {
		schema := registry.Schema(t, false, "")
		schema.Properties["author"] = &huma.Schema{OneOf: []*huma.Schema{schema.Properties["author"], {Type: "null"}}}
		schema.PrecomputeMessages()
	}
}

type WikiAuthor struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
}
type WikiVersion struct {
	WikiRevision
	RollbackOf string      `json:"rollback_of,omitempty" format:"uuid"`
	Checked    bool        `json:"checked"`
	Author     *WikiAuthor `json:"author"`
}
type WikiHistory struct {
	Items []WikiVersion `json:"items" nullable:"false"`
	Next  string        `json:"next_cursor,omitempty"`
}
type WikiVersionText struct {
	WikiVersion
	Markdown string `json:"markdown"`
}
type WikiVersionDetail struct {
	WikiVersionText
	Nodes  []WikiNode         `json:"nodes" nullable:"false"`
	TOC    []WikiHeading      `json:"toc" nullable:"false"`
	Links  []WikiResolvedLink `json:"resolved_links" nullable:"false"`
	Images []WikiImage        `json:"images" nullable:"false"`
}
type WikiDiff struct {
	From    WikiVersionText `json:"from"`
	To      WikiVersionText `json:"to"`
	Added   *int32          `json:"added_lines" nullable:"true"`
	Removed *int32          `json:"removed_lines" nullable:"true"`
}
type diffInput struct {
	PagePath
	From string `query:"from" required:"true" format:"uuid"`
	To   string `query:"to" required:"true" format:"uuid"`
}
type revisionInput struct {
	PagePath
	Revision string `path:"revision_id" format:"uuid"`
}

func normalizeLF(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}
func lines(s string) int32 {
	n := int32(strings.Count(s, "\n"))
	if len(s) > 0 && !strings.HasSuffix(s, "\n") {
		n++
	}
	return n
}

// Bound work before entering the diff algorithm. A missing statistic is not a zero edit.
func lineStats(before, after string) (*int32, *int32) {
	before, after = normalizeLF(before), normalizeLF(after)
	if lines(before)+lines(after) > 10000 {
		return nil, nil
	}
	var added, removed int32
	for _, e := range udiff.Lines(before, after) {
		added += lines(e.New)
		removed += lines(before[e.Start:e.End])
	}
	return &added, &removed
}

func (r routes) historyList(ctx context.Context, in *backlinksInput) (*output[WikiHistory], error) {
	c, pos, err := r.cursor(ctx, RecentInput{Filters: Filters{SchoolPath: in.SchoolPath}, Paging: in.Paging}, "history", in.Code, "")
	if err != nil {
		return nil, err
	}
	rows, err := r.Queries().WikiPublishedRevisions(ctx, sqlc.WikiPublishedRevisionsParams{School: in.School, Code: in.Code, BeforeVersion: pos.Rank, PageSize: int32(in.Limit + 1)})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 && in.Cursor == "" {
		return nil, app.NotFound()
	}
	out := WikiHistory{Items: []WikiVersion{}}
	for i, row := range rows {
		if i == in.Limit {
			out.Next, err = c.Encode(position{Rank: int32(out.Items[i-1].Version)})
			break
		}
		var v WikiVersion
		if err = json.Unmarshal(row.Meta, &v); err != nil {
			return nil, err
		}
		out.Items = append(out.Items, v)
	}
	return reply(out, err)
}
func published(ctx context.Context, q *sqlc.Queries, path PagePath, id string) (WikiVersionText, error) {
	var v WikiVersionText
	if id == "" {
		return v, app.NotFound()
	}
	rows, err := q.WikiPublishedRevisions(ctx, sqlc.WikiPublishedRevisionsParams{School: path.School, Code: path.Code, Revision: id, WithBody: true, BeforeVersion: -1, PageSize: 1})
	if err != nil {
		return v, err
	}
	if len(rows) != 1 {
		return v, pgx.ErrNoRows
	}
	v.Markdown = normalizeLF(rows[0].Markdown)
	return v, json.Unmarshal(rows[0].Meta, &v.WikiVersion)
}
func (r routes) revision(ctx context.Context, in *revisionInput) (*output[WikiVersionDetail], error) {
	var out WikiVersionDetail
	err := r.snapshot(ctx, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		v, err := published(ctx, q, in.PagePath, in.Revision)
		if err != nil {
			return err
		}
		doc, err := render(v.Markdown)
		if err != nil {
			return err
		}
		out.WikiVersionText, out.Nodes, out.TOC = v, doc.Nodes, doc.TOC
		out.Links, err = resolveLinks(ctx, q, in.School, doc)
		if err != nil {
			return err
		}
		out.Images, err = revisionImages(ctx, q, sqlc.WikiImagesParams{School: in.School, Code: in.Code, Revision: v.ID})
		return err
	})
	return reply(out, err)
}
func (r routes) diff(ctx context.Context, in *diffInput) (*output[WikiDiff], error) {
	var out WikiDiff
	err := r.snapshot(ctx, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		var err error
		out.From, err = published(ctx, q, in.PagePath, in.From)
		if err != nil {
			return err
		}
		out.To, err = published(ctx, q, in.PagePath, in.To)
		return err
	})
	if err == nil {
		out.Added, out.Removed = lineStats(out.From.Markdown, out.To.Markdown)
	}
	return reply(out, err)
}

type WikiText struct {
	Title    string `json:"title,omitempty" maxLength:"200"`
	Slug     string `json:"slug,omitempty" maxLength:"96"`
	Markdown string `json:"markdown,omitempty" maxLength:"262144"`
	Summary  string `json:"summary,omitempty" maxLength:"300"`
}
type WikiDraft struct {
	Images       []WikiPreviewImage `json:"images,omitempty"`
	ID           string             `json:"id" format:"uuid"`
	PageID       string             `json:"page_id" format:"uuid"`
	ShortCode    string             `json:"short_code"`
	PageRevision int32              `json:"page_revision"`
	Base         *string            `json:"base_revision_id" nullable:"true" format:"uuid"`
	WikiText
	Revision int32     `json:"revision"`
	Expires  time.Time `json:"expires_at"`
	Updated  time.Time `json:"updated_at"`
}
type WikiSubmission struct {
	Images       []WikiPreviewImage `json:"images,omitempty"`
	ImageIDs     []string           `json:"image_ids,omitempty"`
	ID           string             `json:"id" format:"uuid"`
	PageID       string             `json:"page_id" format:"uuid"`
	PageRevision int32              `json:"page_revision"`
	ShortCode    string             `json:"short_code"`
	TaskID       string             `json:"task_id" format:"uuid"`
	Ticket       string             `json:"ticket_no"`
	State        string             `json:"state"`
	Action       string             `json:"decision_action"`
	Base         *string            `json:"base_revision_id" nullable:"true" format:"uuid"`
	Submitted    time.Time          `json:"submitted_at"`
	WikiText
}
type WikiRights struct {
	Mode   string `json:"edit_mode" enum:"read_only,review_required,trusted_publish"`
	Edit   bool   `json:"can_edit"`
	Direct bool   `json:"can_direct_publish"`
	Review bool   `json:"can_submit_review"`
}
type WikiEditContext struct {
	WikiRights
	PageID       string          `json:"page_id" format:"uuid"`
	PageRevision int32           `json:"page_revision"`
	Protection   string          `json:"protection"`
	Revision     *WikiVersion    `json:"revision,omitempty"`
	Markdown     string          `json:"markdown"`
	Draft        *WikiDraft      `json:"draft,omitempty"`
	Pending      *WikiSubmission `json:"pending,omitempty"`
}

type pageRow = sqlc.WikiAdminPageRow

func editMode(ctx context.Context, q *sqlc.Queries, school string) (string, error) {
	rows, err := q.Settings(ctx, school)
	if err != nil {
		return "", err
	}
	policies, err := app.ResolvePolicies(rows, school, []app.Definition{attachment.WikiEditMode})
	if err != nil {
		return "", err
	}
	mode, ok := app.PolicyValue(policies, attachment.WikiEditMode)
	if !ok {
		return "", errors.New("missing Wiki edit mode")
	}
	return mode, nil
}

func protectionAllows(level string, trustedEditor, moderator bool) bool {
	return level == "open" || moderator || level == "trusted" && trustedEditor
}

func rights(ctx context.Context, tx pgx.Tx, p pageRow) (WikiRights, error) {
	var out WikiRights
	s, err := app.SessionGrantsInTx(ctx, tx)
	if err != nil {
		return out, err
	}
	q := sqlc.New(tx)
	switch p.State {
	case "new":
		if !p.LocationActive || p.CreatorID != s.ID {
			return out, app.NotFound()
		}
	case "published":
		if _, err = q.WikiVisibleID(ctx, sqlc.WikiVisibleIDParams{School: p.School, Code: p.ShortCode}); err != nil {
			return out, err
		}
	default:
		return out, pgx.ErrNoRows
	}
	out.Mode, err = editMode(ctx, q, p.School)
	if err != nil {
		return out, err
	}
	allowed := s.Allows(trusted, scope(p))
	out.Edit = out.Mode != "read_only" && protectionAllows(p.Protection, allowed, s.Allows(moderate, scope(p)))
	out.Review = out.Edit
	out.Direct = out.Edit && allowed && out.Mode == "trusted_publish"
	return out, nil
}

func (r routes) editContext(ctx context.Context, in *PagePath) (*output[WikiEditContext], error) {
	var out WikiEditContext
	err := r.snapshot(ctx, func(tx pgx.Tx) error {
		uid := app.Current(ctx).ID
		q := sqlc.New(tx)
		p, err := q.WikiAdminPage(ctx, sqlc.WikiAdminPageParams{School: in.School, Code: in.Code})
		if err != nil {
			return err
		}
		out.WikiRights, err = rights(ctx, tx, p)
		if err != nil {
			return err
		}
		out.PageID, out.PageRevision, out.Protection = p.ID, p.Revision, p.Protection
		if p.ActiveRevisionID != "" {
			v, err := published(ctx, q, *in, p.ActiveRevisionID)
			if err != nil {
				return err
			}
			out.Revision, out.Markdown = &v.WikiVersion, v.Markdown
		}
		out.Draft, err = app.DecodeRow[*WikiDraft](q.WikiDraft(ctx, sqlc.WikiDraftParams{School: in.School, Page: p.ID, Uid: uid}))
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		out.Pending, err = app.DecodeRow[*WikiSubmission](q.WikiSubmission(ctx, sqlc.WikiSubmissionParams{School: in.School, Page: p.ID, Uid: uid}))
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if out.Review {
			counts, err := q.WikiPendingCounts(ctx, sqlc.WikiPendingCountsParams{School: p.SchoolID, Uid: uid, Page: p.ID})
			if err != nil {
				return err
			}
			out.Review = counts.Total < 20 && counts.OnPage == 0
		}
		return nil
	})
	return reply(out, err)
}
