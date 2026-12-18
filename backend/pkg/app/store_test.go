package app

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/StuHelper/stuhelper/backend/pkg/testpg"
)

func eventually(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for policy notification")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestStore(t *testing.T) {
	ctx := t.Context()
	d := testpg.New(t)
	cfg := Config{DatabaseURL: d.Owner, RuntimeRole: d.Role}
	if err := Migrate(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	owner, err := Open(ctx, d.Owner)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	var actor string
	if err = owner.QueryRow(ctx, `INSERT INTO identity.users(username,display_name,role,password_hash)
 SELECT 'policy-test','Policy test','admin','disabled' WHERE NOT EXISTS (SELECT FROM identity.users)
 RETURNING id::text`).Scan(&actor); err != nil {
		t.Fatal("expected no default seeds", err)
	}
	if _, err = owner.Exec(ctx, PrintGrants(cfg)); err != nil {
		t.Fatal(err)
	}
	pool, err := Open(ctx, d.Runtime)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	reg := NewRegistry()
	reg.Freeze()
	writer, reader := NewStore(pool, reg), NewStore(pool, reg)
	reader.Resize(4)
	listenCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() { defer close(done); reader.listen(listenCtx) }()
	defer func() { cancel(); <-done }()
	eventually(t, func() bool { reader.mu.RLock(); defer reader.mu.RUnlock(); return reader.listening })
	const key = "reviews.default_moderation_mode"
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
	if _, err = writer.Update(ctx, actor, key, "shared-key", change); err == nil {
		t.Fatal("missing audit permission ignored")
	}
	var clean bool
	if err = owner.QueryRow(ctx, `SELECT NOT EXISTS(SELECT FROM platform.policies)
 AND NOT EXISTS(SELECT FROM platform.idempotency_replays)`).Scan(&clean); err != nil || !clean {
		t.Fatal("partial commit", err)
	}
	if _, err = owner.Exec(ctx, PrintGrants(cfg)); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 8)
	for range 8 {
		go func() {
			rev, e := writer.Update(ctx, actor, key, "shared-key", change)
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
	if _, err = writer.Update(ctx, actor, key, "school-key", Change{Value: "flagged", School: "east", Reason: "override"}); err != nil {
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
}
