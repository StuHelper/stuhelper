package storage

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"

	bhpanadapter "github.com/StuHelper/stuhelper/backend/pkg/storageadapter/bhpan"
)

// The operator supplies a dedicated AnyShare library and bearer token.
// All AnyShare/BHpan protocol operations delegate to pkg/storageadapter/bhpan.
type bhpan struct {
	shards sync.Map
	root   string
	client *bhpanadapter.Client
}

type bhpanConfig struct {
	cloud                string
	root                 string
	token                string
	origins              []string
	transport            http.RoundTripper
	allowLoopbackForTest bool
}

func newBHpan(cfg bhpanConfig) (*bhpan, error) {
	c, err := bhpanadapter.NewBearerClient(bhpanadapter.Config{
		CloudURL:             strings.TrimRight(cfg.cloud, "/"),
		BearerToken:          cfg.token,
		DataOrigins:          cfg.origins,
		Transport:            cfg.transport,
		AllowLoopbackForTest: cfg.allowLoopbackForTest,
	})
	if err != nil {
		return nil, err
	}
	return &bhpan{root: cfg.root, client: c}, nil
}

func (*bhpan) Kind() string { return "bhpan" }

func mapBHpanError(op string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, bhpanadapter.ErrNotFound) {
		return ErrNotFound
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return diagnose("bhpan", op, "transport", 0, err)
	}
	var be *bhpanadapter.Error
	status := 0
	reason := "upstream_error"
	if errors.As(err, &be) {
		status = be.Status
		if be.Operation != "" {
			op = be.Operation
		}
		switch {
		case errors.Is(be.Kind, bhpanadapter.ErrDestination):
			if status >= 300 && status < 400 {
				reason = "upstream_error"
			} else {
				reason = "invalid_grant"
			}
		case errors.Is(be.Kind, bhpanadapter.ErrProtocol):
			if (op == "data" || op == "open_range") && status == http.StatusOK {
				reason = "range_mismatch"
			} else {
				reason = "malformed_response"
			}
		case errors.Is(be.Kind, bhpanadapter.ErrPermission), errors.Is(be.Kind, bhpanadapter.ErrSession):
			reason = "auth_failed"
		case errors.Is(be.Kind, bhpanadapter.ErrUnavailable):
			reason = "transport"
		}
	}
	return diagnose("bhpan", op, reason, status, err)
}

func (b *bhpan) HealthCheck(ctx context.Context) error {
	_, err := b.client.Lookup(ctx, b.root, "", true)
	return mapBHpanError("healthcheck", err)
}

func (b *bhpan) shard(ctx context.Context, k string, create bool) (string, error) {
	if !valid(k) {
		return "", ErrKey
	}
	name := k[6:8]
	if id, ok := b.shards.Load(name); ok {
		return id.(string), nil
	}
	v, err := b.client.Lookup(ctx, b.root, name, true)
	if errors.Is(err, bhpanadapter.ErrNotFound) && create {
		var createdID string
		createdID, err = b.client.CreateDirectory(ctx, b.root, name)
		if err == nil && createdID != "" {
			v.ID = createdID
		} else {
			other, lookupErr := b.client.Lookup(ctx, b.root, name, true)
			if lookupErr != nil {
				if err != nil {
					return "", mapBHpanError("dir/create", err)
				}
				return "", mapBHpanError("dir/list", lookupErr)
			}
			v, err = other, nil
		}
	}
	if err != nil {
		return "", mapBHpanError("dir/list", err)
	}
	b.shards.Store(name, v.ID)
	return v.ID, nil
}

