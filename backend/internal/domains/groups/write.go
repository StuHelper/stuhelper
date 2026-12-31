package groups

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/StuHelper/stuhelper/backend/internal/number"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// The active-role check runs under the group lock before this state gate.
func canRevokeInvite(state, role string, owner bool) bool {
	if state == "published" {
		return role == "admin" || role == "owner"
	}
	return state != "removed" && role == "owner" && owner
}

func validGroupName(name string) bool {
	n := utf8.RuneCountInString(name)
	return n >= 2 && n <= 80
}

type CreateGroupBody struct {
	CampusID    string   `json:"campus_id,omitempty" format:"uuid"`
	Kind        string   `json:"kind" enum:"study,club,course,project,interest"`
	Name        string   `json:"name" minLength:"2" maxLength:"80"`
	Description string   `json:"description,omitempty" maxLength:"2000"`
	Tags        []string `json:"tags,omitempty" maxItems:"6" uniqueItems:"true"`
	JoinMode    string   `json:"join_mode" enum:"open,approval,invite_only"`
	Visibility  string   `json:"visibility" enum:"school,members_only"`
	MemberLimit int32    `json:"member_limit,omitempty" minimum:"2" maximum:"2000"`
}

type UpdateGroupBody struct {
	app.ExpectedRevision
	Kind        string   `json:"kind,omitempty" enum:"study,club,course,project,interest"`
	Name        string   `json:"name,omitempty" minLength:"2" maxLength:"80"`
	Description *string  `json:"description,omitempty" maxLength:"2000"`
	Tags        []string `json:"tags,omitempty" maxItems:"6" uniqueItems:"true"`
	JoinMode    string   `json:"join_mode,omitempty" enum:"open,approval,invite_only"`
	Visibility  string   `json:"visibility,omitempty" enum:"school,members_only"`
	MemberLimit int32    `json:"member_limit,omitempty" minimum:"2" maximum:"2000"`
	Archive     bool     `json:"archive,omitempty"`
}

type JoinGroupBody struct {
	Message string `json:"message,omitempty" maxLength:"300"`
}

type JoinGroupResult struct {
	Status    string `json:"status" enum:"joined,pending"`
	RequestID string `json:"request_id,omitempty"`
	GroupID   string `json:"group_id" format:"uuid"`
	ShortCode string `json:"short_code"`
}

type JoinByInviteBody struct {
	Code string `json:"code" minLength:"12" maxLength:"128"`
}

type UpdateMemberBody struct {
	Action string `json:"action" enum:"set_admin,set_member,transfer_owner,remove"`
}

type DecideRequestBody struct {
	Decision string `json:"decision" enum:"approve,reject"`
	Note     string `json:"note,omitempty" maxLength:"300"`
}

type CreateInviteBody struct {
	MaxUses     int32 `json:"max_uses,omitempty" minimum:"1" maximum:"500"`
	ExpiresDays int32 `json:"expires_days,omitempty" minimum:"1" maximum:"30"`
}

type CreateAnnouncementBody struct {
	Title  string `json:"title" minLength:"1" maxLength:"120"`
	Body   string `json:"body" minLength:"1" maxLength:"4000"`
	Pinned bool   `json:"pinned,omitempty"`
}

type ReportGroupBody struct {
	Kind     string `json:"kind" enum:"report,appeal"`
	Category string `json:"category,omitempty"`
	Reason   string `json:"reason" minLength:"1" maxLength:"500"`
}

func sanitizeTags(in []string) ([]string, error) {
	if len(in) > 6 {
		return nil, app.Invalid()
	}
	out := make([]string, 0, len(in))
	for _, raw := range in {
		tag := strings.TrimSpace(raw)
		if tag == "" || len([]rune(tag)) > 32 || slices.Contains(out, tag) {
			return nil, app.Invalid()
		}
		out = append(out, tag)
	}
	return out, nil
}

func requireGroupsEnabled(ctx context.Context, tx pgx.Tx, school string) (string, error) {
	rows, err := sqlc.New(tx).Settings(ctx, school)
	if err != nil {
		return "", err
	}
	values, err := app.ResolvePolicies(rows, school, []app.Definition{enabledSpec, modeSpec})
	if err != nil {
		return "", err
	}
	if en, _ := app.PolicyValue(values, enabledSpec); !en {
		return "", app.Forbidden()
	}
	md, _ := app.PolicyValue(values, modeSpec)
	return md, nil
}

func requireActiveRole(ctx context.Context, q *sqlc.Queries, groupID, uid string, roles ...string) (sqlc.GetGroupMemberRow, error) {
	m, err := q.GetGroupMember(ctx, sqlc.GetGroupMemberParams{GroupID: groupID, UserID: uid})
	if errors.Is(err, pgx.ErrNoRows) {
		return m, app.Forbidden()
	}
	if err != nil {
		return m, err
	}
	if m.Status != "active" || !slices.Contains(roles, m.Role) {
		return m, app.Forbidden()
	}
	return m, nil
}

func requireOwner(ctx context.Context, q *sqlc.Queries, g sqlc.LockGroupRow, uid string) error {
	if g.OwnerID != uid {
		return app.Forbidden()
	}
	_, err := requireActiveRole(ctx, q, g.ID, uid, "owner")
	return err
}

func addActiveMember(ctx context.Context, q *sqlc.Queries, groupID, uid string, cancelPending bool) error {
	if err := q.UpsertGroupMember(ctx, sqlc.UpsertGroupMemberParams{
		GroupID: groupID,
		UserID:  uid,
		Role:    "member",
	}); err != nil {
		return err
	}
	if err := q.AdjustGroupMemberCount(ctx, sqlc.AdjustGroupMemberCountParams{ID: groupID, Delta: 1}); err != nil {
		return err
	}
	if cancelPending {
		return q.CancelPendingGroupRequest(ctx, sqlc.CancelPendingGroupRequestParams{GroupID: groupID, ApplicantID: uid})
	}
	return nil
}

