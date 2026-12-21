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
	"log/slog"
	"net"
	"net/http"
	"slices"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"

	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

type Operation = huma.Operation

type API struct {
	specs        map[string]ModerationKindSpec
	handlers     map[string]*registeredHandler
	river        *river.Client[pgx.Tx]
	huma         huma.API
	adapter      *policyAdapter
	cfg          Config
	auth         auth.Service
	loginLimits  auth.LoginLimits
	store        *Store
	guards       []GuardHook
	provider     AuthProvider
	consent      ConsentHook
	extensions   []Extension
	verification VerificationHook
}

type routeEntry struct {
	policy      RoutePolicy
	scopedInput bool
}

type policyAdapter struct {
	huma.Adapter
	api     *API
	pending *routeEntry
	routes  map[*huma.Operation]routeEntry
}

func NewAPI(c Config) *API {
	a := &API{cfg: c, specs: map[string]ModerationKindSpec{}, handlers: map[string]*registeredHandler{}}
	router := chi.NewRouter()
	router.Use(requestMiddleware)
	a.adapter = &policyAdapter{Adapter: humachi.NewAdapter(router), api: a, routes: map[*huma.Operation]routeEntry{}}
	cfg := huma.DefaultConfig("StuHelper", "1.0.0")
	cfg.DocsPath, cfg.OpenAPIPath, cfg.SchemasPath = "", "", ""
	cfg.CreateHooks = nil
	a.huma = huma.NewAPI(cfg, a.adapter)
	return a
}

type ScopedCollection interface {
	Restrict([]Grant, string) bool
}

func Register[I, O any](a *API, op huma.Operation, p RoutePolicy, fn func(context.Context, *I) (*O, error)) {
	if p.Auth == Admin {
		if op.Extensions == nil {
			op.Extensions = map[string]any{}
		}
		op.Extensions["x-permission"] = p.Permission
		op.Extensions["x-scope"] = map[ScopeMode]string{ScopeScoped: "scoped", ScopeGlobal: "global", ScopeResource: "resource"}[p.Scope]
	}
	var zero *I
	_, hasScoped := any(zero).(ScopedInput)
	_, collection := any(zero).(ScopedCollection)
	a.adapter.pending = &routeEntry{policy: p, scopedInput: hasScoped || collection}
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
		out, err := fn(ctx, input)
		if err != nil {
			return nil, handlerError(ctx, op.OperationID, err)
		}
		return out, err
	})
}

func handlerError(ctx context.Context, operation string, err error) error {
	var status huma.StatusError
	if errors.As(err, &status) {
		return err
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
		d.api.dispatch(w, r, op, entry.policy, next)
	})
}

func (p RoutePolicy) valid() bool {
	if p.Auth == Public && (p.Consent == Required || p.RequireVerification) {
		return false
	}
	if p.Auth == Admin {
		if strings.TrimSpace(p.Permission) == "" || (p.Scope != ScopeGlobal && p.Scope != ScopeScoped && p.Scope != ScopeResource) {
			return false
		}
	} else if p.Permission != "" || p.Scope != ScopeNone {
		return false
	}
	return p.Auth >= Public && p.Auth <= Admin && p.Cache >= CacheNoStore && p.Cache <= CachePublicETag &&
		p.Guard >= None && p.Guard <= Protected && p.Consent >= Exempt && p.Consent <= Required &&
		(p.Cache != CachePrivateETag || p.Auth != Public) && (p.Cache != CachePublicETag || p.Auth == Public)
}

func cacheable(method string) bool { return method == http.MethodGet || method == http.MethodHead }

