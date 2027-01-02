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

type Service struct {
	Q                  *sqlc.Queries
	IdleUs, AbsoluteUs int64
	Grant              pgtype.UUID
}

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

func Digest(token string) []byte { d := sha256.Sum256([]byte(token)); return d[:] }

func (s Service) Authenticate(ctx context.Context, user, pass string) (pgtype.UUID, error) {
	row, err := s.Q.Credentials(ctx, user)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return pgtype.UUID{}, err
	}
	salt, want, _ := strings.Cut(row.PasswordHash.String, "$")
	got, hashErr := password(ctx, pass, salt)
	if hashErr != nil {
		return pgtype.UUID{}, hashErr
	}
	if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 || err != nil {
		return pgtype.UUID{}, ErrInvalidCredentials
	}
	return row.ID, nil
}

func (s Service) Start(ctx context.Context, id pgtype.UUID) (string, string, error) {
	token, csrf := rand.Text(), rand.Text()
	n, err := s.Q.Login(ctx, sqlc.LoginParams{Uid: id.String(), GrantRef: s.Grant, IdleUs: s.IdleUs, AbsoluteUs: s.AbsoluteUs, TokenHash: Digest(token), CsrfToken: csrf})
	if err != nil {
		return "", "", err
	}
	if n == 0 {
		return "", "", ErrInvalidCredentials
	}
	return token, csrf, nil
}

func (s Service) Session(ctx context.Context, token string, bearer bool) (sqlc.LookupCookieRow, error) {
	if token == "" {
		return sqlc.LookupCookieRow{}, pgx.ErrNoRows
	}
	if bearer {
		row, err := s.Q.LookupBearer(ctx, Digest(token))
		return sqlc.LookupCookieRow(row), err
	}
	return s.Q.LookupCookie(ctx, Digest(token))
}
