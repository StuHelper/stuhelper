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
	"sync"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/domains/moderation"
	"github.com/StuHelper/stuhelper/backend/internal/domains/system"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"
)

type Builder struct {
	buildMu  sync.Mutex
	live     *API
	compose  func(Config) []Extension
	policies sync.Once
	Registry *Registry
}

// New constructs the built-ins per API. A subsequent offline export must
// never rebind a live handler or worker to an API without a database.
func New(builtins func(Config) []Extension, ext ...Extension) *Builder {
	return &Builder{Registry: NewRegistry(), compose: func(c Config) []Extension {
		if builtins == nil {
			return ext
		}
		return append(builtins(c), ext...)
	}}
}

func capabilities(extensions []Extension, c Config) []string {
	names := make([]string, 0, len(extensions))
	for _, e := range extensions {
		if v, ok := e.(ConditionalCapability); ok && !v.Enabled(c) {
			continue
		}
		names = append(names, e.Capability())
	}
	return names
}

func (a *API) EnabledCapabilities() []string {
	return capabilities(a.extensions, a.cfg)
}

func (b *Builder) Build(c Config, p *pgxpool.Pool) (*API, error) {
	b.buildMu.Lock()
	defer b.buildMu.Unlock()
	a, err := b.build(c, p, b.compose(c))
	if err == nil && p != nil {
		b.live = a
	}
	return a, err
}

func (b *Builder) build(c Config, p *pgxpool.Pool, extensions []Extension) (*API, error) {
	a := NewAPI(c)
	a.extensions = extensions
	seen := make(map[string]bool)
	for _, e := range a.extensions {
		name := e.Capability()
		if name == "" || seen[name] {
			return nil, fmt.Errorf("duplicate or empty extension capability %q", name)
		}
		seen[name] = true
	}
	b.policies.Do(func() {
		for _, e := range a.extensions {
			if reg, ok := e.(PolicyRegistrar); ok {
				reg.RegisterPolicies(b.Registry)
			}
		}
		b.Registry.Freeze()
	})
	if p != nil {
		for _, e := range a.extensions {
			if v, ok := e.(ConfigValidator); ok {
				if err := v.Validate(); err != nil {
					return nil, err
				}
			}
		}
		client, err := a.jobs(p)
		if err != nil {
			return nil, err
		}
		a.river = client
	}
	a.store = NewStore(p, b.Registry)
	if err := c.validateTiming(); err != nil {
		return nil, err
	}
	a.auth = a.SessionService(a.store.queries)

	a.authRoutes()
	a.systemRoutes(system.Service{DB: p, Enabled: capabilities(a.extensions, c)})
	for _, e := range a.extensions {
		if hook, ok := e.(GuardHook); ok {
			a.guards = append(a.guards, hook)
		}
		if hook, ok := e.(FileTransferHook); ok {
			a.fileTransformers = append(a.fileTransformers, hook)
		}
		if obs, ok := e.(RequestObserver); ok {
			a.requestObservers = append(a.requestObservers, obs)
		}
		if obs, ok := e.(ErrorObserver); ok {
			a.errorObservers = append(a.errorObservers, obs)
		}
		if hook, ok := e.(EligibilityHook); ok {
			a.RegisterEligibilityHook(hook)
		}
		if hook, ok := e.(EntitlementHook); ok {
			if err := a.RegisterEntitlementHook(hook); err != nil {
				return nil, err
			}
		}
		if provider, ok := e.(TeacherReplyCapabilityProvider); ok {
			if a.teacherReplyProvider != nil {
				return nil, errors.New("duplicate TeacherReplyCapabilityProvider")
			}
			a.teacherReplyProvider = provider
		}
		if provider, ok := e.(PublicProfileFactsProvider); ok {
			if a.profileFactsProvider != nil {
				return nil, errors.New("duplicate PublicProfileFactsProvider")
			}
			a.profileFactsProvider = provider
		}
		if reader, ok := e.(FeedbackAttachmentReader); ok {
			if a.attachmentReader != nil {
				return nil, errors.New("duplicate FeedbackAttachmentReader")
			}
			a.attachmentReader = reader
		}
		if hook, ok := e.(VerifiedTeacherHook); ok {
			if err := a.RegisterVerifiedTeacherHook(hook); err != nil {
				return nil, err
			}
		}
		if hook, ok := e.(CommunityExtensionHook); ok {
			if err := a.RegisterCommunityExtension(hook); err != nil {
				return nil, err
			}
		}
		if hook, ok := e.(FeedbackMailHook); ok {
			if err := a.RegisterFeedbackMailHook(hook); err != nil {
				return nil, err
			}
		}
		if provider, ok := e.(OverviewProvider); ok {
			a.RegisterOverviewProvider(provider)
		}
		if obs, ok := e.(ContentEventObserver); ok {
			a.RegisterContentEventObserver(obs)
		}
		if provider, ok := e.(OpenDataProvider); ok {
			if err := a.RegisterOpenDataProvider(provider); err != nil {
				return nil, err
			}
		}
		if scraper, ok := e.(TeacherHomepageScraperHook); ok {
			if err := a.RegisterTeacherHomepageScraper(scraper); err != nil {
				return nil, err
			}
		}
		if syncer, ok := e.(AcademicEnrollmentSyncer); ok {
			if err := a.RegisterAcademicEnrollmentSyncer(syncer); err != nil {
				return nil, err
			}
		}
		if provider, ok := e.(StorageReplicaProvider); ok {
			if err := a.RegisterStorageReplicaProvider(provider); err != nil {
				return nil, err
			}
		}
		if h, ok := e.(ModerationHandler); ok {
			if err := a.RegisterModeration(h); err != nil {
				return nil, err
			}
		}
	}
	for _, e := range a.extensions {
		e.Register(a)
	}
	// Keep optional empty categories valid at the route boundary.
	schema := &huma.Schema{Type: "string"}
	for _, category := range moderation.ViolationCategories {
		schema.Enum = append(schema.Enum, category)
	}
	doc := a.huma.OpenAPI()
	doc.Components.Schemas.Map()["ViolationCategory"] = schema
	// Huma prunes schemas that have no reference from outside components.
	if doc.Extensions == nil {
		doc.Extensions = map[string]any{}
	}
	doc.Extensions["x-violation-category"] = &huma.Schema{Ref: "#/components/schemas/ViolationCategory"}
	return a, a.VerifyRoutes()
}

