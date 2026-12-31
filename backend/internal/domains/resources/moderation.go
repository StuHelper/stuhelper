package resources

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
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
	return sqlc.New(tx).LockResources(ctx, ids)
}
func (*Extension) LoadPreview(ctx context.Context, tx pgx.Tx, t moderation.Task) (moderation.Preview, error) {
	var p moderation.Preview
	rows, err := sqlc.New(tx).PreviewResource(ctx, sqlc.PreviewResourceParams{Viewer: app.Current(ctx).ID, ID: t.TargetID})
	rs, err := decodeResources(true, rows, err)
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
		if attachment.Safe(f.MIME) {
			url = adminPath + "/versions/" + v.ID + "/files/" + f.ID + "/preview"
		}
		p.Attachments = append(p.Attachments, moderation.Attachment{Filename: f.Name, MIME: f.MIME, Size: f.Size, URL: url})
	}
	return p, nil
}
func failPending(ctx context.Context, tx pgx.Tx, id, except string) error {
	return sqlc.New(tx).FailResourceTasks(ctx, sqlc.FailResourceTasksParams{ID: id, ExceptID: except})
}
func publish(ctx context.Context, tx pgx.Tx, r target) error {
	q := sqlc.New(tx)
	if _, err := validateSubmissionVersion(ctx, tx, r.pending); err != nil {
		return err
	}
	if r.active != "" {
		if err := q.SupersedeResourceVersion(ctx, r.active); err != nil {
			return err
		}
	}
	affected, err := q.PublishResource(ctx, sqlc.PublishResourceParams{ID: r.ID, Version: r.pending})
	if err == nil && affected != 1 {
		return app.Conflict()
	}
	return err
}
func submit(ctx context.Context, tx pgx.Tx, r target) (receipt, error) {
	q := sqlc.New(tx)
	if r.pending == "" || r.State != "published" && r.State != "draft" {
		return receipt{}, app.Conflict()
	}
	p, err := settings(ctx, q, r.school)
	if err != nil {
		return receipt{}, err
	}
	rows, err := validateSubmissionVersion(ctx, tx, r.pending)
	if err != nil {
		return receipt{}, err
	}
	if len(rows) > p.count {
		return receipt{}, app.Invalid()
	}
	for _, file := range rows {
		if !p.Allows(file.MimeType, file.Filename) || file.SizeBytes > p.Max {
			return receipt{}, app.Invalid()
		}
	}
	submitted, err := q.SubmitResourceVersion(ctx, r.pending)
	if err != nil {
		return receipt{}, err
	}
	fields := []string{submitted.Title, submitted.Description}
	for _, file := range rows {
		fields = append(fields, file.Filename)
	}
	p.mode, err = app.ScreenContent(ctx, tx, r.school, "resource", p.mode, fields...)
	if err != nil {
		return receipt{}, err
	}
	r.title, r.description = submitted.Title, submitted.Description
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
	if err = q.SetResourceState(ctx, sqlc.SetResourceStateParams{State: r.State, ID: r.ID}); err != nil {
		return receipt{}, err
	}
	out, err := r.queue(ctx, tx, kind, r.uid, "", "")
	if err == nil {
		err = q.SetResourceTaskVersion(ctx, sqlc.SetResourceTaskVersionParams{Version: r.pending, ID: out.Task})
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
	if r.uid == app.Current(ctx).ID && moderation.Favorable(t.ContentKind, d.Action) {
		return 0, "", app.RecusalRequired()
	}
	rev, state, err := applyDecision(ctx, tx, r, t, d)
	if err == nil && e.api != nil && state != r.State {
		switch state {
		case "published", "hidden", "removed", "withdrawn":
			err = e.api.NotifyContentLifecycle(ctx, tx, app.ContentLifecycleEvent{
				Module:     "resources",
				Action:     state,
				SchoolID:   r.sid,
				TargetKind: "resource",
				TargetID:   r.ID,
				AuthorID:   r.uid,
			})
		}
	}
	if err == nil {
		err = e.api.NotifyDecision(ctx, tx, app.DecisionNotice{Task: t, Decision: d, OwnerID: r.uid, TargetKind: "resource", Revision: rev})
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
		r.pending, err = sqlc.New(tx).ResubmitResourceVersion(ctx, r.ID)
		if err != nil {
			return 0, "", err
		}
		action = "approve"
	}
	if action == "reject" && t.ContentKind != "resource" && t.ContentKind != "resource_edit" {
		return r.Revision, r.State, nil
	}
	if action == "reject" && t.ContentKind == "resource_edit" && r.active != "" {
		err = sqlc.New(tx).FailResourceEditTasks(ctx, sqlc.FailResourceEditTasksParams{ID: r.ID, ExceptID: t.ID})
	} else {
		err = failPending(ctx, tx, r.ID, t.ID)
	}
	if err != nil {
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
		if err := validateRestoreVersion(ctx, tx, r.active); err != nil {
			return 0, "", err
		}
		r.State = "published"
	default:
		return 0, "", app.Invalid()
	}
	// A private edit can coexist with moderation of the published version.
	// Only submitted proposals may become part of the rejection history.
	if r.pending != "" {
		affected, err := sqlc.New(tx).RejectResourceVersion(ctx, sqlc.RejectResourceVersionParams{Reason: d.Reason, ID: r.pending})
		if err != nil {
			return 0, "", err
		}
		if affected != 0 {
			r.pending = ""
		}
	}
	err = sqlc.New(tx).DecideResource(ctx, sqlc.DecideResourceParams{State: r.State, Pending: r.pending, ID: r.ID})
	return r.Revision + 1, r.State, err
}

type ResourceModeration struct {
	app.ExpectedRevision
	app.ReasonInput
	Action   string `json:"action" enum:"hide,remove,restore"`
	Category string `json:"category,omitempty" maxLength:"80"`
}

func (e *Extension) moderate(a *app.API) {
	app.Register(a, op("POST", adminPath+"/{id}/moderate", "moderateResource"), app.AdminPolicy(moderate, app.ScopeResource), func(ctx context.Context, i *struct {
		app.ResourceID
		Mutation
		Body ResourceModeration
	}) (*out[app.DecisionReceipt], error) {
		d := moderation.Decision{Action: i.Body.Action, Category: i.Body.Category, Reason: strings.TrimSpace(i.Body.Reason)}
		if d.Category != "" && moderation.CategoryCode(d.Category) == "" {
			return nil, app.Invalid()
		}
		if d.Reason == "" && !app.Current(ctx).IsSuperAdmin {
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
