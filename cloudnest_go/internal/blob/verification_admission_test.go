package blob

import (
	"context"
	"errors"
	"testing"
	"time"

	"cloudenest_go/internal/service/contract"
)

func waitVerificationQueue(t *testing.T, g *verificationGate, want int) {
	t.Helper()
	deadline := time.Now().Add(500 * time.Millisecond)
	for {
		g.mu.Lock()
		n := len(g.queue)
		g.mu.Unlock()
		if n == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("queue=%d want=%d", n, want)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestVerificationGateFIFOQueueBoundsAndCancellation(t *testing.T) {
	var g verificationGate
	first, err := g.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer first()
	second, err := g.acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer second()
	type result struct {
		id      int
		release func()
		err     error
	}
	results := make(chan result, 16)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for i := 0; i < 16; i++ {
		go func(i int) { r, e := g.acquire(ctx); results <- result{i, r, e} }(i)
		waitVerificationQueue(t, &g, i+1)
	}
	if r, e := g.acquire(t.Context()); r != nil || !errors.Is(e, contract.ErrVerificationBusy) {
		t.Fatal("unbounded waiting", e)
	}
	first()
	for i := 0; i < 16; i++ {
		select {
		case got := <-results:
			if got.err != nil || got.release == nil || got.id != i {
				t.Fatalf("FIFO result=%d want=%d error=%v", got.id, i, got.err)
			}
			got.release()
			got.release()
		case <-time.After(time.Second):
			t.Fatal("FIFO waiter stranded")
		}
	}
	second()
	if g.active != 0 || len(g.queue) != 0 {
		t.Fatal("permit/queue leaked", g.active, len(g.queue))
	}
	// Canceled waiters leave neither stale head-of-line entries nor permits.
	first, _ = g.acquire(t.Context())
	second, _ = g.acquire(t.Context())
	waiting, stop := context.WithCancel(context.Background())
	go func() { r, e := g.acquire(waiting); results <- result{0, r, e} }()
	waitVerificationQueue(t, &g, 1)
	stop()
	got := <-results
	if got.release != nil || !errors.Is(got.err, context.Canceled) {
		t.Fatal("cancellation lost", got.err)
	}
	first()
	second()
	if g.active != 0 || len(g.queue) != 0 {
		t.Fatal("canceled queue leaked", g.active, len(g.queue))
	}
}

func TestVerificationGateTimeoutAndGrantCancellationRace(t *testing.T) {
	var g verificationGate
	first, _ := g.acquire(t.Context())
	second, _ := g.acquire(t.Context())
	start := time.Now()
	r, err := g.acquire(t.Context())
	if r != nil || !errors.Is(err, contract.ErrVerificationBusy) || time.Since(start) < verificationWaitTimeout || time.Since(start) > 3*time.Second {
		t.Fatal("unbounded wait", err, time.Since(start))
	}
	first()
	second()
	for range 100 {
		first, _ = g.acquire(t.Context())
		second, _ = g.acquire(t.Context())
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() {
			r, e := g.acquire(ctx)
			if r != nil {
				r()
			}
			done <- e
		}()
		waitVerificationQueue(t, &g, 1)
		go cancel()
		first()
		err = <-done
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		cancel()
		second()
		if g.active != 0 || len(g.queue) != 0 {
			t.Fatal("grant/cancel leaked permit", g.active, len(g.queue))
		}
	}
}
