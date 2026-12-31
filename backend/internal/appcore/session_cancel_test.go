package appcore

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/jackc/pgx/v5"
)

// Session lookup succeeds. Interrupt either the grants query or the following
// consent policy read, including the error wrapping used by database drivers.
type interruptedSessionDB struct {
	sqlc.DBTX
	allowGrants bool
}

type sessionRow struct{}

func (sessionRow) Scan(dest ...any) error {
	if _, consent := dest[0].(*bool); consent {
		return fmt.Errorf("interrupted: %w", context.Canceled)
	}
	*dest[0].(*string) = "member"
	return nil
}

func (*interruptedSessionDB) QueryRow(context.Context, string, ...any) pgx.Row { return sessionRow{} }

type emptyGrants struct{ pgx.Rows }

func (emptyGrants) Next() bool { return false }
func (emptyGrants) Close()     {}
func (emptyGrants) Err() error { return nil }

func (db *interruptedSessionDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	if db.allowGrants {
		db.allowGrants = false
		return emptyGrants{}, nil
	}
	return nil, fmt.Errorf("interrupted: %w", context.Canceled)
}

func TestSessionCanceled(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	defer slog.SetDefault(previous)
	ConfigureLogging(&logs)
	for _, operation := range []string{"permissions", "consent"} {
		for _, canceled := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/canceled=%t", operation, canceled), func(t *testing.T) {
				logs.Reset()
				a := NewAPI(Config{})
				a.store = NewStore(nil, nil)
				a.store.queries = sqlc.New(&interruptedSessionDB{allowGrants: operation == "consent"})
				a.auth.Q = a.store.queries
				a.authRoutes()
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if canceled {
					cancel()
				}
				req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/auth/session", nil)
				req.AddCookie(&http.Cookie{Name: "stuhelper_session", Value: "test"})
				w := httptest.NewRecorder()
				a.ServeHTTP(w, req)
				if canceled {
					if w.Code != 499 || logs.Len() != 0 {
						t.Fatalf("want silent 499, got %d: %s", w.Code, logs.String())
					}
				} else if w.Code != 503 || !bytes.Contains(logs.Bytes(), []byte(`"operation":"`+operation+`"`)) {
					t.Fatalf("want logged 503, got %d: %s", w.Code, logs.String())
				}
			})
		}
	}
}
