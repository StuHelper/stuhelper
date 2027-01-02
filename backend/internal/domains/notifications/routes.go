package notifications

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Notification struct {
	ID           string                 `json:"id" format:"uuid"`
	Box          string                 `json:"box" enum:"interaction,review,verification,system"`
	Kind         string                 `json:"kind" enum:"interaction,business,security,account"`
	SourceModule string                 `json:"source_module"`
	TargetKind   string                 `json:"target_kind"`
	TargetID     *string                `json:"target_id" format:"uuid" nullable:"true"`
	TargetStatus string                 `json:"target_status" enum:"accessible,owner_only,unavailable"`
	TargetTitle  string                 `json:"target_title"`
	TargetCode   string                 `json:"target_code"`
	TitleKey     app.NotificationTitle  `json:"title_key"`
	ReasonCode   string                 `json:"reason_code"`
	Params       app.NotificationParams `json:"params"`
	ActorCount   int32                  `json:"actor_count" minimum:"1"`
	ReadAt       *time.Time             `json:"read_at" nullable:"true"`
	CreatedAt    time.Time              `json:"created_at"`
	UpdatedAt    time.Time              `json:"updated_at"`
}
type NotificationPage struct {
	Items []Notification `json:"items" nullable:"false"`
	Next  string         `json:"next_cursor,omitempty"`
}
type UnreadByBox struct {
	Interaction  int64 `json:"interaction"`
	Review       int64 `json:"review"`
	Verification int64 `json:"verification"`
	System       int64 `json:"system"`
}
type UnreadSummary struct {
	LatestUpdatedAt *time.Time  `json:"latest_updated_at,omitempty"`
	Count           int64       `json:"count"`
	ByBox           UnreadByBox `json:"by_box"`
}
type NotificationPreferences struct {
	ReplyEnabled bool  `json:"reply_enabled"`
	LikeEnabled  bool  `json:"like_enabled"`
	Revision     int32 `json:"revision"`
}
type listInput struct {
	Box        string `query:"box" enum:"interaction,review,verification,system"`
	UnreadOnly bool   `query:"unread_only"`
	Cursor     string `query:"cursor" maxLength:"4096"`
	Limit      int32  `query:"limit" default:"20" minimum:"1" maximum:"100"`
}
type position struct {
	UpdatedAt time.Time
	ID        string
}
type out[T any] struct{ Body T }

func reply[T any](v T, err error) (*out[T], error) { return &out[T]{v}, app.ResourceError(err) }

func pageIDs(ctx context.Context, q *sqlc.Queries, uid string, i *listInput, p settings, pos position) ([]pgtype.UUID, error) {
	size := i.Limit + 1
	after := pgtype.Timestamptz{Time: pos.UpdatedAt, Valid: pos.ID != ""}
	switch {
	case i.UnreadOnly && i.Box != "":
		if after.Valid {
			return q.ListUnreadNotificationIDsByBoxAfter(ctx, sqlc.ListUnreadNotificationIDsByBoxAfterParams{Uid: uid, Box: i.Box, UnreadDays: p.unread, AfterTime: after, AfterID: pos.ID, PageSize: size})
		}
		return q.ListUnreadNotificationIDsByBox(ctx, sqlc.ListUnreadNotificationIDsByBoxParams{Uid: uid, Box: i.Box, UnreadDays: p.unread, PageSize: size})
	case i.UnreadOnly:
		if after.Valid {
			return q.ListUnreadNotificationIDsAfter(ctx, sqlc.ListUnreadNotificationIDsAfterParams{Uid: uid, UnreadDays: p.unread, AfterTime: after, AfterID: pos.ID, PageSize: size})
		}
		return q.ListUnreadNotificationIDs(ctx, sqlc.ListUnreadNotificationIDsParams{Uid: uid, UnreadDays: p.unread, PageSize: size})
	case i.Box != "":
		if after.Valid {
			return q.ListNotificationIDsByBoxAfter(ctx, sqlc.ListNotificationIDsByBoxAfterParams{Uid: uid, Box: i.Box, UnreadDays: p.unread, ReadDays: p.read, AfterTime: after, AfterID: pos.ID, PageSize: size})
		}
		return q.ListNotificationIDsByBox(ctx, sqlc.ListNotificationIDsByBoxParams{Uid: uid, Box: i.Box, UnreadDays: p.unread, ReadDays: p.read, PageSize: size})
	default:
		if after.Valid {
			return q.ListNotificationIDsAfter(ctx, sqlc.ListNotificationIDsAfterParams{Uid: uid, UnreadDays: p.unread, ReadDays: p.read, AfterTime: after, AfterID: pos.ID, PageSize: size})
		}
		return q.ListNotificationIDs(ctx, sqlc.ListNotificationIDsParams{Uid: uid, UnreadDays: p.unread, ReadDays: p.read, PageSize: size})
	}
}

