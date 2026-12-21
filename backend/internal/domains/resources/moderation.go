package resources

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/media"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
)

func (*Extension) Module() string { return "resources" }
func (*Extension) ContentKinds() []string {
	return []string{"resource", "resource_edit", "resource_report", "resource_delete_request", "resource_appeal"}
}
func (e *Extension) KindSpecs() []moderation.KindSpec {
	var out []moderation.KindSpec
	for _, k := range e.ContentKinds() {
		s := moderation.KindSpec{Kind: k, Module: e.Module(), Actions: []string{"approve", "reject", "hide", "remove"}, QuickApprove: "approve", QuickReject: "reject", QuickHide: "hide", ProposalMode: "none"}
		switch k {
		case "resource_delete_request":
			s.QuickApprove = ""
		case "resource_report":
			s.QuickApprove = "reject"
			s.QuickReject = "hide"
		case "resource_edit":
			s.ProposalMode = "replace"
		}
		s.BatchActions = s.Actions
		out = append(out, s)
	}
	return out
}
func (*Extension) LockTargets(ctx context.Context, tx pgx.Tx, ids []string) error {
	_, err := tx.Exec(ctx, "SELECT id FROM core.resources WHERE id=ANY($1::uuid[]) ORDER BY id FOR UPDATE", ids)
	return err
}
func (*Extension) LoadPreview(ctx context.Context, tx pgx.Tx, t moderation.Task) (moderation.Preview, error) {
	var p moderation.Preview
	rs, err := list(ctx, tx, submittedHistory, "r.id=$3 AND EXISTS (SELECT FROM core.resource_versions v WHERE v.resource_id=r.id AND v.state<>'draft')", t.TargetID)
	if err != nil {
		return p, err
	}
	if len(rs) != 1 || rs[0].School != t.School || rs[0].Campus != t.Campus {
		return p, app.Forbidden()
	}
	r := rs[0]
	var payload struct {
		Version string `json:"version"`
	}
	if err = json.Unmarshal(t.Payload, &payload); err != nil {
		return p, err
	}
	var v, orig version
	for _, x := range r.History {
		if x.ID == payload.Version {
			v = x
		}
		if x.State == "published" {
			orig = x
		}
	}
	if payload.Version == "" {
		v = orig
		if v.ID == "" {
			v = r.Version
		}
	} else if v.ID == "" {
		return p, app.NotFound()
	}
	p.Title = v.Title
	p.Body = v.Description
	if t.ContentKind == "resource_edit" {
		p.Body = orig.Description
		p.OriginalBody = orig.Description
		p.ProposedBody = v.Description
	}
	p.ShortCode = r.Code
	p.State = r.State
	p.Fields = []moderation.Field{{Key: "course", Value: r.CourseName}, {Key: "origin", Value: v.Origin}, {Key: "source", Value: v.Source}, {Key: "author", Value: v.Author}, {Key: "license", Value: v.License}, {Key: "tags", Value: strings.Join(v.Tags, ", ")}}
	for _, f := range v.Files {
		url := ""
		if media.Safe(f.MIME) {
			url = adminPath + "/versions/" + v.ID + "/files/" + f.ID + "/preview"
		}
		p.Attachments = append(p.Attachments, moderation.Attachment{Filename: f.Name, MIME: f.MIME, Size: f.Size, URL: url})
	}
	return p, nil
}
func failPending(ctx context.Context, tx pgx.Tx, id, except string) error {
	_, err := tx.Exec(ctx, `UPDATE platform.moderation_tasks SET state='failed',revision=revision+1,updated_at=now() WHERE target_id=$1 AND module='resources' AND state='waiting' AND id::text<>$2`, id, except)
	return err
}
func publish(ctx context.Context, tx pgx.Tx, r target) error {
	if r.active != "" {
		if _, err := tx.Exec(ctx, "UPDATE core.resource_versions SET state='superseded' WHERE id=$1", r.active); err != nil {
			return err
		}
	}
	tag, err := tx.Exec(ctx, `WITH v AS (UPDATE core.resource_versions SET state='published',submitted_at=coalesce(submitted_at,now()) WHERE id=$2 AND state='pending' RETURNING *)
 UPDATE core.resources r SET active_version_id=v.id,pending_version_id=NULL,title=v.title,description=v.description,tags=v.tags,category_id=v.category_id,attributes=v.attributes,origin_kind=v.origin_kind,origin_source=v.origin_source,origin_author=v.origin_author,origin_license=v.origin_license,state='published',published_at=now(),revision=revision+1,updated_at=now() FROM v WHERE r.id=$1`, r.ID, r.pending)
	if err == nil && tag.RowsAffected() != 1 {
		return app.Conflict()
	}
	return err
}
func submit(ctx context.Context, tx pgx.Tx, r target) (receipt, error) {
	if r.pending == "" || r.State != "published" && r.State != "draft" {
		return receipt{}, app.Conflict()
	}
	p, err := settings(ctx, sqlc.New(tx), r.school)
	if err != nil {
		return receipt{}, err
	}
	rows, err := tx.Query(ctx, `SELECT a.mime_type,a.filename,a.size_bytes,a.state FROM core.resource_files f JOIN core.media_assets a ON a.id=f.media_asset_id WHERE f.version_id=$1`, r.pending)
	if err != nil {
		return receipt{}, err
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var mime, name, state string
		var size int64
		if err = rows.Scan(&mime, &name, &size, &state); err != nil {
			return receipt{}, err
		}
		count++
		if !p.Allows(mime, name) || size > p.Max || state != "active" {
			return receipt{}, app.Invalid()
		}
	}
	if err = rows.Err(); err != nil {
		return receipt{}, err
	}
	if count == 0 || count > p.count {
		return receipt{}, app.Invalid()
	}
	if err = tx.QueryRow(ctx, `UPDATE core.resource_versions SET state='pending',submitted_at=now() WHERE id=$1 AND state='draft' RETURNING title,description`, r.pending).Scan(&r.title, &r.description); err != nil {
		return receipt{}, err
	}
	r.Revision++
	if p.mode == "published" {
		r.State = "published"
		return r.receipt, publish(ctx, tx, r)
	}
	kind := "resource_edit"
	if r.active == "" {
		r.State = p.mode
		kind = "resource"
	}
	if _, err = tx.Exec(ctx, "UPDATE core.resources SET state=$2,updated_at=now(),revision=revision+1 WHERE id=$1", r.ID, r.State); err != nil {
		return receipt{}, err
	}
	out, err := r.queue(ctx, tx, kind, r.uid, "", "")
	if err == nil {
		_, err = tx.Exec(ctx, "UPDATE platform.moderation_tasks SET payload=jsonb_build_object('version',$2::text) WHERE id=$1", out.Task, r.pending)
	}
	return out, err
}
func (e *Extension) ApplyDecision(ctx context.Context, tx pgx.Tx, t moderation.Task, d moderation.Decision) (int32, string, error) {
	r, err := lock(ctx, tx, t.TargetID)
	if err != nil {
		return 0, "", err
	}
	if r.school != t.School || r.campus != t.Campus {
		return 0, "", app.Forbidden()
	}
	if r.Revision != t.TargetRevision && (t.ContentKind == "resource" || t.ContentKind == "resource_edit") {
		return 0, "", app.Conflict()
	}
	rev, state, err := applyDecision(ctx, tx, r, t, d)
	if err == nil {
		err = app.NotifyDecision(ctx, tx, e.notify, app.DecisionNotice{Task: t, Decision: d, OwnerID: r.uid, TargetKind: "resource", Revision: rev})
	}
	return rev, state, err
}
func applyDecision(ctx context.Context, tx pgx.Tx, r target, t moderation.Task, d moderation.Decision) (int32, string, error) {
	var err error
	action := d.Action
	if action == "approve" {
		switch t.ContentKind {
		case "resource_delete_request":
			action = "remove"
		case "resource_report":
			action = "hide"
		case "resource_appeal":
			action = "restore"
		}
	}
	if t.ContentKind == "resource_appeal" && action == "restore" && r.active == "" {
		// A rejected first submission has no previous public version.
		if err = tx.QueryRow(ctx, "UPDATE core.resource_versions SET state='pending' WHERE id=(SELECT id FROM core.resource_versions WHERE resource_id=$1 AND state='rejected' ORDER BY version_no DESC LIMIT 1) RETURNING id::text", r.ID).Scan(&r.pending); err != nil {
			return 0, "", err
		}
		action = "approve"
	}
	if action == "reject" && t.ContentKind != "resource" && t.ContentKind != "resource_edit" {
		return r.Revision, r.State, nil
	}
	if err = failPending(ctx, tx, r.ID, t.ID); err != nil {
		return 0, "", err
	}
	if action == "approve" {
		return r.Revision + 1, "published", publish(ctx, tx, r)
	}
	switch action {
	case "reject":
		if r.active == "" {
			r.State = "draft"
		}
	case "remove":
		r.State = "removed"
	case "hide":
		r.State = "hidden"
	case "restore":
		if r.active == "" || r.State != "hidden" && r.State != "removed" {
			return 0, "", app.Conflict()
		}
		r.State = "published"
	default:
		return 0, "", app.Invalid()
	}
	// A private edit can coexist with moderation of the published version.
	// Only submitted proposals may become part of the rejection history.
	if r.pending != "" {
		tag, err := tx.Exec(ctx, "UPDATE core.resource_versions SET state='rejected',decision_reason=$2 WHERE id=$1 AND state='pending'", r.pending, d.Reason)
		if err != nil {
			return 0, "", err
		}
		if tag.RowsAffected() != 0 {
			r.pending = ""
		}
	}
	_, err = tx.Exec(ctx, "UPDATE core.resources SET state=$2,pending_version_id=nullif($3,'')::uuid,updated_at=now(),revision=revision+1 WHERE id=$1", r.ID, r.State, r.pending)
	return r.Revision + 1, r.State, err
}
func (e *Extension) moderate(a *app.API) {
	app.Register(a, op("POST", adminPath+"/{id}/moderate", "moderateResource"), app.AdminPolicy(moderate, app.ScopeResource), func(ctx context.Context, i *app.DecideInput) (*out[app.DecisionReceipt], error) {
		d := i.Body.Decision
		if d.Category != "" && moderation.CategoryCode(d.Category) == "" {
			return nil, app.Invalid()
		}
		d.Reason = strings.TrimSpace(d.Reason)
		if !slices.Contains([]string{"hide", "remove", "restore"}, d.Action) {
			return nil, app.Invalid()
		}
		var r target
		uid := app.Current(ctx).ID
		return reply(app.RunAuthorized(ctx, app.ReplayOptions{Pool: a.Pool(), Scope: moderate + ":" + uid, Key: i.Key, Request: i, Authorize: func(tx pgx.Tx) error {
			var err error
			r, err = lock(ctx, tx, i.ID)
			if err != nil {
				return err
			}
			_, err = app.AuthorizeInTx(ctx, tx, moderate, scope(r.school, r.campus), d.Reason)
			return err
		}}, func(tx pgx.Tx) (app.DecisionReceipt, error) {
			if r.Revision != i.Body.Expected || r.active == "" {
				return app.DecisionReceipt{}, app.Conflict()
			}
			queued, err := r.queue(ctx, tx, "resource", uid, d.Category, d.Reason)
			if err != nil {
				return app.DecisionReceipt{}, err
			}
			t, err := moderation.Get(ctx, tx, queued.Task)
			if err != nil {
				return app.DecisionReceipt{}, err
			}
			t.Direct = true
			return a.CompleteDecision(ctx, tx, t, d, moderate)
		}))
	})
}
