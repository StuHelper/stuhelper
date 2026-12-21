// Package objectstore defines the object operations used by content domains.
package objectstore

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
)

var (
	ErrNotFound = errors.New("object not found")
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

type Store interface {
	Driver
	ForDriver(kind string) (Driver, bool)
	Staging() string
	CleanTemps(context.Context) error
	Validate() error
}

// MissingDriver reports configuration drift without exposing blob keys.
type MissingDriver string

func (MissingDriver) Error() string { return ErrStorage.Error() }
func (MissingDriver) Unwrap() error { return ErrStorage }
func (e MissingDriver) LogAttrs() []slog.Attr {
	kind := string(e)
	switch kind {
	case "local", "s3", "cos", "bhpan":
	default:
		kind = "unknown"
	}
	return []slog.Attr{slog.String("driver", kind), slog.String("reason", "unconfigured")}
}
