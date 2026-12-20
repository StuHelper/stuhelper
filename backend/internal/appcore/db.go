package appcore

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db"
	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/StuHelper/stuhelper/backend/internal/domains/catalog"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	"go.uber.org/fx"
)

type Config struct {
	DatabaseURL, RuntimeRole, Addr, Origins, CursorKey          string
	DevSeed, LocalAuth                                          bool
	OIDCIssuer, OIDCClientID, OIDCClientSecret, OIDCRedirectURL string
}

func Env() Config {
	c := Config{
		DatabaseURL:      os.Getenv("DATABASE_URL"),
		RuntimeRole:      os.Getenv("STUHELPER_RUNTIME_ROLE"),
		Addr:             os.Getenv("STUHELPER_ADDR"),
		Origins:          os.Getenv("STUHELPER_ORIGINS"),
		CursorKey:        os.Getenv("STUHELPER_CURSOR_KEY"),
		LocalAuth:        os.Getenv("STUHELPER_LOCAL_AUTH") == "1",
		OIDCIssuer:       os.Getenv("STUHELPER_OIDC_ISSUER"),
		OIDCClientID:     os.Getenv("STUHELPER_OIDC_CLIENT_ID"),
		OIDCClientSecret: os.Getenv("STUHELPER_OIDC_CLIENT_SECRET"),
		OIDCRedirectURL:  os.Getenv("STUHELPER_OIDC_REDIRECT_URL"),
		DevSeed:          os.Getenv("STUHELPER_DEV_SEED") == "1",
	}
	if c.Addr == "" {
		c.Addr = ":8080"
	}
	if c.RuntimeRole == "" {
		c.RuntimeRole = "stuhelper_runtime"
	}
	return c
}

func ValidateConfig(c Config) error {
	if c.DatabaseURL == "" || len(c.CursorKey) < 32 || c.RuntimeRole == "" {
		return fmt.Errorf("database URL, runtime role and 32-byte cursor key required")
	}
	if _, err := c.SecureOrigins(); err != nil {
		return err
	}
	if err := c.ValidateOIDC(); err != nil {
		return err
	}
	_, err := pgxpool.ParseConfig(c.DatabaseURL)
	return err
}

func localHost(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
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
	var ok bool
	if err = p.QueryRow(ctx, "SELECT current_setting('server_version_num')::int / 10000 = 18").Scan(&ok); err != nil || !ok {
		p.Close()
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("PostgreSQL 18 required")
	}
	return p, nil
}

type GrantSpec = db.GrantSpec

func PrintGrants(c Config) string { return New(nil).PrintGrants(c) }

func (b *Builder) extraGrants() []GrantSpec {
	var extra []GrantSpec
	for _, e := range b.extensions {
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

func Migrate(ctx context.Context, c Config) error { return New(nil).Migrate(ctx, c) }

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
	for _, e := range b.extensions {
		if provider, ok := e.(MigrationProvider); ok {
			if err = apply(provider.Migrations()); err != nil {
				return fmt.Errorf("%s migrations: %w", e.Capability(), err)
			}
		}
	}
	api, err := b.Build(Config{}, nil)
	if err != nil {
		return err
	}
	q := sqlc.New(p)
	if err = q.SeedPermissions(ctx, api.Permissions()); err != nil {
		return err
	}
	if c.DevSeed {
		if err = (auth.Service{Q: q}).Seed(ctx); err != nil {
			return err
		}
		if err = catalog.Seed(ctx, p); err != nil {
			return err
		}
		for _, e := range b.extensions {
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
			var valid bool
			err := p.QueryRow(ctx, `SELECT current_setting('server_version_num')::int/10000=18
 AND NOT rolsuper AND NOT rolcreaterole AND NOT rolcreatedb AND rolname=$1
 AND has_table_privilege('platform.audit_logs','SELECT')
 AND has_table_privilege('platform.audit_logs','INSERT')
 AND NOT has_table_privilege('platform.audit_logs','UPDATE,DELETE,TRUNCATE')
 AND NOT has_any_column_privilege('platform.audit_logs','UPDATE')
 AND has_table_privilege('platform.moderation_decisions','SELECT')
 AND has_table_privilege('platform.moderation_decisions','INSERT')
 AND NOT has_table_privilege('platform.moderation_decisions','UPDATE,DELETE,TRUNCATE')
 AND NOT has_any_column_privilege('platform.moderation_decisions','UPDATE')
 FROM pg_roles WHERE rolname=current_user`, c.RuntimeRole).Scan(&valid)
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
