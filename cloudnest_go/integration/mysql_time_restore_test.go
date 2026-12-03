//go:build integration && legacyupgrade && timeexecutionrestore

package integration

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"cloudenest_go/internal/store"
)

// This opt-in drill owns a NEW guarded database. It restores only its own SQL
// snapshots, never a shared development database or a project/user directory.
func TestMySQLTimeExecutionBackupRestore(t *testing.T) {
	cfg := disposableConfig(t)
	probe, err := store.NewMySQL(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var objects int64
	if err := probe.Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE()").Scan(&objects).Error; err != nil || objects != 0 {
		t.Fatal("time restore drill requires a new empty private database", err)
	}
	pool, err := probe.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.Close()
	f := newFixture(t)
	file := f.upload(t, f.alice, "time-restore.txt", []byte("retained file content during time restore"))
	if err := f.db.Exec("UPDATE file SET create_time='2025-12-31 23:30:00',update_time='2020-01-02 03:04:05' WHERE id=?", file.ID).Error; err != nil {
		t.Fatal(err)
	}
	request := timeApplyRequest(t, f, timeSelection(file.ID, "create_time", "America/Phoenix"))
	gen := timeGeneration(t, f, file.ID)
	before := filepath.Join(t.TempDir(), "before.sql")
	legacyUpgradeDump(t, f.cfg, before)
	raw, err := os.ReadFile(before)
	if err != nil {
		t.Fatal(err)
	}
	beforeSHA := sha256.Sum256(raw)
	receipt, err := store.ApplyMySQLTime(t.Context(), f.db, f.cfg.MySQLDSN, request)
	if err != nil {
		t.Fatal(err)
	}
	after := filepath.Join(t.TempDir(), "after.sql")
	legacyUpgradeDump(t, f.cfg, after)
	raw, err = os.ReadFile(after)
	if err != nil {
		t.Fatal(err)
	}
	afterSHA := sha256.Sum256(raw)
	if _, err := store.RollbackMySQLTime(t.Context(), f.db, f.cfg.MySQLDSN, receipt); err != nil {
		t.Fatal(err)
	}
	if err := legacyUpgradeRestore(t, f.cfg, after, afterSHA); err != nil {
		t.Fatal(err)
	}
	again, err := store.ApplyMySQLTime(t.Context(), f.db, f.cfg.MySQLDSN, request)
	if err != nil || !reflect.DeepEqual(again, receipt) || timeGeneration(t, f, file.ID) != gen+1 {
		t.Fatal("restored committed journal could not recover exact receipt", err)
	}
	if _, err := store.RollbackMySQLTime(t.Context(), f.db, f.cfg.MySQLDSN, receipt); err != nil {
		t.Fatal(err)
	}
	if timeGeneration(t, f, file.ID) != gen+2 {
		t.Fatal("restored rollback did not fence old index generation")
	}
	if err := legacyUpgradeRestore(t, f.cfg, before, beforeSHA); err != nil {
		t.Fatal(err)
	}
	create, update := timeRaw(t, f, file.ID)
	if create != "2025-12-31 23:30:00.000000" || update != "2020-01-02 03:04:05.000000" || timeGeneration(t, f, file.ID) != gen {
		t.Fatal("original snapshot did not restore cells/outbox")
	}
	if _, err := store.RollbackMySQLTime(t.Context(), f.db, f.cfg.MySQLDSN, receipt); err == nil {
		t.Fatal("receipt missing from restored journal authorized rollback")
	}
	if err := store.CheckModelMigrationReady(f.db); err != nil {
		t.Fatal("SQL restore changed model schema", err)
	}
	t.Logf("actual private mysqldump/mysql restore: before=%x after=%x; original and committed snapshots verified", beforeSHA, afterSHA)
}
