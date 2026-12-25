// Package number allocates public codes inside a caller-owned transaction.
package number

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func ShortCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(9_000_000_000))
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(n.Int64()+1_000_000_000, 10), nil
}

func Ticket() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("RV%s%06d", time.Now().UTC().Format("060102"), n.Int64()), nil
}

func FeedbackTicket() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("FB%s%06d", time.Now().UTC().Format("060102"), n.Int64()), nil
}

// A nested pgx transaction is a savepoint. Only the named uniqueness violation
// is retryable. A different constraint failure must reach the outer transaction.
func Insert(ctx context.Context, tx pgx.Tx, constraint string, generate func() (string, error), insert func(pgx.Tx, string) (string, error)) (string, error) {
	var id string
	var err error
	for range 6 {
		code, e := generate()
		if e != nil {
			return "", e
		}
		err = pgx.BeginFunc(ctx, tx, func(sp pgx.Tx) error {
			var cause error
			id, cause = insert(sp, code)
			return cause
		})
		var pg *pgconn.PgError
		if !errors.As(err, &pg) || pg.Code != "23505" || pg.ConstraintName != constraint {
			break
		}
	}
	return id, err
}
