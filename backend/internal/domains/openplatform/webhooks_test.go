package openplatform

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	fosite "authelia.com/provider/oauth2"
	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/testdb"
	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"
	standardwebhooks "github.com/standard-webhooks/standard-webhooks/libraries/go"
)

var opTemplate testpg.Template

func TestMain(m *testing.M) { testpg.Run(m) }

func openPlatformTestDB(t *testing.T, httpClient *http.Client, cfgOverrides ...func(*app.Config)) (*pgxpool.Pool, *Extension, string) {
	t.Helper()
	ext := &Extension{WebhookHTTPClient: httpClient}
	cfg := app.Config{CursorKey: rand.Text() + rand.Text()}
	for _, fn := range cfgOverrides {
		fn(&cfg)
	}
	f := testdb.Open(t, app.New(nil, ext), cfg, &opTemplate)
	buildCfg := f.Config
	for _, fn := range cfgOverrides {
		fn(&buildCfg)
	}
	api, err := app.New(nil, ext).Build(buildCfg, f.Runtime)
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

func seedWebhookDelivery(t *testing.T, pool *pgxpool.Pool, primaryKey, uid, targetURL, appState, eventType string, appRev int32) (appID, deliveryID, plainSecret string) {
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
		State:         appState,
	})
	if err != nil {
		t.Fatal(err)
	}
	plainSecret, err = generateWebhookSecret()
	if err != nil {
		t.Fatal(err)
	}
	ct, err := encryptWebhookSecret(primaryKey, plainSecret)
	if err != nil {
		t.Fatal(err)
	}
	wh, err := q.CreateOAuthWebhook(ctx, sqlc.CreateOAuthWebhookParams{
		AppID:            appRow.ID,
		Url:              targetURL,
		Description:      "test",
		Events:           []string{"webhook.test", "open_platform.app.suspended"},
		SecretPrefix:     plainSecret[:12],
		SecretCiphertext: ct,
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, _ := json.Marshal(map[string]any{"type": eventType, "data": map[string]any{"app_id": appRow.ID, "revision": appRev}})
	deliv, err := q.CreateOAuthWebhookDelivery(ctx, sqlc.CreateOAuthWebhookDeliveryParams{
		WebhookID:   wh.ID,
		AppID:       appRow.ID,
		AppRevision: appRev,
		EventType:   eventType,
		Payload:     payload,
	})
	if err != nil {
		t.Fatal(err)
	}
	return appRow.ID, deliv.ID, plainSecret
}

func TestWebhookWorkerStandardWebhooksSigningRedirectSSRFAndLifecycle(t *testing.T) {
	t.Parallel()

	// 1) Real Standard Webhooks cryptographic verification over HTTPS.
	var verified atomic.Int32
	var expectedSecret atomic.Value
	okSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		wh, err := standardwebhooks.NewWebhook(expectedSecret.Load().(string))
		if err != nil {
			w.WriteHeader(500)
			return
		}
		if err := wh.Verify(body, r.Header); err != nil {
			w.WriteHeader(400)
			return
		}
		verified.Add(1)
		w.WriteHeader(204)
	}))
	defer okSrv.Close()

	pool, ext, uid := openPlatformTestDB(t, okSrv.Client())
	_, deliveryID, sec := seedWebhookDelivery(t, pool, ext.primaryWebhookKey(), uid, okSrv.URL+"/hook", "active", "webhook.test", 0)
	expectedSecret.Store(sec)

	worker := &deliverWebhookWorker{ext: ext, pool: pool}
	job := &river.Job[DeliverWebhookArgs]{
		JobRow: &rivertype.JobRow{Attempt: 1, MaxAttempts: 5},
		Args:   DeliverWebhookArgs{DeliveryID: deliveryID},
	}
	if err := worker.Work(t.Context(), job); err != nil {
		t.Fatalf("delivery failed: %v", err)
	}
	if verified.Load() != 1 {
		t.Fatal("Standard Webhooks signature verification did not succeed")
	}
	var status, errCode string
	var httpStatus int
	if err := pool.QueryRow(t.Context(), `SELECT status, http_status, error_code FROM platform.oauth_webhook_deliveries WHERE id=$1::uuid`, deliveryID).Scan(&status, &httpStatus, &errCode); err != nil || status != "delivered" || httpStatus != 204 || errCode != "" {
		t.Fatalf("unexpected delivery row: status=%q http=%d code=%q err=%v", status, httpStatus, errCode, err)
	}

	// 2) M3D-03: open_platform.app.suspended IS delivered while app is suspended at matching revision,
	//    and stale suspend event after app restore is marked failed/superseded with 0 requests!
	_, suspDeliveryID, suspSec := seedWebhookDelivery(t, pool, ext.primaryWebhookKey(), uid, okSrv.URL+"/susp", "suspended", "open_platform.app.suspended", 1)
	expectedSecret.Store(suspSec)
	if err := worker.Work(t.Context(), &river.Job[DeliverWebhookArgs]{
		JobRow: &rivertype.JobRow{Attempt: 1, MaxAttempts: 5},
		Args:   DeliverWebhookArgs{DeliveryID: suspDeliveryID},
	}); err != nil {
		t.Fatalf("suspend event delivery failed: %v", err)
	}
	if verified.Load() != 2 {
		t.Fatalf("expected suspended webhook delivered (count=2), got %d", verified.Load())
	}
	if err := pool.QueryRow(t.Context(), `SELECT status, http_status, error_code FROM platform.oauth_webhook_deliveries WHERE id=$1::uuid`, suspDeliveryID).Scan(&status, &httpStatus, &errCode); err != nil || status != "delivered" || httpStatus != 204 {
		t.Fatalf("unexpected suspend delivery row: status=%q http=%d code=%q err=%v", status, httpStatus, errCode, err)
	}

	// Stale suspend event after app was already restored to active (revision 2) -> superseded, 0 HTTP calls!
	staleAppID, staleSuspID, staleSec := seedWebhookDelivery(t, pool, ext.primaryWebhookKey(), uid, okSrv.URL+"/stale", "suspended", "open_platform.app.suspended", 1)
	expectedSecret.Store(staleSec)
	if _, err := sqlc.New(pool).TransitionOAuthAppState(t.Context(), sqlc.TransitionOAuthAppStateParams{ID: staleAppID, State: "active"}); err != nil {
		t.Fatal(err)
	}
	beforeCount := verified.Load()
	if err := worker.Work(t.Context(), &river.Job[DeliverWebhookArgs]{
		JobRow: &rivertype.JobRow{Attempt: 1, MaxAttempts: 5},
		Args:   DeliverWebhookArgs{DeliveryID: staleSuspID},
	}); err != nil {
		t.Fatalf("stale suspend worker err: %v", err)
	}
	if verified.Load() != beforeCount {
		t.Fatal("stale suspend webhook was sent after app restore!")
	}
	if err := pool.QueryRow(t.Context(), `SELECT status, error_code FROM platform.oauth_webhook_deliveries WHERE id=$1::uuid`, staleSuspID).Scan(&status, &errCode); err != nil || status != "failed" || errCode != "superseded" {
		t.Fatalf("expected failed/superseded, got status=%q code=%q err=%v", status, errCode, err)
	}

	// M3D-03: Stale open_platform.app.approved (r2) after suspend (r3) and restore (r4, back to active!) MUST be superseded with 0 HTTP requests!
	cycAppID, staleApprID, staleApprSec := seedWebhookDelivery(t, pool, ext.primaryWebhookKey(), uid, okSrv.URL+"/stale-approved", "active", "open_platform.app.approved", 2)
	expectedSecret.Store(staleApprSec)
	// Advance app revision: r1->r2 (approved), r2->r3 (suspended), r3->r4 (restored active).
	for _, st := range []string{"active", "suspended", "active"} {
		if _, err := sqlc.New(pool).TransitionOAuthAppState(t.Context(), sqlc.TransitionOAuthAppStateParams{ID: cycAppID, State: st}); err != nil {
			t.Fatal(err)
		}
	}
	beforeApprCount := verified.Load()
	if err := worker.Work(t.Context(), &river.Job[DeliverWebhookArgs]{
		JobRow: &rivertype.JobRow{Attempt: 1, MaxAttempts: 5},
		Args:   DeliverWebhookArgs{DeliveryID: staleApprID},
	}); err != nil {
		t.Fatalf("stale approved worker err: %v", err)
	}
	if verified.Load() != beforeApprCount {
		t.Fatal("M3D-03 regression: stale r2 approved webhook was delivered after suspend+restore to r4!")
	}
	if err := pool.QueryRow(t.Context(), `SELECT status, error_code FROM platform.oauth_webhook_deliveries WHERE id=$1::uuid`, staleApprID).Scan(&status, &errCode); err != nil || status != "failed" || errCode != "superseded" {
		t.Fatalf("expected failed/superseded for stale approved event, got status=%q code=%q err=%v", status, errCode, err)
	}

	// 3) M3D-04: DB write failure (deterministic server-side lock_timeout) after HTTP 400 MUST NOT return river.JobCancelError!
	badSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer badSrv.Close()
	ext.WebhookHTTPClient = badSrv.Client()
	_, lockDelivID, _ := seedWebhookDelivery(t, pool, ext.primaryWebhookKey(), uid, badSrv.URL+"/400", "active", "webhook.test", 0)
	// Use a separate pool with PostgreSQL server-side lock_timeout=50ms so UPDATE fails deterministically with 55P03.
	ltCfg := pool.Config().Copy()
	ltCfg.ConnConfig.RuntimeParams["lock_timeout"] = "50ms"
	ltPool, err := pgxpool.NewWithConfig(t.Context(), ltCfg)
	if err != nil {
		t.Fatal(err)
	}
	defer ltPool.Close()
	ltWorker := &deliverWebhookWorker{ext: ext, pool: ltPool}

	blockerTx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := blockerTx.Exec(t.Context(), `SELECT 1 FROM platform.oauth_webhook_deliveries WHERE id=$1::uuid FOR UPDATE`, lockDelivID); err != nil {
		_ = blockerTx.Rollback(t.Context())
		t.Fatal(err)
	}
	workErr := ltWorker.Work(t.Context(), &river.Job[DeliverWebhookArgs]{
		JobRow: &rivertype.JobRow{Attempt: 1, MaxAttempts: 5},
		Args:   DeliverWebhookArgs{DeliveryID: lockDelivID},
	})
	_ = blockerTx.Rollback(t.Context())
	if workErr == nil {
		t.Fatal("expected DB lock_timeout error while delivery row locked")
	}
	var cancelErr *rivertype.JobCancelError
	if errors.As(workErr, &cancelErr) {
		t.Fatalf("M3D-04 regression: returned JobCancelError despite failed status persistence: %v", workErr)
	}
	// Verify DB row remained pending (not orphaned as cancelled).
	if err := pool.QueryRow(t.Context(), `SELECT status FROM platform.oauth_webhook_deliveries WHERE id=$1::uuid`, lockDelivID).Scan(&status); err != nil || status != "pending" {
		t.Fatalf("expected status=pending after lock_timeout, got %q err=%v", status, err)
	}
	// Once row lock is released, retry persists terminal client_error and cancels cleanly!
	retryErr := worker.Work(t.Context(), &river.Job[DeliverWebhookArgs]{
		JobRow: &rivertype.JobRow{Attempt: 2, MaxAttempts: 5},
		Args:   DeliverWebhookArgs{DeliveryID: lockDelivID},
	})
	if !errors.As(retryErr, &cancelErr) {
		t.Fatalf("expected JobCancelError after status persisted, got %v", retryErr)
	}
	if err := pool.QueryRow(t.Context(), `SELECT status, http_status, error_code FROM platform.oauth_webhook_deliveries WHERE id=$1::uuid`, lockDelivID).Scan(&status, &httpStatus, &errCode); err != nil || status != "failed" || httpStatus != 400 || errCode != "client_error" {
		t.Fatalf("unexpected persisted retry row: status=%q http=%d code=%q err=%v", status, httpStatus, errCode, err)
	}

	// 4) Redirect response rejected with redirect_blocked and job cancelled without following redirect!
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
	_, redirID, _ := seedWebhookDelivery(t, pool, ext.primaryWebhookKey(), uid, redirSrv.URL+"/start", "active", "webhook.test", 0)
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

	// 5) REAL defaultSafeWebhookClient (code.dny.dev/ssrf) blocks loopback TCP dial with ssrf_blocked!
	ext.WebhookHTTPClient = nil
	_, ssrfID, _ := seedWebhookDelivery(t, pool, ext.primaryWebhookKey(), uid, okSrv.URL+"/ssrf", "active", "webhook.test", 0)
	if err := worker.Work(t.Context(), &river.Job[DeliverWebhookArgs]{
		JobRow: &rivertype.JobRow{Attempt: 1, MaxAttempts: 5},
		Args:   DeliverWebhookArgs{DeliveryID: ssrfID},
	}); err == nil {
		t.Fatal("expected SSRF block error on 127.0.0.1")
	}
	if err := pool.QueryRow(t.Context(), `SELECT status, error_code FROM platform.oauth_webhook_deliveries WHERE id=$1::uuid`, ssrfID).Scan(&status, &errCode); err != nil || status != "failed" || errCode != "ssrf_blocked" {
		t.Fatalf("expected failed/ssrf_blocked, got status=%q code=%q err=%v", status, errCode, err)
	}

	// 6) M3D-05: ExpireOpenPlatformWorker uses PurgeBatches and drains >1,000 rows (1,100) in a single run!
	if _, err := pool.Exec(t.Context(), `INSERT INTO platform.oauth_pkce_challenges(client_id, challenge_hash, expires_at)
		SELECT 'shc_expire_test_12345', decode(md5(i::text), 'hex'), now() - interval '2 hours'
		FROM generate_series(1, 1100) AS i`); err != nil {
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
		t.Fatalf("M3D-05 regression: expired records remained after single sweep: challenges=%d deliv=%d err=%v", remChallenges, remOldDeliv, err)
	}
}

