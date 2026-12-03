//go:build integration

package integration

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"cloudenest_go/internal/aiindex"
	"cloudenest_go/internal/blob"
	"cloudenest_go/internal/indexqueue"
	"cloudenest_go/model"
)

type heldVerificationWriter struct {
	ctx     context.Context
	entered chan<- struct{}
	release <-chan struct{}
	once    sync.Once
	data    bytes.Buffer
}

func TestVerificationAdmissionAIFailuresRemainRetryableAndUnpublished(t *testing.T) {
	f := newFixture(t)
	resetRateSettings(t, f)
	payload := []byte("private summary source")
	file := f.upload(t, f.alice, "admission-summary.txt", payload)
	var pixels bytes.Buffer
	if err := png.Encode(&pixels, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	photo := f.upload(t, f.alice, "admission-ocr.png", pixels.Bytes())
	var object model.Storage
	if err := f.db.First(&object, *file.StorageID).Error; err != nil {
		t.Fatal(err)
	}
	var beforeTasks, beforeMetadata int64
	if err := f.db.Model(&model.AiTask{}).Count(&beforeTasks).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Model(&model.AiMetadata{}).Count(&beforeMetadata).Error; err != nil {
		t.Fatal(err)
	}
	finish := holdVerificationCopies(t, f, object, payload)
	h := newMetadataHTTP(t, f)
	for _, test := range []struct {
		path string
		id   int64
	}{{"/api/ai/summarize", file.ID}, {"/api/ai/ocr", photo.ID}} {
		t.Run(test.path, func(t *testing.T) {
			r := h.request("POST", test.path, f.alice, map[string]any{"file_id": test.id})
			if r.err != nil || r.status != 503 || r.header.Get("Retry-After") != "1" || !bytes.Contains(r.body, []byte("content verification busy")) {
				t.Fatalf("busy content misreported as corruption/permanent failure: status=%d error=%v body=%s", r.status, r.err, r.body)
			}
		})
	}
	ctx, scope := blob.NewManager(f.db).Begin(t.Context())
	commit, err := aiindex.NewProcessor(f.db, nil).Process(ctx, model.AIIndexJob{FileID: file.ID, Pipeline: indexqueue.Pipeline, SourceHash: object.FileHash})
	closeErr := scope.Close()
	var failure *indexqueue.Failure
	if closeErr != nil || commit != nil || !errors.As(err, &failure) || !failure.Retryable || failure.Code != "extraction_busy" {
		t.Errorf("transient verification exhausted indexing permanently: failure=%+v err=%v close=%v", failure, err, closeErr)
	}
	finish()
	var afterTasks, afterMetadata int64
	if err := f.db.Model(&model.AiTask{}).Count(&afterTasks).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Model(&model.AiMetadata{}).Count(&afterMetadata).Error; err != nil {
		t.Fatal(err)
	}
	if beforeTasks != afterTasks || beforeMetadata != afterMetadata {
		t.Fatal("busy AI operation published state", beforeTasks, afterTasks, beforeMetadata, afterMetadata)
	}
}

func (w *heldVerificationWriter) Write(p []byte) (int, error) {
	w.once.Do(func() { w.entered <- struct{}{} })
	select {
	case <-w.ctx.Done():
		return 0, w.ctx.Err()
	case <-w.release:
		return w.data.Write(p)
	}
}

func holdVerificationCopies(t *testing.T, f *fixture, object model.Storage, payload []byte) func() {
	t.Helper()
	// Test.Context is canceled before Cleanup. These copies must instead join
	// after unblocking even when the request assertion fails, without adding
	// unrelated cancellation failures to the baseline evidence.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	entered, release := make(chan struct{}, 2), make(chan struct{})
	results := make(chan error, 2)
	var once sync.Once
	finish := func() {
		once.Do(func() {
			close(release)
			defer cancel()
			for range 2 {
				if err := <-results; err != nil {
					t.Error(err)
				}
			}
		})
	}
	t.Cleanup(finish)
	for range 2 {
		go func() {
			readCtx, scope := blob.NewManager(f.db).Begin(ctx)
			writer := &heldVerificationWriter{ctx: readCtx, entered: entered, release: release}
			n, err := blob.CopyPinnedStorage(readCtx, writer, object)
			if err == nil && (n != int64(len(payload)) || !bytes.Equal(writer.data.Bytes(), payload)) {
				err = fmt.Errorf("verified copy changed bytes/count")
			}
			closeErr := scope.Close()
			if err == nil {
				err = closeErr
			}
			results <- err
		}()
	}
	for range 2 {
		select {
		case <-entered:
		case <-ctx.Done():
			t.Fatal("source copies did not enter IO", ctx.Err())
		}
	}
	return finish
}

// Two real source-copy/verification operations remain in IO, rather than
// merely reserving synthetic permits. A direct TLS Range request must share
// their process budget and fail before any content identity/body is emitted.
func TestVerificationAdmissionSharedByArchiveCopiesAndTLSDownload(t *testing.T) {
	f := newFixture(t)
	resetRateSettings(t, f)
	payload := bytes.Repeat([]byte("verified-io-"), 4096)
	file := f.upload(t, f.alice, "verification-source.bin", payload)
	var object model.Storage
	if err := f.db.First(&object, *file.StorageID).Error; err != nil {
		t.Fatal(err)
	}
	finish := holdVerificationCopies(t, f, object, payload)
	h := newMetadataHTTP(t, f)
	start := time.Now()
	r := h.request("GET", fmt.Sprintf("/api/files/%d/download", file.ID), f.alice, nil, map[string]string{"Range": "bytes=0-7"})
	if r.err != nil {
		t.Fatal(r.err)
	}
	if r.status != 503 || r.header.Get("ETag") != "" || r.header.Get("Repr-Digest") != "" || bytes.Equal(r.body, payload[:8]) {
		t.Fatalf("unbounded third source verification: status=%d identity=%q body=%q elapsed=%s", r.status, r.header.Get("ETag"), r.body, time.Since(start))
	}
	if r.header.Get("Retry-After") != "1" || time.Since(start) < time.Second || time.Since(start) > 3*time.Second {
		t.Fatal("verification wait/retry contract", time.Since(start), r.header)
	}
	// Authorization still precedes queue admission and must not disclose data.
	h.call("GET", fmt.Sprintf("/api/files/%d/download", file.ID), f.bob, nil, 403)
	finish()
	// A released verifier must return the original digest/Range, not an error
	// receipt or cached synthetic payload.
	r = h.request("GET", fmt.Sprintf("/api/files/%d/download", file.ID), f.alice, nil, map[string]string{"Range": "bytes=0-7"})
	if r.err != nil || r.status != 206 || !bytes.Equal(r.body, payload[:8]) || r.header.Get("ETag") != fmt.Sprintf(`"sha256-%s"`, object.FileHash) {
		t.Fatal("capacity did not recover", r.status, r.err)
	}
}

func TestVerificationAdmissionHTTP2ConditionalAndCancellationReleaseLeases(t *testing.T) {
	f := newFixture(t)
	resetRateSettings(t, f)
	payload := []byte("HTTP2 verification source")
	file := f.upload(t, f.alice, "http2-source.txt", payload)
	var object model.Storage
	if err := f.db.First(&object, *file.StorageID).Error; err != nil {
		t.Fatal(err)
	}
	finish := holdVerificationCopies(t, f, object, payload)
	s := httptest.NewUnstartedServer(f.router)
	s.EnableHTTP2 = true
	s.StartTLS()
	t.Cleanup(s.Close)
	client := s.Client()
	client.Timeout = 5 * time.Second
	path := s.URL + fmt.Sprintf("/api/files/%d/download", file.ID)
	request, err := http.NewRequestWithContext(t.Context(), "GET", path, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+f.alice)
	request.Header.Set("If-None-Match", fmt.Sprintf(`"sha256-%s"`, object.FileHash))
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	data, readErr := io.ReadAll(response.Body)
	response.Body.Close()
	if readErr != nil || response.ProtoMajor != 2 || response.StatusCode != 503 || response.Header.Get("ETag") != "" || response.Header.Get("Retry-After") != "1" || bytes.Equal(data, payload) {
		t.Fatal("conditional bypassed verification", response.StatusCode, response.Proto, readErr)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	request, err = http.NewRequestWithContext(ctx, "GET", path, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+f.alice)
	done := make(chan error, 1)
	go func() {
		r, e := client.Do(request)
		if r != nil {
			r.Body.Close()
		}
		done <- e
	}()
	deadline := time.Now().Add(time.Second)
	for {
		var n int64
		if err := f.db.Model(&model.StorageReadLease{}).Where("storage_id=?", object.ID).Count(&n).Error; err != nil {
			t.Fatal(err)
		}
		if n == 3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("queued request never pinned source: leases=%d", n)
		}
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("canceled request succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("canceled HTTP2 waiter stranded")
	}
	deadline = time.Now().Add(time.Second)
	for {
		var n int64
		if err := f.db.Model(&model.StorageReadLease{}).Where("storage_id=?", object.ID).Count(&n).Error; err != nil {
			t.Fatal(err)
		}
		if n == 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("canceled verifier leaked read lease: %d", n)
		}
		time.Sleep(time.Millisecond)
	}
	finish()
	request, err = http.NewRequestWithContext(t.Context(), "GET", path, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+f.alice)
	response, err = client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	data, readErr = io.ReadAll(response.Body)
	response.Body.Close()
	if readErr != nil || response.ProtoMajor != 2 || response.StatusCode != 200 || !bytes.Equal(data, payload) {
		t.Fatal("HTTP2 connection/permit failed to recover", response.StatusCode, readErr)
	}
}

func TestVerificationAdmissionDownloadFamiliesDoNotSpendPublicReceipt(t *testing.T) {
	f := newFixture(t)
	resetRateSettings(t, f)
	payload := []byte("private guarded preview")
	file := f.upload(t, f.alice, "guarded.txt", payload)
	folder := fixtureFolder(t, f, f.alice, "guarded folder", 0)
	f.json(t, "POST", "/api/files/move", f.alice, map[string]any{"file_ids": []int64{file.ID}, "target_parent_id": folder.ID}, 200)
	var share struct {
		Code string `json:"share_code"`
	}
	decode(t, f.json(t, "POST", fmt.Sprintf("/api/files/%d/share", file.ID), f.alice, map[string]any{"max_downloads": 1}, 200), &share)
	var object model.Storage
	if err := f.db.First(&object, *file.StorageID).Error; err != nil {
		t.Fatal(err)
	}
	finish := holdVerificationCopies(t, f, object, payload)
	h := newMetadataHTTP(t, f)
	for _, test := range []struct{ path, token string }{
		{fmt.Sprintf("/api/files/%d/preview", file.ID), f.alice},
		{fmt.Sprintf("/api/files/%d/versions/1/download", file.ID), f.alice},
		{fmt.Sprintf("/api/files/%d/download-zip", folder.ID), f.alice},
		{"/api/public/shares/" + share.Code + "/download", ""},
	} {
		r := h.request("GET", test.path, test.token, nil)
		if r.err != nil || r.status != 503 || r.header.Get("Retry-After") != "1" || r.header.Get("ETag") != "" || bytes.HasPrefix(r.body, []byte("PK")) {
			t.Fatalf("download family escaped verification queue: %s status=%d err=%v body=%q", test.path, r.status, r.err, r.body)
		}
	}
	var saved model.Share
	if err := f.db.Where("share_code=?", share.Code).First(&saved).Error; err != nil {
		t.Fatal(err)
	}
	if saved.DownloadCount != 0 {
		t.Fatal("refused public download spent receipt", saved.DownloadCount)
	}
	finish()
	r := h.request("GET", "/api/public/shares/"+share.Code+"/download", "", nil)
	if r.err != nil || r.status != 200 || !bytes.Equal(r.body, payload) {
		t.Fatal("public download did not recover", r.status, r.err)
	}
	if err := f.db.First(&saved, saved.ID).Error; err != nil {
		t.Fatal(err)
	}
	if saved.DownloadCount != 1 {
		t.Fatal("successful public receipt not spent exactly once", saved.DownloadCount)
	}
}
