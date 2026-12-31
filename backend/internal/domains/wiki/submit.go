package wiki

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
)

type submitInput struct {
	PagePath
	WikiKey
	Body struct {
		Base          *string `json:"base_revision_id" nullable:"true" format:"uuid"`
		Expected      int32   `json:"expected_page_revision" minimum:"1"`
		Review        bool    `json:"request_review,omitempty"`
		Draft         *string `json:"draft_id,omitempty" format:"uuid"`
		DraftRevision *int32  `json:"expected_draft_revision,omitempty" minimum:"1"`
		Title         *string `json:"title,omitempty" maxLength:"200"`
		Slug          *string `json:"slug,omitempty" maxLength:"96"`
		Markdown      *string `json:"markdown,omitempty" maxLength:"262144"`
		Summary       *string `json:"summary,omitempty" maxLength:"300"`
	}
}
type WikiChange struct {
	State        string `json:"state" enum:"published,waiting"`
	PageRevision int32  `json:"page_revision"`
	RevisionID   string `json:"revision_id,omitempty" format:"uuid"`
	SubmissionID string `json:"submission_id,omitempty" format:"uuid"`
	TaskID       string `json:"task_id,omitempty" format:"uuid"`
}

func value(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
func (in *submitInput) text(ctx context.Context, q *sqlc.Queries, p pageRow) (WikiText, error) {
	b := in.Body
	if b.Draft == nil {
		if b.DraftRevision != nil || b.Title == nil || b.Markdown == nil || b.Summary == nil {
			return WikiText{}, app.Invalid()
		}
		return WikiText{*b.Title, value(b.Slug), *b.Markdown, *b.Summary}, nil
	}
	if b.DraftRevision == nil || b.Title != nil || b.Slug != nil || b.Markdown != nil || b.Summary != nil {
		return WikiText{}, app.Invalid()
	}
	d, err := myDraft(ctx, q, WikiPrivatePath{in.SchoolPath, app.ResourceID{ID: *b.Draft}})
	if err != nil {
		return WikiText{}, err
	}
	if d.PageID != p.ID {
		return WikiText{}, app.Invalid()
	}
	if d.Revision != *b.DraftRevision {
		return WikiText{}, changed("draft_changed")
	}
	if !strings.EqualFold(value(d.Base), value(b.Base)) {
		return WikiText{}, changed("base_changed")
	}
	return d.WikiText, nil
}
func taskParams(p pageRow, kind string) sqlc.QueueTaskParams {
	return sqlc.QueueTaskParams{Module: "wiki", GroupID: scope(p).GroupID, Sid: p.SchoolID, Campus: p.CampusID, Kind: kind, Target: p.ID, Revision: p.Revision}
}
func (r routes) submit(ctx context.Context, in *submitInput) (*output[WikiChange], error) {
	uid := app.Current(ctx).ID
	b := in.Body
	var p pageRow
	var direct bool
	opts := r.replay(ctx, "submit", in.Key, in)
	opts.Authorize = func(tx pgx.Tx) error {
		// Remember the requested privilege before waiting. A concurrent revocation
		// must not silently turn a direct write into a different operation.
		s, err := app.SessionGrantsInTx(ctx, tx)
		if err != nil {
			return err
		}
		p, err = lockPage(ctx, tx, in.PagePath)
		if err != nil {
			return err
		}
		mode, err := requireContentEdit(ctx, tx, p, editContent{markdown: value(b.Markdown), draftID: value(b.Draft)})
		if err != nil {
			return err
		}
		direct = mode.Direct && !b.Review
		if !b.Review && mode.Mode == "trusted_publish" && s.Allows(trusted, scope(p)) && !direct {
			return app.Forbidden()
		}
		return nil
	}
	opts.AuthorizeReplay = func(_ pgx.Tx, raw []byte) error {
		var prior WikiChange
		if err := json.Unmarshal(raw, &prior); err != nil {
			return err
		}
		if prior.State == "published" && !direct {
			return app.Forbidden()
		}
		return nil
	}
	return reply(app.RunAuthorized(ctx, app.UserReplay(ctx, opts, app.UserActiveOnly), func(tx pgx.Tx) (WikiChange, error) {
		out := WikiChange{PageRevision: p.Revision}
		q := sqlc.New(tx)
		if !strings.EqualFold(p.ActiveRevisionID, value(b.Base)) {
			return out, changed("base_changed")
		}
		if p.Revision != b.Expected {
			return out, changed("page_changed")
		}
		text, err := in.text(ctx, q, p)
		if err != nil {
			return out, err
		}
		if !validField(text.Title, 200) || !validField(text.Summary, 300) || !validField(text.Markdown, maxMarkdown) ||
			text.Slug != "" && (!slugPattern.MatchString(text.Slug) || len(text.Slug) > 96) {
			return out, app.Invalid()
		}
		doc, err := draftDocument(&text)
		if err != nil {
			return out, err
		}
		if len(doc.Codes) > 0 {
			targets, err := q.WikiResolve(ctx, sqlc.WikiResolveParams{School: p.School, Codes: doc.Codes})
			if err != nil {
				return out, err
			}
			if len(targets) != len(doc.Codes) {
				return out, app.Invalid()
			}
		}
		if err = activate(ctx, tx, p, doc); err != nil {
			return out, err
		}
		if b.Draft != nil {
			n, err := q.WikiDeleteDraft(ctx, sqlc.WikiDeleteDraftParams{ID: *b.Draft, Uid: uid, Expected: *b.DraftRevision})
			if err != nil {
				return out, err
			}
			if n != 1 {
				return out, changed("draft_changed")
			}
		}
		if direct {
			if err = q.LockWikiQueue(ctx, []string{p.ID}); err != nil {
				return out, err
			}
			mode, err := requireEdit(ctx, tx, p)
			if err != nil {
				return out, err
			}
			if !mode.Direct {
				return out, app.Forbidden()
			}
			out.State = "published"
			out.PageRevision++
			out.RevisionID, err = r.publish(ctx, tx, publication{page: p, author: uid, text: text, doc: doc, origin: "trusted"})
			return out, err
		}
		counts, err := q.WikiPendingCounts(ctx, sqlc.WikiPendingCountsParams{Uid: uid, School: p.SchoolID, Page: p.ID})
		if err != nil {
			return out, err
		}
		if counts.Total >= 20 || counts.OnPage >= 1 {
			return out, app.Conflict()
		}
		args := taskParams(p, "wiki_submit")
		args.SearchText = strings.Join([]string{p.ShortCode, text.Title, text.Summary, text.Markdown}, " ")
		out.State = "waiting"
		out.TaskID, err = moderation.Enqueue(ctx, tx, args)
		if err != nil {
			return out, err
		}
		hash := sha256.Sum256([]byte(text.Markdown))
		out.SubmissionID, err = q.WikiInsertSubmission(ctx, sqlc.WikiInsertSubmissionParams{Task: out.TaskID, Page: p.ID, Uid: uid, Base: p.ActiveRevisionID,
			Title: text.Title, Slug: text.Slug, Markdown: text.Markdown, Summary: text.Summary, Hash: hash[:]})
		if err != nil {
			return out, err
		}
		return out, q.WikiAttachSubmissionImages(ctx, sqlc.WikiAttachSubmissionImagesParams{Page: p.ID, ID: out.SubmissionID, Assets: doc.Assets})
	}))
}
func mySubmission(ctx context.Context, q *sqlc.Queries, in WikiPrivatePath) (WikiSubmission, error) {
	return app.DecodeRow[WikiSubmission](q.WikiSubmission(ctx, sqlc.WikiSubmissionParams{School: in.School, ID: in.ID, Uid: app.Current(ctx).ID}))
}
func (r routes) getSubmission(ctx context.Context, in *WikiPrivatePath) (*output[WikiSubmission], error) {
	var out WikiSubmission
	err := r.snapshot(ctx, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		var err error
		out, err = mySubmission(ctx, q, *in)
		if err != nil {
			return err
		}
		images, err := q.WikiPrivateImages(ctx, sqlc.WikiPrivateImagesParams{School: in.School, Uid: app.Current(ctx).ID, Submission: in.ID})
		if err != nil {
			return err
		}
		for _, img := range images {
			out.ImageIDs = append(out.ImageIDs, img.AssetID)
			out.Images = append(out.Images, WikiPreviewImage{img.Width, img.Height, img.AssetID, img.Filename, img.MimeType, img.SizeBytes})
		}
		return nil
	})
	return reply(out, err)
}

