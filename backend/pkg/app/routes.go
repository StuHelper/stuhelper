package app

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/StuHelper/stuhelper/backend/internal/domains/admin"
	"github.com/StuHelper/stuhelper/backend/internal/domains/auth"
	"github.com/StuHelper/stuhelper/backend/internal/domains/system"
	"github.com/danielgtaylor/huma/v2"
)

type output[T any] struct{ Body T }

type credentials struct {
	Body struct {
		Username string `json:"username" minLength:"1" maxLength:"80"`
		Password string `json:"password" minLength:"1" maxLength:"512"`
	}
}

type cookies struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
}

func (a *API) cookies(token, csrf string) *cookies {
	age := 43200
	if token == "" {
		age = -1
	}
	secure, _ := a.cfg.origins()
	out := &cookies{}
	for _, name := range []string{"stuhelper_session", "stuhelper_csrf"} {
		session := name == "stuhelper_session"
		value := token
		if !session {
			value = csrf
		}
		out.SetCookie = append(out.SetCookie, http.Cookie{Name: name, Value: value, Path: "/", MaxAge: age, SameSite: http.SameSiteLaxMode, HttpOnly: session, Secure: secure})
	}
	return out
}

func op(method, path, id string) huma.Operation {
	return huma.Operation{Method: method, Path: path, OperationID: id}
}

func (a *API) authRoutes() {
	Register(a, op("POST", "/api/v1/auth/login", "login"), RoutePolicy{Auth: Public, Cache: CacheNoStore, Guard: Protected, Consent: Exempt}, func(ctx context.Context, in *credentials) (*cookies, error) {
		if !a.cfg.LocalAuth {
			return nil, notFound()
		}
		token, csrf, err := a.auth.Login(ctx, in.Body.Username, in.Body.Password)
		if err != nil && !errors.Is(err, auth.ErrInvalidCredentials) {
			return nil, serverError(503, "login", err)
		}
		if err != nil {
			return nil, NewError(401, "unauthorized", "Invalid credentials")
		}
		return a.cookies(token, csrf), nil
	})
	a.oidcRoutes()
	a.consentRoutes()
	member := RoutePolicy{Auth: Member, Cache: CacheNoStore, Guard: None, Consent: Exempt}
	Register(a, op("GET", "/api/v1/auth/session", "session"), member, func(ctx context.Context, _ *struct{}) (*output[Principal], error) {
		s := currentSession(ctx)
		if err := s.loadGrants(ctx, a); err != nil {
			return nil, serverError(503, "permissions", err)
		}
		p := s.Principal
		problem := a.consentProblem(ctx, p)
		if problem != nil && problem.Status >= 500 {
			return nil, problem
		}
		p.ConsentRequired = problem != nil
		return &output[Principal]{p}, nil
	})
	Register(a, op("POST", "/api/v1/auth/logout", "logout"), member, func(ctx context.Context, _ *struct{}) (*cookies, error) {
		if err := a.auth.Logout(ctx, ctx.Value(requestKey{}).(session).token); err != nil {
			return nil, err
		}
		return a.cookies("", ""), nil
	})
}

func (a *API) systemRoutes(s system.Service) {
	probe := RoutePolicy{Auth: Public, Cache: CacheNoStore, Guard: None, Consent: Exempt}
	Register(a, op("GET", "/healthz", "health"), probe, func(context.Context, *struct{}) (*struct{}, error) { return &struct{}{}, nil })
	Register(a, op("GET", "/readyz", "ready"), probe, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		if err := s.Ready(ctx); err != nil {
			return nil, serverError(503, "readiness", err)
		}
		return &struct{}{}, nil
	})
	Register(a, op("GET", "/api/v1/system/capabilities", "capabilities"), RoutePolicy{Auth: Public, Cache: CachePublicETag, Guard: None, Consent: Exempt}, func(context.Context, *struct{}) (*output[system.Capabilities], error) {
		return &output[system.Capabilities]{s.Capabilities()}, nil
	})
}

type policiesInput struct {
	School string `header:"X-School-ID" required:"false" maxLength:"100"`
}

type updateInput struct {
	Key         string `path:"key"`
	Idempotency string `header:"Idempotency-Key" required:"true"`
	Body        Change
}

type auditInput struct {
	ScopeFilter
	Cursor string `query:"cursor"`
}

func (a *API) adminRoutes(s admin.Service) {
	read := adminPolicy("platform.policies.read", ScopeScoped)
	read.Cache = CachePrivateETag
	Register(a, op("GET", "/api/v1/admin/policies", "policies"), read, func(ctx context.Context, in *policiesInput) (*output[[]Policy], error) {
		items, err := a.store.Snapshot(ctx, in.School)
		if !currentSession(ctx).allows(read.Permission, globalScope) {
			items = slices.DeleteFunc(items, func(p Policy) bool { return !p.School })
		}
		return &output[[]Policy]{items}, err
	})
	Register(a, op("PUT", "/api/v1/admin/policies/{key}", "updatePolicy"), adminPolicy("platform.policies.manage", ScopeScoped), func(ctx context.Context, in *updateInput) (*output[Revision], error) {
		rev, err := a.store.Update(ctx, UpdateOptions{
			Actor:         Current(ctx).ID,
			Key:           in.Key,
			Idempotency:   in.Idempotency,
			Change:        in.Body,
			RequireReason: !Current(ctx).IsSuperAdmin,
		})
		return &output[Revision]{rev}, err
	})
	Register(a, op("GET", "/api/v1/admin/audit-logs", "auditLogs"), adminPolicy("platform.audit.read", ScopeScoped), func(ctx context.Context, in *auditInput) (*output[admin.Page], error) {
		scope := in.scope()
		codec := Codec[admin.Position]{[]byte(a.cfg.CursorKey), "audit:" + Current(ctx).ID + scopeKey(scope), 512}
		var pos *admin.Position
		if in.Cursor != "" {
			decoded, err := codec.Decode(in.Cursor)
			if err != nil {
				return nil, err
			}
			pos = &decoded
		}
		page, next, err := s.Audit(ctx, pos, scope)
		if err != nil {
			return nil, err
		}
		if next != nil {
			page.Cursor, err = codec.Encode(*next)
		}
		return &output[admin.Page]{page}, err
	})
}