func list(ctx context.Context, a *app.API, i *listInput) (NotificationPage, error) {
	uid := app.Current(ctx).ID
	codec := app.Codec[position]{Key: []byte(a.Config().CursorKey), MaxBytes: 256,
		Scope: fmt.Sprintf("notifications:%s:%s:%t:%d", uid, i.Box, i.UnreadOnly, i.Limit)}
	var pos position
	var page NotificationPage
	var err error
	if i.Cursor != "" {
		if pos, err = codec.Decode(i.Cursor); err != nil {
			return page, err
		}
	}
	var rows []sqlc.ListNotificationsRow
	err = pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		p, err := policies(ctx, q)
		if err != nil {
			return err
		}
		ids, err := pageIDs(ctx, q, uid, i, p, pos)
		if err != nil || len(ids) == 0 {
			return err
		}
		rows, err = q.ListNotifications(ctx, sqlc.ListNotificationsParams{Uid: uid, Ids: ids})
		return err
	})
	if err != nil {
		return page, err
	}
	page.Items = make([]Notification, 0, len(rows))
	if len(rows) > int(i.Limit) {
		rows = rows[:i.Limit]
		last := rows[len(rows)-1]
		page.Next, err = codec.Encode(position{last.UpdatedAt.Time, last.ID})
		if err != nil {
			return page, err
		}
	}
	canView := app.CatalogTargetVisibility(ctx, a, "listNotifications")
	for _, r := range rows {
		n := Notification{ID: r.ID, Box: r.Box, Kind: r.Kind, SourceModule: r.SourceModule, TargetKind: r.TargetKind,
			TargetStatus: r.TargetStatus, TargetTitle: r.TargetTitle, TargetCode: r.TargetCode, TitleKey: app.NotificationTitle(r.TitleKey),
			ReasonCode: r.ReasonCode, ActorCount: r.ActorCount, CreatedAt: r.CreatedAt.Time, UpdatedAt: r.UpdatedAt.Time}
		if r.TargetID != "" {
			n.TargetID = &r.TargetID
		}
		if r.ReadAt.Valid {
			n.ReadAt = &r.ReadAt.Time
		}
		if n.TargetKind == "teacher_homepage" {
			// Only the live teacher projection can supply this school's slug.
			visible, err := canView(r.TargetSchool)
			if err != nil {
				return NotificationPage{}, err
			}
			if visible {
				n.Params.School = r.TargetSchool
			} else {
				n.TargetStatus, n.TargetTitle, n.TargetCode = "unavailable", "", ""
			}
		} else if err = json.Unmarshal(r.Params, &n.Params); err != nil {
			return page, err
		}
		page.Items = append(page.Items, n)
	}
	return page, nil
}
func summary(ctx context.Context, q *sqlc.Queries, uid string, days int32) (UnreadSummary, error) {
	r, err := q.NotificationUnreadCount(ctx, sqlc.NotificationUnreadCountParams{Uid: uid, UnreadDays: days})
	var latest *time.Time
	if r.LatestUpdatedAt.Valid {
		latest = &r.LatestUpdatedAt.Time
	}
	return UnreadSummary{LatestUpdatedAt: latest, Count: r.Total, ByBox: UnreadByBox{Interaction: r.Interaction, Review: r.Review, Verification: r.Verification, System: r.System}}, err
}
func preferences(ctx context.Context, q *sqlc.Queries, uid string) (NotificationPreferences, error) {
	r, err := q.NotificationPreferences(ctx, uid)
	if errors.Is(err, pgx.ErrNoRows) {
		return NotificationPreferences{ReplyEnabled: true, LikeEnabled: true}, nil
	}
	return NotificationPreferences(r), err
}

