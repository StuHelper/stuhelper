package groups

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type browseInput struct {
	SchoolPath
	Campus string `query:"campus" pattern:"^[a-z0-9][a-z0-9-]{0,47}$"`
	Kind   string `query:"kind" enum:"study,club,course,project,interest"`
	Q      string `query:"q" maxLength:"128"`
	Cursor string `query:"cursor" maxLength:"4096"`
	Limit  int32  `query:"limit" default:"20" minimum:"1" maximum:"100"`
}

type myGroupsInput struct {
	School string `query:"school" pattern:"^[a-z0-9][a-z0-9-]{1,47}$"`
	Cursor string `query:"cursor" maxLength:"4096"`
	Limit  int32  `query:"limit" default:"20" minimum:"1" maximum:"100"`
}

type memberListInput struct {
	app.ResourceID
	Cursor string `query:"cursor" maxLength:"4096"`
	Limit  int32  `query:"limit" default:"30" minimum:"1" maximum:"100"`
}

type requestListInput struct {
	app.ResourceID
	State  string `query:"state" enum:"pending,approved,rejected,canceled"`
	Cursor string `query:"cursor" maxLength:"4096"`
	Limit  int32  `query:"limit" default:"30" minimum:"1" maximum:"100"`
}

type inviteListInput struct {
	app.ResourceID
	Cursor string `query:"cursor" maxLength:"4096"`
	Limit  int32  `query:"limit" default:"30" minimum:"1" maximum:"100"`
}

type announcementListInput struct {
	app.ResourceID
	Cursor string `query:"cursor" maxLength:"4096"`
	Limit  int32  `query:"limit" default:"20" minimum:"1" maximum:"100"`
}

type timeCursor struct {
	At time.Time
	ID string
}

type announcementCursor struct {
	Pinned bool
	At     time.Time
	ID     string
}

type inviteCursor struct {
	AsOf   time.Time
	Active bool
	At     time.Time
	ID     string
}

var readOnlySnapshot = pgx.TxOptions{
	IsoLevel:   pgx.RepeatableRead,
	AccessMode: pgx.ReadOnly,
}

type groupFields struct {
	ID, ShortCode, School, Campus, Kind, Name, Description string
	Tags                                                   []string
	JoinMode, Visibility                                   string
	MemberLimit, MemberCount                               int32
	State, DecisionReason                                  string
	Revision                                               int32
	MyRole                                                 string
	Mine                                                   bool
	MyRequestState                                         string
	CreatedAt, UpdatedAt                                   time.Time
}

func toGroup(f groupFields) Group {
	tags := f.Tags
	if tags == nil {
		tags = []string{}
	}
	return Group{
		ID: f.ID, ShortCode: f.ShortCode, School: f.School, Campus: f.Campus, Kind: f.Kind,
		Name: f.Name, Description: f.Description, Tags: tags, JoinMode: f.JoinMode,
		Visibility: f.Visibility, MemberLimit: f.MemberLimit, MemberCount: f.MemberCount,
		State: f.State, DecisionReason: f.DecisionReason, Revision: f.Revision,
		MyRole: f.MyRole, Mine: f.Mine, MyRequestState: f.MyRequestState,
		CreatedAt: f.CreatedAt, UpdatedAt: f.UpdatedAt,
	}
}

func paginate[C any, R any, T any](rows []R, limit int, codec app.Codec[C], cursorOf func(R) C, mapRow func(R) T) ([]T, string, error) {
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	items := make([]T, len(rows))
	for i, r := range rows {
		items[i] = mapRow(r)
	}
	if !hasMore || len(rows) == 0 {
		return items, "", nil
	}
	next, err := codec.Encode(cursorOf(rows[len(rows)-1]))
	return items, next, err
}

func canReadGroup(g sqlc.GetGroupAccessInfoRow, member sqlc.GetGroupMemberRow, isActiveMember bool, uid string) bool {
	if isActiveMember && member.Role == "owner" && g.OwnerID == uid {
		return true
	}
	if g.State == "published" && g.Visibility == "school" {
		return true
	}
	return isActiveMember && (g.State == "published" || g.State == "archived")
}

// The caller has already checked visibility and the authoritative school guard.
// An active membership remains readable independently of campus admission.
func checkGroupReader(ctx context.Context, a *app.API, operation, school string, active bool) *app.Problem {
	if active {
		return nil
	}
	return a.CheckEligibility(ctx, app.EligibilityInput{
		Action: "content.enter", School: school, Principal: app.Current(ctx), Operation: operation,
	})
}

