package wiki

import (
	"context"
	"errors"
	"slices"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
)

type previewInput struct {
	SchoolPath
	Body struct {
		Code     string `json:"short_code,omitempty" pattern:"^[1-9][0-9]{9}$"`
		Markdown string `json:"markdown" minLength:"1" maxLength:"262144"`
	}
}
type WikiPreview struct {
	Nodes  []WikiNode         `json:"nodes" nullable:"false"`
	TOC    []WikiHeading      `json:"toc" nullable:"false"`
	Links  []WikiResolvedLink `json:"resolved_links" nullable:"false"`
	Images []WikiPreviewImage `json:"images" nullable:"false"`
}
type WikiPreviewImage struct {
	Width    int32  `json:"width,omitempty"`
	Height   int32  `json:"height,omitempty"`
	AssetID  string `json:"asset_id" format:"uuid"`
	Filename string `json:"filename"`
	MIME     string `json:"mime_type"`
	Size     int64  `json:"size_bytes"`
}

func availableImages(ctx context.Context, q *sqlc.Queries, p pageRow, doc document) ([]sqlc.WikiAvailableImagesRow, error) {
	rows, err := q.WikiAvailableImages(ctx, sqlc.WikiAvailableImagesParams{Uid: app.Current(ctx).ID, School: p.School, Page: p.ID, Assets: doc.Assets})
	if err == nil && len(rows) != len(doc.Assets) {
		return nil, app.Invalid()
	}
	return rows, err
}

type editContent struct {
	markdown string
	draftID  string
}

// A hidden page normally looks absent. Report a stale image as invalid input
// only if the editor already holds that reference in a retained private copy.
func requireContentEdit(ctx context.Context, tx pgx.Tx, p pageRow, input editContent) (WikiRights, error) {
	mode, err := requireEdit(ctx, tx, p)
	if !errors.Is(err, pgx.ErrNoRows) || p.State != "hidden" && p.State != "removed" {
		return mode, err
	}
	arg := sqlc.WikiRetainedRevisionImageParams{Page: p.ID, Uid: app.Current(ctx).ID, Draft: input.draftID}
	if arg.Draft == "" {
		doc, parseErr := draftDocument(&WikiText{Markdown: input.markdown})
		if parseErr != nil || len(doc.Assets) == 0 {
			return mode, err
		}
		arg.Assets = doc.Assets
	}
	retained, lookupErr := sqlc.New(tx).WikiRetainedRevisionImage(ctx, arg)
	if lookupErr != nil {
		return mode, lookupErr
	}
	if retained {
		return mode, app.Invalid()
	}
	return mode, err
}

func activate(ctx context.Context, tx pgx.Tx, p pageRow, doc document) error {
	if len(doc.Assets) == 0 {
		return nil
	}
	q := sqlc.New(tx)
	rows, err := availableImages(ctx, q, p, doc)
	if err != nil {
		return err
	}
	var assets []string
	for _, row := range rows {
		if row.State == "staging" {
			assets = append(assets, row.AssetID)
		}
	}
	if len(assets) == 0 {
		return nil
	}
	n, err := q.WikiActivateImages(ctx, sqlc.WikiActivateImagesParams{Uid: app.Current(ctx).ID, School: p.SchoolID, Page: p.ID, Assets: assets})
	if err != nil {
		return err
	}
	if n != int64(len(assets)) {
		return app.Invalid()
	}
	_, err = requireEdit(ctx, tx, p)
	return err
}
func (r routes) preview(ctx context.Context, in *previewInput) (*output[WikiPreview], error) {
	var out WikiPreview
	err := r.snapshot(ctx, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		p := pageRow{School: in.School}
		if in.Body.Code != "" {
			row, err := q.WikiAdminPage(ctx, sqlc.WikiAdminPageParams{School: in.School, Code: in.Body.Code})
			if err != nil {
				return err
			}
			p = row
			if _, err = requireContentEdit(ctx, tx, p, editContent{markdown: in.Body.Markdown}); err != nil {
				return err
			}
		} else {
			if _, err := app.SessionGrantsInTx(ctx, tx); err != nil {
				return err
			}
			mode, err := editMode(ctx, q, in.School)
			if err != nil {
				return err
			}
			if mode == "read_only" {
				return app.Forbidden()
			}
		}
		if len(in.Body.Markdown) > maxMarkdown {
			return app.Invalid()
		}
		doc, err := render(normalizeLF(in.Body.Markdown))
		if err != nil {
			return app.Invalid()
		}
		out.Nodes, out.TOC = doc.Nodes, doc.TOC
		out.Links, err = resolveLinks(ctx, q, in.School, doc)
		if err != nil {
			return err
		}
		rows, err := availableImages(ctx, q, p, doc)
		if err != nil {
			return err
		}
		out.Images = []WikiPreviewImage{}
		for _, row := range rows {
			out.Images = append(out.Images, WikiPreviewImage{row.Width, row.Height, row.AssetID, row.Filename, row.MimeType, row.SizeBytes})
		}
		return nil
	})
	return reply(out, err)
}

type privateImageInput struct {
	WikiPrivatePath
	Asset string `path:"asset_id" format:"uuid"`
}

func (r routes) draftImage(ctx context.Context, in *privateImageInput) (*attachment.StreamResponse, error) {
	return r.privateImage(ctx, sqlc.WikiPrivateImagesParams{School: in.School, Draft: in.ID, Uid: app.Current(ctx).ID, Asset: in.Asset})
}
func (r routes) submissionImage(ctx context.Context, in *privateImageInput) (*attachment.StreamResponse, error) {
	return r.privateImage(ctx, sqlc.WikiPrivateImagesParams{School: in.School, Submission: in.ID, Uid: app.Current(ctx).ID, Asset: in.Asset})
}
func (r routes) taskImage(ctx context.Context, in *privateImageInput) (*attachment.StreamResponse, error) {
	return r.privateImage(ctx, sqlc.WikiPrivateImagesParams{School: in.School, Task: in.ID, Asset: in.Asset})
}
func (r routes) privateImage(ctx context.Context, arg sqlc.WikiPrivateImagesParams) (*attachment.StreamResponse, error) {
	var image sqlc.WikiImagesRow
	err := r.snapshot(ctx, func(tx pgx.Tx) error {
		if arg.Task != "" {
			actor, err := app.SessionGrantsInTx(ctx, tx)
			if err != nil {
				return err
			}
			// School and module are known before looking up the task. A grant
			// for a different school or module cannot authorize that lookup.
			if !slices.ContainsFunc(actor.Grants, func(g app.Grant) bool {
				return g.Permission == "moderation.decide" && (g.School == "*" || g.School == arg.School) && (g.Module == "*" || g.Module == "wiki")
			}) {
				return app.Forbidden()
			}
			t, err := moderation.Get(ctx, tx, arg.Task)
			if err != nil {
				return err
			}
			if t.Module != "wiki" || t.School != arg.School || !actor.Allows("moderation.decide", app.TaskScope(t)) {
				return app.Forbidden()
			}
			if t.ContentKind != "wiki_submit" || t.State != "waiting" {
				return app.NotFound()
			}
		}
		rows, err := sqlc.New(tx).WikiPrivateImages(ctx, arg)
		if err != nil {
			return err
		}
		if len(rows) != 1 {
			return app.NotFound()
		}
		image = sqlc.WikiImagesRow(rows[0])
		return nil
	})
	if err != nil {
		return nil, app.ResourceError(err)
	}
	return r.stream(ctx, image)
}
