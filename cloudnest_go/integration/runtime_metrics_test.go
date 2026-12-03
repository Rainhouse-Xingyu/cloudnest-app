//go:build integration

package integration

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cloudenest_go/model"
)

func metricsAdmin(t *testing.T, f *fixture) int64 {
	t.Helper()
	role := model.Role{RoleName: "admin"}
	if err := f.db.Where("role_name=?", role.RoleName).FirstOrCreate(&role).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Create(&model.UserRole{UserID: f.aliceID, RoleID: role.ID}).Error; err != nil {
		t.Fatal(err)
	}
	return role.ID
}

func metricsRequest(t *testing.T, server *httptest.Server, token, path string, status int) []byte {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), "GET", server.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal("metrics request failed", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 16385))
	if err != nil || len(body) > 16384 {
		t.Fatal("unbounded or invalid metrics body")
	}
	if response.StatusCode != status {
		t.Fatalf("metrics status=%d want=%d", response.StatusCode, status)
	}
	if path == "/api/admin/metrics" && response.Header.Get("Cache-Control") != "no-store" {
		t.Fatal("metrics response must not be cached")
	}
	return body
}

func TestRuntimeMetricsAuthenticationAndRedaction(t *testing.T) {
	f := newFixture(t)
	roleID := metricsAdmin(t, f)
	server := httptest.NewTLSServer(f.router)
	defer server.Close()
	metricsRequest(t, server, "", "/api/admin/metrics", 401)
	metricsRequest(t, server, f.bob, "/api/admin/metrics", 403)
	// A custom path grant must not bypass the current administrator role.
	if err := f.db.Create(&model.UserPathPermission{UserID: f.bobID, Method: "GET", Path: "/api/admin/metrics"}).Error; err != nil {
		t.Fatal(err)
	}
	metricsRequest(t, server, f.bob, "/api/admin/metrics", 403)
	canary := fmt.Sprintf("unregistered-private-metrics-%d", f.aliceID)
	metricsRequest(t, server, f.alice, "/"+canary, 404)
	body := metricsRequest(t, server, f.alice, "/api/admin/metrics", 200)
	for _, secret := range []string{canary, f.alice, f.bob, f.cfg.JWTSecret, f.cfg.MySQLDSN, f.cfg.DataDir} {
		if strings.Contains(string(body), secret) {
			t.Fatal("runtime metrics disclosed request/configuration data")
		}
	}
	var snapshot struct {
		Version int    `json:"version"`
		Started string `json:"instance_started_at"`
		HTTP    struct {
			Completed uint64            `json:"completed_requests"`
			Active    int64             `json:"in_flight"`
			Classes   map[string]uint64 `json:"responses"`
		} `json:"http"`
		Runtime struct {
			Goroutines uint64 `json:"goroutines"`
			Heap       uint64 `json:"heap_objects_bytes"`
		} `json:"runtime"`
		MySQL struct {
			Available bool `json:"available"`
			Open      int  `json:"open_connections"`
		} `json:"mysql"`
		Redis struct {
			Available bool   `json:"available"`
			Total     uint32 `json:"total_connections"`
		} `json:"redis"`
	}
	if err := json.Unmarshal(body, &snapshot); err != nil {
		t.Fatal("invalid metrics JSON")
	}
	if snapshot.Version != 1 || snapshot.HTTP.Completed < 4 || snapshot.HTTP.Active != 1 || len(snapshot.HTTP.Classes) != 6 || snapshot.HTTP.Classes["4xx"] < 4 || snapshot.Runtime.Goroutines == 0 || snapshot.Runtime.Heap == 0 || !snapshot.MySQL.Available || snapshot.MySQL.Open == 0 || !snapshot.Redis.Available || snapshot.Redis.Total == 0 {
		t.Fatal("missing actual runtime/pool/request observations")
	}
	if _, err := time.Parse(time.RFC3339Nano, snapshot.Started); err != nil || !strings.HasSuffix(snapshot.Started, "Z") {
		t.Fatal("missing UTC counter epoch")
	}
	if err := f.db.Where("user_id=? AND role_id=?", f.aliceID, roleID).Delete(&model.UserRole{}).Error; err != nil {
		t.Fatal(err)
	}
	metricsRequest(t, server, f.alice, "/api/admin/metrics", 403)
}

func TestRuntimeMetricsAuthenticationPoolWaitIsBounded(t *testing.T) {
	f := newFixture(t)
	metricsAdmin(t, f)
	server := httptest.NewTLSServer(f.router)
	defer server.Close()
	metricsRequest(t, server, f.alice, "/api/admin/metrics", 200)
	db, err := f.db.DB()
	if err != nil {
		t.Fatal(err)
	}
	previous := db.Stats().MaxOpenConnections
	db.SetMaxOpenConns(1)
	defer db.SetMaxOpenConns(previous)
	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	server.Client().Timeout = 2 * time.Second
	before := db.Stats().WaitCount
	start := time.Now()
	metricsRequest(t, server, f.alice, "/api/admin/metrics", 503)
	if time.Since(start) > 1200*time.Millisecond || db.Stats().WaitCount <= before {
		t.Fatal("metrics authentication did not respect its actual pool wait budget")
	}
}
