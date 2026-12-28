package wiki

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const moderate = "wiki.moderate"
const adminPath = "/api/v1/admin/schools/{school}/wiki/pages/{short_code}"

type WikiHistoryEntry struct {
	ID          string     `json:"id" format:"uuid"`
	Version     int        `json:"version_no"`
	Title       string     `json:"title"`
	Origin      string     `json:"origin"`
	PublishedAt time.Time  `json:"published_at"`
	Suppressed  bool       `json:"suppressed"`
	CheckedAt   *time.Time `json:"checked_at,omitempty"`
	CheckedFrom string     `json:"checked_from_revision_id,omitempty" format:"uuid"`
}
type WikiImpact struct {
	Direct      int32 `json:"visible_direct_children"`
	Descendants int32 `json:"visible_descendants"`
}
type WikiVisibility struct {
	WikiImpact
	State    string `json:"state"`
	Revision int32  `json:"revision"`
	AIHold   bool   `json:"ai_hold"`
}
type AdminWikiPage struct {
	WikiVisibility
	ID               string             `json:"id" format:"uuid"`
	ShortCode        string             `json:"short_code"`
	School           string             `json:"school"`
	SectionID        string             `json:"section_id" format:"uuid"`
	Campus           string             `json:"campus"`
	Protection       string             `json:"protection"`
	ActiveRevisionID string             `json:"active_revision_id,omitempty" format:"uuid"`
	Revisions        []WikiHistoryEntry `json:"revisions" nullable:"false"`
}
type visibilityInput struct {
	PagePath
	Key  string `header:"Idempotency-Key" required:"true"`
	Body struct {
		app.ReasonInput
		Action   string `json:"action" enum:"hide,restore,suppress"`
		Expected int32  `json:"expected_page_revision" minimum:"1"`
		Revision string `json:"revision_id,omitempty" format:"uuid"`
	}
}
type historyInput struct {
	PagePath
	Key  string `header:"Idempotency-Key" required:"true"`
	Body struct {
		app.ReasonInput
		Revision string `json:"revision_id" format:"uuid"`
	}
}
type WikiRestrictedHistory struct {
	Revision   WikiRevision `json:"revision"`
	Markdown   string       `json:"markdown"`
	Suppressed bool         `json:"suppressed"`
}

func (r routes) registerAdmin() {
	policy := app.AdminPolicy(moderate, app.ScopeResource)
	app.Register(r.API, app.Operation{Method: "GET", Path: adminPath, OperationID: "getAdminWikiPage"}, policy, r.adminPage)
	app.Register(r.API, app.Operation{Method: "POST", Path: adminPath + "/visibility", OperationID: "updateAdminWikiPageVisibility"}, policy, r.visibility)
	app.Register(r.API, app.Operation{Method: "POST", Path: adminPath + "/history-access", OperationID: "readAdminWikiRestrictedHistory"}, policy, r.history)
}

func scope(p pageRow) app.Scope {
	return app.Scope{School: p.School, Campus: app.Dimension(p.Campus), Module: "wiki", GroupID: "wiki." + p.SectionID}
}
func (r routes) adminPage(ctx context.Context, in *PagePath) (*output[AdminWikiPage], error) {
	var page AdminWikiPage
	err := r.snapshot(ctx, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		p, err := q.WikiAdminPage(ctx, sqlc.WikiAdminPageParams{School: in.School, Code: in.Code})
		if err != nil {
			return err
		}
		s, err := app.SessionGrantsInTx(ctx, tx)
		if err != nil {
			return err
		}
		if !s.Allows(moderate, scope(p)) {
			return app.Forbidden()
		}
		counts, err := q.WikiDescendants(ctx, p.ID)
		if err != nil {
			return err
		}
		page = AdminWikiPage{ID: p.ID, ShortCode: p.ShortCode, SectionID: p.SectionID, Campus: p.Campus, School: p.School,
			Protection: p.Protection, ActiveRevisionID: p.ActiveRevisionID, WikiVisibility: WikiVisibility{WikiImpact(counts), p.State, p.Revision, p.AiHold}}
		page.Revisions, err = app.DecodeRows[WikiHistoryEntry](q.WikiHistory(ctx, p.ID))
		return err
	})
	return reply(page, err)
}

func lockAuthorized(ctx context.Context, tx pgx.Tx, path PagePath, reason string) (pageRow, error) {
	if err := app.LockUserInTx(ctx, tx, app.Current(ctx).ID, app.UserActiveOnly); err != nil {
		return pageRow{}, err
	}
	p, err := lockPage(ctx, tx, path)
	if err == nil {
		_, err = app.AuthorizeInTx(ctx, tx, moderate, scope(p), reason)
	}
	return p, err
}

