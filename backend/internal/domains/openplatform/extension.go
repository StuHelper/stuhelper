// Package openplatform implements the OAuth 2.1 authorization server (backed by
// authelia.com/provider/oauth2, Apache-2.0), developer application portal,
// Standard Webhooks delivery worker (standard-webhooks, MIT; code.dny.dev/ssrf,
// MIT), and Bearer-authenticated Open APIs.
package openplatform

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	fosite "authelia.com/provider/oauth2"
	"authelia.com/provider/oauth2/compose"
	"code.dny.dev/ssrf"
	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"golang.org/x/crypto/bcrypt"
)

const (
	capabilityName      = "open_platform"
	managePermission    = "open_platform.manage"
	maxAppsPerUser      = 10
	maxWebhooksPerApp   = 5
	maxRedirectURIs     = 10
	webhookSecretPrefix = "whsec_"
	clientIDPrefix      = "shc_"
	clientSecretPrefix  = "shs_"
	bcryptCost          = 10
)

var (
	enabledSpec  = app.BoolSpec("open_platform.enabled", false, true)
	approvalSpec = app.BoolSpec("open_platform.app_approval_required", false, true)

	// Canonical OAuth 2.0 scopes exposed by the open platform.
	allScopes = []string{
		"profile:read",
		"catalog:read",
		"groups:read",
		"public_reviews:read",
		"offline_access",
	}
	clientCredentialsScopes = []string{
		"catalog:read",
		"groups:read",
		"public_reviews:read",
	}
	// Canonical outbound webhook event types.
	allWebhookEvents = []string{
		"webhook.test",
		"oauth.grant.revoked",
		"open_platform.app.approved",
		"open_platform.app.suspended",
	}

	readOnlySnapshot = pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	}
)

var (
	_ app.PolicyRegistrar      = (*Extension)(nil)
	_ app.WorkerRegistrar      = (*Extension)(nil)
	_ app.PeriodicJobRegistrar = (*Extension)(nil)
	_ app.ClosureCleaner       = (*Extension)(nil)
)

type Extension struct {
	// WebhookHTTPClient is nil in production, defaulting to a code.dny.dev/ssrf
	// protected HTTPS-only client with redirect following disabled. Tests may
	// inject a custom *http.Client for local httptest.Server verification.
	WebhookHTTPClient *http.Client

	defaultClientOnce sync.Once
	defaultClient     *http.Client

	api      *app.API
	store    *pgStore
	provider fosite.Provider
}

func (*Extension) Capability() string { return capabilityName }

func (*Extension) RegisterPolicies(r *app.Registry) {
	r.Add(enabledSpec)
	r.Add(approvalSpec)
}

func (e *Extension) RegisterWorkers(w *river.Workers, pool *pgxpool.Pool) error {
	river.AddWorker(w, &deliverWebhookWorker{ext: e, pool: pool})
	river.AddWorker(w, &expireOpenPlatformWorker{pool: pool})
	return nil
}

func (*Extension) PeriodicJobs() ([]*river.PeriodicJob, map[string]river.QueueConfig) {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(
			river.PeriodicInterval(time.Hour),
			func() (river.JobArgs, *river.InsertOpts) {
				return ExpireOpenPlatformArgs{}, &river.InsertOpts{
					UniqueOpts: river.UniqueOpts{ByPeriod: time.Hour},
				}
			},
			&river.PeriodicJobOpts{RunOnStart: false},
		),
	}, nil
}

func (e *Extension) Register(a *app.API) {
	e.api = a
	e.store = &pgStore{pool: a.Pool()}
	e.provider = newOAuthProvider(a.Config(), e.store)
	e.registerOAuth(a)
	e.registerApps(a)
	e.registerWebhooks(a)
}