func readGroupSubresource[C any, R any, T any](
	ctx context.Context,
	a *app.API,
	opID, groupID, scope, cursor string,
	limit int32,
	requireManager bool,
	query func(*sqlc.Queries, C) ([]R, error),
	cursorOf func(R) C,
	mapRow func(R) T,
) ([]T, string, error) {
	uid := app.Current(ctx).ID
	codec := app.Codec[C]{Key: []byte(a.Config().CursorKey), MaxBytes: 256, Scope: scope}
	var pos C
	if cursor != "" {
		var err error
		if pos, err = codec.Decode(cursor); err != nil {
			return nil, "", err
		}
	}
	var items []T
	var next string
	err := pgx.BeginTxFunc(ctx, a.Pool(), readOnlySnapshot, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		g, err := q.GetGroupAccessInfo(ctx, groupID)
		if err != nil {
			return err
		}
		if prob := a.CheckGuardScope(ctx, opID, g.School); prob != nil {
			return prob
		}
		if !g.SchoolActive {
			return pgx.ErrNoRows
		}
		member, merr := q.GetGroupMember(ctx, sqlc.GetGroupMemberParams{GroupID: g.ID, UserID: uid})
		if merr != nil && !errors.Is(merr, pgx.ErrNoRows) {
			return merr
		}
		isActiveMember := merr == nil && member.Status == "active"
		if !canReadGroup(g, member, isActiveMember, uid) {
			return pgx.ErrNoRows
		}
		if requireManager {
			if g.State == "removed" {
				return pgx.ErrNoRows
			}
			if !isActiveMember || (member.Role != "owner" && member.Role != "admin") {
				return app.Forbidden()
			}
		}
		if prob := checkGroupReader(ctx, a, opID, g.School, isActiveMember); prob != nil {
			return prob
		}
		rows, err := query(q, pos)
		if err != nil {
			return err
		}
		items, next, err = paginate(rows, int(limit), codec, cursorOf, mapRow)
		return err
	})
	return items, next, err
}