func (r routes) history(ctx context.Context, in *historyInput) (*output[WikiRestrictedHistory], error) {
	var result WikiRestrictedHistory
	// Keep restricted Markdown out of the replay table. Each successful access,
	// including a retry, must recheck the scope and append its own audit event.
	opts := app.ReplayOptions{Pool: r.Pool(), Scope: "wiki.history.read:" + app.Current(ctx).ID, Key: in.Key, Request: in}
	opts.Authorize = func(tx pgx.Tx) error {
		p, err := lockAuthorized(ctx, tx, in.PagePath, in.Body.Reason)
		if err != nil {
			return err
		}
		v, err := sqlc.New(tx).WikiRestrictedRevision(ctx, sqlc.WikiRestrictedRevisionParams{Page: p.ID, Revision: in.Body.Revision})
		if err != nil {
			return err
		}
		if err = json.Unmarshal(v.Metadata, &result.Revision); err != nil {
			return err
		}
		result.Markdown, result.Suppressed = v.Markdown, v.Suppressed
		return app.InsertAudit(ctx, tx, app.Current(ctx).ID, app.AuditEvent{Action: "wiki.history.read", Kind: "wiki_page", Target: p.ID,
			Scope: scope(p), Reason: strings.TrimSpace(in.Body.Reason), After: map[string]any{"revision_id": in.Body.Revision, "suppressed": v.Suppressed}})
	}
	_, err := app.RunAuthorized(ctx, opts, func(pgx.Tx) (string, error) { return result.Revision.ID, nil })
	return reply(result, err)
}

func (r routes) visibility(ctx context.Context, in *visibilityInput) (*output[WikiVisibility], error) {
	var p pageRow
	uid := app.Current(ctx).ID
	b := in.Body
	if (b.Action == "suppress") != (b.Revision != "") {
		return nil, app.Invalid()
	}
	opts := app.ReplayOptions{Pool: r.Pool(), Scope: "wiki.visibility:" + uid, Key: in.Key, Request: in, Authorize: func(tx pgx.Tx) error {
		var err error
		p, err = lockAuthorized(ctx, tx, in.PagePath, b.Reason)
		return err
	}}
	return reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (WikiVisibility, error) {
		var result WikiVisibility
		if p.Revision != b.Expected {
			return result, changed("page_changed")
		}
		q := sqlc.New(tx)
		counts, err := q.WikiDescendants(ctx, p.ID)
		if err != nil {
			return result, err
		}
		result = WikiVisibility{WikiImpact(counts), p.State, p.Revision + 1, p.AiHold}
		revision := p.ActiveRevisionID
		var affected []string
		switch b.Action {
		case "hide":
			if p.State != "published" {
				return result, app.Conflict()
			}
			result.State, result.AIHold = "hidden", true
		case "restore":
			if p.State != "hidden" {
				return result, app.Conflict()
			}
			rev, err := q.WikiRestrictedRevision(ctx, sqlc.WikiRestrictedRevisionParams{Page: p.ID, Revision: revision})
			if err != nil {
				return result, err
			}
			if rev.Suppressed {
				return result, app.Conflict()
			}
			doc, err := render(rev.Markdown)
			if err != nil {
				return result, err
			}
			if err = indexPage(ctx, q, sqlc.IndexWikiPageParams{Page: p.ID, Revision: revision, Code: p.ShortCode, Title: rev.Title}, doc); err != nil {
				return result, err
			}
			result.State = "published"
		case "suppress":
			revision = strings.ToLower(b.Revision)
			arg := sqlc.SuppressWikiRevisionParams{Page: p.ID, Revision: revision}
			n, err := q.SuppressWikiRevision(ctx, arg)
			if err != nil {
				return result, err
			}
			if n != 1 {
				return result, app.Conflict()
			}
			if affected, err = q.RevokeWikiChecks(ctx, sqlc.RevokeWikiChecksParams(arg)); err != nil {
				return result, err
			}
			if !slices.Contains(affected, revision) {
				affected = append(affected, revision)
			}
			result.AIHold = true
			if p.State == "published" && revision == p.ActiveRevisionID {
				result.State = "hidden"
			}
		default:
			return result, app.Invalid()
		}
		if result.State == "hidden" && p.State == "published" {
			if err = clearProjection(ctx, q, p.ID); err != nil {
				return result, err
			}
		}
		if err = q.WikiVisibility(ctx, sqlc.WikiVisibilityParams{Page: p.ID, State: result.State, Hold: result.AIHold}); err != nil {
			return result, err
		}
		if err = r.notifyRevision(ctx, tx, p, b.Action, revision, affected...); err != nil {
			return result, err
		}
		return result, app.InsertAudit(ctx, tx, uid, app.AuditEvent{Action: "wiki." + b.Action, Kind: "wiki_page", Target: p.ID, Scope: scope(p),
			Reason: strings.TrimSpace(b.Reason), Before: map[string]any{"state": p.State, "revision": p.Revision, "ai_hold": p.AiHold},
			After: struct {
				WikiVisibility
				RevisionID string `json:"revision_id"`
			}{result, revision}})
	}))
}

// Publication, restore and import derive the two projections from the same parse.
func indexPage(ctx context.Context, q *sqlc.Queries, p sqlc.IndexWikiPageParams, d document) error {
	p.Body, p.ParserVersion = d.Text, parserVersion
	if err := q.IndexWikiPage(ctx, p); err != nil {
		return err
	}
	if len(d.Links) == 0 {
		return nil
	}
	arg := sqlc.IndexWikiLinksParams{Page: p.Page}
	for _, l := range d.Links {
		arg.Codes = append(arg.Codes, l.Code)
		arg.Fragments = append(arg.Fragments, l.Fragment)
	}
	count, err := q.IndexWikiLinks(ctx, arg)
	var lock *pgconn.PgError
	if errors.As(err, &lock) && lock.Code == "55P03" {
		return app.Conflict()
	}
	if err == nil && count != int64(len(d.Links)) {
		return errors.New("unresolved or cross-school wiki link")
	}
	return err
}