func newOAuthProvider(cfg app.Config, store *pgStore) fosite.Provider {
	seed := cfg.CursorKey
	if seed == "" {
		// Offline OpenAPI export runs without runtime secrets.
		seed = "stuhelper-offline-export-placeholder"
	}
	hmacSecret := sha256.Sum256([]byte("stuhelper:oauth-hmac:v1:" + seed))
	fcfg := &fosite.Config{
		AccessTokenLifespan:            time.Hour,
		RefreshTokenLifespan:           30 * 24 * time.Hour,
		AuthorizeCodeLifespan:          5 * time.Minute,
		GlobalSecret:                   hmacSecret[:],
		EnforcePKCE:                    true,
		EnablePKCEPlainChallengeMethod: false,
		RefreshTokenScopes:             []string{"offline_access"},
		ScopeStrategy:                  fosite.ExactScopeStrategy,
		HashCost:                       bcryptCost,
		SendDebugMessagesToClients:     false,
	}
	strategy := compose.NewOAuth2HMACStrategy(fcfg)
	return compose.Compose(
		fcfg,
		store,
		&compose.CommonStrategy{CoreStrategy: strategy},
		compose.OAuth2AuthorizeExplicitFactory,
		compose.OAuth2RefreshTokenGrantFactory,
		compose.OAuth2ClientCredentialsGrantFactory,
		compose.OAuth2PKCEFactory,
		compose.OAuth2TokenRevocationFactory,
		compose.OAuth2TokenIntrospectionFactory,
	)
}

func revokeAppArtifacts(ctx context.Context, q *sqlc.Queries, appID string, fullRevoke bool) error {
	if err := q.DeleteOAuthCodesForApp(ctx, appID); err != nil {
		return err
	}
	if err := q.DeleteOAuthPKCEForApp(ctx, appID); err != nil {
		return err
	}
	if err := q.RevokeOAuthTokensForApp(ctx, appID); err != nil {
		return err
	}
	if fullRevoke {
		if err := q.DisableOAuthWebhooksForApp(ctx, appID); err != nil {
			return err
		}
		if err := q.InsertDeletionNoticesForApp(ctx, appID); err != nil {
			return err
		}
		if err := q.DeleteAllOAuthGrantsForApp(ctx, appID); err != nil {
			return err
		}
	}
	return nil
}

// CloseAccount revokes all OAuth grants/codes/tokens for the closing user AND
// revokes every developer application owned by that user in deterministic lock order.
func (*Extension) CloseAccount(ctx context.Context, tx pgx.Tx, uid string) error {
	q := sqlc.New(tx)
	// Serialize notices with simultaneous scope reductions on third-party
	// apps as well as revocation of apps owned by this account.
	apps, err := q.LockOAuthAppsForClosure(ctx, uid)
	if err != nil {
		return err
	}
	for _, client := range apps {
		if !client.Owned {
			continue
		}
		appID := client.ID
		if _, err := q.TransitionOAuthAppState(ctx, sqlc.TransitionOAuthAppStateParams{
			ID:             appID,
			State:          "revoked",
			DecisionReason: "",
		}); err != nil {
			return err
		}
		if err := revokeAppArtifacts(ctx, q, appID, true); err != nil {
			return err
		}
	}
	if err := q.InsertDeletionNoticesForUser(ctx, uid); err != nil {
		return err
	}
	if err := q.DeleteAllOAuthGrantsForUser(ctx, uid); err != nil {
		return err
	}
	if err := q.DeleteOAuthCodesForUser(ctx, uid); err != nil {
		return err
	}
	if err := q.DeleteOAuthPKCEForUser(ctx, uid); err != nil {
		return err
	}
	return q.RevokeOAuthTokensForUser(ctx, uid)
}

type out[T any] struct{ Body T }

func reply[T any](v T, err error) (*out[T], error) {
	return &out[T]{Body: v}, app.ResourceError(err)
}

func op(method, path, id string) huma.Operation {
	return huma.Operation{Method: method, Path: path, OperationID: id}
}

type Mutation struct {
	Key string `header:"Idempotency-Key" required:"true" minLength:"1" maxLength:"128"`
}

