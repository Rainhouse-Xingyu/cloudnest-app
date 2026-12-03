//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"cloudenest_go/internal/service/contract"
	storageMysql "cloudenest_go/internal/storage/mysql"
	"cloudenest_go/model"
	"gorm.io/gorm"
)

var metadataQuantityKeys = []string{"storage_max_file_entries", "storage_max_file_versions", "upload_max_retained_tasks", "upload_max_active_tasks"}

func metadataQuantityPolicy(t *testing.T, f *fixture, values map[string]string) {
	t.Helper()
	var before []model.SystemSetting
	if err := f.db.Where("setting_key IN ?", metadataQuantityKeys).Find(&before).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := f.db.Where("setting_key IN ?", metadataQuantityKeys).Delete(&model.SystemSetting{}).Error; err != nil {
			t.Error(err)
		}
		if len(before) > 0 {
			if err := f.db.Create(&before).Error; err != nil {
				t.Error(err)
			}
		}
	})
	for key, value := range values {
		if err := storageMysql.NewSettingsRepo(f.db).UpsertSystemSetting(context.Background(), key, value, "private quantity fixture"); err != nil {
			t.Fatal(err)
		}
	}
}

type metadataHTTP struct {
	t      *testing.T
	server *httptest.Server
}

func newMetadataHTTP(t *testing.T, f *fixture) metadataHTTP {
	t.Helper()
	s := httptest.NewTLSServer(f.router)
	s.Client().Timeout = 10 * time.Second
	t.Cleanup(s.Close)
	return metadataHTTP{t, s}
}

type metadataReply struct {
	status int
	body   []byte
	err    error
	header http.Header
}

func (h metadataHTTP) request(method, path, token string, input any, headers ...map[string]string) metadataReply {
	raw, err := json.Marshal(input)
	if err != nil {
		return metadataReply{err: err}
	}
	r, err := http.NewRequestWithContext(h.t.Context(), method, h.server.URL+path, bytes.NewReader(raw))
	if err != nil {
		return metadataReply{err: err}
	}
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("Content-Type", "application/json")
	for _, values := range headers {
		for key, value := range values {
			r.Header.Set(key, value)
		}
	}
	response, err := h.server.Client().Do(r)
	if err != nil {
		return metadataReply{err: err}
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	return metadataReply{status: response.StatusCode, body: body, err: err, header: response.Header.Clone()}
}

func (h metadataHTTP) call(method, path, token string, input any, want int, headers ...map[string]string) []byte {
	h.t.Helper()
	r := h.request(method, path, token, input, headers...)
	if r.err != nil {
		h.t.Fatal(r.err)
	}
	if r.status != want {
		h.t.Fatalf("actual TLS %s %s: status=%d want=%d body=%s", method, path, r.status, want, r.body)
	}
	if r.status == 507 {
		var failure struct {
			Code     string `json:"code"`
			Resource string `json:"resource"`
		}
		if err := json.Unmarshal(r.body, &failure); err == nil && failure.Code == "metadata_quota_exceeded" && r.header.Get("X-CloudNest-Quota-Resource") != failure.Resource {
			h.t.Fatal("quantity header/body disagree")
		}
	}
	return r.body
}

func TestMetadataQuantityFoldersWorkspaceAndRecycle(t *testing.T) {
	f := newFixture(t)
	metadataQuantityPolicy(t, f, map[string]string{"storage_max_file_entries": "2"})
	h := newMetadataHTTP(t, f)
	var folder struct {
		Item model.File `json:"item"`
	}
	if err := json.Unmarshal(h.call("POST", "/api/files/folders", f.alice, map[string]any{"name": "counted folder"}, 200), &folder); err != nil {
		t.Fatal(err)
	}
	h.call("POST", "/api/workspaces", f.alice, map[string]any{"name": "counted workspace root"}, 200)
	h.call("POST", "/api/files/folders", f.alice, map[string]any{"name": "must not fit"}, 507)
	h.call("DELETE", fmt.Sprintf("/api/files/%d", folder.Item.ID), f.alice, nil, 200)
	h.call("POST", "/api/files/folders", f.alice, map[string]any{"name": "recycle still counts"}, 507)
	h.call("POST", fmt.Sprintf("/api/files/%d/restore", folder.Item.ID), f.alice, nil, 200)
	h.call("PUT", fmt.Sprintf("/api/files/%d/rename", folder.Item.ID), f.alice, map[string]any{"name": "rename is not allocation"}, 200)
	h.call("POST", "/api/files/folders", f.bob, map[string]any{"name": "separate owner"}, 200)
	h.call("DELETE", fmt.Sprintf("/api/files/%d", folder.Item.ID), f.alice, nil, 200)
	h.call("DELETE", fmt.Sprintf("/api/files/%d/permanent", folder.Item.ID), f.alice, nil, 200)
	h.call("POST", "/api/files/folders", f.alice, map[string]any{"name": "released capacity"}, 200)
	var count int64
	if err := f.db.Model(&model.File{}).Where("user_id=?", f.aliceID).Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("retained file entries=%d error=%v", count, err)
	}
}

