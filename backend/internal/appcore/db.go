package appcore

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/db"
	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	"go.uber.org/fx"
)

type Config struct {
	Timing             *SessionTiming
	UpstreamCandidates string
	Push               PushGateway
	// StorageRoot selects an isolated local store. Empty uses the configured driver.
	StorageRoot, SSOOrigin                                          string
	DatabaseURL, RuntimeRole, Addr, Origins, CursorKey              string
	WebhookSecretKey, WebhookSecretKeysPrev                         string
	TrustedProxies                                                  string
	MobileRedirectURIs, WechatAppID, WechatAppSecret, WechatAPIBase string
	DevSeed, LocalAuth                                              bool
	LegalMinReadSeconds                                             int
	OIDCIssuer, OIDCClientID, OIDCClientSecret, OIDCRedirectURL     string
}

func (c Config) MinReadDuration() time.Duration {
	if c.LegalMinReadSeconds > 0 {
		return time.Duration(c.LegalMinReadSeconds) * time.Second
	}
	return 20 * time.Second
}

func Env() Config {
	c := Config{
		Timing:                timingEnv(),
		UpstreamCandidates:    os.Getenv("STUHELPER_OIDC_UPSTREAM_CANDIDATES"),
		DatabaseURL:           os.Getenv("DATABASE_URL"),
		RuntimeRole:           os.Getenv("STUHELPER_RUNTIME_ROLE"),
		Addr:                  os.Getenv("STUHELPER_ADDR"),
		Origins:               os.Getenv("STUHELPER_ORIGINS"),
		SSOOrigin:             strings.TrimSpace(os.Getenv("STUHELPER_SSO_ORIGIN")),
		CursorKey:             os.Getenv("STUHELPER_CURSOR_KEY"),
		WebhookSecretKey:      strings.TrimSpace(os.Getenv("STUHELPER_WEBHOOK_SECRET_KEY")),
		WebhookSecretKeysPrev: strings.TrimSpace(os.Getenv("STUHELPER_WEBHOOK_SECRET_KEYS_PREV")),
		TrustedProxies:        strings.TrimSpace(os.Getenv("STUHELPER_TRUSTED_PROXIES")),
		MobileRedirectURIs:    os.Getenv("STUHELPER_MOBILE_REDIRECT_URIS"),
		WechatAppID:           strings.TrimSpace(os.Getenv("STUHELPER_WECHAT_APP_ID")),
		WechatAppSecret:       strings.TrimSpace(os.Getenv("STUHELPER_WECHAT_APP_SECRET")),
		WechatAPIBase:         strings.TrimSpace(os.Getenv("STUHELPER_WECHAT_API_BASE")),
		LocalAuth:             os.Getenv("STUHELPER_LOCAL_AUTH") == "1",
		OIDCIssuer:            os.Getenv("STUHELPER_OIDC_ISSUER"),
		OIDCClientID:          os.Getenv("STUHELPER_OIDC_CLIENT_ID"),
		OIDCClientSecret:      os.Getenv("STUHELPER_OIDC_CLIENT_SECRET"),
		OIDCRedirectURL:       os.Getenv("STUHELPER_OIDC_REDIRECT_URL"),
		DevSeed:               os.Getenv("STUHELPER_DEV_SEED") == "1",
	}
	if c.WechatAPIBase == "" {
		c.WechatAPIBase = WechatDefaultBase
	}
	if c.Addr == "" {
		c.Addr = ":8080"
	}
	if c.RuntimeRole == "" {
		c.RuntimeRole = "stuhelper_runtime"
	}
	if raw := strings.TrimSpace(os.Getenv("STUHELPER_LEGAL_MIN_READ_SECONDS")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 1 && n <= 600 {
			c.LegalMinReadSeconds = n
		} else {
			c.LegalMinReadSeconds = -1
		}
	} else {
		c.LegalMinReadSeconds = 20
	}
	return c
}

