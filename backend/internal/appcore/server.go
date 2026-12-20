package appcore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"slices"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/domains/admin"
	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/StuHelper/stuhelper/backend/internal/domains/system"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"
)

type Builder struct {
	setup      func(*API) error
	extensions []Extension
	Registry   *Registry
}

func New(setup func(*API) error, ext ...Extension) *Builder {
	return &Builder{setup, ext, NewRegistry()}
}

func (b *Builder) capabilities(c Config) []string {
	names := []string{"auth", "policies", "audit", "catalog", "search", "reviews", "moderation"}
	if c.LocalAuth {
		names = append(names, "auth.local")
	}
	if c.OIDCIssuer != "" {
		names = append(names, "auth.oidc")
	}
	for _, e := range b.extensions {
		names = append(names, e.Capability())
	}
	return names
}

func (b *Builder) preparePolicies() {
	if b.Registry.frozen {
		return
	}
	for _, ext := range b.extensions {
		if registrar, ok := ext.(PolicyRegistrar); ok {
			registrar.RegisterPolicies(b.Registry)
		}
	}
	b.Registry.Freeze()
}

func (b *Builder) Build(c Config, p *pgxpool.Pool) (*API, error) {
	b.preparePolicies()
	a := NewAPI(c)
	a.extensions = b.extensions
	if p != nil {
		for _, e := range b.extensions {
			if v, ok := e.(ConfigValidator); ok {
				if err := v.Validate(); err != nil {
					return nil, err
				}
			}
		}
		client, err := b.jobs(p)
		if err != nil {
			return nil, err
		}
		a.river = client
	}
	a.store = NewStore(p, b.Registry)
	a.auth = auth.Service{Q: a.store.queries}

	a.authRoutes()
	if b.setup != nil {
		if err := b.setup(a); err != nil {
			return nil, err
		}
	}
	a.moderationRoutes()
	a.systemRoutes(system.Service{DB: p, Enabled: b.capabilities(c)})
	a.adminRoutes(admin.Service{Q: a.store.queries})
	seenCaps := map[string]bool{"auth": true, "auth.local": true, "auth.oidc": true, "policies": true, "audit": true, "catalog": true, "search": true, "reviews": true, "moderation": true}
	for _, e := range b.extensions {
		capName := e.Capability()
		if capName == "" || seenCaps[capName] {
			return nil, fmt.Errorf("duplicate or empty extension capability %q", capName)
		}
		seenCaps[capName] = true
		if hook, ok := e.(GuardHook); ok {
			a.guards = append(a.guards, hook)
		}
		if hook, ok := e.(AuthProvider); ok {
			if a.provider != nil {
				return nil, fmt.Errorf("duplicate AuthProvider from %q", capName)
			}
			a.provider = hook
		}
		if hook, ok := e.(ConsentHook); ok {
			if a.consent != nil {
				return nil, fmt.Errorf("duplicate ConsentHook from %q", capName)
			}
			a.consent = hook
		}
		if hook, ok := e.(VerificationHook); ok {
			if a.verification != nil {
				return nil, fmt.Errorf("duplicate VerificationHook from %q", capName)
			}
			a.verification = hook
		}
		// Bind to this API only: a later offline export may reuse the builder.
		if binder, ok := e.(interface{ WithNotifier(NotifyFunc) Extension }); ok {
			e = binder.WithNotifier(a.NotifyTx)
		}
		if h, ok := e.(ModerationHandler); ok {
			if err := a.RegisterModeration(h); err != nil {
				return nil, err
			}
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
	a, err := b.Build(Config{}, nil)
	if err != nil {
		return err
	}
	keys := map[string][]string{}
	for key := range notificationTitles {
		keys["notifications"] = append(keys["notifications"], "notifications."+key)
	}
	slices.Sort(keys["notifications"])
	for _, m := range a.moderationModules(true, nil) {
		keys["moderation"] = append(keys["moderation"], "page.moderation.modules."+m)
	}
	for k := range a.specs {
		keys["moderation"] = append(keys["moderation"], "page.moderation.taskKind."+k)
	}
	slices.Sort(keys["moderation"])
	for _, permission := range a.Permissions() {
		keys["permissions"] = append(keys["permissions"], "permission."+permission)
	}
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
	for _, name := range b.capabilities(Config{LocalAuth: true, OIDCIssuer: "enabled"}) {
		keys["capabilities"] = append(keys["capabilities"], "capability."+name)
	}
	return json.NewEncoder(w).Encode(keys)
}

func (b *Builder) Serve(c Config) error {
	if c.DevSeed {
		return errors.New("serve forbids development seeds")
	}
	if err := b.validate(c); err != nil {
		return err
	}
	server := fx.New(fx.Supply(c), fx.Provide(runtimePool, b.Build), fx.Invoke(b.lifecycle, startJobs, startHTTP))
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

func ConfigureLogging(w io.Writer) {
	if w == nil {
		w = os.Stderr
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(w, nil)))
}

func startHTTP(lc fx.Lifecycle, a *API, shutdown fx.Shutdowner) {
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
				slog.Error("http server stopped", "cause_type", fmt.Sprintf("%T", err))
				_ = shutdown.Shutdown(fx.ExitCode(1))
			}
		}()
		return nil
	}, OnStop: func(ctx context.Context) error { cancel(); <-done; return srv.Shutdown(ctx) }})
}

func (b *Builder) CLI(args []string) error {
	ConfigureLogging(os.Stderr)
	c := Env()
	if len(args) != 1 {
		return errors.New("expected one command")
	}
	switch args[0] {
	case "serve":
		return b.Serve(c)
	case "migrate":
		return b.Migrate(context.Background(), c)
	case "print-grants":
		fmt.Print(b.PrintGrants(c))
		return nil
	case "validate-config":
		return b.validate(c)
	case "export-openapi":
		return b.ExportOpenAPI(os.Stdout)
	case "export-i18n-keys":
		return b.ExportI18nKeys(os.Stdout)
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}