func readOpenPlatformPolicies(ctx context.Context, q *sqlc.Queries) (enabled, approvalRequired bool, err error) {
	rows, err := q.Settings(ctx, "")
	if err != nil {
		return false, true, err
	}
	values, err := app.ResolvePolicies(rows, "", []app.Definition{enabledSpec, approvalSpec})
	if err != nil {
		return false, true, err
	}
	en, _ := app.PolicyValue(values, enabledSpec)
	ap, _ := app.PolicyValue(values, approvalSpec)
	return en, ap, nil
}

func generateRandomToken(prefix string, rawBytes int) (string, error) {
	buf := make([]byte, rawBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return prefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

func generateWebhookSecret() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return webhookSecretPrefix + base64.StdEncoding.EncodeToString(buf), nil
}

func hashClientSecret(secret string) ([]byte, error) {
	return bcrypt.GenerateFromPassword([]byte(secret), bcryptCost)
}

func sha256Bytes(s string) []byte {
	sum := sha256.Sum256([]byte(s))
	return sum[:]
}

const webhookCipherVersion byte = 1

func deriveWebhookKey(secret string) []byte {
	sum := sha256.Sum256([]byte("stuhelper:webhook-secret:v1:" + secret))
	return sum[:]
}

func deriveWebhookKeyID(secret string) [8]byte {
	sum := sha256.Sum256([]byte("stuhelper:webhook-key-id:v1:" + secret))
	var id [8]byte
	copy(id[:], sum[:8])
	return id
}

func webhookKeysFromConfig(cfg app.Config) []string {
	keys := make([]string, 0, 4)
	add := func(k string) {
		k = strings.TrimSpace(k)
		if k != "" && !slices.Contains(keys, k) {
			keys = append(keys, k)
		}
	}
	if strings.TrimSpace(cfg.WebhookSecretKey) != "" {
		// Dedicated webhook secret key is isolated from STUHELPER_CURSOR_KEY; only explicit
		// primary + previous rotation keys are accepted.
		add(cfg.WebhookSecretKey)
		if cfg.WebhookSecretKeysPrev != "" {
			for _, part := range strings.Split(cfg.WebhookSecretKeysPrev, ",") {
				add(part)
			}
		}
		return keys
	}
	add(cfg.CursorKey)
	return keys
}

func (e *Extension) webhookKeyring() []string {
	if e != nil && e.api != nil {
		return webhookKeysFromConfig(e.api.Config())
	}
	return nil
}

func encryptWebhookSecret(primaryKey, plaintext string) ([]byte, error) {
	if primaryKey == "" {
		return nil, errors.New("webhook secret encryption key not configured")
	}
	block, err := aes.NewCipher(deriveWebhookKey(primaryKey))
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	keyID := deriveWebhookKeyID(primaryKey)
	header := make([]byte, 0, 1+len(keyID)+len(nonce))
	header = append(header, webhookCipherVersion)
	header = append(header, keyID[:]...)
	header = append(header, nonce...)
	return gcm.Seal(header, nonce, []byte(plaintext), header[:1+len(keyID)]), nil
}

func decryptWebhookSecretWithKeys(keys []string, ciphertext []byte) (string, error) {
	if len(keys) == 0 {
		return "", errors.New("webhook secret keyring empty")
	}
	if len(ciphertext) <= 1+8+12 || ciphertext[0] != webhookCipherVersion {
		return "", errors.New("unsupported webhook secret ciphertext version")
	}
	var wanted [8]byte
	copy(wanted[:], ciphertext[1:9])
	aad := ciphertext[:9]
	for _, k := range keys {
		if deriveWebhookKeyID(k) != wanted {
			continue
		}
		block, err := aes.NewCipher(deriveWebhookKey(k))
		if err != nil {
			return "", err
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			return "", err
		}
		ns := gcm.NonceSize()
		if len(ciphertext) <= 9+ns {
			return "", errors.New("corrupt webhook secret ciphertext")
		}
		plain, err := gcm.Open(nil, ciphertext[9:9+ns], ciphertext[9+ns:], aad)
		if err == nil {
			return string(plain), nil
		}
	}
	return "", errors.New("unable to decrypt webhook secret with configured keys")
}

func isValidPort(port string) bool {
	if port == "" {
		return true
	}
	if port[0] == '0' {
		return false
	}
	n, err := strconv.Atoi(port)
	return err == nil && n >= 1 && n <= 65535
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") || host == "::1" {
		return true
	}
	addr, err := netip.ParseAddr(host)
	// Strictly accept canonical IPv4 loopback (127.0.0.0/8) only; reject IPv4-mapped IPv6 (::ffff:127.0.0.1)
	// and non-canonical IPv6 spellings so Go and browser URL validation match identically.
	return err == nil && addr.Is4() && addr.IsLoopback()
}

