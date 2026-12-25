// Package bhpan implements the AnyShare/BHpan cloud-drive protocol for both
// public core storage drivers and external managed storage adapters.
package bhpan

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

var (
	ErrCredentials  = errors.New("bhpan: authentication rejected")
	ErrChallenge    = errors.New("bhpan: interactive authentication required")
	ErrCaptcha      = errors.New("bhpan: captcha challenge required")
	ErrMFA          = errors.New("bhpan: mfa challenge required")
	ErrSession      = errors.New("bhpan: session unavailable or expired")
	ErrGrantExpired = errors.New("bhpan: transfer grant expired")
	ErrInput        = errors.New("bhpan: invalid input")
	ErrProtocol     = errors.New("bhpan: invalid provider response")
	ErrDestination  = errors.New("bhpan: untrusted destination")
	ErrPermission   = errors.New("bhpan: permission denied")
	ErrNotFound     = errors.New("bhpan: item not found")
	ErrConflict     = errors.New("bhpan: item conflict")
	ErrRejected     = errors.New("bhpan: request rejected")
	ErrUnavailable  = errors.New("bhpan: provider unavailable")
)

// Error retains only sanitized diagnostic metadata (operation, HTTP status,
// error kind, numeric provider code, and Retry-After) and never captures
// credentials, tokens, cookies, URLs, or upstream response text.
type Error struct {
	Operation    string
	Status       int
	Kind         error
	ProviderCode int
	RetryAfter   time.Duration
}

func (e *Error) Error() string {
	switch {
	case e.ProviderCode != 0 && e.RetryAfter > 0:
		return fmt.Sprintf("bhpan %s: %v (HTTP %d, code %d, retry_after %s)", e.Operation, e.Kind, e.Status, e.ProviderCode, e.RetryAfter)
	case e.ProviderCode != 0:
		return fmt.Sprintf("bhpan %s: %v (HTTP %d, code %d)", e.Operation, e.Kind, e.Status, e.ProviderCode)
	case e.RetryAfter > 0:
		return fmt.Sprintf("bhpan %s: %v (HTTP %d, retry_after %s)", e.Operation, e.Kind, e.Status, e.RetryAfter)
	default:
		return fmt.Sprintf("bhpan %s: %v (HTTP %d)", e.Operation, e.Kind, e.Status)
	}
}

func (e *Error) Unwrap() error { return e.Kind }

func (e *Error) LogAttrs() []slog.Attr {
	return []slog.Attr{
		slog.String("driver", "bhpan"),
		slog.String("op", e.Operation),
		slog.Int("upstream_status", e.Status),
		slog.Int("provider_code", e.ProviderCode),
	}
}

// ChallengeKind classifies an interactive authentication step without retaining
// provider HTML, account identifiers, or session cookies.
type ChallengeKind string

const (
	ChallengeUnknown ChallengeKind = ""
	ChallengeCaptcha ChallengeKind = "captcha"
	ChallengeMFA     ChallengeKind = "mfa"
)

// ChallengeError wraps an operational *Error whose Kind is ErrChallenge and
// records the specific challenge sentinel (ErrCaptcha or ErrMFA).
type ChallengeError struct {
	Err       *Error
	Challenge ChallengeKind
}

func (e *ChallengeError) Error() string {
	if e.Err == nil {
		if e.Challenge != "" {
			return fmt.Sprintf("%v [%s]", ErrChallenge, e.Challenge)
		}
		return ErrChallenge.Error()
	}
	if e.Challenge != "" {
		return fmt.Sprintf("%s [%s]", e.Err.Error(), e.Challenge)
	}
	return e.Err.Error()
}

func (e *ChallengeError) Unwrap() []error {
	var errs []error
	if e.Err != nil {
		errs = append(errs, e.Err)
	} else {
		errs = append(errs, ErrChallenge)
	}
	switch e.Challenge {
	case ChallengeCaptcha:
		errs = append(errs, ErrCaptcha)
	case ChallengeMFA:
		errs = append(errs, ErrMFA)
	}
	return errs
}

// ChallengeOf extracts the sanitized ChallengeKind when err wraps a
// *ChallengeError, or returns ChallengeUnknown otherwise.
func ChallengeOf(err error) ChallengeKind {
	var ce *ChallengeError
	if errors.As(err, &ce) {
		return ce.Challenge
	}
	return ChallengeUnknown
}

func challengeError(op string, status int, kind ChallengeKind) error {
	return &ChallengeError{
		Err:       &Error{Operation: op, Status: status, Kind: ErrChallenge},
		Challenge: kind,
	}
}

func extractProviderCode(body []byte) int {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return 0
	}
	var envelope map[string]json.RawMessage
	if json.Unmarshal(trimmed, &envelope) != nil {
		return 0
	}
	for _, key := range []string{"code", "error_code"} {
		raw := bytes.TrimSpace(envelope[key])
		if len(raw) == 0 || strings.HasPrefix(string(raw), "+") {
			continue
		}
		v, err := strconv.ParseInt(string(raw), 10, 64)
		if err == nil && v != 0 && v >= math.MinInt && v <= math.MaxInt {
			return int(v)
		}
	}
	return 0
}

func parseRetryAfterAt(headers http.Header, now time.Time) time.Duration {
	if headers == nil {
		return 0
	}
	raw := strings.TrimSpace(headers.Get("Retry-After"))
	if raw == "" {
		return 0
	}
	if !strings.HasPrefix(raw, "+") {
		if secs, err := strconv.ParseInt(raw, 10, 64); err == nil {
			if secs <= 0 {
				return 0
			}
			const maxSeconds = math.MaxInt64 / int64(time.Second)
			if secs > maxSeconds {
				return time.Duration(maxSeconds) * time.Second
			}
			return time.Duration(secs) * time.Second
		}
	}
	if t, err := http.ParseTime(raw); err == nil {
		if d := t.Sub(now); d > 0 {
			return d
		}
	}
	return 0
}
