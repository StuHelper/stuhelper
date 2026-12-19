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
