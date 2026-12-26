package identity

import (
	"context"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/number"
	"github.com/jackc/pgx/v5"
)

type AppealReceipt struct {
	ID       string `json:"id" format:"uuid"`
	TicketNo string `json:"ticket_no"`
}

type appealMessage struct {
	Direction string    `json:"direction"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

type appealDetail struct {
	AppealReceipt
	Subject  string          `json:"subject"`
	State    string          `json:"state"`
	Messages []appealMessage `json:"messages" nullable:"false"`
}

// The restricted session can reach only its own appeal, never the ticket
// directory, ordinary feedback, attachments or staff-only notes.
func (a *routes) appealRoutes() {
	const path = "/api/v1/profile/appeals"
	write := appcore.MemberExempt(appcore.Protected)
	appcore.Register(a.API, op("POST", path, "createAccountAppeal"), write, func(ctx context.Context, in *struct {
		Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
		Body struct {
			Subject string `json:"subject" minLength:"1" maxLength:"200"`
			Body    string `json:"body" minLength:"1" maxLength:"20000"`
		}
	}) (*output[AppealReceipt], error) {
		uid := appcore.Current(ctx).ID
		subject, body := strings.TrimSpace(in.Body.Subject), strings.TrimSpace(in.Body.Body)
		if subject == "" || body == "" {
			return nil, appcore.Invalid()
		}
		opts := appcore.UserReplay(ctx, appcore.ReplayOptions{Pool: a.Pool(), Scope: "account.appeal:" + uid, Key: in.Key, Request: in}, appcore.UserAllowClosing)
		receipt, err := appcore.RunAuthorized(ctx, opts, func(tx pgx.Tx) (AppealReceipt, error) {
			var ticketNo string
			id, err := number.Insert(ctx, tx, "feedback_tickets_ticket_no_key", number.FeedbackTicket, func(sp pgx.Tx, no string) (string, error) {
				ticketNo = no
				return sqlc.New(sp).CreateFeedbackTicket(ctx, sqlc.CreateFeedbackTicketParams{TicketNo: no, Source: "web", ReporterID: uid, Category: "appeal", Subject: subject, State: "new"})
			})
			if err != nil {
				return AppealReceipt{}, err
			}
			return AppealReceipt{ID: id, TicketNo: ticketNo}, addAppealMessage(ctx, sqlc.New(tx), id, uid, body)
		})
		return &output[AppealReceipt]{receipt}, appcore.ResourceError(err)
	})

	appcore.Register(a.API, op("GET", path+"/{id}", "getAccountAppeal"), appcore.MemberExempt(appcore.None), func(ctx context.Context, in *appcore.ResourceID) (*output[appealDetail], error) {
		q := a.Queries()
		t, err := q.GetMyFeedbackTicket(ctx, sqlc.GetMyFeedbackTicketParams{ID: in.ID, Uid: appcore.Current(ctx).ID})
		if err != nil {
			return nil, appcore.ResourceError(err)
		}
		if t.Category != "appeal" {
			return nil, appcore.NotFound()
		}
		rows, err := q.ListFeedbackMessages(ctx, t.ID)
		if err != nil {
			return nil, err
		}
		detail := appealDetail{AppealReceipt: AppealReceipt{ID: t.ID, TicketNo: t.TicketNo}, Subject: t.Subject, State: t.State, Messages: make([]appealMessage, 0, len(rows))}
		for _, r := range rows {
			detail.Messages = append(detail.Messages, appealMessage{Direction: r.Direction, Body: r.Body, CreatedAt: r.CreatedAt.Time})
		}
		return &output[appealDetail]{detail}, nil
	})

	appcore.Register(a.API, op("POST", path+"/{id}/messages", "appendAccountAppeal"), write, func(ctx context.Context, in *struct {
		appcore.ResourceID
		Key  string `header:"Idempotency-Key" required:"true" minLength:"8" maxLength:"128"`
		Body struct {
			Body string `json:"body" minLength:"1" maxLength:"20000"`
		}
	}) (*output[AppealReceipt], error) {
		uid := appcore.Current(ctx).ID
		body := strings.TrimSpace(in.Body.Body)
		if body == "" {
			return nil, appcore.Invalid()
		}
		var ticket sqlc.LockFeedbackTicketRow
		opts := appcore.UserReplay(ctx, appcore.ReplayOptions{Pool: a.Pool(), Scope: "account.appeal.message:" + in.ID + ":" + uid, Key: in.Key, Request: in,
			Authorize: func(tx pgx.Tx) error {
				var err error
				ticket, err = sqlc.New(tx).LockFeedbackTicket(ctx, in.ID)
				if err != nil {
					return err
				}
				if ticket.ReporterID != uid || ticket.Category != "appeal" {
					return appcore.NotFound()
				}
				return nil
			},
		}, appcore.UserAllowClosing)
		receipt, err := appcore.RunAuthorized(ctx, opts, func(tx pgx.Tx) (AppealReceipt, error) {
			if ticket.State == "resolved" || ticket.State == "spam" {
				return AppealReceipt{}, appcore.Conflict()
			}
			q := sqlc.New(tx)
			if err := addAppealMessage(ctx, q, in.ID, uid, body); err != nil {
				return AppealReceipt{}, err
			}
			return AppealReceipt{ID: ticket.ID, TicketNo: ticket.TicketNo}, q.TouchFeedbackTicket(ctx, in.ID)
		})
		return &output[AppealReceipt]{receipt}, appcore.ResourceError(err)
	})
}

func addAppealMessage(ctx context.Context, q *sqlc.Queries, id, uid, body string) error {
	_, err := q.InsertFeedbackMessage(ctx, sqlc.InsertFeedbackMessageParams{TicketID: id, Direction: "inbound", AuthorID: uid, Body: body, DeliveryState: "delivered"})
	return err
}
