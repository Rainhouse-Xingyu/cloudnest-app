//go:build integration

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
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"cloudenest_go/model"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type copyExecutionSQL struct {
	logger.Interface
	mu                                  sync.Mutex
	total, children, nsInsert, nsSelect int
}

type copyPhaseKey struct{}
type heldCopySQL struct {
	logger.Interface
	once    sync.Once
	held    chan struct{}
	release chan struct{}
}

func (l *heldCopySQL) LogMode(level logger.LogLevel) logger.Interface {
	l.Interface = l.Interface.LogMode(level)
	return l
}
func (l *heldCopySQL) Trace(ctx context.Context, start time.Time, fc func() (string, int64), err error) {
	s, rows := fc()
	lower := strings.ToLower(s)
	if err == nil && ctx.Value(copyPhaseKey{}) == "copy" && strings.Contains(lower, "from `file`") && strings.Contains(lower, "id in") && strings.Contains(lower, "for update") {
		l.once.Do(func() {
			close(l.held)
			select {
			case <-l.release:
			case <-ctx.Done():
			}
		})
	}
	l.Interface.Trace(ctx, start, func() (string, int64) { return s, rows }, err)
}

func TestCopyLockedSnapshotSerializesWithNewPrivateChild(t *testing.T) {
	f := newFixture(t)
	source := fixtureFolder(t, f, f.alice, "SnapshotCopy", 0)
	target := fixtureFolder(t, f, f.alice, "SnapshotTarget", 0)
	fixtureFolder(t, f, f.alice, "Before", source.ID)
	if err := f.db.Create(&model.FilePermission{FileID: source.ID, UserID: f.bobID, Permission: "write"}).Error; err != nil {
		t.Fatal(err)
	}
	before := copiedTreeRows(t, f, source.ID)
	original := f.db.Logger
	hold := &heldCopySQL{Interface: original, held: make(chan struct{}), release: make(chan struct{})}
	f.db.Logger = hold
	defer func() { f.db.Logger = original }()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		phase := "writer"
		if r.URL.Path == "/api/files/copy" {
			phase = "copy"
		}
		f.router.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), copyPhaseKey{}, phase)))
	}))
	defer server.Close()
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(hold.release) }) }
	defer release()
	writerAtNamespace := make(chan struct{})
	var writerOnce sync.Once
	const callback = "test:copy-writer-namespace"
	if err := f.db.Callback().Create().Before("gorm:create").Register(callback, func(tx *gorm.DB) {
		if tx.Statement.Context.Value(copyPhaseKey{}) == "writer" && tx.Statement.Table == "file_namespace" {
			writerOnce.Do(func() { close(writerAtNamespace) })
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.db.Callback().Create().Remove(callback) })
	type result struct {
		status int
		body   []byte
		err    error
	}
	call := func(path, token, body string) result {
		request, err := http.NewRequestWithContext(t.Context(), "POST", server.URL+path, strings.NewReader(body))
		if err != nil {
			return result{err: err}
		}
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Content-Type", "application/json")
		response, err := server.Client().Do(request)
		if err != nil {
			return result{err: err}
		}
		raw, err := io.ReadAll(response.Body)
		response.Body.Close()
		return result{response.StatusCode, raw, err}
	}
	copied := make(chan result, 1)
	go func() {
		copied <- call("/api/files/copy", f.alice, fmt.Sprintf(`{"file_ids":[%d],"target_parent_id":%d}`, source.ID, target.ID))
	}()
	select {
	case <-hold.held:
	case <-time.After(5 * time.Second):
		t.Fatal("actual copy did not reach locked SQL snapshot")
	}
	written := make(chan result, 1)
	go func() {
		written <- call("/api/files/folders", f.bob, fmt.Sprintf(`{"name":"LaterPrivate","parent_id":%d}`, source.ID))
	}()
	select {
	case <-writerAtNamespace:
	case <-time.After(5 * time.Second):
		t.Fatal("actual child creation did not reach namespace acquisition")
	}
	select {
	case got := <-written:
		t.Fatal("child creation completed before copy released source", got.status, got.err)
	case <-time.After(100 * time.Millisecond):
	}
	release()
	var first, second result
	select {
	case first = <-copied:
	case <-time.After(5 * time.Second):
		t.Fatal("copy did not finish after release")
	}
	select {
	case second = <-written:
	case <-time.After(5 * time.Second):
		t.Fatal("child did not finish after copy")
	}
	if first.err != nil || second.err != nil || first.status != 200 || second.status != 200 {
		t.Fatal("serialized operations failed", first.status, second.status, first.err, second.err)
	}
	var body struct {
		IDs []int64 `json:"new_ids"`
	}
	if err := json.Unmarshal(first.body, &body); err != nil || len(body.IDs) != 1 {
		t.Fatal("missing copy receipt", err)
	}
	if !reflect.DeepEqual(copiedTreePaths(t, before, source.ID), copiedTreePaths(t, copiedTreeRows(t, f, body.IDs[0]), body.IDs[0])) {
		t.Fatal("copy included a later private child or lost original content")
	}
	var later model.File
	if err := f.db.First(&later, "parent_id=? AND filename=?", source.ID, "LaterPrivate").Error; err != nil || later.UserID != f.bobID {
		t.Fatal("serialized writer result missing", err)
	}
	f.json(t, "POST", "/api/files/copy", f.alice, map[string]any{"file_ids": []int64{source.ID}, "target_parent_id": target.ID}, 403)
	var count int64
	if err := f.db.Model(&model.File{}).Where("parent_id=?", target.ID).Count(&count).Error; err != nil || count != 1 {
		t.Fatal("unauthorized later copy published a partial root", count, err)
	}
}

