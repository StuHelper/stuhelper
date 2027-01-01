package feedback

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/attachment"
	"github.com/StuHelper/stuhelper/backend/internal/number"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
)

const (
	readPermission   = "feedback.read"
	managePermission = "feedback.manage"
)

type Extension struct {
	Storage objectstore.Store
}

func (*Extension) Capability() string { return "feedback" }

type out[T any] struct{ Body T }

func reply[T any](v T, err error) (*out[T], error) { return &out[T]{v}, app.ResourceError(err) }

func op(method, path, id string) app.Operation {
	return app.Operation{Method: method, Path: path, OperationID: id}
}

type FeedbackAttachment struct {
	ID        string    `json:"id" format:"uuid"`
	MessageID string    `json:"message_id" format:"uuid"`
	Filename  string    `json:"filename"`
	MimeType  string    `json:"mime_type"`
	SizeBytes int64     `json:"size_bytes"`
	Status    string    `json:"status" enum:"stored,rejected"`
	CreatedAt time.Time `json:"created_at"`
}

type FeedbackMessage struct {
	ID            string               `json:"id" format:"uuid"`
	Direction     string               `json:"direction" enum:"inbound,outbound"`
	AuthorName    string               `json:"author_name"`
	Body          string               `json:"body"`
	DeliveryState string               `json:"delivery_state" enum:"delivered,sending,sent,failed,unknown"`
	Attachments   []FeedbackAttachment `json:"attachments" nullable:"false"`
	CreatedAt     time.Time            `json:"created_at"`
}

