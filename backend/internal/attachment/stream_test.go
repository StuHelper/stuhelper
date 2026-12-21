package attachment

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"syscall"
	"testing"

	app "github.com/StuHelper/stuhelper/backend/internal/appcore"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
)

func TestStreamAbortDiagnostics(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	defer slog.SetDefault(previous)
	app.ConfigureLogging(&logs)
	for _, tc := range []struct {
		name     string
		canceled bool
		err      error
		logged   bool
	}{
		{"canceled", true, context.Canceled, false},
		{"broken pipe", true, syscall.EPIPE, false},
		{"reset", true, syscall.ECONNRESET, false},
		{"upstream reset", false, syscall.ECONNRESET, true},
		{"storage failure during cancellation", true, io.ErrUnexpectedEOF, true},
		{"storage failure", false, io.ErrUnexpectedEOF, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logs.Reset()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			req := httptest.NewRequestWithContext(ctx, "GET", "/", nil)
			c := humachi.NewContext(&huma.Operation{OperationID: "download"}, req, httptest.NewRecorder())
			defer func() {
				if v := recover(); v != http.ErrAbortHandler {
					t.Fatalf("abort: %v", v)
				}
				if !tc.logged {
					if logs.Len() != 0 {
						t.Fatal(logs.String())
					}
					return
				}
				var event map[string]any
				if json.Unmarshal(logs.Bytes(), &event) != nil || event["operation"] != "download" || event["status"] != float64(500) || event["level"] != "ERROR" || strings.Contains(logs.String(), "PRIVATE") {
					t.Fatal(logs.String())
				}
			}()
			Stream("file", "text/plain", false, 0, 1, 1, false, func(io.Writer) error {
				if tc.canceled {
					cancel()
				}
				return fmt.Errorf("PRIVATE: %w", tc.err)
			}).Body(c)
		})
	}
}