// Exporting a live builder must never re-register caller-supplied extensions
// against an offline API. The registered contract is immutable after Build.
func (b *Builder) exportAPI() (*API, error) {
	b.buildMu.Lock()
	defer b.buildMu.Unlock()
	if b.live != nil {
		return b.live, nil
	}
	return b.build(Config{}, nil, b.compose(Config{}))
}

func (b *Builder) ExportOpenAPI(w io.Writer) error {
	api, err := b.exportAPI()
	if err != nil {
		return err
	}
	return json.NewEncoder(w).Encode(api.huma.OpenAPI())
}

func (b *Builder) ExportI18nKeys(w io.Writer) error {
	a, err := b.exportAPI()
	if err != nil {
		return err
	}
	keys := map[string][]string{}
	for _, key := range NotificationTitleKeys() {
		keys["notifications"] = append(keys["notifications"], "notifications."+key)
	}
	for _, m := range a.moderationModules(true, nil) {
		keys["moderation"] = append(keys["moderation"], "page.moderation.modules."+m)
	}
	for k := range a.specs {
		keys["moderation"] = append(keys["moderation"], "page.moderation.taskKind."+k)
	}
	for _, category := range moderation.ViolationCategories {
		keys["moderation"] = append(keys["moderation"], "page.moderation.categories."+category)
		prefix := "violation.categories." + category
		keys["violation"] = append(keys["violation"], prefix+".name", prefix+".hint")
	}
	slices.Sort(keys["moderation"])
	for _, permission := range a.Permissions() {
		keys["permissions"] = append(keys["permissions"], "permission."+permission)
	}
	for _, def := range b.Registry.all() {
		d := def.Describe()
		keys["policies"] = append(keys["policies"], d.Title, d.Description)
		for _, field := range d.Fields {
			keys["policies"] = append(keys["policies"], field.Title)
			for _, choice := range field.Choices {
				keys["policies"] = append(keys["policies"], "policies."+choice)
			}
		}
		for _, choice := range d.Choices {
			keys["policies"] = append(keys["policies"], "policies."+choice)
		}
	}
	for _, code := range RegisteredErrorCodes() {
		keys["errors"] = append(keys["errors"], "error."+code)
	}
	for _, name := range capabilities(a.extensions, Config{LocalAuth: true, OIDCIssuer: "enabled", WechatAppID: "enabled", WechatAppSecret: "enabled"}) {
		keys["capabilities"] = append(keys["capabilities"], "capability."+name)
	}
	return json.NewEncoder(w).Encode(keys)
}

func (b *Builder) Serve(c Config) error {
	if c.DevSeed {
		return errors.New("serve forbids development seeds")
	}
	if err := b.ValidateConfig(c); err != nil {
		return err
	}
	server := fx.New(fx.Supply(c), fx.Provide(runtimePool, b.Build), fx.Invoke(registerLifecycle, startJobs, startHTTP))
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
		return b.ValidateConfig(c)
	case "export-openapi":
		return b.ExportOpenAPI(os.Stdout)
	case "export-i18n-keys":
		return b.ExportI18nKeys(os.Stdout)
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
}