func validateRedirectURI(raw string, allowLoopbackHTTP bool) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 512 || strings.ContainsAny(s, " \t\r\n") {
		return "", app.Invalid()
	}
	u, err := url.Parse(s)
	if err != nil || !u.IsAbs() || u.Host == "" || u.User != nil || u.Fragment != "" {
		return "", app.Invalid()
	}
	// Reject explicit empty ports (e.g. "http://localhost:/cb", "http://[::1]:/cb", "https://app.example.org:/cb").
	if strings.HasSuffix(u.Host, ":") {
		return "", app.Invalid()
	}
	port := u.Port()
	host := u.Hostname()
	if host == "" || !isValidPort(port) {
		return "", app.Invalid()
	}
	// Reject non-IPv6 literals wrapped in brackets (e.g. "http://[127.0.0.1]:8080/cb" or "http://[localhost]:8080/cb").
	if strings.HasPrefix(u.Host, "[") {
		if addr, addrErr := netip.ParseAddr(host); addrErr != nil || !addr.Is6() {
			return "", app.Invalid()
		}
	}
	switch u.Scheme {
	case "https":
		return s, nil
	case "http":
		// RFC 8252 Section 7.3 & RFC 9700 Section 2.6 permit loopback HTTP redirect URIs for public/native clients only.
		if !allowLoopbackHTTP || !isLoopbackHost(host) {
			return "", app.Invalid()
		}
		return s, nil
	default:
		return "", app.Invalid()
	}
}

func validateRedirectURIs(uris []string, requireAtLeastOne, allowLoopbackHTTP bool) ([]string, error) {
	if len(uris) > maxRedirectURIs {
		return nil, app.Invalid()
	}
	out := make([]string, 0, len(uris))
	for _, raw := range uris {
		cleaned, err := validateRedirectURI(raw, allowLoopbackHTTP)
		if err != nil {
			return nil, err
		}
		if slices.Contains(out, cleaned) {
			return nil, app.Invalid()
		}
		out = append(out, cleaned)
	}
	if requireAtLeastOne && len(out) == 0 {
		return nil, app.Invalid()
	}
	return out, nil
}

func validateHomepageURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	if len(s) > 512 || strings.ContainsAny(s, " \t\r\n") {
		return "", app.Invalid()
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return "", app.Invalid()
	}
	return s, nil
}

func validateWebhookURL(raw string, allowLoopbackForTests bool) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 512 || strings.ContainsAny(s, " \t\r\n") {
		return "", app.Invalid()
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
		return "", app.Invalid()
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return "", app.Invalid()
	}
	if !allowLoopbackForTests {
		if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
			return "", app.Invalid()
		}
		if addr, perr := netip.ParseAddr(host); perr == nil {
			if !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() {
				return "", app.Invalid()
			}
		}
		if port := u.Port(); port != "" && port != "443" {
			return "", app.Invalid()
		}
	}
	return s, nil
}

func (e *Extension) effectiveScopes() []string {
	out := slices.Clone(allScopes)
	if e != nil && e.api != nil {
		for _, spec := range e.api.OpenDataScopes() {
			if !slices.Contains(out, spec.Scope) {
				out = append(out, spec.Scope)
			}
		}
	}
	return out
}

