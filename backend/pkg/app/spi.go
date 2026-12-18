package app

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

type AuthMode uint8

const (
	Public AuthMode = iota + 1
	Member
	Admin
)

type CacheMode uint8

const (
	CacheNoStore CacheMode = iota + 1
	CachePrivateETag
	CachePublicETag
)

type GuardClass uint8

const (
	None GuardClass = iota + 1
	Protected
)

type ConsentMode uint8

const (
	Exempt ConsentMode = iota + 1
	Required
)

type RoutePolicy struct {
	Auth    AuthMode
	Cache   CacheMode
	Guard   GuardClass
	Consent ConsentMode
}

type Principal struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

type Extension interface {
	Capability() string
	Register(*API)
}

// AuthProvider authenticates external identities, e.g. verified OIDC sessions.
type AuthProvider interface {
	Authenticate(*http.Request) (Principal, string, error)
}

type GuardHook interface {
	Check(context.Context, Principal, GuardClass) error
}

type VerificationHook interface {
	Verify(context.Context, Principal) error
}

type EntitlementHook interface {
	Allowed(context.Context, Principal, string) bool
}

type ContentScreenHook interface {
	Screen(context.Context, Principal, string) error
}

type StorageDriver interface {
	Open(context.Context, string) (io.ReadCloser, error)
}

type NoopGuard struct{}

func (NoopGuard) Check(context.Context, Principal, GuardClass) error { return nil }

type FreeEntitlement struct{}

func (FreeEntitlement) Allowed(context.Context, Principal, string) bool { return true }

type LocalStorageDriver struct{ Root string }

func (d LocalStorageDriver) Open(_ context.Context, key string) (io.ReadCloser, error) {
	if !filepath.IsLocal(key) {
		return nil, os.ErrInvalid
	}
	return os.OpenInRoot(d.Root, key)
}
