package appcore

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/StuHelper/stuhelper/backend/db/sqlc"
	lru "github.com/hashicorp/golang-lru/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Policy struct {
	Descriptor
	Effective  any   `json:"effective"`
	Configured any   `json:"configured"`
	Revision   int64 `json:"revision"`
}

type Store struct {
	pool      *pgxpool.Pool
	queries   *sqlc.Queries
	registry  *Registry
	cache     *lru.Cache[string, []sqlc.SettingsRow]
	mu        sync.RWMutex
	listening bool
	gen       uint64
}

func NewStore(p *pgxpool.Pool, r *Registry) *Store {
	c, _ := lru.New[string, []sqlc.SettingsRow](128)
	return &Store{pool: p, queries: sqlc.New(p), registry: r, cache: c}
}

func (s *Store) Resize(n int) {
	if n > 0 {
		s.cache.Resize(n)
	}
}

func (s *Store) invalidate(online bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listening = online
	s.gen++
	s.cache.Purge()
}

func (s *Store) listen(ctx context.Context) {
	for ctx.Err() == nil {
		c, err := pgx.ConnectConfig(ctx, s.pool.Config().ConnConfig.Copy())
		if err == nil {
			_, err = c.Exec(ctx, "LISTEN stuhelper_policy_changed")
			for err == nil {
				s.invalidate(true)
				_, err = c.WaitForNotification(ctx)
			}
			s.invalidate(false)
			_ = c.Close(context.Background())
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func (s *Store) settings(ctx context.Context, school string) ([]sqlc.SettingsRow, error) {
	s.mu.RLock()
	gen, online := s.gen, s.listening
	rows, hit := s.cache.Get(school)
	s.mu.RUnlock()
	if hit {
		return rows, nil
	}
	rows, err := s.queries.Settings(ctx, school)
	if err == nil && online {
		s.mu.RLock()
		if s.listening && s.gen == gen {
			s.cache.Add(school, rows)
		}
		s.mu.RUnlock()
	}
	return rows, err
}

func (s *Store) Snapshot(ctx context.Context, school string, specs ...Definition) ([]Policy, error) {
	rows, err := s.settings(ctx, school)
	if err != nil {
		return nil, err
	}
	if len(specs) == 0 {
		specs = s.registry.all()
	}
	return ResolvePolicies(rows, school, specs)
}

func ResolvePolicies(rows []sqlc.SettingsRow, school string, specs []Definition) ([]Policy, error) {
	var err error
	out := make([]Policy, 0, len(specs))
	for _, spec := range specs {
		d := spec.Describe()
		p := Policy{Descriptor: d, Effective: d.Default}
		for _, row := range rows {
			if row.Key != d.Key || (!d.School && row.ScopeSchool != "") {
				continue
			}
			if p.Effective, err = spec.decode(row.Value); err != nil {
				return nil, errors.New("Invalid persisted policy: " + d.Key)
			}
			if row.ScopeSchool == school || !d.School {
				p.Configured = p.Effective
				p.Revision = row.Revision
			}
		}
		out = append(out, p)
	}
	return out, nil
}

type Change struct {
	Value    any    `json:"value"`
	School   string `json:"school,omitempty" maxLength:"100"`
	Expected int64  `json:"expected_revision" minimum:"0"`
	Reason   string `json:"reason,omitempty" maxLength:"500"`
}

type Revision struct {
	Revision int64 `json:"revision"`
}

type UpdateOptions struct {
	Actor         string
	Key           string
	Idempotency   string
	Change        Change
	RequireReason bool
}

func (s *Store) Update(ctx context.Context, opts UpdateOptions) (Revision, error) {
	in := opts.Change
	def := s.registry.defs[opts.Key]
	b, err := json.Marshal(in.Value)
	in.Reason = strings.TrimSpace(in.Reason)
	if err != nil || def == nil || (!def.Describe().School && in.School != "") || in.Expected < 0 || (opts.RequireReason && in.Reason == "") {
		return Revision{}, Invalid()
	}
	if _, err = def.decode(b); err != nil {
		return Revision{}, err
	}
	if CurrentSession(ctx).ID != opts.Actor {
		return Revision{}, Forbidden()
	}
	var before []byte
	var rev int64
	optsReplay := ReplayOptions{Pool: s.pool, Scope: opts.Actor + ":policy:" + opts.Key, Key: opts.Idempotency, Request: in, Authorize: func(tx pgx.Tx) error {
		// Serialize first insertion too, when there is no policy row to lock yet.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,1))", in.School+":"+opts.Key); err != nil {
			return err
		}
		e := tx.QueryRow(ctx, `SELECT value,revision FROM platform.policies WHERE scope_school=$1 AND key=$2 FOR UPDATE`, in.School, opts.Key).Scan(&before, &rev)
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return e
		}
		_, e = AuthorizeInTx(ctx, tx, "platform.policies.manage", SchoolScope(in.School), in.Reason)
		return e
	}}
	out, err := RunAuthorized(ctx, optsReplay, func(tx pgx.Tx) (Revision, error) {
		if rev != in.Expected {
			return Revision{}, Conflict()
		}
		tag, e := tx.Exec(ctx, `INSERT INTO platform.policies(scope_school,key,value,revision,updated_by)
 VALUES($1,$2,$3,1,$4) ON CONFLICT(scope_school,key) DO UPDATE
 SET value=$3,revision=platform.policies.revision+1,updated_by=$4,updated_at=now()
 WHERE platform.policies.revision=$5`, in.School, opts.Key, b, opts.Actor, in.Expected)
		if e != nil {
			return Revision{}, e
		}
		if tag.RowsAffected() != 1 {
			return Revision{}, Conflict()
		}
		target := opts.Key
		if in.School != "" {
			target = in.School + ":" + opts.Key
		}
		e = InsertAudit(ctx, tx, opts.Actor, AuditEvent{
			Action: "policy.update",
			Kind:   "policy",
			Target: target,
			Before: before,
			After:  b,
			Reason: in.Reason,
			Scope:  SchoolScope(in.School),
		})
		if e != nil {
			return Revision{}, e
		}
		_, e = tx.Exec(ctx, "SELECT pg_notify('stuhelper_policy_changed',$1)", opts.Key)
		return Revision{rev + 1}, e
	})
	if err == nil {
		s.mu.Lock()
		s.gen++
		s.cache.Purge()
		s.mu.Unlock()
	}
	return out, err
}
