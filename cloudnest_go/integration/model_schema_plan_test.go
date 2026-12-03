//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"cloudenest_go/internal/config"
	"cloudenest_go/internal/store"
)

func modelSchemaPlanCLI(t *testing.T, cfg config.Config) (store.ModelSchemaPlan, []byte) {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "cloudnest")
	if output, err := exec.Command("go", "build", "-o", binary, "../cmd/server").CombinedOutput(); err != nil {
		t.Fatalf("build planner CLI: %v %s", err, output)
	}
	command := exec.CommandContext(t.Context(), binary, "plan-model-schema")
	command.Dir = t.TempDir()
	command.Env = []string{"MYSQL_DSN=" + cfg.MySQLDSN, "CLOUDNEST_FRP_KEY_FILE=" + filepath.Join(t.TempDir(), "unrelated-missing-key.json")}
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("planner CLI requires unrelated runtime services or keys: %v %s", err, stderr.String())
	}
	var plan store.ModelSchemaPlan
	if err := json.Unmarshal(stdout.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	return plan, stdout.Bytes()
}

func TestModelSchemaPlanExistingDatabaseNeverAdoptsOrConvertsData(t *testing.T) {
	f := newFixture(t)
	if err := f.db.Exec("CREATE TABLE model_plan_sentinel(id BIGINT PRIMARY KEY,value VARCHAR(128) NOT NULL)").Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.db.Exec("DROP TABLE model_plan_sentinel") })
	const sentinel = "application-row-private-plan-sentinel"
	if err := f.db.Exec("INSERT INTO model_plan_sentinel VALUES(1,?)", sentinel).Error; err != nil {
		t.Fatal(err)
	}
	before, err := store.AuditSchema(t.Context(), f.db)
	if err != nil {
		t.Fatal(err)
	}
	var logCount int64
	if err := f.db.Table("operation_log").Count(&logCount).Error; err != nil {
		t.Fatal(err)
	}
	plan, err := store.PlanModelSchema(t.Context(), f.db)
	if err != nil {
		t.Fatal(err)
	}
	cli, raw := modelSchemaPlanCLI(t, f.cfg)
	for _, observed := range []store.ModelSchemaPlan{plan, cli} {
		if observed.Version != 1 || !observed.ReviewOnly || observed.Status != "existing_database_requires_explicit_adoption" || len(observed.Statements) != 0 || observed.BeforeSchemaSHA256 != before.SHA256 || observed.ServerUUID != before.ServerUUID || observed.DatabaseUser != before.DatabaseUser || observed.Database != before.Database || observed.CatalogVersion != store.ModelSchemaVersionV1 || len(observed.CatalogChecksum) != 64 || len(observed.SHA256) != 64 || observed.GeneratedAt.IsZero() || observed.ProvenanceNote == "" {
			t.Fatal("existing database was adopted, converted, or lost its review target")
		}
	}
	after, err := store.AuditSchema(t.Context(), f.db)
	if err != nil || after.SHA256 != before.SHA256 {
		t.Fatal("read-only plan changed schema", err)
	}
	var value string
	if err := f.db.Raw("SELECT value FROM model_plan_sentinel WHERE id=1").Scan(&value).Error; err != nil || value != sentinel {
		t.Fatal("read-only plan changed application data", err)
	}
	var afterLogCount int64
	if err := f.db.Table("operation_log").Count(&afterLogCount).Error; err != nil || afterLogCount != logCount {
		t.Fatal("read-only plan wrote business logs", err)
	}
	if bytes.Contains(raw, []byte(sentinel)) || bytes.Contains(raw, []byte("cloudnest-disposable-test")) {
		t.Fatal("plan read or returned application row values or a DSN password")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if failed, err := store.PlanModelSchema(ctx, f.db); err == nil || failed.SHA256 != "" || len(failed.Statements) != 0 {
		t.Fatal("cancelled plan exposed a trusted review artifact")
	}
	if strings.Contains(plan.ProvenanceNote, f.cfg.MySQLDSN) {
		t.Fatal("planner provenance disclosed DSN")
	}
}
