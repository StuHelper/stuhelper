package wiki

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/number"
	"github.com/jackc/pgx/v5"
)

type WikiPrivatePath struct {
	SchoolPath
	app.ResourceID
}
type WikiKey struct {
	Key string `header:"Idempotency-Key" required:"true"`
}
type WikiLocation struct {
	Section string `json:"section_id" format:"uuid"`
	Campus  string `json:"campus_id,omitempty" format:"uuid"`
	Parent  string `json:"parent_id,omitempty" format:"uuid"`
}
type createPageInput struct {
	SchoolPath
	WikiKey
	Body struct {
		WikiLocation
		WikiText
	}
}
type createDraftInput struct {
	PagePath
	WikiKey
}
type deleteDraftInput struct {
	WikiPrivatePath
	Body struct {
		Expected int32 `json:"expected_draft_revision" minimum:"1"`
	}
}
type saveDraftInput struct {
	WikiPrivatePath
	Body struct {
		WikiText
		Expected int32  `json:"expected_draft_revision" minimum:"1"`
		Rebase   string `json:"rebase_revision_id,omitempty" format:"uuid"`
	}
}
type WikiNewPage struct {
	ID        string `json:"id" format:"uuid"`
	ShortCode string `json:"short_code"`
	Revision  int32  `json:"revision"`
}
type WikiCreated struct {
	Page  WikiNewPage `json:"page"`
	Draft WikiDraft   `json:"draft"`
}