func TestWebhookSecretKeyRotationAndIsolation(t *testing.T) {
	t.Parallel()
	key1 := strings.Repeat("a", 32)
	key2 := strings.Repeat("b", 32)
	cursor1 := strings.Repeat("c", 32)
	cursor2 := strings.Repeat("d", 32)

	// Validate config key rules.
	if err := (app.Config{WebhookSecretKey: "short"}).ValidateWebhookSecretKeys(); err == nil {
		t.Fatal("expected error for short webhook key")
	}
	if err := (app.Config{WebhookSecretKeysPrev: key1}).ValidateWebhookSecretKeys(); err == nil {
		t.Fatal("expected error for prev keys without primary key")
	}
	if err := (app.Config{WebhookSecretKey: key2, WebhookSecretKeysPrev: key1}).ValidateWebhookSecretKeys(); err != nil {
		t.Fatalf("unexpected validation error: %v", err)
	}

	plain, err := generateWebhookSecret()
	if err != nil {
		t.Fatal(err)
	}
	// M3D-06: Dedicated WebhookSecretKey MUST NOT include CursorKey in the keyring!
	isolatedKeys := webhookKeysFromConfig(app.Config{
		CursorKey:        cursor2,
		WebhookSecretKey: key1,
	})
	if len(isolatedKeys) != 1 || isolatedKeys[0] != key1 {
		t.Fatalf("M3D-06 regression: dedicated WebhookSecretKey leaked CursorKey into keyring: got %d keys", len(isolatedKeys))
	}
	// Fallback uses CursorKey ONLY when WebhookSecretKey is unset.
	fallbackKeys := webhookKeysFromConfig(app.Config{CursorKey: cursor1})
	if len(fallbackKeys) != 1 || fallbackKeys[0] != cursor1 {
		t.Fatalf("expected single CursorKey fallback when WebhookSecretKey unset, got %d keys", len(fallbackKeys))
	}
	// Encrypted under CursorKey cannot be decrypted when dedicated WebhookSecretKey is configured without CursorKey in PREV.
	ctCursor, err := encryptWebhookSecret(cursor1, plain)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decryptWebhookSecretWithKeys(isolatedKeys, ctCursor); err == nil {
		t.Fatal("M3D-06 regression: dedicated keyring unexpectedly decrypted CursorKey ciphertext")
	}
	// Unversioned/corrupt ciphertext is strictly rejected (no legacy compatibility layer).
	if _, err := decryptWebhookSecretWithKeys(isolatedKeys, []byte(strings.Repeat("z", 40))); err == nil {
		t.Fatal("expected error for unversioned ciphertext")
	}
	// Encrypted with dedicated key1 -> rotating CursorKey from cursor1 to cursor2 does NOT break decryption!
	ct1, err := encryptWebhookSecret(key1, plain)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decryptWebhookSecretWithKeys(isolatedKeys, ct1)
	if err != nil || got != plain {
		t.Fatalf("decrypt after cursor rotation failed: got=%q err=%v", got, err)
	}
	// Rotating primary key1 -> key2 with key1 in WebhookSecretKeysPrev decrypts BOTH old ct1 and new ct2 (and still excludes CursorKey)!
	rotatedKeys := webhookKeysFromConfig(app.Config{
		CursorKey:             cursor1,
		WebhookSecretKey:      key2,
		WebhookSecretKeysPrev: key1,
	})
	if len(rotatedKeys) != 2 {
		t.Fatalf("expected exactly 2 keys in rotated keyring, got %d", len(rotatedKeys))
	}
	ct2, err := encryptWebhookSecret(rotatedKeys[0], plain)
	if err != nil {
		t.Fatal(err)
	}
	for label, ct := range map[string][]byte{"old": ct1, "new": ct2} {
		dec, derr := decryptWebhookSecretWithKeys(rotatedKeys, ct)
		if derr != nil || dec != plain {
			t.Fatalf("decrypt %s failed during key rotation: err=%v", label, derr)
		}
	}
}