func TestMetadataQuantityEmptyUploadsAndPausedTasks(t *testing.T) {
	f := newFixture(t)
	metadataQuantityPolicy(t, f, map[string]string{"upload_max_active_tasks": "2", "upload_max_retained_tasks": "3"})
	h := newMetadataHTTP(t, f)
	init := func(name string, status int) string {
		raw := h.call("POST", "/api/files/upload/init", f.alice, map[string]any{"filename": name, "total_size": 0, "chunk_size": 4096, "total_chunks": 0}, status)
		if status != 200 {
			return ""
		}
		var row struct {
			ID string `json:"upload_id"`
		}
		if err := json.Unmarshal(raw, &row); err != nil || row.ID == "" {
			t.Fatalf("upload response %s error=%v", raw, err)
		}
		return row.ID
	}
	first, second := init("empty first", 200), init("empty second", 200)
	init("active cap", 507)
	h.call("POST", "/api/files/upload/pause", f.alice, map[string]any{"upload_id": first, "expected_epoch": 0}, 200)
	init("paused still consumes a slot", 507)
	h.call("POST", "/api/files/upload/cancel", f.alice, map[string]any{"upload_id": second}, 200)
	third := init("slot released", 200)
	h.call("POST", "/api/files/upload/cancel", f.alice, map[string]any{"upload_id": third}, 200)
	init("terminal history still counts", 507)
	h.call("POST", "/api/files/upload/resume", f.alice, map[string]any{"upload_id": first, "expected_epoch": 1}, 200)
	var count int64
	if err := f.db.Model(&model.UploadTask{}).Where("user_id=?", f.aliceID).Count(&count).Error; err != nil || count != 3 {
		t.Fatalf("retained upload tasks=%d error=%v", count, err)
	}
}

func TestMetadataQuantityConcurrentFolderWorkspaceAndEmptyPublication(t *testing.T) {
	f := newFixture(t)
	metadataQuantityPolicy(t, f, map[string]string{"storage_max_file_entries": "4"})
	h := newMetadataHTTP(t, f)
	ids := make([]string, 6)
	for i := range ids {
		var row struct {
			ID string `json:"upload_id"`
		}
		raw := h.call("POST", "/api/files/upload/init", f.alice, map[string]any{"filename": fmt.Sprintf("parallel empty %d", i), "total_size": 0, "chunk_size": 4096, "total_chunks": 0}, 200)
		if err := json.Unmarshal(raw, &row); err != nil {
			t.Fatal(err)
		}
		ids[i] = row.ID
	}
	type result struct {
		kind  string
		path  string
		input any
		reply metadataReply
	}
	start := make(chan struct{})
	results := make(chan result, 18)
	var group sync.WaitGroup
	for i := 0; i < 18; i++ {
		group.Add(1)
		go func(i int) {
			defer group.Done()
			<-start
			path, kind, input := "/api/files/folders", "folder", map[string]any{"name": fmt.Sprintf("parallel folder %d", i)}
			if i >= 12 {
				path, kind, input = "/api/files/upload/complete", "upload", map[string]any{"upload_id": ids[i-12]}
			} else if i >= 6 {
				path, kind, input = "/api/workspaces", "workspace", map[string]any{"name": fmt.Sprintf("parallel workspace %d", i)}
			}
			results <- result{kind: kind, path: path, input: input, reply: h.request("POST", path, f.alice, input)}
		}(i)
	}
	close(start)
	group.Wait()
	close(results)
	accepted, workspaces := 0, int64(0)
	for result := range results {
		r := result.reply
		if r.err != nil {
			t.Fatal(r.err)
		}
		if result.kind == "upload" && r.status == 409 {
			var failure struct {
				Error string `json:"error"`
			}
			if err := json.Unmarshal(r.body, &failure); err != nil || failure.Error != "transfer already in progress; retry later" {
				t.Fatalf("unexpected upload conflict %s", r.body)
			}
			// Equal empty objects may contend on the existing canonical-object
			// publication lock. All first attempts have ended; retry this exact
			// task once instead of accepting an unexecuted allocation as proof.
			t.Log("retrying documented canonical-object contention after all first attempts completed")
			r = h.request("POST", result.path, f.alice, result.input)
			if r.err != nil {
				t.Fatal(r.err)
			}
		}
		switch r.status {
		case 200:
			accepted++
			if result.kind == "workspace" {
				workspaces++
			}
		case 507:
			if !bytes.Contains(r.body, []byte(`"resource":"file_entries"`)) {
				t.Fatalf("unexpected capacity refusal %s", r.body)
			}
		default:
			t.Fatalf("mixed allocation %s: %d %s", result.kind, r.status, r.body)
		}
	}
	var files, ws int64
	if err := f.db.Model(&model.File{}).Where("user_id=?", f.aliceID).Count(&files).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Model(&model.Workspace{}).Where("owner_id=?", f.aliceID).Count(&ws).Error; err != nil {
		t.Fatal(err)
	}
	if accepted != 4 || files != 4 || ws != workspaces {
		t.Fatalf("accepted=%d files=%d workspace rows=%d successful workspaces=%d", accepted, files, ws, workspaces)
	}
}

