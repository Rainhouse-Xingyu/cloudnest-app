package app

import (
	"context"
	"net/http"
	"runtime"
	runtimemetrics "runtime/metrics"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const runtimeMetricsTimeout = 500 * time.Millisecond

// Fixed buckets and status classes keep cardinality independent of user input.
var requestDurationBounds = [...]time.Duration{5 * time.Millisecond, 10 * time.Millisecond, 25 * time.Millisecond, 50 * time.Millisecond, 100 * time.Millisecond, 250 * time.Millisecond, 500 * time.Millisecond, time.Second, 2500 * time.Millisecond, 5 * time.Second, 10 * time.Second, 30 * time.Second}

type requestMetrics struct {
	mu              sync.Mutex
	started         time.Time
	active          int64
	completed       uint64
	aborted         uint64
	bytes           uint64
	classes         [6]uint64
	buckets         [13]uint64
	durationSeconds float64
}

type durationBucket struct {
	UpperSeconds *float64 `json:"upper_bound_seconds"`
	Count        uint64   `json:"count"`
}

type httpMetricsSnapshot struct {
	Completed       uint64            `json:"completed_requests"`
	Active          int64             `json:"in_flight"`
	Aborted         uint64            `json:"aborted_handlers"`
	Bytes           uint64            `json:"response_bytes"`
	Responses       map[string]uint64 `json:"responses"`
	DurationSeconds float64           `json:"duration_seconds_sum"`
	DurationBuckets []durationBucket  `json:"duration_buckets"`
}

type mysqlMetricsSnapshot struct {
	Available   bool    `json:"available"`
	MaxOpen     int     `json:"max_open_connections"`
	Open        int     `json:"open_connections"`
	InUse       int     `json:"in_use"`
	Idle        int     `json:"idle"`
	WaitCount   int64   `json:"wait_count"`
	WaitSeconds float64 `json:"wait_seconds"`
}

type redisMetricsSnapshot struct {
	Available   bool    `json:"available"`
	Total       uint32  `json:"total_connections"`
	Idle        uint32  `json:"idle_connections"`
	Pending     uint32  `json:"pending_requests"`
	WaitCount   uint32  `json:"wait_count"`
	Timeouts    uint32  `json:"timeouts"`
	WaitSeconds float64 `json:"wait_seconds"`
}

type goMetricsSnapshot struct {
	Goroutines  uint64 `json:"goroutines"`
	HeapObjects uint64 `json:"heap_objects_bytes"`
	Mapped      uint64 `json:"runtime_mapped_bytes"`
	GCCycles    uint64 `json:"gc_cycles"`
}

func newRequestMetrics() *requestMetrics { return &requestMetrics{started: time.Now()} }

// Install outside RecoverHTTP so ordinary panics are counted as500. A stream
// abort is observed and rethrown unchanged, preserving net/http's contract.
func (m *requestMetrics) observe(c *gin.Context) {
	start := time.Now()
	m.mu.Lock()
	m.active++
	m.mu.Unlock()
	defer func() {
		failure := recover()
		elapsed := max(time.Since(start), 0)
		class := c.Writer.Status() / 100
		if class < 1 || class > 5 {
			class = 0
		}
		bucket := len(requestDurationBounds)
		for index, bound := range requestDurationBounds {
			if elapsed <= bound {
				bucket = index
				break
			}
		}
		m.mu.Lock()
		m.active--
		m.completed++
		m.classes[class]++
		m.buckets[bucket]++
		m.bytes += uint64(max(c.Writer.Size(), 0))
		m.durationSeconds += elapsed.Seconds()
		if failure != nil {
			m.aborted++
		}
		m.mu.Unlock()
		if failure != nil {
			panic(failure)
		}
	}()
	c.Next()
}

func (m *requestMetrics) snapshot() httpMetricsSnapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	result := httpMetricsSnapshot{Completed: m.completed, Active: m.active, Aborted: m.aborted, Bytes: m.bytes, DurationSeconds: m.durationSeconds,
		Responses: map[string]uint64{}, DurationBuckets: make([]durationBucket, 0, len(m.buckets))}
	for index, label := range []string{"other", "1xx", "2xx", "3xx", "4xx", "5xx"} {
		result.Responses[label] = m.classes[index]
	}
	var cumulative uint64
	for index, count := range m.buckets {
		cumulative += count
		row := durationBucket{Count: cumulative}
		if index < len(requestDurationBounds) {
			bound := requestDurationBounds[index].Seconds()
			row.UpperSeconds = &bound
		}
		result.DurationBuckets = append(result.DurationBuckets, row)
	}
	return result
}

func runtimeMetricsBudget(c *gin.Context) {
	if c.Request.Method == http.MethodGet && c.FullPath() == "/api/admin/metrics" {
		c.Header("Cache-Control", "no-store")
		ctx, cancel := context.WithTimeout(c.Request.Context(), runtimeMetricsTimeout)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
	}
	c.Next()
}

// Collectors read existing in-memory statistics; they do not issue SQL/Redis
// queries or scan files. Normal JWT/current-role authentication still precedes
// this handler and can fail separately from the statistics themselves.
func (m *requestMetrics) serve(container *Container) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		if c.Request.Context().Err() != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "runtime metrics unavailable"})
			return
		}
		mysql := mysqlMetricsSnapshot{}
		if container.DB != nil {
			if pool, err := container.DB.DB(); err == nil {
				stats := pool.Stats()
				mysql = mysqlMetricsSnapshot{Available: true, MaxOpen: stats.MaxOpenConnections, Open: stats.OpenConnections, InUse: stats.InUse, Idle: stats.Idle, WaitCount: stats.WaitCount, WaitSeconds: stats.WaitDuration.Seconds()}
			}
		}
		redis := redisMetricsSnapshot{}
		if container.RDB != nil {
			stats := container.RDB.PoolStats()
			redis = redisMetricsSnapshot{Available: true, Total: stats.TotalConns, Idle: stats.IdleConns, Pending: stats.PendingRequests, WaitCount: stats.WaitCount, Timeouts: stats.Timeouts, WaitSeconds: float64(stats.WaitDurationNs) / float64(time.Second)}
		}
		samples := []runtimemetrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}, {Name: "/memory/classes/total:bytes"}, {Name: "/gc/cycles/total:gc-cycles"}}
		runtimemetrics.Read(samples)
		values := [3]uint64{}
		for index, sample := range samples {
			if sample.Value.Kind() == runtimemetrics.KindUint64 {
				values[index] = sample.Value.Uint64()
			}
		}
		c.JSON(http.StatusOK, struct {
			Version int                  `json:"version"`
			Started string               `json:"instance_started_at"`
			HTTP    httpMetricsSnapshot  `json:"http"`
			MySQL   mysqlMetricsSnapshot `json:"mysql"`
			Redis   redisMetricsSnapshot `json:"redis"`
			Runtime goMetricsSnapshot    `json:"runtime"`
		}{1, m.started.UTC().Format(time.RFC3339Nano), m.snapshot(), mysql, redis, goMetricsSnapshot{Goroutines: uint64(runtime.NumGoroutine()), HeapObjects: values[0], Mapped: values[1], GCCycles: values[2]}})
	}
}
