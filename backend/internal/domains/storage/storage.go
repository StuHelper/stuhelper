// Package storage owns immutable physical objects, SHCE v1 chunked encryption,
// and managed multi-replica lifecycle operations.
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
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/StuHelper/stuhelper/backend/internal/objectstore"
	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5"
	"go.uber.org/fx"
)

var (
	ErrNotFound              = objectstore.ErrNotFound
	ErrKey                   = errors.New("invalid object key")
	ErrStorage               = objectstore.ErrStorage
	ErrIntegrity             = objectstore.ErrIntegrity
	ErrEncryptionUnavailable = objectstore.ErrEncryptionUnavailable
)

type Driver = objectstore.Driver

var pattern = regexp.MustCompile(`^blobs/[0-9a-f]{2}/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func valid(key string) bool { return pattern.MatchString(key) }

var validUploadPurposes = map[string]bool{
	"resource_file":          true,
	"community_image":        true,
	"profile_avatar":         true,
	"feedback_attachment":    true,
	"teacher_homepage_image": true,
	"wiki_image":             true,
}

type Extension struct {
	Driver
	Root               string
	readers            map[string]Driver
	err                error
	keyring            *objectstore.Keyring
	restrictedPurposes map[string]bool
	managedReplicas    int
	api                *app.API
}

var (
	_ objectstore.Store        = (*Extension)(nil)
	_ app.WorkerRegistrar      = (*Extension)(nil)
	_ app.PeriodicJobRegistrar = (*Extension)(nil)
)

func env(k string) string { return os.Getenv("STUHELPER_STORAGE_" + k) }
func New() *Extension     { return NewAt("") }

func NewAt(root string) *Extension {
	var e *Extension
	if root != "" {
		e = &Extension{Root: root, Driver: local{root}}
	} else {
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
		e = &Extension{Root: root}
		e.Driver = e.configured(kind, cloudReaders)
		if e.Driver == nil {
			e.err = errors.New("invalid primary storage configuration")
			return e
		}
		for _, read := range reads {
			e.WithReadDrivers(e.configured(read, cloudReaders))
		}
	}
	e.loadCryptoAndReplicaConfig()
	return e
}

func (e *Extension) loadCryptoAndReplicaConfig() {
	if e.err != nil {
		return
	}
	kr, err := objectstore.NewKeyring(env("CONTENT_KEY"), env("CONTENT_KEYS_PREV"))
	if err != nil {
		e.err = err
		return
	}
	e.keyring = kr

	purposes := map[string]bool{}
	rawPurposes := strings.TrimSpace(env("RESTRICTED_PURPOSES"))
	if rawPurposes == "" {
		if kr.Enabled() {
			purposes["resource_file"] = true
		}
	} else {
		for _, part := range strings.Split(rawPurposes, ",") {
			p := strings.TrimSpace(part)
			if !validUploadPurposes[p] {
				e.err = fmt.Errorf("invalid STUHELPER_STORAGE_RESTRICTED_PURPOSES entry %q", p)
				return
			}
			purposes[p] = true
		}
	}
	e.restrictedPurposes = purposes

	e.managedReplicas = 1
	if rawRep := strings.TrimSpace(env("MANAGED_REPLICAS")); rawRep != "" {
		n, err := strconv.Atoi(rawRep)
		if err != nil || n < 0 || n > 3 {
			e.err = errors.New("STUHELPER_STORAGE_MANAGED_REPLICAS must be an integer between 0 and 3")
			return
		}
		e.managedReplicas = n
	}
}

func (e *Extension) configured(kind string, cloudReaders int) Driver {
	get := func(key string) string {
		if v, ok := os.LookupEnv("STUHELPER_STORAGE_" + strings.ToUpper(kind) + "_" + key); ok {
			return v
		}
		// Only a sole cloud reader with local primary may inherit shared credentials.
		if e.Driver != nil && (e.Kind() != "local" || cloudReaders > 1) && (key == "ENDPOINT" || key == "ACCESS_KEY" || key == "SECRET_KEY" || key == "TOKEN") {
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
		b, err := newBHpan(bhpanConfig{
			cloud:   strings.TrimRight(raw, "/"),
			root:    get("ROOT_ID"),
			token:   get("TOKEN"),
			origins: origins,
		})
		if err != nil {
			return nil
		}
		return b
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

func (r readOnly) SignedDownload(ctx context.Context, key, name string) (string, error) {
	if signer, ok := r.Driver.(interface {
		SignedDownload(context.Context, string, string) (string, error)
	}); ok {
		return signer.SignedDownload(ctx, key, name)
	}
	return "", nil
}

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
	UnderReplicatedBlobs    int64  `json:"under_replicated_blobs"`
	Driver                  string `json:"driver"`
	Healthy                 bool   `json:"healthy"`
	Blobs                   int64  `json:"blobs"`
	Bytes                   int64  `json:"bytes"`
	EncryptionEnabled       bool   `json:"encryption_enabled"`
	ActiveKeyID             string `json:"active_key_id,omitempty"`
	RestrictedBlobs         int64  `json:"restricted_blobs"`
	PendingRewrapBlobs      int64  `json:"pending_rewrap_blobs"`
	ManagedReplicasHealthy  int64  `json:"managed_replicas_healthy"`
	ManagedReplicasCorrupt  int64  `json:"managed_replicas_corrupt"`
	ManagedReplicasDraining int64  `json:"managed_replicas_draining"`
}

type rewrapKeysInput struct {
	Key  string `header:"Idempotency-Key" required:"true" minLength:"1" maxLength:"128"`
	Body struct {
		app.ReasonInput
		After *string `json:"after,omitempty" format:"uuid"`
		Limit int32   `json:"limit,omitempty" minimum:"1" maximum:"100"`
	}
}

type rewrapKeysResult struct {
	ActiveKeyID string `json:"active_key_id"`
	Rewrapped   int64  `json:"rewrapped"`
	Remaining   int64  `json:"remaining"`
	NextAfter   string `json:"next_after,omitempty"`
	Done        bool   `json:"done"`
}

func (e *Extension) Register(a *app.API) {
	registerIntake(a)
	e.api = a
	a.RegisterStorageNodeDrainer(e.triggerNodeDrain)

	app.Register(a, huma.Operation{Method: "GET", Path: "/api/v1/admin/storage/status", OperationID: "storageStatus"}, app.AdminPolicy("storage.read", app.ScopeGlobal), func(ctx context.Context, _ *struct{}) (*struct{ Body storageStatus }, error) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		out := &struct{ Body storageStatus }{}
		s := &out.Body
		if e.err != nil {
			return nil, e.err
		}
		s.Driver = e.Kind()
		row, err := a.Queries().StorageUsage(ctx, s.Driver)
		if err != nil {
			return nil, err
		}
		summary, err := a.Queries().ReadStoragePoolSummary(ctx)
		if err != nil {
			return nil, err
		}
		s.Blobs, s.Bytes = row.Blobs, row.Bytes
		s.Healthy = e.HealthCheck(ctx) == nil
		s.EncryptionEnabled = e.EncryptionEnabled()
		s.ActiveKeyID = e.ActiveKeyID()
		s.RestrictedBlobs = summary.TotalRestrictedBlobs
		target, err := e.managedTarget(ctx)
		if err != nil {
			return nil, err
		}
		deficit, err := a.Queries().UnderReplicatedBlobs(ctx, sqlc.UnderReplicatedBlobsParams{ManagedTarget: target})
		if err != nil {
			return nil, err
		}
		s.UnderReplicatedBlobs = deficit.UnderReplicatedBlobs
		s.ManagedReplicasHealthy = summary.HealthyManagedReplicas
		s.ManagedReplicasCorrupt = summary.CorruptManagedReplicas
		s.ManagedReplicasDraining = summary.DrainingManagedReplicas
		if s.EncryptionEnabled {
			pending, err := a.Queries().CountPendingRewrapEnvelopes(ctx, s.ActiveKeyID)
			if err != nil {
				return nil, err
			}
			s.PendingRewrapBlobs = pending
		}
		return out, nil
	})

	rewrapPolicy := app.AdminPolicy("storage.manage", app.ScopeGlobal)
	rewrapPolicy.Guard = app.Protected
	app.Register(a, huma.Operation{Method: "POST", Path: "/api/v1/admin/storage/rewrap-keys", OperationID: "rewrapStorageKeys"}, rewrapPolicy, func(ctx context.Context, in *rewrapKeysInput) (*struct{ Body rewrapKeysResult }, error) {
		res, err := e.rewrapKeys(ctx, a, in)
		return &struct{ Body rewrapKeysResult }{Body: res}, app.ResourceError(err)
	})
}

func (e *Extension) rewrapKeys(ctx context.Context, a *app.API, in *rewrapKeysInput) (rewrapKeysResult, error) {
	if !e.EncryptionEnabled() {
		return rewrapKeysResult{}, objectstore.ErrEncryptionUnavailable
	}
	reason := strings.TrimSpace(in.Body.Reason)
	if reason == "" && !app.Current(ctx).IsSuperAdmin {
		return rewrapKeysResult{}, app.Invalid()
	}
	limit := in.Body.Limit
	if limit <= 0 {
		limit = 100
	}
	after := ""
	if in.Body.After != nil {
		after = strings.TrimSpace(*in.Body.After)
	}
	activeKeyID := e.ActiveKeyID()
	uid := app.Current(ctx).ID
	opts := app.ReplayOptions{
		Pool:  a.Pool(),
		Scope: "storage.rewrap:" + uid,
		Key:   in.Key,
		Request: map[string]any{
			"after":  after,
			"limit":  limit,
			"reason": reason,
		},
		Authorize: func(tx pgx.Tx) error {
			_, err := app.AuthorizeInTx(ctx, tx, "storage.manage", app.GlobalScope, reason)
			return err
		},
	}
	return app.RunAuthorized(ctx, opts, func(tx pgx.Tx) (rewrapKeysResult, error) {
		q := sqlc.New(tx)
		rows, err := q.LockEnvelopesForRewrap(ctx, sqlc.LockEnvelopesForRewrapParams{
			ActiveKeyID: activeKeyID,
			AfterBlobID: after,
			BatchLimit:  limit,
		})
		if err == nil && len(rows) == 0 && after != "" {
			// Earlier IDs may have committed since the previous page.
			rows, err = q.LockEnvelopesForRewrap(ctx, sqlc.LockEnvelopesForRewrapParams{ActiveKeyID: activeKeyID, BatchLimit: limit})
		}
		if err != nil {
			return rewrapKeysResult{}, err
		}
		if _, err := app.AuthorizeInTx(ctx, tx, "storage.manage", app.GlobalScope, reason); err != nil {
			return rewrapKeysResult{}, err
		}
		var rewrapped int64
		var lastBlobID string
		for _, row := range rows {
			if len(row.NoncePrefix) != 8 {
				return rewrapKeysResult{}, objectstore.ErrIntegrity
			}
			var np [8]byte
			copy(np[:], row.NoncePrefix)
			hdr, err := objectstore.BuildSHCEHeader(row.BlobID, row.SizeBytes, np)
			if err != nil {
				return rewrapKeysResult{}, objectstore.ErrIntegrity
			}
			if objectstore.SHCEHeaderSHA256(hdr) != row.HeaderSha256 {
				return rewrapKeysResult{}, objectstore.ErrIntegrity
			}
			ctxHash, err := objectstore.SHCEContextHash(hdr, row.Sha256)
			if err != nil {
				return rewrapKeysResult{}, objectstore.ErrIntegrity
			}
			newKeyID, newWrapped, err := e.keyring.RewrapDEK(row.KeyID, row.WrappedDek, ctxHash)
			if err != nil {
				return rewrapKeysResult{}, err
			}
			if err := q.UpdateStorageEnvelopeKey(ctx, sqlc.UpdateStorageEnvelopeKeyParams{
				KeyID:      newKeyID,
				WrappedDek: newWrapped[:],
				BlobID:     row.BlobID,
			}); err != nil {
				return rewrapKeysResult{}, err
			}
			rewrapped++
			lastBlobID = row.BlobID
		}
		remaining, err := q.CountPendingRewrapEnvelopes(ctx, activeKeyID)
		if err != nil {
			return rewrapKeysResult{}, err
		}
		if remaining > 0 && rewrapped == 0 {
			return rewrapKeysResult{}, app.Conflict()
		}
		res := rewrapKeysResult{
			ActiveKeyID: activeKeyID,
			Rewrapped:   rewrapped,
			Remaining:   remaining,
			Done:        remaining == 0,
		}
		if remaining > 0 && lastBlobID != "" {
			res.NextAfter = lastBlobID
		}
		if err := app.InsertAudit(ctx, tx, uid, app.AuditEvent{
			Action: "storage.keys.rewrap",
			Kind:   "storage",
			Target: activeKeyID,
			Reason: reason,
			Scope:  app.GlobalScope,
			After: map[string]any{
				"active_key_id": activeKeyID,
				"rewrapped":     rewrapped,
				"remaining":     remaining,
			},
		}); err != nil {
			return rewrapKeysResult{}, err
		}
		return res, nil
	})
}
