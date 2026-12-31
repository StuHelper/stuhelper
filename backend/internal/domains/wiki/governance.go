package wiki

import (
	"bytes"
	"context"
	"crypto/sha256"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const manage = "wiki.manage"

func (r routes) registerGovernance() {
	mod := app.AdminPolicy(moderate, app.ScopeResource)
	structure := app.AdminPolicy(manage, app.ScopeResource)
	labels := app.AdminPolicy("moderation.decide", app.ScopeResource)
	labels.AlternativePermissions = []string{moderate, manage}
	app.Register(r.API, app.Operation{Method: "GET", Path: adminBase + "/moderation/sections", OperationID: "listWikiModerationSections"}, labels, r.moderationSections)
	app.Register(r.API, app.Operation{Method: "GET", Path: adminBase + "/patrol", OperationID: "listAdminWikiPatrol"}, app.AdminPolicy(moderate, app.ScopeScoped), r.patrol)
	app.Register(r.API, app.Operation{Method: "POST", Path: adminPath + "/checks", OperationID: "checkAdminWikiRevision"}, mod, r.check)
	app.Register(r.API, app.Operation{Method: "POST", Path: adminPath + "/rollbacks", OperationID: "rollbackAdminWikiPage"}, mod, r.rollback)
	app.Register(r.API, app.Operation{Method: "PUT", Path: adminPath + "/protection", OperationID: "updateAdminWikiPageProtection"}, mod, r.protection)
	app.Register(r.API, app.Operation{Method: "GET", Path: adminBase + "/sections", OperationID: "listAdminWikiSections"}, structure, r.adminSections)
	app.Register(r.API, app.Operation{Method: "POST", Path: adminBase + "/sections", OperationID: "createAdminWikiSection"}, structure, r.createSection)
	app.Register(r.API, app.Operation{Method: "PATCH", Path: adminBase + "/sections/{id}", OperationID: "updateAdminWikiSection"}, structure, r.updateSection)
	app.Register(r.API, app.Operation{Method: "GET", Path: adminPath + "/placement", OperationID: "getAdminWikiPlacement"}, structure, r.placement)
	app.Register(r.API, app.Operation{Method: "POST", Path: adminPath + "/move", OperationID: "moveAdminWikiPage"}, structure, r.move)
	app.Register(r.API, app.Operation{Method: "POST", Path: adminPath + "/remove", OperationID: "removeAdminWikiPage"}, structure, r.remove)
}

type patrolInput struct{ RecentInput }

func (in *patrolInput) Restrict(grants []app.Grant, permission string) bool {
	filter := app.ModerationScope{School: in.School, Campus: in.Campus, Module: "wiki"}
	if in.Section != "" {
		filter.GroupID = "wiki." + strings.ToLower(in.Section)
	}
	return filter.Restrict(grants, permission)
}

type WikiPendingPage struct {
	Own        bool      `json:"own_revision"`
	ID         string    `json:"id" format:"uuid"`
	Section    string    `json:"section_id" format:"uuid"`
	Campus     string    `json:"campus"`
	ShortCode  string    `json:"short_code"`
	Title      string    `json:"title"`
	RevisionID string    `json:"revision_id" format:"uuid"`
	Revision   int32     `json:"page_revision"`
	Published  time.Time `json:"published_at"`
}
type WikiPatrolSection struct {
	Section string `json:"section_id" format:"uuid"`
	Count   int    `json:"pending_count"`
	Wait    int64  `json:"oldest_wait_seconds"`
}
type WikiPatrol struct {
	Items    []WikiPendingPage   `json:"items" nullable:"false"`
	Sections []WikiPatrolSection `json:"sections" nullable:"false"`
	Next     string              `json:"next_cursor,omitempty"`
}

func (r routes) patrol(ctx context.Context, in *patrolInput) (*output[WikiPatrol], error) {
	c, pos, err := r.cursor(ctx, in.RecentInput, "patrol", "", "")
	if err != nil {
		return nil, err
	}
	out, err := app.DecodeRow[WikiPatrol](r.Queries().WikiPatrol(ctx, sqlc.WikiPatrolParams{School: in.School, Section: in.Section, Campus: in.Campus, Actor: app.Current(ctx).ID,
		LastID: pos.ID, LastTime: pgtype.Timestamptz{Time: pos.Time, Valid: pos.ID != ""}, PageSize: int32(in.Limit + 1)}))
	if err == nil && len(out.Items) > in.Limit {
		out.Items = out.Items[:in.Limit]
		last := out.Items[in.Limit-1]
		out.Next, err = c.Encode(position{Time: last.Published, ID: last.ID})
	}
	return reply(out, err)
}

type WikiAdminWrite struct {
	PagePath
	WikiKey
}
type WikiExpected struct {
	app.ReasonInput
	Expected int32 `json:"expected_page_revision" minimum:"1"`
}
type checkInput struct {
	WikiAdminWrite
	Body struct {
		WikiExpected
		Revision string `json:"revision_id" format:"uuid"`
	}
}
type rollbackInput struct {
	WikiAdminWrite
	Body struct {
		WikiExpected
		Target  string `json:"target_revision_id" format:"uuid"`
		Summary string `json:"summary" minLength:"1" maxLength:"300"`
	}
}
type protectionInput struct {
	WikiAdminWrite
	Body struct {
		WikiExpected
		Protection string `json:"protection" enum:"open,trusted,reviewers"`
	}
}
type moveInput struct {
	WikiAdminWrite
	Body struct {
		WikiExpected
		WikiLocation
		Sort int32 `json:"sort_order"`
	}
}
type removeInput struct {
	WikiAdminWrite
	Body WikiExpected
}
type WikiGovernanceResult struct {
	Revision    int32       `json:"revision"`
	RevisionID  string      `json:"revision_id,omitempty" format:"uuid"`
	CheckedFrom string      `json:"checked_from_revision_id,omitempty" format:"uuid"`
	Impact      *WikiImpact `json:"impact,omitempty"`
}
type pageMutation struct {
	WikiAdminWrite
	WikiExpected
	action, permission string
	request            any
	apply              func(pgx.Tx, pageRow, *WikiGovernanceResult) error
}

func (r routes) govern(ctx context.Context, m pageMutation) (*output[WikiGovernanceResult], error) {
	uid := app.Current(ctx).ID
	opts := r.replay(ctx, m.action, m.Key, m.request)
	var p pageRow
	var target app.Scope
	opts.Authorize = func(tx pgx.Tx) error {
		if m.permission == manage {
			school, err := lockSchool(ctx, tx, m.School)
			if err != nil {
				return err
			}
			if move, ok := m.request.(*moveInput); ok && move.Body.Parent != "" {
				if err = sqlc.New(tx).WikiLockPlacement(ctx, sqlc.WikiLockPlacementParams{School: school, Parent: move.Body.Parent, Code: m.Code}); err != nil {
					return err
				}
			}
		}
		var err error
		p, err = lockPage(ctx, tx, m.PagePath)
		if err != nil {
			return err
		}
		target = scope(p)
		if m.permission == manage {
			target = app.ModuleScope(p.School, "", "wiki")
		}
		if m.action == "rollback" || m.action == "remove" {
			if err = sqlc.New(tx).LockWikiQueue(ctx, []string{p.ID}); err != nil {
				return err
			}
		}
		_, err = app.AuthorizeInTx(ctx, tx, m.permission, target, m.Reason)
		return err
	}
	return reply(app.RunAuthorized(ctx, app.UserReplay(ctx, opts, app.UserActiveOnly), func(tx pgx.Tx) (WikiGovernanceResult, error) {
		out := WikiGovernanceResult{Revision: p.Revision + 1}
		if p.Revision != m.Expected {
			return out, changed("page_changed")
		}
		if p.State == "removed" {
			return out, app.Conflict()
		}
		if err := m.apply(tx, p, &out); err != nil {
			return out, err
		}
		var revision string
		switch m.action {
		case "check":
			revision = strings.ToLower(out.RevisionID)
		case "move", "remove":
			revision = p.ActiveRevisionID
		}
		if revision != "" {
			if err := r.notifyRevision(ctx, tx, p, m.action, revision); err != nil {
				return out, err
			}
		}
		after, err := sqlc.New(tx).WikiAdminPage(ctx, sqlc.WikiAdminPageParams{School: m.School, Code: m.Code})
		if err != nil {
			return out, err
		}
		return out, app.InsertAudit(ctx, tx, uid, app.AuditEvent{Action: "wiki." + m.action, Kind: "wiki_page", Target: p.ID, Scope: target, Reason: strings.TrimSpace(m.Reason),
			Before: map[string]any{"revision": p.Revision, "state": p.State, "protection": p.Protection, "section_id": p.SectionID, "campus": p.Campus, "parent_id": p.ParentID, "sort_order": p.SortOrder, "revision_id": p.ActiveRevisionID},
			After:  map[string]any{"result": out, "state": after.State, "protection": after.Protection, "section_id": after.SectionID, "campus": after.Campus, "parent_id": after.ParentID, "sort_order": after.SortOrder}})
	}))
}

func (r routes) check(ctx context.Context, in *checkInput) (*output[WikiGovernanceResult], error) {
	return r.govern(ctx, pageMutation{in.WikiAdminWrite, in.Body.WikiExpected, "check", moderate, in, func(tx pgx.Tx, p pageRow, out *WikiGovernanceResult) error {
		q := sqlc.New(tx)
		v, err := q.WikiRevisionContent(ctx, sqlc.WikiRevisionContentParams{Page: p.ID, Revision: in.Body.Revision})
		if err != nil {
			return err
		}
		if v.Author == app.Current(ctx).ID {
			return app.RecusalRequired()
		}
		if v.Suppressed {
			return app.Conflict()
		}
		out.RevisionID = in.Body.Revision
		arg := sqlc.WikiCheckParams{Page: p.ID, Revision: in.Body.Revision}
		n, err := q.WikiCheck(ctx, arg)
		if err != nil {
			return err
		}
		if n != 1 {
			return app.Conflict()
		}
		return q.WikiAfterCheck(ctx, sqlc.WikiAfterCheckParams{Page: arg.Page, Revision: arg.Revision})
	}})
}
func (r routes) rollback(ctx context.Context, in *rollbackInput) (*output[WikiGovernanceResult], error) {
	b := in.Body
	if !validField(b.Summary, 300) {
		return nil, app.Invalid()
	}
	return r.govern(ctx, pageMutation{in.WikiAdminWrite, b.WikiExpected, "rollback", moderate, in, func(tx pgx.Tx, p pageRow, out *WikiGovernanceResult) error {
		if p.State != "published" && p.State != "hidden" {
			return app.Conflict()
		}
		q := sqlc.New(tx)
		v, err := q.WikiRevisionContent(ctx, sqlc.WikiRevisionContentParams{Page: p.ID, Revision: b.Target})
		if err != nil {
			return err
		}
		if v.Suppressed {
			return app.Conflict()
		}
		doc, err := render(v.Markdown)
		if err != nil {
			return err
		}
		text := WikiText{v.Title, v.Slug, v.Markdown, b.Summary}
		hash := sha256.Sum256([]byte(text.Markdown))
		if v.Checked && bytes.Equal(v.ContentHash, hash[:]) {
			root, err := q.WikiRevisionContent(ctx, sqlc.WikiRevisionContentParams{Page: p.ID, Revision: v.Root})
			if err != nil {
				return err
			}
			if root.Checked && root.Independent && !root.Suppressed && bytes.Equal(root.ContentHash, hash[:]) &&
				root.Title == text.Title && root.Slug == text.Slug && root.Markdown == text.Markdown {
				out.CheckedFrom = v.Root
			}
		}
		out.RevisionID, err = r.publish(ctx, tx, publication{page: p, author: app.Current(ctx).ID, origin: "rollback", rollback: b.Target, root: out.CheckedFrom, text: text, doc: doc})
		return err
	}})
}
func (r routes) protection(ctx context.Context, in *protectionInput) (*output[WikiGovernanceResult], error) {
	return r.govern(ctx, pageMutation{in.WikiAdminWrite, in.Body.WikiExpected, "protection", moderate, in, func(tx pgx.Tx, p pageRow, _ *WikiGovernanceResult) error {
		return sqlc.New(tx).WikiSetProtection(ctx, sqlc.WikiSetProtectionParams{Page: p.ID, Protection: in.Body.Protection})
	}})
}
func (r routes) move(ctx context.Context, in *moveInput) (*output[WikiGovernanceResult], error) {
	b := in.Body
	return r.govern(ctx, pageMutation{in.WikiAdminWrite, b.WikiExpected, "move", manage, in, func(tx pgx.Tx, p pageRow, _ *WikiGovernanceResult) error {
		q := sqlc.New(tx)
		active, err := q.WikiActiveSection(ctx, sqlc.WikiActiveSectionParams{School: p.School, Section: p.SectionID})
		if err != nil {
			return err
		}
		if !active {
			return app.Invalid()
		}
		if err = validateLocation(ctx, q, sqlc.WikiCanMoveParams{School: p.SchoolID, Section: b.Section, Campus: b.Campus, Parent: b.Parent, Page: p.ID}); err != nil {
			return err
		}
		if !strings.EqualFold(p.SectionID, b.Section) || !strings.EqualFold(p.CampusID, b.Campus) {
			busy, err := q.WikiPageWaiting(ctx, p.ID)
			if err != nil {
				return err
			}
			if busy {
				return app.Conflict()
			}
		}
		return q.WikiMove(ctx, sqlc.WikiMoveParams{Section: b.Section, Campus: b.Campus, Parent: b.Parent, SortOrder: b.Sort, Page: p.ID})
	}})
}
func (r routes) remove(ctx context.Context, in *removeInput) (*output[WikiGovernanceResult], error) {
	return r.govern(ctx, pageMutation{in.WikiAdminWrite, in.Body, "remove", manage, in, func(tx pgx.Tx, p pageRow, out *WikiGovernanceResult) error {
		q := sqlc.New(tx)
		counts, err := q.WikiDescendants(ctx, p.ID)
		if err != nil {
			return err
		}
		impact := WikiImpact(counts)
		out.Impact = &impact
		if err = clearProjection(ctx, q, p.ID); err != nil {
			return err
		}
		if err = q.WikiRemove(ctx, p.ID); err != nil {
			return err
		}
		return moderation.UpdateTasks(tx, func() error { return q.WikiClosePageTasks(ctx, p.ID) })
	}})
}
