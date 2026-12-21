package auth

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"
)

func TestPasswordQueueCancellation(t *testing.T) {
	for range cap(passwordSlots) {
		passwordSlots <- struct{}{}
		defer func() { <-passwordSlots }()
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := password(ctx, "demo", "salt")
		done <- err
	}()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("password request stayed queued after cancellation")
	}
}

func TestLoginBuckets(t *testing.T) {
	var l LoginLimits
	first, ok := l.Acquire("a", "user")
	if !ok {
		t.Fatal("initial request")
	}
	second, ok := l.Acquire("a", "user")
	if !ok {
		t.Fatal("second request")
	}
	if _, ok = l.Acquire("a", "other"); ok {
		t.Fatal("peer concurrency bypass")
	}
	third, ok := l.Acquire("b", " USER ")
	if !ok {
		t.Fatal("one peer blocked another peer's login")
	}
	if _, ok = l.Acquire("c", "third"); ok {
		t.Fatal("reserved slot used")
	}
	first()
	second()
	third()
	for range 10 {
		release, ok := l.Acquire("a", " USER ")
		if !ok {
			t.Fatal("early throttling")
		}
		release()
	}
	if _, ok = l.Acquire("a", "user"); ok {
		t.Fatal("empty account bucket accepted")
	}
}

func TestRejectedLoginsDoNotEvictBuckets(t *testing.T) {
	var l LoginLimits
	admit := func(ip, user string) func() {
		t.Helper()
		release, ok := l.Acquire(ip, user)
		if !ok {
			t.Fatalf("unexpected rejection for %s", ip)
		}
		return release
	}
	for range 12 {
		admit("victim", "user")()
	}
	first, second := admit("busy", "one"), admit("busy", "two")
	for i := range 60 {
		admit("attacker", strconv.Itoa(i))()
	}
	for i := range 16385 {
		if _, ok := l.Acquire("attacker", "random-"+strconv.Itoa(i)); ok {
			t.Fatal("peer limit bypassed")
		}
	}
	if _, ok := l.Acquire("victim", "user"); ok {
		t.Fatal("rejections evicted the victim's exhausted bucket")
	}
	// Successful requests can evict both LRU entries, but never in-flight work.
	for i := range 16385 {
		admit(strconv.Itoa(i), "user")()
	}
	if _, ok := l.Acquire("busy", "three"); ok {
		t.Fatal("peer eviction lost in-flight logins")
	}
	first()
	second()
	admit("busy", "three")()
	if len(l.busy) != 0 {
		t.Fatal("leaked peer counters")
	}
}
