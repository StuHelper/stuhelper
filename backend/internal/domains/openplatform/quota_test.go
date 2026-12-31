package openplatform

import (
	"context"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestQuotaRunsInCallerTransactionWithoutDeadlock(t *testing.T) {
	pool, e, uid := openPlatformTestDB(t, nil)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	id, _, _ := seedWebhookDelivery(t, pool, e.primaryWebhookKey(), uid, "https://example.org/hook", "active", "webhook.test")
	var clientID string
	if err := pool.QueryRow(ctx, "SELECT client_id FROM platform.oauth_apps WHERE id=$1", id).Scan(&clientID); err != nil {
		t.Fatal(err)
	}
	cfg := pool.Config()
	cfg.MaxConns = 1
	single, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer single.Close()
	tx, err := single.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	result, err := sqlc.New(tx).ConsumeOAuthQuota(ctx, clientID)
	if err != nil || !result.Allowed {
		t.Fatal(err, result)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err = single.QueryRow(ctx, "SELECT used FROM platform.oauth_daily_quotas WHERE app_id=$1", id).Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}

func TestWebhookReconcilesDiscardedJobWithoutRedelivery(t *testing.T) {
	pool, e, uid := openPlatformTestDB(t, nil)
	ctx := t.Context()
	_, id, _ := seedWebhookDelivery(t, pool, e.primaryWebhookKey(), uid, "https://example.org/hook", "active", "webhook.test")
	job, err := e.api.River().Insert(ctx, DeliverWebhookArgs{DeliveryID: id}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE platform.river_job SET state='discarded',finalized_at=now() WHERE id=$1`, job.Job.ID); err != nil {
		t.Fatal(err)
	}
	worker := &expireOpenPlatformWorker{ext: e, pool: pool}
	if err := worker.Work(ctx, nil); err != nil {
		t.Fatal(err)
	}
	var state, code string
	if err := pool.QueryRow(ctx, "SELECT status,error_code FROM platform.oauth_webhook_deliveries WHERE id=$1", id).Scan(&state, &code); err != nil || state != "failed" || code != "delivery_result_unknown" {
		t.Fatal(state, code, err)
	}
}
