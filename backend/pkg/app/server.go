package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/admin"
	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/StuHelper/stuhelper/backend/internal/domains/system"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"go.uber.org/fx"
)

type Builder struct {
	Extensions []Extension
	Registry   *Registry
}

func New(ext ...Extension) *Builder { return &Builder{ext, NewRegistry()} }

func (b *Builder) capabilities() []string {
	names := []string{"auth", "policies", "audit"}
	for _, e := range b.Extensions {
		names = append(names, e.Capability())
	}
	return names
}

func (b *Builder) Build(c Config, p *pgxpool.Pool) (*API, error) {
	b.Registry.Freeze()
	a := newAPI(c)
	q := sqlc.New(p)
	a.auth = auth.Service{Q: q}
	a.store = NewStore(p, b.Registry)
	a.authRoutes()
	a.systemRoutes(system.Service{DB: p, Enabled: b.capabilities()})
	a.adminRoutes(admin.Service{Q: q})
	for _, e := range b.Extensions {
		if hook, ok := e.(GuardHook); ok {
			a.guard = hook
		}
		if hook, ok := e.(AuthProvider); ok {
			a.provider = hook
		}
		if hook, ok := e.(VerificationHook); ok {
			a.consent = hook
		}
		e.Register(a)
	}
	return a, a.VerifyRoutes()
}

func (b *Builder) ExportOpenAPI(w io.Writer) error {
	api, err := b.Build(Config{}, nil)
	if err != nil {
		return err
	}
	return json.NewEncoder(w).Encode(api.huma.OpenAPI())
}

func (b *Builder) ExportI18nKeys(w io.Writer) error {
	keys := map[string][]string{}
	for _, def := range b.Registry.all() {
		d := def.Describe()
		keys["policies"] = append(keys["policies"], d.Title, d.Description)
		for _, choice := range d.Choices {
			keys["policies"] = append(keys["policies"], "policies."+choice)
		}
	}
	for _, code := range RegisteredErrorCodes() {
		keys["errors"] = append(keys["errors"], "error."+code)
	}
	for _, name := range b.capabilities() {
		keys["capabilities"] = append(keys["capabilities"], "capability."+name)
	}
	return json.NewEncoder(w).Encode(keys)
}

func (b *Builder) Serve(c Config) error {
	if err := ValidateConfig(c); err != nil {
		return err
	}
	server := fx.New(fx.Supply(c), fx.Provide(runtimePool, jobs, b.Build), fx.Invoke(startHTTP))
	if err := server.Start(context.Background()); err != nil {
		return err
	}
	signal := <-server.Wait()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := server.Stop(ctx); err != nil {
		return err
	}
	if signal.ExitCode != 0 {
		return fmt.Errorf("server stopped with code %d", signal.ExitCode)
	}
	return nil
}

func startHTTP(lc fx.Lifecycle, a *API, _ *river.Client[pgx.Tx], shutdown fx.Shutdowner) {
	srv := &http.Server{Addr: a.cfg.Addr, Handler: a, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: time.Minute}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	lc.Append(fx.Hook{OnStart: func(context.Context) error {
		ln, err := net.Listen("tcp", srv.Addr)
		if err != nil {
			cancel()
			return err
		}
		go func() { defer close(done); a.store.listen(ctx) }()
		go func() {
			if err := srv.Serve(ln); !errors.Is(err, http.ErrServerClosed) {
				log.Print(err)
				_ = shutdown.Shutdown(fx.ExitCode(1))
			}
		}()
		return nil
	}, OnStop: func(ctx context.Context) error { cancel(); <-done; return srv.Shutdown(ctx) }})
}

func (b *Builder) CLI(args []string) error {
	c := Env()
	if len(args) != 1 {
		return errors.New("expected one command")
	}
	switch args[0] {
	case "serve":
		return b.Serve(c)
	case "migrate":
		return Migrate(context.Background(), c)
	case "print-grants":
		fmt.Print(PrintGrants(c))
		return nil
	case "validate-config":
		return ValidateConfig(c)
	case "export-openapi":
		return b.ExportOpenAPI(os.Stdout)
	case "export-i18n-keys":
		return b.ExportI18nKeys(os.Stdout)
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}