func (a *API) VerifyRoutes() error {
	seen := map[string]bool{}
	for op, entry := range a.adapter.routes {
		p := entry.policy
		k := op.Method + " " + op.Path
		if !cacheable(op.Method) && p.Cache != CacheNoStore {
			return fmt.Errorf("%s must be no-store", k)
		}
		if p.RequireVerification && a.verification == nil {
			return fmt.Errorf("%s requires identity verification", k)
		}
		if p.Scope == ScopeScoped && !entry.scopedInput {
			return fmt.Errorf("scoped route %s requires ScopedInput", k)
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
	token string
}

func Current(ctx context.Context) Principal { return ctx.Value(requestKey{}).(Session).Principal }

func cookie(r *http.Request, name string) string {
	c, _ := r.Cookie(name)
	if c == nil {
		return ""
	}
	return c.Value
}

func (a *API) authorize(r *http.Request, p RoutePolicy) (Session, *Problem) {
	var s Session
	unsafe := r.Method == "POST" || r.Method == "PUT" || r.Method == "PATCH" || r.Method == "DELETE"
	if unsafe {
		origins := r.Header.Values("Origin")
		if len(origins) != 1 || origins[0] == "" || !slices.Contains(strings.Split(a.cfg.Origins, ","), origins[0]) {
			return s, NewError(403, "csrf", "Origin rejected")
		}
	}
	var csrf string
	if p.Auth != Public {
		s.token = cookie(r, "stuhelper_session")
		u, err := a.auth.Session(r.Context(), s.token)
		if errors.Is(err, pgx.ErrNoRows) && a.provider != nil {
			s.Principal, csrf, err = a.provider.Authenticate(r)
		} else {
			s.Principal = Principal{ID: u.Uid, Username: u.Username, DisplayName: u.DisplayName, Permissions: []string{}, Grants: []Grant{}}
			if u.ClosureEffectiveAt.Valid {
				s.ClosureEffectiveAt = &u.ClosureEffectiveAt.Time
			}
			csrf = u.CsrfToken
		}
		if s.Permissions == nil {
			s.Permissions = []string{}
		}
		if s.Grants == nil {
			s.Grants = []Grant{}
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			if errors.Is(r.Context().Err(), context.Canceled) && errors.Is(err, context.Canceled) {
				return s, canceled()
			}
			return s, ServerError(r.Context(), 503, "session", err)
		}
		if err != nil || s.ID == "" {
			return s, NewError(401, "unauthorized", "Sign in required")
		}
		if p.Auth == Admin {
			if err = s.loadGrants(r.Context(), a); err != nil {
				if errors.Is(r.Context().Err(), context.Canceled) && errors.Is(err, context.Canceled) {
					return s, canceled()
				}
				return s, ServerError(r.Context(), 503, "permissions", err)
			}
			if !slices.Contains(s.Permissions, p.Permission) || (p.Scope == ScopeGlobal && !s.Allows(p.Permission, GlobalScope)) {
				return s, Forbidden()
			}
		}
	}
	if unsafe && p.Auth != Public {
		token := []byte(csrf)
		match := subtle.ConstantTimeCompare(token, []byte(cookie(r, "stuhelper_csrf"))) & subtle.ConstantTimeCompare(token, []byte(r.Header.Get("X-CSRF-Token")))
		if csrf == "" || match != 1 {
			return s, NewError(403, "csrf", "Request verification failed")
		}
	}
	if p.Guard == Protected {
		in := GuardInput{Request: r, Principal: s.Principal, Class: p.Guard}
		for _, g := range a.guards {
			if problem := g.Check(r.Context(), in); problem != nil {
				if (problem.Status != 403 && problem.Status != 429) || !slices.Contains(RegisteredErrorCodes(), problem.Code) {
					return s, ServerError(r.Context(), 500, "guard", problem)
				}
				return s, problem
			}
		}
	}
	if p.Consent == Required {
		if problem := a.consentProblem(r.Context(), s.Principal); problem != nil {
			return s, problem
		}
	}
	if p.RequireVerification && (a.verification == nil || a.verification.Verify(r.Context(), s.Principal) != nil) {
		return s, NewError(403, "forbidden", "Verification required")
	}
	return s, nil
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

func (a *API) dispatch(w http.ResponseWriter, r *http.Request, op *huma.Operation, p RoutePolicy, next func(huma.Context)) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	var s Session
	var problem *Problem
	if !p.valid() {
		problem = ServerError(r.Context(), 500, op.OperationID, nil)
	} else {
		s, problem = a.authorize(r, p)
	}
	if problem != nil {
		for _, name := range []string{"X-Guard-Challenge", "Retry-After"} {
			for _, value := range problem.Headers.Values(name) {
				w.Header().Add(name, value)
			}
		}
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(problem.Status)
		_ = json.NewEncoder(w).Encode(problem)
		return
	}
	reqCtx := r.WithContext(context.WithValue(r.Context(), requestKey{}, s))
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
			school := chi.URLParam(r, "school")
			if school == "" {
				school = r.URL.Query().Get("school")
			}
			locale := r.Header.Get("Accept-Language")
			_, _ = fmt.Fprintf(hash, "v1\x00%s\x00%s\x00%s\x00", s.ID, school, locale)
			w.Header().Set("Cache-Control", "private, no-cache")
			w.Header().Set("Vary", "Cookie, Accept-Language")
		} else {
			w.Header().Set("Cache-Control", "public, max-age=0, must-revalidate")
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
type requestMetadata struct{ id, ip, locale string }

func requestInfo(ctx context.Context) requestMetadata {
	m, _ := ctx.Value(requestInfoKey{}).(requestMetadata)
	return m
}
func RequestLocale(ctx context.Context) string { return requestInfo(ctx).locale }

// A stream cannot be replaced by a problem document after its first byte.
type responseState struct {
	http.ResponseWriter
	started bool
}

func (w *responseState) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *responseState) WriteHeader(code int)        { w.started = true; w.ResponseWriter.WriteHeader(code) }
func (w *responseState) Write(data []byte) (int, error) {
	w.started = true
	return w.ResponseWriter.Write(data)
}
func (w *responseState) Flush() {
	w.started = true
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

func requestMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			ip = r.RemoteAddr
		}
		locale, _, _ := strings.Cut(r.Header.Get("Accept-Language"), ",")
		locale, _, _ = strings.Cut(locale, ";")
		id := rand.Text()[:16]
		ctx := context.WithValue(r.Context(), requestInfoKey{}, requestMetadata{id, ip, strings.TrimSpace(locale)})
		w.Header().Set("X-Request-Id", id)
		state := &responseState{ResponseWriter: w}
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				slog.ErrorContext(ctx, "request panic", "request_id", id, "method", r.Method, "path", r.URL.Path, "panic_type", fmt.Sprintf("%T", v))
				if state.started {
					panic(http.ErrAbortHandler)
				}
				clear(w.Header())
				w.Header().Set("X-Request-Id", id)
				w.Header().Set("X-Content-Type-Options", "nosniff")
				w.Header().Set("Cache-Control", "no-store")
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(500)
				_ = json.NewEncoder(w).Encode(serverProblem(500))
			}
		}()
		next.ServeHTTP(state, r.WithContext(ctx))
	})
}