type Mutation struct {
	Key string `header:"Idempotency-Key" required:"true"`
}
type itemInput struct {
	Mutation
	app.ResourceID
}
type notificationReadAllInput struct {
	Mutation
	Body *struct {
		Box string `json:"box,omitempty" enum:"interaction,review,verification,system"`
	}
}
type notificationPreferencesInput struct {
	Mutation
	Body struct {
		ReplyEnabled bool  `json:"reply_enabled"`
		LikeEnabled  bool  `json:"like_enabled"`
		Expected     int32 `json:"expected_revision" minimum:"0"`
	}
}

func mutate[T any](ctx context.Context, a *app.API, action, key string, in any, fn func(*sqlc.Queries, string) (T, error)) (*out[T], error) {
	uid := app.Current(ctx).ID
	opts := app.UserReplay(ctx, app.ReplayOptions{Pool: a.Pool(), Scope: "notifications." + action + ":" + uid, Key: key, Request: in}, app.UserAllowClosing)
	return reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (T, error) { return fn(sqlc.New(tx), uid) }))
}

func change(ctx context.Context, a *app.API, action, key string, in any, fn func(*sqlc.Queries, string, settings) error) (*out[UnreadSummary], error) {
	uid := app.Current(ctx).ID
	var fresh *UnreadSummary
	opts := app.UserReplay(ctx, app.ReplayOptions{
		Pool: a.Pool(), Scope: "notifications." + action + ":" + uid, Key: key, Request: in,
		AuthorizeReplay: func(tx pgx.Tx, _ []byte) error {
			// The account lock also serializes deliveries. Do not reapply a
			// read-all on replay or overwrite the badge with an old snapshot.
			q := sqlc.New(tx)
			p, err := policies(ctx, q)
			if err != nil {
				return err
			}
			current, err := summary(ctx, q, uid, p.unread)
			fresh = &current
			return err
		},
	}, app.UserAllowClosing)
	result, err := app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (UnreadSummary, error) {
		q := sqlc.New(tx)
		p, err := policies(ctx, q)
		if err != nil {
			return UnreadSummary{}, err
		}
		if err = fn(q, uid, p); err != nil {
			return UnreadSummary{}, err
		}
		return summary(ctx, q, uid, p.unread)
	})
	if fresh != nil {
		result = *fresh
	}
	return reply(result, err)
}

func op(method, path, id string) app.Operation {
	return app.Operation{Method: method, Path: "/api/v1/notifications" + path, OperationID: id}
}

type RetentionSummary struct {
	Read      int32 `json:"read_days"`
	Unread    int32 `json:"unread_days"`
	Seconds   int32 `json:"aggregation_seconds"`
	Used      int64 `json:"used_bytes"`
	Quota     int64 `json:"quota_bytes"`
	Fallbacks int64 `json:"fallbacks"`
}

