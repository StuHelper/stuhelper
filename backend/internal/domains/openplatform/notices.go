package openplatform

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type DeletionNotice struct {
	ID              string     `json:"id" format:"uuid"`
	AppID           string     `json:"app_id" format:"uuid"`
	UserRef         string     `json:"user_ref"`
	Scopes          []string   `json:"scopes" nullable:"false"`
	Reason          string     `json:"reason"`
	Acknowledgement string     `json:"acknowledgement" enum:"pending,received,retention_exception,deleted"`
	AckNote         string     `json:"ack_note"`
	AcknowledgedAt  *time.Time `json:"acknowledged_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

type DeletionNoticePage struct {
	Items      []DeletionNotice `json:"items" nullable:"false"`
	NextCursor string           `json:"next_cursor,omitempty"`
}

type AcknowledgeNoticeBody struct {
	Acknowledgement string `json:"acknowledgement" enum:"received,retention_exception,deleted"`
	AckNote         string `json:"ack_note,omitempty" maxLength:"500"`
}

type NoticeQuery struct {
	Status string `query:"status" enum:"pending,received,retention_exception,deleted"`
	Cursor string `query:"cursor" maxLength:"4096"`
	Limit  int32  `query:"limit" default:"20" minimum:"1" maximum:"100"`
}

func deletionNotice(row sqlc.ListAppDeletionNoticesRow) DeletionNotice {
	item := DeletionNotice{
		ID: row.ID, AppID: row.AppID, UserRef: row.UserRef, Scopes: nonNilSlice(row.Scopes),
		Reason: row.Reason, Acknowledgement: row.Acknowledgement, AckNote: row.AckNote,
		CreatedAt: row.CreatedAt.Time,
	}
	if row.AcknowledgedAt.Valid {
		item.AcknowledgedAt = &row.AcknowledgedAt.Time
	}
	return item
}

func (e *Extension) listNotices(ctx context.Context, q *sqlc.Queries, appID string, query NoticeQuery) (DeletionNoticePage, error) {
	codec := app.Codec[appCursor]{
		Key:      []byte(e.api.Config().CursorKey),
		MaxBytes: 256,
		Scope:    timeCursorScope("open.notices", appID, query.Status, strconv.Itoa(int(query.Limit))),
	}
	var pos appCursor
	var err error
	if query.Cursor != "" {
		if pos, err = codec.Decode(query.Cursor); err != nil {
			return DeletionNoticePage{}, err
		}
	}
	rows, err := q.ListAppDeletionNotices(ctx, sqlc.ListAppDeletionNoticesParams{
		AppID: appID, Status: query.Status, LastID: pos.ID,
		LastTime: pgtype.Timestamptz{Time: pos.At, Valid: pos.ID != ""},
		PageSize: query.Limit + 1,
	})
	if err != nil {
		return DeletionNoticePage{}, err
	}
	page := DeletionNoticePage{Items: make([]DeletionNotice, 0, min(len(rows), int(query.Limit)))}
	for i, row := range rows {
		if i == int(query.Limit) {
			prev := rows[i-1]
			page.NextCursor, err = codec.Encode(appCursor{At: prev.CreatedAt.Time, ID: prev.ID})
			return page, err
		}
		page.Items = append(page.Items, deletionNotice(row))
	}
	return page, nil
}

func acknowledgeNotice(ctx context.Context, q *sqlc.Queries, appID, id string, body AcknowledgeNoticeBody) (DeletionNotice, error) {
	row, err := q.AcknowledgeDeletionNotice(ctx, sqlc.AcknowledgeDeletionNoticeParams{
		ID: id, AppID: appID, Acknowledgement: body.Acknowledgement, AckNote: strings.TrimSpace(body.AckNote),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// Preserve app isolation on guessed IDs. The conditional UPDATE above
		// decides the transition atomically, including simultaneous receipts.
		if _, err := q.GetDeletionNoticeForApp(ctx, sqlc.GetDeletionNoticeForAppParams{ID: id, AppID: appID}); err != nil {
			return DeletionNotice{}, err
		}
		return DeletionNotice{}, app.Conflict()
	}
	if err != nil {
		return DeletionNotice{}, err
	}
	return deletionNotice(sqlc.ListAppDeletionNoticesRow(row)), nil
}

func (e *Extension) registerDeletionNotices(a *app.API, member, public app.RoutePolicy) {
	app.Register(a, op("GET", "/api/v1/open/notices", "listOpenDeletionNotices"), public, func(ctx context.Context, in *struct {
		Authorization string `header:"Authorization"`
		NoticeQuery
	}) (*out[DeletionNoticePage], error) {
		var page DeletionNoticePage
		err := pgx.BeginTxFunc(ctx, a.Pool(), readOnlySnapshot, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			client, err := e.authenticateConfidentialClient(ctx, q, in.Authorization)
			if err != nil {
				return err
			}
			page, err = e.listNotices(ctx, q, client.ID, in.NoticeQuery)
			return err
		})
		return reply(page, err)
	})

	app.Register(a, op("POST", "/api/v1/open/notices/{id}/acknowledge", "acknowledgeOpenDeletionNotice"), public, func(ctx context.Context, in *struct {
		app.ResourceID
		Authorization string `header:"Authorization"`
		Body          AcknowledgeNoticeBody
	}) (*out[DeletionNotice], error) {
		var notice DeletionNotice
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			client, err := e.authenticateConfidentialClient(ctx, q, in.Authorization)
			if err != nil {
				return err
			}
			notice, err = acknowledgeNotice(ctx, q, client.ID, in.ID, in.Body)
			return err
		})
		return reply(notice, err)
	})

	// Public apps have no secret. Keep session authentication and CSRF checks
	// on member routes, including after revocation when cleanup is still due.
	const path = "/api/v1/me/developer-apps/{id}/notices"
	app.Register(a, op("GET", path, "listDeveloperAppDeletionNotices"), member, func(ctx context.Context, in *struct {
		app.ResourceID
		NoticeQuery
	}) (*out[DeletionNoticePage], error) {
		var page DeletionNoticePage
		err := pgx.BeginTxFunc(ctx, a.Pool(), readOnlySnapshot, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			client, err := q.GetOAuthAppByID(ctx, in.ID)
			if err != nil {
				return err
			}
			if client.OwnerID != app.Current(ctx).ID || client.ClientType != "public" {
				return app.Forbidden()
			}
			page, err = e.listNotices(ctx, q, client.ID, in.NoticeQuery)
			return err
		})
		return reply(page, err)
	})

	app.Register(a, op("POST", path+"/{notice_id}/acknowledge", "acknowledgeDeveloperAppDeletionNotice"), member, func(ctx context.Context, in *struct {
		app.ResourceID
		NoticeID string `path:"notice_id" format:"uuid"`
		Body     AcknowledgeNoticeBody
	}) (*out[DeletionNotice], error) {
		var notice DeletionNotice
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			client, err := lockOwnedApp(ctx, tx, app.Current(ctx).ID, in.ID, app.UserAllowClosing)
			if err != nil {
				return err
			}
			if client.ClientType != "public" {
				return app.Forbidden()
			}
			notice, err = acknowledgeNotice(ctx, sqlc.New(tx), client.ID, in.NoticeID, in.Body)
			return err
		})
		return reply(notice, err)
	})
}
