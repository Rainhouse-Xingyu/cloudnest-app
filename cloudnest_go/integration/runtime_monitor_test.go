//go:build integration

package integration

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type monitorEvent struct {
	Event  string `json:"event"`
	States map[string]struct {
		OK     bool `json:"ok"`
		Status int  `json:"status"`
	} `json:"states"`
	Alerts []struct {
		Component string `json:"component"`
		State     string `json:"state"`
	} `json:"alerts"`
	Active       []string          `json:"active_alerts"`
	Measurements map[string]uint64 `json:"measurements"`
}

func monitorFiles(t *testing.T, server *httptest.Server, token string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	cert := filepath.Join(dir, "ca.pem")
	session := filepath.Join(dir, "session")
	if err := os.WriteFile(cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(session, []byte(token), 0600); err != nil {
		t.Fatal(err)
	}
	return cert, session
}

func TestRuntimeMonitorRealDependencyAndPoolRecovery(t *testing.T) {
	for _, scenario := range []struct {
		name      string
		maximum   int
		component string
	}{{"dependency-unavailable", 1, "ready"}, {"pool-pressure", 2, "mysql_pool"}} {
		t.Run(scenario.name, func(t *testing.T) {
			f := newFixture(t)
			metricsAdmin(t, f)
			server := httptest.NewTLSServer(f.router)
			defer server.Close()
			cert, token := monitorFiles(t, server, f.alice)
			db, err := f.db.DB()
			if err != nil {
				t.Fatal(err)
			}
			prior := db.Stats().MaxOpenConnections
			db.SetMaxOpenConns(scenario.maximum)
			defer db.SetMaxOpenConns(prior)
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, "python3", "../../scripts/monitor-cloudnest.py", server.URL, "--ca-file", cert, "--metrics-token-file", token, "--count", "5", "--interval", "1.1", "--failures", "2", "--mysql-utilization", "0.4")
			output, err := command.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			var stderr bytes.Buffer
			command.Stderr = &stderr
			if err := command.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() { cancel(); command.Wait() }()
			reader := bufio.NewReader(output)
			var release func()
			defer func() {
				if release != nil {
					release()
				}
			}()
			var firing, resolved bool
			for index := 0; index < 5; index++ {
				line, err := reader.ReadBytes('\n')
				if err != nil {
					t.Fatal("monitor did not produce bounded samples")
				}
				if len(line) > 16384 || bytes.Contains(line, []byte(f.alice)) || bytes.Contains(line, []byte(f.cfg.MySQLDSN)) {
					t.Fatal("monitor leaked or exceeded its output contract")
				}
				var event monitorEvent
				if json.Unmarshal(line, &event) != nil || event.Event != "cloudnest_monitor" || !event.States["health"].OK {
					t.Fatal("invalid live observation")
				}
				if index == 0 {
					if !event.States["ready"].OK || !event.States["metrics"].OK || event.Measurements["go_heap_objects_bytes"] == 0 {
						t.Fatal("initial real metrics missing")
					}
					conn, err := db.Conn(t.Context())
					if err != nil {
						t.Fatal(err)
					}
					release = func() { conn.Close() }
				}
				for _, alert := range event.Alerts {
					if alert.Component == scenario.component && alert.State == "firing" {
						if firing {
							t.Fatal("active alert was duplicated")
						}
						firing = true
						if release == nil {
							t.Fatal("fault already released")
						}
						release()
						release = nil
					}
					if alert.Component == scenario.component && alert.State == "resolved" {
						resolved = true
					}
				}
				if index == 4 && (!event.States["ready"].OK || !event.States["metrics"].OK || len(event.Active) != 0) {
					t.Fatal("monitor did not recover after releasing actual SQL connection")
				}
			}
			if err := command.Wait(); err != nil || !firing || !resolved || stderr.Len() != 0 {
				t.Fatal("real threshold/recovery observation failed")
			}
		})
	}
}

func TestRuntimeMonitorRejectsUntrustedTLSAndRedirects(t *testing.T) {
	f := newFixture(t)
	metricsAdmin(t, f)
	server := httptest.NewTLSServer(f.router)
	defer server.Close()
	_, token := monitorFiles(t, server, f.alice)
	// No supplied CA: never silently accept the private test certificate.
	command := exec.CommandContext(t.Context(), "python3", "../../scripts/monitor-cloudnest.py", server.URL, "--metrics-token-file", token, "--count", "1", "--failures", "1")
	var output bytes.Buffer
	command.Stdout = &output
	if err := command.Run(); err == nil {
		t.Fatal("untrusted TLS was accepted")
	}
	if strings.Contains(output.String(), f.alice) {
		t.Fatal("TLS failure disclosed token")
	}
	var event monitorEvent
	if json.Unmarshal(output.Bytes(), &event) != nil || event.States["health"].OK || event.States["metrics"].OK {
		t.Fatal("untrusted TLS not reported")
	}
	var forwarded atomic.Int64
	target := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { forwarded.Add(1); w.WriteHeader(200) }))
	defer target.Close()
	redirect := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/capture", http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	cert, _ := monitorFiles(t, redirect, f.alice)
	command = exec.CommandContext(t.Context(), "python3", "../../scripts/monitor-cloudnest.py", redirect.URL, "--ca-file", cert, "--metrics-token-file", token, "--count", "1", "--failures", "1")
	output.Reset()
	command.Stdout = &output
	if err := command.Run(); err == nil || forwarded.Load() != 0 {
		t.Fatal("monitor followed a credential-bearing redirect")
	}
	if json.Unmarshal(output.Bytes(), &event) != nil || event.States["metrics"].Status != 307 || strings.Contains(output.String(), f.alice) {
		t.Fatal("unsafe redirect reporting")
	}
	// A real heap observation can trigger an explicitly configured low limit;
	// this is alert logic verification, not an OOM or production budget claim.
	cert, _ = monitorFiles(t, server, f.alice)
	command = exec.CommandContext(t.Context(), "python3", "../../scripts/monitor-cloudnest.py", server.URL, "--ca-file", cert, "--metrics-token-file", token, "--count", "1", "--failures", "1", "--heap-limit-bytes", "1")
	output.Reset()
	command.Stdout = &output
	if err := command.Run(); err == nil {
		t.Fatal("actual heap threshold was ignored")
	}
	if json.Unmarshal(output.Bytes(), &event) != nil || !event.States["metrics"].OK {
		t.Fatal("heap alert did not use valid real metrics")
	}
	if !strings.Contains(fmt.Sprint(event.Active), "go_heap") {
		t.Fatal("heap alert missing")
	}
}