func (e *Extension) registerReads(a *app.API) {
	app.Register(a, op("GET", schoolPath, "listSchoolGroups"), readPolicy, func(ctx context.Context, in *browseInput) (*out[GroupPage], error) {
		q := strings.TrimSpace(in.Q)
		words := strings.Fields(q)
		if words == nil {
			words = []string{}
		}
		codec := app.Codec[timeCursor]{
			Key:      []byte(a.Config().CursorKey),
			MaxBytes: 256,
			Scope:    fmt.Sprintf("groups.browse:%s:%s:%s:%s:%s:%d", app.Current(ctx).ID, in.School, in.Campus, in.Kind, q, in.Limit),
		}
		var pos timeCursor
		if in.Cursor != "" {
			var err error
			if pos, err = codec.Decode(in.Cursor); err != nil {
				return nil, err
			}
		}
		queries := a.Queries()
		exists, err := queries.ActiveSchoolExists(ctx, in.School)
		if err != nil {
			return reply(GroupPage{}, err)
		}
		if !exists {
			return reply(GroupPage{}, pgx.ErrNoRows)
		}
		rows, err := queries.BrowseSchoolGroups(ctx, sqlc.BrowseSchoolGroupsParams{
			Viewer:   app.Current(ctx).ID,
			School:   in.School,
			Campus:   in.Campus,
			Kind:     in.Kind,
			Query:    q,
			Words:    words,
			LastID:   pos.ID,
			LastTime: pgtype.Timestamptz{Time: pos.At, Valid: pos.ID != ""},
			PageSize: in.Limit + 1,
		})
		if err != nil {
			return reply(GroupPage{}, err)
		}
		items, next, err := paginate(rows, int(in.Limit), codec,
			func(r sqlc.BrowseSchoolGroupsRow) timeCursor { return timeCursor{At: r.UpdatedAt.Time, ID: r.ID} },
			func(r sqlc.BrowseSchoolGroupsRow) Group {
				return toGroup(groupFields{
					ID: r.ID, ShortCode: r.ShortCode, School: r.School, Campus: r.Campus, Kind: r.Kind,
					Name: r.Name, Description: r.Description, Tags: r.Tags, JoinMode: r.JoinMode,
					Visibility: r.Visibility, MemberLimit: r.MemberLimit, MemberCount: r.MemberCount,
					State: r.State, Revision: r.Revision, MyRole: r.MyRole, MyRequestState: r.MyRequestState,
					CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time,
				})
			})
		return reply(GroupPage{Items: items, NextCursor: next}, err)
	})

	app.Register(a, op("GET", "/api/v1/me/groups", "listMyGroups"), writePolicy, func(ctx context.Context, in *myGroupsInput) (*out[GroupPage], error) {
		uid := app.Current(ctx).ID
		if in.School != "" {
			if prob := a.CheckGuardScope(ctx, "listMyGroups", in.School); prob != nil {
				return nil, prob
			}
		}
		codec := app.Codec[timeCursor]{
			Key:      []byte(a.Config().CursorKey),
			MaxBytes: 256,
			Scope:    fmt.Sprintf("groups.mine:%s:%s:%d", uid, in.School, in.Limit),
		}
		var pos timeCursor
		if in.Cursor != "" {
			var err error
			if pos, err = codec.Decode(in.Cursor); err != nil {
				return nil, err
			}
		}
		rows, err := a.Queries().ListMyGroups(ctx, sqlc.ListMyGroupsParams{
			Viewer:   uid,
			School:   in.School,
			LastID:   pos.ID,
			LastTime: pgtype.Timestamptz{Time: pos.At, Valid: pos.ID != ""},
			PageSize: in.Limit + 1,
		})
		if err != nil {
			return reply(GroupPage{}, err)
		}
		items, next, err := paginate(rows, int(in.Limit), codec,
			func(r sqlc.ListMyGroupsRow) timeCursor { return timeCursor{At: r.SortTime.Time, ID: r.ID} },
			func(r sqlc.ListMyGroupsRow) Group {
				return toGroup(groupFields{
					ID: r.ID, ShortCode: r.ShortCode, School: r.School, Campus: r.Campus, Kind: r.Kind,
					Name: r.Name, Description: r.Description, Tags: r.Tags, JoinMode: r.JoinMode,
					Visibility: r.Visibility, MemberLimit: r.MemberLimit, MemberCount: r.MemberCount,
					State: r.State, DecisionReason: r.DecisionReason, Revision: r.Revision,
					MyRole: r.MyRole, Mine: r.Mine, CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time,
				})
			})
		return reply(GroupPage{Items: items, NextCursor: next}, err)
	})

	app.Register(a, op("GET", basePath+"/{short_code}", "getGroup"), writePolicy, func(ctx context.Context, in *ShortCodePath) (*out[Group], error) {
		var item Group
		err := pgx.BeginTxFunc(ctx, a.Pool(), readOnlySnapshot, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			school, serr := q.GroupSchoolByCode(ctx, in.Code)
			if serr != nil {
				return serr
			}
			if prob := a.CheckGuardScope(ctx, "getGroup", school); prob != nil {
				return prob
			}
			r, err := q.GetGroupByCode(ctx, sqlc.GetGroupByCodeParams{Viewer: app.Current(ctx).ID, Code: in.Code})
			if err != nil {
				return err
			}
			if prob := checkGroupReader(ctx, a, "getGroup", r.School, r.MyRole != ""); prob != nil {
				return prob
			}
			item = toGroup(groupFields{
				ID: r.ID, ShortCode: r.ShortCode, School: r.School, Campus: r.Campus, Kind: r.Kind,
				Name: r.Name, Description: r.Description, Tags: r.Tags, JoinMode: r.JoinMode,
				Visibility: r.Visibility, MemberLimit: r.MemberLimit, MemberCount: r.MemberCount,
				State: r.State, DecisionReason: r.DecisionReason, Revision: r.Revision,
				MyRole: r.MyRole, Mine: r.Mine, MyRequestState: r.MyRequestState,
				CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time,
			})
			return nil
		})
		return reply(item, err)
	})

	app.Register(a, op("GET", basePath+"/{id}/members", "listGroupMembers"), writePolicy, func(ctx context.Context, in *memberListInput) (*out[GroupMemberPage], error) {
		items, next, err := readGroupSubresource(ctx, a, "listGroupMembers", in.ID,
			fmt.Sprintf("groups.members:%s:%s:%d", app.Current(ctx).ID, in.ID, in.Limit), in.Cursor, in.Limit, false,
			func(q *sqlc.Queries, pos timeCursor) ([]sqlc.ListGroupMembersRow, error) {
				return q.ListGroupMembers(ctx, sqlc.ListGroupMembersParams{
					GroupID: in.ID, LastUid: pos.ID, LastJoined: pgtype.Timestamptz{Time: pos.At, Valid: pos.ID != ""}, PageSize: in.Limit + 1,
				})
			},
			func(r sqlc.ListGroupMembersRow) timeCursor { return timeCursor{At: r.JoinedAt.Time, ID: r.UserID} },
			func(r sqlc.ListGroupMembersRow) GroupMember {
				return GroupMember{UserID: r.UserID, Username: r.Username, DisplayName: r.DisplayName, AvatarURL: r.AvatarUrl, Role: r.Role, JoinedAt: r.JoinedAt.Time}
			})
		return reply(GroupMemberPage{Items: items, NextCursor: next}, err)
	})

	app.Register(a, op("GET", basePath+"/{id}/requests", "listGroupJoinRequests"), writePolicy, func(ctx context.Context, in *requestListInput) (*out[GroupJoinRequestPage], error) {
		items, next, err := readGroupSubresource(ctx, a, "listGroupJoinRequests", in.ID,
			fmt.Sprintf("groups.requests:%s:%s:%s:%d", app.Current(ctx).ID, in.ID, in.State, in.Limit), in.Cursor, in.Limit, true,
			func(q *sqlc.Queries, pos timeCursor) ([]sqlc.ListGroupJoinRequestsRow, error) {
				return q.ListGroupJoinRequests(ctx, sqlc.ListGroupJoinRequestsParams{
					GroupID: in.ID, State: in.State, LastID: pos.ID, LastTime: pgtype.Timestamptz{Time: pos.At, Valid: pos.ID != ""}, PageSize: in.Limit + 1,
				})
			},
			func(r sqlc.ListGroupJoinRequestsRow) timeCursor { return timeCursor{At: r.CreatedAt.Time, ID: r.ID} },
			func(r sqlc.ListGroupJoinRequestsRow) GroupJoinRequest {
				return GroupJoinRequest{
					ID: r.ID, ApplicantID: r.ApplicantID, Username: r.Username, DisplayName: r.DisplayName,
					AvatarURL: r.AvatarUrl, Message: r.Message, State: r.State, ReviewNote: r.ReviewNote,
					CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time,
				}
			})
		return reply(GroupJoinRequestPage{Items: items, NextCursor: next}, err)
	})

	app.Register(a, op("GET", basePath+"/{id}/invites", "listGroupInvites"), writePolicy, func(ctx context.Context, in *inviteListInput) (*out[GroupInvitePage], error) {
		items, next, err := readGroupSubresource(ctx, a, "listGroupInvites", in.ID,
			fmt.Sprintf("groups.invites.v2:%s:%s:%d", app.Current(ctx).ID, in.ID, in.Limit), in.Cursor, in.Limit, true,
			func(q *sqlc.Queries, pos inviteCursor) ([]sqlc.ListGroupInvitesRow, error) {
				return q.ListGroupInvites(ctx, sqlc.ListGroupInvitesParams{
					GroupID: in.ID, AsOf: pgtype.Timestamptz{Time: pos.AsOf, Valid: pos.ID != ""}, LastID: pos.ID, LastActive: pos.Active, LastTime: pgtype.Timestamptz{Time: pos.At, Valid: pos.ID != ""}, PageSize: in.Limit + 1,
				})
			},
			func(r sqlc.ListGroupInvitesRow) inviteCursor {
				return inviteCursor{AsOf: r.AsOf.Time, Active: r.IsActive, At: r.CreatedAt.Time, ID: r.ID}
			},
			func(r sqlc.ListGroupInvitesRow) GroupInvite {
				inv := GroupInvite{ID: r.ID, CodePrefix: r.CodePrefix, MaxUses: r.MaxUses, UsedCount: r.UsedCount, ExpiresAt: r.ExpiresAt.Time, CreatedAt: r.CreatedAt.Time}
				if r.RevokedAt.Valid {
					t := r.RevokedAt.Time
					inv.RevokedAt = &t
				}
				return inv
			})
		return reply(GroupInvitePage{Items: items, NextCursor: next}, err)
	})

	app.Register(a, op("GET", basePath+"/{id}/announcements", "listGroupAnnouncements"), writePolicy, func(ctx context.Context, in *announcementListInput) (*out[GroupAnnouncementPage], error) {
		items, next, err := readGroupSubresource(ctx, a, "listGroupAnnouncements", in.ID,
			fmt.Sprintf("groups.announcements:%s:%s:%d", app.Current(ctx).ID, in.ID, in.Limit), in.Cursor, in.Limit, false,
			func(q *sqlc.Queries, pos announcementCursor) ([]sqlc.ListGroupAnnouncementsRow, error) {
				return q.ListGroupAnnouncements(ctx, sqlc.ListGroupAnnouncementsParams{
					GroupID: in.ID, LastID: pos.ID, LastPinned: pos.Pinned, LastTime: pgtype.Timestamptz{Time: pos.At, Valid: pos.ID != ""}, PageSize: in.Limit + 1,
				})
			},
			func(r sqlc.ListGroupAnnouncementsRow) announcementCursor {
				return announcementCursor{Pinned: r.Pinned, At: r.CreatedAt.Time, ID: r.ID}
			},
			func(r sqlc.ListGroupAnnouncementsRow) GroupAnnouncement {
				return GroupAnnouncement{
					ID: r.ID, AuthorID: r.AuthorID, AuthorUsername: r.AuthorUsername, AuthorDisplayName: r.AuthorDisplayName,
					Title: r.Title, Body: r.Body, Pinned: r.Pinned, Revision: r.Revision,
					CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time,
				}
			})
		return reply(GroupAnnouncementPage{Items: items, NextCursor: next}, err)
	})
}
