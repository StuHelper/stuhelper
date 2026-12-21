package auth

import (
	"context"
	"errors"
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
	if _, ok = l.Acquire("b", " USER "); ok {
		t.Fatal("account concurrency bypass")
	}
	third, ok := l.Acquire("b", "other")
	if !ok {
		t.Fatal("unrelated login denied")
	}
	if _, ok = l.Acquire("c", "third"); ok {
		t.Fatal("reserved slot used")
	}
	first()
	second()
	third()
	for range 10 {
		release, ok := l.Acquire("b", "user")
		if !ok {
			t.Fatal("early throttling")
		}
		release()
	}
	if _, ok = l.Acquire("c", "user"); ok {
		t.Fatal("empty account bucket accepted")
	}
}
