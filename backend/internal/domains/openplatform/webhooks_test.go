package openplatform

import (
	"crypto/rand"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/testdb"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	standardwebhooks "github.com/standard-webhooks/standard-webhooks/libraries/go"
)

var opTemplate testpg.Template

func TestMain(m *testing.M) { testpg.Run(m) }

func openPlatformTestDB(t *testing.T, httpClient *http.Client) (*pgxpool.Pool, *Extension, string) {
	t.Helper()
	ext := &Extension{WebhookHTTPClient: httpClient}
	cfg := app.Config{CursorKey: rand.Text() + rand.Text()}
	f := testdb.Open(t, app.New(nil, ext), cfg, &opTemplate)
	api, err := app.New(nil, ext).Build(f.Config, f.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	_ = api
	var uid string
	if err := f.Runtime.QueryRow(t.Context(), `INSERT INTO identity.users(username,display_name) VALUES ('wh_dev','WH Dev') RETURNING id::text`).Scan(&uid); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Runtime.Exec(t.Context(), `INSERT INTO platform.policies(scope_school,key,value,revision,updated_by) VALUES ('','open_platform.enabled','true',1,$1)`, uid); err != nil {
		t.Fatal(err)
	}
	return f.Runtime, ext, uid
}

func seedWebhookDelivery(t *testing.T, pool *pgxpool.Pool, cursorKey, uid, targetURL string) (deliveryID, plainSecret string) {
	t.Helper()
	ctx := t.Context()
	q := sqlc.New(pool)
	cid, _ := generateRandomToken(clientIDPrefix, 18)
	appRow, err := q.CreateOAuthApp(ctx, sqlc.CreateOAuthAppParams{
		OwnerID:       uid,
		ClientID:      cid,
		Name:          "Webhook Test App",
		Description:   "",
		HomepageUrl:   "",
		ClientType:    "confidential",
		SecretPrefix:  "shs_test1234",
		SecretHash:    []byte("hash"),
		RedirectUris:  []string{"https://example.org/cb"},
		AllowedScopes: []string{"catalog:read"},
		GrantTypes:    []string{"client_credentials"},
		State:         "active",
	})
	if err != nil {
		t.Fatal(err)
	}
	plainSecret, err = generateWebhookSecret()
	if err != nil {
		t.Fatal(err)
	}
	ct, err := encryptWebhookSecret(cursorKey, plainSecret)
	if err != nil {
		t.Fatal(err)
	}
	wh, err := q.CreateOAuthWebhook(ctx, sqlc.CreateOAuthWebhookParams{
		AppID:            appRow.ID,
		Url:              targetURL,
		Description:      "test",
		Events:           []string{"webhook.test"},
		SecretPrefix:     plainSecret[:12],
		SecretCiphertext: ct,
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{"type": "webhook.test", "data": map[string]any{"ok": true}})
	deliv, err := q.CreateOAuthWebhookDelivery(ctx, sqlc.CreateOAuthWebhookDeliveryParams{
		WebhookID: wh.ID,
		AppID:     appRow.ID,
		EventType: "webhook.test",
		Payload:   payload,
	})
	if err != nil {
		t.Fatal(err)
	}
	return deliv.ID, plainSecret
}

func TestWebhookWorkerStandardWebhooksSigningRedirectAndSSRF(t *testing.T) {
	t.Parallel()

	// 1) Real Standard Webhooks cryptographic verification over HTTPS.
	var verified atomic.Bool
	var expectedSecret string
	okSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		wh, err := standardwebhooks.NewWebhook(expectedSecret)
		if err != nil {
			w.WriteHeader(500)
			return
		}
		if err := wh.Verify(body, r.Header); err != nil {
			w.WriteHeader(400)
			return
		}
		verified.Store(true)
		w.WriteHeader(204)
	}))
	defer okSrv.Close()

	pool, ext, uid := openPlatformTestDB(t, okSrv.Client())
	deliveryID, sec := seedWebhookDelivery(t, pool, ext.cursorKey(), uid, okSrv.URL+"/hook")
	expectedSecret = sec

	worker := &deliverWebhookWorker{ext: ext, pool: pool}
	job := &river.Job[DeliverWebhookArgs]{
		JobRow: &rivertype.JobRow{Attempt: 1, MaxAttempts: 5},
		Args:   DeliverWebhookArgs{DeliveryID: deliveryID},
	}
	if err := worker.Work(t.Context(), job); err != nil {
		t.Fatalf("delivery failed: %v", err)
	}
	if !verified.Load() {
		t.Fatal("Standard Webhooks signature verification did not succeed")
	}
	var status, errCode string
	var httpStatus int
	if err := pool.QueryRow(t.Context(), `SELECT status, http_status, error_code FROM platform.oauth_webhook_deliveries WHERE id=$1::uuid`, deliveryID).Scan(&status, &httpStatus, &errCode); err != nil || status != "delivered" || httpStatus != 204 || errCode != "" {
		t.Fatalf("unexpected delivery row: status=%q http=%d code=%q err=%v", status, httpStatus, errCode, err)
	}

	// 2) Redirect response rejected with redirect_blocked and job cancelled without following redirect!
	var followed atomic.Bool
	redirSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/final" {
			followed.Store(true)
			w.WriteHeader(200)
			return
		}
		http.Redirect(w, r, "/final", http.StatusFound)
	}))
	defer redirSrv.Close()
	redirClient := redirSrv.Client()
	redirClient.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	ext.WebhookHTTPClient = redirClient
	redirID, _ := seedWebhookDelivery(t, pool, ext.cursorKey(), uid, redirSrv.URL+"/start")
	if err := worker.Work(t.Context(), &river.Job[DeliverWebhookArgs]{
		JobRow: &rivertype.JobRow{Attempt: 1, MaxAttempts: 5},
		Args:   DeliverWebhookArgs{DeliveryID: redirID},
	}); err == nil {
		t.Fatal("expected redirect rejection error")
	}
	if followed.Load() {
		t.Fatal("redirect was followed!")
	}
	if err := pool.QueryRow(t.Context(), `SELECT status, http_status, error_code FROM platform.oauth_webhook_deliveries WHERE id=$1::uuid`, redirID).Scan(&status, &httpStatus, &errCode); err != nil || status != "failed" || httpStatus != 302 || errCode != "redirect_blocked" {
		t.Fatalf("unexpected redirect delivery row: status=%q http=%d code=%q err=%v", status, httpStatus, errCode, err)
	}

	// 3) REAL defaultSafeWebhookClient (code.dny.dev/ssrf) blocks loopback TCP dial with ssrf_blocked!
	ext.WebhookHTTPClient = nil
	ssrfID, _ := seedWebhookDelivery(t, pool, ext.cursorKey(), uid, okSrv.URL+"/ssrf")
	if err := worker.Work(t.Context(), &river.Job[DeliverWebhookArgs]{
		JobRow: &rivertype.JobRow{Attempt: 1, MaxAttempts: 5},
		Args:   DeliverWebhookArgs{DeliveryID: ssrfID},
	}); err == nil {
		t.Fatal("expected SSRF block error on 127.0.0.1")
	}
	if err := pool.QueryRow(t.Context(), `SELECT status, error_code FROM platform.oauth_webhook_deliveries WHERE id=$1::uuid`, ssrfID).Scan(&status, &errCode); err != nil || status != "failed" || errCode != "ssrf_blocked" {
		t.Fatalf("expected failed/ssrf_blocked, got status=%q code=%q err=%v", status, errCode, err)
	}

	// 4) ExpireOpenPlatformWorker cleans up expired codes, PKCE, PKCE challenges, tokens, and 30d+ deliveries.
	if _, err := pool.Exec(t.Context(), `INSERT INTO platform.oauth_pkce_challenges(client_id, challenge_hash, expires_at) VALUES ('shc_expire_test_12345', $1, now() - interval '2 hours')`, sha256Bytes("old-ch")); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), `UPDATE platform.oauth_webhook_deliveries SET created_at = now() - interval '31 days' WHERE id = $1::uuid`, ssrfID); err != nil {
		t.Fatal(err)
	}
	expWorker := &expireOpenPlatformWorker{pool: pool}
	if err := expWorker.Work(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	var remChallenges, remOldDeliv int
	if err := pool.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM platform.oauth_pkce_challenges WHERE client_id='shc_expire_test_12345'), (SELECT count(*) FROM platform.oauth_webhook_deliveries WHERE id=$1::uuid)`, ssrfID).Scan(&remChallenges, &remOldDeliv); err != nil || remChallenges != 0 || remOldDeliv != 0 {
		t.Fatalf("expected expired records removed: challenges=%d deliv=%d err=%v", remChallenges, remOldDeliv, err)
	}
}