func changed(code string) *app.Problem {
	return app.NewError(409, "wiki_"+code, "The Wiki resource changed. Reload before retrying.")
}
func (r routes) replay(ctx context.Context, action, key string, in any) app.ReplayOptions {
	return app.ReplayOptions{Pool: r.Pool(), Scope: "wiki." + action + ":" + app.Current(ctx).ID, Key: key, Request: in}
}
func lockPage(ctx context.Context, tx pgx.Tx, path PagePath) (pageRow, error) {
	q := sqlc.New(tx)
	if _, err := q.LockWikiPage(ctx, sqlc.LockWikiPageParams{School: path.School, Code: path.Code}); err != nil {
		return pageRow{}, err
	}
	// Re-read joined scope dimensions from a fresh snapshot after a concurrent move.
	return q.WikiAdminPage(ctx, sqlc.WikiAdminPageParams{School: path.School, Code: path.Code})
}
func requireEdit(ctx context.Context, tx pgx.Tx, p pageRow) (WikiRights, error) {
	mode, err := rights(ctx, tx, p)
	if err == nil && !mode.Edit {
		return mode, app.Forbidden()
	}
	return mode, err
}
func lockSchool(ctx context.Context, tx pgx.Tx, school string) (string, error) {
	sc, err := app.DecodeRow[struct{ ID, Status string }](sqlc.New(tx).LockSchool(ctx, school))
	if err == nil && sc.Status != "active" {
		return "", app.NotFound()
	}
	return sc.ID, err
}
func validateLocation(ctx context.Context, q *sqlc.Queries, p sqlc.WikiCanMoveParams) error {
	ok, err := q.WikiCanMove(ctx, p)
	if err == nil && !ok {
		return app.Invalid()
	}
	return err
}
func myDraft(ctx context.Context, q *sqlc.Queries, in WikiPrivatePath) (WikiDraft, error) {
	return app.DecodeRow[WikiDraft](q.WikiDraft(ctx, sqlc.WikiDraftParams{School: in.School, ID: in.ID, Uid: app.Current(ctx).ID}))
}
func (r routes) getDraft(ctx context.Context, in *WikiPrivatePath) (*output[WikiDraft], error) {
	return reply(myDraft(ctx, r.Queries(), *in))
}
func (r routes) createPage(ctx context.Context, in *createPageInput) (*output[WikiCreated], error) {
	var out WikiCreated
	uid := app.Current(ctx).ID
	opts := r.replay(ctx, "create", in.Key, in)
	var school string
	opts.Authorize = func(tx pgx.Tx) error {
		var err error
		school, err = lockSchool(ctx, tx, in.School)
		return err
	}
	opts.AuthorizeReplay = func(tx pgx.Tx, raw []byte) error {
		var id string
		if err := json.Unmarshal(raw, &id); err != nil {
			return err
		}
		d, err := myDraft(ctx, sqlc.New(tx), WikiPrivatePath{in.SchoolPath, app.ResourceID{ID: id}})
		if err != nil {
			return err
		}
		p, err := lockPage(ctx, tx, PagePath{in.SchoolPath, d.ShortCode})
		if err != nil {
			return err
		}
		if _, err = requireEdit(ctx, tx, p); err != nil {
			return err
		}
		out = WikiCreated{WikiNewPage{p.ID, p.ShortCode, p.Revision}, d}
		return nil
	}
	_, err := app.RunAuthorized(ctx, app.UserReplay(ctx, opts, app.UserActiveOnly), func(tx pgx.Tx) (string, error) {
		b := in.Body
		q := sqlc.New(tx)
		if b.Parent != "" {
			if err := q.WikiLockPlacement(ctx, sqlc.WikiLockPlacementParams{School: school, Parent: b.Parent}); err != nil {
				return "", err
			}
		}
		if err := validateLocation(ctx, q, sqlc.WikiCanMoveParams{School: school, Section: b.Section, Campus: b.Campus, Parent: b.Parent, Page: ""}); err != nil {
			return "", err
		}
		var code string
		_, err := number.Insert(ctx, tx, "wiki_pages_short_code_key", number.ShortCode, func(sp pgx.Tx, c string) (string, error) {
			code = c
			return sqlc.New(sp).WikiCreatePage(ctx, sqlc.WikiCreatePageParams{School: school, Section: b.Section, Campus: b.Campus, Parent: b.Parent, Uid: uid, Code: c})
		})
		if err != nil {
			return "", err
		}
		p, err := lockPage(ctx, tx, PagePath{in.SchoolPath, code})
		if err != nil {
			return "", err
		}
		if _, err = requireEdit(ctx, tx, p); err != nil {
			return "", err
		}
		out.Page = WikiNewPage{p.ID, p.ShortCode, p.Revision}
		out.Draft, err = r.insertDraft(ctx, tx, p, b.WikiText)
		return out.Draft.ID, err
	})
	return reply(out, err)
}
func (r routes) createDraft(ctx context.Context, in *createDraftInput) (*output[WikiDraft], error) {
	var p pageRow
	var out WikiDraft
	opts := r.replay(ctx, "draft", in.Key, in)
	opts.Authorize = func(tx pgx.Tx) error {
		var err error
		p, err = lockPage(ctx, tx, in.PagePath)
		if err != nil {
			return err
		}
		_, err = requireEdit(ctx, tx, p)
		return err
	}
	opts.AuthorizeReplay = func(tx pgx.Tx, raw []byte) error {
		var id string
		if err := json.Unmarshal(raw, &id); err != nil {
			return err
		}
		var err error
		out, err = myDraft(ctx, sqlc.New(tx), WikiPrivatePath{in.SchoolPath, app.ResourceID{ID: id}})
		return err
	}
	_, err := app.RunAuthorized(ctx, app.UserReplay(ctx, opts, app.UserActiveOnly), func(tx pgx.Tx) (string, error) {
		q := sqlc.New(tx)
		uid := app.Current(ctx).ID
		d, err := app.DecodeRow[WikiDraft](q.WikiDraft(ctx, sqlc.WikiDraftParams{School: p.School, Page: p.ID, Uid: uid}))
		if err == nil {
			out = d
			return d.ID, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
		n, err := q.WikiPruneDraft(ctx, sqlc.WikiPruneDraftParams{Page: p.ID, Uid: uid})
		if err != nil {
			return "", err
		}
		if n > 0 {
			if err = r.enqueueCleanup(ctx, tx, []string{p.ID}); err != nil {
				return "", err
			}
		}
		var body WikiText
		if p.ActiveRevisionID != "" {
			v, err := published(ctx, q, in.PagePath, p.ActiveRevisionID)
			if err != nil {
				return "", err
			}
			body = WikiText{Title: v.Title, Slug: v.Slug, Markdown: v.Markdown}
		}
		out, err = r.insertDraft(ctx, tx, p, body)
		return out.ID, err
	})
	return reply(out, err)
}

func draftDocument(body *WikiText) (document, error) {
	if strings.ContainsRune(body.Title+body.Slug+body.Summary, 0) || len(body.Markdown) > maxMarkdown {
		return document{}, app.Invalid()
	}
	body.Markdown = normalizeLF(body.Markdown)
	if body.Markdown == "" {
		return document{}, nil
	}
	doc, err := render(body.Markdown)
	if err != nil {
		return document{}, app.Invalid()
	}
	return doc, nil
}
func (r routes) insertDraft(ctx context.Context, tx pgx.Tx, p pageRow, b WikiText) (WikiDraft, error) {
	var d WikiDraft
	q := sqlc.New(tx)
	uid := app.Current(ctx).ID
	n, err := q.WikiDraftCount(ctx, uid)
	if err != nil {
		return d, err
	}
	if n >= 50 {
		return d, app.Conflict()
	}
	doc, err := draftDocument(&b)
	if err != nil {
		return d, err
	}
	if err = activate(ctx, tx, p, doc); err != nil {
		return d, err
	}
	id, err := q.WikiInsertDraft(ctx, sqlc.WikiInsertDraftParams{Uid: uid, Page: p.ID, Base: p.ActiveRevisionID, Title: b.Title, Slug: b.Slug, Markdown: b.Markdown, Summary: b.Summary})
	if err != nil {
		return d, err
	}
	if err = q.WikiAttachDraftImages(ctx, sqlc.WikiAttachDraftImagesParams{Page: p.ID, ID: id, Assets: doc.Assets}); err != nil {
		return d, err
	}
	return myDraft(ctx, q, WikiPrivatePath{SchoolPath{p.School}, app.ResourceID{ID: id}})
}

func (r routes) saveDraft(ctx context.Context, in *saveDraftInput) (*output[WikiDraft], error) {
	var out WikiDraft
	err := pgx.BeginFunc(ctx, r.Pool(), func(tx pgx.Tx) error {
		uid := app.Current(ctx).ID
		if err := app.LockUserInTx(ctx, tx, uid, app.UserActiveOnly); err != nil {
			return err
		}
		q := sqlc.New(tx)
		d, err := myDraft(ctx, q, in.WikiPrivatePath)
		if err != nil {
			return err
		}
		p, err := lockPage(ctx, tx, PagePath{in.SchoolPath, d.ShortCode})
		if err != nil {
			return err
		}
		if _, err = requireContentEdit(ctx, tx, p, editContent{markdown: in.Body.Markdown}); err != nil {
			return err
		}
		b := in.Body
		if d.Revision != b.Expected {
			return changed("draft_changed")
		}
		doc, err := draftDocument(&b.WikiText)
		if err != nil {
			return err
		}
		if b.Rebase != "" && !strings.EqualFold(b.Rebase, p.ActiveRevisionID) {
			return changed("base_changed")
		}
		if err = activate(ctx, tx, p, doc); err != nil {
			return err
		}
		n, err := q.WikiSaveDraft(ctx, sqlc.WikiSaveDraftParams{Rebase: b.Rebase, Uid: uid, ID: d.ID, Expected: b.Expected, Title: b.Title, Slug: b.Slug, Markdown: b.Markdown, Summary: b.Summary})
		if err != nil {
			return err
		}
		if n != 1 {
			return changed("draft_changed")
		}
		removed, err := q.WikiDetachDraftImages(ctx, sqlc.WikiDetachDraftImagesParams{ID: d.ID, Assets: doc.Assets})
		if err != nil {
			return err
		}
		if err = q.WikiAttachDraftImages(ctx, sqlc.WikiAttachDraftImagesParams{Page: p.ID, ID: d.ID, Assets: doc.Assets}); err != nil {
			return err
		}
		if removed > 0 {
			if err = r.enqueueCleanup(ctx, tx, []string{p.ID}); err != nil {
				return err
			}
		}
		out, err = myDraft(ctx, q, in.WikiPrivatePath)
		return err
	})
	return reply(out, err)
}
func (r routes) deleteDraft(ctx context.Context, in *deleteDraftInput) (*struct{}, error) {
	err := pgx.BeginFunc(ctx, r.Pool(), func(tx pgx.Tx) error {
		uid := app.Current(ctx).ID
		if err := app.LockUserInTx(ctx, tx, uid, app.UserAllowClosing); err != nil {
			return err
		}
		q := sqlc.New(tx)
		d, err := myDraft(ctx, q, in.WikiPrivatePath)
		if err != nil {
			return err
		}
		p, err := lockPage(ctx, tx, PagePath{in.SchoolPath, d.ShortCode})
		if err != nil {
			return err
		}
		n, err := q.WikiDeleteDraft(ctx, sqlc.WikiDeleteDraftParams{ID: d.ID, Uid: uid, Expected: in.Body.Expected})
		if err != nil {
			return err
		}
		if n != 1 {
			return changed("draft_changed")
		}
		if err = q.WikiDiscardShells(ctx, []string{p.ID}); err != nil {
			return err
		}
		return r.enqueueCleanup(ctx, tx, []string{p.ID})
	})
	return &struct{}{}, app.ResourceError(err)
}
