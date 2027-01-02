package appcore

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/domains/admin"
	"github.com/StuHelper/stuhelper/backend/internal/domains/system"
	"github.com/danielgtaylor/huma/v2"
)

type output[T any] struct{ Body T }

type credentials struct{ Body CredentialsBody }
type CredentialsBody struct {
	Username string `json:"username" minLength:"1" maxLength:"80"`
	Password string `json:"password" minLength:"1" maxLength:"512"`
}

type Cookies struct {
	SetCookie []http.Cookie `header:"Set-Cookie"`
}

func (a *API) Cookies(token, csrf string, deadline ...time.Time) *Cookies {
	ttl := a.cfg.SessionTiming().Absolute
	expires := time.Now().Add(ttl)
	if len(deadline) > 0 {
		expires = deadline[0]
		ttl = time.Until(expires)
	}
	age := int(ttl / time.Second)
	if age < 1 {
		token = ""
		csrf = ""
	}
	if token == "" {
		age = -1
		expires = time.Unix(1, 0)
	}
	secure, _ := a.cfg.SecureOrigins()
	out := &Cookies{}
	for _, name := range []string{"stuhelper_session", "stuhelper_csrf"} {
		session := name == "stuhelper_session"
		value := token
		if !session {
			value = csrf
		}
		out.SetCookie = append(out.SetCookie, http.Cookie{Name: name, Value: value, Path: "/", MaxAge: age, Expires: expires, SameSite: http.SameSiteLaxMode, HttpOnly: session, Secure: secure})
	}
	return out
}

func op(method, path, id string) huma.Operation {
	return huma.Operation{Method: method, Path: path, OperationID: id}
}

type LocalAuthExtension struct{}

func (*LocalAuthExtension) Capability() string    { return "auth.local" }
func (*LocalAuthExtension) Enabled(c Config) bool { return c.LocalAuth }
func (*LocalAuthExtension) Register(a *API) {
	Register(a, op("POST", "/api/v1/auth/tokens", "createTokenSession"), tokenPolicy(), a.createTokenSession)
	Register(a, op("POST", "/api/v1/auth/login", "login"), RoutePolicy{Auth: Public, Cache: CacheNoStore, Guard: Protected, Consent: Exempt}, func(ctx context.Context, in *credentials) (*Cookies, error) {
		id, err := a.authenticate(ctx, in.Body)
		if err != nil {
			return nil, err
		}
		token, csrf, err := a.auth.Start(ctx, id)
		if err != nil {
			return nil, TokenError(err)
		}
		row, e := a.auth.Session(ctx, token, false)
		if e != nil {
			return nil, TokenError(e)
		}
		return a.Cookies(token, csrf, row.AbsoluteUntil.Time), nil
	})
}

func (a *API) authRoutes() {
	a.consentRoutes()
	a.sessionRoutes()
	member := RoutePolicy{Auth: Member, Cache: CacheNoStore, Guard: None, Consent: Exempt}
	Register(a, op("GET", "/api/v1/auth/session", "session"), member, func(ctx context.Context, _ *struct{}) (*output[Principal], error) {
		s := CurrentSession(ctx)
		if err := s.loadGrants(ctx, a); err != nil {
			return nil, authReadError(ctx, "permissions", err)
		}
		p := s.Principal
		problem := a.consentProblem(ctx, p)
		if problem != nil && problem.Code != "consent_required" {
			return nil, problem
		}
		p.ConsentRequired = problem != nil
		return &output[Principal]{p}, nil
	})
	Register(a, op("POST", "/api/v1/auth/logout", "logout"), member, func(ctx context.Context, _ *struct{}) (*Cookies, error) {
		return a.logout(ctx, false)
	})
	Register(a, op("POST", "/api/v1/auth/logout-all", "logoutAll"), member, func(ctx context.Context, _ *struct{}) (*Cookies, error) {
		return a.logout(ctx, true)
	})
}

