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
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/crypto/argon2"
)

var ErrInvalidCredentials = errors.New("invalid credentials")

type Service struct{ Q *sqlc.Queries }

var passwordSlots = make(chan struct{}, 4)

func password(ctx context.Context, pass, salt string) (string, error) {
	select {
	case passwordSlots <- struct{}{}:
		defer func() { <-passwordSlots }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	return hex.EncodeToString(argon2.IDKey([]byte(pass), []byte(salt), 3, 64*1024, 2, 32)), nil
}

func (s Service) Seed(ctx context.Context) error {
	for _, name := range []string{"member", "admin"} {
		salt := rand.Text()
		hash, err := password(ctx, "demo-"+name, salt)
		if err != nil {
			return err
		}
		if err := s.Q.Seed(ctx, sqlc.SeedParams{Username: name, DisplayName: "Demo " + name, PasswordHash: pgtype.Text{String: salt + "$" + hash, Valid: true}}); err != nil {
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
	salt, want, _ := strings.Cut(row.PasswordHash.String, "$")
	got, hashErr := password(ctx, pass, salt)
	if hashErr != nil {
		return "", "", hashErr
	}
	if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 || err != nil {
		return "", "", ErrInvalidCredentials
	}
	return s.Start(ctx, row.ID)
}

func (s Service) Start(ctx context.Context, id pgtype.UUID) (string, string, error) {
	token, csrf := rand.Text(), rand.Text()
	n, err := s.Q.Login(ctx, sqlc.LoginParams{UserID: id, TokenHash: digest(token), CsrfToken: csrf})
	if err != nil {
		return "", "", err
	}
	if n == 0 {
		return "", "", ErrInvalidCredentials
	}
	return token, csrf, nil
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
