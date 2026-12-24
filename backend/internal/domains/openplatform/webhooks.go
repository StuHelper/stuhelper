package openplatform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"code.dny.dev/ssrf"
	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	standardwebhooks "github.com/standard-webhooks/standard-webhooks/libraries/go"
)

type OAuthWebhook struct {
	ID            string    `json:"id" format:"uuid"`
	AppID         string    `json:"app_id" format:"uuid"`
	URL           string    `json:"url"`
	Description   string    `json:"description"`
	Events        []string  `json:"events" nullable:"false"`
	SecretPrefix  string    `json:"secret_prefix"`
	SigningSecret string    `json:"signing_secret,omitempty"`
	Enabled       bool      `json:"enabled"`
	Revision      int32     `json:"revision"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type CreateWebhookBody struct {
	URL         string   `json:"url" minLength:"10" maxLength:"512"`
	Description string   `json:"description,omitempty" maxLength:"200"`
	Events      []string `json:"events" minItems:"1" maxItems:"16"`
}

type UpdateWebhookBody struct {
	app.ExpectedRevision
	Description *string  `json:"description,omitempty" maxLength:"200"`
	Events      []string `json:"events,omitempty" minItems:"1" maxItems:"16"`
	Enabled     *bool    `json:"enabled,omitempty"`
}

type WebhookDelivery struct {
	ID           string     `json:"id" format:"uuid"`
	WebhookID    string     `json:"webhook_id" format:"uuid"`
	AppID        string     `json:"app_id" format:"uuid"`
	EventType    string     `json:"event_type"`
	Status       string     `json:"status" enum:"pending,retrying,delivered,failed"`
	AttemptCount int32      `json:"attempt_count"`
	HTTPStatus   int32      `json:"http_status"`
	ErrorCode    string     `json:"error_code"`
	CreatedAt    time.Time  `json:"created_at"`
	DeliveredAt  *time.Time `json:"delivered_at,omitempty"`
}

type WebhookDeliveryPage struct {
	Items      []WebhookDelivery `json:"items" nullable:"false"`
	NextCursor string            `json:"next_cursor,omitempty"`
}

type DeliverWebhookArgs struct {
	DeliveryID string `json:"delivery_id"`
}

func (DeliverWebhookArgs) Kind() string { return "deliver_oauth_webhook" }

func (DeliverWebhookArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		MaxAttempts: 5,
		Queue:       river.QueueDefault,
	}
}

type ExpireOpenPlatformArgs struct{}

func (ExpireOpenPlatformArgs) Kind() string { return "expire_open_platform_records" }

func webhookFromRow(id, appID, rawURL, desc string, events []string, prefix string, enabled bool, rev int32, created, updated pgtype.Timestamptz) OAuthWebhook {
	return OAuthWebhook{
		ID: id, AppID: appID, URL: rawURL, Description: desc, Events: nonNilSlice(events),
		SecretPrefix: prefix, Enabled: enabled, Revision: rev,
		CreatedAt: created.Time, UpdatedAt: updated.Time,
	}
}

func (e *Extension) enqueueDeliveryTx(ctx context.Context, tx pgx.Tx, webhookID, appID string, appRevision int32, eventType string, data map[string]any) (WebhookDelivery, error) {
	envelope := map[string]any{
		"type":      eventType,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"data":      data,
	}
	payloadBytes, err := json.Marshal(envelope)
	if err != nil {
		return WebhookDelivery{}, err
	}
	row, err := sqlc.New(tx).CreateOAuthWebhookDelivery(ctx, sqlc.CreateOAuthWebhookDeliveryParams{
		WebhookID:   webhookID,
		AppID:       appID,
		AppRevision: appRevision,
		EventType:   eventType,
		Payload:     payloadBytes,
	})
	if err != nil {
		return WebhookDelivery{}, err
	}
	if _, err := e.api.River().InsertTx(ctx, tx, DeliverWebhookArgs{DeliveryID: row.ID}, nil); err != nil {
		return WebhookDelivery{}, err
	}
	out := WebhookDelivery{
		ID: row.ID, WebhookID: row.WebhookID, AppID: row.AppID, EventType: row.EventType,
		Status: row.Status, AttemptCount: row.AttemptCount, HTTPStatus: row.HttpStatus,
		ErrorCode: row.ErrorCode, CreatedAt: row.CreatedAt.Time,
	}
	if row.DeliveredAt.Valid {
		t := row.DeliveredAt.Time
		out.DeliveredAt = &t
	}
	return out, nil
}

func (e *Extension) enqueueAppWebhookEventTx(ctx context.Context, tx pgx.Tx, appID string, appRevision int32, eventType string, data map[string]any) error {
	if e.api == nil || e.api.River() == nil {
		return nil
	}
	hooks, err := sqlc.New(tx).ListSubscribedOAuthWebhooks(ctx, sqlc.ListSubscribedOAuthWebhooksParams{
		AppID:     appID,
		EventType: eventType,
	})
	if err != nil {
		return err
	}
	for _, whID := range hooks {
		if _, err := e.enqueueDeliveryTx(ctx, tx, whID, appID, appRevision, eventType, data); err != nil {
			return err
		}
	}
	return nil
}

func (e *Extension) registerWebhooks(a *app.API) {
	memberRead := app.RoutePolicy{Auth: app.Member, Cache: app.CacheNoStore, Guard: app.None, Consent: app.Required}
	memberWrite := app.RoutePolicy{Auth: app.Member, Cache: app.CacheNoStore, Guard: app.Protected, Consent: app.Required}

	app.Register(a, op("GET", "/api/v1/me/developer-apps/{id}/webhooks", "listAppWebhooks"), memberRead, func(ctx context.Context, in *app.ResourceID) (*out[[]OAuthWebhook], error) {
		uid := app.Current(ctx).ID
		var items []OAuthWebhook
		err := pgx.BeginTxFunc(ctx, a.Pool(), readOnlySnapshot, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			appRow, err := q.GetOAuthAppByID(ctx, in.ID)
			if errors.Is(err, pgx.ErrNoRows) {
				return app.NotFound()
			}
			if err != nil {
				return err
			}
			if appRow.OwnerID != uid {
				return app.Forbidden()
			}
			rows, err := q.ListOAuthWebhooks(ctx, in.ID)
			if err != nil {
				return err
			}
			items = make([]OAuthWebhook, 0, len(rows))
			for _, r := range rows {
				items = append(items, webhookFromRow(r.ID, r.AppID, r.Url, r.Description, r.Events, r.SecretPrefix, r.Enabled, r.Revision, r.CreatedAt, r.UpdatedAt))
			}
			return nil
		})
		return reply(items, err)
	})

	app.Register(a, op("POST", "/api/v1/me/developer-apps/{id}/webhooks", "createAppWebhook"), memberWrite, func(ctx context.Context, in *struct {
		app.ResourceID
		Mutation
		Body CreateWebhookBody
	}) (*out[OAuthWebhook], error) {
		uid := app.Current(ctx).ID
		var plainSecret string
		var lockedApp sqlc.LockOAuthAppRow
		opts := app.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "openplatform.webhook.create:" + in.ID + ":" + uid,
			Key:     in.Key,
			Request: in,
			TTL:     10 * time.Minute,
			Authorize: func(tx pgx.Tx) error {
				if err := app.LockUserInTx(ctx, tx, uid, app.UserActiveOnly); err != nil {
					return err
				}
				var err error
				lockedApp, err = sqlc.New(tx).LockOAuthApp(ctx, in.ID)
				if errors.Is(err, pgx.ErrNoRows) {
					return app.NotFound()
				}
				if err != nil {
					return err
				}
				if lockedApp.OwnerID != uid {
					return app.Forbidden()
				}
				if lockedApp.State == "revoked" {
					return app.Conflict()
				}
				return nil
			},
		}
		res, err := reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (OAuthWebhook, error) {
			q := sqlc.New(tx)
			en, _, err := readOpenPlatformPolicies(ctx, q)
			if err != nil {
				return OAuthWebhook{}, err
			}
			if !en {
				return OAuthWebhook{}, app.Forbidden()
			}
			cleanedURL, err := validateWebhookURL(in.Body.URL, e.WebhookHTTPClient != nil)
			if err != nil {
				return OAuthWebhook{}, err
			}
			events, err := validateWebhookEvents(in.Body.Events)
			if err != nil {
				return OAuthWebhook{}, err
			}
			cnt, err := q.CountAppOAuthWebhooks(ctx, lockedApp.ID)
			if err != nil {
				return OAuthWebhook{}, err
			}
			if cnt >= maxWebhooksPerApp {
				return OAuthWebhook{}, app.Conflict()
			}
			sec, err := generateWebhookSecret()
			if err != nil {
				return OAuthWebhook{}, err
			}
			ct, err := encryptWebhookSecret(e.primaryWebhookKey(), sec)
			if err != nil {
				return OAuthWebhook{}, err
			}
			row, err := q.CreateOAuthWebhook(ctx, sqlc.CreateOAuthWebhookParams{
				AppID:            lockedApp.ID,
				Url:              cleanedURL,
				Description:      strings.TrimSpace(in.Body.Description),
				Events:           events,
				SecretPrefix:     sec[:12],
				SecretCiphertext: ct,
			})
			if err != nil {
				return OAuthWebhook{}, err
			}
			plainSecret = sec
			return webhookFromRow(row.ID, row.AppID, row.Url, row.Description, row.Events, row.SecretPrefix, row.Enabled, row.Revision, row.CreatedAt, row.UpdatedAt), nil
		}))
		if err == nil && res != nil && plainSecret != "" {
			res.Body.SigningSecret = plainSecret
		}
		return res, err
	})

	app.Register(a, op("PATCH", "/api/v1/me/developer-apps/{id}/webhooks/{webhook_id}", "updateAppWebhook"), memberWrite, func(ctx context.Context, in *struct {
		app.ResourceID
		WebhookID string `path:"webhook_id" format:"uuid"`
		Mutation
		Body UpdateWebhookBody
	}) (*out[OAuthWebhook], error) {
		uid := app.Current(ctx).ID
		var lockedApp sqlc.LockOAuthAppRow
		opts := app.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "openplatform.webhook.update:" + in.WebhookID + ":" + uid,
			Key:     in.Key,
			Request: []any{in, in.Body.Events != nil},
			Authorize: func(tx pgx.Tx) error {
				if err := app.LockUserInTx(ctx, tx, uid, app.UserActiveOnly); err != nil {
					return err
				}
				var err error
				lockedApp, err = sqlc.New(tx).LockOAuthApp(ctx, in.ID)
				if errors.Is(err, pgx.ErrNoRows) {
					return app.NotFound()
				}
				if err != nil {
					return err
				}
				if lockedApp.OwnerID != uid {
					return app.Forbidden()
				}
				if lockedApp.State == "revoked" {
					return app.Conflict()
				}
				return nil
			},
		}
		return reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (OAuthWebhook, error) {
			q := sqlc.New(tx)
			wh, err := q.LockOAuthWebhook(ctx, sqlc.LockOAuthWebhookParams{ID: in.WebhookID, AppID: lockedApp.ID})
			if errors.Is(err, pgx.ErrNoRows) {
				return OAuthWebhook{}, app.NotFound()
			}
			if err != nil {
				return OAuthWebhook{}, err
			}
			if wh.Revision != in.Body.Expected {
				return OAuthWebhook{}, app.Conflict()
			}
			desc := wh.Description
			if in.Body.Description != nil {
				desc = strings.TrimSpace(*in.Body.Description)
			}
			events := wh.Events
			if in.Body.Events != nil {
				events, err = validateWebhookEvents(in.Body.Events)
				if err != nil {
					return OAuthWebhook{}, err
				}
			}
			enabled := wh.Enabled
			if in.Body.Enabled != nil {
				enabled = *in.Body.Enabled
			}
			upd, err := q.UpdateOAuthWebhook(ctx, sqlc.UpdateOAuthWebhookParams{
				ID:          wh.ID,
				AppID:       lockedApp.ID,
				Expected:    in.Body.Expected,
				Description: desc,
				Events:      events,
				Enabled:     enabled,
			})
			if err != nil {
				return OAuthWebhook{}, err
			}
			return webhookFromRow(upd.ID, upd.AppID, upd.Url, upd.Description, upd.Events, upd.SecretPrefix, upd.Enabled, upd.Revision, upd.CreatedAt, upd.UpdatedAt), nil
		}))
	})

	app.Register(a, op("POST", "/api/v1/me/developer-apps/{id}/webhooks/{webhook_id}/rotate-secret", "rotateAppWebhookSecret"), memberWrite, func(ctx context.Context, in *struct {
		app.ResourceID
		WebhookID string `path:"webhook_id" format:"uuid"`
		Mutation
	}) (*out[OAuthWebhook], error) {
		uid := app.Current(ctx).ID
		var plainSecret string
		var lockedApp sqlc.LockOAuthAppRow
		opts := app.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "openplatform.webhook.rotate:" + in.WebhookID + ":" + uid,
			Key:     in.Key,
			Request: in,
			TTL:     10 * time.Minute,
			Authorize: func(tx pgx.Tx) error {
				if err := app.LockUserInTx(ctx, tx, uid, app.UserActiveOnly); err != nil {
					return err
				}
				var err error
				lockedApp, err = sqlc.New(tx).LockOAuthApp(ctx, in.ID)
				if errors.Is(err, pgx.ErrNoRows) {
					return app.NotFound()
				}
				if err != nil {
					return err
				}
				if lockedApp.OwnerID != uid {
					return app.Forbidden()
				}
				if lockedApp.State == "revoked" {
					return app.Conflict()
				}
				return nil
			},
		}
		res, err := reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (OAuthWebhook, error) {
			q := sqlc.New(tx)
			if _, err := q.LockOAuthWebhook(ctx, sqlc.LockOAuthWebhookParams{ID: in.WebhookID, AppID: lockedApp.ID}); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return OAuthWebhook{}, app.NotFound()
				}
				return OAuthWebhook{}, err
			}
			sec, err := generateWebhookSecret()
			if err != nil {
				return OAuthWebhook{}, err
			}
			ct, err := encryptWebhookSecret(e.primaryWebhookKey(), sec)
			if err != nil {
				return OAuthWebhook{}, err
			}
			upd, err := q.RotateOAuthWebhookSecret(ctx, sqlc.RotateOAuthWebhookSecretParams{
				ID:               in.WebhookID,
				AppID:            lockedApp.ID,
				SecretPrefix:     sec[:12],
				SecretCiphertext: ct,
			})
			if err != nil {
				return OAuthWebhook{}, err
			}
			plainSecret = sec
			return webhookFromRow(upd.ID, upd.AppID, upd.Url, upd.Description, upd.Events, upd.SecretPrefix, upd.Enabled, upd.Revision, upd.CreatedAt, upd.UpdatedAt), nil
		}))
		if err == nil && res != nil && plainSecret != "" {
			res.Body.SigningSecret = plainSecret
		}
		return res, err
	})

	app.Register(a, op("DELETE", "/api/v1/me/developer-apps/{id}/webhooks/{webhook_id}", "deleteAppWebhook"), memberWrite, func(ctx context.Context, in *struct {
		app.ResourceID
		WebhookID string `path:"webhook_id" format:"uuid"`
	}) (*struct{}, error) {
		uid := app.Current(ctx).ID
		err := pgx.BeginFunc(ctx, a.Pool(), func(tx pgx.Tx) error {
			if err := app.LockUserInTx(ctx, tx, uid, app.UserAllowClosing); err != nil {
				return err
			}
			q := sqlc.New(tx)
			lockedApp, err := q.LockOAuthApp(ctx, in.ID)
			if errors.Is(err, pgx.ErrNoRows) {
				return app.NotFound()
			}
			if err != nil {
				return err
			}
			if lockedApp.OwnerID != uid {
				return app.Forbidden()
			}
			affected, err := q.DeleteOAuthWebhook(ctx, sqlc.DeleteOAuthWebhookParams{ID: in.WebhookID, AppID: lockedApp.ID})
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

	app.Register(a, op("POST", "/api/v1/me/developer-apps/{id}/webhooks/{webhook_id}/test", "testAppWebhook"), memberWrite, func(ctx context.Context, in *struct {
		app.ResourceID
		WebhookID string `path:"webhook_id" format:"uuid"`
		Mutation
	}) (*out[WebhookDelivery], error) {
		uid := app.Current(ctx).ID
		var lockedApp sqlc.LockOAuthAppRow
		opts := app.ReplayOptions{
			Pool:    a.Pool(),
			Scope:   "openplatform.webhook.test:" + in.WebhookID + ":" + uid,
			Key:     in.Key,
			Request: in,
			Authorize: func(tx pgx.Tx) error {
				if err := app.LockUserInTx(ctx, tx, uid, app.UserActiveOnly); err != nil {
					return err
				}
				var err error
				lockedApp, err = sqlc.New(tx).LockOAuthApp(ctx, in.ID)
				if errors.Is(err, pgx.ErrNoRows) {
					return app.NotFound()
				}
				if err != nil {
					return err
				}
				if lockedApp.OwnerID != uid {
					return app.Forbidden()
				}
				if lockedApp.State != "active" {
					return app.Conflict()
				}
				return nil
			},
		}
		return reply(app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (WebhookDelivery, error) {
			q := sqlc.New(tx)
			en, _, err := readOpenPlatformPolicies(ctx, q)
			if err != nil {
				return WebhookDelivery{}, err
			}
			if !en {
				return WebhookDelivery{}, app.Forbidden()
			}
			wh, err := q.LockOAuthWebhook(ctx, sqlc.LockOAuthWebhookParams{ID: in.WebhookID, AppID: lockedApp.ID})
			if errors.Is(err, pgx.ErrNoRows) {
				return WebhookDelivery{}, app.NotFound()
			}
			if err != nil {
				return WebhookDelivery{}, err
			}
			if !wh.Enabled {
				return WebhookDelivery{}, app.Conflict()
			}
			return e.enqueueDeliveryTx(ctx, tx, wh.ID, lockedApp.ID, 0, "webhook.test", map[string]any{
				"app_id":     lockedApp.ID,
				"client_id":  lockedApp.ClientID,
				"webhook_id": wh.ID,
			})
		}))
	})

	app.Register(a, op("GET", "/api/v1/me/developer-apps/{id}/webhooks/{webhook_id}/deliveries", "listAppWebhookDeliveries"), memberRead, func(ctx context.Context, in *struct {
		app.ResourceID
		WebhookID string `path:"webhook_id" format:"uuid"`
		Cursor    string `query:"cursor" maxLength:"4096"`
		Limit     int32  `query:"limit" default:"20" minimum:"1" maximum:"100"`
	}) (*out[WebhookDeliveryPage], error) {
		uid := app.Current(ctx).ID
		codec := app.Codec[appCursor]{
			Key:      []byte(a.Config().CursorKey),
			MaxBytes: 256,
			Scope:    timeCursorScope("openplatform.deliveries", uid, in.ID, in.WebhookID, strconv.Itoa(int(in.Limit))),
		}
		var pos appCursor
		var err error
		if in.Cursor != "" {
			if pos, err = codec.Decode(in.Cursor); err != nil {
				return nil, err
			}
		}
		var page WebhookDeliveryPage
		err = pgx.BeginTxFunc(ctx, a.Pool(), readOnlySnapshot, func(tx pgx.Tx) error {
			q := sqlc.New(tx)
			appRow, err := q.GetOAuthAppByID(ctx, in.ID)
			if errors.Is(err, pgx.ErrNoRows) {
				return app.NotFound()
			}
			if err != nil {
				return err
			}
			if appRow.OwnerID != uid {
				return app.Forbidden()
			}
			if _, err := q.GetOAuthWebhookByIDAndApp(ctx, sqlc.GetOAuthWebhookByIDAndAppParams{
				ID:    in.WebhookID,
				AppID: in.ID,
			}); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return app.NotFound()
				}
				return err
			}
			rows, err := q.ListOAuthWebhookDeliveries(ctx, sqlc.ListOAuthWebhookDeliveriesParams{
				WebhookID: in.WebhookID,
				AppID:     in.ID,
				LastID:    pos.ID,
				LastTime:  pgtype.Timestamptz{Time: pos.At, Valid: pos.ID != ""},
				PageSize:  in.Limit + 1,
			})
			if err != nil {
				return err
			}
			page.Items = make([]WebhookDelivery, 0, min(len(rows), int(in.Limit)))
			for i, r := range rows {
				if i == int(in.Limit) {
					prev := rows[i-1]
					page.NextCursor, err = codec.Encode(appCursor{At: prev.CreatedAt.Time, ID: prev.ID})
					return err
				}
				d := WebhookDelivery{
					ID: r.ID, WebhookID: r.WebhookID, AppID: r.AppID, EventType: r.EventType,
					Status: r.Status, AttemptCount: r.AttemptCount, HTTPStatus: r.HttpStatus,
					ErrorCode: r.ErrorCode, CreatedAt: r.CreatedAt.Time,
				}
				if r.DeliveredAt.Valid {
					t := r.DeliveredAt.Time
					d.DeliveredAt = &t
				}
				page.Items = append(page.Items, d)
			}
			return nil
		})
		return reply(page, err)
	})
}

type deliverWebhookWorker struct {
	river.WorkerDefaults[DeliverWebhookArgs]
	ext  *Extension
	pool *pgxpool.Pool
}

func webhookDeliveryBlockReason(en bool, target sqlc.LoadOAuthWebhookDeliveryTargetRow) string {
	if !en || !target.OwnerEnabled || !target.WebhookEnabled || target.AppState == "revoked" {
		return "disabled"
	}
	switch target.EventType {
	case "open_platform.app.suspended":
		if target.AppState != "suspended" {
			return "superseded"
		}
		if target.AppRevision > 0 && target.CurrentAppRevision != target.AppRevision {
			return "superseded"
		}
		return ""
	case "open_platform.app.approved":
		if target.AppState != "active" {
			return "superseded"
		}
		if target.AppRevision > 0 && target.CurrentAppRevision != target.AppRevision {
			return "superseded"
		}
		return ""
	default:
		if target.AppState != "active" {
			return "disabled"
		}
		return ""
	}
}

func recordTerminalWebhookFailure(ctx context.Context, q *sqlc.Queries, id string, httpStatus int32, errCode string, cancelCause error) error {
	if recErr := q.RecordOAuthWebhookDeliveryAttempt(ctx, sqlc.RecordOAuthWebhookDeliveryAttemptParams{
		ID:         id,
		Status:     "failed",
		HttpStatus: httpStatus,
		ErrorCode:  errCode,
	}); recErr != nil {
		// Never cancel the River job if persisting the terminal status failed; allow retry to reconcile.
		return recErr
	}
	if cancelCause != nil {
		return river.JobCancel(cancelCause)
	}
	return nil
}

func (w *deliverWebhookWorker) Work(ctx context.Context, job *river.Job[DeliverWebhookArgs]) error {
	q := sqlc.New(w.pool)
	target, err := q.LoadOAuthWebhookDeliveryTarget(ctx, job.Args.DeliveryID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if target.Status == "delivered" || target.Status == "failed" {
		return nil
	}
	en, _, err := readOpenPlatformPolicies(ctx, q)
	if err != nil {
		return err
	}
	if blockReason := webhookDeliveryBlockReason(en, target); blockReason != "" {
		return recordTerminalWebhookFailure(ctx, q, target.ID, 0, blockReason, nil)
	}
	secret, err := decryptWebhookSecretWithKeys(w.ext.webhookKeyring(), target.SecretCiphertext)
	if err != nil {
		return recordTerminalWebhookFailure(ctx, q, target.ID, 0, "secret_error", nil)
	}
	wh, err := standardwebhooks.NewWebhook(secret)
	if err != nil {
		return recordTerminalWebhookFailure(ctx, q, target.ID, 0, "secret_error", nil)
	}
	msgID := "msg_" + target.ID
	now := time.Now().UTC()
	sig, err := wh.Sign(msgID, now, target.Payload)
	if err != nil {
		return recordTerminalWebhookFailure(ctx, q, target.ID, 0, "sign_error", nil)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target.Url, bytes.NewReader(target.Payload))
	if err != nil {
		return recordTerminalWebhookFailure(ctx, q, target.ID, 0, "invalid_url", nil)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "StuHelper-Webhooks/1.0")
	req.Header.Set(standardwebhooks.HeaderWebhookID, msgID)
	req.Header.Set(standardwebhooks.HeaderWebhookTimestamp, strconv.FormatInt(now.Unix(), 10))
	req.Header.Set(standardwebhooks.HeaderWebhookSignature, sig)

	resp, reqErr := w.ext.webhookClient().Do(req)
	if reqErr != nil {
		// Permanently fail immediately if blocked by SSRF guardian (only after status persists).
		if isSSRFBlocked(reqErr) {
			return recordTerminalWebhookFailure(ctx, q, target.ID, 0, "ssrf_blocked", reqErr)
		}
		status := "retrying"
		if job.Attempt >= job.MaxAttempts {
			status = "failed"
		}
		if recErr := q.RecordOAuthWebhookDeliveryAttempt(ctx, sqlc.RecordOAuthWebhookDeliveryAttemptParams{
			ID:         target.ID,
			Status:     status,
			HttpStatus: 0,
			ErrorCode:  "network_error",
		}); recErr != nil {
			return errors.Join(reqErr, recErr)
		}
		return reqErr
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
	}()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return q.RecordOAuthWebhookDeliveryAttempt(ctx, sqlc.RecordOAuthWebhookDeliveryAttemptParams{
			ID:         target.ID,
			Status:     "delivered",
			HttpStatus: int32(resp.StatusCode),
			ErrorCode:  "",
		})
	}
	// 3xx redirects are rejected without following; 4xx except 408/429 are terminal failures.
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return recordTerminalWebhookFailure(ctx, q, target.ID, int32(resp.StatusCode), "redirect_blocked", errors.New("webhook redirect rejected"))
	}
	if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != http.StatusRequestTimeout && resp.StatusCode != http.StatusTooManyRequests {
		return recordTerminalWebhookFailure(ctx, q, target.ID, int32(resp.StatusCode), "client_error", errors.New("webhook rejected by receiver"))
	}
	status := "retrying"
	if job.Attempt >= job.MaxAttempts {
		status = "failed"
	}
	upstreamErr := errors.New("webhook delivery transient failure")
	if recErr := q.RecordOAuthWebhookDeliveryAttempt(ctx, sqlc.RecordOAuthWebhookDeliveryAttemptParams{
		ID:         target.ID,
		Status:     status,
		HttpStatus: int32(resp.StatusCode),
		ErrorCode:  "upstream_error",
	}); recErr != nil {
		return errors.Join(upstreamErr, recErr)
	}
	return upstreamErr
}

func isSSRFBlocked(err error) bool {
	return errors.Is(err, ssrf.ErrProhibitedIP) ||
		errors.Is(err, ssrf.ErrProhibitedNetwork) ||
		errors.Is(err, ssrf.ErrProhibitedPort) ||
		errors.Is(err, ssrf.ErrInvalidHostPort)
}

type expireOpenPlatformWorker struct {
	river.WorkerDefaults[ExpireOpenPlatformArgs]
	pool *pgxpool.Pool
}

func (w *expireOpenPlatformWorker) Work(ctx context.Context, _ *river.Job[ExpireOpenPlatformArgs]) error {
	q := sqlc.New(w.pool)
	for _, fn := range []func(context.Context) (int64, error){
		q.ExpireOAuthCodes,
		q.ExpireOAuthPKCE,
		q.ExpireOAuthPKCEChallenges,
		q.ExpireOAuthTokens,
		q.ExpireOAuthWebhookDeliveries,
	} {
		if err := app.PurgeBatches(ctx, fn); err != nil {
			return err
		}
	}
	return nil
}