func TestCanonicalLockOrderNoDeadlocks(t *testing.T) {
	t.Parallel()
	pool, _, uid := openPlatformTestDB(t, nil)
	ctx := t.Context()
	q := sqlc.New(pool)

	var user2 string
	if err := pool.QueryRow(ctx, `INSERT INTO identity.users(username,display_name) VALUES ('lock_user','Lock User') RETURNING id::text`).Scan(&user2); err != nil {
		t.Fatal(err)
	}
	cid, _ := generateRandomToken(clientIDPrefix, 18)
	appRow, err := q.CreateOAuthApp(ctx, sqlc.CreateOAuthAppParams{
		OwnerID: uid, ClientID: cid, Name: "Lock Order App", ClientType: "confidential",
		SecretPrefix: "shs_lock1234", SecretHash: []byte("hash"),
		RedirectUris: []string{"https://example.org/cb"}, AllowedScopes: []string{"profile:read"},
		GrantTypes: []string{"authorization_code", "refresh_token"}, State: "active",
	})
	if err != nil {
		t.Fatal(err)
	}
	wh, err := q.CreateOAuthWebhook(ctx, sqlc.CreateOAuthWebhookParams{
		AppID: appRow.ID, Url: "https://hooks.example.org/lock", Description: "",
		Events: []string{"oauth.grant.revoked"}, SecretPrefix: "whsec_000000", SecretCiphertext: []byte("ct"),
	})
	if err != nil {
		t.Fatal(err)
	}

	// Path 1 (M3D-02): revokeMyOAuthGrant vs revokeDeveloperApp concurrent interleaving -> ZERO deadlock!
	for range 8 {
		if err := q.UpsertOAuthUserGrant(ctx, sqlc.UpsertOAuthUserGrantParams{AppID: appRow.ID, UserID: user2, Scopes: []string{"profile:read"}}); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		errs := make([]error, 2)
		start := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			tx, err := pool.Begin(ctx)
			if err != nil {
				errs[0] = err
				return
			}
			defer func() { _ = tx.Rollback(ctx) }()
			tq := sqlc.New(tx)
			if _, err := tq.LockOAuthAppShare(ctx, appRow.ID); err != nil {
				errs[0] = err
				return
			}
			if _, err := tq.DeleteOAuthUserGrant(ctx, sqlc.DeleteOAuthUserGrantParams{AppID: appRow.ID, UserID: user2}); err != nil {
				errs[0] = err
				return
			}
			if _, err := tq.CreateOAuthWebhookDelivery(ctx, sqlc.CreateOAuthWebhookDeliveryParams{
				WebhookID: wh.ID, AppID: appRow.ID, AppRevision: 0, EventType: "oauth.grant.revoked", Payload: []byte(`{}`),
			}); err != nil {
				errs[0] = err
				return
			}
			errs[0] = tx.Commit(ctx)
		}()
		go func() {
			defer wg.Done()
			<-start
			tx, err := pool.Begin(ctx)
			if err != nil {
				errs[1] = err
				return
			}
			defer func() { _ = tx.Rollback(ctx) }()
			tq := sqlc.New(tx)
			if _, err := tq.LockOAuthApp(ctx, appRow.ID); err != nil {
				errs[1] = err
				return
			}
			if err := tq.DisableOAuthWebhooksForApp(ctx, appRow.ID); err != nil {
				errs[1] = err
				return
			}
			if err := tq.DeleteAllOAuthGrantsForApp(ctx, appRow.ID); err != nil {
				errs[1] = err
				return
			}
			errs[1] = tx.Commit(ctx)
		}()
		close(start)
		wg.Wait()
		for i, e := range errs {
			if e != nil {
				t.Fatalf("Path 1 goroutine %d failed (deadlock check): %v", i, e)
			}
		}
	}

	// Path 2 (M3D-02): auth code invalidation+token insert vs admin suspend -> ZERO deadlock!
	store := &pgStore{pool: pool}
	for i := range 8 {
		code := "code-lock-" + string(rune('a'+i))
		if err := q.CreateOAuthCode(ctx, sqlc.CreateOAuthCodeParams{
			CodeHash: sha256Bytes(code), RequestID: "req-" + code, AppID: appRow.ID,
			SubjectUserID: user2, SessionData: []byte(`{}`),
			ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(time.Minute), Valid: true},
		}); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		errs := make([]error, 2)
		start := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			txCtx, err := store.BeginTX(ctx)
			if err != nil {
				errs[0] = err
				return
			}
			defer func() { _ = store.Rollback(txCtx) }()
			if err := store.InvalidateAuthorizeCodeSession(txCtx, code); err != nil {
				// Only fosite.ErrNotFound is valid if suspend deleted the code first; ANY other error (including deadlock) fails!
				if !errors.Is(err, fosite.ErrNotFound) {
					errs[0] = err
				}
				return
			}
			if err := store.queries(txCtx).CreateOAuthToken(txCtx, sqlc.CreateOAuthTokenParams{
				SignatureHash: sha256Bytes("tok-" + code), TokenType: "access", RequestID: "req-" + code,
				AppID: appRow.ID, SubjectUserID: user2, Scopes: []string{"profile:read"},
				SessionData: []byte(`{}`), ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(time.Hour), Valid: true},
			}); err != nil {
				errs[0] = err
				return
			}
			errs[0] = store.Commit(txCtx)
		}()
		go func() {
			defer wg.Done()
			<-start
			tx, err := pool.Begin(ctx)
			if err != nil {
				errs[1] = err
				return
			}
			defer func() { _ = tx.Rollback(ctx) }()
			tq := sqlc.New(tx)
			if _, err := tq.LockOAuthApp(ctx, appRow.ID); err != nil {
				errs[1] = err
				return
			}
			if err := tq.DeleteOAuthCodesForApp(ctx, appRow.ID); err != nil {
				errs[1] = err
				return
			}
			if err := tq.RevokeOAuthTokensForApp(ctx, appRow.ID); err != nil {
				errs[1] = err
				return
			}
			errs[1] = tx.Commit(ctx)
		}()
		close(start)
		wg.Wait()
		for idx, e := range errs {
			if e != nil {
				t.Fatalf("Path 2 goroutine %d failed (deadlock check): %v", idx, e)
			}
		}
	}
}

