package storage

import (
	"context"
	"errors"
	"log/slog"
	"net"
)

type failure struct {
	driver, op, reason string
	status             int
	cause              error
}

func (e *failure) Error() string        { return ErrStorage.Error() }
func (e *failure) Unwrap() error        { return e.cause }
func (e *failure) Is(target error) bool { return target == ErrStorage }
func (e *failure) LogAttrs() []slog.Attr {
	return []slog.Attr{
		slog.String("driver", e.driver), slog.String("op", e.op),
		slog.Int("upstream_status", e.status), slog.String("reason", e.reason),
	}
}

func diagnose(driver, op, reason string, status int, err error) error {
	var existing *failure
	if errors.As(err, &existing) || errors.Is(err, ErrKey) || errors.Is(err, ErrNotFound) {
		return err
	}
	var ne net.Error
	switch {
	case errors.Is(err, context.Canceled):
		reason = "canceled"
	case errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout():
		reason = "timeout"
	case status == 401 || status == 403:
		reason = "auth_failed"
	case status == 429:
		reason = "rate_limited"
	}
	return &failure{driver, op, reason, status, err}
}

func wrap(ctx context.Context, driver, op string, err *error) {
	if *err == nil {
		return
	}
	if ctx.Err() != nil && !errors.Is(*err, ctx.Err()) {
		*err = errors.Join(ctx.Err(), *err)
	}
	*err = diagnose(driver, op, "io_failed", 0, *err)
}
