//go:build integration

package integration

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"cloudenest_go/internal/filepage"
	"cloudenest_go/model"
)

type filePageResponse struct {
	Items      []model.File `json:"items"`
	Pagination *struct {
		Mode       string `json:"mode"`
		HasMore    bool   `json:"has_more"`
		NextCursor string `json:"next_cursor"`
	} `json:"pagination"`
}

func TestFileListingBudgetIncludesAuthenticationPoolWait(t *testing.T) {
	f := newFixture(t)
	server := httptest.NewTLSServer(f.router)
	defer server.Close()
	db, err := f.db.DB()
	if err != nil {
		t.Fatal(err)
	}
	prior := db.Stats().MaxOpenConnections
	db.SetMaxOpenConns(1)
	defer db.SetMaxOpenConns(prior)
	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := conn.Close(); err != nil {
			t.Error(err)
		}
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 6500*time.Millisecond)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/files?cursor_mode=1", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+f.alice)
	before := db.Stats().WaitCount
	started := time.Now()
	response, requestErr := server.Client().Do(request)
	elapsed := time.Since(started)
	if response != nil {
		_, readErr := io.Copy(io.Discard, response.Body)
		response.Body.Close()
		if readErr != nil {
			t.Error(readErr)
		}
	}
	if db.Stats().WaitCount <= before {
		t.Fatal("test did not occupy the real SQL authentication pool")
	}
	if requestErr != nil || response == nil || response.StatusCode != 503 || elapsed > 6*time.Second {
		t.Fatal("listing budget did not cover authentication wait", elapsed, requestErr)
	}
}

func TestLegacyListingRejectsOversizeWithoutTruncatingPagedView(t *testing.T) {
	f := newFixture(t)
	// Metadata-only resource fixture in the guarded disposable database.
	items := make([]model.File, 10001)
	for index := range items {
		items[index] = model.File{UserID: f.aliceID, Filename: fmt.Sprintf("Item-%05d", index), IsFolder: 1}
	}
	if err := f.db.CreateInBatches(items, 500).Error; err != nil {
		t.Fatal(err)
	}
	w := f.json(t, "GET", "/api/files", f.alice, nil, 413)
	if w.Body.Len() > 1024 || strings.Contains(w.Body.String(), "Item-") {
		t.Fatal("legacy listing returned a partial large directory")
	}
	query := url.Values{"cursor_mode": {"1"}, "limit": {"23"}}
	page := filePageCall(t, f, f.alice, "/api/files", query, 200)
	if len(page.Items) != 23 || !page.Pagination.HasMore {
		t.Fatal("large directory unavailable through bounded pages")
	}
	if err := f.db.Model(&model.File{}).Where("user_id=?", f.aliceID).Update("is_deleted", 1).Error; err != nil {
		t.Fatal(err)
	}
	f.json(t, "GET", "/api/files/recycle-bin", f.alice, nil, 413)
	trash := filePageCall(t, f, f.alice, "/api/files/recycle-bin", query, 200)
	if len(trash.Items) != 23 || !trash.Pagination.HasMore {
		t.Fatal("large recycle bin unavailable through bounded pages")
	}
}

