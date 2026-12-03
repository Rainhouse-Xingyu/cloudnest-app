//go:build integration

package integration

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"cloudenest_go/model"
	"gorm.io/gorm"
)

func TestWideFolderMoveBoundsTreeQueries(t *testing.T) {
	f := newFixture(t)
	root := fixtureFolder(t, f, f.alice, "wide-tree", 0)
	target := fixtureFolder(t, f, f.alice, "destination", 0)
	expected := map[int64]model.File{root.ID: root}
	for branch := range 16 {
		parent := fixtureFolder(t, f, f.alice, fmt.Sprintf("branch-%02d", branch), root.ID)
		expected[parent.ID] = parent
		for leaf := range 16 {
			item := fixtureFolder(t, f, f.alice, fmt.Sprintf("leaf-%02d", leaf), parent.ID)
			expected[item.ID] = item
		}
	}
	var queries atomic.Int64
	const callback = "test:wide_tree_queries"
	if err := f.db.Callback().Query().After("gorm:query").Register(callback, func(tx *gorm.DB) {
		query := strings.ToLower(tx.Statement.SQL.String())
		if strings.Contains(query, "from `file`") && strings.Contains(query, "where parent_id") {
			queries.Add(1)
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := f.db.Callback().Query().Remove(callback); err != nil {
			t.Error(err)
		}
	})
	// Keep the real SQL callbacks and HTTP handler in the same process. A
	// separately compiled server has its own pool and cannot be counted here.
	server := httptest.NewTLSServer(f.router)
	defer server.Close()
	client := server.Client()
	client.Timeout = 10 * time.Second
	request, err := http.NewRequestWithContext(t.Context(), "POST", server.URL+"/api/files/move", strings.NewReader(fmt.Sprintf(`{"file_ids":[%d],"target_parent_id":%d}`, root.ID, target.ID)))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+f.alice)
	request.Header.Set("Content-Type", "application/json")
	started := time.Now()
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_, readErr := io.Copy(io.Discard, response.Body)
	response.Body.Close()
	if readErr != nil || response.StatusCode != http.StatusOK {
		t.Fatal("actual TLS move failed", response.StatusCode, readErr)
	}
	count := queries.Load()
	t.Logf("nodes=%d tree-child-selects=%d TLS-move=%s", len(expected), count, time.Since(started))
	if count == 0 {
		t.Fatal("SQL query observer did not see the real tree traversal")
	}
	ids := make([]int64, 0, len(expected))
	for id := range expected {
		ids = append(ids, id)
	}
	var retained []model.File
	if err := f.db.Where("id IN ?", ids).Find(&retained).Error; err != nil || len(retained) != len(expected) {
		t.Fatal("move lost source tree metadata", len(retained), err)
	}
	for _, item := range retained {
		prior := expected[item.ID]
		parent := prior.ParentID
		if item.ID == root.ID {
			parent = target.ID
		}
		if item.ParentID != parent || item.UserID != prior.UserID || item.Filename != prior.Filename || item.IsFolder != 1 || item.IsDeleted != 0 {
			t.Fatal("move changed a descendant or its identity", item.ID)
		}
	}
	// Two metadata traversals of this three-level tree must not issue one child
	// SELECT for every folder. Keep room for related target-name checks.
	if count > 12 {
		t.Fatalf("wide tree still uses per-node child reads: %d queries for %d nodes", count, len(expected))
	}
}

func TestBatchedTreePlannerRejectsInvalidMetadata(t *testing.T) {
	for _, scenario := range []string{"missing-root", "non-folder-parent", "node-limit"} {
		t.Run(scenario, func(t *testing.T) {
			f := newFixture(t)
			root := fixtureFolder(t, f, f.alice, "source", 0)
			target := fixtureFolder(t, f, f.alice, "destination", 0)
			fixtureFolder(t, f, f.alice, "child", root.ID)
			ids := []int64{root.ID}
			want, children := http.StatusConflict, int64(1)
			if scenario == "missing-root" {
				ids = append(ids, 1<<62)
				want = http.StatusNotFound
			} else if scenario == "non-folder-parent" {
				if err := f.db.Model(&root).Update("is_folder", 0).Error; err != nil {
					t.Fatal(err)
				}
			} else {
				// Synthetic metadata fixture for the existing 10,000-node limit;
				// this does not represent 10,000 uploads or a throughput benchmark.
				items := make([]model.File, 9999)
				for index := range items {
					items[index] = model.File{UserID: f.aliceID, ParentID: root.ID, Filename: fmt.Sprintf("limit-%05d", index), IsFolder: 1}
				}
				if err := f.db.CreateInBatches(items, 500).Error; err != nil {
					t.Fatal(err)
				}
				children = 10000
			}
			f.json(t, "POST", "/api/files/move", f.alice, map[string]any{"file_ids": ids, "target_parent_id": target.ID}, want)
			var retained model.File
			if err := f.db.First(&retained, root.ID).Error; err != nil || retained.ParentID != 0 {
				t.Fatal("failed tree plan moved a partial root", retained.ParentID, err)
			}
			var count int64
			if err := f.db.Model(&model.File{}).Where("parent_id=?", root.ID).Count(&count).Error; err != nil || count != children {
				t.Fatal("failed tree plan changed descendants", count, children, err)
			}
		})
	}
}
