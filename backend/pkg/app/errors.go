package app

import (
	"net/http"
	"slices"

	"github.com/danielgtaylor/huma/v2"
)

func RegisteredErrorCodes() []string {
	return []string{"unauthorized", "forbidden", "csrf", "invalid", "conflict", "internal"}
}

type Problem struct {
	Type   string `json:"type"`
	Title  string `json:"title"`
	Status int    `json:"status"`
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

func (p *Problem) Error() string { return p.Detail }

func (p *Problem) GetStatus() int { return p.Status }

func (p *Problem) ContentType(string) string { return "application/problem+json" }

func NewError(status int, code, detail string) *Problem {
	if !slices.Contains(RegisteredErrorCodes(), code) {
		panic("unregistered error code: " + code)
	}
	return &Problem{"urn:stuhelper:error:" + code, http.StatusText(status), status, code, detail}
}

func invalid() *Problem { return NewError(422, "invalid", "Invalid input") }

func conflict() *Problem { return NewError(409, "conflict", "Revision or request mismatch") }

// Use the same problem schema for Huma validation and domain failures.
// Do not include underlying database errors or rejected input in responses.
func init() {
	huma.NewError = func(status int, message string, _ ...error) huma.StatusError {
		code := "invalid"
		switch {
		case status >= 500:
			code = "internal"
			message = http.StatusText(status)
		case status == 401:
			code = "unauthorized"
		case status == 403:
			code = "forbidden"
		case status == 409:
			code = "conflict"
		}
		return NewError(status, code, message)
	}
}