func TestMetadataQuantityCopyRejectsWholeTreeAndVersionGrowth(t *testing.T) {
	f := newFixture(t)
	source := fixtureFolder(t, f, f.alice, "quantity source", 0)
	fixtureFolder(t, f, f.alice, "child", source.ID)
	f.uploadTo(t, f.alice, "real source.txt", []byte("quantity source payload"), source.ID)
	target := fixtureFolder(t, f, f.alice, "quantity target", 0)
	metadataQuantityPolicy(t, f, map[string]string{"storage_max_file_entries": "6"})
	h := newMetadataHTTP(t, f)
	count := func() [4]int64 {
		var counts [4]int64
		for i, table := range []string{"file", "file_version", "ai_index_job", "operation_log"} {
			if err := f.db.Table(table).Count(&counts[i]).Error; err != nil {
				t.Fatal(err)
			}
		}
		return counts
	}
	before := count()
	input := map[string]any{"file_ids": []int64{source.ID}, "target_parent_id": target.ID}
	h.call("POST", "/api/files/copy", f.alice, input, 507)
	if after := count(); after != before {
		t.Fatalf("partial tree after entry refusal before=%v after=%v", before, after)
	}
	metadataQuantityPolicy(t, f, map[string]string{"storage_max_file_entries": "7", "storage_max_file_versions": "1"})
	raw := h.call("POST", "/api/files/copy", f.alice, input, 507)
	if !bytes.Contains(raw, []byte(`"resource":"file_versions"`)) {
		t.Fatalf("version growth refusal %s", raw)
	}
	if after := count(); after != before {
		t.Fatalf("partial metadata after version refusal before=%v after=%v", before, after)
	}
	metadataQuantityPolicy(t, f, map[string]string{"storage_max_file_versions": "2"})
	h.call("POST", "/api/files/copy", f.alice, input, 200)
}

func TestMetadataQuantityLegacySnapshotAndVersionRestore(t *testing.T) {
	f := newFixture(t)
	source := f.upload(t, f.alice, "quantity current.txt", []byte("verified quantity bytes"))
	legacy := model.File{UserID: f.aliceID, Filename: "quantity legacy.txt", StorageID: source.StorageID, Size: source.Size, FileType: source.FileType, CurrentVersion: 7}
	if err := f.db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	metadataQuantityPolicy(t, f, map[string]string{"storage_max_file_versions": "2"})
	h := newMetadataHTTP(t, f)
	path := fmt.Sprintf("/api/files/%d/versions", legacy.ID)
	input := map[string]any{"storage_id": source.StorageID, "base_version": 7}
	h.call("POST", path, f.alice, input, 507)
	var count int64
	if err := f.db.Model(&model.FileVersion{}).Where("file_id=?", legacy.ID).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("legacy snapshot leaked count=%d err=%v", count, err)
	}
	metadataQuantityPolicy(t, f, map[string]string{"storage_max_file_versions": "3"})
	h.call("POST", path, f.alice, input, 200)
	h.call("POST", fmt.Sprintf("%s/7/restore", path), f.alice, map[string]any{"base_version": 8}, 507)
	// Lowering the entry cap never removes older files or prevents a different
	// dimension from growing when that dimension has its own available capacity.
	metadataQuantityPolicy(t, f, map[string]string{"storage_max_file_entries": "1", "storage_max_file_versions": "4"})
	h.call("POST", fmt.Sprintf("%s/7/restore", path), f.alice, map[string]any{"base_version": 8}, 200)
	if err := f.db.First(&legacy, legacy.ID).Error; err != nil || legacy.CurrentVersion != 9 {
		t.Fatalf("legacy current version=%d error=%v", legacy.CurrentVersion, err)
	}
}

