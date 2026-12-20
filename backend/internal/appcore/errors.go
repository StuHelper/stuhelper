package appcore

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgconn"
)

func RegisteredErrorCodes() []string {
	return []string{"unauthorized", "forbidden", "not_found", "consent_required", "csrf", "invalid", "conflict", "internal", "guard_challenge", "rate_limited", "payload_too_large", "unsupported_media_type", "range_not_satisfiable"}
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

func (p *Problem) ContentType(string) string { return "application/problem+json" }

func NewError(status int, code, detail string) *Problem {
	if !slices.Contains(RegisteredErrorCodes(), code) {
		panic("unregistered error code: " + code)
	}
	if status >= 500 {
		return ServerError(status, "handler", nil)
	}
	return &Problem{Type: "urn:stuhelper:error:" + code, Title: http.StatusText(status), Status: status, Code: code, Detail: detail}
}

// Keep input values, SQL, connection strings and credentials out of logs.
func ServerError(status int, operation string, cause error) *Problem {
	var state string
	var pg *pgconn.PgError
	if errors.As(cause, &pg) {
		state = pg.Code
	}
	slog.Error("request failed", "operation", operation, "status", status, "cause_type", fmt.Sprintf("%T", cause), "sqlstate", state)
	title := http.StatusText(status)
	return &Problem{Type: "urn:stuhelper:error:internal", Title: title, Detail: title, Status: status, Code: "internal"}
}

func Invalid() *Problem { return NewError(422, "invalid", "Invalid input") }

func Conflict() *Problem { return NewError(409, "conflict", "Revision or request mismatch") }

func canceled() *Problem {
	return &Problem{Type: "urn:stuhelper:error:internal", Title: "Client Closed Request", Status: 499, Code: "internal", Detail: "Request canceled"}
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
			return ServerError(status, "huma", err)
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
