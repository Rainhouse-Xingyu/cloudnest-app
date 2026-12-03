package app

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"cloudenest_go/internal/config"
	"github.com/gin-gonic/gin"
)

type accessCapture struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (b *accessCapture) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.Write(p)
}

func (b *accessCapture) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.b.String()
}

func TestAccessLogRealTLSExcludesRawRequestSecrets(t *testing.T) {
	gin.SetMode(gin.TestMode)
	var capture accessCapture
	old := gin.DefaultWriter
	gin.DefaultWriter = &capture
	router := NewContainer(config.Config{}, nil, nil).NewRouter()
	gin.DefaultWriter = old
	server := httptest.NewTLSServer(router)
	defer server.Close()
	const canary = "synthetic-path-secret-do-not-log"
	cases := []struct {
		method, path, route string
		status              int
	}{
		{"GET", "/healthz?private=" + canary, "/healthz", 200},
		{"GET", "/missing/" + canary, "unmatched", 404},
		{"GET", "/api/public/shares/" + canary + "/unknown", "unmatched", 404},
		{"POST", "/api/frp/commands/" + canary + "/result", "/api/frp/commands/:command_id/result", 401},
		{"GET", "/api/files/" + canary + "/download", "/api/files/:id/download", 401},
		{canary, "/missing", "unmatched", 404},
	}
	bytesReceived := make([]int64, 0, len(cases))
	for _, tc := range cases {
		request, err := http.NewRequestWithContext(t.Context(), tc.method, server.URL+tc.path, strings.NewReader(canary))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Cookie", "private="+canary)
		request.Header.Set("X-Request-ID", canary)
		request.Header.Set("User-Agent", canary)
		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		n, err := io.Copy(io.Discard, response.Body)
		response.Body.Close()
		if err != nil || response.StatusCode != tc.status {
			t.Fatal("unexpected real HTTP response", response.StatusCode, tc.status, err)
		}
		if tc.status == 404 && (n != int64(len("404 page not found")) || response.Header.Get("Content-Type") != "text/plain") {
			t.Fatal("default 404 representation changed")
		}
		bytesReceived = append(bytesReceived, n)
	}
	output := capture.String()
	if strings.Contains(output, canary) {
		t.Fatal("raw request path/method or request secrets leaked into access log")
	}
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) != len(cases) {
		t.Fatal("missing or multiline access records", len(lines))
	}
	for index, line := range lines {
		var record struct {
			Version       int     `json:"version"`
			Event         string  `json:"event"`
			Time          string  `json:"time_utc"`
			Method        string  `json:"method"`
			Route         string  `json:"route"`
			Status        int     `json:"status"`
			LatencyMillis float64 `json:"latency_ms"`
			ResponseBytes int     `json:"response_bytes"`
		}
		decoder := json.NewDecoder(strings.NewReader(line))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&record); err != nil {
			t.Fatal("invalid bounded JSON access record", err)
		}
		method := cases[index].method
		if method == canary {
			method = "OTHER"
		}
		stamp, err := time.Parse(time.RFC3339Nano, record.Time)
		if err != nil || !strings.HasSuffix(record.Time, "Z") || time.Since(stamp).Abs() > time.Minute {
			t.Fatal("access time must be current UTC", err)
		}
		if int64(record.ResponseBytes) != bytesReceived[index] {
			t.Fatalf("response byte count differs at case %d: log=%d received=%d", index, record.ResponseBytes, bytesReceived[index])
		}
		if record.Version != 1 || record.Event != "http_access" || record.Method != method || record.Route != cases[index].route || record.Status != cases[index].status || record.LatencyMillis < 0 {
			t.Fatal("access record lost operational fields", index)
		}
	}
}
