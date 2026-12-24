package groups

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func (*Extension) Module() string { return "groups" }

func (*Extension) ContentKinds() []string {
	return []string{"group_submit", "group_report", "group_appeal"}
}

func (e *Extension) KindSpecs() []moderation.KindSpec {
	actions := []string{"approve", "reject", "hide", "remove"}
	return []moderation.KindSpec{
		{Kind: "group_submit", Module: "groups", Actions: actions, BatchActions: actions, QuickApprove: "approve", QuickReject: "reject", QuickHide: "hide", ProposalMode: "none"},
		{Kind: "group_report", Module: "groups", Actions: actions, BatchActions: actions, QuickApprove: "reject", QuickReject: "hide", QuickHide: "hide", ProposalMode: "none"},
		{Kind: "group_appeal", Module: "groups", Actions: actions, BatchActions: actions, QuickApprove: "approve", QuickReject: "reject", QuickHide: "hide", ProposalMode: "none"},
	}
}

func (*Extension) LockTargets(ctx context.Context, tx pgx.Tx, ids []string) error {
	return sqlc.New(tx).LockGroups(ctx, ids)
}

func (*Extension) LoadPreview(ctx context.Context, tx pgx.Tx, t moderation.Task) (moderation.Preview, error) {
	row, err := sqlc.New(tx).PreviewGroup(ctx, sqlc.PreviewGroupParams{
		ID:     t.TargetID,
		School: t.School,
		Campus: t.Campus,
	})
	if err != nil {
		return moderation.Preview{}, app.ResourceError(err)
	}
	p := moderation.Preview{
		Title:     row.Name,
		Body:      row.Description,
		State:     row.State,
		ShortCode: row.ShortCode,
	}
	for _, f := range []moderation.Field{
		{Key: "kind", Value: row.Kind},
		{Key: "join_mode", Value: row.JoinMode},
		{Key: "visibility", Value: row.Visibility},
		{Key: "tags", Value: row.Tags},
	} {
		if f.Value != "" {
			p.Fields = append(p.Fields, f)
		}
	}
	return p, nil
}

func (e *Extension) ApplyDecision(ctx context.Context, tx pgx.Tx, t moderation.Task, d moderation.Decision) (int32, string, error) {
	q := sqlc.New(tx)
	g, err := q.LockGroup(ctx, t.TargetID)
	if err != nil {
		return 0, "", err
	}
	if g.School != t.School || g.Campus != t.Campus {
		return 0, "", app.Forbidden()
	}
	if g.Revision != t.TargetRevision {
		return 0, "", app.Conflict()
	}
	activeOwner, err := hasActiveOwner(ctx, q, g.ID, g.OwnerID)
	if err != nil {
		return 0, "", err
	}
	ownerTarget := ""
	if activeOwner {
		ownerTarget = g.OwnerID
	}
	notice := app.DecisionNotice{Task: t, Decision: d, OwnerID: ownerTarget, TargetKind: "group", Revision: g.Revision}
	nextState := "hidden"
	reason := strings.TrimSpace(d.Reason)
	switch d.Action {
	case "approve":
		if t.ContentKind != "group_report" {
			if g.State == "archived" || !activeOwner {
				return 0, "", app.Conflict()
			}
			nextState = "published"
			reason = ""
		}
	case "reject":
		if t.ContentKind != "group_submit" {
			return g.Revision, g.State, e.api.NotifyDecision(ctx, tx, notice)
		}
	case "hide":
	case "remove":
		nextState = "removed"
	default:
		return 0, "", app.Invalid()
	}
	tr, err := q.TransitionGroupState(ctx, sqlc.TransitionGroupStateParams{
		ID:             g.ID,
		State:          nextState,
		DecisionReason: reason,
	})
	if err != nil {
		return 0, "", err
	}
	if err := q.FailGroupTasks(ctx, sqlc.FailGroupTasksParams{TargetID: g.ID, ExceptID: t.ID}); err != nil {
		return 0, "", err
	}
	notice.Revision = tr.Revision
	return tr.Revision, tr.State, e.api.NotifyDecision(ctx, tx, notice)
}

