//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"cloudenest_go/internal/filepage"
	"cloudenest_go/model"
	"gorm.io/gorm/logger"
)

func searchPage(t *testing.T, f *fixture, token string, q url.Values, status int) filePageResponse {
	t.Helper()
	return filePageCall(t, f, token, "/api/files/search", q, status)
}

func TestSearchPagesBindScopeAndRefreshChangedAnchors(t *testing.T) {
	f := newFixture(t)
	marker := fmt.Sprintf("Search-%d-%%_=", f.aliceID)
	for i := 0; i < 17; i++ {
		f.upload(t, f.alice, fmt.Sprintf("%s%02d.PNG", marker, i), []byte(fmt.Sprintf("synthetic classification bytes %d", i)))
	}
	f.upload(t, f.bob, marker+"private.png", []byte("private classification bytes"))
	folder := fixtureFolder(t, f, f.alice, marker+"folder.png", 0)
	q := url.Values{"cursor_mode": {"1"}, "limit": {"7"}, "media_kind": {"image"}, "name": {marker}}
	first := searchPage(t, f, f.alice, q, 200)
	if len(first.Items) != 7 || !first.Pagination.HasMore {
		t.Fatal("first media page not bounded")
	}
	q.Set("cursor", first.Pagination.NextCursor)
	searchPage(t, f, f.bob, q, 400)
	for key, value := range map[string]string{"name": "other", "limit": "8", "media_kind": "live_photo_motion", "file_type": "png", "parent_id": fmt.Sprint(folder.ID), "start_time": "2020-01-01T00:00:00Z", "end_time": "2030-01-01T00:00:00Z", "page": "2", "unknown": "1"} {
		changed, _ := url.ParseQuery(q.Encode())
		changed.Set(key, value)
		searchPage(t, f, f.alice, changed, 400)
	}
	codec, err := filepage.NewSearchCodec(f.cfg.JWTSecret)
	if err != nil {
		t.Fatal(err)
	}
	scope, err := (filepage.SearchQuery{Name: marker, MediaKind: "image", Limit: 7}).Scope()
	if err != nil {
		t.Fatal(err)
	}
	after, err := codec.Open(q.Get("cursor"), f.aliceID, scope, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	expired, err := codec.Seal(f.aliceID, scope, after, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	q.Set("cursor", expired)
	searchPage(t, f, f.alice, q, 409)
	q.Set("cursor", first.Pagination.NextCursor)
	last := first.Items[len(first.Items)-1]
	f.json(t, "PUT", fmt.Sprintf("/api/files/%d/rename", last.ID), f.alice, map[string]string{"name": marker + "renamed.png"}, 200)
	searchPage(t, f, f.alice, q, 409)
	q.Del("cursor")
	seen := map[int64]bool{}
	for pages := 0; pages < 4; pages++ {
		p := searchPage(t, f, f.alice, q, 200)
		for _, row := range p.Items {
			if seen[row.ID] || row.UserID != f.aliceID || row.IsFolder != 0 {
				t.Fatal("search exposed duplicate, private or folder row")
			}
			seen[row.ID] = true
		}
		if !p.Pagination.HasMore {
			break
		}
		q.Set("cursor", p.Pagination.NextCursor)
	}
	if len(seen) != 17 {
		t.Fatal("literal punctuation search lost rows", len(seen))
	}
	for _, raw := range []string{"cursor_mode=2", "cursor_mode=1&limit=201", "cursor_mode=1&limit=7&limit=8", "cursor_mode=1&start_time=2025-01-01", "cursor_mode=1&start_time=2027-01-01T00:00:00Z&end_time=2026-01-01T00:00:00Z"} {
		f.json(t, "GET", "/api/files/search?"+raw, f.alice, nil, 400)
	}
}

func TestSearchPagesRecheckGrantsAndExcludeLaterInsertions(t *testing.T) {
	f := newFixture(t)
	a := f.upload(t, f.alice, "Grant-A.png", []byte("synthetic A"))
	b := f.upload(t, f.alice, "Grant-B.png", []byte("synthetic B"))
	c := f.upload(t, f.alice, "Grant-C.png", []byte("synthetic C"))
	for _, row := range []model.File{a, b, c} {
		if err := f.db.Create(&model.FilePermission{FileID: row.ID, UserID: f.bobID, Permission: "read"}).Error; err != nil {
			t.Fatal(err)
		}
	}
	q := url.Values{"cursor_mode": {"1"}, "limit": {"1"}, "name": {"Grant-"}}
	first := searchPage(t, f, f.bob, q, 200)
	if len(first.Items) != 1 || first.Items[0].ID != a.ID {
		t.Fatal("grant search ordering")
	}
	later := f.upload(t, f.alice, "Grant-B-Later.png", []byte("later source"))
	if err := f.db.Create(&model.FilePermission{FileID: later.ID, UserID: f.bobID, Permission: "read"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Where("file_id=? AND user_id=?", b.ID, f.bobID).Delete(&model.FilePermission{}).Error; err != nil {
		t.Fatal(err)
	}
	q.Set("cursor", first.Pagination.NextCursor)
	second := searchPage(t, f, f.bob, q, 200)
	if len(second.Items) != 1 || second.Items[0].ID != c.ID || second.Pagination.HasMore {
		t.Fatal("new grant query exposed revoked/insertion row")
	}
	if err := f.db.Where("file_id=? AND user_id=?", a.ID, f.bobID).Delete(&model.FilePermission{}).Error; err != nil {
		t.Fatal(err)
	}
	searchPage(t, f, f.bob, q, 409)
}

type searchSQLObserver struct {
	logger.Interface
	mu      sync.Mutex
	queries []string
}

func (l *searchSQLObserver) LogMode(level logger.LogLevel) logger.Interface {
	l.Interface = l.Interface.LogMode(level)
	return l
}
func (l *searchSQLObserver) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	s, rows := fc()
	if err == nil && strings.Contains(s, "file f") && strings.Contains(s, "f.is_deleted") {
		l.mu.Lock()
		l.queries = append(l.queries, s)
		l.mu.Unlock()
	}
	l.Interface.Trace(ctx, begin, func() (string, int64) { return s, rows }, err)
}
func (l *searchSQLObserver) snapshot() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.queries...)
}

func TestSearchPagesActualTLSScaleAndSQLPlans(t *testing.T) {
	f := newFixture(t)
	var priorOwned int64
	if err := f.db.Model(&model.File{}).Where("user_id=?", f.aliceID).Count(&priorOwned).Error; err != nil {
		t.Fatal(err)
	}
	rows := make([]model.File, 10001)
	for i := range rows {
		rows[i] = model.File{UserID: f.aliceID, Filename: fmt.Sprintf("ScaleSearch-%05d", i), IsFolder: 1}
	}
	// Direct metadata seeding measures search cost, not API creation throughput.
	if err := f.db.CreateInBatches(rows, 250).Error; err != nil {
		t.Fatal(err)
	}
	// These rows are test-owned metadata, not historical business fixtures.
	// Keep the full scale case, then remove exactly its IDs so subsequent
	// authorization scans do not inherit another 10001 irrelevant candidates.
	ids := make([]int64, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
		if row.ID <= 0 {
			t.Fatal("scale insert did not return its owned IDs")
		}
	}
	t.Cleanup(func() {
		deleted := f.db.Where("id IN ? AND user_id=? AND is_folder=1 AND storage_id IS NULL", ids, f.aliceID).Delete(&model.File{})
		if deleted.Error != nil || deleted.RowsAffected != int64(len(ids)) {
			t.Errorf("private scale fixture cleanup: deleted %d/%d: %v", deleted.RowsAffected, len(ids), deleted.Error)
			return
		}
		var remaining int64
		if err := f.db.Model(&model.File{}).Where("user_id=?", f.aliceID).Count(&remaining).Error; err != nil || remaining != priorOwned {
			t.Errorf("private scale owner count not restored: %d/%d: %v", remaining, priorOwned, err)
		}
		t.Logf("removed exactly %d private synthetic folder IDs; prior owner count=%d restored", deleted.RowsAffected, priorOwned)
	})
	server := httptest.NewTLSServer(f.router)
	defer server.Close()
	observer := &searchSQLObserver{Interface: f.db.Logger}
	original := f.db.Logger
	f.db.Logger = observer
	defer func() { f.db.Logger = original }()
	q := url.Values{"cursor_mode": {"1"}, "limit": {"200"}, "name": {"ScaleSearch-"}}
	seen := map[int64]bool{}
	var firstQueries, lastQueries []string
	started := time.Now()
	for page := 0; page < 52; page++ {
		before := len(observer.snapshot())
		request, err := http.NewRequestWithContext(t.Context(), "GET", server.URL+"/api/files/search?"+q.Encode(), nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+f.alice)
		response, err := server.Client().Do(request)
		if err != nil {
			t.Fatal(err)
		}
		var result filePageResponse
		if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
			response.Body.Close()
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != 200 || result.Pagination == nil || result.Pagination.Mode != "keyset-v1" || len(result.Items) > 200 {
			t.Fatal("bounded TLS page failed", response.StatusCode)
		}
		for _, row := range result.Items {
			if seen[row.ID] || row.UserID != f.aliceID || row.Filename != fmt.Sprintf("ScaleSearch-%05d", len(seen)) {
				t.Fatal("full traversal order/authorization failed")
			}
			seen[row.ID] = true
		}
		queries := observer.snapshot()[before:]
		for _, sql := range queries {
			lower := strings.ToLower(sql)
			if strings.Contains(lower, "count(") || strings.Contains(lower, " offset ") {
				t.Fatal("keyset executed COUNT/OFFSET")
			}
		}
		if page == 0 {
			firstQueries = queries
		}
		lastQueries = queries
		if !result.Pagination.HasMore {
			break
		}
		q.Set("cursor", result.Pagination.NextCursor)
	}
	if len(seen) != 10001 {
		t.Fatal("scale traversal omitted rows", len(seen))
	}
	f.db.Logger = original
	t.Logf("actual TLS traversed %d seeded folders in %s; first/last actual SELECTs=%d/%d", len(seen), time.Since(started), len(firstQueries), len(lastQueries))
	for _, queries := range [][]string{firstQueries, lastQueries} {
		for _, sql := range queries {
			if !strings.Contains(sql, "LIMIT 201") {
				continue
			}
			var plan string
			if err := f.db.Raw("EXPLAIN ANALYZE " + sql).Row().Scan(&plan); err != nil {
				t.Fatal(err)
			}
			t.Log("actual page EXPLAIN ANALYZE:\n" + plan)
		}
	}
	w := f.json(t, "GET", "/api/files/search?name=ScaleSearch-&limit=200", f.alice, nil, 413)
	if strings.Contains(w.Body.String(), "ScaleSearch-00000") || w.Body.Len() > 1024 {
		t.Fatal("legacy oversize search returned a partial result")
	}
	f.json(t, "GET", "/api/files/search?name=ScaleSearch-&page=1000000&limit=200", f.alice, nil, 413)
}

func TestSearchBudgetIncludesActualAuthenticationPoolWait(t *testing.T) {
	for _, query := range []string{"", "?cursor_mode=1"} {
		t.Run(fmt.Sprintf("cursor_%t", query != ""), func(t *testing.T) {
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
			defer conn.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 6500*time.Millisecond)
			defer cancel()
			request, err := http.NewRequestWithContext(ctx, "GET", server.URL+"/api/files/search"+query, nil)
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Authorization", "Bearer "+f.alice)
			before := db.Stats().WaitCount
			started := time.Now()
			response, requestErr := server.Client().Do(request)
			elapsed := time.Since(started)
			if response != nil {
				io.Copy(io.Discard, response.Body)
				response.Body.Close()
			}
			if db.Stats().WaitCount <= before || requestErr != nil || response == nil || response.StatusCode != 503 || elapsed > 6*time.Second {
				t.Fatal("search budget missed actual auth SQL wait", elapsed, requestErr)
			}
		})
	}
}
