package appcore

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgconn"
)

func RegisteredErrorCodes() []string {
	return []string{
		"unauthorized", "forbidden", "not_found", "consent_required", "csrf", "invalid", "conflict",
		"internal", "guard_challenge", "rate_limited", "payload_too_large", "unsupported_media_type",
		"range_not_satisfiable", "eligibility_required", "entitlement_required", "reading_required",
		"directory_cursor_stale", "schedule_incomplete", "encryption_unavailable", "moderation_recusal_required",
		"wiki_base_changed", "wiki_draft_changed", "wiki_page_changed", "wiki_task_stale",
	}
}

type Problem struct {
	Headers http.Header `json:"-"`
	Type    string      `json:"type"`
	Title   string      `json:"title"`
	Status  int         `json:"status"`
	Code    string      `json:"code"`
	Detail  string      `json:"detail"`
}

func (p *Problem) Error() string { return p.Detail }

func (p *Problem) GetStatus() int { return p.Status }

func (p *Problem) GetHeaders() http.Header {
	if p.Headers == nil {
		p.Headers = make(http.Header)
	}
	return p.Headers
}

func (p *Problem) ContentType(string) string { return "application/problem+json" }

func NewError(status int, code, detail string) *Problem {
	if !slices.Contains(RegisteredErrorCodes(), code) {
		panic("unregistered error code: " + code)
	}
	if status >= 500 {
		return ServerError(context.Background(), status, "handler", nil)
	}
	return &Problem{Headers: make(http.Header), Type: "urn:stuhelper:error:" + code, Title: http.StatusText(status), Status: status, Code: code, Detail: detail}
}

type SafeDiagnostic interface{ LogAttrs() []slog.Attr }

// Never format the error, SQL text, request values, or connection strings.
func diagnosticAttrs(cause error) []slog.Attr {
	attrs := []slog.Attr{slog.String("cause_type", fmt.Sprintf("%T", cause))}
	var pg *pgconn.PgError
	if errors.As(cause, &pg) {
		attrs = append(attrs, slog.String("sqlstate", pg.Code), slog.String("pg_table", pg.TableName), slog.String("pg_constraint", pg.ConstraintName))
	}
	var safe SafeDiagnostic
	if errors.As(cause, &safe) {
		attrs = append(attrs, safe.LogAttrs()...)
	}
	return attrs
}
func errorObservation(ctx context.Context, operation string, status int, cause error) ErrorObservation {
	info := requestInfo(ctx)
	obs := ErrorObservation{
		RequestID: info.id,
		Operation: operation,
		Method:    normalizeMethod(info.method),
		Status:    status,
		CauseType: "unknown",
	}
	if cause != nil {
		obs.CauseType = fmt.Sprintf("%T", cause)
		var pg *pgconn.PgError
		if errors.As(cause, &pg) {
			obs.SQLState = pg.Code
			obs.Table = pg.TableName
			obs.Constraint = pg.ConstraintName
		}
	}
	return obs
}

func LogFailure(ctx context.Context, operation string, status int, cause error) {
	attrs := append(diagnosticAttrs(cause), slog.String("request_id", requestInfo(ctx).id), slog.String("operation", operation), slog.Int("status", status))
	slog.LogAttrs(ctx, slog.LevelError, "request failed", attrs...)
	if status >= 500 {
		if tracker := requestTracker(ctx); tracker != nil {
			tracker.recordOutcome(status)
			tracker.recordError(errorObservation(ctx, operation, status, cause))
		}
	}
}
func ServerError(ctx context.Context, status int, operation string, cause error) *Problem {
	LogFailure(ctx, operation, status, cause)
	return serverProblem(status)
}
func serverProblem(status int) *Problem {
	title := http.StatusText(status)
	return &Problem{Headers: make(http.Header), Type: "urn:stuhelper:error:internal", Title: title, Detail: title, Status: status, Code: "internal"}
}

func EncryptionUnavailable(ctx context.Context, operation string, cause error) *Problem {
	LogFailure(ctx, operation, http.StatusServiceUnavailable, cause)
	return &Problem{
		Headers: make(http.Header),
		Type:    "urn:stuhelper:error:encryption_unavailable",
		Title:   http.StatusText(http.StatusServiceUnavailable),
		Status:  http.StatusServiceUnavailable,
		Code:    "encryption_unavailable",
		Detail:  "Storage encryption unavailable",
	}
}

func Invalid() *Problem { return NewError(422, "invalid", "Invalid input") }

func Conflict() *Problem { return NewError(409, "conflict", "Revision or request mismatch") }

func canceled() *Problem {
	return &Problem{Headers: make(http.Header), Type: "urn:stuhelper:error:internal", Title: "Client Closed Request", Status: 499, Code: "internal", Detail: "Request canceled"}
}

// Use the same problem schema for Huma validation and domain failures.
// Do not include underlying database errors or rejected input in responses.
func init() {
	huma.NewError = func(status int, message string, causes ...error) huma.StatusError {
		code := "invalid"
		switch {
		case status >= 500:
			var err error
			if len(causes) > 0 {
				err = causes[0]
			}
			return ServerError(context.Background(), status, "huma", err)
		case status == 401:
			code = "unauthorized"
		case status == 403:
			code = "forbidden"
		case status == 404:
			code = "not_found"
		case status == 413:
			code = "payload_too_large"
		case status == 415:
			code = "unsupported_media_type"
		case status == 416:
			code = "range_not_satisfiable"
		case status == 409:
			code = "conflict"
		}
		return NewError(status, code, message)
	}
}
