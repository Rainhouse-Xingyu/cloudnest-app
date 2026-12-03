//go:build integration && aimodel && modelload && (darwin || linux)

package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"cloudenest_go/internal/aiindex"
	"cloudenest_go/internal/app"
	"cloudenest_go/internal/config"
	"cloudenest_go/model"
)

// Functional mixed-load acceptance, not an isolated server benchmark: the TLS
// server and driver share this process; Ollama/MySQL/Redis are external. No
// build, mocked inference, or background indexing runs during generation.
func TestModelTransferConcurrentHTTP2(t *testing.T) {
	if os.Getenv("CLOUDNEST_TEST_AI_MODEL") != "1" {
		t.Fatal("explicit local-model opt-in required")
	}
	output := os.Getenv("CLOUDNEST_TEST_MODEL_LOAD_REPORT")
	if !filepath.IsAbs(output) {
		t.Fatal("set a new absolute CLOUDNEST_TEST_MODEL_LOAD_REPORT")
	}
	receipt, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now()
	completed := false
	report := map[string]any{"schema": 1, "started_utc": started.UTC(), "passed": false, "go_version": runtime.Version(), "scope": "real loopback TLS HTTP/2, two synthetic users, four downloads and actual summary request; server and driver share process", "limits": []string{"Warm newly uploaded files; no cold disk or large-scale throughput claim", "No background index worker in this case", "Peak process RSS includes driver and server; excludes Ollama/MySQL/Redis", "Per-stream rates; no global or cross-instance fairness claim"}}
	defer func() {
		report["passed"], report["seconds"] = completed && !t.Failed(), time.Since(started).Seconds()
		var usage syscall.Rusage
		if syscall.Getrusage(syscall.RUSAGE_SELF, &usage) == nil {
			rss := usage.Maxrss
			if runtime.GOOS == "linux" {
				rss *= 1024
			}
			report["combined_driver_server_peak_rss_bytes"] = rss
		}
		if err := json.NewEncoder(receipt).Encode(report); err != nil {
			t.Error(err)
		}
		if err := receipt.Sync(); err != nil {
			t.Error(err)
		}
		if err := receipt.Close(); err != nil {
			t.Error(err)
		}
	}()
	f := newFixture(t)
	resetRateSettings(t, f)
	rateSetting(t, f, "upload_speed_limit_kbps", "10240")
	rateSetting(t, f, "download_speed_limit_kbps", "2048")
	f.cfg.AIOllamaBaseURL, f.cfg.AITimeoutSec = "http://127.0.0.1:11434", 120
	f.cfg.AIOllamaModel = strings.TrimSpace(os.Getenv("CLOUDNEST_TEST_GENERATION_MODEL"))
	if f.cfg.AIOllamaModel == "" {
		f.cfg.AIOllamaModel = config.DefaultGenerationModel
	}
	provider, err := aiindex.NewOllama(f.cfg.AIOllamaBaseURL, f.cfg.AIOllamaModel)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := provider.Digest(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	report["model"], report["model_digest"] = f.cfg.AIOllamaModel, digest
	f.router = fixtureRouter(app.NewContainer(f.cfg, f.db, f.rdb).NewRouter())
	const fileBytes = 8 << 20
	files := []model.File{}
	hashes := []string{}
	for i, token := range []string{f.alice, f.bob} {
		payload := bytes.Repeat([]byte{byte(0x41 + i)}, fileBytes)
		files = append(files, f.upload(t, token, fmt.Sprintf("mixed-load-%d.bin", i), payload))
		hashes = append(hashes, fmt.Sprintf("%x", sha256.Sum256(payload)))
	}
	source := []byte("CloudNest migration plan: first create a verified backup. Restore it into an isolated database and check file hashes before migration. Preserve historical user files. If validation fails, stop and restore from the verified backup.")
	document := f.upload(t, f.alice, "mixed-load-source.txt", source)
	server := httptest.NewUnstartedServer(f.router)
	server.EnableHTTP2 = true
	server.StartTLS()
	client := server.Client()
	transport := client.Transport.(*http.Transport).Clone()
	transport.ForceAttemptHTTP2, transport.MaxConnsPerHost = true, 1
	client.Transport, client.Timeout = transport, 150*time.Second
	ctx, cancel := context.WithTimeout(t.Context(), 150*time.Second)
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait(); client.CloseIdleConnections(); server.Close() }()
	type result struct {
		Index   int     `json:"index"`
		Bytes   int64   `json:"bytes"`
		SHA256  string  `json:"sha256"`
		Resumed bool    `json:"resumed"`
		Seconds float64 `json:"seconds"`
		Error   string  `json:"error,omitempty"`
	}
	results := make(chan result, 4)
	progress := make(chan error, 4)
	var active atomic.Int32
	var connectionsMu sync.Mutex
	connections := map[string]bool{}
	trace := &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) {
		connectionsMu.Lock()
		connections[info.Conn.LocalAddr().String()+"/"+info.Conn.RemoteAddr().String()] = true
		connectionsMu.Unlock()
	}}
	request := func(ctx context.Context, method, path, token string, body io.Reader) (*http.Response, error) {
		req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), method, server.URL+path, body)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		return client.Do(req)
	}
	for index := 0; index < 4; index++ {
		workers.Add(1)
		go func(index int) {
			defer workers.Done()
			active.Add(1)
			defer active.Add(-1)
			out := result{Index: index}
			begin := time.Now()
			entered := false
			defer func() {
				if !entered {
					progress <- fmt.Errorf("stream %d failed before first bytes", index)
				}
				out.Seconds = time.Since(begin).Seconds()
				results <- out
			}()
			owner := index / 2
			token := []string{f.alice, f.bob}[owner]
			path := fmt.Sprintf("/api/files/%d/download?rate_kbps=512", files[owner].ID)
			first, stopFirst := context.WithCancel(ctx)
			defer stopFirst()
			response, err := request(first, "GET", path, token, nil)
			if err != nil {
				out.Error = "initial transport failed"
				return
			}
			defer response.Body.Close()
			if response.StatusCode != 200 || response.ProtoMajor != 2 {
				out.Error = "initial response status/protocol"
				return
			}
			etag := response.Header.Get("ETag")
			hash := sha256.New()
			n, err := io.CopyN(hash, response.Body, 16<<10)
			out.Bytes += n
			if err != nil {
				out.Error = "first read failed"
				return
			}
			entered = true
			progress <- nil
			if index == 3 {
				n, err = io.CopyN(hash, response.Body, (128<<10)-out.Bytes)
				out.Bytes += n
				response.Body.Close()
				stopFirst()
				if err != nil || etag == "" || strings.HasPrefix(etag, "W/") {
					out.Error = "cancel prefix identity"
					return
				}
				req, _ := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), "GET", server.URL+path, nil)
				req.Header.Set("Authorization", "Bearer "+token)
				req.Header.Set("Range", fmt.Sprintf("bytes=%d-", out.Bytes))
				req.Header.Set("If-Range", etag)
				response, err = client.Do(req)
				if err != nil {
					out.Error = "resume transport failed"
					return
				}
				defer response.Body.Close()
				if response.StatusCode != 206 || response.ProtoMajor != 2 || response.Header.Get("ETag") != etag {
					out.Error = "resume identity/status/protocol"
					return
				}
				out.Resumed = true
			}
			n, err = io.Copy(hash, response.Body)
			out.Bytes += n
			out.SHA256 = fmt.Sprintf("%x", hash.Sum(nil))
			if err != nil || out.Bytes != fileBytes || out.SHA256 != hashes[owner] {
				out.Error = "content length/hash/read failed"
			}
		}(index)
	}
	for range 4 {
		select {
		case err := <-progress:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal("downloads did not start", ctx.Err())
		}
	}
	report["streams_active_at_summary_start"] = active.Load()
	if active.Load() != 4 {
		t.Fatal("downloads not overlapping summary start")
	}
	for _, path := range []string{fmt.Sprintf("/api/files/%d/download", files[0].ID), "/api/ai/summarize"} {
		method, body := "GET", io.Reader(nil)
		if path == "/api/ai/summarize" {
			method = "POST"
			body = strings.NewReader(fmt.Sprintf(`{"file_id":%d}`, document.ID))
		}
		response, err := request(ctx, method, path, f.bob, body)
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
		response.Body.Close()
		if response.StatusCode != 403 {
			t.Fatal("mixed-load cross-user denial failed", response.StatusCode)
		}
	}
	begin := time.Now()
	response, err := request(ctx, "POST", "/api/ai/summarize", f.alice, strings.NewReader(fmt.Sprintf(`{"file_id":%d,"max_points":3}`, document.ID)))
	if err != nil {
		t.Fatal("actual summary transport failed", err)
	}
	var summary struct {
		Item struct {
			FileID         int64 `json:"file_id"`
			Model, Summary string
			Truncated      bool
		}
	}
	err = json.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(&summary)
	response.Body.Close()
	report["summary_seconds"] = time.Since(begin).Seconds()
	if err != nil || response.StatusCode != 200 || response.ProtoMajor != 2 {
		t.Fatal("actual mixed-load summary failed", response.StatusCode, err)
	}
	text := strings.ToLower(summary.Item.Summary)
	if summary.Item.FileID != document.ID || summary.Item.Model != f.cfg.AIOllamaModel || summary.Item.Truncated || !(strings.Contains(text, "backup") || strings.Contains(text, "备份")) || !(strings.Contains(text, "restore") || strings.Contains(text, "恢复") || strings.Contains(text, "还原")) {
		t.Fatal("actual summary lost source/model facts")
	}
	report["summary_sha256"] = fmt.Sprintf("%x", sha256.Sum256([]byte(summary.Item.Summary)))
	all := []result{}
	for range 4 {
		select {
		case out := <-results:
			all = append(all, out)
			if out.Error != "" {
				t.Error(out.Index, out.Error)
			}
		case <-ctx.Done():
			t.Fatal("mixed load did not finish", ctx.Err())
		}
	}
	report["streams"], report["file_bytes"], report["per_stream_kib_s"] = all, fileBytes, 512
	var metadata model.AiMetadata
	if err := f.db.Where("file_id=?", document.ID).First(&metadata).Error; err != nil || metadata.SourceHash != fmt.Sprintf("%x", sha256.Sum256(source)) || metadata.OcrText != string(source) {
		t.Fatal("mixed-load summary source fence", err)
	}
	var count int64
	if err := f.db.Model(&model.AiTask{}).Where("file_id=? AND task_type='document_summary' AND status='success'", document.ID).Count(&count).Error; err != nil || count != 1 {
		t.Fatal("mixed-load summary durable history", err)
	}
	for _, file := range append(files, document) {
		waitNoReadLeases(t, f, *file.StorageID)
	}
	if confirmed, err := provider.Digest(ctx); err != nil || confirmed != digest {
		t.Fatal("model digest changed", err)
	}
	connectionsMu.Lock()
	connectionCount := len(connections)
	connectionsMu.Unlock()
	report["http2_connections_observed"] = connectionCount
	if connectionCount != 1 {
		t.Fatal("mixed workload did not share one HTTP/2 connection", connectionCount)
	}
	completed = true
}