func (*Extension) Register(a *app.API) {
	app.Register(a, app.Operation{Method: "GET", Path: "/api/v1/admin/retention-summary", OperationID: "retentionSummary"}, app.AdminPolicy("platform.policies.read", app.ScopeGlobal), func(ctx context.Context, _ *struct{}) (*out[RetentionSummary], error) {
		if !app.CurrentSession(ctx).Allows("storage.read", app.GlobalScope) {
			return nil, app.Forbidden()
		}
		v, err := policies(ctx, a.Queries())
		if err != nil {
			return nil, err
		}
		q, err := a.Queries().HomepageQuota(ctx)
		return reply(RetentionSummary{v.read, v.unread, v.seconds, q.UsedBytes, q.QuotaBytes, q.Fallbacks}, err)
	})

	read := app.RoutePolicy{Auth: app.Member, Cache: app.CacheNoStore, Guard: app.None, Consent: app.Required}
	count := read
	count.Cache = app.CachePrivateETag
	write := read
	write.Guard = app.Protected
	app.Register(a, op("GET", "", "listNotifications"), read, func(ctx context.Context, i *listInput) (*out[NotificationPage], error) {
		return reply(list(ctx, a, i))
	})
	app.Register(a, op("GET", "/unread-count", "getNotificationUnreadCount"), count, func(ctx context.Context, _ *struct{}) (*out[UnreadSummary], error) {
		p, err := policies(ctx, a.Queries())
		if err != nil {
			return nil, err
		}
		return reply(summary(ctx, a.Queries(), app.Current(ctx).ID, p.unread))
	})
	app.Register(a, op("POST", "/{id}/read", "markNotificationRead"), write, func(ctx context.Context, i *itemInput) (*out[UnreadSummary], error) {
		return change(ctx, a, "read", i.Key, i, func(q *sqlc.Queries, uid string, p settings) error {
			n, err := q.MarkNotificationRead(ctx, sqlc.MarkNotificationReadParams{Uid: uid, ID: i.ID, ReadDays: p.read, UnreadDays: p.unread})
			if err == nil && n == 0 {
				return app.NotFound()
			}
			return err
		})
	})
	app.Register(a, op("POST", "/read-all", "markAllNotificationsRead"), write, func(ctx context.Context, i *notificationReadAllInput) (*out[UnreadSummary], error) {
		return change(ctx, a, "read-all", i.Key, i, func(q *sqlc.Queries, uid string, p settings) error {
			var box string
			if i.Body != nil {
				box = i.Body.Box
			}
			return q.MarkAllNotificationsRead(ctx, sqlc.MarkAllNotificationsReadParams{Uid: uid, Box: box, UnreadDays: p.unread})
		})
	})
	app.Register(a, op("DELETE", "/{id}", "deleteNotification"), write, func(ctx context.Context, i *itemInput) (*out[UnreadSummary], error) {
		return change(ctx, a, "delete", i.Key, i, func(q *sqlc.Queries, uid string, _ settings) error {
			n, err := q.DeleteNotification(ctx, sqlc.DeleteNotificationParams{Uid: uid, ID: i.ID})
			if err == nil && n == 0 {
				return app.NotFound()
			}
			return err
		})
	})
	app.Register(a, op("GET", "/preferences", "getNotificationPreferences"), read, func(ctx context.Context, _ *struct{}) (*out[NotificationPreferences], error) {
		return reply(preferences(ctx, a.Queries(), app.Current(ctx).ID))
	})
	app.Register(a, op("PUT", "/preferences", "updateNotificationPreferences"), write, func(ctx context.Context, i *notificationPreferencesInput) (*out[NotificationPreferences], error) {
		return mutate(ctx, a, "preferences", i.Key, i, func(q *sqlc.Queries, uid string) (NotificationPreferences, error) {
			current, err := preferences(ctx, q, uid)
			if err != nil {
				return current, err
			}
			if current.Revision != i.Body.Expected {
				return current, app.Conflict()
			}
			saved, err := q.SaveNotificationPreferences(ctx, sqlc.SaveNotificationPreferencesParams{Uid: uid, ReplyEnabled: i.Body.ReplyEnabled, LikeEnabled: i.Body.LikeEnabled})
			return NotificationPreferences(saved), err
		})
	})
}