func (b *bhpan) find(ctx context.Context, k string) (bhpanadapter.Entry, error) {
	id, err := b.shard(ctx, k, false)
	if err != nil {
		return bhpanadapter.Entry{}, err
	}
	v, err := b.client.Lookup(ctx, id, k[9:], false)
	var upstream *bhpanadapter.Error
	if errors.As(err, &upstream) && upstream.Status == http.StatusNotFound {
		// A missing directory differs from a successful listing that has
		// no matching file. Refresh the former just once.
		b.shards.CompareAndDelete(k[6:8], id)
		id, err = b.shard(ctx, k, false)
		if err != nil {
			return bhpanadapter.Entry{}, err
		}
		v, err = b.client.Lookup(ctx, id, k[9:], false)
	}
	if err != nil && (!errors.Is(err, bhpanadapter.ErrNotFound) || errors.As(err, &upstream)) {
		b.shards.CompareAndDelete(k[6:8], id)
	}
	return v, mapBHpanError("dir/list", err)
}

func (b *bhpan) Stat(ctx context.Context, k string) (size int64, err error) {
	defer wrap(ctx, b.Kind(), "stat", &err)
	v, err := b.find(ctx, k)
	return v.Size, err
}

func (b *bhpan) Open(ctx context.Context, k string) (reader io.ReadCloser, err error) {
	defer wrap(ctx, b.Kind(), "open", &err)
	f, err := b.find(ctx, k)
	if err != nil {
		return nil, err
	}
	rc, err := b.client.Open(ctx, f.ID)
	return rc, mapBHpanError("open", err)
}

func (b *bhpan) OpenRange(ctx context.Context, k string, start, n int64) (reader io.ReadCloser, err error) {
	defer wrap(ctx, b.Kind(), "openrange", &err)
	if start < 0 || n < 1 {
		return nil, ErrKey
	}
	f, err := b.find(ctx, k)
	if err != nil {
		return nil, err
	}
	rc, err := b.client.OpenRange(ctx, f.ID, start, n)
	return rc, mapBHpanError("open_range", err)
}

func (b *bhpan) Put(ctx context.Context, k string, src *os.File) (err error) {
	defer wrap(ctx, b.Kind(), "put", &err)
	id, err := b.shard(ctx, k, true)
	if err != nil {
		return err
	}
	stat, err := src.Stat()
	if err != nil {
		return err
	}
	_, err = b.client.Put(ctx, id, k[9:], io.NewSectionReader(src, 0, stat.Size()), stat.Size())
	if err != nil {
		b.shards.CompareAndDelete(k[6:8], id)
		return mapBHpanError("put", err)
	}
	return nil
}

func (b *bhpan) recycled(ctx context.Context, name string) (string, error) {
	for start := 0; start < 100000; start += 100 {
		d, err := b.client.RecycleBin(ctx, b.root, start, 100)
		if err != nil {
			return "", mapBHpanError("recycle/list", err)
		}
		for _, f := range d.Files {
			if f.Name == name && f.ID != "" {
				return f.ID, nil
			}
		}
		if len(d.Files)+len(d.Directories) < 100 {
			return "", nil
		}
	}
	return "", ErrStorage
}

func (b *bhpan) Delete(ctx context.Context, k string) (err error) {
	defer wrap(ctx, b.Kind(), "delete", &err)
	v, err := b.find(ctx, k)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	if err == nil {
		if err = b.client.Delete(ctx, v.ID); err != nil {
			return mapBHpanError("file/delete", err)
		}
	}
	id, err := b.recycled(ctx, k[9:])
	if err != nil {
		return err
	}
	if id == "" {
		if v.ID == "" {
			return ErrNotFound
		}
		return diagnose("bhpan", "response", "malformed_response", 0, ErrStorage)
	}
	if err = b.client.Purge(ctx, id); err != nil {
		return mapBHpanError("recycle/delete", err)
	}
	if left, err := b.recycled(ctx, k[9:]); err != nil {
		return err
	} else if left != "" {
		return diagnose("bhpan", "response", "malformed_response", 0, ErrStorage)
	}
	if _, err = b.find(ctx, k); !errors.Is(err, ErrNotFound) {
		if err != nil {
			return err
		}
		return diagnose("bhpan", "response", "malformed_response", 0, ErrStorage)
	}
	return nil
}
