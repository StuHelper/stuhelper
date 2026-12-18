package app

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/StuHelper/stuhelper/backend/internal/domains/admin"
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
	out := &cookies{}
	for _, name := range []string{"stuhelper_session", "stuhelper_csrf"} {
		session := name == "stuhelper_session"
		value := token
		if !session {
			value = csrf
		}
		out.SetCookie = append(out.SetCookie, http.Cookie{Name: name, Value: value, Path: "/", MaxAge: age, SameSite: http.SameSiteLaxMode, HttpOnly: session, Secure: !strings.Contains(a.cfg.Origins, "http://")})
	}
	return out
}

func op(method, path, id string) huma.Operation {
	return huma.Operation{Method: method, Path: path, OperationID: id}
}

func (a *API) authRoutes() {
	Register(a, op("POST", "/api/v1/auth/login", "login"), RoutePolicy{Public, CacheNoStore, Protected, Exempt}, func(ctx context.Context, in *credentials) (*cookies, error) {
		token, csrf, err := a.auth.Login(ctx, in.Body.Username, in.Body.Password)
		if err != nil {
			return nil, NewError(401, "unauthorized", "Invalid credentials")
		}
		return a.cookies(token, csrf), nil
	})
	member := RoutePolicy{Member, CacheNoStore, None, Exempt}
	Register(a, op("GET", "/api/v1/auth/session", "session"), member, func(ctx context.Context, _ *struct{}) (*output[Principal], error) {
		return &output[Principal]{Current(ctx)}, nil
	})
	Register(a, op("POST", "/api/v1/auth/logout", "logout"), member, func(ctx context.Context, _ *struct{}) (*cookies, error) {
		if err := a.auth.Logout(ctx, ctx.Value(requestKey{}).(session).token); err != nil {
			return nil, err
		}
		return a.cookies("", ""), nil
	})
}

func (a *API) systemRoutes(s system.Service) {
	probe := RoutePolicy{Public, CacheNoStore, None, Exempt}
	Register(a, op("GET", "/healthz", "health"), probe, func(context.Context, *struct{}) (*struct{}, error) { return &struct{}{}, nil })
	Register(a, op("GET", "/readyz", "ready"), probe, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		if s.Ready(ctx) != nil {
			return nil, NewError(503, "internal", "Database unavailable")
		}
		return &struct{}{}, nil
	})
	Register(a, op("GET", "/api/v1/system/capabilities", "capabilities"), RoutePolicy{Public, CachePublicETag, None, Exempt}, func(context.Context, *struct{}) (*output[system.Capabilities], error) {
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
	Cursor string `query:"cursor"`
}

func (a *API) adminRoutes(s admin.Service) {
	read := RoutePolicy{Admin, CachePrivateETag, None, Exempt}
	adminOnly := RoutePolicy{Admin, CacheNoStore, None, Exempt}
	Register(a, op("GET", "/api/v1/admin/policies", "policies"), read, func(ctx context.Context, in *policiesInput) (*output[[]Policy], error) {
		items, err := a.store.Snapshot(ctx, in.School)
		return &output[[]Policy]{items}, err
	})
	Register(a, op("PUT", "/api/v1/admin/policies/{key}", "updatePolicy"), adminOnly, func(ctx context.Context, in *updateInput) (*output[Revision], error) {
		rev, err := a.store.Update(ctx, Current(ctx).ID, in.Key, in.Idempotency, in.Body)
		return &output[Revision]{rev}, err
	})
	Register(a, op("GET", "/api/v1/admin/audit-logs", "auditLogs"), adminOnly, func(ctx context.Context, in *auditInput) (*output[admin.Page], error) {
		codec := Codec[admin.Position]{[]byte(a.cfg.CursorKey), "audit:" + Current(ctx).ID, 512}
		pos := admin.Position{Time: time.Now().Add(time.Minute), ID: "00000000-0000-0000-0000-000000000000"}
		var err error
		if in.Cursor != "" {
			if pos, err = codec.Decode(in.Cursor); err != nil {
				return nil, err
			}
		}
		page, next, err := s.Audit(ctx, pos)
		if err != nil {
			return nil, err
		}
		if next != nil {
			page.Cursor, err = codec.Encode(*next)
		}
		return &output[admin.Page]{page}, err
	})
}