func (a *API) systemRoutes(s system.Service) {
	probe := RoutePolicy{Auth: Public, Cache: CacheNoStore, Guard: None, Consent: Exempt}
	Register(a, op("GET", "/healthz", "health"), probe, func(context.Context, *struct{}) (*struct{}, error) { return &struct{}{}, nil })
	Register(a, op("GET", "/readyz", "ready"), probe, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		if err := s.Ready(ctx); err != nil {
			return nil, authReadError(ctx, "readiness", err)
		}
		return &struct{}{}, nil
	})
	Register(a, op("GET", "/api/v1/system/capabilities", "capabilities"), RoutePolicy{Auth: Public, Cache: CachePublicETag, Guard: None, Consent: Exempt}, func(context.Context, *struct{}) (*output[system.Capabilities], error) {
		return &output[system.Capabilities]{s.Capabilities()}, nil
	})
}

type policiesInput struct {
	School string `query:"school" required:"false" maxLength:"100"`
}

type updateInput struct {
	Key         string `path:"key"`
	Idempotency string `header:"Idempotency-Key" required:"true"`
	Body        Change
}

type auditInput struct {
	ScopeFilter
	admin.AuditFilter
	Cursor string `query:"cursor"`
}

type PolicyExtension struct{}

func (*PolicyExtension) Capability() string { return "policies" }
func (*PolicyExtension) Register(a *API) {
	read := AdminPolicy("platform.policies.read", ScopeScoped)
	read.Cache = CachePrivateETag
	Register(a, op("GET", "/api/v1/admin/policies", "policies"), read, func(ctx context.Context, in *policiesInput) (*output[[]Policy], error) {
		if in.School != "" {
			if !ValidSchoolSlug(in.School) {
				return nil, Invalid()
			}
			if _, err := a.Queries().LockSchoolShare(ctx, in.School); err != nil {
				return nil, ResourceError(err)
			}
		}
		items, err := a.store.Snapshot(ctx, in.School)
		if !CurrentSession(ctx).Allows(read.Permission, GlobalScope) {
			items = slices.DeleteFunc(items, func(p Policy) bool { return !p.School })
		}
		return &output[[]Policy]{items}, err
	})
	Register(a, op("PUT", "/api/v1/admin/policies/{key}", "updatePolicy"), AdminPolicy("platform.policies.manage", ScopeScoped), func(ctx context.Context, in *updateInput) (*output[Revision], error) {
		rev, err := a.store.Update(ctx, UpdateOptions{
			Actor:         Current(ctx).ID,
			Key:           in.Key,
			Idempotency:   in.Idempotency,
			Change:        in.Body,
			RequireReason: !Current(ctx).IsSuperAdmin,
		})
		return &output[Revision]{rev}, err
	})
}

type AuditExtension struct{}

func (*AuditExtension) Capability() string { return "audit" }
func (*AuditExtension) Register(a *API) {
	s := admin.Service{Q: a.Queries()}
	Register(a, op("GET", "/api/v1/admin/audit-logs", "auditLogs"), AdminPolicy("platform.audit.read", ScopeScoped), func(ctx context.Context, in *auditInput) (*output[admin.Page], error) {
		scope := in.FilterScope()
		if !in.Normalize() {
			return nil, Invalid()
		}
		filters, err := json.Marshal(in.AuditFilter)
		if err != nil {
			return nil, err
		}
		codec := Codec[admin.Position]{[]byte(a.cfg.CursorKey), "audit:" + Current(ctx).ID + ScopeKey(scope) + "\x00" + string(filters), 512}
		var pos *admin.Position
		if in.Cursor != "" {
			decoded, err := codec.Decode(in.Cursor)
			if err != nil {
				return nil, err
			}
			pos = &decoded
		}
		page, next, err := s.Audit(ctx, pos, scope, in.AuditFilter)
		if err != nil {
			return nil, err
		}
		if next != nil {
			page.Cursor, err = codec.Encode(*next)
		}
		return &output[admin.Page]{page}, err
	})
}