func TestLoopbackRedirectURIMatrix(t *testing.T) {
	t.Parallel()
	cases := []struct {
		uri               string
		allowLoopbackHTTP bool
		ok                bool
	}{
		{"https://app.example.org/cb", false, true},
		{"https://app.example.org/cb", true, true},
		{"https://app.example.org:443/cb", false, true},
		{"http://127.0.0.1/cb", true, true},
		{"http://127.0.0.1:8787/cb", true, true},
		{"http://127.0.0.2:8080/cb", true, true},
		{"http://127.255.255.254:9000/cb", true, true},
		{"http://localhost/cb", true, true},
		{"http://localhost:3000/cb", true, true},
		{"http://[::1]/cb", true, true},
		{"http://[::1]:8080/cb", true, true},
		{"http://127.0.0.1:8787/cb", false, false},
		{"http://localhost:/cb", true, false},
		{"http://127.0.0.1:/cb", true, false},
		{"http://[::1]:/cb", true, false},
		{"https://app.example.org:/cb", false, false},
		{"https://[::1]:/cb", false, false},
		{"http://[127.0.0.1]:8080/cb", true, false},
		{"http://[localhost]:8080/cb", true, false},
		{"http://[::ffff:127.0.0.1]:8080/cb", true, false},
		{"http://[0:0:0:0:0:0:0:1]:8080/cb", true, false},
		{"http://127.1:8080/cb", true, false},
		{"http://127.0.0.2:65536/cb", true, false},
		{"http://127.0.0.2:0/cb", true, false},
		{"http://127.0.0.2:080/cb", true, false},
		{"http://128.0.0.1:8080/cb", true, false},
		{"http://evil.example.org/cb", true, false},
		{"https://app.example.org/cb#frag", true, false},
		{"https://user:pass@app.example.org/cb", true, false},
		{"javascript:alert(1)", true, false},
	}
	for _, tc := range cases {
		_, err := validateRedirectURI(tc.uri, tc.allowLoopbackHTTP)
		if (err == nil) != tc.ok {
			t.Fatalf("validateRedirectURI(%q, %t) err=%v wantOK=%t", tc.uri, tc.allowLoopbackHTTP, err, tc.ok)
		}
	}
}
