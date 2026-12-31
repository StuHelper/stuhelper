package appcore

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
)

func eventually(t *testing.T, condition func() bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for !condition() {
		select {
		case <-ctx.Done():
			t.Fatal("timed out waiting for policy notification")
		case <-tick.C:
		}
	}
}

func TestStore(t *testing.T) {
	ctx := t.Context()
	d := testpg.New(t)
	cfg := Config{DatabaseURL: d.Owner, RuntimeRole: d.Role}
	builder := New(nil)
	if err := builder.Migrate(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	owner, err := Open(ctx, d.Owner)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	var actor string
	if err = owner.QueryRow(ctx, `INSERT INTO identity.users(username,display_name)
 SELECT 'policy-test','Policy test' WHERE NOT EXISTS (SELECT FROM identity.users)
 RETURNING id::text`).Scan(&actor); err != nil {
		t.Fatal("expected no default seeds", err)
	}
	ctx = context.WithValue(ctx, requestKey{}, Session{Principal: Principal{ID: actor}})
	if _, err = owner.Exec(ctx, `WITH r AS (INSERT INTO platform.roles(code) VALUES('writer') RETURNING id),
 perm AS (INSERT INTO platform.role_permissions(role_id,permission) SELECT id,'platform.policies.manage' FROM r)
 INSERT INTO platform.role_bindings(role_id,user_id) SELECT id,$1 FROM r`, actor); err != nil {
		t.Fatal(err)
	}
	if _, err = owner.Exec(ctx, builder.PrintGrants(cfg)); err != nil {
		t.Fatal(err)
	}
	pool, err := Open(ctx, d.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	reg := NewRegistry()
	list := StringListSpec("test.categories", true, []string{}, "a", "b")
	reg.Add(list)
	const key = "test.mode"
	reg.Add(StringSpec(key, true, "published", "published", "pending", "flagged"))
	reg.Freeze()
	writer, reader := NewStore(pool, reg), NewStore(pool, reg)
	reader.Resize(4)
	listenCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); reader.listen(listenCtx) }()
	defer func() { cancel(); <-done }()
	eventually(t, func() bool { reader.mu.RLock(); defer reader.mu.RUnlock(); return reader.listening })

	read := func(school string) Policy {
		items, e := reader.Snapshot(ctx, school, reg.defs[key])
		if e != nil {
			t.Fatal(e)
		}
		return items[0]
	}
	if read("east").Effective != "published" || reader.cache.Len() != 1 {
		t.Fatal("default or LRU")
	}
	// Simulate a real audit failure. Neither the value nor its replay may survive.
	if _, err = owner.Exec(ctx, "REVOKE INSERT ON platform.audit_logs FROM "+d.Role); err != nil {
		t.Fatal(err)
	}
	change := Change{Value: "pending", Reason: "test"}
	if _, err = writer.Update(ctx, UpdateOptions{Actor: actor, Key: key, Idempotency: "shared-key", Change: change, RequireReason: true}); err == nil {
		t.Fatal("missing audit permission ignored")
	}
	var clean bool
	if err = owner.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM platform.policies)
 AND NOT EXISTS(SELECT FROM platform.idempotency_replays)`).Scan(&clean); err != nil || !clean {
		t.Fatal("partial commit", err)
	}
	if _, err = owner.Exec(ctx, builder.PrintGrants(cfg)); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 8)
	for range 8 {
		go func() {
			rev, e := writer.Update(ctx, UpdateOptions{Actor: actor, Key: key, Idempotency: "shared-key", Change: change, RequireReason: true})
			if e == nil && rev.Revision != 1 {
				e = fmt.Errorf("replay revision %d", rev.Revision)
			}
			results <- e
		}()
	}
	for range 8 {
		if e := <-results; e != nil {
			t.Error(e)
		}
	}
	eventually(t, func() bool { return read("east").Effective == "pending" })
	if p := read("east"); p.Configured != nil || p.Revision != 0 {
		t.Fatal(p)
	}
	if _, err = writer.Update(ctx, UpdateOptions{Actor: actor, Key: key, Idempotency: "missing-school", Change: Change{Value: "flagged", School: "absent", Reason: "invalid scope"}}); err == nil {
		t.Fatal("policy for a missing school was accepted")
	}
	if _, err = owner.Exec(ctx, "INSERT INTO core.schools(slug,name) VALUES('east','East')"); err != nil {
		t.Fatal(err)
	}
	if _, err = writer.Update(ctx, UpdateOptions{Actor: actor, Key: key, Idempotency: "school-key", Change: Change{Value: "flagged", School: "east", Reason: "override"}, RequireReason: true}); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool { return read("east").Effective == "flagged" })
	if read("west").Effective != "pending" || read("east").Revision != 1 {
		t.Fatal("scope leak")
	}
	var count int
	if err = owner.QueryRow(ctx, "SELECT count(*) FROM platform.audit_logs").Scan(&count); err != nil || count != 2 {
		t.Fatal(count, err)
	}
	t.Log("PG18: rollback, 8 concurrent replays, notification and inheritance verified")

	days := IntSpec("account.closure_cooling_days", false, 15, 1, 90)
	for key, v := range map[string]any{days.d.Key: 30, list.d.Key: []string{"b"}} {
		if _, e := writer.Update(ctx, UpdateOptions{Actor: actor, Key: key, Idempotency: "typed-key", Change: Change{Value: v, Reason: "round trip"}, RequireReason: true}); e != nil {
			t.Fatal(e)
		}
	}
	values, e := writer.Snapshot(ctx, "", days, list)
	if e != nil {
		t.Fatal(e)
	}
	for i, want := range []any{30, []string{"b"}} {
		for _, got := range []any{values[i].Effective, values[i].Configured} {
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got %T %v, want %T %v", got, got, want, want)
			}
		}
	}

	if n, ok := PolicyValue(values, days); !ok || n != 30 {
		t.Fatal(n, ok)
	}
	if items, ok := PolicyValue(values, list); !ok || !reflect.DeepEqual(items, []string{"b"}) {
		t.Fatal(items, ok)
	}
	if _, err = writer.Update(ctx, UpdateOptions{Actor: actor, Key: key, Idempotency: "white-key", Change: Change{Value: "pending", Expected: 1, Reason: "  \t "}, RequireReason: true}); err == nil {
		t.Fatal("blank reason accepted")
	}
	if _, err = owner.Exec(ctx, "INSERT INTO platform.policies(scope_school,key,value,revision,updated_by) VALUES('east',$1,'89',2,$2)", days.d.Key, actor); err != nil {
		t.Fatal(err)
	}
	scoped, err := writer.Snapshot(ctx, "east", days)
	if err != nil || scoped[0].Effective != 30 || scoped[0].Revision != 1 {
		t.Fatal(scoped, err)
	}

	// Hold PostgreSQL's table lock until a cache miss is waiting on real I/O.
	tx, err := owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err = tx.Exec(ctx, "LOCK TABLE platform.policies IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	writer.invalidate(true)
	result := make(chan error, 1)
	go func() { _, e := writer.Snapshot(ctx, "slow"); result <- e }()
	eventually(t, func() bool {
		var waiting bool
		e := owner.QueryRow(ctx, "SELECT EXISTS(SELECT FROM pg_locks WHERE relation='platform.policies'::regclass AND NOT granted)").Scan(&waiting)
		return e == nil && waiting
	})
	cleared := make(chan struct{})
	go func() { writer.invalidate(true); close(cleared) }()
	select {
	case <-cleared:
	case <-time.After(time.Second):
		t.Fatal("invalidation blocked by SQL")
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err = <-result; err != nil || writer.cache.Len() != 0 {
		t.Fatal("stale refill", err)
	}
}

func TestMain(m *testing.M) { testpg.Run(m) }

func TestListenRejectsInvalidChannel(t *testing.T) {
	for _, channel := range []string{"", "1bad", "a.b", "a b", "a; SELECT 1", "a\x00b", "a\nb", `a"b`, strings.Repeat("a", 64)} {
		if err := Listen(t.Context(), nil, channel); err == nil {
			t.Fatalf("accepted channel %q", channel)
		}
	}
}
