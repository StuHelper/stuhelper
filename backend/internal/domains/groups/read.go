package groups

import (
	"context"
	"errors"
	"fmt"
	"slices"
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
	Active bool
	At     time.Time
	ID     string
}

var readOnlySnapshot = pgx.TxOptions{
	IsoLevel:   pgx.RepeatableRead,
	AccessMode: pgx.ReadOnly,
}

func nonNilTags(tags []string) []string {
	if tags == nil {
		return []string{}
	}
	return tags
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

func loadReadableGroupTx(ctx context.Context, tx pgx.Tx, a *app.API, opID, groupID, uid string) (sqlc.GetGroupAccessInfoRow, sqlc.GetGroupMemberRow, bool, error) {
	q := sqlc.New(tx)
	g, err := q.GetGroupAccessInfo(ctx, groupID)
	if errors.Is(err, pgx.ErrNoRows) {
		if prob := a.CheckGuardScopeTx(ctx, tx, opID, ""); prob != nil {
			return g, sqlc.GetGroupMemberRow{}, false, prob
		}
		return g, sqlc.GetGroupMemberRow{}, false, pgx.ErrNoRows
	}
	if err != nil {
		return g, sqlc.GetGroupMemberRow{}, false, err
	}
	if prob := a.CheckGuardScopeTx(ctx, tx, opID, g.School); prob != nil {
		return g, sqlc.GetGroupMemberRow{}, false, prob
	}
	if !g.SchoolActive {
		return g, sqlc.GetGroupMemberRow{}, false, pgx.ErrNoRows
	}
	member, merr := q.GetGroupMember(ctx, sqlc.GetGroupMemberParams{GroupID: g.ID, UserID: uid})
	if merr != nil && !errors.Is(merr, pgx.ErrNoRows) {
		return g, member, false, merr
	}
	isActiveMember := merr == nil && member.Status == "active"
	return g, member, isActiveMember, nil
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
		var err error
		if in.Cursor != "" {
			if pos, err = codec.Decode(in.Cursor); err != nil {
				return nil, err
			}
		}
		var page GroupPage
		err = pgx.BeginTxFunc(ctx, a.Pool(), readOnlySnapshot, func(tx pgx.Tx) error {
			queries := sqlc.New(tx)
			exists, err := queries.ActiveSchoolExists(ctx, in.School)
			if err != nil {
				return err
			}
			if !exists {
				return pgx.ErrNoRows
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
					Revision:       r.Revision,
					MyRole:         r.MyRole,
					MyRequestState: r.MyRequestState,
					CreatedAt:      r.CreatedAt.Time,
					UpdatedAt:      r.UpdatedAt.Time,
				})
			}
			return nil
		})
		return reply(page, err)
	})

	app.Register(a, op("GET", "/api/v1/me/groups", "listMyGroups"), privateDeferred, func(ctx context.Context, in *myGroupsInput) (*out[GroupPage], error) {
		uid := app.Current(ctx).ID
		codec := app.Codec[timeCursor]{
			Key:      []byte(a.Config().CursorKey),
			MaxBytes: 256,
			Scope:    fmt.Sprintf("groups.mine:%s:%s:%d", uid, in.School, in.Limit),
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
			if prob := a.CheckGuardScopeTx(ctx, tx, "listMyGroups", in.School); prob != nil {
				return prob
			}
			rows, err := sqlc.New(tx).ListMyGroups(ctx, sqlc.ListMyGroupsParams{
				Viewer:   uid,
				School:   in.School,
				LastID:   pos.ID,
				LastTime: pgtype.Timestamptz{Time: pos.At, Valid: pos.ID != ""},
				PageSize: in.Limit + 1,
			})
			if err != nil {
				return err
			}
			pageRows := rows
			if len(pageRows) > int(in.Limit) {
				pageRows = rows[:in.Limit]
			}
			if in.School == "" && len(pageRows) > 0 {
				var schools []string
				for _, r := range pageRows {
					if !slices.Contains(schools, r.School) {
						schools = append(schools, r.School)
					}
				}
				slices.Sort(schools)
				for _, s := range schools {
					if prob := a.CheckGuardScopeTx(ctx, tx, "listMyGroups", s); prob != nil {
						return prob
					}
				}
			}
			page.Items = make([]Group, 0, min(len(rows), int(in.Limit)))
			for i, r := range rows {
				if i == int(in.Limit) {
					prev := rows[i-1]
					page.NextCursor, err = codec.Encode(timeCursor{At: prev.SortTime.Time, ID: prev.ID})
					return err
				}
				page.Items = append(page.Items, Group{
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
					MyRole:         r.MyRole,
					Mine:           r.Mine,
					CreatedAt:      r.CreatedAt.Time,
					UpdatedAt:      r.UpdatedAt.Time,
				})
			}
			return nil
		})
		return reply(page, err)
	})

	app.Register(a, op("GET", basePath+"/{short_code}", "getGroup"), privateDeferred, func(ctx context.Context, in *ShortCodePath) (*out[Group], error) {
		var item Group
		err := pgx.BeginTxFunc(ctx, a.Pool(), readOnlySnapshot, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			school, serr := q.GroupSchoolByCode(ctx, in.Code)
			if errors.Is(serr, pgx.ErrNoRows) {
				if prob := a.CheckGuardScopeTx(ctx, tx, "getGroup", ""); prob != nil {
					return prob
				}
				return pgx.ErrNoRows
			}
			if serr != nil {
				return serr
			}
			if prob := a.CheckGuardScopeTx(ctx, tx, "getGroup", school); prob != nil {
				return prob
			}
			r, err := q.GetGroupByCode(ctx, sqlc.GetGroupByCodeParams{
				Viewer: app.Current(ctx).ID,
				Code:   in.Code,
			})
			if err != nil {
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
				MyRole:         r.MyRole,
				Mine:           r.Mine,
				MyRequestState: r.MyRequestState,
				CreatedAt:      r.CreatedAt.Time,
				UpdatedAt:      r.UpdatedAt.Time,
			}
			return nil
		})
		return reply(item, err)
	})

	app.Register(a, op("GET", basePath+"/{id}/members", "listGroupMembers"), privateDeferred, func(ctx context.Context, in *memberListInput) (*out[GroupMemberPage], error) {
		uid := app.Current(ctx).ID
		codec := app.Codec[timeCursor]{
			Key:      []byte(a.Config().CursorKey),
			MaxBytes: 256,
			Scope:    fmt.Sprintf("groups.members:%s:%s:%d", uid, in.ID, in.Limit),
		}
		var pos timeCursor
		var err error
		if in.Cursor != "" {
			if pos, err = codec.Decode(in.Cursor); err != nil {
				return nil, err
			}
		}
		var page GroupMemberPage
		err = pgx.BeginTxFunc(ctx, a.Pool(), readOnlySnapshot, func(tx pgx.Tx) error {
			g, member, isActiveMember, err := loadReadableGroupTx(ctx, tx, a, "listGroupMembers", in.ID, uid)
			if err != nil {
				return err
			}
			if !canReadGroup(g, member, isActiveMember, uid) {
				return pgx.ErrNoRows
			}
			rows, err := sqlc.New(tx).ListGroupMembers(ctx, sqlc.ListGroupMembersParams{
				GroupID:    in.ID,
				LastUid:    pos.ID,
				LastJoined: pgtype.Timestamptz{Time: pos.At, Valid: pos.ID != ""},
				PageSize:   in.Limit + 1,
			})
			if err != nil {
				return err
			}
			page.Items = make([]GroupMember, 0, min(len(rows), int(in.Limit)))
			for i, r := range rows {
				if i == int(in.Limit) {
					prev := rows[i-1]
					page.NextCursor, err = codec.Encode(timeCursor{At: prev.JoinedAt.Time, ID: prev.UserID})
					return err
				}
				page.Items = append(page.Items, GroupMember{
					UserID:      r.UserID,
					Username:    r.Username,
					DisplayName: r.DisplayName,
					AvatarURL:   r.AvatarUrl,
					Role:        r.Role,
					JoinedAt:    r.JoinedAt.Time,
				})
			}
			return nil
		})
		return reply(page, err)
	})

	app.Register(a, op("GET", basePath+"/{id}/requests", "listGroupJoinRequests"), privateDeferred, func(ctx context.Context, in *requestListInput) (*out[GroupJoinRequestPage], error) {
		uid := app.Current(ctx).ID
		codec := app.Codec[timeCursor]{
			Key:      []byte(a.Config().CursorKey),
			MaxBytes: 256,
			Scope:    fmt.Sprintf("groups.requests:%s:%s:%s:%d", uid, in.ID, in.State, in.Limit),
		}
		var pos timeCursor
		var err error
		if in.Cursor != "" {
			if pos, err = codec.Decode(in.Cursor); err != nil {
				return nil, err
			}
		}
		var page GroupJoinRequestPage
		err = pgx.BeginTxFunc(ctx, a.Pool(), readOnlySnapshot, func(tx pgx.Tx) error {
			g, member, isActiveMember, err := loadReadableGroupTx(ctx, tx, a, "listGroupJoinRequests", in.ID, uid)
			if err != nil {
				return err
			}
			if g.State == "removed" || !canReadGroup(g, member, isActiveMember, uid) {
				return pgx.ErrNoRows
			}
			if !isActiveMember || (member.Role != "owner" && member.Role != "admin") {
				return app.Forbidden()
			}
			rows, err := sqlc.New(tx).ListGroupJoinRequests(ctx, sqlc.ListGroupJoinRequestsParams{
				GroupID:  in.ID,
				State:    in.State,
				LastID:   pos.ID,
				LastTime: pgtype.Timestamptz{Time: pos.At, Valid: pos.ID != ""},
				PageSize: in.Limit + 1,
			})
			if err != nil {
				return err
			}
			page.Items = make([]GroupJoinRequest, 0, min(len(rows), int(in.Limit)))
			for i, r := range rows {
				if i == int(in.Limit) {
					prev := rows[i-1]
					page.NextCursor, err = codec.Encode(timeCursor{At: prev.CreatedAt.Time, ID: prev.ID})
					return err
				}
				page.Items = append(page.Items, GroupJoinRequest{
					ID:          r.ID,
					ApplicantID: r.ApplicantID,
					Username:    r.Username,
					DisplayName: r.DisplayName,
					AvatarURL:   r.AvatarUrl,
					Message:     r.Message,
					State:       r.State,
					ReviewNote:  r.ReviewNote,
					CreatedAt:   r.CreatedAt.Time,
					UpdatedAt:   r.UpdatedAt.Time,
				})
			}
			return nil
		})
		return reply(page, err)
	})

	app.Register(a, op("GET", basePath+"/{id}/invites", "listGroupInvites"), privateDeferred, func(ctx context.Context, in *inviteListInput) (*out[GroupInvitePage], error) {
		uid := app.Current(ctx).ID
		codec := app.Codec[inviteCursor]{
			Key:      []byte(a.Config().CursorKey),
			MaxBytes: 256,
			Scope:    fmt.Sprintf("groups.invites:%s:%s:%d", uid, in.ID, in.Limit),
		}
		var pos inviteCursor
		var err error
		if in.Cursor != "" {
			if pos, err = codec.Decode(in.Cursor); err != nil {
				return nil, err
			}
		}
		var page GroupInvitePage
		err = pgx.BeginTxFunc(ctx, a.Pool(), readOnlySnapshot, func(tx pgx.Tx) error {
			g, member, isActiveMember, err := loadReadableGroupTx(ctx, tx, a, "listGroupInvites", in.ID, uid)
			if err != nil {
				return err
			}
			if g.State == "removed" || !canReadGroup(g, member, isActiveMember, uid) {
				return pgx.ErrNoRows
			}
			if !isActiveMember || (member.Role != "owner" && member.Role != "admin") {
				return app.Forbidden()
			}
			rows, err := sqlc.New(tx).ListGroupInvites(ctx, sqlc.ListGroupInvitesParams{
				GroupID:    in.ID,
				LastID:     pos.ID,
				LastActive: pos.Active,
				LastTime:   pgtype.Timestamptz{Time: pos.At, Valid: pos.ID != ""},
				PageSize:   in.Limit + 1,
			})
			if err != nil {
				return err
			}
			page.Items = make([]GroupInvite, 0, min(len(rows), int(in.Limit)))
			for i, r := range rows {
				if i == int(in.Limit) {
					prev := rows[i-1]
					page.NextCursor, err = codec.Encode(inviteCursor{Active: prev.IsActive, At: prev.CreatedAt.Time, ID: prev.ID})
					return err
				}
				inv := GroupInvite{
					ID:         r.ID,
					CodePrefix: r.CodePrefix,
					MaxUses:    r.MaxUses,
					UsedCount:  r.UsedCount,
					ExpiresAt:  r.ExpiresAt.Time,
					CreatedAt:  r.CreatedAt.Time,
				}
				if r.RevokedAt.Valid {
					t := r.RevokedAt.Time
					inv.RevokedAt = &t
				}
				page.Items = append(page.Items, inv)
			}
			return nil
		})
		return reply(page, err)
	})

	app.Register(a, op("GET", basePath+"/{id}/announcements", "listGroupAnnouncements"), privateDeferred, func(ctx context.Context, in *announcementListInput) (*out[GroupAnnouncementPage], error) {
		uid := app.Current(ctx).ID
		codec := app.Codec[announcementCursor]{
			Key:      []byte(a.Config().CursorKey),
			MaxBytes: 256,
			Scope:    fmt.Sprintf("groups.announcements:%s:%s:%d", uid, in.ID, in.Limit),
		}
		var pos announcementCursor
		var err error
		if in.Cursor != "" {
			if pos, err = codec.Decode(in.Cursor); err != nil {
				return nil, err
			}
		}
		var page GroupAnnouncementPage
		err = pgx.BeginTxFunc(ctx, a.Pool(), readOnlySnapshot, func(tx pgx.Tx) error {
			g, member, isActiveMember, err := loadReadableGroupTx(ctx, tx, a, "listGroupAnnouncements", in.ID, uid)
			if err != nil {
				return err
			}
			if !canReadGroup(g, member, isActiveMember, uid) {
				return pgx.ErrNoRows
			}
			rows, err := sqlc.New(tx).ListGroupAnnouncements(ctx, sqlc.ListGroupAnnouncementsParams{
				GroupID:    in.ID,
				LastID:     pos.ID,
				LastPinned: pos.Pinned,
				LastTime:   pgtype.Timestamptz{Time: pos.At, Valid: pos.ID != ""},
				PageSize:   in.Limit + 1,
			})
			if err != nil {
				return err
			}
			page.Items = make([]GroupAnnouncement, 0, min(len(rows), int(in.Limit)))
			for i, r := range rows {
				if i == int(in.Limit) {
					prev := rows[i-1]
					page.NextCursor, err = codec.Encode(announcementCursor{Pinned: prev.Pinned, At: prev.CreatedAt.Time, ID: prev.ID})
					return err
				}
				page.Items = append(page.Items, GroupAnnouncement{
					ID:                r.ID,
					AuthorID:          r.AuthorID,
					AuthorUsername:    r.AuthorUsername,
					AuthorDisplayName: r.AuthorDisplayName,
					Title:             r.Title,
					Body:              r.Body,
					Pinned:            r.Pinned,
					Revision:          r.Revision,
					CreatedAt:         r.CreatedAt.Time,
					UpdatedAt:         r.UpdatedAt.Time,
				})
			}
			return nil
		})
		return reply(page, err)
	})
}
