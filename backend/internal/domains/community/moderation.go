package community

import (
	"context"
	"fmt"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
)

func (*Extension) Module() string { return "community" }
func (*Extension) ContentKinds() []string {
	return []string{"community_post", "community_comment", "community_post_report", "community_comment_report", "community_post_appeal", "community_comment_appeal"}
}
func (e *Extension) KindSpecs() []moderation.KindSpec {
	var out []moderation.KindSpec
	for _, kind := range e.ContentKinds() {
		actions := []string{"approve", "reject", "hide", "remove"}
		s := moderation.KindSpec{Kind: kind, Module: e.Module(), Actions: actions, BatchActions: actions, QuickApprove: "approve", QuickReject: "reject", QuickHide: "hide", ProposalMode: "none"}
		if strings.HasSuffix(kind, "_report") {
			s.QuickApprove, s.QuickReject = "reject", "hide"
		}
		out = append(out, s)
	}
	return out
}

// The batch includes all community kinds. Lock every thread before any comment.
func (*Extension) LockTargets(ctx context.Context, tx pgx.Tx, ids []string) error {
	q := sqlc.New(tx)
	if err := q.LockCommunityPosts(ctx, ids); err != nil {
		return err
	}
	return q.LockCommunityComments(ctx, ids)
}
func (*Extension) LoadPreview(ctx context.Context, tx pgx.Tx, t moderation.Task) (moderation.Preview, error) {
	var p moderation.Preview
	var anon bool
	var tags, location, timeHint, contactHint string
	path := "/posts/"
	q := sqlc.New(tx)
	var err error
	if strings.HasPrefix(t.ContentKind, "community_comment") {
		path = "/comments/"
		var x sqlc.PreviewCommunityCommentRow
		x, err = q.PreviewCommunityComment(ctx, sqlc.PreviewCommunityCommentParams{ID: t.TargetID, School: t.School, Campus: t.Campus})
		p.Title, p.Body, p.State, p.ShortCode, anon = x.Title, x.Body, x.State, x.ShortCode, x.Anonymous
	} else {
		var x sqlc.PreviewCommunityPostRow
		x, err = q.PreviewCommunityPost(ctx, sqlc.PreviewCommunityPostParams{ID: t.TargetID, School: t.School, Campus: t.Campus})
		p.Title, p.Body, p.State, p.ShortCode, anon = x.Title, x.Body, x.State, x.ShortCode, x.Anonymous
		tags, location, timeHint, contactHint = x.Tags, x.Location, x.TimeHint, x.ContactHint
	}
	if err != nil {
		return p, app.ResourceError(err)
	}
	if anon {
		p.AuthorRevealPath = admin + path + t.TargetID + "/author-reveal"
		p.AuthorRevealPermission = reveal
	}
	if path == "/posts/" {
		for _, field := range []moderation.Field{
			{Key: "tags", Value: tags},
			{Key: "location", Value: location},
			{Key: "time_hint", Value: timeHint},
			{Key: "contact_hint", Value: contactHint},
		} {
			if field.Value != "" {
				p.Fields = append(p.Fields, field)
			}
		}
		rows, err := q.CommunityPostImages(ctx, t.TargetID)
		if err != nil {
			return p, err
		}
		for index, image := range rows {
			asset := image.ID
			f := moderation.Attachment{MIME: image.MimeType, Size: image.SizeBytes}
			ext := map[string]string{"image/png": "png", "image/jpeg": "jpg", "image/webp": "webp", "image/gif": "gif"}[image.MimeType]
			if ext == "" {
				ext = "img"
			}
			f.Filename = fmt.Sprintf("image-%02d.%s", index+1, ext)
			f.URL = admin + path + t.TargetID + "/images/" + asset + "/preview"
			p.Attachments = append(p.Attachments, f)
		}
		return p, nil
	}
	return p, nil
}
func (t target) transition(ctx context.Context, tx pgx.Tx, state, except string) (CommunityReceipt, error) {
	q := sqlc.New(tx)
	if t.State == "withdrawn" || t.post != "" && state == "published" && !t.live {
		return CommunityReceipt{}, app.Conflict()
	}
	var err error
	if t.post != "" {
		delta := 0
		if t.State == "published" {
			delta--
		}
		if state == "published" {
			delta++
		}
		if delta != 0 {
			if err := q.AdjustCommentCount(ctx, sqlc.AdjustCommentCountParams{Delta: int32(delta), PostID: t.post}); err != nil {
				return CommunityReceipt{}, err
			}
		}
		err = q.TransitionCommunityComment(ctx, sqlc.TransitionCommunityCommentParams{State: state, ID: t.ID})
	} else {
		err = q.TransitionCommunityPost(ctx, sqlc.TransitionCommunityPostParams{State: state, ID: t.ID})
	}
	if err != nil {
		return CommunityReceipt{}, err
	}
	err = q.FailCommunityTasks(ctx, sqlc.FailCommunityTasksParams{TargetID: t.ID, ExceptID: except})
	t.State = state
	t.Revision++
	return t.CommunityReceipt, err
}
func (e *Extension) moderateTarget(ctx context.Context, tx pgx.Tx, t target, state, except string) (CommunityReceipt, error) {
	r, err := t.transition(ctx, tx, state, except)
	if err == nil && t.post != "" && t.State != "published" && r.State == "published" {
		return r, publishComment(ctx, tx, e.api, t)
	}
	if err == nil && e.api != nil && r.State != t.State {
		switch r.State {
		case "published", "hidden", "removed", "withdrawn":
			err = e.api.NotifyContentLifecycle(ctx, tx, t.lifecycle(r.State))
		}
	}
	return r, err
}

