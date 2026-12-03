package blob

import (
	"context"
	"sync"
	"time"

	"cloudenest_go/internal/service/contract"
)

const verificationWaitTimeout = time.Second

type verificationWaiter struct {
	ready   chan struct{}
	granted bool
}

// The queue is shared by all routers, accounts and object verification users
// in this process. It does not limit other processes or actual disk bandwidth.
type verificationGate struct {
	mu     sync.Mutex
	active int
	queue  []*verificationWaiter
}

var processVerificationGate verificationGate

// AcquireVerificationIO bounds full-object verification and verified archive
// copies to two active operations and sixteen FIFO waiters, for at most one
// second. Acquire before opening the source FD; release before serving a body.
// The caller still owns authorization, retention and exact-descriptor checks.
func AcquireVerificationIO(ctx context.Context) (func(), error) {
	return processVerificationGate.acquire(ctx)
}

func (g *verificationGate) releaseLocked() {
	g.active--
	if len(g.queue) != 0 {
		w := g.queue[0]
		g.queue[0] = nil
		g.queue = g.queue[1:]
		g.active++
		w.granted = true
		close(w.ready)
	}
}

func (g *verificationGate) releaseFunc() func() {
	var once sync.Once
	return func() { once.Do(func() { g.mu.Lock(); defer g.mu.Unlock(); g.releaseLocked() }) }
}

func (g *verificationGate) acquire(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(verificationWaitTimeout)
	g.mu.Lock()
	if err := ctx.Err(); err != nil {
		g.mu.Unlock()
		return nil, err
	}
	if g.active < 2 && len(g.queue) == 0 {
		g.active++
		g.mu.Unlock()
		return g.releaseFunc(), nil
	}
	if len(g.queue) >= 16 {
		g.mu.Unlock()
		return nil, contract.ErrVerificationBusy
	}
	w := &verificationWaiter{ready: make(chan struct{})}
	g.queue = append(g.queue, w)
	g.mu.Unlock()
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	select {
	case <-w.ready:
	case <-ctx.Done():
	case <-timer.C:
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	err := ctx.Err()
	if err == nil && !time.Now().Before(deadline) {
		err = contract.ErrVerificationBusy
	}
	if err != nil {
		if w.granted {
			g.releaseLocked()
		} else {
			for i, candidate := range g.queue {
				if candidate == w {
					copy(g.queue[i:], g.queue[i+1:])
					g.queue[len(g.queue)-1] = nil
					g.queue = g.queue[:len(g.queue)-1]
					break
				}
			}
		}
		return nil, err
	}
	return g.releaseFunc(), nil
}
