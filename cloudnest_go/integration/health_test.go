//go:build integration

package integration

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"cloudenest_go/internal/app"
	"github.com/redis/go-redis/v9"
)

func TestOperationalHealthReadinessAndPoolExhaustion(t *testing.T) {
	f := newFixture(t)
	request := func(path string) *httptest.ResponseRecorder {
		r := httptest.NewRecorder()
		f.router.ServeHTTP(r, httptest.NewRequest("GET", path, nil))
		return r
	}
	ready := request("/readyz")
	if ready.Code != 200 || ready.Body.String() != `{"status":"ready"}` || ready.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("healthy dependencies not ready", ready.Code, ready.Body.String())
	}
	// Monitoring does not replace user authentication or expose resource data.
	if r := request("/api/resource/health"); r.Code != http.StatusUnauthorized {
		t.Fatal("protected resource became anonymous", r.Code)
	}
	db, err := f.db.DB()
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	defer db.SetMaxOpenConns(0)
	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	// A new router has no cached healthy result; occupy its only SQL slot.
	f.router = fixtureRouter(app.NewContainer(f.cfg, f.db, f.rdb).NewRouter())
	waits := db.Stats().WaitCount
	start := time.Now()
	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if r := request("/readyz"); r.Code != 503 || r.Body.String() != `{"status":"unavailable"}` {
				t.Error("saturated pool not rejected", r.Code, r.Body.String())
			}
		}()
	}
	wg.Wait()
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatal("readiness exceeded bounded probe time", elapsed)
	}
	if delta := db.Stats().WaitCount - waits; delta != 1 {
		t.Fatal("parallel monitoring queued multiple SQL probes", delta)
	}
	if r := request("/healthz"); r.Code != 200 || r.Body.String() != `{"status":"alive"}` {
		t.Fatal("dependency outage changed process liveness", r.Code)
	}
	conn.Close()
	time.Sleep(1100 * time.Millisecond)
	if r := request("/readyz"); r.Code != 200 {
		t.Fatal("dependency recovery did not become ready", r.Code)
	}
	f.rdb.Close()
	time.Sleep(1100 * time.Millisecond)
	if r := request("/readyz"); r.Code != 503 || r.Body.String() != `{"status":"unavailable"}` {
		t.Fatal("closed runtime Redis client remained ready", r.Code, r.Body.String())
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	r := httptest.NewRecorder()
	f.router.ServeHTTP(r, httptest.NewRequest("GET", "/healthz", nil).WithContext(canceled))
	if r.Code != 503 {
		t.Fatal("canceled lifetime reported alive", r.Code)
	}
}

func TestOperationalReadinessRedisBlackholeIsBounded(t *testing.T) {
	f := newFixture(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var connections sync.WaitGroup
	var accepted sync.WaitGroup
	accepted.Add(1)
	closed := make(chan struct{})
	go func() {
		defer accepted.Done()
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			connections.Add(1)
			go func() {
				defer connections.Done()
				defer conn.Close()
				<-closed // Deliberately no Redis handshake/PING reply.
			}()
		}
	}()
	t.Cleanup(func() {
		listener.Close()
		accepted.Wait()
		close(closed)
		connections.Wait()
	})
	options := *f.rdb.Options()
	options.Addr = listener.Addr().String()
	// Use the actual runtime timeout policy, including its normal retries and
	// multi-second socket settings; the request context must bound the wait.
	if !options.ContextTimeoutEnabled {
		t.Fatal("runtime Redis client ignores request deadlines")
	}
	blackhole := redis.NewClient(&options)
	t.Cleanup(func() { blackhole.Close() })
	router := fixtureRouter(app.NewContainer(f.cfg, f.db, blackhole).NewRouter())
	started := time.Now()
	r := httptest.NewRecorder()
	router.ServeHTTP(r, httptest.NewRequest("GET", "/readyz", nil))
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatal("silent Redis exceeded probe deadline", elapsed)
	}
	if r.Code != 503 || r.Body.String() != `{"status":"unavailable"}` {
		t.Fatal("silent Redis reported ready or exposed details", r.Code, r.Body.String())
	}
}