func (e *Extension) ApplyDecision(ctx context.Context, tx pgx.Tx, task moderation.Task, d moderation.Decision) (int32, string, error) {
	t, err := lock(ctx, tx, task.TargetID, "", strings.HasPrefix(task.ContentKind, "community_comment"))
	if err != nil {
		return 0, "", err
	}
	if t.school != task.School || t.campus != task.Campus {
		return 0, "", app.Forbidden()
	}
	if t.Revision != task.TargetRevision || t.State == "withdrawn" {
		return 0, "", app.Conflict()
	}
	if t.uid == app.Current(ctx).ID && moderation.Favorable(task.ContentKind, d.Action) {
		return 0, "", app.RecusalRequired()
	}
	notice := app.DecisionNotice{Task: task, Decision: d, OwnerID: t.uid, TargetKind: t.kind(), Revision: t.Revision}
	state := "hidden"
	switch d.Action {
	case "approve":
		if !strings.HasSuffix(task.ContentKind, "_report") {
			state = "published"
		}
	case "reject":
		if task.ContentKind != t.kind() {
			return t.Revision, t.State, e.api.NotifyDecision(ctx, tx, notice)
		}
	case "remove":
		state = "removed"
	case "hide":
	default:
		return 0, "", app.Invalid()
	}
	r, err := e.moderateTarget(ctx, tx, t, state, task.ID)
	if err != nil {
		return 0, "", err
	}
	notice.Revision = r.Revision
	return r.Revision, r.State, e.api.NotifyDecision(ctx, tx, notice)
}

type CommunityModeration struct {
	app.ExpectedRevision
	app.ReasonInput
	Action string `json:"action" enum:"hide,remove,restore,pin,unpin,lock,unlock"`
}
type CommentModeration struct {
	app.ExpectedRevision
	app.ReasonInput
	Action string `json:"action" enum:"hide,remove,restore"`
}
type CommunityIdentity struct {
	ID       string `json:"user_id"`
	Username string `json:"username"`
	Name     string `json:"display_name"`
}

