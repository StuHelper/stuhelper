package appcore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func ValidKey(k string) bool {
	if len(k) < 8 || len(k) > 128 {
		return false
	}
	for _, r := range k {
		if r < 33 || r > 126 {
			return false
		}
	}
	return true
}

// Run serializes duplicate keys and commits only successful responses with their effects.
func Run[T any](ctx context.Context, p *pgxpool.Pool, scope, key string, request any, fn func(pgx.Tx) (T, error)) (T, error) {
	return RunAuthorized(ctx, ReplayOptions{Pool: p, Scope: scope, Key: key, Request: request}, fn)
}

type ReplayOptions struct {
	Pool            *pgxpool.Pool
	Scope, Key      string
	Request         any
	TTL             time.Duration
	Authorize       func(pgx.Tx) error
	AuthorizeReplay func(pgx.Tx, []byte) error
}

func replayRequestHash(request any) ([]byte, error) {
	input, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(input)
	return digest[:], nil
}

func RunAuthorized[T any](ctx context.Context, opt ReplayOptions, fn func(pgx.Tx) (T, error)) (T, error) {
	scope, key, request := opt.Scope, opt.Key, opt.Request
	var result T
	if !ValidKey(key) || scope == "" {
		return result, Invalid()
	}
	digest, err := replayRequestHash(request)
	if err != nil {
		return result, err
	}
	err = pgx.BeginFunc(ctx, opt.Pool, func(tx pgx.Tx) error {
		if e := sqlc.New(tx).LockReplayKey(ctx, scope+":"+key); e != nil {
			return e
		}
		// Resource permissions must also be checked before returning a stored response.
		if opt.Authorize != nil {
			if err := opt.Authorize(tx); err != nil {
				return err
			}
		}
		replay, e := sqlc.New(tx).FindReplay(ctx, sqlc.FindReplayParams{Scope: scope, IdempotencyKey: key})
		if e == nil {
			if !bytes.Equal(replay.RequestHash, digest) {
				return Conflict()
			}
			if opt.AuthorizeReplay != nil {
				if err := opt.AuthorizeReplay(tx, replay.ResponseBody); err != nil {
					return err
				}
			}
			return json.Unmarshal(replay.ResponseBody, &result)
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		result, e = fn(tx)
		if e != nil {
			return e
		}
		body, e := json.Marshal(result)
		if e != nil {
			return e
		}
		if opt.TTL == 0 {
			opt.TTL = 24 * time.Hour
		}
		e = sqlc.New(tx).StoreReplay(ctx, sqlc.StoreReplayParams{Scope: scope,
			IdempotencyKey: key,
			RequestHash:    digest,
			ResponseBody:   body,
			Ttl:            pgtype.Interval{Microseconds: opt.TTL.Microseconds(), Valid: true}})
		return e
	})
	return result, err
}