func TestMetadataQuantityCancellationTombstonesAndReplay(t *testing.T) {
	f := newFixture(t)
	metadataQuantityPolicy(t, f, map[string]string{"upload_max_retained_tasks": "1"})
	h := newMetadataHTTP(t, f)
	key := map[string]string{"Idempotency-Key": "quantity-cancel-before-create"}
	first := h.call("POST", "/api/files/upload/cancel-initialization", f.alice, map[string]any{}, 200, key)
	second := h.call("POST", "/api/files/upload/cancel-initialization", f.alice, map[string]any{}, 200, key)
	if !bytes.Equal(first, second) {
		t.Fatal("existing cancellation did not replay")
	}
	h.call("POST", "/api/files/upload/cancel-initialization", f.alice, map[string]any{}, 507, map[string]string{"Idempotency-Key": "quantity-other-cancellation"})
	h.call("POST", "/api/files/upload/init", f.alice, map[string]any{"filename": "quantity allocation blocked", "total_size": 0, "chunk_size": 4096, "total_chunks": 0}, 507)
	var count int64
	if err := f.db.Model(&model.UploadTask{}).Where("user_id=?", f.aliceID).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("tombstone count=%d error=%v", count, err)
	}
}

func TestMetadataQuantitySettingsNegotiationAndCorruptPolicy(t *testing.T) {
	f := newFixture(t)
	metadataQuantityPolicy(t, f, map[string]string{"storage_max_file_entries": "2"})
	h := newMetadataHTTP(t, f)
	old := h.call("GET", "/api/settings?scope=system", f.alice, nil, 200)
	if bytes.Contains(old, []byte("storage_max_file_entries")) {
		t.Fatal("unnegotiated native settings received unknown keys")
	}
	new := h.call("GET", "/api/settings?scope=system&metadata_quotas=1", f.alice, nil, 200)
	if !bytes.Contains(new, []byte(`"metadata_quotas":true`)) || !bytes.Contains(new, []byte("storage_max_file_entries")) {
		t.Fatalf("missing negotiated policy %s", new)
	}
	for _, query := range []string{"scope=system&metadata_quotas=0", "scope=system&metadata_quotas=1&metadata_quotas=1", "metadata_quotas=1"} {
		h.call("GET", "/api/settings?"+query, f.alice, nil, 400)
	}
	private := fixtureFolder(t, f, f.alice, "quantity private", 0)
	metadataQuantityPolicy(t, f, map[string]string{"storage_max_file_entries": "invalid-quantity-private-marker"})
	h.call("POST", "/api/files/folders", f.bob, map[string]any{"name": "unauthorized before policy", "parent_id": private.ID}, 403)
	raw := h.call("POST", "/api/files/folders", f.alice, map[string]any{"name": "bad quantity policy"}, 503)
	if strings.Contains(string(raw), "invalid-quantity") {
		t.Fatal("quantity policy leaked through error")
	}
	h.call("PUT", fmt.Sprintf("/api/files/%d/rename", private.ID), f.alice, map[string]any{"name": "cleanup remains possible"}, 200)
	h.call("DELETE", fmt.Sprintf("/api/files/%d", private.ID), f.alice, nil, 200)
	h.call("DELETE", fmt.Sprintf("/api/files/%d/permanent", private.ID), f.alice, nil, 200)
}

