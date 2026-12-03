package app

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const readinessTimeout = 500 * time.Millisecond
const readinessCacheTTL = time.Second

// A probe never runs inference, reads business rows, changes schema or writes
// files. Cache both outcomes briefly and admit at most one outstanding probe
// per router, so unauthenticated monitoring cannot exhaust connection pools.
type readiness struct {
	container *Container
	mu        sync.Mutex
	until     time.Time
	status    int
	probing   bool
}

func healthStatus(ctx *gin.Context, code int, status string) {
	ctx.Header("Cache-Control", "no-store")
	ctx.JSON(code, gin.H{"status": status})
}

func liveness(ctx *gin.Context) {
	if ctx.Request.Context().Err() != nil {
		healthStatus(ctx, http.StatusServiceUnavailable, "unavailable")
		return
	}
	healthStatus(ctx, http.StatusOK, "alive")
}

func (p *readiness) serve(ctx *gin.Context) {
	if ctx.Request.Context().Err() != nil {
		healthStatus(ctx, http.StatusServiceUnavailable, "unavailable")
		return
	}
	p.mu.Lock()
	if time.Now().Before(p.until) {
		status := p.status
		p.mu.Unlock()
		p.respond(ctx, status)
		return
	}
	if p.probing {
		p.mu.Unlock()
		p.respond(ctx, http.StatusServiceUnavailable)
		return
	}
	p.probing = true
	p.mu.Unlock()

	probeCtx, cancel := context.WithTimeout(ctx.Request.Context(), readinessTimeout)
	status := http.StatusServiceUnavailable
	if p.check(probeCtx) == nil {
		status = http.StatusOK
	}
	cancel()
	p.mu.Lock()
	p.probing = false
	// A client abort must not poison the shared cached state.
	if ctx.Request.Context().Err() == nil {
		p.until, p.status = time.Now().Add(readinessCacheTTL), status
	}
	p.mu.Unlock()
	p.respond(ctx, status)
}

func (p *readiness) respond(ctx *gin.Context, status int) {
	if status == http.StatusOK {
		healthStatus(ctx, status, "ready")
	} else {
		healthStatus(ctx, http.StatusServiceUnavailable, "unavailable")
	}
}

func (p *readiness) check(ctx context.Context) error {
	c := p.container
	if c.DB == nil || c.RDB == nil || !c.RDB.Options().ContextTimeoutEnabled {
		return context.Canceled
	}
	db, err := c.DB.DB()
	if err != nil {
		return err
	}
	if err := db.PingContext(ctx); err != nil {
		return err
	}
	return c.RDB.Ping(ctx).Err()
}
