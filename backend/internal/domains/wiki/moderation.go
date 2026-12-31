package wiki

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
)

func (*Extension) Module() string         { return "wiki" }
func (*Extension) ContentKinds() []string { return []string{"wiki_submit", "wiki_report"} }
func (*Extension) KindSpecs() []moderation.KindSpec {
	return []moderation.KindSpec{
		{Kind: "wiki_submit", Module: "wiki", Actions: []string{"approve", "reject"}, BatchActions: []string{"reject"}, QuickReject: "reject", ProposalMode: "replace"},
		{Kind: "wiki_report", Module: "wiki", Actions: []string{"reject", "hide"}, BatchActions: []string{}, ProposalMode: "none"},
	}
}
func (*Extension) LockTargets(ctx context.Context, tx pgx.Tx, ids []string) error {
	q := sqlc.New(tx)
	if err := q.WikiLockAuthors(ctx, sqlc.WikiLockAuthorsParams{Ids: ids, Actor: app.Current(ctx).ID}); err != nil {
		return err
	}
	if err := q.LockWikiTargets(ctx, ids); err != nil {
		return err
	}
	// A single approval may supersede other tasks on the same page.
	return q.LockWikiQueue(ctx, ids)
}
func taskPage(ctx context.Context, q *sqlc.Queries, t moderation.Task) (pageRow, error) {
	code, err := q.WikiPageCode(ctx, t.TargetID)
	if err != nil {
		return pageRow{}, err
	}
	p, err := q.WikiAdminPage(ctx, sqlc.WikiAdminPageParams{School: t.School, Code: code})
	if err == nil && scope(p) != app.TaskScope(t) {
		return p, app.Forbidden()
	}
	return p, err
}
func reportTarget(ctx context.Context, q *sqlc.Queries, t moderation.Task) (sqlc.WikiReportTargetRow, error) {
	var payload reportPayload
	if err := json.Unmarshal(t.Payload, &payload); err != nil || payload.Revision == "" {
		return sqlc.WikiReportTargetRow{}, changed("task_stale")
	}
	return q.WikiReportTarget(ctx, sqlc.WikiReportTargetParams{Page: t.TargetID, Revision: payload.Revision})
}
func (*Extension) LoadPreview(ctx context.Context, tx pgx.Tx, t moderation.Task) (moderation.Preview, error) {
	out := moderation.Preview{State: t.State}
	q := sqlc.New(tx)
	// Resolve only the original task's section, even if archived. Its scope
	// cannot authorize the current page or its new section after a move.
	if t.State != "waiting" {
		items, err := sectionLabels(ctx, q, t.School, []string{t.GroupID})
		if len(items) == 1 {
			out.Section = &items[0]
		}
		return out, err
	}
	p, err := taskPage(ctx, q, t)
	if err != nil {
		return out, err
	}
	out.Section = &moderation.ModerationSection{ID: p.SectionID, Slug: p.SectionSlug}
	if err := json.Unmarshal(p.SectionNames, &out.Section.Names); err != nil {
		return out, err
	}
	out.ShortCode, out.State = p.ShortCode, p.State
	if t.ContentKind == "wiki_report" {
		var report reportPayload
		if err := json.Unmarshal(t.Payload, &report); err != nil || report.Revision == "" {
			return out, changed("task_stale")
		}
		path := PagePath{SchoolPath{p.School}, p.ShortCode}
		target, err := published(ctx, q, path, report.Revision)
		if errors.Is(err, pgx.ErrNoRows) {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		current := target
		if target.ID != p.ActiveRevisionID {
			current, err = published(ctx, q, path, p.ActiveRevisionID)
			if err != nil {
				return out, err
			}
		}
		out.Title, out.Body = target.Title, target.Markdown
		out.Fields = []moderation.Field{
			{Key: "version_no", Value: strconv.Itoa(int(target.Version))},
			{Key: "current_version_no", Value: strconv.Itoa(int(current.Version))},
			{Key: "hide_scope", Value: "page"},
		}
		return out, nil
	}
	if !p.LocationActive || p.State != "new" && p.State != "published" {
		return out, nil
	}
	a, err := q.WikiSubmissionForTask(ctx, sqlc.WikiSubmissionForTaskParams{Page: p.ID, Task: t.ID})
	if err != nil {
		return out, err
	}
	if a.Base != "" {
		v, err := published(ctx, q, PagePath{SchoolPath{p.School}, p.ShortCode}, a.Base)
		if errors.Is(err, pgx.ErrNoRows) {
			return out, nil
		}
		if err != nil {
			return out, err
		}
		out.OriginalBody = v.Markdown
		out.Fields = append(out.Fields, moderation.Field{Key: "base_title", Value: v.Title}, moderation.Field{Key: "base_slug", Value: v.Slug})
	}
	out.Title, out.Body, out.ProposedBody = a.Title, a.Summary, a.Markdown
	out.Fields = append(out.Fields, moderation.Field{Key: "slug", Value: a.Slug})
	if added, removed := lineStats(out.OriginalBody, a.Markdown); added != nil {
		out.Fields = append(out.Fields, moderation.Field{Key: "added_lines", Value: strconv.Itoa(int(*added))}, moderation.Field{Key: "removed_lines", Value: strconv.Itoa(int(*removed))})
	}
	images, err := q.WikiPrivateImages(ctx, sqlc.WikiPrivateImagesParams{School: t.School, Task: t.ID})
	if err != nil {
		return out, err
	}
	for _, v := range images {
		out.Attachments = append(out.Attachments, moderation.Attachment{Width: v.Width, Height: v.Height, Filename: v.Filename, MIME: v.MimeType, Size: v.SizeBytes,
			URL: fmt.Sprintf("/api/v1/admin/schools/%s/wiki/tasks/%s/images/%s", t.School, t.ID, v.AssetID)})
	}
	return out, nil
}
func (e *Extension) ApplyDecision(ctx context.Context, tx pgx.Tx, t moderation.Task, d moderation.Decision) (int32, string, error) {
	q := sqlc.New(tx)
	p, err := taskPage(ctx, q, t)
	if err != nil {
		return 0, "", err
	}
	if t.ContentKind == "wiki_report" {
		if d.Action == "hide" {
			if p.State != "published" {
				return 0, "", changed("task_stale")
			}
			_, err = reportTarget(ctx, q, t)
			if errors.Is(err, pgx.ErrNoRows) {
				return 0, "", changed("task_stale")
			}
			if err != nil {
				return 0, "", err
			}
			if err = clearProjection(ctx, q, p.ID); err != nil {
				return 0, "", err
			}
			if err = q.WikiVisibility(ctx, sqlc.WikiVisibilityParams{Page: p.ID, State: "hidden", Hold: true}); err != nil {
				return 0, "", err
			}
			if err = e.notifyRevision(ctx, tx, p, "hide", p.ActiveRevisionID); err != nil {
				return 0, "", err
			}
			p.State, p.Revision = "hidden", p.Revision+1
		}
		owner, err := q.NotificationReporter(ctx, t.ID)
		if err != nil {
			return 0, "", err
		}
		return p.Revision, p.State, e.notice(ctx, tx, owner, p.ID, "report_resolved", t.ID)
	}
	a, err := q.WikiSubmissionForTask(ctx, sqlc.WikiSubmissionForTaskParams{Page: p.ID, Task: t.ID})
	if err != nil {
		return 0, "", err
	}
	if err = q.WikiClearTaskIndex(ctx, t.ID); err != nil {
		return 0, "", err
	}
	if d.Action == "reject" {
		return p.Revision, p.State, e.notice(ctx, tx, a.Author, p.ID, "submission_rejected", t.ID)
	}
	if d.Action != "approve" || !p.LocationActive || p.State != "new" && p.State != "published" {
		return 0, "", changed("task_stale")
	}
	if a.Author == app.Current(ctx).ID {
		return 0, "", app.RecusalRequired()
	}
	if p.ActiveRevisionID != a.Base {
		return 0, "", changed("base_changed")
	}
	// Patrol and sorting do not invalidate a proposal. Recheck the author's
	// current edit rights under the page lock if protection now requires them.
	if p.Protection != "open" {
		active, err := q.SessionUserActive(ctx, a.Author)
		if err != nil {
			return 0, "", err
		}
		grants, err := q.Grants(ctx, a.Author)
		if err != nil {
			return 0, "", err
		}
		if !active || !slices.ContainsFunc(grants, func(g sqlc.GrantsRow) bool {
			return protectionAllows(p.Protection, g.Permission == trusted, g.Permission == moderate) &&
				app.Covers(app.Scope{School: g.School, Campus: g.Campus, Module: g.Module, GroupID: g.GroupID}, scope(p))
		}) {
			return 0, "", changed("task_stale")
		}
	}
	doc, err := render(a.Markdown)
	if err != nil {
		return 0, "", err
	}
	_, err = e.publish(ctx, tx, publication{page: p, origin: "review", submission: a.ID, author: a.Author, text: WikiText{a.Title, a.Slug, a.Markdown, a.Summary}, doc: doc})
	if err != nil {
		return 0, "", err
	}
	return p.Revision + 1, "published", e.notice(ctx, tx, a.Author, p.ID, "submission_approved", t.ID)
}