func TestMetadataQuantityCrossOwnerVersionTasksAndReceiptReplay(t *testing.T) {
	f := newFixture(t)
	a := f.upload(t, f.alice, "quantity Alice target.txt", []byte("A"))
	b := f.upload(t, f.bob, "quantity Bob target.txt", []byte("B"))
	f.json(t, "POST", fmt.Sprintf("/api/files/%d/collaborators", a.ID), f.alice, map[string]any{"user_id": f.bobID, "permission": "write"}, 200)
	f.json(t, "POST", fmt.Sprintf("/api/files/%d/collaborators", b.ID), f.bob, map[string]any{"user_id": f.aliceID, "permission": "write"}, 200)
	metadataQuantityPolicy(t, f, map[string]string{"upload_max_retained_tasks": "2", "upload_max_active_tasks": "2"})
	h := newMetadataHTTP(t, f)
	input := map[string]any{"filename": "quantity cross-owner.txt", "base_version": 1, "total_size": 0, "chunk_size": 4096, "total_chunks": 0}
	type attempt struct{ token, path, key string }
	attempts := []attempt{{f.alice, fmt.Sprintf("/api/files/%d/versions/upload", b.ID), "quantity-cross-A"}, {f.bob, fmt.Sprintf("/api/files/%d/versions/upload", a.ID), "quantity-cross-B"}}
	start := make(chan struct{})
	replies := make(chan struct {
		index int
		reply metadataReply
	}, 2)
	for i, x := range attempts {
		go func(i int, x attempt) {
			<-start
			replies <- struct {
				index int
				reply metadataReply
			}{i, h.request("POST", x.path, x.token, input, map[string]string{"Idempotency-Key": x.key})}
		}(i, x)
	}
	close(start)
	won, lost := -1, -1
	var first []byte
	for range attempts {
		r := <-replies
		if r.reply.err != nil {
			t.Fatal(r.reply.err)
		}
		if r.reply.status == 200 {
			won = r.index
			first = r.reply.body
		} else if r.reply.status == 507 {
			lost = r.index
		} else {
			t.Fatalf("opposing owner allocation: %d %s", r.reply.status, r.reply.body)
		}
	}
	if won < 0 || lost < 0 {
		t.Fatal("both owner and initiator must share the retained-task cap", won, lost)
	}
	x := attempts[won]
	replayed := h.call("POST", x.path, x.token, input, 200, map[string]string{"Idempotency-Key": x.key})
	if !bytes.Equal(first, replayed) {
		t.Fatal("quantity cap changed the original initialization replay")
	}
	var one struct {
		ID string `json:"upload_id"`
	}
	if err := json.Unmarshal(first, &one); err != nil || one.ID == "" {
		t.Fatal("missing accepted task", err)
	}
	h.call("POST", "/api/files/upload/cancel", x.token, map[string]any{"upload_id": one.ID}, 200)
	for _, uid := range []int64{f.aliceID, f.bobID} {
		var n int64
		if err := f.db.Model(&model.UploadTask{}).Where("user_id=? OR quota_user_id=?", uid, uid).Count(&n).Error; err != nil || n != 2 {
			t.Fatalf("task metadata for user %d=%d error=%v", uid, n, err)
		}
	}
	metadataQuantityPolicy(t, f, map[string]string{"upload_max_retained_tasks": "3"})
	x = attempts[lost]
	raw := h.call("POST", x.path, x.token, input, 200, map[string]string{"Idempotency-Key": x.key})
	var two struct {
		ID string `json:"upload_id"`
	}
	if err := json.Unmarshal(raw, &two); err != nil || two.ID == "" {
		t.Fatal("failed allocation left unusable key", err)
	}
	// A later cap reduction must not strand a previously allocated task: its
	// publication adds only a file version, not another retained task record.
	metadataQuantityPolicy(t, f, map[string]string{"upload_max_retained_tasks": "1"})
	h.call("POST", "/api/files/upload/complete", x.token, map[string]any{"upload_id": two.ID}, 200)
}

func TestMetadataQuantityAdministratorValidationAndCAS(t *testing.T) {
	f := newFixture(t)
	values := map[string]string{}
	for _, key := range metadataQuantityKeys {
		values[key] = "2"
	}
	metadataQuantityPolicy(t, f, values)
	role := model.Role{RoleName: "admin"}
	if err := f.db.Where("role_name=?", "admin").FirstOrCreate(&role).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Create(&model.UserRole{UserID: f.aliceID, RoleID: role.ID}).Error; err != nil {
		t.Fatal(err)
	}
	h := newMetadataHTTP(t, f)
	for _, policy := range contract.MetadataQuantityLimits() {
		update := func(value, expected string) map[string]any {
			return map[string]any{"items": []map[string]string{{"setting_key": policy.Key, "setting_value": value}}, "expected": map[string]any{policy.Key: expected}}
		}
		for _, bad := range []string{"0", "-1", strconv.FormatInt(policy.Maximum+1, 10)} {
			h.call("PUT", "/api/settings", f.alice, update(bad, "2"), 400)
		}
		h.call("PUT", "/api/settings", f.bob, update("3", "2"), 403)
		h.call("PUT", "/api/settings", f.alice, update("3", "2"), 200)
		h.call("PUT", "/api/settings", f.alice, update("4", "2"), 409)
	}
}