// ParseTrustedProxies parses comma-separated CIDR prefixes (or single IPs)
// allowed to supply X-Forwarded-For / X-Real-IP headers.
func (c Config) ParseTrustedProxies() ([]netip.Prefix, error) {
	raw := strings.TrimSpace(c.TrustedProxies)
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	out := make([]netip.Prefix, 0, len(parts))
	for _, part := range parts {
		token := strings.TrimSpace(part)
		if token == "" {
			return nil, fmt.Errorf("invalid STUHELPER_TRUSTED_PROXIES entry")
		}
		if strings.Contains(token, "/") {
			p, err := netip.ParsePrefix(token)
			if err != nil {
				return nil, fmt.Errorf("invalid STUHELPER_TRUSTED_PROXIES CIDR: %w", err)
			}
			addr := p.Addr().Unmap()
			bits := p.Bits()
			if p.Addr().Is4In6() {
				bits -= 96
				if bits < 0 {
					return nil, fmt.Errorf("invalid STUHELPER_TRUSTED_PROXIES IPv4-mapped CIDR")
				}
			}
			out = append(out, netip.PrefixFrom(addr, bits).Masked())
			continue
		}
		addr, err := netip.ParseAddr(token)
		if err != nil {
			return nil, fmt.Errorf("invalid STUHELPER_TRUSTED_PROXIES address: %w", err)
		}
		addr = addr.Unmap()
		out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return out, nil
}

func ValidateConfig(c Config) error {
	if err := c.validateTiming(); err != nil {
		return err
	}
	if c.DatabaseURL == "" || len(c.CursorKey) < 32 || c.RuntimeRole == "" {
		return fmt.Errorf("database URL, runtime role and 32-byte cursor key required")
	}
	if err := c.ValidateSSOOrigin(); err != nil {
		return err
	}
	if err := c.ValidateWebhookSecretKeys(); err != nil {
		return err
	}
	if _, err := c.SecureOrigins(); err != nil {
		return err
	}
	if _, err := c.ParseTrustedProxies(); err != nil {
		return err
	}
	if err := c.ValidateMobile(); err != nil {
		return err
	}
	if err := c.ValidateOIDC(); err != nil {
		return err
	}
	if c.LegalMinReadSeconds < 0 || c.LegalMinReadSeconds > 600 {
		return fmt.Errorf("STUHELPER_LEGAL_MIN_READ_SECONDS must be between 1 and 600")
	}
	_, err := pgxpool.ParseConfig(c.DatabaseURL)
	return err
}

func (c Config) ValidateWebhookSecretKeys() error {
	if c.WebhookSecretKey != "" && len(c.WebhookSecretKey) < 32 {
		return fmt.Errorf("STUHELPER_WEBHOOK_SECRET_KEY must be at least 32 bytes")
	}
	if c.WebhookSecretKeysPrev != "" {
		if c.WebhookSecretKey == "" {
			return fmt.Errorf("STUHELPER_WEBHOOK_SECRET_KEYS_PREV requires STUHELPER_WEBHOOK_SECRET_KEY")
		}
		for _, part := range strings.Split(c.WebhookSecretKeysPrev, ",") {
			if len(strings.TrimSpace(part)) < 32 {
				return fmt.Errorf("every STUHELPER_WEBHOOK_SECRET_KEYS_PREV entry must be at least 32 bytes")
			}
		}
	}
	return nil
}

func localHost(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

func (c Config) ValidateSSOOrigin() error {
	if c.SSOOrigin == "" {
		return nil
	}
	if _, err := (Config{Origins: c.SSOOrigin}).SecureOrigins(); err != nil || strings.ContainsAny(c.SSOOrigin, ",?#") {
		return errors.New("invalid STUHELPER_SSO_ORIGIN")
	}
	return nil
}

// Only an entirely local HTTP setup may use non-Secure cookies.
func (c Config) SecureOrigins() (secure bool, err error) {
	var plain, remote bool
	for _, s := range strings.Split(c.Origins, ",") {
		u, e := url.Parse(s)
		if e != nil || u.Hostname() == "" || strings.Contains(u.Host, "*") ||
			u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			return true, fmt.Errorf("Invalid allowed origin")
		}
		local := localHost(u.Hostname())
		plain = plain || u.Scheme == "http"
		remote = remote || !local
		if u.Scheme != "https" && (!local || u.Scheme != "http") {
			return true, fmt.Errorf("non-local origins require HTTPS")
		}
	}

	if remote && (plain || c.DevSeed) {
		return true, fmt.Errorf("remote origins forbid local HTTP and development seeds")
	}
	return !plain, nil
}

func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	// Match the resource search cutoff with the indexable <% operator.
	// Catalog queries additionally require word_similarity > 0.8.
	cfg.ConnConfig.RuntimeParams["pg_trgm.word_similarity_threshold"] = "0.45"
	return pgxpool.NewWithConfig(ctx, cfg)
}

