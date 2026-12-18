package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/argon2"
)

var ErrInvalidCredentials = errors.New("invalid credentials")

type Service struct{ Q *sqlc.Queries }

func password(pass, salt string) string {
	return hex.EncodeToString(argon2.IDKey([]byte(pass), []byte(salt), 3, 64*1024, 2, 32))
}

func (s Service) Seed(ctx context.Context) error {
	for _, name := range []string{"member", "admin"} {
		salt := rand.Text()
		if err := s.Q.Seed(ctx, sqlc.SeedParams{Username: name, Role: name, DisplayName: "Demo " + name, PasswordHash: salt + "$" + password("demo-"+name, salt)}); err != nil {
			return err
		}
	}
	return nil
}

func digest(token string) []byte { d := sha256.Sum256([]byte(token)); return d[:] }

func (s Service) Login(ctx context.Context, user, pass string) (string, string, error) {
	row, err := s.Q.Credentials(ctx, user)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", "", err
	}
	salt, want, _ := strings.Cut(row.PasswordHash, "$")
	got := password(pass, salt)
	if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 || err != nil {
		return "", "", ErrInvalidCredentials
	}
	token, csrf := rand.Text(), rand.Text()
	return token, csrf, s.Q.Login(ctx, sqlc.LoginParams{UserID: row.ID, TokenHash: digest(token), CsrfToken: csrf})
}

func (s Service) Session(ctx context.Context, token string) (sqlc.LookupRow, error) {
	if token == "" {
		return sqlc.LookupRow{}, pgx.ErrNoRows
	}
	return s.Q.Lookup(ctx, digest(token))
}

func (s Service) Logout(ctx context.Context, token string) error {
	return s.Q.Logout(ctx, digest(token))
}