func (l *copyExecutionSQL) LogMode(level logger.LogLevel) logger.Interface {
	l.Interface = l.Interface.LogMode(level)
	return l
}
func (l *copyExecutionSQL) Trace(ctx context.Context, start time.Time, fc func() (string, int64), err error) {
	s, rows := fc()
	lower := strings.ToLower(s)
	l.mu.Lock()
	l.total++
	if strings.Contains(lower, "from `file` where parent_id") && strings.HasPrefix(lower, "select *") {
		l.children++
	}
	if strings.HasPrefix(lower, "insert into `file_namespace`") {
		l.nsInsert++
	}
	if strings.Contains(lower, "from `file_namespace`") {
		l.nsSelect++
	}
	l.mu.Unlock()
	l.Interface.Trace(ctx, start, func() (string, int64) { return s, rows }, err)
}

func copiedTreeRows(t *testing.T, f *fixture, root int64) []model.File {
	t.Helper()
	var rows []model.File
	if err := f.db.Raw(`WITH RECURSIVE copied AS (SELECT * FROM file WHERE id=? UNION ALL SELECT f.* FROM file f JOIN copied p ON f.parent_id=p.id) SELECT * FROM copied ORDER BY id`, root).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	return rows
}

func copiedTreePaths(t *testing.T, rows []model.File, root int64) map[string]string {
	t.Helper()
	byID := map[int64]model.File{}
	for _, row := range rows {
		byID[row.ID] = row
	}
	result := map[string]string{}
	for _, row := range rows {
		path := ""
		cursor := row
		seen := map[int64]bool{}
		for cursor.ID != root {
			if seen[cursor.ID] || len(seen) >= 256 {
				t.Fatal("copied path has cycle/depth overflow")
			}
			seen[cursor.ID] = true
			path = "/" + cursor.Filename + path
			parent, ok := byID[cursor.ParentID]
			if !ok {
				t.Fatal("copied path missing parent")
			}
			cursor = parent
		}
		storage := int64(0)
		if row.StorageID != nil {
			storage = *row.StorageID
		}
		workspace := int64(0)
		if row.WorkspaceID != nil {
			workspace = *row.WorkspaceID
		}
		value := fmt.Sprintf("%s|%d|%d|%s|%d|%d|%d|%d|%d", row.Filename, row.UserID, row.IsFolder, row.FileType, row.Size, storage, workspace, row.CurrentVersion, row.IsDeleted)
		if _, exists := result[path]; exists {
			t.Fatal("duplicate relative copied path")
		}
		result[path] = value
	}
	return result
}