func Open(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	if dsn == "" {
		return nil, fmt.Errorf("missing DATABASE_URL")
	}
	p, err := newPool(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if ok, err := sqlc.New(p).IsPostgres18(ctx); err != nil || !ok {
		p.Close()
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("PostgreSQL 18 required")
	}
	return p, nil
}

type GrantSpec = db.GrantSpec

func (b *Builder) extraGrants() []GrantSpec {
	var extra []GrantSpec
	for _, e := range b.compose(Config{}) {
		if provider, ok := e.(GrantProvider); ok {
			extra = append(extra, provider.Grants()...)
		}
	}
	return extra
}

func (b *Builder) PrintGrants(c Config) string {
	return db.PrintGrants(c.RuntimeRole, b.extraGrants()...)
}

// VerifyCatalogGrants verifies that every relation, sequence, and function across all 5 schemas is explicitly classified and matches runtime grants.
func (b *Builder) VerifyCatalogGrants(ctx context.Context, runtime *pgxpool.Pool, role string) error {
	return db.VerifyCatalog(ctx, runtime, role, b.extraGrants()...)
}

func (b *Builder) Migrate(ctx context.Context, c Config) error {
	if c.DevSeed || c.Origins != "" {
		if _, err := c.SecureOrigins(); err != nil {
			return err
		}
	}
	p, err := Open(ctx, c.DatabaseURL)
	if err != nil {
		return err
	}
	defer p.Close()
	conn := stdlib.OpenDBFromPool(p)
	defer func() { _ = conn.Close() }()
	source, err := fs.Sub(db.Migrations, "migrations")
	if err != nil {
		return err
	}
	history := map[string]bool{}
	apply := func(table string, files fs.FS) error {
		if history[table] || table == "" {
			return fmt.Errorf("duplicate or empty migration history %q", table)
		}
		history[table] = true
		g, err := goose.NewProvider(goose.DialectPostgres, conn, files, goose.WithTableName(table))
		if err != nil {
			return err
		}
		_, err = g.Up(ctx)
		return err
	}
	if err = apply("goose_db_version", source); err != nil {
		return err
	}
	m, err := rivermigrate.New(riverpgxv5.New(p), &rivermigrate.Config{Schema: "platform"})
	if err != nil {
		return err
	}
	if _, err = m.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return err
	}
	extensions := b.compose(c)
	for _, e := range extensions {
		if provider, ok := e.(MigrationProvider); ok {
			if err = apply(provider.Migrations()); err != nil {
				return fmt.Errorf("%s migrations: %w", e.Capability(), err)
			}
		}
	}
	api, err := b.build(Config{}, nil, extensions)
	if err != nil {
		return err
	}
	q := sqlc.New(p)
	permissions := api.Permissions()
	if err = pgx.BeginFunc(ctx, p, func(tx pgx.Tx) error {
		if err := sqlc.New(tx).SeedPermissions(ctx, permissions); err != nil {
			return err
		}
		if slices.Contains(permissions, "wiki.delegate") {
			for _, template := range WikiRoleTemplates() {
				if _, err := LockWikiTemplate(ctx, tx, template.Template); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		return err
	}
	if c.DevSeed {
		if err = (auth.Service{Q: q}).Seed(ctx); err != nil {
			return err
		}
		for _, e := range extensions {
			if seed, ok := e.(DevSeeder); ok {
				if err = seed.Seed(ctx, p); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func runtimePool(lc fx.Lifecycle, c Config) (*pgxpool.Pool, error) {
	p, err := newPool(context.Background(), c.DatabaseURL)
	if err != nil {
		return nil, err
	}
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			valid, err := sqlc.New(p).CheckRuntimeRole(ctx, c.RuntimeRole)
			if err != nil || !valid {
				p.Close()
				if err != nil {
					return err
				}
				return fmt.Errorf("runtime role or PostgreSQL version rejected")
			}
			return nil
		},
		OnStop: func(context.Context) error { p.Close(); return nil },
	})
	return p, nil
}
func (c Config) ValidateOIDC() error {
	if c.OIDCIssuer == "" && c.OIDCClientID == "" && c.OIDCClientSecret == "" && c.OIDCRedirectURL == "" {
		return nil
	}
	if c.OIDCIssuer == "" || c.OIDCClientID == "" || c.OIDCRedirectURL == "" || len(c.CursorKey) < 32 {
		return errors.New("OIDC requires issuer, client ID, redirect URL and 32-byte cursor key")
	}
	for _, rawURL := range []string{c.OIDCIssuer, c.OIDCRedirectURL} {
		u, err := url.Parse(rawURL)
		if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
			return errors.New("Invalid OIDC URL")
		}
		if u.Scheme != "https" && (!localHost(u.Hostname()) || u.Scheme != "http") {
			return errors.New("non-local OIDC URLs require HTTPS")
		}
	}
	return nil
}

const WechatDefaultBase = "https://api.weixin.qq.com"

func (c Config) ValidateMobile() error {
	if c.MobileRedirectURIs != "" {
		for _, raw := range strings.Split(c.MobileRedirectURIs, ",") {
			u, err := url.Parse(raw)
			if err != nil || u.Scheme == "" || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "*# \t\r\n\\") ||
				(u.Scheme == "http" && !localHost(u.Hostname())) {
				return errors.New("invalid STUHELPER_MOBILE_REDIRECT_URIS entry")
			}
		}
	}
	if (c.WechatAppID == "") != (c.WechatAppSecret == "") {
		return errors.New("configure both STUHELPER_WECHAT_APP_ID and STUHELPER_WECHAT_APP_SECRET")
	}
	if c.WechatAPIBase != "" && c.WechatAPIBase != WechatDefaultBase {
		for _, raw := range strings.Split(c.Origins+","+c.WechatAPIBase, ",") {
			u, err := url.Parse(raw)
			if err != nil || !localHost(u.Hostname()) || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Path != "" || u.RawQuery != "" || strings.ContainsAny(c.WechatAPIBase, ",#?") {
				return errors.New("STUHELPER_WECHAT_API_BASE override requires loopback API and origins")
			}
		}
	}
	return nil
}