type withdrawInput struct {
	WikiPrivatePath
	WikiKey
}
type WikiWithdrawal struct {
	ID string `json:"id" format:"uuid"`
}

func (r routes) withdraw(ctx context.Context, in *withdrawInput) (*output[WikiWithdrawal], error) {
	var sub WikiSubmission
	opts := r.replay(ctx, "withdraw", in.Key, in)
	opts.Authorize = func(tx pgx.Tx) error {
		var err error
		sub, err = mySubmission(ctx, sqlc.New(tx), in.WikiPrivatePath)
		if err != nil {
			return err
		}
		if _, err = lockPage(ctx, tx, PagePath{in.SchoolPath, sub.ShortCode}); err != nil {
			return err
		}
		sub, err = mySubmission(ctx, sqlc.New(tx), in.WikiPrivatePath)
		return err
	}
	return reply(app.RunAuthorized(ctx, app.UserReplay(ctx, opts, app.UserAllowClosing), func(tx pgx.Tx) (WikiWithdrawal, error) {
		out := WikiWithdrawal{sub.ID}
		if sub.State != "waiting" {
			return out, changed("task_stale")
		}
		return out, withdrawSubmission(ctx, tx, sub.TaskID)
	}))
}

func withdrawSubmission(ctx context.Context, tx pgx.Tx, taskID string) error {
	q := sqlc.New(tx)
	// The author can still read the proposal for 30 days. Its image
	// references expire with the proposal in WikiPurgeExpired.
	return moderation.UpdateTasks(tx, func() error {
		n, err := q.WikiWithdraw(ctx, taskID)
		if err == nil && n != 1 {
			return changed("task_stale")
		}
		return err
	})
}

