// Package storage owns immutable physical objects. Callers supply a completed staging file.
package storage

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/danielgtaylor/huma/v2"
	"go.uber.org/fx"
)

var (
	ErrNotFound = objectstore.ErrNotFound
	ErrKey      = errors.New("invalid object key")
	ErrStorage  = objectstore.ErrStorage
)

type Driver = objectstore.Driver

var pattern = regexp.MustCompile(`^blobs/[0-9a-f]{2}/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func valid(key string) bool { return pattern.MatchString(key) }

type Extension struct {
	Driver
	Root    string
	readers map[string]Driver
	err     error
}

func env(k string) string { return os.Getenv("STUHELPER_STORAGE_" + k) }
func New() *Extension     { return NewAt("") }
func NewAt(root string) *Extension {
	if root != "" {
		return &Extension{Root: root, Driver: local{root}}
	}
	root = env("ROOT")
	if root == "" {
		root = "data/storage"
	}
	kind := env("DRIVER")
	if kind == "" {
		kind = "local"
	}
	if kind == "local" && env("LOCAL_ROOT") != "" {
		root = env("LOCAL_ROOT")
	}
	reads := strings.FieldsFunc(env("READ_DRIVERS"), func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
	cloudReaders := 0
	for _, read := range reads {
		if read != "local" {
			cloudReaders++
		}
	}
	e := &Extension{Root: root}
	e.Driver = e.configured(kind, cloudReaders)
	if e.Driver == nil {
		e.err = errors.New("invalid primary storage configuration")
		return e
	}
	for _, read := range reads {
		e.WithReadDrivers(e.configured(read, cloudReaders))
	}
	return e
}

func (e *Extension) configured(kind string, cloudReaders int) Driver {
	get := func(key string) string {
		if v, ok := os.LookupEnv("STUHELPER_STORAGE_" + strings.ToUpper(kind) + "_" + key); ok {
			return v
		}
		// Only a sole cloud reader with local primary may inherit shared credentials.
		if e.Driver != nil && (e.Kind() != "local" || cloudReaders > 1) && (key == "ENDPOINT" || key == "ACCESS_KEY" || key == "SECRET_KEY") {
			return ""
		}
		return env(key)
	}
	if kind == "local" {
		root := get("ROOT")
		if root == "" {
			root = e.Root
		}
		return local{root}
	}
	raw := get("ENDPOINT")
	u, err := url.Parse(raw)
	if err != nil || raw != "" && (u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Scheme != "https" && (kind != "s3" || u.Scheme != "http")) {
		return nil
	}
	id, secret := get("ACCESS_KEY"), get("SECRET_KEY")
	switch kind {
	case "s3":
		style := get("PATH_STYLE")
		if get("BUCKET") == "" || get("REGION") == "" || id == "" || secret == "" || style != "" && style != "true" && style != "false" {
			return nil
		}
		return newS3(get)
	case "cos":
		if raw == "" || id == "" || secret == "" {
			return nil
		}
		return newCOS(u, id, secret)
	case "bhpan":
		if raw == "" || get("TOKEN") == "" || get("ROOT_ID") == "" {
			return nil
		}
		origins := strings.Fields(get("DATA_ORIGINS"))
		for i, origin := range origins {
			v, err := url.Parse(origin)
			if err != nil || v.Scheme != "https" || v.Hostname() == "" || v.User != nil || v.RawQuery != "" || v.Fragment != "" || v.Path != "" && v.Path != "/" {
				return nil
			}
			origins[i] = strings.TrimSuffix(origin, "/")
		}
		return &bhpan{cloud: strings.TrimRight(raw, "/"), root: get("ROOT_ID"), token: get("TOKEN"), origins: origins, http: client()}
	default:
		return nil
	}
}

// WithReadDrivers configures migration sources before the extension is built.
func (e *Extension) WithReadDrivers(drivers ...Driver) *Extension {
	if e.readers == nil {
		e.readers = make(map[string]Driver)
	}
	for _, d := range drivers {
		if d == nil || e.Driver == nil {
			e.err = errors.New("invalid storage read driver")
			break
		}
		if _, ok := e.ForDriver(d.Kind()); ok {
			e.err = fmt.Errorf("duplicate storage driver %q", d.Kind())
			break
		}
		e.readers[d.Kind()] = readOnly{d}
	}
	return e
}

func (e *Extension) ForDriver(kind string) (Driver, bool) {
	if e.Driver != nil && kind == e.Kind() {
		return e.Driver, true
	}
	d, ok := e.readers[kind]
	return d, ok
}

type readOnly struct{ Driver }

func (readOnly) Put(context.Context, string, *os.File) error { return ErrStorage }
func (readOnly) Delete(context.Context, string) error        { return ErrStorage }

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
