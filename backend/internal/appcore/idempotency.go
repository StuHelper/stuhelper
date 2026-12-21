package appcore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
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
	Pool       *pgxpool.Pool
	Scope, Key string
	Request    any
	TTL        time.Duration
	Authorize  func(pgx.Tx) error
}

func RunAuthorized[T any](ctx context.Context, opt ReplayOptions, fn func(pgx.Tx) (T, error)) (T, error) {
	scope, key, request := opt.Scope, opt.Key, opt.Request
	var result T
	if !ValidKey(key) || scope == "" {
		return result, Invalid()
	}
	input, err := json.Marshal(request)
	if err != nil {
		return result, err
	}
	digest := sha256.Sum256(input)
	err = pgx.BeginFunc(ctx, opt.Pool, func(tx pgx.Tx) error {
		if _, e := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", scope+":"+key); e != nil {
			return e
		}
		// Resource permissions must also be checked before returning a stored response.
		if opt.Authorize != nil {
			if err := opt.Authorize(tx); err != nil {
				return err
			}
		}
		var hash, body []byte
		e := tx.QueryRow(ctx, `SELECT request_hash,response_body FROM platform.idempotency_replays
 WHERE scope=$1 AND idempotency_key=$2 AND expires_at>now()`, scope, key).Scan(&hash, &body)
		if e == nil {
			if !bytes.Equal(hash, digest[:]) {
				return Conflict()
			}
			return json.Unmarshal(body, &result)
		}
		if !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		result, e = fn(tx)
		if e != nil {
			return e
		}
		body, e = json.Marshal(result)
		if e != nil {
			return e
		}
		if opt.TTL == 0 {
			opt.TTL = 24 * time.Hour
		}
		_, e = tx.Exec(ctx, `INSERT INTO platform.idempotency_replays
 (scope,idempotency_key,request_hash,status_code,response_body,expires_at)
 VALUES ($1,$2,$3,200,$4,now()+$5::interval)
 ON CONFLICT (scope,idempotency_key) DO UPDATE SET request_hash=$3,response_body=$4,
 expires_at=excluded.expires_at,created_at=now()`, scope, key, digest[:], body, opt.TTL)
		return e
	})
	return result, err
}