type reportInput struct {
	PagePath
	WikiKey
	Body struct {
		Revision string `json:"revision_id" format:"uuid"`
		Category string `json:"category" maxLength:"80"`
		Reason   string `json:"reason" minLength:"1" maxLength:"500"`
	}
}
type WikiReportReceipt struct {
	ID string `json:"id" format:"uuid"`
}
type WikiReport struct {
	WikiReportReceipt
	Ticket   string    `json:"ticket_no"`
	State    string    `json:"state"`
	Action   string    `json:"decision_action"`
	Category string    `json:"category"`
	Created  time.Time `json:"created_at"`
	Revision string    `json:"revision_id,omitempty" format:"uuid"`
	Code     string    `json:"short_code,omitempty"`
	Title    string    `json:"title,omitempty"`
}
type WikiReports struct {
	Items []WikiReport `json:"items" nullable:"false"`
	Next  string       `json:"next_cursor,omitempty"`
}
type reportsInput struct {
	SchoolPath
	Paging
}
type reportPayload struct {
	Revision string `json:"revision_id"`
}

func (r routes) report(ctx context.Context, in *reportInput) (*output[WikiReportReceipt], error) {
	b := in.Body
	if moderation.CategoryCode(b.Category) == "" || !validField(b.Reason, 500) {
		return nil, app.Invalid()
	}
	var p pageRow
	opts := r.replay(ctx, "report", in.Key, in)
	opts.Authorize = func(tx pgx.Tx) error {
		var err error
		p, err = lockPage(ctx, tx, in.PagePath)
		if err != nil {
			return err
		}
		_, err = sqlc.New(tx).WikiReportTarget(ctx, sqlc.WikiReportTargetParams{Page: p.ID, Revision: b.Revision})
		return err
	}
	return reply(app.RunAuthorized(ctx, app.UserReplay(ctx, opts, app.UserActiveOnly), func(tx pgx.Tx) (WikiReportReceipt, error) {
		args := taskParams(p, "wiki_report")
		args.Reporter, args.Category, args.Reason, args.SearchText = app.Current(ctx).ID, b.Category, strings.TrimSpace(b.Reason), p.ShortCode
		data, err := json.Marshal(reportPayload{strings.ToLower(b.Revision)})
		if err != nil {
			return WikiReportReceipt{}, err
		}
		args.Payload = data
		id, err := moderation.Enqueue(ctx, tx, args)
		return WikiReportReceipt{id}, err
	}))
}
func (r routes) reports(ctx context.Context, in *reportsInput) (*output[WikiReports], error) {
	c, pos, err := r.cursor(ctx, RecentInput{Filters: Filters{SchoolPath: in.SchoolPath}, Paging: in.Paging}, "reports", "", "")
	if err != nil {
		return nil, err
	}
	var out WikiReports
	out.Items, err = app.DecodeRows[WikiReport](r.Queries().WikiMyReports(ctx, sqlc.WikiMyReportsParams{School: in.School, Uid: app.Current(ctx).ID, BeforeID: pos.ID, PageSize: int32(in.Limit + 1)}))
	if err == nil && len(out.Items) > in.Limit {
		out.Items = out.Items[:in.Limit]
		out.Next, err = c.Encode(position{ID: out.Items[in.Limit-1].ID})
	}
	return reply(out, err)
}
