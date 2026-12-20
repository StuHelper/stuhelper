package storage

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
)

type local struct{ root string }

func (local) Kind() string                        { return "local" }
func (l local) HealthCheck(context.Context) error { _, err := os.Stat(l.root); return err }
func (l local) Put(ctx context.Context, k string, src *os.File) error {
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
func (l local) Open(_ context.Context, k string) (io.ReadCloser, error) { return l.file(k) }
func (l local) Stat(_ context.Context, k string) (int64, error) {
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
func (l local) OpenRange(_ context.Context, k string, start, n int64) (io.ReadCloser, error) {
	f, err := l.file(k)
	if err != nil {
		return nil, err
	}
	s, err := f.Stat()
	if err != nil || start < 0 || n <= 0 || start > s.Size()-n {
		_ = f.Close()
		return nil, ErrKey
	}
	return struct {
		*io.SectionReader
		io.Closer
	}{io.NewSectionReader(f, start, n), f}, nil
}
func (l local) Delete(_ context.Context, k string) error {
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