type adminListInput struct {
	School  string `query:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
	Campus  string `query:"campus" pattern:"^[a-z0-9][a-z0-9-]{0,47}$"`
	GroupID string `query:"group_id" format:"uuid"`
	State   string `query:"state" enum:"pending,published,hidden,archived,removed"`
	Q       string `query:"q" maxLength:"128"`
	Cursor  string `query:"cursor" maxLength:"4096"`
	Limit   int32  `query:"limit" default:"20" minimum:"1" maximum:"100"`
	grants  []app.Grant
}

func (in *adminListInput) Restrict(grants []app.Grant, permission string) bool {
	in.grants = nil
	filter := groupScope(in.School, in.Campus, in.GroupID)
	overlap := func(a, b string) bool { return a == "*" || b == "*" || a == b }
	for _, g := range grants {
		if g.Permission != permission || !g.Valid() {
			continue
		}
		if overlap(g.School, filter.School) && overlap(g.Campus, filter.Campus) &&
			overlap(g.Module, filter.Module) && overlap(g.GroupID, filter.GroupID) {
			in.grants = append(in.grants, g)
		}
	}
	return len(in.grants) > 0
}

type grantScopeJSON struct {
	School  string `json:"school"`
	Campus  string `json:"campus"`
	GroupID string `json:"group_id"`
}

type adminModerateBody struct {
	app.ExpectedRevision
	app.ReasonInput
	Action   string `json:"action" enum:"approve,hide,restore,archive,remove"`
	Category string `json:"category,omitempty"`
}

func (e *Extension) registerAdmin(a *app.API) {
	app.Register(a, op("GET", adminPath, "listAdminGroups"), app.AdminPolicy(moderate, app.ScopeScoped), func(ctx context.Context, in *adminListInput) (*out[GroupPage], error) {
		q := strings.TrimSpace(in.Q)
		codec := app.Codec[timeCursor]{
			Key:      []byte(a.Config().CursorKey),
			MaxBytes: 256,
			Scope:    fmt.Sprintf("groups.admin:%s:%s:%s:%s:%s:%s:%d", app.Current(ctx).ID, in.School, in.Campus, in.GroupID, in.State, q, in.Limit),
		}
		var pos timeCursor
		var err error
		if in.Cursor != "" {
			if pos, err = codec.Decode(in.Cursor); err != nil {
				return nil, err
			}
		}
		var page GroupPage
		err = pgx.BeginTxFunc(ctx, a.Pool(), readOnlySnapshot, func(tx pgx.Tx) error {
			// Re-evaluate grants inside the same REPEATABLE READ snapshot as ListAdminGroups.
			session, err := app.ReadSessionInTx(ctx, tx)
			if err != nil {
				return err
			}
			if !in.Restrict(session.Grants, moderate) {
				return app.Forbidden()
			}
			tuples := make([]grantScopeJSON, len(in.grants))
			for i, g := range in.grants {
				tuples[i] = grantScopeJSON{
					School:  g.School,
					Campus:  g.Campus,
					GroupID: g.GroupID,
				}
			}
			grantsJSON, err := json.Marshal(tuples)
			if err != nil {
				return app.ServerError(ctx, 500, "listAdminGroups", err)
			}
			rows, err := sqlc.New(tx).ListAdminGroups(ctx, sqlc.ListAdminGroupsParams{
				School:      in.School,
				Campus:      in.Campus,
				GroupID:     in.GroupID,
				State:       in.State,
				Query:       q,
				GrantScopes: grantsJSON,
				LastID:      pos.ID,
				LastTime:    pgtype.Timestamptz{Time: pos.At, Valid: pos.ID != ""},
				PageSize:    in.Limit + 1,
			})
			if err != nil {
				return err
			}
			page.Items = make([]Group, 0, min(len(rows), int(in.Limit)))
			for i, r := range rows {
				if i == int(in.Limit) {
					prev := rows[i-1]
					page.NextCursor, err = codec.Encode(timeCursor{At: prev.UpdatedAt.Time, ID: prev.ID})
					return err
				}
				page.Items = append(page.Items, Group{
					ID:          r.ID,
					ShortCode:   r.ShortCode,
					School:      r.School,
					Campus:      r.Campus,
					Kind:        r.Kind,
					Name:        r.Name,
					Description: r.Description,
					Tags:        nonNilTags(r.Tags),
					JoinMode:    r.JoinMode,
					Visibility:  r.Visibility,
					MemberLimit: r.MemberLimit,
					MemberCount: r.MemberCount,
					State:       r.State,
					Revision:    r.Revision,
					CreatedAt:   r.CreatedAt.Time,
					UpdatedAt:   r.UpdatedAt.Time,
				})
			}
			return nil
		})
		return reply(page, err)
	})

	app.Register(a, op("GET", adminPath+"/{id}", "getAdminGroup"), app.AdminPolicy(moderate, app.ScopeResource), func(ctx context.Context, in *app.ResourceID) (*out[Group], error) {
		var item Group
		err := pgx.BeginTxFunc(ctx, a.Pool(), readOnlySnapshot, func(tx pgx.Tx) error {
			r, err := sqlc.New(tx).GetAdminGroup(ctx, in.ID)
			if err != nil {
				return err
			}
			// Re-verify active session and grants inside the EXACT same REPEATABLE READ snapshot.
			if _, err := app.ReadAuthorizeInTx(ctx, tx, moderate, groupScope(r.School, r.Campus, r.ID)); err != nil {
				return err
			}
			item = Group{
				ID:             r.ID,
				ShortCode:      r.ShortCode,
				School:         r.School,
				Campus:         r.Campus,
				Kind:           r.Kind,
				Name:           r.Name,
				Description:    r.Description,
				Tags:           nonNilTags(r.Tags),
				JoinMode:       r.JoinMode,
				Visibility:     r.Visibility,
				MemberLimit:    r.MemberLimit,
				MemberCount:    r.MemberCount,
				State:          r.State,
				DecisionReason: r.DecisionReason,
				Revision:       r.Revision,
				CreatedAt:      r.CreatedAt.Time,
				UpdatedAt:      r.UpdatedAt.Time,
			}
			return nil
		})
		return reply(item, err)
	})

	app.Register(a, op("POST", adminPath+"/{id}/moderate", "moderateGroup"), app.AdminPolicy(moderate, app.ScopeResource), func(ctx context.Context, in *struct {
		app.ResourceID
		Mutation
		Body adminModerateBody
	}) (*out[GroupReceipt], error) {
		uid := app.Current(ctx).ID
		reason := strings.TrimSpace(in.Body.Reason)
		if in.Body.Category != "" && moderation.CategoryCode(in.Body.Category) == "" {
			return nil, app.Invalid()
		}
		if reason == "" && !app.Current(ctx).IsSuperAdmin {
			return nil, app.Invalid()
		}
		var g sqlc.LockGroupRow
		opts := app.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "groups.admin.moderate:" + uid,
			Key:     in.Key,
			Request: in,
			Authorize: func(tx pgx.Tx) error {
				var err error
				g, err = sqlc.New(tx).LockGroup(ctx, in.ID)
				if err != nil {
					return err
				}
				_, err = app.AuthorizeInTx(ctx, tx, moderate, groupScope(g.School, g.Campus, g.ID), reason)
				return err
			},
		}
		return reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (GroupReceipt, error) {
			if g.Revision != in.Body.Expected {
				return GroupReceipt{}, app.Conflict()
			}
			q := sqlc.New(tx)
			activeOwner, err := hasActiveOwner(ctx, q, g.ID, g.OwnerID)
			if err != nil {
				return GroupReceipt{}, err
			}
			var tr sqlc.TransitionGroupStateRow
			if in.Body.Action == "archive" {
				tr, err = archivePublishedGroup(ctx, q, g)
				if err != nil {
					return GroupReceipt{}, err
				}
			} else {
				var nextState string
				storedReason := reason
				switch in.Body.Action {
				case "approve":
					if g.State != "pending" || !activeOwner {
						return GroupReceipt{}, app.Conflict()
					}
					nextState, storedReason = "published", ""
				case "restore":
					if (g.State != "hidden" && g.State != "removed") || !activeOwner {
						return GroupReceipt{}, app.Conflict()
					}
					nextState, storedReason = "published", ""
				case "hide":
					if g.State == "removed" || g.State == "hidden" {
						return GroupReceipt{}, app.Conflict()
					}
					nextState = "hidden"
				case "remove":
					if g.State == "removed" {
						return GroupReceipt{}, app.Conflict()
					}
					nextState = "removed"
				default:
					return GroupReceipt{}, app.Invalid()
				}
				tr, err = q.TransitionGroupState(ctx, sqlc.TransitionGroupStateParams{
					ID:             g.ID,
					State:          nextState,
					DecisionReason: storedReason,
				})
				if err != nil {
					return GroupReceipt{}, err
				}
				if err := q.FailGroupTasks(ctx, sqlc.FailGroupTasksParams{TargetID: g.ID}); err != nil {
					return GroupReceipt{}, err
				}
			}
			if err := app.InsertAudit(ctx, tx, uid, app.AuditEvent{
				Action: moderate,
				Kind:   "group",
				Target: g.ID,
				Scope:  groupScope(g.School, g.Campus, g.ID),
				Reason: reason,
				After: map[string]any{
					"short_code": g.ShortCode,
					"action":     in.Body.Action,
					"from_state": g.State,
					"to_state":   tr.State,
					"revision":   tr.Revision,
					"category":   in.Body.Category,
				},
			}); err != nil {
				return GroupReceipt{}, err
			}
			ownerTarget := ""
			if activeOwner {
				ownerTarget = g.OwnerID
			}
			if err := e.api.NotifyDecision(ctx, tx, app.DecisionNotice{
				Task:       moderation.Task{Direct: true, Module: "groups", TargetID: g.ID},
				Decision:   moderation.Decision{Action: in.Body.Action, Category: in.Body.Category},
				OwnerID:    ownerTarget,
				TargetKind: "group",
				Revision:   tr.Revision,
			}); err != nil {
				return GroupReceipt{}, err
			}
			return GroupReceipt{ID: g.ID, Code: g.ShortCode, State: tr.State, Revision: tr.Revision}, nil
		}))
	})
}