func lockGroupInTx(ctx context.Context, tx pgx.Tx, a *app.API, opID, groupID, uid string, policy app.UserWritePolicy) (sqlc.LockGroupRow, error) {
	if err := app.LockUserInTx(ctx, tx, uid, policy); err != nil {
		return sqlc.LockGroupRow{}, err
	}
	q := sqlc.New(tx)
	school, err := q.GroupSchoolByID(ctx, groupID)
	if err != nil {
		return sqlc.LockGroupRow{}, err
	}
	if prob := a.CheckGuardScope(ctx, opID, school); prob != nil {
		return sqlc.LockGroupRow{}, prob
	}
	return q.LockGroup(ctx, groupID)
}

func mutateGroup[T any](
	ctx context.Context,
	a *app.API,
	opID, scopePrefix, groupID, key string,
	policy app.UserWritePolicy,
	ttl time.Duration,
	req any,
	authz func(pgx.Tx, string, sqlc.LockGroupRow) error,
	fn func(pgx.Tx, string, sqlc.LockGroupRow) (T, error),
) (*out[T], error) {
	uid := app.Current(ctx).ID
	var locked sqlc.LockGroupRow
	opts := app.ReplayOptions{
		Pool:    a.Pool(),
		Scope:   "groups." + scopePrefix + ":" + uid,
		Key:     key,
		Request: req,
		TTL:     ttl,
		Authorize: func(tx pgx.Tx) error {
			var err error
			locked, err = lockGroupInTx(ctx, tx, a, opID, groupID, uid, policy)
			if err != nil {
				return err
			}
			if authz != nil {
				return authz(tx, uid, locked)
			}
			return nil
		},
	}
	return reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (T, error) {
		return fn(tx, uid, locked)
	}))
}

