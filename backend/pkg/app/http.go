package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
)

type API struct {
	huma     huma.API
	adapter  *policyAdapter
	cfg      Config
	auth     auth.Service
	store    *Store
	guard    GuardHook
	provider AuthProvider
	consent  VerificationHook
}

type policyAdapter struct {
	huma.Adapter
	api     *API
	pending *RoutePolicy
	routes  map[*huma.Operation]RoutePolicy
}

func newAPI(c Config) *API {
	a := &API{cfg: c, guard: NoopGuard{}}
	a.adapter = &policyAdapter{Adapter: humachi.NewAdapter(chi.NewRouter()), api: a, routes: map[*huma.Operation]RoutePolicy{}}
	cfg := huma.DefaultConfig("StuHelper", "1.0.0")
	cfg.DocsPath, cfg.OpenAPIPath, cfg.SchemasPath = "", "", ""
	cfg.CreateHooks = nil
	a.huma = huma.NewAPI(cfg, a.adapter)
	return a
}

func Register[I, O any](a *API, op huma.Operation, p RoutePolicy, fn func(context.Context, *I) (*O, error)) {
	a.adapter.pending = &p
	defer func() { a.adapter.pending = nil }()
	huma.Register(a.huma, op, fn)
}

func (d *policyAdapter) Handle(op *huma.Operation, next func(huma.Context)) {
	var p RoutePolicy
	if d.pending != nil {
		p = *d.pending
	}
	d.routes[op] = p
	d.Adapter.Handle(op, func(ctx huma.Context) {
		r, w := humachi.Unwrap(ctx)
		d.api.dispatch(w, r, op, p, next)
	})
}

func (p RoutePolicy) valid() bool {
	return p.Auth >= Public && p.Auth <= Admin && p.Cache >= CacheNoStore && p.Cache <= CachePublicETag &&
		p.Guard >= None && p.Guard <= Protected && p.Consent >= Exempt && p.Consent <= Required &&
		(p.Cache != CachePrivateETag || p.Auth != Public) && (p.Cache != CachePublicETag || p.Auth == Public)
}

func (a *API) VerifyRoutes() error {
	seen := map[string]bool{}
	for op, p := range a.adapter.routes {
		k := op.Method + " " + op.Path
		if seen[k] || !p.valid() || (p.Consent == Required && a.consent == nil) {
			return fmt.Errorf("duplicate or unclassified route %s", k)
		}
		seen[k] = true
	}
	for path, item := range a.huma.OpenAPI().Paths {
		for _, op := range []*huma.Operation{item.Get, item.Post, item.Put, item.Patch, item.Delete, item.Head, item.Options, item.Trace} {
			if op != nil && !a.adapter.routes[op].valid() {
				return fmt.Errorf("missing route policy %s", path)
			}
		}
	}
	return nil
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.adapter.ServeHTTP(w, r) }

type requestKey struct{}

type session struct {
	Principal
	token string
}

func Current(ctx context.Context) Principal { return ctx.Value(requestKey{}).(session).Principal }

func cookie(r *http.Request, name string) string {
	c, _ := r.Cookie(name)
	if c == nil {
		return ""
	}
	return c.Value
}

func (a *API) authorize(r *http.Request, p RoutePolicy) (session, *Problem) {
	var s session
	var csrf string
	if p.Auth != Public {
		s.token = cookie(r, "stuhelper_session")
		u, err := a.auth.Session(r.Context(), s.token)
		if errors.Is(err, pgx.ErrNoRows) && a.provider != nil {
			s.Principal, csrf, err = a.provider.Authenticate(r)
		} else {
			s.Principal = Principal{u.Uid, u.DisplayName, u.Role}
			csrf = u.CsrfToken
		}
		if err != nil || s.ID == "" {
			return s, NewError(401, "unauthorized", "Sign in required")
		}
		if p.Auth == Admin && s.Role != "admin" {
			return s, NewError(403, "forbidden", "Administrator required")
		}
	}
	switch r.Method {
	case "POST", "PUT", "PATCH", "DELETE":
		if r.Method == "POST" && r.URL.Path == "/api/v1/auth/login" {
			break
		}
		origin := r.Header.Get("Origin")
		if origin == "" || !slices.Contains(strings.Split(a.cfg.Origins, ","), origin) || csrf == "" || cookie(r, "stuhelper_csrf") != csrf || r.Header.Get("X-CSRF-Token") != csrf {
			return s, NewError(403, "csrf", "Request verification failed")
		}
	}
	if p.Guard == Protected && a.guard.Check(r.Context(), s.Principal, p.Guard) != nil {
		return s, NewError(403, "forbidden", "Guard rejected request")
	}
	if p.Consent == Required && (a.consent == nil || a.consent.Verify(r.Context(), s.Principal) != nil) {
		return s, NewError(403, "forbidden", "Consent required")
	}
	return s, nil
}

type response struct {
	bytes.Buffer
	header http.Header
	status int
}

func (b *response) Header() http.Header { return b.header }

func (b *response) WriteHeader(code int) { b.status = code }

func (a *API) dispatch(w http.ResponseWriter, r *http.Request, op *huma.Operation, p RoutePolicy, next func(huma.Context)) {
	w.Header().Set("Cache-Control", "no-store")
	if !p.valid() {
		w.WriteHeader(500)
		return
	}
	s, problem := a.authorize(r, p)
	if problem != nil {
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(problem.Status)
		_ = json.NewEncoder(w).Encode(problem)
		return
	}
	b := &response{header: make(http.Header), status: 200}
	next(humachi.NewContext(op, r.WithContext(context.WithValue(r.Context(), requestKey{}, s)), b))
	for k, v := range b.header {
		w.Header()[k] = v
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Del("ETag")
	if b.status == 200 && p.Cache != CacheNoStore {
		hash := sha256.New()
		if p.Cache == CachePrivateETag {
			school := r.Header.Get("X-School-ID")
			locale := r.Header.Get("Accept-Language")
			_, _ = fmt.Fprintf(hash, "v1\x00%s\x00%s\x00%s\x00", s.ID, school, locale)
			w.Header().Set("Cache-Control", "private, no-cache")
			w.Header().Set("Vary", "Cookie, X-School-ID, Accept-Language")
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
