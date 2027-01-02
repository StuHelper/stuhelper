package appcore

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

type Operation = huma.Operation

type ProviderFacts func(context.Context, string) (bool, error)

func (a *API) SetProviderFacts(check ProviderFacts) { a.facts = check }
func (a *API) ProviderFacts() ProviderFacts         { return a.facts }

type API struct {
	providerRoute                   func() int
	facts                           ProviderFacts
	provider                        SessionProvider
	registrationErr                 error
	specs                           map[string]ModerationKindSpec
	handlers                        map[string]*registeredHandler
	river                           *river.Client[pgx.Tx]
	huma                            huma.API
	adapter                         *policyAdapter
	cfg                             Config
	auth                            auth.Service
	loginLimits                     auth.LoginLimits
	store                           *Store
	guards                          []GuardHook
	fileTransformers                []FileTransferHook
	lifecycleHooks                  []LifecycleRegistrar
	requestObservers                []RequestObserver
	errorObservers                  []ErrorObserver
	eligibilityHooks                []EligibilityHook
	entitlementHook                 EntitlementHook
	verifiedTeacherHook             VerifiedTeacherHook
	reviewMark                      func(context.Context, string, string) (string, error)
	teacherReplyProvider            TeacherReplyCapabilityProvider
	profileFactsProvider            PublicProfileFactsProvider
	attachmentReader                FeedbackAttachmentReader
	profileAvatarStore              func(context.Context, *API, string, string, []byte) (string, error)
	communityExtensions             []CommunityExtensionHook
	communityChannels               map[string]CommunityChannelSpec
	communityLinkKinds              map[string]CommunityExtensionHook
	feedbackMailHook                FeedbackMailHook
	feedbackIngester                func(context.Context, *API, FeedbackEmailInbound) (string, bool, error)
	overviewProviders               []OverviewProvider
	contentObservers                []ContentEventObserver
	openDataProviders               []OpenDataProvider
	openDataScopes                  map[string]OpenScopeSpec
	teacherHomepageScrapers         map[string]TeacherHomepageScraperHook
	teacherHomepageSnapshotUpserter func(context.Context, *API, TeacherHomepageSnapshotInput) (TeacherHomepageSnapshotStats, error)
	enrollmentSyncer                AcademicEnrollmentSyncer
	storageReplicaProvider          StorageReplicaProvider
	storageNodeDrainer              func(context.Context, *API, string) error
	trustedProxies                  []netip.Prefix
	extensions                      []Extension
}

var schoolSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,47}$`)

// ValidSchoolSlug reports whether school matches the canonical school slug syntax.
func ValidSchoolSlug(school string) bool { return schoolSlugPattern.MatchString(school) }

// RegisterGuardHook attaches a GuardHook scoped exclusively to this API instance.
func (a *API) RegisterGuardHook(h GuardHook) {
	if h != nil {
		a.guards = append(a.guards, h)
	}
}

// RegisterFileTransferHook attaches a FileTransferHook scoped exclusively to this API instance.
func (a *API) RegisterFileTransferHook(h FileTransferHook) {
	if h != nil {
		a.fileTransformers = append(a.fileTransformers, h)
	}
}

// RegisterLifecycle attaches a LifecycleRegistrar scoped exclusively to this API instance.
func (a *API) RegisterLifecycle(r LifecycleRegistrar) {
	if r != nil {
		a.lifecycleHooks = append(a.lifecycleHooks, r)
	}
}

type routeEntry struct {
	policy         RoutePolicy
	scopedInput    bool
	resolvesSchool bool
}

type policyAdapter struct {
	huma.Adapter
	api     *API
	pending *routeEntry
	routes  map[*huma.Operation]routeEntry
}

func methodOverrideMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.Header.Get("X-HTTP-Method-Override") == http.MethodPatch && len(r.Header.Values("X-HTTP-Method-Override")) == 1 {
			r.Method = http.MethodPatch
		}
		next.ServeHTTP(w, r)
	})
}

func NewAPI(c Config) *API {
	a := &API{
		cfg:                     c,
		specs:                   map[string]ModerationKindSpec{},
		handlers:                map[string]*registeredHandler{},
		communityChannels:       map[string]CommunityChannelSpec{},
		communityLinkKinds:      map[string]CommunityExtensionHook{},
		openDataScopes:          map[string]OpenScopeSpec{},
		teacherHomepageScrapers: map[string]TeacherHomepageScraperHook{},
	}
	if proxies, err := c.ParseTrustedProxies(); err == nil {
		a.trustedProxies = proxies
	} else {
		a.FailRegistration(err)
	}
	router := chi.NewRouter()
	router.Use(methodOverrideMiddleware, a.requestMiddleware)
	a.adapter = &policyAdapter{Adapter: humachi.NewAdapter(router), api: a, routes: map[*huma.Operation]routeEntry{}}
	cfg := huma.DefaultConfig("StuHelper", "1.0.0")
	cfg.DocsPath, cfg.OpenAPIPath, cfg.SchemasPath = "", "", ""
	cfg.CreateHooks = nil
	a.huma = huma.NewAPI(cfg, a.adapter)
	a.huma.OpenAPI().Components.Schemas.Map()["DeliveryPurpose"] = &huma.Schema{Type: "string", Enum: []any{DeliveryPublicCacheable, DeliveryExplicitExport, DeliveryMemoryOnly}}
	return a
}

type ScopedCollection interface {
	Restrict([]Grant, string) bool
}

func Register[I, O any](a *API, op huma.Operation, p RoutePolicy, fn func(context.Context, *I) (*O, error)) {
	if p.EligibilityAction != "" {
		if op.Extensions == nil {
			op.Extensions = map[string]any{}
		}
		op.Extensions["x-eligibility-action"] = p.EligibilityAction
	}
	if p.Auth == Admin {
		if op.Extensions == nil {
			op.Extensions = map[string]any{}
		}
		op.Extensions["x-permission"] = p.Permission
		if len(p.AlternativePermissions) > 0 {
			op.Extensions["x-permission-alternatives"] = p.AlternativePermissions
		}
		op.Extensions["x-scope"] = map[ScopeMode]string{ScopeScoped: "scoped", ScopeGlobal: "global", ScopeResource: "resource"}[p.Scope]
	}
	callerDeclaredContent := op.RequestBody != nil && len(op.RequestBody.Content) > 0
	callerHadOctetStream := callerDeclaredContent && op.RequestBody.Content["application/octet-stream"] != nil
	var zero *I
	_, hasScoped := any(zero).(ScopedInput)
	_, collection := any(zero).(ScopedCollection)
	_, resolvesSchool := any(zero).(EligibilitySchoolResolver)
	a.adapter.pending = &routeEntry{policy: p, scopedInput: hasScoped || collection, resolvesSchool: resolvesSchool}
	defer func() { a.adapter.pending = nil }()
	huma.Register(a.huma, op, func(ctx context.Context, input *I) (*O, error) {
		if p.Scope == ScopeScoped {
			s := CurrentSession(ctx)
			switch scoped := any(input).(type) {
			case ScopedInput:
				if !s.Allows(p.Permission, scoped.AuthorizationScope()) {
					return nil, Forbidden()
				}
			case ScopedCollection:
				if !scoped.Restrict(s.Grants, p.Permission) {
					return nil, Forbidden()
				}
			default:
				return nil, ServerError(ctx, 500, op.OperationID, errors.New("missing ScopedInput"))
			}
		}
		if p.EligibilityAction != "" && !strings.Contains(op.Path, "{school}") {
			resolver, ok := any(input).(EligibilitySchoolResolver)
			if !ok {
				return nil, ServerError(ctx, 500, op.OperationID, errors.New("missing school resolver"))
			}
			school, err := resolver.EligibilitySchool(ctx, a)
			if err != nil {
				return nil, handlerError(ctx, op.OperationID, ResourceError(err))
			}
			if problem := a.CheckEligibilityScope(ctx, school); problem != nil {
				return nil, problem
			}
			if memo := RequestMemo(ctx); memo != nil {
				memo.Store(resolvedSchoolKey{}, school)
			}
		}
		out, err := fn(ctx, input)
		if err != nil {
			return nil, handlerError(ctx, op.OperationID, err)
		}
		return out, err
	})
	if callerDeclaredContent && !callerHadOctetStream {
		if pathItem := a.huma.OpenAPI().Paths[op.Path]; pathItem != nil {
			for _, regOp := range []*huma.Operation{pathItem.Post, pathItem.Put, pathItem.Patch, pathItem.Delete} {
				if regOp != nil && regOp.OperationID == op.OperationID && regOp.RequestBody != nil {
					delete(regOp.RequestBody.Content, "application/octet-stream")
				}
			}
		}
	}
}

func handlerError(ctx context.Context, operation string, err error) error {
	var status huma.StatusError
	if errors.As(err, &status) {
		return err
	}
	if errors.Is(err, objectstore.ErrEncryptionUnavailable) {
		return EncryptionUnavailable(ctx, operation, err)
	}
	if errors.Is(ctx.Err(), context.Canceled) && errors.Is(err, context.Canceled) {
		return canceled()
	}
	return ServerError(ctx, 500, operation, err)
}

func (d *policyAdapter) Handle(op *huma.Operation, next func(huma.Context)) {
	var entry routeEntry
	if d.pending != nil {
		entry = *d.pending
	}
	d.routes[op] = entry
	d.Adapter.Handle(op, func(ctx huma.Context) {
		r, w := humachi.Unwrap(ctx)
		d.api.dispatch(w, r, ctx, op, entry.policy, next)
	})
}

func (p RoutePolicy) valid() bool {
	if p.EligibilityAction != "" && (p.Auth != Member || p.Consent != Required || len(p.EligibilityAction) > 64 || !eligibilityActionPattern.MatchString(p.EligibilityAction)) {
		return false
	}
	if p.EligibilityBypass != nil {
		if p.EligibilityAction == "" || len(p.EligibilityBypass.Permissions) == 0 {
			return false
		}
		for _, permission := range p.EligibilityBypass.Permissions {
			if strings.TrimSpace(permission) == "" {
				return false
			}
		}
	}
	if p.Auth == Public && p.Consent == Required {
		return false
	}
	if p.Auth == Admin {
		if strings.TrimSpace(p.Permission) == "" || (p.Scope != ScopeGlobal && p.Scope != ScopeScoped && p.Scope != ScopeResource) {
			return false
		}
	} else if p.Permission != "" || p.Scope != ScopeNone {
		return false
	}
	if p.AllowNoOrigin && p.Auth != Public {
		return false
	}
	return p.Auth >= Public && p.Auth <= Admin && p.Cache >= CacheNoStore && p.Cache <= CachePublicETag &&
		p.Guard >= None && p.Guard <= Protected && p.Consent >= Exempt && p.Consent <= Required &&
		(p.Cache != CachePrivateETag || p.Auth != Public) && (p.Cache != CachePublicETag || p.Auth == Public)
}

func cacheable(method string) bool { return method == http.MethodGet || method == http.MethodHead }

// FailRegistration reports an initialization error from Extension.Register.
func (a *API) FailRegistration(err error) { a.registrationErr = errors.Join(a.registrationErr, err) }

func (a *API) VerifyRoutes() error {
	if a.registrationErr != nil {
		return a.registrationErr
	}
	seen := map[string]bool{}
	for op, entry := range a.adapter.routes {
		p := entry.policy
		k := op.Method + " " + op.Path
		if len(p.AlternativePermissions) > 0 {
			if p.Auth != Admin || p.Scope != ScopeResource || op.Method != http.MethodGet || p.Cache != CacheNoStore {
				return fmt.Errorf("%s requires a no-store resource admin GET for alternative permissions", k)
			}
			for _, permission := range p.AlternativePermissions {
				if strings.TrimSpace(permission) == "" {
					return fmt.Errorf("%s has an empty alternative permission", k)
				}
			}
		}
		if !cacheable(op.Method) && p.Cache != CacheNoStore {
			return fmt.Errorf("%s must be no-store", k)
		}
		if p.Scope == ScopeScoped && !entry.scopedInput {
			return fmt.Errorf("scoped route %s requires ScopedInput", k)
		}
		if p.EligibilityAction != "" && !strings.Contains(op.Path, "{school}") && !entry.resolvesSchool {
			return fmt.Errorf("eligibility route %s requires an authoritative school resolver", k)
		}
		if seen[k] || !p.valid() {
			return fmt.Errorf("duplicate or unclassified route %s", k)
		}
		seen[k] = true
	}
	for path, item := range a.huma.OpenAPI().Paths {
		for _, op := range []*huma.Operation{item.Get, item.Post, item.Put, item.Patch, item.Delete, item.Head, item.Options, item.Trace} {
			if op != nil && !a.adapter.routes[op].policy.valid() {
				return fmt.Errorf("missing route policy %s", path)
			}
		}
	}
	return nil
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.adapter.ServeHTTP(w, r) }

type requestKey struct{}

type Session struct {
	Principal
	token, sessionID, grantID string
	ClientKind                string `json:"-"`
}

func (s Session) SessionID() string         { return s.sessionID }
func (s Session) GrantID() string           { return s.grantID }
func Current(ctx context.Context) Principal { return ctx.Value(requestKey{}).(Session).Principal }

func cookie(r *http.Request, name string) string {
	c, _ := r.Cookie(name)
	if c == nil {
		return ""
	}
	return c.Value
}

// TransientError maps a client-canceled operation to 499 instead of 503 so
// aborted requests do not pollute 5xx metrics or error tracking, including
// upstream libraries that format context.Canceled without %w wrapping.
func TransientError(ctx context.Context, operation string, err error) *Problem {
	if errors.Is(ctx.Err(), context.Canceled) {
		return canceled()
	}
	return ServerError(ctx, 503, operation, err)
}

func authReadError(ctx context.Context, operation string, err error) *Problem {
	return TransientError(ctx, operation, err)
}

func resolveSchoolPath(r *http.Request, hctx huma.Context, op *huma.Operation) (string, *Problem) {
	if op == nil || !strings.Contains(op.Path, "{school}") {
		return "", nil
	}
	raw := r.PathValue("school")
	if raw == "" {
		raw = chi.URLParam(r, "school")
	}
	if r.URL.RawPath != "" {
		if _, err := url.PathUnescape(raw); err != nil {
			return "", Invalid()
		}
	}
	var school string
	if hctx != nil {
		school = hctx.Param("school")
	} else {
		school = raw
		if r.URL.RawPath != "" {
			school, _ = url.PathUnescape(raw)
		}
	}
	if !schoolSlugPattern.MatchString(school) {
		return "", Invalid()
	}
	return school, nil
}

func (a *API) authorize(r *http.Request, hctx huma.Context, op *huma.Operation, p RoutePolicy) (Session, string, *Problem) {
	var s Session
	unsafe := r.Method == "POST" || r.Method == "PUT" || r.Method == "PATCH" || r.Method == "DELETE"
	bearer := false
	if p.Auth != Public {
		s.token = cookie(r, "stuhelper_session")
		for _, header := range r.Header.Values("Authorization") {
			scheme, value, _ := strings.Cut(header, " ")
			if !strings.EqualFold(scheme, "Bearer") {
				continue
			}
			if _, err := r.Cookie("stuhelper_session"); err == nil || len(r.Header.Values("Authorization")) != 1 {
				return s, "", NewError(403, "csrf", "Ambiguous credentials")
			}
			bearer = true
			s.token = strings.TrimSpace(value)
		}
	}
	if unsafe && ((!p.AllowNoOrigin && !bearer) || len(r.Header.Values("Origin")) > 0) {
		origins := r.Header.Values("Origin")
		if len(origins) != 1 || origins[0] == "" || !slices.Contains(strings.Split(a.cfg.Origins, ","), origins[0]) {
			return s, "", NewError(403, "csrf", "Origin rejected")
		}
	}
	var csrf string
	var row sqlc.LookupCookieRow
	if p.Auth != Public {
		u, err := a.auth.Session(r.Context(), s.token, bearer)
		row = u
		s.grantID = u.GrantRef
		s.sessionID = u.SessionID
		s.ClientKind = u.ClientKind
		s.Principal = Principal{ID: u.Uid, Username: u.Username, DisplayName: u.DisplayName, Permissions: []string{}, Grants: []Grant{}}
		if u.ClosureEffectiveAt.Valid {
			s.ClosureEffectiveAt = &u.ClosureEffectiveAt.Time
		}
		csrf = u.CsrfToken
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return s, "", authReadError(r.Context(), "session", err)
		}
		if err != nil || s.ID == "" {
			return s, "", NewError(401, "unauthorized", "Sign in required")
		}
		if p.Auth == Admin {
			if err = s.loadGrants(r.Context(), a); err != nil {
				return s, "", authReadError(r.Context(), "permissions", err)
			}
			allowed := slices.Contains(s.Permissions, p.Permission) || slices.ContainsFunc(p.AlternativePermissions, func(permission string) bool {
				return slices.Contains(s.Permissions, permission)
			})
			if !allowed || (p.Scope == ScopeGlobal && !s.Allows(p.Permission, GlobalScope)) {
				return s, "", Forbidden()
			}
		}
	}
	if unsafe && p.Auth != Public && !bearer {
		token := []byte(csrf)
		match := subtle.ConstantTimeCompare(token, []byte(cookie(r, "stuhelper_csrf"))) & subtle.ConstantTimeCompare(token, []byte(r.Header.Get("X-CSRF-Token")))
		if csrf == "" || match != 1 {
			return s, "", NewError(403, "csrf", "Request verification failed")
		}
	}
	if p.Auth != Public && r.Method == "HEAD" && row.UpstreamConfirmedAt.Valid {
		t := a.cfg.SessionTiming()
		if !row.CheckedAt.Time.Before(row.UpstreamConfirmedAt.Time.Add(t.Recheck).Add(t.Grace)) {
			return s, "", NewError(503, "internal", "Provider verification required")
		}
	}
	if p.Auth != Public && r.Method != "HEAD" && op.OperationID != "logout" && op.OperationID != "logoutAll" {
		if err := a.maintainSession(r.Context(), row); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return s, "", NewError(401, "unauthorized", "Sign in required")
			}
			return s, "", authReadError(r.Context(), "session review", err)
		}
		if !bearer && op.OperationID == "session" && hctx != nil {
			for _, c := range a.Cookies(s.token, csrf, row.AbsoluteUntil.Time).SetCookie {
				hctx.AppendHeader("Set-Cookie", c.String())
			}
		}
	}
	school, schoolProb := resolveSchoolPath(r, hctx, op)
	if schoolProb != nil {
		return s, "", schoolProb
	}
	if p.Guard == Protected {
		in := GuardInput{
			Request:       r,
			Principal:     s.Principal,
			Class:         p.Guard,
			Operation:     op.OperationID,
			ClientIP:      ClientIP(r.Context()),
			School:        school,
			Preauthorized: r.Method == http.MethodGet && p.Auth == Member && a.verifyDownloadTicket(r, s.ID),
		}
		for _, g := range a.guards {
			if problem := g.Check(r.Context(), in); problem != nil {
				if !validGuardProblem(problem) {
					return s, school, ServerError(r.Context(), 500, "guard", problem)
				}
				return s, school, problem
			}
		}
	}
	if p.Consent == Required {
		if problem := a.consentProblem(r.Context(), s.Principal); problem != nil {
			return s, school, problem
		}
	}
	if p.EligibilityAction != "" && strings.Contains(op.Path, "{school}") {
		if !ValidSchoolSlug(school) {
			return s, school, Invalid()
		}
		if problem := a.CheckEligibility(r.Context(), EligibilityInput{Action: p.EligibilityAction, School: school, Principal: s.Principal, Operation: op.OperationID}); problem != nil {
			if problem.Code != "eligibility_required" {
				return s, school, problem
			}
			bypassed, err := a.allowsEligibilityBypass(r.Context(), &s, p.EligibilityBypass, school)
			if err != nil {
				return s, school, authReadError(r.Context(), "permissions", err)
			}
			if !bypassed {
				return s, school, problem
			}
		}
	}
	return s, school, nil
}

func grantsAllowEligibilityBypass(grants []Grant, bypass *EligibilityBypass, school string) bool {
	if bypass == nil || len(bypass.Permissions) == 0 {
		return false
	}
	for _, g := range grants {
		if !slices.Contains(bypass.Permissions, g.Permission) {
			continue
		}
		if (g.School == "*" || g.School == school) && (bypass.Module == "" || g.Module == "*" || g.Module == bypass.Module) {
			return true
		}
	}
	return false
}

func (a *API) allowsEligibilityBypass(ctx context.Context, s *Session, bypass *EligibilityBypass, school string) (bool, error) {
	if bypass == nil || len(bypass.Permissions) == 0 || a.store == nil {
		return false, nil
	}
	if err := s.loadGrants(ctx, a); err != nil {
		return false, err
	}
	return grantsAllowEligibilityBypass(s.Grants, bypass, school), nil
}

type noStoreWriter struct {
	http.ResponseWriter
	wroteHeader bool
}

func (w *noStoreWriter) sanitize() {
	if !w.wroteHeader {
		w.wroteHeader = true
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Del("ETag")
	}
}

func (w *noStoreWriter) WriteHeader(code int) {
	w.sanitize()
	w.ResponseWriter.WriteHeader(code)
}

func (w *noStoreWriter) Write(p []byte) (int, error) {
	w.sanitize()
	return w.ResponseWriter.Write(p)
}

func (w *noStoreWriter) Flush() {
	w.sanitize()
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *noStoreWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

type response struct {
	bytes.Buffer
	header http.Header
	status int
}

func (b *response) Header() http.Header { return b.header }

func (b *response) WriteHeader(code int) { b.status = code }

func (a *API) dispatch(w http.ResponseWriter, r *http.Request, hctx huma.Context, op *huma.Operation, p RoutePolicy, next func(huma.Context)) {
	if tracker := requestTracker(r.Context()); tracker != nil {
		tracker.setOperation(op.OperationID)
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	var s Session
	var resolvedSchool string
	var problem *Problem
	if !p.valid() {
		problem = ServerError(r.Context(), 500, op.OperationID, nil)
	} else {
		s, resolvedSchool, problem = a.authorize(r, hctx, op, p)
	}
	if problem != nil {
		for _, name := range []string{"X-Guard-Challenge", "Retry-After", "X-Eligibility-Missing", "X-Entitlement-Feature", "X-Reading-Slug"} {
			for _, value := range problem.Headers.Values(name) {
				w.Header().Add(name, value)
			}
		}
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(problem.Status)
		_ = json.NewEncoder(w).Encode(problem)
		return
	}
	ctx := context.WithValue(r.Context(), requestKey{}, s)
	if p.EligibilityAction != "" {
		ctx = context.WithValue(ctx, eligibilityKey{}, routeEligibility{op.OperationID, p.EligibilityAction, resolvedSchool, p.Guard})
	}
	reqCtx := r.WithContext(ctx)
	if !cacheable(r.Method) || p.Cache == CacheNoStore {
		sw := &noStoreWriter{ResponseWriter: w}
		next(humachi.NewContext(op, reqCtx, sw))
		sw.sanitize()
		return
	}
	b := &response{header: make(http.Header), status: 200}
	next(humachi.NewContext(op, reqCtx, b))
	for k, v := range b.header {
		w.Header()[k] = v
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Del("ETag")
	if b.status == 200 {
		hash := sha256.New()
		if p.Cache == CachePrivateETag {
			school := resolvedSchool
			if memo := RequestMemo(ctx); school == "" && memo != nil {
				resolved, _ := memo.Load(resolvedSchoolKey{})
				school, _ = resolved.(string)
			}
			if school == "" {
				school = r.URL.Query().Get("school")
			}
			locale := r.Header.Get("Accept-Language")
			_, _ = fmt.Fprintf(hash, "v1\x00%s\x00%s\x00%s\x00", s.ID, school, locale)
			w.Header().Set("Cache-Control", "private, no-cache")
			w.Header().Set("Vary", "Cookie, Authorization, Accept-Language")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=0, must-revalidate")
			w.Header().Set("Vary", "Accept-Language")
		}
		hash.Write(b.Bytes())
		tag := fmt.Sprintf(`"%x"`, hash.Sum(nil))
		w.Header().Set("ETag", tag)
		for _, v := range strings.Split(r.Header.Get("If-None-Match"), ",") {
			if strings.TrimPrefix(strings.TrimSpace(v), "W/") == tag || strings.TrimSpace(v) == "*" {
				w.WriteHeader(304)
				return
			}
		}
	}
	w.WriteHeader(b.status)
	if b.Len() > 0 {
		_, _ = w.Write(b.Bytes())
	}
}

func (a *API) Queries() *sqlc.Queries { return a.store.queries }
func (a *API) Huma() huma.API         { return a.huma }

type requestInfoKey struct{}
type resolvedSchoolKey struct{}
type requestMetadata struct {
	id, ip, locale, method string
	req                    *http.Request
	tracker                *requestStateTracker
	memo                   *sync.Map
}

type downloadTicket struct {
	UserID string `json:"u"`
	Path   string `json:"p"`
	Exp    int64  `json:"e"`
}

func (a *API) downloadTicketCodec() Codec[downloadTicket] {
	return Codec[downloadTicket]{Key: []byte(a.cfg.CursorKey), Scope: "download-ticket", MaxBytes: 512}
}

// MintDownloadTicket signs a short-lived transfer ticket bound to the current
// authenticated user and exact request path.
func (a *API) MintDownloadTicket(userID, path string, ttl time.Duration) (string, error) {
	if userID == "" || path == "" || len(a.cfg.CursorKey) < 32 {
		return "", errors.New("cannot mint download ticket")
	}
	return a.downloadTicketCodec().Encode(downloadTicket{
		UserID: userID,
		Path:   path,
		Exp:    time.Now().Add(ttl).Unix(),
	})
}

func (a *API) verifyDownloadTicket(r *http.Request, userID string) bool {
	if r == nil || userID == "" || len(a.cfg.CursorKey) < 32 {
		return false
	}
	raw := strings.TrimSpace(r.URL.Query().Get("ticket"))
	if raw == "" {
		return false
	}
	tok, err := a.downloadTicketCodec().Decode(raw)
	if err != nil {
		return false
	}
	return tok.UserID == userID && tok.Path == r.URL.Path && time.Now().Unix() <= tok.Exp
}

func validGuardProblem(problem *Problem) bool {
	if problem == nil || !slices.Contains(RegisteredErrorCodes(), problem.Code) {
		return false
	}
	return problem.Status == 403 || problem.Status == 429 || problem.Status == 499 || problem.Status == 503
}

// CheckGuardScope evaluates registered guard hooks against a database-verified
// authoritative school scope after route dispatch without double-charging rate limits.
func (a *API) CheckGuardScope(ctx context.Context, operation, school string) *Problem {
	if len(a.guards) == 0 || school == "" {
		return nil
	}
	if !schoolSlugPattern.MatchString(school) {
		return Invalid()
	}
	info := requestInfo(ctx)
	principal := Current(ctx)
	preauth := info.req != nil && info.req.Method == http.MethodGet && principal.ID != "" && a.verifyDownloadTicket(info.req, principal.ID)
	in := GuardInput{
		Request:       info.req,
		Principal:     principal,
		Class:         Protected,
		Operation:     operation,
		ClientIP:      info.ip,
		School:        school,
		ScopeOnly:     true,
		Preauthorized: preauth,
	}
	for _, g := range a.guards {
		if problem := g.Check(ctx, in); problem != nil {
			if !validGuardProblem(problem) {
				return ServerError(ctx, 500, "guard", problem)
			}
			return problem
		}
	}
	return nil
}

type requestStateTracker struct {
	mu            sync.Mutex
	operation     string
	outcomeStatus int
	pendingErr    *ErrorObservation
}

func (t *requestStateTracker) setOperation(operation string) {
	t.mu.Lock()
	t.operation = operation
	t.mu.Unlock()
}

func (t *requestStateTracker) operationOr(fallback string) string {
	t.mu.Lock()
	op := t.operation
	t.mu.Unlock()
	if op != "" {
		return op
	}
	return fallback
}

func (t *requestStateTracker) recordOutcome(status int) {
	t.mu.Lock()
	t.outcomeStatus = status
	t.mu.Unlock()
}

func (t *requestStateTracker) outcomeOr(fallback int) int {
	t.mu.Lock()
	status := t.outcomeStatus
	t.mu.Unlock()
	if status != 0 {
		return status
	}
	return fallback
}

// recordError retains at most one error observation per request, giving a real
// panic precedence over an earlier non-panic failure in the same request.
func (t *requestStateTracker) recordError(obs ErrorObservation) {
	t.mu.Lock()
	if t.pendingErr == nil || (obs.Panic && !t.pendingErr.Panic) {
		copied := obs
		t.pendingErr = &copied
	}
	t.mu.Unlock()
}

func (t *requestStateTracker) takeError() *ErrorObservation {
	t.mu.Lock()
	obs := t.pendingErr
	t.pendingErr = nil
	t.mu.Unlock()
	return obs
}

func requestInfo(ctx context.Context) requestMetadata {
	m, _ := ctx.Value(requestInfoKey{}).(requestMetadata)
	return m
}
func requestTracker(ctx context.Context) *requestStateTracker { return requestInfo(ctx).tracker }
func RequestMemo(ctx context.Context) *sync.Map               { return requestInfo(ctx).memo }
func RequestLocale(ctx context.Context) string                { return requestInfo(ctx).locale }
func ClientIP(ctx context.Context) string                     { return requestInfo(ctx).ip }

// TransformFile runs registered FileTransferHooks in order. If no hook transforms
// the file, returns (nil, false, nil) so callers keep their zero-copy fast path.
func (a *API) TransformFile(ctx context.Context, in FileTransferInput, open func() (io.ReadCloser, error)) (*FileTransferResult, bool, error) {
	if len(a.fileTransformers) == 0 {
		return nil, false, nil
	}
	var current *FileTransferResult
	var callbacks []func(context.Context, FileTransferOutcome)
	curIn := in
	curIn.DeliveryPurpose = DeliveryExplicitExport
	if in.DeliveryPurpose != "" {
		curIn.DeliveryPurpose = curIn.DeliveryPurpose.Tighten(in.DeliveryPurpose)
	}
	abortPrevious := func() {
		if current != nil {
			_ = current.Body.Close()
		}
		for _, fn := range callbacks {
			fn(context.WithoutCancel(ctx), FileTransferOutcome{Status: 500})
		}
	}
	for _, h := range a.fileTransformers {
		nextOpen := open
		if current != nil {
			prev := current.Body
			nextOpen = func() (io.ReadCloser, error) {
				if _, err := prev.Seek(0, io.SeekStart); err != nil {
					return nil, err
				}
				return io.NopCloser(prev), nil
			}
		}
		res, transformed, err := h.TransformFile(ctx, curIn, nextOpen)
		if err != nil {
			abortPrevious()
			return nil, false, err
		}
		if !transformed {
			continue
		}
		if res != nil && res.OnFinish != nil {
			callbacks = append(callbacks, res.OnFinish)
		}
		if res == nil || res.Body == nil || res.Size < 0 {
			if res != nil && res.Body != nil {
				_ = res.Body.Close()
			}
			abortPrevious()
			return nil, false, errors.New("invalid file transfer result")
		}
		if current != nil {
			_ = current.Body.Close()
		}
		current = &FileTransferResult{Body: res.Body, Size: res.Size}
		curIn.Size = res.Size
		if res.DeliveryPurpose != "" {
			curIn.DeliveryPurpose = curIn.DeliveryPurpose.Tighten(res.DeliveryPurpose)
		}
		current.DeliveryPurpose = curIn.DeliveryPurpose
	}
	if current == nil {
		return nil, false, nil
	}
	if _, err := current.Body.Seek(0, io.SeekStart); err != nil {
		abortPrevious()
		return nil, false, err
	}
	if len(callbacks) > 1 {
		fns := callbacks
		current.OnFinish = func(fctx context.Context, outcome FileTransferOutcome) {
			for _, fn := range fns {
				fn(fctx, outcome)
			}
		}
	} else if len(callbacks) == 1 {
		current.OnFinish = callbacks[0]
	}
	return current, true, nil
}

func isTrustedProxy(addr netip.Addr, trusted []netip.Prefix) bool {
	for _, prefix := range trusted {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func parseNormalizedIP(raw string) (netip.Addr, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return netip.Addr{}, false
	}
	addr, err := netip.ParseAddr(trimmed)
	if err != nil {
		return netip.Addr{}, false
	}
	return addr.Unmap(), true
}

func resolveClientIP(r *http.Request, trusted []netip.Prefix) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, ok := parseNormalizedIP(host)
	if !ok {
		return strings.TrimSpace(host)
	}
	if len(trusted) == 0 || !isTrustedProxy(peer, trusted) {
		return peer.String()
	}
	if xffValues := r.Header.Values("X-Forwarded-For"); len(xffValues) > 0 {
		var hops []string
		for _, header := range xffValues {
			for _, part := range strings.Split(header, ",") {
				hops = append(hops, strings.TrimSpace(part))
			}
		}
		for i := len(hops) - 1; i >= 0; i-- {
			hop, valid := parseNormalizedIP(hops[i])
			if !valid {
				return peer.String()
			}
			if !isTrustedProxy(hop, trusted) {
				return hop.String()
			}
		}
		return peer.String()
	}
	if realIP, valid := parseNormalizedIP(r.Header.Get("X-Real-IP")); valid && !isTrustedProxy(realIP, trusted) {
		return realIP.String()
	}
	return peer.String()
}

// RecordStreamAbort records the logical outcome status (e.g. 499 on client
// disconnect) before panicking with http.ErrAbortHandler on a started stream.
func RecordStreamAbort(ctx context.Context, status int) {
	if tracker := requestTracker(ctx); tracker != nil {
		tracker.recordOutcome(status)
	}
}

func normalizeMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return method
	default:
		return "OTHER"
	}
}

// A stream cannot be replaced by a problem document after its first byte.
type responseState struct {
	http.ResponseWriter
	started bool
	status  int
}

func (w *responseState) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *responseState) WriteHeader(code int) {
	if !w.started && (code < 100 || code >= 200 || code == http.StatusSwitchingProtocols) {
		w.started = true
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}
func (w *responseState) Write(data []byte) (int, error) {
	if !w.started {
		w.started = true
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(data)
}
func (w *responseState) Flush() {
	if !w.started {
		w.started = true
		w.status = http.StatusOK
	}
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

func (a *API) observeRequest(ctx context.Context, obs RequestObservation) {
	for _, observer := range a.requestObservers {
		func() {
			defer func() {
				if v := recover(); v != nil {
					slog.ErrorContext(ctx, "request observer panic", "observer_type", fmt.Sprintf("%T", observer), "panic_type", fmt.Sprintf("%T", v))
				}
			}()
			observer.ObserveRequest(ctx, obs)
		}()
	}
}

func (a *API) observeError(ctx context.Context, obs ErrorObservation) {
	for _, observer := range a.errorObservers {
		func() {
			defer func() {
				if v := recover(); v != nil {
					slog.ErrorContext(ctx, "error observer panic", "observer_type", fmt.Sprintf("%T", observer), "panic_type", fmt.Sprintf("%T", v))
				}
			}()
			observer.ObserveError(ctx, obs)
		}()
	}
}

func statusOr(status, fallback int) int {
	if status == 0 {
		return fallback
	}
	return status
}

func (a *API) requestMiddleware(next http.Handler) http.Handler {
	return observeRequests(a, next)
}

func requestMiddleware(next http.Handler) http.Handler {
	return observeRequests(nil, next)
}

func observeRequests(a *API, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		var trusted []netip.Prefix
		if a != nil {
			trusted = a.trustedProxies
		}
		ip := resolveClientIP(r, trusted)
		locale, _, _ := strings.Cut(r.Header.Get("Accept-Language"), ",")
		locale, _, _ = strings.Cut(locale, ";")
		id := rand.Text()[:16]
		normMethod := normalizeMethod(r.Method)
		tracker := &requestStateTracker{}
		meta := requestMetadata{
			id:      id,
			ip:      ip,
			locale:  strings.TrimSpace(locale),
			method:  normMethod,
			req:     r,
			tracker: tracker,
			memo:    &sync.Map{},
		}
		ctx := context.WithValue(r.Context(), requestInfoKey{}, meta)
		w.Header().Set("X-Request-Id", id)
		state := &responseState{ResponseWriter: w}
		defer func() {
			panicked := false
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					if a != nil {
						if obs := tracker.takeError(); obs != nil {
							a.observeError(ctx, *obs)
						}
						fallback := statusOr(state.status, http.StatusInternalServerError)
						if errors.Is(r.Context().Err(), context.Canceled) {
							fallback = 499
						}
						a.observeRequest(ctx, RequestObservation{
							Operation: tracker.operationOr("unmatched"),
							Method:    normMethod,
							Status:    tracker.outcomeOr(fallback),
							Duration:  time.Since(start),
						})
					}
					panic(v)
				}
				panicked = true
				var pattern string
				if rc := chi.RouteContext(r.Context()); rc != nil {
					pattern = rc.RoutePattern()
				}
				if pattern == "" {
					pattern = "unmatched"
				}
				slog.ErrorContext(ctx, "request panic", "request_id", id, "method", normMethod, "path", pattern, "panic_type", fmt.Sprintf("%T", v))
				opName := tracker.operationOr(pattern)
				tracker.recordError(ErrorObservation{
					RequestID: id,
					Operation: opName,
					Method:    normMethod,
					Status:    http.StatusInternalServerError,
					CauseType: fmt.Sprintf("%T", v),
					Panic:     true,
				})
				if state.started {
					if a != nil {
						if obs := tracker.takeError(); obs != nil {
							a.observeError(ctx, *obs)
						}
						a.observeRequest(ctx, RequestObservation{
							Operation: opName,
							Method:    normMethod,
							Status:    http.StatusInternalServerError,
							Duration:  time.Since(start),
						})
					}
					panic(http.ErrAbortHandler)
				}
				clear(w.Header())
				w.Header().Set("X-Request-Id", id)
				w.Header().Set("X-Content-Type-Options", "nosniff")
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("Content-Type", "application/problem+json")
				state.WriteHeader(http.StatusInternalServerError)
				_ = json.NewEncoder(state).Encode(serverProblem(http.StatusInternalServerError))
			}
			if a == nil {
				return
			}
			status := tracker.outcomeOr(statusOr(state.status, http.StatusOK))
			if panicked {
				status = http.StatusInternalServerError
			}
			opName := tracker.operationOr("unmatched")
			if obs := tracker.takeError(); obs != nil {
				a.observeError(ctx, *obs)
			} else if status >= 500 {
				a.observeError(ctx, ErrorObservation{
					RequestID: id,
					Operation: opName,
					Method:    normMethod,
					Status:    status,
					CauseType: "http_5xx",
				})
			}
			a.observeRequest(ctx, RequestObservation{
				Operation: opName,
				Method:    normMethod,
				Status:    status,
				Duration:  time.Since(start),
			})
		}()
		next.ServeHTTP(state, r.WithContext(ctx))
	})
}
