// Package objectstore defines the object operations and SHCE v1 chunked
// encryption primitives used by content domains.
package objectstore

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/jackc/pgx/v5"
)

var (
	ErrNotFound              = errors.New("object not found")
	ErrStorage               = errors.New("storage unavailable")
	ErrIntegrity             = errors.New("object integrity check failed")
	ErrEncryptionUnavailable = errors.New("storage encryption unavailable")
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

	EncryptionEnabled() bool
	ActiveKeyID() string
	ProtectionClassFor(purpose string) string
	EncryptBlobToFile(src *os.File, dst *os.File, blobID string, plaintextSize int64, plaintextSHA256 string) (Envelope, error)
	StatBlob(ctx context.Context, db sqlc.DBTX, blobID string) (int64, error)
	OpenBlob(ctx context.Context, db sqlc.DBTX, blobID string) (io.ReadCloser, error)
	OpenBlobRange(ctx context.Context, db sqlc.DBTX, blobID string, start, length int64) (io.ReadCloser, error)
	EnqueueReplicateBlobTx(ctx context.Context, tx pgx.Tx, blobID string) error
	DeleteBlob(ctx context.Context, db sqlc.DBTX, blobID, primaryDriver, primaryKey string) error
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