func (e *Extension) registerWrites(a *app.API) {
	app.Register(a, op("POST", schoolPath, "createGroup"), writePolicy, func(ctx context.Context, in *struct {
		SchoolPath
		Mutation
		Body CreateGroupBody
	}) (*out[GroupReceipt], error) {
		if prob := a.CheckEligibility(ctx, app.EligibilityInput{
			Action:    "groups.create",
			School:    in.School,
			Principal: app.Current(ctx),
			Operation: "createGroup",
		}); prob != nil {
			return nil, prob
		}
		uid := app.Current(ctx).ID
		opts := app.UserReplay(ctx, app.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "groups.create:" + uid,
			Key:     in.Key,
			Request: in,
		}, app.UserActiveOnly)
		return reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (GroupReceipt, error) {
			q := sqlc.New(tx)
			name := strings.TrimSpace(in.Body.Name)
			desc := strings.TrimSpace(in.Body.Description)
			if !validGroupName(name) {
				return GroupReceipt{}, app.Invalid()
			}
			tags, err := sanitizeTags(in.Body.Tags)
			if err != nil {
				return GroupReceipt{}, err
			}
			mode, err := requireGroupsEnabled(ctx, tx, in.School)
			if err != nil {
				return GroupReceipt{}, err
			}
			mode, err = app.ScreenContent(ctx, tx, in.School, "group_submit", mode, append([]string{name, desc}, tags...)...)
			if err != nil {
				return GroupReceipt{}, err
			}
			schoolRow, err := q.LockGroupSchool(ctx, sqlc.LockGroupSchoolParams{
				School: in.School,
				Campus: in.Body.CampusID,
			})
			if err != nil {
				return GroupReceipt{}, err
			}
			owned, err := q.CountUserOwnedGroups(ctx, uid)
			if err != nil {
				return GroupReceipt{}, err
			}
			if owned >= maxCreatedGroupsPerUser {
				return GroupReceipt{}, app.Conflict()
			}
			limit := in.Body.MemberLimit
			if limit == 0 {
				limit = 200
			}
			var rec GroupReceipt
			_, err = number.Insert(ctx, tx, "groups_short_code_key", number.ShortCode, func(sp pgx.Tx, code string) (string, error) {
				row, err := sqlc.New(sp).CreateGroup(ctx, sqlc.CreateGroupParams{
					Code:        code,
					SchoolID:    schoolRow.SchoolID,
					CampusID:    schoolRow.CampusID,
					CreatorID:   uid,
					Kind:        in.Body.Kind,
					Name:        name,
					Description: desc,
					Tags:        tags,
					JoinMode:    in.Body.JoinMode,
					Visibility:  in.Body.Visibility,
					MemberLimit: limit,
					State:       mode,
				})
				if err == nil {
					rec = GroupReceipt{ID: row.ID, Code: row.ShortCode, State: row.State, Revision: row.Revision}
				}
				return code, err
			})
			if err != nil {
				return GroupReceipt{}, err
			}
			if err := q.UpsertGroupMember(ctx, sqlc.UpsertGroupMemberParams{
				GroupID: rec.ID,
				UserID:  uid,
				Role:    "owner",
			}); err != nil {
				return GroupReceipt{}, err
			}
			if mode == "pending" {
				rec.Task, err = moderation.Enqueue(ctx, tx, sqlc.QueueTaskParams{
					Module:     "groups",
					Sid:        schoolRow.SchoolID,
					Campus:     schoolRow.CampusID,
					Target:     rec.ID,
					Kind:       "group_submit",
					Revision:   rec.Revision,
					Reporter:   uid,
					SearchText: rec.Code + " " + name + " " + desc,
				})
				if err != nil {
					return GroupReceipt{}, err
				}
			}
			return rec, nil
		}))
	})

	app.Register(a, op("PATCH", basePath+"/{id}", "updateGroup"), writePolicy, func(ctx context.Context, in *struct {
		app.ResourceID
		Mutation
		Body UpdateGroupBody
	}) (*out[GroupReceipt], error) {
		return mutateGroup(ctx, a, "updateGroup", "update:"+in.ID, in.ID, in.Key, app.UserActiveOnly, 0, []any{in, in.Body.Tags != nil},
			func(tx pgx.Tx, uid string, g sqlc.LockGroupRow) error {
				if !g.SchoolActive {
					return app.NotFound()
				}
				if err := requireOwner(ctx, sqlc.New(tx), g, uid); err != nil {
					return err
				}
				if in.Body.Archive {
					if g.State != "published" && g.State != "archived" {
						return app.Conflict()
					}
					return nil
				}
				if g.State != "published" && g.State != "pending" {
					return app.Conflict()
				}
				return nil
			},
			func(tx pgx.Tx, uid string, g sqlc.LockGroupRow) (GroupReceipt, error) {
				q := sqlc.New(tx)
				if g.Revision != in.Body.Expected {
					return GroupReceipt{}, app.Conflict()
				}
				if in.Body.Archive {
					tr, err := archivePublishedGroup(ctx, q, g)
					if err != nil {
						return GroupReceipt{}, err
					}
					return GroupReceipt{ID: g.ID, Code: g.ShortCode, State: tr.State, Revision: tr.Revision}, nil
				}
				mode, err := requireGroupsEnabled(ctx, tx, g.School)
				if err != nil {
					return GroupReceipt{}, err
				}
				name := g.Name
				if in.Body.Name != "" {
					name = strings.TrimSpace(in.Body.Name)
					if !validGroupName(name) {
						return GroupReceipt{}, app.Invalid()
					}
				}
				desc := g.Description
				if in.Body.Description != nil {
					desc = strings.TrimSpace(*in.Body.Description)
				}
				tags := g.Tags
				if in.Body.Tags != nil {
					tags, err = sanitizeTags(in.Body.Tags)
					if err != nil {
						return GroupReceipt{}, err
					}
				}
				kind := g.Kind
				if in.Body.Kind != "" {
					kind = in.Body.Kind
				}
				joinMode := g.JoinMode
				if in.Body.JoinMode != "" {
					joinMode = in.Body.JoinMode
				}
				visibility := g.Visibility
				if in.Body.Visibility != "" {
					visibility = in.Body.Visibility
				}
				limit := g.MemberLimit
				if in.Body.MemberLimit > 0 {
					if in.Body.MemberLimit < g.MemberCount {
						return GroupReceipt{}, app.Conflict()
					}
					limit = in.Body.MemberLimit
				}
				textChanged := name != g.Name || desc != g.Description || !slices.Equal(tags, g.Tags)
				if textChanged {
					mode, err = app.ScreenContent(ctx, tx, g.School, "group_submit", mode, append([]string{name, desc}, tags...)...)
					if err != nil {
						return GroupReceipt{}, err
					}
				}
				nextState := g.State
				requeue := false
				if g.State == "published" && mode == "pending" && textChanged {
					nextState = "pending"
					requeue = true
				}
				upd, err := q.UpdateGroup(ctx, sqlc.UpdateGroupParams{
					ID:          g.ID,
					Expected:    in.Body.Expected,
					Name:        name,
					Description: desc,
					Tags:        tags,
					Kind:        kind,
					JoinMode:    joinMode,
					Visibility:  visibility,
					MemberLimit: limit,
					State:       nextState,
				})
				if err != nil {
					return GroupReceipt{}, err
				}
				if joinMode != "approval" || visibility != "school" {
					if err := q.CancelAllPendingGroupRequests(ctx, g.ID); err != nil {
						return GroupReceipt{}, err
					}
				}
				rec := GroupReceipt{ID: g.ID, Code: g.ShortCode, State: upd.State, Revision: upd.Revision}
				searchText := g.ShortCode + " " + name + " " + desc
				if err := q.SyncGroupTasks(ctx, sqlc.SyncGroupTasksParams{
					TargetID:   g.ID,
					Revision:   upd.Revision,
					SearchText: searchText,
				}); err != nil {
					return GroupReceipt{}, err
				}
				if requeue {
					rec.Task, err = moderation.Enqueue(ctx, tx, sqlc.QueueTaskParams{
						Module:     "groups",
						Sid:        g.SchoolID,
						Campus:     g.CampusID,
						Target:     g.ID,
						Kind:       "group_submit",
						Revision:   upd.Revision,
						Reporter:   uid,
						SearchText: searchText,
					})
					if err != nil {
						return GroupReceipt{}, err
					}
				}
				return rec, nil
			})
	})

	app.Register(a, op("POST", basePath+"/{id}/join", "joinGroup"), writePolicy, func(ctx context.Context, in *struct {
		app.ResourceID
		Mutation
		Body JoinGroupBody
	}) (*out[JoinGroupResult], error) {
		return mutateGroup(ctx, a, "joinGroup", "join:"+in.ID, in.ID, in.Key, app.UserActiveOnly, 0, in,
			func(_ pgx.Tx, _ string, g sqlc.LockGroupRow) error {
				if !g.SchoolActive || g.State != "published" || g.Visibility != "school" {
					return app.NotFound()
				}
				if g.JoinMode == "invite_only" {
					return app.Forbidden()
				}
				if prob := a.CheckEligibility(ctx, app.EligibilityInput{
					Action:    "groups.join",
					School:    g.School,
					Principal: app.Current(ctx),
					Operation: "joinGroup",
				}); prob != nil {
					return prob
				}
				return nil
			},
			func(tx pgx.Tx, uid string, g sqlc.LockGroupRow) (JoinGroupResult, error) {
				q := sqlc.New(tx)
				if _, err := requireGroupsEnabled(ctx, tx, g.School); err != nil {
					return JoinGroupResult{}, err
				}
				member, merr := q.GetGroupMember(ctx, sqlc.GetGroupMemberParams{GroupID: g.ID, UserID: uid})
				if merr == nil && member.Status == "active" {
					return JoinGroupResult{Status: "joined", GroupID: g.ID, ShortCode: g.ShortCode}, nil
				}
				if merr != nil && !errors.Is(merr, pgx.ErrNoRows) {
					return JoinGroupResult{}, merr
				}
				if g.MemberCount >= g.MemberLimit {
					return JoinGroupResult{}, app.Conflict()
				}
				if g.JoinMode == "open" {
					if err := addActiveMember(ctx, q, g.ID, uid, true); err != nil {
						return JoinGroupResult{}, err
					}
					return JoinGroupResult{Status: "joined", GroupID: g.ID, ShortCode: g.ShortCode}, nil
				}
				reqRow, err := q.CreateGroupJoinRequest(ctx, sqlc.CreateGroupJoinRequestParams{
					GroupID:     g.ID,
					ApplicantID: uid,
					Message:     strings.TrimSpace(in.Body.Message),
				})
				if err != nil {
					return JoinGroupResult{}, err
				}
				managers, err := q.ListGroupManagers(ctx, g.ID)
				if err != nil {
					return JoinGroupResult{}, err
				}
				for _, mgr := range managers {
					if err := a.NotifyTx(ctx, tx, app.NotificationEvent{
						OwnerID:      mgr,
						ActorID:      uid,
						SourceModule: "groups",
						TargetKind:   "group",
						TargetID:     g.ID,
						TitleKey:     "groups.join_request",
						DedupKey:     "group-join-req:" + reqRow.ID + ":" + mgr,
					}); err != nil {
						return JoinGroupResult{}, err
					}
				}
				return JoinGroupResult{Status: "pending", RequestID: reqRow.ID, GroupID: g.ID, ShortCode: g.ShortCode}, nil
			})
	})

	app.Register(a, op("POST", basePath+"/join-by-invite", "joinGroupByInvite"), writePolicy, func(ctx context.Context, in *struct {
		Mutation
		Body JoinByInviteBody
	}) (*out[JoinGroupResult], error) {
		uid := app.Current(ctx).ID
		code := strings.TrimSpace(in.Body.Code)
		if code == "" {
			return nil, app.Invalid()
		}
		sum := sha256.Sum256([]byte(code))
		codeHash := sum[:]
		var lockedGroup sqlc.LockGroupRow
		opts := app.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "groups.join_invite:" + uid,
			Key:     in.Key,
			Request: codeHash,
			Authorize: func(tx pgx.Tx) error {
				if err := app.LockUserInTx(ctx, tx, uid, app.UserActiveOnly); err != nil {
					return err
				}
				q := sqlc.New(tx)
				row, err := q.GroupSchoolByInviteHash(ctx, codeHash)
				if errors.Is(err, pgx.ErrNoRows) {
					return app.NotFound()
				}
				if err != nil {
					return err
				}
				if prob := a.CheckGuardScope(ctx, "joinGroupByInvite", row.School); prob != nil {
					return prob
				}
				if prob := a.CheckEligibility(ctx, app.EligibilityInput{
					Action:    "groups.join",
					School:    row.School,
					Principal: app.Current(ctx),
					Operation: "joinGroupByInvite",
				}); prob != nil {
					return prob
				}
				// Lock core.groups BEFORE core.group_invites to match global lock order.
				lockedGroup, err = q.LockGroup(ctx, row.GroupID)
				if err != nil {
					return err
				}
				if !lockedGroup.SchoolActive || lockedGroup.State != "published" {
					return app.NotFound()
				}
				return nil
			},
		}
		return reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (JoinGroupResult, error) {
			g := lockedGroup
			q := sqlc.New(tx)
			if _, err := requireGroupsEnabled(ctx, tx, g.School); err != nil {
				return JoinGroupResult{}, err
			}
			inv, err := q.LockGroupInviteByHash(ctx, codeHash)
			if err != nil {
				return JoinGroupResult{}, err
			}
			if inv.GroupID != g.ID || inv.RevokedAt.Valid || !time.Now().Before(inv.ExpiresAt.Time) || inv.UsedCount >= inv.MaxUses {
				return JoinGroupResult{}, app.Conflict()
			}
			member, merr := q.GetGroupMember(ctx, sqlc.GetGroupMemberParams{GroupID: g.ID, UserID: uid})
			if merr == nil && member.Status == "active" {
				return JoinGroupResult{Status: "joined", GroupID: g.ID, ShortCode: g.ShortCode}, nil
			}
			if merr != nil && !errors.Is(merr, pgx.ErrNoRows) {
				return JoinGroupResult{}, merr
			}
			if g.MemberCount >= g.MemberLimit {
				return JoinGroupResult{}, app.Conflict()
			}
			inc, err := q.IncrementGroupInviteUse(ctx, inv.ID)
			if err != nil {
				return JoinGroupResult{}, err
			}
			if inc != 1 {
				return JoinGroupResult{}, app.Conflict()
			}
			if err := addActiveMember(ctx, q, g.ID, uid, true); err != nil {
				return JoinGroupResult{}, err
			}
			return JoinGroupResult{Status: "joined", GroupID: g.ID, ShortCode: g.ShortCode}, nil
		}))
	})

	app.Register(a, op("POST", basePath+"/{id}/leave", "leaveGroup"), writePolicy, func(ctx context.Context, in *struct {
		app.ResourceID
		Mutation
	}) (*out[GroupReceipt], error) {
		return mutateGroup(ctx, a, "leaveGroup", "leave:"+in.ID, in.ID, in.Key, app.UserAllowClosing, 0, in, nil,
			func(tx pgx.Tx, uid string, g sqlc.LockGroupRow) (GroupReceipt, error) {
				q := sqlc.New(tx)
				member, merr := q.GetGroupMember(ctx, sqlc.GetGroupMemberParams{GroupID: g.ID, UserID: uid})
				if errors.Is(merr, pgx.ErrNoRows) || (merr == nil && member.Status != "active") {
					return GroupReceipt{}, app.Conflict()
				}
				if merr != nil {
					return GroupReceipt{}, merr
				}
				state, rev := g.State, g.Revision
				if member.Role == "owner" {
					owners, err := q.CountGroupOwners(ctx, g.ID)
					if err != nil {
						return GroupReceipt{}, err
					}
					if owners <= 1 && g.State != "archived" {
						if g.MemberCount > 1 {
							return GroupReceipt{}, app.Conflict()
						}
						if g.State == "published" {
							tr, err := archivePublishedGroup(ctx, q, g)
							if err != nil {
								return GroupReceipt{}, err
							}
							state, rev = tr.State, tr.Revision
						} else {
							if g.State != "removed" {
								tr, err := q.TransitionGroupState(ctx, sqlc.TransitionGroupStateParams{
									ID: g.ID, State: "removed", DecisionReason: "",
								})
								if err != nil {
									return GroupReceipt{}, err
								}
								state, rev = tr.State, tr.Revision
							}
							if err := q.FailGroupTasks(ctx, sqlc.FailGroupTasksParams{TargetID: g.ID}); err != nil {
								return GroupReceipt{}, err
							}
							if err := q.CancelAllPendingGroupRequests(ctx, g.ID); err != nil {
								return GroupReceipt{}, err
							}
						}
					}
				}
				affected, err := q.RemoveGroupMember(ctx, sqlc.RemoveGroupMemberParams{
					GroupID: g.ID, UserID: uid, Status: "left",
				})
				if err != nil {
					return GroupReceipt{}, err
				}
				if affected > 0 {
					if err := q.AdjustGroupMemberCount(ctx, sqlc.AdjustGroupMemberCountParams{ID: g.ID, Delta: -1}); err != nil {
						return GroupReceipt{}, err
					}
				}
				return GroupReceipt{ID: g.ID, Code: g.ShortCode, State: state, Revision: rev}, nil
			})
	})

	app.Register(a, op("PATCH", basePath+"/{id}/members/{user_id}", "updateGroupMember"), writePolicy, func(ctx context.Context, in *struct {
		app.ResourceID
		TargetUser string `path:"user_id" format:"uuid"`
		Mutation
		Body UpdateMemberBody
	}) (*out[GroupReceipt], error) {
		targetCanonical := strings.ToLower(strings.TrimSpace(in.TargetUser))
		if strings.EqualFold(targetCanonical, app.Current(ctx).ID) {
			return nil, app.Invalid()
		}
		var actor sqlc.GetGroupMemberRow
		return mutateGroup(ctx, a, "updateGroupMember", "member:"+in.ID, in.ID, in.Key, app.UserActiveOnly, 0, []any{in.ID, targetCanonical, in.Body},
			func(tx pgx.Tx, uid string, g sqlc.LockGroupRow) error {
				if !g.SchoolActive {
					return app.NotFound()
				}
				if g.State != "published" {
					return app.Conflict()
				}
				q := sqlc.New(tx)
				var err error
				switch in.Body.Action {
				case "set_admin", "set_member":
					if g.OwnerID != uid {
						return app.Forbidden()
					}
					actor, err = requireActiveRole(ctx, q, g.ID, uid, "owner")
					return err
				case "transfer_owner", "remove":
					actor, err = requireActiveRole(ctx, q, g.ID, uid, "owner", "admin")
					return err
				default:
					return app.Invalid()
				}
			},
			func(tx pgx.Tx, uid string, g sqlc.LockGroupRow) (GroupReceipt, error) {
				q := sqlc.New(tx)
				target, terr := q.GetGroupMember(ctx, sqlc.GetGroupMemberParams{GroupID: g.ID, UserID: targetCanonical})
				if errors.Is(terr, pgx.ErrNoRows) || (terr == nil && target.Status != "active") {
					return GroupReceipt{}, app.NotFound()
				}
				if terr != nil {
					return GroupReceipt{}, terr
				}
				switch in.Body.Action {
				case "set_admin":
					if target.Role == "owner" {
						return GroupReceipt{}, app.Forbidden()
					}
					if _, err := q.UpdateGroupMemberRole(ctx, sqlc.UpdateGroupMemberRoleParams{GroupID: g.ID, UserID: targetCanonical, Role: "admin"}); err != nil {
						return GroupReceipt{}, err
					}
				case "set_member":
					if target.Role == "owner" {
						return GroupReceipt{}, app.Forbidden()
					}
					if _, err := q.UpdateGroupMemberRole(ctx, sqlc.UpdateGroupMemberRoleParams{GroupID: g.ID, UserID: targetCanonical, Role: "member"}); err != nil {
						return GroupReceipt{}, err
					}
				case "transfer_owner":
					if actor.Role != "owner" || g.OwnerID != uid {
						return GroupReceipt{}, app.Forbidden()
					}
					if target.Role == "owner" || !target.UserActive {
						return GroupReceipt{}, app.Conflict()
					}
					// Demote current owner FIRST to preserve group_members_single_owner partial unique index.
					demoted, err := q.UpdateGroupMemberRole(ctx, sqlc.UpdateGroupMemberRoleParams{GroupID: g.ID, UserID: uid, Role: "admin"})
					if err != nil {
						return GroupReceipt{}, err
					}
					if demoted != 1 {
						return GroupReceipt{}, app.Conflict()
					}
					promoted, err := q.UpdateGroupMemberRole(ctx, sqlc.UpdateGroupMemberRoleParams{GroupID: g.ID, UserID: targetCanonical, Role: "owner"})
					if err != nil {
						return GroupReceipt{}, err
					}
					if promoted != 1 {
						return GroupReceipt{}, app.Conflict()
					}
					if err := q.SetGroupOwner(ctx, sqlc.SetGroupOwnerParams{ID: g.ID, OwnerID: targetCanonical}); err != nil {
						return GroupReceipt{}, err
					}
				case "remove":
					if target.Role == "owner" || (actor.Role == "admin" && target.Role != "member") {
						return GroupReceipt{}, app.Forbidden()
					}
					affected, err := q.RemoveGroupMember(ctx, sqlc.RemoveGroupMemberParams{GroupID: g.ID, UserID: targetCanonical, Status: "removed"})
					if err != nil {
						return GroupReceipt{}, err
					}
					if affected > 0 {
						if err := q.AdjustGroupMemberCount(ctx, sqlc.AdjustGroupMemberCountParams{ID: g.ID, Delta: -1}); err != nil {
							return GroupReceipt{}, err
						}
					}
				}
				if err := a.NotifyTx(ctx, tx, app.NotificationEvent{
					OwnerID:      targetCanonical,
					ActorID:      uid,
					SourceModule: "groups",
					TargetKind:   "group",
					TargetID:     g.ID,
					TitleKey:     "groups.role_changed",
					DedupKey:     "group-role:" + g.ID + ":" + in.Key,
				}); err != nil {
					return GroupReceipt{}, err
				}
				return GroupReceipt{ID: g.ID, Code: g.ShortCode, State: g.State, Revision: g.Revision}, nil
			})
	})

	app.Register(a, op("POST", basePath+"/{id}/requests/{request_id}/decide", "decideGroupJoinRequest"), writePolicy, func(ctx context.Context, in *struct {
		app.ResourceID
		RequestID string `path:"request_id" format:"uuid"`
		Mutation
		Body DecideRequestBody
	}) (*out[JoinRequestDecisionReceipt], error) {
		return mutateGroup(ctx, a, "decideGroupJoinRequest", "decide_req:"+in.ID, in.ID, in.Key, app.UserActiveOnly, 0, in,
			func(tx pgx.Tx, uid string, g sqlc.LockGroupRow) error {
				if !g.SchoolActive {
					return app.NotFound()
				}
				if g.State != "published" {
					return app.Conflict()
				}
				_, err := requireActiveRole(ctx, sqlc.New(tx), g.ID, uid, "owner", "admin")
				return err
			},
			func(tx pgx.Tx, uid string, g sqlc.LockGroupRow) (JoinRequestDecisionReceipt, error) {
				q := sqlc.New(tx)
				reqRow, err := q.LockGroupJoinRequest(ctx, sqlc.LockGroupJoinRequestParams{ID: in.RequestID, GroupID: g.ID})
				if err != nil {
					return JoinRequestDecisionReceipt{}, err
				}
				if reqRow.State != "pending" {
					return JoinRequestDecisionReceipt{}, app.Conflict()
				}
				nextState := "rejected"
				titleKey := "groups.join_rejected"
				if in.Body.Decision == "approve" {
					if g.JoinMode != "approval" || g.Visibility != "school" {
						return JoinRequestDecisionReceipt{}, app.Conflict()
					}
					if _, err := requireGroupsEnabled(ctx, tx, g.School); err != nil {
						return JoinRequestDecisionReceipt{}, err
					}
					if !reqRow.ApplicantActive {
						return JoinRequestDecisionReceipt{}, app.Conflict()
					}
					nextState = "approved"
					titleKey = "groups.join_approved"
					existing, merr := q.GetGroupMember(ctx, sqlc.GetGroupMemberParams{GroupID: g.ID, UserID: reqRow.ApplicantID})
					alreadyActive := merr == nil && existing.Status == "active"
					if merr != nil && !errors.Is(merr, pgx.ErrNoRows) {
						return JoinRequestDecisionReceipt{}, merr
					}
					if !alreadyActive {
						if g.MemberCount >= g.MemberLimit {
							return JoinRequestDecisionReceipt{}, app.Conflict()
						}
						if err := addActiveMember(ctx, q, g.ID, reqRow.ApplicantID, false); err != nil {
							return JoinRequestDecisionReceipt{}, err
						}
					}
				}
				decided, err := q.DecideGroupJoinRequest(ctx, sqlc.DecideGroupJoinRequestParams{
					ID:         in.RequestID,
					State:      nextState,
					ReviewerID: uid,
					ReviewNote: strings.TrimSpace(in.Body.Note),
				})
				if err != nil {
					return JoinRequestDecisionReceipt{}, err
				}
				if err := a.NotifyTx(ctx, tx, app.NotificationEvent{
					OwnerID:      decided.ApplicantID,
					ActorID:      uid,
					SourceModule: "groups",
					TargetKind:   "group",
					TargetID:     g.ID,
					TitleKey:     titleKey,
					DedupKey:     "group-req-decided:" + decided.ID,
				}); err != nil {
					return JoinRequestDecisionReceipt{}, err
				}
				return JoinRequestDecisionReceipt{
					ID:          decided.ID,
					ApplicantID: decided.ApplicantID,
					State:       decided.State,
					ReviewNote:  decided.ReviewNote,
					UpdatedAt:   decided.UpdatedAt.Time,
				}, nil
			})
	})

	app.Register(a, op("POST", basePath+"/{id}/invites", "createGroupInvite"), writePolicy, func(ctx context.Context, in *struct {
		app.ResourceID
		Mutation
		Body CreateInviteBody
	}) (*out[GroupInvite], error) {
		var plainCode string
		res, err := mutateGroup(ctx, a, "createGroupInvite", "invite:"+in.ID, in.ID, in.Key, app.UserActiveOnly, 10*time.Minute, in,
			func(tx pgx.Tx, uid string, g sqlc.LockGroupRow) error {
				if !g.SchoolActive {
					return app.NotFound()
				}
				if g.State != "published" {
					return app.Conflict()
				}
				_, err := requireActiveRole(ctx, sqlc.New(tx), g.ID, uid, "owner", "admin")
				return err
			},
			func(tx pgx.Tx, uid string, g sqlc.LockGroupRow) (GroupInvite, error) {
				q := sqlc.New(tx)
				if _, err := requireGroupsEnabled(ctx, tx, g.School); err != nil {
					return GroupInvite{}, err
				}
				activeCount, err := q.CountActiveGroupInvites(ctx, g.ID)
				if err != nil {
					return GroupInvite{}, err
				}
				if activeCount >= maxActiveInvitesPerGrp {
					return GroupInvite{}, app.Conflict()
				}
				raw := make([]byte, 24)
				if _, err := rand.Read(raw); err != nil {
					return GroupInvite{}, err
				}
				code := "grp_" + base64.RawURLEncoding.EncodeToString(raw)
				sum := sha256.Sum256([]byte(code))
				maxUses := in.Body.MaxUses
				if maxUses == 0 {
					maxUses = 20
				}
				days := in.Body.ExpiresDays
				if days == 0 {
					days = 7
				}
				exp := time.Now().UTC().Add(time.Duration(days) * 24 * time.Hour)
				row, err := q.CreateGroupInvite(ctx, sqlc.CreateGroupInviteParams{
					GroupID:    g.ID,
					CreatedBy:  uid,
					CodePrefix: code[:10],
					CodeHash:   sum[:],
					MaxUses:    maxUses,
					ExpiresAt:  pgtype.Timestamptz{Time: exp, Valid: true},
				})
				if err != nil {
					return GroupInvite{}, err
				}
				plainCode = code
				return GroupInvite{
					ID:         row.ID,
					CodePrefix: row.CodePrefix,
					MaxUses:    row.MaxUses,
					UsedCount:  row.UsedCount,
					ExpiresAt:  row.ExpiresAt.Time,
					CreatedAt:  row.CreatedAt.Time,
				}, nil
			})
		if err == nil && res != nil && plainCode != "" {
			res.Body.Code = plainCode
		}
		return res, err
	})

	app.Register(a, op("DELETE", basePath+"/{id}/invites/{invite_id}", "revokeGroupInvite"), writePolicy, func(ctx context.Context, in *struct {
		app.ResourceID
		InviteID string `path:"invite_id" format:"uuid"`
	}) (*struct{}, error) {
		uid := app.Current(ctx).ID
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			g, err := lockGroupInTx(ctx, tx, a, "revokeGroupInvite", in.ID, uid, app.UserActiveOnly)
			if err != nil {
				return err
			}
			if !g.SchoolActive || g.State == "removed" {
				return app.NotFound()
			}
			q := sqlc.New(tx)
			actor, err := requireActiveRole(ctx, q, g.ID, uid, "owner", "admin")
			if err != nil {
				return err
			}
			if !canRevokeInvite(g.State, actor.Role, g.OwnerID == uid) {
				return app.NotFound()
			}
			affected, err := q.RevokeGroupInvite(ctx, sqlc.RevokeGroupInviteParams{ID: in.InviteID, GroupID: g.ID})
			if err != nil {
				return err
			}
			if affected == 0 {
				return app.NotFound()
			}
			return nil
		})
		return &struct{}{}, app.ResourceError(err)
	})

	app.Register(a, op("POST", basePath+"/{id}/announcements", "createGroupAnnouncement"), writePolicy, func(ctx context.Context, in *struct {
		app.ResourceID
		Mutation
		Body CreateAnnouncementBody
	}) (*out[GroupAnnouncement], error) {
		return mutateGroup(ctx, a, "createGroupAnnouncement", "announce:"+in.ID, in.ID, in.Key, app.UserActiveOnly, 0, in,
			func(tx pgx.Tx, uid string, g sqlc.LockGroupRow) error {
				if !g.SchoolActive {
					return app.NotFound()
				}
				if g.State != "published" {
					return app.Conflict()
				}
				_, err := requireActiveRole(ctx, sqlc.New(tx), g.ID, uid, "owner", "admin")
				return err
			},
			func(tx pgx.Tx, uid string, g sqlc.LockGroupRow) (GroupAnnouncement, error) {
				title := strings.TrimSpace(in.Body.Title)
				body := strings.TrimSpace(in.Body.Body)
				if title == "" || body == "" {
					return GroupAnnouncement{}, app.Invalid()
				}
				if _, err := requireGroupsEnabled(ctx, tx, g.School); err != nil {
					return GroupAnnouncement{}, err
				}
				q := sqlc.New(tx)
				row, err := q.CreateGroupAnnouncement(ctx, sqlc.CreateGroupAnnouncementParams{
					GroupID:  g.ID,
					AuthorID: uid,
					Title:    title,
					Body:     body,
					Pinned:   in.Body.Pinned,
				})
				if err != nil {
					return GroupAnnouncement{}, err
				}
				members, err := q.ListActiveGroupMemberIDs(ctx, g.ID)
				if err != nil {
					return GroupAnnouncement{}, err
				}
				for _, mid := range members {
					if err := a.NotifyTx(ctx, tx, app.NotificationEvent{
						OwnerID:      mid,
						ActorID:      uid,
						SourceModule: "groups",
						TargetKind:   "group",
						TargetID:     g.ID,
						TitleKey:     "groups.announcement",
						DedupKey:     "group-ann:" + row.ID + ":" + mid,
					}); err != nil {
						return GroupAnnouncement{}, err
					}
				}
				cur := app.Current(ctx)
				return GroupAnnouncement{
					ID:                row.ID,
					AuthorID:          uid,
					AuthorUsername:    cur.Username,
					AuthorDisplayName: cur.DisplayName,
					Title:             row.Title,
					Body:              row.Body,
					Pinned:            row.Pinned,
					Revision:          row.Revision,
					CreatedAt:         row.CreatedAt.Time,
					UpdatedAt:         row.UpdatedAt.Time,
				}, nil
			})
	})

	app.Register(a, op("DELETE", basePath+"/{id}/announcements/{announcement_id}", "deleteGroupAnnouncement"), writePolicy, func(ctx context.Context, in *struct {
		app.ResourceID
		AnnouncementID string `path:"announcement_id" format:"uuid"`
	}) (*struct{}, error) {
		uid := app.Current(ctx).ID
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			g, err := lockGroupInTx(ctx, tx, a, "deleteGroupAnnouncement", in.ID, uid, app.UserActiveOnly)
			if err != nil {
				return err
			}
			if !g.SchoolActive || g.State != "published" {
				return app.NotFound()
			}
			q := sqlc.New(tx)
			if _, err := requireActiveRole(ctx, q, g.ID, uid, "owner", "admin"); err != nil {
				return err
			}
			affected, err := q.DeleteGroupAnnouncement(ctx, sqlc.DeleteGroupAnnouncementParams{
				ID:      in.AnnouncementID,
				GroupID: g.ID,
			})
			if err != nil {
				return err
			}
			if affected == 0 {
				return app.NotFound()
			}
			return nil
		})
		return &struct{}{}, app.ResourceError(err)
	})

	app.Register(a, op("POST", basePath+"/{id}/report", "reportGroup"), writePolicy, func(ctx context.Context, in *struct {
		app.ResourceID
		Mutation
		Body ReportGroupBody
	}) (*out[GroupReceipt], error) {
		return mutateGroup(ctx, a, "reportGroup", "report:"+in.ID, in.ID, in.Key, app.UserActiveOnly, 0, in,
			func(tx pgx.Tx, uid string, g sqlc.LockGroupRow) error {
				if !g.SchoolActive {
					return app.NotFound()
				}
				q := sqlc.New(tx)
				if in.Body.Kind == "appeal" {
					if err := requireOwner(ctx, q, g, uid); err != nil {
						return err
					}
					if g.State != "hidden" && g.State != "removed" {
						return app.Forbidden()
					}
					return nil
				}
				if g.State != "published" {
					return app.NotFound()
				}
				if g.Visibility != "school" {
					m, merr := q.GetGroupMember(ctx, sqlc.GetGroupMemberParams{GroupID: g.ID, UserID: uid})
					if merr != nil || m.Status != "active" {
						return app.NotFound()
					}
				}
				if prob := a.CheckEligibility(ctx, app.EligibilityInput{
					Action: "report", School: g.School, Principal: app.Current(ctx), Operation: "reportGroup",
				}); prob != nil {
					return prob
				}
				return nil
			},
			func(tx pgx.Tx, uid string, g sqlc.LockGroupRow) (GroupReceipt, error) {
				reason := strings.TrimSpace(in.Body.Reason)
				if reason == "" {
					return GroupReceipt{}, app.Invalid()
				}
				if in.Body.Category != "" && moderation.CategoryCode(in.Body.Category) == "" {
					return GroupReceipt{}, app.Invalid()
				}
				kind := "group_appeal"
				if in.Body.Kind == "report" {
					if moderation.CategoryCode(in.Body.Category) == "" {
						return GroupReceipt{}, app.Invalid()
					}
					kind = "group_report"
				}
				taskID, err := moderation.Enqueue(ctx, tx, sqlc.QueueTaskParams{
					Module:     "groups",
					Sid:        g.SchoolID,
					Campus:     g.CampusID,
					Target:     g.ID,
					Kind:       kind,
					Revision:   g.Revision,
					Reporter:   uid,
					Category:   in.Body.Category,
					Reason:     reason,
					SearchText: g.ShortCode + " " + g.Name + " " + g.Description,
				})
				if errors.Is(err, moderation.ErrConflict) {
					return GroupReceipt{}, app.Conflict()
				}
				if err != nil {
					return GroupReceipt{}, err
				}
				return GroupReceipt{ID: g.ID, Code: g.ShortCode, State: g.State, Revision: g.Revision, Task: taskID}, nil
			})
	})
}