type MemberFeedbackTicket struct {
	ID         string     `json:"id" format:"uuid"`
	TicketNo   string     `json:"ticket_no"`
	Source     string     `json:"source" enum:"web,email"`
	Category   string     `json:"category" enum:"general,bug,suggestion,appeal,abuse,other"`
	Subject    string     `json:"subject"`
	State      string     `json:"state" enum:"new,processing,resolved,spam"`
	Revision   int32      `json:"revision"`
	ReceivedAt time.Time  `json:"received_at"`
	ClosedAt   *time.Time `json:"closed_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

type MemberFeedbackDetail struct {
	MemberFeedbackTicket
	Messages []FeedbackMessage `json:"messages" nullable:"false"`
}

type MemberFeedbackPage struct {
	Items      []MemberFeedbackTicket `json:"items" nullable:"false"`
	NextCursor string                 `json:"next_cursor,omitempty"`
}

type AdminFeedbackTicket struct {
	MemberFeedbackTicket
	ReporterID        string `json:"reporter_id,omitempty"`
	ReporterUsername  string `json:"reporter_username,omitempty"`
	SenderEmail       string `json:"sender_email,omitempty"`
	ExternalMessageID string `json:"external_message_id,omitempty"`
	AuthResults       string `json:"auth_results,omitempty"`
	Suspicious        bool   `json:"suspicious"`
	AssigneeID        string `json:"assignee_id,omitempty"`
	AssigneeUsername  string `json:"assignee_username,omitempty"`
	RelatedTaskID     string `json:"related_task_id,omitempty"`
	InternalNote      string `json:"internal_note,omitempty"`
}

type AdminFeedbackDetail struct {
	AdminFeedbackTicket
	Messages []FeedbackMessage `json:"messages" nullable:"false"`
}

type AdminFeedbackPage struct {
	Items      []AdminFeedbackTicket `json:"items" nullable:"false"`
	NextCursor string                `json:"next_cursor,omitempty"`
}

type timeCursor struct {
	At time.Time
	ID string
}

func loadMessagesWithAttachments(ctx context.Context, q *sqlc.Queries, ticketID string) ([]FeedbackMessage, error) {
	msgRows, err := q.ListFeedbackMessages(ctx, ticketID)
	if err != nil {
		return nil, err
	}
	attRows, err := q.ListFeedbackAttachments(ctx, ticketID)
	if err != nil {
		return nil, err
	}
	byMsg := map[string][]FeedbackAttachment{}
	for _, a := range attRows {
		byMsg[a.MessageID] = append(byMsg[a.MessageID], FeedbackAttachment{
			ID:        a.ID,
			MessageID: a.MessageID,
			Filename:  a.Filename,
			MimeType:  a.MimeType,
			SizeBytes: a.SizeBytes,
			Status:    a.Status,
			CreatedAt: a.CreatedAt.Time,
		})
	}
	msgs := make([]FeedbackMessage, 0, len(msgRows))
	for _, m := range msgRows {
		atts := byMsg[m.ID]
		if atts == nil {
			atts = []FeedbackAttachment{}
		}
		msgs = append(msgs, FeedbackMessage{
			ID:            m.ID,
			Direction:     m.Direction,
			AuthorName:    m.AuthorName,
			Body:          m.Body,
			DeliveryState: m.DeliveryState,
			Attachments:   atts,
			CreatedAt:     m.CreatedAt.Time,
		})
	}
	return msgs, nil
}

func bindAttachmentsTx(ctx context.Context, tx pgx.Tx, uid, ticketID, messageID string, assetIDs []string) error {
	if len(assetIDs) == 0 {
		return nil
	}
	if len(assetIDs) > 5 {
		return app.Invalid()
	}
	sorted := slices.Clone(assetIDs)
	slices.Sort(sorted)
	if len(slices.Compact(sorted)) != len(assetIDs) {
		return app.Invalid()
	}
	q := sqlc.New(tx)
	for _, id := range sorted {
		asset, err := q.LockFeedbackAttachmentAsset(ctx, sqlc.LockFeedbackAttachmentAssetParams{ID: id, Uid: uid})
		if err != nil {
			return err
		}
		if err := q.ActivateFeedbackAttachmentAsset(ctx, sqlc.ActivateFeedbackAttachmentAssetParams{TicketID: ticketID, ID: asset.ID}); err != nil {
			return err
		}
		if _, err := q.InsertFeedbackAttachment(ctx, sqlc.InsertFeedbackAttachmentParams{
			TicketID:     ticketID,
			MessageID:    messageID,
			MediaAssetID: asset.ID,
			Filename:     asset.Filename,
			MimeType:     asset.MimeType,
			SizeBytes:    asset.SizeBytes,
			Status:       "stored",
		}); err != nil {
			return err
		}
	}
	return nil
}

func (e *Extension) ingestEmail(ctx context.Context, a *app.API, in app.FeedbackEmailInbound) (string, bool, error) {
	sender := strings.TrimSpace(in.SenderEmail)
	subject := strings.TrimSpace(in.Subject)
	body := strings.TrimSpace(in.Body)
	if sender == "" || subject == "" || body == "" {
		return "", false, app.Invalid()
	}
	cat := in.Category
	if cat == "" {
		cat = "general"
	}
	var ticketID string
	var created bool
	err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
		q := sqlc.New(tx)
		if in.DedupeKey != "" {
			if err := q.LockReplayKey(ctx, "feedback.ingest:"+in.DedupeKey); err != nil {
				return err
			}
			if existing, err := q.GetFeedbackTicketByDedupeKey(ctx, in.DedupeKey); err == nil {
				ticketID = existing
				return nil
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		var recv pgtype.Timestamptz
		if !in.ReceivedAt.IsZero() {
			recv = pgtype.Timestamptz{Time: in.ReceivedAt, Valid: true}
		}
		id, err := number.Insert(ctx, tx, "feedback_tickets_ticket_no_key", number.FeedbackTicket, func(sp pgx.Tx, no string) (string, error) {
			return sqlc.New(sp).CreateFeedbackTicket(ctx, sqlc.CreateFeedbackTicketParams{
				TicketNo:          no,
				Source:            "email",
				DedupeKey:         in.DedupeKey,
				SenderEmail:       sender,
				ExternalMessageID: in.ExternalMessageID,
				AuthResults:       in.AuthResults,
				Suspicious:        in.Suspicious,
				Category:          cat,
				Subject:           subject,
				State:             "new",
				ReceivedAt:        recv,
			})
		})
		if err != nil {
			return err
		}
		msg, err := q.InsertFeedbackMessage(ctx, sqlc.InsertFeedbackMessageParams{
			TicketID:      id,
			Direction:     "inbound",
			Body:          body,
			DeliveryState: "delivered",
		})
		if err != nil {
			return err
		}
		attachmentIDs := make([]string, 0, len(in.Attachments))
		for _, att := range in.Attachments {
			status := "stored"
			if att.Rejected {
				status = "rejected"
			}
			attachment, err := q.InsertFeedbackAttachment(ctx, sqlc.InsertFeedbackAttachmentParams{
				TicketID:  id,
				MessageID: msg.ID,
				Filename:  att.Filename,
				MimeType:  att.MimeType,
				SizeBytes: int64(len(att.Content)),
				Status:    status,
			})
			if err != nil {
				return err
			}
			attachmentIDs = append(attachmentIDs, attachment.ID)
		}
		if in.PersistInTx != nil {
			if err := in.PersistInTx(ctx, tx, id, msg.ID, attachmentIDs); err != nil {
				return err
			}
		}
		ticketID = id
		created = true
		return nil
	})
	if err != nil {
		return "", false, err
	}
	return ticketID, created, nil
}

func (e *Extension) Register(a *app.API) {
	a.RegisterFeedbackIngester(e.ingestEmail)

	memberRead := app.RoutePolicy{Auth: app.Member, Cache: app.CacheNoStore, Guard: app.None, Consent: app.Required}
	memberWrite := app.RoutePolicy{Auth: app.Member, Cache: app.CacheNoStore, Guard: app.Protected, Consent: app.Required}
	adminRead := app.AdminPolicy(readPermission, app.ScopeGlobal)
	adminManage := app.AdminPolicy(managePermission, app.ScopeGlobal)

	// --- Member Routes ---
	app.Register(a, op("POST", "/api/v1/feedback/tickets", "createFeedbackTicket"), memberWrite, func(ctx context.Context, in *struct {
		Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
		Body struct {
			Category      string   `json:"category" enum:"general,bug,suggestion,appeal,abuse,other"`
			Subject       string   `json:"subject" minLength:"1" maxLength:"200"`
			Body          string   `json:"body" minLength:"1" maxLength:"20000"`
			MediaAssetIDs []string `json:"media_asset_ids,omitempty" maxItems:"5" uniqueItems:"true"`
		}
	}) (*out[MemberFeedbackDetail], error) {
		subject := strings.TrimSpace(in.Body.Subject)
		body := strings.TrimSpace(in.Body.Body)
		if subject == "" || body == "" {
			return nil, app.Invalid()
		}
		uid := app.Current(ctx).ID
		opts := app.UserReplay(ctx, app.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "feedback.create:" + uid,
			Key:     in.Key,
			Request: in,
		}, app.UserActiveOnly)
		return reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (MemberFeedbackDetail, error) {
			id, err := number.Insert(ctx, tx, "feedback_tickets_ticket_no_key", number.FeedbackTicket, func(sp pgx.Tx, no string) (string, error) {
				return sqlc.New(sp).CreateFeedbackTicket(ctx, sqlc.CreateFeedbackTicketParams{
					TicketNo:   no,
					Source:     "web",
					ReporterID: uid,
					Category:   in.Body.Category,
					Subject:    subject,
					State:      "new",
				})
			})
			if err != nil {
				return MemberFeedbackDetail{}, err
			}
			q := sqlc.New(tx)
			msg, err := q.InsertFeedbackMessage(ctx, sqlc.InsertFeedbackMessageParams{
				TicketID:      id,
				Direction:     "inbound",
				AuthorID:      uid,
				Body:          body,
				DeliveryState: "delivered",
			})
			if err != nil {
				return MemberFeedbackDetail{}, err
			}
			if err := bindAttachmentsTx(ctx, tx, uid, id, msg.ID, in.Body.MediaAssetIDs); err != nil {
				return MemberFeedbackDetail{}, err
			}
			t, err := q.GetMyFeedbackTicket(ctx, sqlc.GetMyFeedbackTicketParams{ID: id, Uid: uid})
			if err != nil {
				return MemberFeedbackDetail{}, err
			}
			msgs, err := loadMessagesWithAttachments(ctx, q, id)
			if err != nil {
				return MemberFeedbackDetail{}, err
			}
			return MemberFeedbackDetail{
				MemberFeedbackTicket: toMemberTicket(t),
				Messages:             msgs,
			}, nil
		}))
	})

	app.Register(a, op("GET", "/api/v1/me/feedback/tickets", "listMyFeedbackTickets"), memberRead, func(ctx context.Context, in *struct {
		Cursor string `query:"cursor" maxLength:"4096"`
		Limit  int32  `query:"limit" default:"20" minimum:"1" maximum:"100"`
	}) (*out[MemberFeedbackPage], error) {
		uid := app.Current(ctx).ID
		codec := app.Codec[timeCursor]{
			Key:      []byte(a.Config().CursorKey),
			MaxBytes: 256,
			Scope:    fmt.Sprintf("feedback.mine:%s:%d", uid, in.Limit),
		}
		var pos timeCursor
		var err error
		if in.Cursor != "" {
			if pos, err = codec.Decode(in.Cursor); err != nil {
				return nil, err
			}
		}
		rows, err := a.Queries().ListMyFeedbackTickets(ctx, sqlc.ListMyFeedbackTicketsParams{
			Uid:      uid,
			LastID:   pos.ID,
			LastTime: pgtype.Timestamptz{Time: pos.At, Valid: pos.ID != ""},
			PageSize: in.Limit + 1,
		})
		if err != nil {
			return nil, app.ResourceError(err)
		}
		page := MemberFeedbackPage{Items: make([]MemberFeedbackTicket, 0, min(len(rows), int(in.Limit)))}
		for i, r := range rows {
			if i == int(in.Limit) {
				prev := rows[i-1]
				page.NextCursor, err = codec.Encode(timeCursor{At: prev.CreatedAt.Time, ID: prev.ID})
				return reply(page, err)
			}
			page.Items = append(page.Items, toMemberTicket(sqlc.GetMyFeedbackTicketRow(r)))
		}
		return reply(page, nil)
	})

	app.Register(a, op("GET", "/api/v1/me/feedback/tickets/{id}", "getMyFeedbackTicket"), memberRead, func(ctx context.Context, in *app.ResourceID) (*out[MemberFeedbackDetail], error) {
		var detail MemberFeedbackDetail
		err := pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			t, err := q.GetMyFeedbackTicket(ctx, sqlc.GetMyFeedbackTicketParams{ID: in.ID, Uid: app.Current(ctx).ID})
			if err != nil {
				return err
			}
			detail.MemberFeedbackTicket = toMemberTicket(t)
			detail.Messages, err = loadMessagesWithAttachments(ctx, q, t.ID)
			return err
		})
		return reply(detail, err)
	})

	app.Register(a, op("POST", "/api/v1/me/feedback/tickets/{id}/messages", "appendMyFeedbackMessage"), memberWrite, func(ctx context.Context, in *struct {
		app.ResourceID
		Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
		Body struct {
			Body          string   `json:"body" minLength:"1" maxLength:"20000"`
			MediaAssetIDs []string `json:"media_asset_ids,omitempty" maxItems:"5" uniqueItems:"true"`
		}
	}) (*out[FeedbackMessage], error) {
		body := strings.TrimSpace(in.Body.Body)
		if body == "" {
			return nil, app.Invalid()
		}
		uid := app.Current(ctx).ID
		opts := app.UserReplay(ctx, app.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "feedback.member.msg:" + in.ID + ":" + uid,
			Key:     in.Key,
			Request: in,
		}, app.UserActiveOnly)
		return reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (FeedbackMessage, error) {
			q := sqlc.New(tx)
			ticket, err := q.LockFeedbackTicket(ctx, in.ID)
			if err != nil {
				return FeedbackMessage{}, err
			}
			if ticket.ReporterID != uid {
				return FeedbackMessage{}, app.NotFound()
			}
			if ticket.State == "resolved" || ticket.State == "spam" {
				return FeedbackMessage{}, app.Conflict()
			}
			msg, err := q.InsertFeedbackMessage(ctx, sqlc.InsertFeedbackMessageParams{
				TicketID:      ticket.ID,
				Direction:     "inbound",
				AuthorID:      uid,
				Body:          body,
				DeliveryState: "delivered",
			})
			if err != nil {
				return FeedbackMessage{}, err
			}
			if err := bindAttachmentsTx(ctx, tx, uid, ticket.ID, msg.ID, in.Body.MediaAssetIDs); err != nil {
				return FeedbackMessage{}, err
			}
			// A reporter's follow-up changes activity, not staff acceptance.
			if err := q.TouchMemberFeedbackTicket(ctx, ticket.ID); err != nil {
				return FeedbackMessage{}, err
			}
			attachments := []FeedbackAttachment{}
			if len(in.Body.MediaAssetIDs) > 0 {
				rows, err := q.ListFeedbackAttachments(ctx, ticket.ID)
				if err != nil {
					return FeedbackMessage{}, err
				}
				for _, a := range rows {
					if a.MessageID == msg.ID {
						attachments = append(attachments, FeedbackAttachment{ID: a.ID, MessageID: a.MessageID, Filename: a.Filename, MimeType: a.MimeType, SizeBytes: a.SizeBytes, Status: a.Status, CreatedAt: a.CreatedAt.Time})
					}
				}
			}
			return FeedbackMessage{
				ID:            msg.ID,
				Direction:     msg.Direction,
				AuthorName:    app.Current(ctx).DisplayName,
				Body:          msg.Body,
				DeliveryState: msg.DeliveryState,
				Attachments:   attachments,
				CreatedAt:     msg.CreatedAt.Time,
			}, nil
		}))
	})

	// --- Admin Routes ---
	const adminBase = "/api/v1/admin/feedback/tickets"

	app.Register(a, op("GET", adminBase, "listAdminFeedbackTickets"), adminRead, func(ctx context.Context, in *struct {
		State      string `query:"state" enum:"new,processing,resolved,spam,open"`
		Source     string `query:"source" enum:"web,email"`
		AssigneeID string `query:"assignee_id" format:"uuid"`
		Suspicious bool   `query:"suspicious"`
		Q          string `query:"q" maxLength:"160"`
		Cursor     string `query:"cursor" maxLength:"4096"`
		Limit      int32  `query:"limit" default:"30" minimum:"1" maximum:"100"`
	}) (*out[AdminFeedbackPage], error) {
		qText := strings.TrimSpace(in.Q)
		codec := app.Codec[timeCursor]{
			Key:      []byte(a.Config().CursorKey),
			MaxBytes: 256,
			Scope:    fmt.Sprintf("feedback.admin:%s:%s:%s:%s:%t:%s:%d", app.Current(ctx).ID, in.State, in.Source, in.AssigneeID, in.Suspicious, qText, in.Limit),
		}
		var pos timeCursor
		var err error
		if in.Cursor != "" {
			if pos, err = codec.Decode(in.Cursor); err != nil {
				return nil, err
			}
		}
		rows, err := a.Queries().ListAdminFeedbackTickets(ctx, sqlc.ListAdminFeedbackTicketsParams{
			State:          in.State,
			Source:         in.Source,
			AssigneeID:     in.AssigneeID,
			SuspiciousOnly: in.Suspicious,
			Query:          qText,
			LastID:         pos.ID,
			LastTime:       pgtype.Timestamptz{Time: pos.At, Valid: pos.ID != ""},
			PageSize:       in.Limit + 1,
		})
		if err != nil {
			return nil, app.ResourceError(err)
		}
		page := AdminFeedbackPage{Items: make([]AdminFeedbackTicket, 0, min(len(rows), int(in.Limit)))}
		for i, r := range rows {
			if i == int(in.Limit) {
				prev := rows[i-1]
				page.NextCursor, err = codec.Encode(timeCursor{At: prev.ReceivedAt.Time, ID: prev.ID})
				return reply(page, err)
			}
			item := AdminFeedbackTicket{
				MemberFeedbackTicket: MemberFeedbackTicket{
					ID:         r.ID,
					TicketNo:   r.TicketNo,
					Source:     r.Source,
					Category:   r.Category,
					Subject:    r.Subject,
					State:      r.State,
					Revision:   r.Revision,
					ReceivedAt: r.ReceivedAt.Time,
					CreatedAt:  r.CreatedAt.Time,
					UpdatedAt:  r.UpdatedAt.Time,
				},
				ReporterID:       r.ReporterID,
				ReporterUsername: r.ReporterUsername,
				SenderEmail:      r.SenderEmail,
				Suspicious:       r.Suspicious,
				AssigneeID:       r.AssigneeID,
				AssigneeUsername: r.AssigneeUsername,
				RelatedTaskID:    r.RelatedTaskID,
			}
			if r.ClosedAt.Valid {
				t := r.ClosedAt.Time
				item.ClosedAt = &t
			}
			page.Items = append(page.Items, item)
		}
		return reply(page, nil)
	})

	app.Register(a, op("GET", adminBase+"/{id}", "getAdminFeedbackTicket"), adminRead, func(ctx context.Context, in *app.ResourceID) (*out[AdminFeedbackDetail], error) {
		var detail AdminFeedbackDetail
		err := pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			t, err := q.GetAdminFeedbackTicket(ctx, in.ID)
			if err != nil {
				return err
			}
			detail.AdminFeedbackTicket = toAdminTicket(t)
			detail.Messages, err = loadMessagesWithAttachments(ctx, q, t.ID)
			return err
		})
		return reply(detail, err)
	})

	attOp := huma.Operation{
		Method:      "GET",
		Path:        adminBase + "/{id}/attachments/{att_id}",
		OperationID: "downloadAdminFeedbackAttachment",
		Responses: map[string]*huma.Response{
			"200":     {Description: "Attachment", Content: map[string]*huma.MediaType{"application/octet-stream": {Schema: &huma.Schema{Type: "string", Format: "binary"}}}},
			"default": {Description: "Error", Content: map[string]*huma.MediaType{"application/problem+json": {Schema: &huma.Schema{Ref: "#/components/schemas/Problem"}}}},
		},
	}
	app.Register(a, app.MediaOperation(attOp, app.DeliveryExplicitExport), adminRead, func(ctx context.Context, in *struct {
		app.ResourceID
		AttID string `path:"att_id" format:"uuid"`
	}) (*attachment.StreamResponse, error) {
		var row sqlc.GetFeedbackAttachmentBlobRow
		var data []byte
		err := pgx.BeginTxFunc(ctx, a.Pool(), pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead}, func(tx pgx.Tx) error {
			if _, err := app.AuthorizeInTx(ctx, tx, readPermission, app.GlobalScope, attOp.OperationID); err != nil {
				return err
			}
			var err error
			row, err = sqlc.New(tx).GetFeedbackAttachmentBlob(ctx, sqlc.GetFeedbackAttachmentBlobParams{TicketID: in.ID, AttID: in.AttID})
			if err != nil || row.BlobID != "" {
				return err
			}
			data, err = a.ReadFeedbackAttachment(ctx, tx, row.TicketID, row.ID)
			if err == nil && int64(len(data)) != row.SizeBytes {
				return io.ErrUnexpectedEOF
			}
			return err
		})
		if err != nil {
			return nil, app.ResourceError(err)
		}
		if row.BlobID == "" {
			return attachment.StreamNoRange(row.Filename, "application/octet-stream", false, row.SizeBytes, func(w io.Writer) error {
				_, err := io.Copy(w, bytes.NewReader(data))
				return err
			}), nil
		}
		if e.Storage == nil {
			return nil, app.NotFound()
		}
		f, err := e.Storage.OpenBlob(ctx, a.Pool(), row.BlobID)
		if errors.Is(err, objectstore.ErrNotFound) {
			return nil, app.NotFound()
		}
		if err != nil {
			return nil, err
		}
		return attachment.Stream(row.Filename, row.MimeType, false, 0, row.SizeBytes, row.SizeBytes, false, func(w io.Writer) error {
			defer func() { _ = f.Close() }()
			_, err := io.CopyN(w, f, row.SizeBytes)
			return err
		}), nil
	})

	app.Register(a, op("PATCH", adminBase+"/{id}", "updateAdminFeedbackTicket"), adminManage, func(ctx context.Context, in *struct {
		app.ResourceID
		Body struct {
			app.ExpectedRevision
			app.ReasonInput
			State         *string `json:"state,omitempty" enum:"new,processing,resolved,spam"`
			AssigneeID    *string `json:"assignee_id,omitempty"`
			RelatedTaskID *string `json:"related_task_id,omitempty"`
			InternalNote  *string `json:"internal_note,omitempty" maxLength:"2000"`
		}
	}) (*out[AdminFeedbackTicket], error) {
		var updated AdminFeedbackTicket
		err := a.Audited(ctx, in.Body.Reason, func(tx pgx.Tx) (app.AuditEvent, error) {
			q := sqlc.New(tx)
			locked, err := q.LockFeedbackTicket(ctx, in.ID)
			if err != nil {
				return app.AuditEvent{}, err
			}
			if _, err := app.AuthorizeInTx(ctx, tx, managePermission, app.GlobalScope, in.Body.Reason); err != nil {
				return app.AuditEvent{}, err
			}
			if locked.Revision != in.Body.Expected {
				return app.AuditEvent{}, app.Conflict()
			}
			state := locked.State
			if in.Body.State != nil {
				state = *in.Body.State
			}
			assignee := locked.AssigneeID
			if in.Body.AssigneeID != nil {
				assignee = strings.TrimSpace(*in.Body.AssigneeID)
			}
			related := locked.RelatedTaskID
			if in.Body.RelatedTaskID != nil {
				related = strings.TrimSpace(*in.Body.RelatedTaskID)
			}
			note := locked.InternalNote
			if in.Body.InternalNote != nil {
				note = *in.Body.InternalNote
			}
			_, err = q.UpdateFeedbackTicket(ctx, sqlc.UpdateFeedbackTicketParams{
				ID:            locked.ID,
				Expected:      in.Body.Expected,
				State:         state,
				AssigneeID:    assignee,
				RelatedTaskID: related,
				InternalNote:  note,
			})
			if errors.Is(err, pgx.ErrNoRows) {
				return app.AuditEvent{}, app.Conflict()
			}
			if err != nil {
				return app.AuditEvent{}, err
			}
			row, err := q.GetAdminFeedbackTicket(ctx, locked.ID)
			if err != nil {
				return app.AuditEvent{}, err
			}
			updated = toAdminTicket(row)
			return app.AuditEvent{
				Action: "feedback.ticket.update",
				Kind:   "feedback_ticket",
				Target: locked.ID,
				Scope:  app.GlobalScope,
				Before: map[string]any{"state": locked.State, "assignee_id": locked.AssigneeID},
				After:  map[string]any{"state": state, "assignee_id": assignee, "revision": updated.Revision},
			}, nil
		})
		return reply(updated, err)
	})

	app.Register(a, op("POST", adminBase+"/{id}/replies", "replyAdminFeedbackTicket"), adminManage, func(ctx context.Context, in *struct {
		app.ResourceID
		Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
		Body struct {
			Body             string `json:"body" minLength:"1" maxLength:"20000"`
			ReplyToMessageID string `json:"reply_to_message_id,omitempty" format:"uuid"`
			app.ReasonInput
		}
	}) (*out[FeedbackMessage], error) {
		body := strings.TrimSpace(in.Body.Body)
		if body == "" {
			return nil, app.Invalid()
		}
		reason := strings.TrimSpace(in.Body.Reason)
		if reason == "" && !app.Current(ctx).IsSuperAdmin {
			return nil, app.Invalid()
		}
		actorID := app.Current(ctx).ID
		actorName := app.Current(ctx).DisplayName

		var msg FeedbackMessage
		var outbound *app.FeedbackMailOutbound

		var ticket sqlc.LockFeedbackTicketRow
		request := struct{ Ticket, Actor, Body, ReplyTo, Reason string }{
			strings.ToLower(in.ID), actorID, body, strings.ToLower(in.Body.ReplyToMessageID), reason,
		}
		opts := app.ReplayOptions{
			Pool: a.Pool(), Scope: "feedback.reply:" + request.Ticket, Key: in.Key, Request: request,
			Authorize: func(tx pgx.Tx) error {
				var err error
				ticket, err = sqlc.New(tx).LockFeedbackTicket(ctx, in.ID)
				if err != nil {
					return err
				}
				_, err = app.AuthorizeInTx(ctx, tx, managePermission, app.GlobalScope, reason)
				return err
			},
			AuthorizeReplay: func(tx pgx.Tx, cached []byte) error {
				// Only the ID is cached. Delivery may have finished since the
				// first commit, and the mail transport must run at most once.
				var id string
				if err := json.Unmarshal(cached, &id); err != nil {
					return err
				}
				existing, err := sqlc.New(tx).GetFeedbackMessageByIdempotencyKey(ctx, sqlc.GetFeedbackMessageByIdempotencyKeyParams{
					TicketID: ticket.ID, IdempotencyKey: in.Key,
				})
				if err != nil {
					return err
				}
				if existing.ID != id || existing.AuthorID != actorID {
					return app.Conflict()
				}
				msg = FeedbackMessage{ID: existing.ID, Direction: existing.Direction, AuthorName: actorName, Body: existing.Body,
					DeliveryState: existing.DeliveryState, Attachments: []FeedbackAttachment{}, CreatedAt: existing.CreatedAt.Time}
				return nil
			},
		}
		// The permanent unique message key also prevents a second delivery
		// once the shorter-lived replay entry has expired.
		_, err := app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (string, error) {
			q := sqlc.New(tx)
			if ticket.State == "spam" {
				return "", app.Conflict()
			}
			replyTo := ticket.ExternalMessageID
			var err error
			if in.Body.ReplyToMessageID != "" {
				if ticket.Source != "email" {
					return "", app.Invalid()
				}
				replyTo, err = q.FeedbackInboundMessage(ctx, sqlc.FeedbackInboundMessageParams{Ticket: ticket.ID, Message: in.Body.ReplyToMessageID})
				if err != nil {
					return "", err
				}
			}
			if ticket.Source == "email" && !a.HasFeedbackMailHook() {
				return "", app.ServerError(ctx, 503, "feedbackMail", errors.New("feedback mail transport not configured"))
			}

			initialState := "delivered"
			if ticket.Source == "email" {
				initialState = "sending"
			}
			inserted, err := q.InsertFeedbackMessage(ctx, sqlc.InsertFeedbackMessageParams{
				TicketID:       ticket.ID,
				Direction:      "outbound",
				AuthorID:       actorID,
				Body:           body,
				DeliveryState:  initialState,
				IdempotencyKey: in.Key,
			})
			if err != nil {
				return "", err
			}
			if err := q.TouchFeedbackTicket(ctx, ticket.ID); err != nil {
				return "", err
			}
			if err := app.InsertAudit(ctx, tx, actorID, app.AuditEvent{
				Action: "feedback.ticket.reply",
				Kind:   "feedback_ticket",
				Target: ticket.ID,
				Scope:  app.GlobalScope,
				Reason: reason,
				After:  map[string]any{"message_id": inserted.ID, "source": ticket.Source, "delivery_state": initialState},
			}); err != nil {
				return "", err
			}
			if ticket.Source == "web" && ticket.ReporterID != "" {
				if err := a.NotifyTx(ctx, tx, app.NotificationEvent{
					OwnerID:      ticket.ReporterID,
					ActorID:      actorID,
					SourceModule: "feedback",
					TargetKind:   "feedback_ticket",
					TargetID:     ticket.ID,
					TitleKey:     "feedback.replied",
					DedupKey:     "feedback:reply:" + inserted.ID,
				}); err != nil {
					return "", err
				}
			}
			msg = FeedbackMessage{
				ID:            inserted.ID,
				Direction:     inserted.Direction,
				AuthorName:    actorName,
				Body:          inserted.Body,
				DeliveryState: inserted.DeliveryState,
				Attachments:   []FeedbackAttachment{},
				CreatedAt:     inserted.CreatedAt.Time,
			}
			if ticket.Source == "email" {
				outbound = &app.FeedbackMailOutbound{
					MessageID: inserted.ID,
					ToEmail:   ticket.SenderEmail,
					Subject:   "Re: [" + ticket.TicketNo + "] " + ticket.Subject,
					InReplyTo: replyTo,
					Body:      body,
				}
			}
			return inserted.ID, nil
		})
		if err != nil {
			return nil, app.ResourceError(err)
		}

		// Phase 2: invoke FeedbackMailHook outside the DB transaction and persist final delivery state.
		if outbound != nil {
			state, sendErr := a.SendFeedbackMail(ctx, *outbound)
			switch state {
			case "sent", "failed", "unknown":
			default:
				if sendErr == nil {
					state = "sent"
				} else {
					state = "unknown"
				}
			}
			saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer cancel()
			if a.FeedbackMailPersistsDeliveryState() {
				saved, err := a.Queries().GetFeedbackMessageByIdempotencyKey(saveCtx, sqlc.GetFeedbackMessageByIdempotencyKeyParams{TicketID: ticket.ID, IdempotencyKey: in.Key})
				if err != nil {
					return nil, app.ServerError(ctx, 500, "feedbackMailState", err)
				}
				msg.DeliveryState = saved.DeliveryState
				if msg.DeliveryState == "sending" && sendErr != nil {
					return nil, app.TransientError(ctx, "feedbackMailState", sendErr)
				}
				return reply(msg, nil)
			}
			if err := a.Queries().UpdateFeedbackMessageDelivery(saveCtx, sqlc.UpdateFeedbackMessageDeliveryParams{
				ID:            outbound.MessageID,
				DeliveryState: state,
			}); err != nil {
				return nil, app.ServerError(ctx, 500, "feedbackMailState", err)
			}
			msg.DeliveryState = state
		}
		return reply(msg, nil)
	})
}

func toMemberTicket(t sqlc.GetMyFeedbackTicketRow) MemberFeedbackTicket {
	out := MemberFeedbackTicket{
		ID:         t.ID,
		TicketNo:   t.TicketNo,
		Source:     t.Source,
		Category:   t.Category,
		Subject:    t.Subject,
		State:      t.State,
		Revision:   t.Revision,
		ReceivedAt: t.ReceivedAt.Time,
		CreatedAt:  t.CreatedAt.Time,
		UpdatedAt:  t.UpdatedAt.Time,
	}
	if t.ClosedAt.Valid {
		c := t.ClosedAt.Time
		out.ClosedAt = &c
	}
	return out
}

func toAdminTicket(r sqlc.GetAdminFeedbackTicketRow) AdminFeedbackTicket {
	out := AdminFeedbackTicket{
		MemberFeedbackTicket: MemberFeedbackTicket{
			ID:         r.ID,
			TicketNo:   r.TicketNo,
			Source:     r.Source,
			Category:   r.Category,
			Subject:    r.Subject,
			State:      r.State,
			Revision:   r.Revision,
			ReceivedAt: r.ReceivedAt.Time,
			CreatedAt:  r.CreatedAt.Time,
			UpdatedAt:  r.UpdatedAt.Time,
		},
		ReporterID:        r.ReporterID,
		ReporterUsername:  r.ReporterUsername,
		SenderEmail:       r.SenderEmail,
		ExternalMessageID: r.ExternalMessageID,
		AuthResults:       r.AuthResults,
		Suspicious:        r.Suspicious,
		AssigneeID:        r.AssigneeID,
		AssigneeUsername:  r.AssigneeUsername,
		RelatedTaskID:     r.RelatedTaskID,
		InternalNote:      r.InternalNote,
	}
	if r.ClosedAt.Valid {
		c := r.ClosedAt.Time
		out.ClosedAt = &c
	}
	return out
}

func (*Extension) CloseAccount(ctx context.Context, tx pgx.Tx, uid string) error {
	return sqlc.New(tx).CloseUserFeedbackTickets(ctx, uid)
}

type pruneFeedbackArgs struct{}

func (pruneFeedbackArgs) Kind() string { return "prune_feedback_tickets" }

type pruneFeedbackWorker struct {
	river.WorkerDefaults[pruneFeedbackArgs]
	pool *pgxpool.Pool
}

func (w *pruneFeedbackWorker) Work(ctx context.Context, _ *river.Job[pruneFeedbackArgs]) error {
	// A crashed sender cannot establish whether a provider accepted mail.
	// Never automatically resend these replies.
	if err := sqlc.New(w.pool).RecoverInterruptedFeedbackDeliveries(ctx); err != nil {
		return err
	}
	if app.MediaGCPaused(ctx, (pruneFeedbackArgs{}).Kind()) {
		return nil
	}
	for {
		var count int
		err := pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			ids, err := q.ListExpiredFeedbackTickets(ctx)
			if err != nil || len(ids) == 0 {
				return err
			}
			count = len(ids)
			if err := q.DeleteExpiredFeedbackTickets(ctx, ids); err != nil {
				return err
			}
			return attachment.Release(ctx, tx, "", "feedback", ids...)
		})
		if err != nil || count < 100 {
			return err
		}
	}
}

func (*Extension) RegisterWorkers(w *river.Workers, pool *pgxpool.Pool) error {
	river.AddWorker(w, &pruneFeedbackWorker{pool: pool})
	return nil
}

func (*Extension) PeriodicJobs() ([]*river.PeriodicJob, map[string]river.QueueConfig) {
	job := river.NewPeriodicJob(river.PeriodicInterval(24*time.Hour), func() (river.JobArgs, *river.InsertOpts) {
		return pruneFeedbackArgs{}, &river.InsertOpts{UniqueOpts: river.UniqueOpts{ByPeriod: 24 * time.Hour}}
	}, nil)
	return []*river.PeriodicJob{job}, nil
}
