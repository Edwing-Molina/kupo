package wallet_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	infrawallet "cupones-app/internal/infrastructure/wallet"
)

func TestBoundedDispatcher_ExecutesAndDrains(t *testing.T) {
	t.Parallel()

	d := infrawallet.NewBoundedDispatcher(4, 16, 2*time.Second, nil)
	var done int32
	for range 10 {
		if !d.Enqueue("test", func(_ context.Context) {
			atomic.AddInt32(&done, 1)
		}) {
			t.Fatal("expected enqueue to succeed")
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := d.Shutdown(ctx); err != nil {
		t.Fatalf("shutdown err: %v", err)
	}
	if atomic.LoadInt32(&done) != 10 {
		t.Fatalf("expected 10 completed tasks, got %d", done)
	}
	if d.Enqueue("after-close", func(_ context.Context) {}) {
		t.Fatal("expected enqueue after close to return false")
	}
}

func TestBoundedDispatcher_BackpressureDropsCleanly(t *testing.T) {
	t.Parallel()

	block := make(chan struct{})
	d := infrawallet.NewBoundedDispatcher(1, 1, 2*time.Second, nil)
	d.Enqueue("blocker", func(_ context.Context) { <-block })
	// Wait briefly for the single worker to pull the blocker.
	time.Sleep(20 * time.Millisecond)
	d.Enqueue("queued", func(_ context.Context) {})
	if d.Enqueue("dropped", func(_ context.Context) {}) {
		t.Fatal("expected third task to be dropped when worker busy and queue full")
	}
	close(block)
	_ = d.Shutdown(context.Background())
}
