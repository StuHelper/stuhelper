// Package objectstore defines the object operations used by content domains.
package objectstore

import (
	"context"
	"errors"
	"io"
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
	Staging() string
	CleanTemps(context.Context) error
	Validate() error
}
