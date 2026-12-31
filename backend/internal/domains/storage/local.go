package storage

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type local struct{ root string }

func (local) Kind() string { return "local" }
func (l local) HealthCheck(ctx context.Context) (err error) {
	defer wrap(ctx, l.Kind(), "healthcheck", &err)
	_, err = os.Stat(l.root)
	return err
}
func (l local) Put(ctx context.Context, k string, src *os.File) (err error) {
	defer wrap(ctx, l.Kind(), "put", &err)

	if err = ctx.Err(); err != nil {
		return err
	}
	if !valid(k) {
		return ErrKey
	}
	if err := os.MkdirAll(l.root, 0700); err != nil {
		return err
	}
	root, err := os.OpenRoot(l.root)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	dir := filepath.Dir(k)
	if err = root.MkdirAll(dir, 0700); err != nil {
		return err
	}
	tmp := k + ".tmp"
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer func() { _ = root.Remove(tmp) }()
	if _, err = src.Seek(0, 0); err == nil {
		_, err = io.Copy(f, src)
	}
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err = root.Rename(tmp, k); err != nil {
		return err
	}
	d, err := root.Open(dir)
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()
	return d.Sync()
}
func missing(err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return ErrNotFound
	}
	return err
}
func (l local) file(k string) (*os.File, error) {
	if !valid(k) {
		return nil, ErrKey
	}
	f, err := os.OpenInRoot(l.root, k)
	return f, missing(err)
}
func (l local) Open(ctx context.Context, k string) (reader io.ReadCloser, err error) {
	defer wrap(ctx, l.Kind(), "open", &err)
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	return l.file(k)
}
func (l local) Stat(ctx context.Context, k string) (size int64, err error) {
	defer wrap(ctx, l.Kind(), "stat", &err)
	if err = ctx.Err(); err != nil {
		return 0, err
	}
	f, err := l.file(k)
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	s, err := f.Stat()
	if err != nil {
		return 0, err
	}
	return s.Size(), nil
}
func (l local) OpenRange(ctx context.Context, k string, start, n int64) (reader io.ReadCloser, err error) {
	defer wrap(ctx, l.Kind(), "openrange", &err)

	if err = ctx.Err(); err != nil {
		return nil, err
	}
	f, err := l.file(k)
	if err != nil {
		return nil, err
	}
	s, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if start < 0 || n <= 0 || start > s.Size()-n {
		_ = f.Close()
		return nil, ErrKey
	}
	return struct {
		*io.SectionReader
		io.Closer
	}{io.NewSectionReader(f, start, n), f}, nil
}
func (l local) Delete(ctx context.Context, k string) (err error) {
	defer wrap(ctx, l.Kind(), "delete", &err)

	if err = ctx.Err(); err != nil {
		return err
	}
	if !valid(k) {
		return ErrKey
	}
	r, err := os.OpenRoot(l.root)
	if err != nil {
		return missing(err)
	}
	defer func() { _ = r.Close() }()
	return missing(r.Remove(k))
}

// Only reap driver-owned temporaries. Root confines traversal and deletion even
// if a shard is replaced by a symlink during the scan.
func (e *Extension) CleanTemps(ctx context.Context) error {
	return errors.Join(e.cleanStaging(ctx), e.cleanLocal(ctx))
}
func (e *Extension) cleanLocal(ctx context.Context) error {
	if e.Kind() != "local" {
		return nil
	}
	root, err := os.OpenRoot(e.Root)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	cutoff := time.Now().Add(-2 * time.Hour)
	return fs.WalkDir(root.FS(), "blobs", func(path string, d fs.DirEntry, err error) error {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		key, ok := strings.CutSuffix(path, ".tmp")
		if !ok || !valid(key) || !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err == nil && info.ModTime().Before(cutoff) {
			err = root.Remove(path)
		}
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	})
}