func TestWideFolderCopyPreservesTreeAndBoundsExecutionQueries(t *testing.T) {
	f := newFixture(t)
	root := fixtureFolder(t, f, f.alice, "copy-source", 0)
	target := fixtureFolder(t, f, f.alice, "copy-target", 0)
	var leaf model.File
	for branch := 0; branch < 16; branch++ {
		parent := fixtureFolder(t, f, f.alice, fmt.Sprintf("branch-%02d", branch), root.ID)
		for index := 0; index < 16; index++ {
			leaf = fixtureFolder(t, f, f.alice, fmt.Sprintf("leaf-%02d", index), parent.ID)
		}
	}
	payload := bytes.Repeat([]byte("copy actual bytes"), 512)
	source := f.uploadTo(t, f.alice, "Payload.bin", payload, leaf.ID)
	before := copiedTreeRows(t, f, root.ID)
	server := httptest.NewTLSServer(f.router)
	defer server.Close()
	original := f.db.Logger
	observer := &copyExecutionSQL{Interface: original}
	f.db.Logger = observer
	defer func() { f.db.Logger = original }()
	request, err := http.NewRequestWithContext(t.Context(), "POST", server.URL+"/api/files/copy", strings.NewReader(fmt.Sprintf(`{"file_ids":[%d],"target_parent_id":%d}`, root.ID, target.ID)))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+f.alice)
	request.Header.Set("Content-Type", "application/json")
	start := time.Now()
	response, err := server.Client().Do(request)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		IDs []int64 `json:"new_ids"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		response.Body.Close()
		t.Fatal(err)
	}
	response.Body.Close()
	elapsed := time.Since(start)
	f.db.Logger = original
	if response.StatusCode != 200 || len(body.IDs) != 1 {
		t.Fatal("actual TLS copy failed", response.StatusCode)
	}
	if !reflect.DeepEqual(before, copiedTreeRows(t, f, root.ID)) {
		t.Fatal("copy modified original tree metadata")
	}
	after := copiedTreeRows(t, f, body.IDs[0])
	if len(after) != 274 || !reflect.DeepEqual(copiedTreePaths(t, before, root.ID), copiedTreePaths(t, after, body.IDs[0])) {
		t.Fatal("copied relative paths/metadata/content references changed")
	}
	var cloned model.File
	for _, row := range after {
		if row.ID == body.IDs[0] && row.ParentID != target.ID {
			t.Fatal("copied root in wrong destination")
		}
		if row.IsFolder == 0 {
			cloned = row
		}
	}
	if cloned.ID <= 0 || cloned.ID == source.ID {
		t.Fatal("copy reused original identity")
	}
	for _, entry := range []struct {
		token  string
		status int
	}{{f.alice, 200}, {f.bob, 403}} {
		get, err := http.NewRequestWithContext(t.Context(), "GET", fmt.Sprintf("%s/api/files/%d/download", server.URL, cloned.ID), nil)
		if err != nil {
			t.Fatal(err)
		}
		get.Header.Set("Authorization", "Bearer "+entry.token)
		stream, err := server.Client().Do(get)
		if err != nil {
			t.Fatal(err)
		}
		data, readErr := io.ReadAll(stream.Body)
		stream.Body.Close()
		if readErr != nil || stream.StatusCode != entry.status {
			t.Fatal("copy current access failed", stream.StatusCode, readErr)
		}
		if entry.status == 200 && sha256.Sum256(data) != sha256.Sum256(payload) {
			t.Fatal("copied actual TLS bytes changed")
		}
	}
	var job model.AIIndexJob
	if err := f.db.First(&job, "file_id=?", cloned.ID).Error; err != nil || job.Generation != 1 || job.Status != "queued" {
		t.Fatal("copy did not retain index scheduling", err)
	}
	var versions int64
	if err := f.db.Model(&model.FileVersion{}).Where("file_id=?", cloned.ID).Count(&versions).Error; err != nil || versions != 1 {
		t.Fatal("copy did not retain one initial version", versions, err)
	}
	observer.mu.Lock()
	total, children, nsInsert, nsSelect := observer.total, observer.children, observer.nsInsert, observer.nsSelect
	observer.mu.Unlock()
	t.Logf("actual TLS copy rows=%d, elapsed=%s, statements=%d, child SELECTs=%d, namespace INSERT/SELECT=%d/%d", len(after), elapsed, total, children, nsInsert, nsSelect)
	if total == 0 || children == 0 || nsInsert == 0 || nsSelect == 0 {
		t.Fatal("real SQL observer saw no copy work")
	}
	if children > 12 || nsInsert > 4 || nsSelect > 4 || total > 2*len(after)+128 {
		t.Fatal("copy still repeats per-node traversal/namespace round trips")
	}
}

func TestCopyConcurrentActorsAllocateUniqueTargetNames(t *testing.T) {
	f := newFixture(t)
	source := fixtureFolder(t, f, f.alice, "ConcurrentCopy", 0)
	target := fixtureFolder(t, f, f.alice, "ConcurrentTarget", 0)
	for _, grant := range []model.FilePermission{{FileID: source.ID, UserID: f.bobID, Permission: "read"}, {FileID: target.ID, UserID: f.bobID, Permission: "write"}} {
		if err := f.db.Create(&grant).Error; err != nil {
			t.Fatal(err)
		}
	}
	server := httptest.NewTLSServer(f.router)
	defer server.Close()
	start := make(chan struct{})
	out := make(chan error, 6)
	var wg sync.WaitGroup
	for index := 0; index < 6; index++ {
		token := f.alice
		if index%2 != 0 {
			token = f.bob
		}
		wg.Add(1)
		go func(token string) {
			defer wg.Done()
			<-start
			req, err := http.NewRequestWithContext(t.Context(), "POST", server.URL+"/api/files/copy", strings.NewReader(fmt.Sprintf(`{"file_ids":[%d],"target_parent_id":%d}`, source.ID, target.ID)))
			if err != nil {
				out <- err
				return
			}
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			resp, err := server.Client().Do(req)
			if err != nil {
				out <- err
				return
			}
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			if resp.StatusCode != 200 {
				out <- fmt.Errorf("copy status %d", resp.StatusCode)
				return
			}
			out <- nil
		}(token)
	}
	close(start)
	wg.Wait()
	close(out)
	for err := range out {
		if err != nil {
			t.Fatal(err)
		}
	}
	var rows []model.File
	if err := f.db.Where("parent_id=?", target.ID).Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	owners := map[int64]int{}
	for _, row := range rows {
		if names[row.Filename] || row.IsFolder != 1 {
			t.Fatal("concurrent copies collided")
		}
		names[row.Filename] = true
		owners[row.UserID]++
	}
	if len(rows) != 6 || owners[f.aliceID] != 3 || owners[f.bobID] != 3 {
		t.Fatal("concurrent cross-actor copy lost results", len(rows), owners)
	}
}

func TestCopyExecutionAuditFailureRollsBackAllMetadata(t *testing.T) {
	f := newFixture(t)
	root := fixtureFolder(t, f, f.alice, "AuditCopySource", 0)
	target := fixtureFolder(t, f, f.alice, "AuditCopyTarget", 0)
	for i := 0; i < 5; i++ {
		fixtureFolder(t, f, f.alice, fmt.Sprintf("child-%d", i), root.ID)
	}
	f.uploadTo(t, f.alice, "Actual.txt", []byte("copy audit rollback content"), root.ID)
	snapshot := func() map[string]int64 {
		result := map[string]int64{}
		for _, table := range []string{"file", "file_namespace", "file_version", "ai_index_job", "operation_log"} {
			var count int64
			if err := f.db.Table(table).Count(&count).Error; err != nil {
				t.Fatal(err)
			}
			result[table] = count
		}
		return result
	}
	before := snapshot()
	tree := copiedTreeRows(t, f, root.ID)
	if err := f.db.Exec(`CREATE TRIGGER cn_copy_test_refusal BEFORE INSERT ON operation_log FOR EACH ROW BEGIN IF NEW.action='copy' THEN SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='isolated copy audit refusal'; END IF; END`).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.db.Exec("DROP TRIGGER IF EXISTS cn_copy_test_refusal") })
	f.json(t, "POST", "/api/files/copy", f.alice, map[string]any{"file_ids": []int64{root.ID}, "target_parent_id": target.ID}, 500)
	if !reflect.DeepEqual(before, snapshot()) || !reflect.DeepEqual(tree, copiedTreeRows(t, f, root.ID)) {
		t.Fatal("audit failure retained partial files, namespaces, versions, jobs, or audit")
	}
}
