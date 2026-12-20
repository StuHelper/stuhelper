// Package storage owns immutable physical objects. Callers supply a completed staging file.
package storage

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/danielgtaylor/huma/v2"
	"go.uber.org/fx"
)

var (
	ErrNotFound = errors.New("object not found")
	ErrKey      = errors.New("invalid object key")
	ErrStorage  = errors.New("storage unavailable")
)

type Driver interface {
	Kind() string
	Put(context.Context, string, *os.File) error
	Open(context.Context, string) (io.ReadCloser, error)
	OpenRange(context.Context, string, int64, int64) (io.ReadCloser, error)
	Stat(context.Context, string) (int64, error)
	Delete(context.Context, string) error
	HealthCheck(context.Context) error
}

var pattern = regexp.MustCompile(`^blobs/[0-9a-f]{2}/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func valid(key string) bool { return pattern.MatchString(key) }

type Extension struct {
	Driver
	Root string
	err  error
}

func env(k string) string { return os.Getenv("STUHELPER_STORAGE_" + k) }
func New() *Extension {
	root := env("ROOT")
	if root == "" {
		root = "data/storage"
	}
	e := &Extension{Root: root}
	kind := env("DRIVER")
	if kind == "" || kind == "local" {
		e.Driver = local{root}
		return e
	}
	e.err = errors.New("invalid storage configuration")
	raw := env("ENDPOINT")
	u, err := url.Parse(raw)
	if err != nil || raw != "" && (u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Scheme != "https" && (kind != "s3" || u.Scheme != "http")) {
		return e
	}
	id, secret := env("ACCESS_KEY"), env("SECRET_KEY")
	switch kind {
	case "s3":
		if env("BUCKET") == "" || env("REGION") == "" || id == "" || secret == "" {
			return e
		}
		e.Driver = newS3()
	case "cos":
		if raw == "" || id == "" || secret == "" {
			return e
		}
		e.Driver = newCOS(u, id, secret)
	case "bhpan":
		if raw == "" || env("TOKEN") == "" || env("ROOT_ID") == "" {
			return e
		}
		e.Driver = &bhpan{cloud: strings.TrimRight(raw, "/"), root: env("ROOT_ID"), token: env("TOKEN"), origins: strings.Fields(env("DATA_ORIGINS")), http: client()}
	default:
		return e
	}
	e.err = nil
	return e
}
func client() *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	transport.TLSHandshakeTimeout = 10 * time.Second
	transport.ResponseHeaderTimeout = 30 * time.Second
	return &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
func (e *Extension) Validate() error { return e.err }
func (e *Extension) Lifecycle(lc fx.Lifecycle) {
	lc.Append(fx.Hook{OnStart: func(context.Context) error { return os.MkdirAll(e.Staging(), 0700) }})
}
func (e *Extension) Staging() string  { return filepath.Join(e.Root, "staging") }
func (*Extension) Capability() string { return "storage" }

type storageStatus struct {
	Driver  string `json:"driver"`
	Healthy bool   `json:"healthy"`
	Blobs   int64  `json:"blobs"`
	Bytes   int64  `json:"bytes"`
}

func (e *Extension) Register(a *app.API) {
	app.Register(a, huma.Operation{Method: "GET", Path: "/api/v1/admin/storage/status", OperationID: "storageStatus"}, app.AdminPolicy("storage.read", app.ScopeGlobal), func(ctx context.Context, _ *struct{}) (*struct{ Body storageStatus }, error) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		out := &struct{ Body storageStatus }{}
		s := &out.Body
		if e.err != nil {
			return nil, e.err
		}
		s.Driver = e.Kind()
		err := a.Pool().QueryRow(ctx, "SELECT count(*),coalesce(sum(size_bytes),0)::bigint FROM core.media_blobs WHERE storage_driver=$1 AND state='ready'", s.Driver).Scan(&s.Blobs, &s.Bytes)
		s.Healthy = e.HealthCheck(ctx) == nil
		return out, err
	})
}
