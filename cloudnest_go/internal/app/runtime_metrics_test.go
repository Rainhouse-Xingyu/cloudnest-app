package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"cloudenest_go/internal/middleware"
	"github.com/gin-gonic/gin"
)

func TestRuntimeMetricsCountPanicAndPreserveStreamAbort(t *testing.T) {
	m := newRequestMetrics()
	r := gin.New()
	r.Use(m.observe, middleware.RecoverHTTP())
	r.NoRoute(func(c *gin.Context) { c.Data(404, "text/plain", []byte("404 page not found")) })
	r.GET("/panic", func(c *gin.Context) { panic("not a metric label") })
	r.GET("/abort", func(c *gin.Context) { c.Data(200, "text/plain", []byte("partial")); panic(http.ErrAbortHandler) })
	for _, item := range []struct {
		path   string
		status int
		abort  bool
	}{{"/unmatched-private-value", 404, false}, {"/panic", 500, false}, {"/abort", 200, true}} {
		func() {
			defer func() {
				if got := recover(); got != nil {
					if !item.abort || got != http.ErrAbortHandler {
						t.Fatal("abort contract changed")
					}
				} else if item.abort {
					t.Fatal("stream abort was swallowed")
				}
			}()
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest("GET", item.path, nil))
			if w.Code != item.status {
				t.Fatal("status changed", w.Code)
			}
		}()
	}
	s := m.snapshot()
	if s.Completed != 3 || s.Active != 0 || s.Aborted != 1 || s.Responses["2xx"] != 1 || s.Responses["4xx"] != 1 || s.Responses["5xx"] != 1 || s.Bytes != 25 {
		t.Fatal("response/abort accounting lost")
	}
	if len(s.DurationBuckets) != 13 || s.DurationBuckets[12].UpperSeconds != nil || s.DurationBuckets[12].Count != 3 {
		t.Fatal("histogram not bounded/cumulative")
	}
	for index := 1; index < len(s.DurationBuckets); index++ {
		if s.DurationBuckets[index].Count < s.DurationBuckets[index-1].Count {
			t.Fatal("histogram is not cumulative")
		}
	}
}

func TestRuntimeMetricsConcurrentInFlightAndSnapshotIsolation(t *testing.T) {
	m := newRequestMetrics()
	const count = 16
	arrived := make(chan struct{}, count)
	release := make(chan struct{})
	r := gin.New()
	r.Use(m.observe, middleware.RecoverHTTP())
	r.GET("/held", func(c *gin.Context) { arrived <- struct{}{}; <-release; c.Status(204) })
	server := httptest.NewTLSServer(r)
	defer server.Close()
	var group sync.WaitGroup
	for range count {
		group.Go(func() {
			response, err := server.Client().Get(server.URL + "/held")
			if err != nil {
				t.Error(err)
				return
			}
			defer response.Body.Close()
			io.Copy(io.Discard, response.Body)
		})
	}
	for range count {
		<-arrived
	}
	before := m.snapshot()
	if before.Active != count || before.Completed != 0 {
		t.Error("in-flight requests missing")
	}
	close(release)
	group.Wait()
	after := m.snapshot()
	if after.Active != 0 || after.Completed != count || after.Responses["2xx"] != count || after.DurationBuckets[12].Count != count {
		t.Fatal("concurrent completions lost")
	}
	after.Responses["2xx"] = 999
	after.DurationBuckets[12].Count = 999
	if next := m.snapshot(); next.Responses["2xx"] != count || next.DurationBuckets[12].Count != count {
		t.Fatal("snapshot mutated live counters")
	}
}
