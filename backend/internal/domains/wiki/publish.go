package wiki

import (
	"context"
	"crypto/sha256"
	"errors"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type publication struct {
	page       pageRow
	author     string
	origin     string
	submission string
	rollback   string
	root       string
	text       WikiText
	doc        document
}

func clearProjection(ctx context.Context, q *sqlc.Queries, id string) error {
	if err := q.DeleteWikiSearch(ctx, id); err != nil {
		return err
	}
	return q.DeleteWikiLinks(ctx, id)
}
func (e *Extension) notice(ctx context.Context, tx pgx.Tx, owner, page, key, event string) error {
	return e.api.NotifyTx(ctx, tx, app.NotificationEvent{OwnerID: owner, SourceModule: "wiki", TargetKind: "wiki_page",
		TargetID: page, TitleKey: "wiki." + key, DedupKey: "wiki:" + key + ":" + event + ":" + owner})
}

// The caller holds the page and has validated the base and the source of every image.
// Approvals and rollbacks copy references only. No blob or asset row is locked here.
func (e *Extension) publish(ctx context.Context, tx pgx.Tx, v publication) (string, error) {
	p, b := v.page, v.text
	q := sqlc.New(tx)
	var before sqlc.WikiRevisionContentRow
	if p.ActiveRevisionID != "" {
		var err error
		before, err = q.WikiRevisionContent(ctx, sqlc.WikiRevisionContentParams{Page: p.ID, Revision: p.ActiveRevisionID})
		if err != nil {
			return "", err
		}
	}
	hash := sha256.Sum256([]byte(b.Markdown))
	arg := sqlc.WikiAddRevisionParams{Page: p.ID, Base: p.ActiveRevisionID, Origin: v.origin, Rollback: v.rollback,
		Title: b.Title, Slug: b.Slug, Markdown: b.Markdown, Summary: b.Summary, Hash: hash[:]}
	if a, d := lineStats(before.Markdown, b.Markdown); a != nil {
		arg.Added = pgtype.Int4{Int32: *a, Valid: true}
		arg.Removed = pgtype.Int4{Int32: *d, Valid: true}
	}
	id, err := q.WikiAddRevision(ctx, arg)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", changed("base_changed")
	}
	if err != nil {
		return "", err
	}
	checked := v.origin == "review" || v.root != ""
	if err = q.WikiAddControl(ctx, sqlc.WikiAddControlParams{Page: p.ID, Revision: id, Checked: checked, Root: v.root}); err != nil {
		return "", err
	}
	if err = q.WikiAddCredit(ctx, sqlc.WikiAddCreditParams{Revision: id, Author: v.author}); err != nil {
		return "", err
	}
	n, err := q.WikiBindRevisionImages(ctx, sqlc.WikiBindRevisionImagesParams{Page: p.ID, Revision: id, Submission: v.submission, Rollback: v.rollback, Assets: v.doc.Assets})
	if err != nil {
		return "", err
	}
	if n != int64(len(v.doc.Assets)) {
		return "", changed("task_stale")
	}
	if v.submission != "" {
		if _, err = q.WikiDetachSubmissionImages(ctx, v.submission); err != nil {
			return "", err
		}
	}
	n, err = q.WikiPublish(ctx, sqlc.WikiPublishParams{Page: p.ID, Revision: id, Expected: p.Revision, Checked: checked})
	if err != nil {
		return "", err
	}
	if n != 1 {
		return "", changed("page_changed")
	}
	if err = clearProjection(ctx, q, p.ID); err != nil {
		return "", err
	}
	if err = indexPage(ctx, q, sqlc.IndexWikiPageParams{Page: p.ID, Revision: id, Code: p.ShortCode, Title: b.Title}, v.doc); err != nil {
		return "", err
	}
	if err = moderation.UpdateTasks(tx, func() error {
		rows, err := q.WikiSupersede(ctx, sqlc.WikiSupersedeParams{Page: p.ID, Base: p.ActiveRevisionID, ExcludeID: v.submission})
		if err != nil {
			return err
		}
		for _, row := range rows {
			if err = e.notice(ctx, tx, row.Author, p.ID, "submission_superseded", row.Task); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return "", err
	}
	if v.origin == "rollback" && before.Author != "" {
		if err = e.notice(ctx, tx, before.Author, p.ID, "revision_reverted", id); err != nil {
			return "", err
		}
	}
	if !checked {
		recipients, err := q.WikiPatrolRecipients(ctx, sqlc.WikiPatrolRecipientsParams{School: p.School, Campus: p.Campus, GroupID: scope(p).GroupID, Author: v.author})
		if err != nil {
			return "", err
		}
		for _, owner := range recipients {
			if err = e.notice(ctx, tx, owner, p.ID, "patrol_pending", id); err != nil {
				return "", err
			}
		}
	}
	action := "publish"
	if v.origin == "rollback" {
		action = "rollback"
	}
	return id, e.api.NotifyContentLifecycle(ctx, tx, app.ContentLifecycleEvent{
		Module: "wiki", Action: action, SchoolID: p.SchoolID, TargetKind: "wiki_page",
		TargetID: p.ID, RevisionID: id, AuthorID: v.author,
	})
}

// Governance acts on a revision, not necessarily the active one. Uncredited
// imports and revisions whose author closed their account have no author.
func (e *Extension) notifyRevision(ctx context.Context, tx pgx.Tx, p pageRow, action, revision string, affected ...string) error {
	author, err := sqlc.New(tx).WikiRevisionAuthor(ctx, revision)
	if err != nil {
		return err
	}
	return e.api.NotifyContentLifecycle(ctx, tx, app.ContentLifecycleEvent{
		Module: "wiki", Action: action, SchoolID: p.SchoolID, TargetKind: "wiki_page",
		TargetID: p.ID, RevisionID: revision, AuthorID: author, AffectedRevisionIDs: affected,
	})
}
