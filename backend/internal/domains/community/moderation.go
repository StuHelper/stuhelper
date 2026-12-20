package community

import (
	"context"
	"strings"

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
	if _, err := tx.Exec(ctx, `SELECT id FROM core.community_posts WHERE id=ANY($1::uuid[]) OR id IN (SELECT post_id FROM core.community_comments WHERE id=ANY($1::uuid[])) ORDER BY id FOR UPDATE`, ids); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "SELECT id FROM core.community_comments WHERE id=ANY($1::uuid[]) ORDER BY id FOR UPDATE", ids)
	return err
}
func (*Extension) LoadPreview(ctx context.Context, tx pgx.Tx, t moderation.Task) (moderation.Preview, error) {
	var p moderation.Preview
	var anon bool
	var tags, location, timeHint, contactHint string
	path := "/posts/"
	query := `SELECT x.title,x.body,x.state,x.short_code,x.anonymous,core.join_text(x.tags),
 coalesce(x.mutual_aid->>'location',''),coalesce(x.mutual_aid->>'time_hint',''),coalesce(x.mutual_aid->>'contact_hint','') FROM core.community_posts x `
	if strings.HasPrefix(t.ContentKind, "community_comment") {
		path = "/comments/"
		query = `SELECT '',x.body,x.state,p.short_code,x.anonymous,'','','','' FROM core.community_comments x JOIN core.community_posts p ON p.id=x.post_id `
	}
	err := tx.QueryRow(ctx, query+`JOIN core.schools s ON s.id=x.school_id LEFT JOIN core.campuses c ON c.id=x.campus_id WHERE x.id=$1 AND s.slug=$2 AND coalesce(c.slug,'')=$3`, t.TargetID, t.School, t.Campus).Scan(&p.Title, &p.Body, &p.State, &p.ShortCode, &anon, &tags, &location, &timeHint, &contactHint)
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
		rows, err := tx.Query(ctx, `SELECT m.id::text,m.mime_type,m.size_bytes FROM core.community_post_images i JOIN core.media_assets m ON m.id=i.media_asset_id WHERE post_id=$1 AND m.state='active' ORDER BY sort_order`, t.TargetID)
		if err != nil {
			return p, err
		}
		defer rows.Close()
		for rows.Next() {
			var f moderation.Attachment
			var asset string
			if err = rows.Scan(&asset, &f.MIME, &f.Size); err != nil {
				return p, err
			}
			f.Filename = asset
			f.URL = admin + path + t.TargetID + "/images/" + asset + "/preview"
			p.Attachments = append(p.Attachments, f)
		}
		return p, rows.Err()
	}
	return p, nil
}
func (t target) transition(ctx context.Context, tx pgx.Tx, state, except string) (CommunityReceipt, error) {
	if t.State == "withdrawn" {
		return CommunityReceipt{}, app.Conflict()
	}
	table := "core.community_posts"
	if t.post != "" {
		table = "core.community_comments"
		delta := 0
		if t.State == "published" {
			delta--
		}
		if state == "published" {
			delta++
		}
		if delta != 0 {
			if _, err := tx.Exec(ctx, "UPDATE core.community_posts SET comment_count=comment_count+$2 WHERE id=$1", t.post, delta); err != nil {
				return CommunityReceipt{}, err
			}
		}
	}
	_, err := tx.Exec(ctx, "UPDATE "+table+` SET state=$2,revision=revision+1,updated_at=now(),published_at=CASE WHEN $2='published' THEN coalesce(published_at,now()) ELSE published_at END WHERE id=$1`, t.ID, state)
	if err != nil {
		return CommunityReceipt{}, err
	}
	_, err = tx.Exec(ctx, `UPDATE platform.moderation_tasks SET state='failed',revision=revision+1,updated_at=now() WHERE module='community' AND target_id=$1 AND state='waiting' AND id::text<>$2`, t.ID, except)
	t.State = state
	t.Revision++
	return t.CommunityReceipt, err
}
func (e *Extension) moderateTarget(ctx context.Context, tx pgx.Tx, t target, state, except string) (CommunityReceipt, error) {
	r, err := t.transition(ctx, tx, state, except)
	if err == nil && t.post != "" && t.State != "published" && r.State == "published" {
		err = notifyComment(ctx, tx, e.notify, t)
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
	notice := app.DecisionNotice{Task: task, Decision: d, OwnerID: t.uid, TargetKind: t.kind(), Revision: t.Revision}
	state := "hidden"
	switch d.Action {
	case "approve":
		if !strings.HasSuffix(task.ContentKind, "_report") {
			state = "published"
		}
	case "reject":
		if task.ContentKind != t.kind() {
			return t.Revision, t.State, app.NotifyDecision(ctx, tx, e.notify, notice)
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
	return r.Revision, r.State, app.NotifyDecision(ctx, tx, e.notify, notice)
}

type CommunityModeration struct {
	app.ExpectedRevision
	app.ReasonInput
	Action string `json:"action" enum:"hide,remove,restore,pin,unpin,lock,unlock"`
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
				err = tx.QueryRow(ctx, "SELECT id::text,username,display_name FROM identity.users WHERE id=$1", t.uid).Scan(&who.ID, &who.Username, &who.Name)
				return app.AuditEvent{Action: reveal, Kind: t.kind(), Target: t.ID, Scope: t.scope()}, err
			})
			return reply(who, err)
		})
		app.Register(a, op("POST", base+"/moderate", "moderateCommunity"+part), app.AdminPolicy(moderate, app.ScopeResource), func(ctx context.Context, i *struct {
			app.ResourceID
			Mutation
			Body CommunityModeration
		}) (*out[CommunityReceipt], error) {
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
				var result CommunityReceipt
				var err error
				if state := map[string]string{"hide": "hidden", "remove": "removed", "restore": "published"}[b.Action]; state != "" {
					if b.Action == "restore" && t.State != "hidden" && t.State != "removed" {
						return CommunityReceipt{}, app.Conflict()
					}
					result, err = e.moderateTarget(ctx, tx, t, state, "")
					if err == nil {
						err = app.NotifyDecision(ctx, tx, e.notify, app.DecisionNotice{
							Task:     moderation.Task{Direct: true, Module: e.Module(), TargetID: t.ID},
							Decision: moderation.Decision{Action: b.Action}, OwnerID: t.uid, TargetKind: t.kind(), Revision: result.Revision})
					}
				} else {
					if comment {
						return CommunityReceipt{}, app.Invalid()
					}
					_, err = tx.Exec(ctx, `UPDATE core.community_posts SET pinned=CASE $2 WHEN 'pin' THEN true WHEN 'unpin' THEN false ELSE pinned END,
 locked=CASE $2 WHEN 'lock' THEN true WHEN 'unlock' THEN false ELSE locked END,revision=revision+1,updated_at=now() WHERE id=$1`, i.ID, b.Action)
					t.Revision++
					if err == nil {
						err = t.syncTasks(ctx, tx)
					}
					result = t.CommunityReceipt
				}
				if err != nil {
					return CommunityReceipt{}, err
				}
				return result, app.InsertAudit(ctx, tx, uid, app.AuditEvent{Action: moderate, Kind: t.kind(), Target: t.ID, Scope: t.scope(), Reason: b.Reason, After: map[string]any{"action": b.Action, "revision": result.Revision}})
			}))
		})
	}
}
