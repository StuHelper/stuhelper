package app

import (
	"context"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db"
	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	"go.uber.org/fx"
)

type Config struct {
	DatabaseURL, RuntimeRole, Addr, Origins, CursorKey string
	DevSeed                                            bool
}

func Env() Config {
	c := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		RuntimeRole: os.Getenv("STUHELPER_RUNTIME_ROLE"),
		Addr:        os.Getenv("STUHELPER_ADDR"),
		Origins:     os.Getenv("STUHELPER_ORIGINS"),
		CursorKey:   os.Getenv("STUHELPER_CURSOR_KEY"),
		DevSeed:     os.Getenv("STUHELPER_DEV_SEED") == "1",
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
	for _, s := range strings.Split(c.Origins, ",") {
		u, e := url.Parse(s)
		if e != nil || u.Hostname() == "" || strings.Contains(u.Host, "*") ||
			u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
			return fmt.Errorf("invalid allowed origin")
		}
		local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
		if u.Scheme != "https" && (!local || u.Scheme != "http") {
			return fmt.Errorf("non-local origins require HTTPS")
		}
	}
	_, err := pgxpool.ParseConfig(c.DatabaseURL)
	return err
}

func Open(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	if dsn == "" {
		return nil, fmt.Errorf("missing DATABASE_URL")
	}
	p, err := pgxpool.New(ctx, dsn)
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

func PrintGrants(c Config) string { return db.PrintGrants(c.RuntimeRole) }

func Migrate(ctx context.Context, c Config) error {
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
	g, err := goose.NewProvider(goose.DialectPostgres, conn, source)
	if err != nil {
		return err
	}
	if _, err = g.Up(ctx); err != nil {
		return err
	}
	m, err := rivermigrate.New(riverpgxv5.New(p), &rivermigrate.Config{Schema: "platform"})
	if err != nil {
		return err
	}
	if _, err = m.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return err
	}
	if c.DevSeed {
		return (auth.Service{Q: sqlc.New(p)}).Seed(ctx)
	}
	return nil
}

func runtimePool(lc fx.Lifecycle, c Config) (*pgxpool.Pool, error) {
	p, err := pgxpool.New(context.Background(), c.DatabaseURL)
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
