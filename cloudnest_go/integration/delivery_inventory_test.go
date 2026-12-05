//go:build integration && delivery

package integration

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"cloudenest_go/internal/app"
	"cloudenest_go/internal/store"
	"github.com/gin-gonic/gin"
)

// This opt-in exporter owns a fresh guarded fixture database. It invokes the
// production version-two migration path, never the reference AutoMigrate.
// After initialization its catalog export and route registration are read-only.
func TestDeliveryProductionInventory(t *testing.T) {
	output := os.Getenv("CLOUDNEST_DELIVERY_INVENTORY")
	if !filepath.IsAbs(output) {
		t.Fatal("private absolute output path required")
	}
	cfg := disposableConfig(t)
	db, err := store.NewMySQL(cfg)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
	var before int64
	if err := db.Raw("SELECT (SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE())+(SELECT COUNT(*) FROM information_schema.routines WHERE routine_schema=DATABASE())").Scan(&before).Error; err != nil || before != 0 {
		t.Fatal("new empty disposable database required", err, before)
	}
	plan, err := store.PlanModelMigration(t.Context(), db)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	reviewed, err := store.DecodeModelMigrationPlan(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.ApplyModelMigration(t.Context(), db, reviewed); err != nil {
		t.Fatal(err)
	}
	if err := store.MigrateFileNames(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	if err := store.MigrateStorageReferences(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	for _, check := range []func() error{func() error { return store.CheckModelMigrationReady(db) }, func() error { return store.CheckAuthSchema(db) }, func() error { return store.CheckFileSchema(db) }, func() error { return store.CheckAgentSchema(db) }} {
		if err := check(); err != nil {
			t.Fatal(err)
		}
	}
	audit, err := store.AuditSchema(t.Context(), db)
	if err != nil || !audit.Stable {
		t.Fatal("production inventory failed", err)
	}
	counts := map[string]int{}
	for _, group := range audit.Groups {
		counts[group.Kind] = len(group.Rows)
	}
	if counts["tables"] != 40 || counts["foreign_keys"] != 3 {
		t.Fatalf("review actual production catalog before documenting: %v", counts)
	}
	gin.SetMode(gin.TestMode)
	type route struct {
		Method  string `json:"method"`
		Path    string `json:"path"`
		Handler string `json:"handler"`
	}
	routes := []route{}
	for _, r := range app.NewContainer(cfg, db, nil).NewRouter().Routes() {
		routes = append(routes, route{r.Method, r.Path, r.Handler})
	}
	sort.Slice(routes, func(i, j int) bool {
		if routes[i].Path == routes[j].Path {
			return routes[i].Method < routes[j].Method
		}
		return routes[i].Path < routes[j].Path
	})
	if len(routes) != 111 {
		t.Fatal("route count changed; review full inventory", len(routes))
	}
	after, err := store.AuditSchema(t.Context(), db)
	if err != nil || after.SHA256 != audit.SHA256 {
		t.Fatal("route registration changed schema", err)
	}
	head, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	status, err := exec.Command("git", "status", "--porcelain").Output()
	if err != nil {
		t.Fatal(err)
	}
	sourceHead := strings.TrimSpace(string(head))
	if claimed := os.Getenv("CLOUDNEST_DELIVERY_SOURCE_HEAD"); claimed != "" && claimed != sourceHead {
		t.Fatal("claimed source head differs from actual checkout")
	}
	result := map[string]any{"schema": 1, "source_head": sourceHead, "source_dirty": len(status) > 0, "scope": "new guarded private database, production model plan/apply plus file-name/storage-reference migrations; no AutoMigrate or production data", "model_version": plan.Version, "model_program_checksum": plan.ProgramChecksum, "counts": counts, "catalog": audit, "routes": routes, "route_registration_preserved_schema": true}
	file, err := os.OpenFile(output, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	err = encoder.Encode(result)
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		t.Fatal(err, closeErr)
	}
	t.Logf("actual production migrations: %d tables, %d physical foreign keys; %d Gin routes; source=%s dirty=%t", counts["tables"], counts["foreign_keys"], len(routes), sourceHead, len(status) > 0)
}