func (e *Extension) admin(a *app.API) {
	for _, part := range []string{"Post", "Comment"} {
		comment := part == "Comment"
		base := admin + "/" + strings.ToLower(part) + "s/{id}"
		app.Register(a, op("POST", base+"/author-reveal", "revealCommunity"+part+"Author"), app.AdminPolicy(reveal, app.ScopeResource), func(ctx context.Context, i *struct {
			app.ResourceID
			Body *app.ReasonInput
		}) (*out[CommunityIdentity], error) {
			var who CommunityIdentity
			err := a.Audited(ctx, i.Body.Value(), func(tx pgx.Tx) (app.AuditEvent, error) {
				t, err := lock(ctx, tx, i.ID, "", comment)
				if err != nil {
					return app.AuditEvent{}, err
				}
				if _, err = app.AuthorizeInTx(ctx, tx, reveal, t.scope(), i.Body.Value()); err != nil {
					return app.AuditEvent{}, err
				}
				if !t.anonymous {
					return app.AuditEvent{}, app.Invalid()
				}
				row, err := sqlc.New(tx).CommunityAuthor(ctx, t.uid)
				who.ID, who.Username, who.Name = row.ID, row.Username, row.DisplayName
				return app.AuditEvent{Action: reveal, Kind: t.kind(), Target: t.ID, Scope: t.scope()}, err
			})
			return reply(who, err)
		})
		endpoint := op("POST", base+"/moderate", "moderateCommunity"+part)
		policy := app.AdminPolicy(moderate, app.ScopeResource)
		if comment {
			app.Register(a, endpoint, policy, func(ctx context.Context, i *struct {
				app.ResourceID
				Mutation
				Body CommentModeration
			}) (*out[CommunityReceipt], error) {
				return e.direct(ctx, a, part, directInput{i.ResourceID, i.Mutation, CommunityModeration(i.Body)})
			})
			continue
		}
		app.Register(a, endpoint, policy, func(ctx context.Context, i *directInput) (*out[CommunityReceipt], error) {
			return e.direct(ctx, a, part, *i)
		})
	}
}

type directInput struct {
	app.ResourceID
	Mutation
	Body CommunityModeration
}

func (e *Extension) direct(ctx context.Context, a *app.API, part string, i directInput) (*out[CommunityReceipt], error) {
	comment := part == "Comment"
	var t target
	uid := app.Current(ctx).ID
	b := &i.Body
	b.Reason = strings.TrimSpace(b.Reason)
	if b.Reason == "" && !app.Current(ctx).IsSuperAdmin {
		return nil, app.Invalid()
	}
	return reply(app.RunAuthorized(ctx, app.ReplayOptions{Pool: a.Pool(), Scope: moderate + part + ":" + uid, Key: i.Key, Request: i, Authorize: func(tx pgx.Tx) error {
		var err error
		t, err = lock(ctx, tx, i.ID, "", comment)
		if err != nil {
			return err
		}
		_, err = app.AuthorizeInTx(ctx, tx, moderate, t.scope(), b.Reason)
		return err
	}}, func(tx pgx.Tx) (CommunityReceipt, error) {
		if t.Revision != b.Expected || t.State == "withdrawn" {
			return CommunityReceipt{}, app.Conflict()
		}
		if t.uid == uid && moderation.Favorable(t.kind(), b.Action) {
			return CommunityReceipt{}, app.RecusalRequired()
		}
		var result CommunityReceipt
		var err error
		var decisionID string
		if state := map[string]string{"hide": "hidden", "remove": "removed", "restore": "published"}[b.Action]; state != "" {
			if b.Action == "restore" && t.State != "hidden" && t.State != "removed" {
				return CommunityReceipt{}, app.Conflict()
			}
			if err := app.CheckDirectModeration(ctx, tx, e.Module(), t.ID); err != nil {
				return CommunityReceipt{}, err
			}
			task := moderation.Task{Direct: true, SchoolID: t.sid, Module: e.Module(), ContentKind: t.kind(), TargetID: t.ID, TargetRevision: t.Revision}
			decision := moderation.Decision{Action: b.Action, Reason: b.Reason}
			result, err = e.moderateTarget(ctx, tx, t, state, "")
			if err == nil {
				decisionID, err = moderation.RecordDirect(ctx, tx, task, decision, uid, result.Revision, result.State)
			}
			if err == nil {
				err = e.api.NotifyDecision(ctx, tx, app.DecisionNotice{
					Task: task, Decision: decision, OwnerID: t.uid, TargetKind: t.kind(), Revision: result.Revision})
			}
		} else {
			if comment {
				return CommunityReceipt{}, app.Invalid()
			}
			err = sqlc.New(tx).SetCommunityPostFlags(ctx, sqlc.SetCommunityPostFlagsParams{Action: b.Action, ID: i.ID})
			t.Revision++
			if err == nil {
				err = t.syncTasks(ctx, tx)
			}
			result = t.CommunityReceipt
		}
		if err != nil {
			return CommunityReceipt{}, err
		}
		after := map[string]any{"action": b.Action, "revision": result.Revision}
		if decisionID != "" {
			after["decision_id"] = decisionID
		}
		return result, app.InsertAudit(ctx, tx, uid, app.AuditEvent{Action: moderate, Kind: t.kind(), Target: t.ID, Scope: t.scope(), Reason: b.Reason, After: after})
	}))
}
