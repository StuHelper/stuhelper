package app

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
	out := make([]Policy, 0, len(specs))
	for _, spec := range specs {
		d := spec.Describe()
		p := Policy{Descriptor: d, Effective: d.Default}
		for _, row := range rows {
			if row.Key != d.Key || (!d.School && row.ScopeSchool != "") {
				continue
			}
			if p.Effective, err = spec.decode(row.Value); err != nil {
				return nil, errors.New("invalid persisted policy: " + d.Key)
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

func (s *Store) Update(ctx context.Context, actor, key, idem string, in Change) (Revision, error) {
	def := s.registry.defs[key]
	b, err := json.Marshal(in.Value)
	in.Reason = strings.TrimSpace(in.Reason)
	if err != nil || def == nil || (!def.Describe().School && in.School != "") || in.Expected < 0 || (in.Reason == "" && !currentSession(ctx).IsSuperAdmin) {
		return Revision{}, invalid()
	}
	if _, err = def.decode(b); err != nil {
		return Revision{}, err
	}
	out, err := Run(ctx, s.pool, actor+":policy:"+key, idem, in, func(tx pgx.Tx) (Revision, error) {
		var before []byte
		var rev int64
		e := tx.QueryRow(ctx, `SELECT value,revision FROM platform.policies WHERE scope_school=$1 AND key=$2 FOR UPDATE`, in.School, key).Scan(&before, &rev)
		if e != nil && !errors.Is(e, pgx.ErrNoRows) {
			return Revision{}, e
		}
		if rev != in.Expected {
			return Revision{}, conflict()
		}
		tag, e := tx.Exec(ctx, `INSERT INTO platform.policies(scope_school,key,value,revision,updated_by)
 VALUES($1,$2,$3,1,$4) ON CONFLICT(scope_school,key) DO UPDATE
 SET value=$3,revision=platform.policies.revision+1,updated_by=$4,updated_at=now()
 WHERE platform.policies.revision=$5`, in.School, key, b, actor, in.Expected)
		if e != nil {
			return Revision{}, e
		}
		if tag.RowsAffected() != 1 {
			return Revision{}, conflict()
		}
		target := key
		if in.School != "" {
			target = in.School + ":" + key
		}
		_, e = tx.Exec(ctx, `INSERT INTO platform.audit_logs(actor_id,action,target_type,target_id,before_value,after_value,reason,school)
 VALUES($1,'policy.update','policy',$2,$3,$4,$5,$6)`, actor, target, before, b, in.Reason, dimension(in.School))
		if e != nil {
			return Revision{}, e
		}
		_, e = tx.Exec(ctx, "SELECT pg_notify('stuhelper_policy_changed',$1)", key)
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