func TestMetadataQuantityAuditFailureDoesNotConsumeCapacity(t *testing.T) {
	f := newFixture(t)
	metadataQuantityPolicy(t, f, map[string]string{"storage_max_file_entries": "1"})
	h := newMetadataHTTP(t, f)
	const trigger = "test_quantity_allocate_audit"
	if err := f.db.Exec("CREATE TRIGGER " + trigger + " BEFORE INSERT ON operation_log FOR EACH ROW BEGIN IF NEW.action='create_folder' THEN SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='quantity fixture audit failure'; END IF; END").Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := f.db.Exec("DROP TRIGGER IF EXISTS " + trigger).Error; err != nil {
			t.Error(err)
		}
	})
	counts := func() [4]int64 {
		var out [4]int64
		for i, table := range []string{"file", "file_namespace", "user_storage_ledger", "operation_log"} {
			if err := f.db.Table(table).Count(&out[i]).Error; err != nil {
				t.Fatal(err)
			}
		}
		return out
	}
	before := counts()
	h.call("POST", "/api/files/folders", f.alice, map[string]any{"name": "audit refuses allocation"}, 500)
	if after := counts(); after != before {
		t.Fatalf("audit failed after consuming capacity before=%v after=%v", before, after)
	}
	if err := f.db.Exec("DROP TRIGGER " + trigger).Error; err != nil {
		t.Fatal(err)
	}
	h.call("POST", "/api/files/folders", f.alice, map[string]any{"name": "full capacity still available"}, 200)
	h.call("POST", "/api/files/folders", f.alice, map[string]any{"name": "capacity now full"}, 507)
}

func TestMetadataQuantityCancellationCanWinWhileAnInsertedTaskIsUncommitted(t *testing.T) {
	f := newFixture(t)
	file := f.upload(t, f.alice, "quantity insertion fence.txt", []byte("original"))
	metadataQuantityPolicy(t, f, map[string]string{"upload_max_retained_tasks": "2"})
	h := newMetadataHTTP(t, f)
	inserted, release := make(chan struct{}), make(chan struct{})
	var once, releaseOnce sync.Once
	const callback = "test:quantity-uncommitted-initializer"
	if err := f.db.Callback().Create().After("gorm:create").Register(callback, func(tx *gorm.DB) {
		if task, ok := tx.Statement.Dest.(*model.UploadTask); ok && task.ContractVersion == 2 && tx.Error == nil {
			once.Do(func() { close(inserted) })
			select {
			case <-release:
			case <-time.After(10 * time.Second):
				tx.AddError(fmt.Errorf("uncommitted quantity fixture timed out"))
			}
		}
	}); err != nil {
		t.Fatal(err)
	}
	defer f.db.Callback().Create().Remove(callback)
	unblock := func() { releaseOnce.Do(func() { close(release) }) }
	defer unblock()
	pending := make(chan metadataReply, 1)
	go func() {
		pending <- h.request("POST", fmt.Sprintf("/api/files/%d/versions/upload", file.ID), f.alice, map[string]any{"filename": "quantity pending version.txt", "base_version": 1, "total_size": 0, "chunk_size": 4096, "total_chunks": 0}, map[string]string{"Idempotency-Key": "quantity-uncommitted-version"})
	}()
	select {
	case <-inserted:
	case <-time.After(5 * time.Second):
		t.Fatal("initializer did not insert its uncommitted task")
	}
	// This distinct key takes the final retained slot without waiting for the
	// initializer's held ledger. Its guard must exclude that uncommitted row.
	h.call("POST", "/api/files/upload/cancel-initialization", f.alice, map[string]any{}, 200, map[string]string{"Idempotency-Key": "quantity-winning-cancellation"})
	unblock()
	select {
	case r := <-pending:
		if r.err != nil || r.status != 507 {
			t.Fatalf("late uncommitted allocation status=%d body=%s error=%v", r.status, r.body, r.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("late quantity allocation did not settle")
	}
	var count int64
	if err := f.db.Model(&model.UploadTask{}).Where("user_id=? OR quota_user_id=?", f.aliceID, f.aliceID).Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("retained rows=%d error=%v", count, err)
	}
}