func TestFilePageCursorBindsUserScopeAndCurrentAnchor(t *testing.T) {
	f := newFixture(t)
	for index := range 6 {
		fixtureFolder(t, f, f.alice, fmt.Sprintf("Item-%d", index), 0)
	}
	query := url.Values{"cursor_mode": {"1"}, "limit": {"2"}, "sort": {"name"}}
	first := filePageCall(t, f, f.alice, "/api/files", query, 200)
	query.Set("cursor", first.Pagination.NextCursor)
	filePageCall(t, f, f.bob, "/api/files", query, 400)
	for key, value := range map[string]string{"parent_id": "999", "limit": "3", "sort": "size", "order": "desc", "name": "Item", "directories_only": "1"} {
		changed, err := url.ParseQuery(query.Encode())
		if err != nil {
			t.Fatal(err)
		}
		changed.Set(key, value)
		filePageCall(t, f, f.alice, "/api/files", changed, 400)
	}
	codec, err := filepage.NewCodec(f.cfg.JWTSecret)
	if err != nil {
		t.Fatal(err)
	}
	scope, err := (filepage.Query{Sort: "name", Limit: 2}).Scope()
	if err != nil {
		t.Fatal(err)
	}
	after, err := codec.Open(query.Get("cursor"), f.aliceID, scope, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	expired, err := codec.Seal(f.aliceID, scope, after, time.Now().Add(-16*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	query.Set("cursor", expired)
	filePageCall(t, f, f.alice, "/api/files", query, 409)
	query.Set("cursor", first.Pagination.NextCursor)
	f.json(t, "PUT", fmt.Sprintf("/api/files/%d/rename", first.Items[len(first.Items)-1].ID), f.alice, map[string]string{"name": "renamed-anchor"}, 200)
	filePageCall(t, f, f.alice, "/api/files", query, 409)
	for key, value := range map[string]string{"limit": "201", "sort": "filename;DROP TABLE file", "order": "ASC", "directories_only": "true", "page": "1", "cursor": strings.Repeat("A", 2049)} {
		invalid := url.Values{"cursor_mode": {"1"}}
		invalid.Set(key, value)
		filePageCall(t, f, f.alice, "/api/files", invalid, 400)
	}
	filePageCall(t, f, f.alice, "/api/files", url.Values{"cursor_mode": {"1"}, "limit": {"1", "2"}}, 400)
}

func TestFilePagesRecheckSharedPermissionsAndLiteralFilters(t *testing.T) {
	f := newFixture(t)
	for _, name := range []string{"100%done", "literal_name", "ordinary", "a=b"} {
		fixtureFolder(t, f, f.alice, name, 0)
	}
	for _, term := range []string{"%", "_", "="} {
		result := filePageCall(t, f, f.alice, "/api/files", url.Values{"cursor_mode": {"1"}, "name": {term}}, 200)
		if len(result.Items) != 1 || !strings.Contains(result.Items[0].Filename, term) {
			t.Fatal("literal filename filter became a wildcard", term)
		}
	}
	parent := fixtureFolder(t, f, f.alice, "shared", 0)
	a := fixtureFolder(t, f, f.alice, "a", parent.ID)
	b := fixtureFolder(t, f, f.alice, "b", parent.ID)
	grants := []model.FilePermission{{FileID: parent.ID, UserID: f.bobID, Permission: "read"}, {FileID: a.ID, UserID: f.bobID, Permission: "read"}, {FileID: b.ID, UserID: f.bobID, Permission: "read"}}
	if err := f.db.Create(&grants).Error; err != nil {
		t.Fatal(err)
	}
	query := url.Values{"cursor_mode": {"1"}, "parent_id": {fmt.Sprint(parent.ID)}, "limit": {"1"}}
	first := filePageCall(t, f, f.bob, "/api/files", query, 200)
	if len(first.Items) != 1 || first.Items[0].ID != a.ID || !first.Pagination.HasMore {
		t.Fatal("shared first page mismatch")
	}
	if err := f.db.Where("file_id=? AND user_id=?", b.ID, f.bobID).Delete(&model.FilePermission{}).Error; err != nil {
		t.Fatal(err)
	}
	query.Set("cursor", first.Pagination.NextCursor)
	second := filePageCall(t, f, f.bob, "/api/files", query, 200)
	if len(second.Items) != 0 || second.Pagination.HasMore {
		t.Fatal("revoked child remained visible in later page")
	}
	if err := f.db.Where("file_id=? AND user_id=?", parent.ID, f.bobID).Delete(&model.FilePermission{}).Error; err != nil {
		t.Fatal(err)
	}
	filePageCall(t, f, f.bob, "/api/files", query, 403)
}

func filePageCall(t *testing.T, f *fixture, token, path string, query url.Values, status int) filePageResponse {
	t.Helper()
	w := f.json(t, "GET", path+"?"+query.Encode(), token, nil, status)
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("page response can be cached")
	}
	var result filePageResponse
	if status == 200 {
		decode(t, w, &result)
		if result.Pagination == nil || result.Pagination.Mode != "keyset-v1" {
			t.Fatal("missing page protocol")
		}
	}
	return result
}

func TestFileListingPagesSortAllRecordsInBothDirections(t *testing.T) {
	f := newFixture(t)
	var records []model.File
	for index, size := range []int{4, 1, 4, 2} {
		item := f.upload(t, f.alice, fmt.Sprintf("File-%d.txt", index), []byte(strings.Repeat("x", size)))
		if item.Size != int64(size) {
			t.Fatal("real upload size mismatch")
		}
		records = append(records, item)
	}
	records = append(records, fixtureFolder(t, f, f.alice, "Folder-b", 0), fixtureFolder(t, f, f.alice, "Folder-a", 0))
	for index := range records {
		at := time.Date(2023, 1, len(records)-index, 12, 0, 0, 0, time.UTC)
		if err := f.db.Model(&model.File{}).Where("id=?", records[index].ID).UpdateColumn("update_time", at).Error; err != nil {
			t.Fatal(err)
		}
		records[index].UpdateTime = at
	}
	for _, field := range []string{"name", "size", "modified"} {
		for _, order := range []string{"asc", "desc"} {
			t.Run(field+"-"+order, func(t *testing.T) {
				want := slices.Clone(records)
				sort.Slice(want, func(i, j int) bool {
					a, b := want[i], want[j]
					if a.IsFolder != b.IsFolder {
						return a.IsFolder > b.IsFolder
					}
					comparison := strings.Compare(a.Filename, b.Filename)
					if field == "size" {
						comparison = cmp.Compare(a.Size, b.Size)
					} else if field == "modified" {
						comparison = a.UpdateTime.Compare(b.UpdateTime)
					}
					if comparison == 0 {
						return a.ID < b.ID
					}
					return comparison < 0 != (order == "desc")
				})
				query := url.Values{"cursor_mode": {"1"}, "limit": {"2"}, "sort": {field}, "order": {order}}
				var got []int64
				for page := 0; page < 10; page++ {
					result := filePageCall(t, f, f.alice, "/api/files", query, 200)
					if len(result.Items) > 2 {
						t.Fatal("page limit bypass")
					}
					for _, item := range result.Items {
						got = append(got, item.ID)
					}
					if !result.Pagination.HasMore {
						break
					}
					query.Set("cursor", result.Pagination.NextCursor)
				}
				for index, item := range want {
					if len(got) != len(want) || got[index] != item.ID {
						t.Fatal("sorting only a page or losing a sort tie", got)
					}
				}
			})
		}
	}
}

func TestFileListingPagesAreBoundedOrderedAndIsolated(t *testing.T) {
	f := newFixture(t)
	var expected []model.File
	for index := 24; index >= 0; index-- {
		expected = append(expected, fixtureFolder(t, f, f.alice, fmt.Sprintf("Item-%02d", index), 0))
	}
	parent := fixtureFolder(t, f, f.alice, "z-parent", 0)
	expected = append(expected, parent)
	fixtureFolder(t, f, f.alice, "hidden-child", parent.ID)
	fixtureFolder(t, f, f.bob, "A-private-other-user", 0)
	sort.Slice(expected, func(i, j int) bool { return expected[i].Filename < expected[j].Filename })
	server := httptest.NewTLSServer(f.router)
	defer server.Close()
	query := url.Values{"cursor_mode": {"1"}, "limit": {"7"}, "sort": {"name"}, "order": {"asc"}}
	var got []int64
	for page := 0; page < 10; page++ {
		request, err := http.NewRequestWithContext(t.Context(), "GET", server.URL+"/api/files?"+query.Encode(), nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+f.alice)
		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		var result filePageResponse
		err = json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&result)
		response.Body.Close()
		if err != nil || response.StatusCode != http.StatusOK {
			t.Fatal("actual TLS file page failed", response.StatusCode, err)
		}
		if len(result.Items) > 7 {
			t.Errorf("file listing ignored page bound: got %d want <=7", len(result.Items))
		}
		if result.Pagination == nil || result.Pagination.Mode != "keyset-v1" {
			t.Fatal("file listing did not return the requested cursor protocol")
		}
		for _, item := range result.Items {
			if item.UserID != f.aliceID || item.ParentID != 0 || slices.Contains(got, item.ID) {
				t.Fatal("page leaked, duplicated or escaped a directory", item.ID)
			}
			got = append(got, item.ID)
		}
		if page == 0 {
			fixtureFolder(t, f, f.alice, "aaa-after-first-page", 0)
		}
		if !result.Pagination.HasMore {
			break
		}
		if result.Pagination.NextCursor == "" || len(result.Pagination.NextCursor) > 2048 {
			t.Fatal("missing or unbounded cursor")
		}
		query.Set("cursor", result.Pagination.NextCursor)
	}
	want := make([]int64, len(expected))
	for index, item := range expected {
		want[index] = item.ID
	}
	if !slices.Equal(got, want) {
		t.Fatal("paged listing lost global order, insertion bound or original files", got, want)
	}
}