func (e *Extension) effectiveClientCredentialsScopes() []string {
	out := slices.Clone(clientCredentialsScopes)
	if e != nil && e.api != nil {
		for _, spec := range e.api.OpenDataScopes() {
			if spec.ClientCredentials && !slices.Contains(out, spec.Scope) {
				out = append(out, spec.Scope)
			}
		}
	}
	return out
}

func validateAllowedScopesWith(scopes []string, clientType string, grants, allowedAll, allowedCC []string) ([]string, error) {
	if len(scopes) == 0 || len(scopes) > len(allowedAll) {
		return nil, app.Invalid()
	}
	out := make([]string, 0, len(scopes))
	for _, raw := range scopes {
		s := strings.TrimSpace(raw)
		if !slices.Contains(allowedAll, s) || slices.Contains(out, s) {
			return nil, app.Invalid()
		}
		out = append(out, s)
	}
	// If client_credentials is the ONLY grant type, disallow user-only scopes.
	onlyCC := len(grants) == 1 && grants[0] == "client_credentials"
	if onlyCC {
		for _, s := range out {
			if !slices.Contains(allowedCC, s) {
				return nil, app.Invalid()
			}
		}
	}
	// Public clients cannot use client_credentials.
	if clientType == "public" && slices.Contains(grants, "client_credentials") {
		return nil, app.Invalid()
	}
	// offline_access requires refresh_token grant.
	if slices.Contains(out, "offline_access") && !slices.Contains(grants, "refresh_token") {
		return nil, app.Invalid()
	}
	return out, nil
}

func validateGrantTypes(grants *[]string, clientType string, allowDefault bool) ([]string, error) {
	if grants == nil {
		if !allowDefault {
			return nil, app.Invalid()
		}
		if clientType == "public" {
			return []string{"authorization_code", "refresh_token"}, nil
		}
		return []string{"authorization_code", "refresh_token", "client_credentials"}, nil
	}
	if len(*grants) == 0 {
		return nil, app.Invalid()
	}
	valid := []string{"authorization_code", "refresh_token", "client_credentials"}
	out := make([]string, 0, len(*grants))
	for _, raw := range *grants {
		g := strings.TrimSpace(raw)
		if !slices.Contains(valid, g) || slices.Contains(out, g) {
			return nil, app.Invalid()
		}
		if clientType == "public" && g == "client_credentials" {
			return nil, app.Invalid()
		}
		out = append(out, g)
	}
	// refresh_token requires authorization_code.
	if slices.Contains(out, "refresh_token") && !slices.Contains(out, "authorization_code") {
		return nil, app.Invalid()
	}
	return out, nil
}

func validateWebhookEvents(events []string) ([]string, error) {
	if len(events) == 0 || len(events) > len(allWebhookEvents) {
		return nil, app.Invalid()
	}
	out := make([]string, 0, len(events))
	for _, raw := range events {
		ev := strings.TrimSpace(raw)
		if !slices.Contains(allWebhookEvents, ev) || slices.Contains(out, ev) {
			return nil, app.Invalid()
		}
		out = append(out, ev)
	}
	return out, nil
}

func defaultSafeWebhookClient() *http.Client {
	guardian := ssrf.New(ssrf.WithPorts(443))
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
		Control:   guardian.Safe,
	}
	transport := &http.Transport{
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          16,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	return &http.Client{
		Transport: transport,
		Timeout:   10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func (e *Extension) webhookClient() *http.Client {
	if e.WebhookHTTPClient != nil {
		return e.WebhookHTTPClient
	}
	e.defaultClientOnce.Do(func() {
		e.defaultClient = defaultSafeWebhookClient()
	})
	return e.defaultClient
}

func (e *Extension) primaryWebhookKey() string {
	keys := e.webhookKeyring()
	if len(keys) == 0 {
		return ""
	}
	return keys[0]
}

func nonNilSlice(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func timeCursorScope(prefix, actor string, parts ...string) string {
	return fmt.Sprintf("%s:%s:%s", prefix, actor, strings.Join(parts, ":"))
}
