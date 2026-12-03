//go:build integration

package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"cloudenest_go/internal/store"
	"cloudenest_go/model"
)

func timeApplyRequest(t *testing.T, f *fixture, selections ...store.MySQLTimeSelection) store.MySQLTimeApplyRequest {
	t.Helper()
	plan, err := store.PlanMySQLTime(context.Background(), f.db, f.cfg.MySQLDSN, store.MySQLTimePlanRequest{Version: 1, Cells: selections})
	if err != nil {
		t.Fatal(err)
	}
	return store.MySQLTimeApplyRequest{Version: 1, Plan: plan, BackupEvidence: "disposable-fixture/backup-reference", StoppedWritersEvidence: "disposable-fixture/no-application-workers"}
}

func timeSelection(id int64, column, zone string) store.MySQLTimeSelection {
	return store.MySQLTimeSelection{Table: "file", Column: column, RowID: id, SourceZone: zone, Evidence: "disposable-fixture/known-writer"}
}

func timeRaw(t *testing.T, f *fixture, id int64) (string, string) {
	t.Helper()
	var create, update string
	if err := f.db.Raw("SELECT DATE_FORMAT(create_time,'%Y-%m-%d %H:%i:%s.%f'),DATE_FORMAT(update_time,'%Y-%m-%d %H:%i:%s.%f') FROM file WHERE id=?", id).Row().Scan(&create, &update); err != nil {
		t.Fatal(err)
	}
	return create, update
}

func timeGeneration(t *testing.T, f *fixture, id int64) int64 {
	t.Helper()
	var job model.AIIndexJob
	if err := f.db.First(&job, "file_id=?", id).Error; err != nil {
		t.Fatal(err)
	}
	return job.Generation
}

func TestMySQLTimeExecutionCLIReceiptRecoveryAndCASRollback(t *testing.T) {
	f := newFixture(t)
	file := f.upload(t, f.alice, "time-apply.txt", []byte("timestamp executor must use actual stored content"))
	if err := f.db.Exec("UPDATE file SET create_time='2025-12-31 23:30:00',update_time='2025-11-02 01:30:00' WHERE id=?", file.ID).Error; err != nil {
		t.Fatal(err)
	}
	request := timeApplyRequest(t, f, timeSelection(file.ID, "create_time", "America/Phoenix"))
	binary := buildTimeCLI(t)
	gen := timeGeneration(t, f, file.ID)
	receipt := timeCLI(t, binary, f.cfg.MySQLDSN, "apply-mysql-time", request)
	again := timeCLI(t, binary, f.cfg.MySQLDSN, "apply-mysql-time", request)
	if !reflect.DeepEqual(receipt, again) || timeGeneration(t, f, file.ID) != gen+1 {
		t.Fatal("new CLI process failed durable receipt recovery")
	}
	create, update := timeRaw(t, f, file.ID)
	if create != "2026-01-01 06:30:00.000000" || update != "2025-11-02 01:30:00.000000" {
		t.Fatal("CLI conversion or ON UPDATE preservation failed")
	}
	rolled := timeCLI(t, binary, f.cfg.MySQLDSN, "rollback-mysql-time", receipt)
	again = timeCLI(t, binary, f.cfg.MySQLDSN, "rollback-mysql-time", receipt)
	if !reflect.DeepEqual(rolled, again) || timeGeneration(t, f, file.ID) != gen+2 {
		t.Fatal("new CLI process repeated rollback")
	}
}

func TestMySQLTimeExecutionMixedSourcesAndIndexFencing(t *testing.T) {
	f := newFixture(t)
	file := f.upload(t, f.alice, "time-mixed.txt", []byte("time-index-source"))
	folder := fixtureFolder(t, f, f.alice, "time-mixed-folder", 0)
	if err := f.db.Exec("UPDATE file SET create_time='2025-12-31 23:30:00',update_time='2025-11-02 01:30:00' WHERE id=?", file.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec("UPDATE file SET create_time=NULL,update_time='2025-12-31 23:00:00' WHERE id=?", folder.ID).Error; err != nil {
		t.Fatal(err)
	}
	offset := "-04:00"
	fold := timeSelection(file.ID, "update_time", "America/New_York")
	fold.SourceOffset = &offset
	request := timeApplyRequest(t, f, timeSelection(file.ID, "create_time", "America/Phoenix"), fold, timeSelection(folder.ID, "create_time", "+05:45"))
	gen := timeGeneration(t, f, file.ID)
	receipt, err := store.ApplyMySQLTime(context.Background(), f.db, f.cfg.MySQLDSN, request)
	if err != nil {
		t.Fatal(err)
	}
	create, update := timeRaw(t, f, file.ID)
	if create != "2026-01-01 06:30:00.000000" || update != "2025-11-02 05:30:00.000000" || timeGeneration(t, f, file.ID) != gen+1 {
		t.Fatal("mixed source conversion or forced generation failed")
	}
	var folderTime sql.NullString
	if err := f.db.Raw("SELECT CAST(create_time AS CHAR) FROM file WHERE id=?", folder.ID).Row().Scan(&folderTime); err != nil {
		t.Fatal(err)
	}
	if folderTime.Valid {
		t.Fatal("NULL converted to non-NULL")
	}
	for i := 0; i < 2; i++ {
		again, err := store.ApplyMySQLTime(context.Background(), f.db, f.cfg.MySQLDSN, request)
		if err != nil || !reflect.DeepEqual(again, receipt) || timeGeneration(t, f, file.ID) != gen+1 {
			t.Fatal("replay did not recover exact receipt", err)
		}
	}
	// A later application edit must reject the whole rollback, including the
	// otherwise unchanged create_time and its index generation.
	if err := f.db.Exec("UPDATE file SET update_time='2026-02-01 10:11:12' WHERE id=?", file.ID).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := store.RollbackMySQLTime(context.Background(), f.db, f.cfg.MySQLDSN, receipt); err == nil {
		t.Fatal("rollback overwrote a later business timestamp")
	}
	if got, _ := timeRaw(t, f, file.ID); got != create || timeGeneration(t, f, file.ID) != gen+1 {
		t.Fatal("rejected rollback partially wrote")
	}
	if err := f.db.Exec("UPDATE file SET update_time=? WHERE id=?", update, file.ID).Error; err != nil {
		t.Fatal(err)
	}
	rolled, err := store.RollbackMySQLTime(context.Background(), f.db, f.cfg.MySQLDSN, receipt)
	if err != nil {
		t.Fatal(err)
	}
	beforeCreate, beforeUpdate := timeRaw(t, f, file.ID)
	if beforeCreate != "2025-12-31 23:30:00.000000" || beforeUpdate != "2025-11-02 01:30:00.000000" || timeGeneration(t, f, file.ID) != gen+2 || rolled.Kind != "rollback" || rolled.ParentSHA256 != receipt.SHA256 {
		t.Fatal("rollback or reverse index fencing failed")
	}
	again, err := store.RollbackMySQLTime(context.Background(), f.db, f.cfg.MySQLDSN, receipt)
	if err != nil || !reflect.DeepEqual(again, rolled) || timeGeneration(t, f, file.ID) != gen+2 {
		t.Fatal("duplicate rollback wrote again", err)
	}
}

func TestMySQLTimeExecutionAtomicAuditFailureAndUnselectedClock(t *testing.T) {
	f := newFixture(t)
	file := f.upload(t, f.alice, "time-atomic.txt", []byte("timestamp atomic audit"))
	if err := f.db.Exec("UPDATE file SET create_time='2025-12-31 23:30:00',update_time='2020-01-02 03:04:05' WHERE id=?", file.ID).Error; err != nil {
		t.Fatal(err)
	}
	request := timeApplyRequest(t, f, timeSelection(file.ID, "create_time", "+05:45"))
	create, update := timeRaw(t, f, file.ID)
	gen := timeGeneration(t, f, file.ID)
	if err := f.db.Exec(`CREATE TRIGGER cn_time_test_audit_refusal BEFORE INSERT ON operation_log FOR EACH ROW BEGIN IF NEW.action='cn-time-apply' THEN SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT='isolated time audit refusal'; END IF; END`).Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.db.Exec("DROP TRIGGER IF EXISTS cn_time_test_audit_refusal") })
	if _, err := store.ApplyMySQLTime(context.Background(), f.db, f.cfg.MySQLDSN, request); err == nil {
		t.Fatal("audit failure did not abort")
	}
	gotCreate, gotUpdate := timeRaw(t, f, file.ID)
	if gotCreate != create || gotUpdate != update || timeGeneration(t, f, file.ID) != gen {
		t.Fatal("audit failure left cells or outbox modified")
	}
	if err := f.db.Exec("DROP TRIGGER cn_time_test_audit_refusal").Error; err != nil {
		t.Fatal(err)
	}
	receipt, err := store.ApplyMySQLTime(context.Background(), f.db, f.cfg.MySQLDSN, request)
	if err != nil {
		t.Fatal(err)
	}
	gotCreate, gotUpdate = timeRaw(t, f, file.ID)
	if gotCreate != "2025-12-31 17:45:00.000000" || gotUpdate != update {
		t.Fatal("unselected ON UPDATE clock changed")
	}
	if _, err := store.RollbackMySQLTime(context.Background(), f.db, f.cfg.MySQLDSN, receipt); err != nil {
		t.Fatal(err)
	}
	gotCreate, gotUpdate = timeRaw(t, f, file.ID)
	if gotCreate != create || gotUpdate != update {
		t.Fatal("rollback changed unselected clock")
	}
}

func TestMySQLTimeExecutionRevalidatesPlanAndReceipt(t *testing.T) {
	f := newFixture(t)
	folder := fixtureFolder(t, f, f.alice, "time-revalidate", 0)
	if err := f.db.Exec("UPDATE file SET create_time='2025-12-31 23:30:00',update_time='2020-01-02 03:04:05' WHERE id=?", folder.ID).Error; err != nil {
		t.Fatal(err)
	}
	original := timeApplyRequest(t, f, timeSelection(folder.ID, "create_time", "America/Phoenix"))
	clone := func() store.MySQLTimeApplyRequest {
		raw, _ := json.Marshal(original)
		var out store.MySQLTimeApplyRequest
		json.Unmarshal(raw, &out)
		return out
	}
	for _, change := range []func(*store.MySQLTimeApplyRequest){
		func(r *store.MySQLTimeApplyRequest) { r.BackupEvidence = "" },
		func(r *store.MySQLTimeApplyRequest) { r.StoppedWritersEvidence = "\n" },
		func(r *store.MySQLTimeApplyRequest) { r.Plan.Database = "other_database" },
		func(r *store.MySQLTimeApplyRequest) { r.Plan.ServerUUID = "other-server" },
		func(r *store.MySQLTimeApplyRequest) { r.Plan.Cells[0].Table = "file` WHERE 1=1 --" },
		func(r *store.MySQLTimeApplyRequest) { *r.Plan.Cells[0].After = "2030-01-01 00:00:00.000000" },
		func(r *store.MySQLTimeApplyRequest) { r.Plan.Cells[0].Definition.Extra = "drift" },
	} {
		r := clone()
		change(&r)
		r.Plan.SHA256 = ""
		raw, _ := json.Marshal(r.Plan)
		r.Plan.SHA256 = fmt.Sprintf("%x", sha256.Sum256(raw))
		if _, err := store.ApplyMySQLTime(context.Background(), f.db, f.cfg.MySQLDSN, r); err == nil {
			t.Fatal("edited public-hash plan accepted")
		}
	}
	// A stale but intact original value fails after an independent SQL edit.
	if err := f.db.Exec("UPDATE file SET create_time='2026-01-01 00:00:00',update_time=update_time WHERE id=?", folder.ID).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := store.ApplyMySQLTime(context.Background(), f.db, f.cfg.MySQLDSN, original); err == nil {
		t.Fatal("stale original accepted")
	}
	if err := f.db.Exec("UPDATE file SET create_time='2025-12-31 23:30:00',update_time=update_time WHERE id=?", folder.ID).Error; err != nil {
		t.Fatal(err)
	}
	receipt, err := store.ApplyMySQLTime(context.Background(), f.db, f.cfg.MySQLDSN, original)
	if err != nil {
		t.Fatal(err)
	}
	markerPlan, err := store.PlanMySQLTime(t.Context(), f.db, f.cfg.MySQLDSN, store.MySQLTimePlanRequest{Version: 1, Cells: []store.MySQLTimeSelection{{Table: "operation_log", Column: "create_time", RowID: receipt.AuditID, SourceZone: "America/Phoenix", Evidence: "test/protected-migration-receipt"}}})
	if err != nil {
		t.Fatal(err)
	}
	markerRequest := original
	markerRequest.Plan = markerPlan
	if _, err := store.ApplyMySQLTime(t.Context(), f.db, f.cfg.MySQLDSN, markerRequest); err == nil {
		t.Fatal("executor rewrote its own immutable audit clock")
	}
	receipt.DatabaseUser = "different-operator"
	receipt.SHA256 = ""
	raw, _ := json.Marshal(receipt)
	receipt.SHA256 = fmt.Sprintf("%x", sha256.Sum256(raw))
	if _, err := store.RollbackMySQLTime(context.Background(), f.db, f.cfg.MySQLDSN, receipt); err == nil {
		t.Fatal("forged public-hash receipt accepted")
	}
}

func TestMySQLTimeExecutionConcurrentInvocationsAndMicroseconds(t *testing.T) {
	f := newFixture(t)
	if err := f.db.Exec("ALTER TABLE file MODIFY create_time DATETIME(6) NULL DEFAULT CURRENT_TIMESTAMP(6)").Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := f.db.Exec("ALTER TABLE file MODIFY create_time DATETIME NULL DEFAULT CURRENT_TIMESTAMP").Error; err != nil {
			t.Error(err)
		}
	})
	file := f.upload(t, f.alice, "time-concurrent.txt", []byte("single generation despite concurrent time executors"))
	if err := f.db.Exec("UPDATE file SET create_time='2025-12-31 23:30:00.123456',update_time='2020-01-02 03:04:05' WHERE id=?", file.ID).Error; err != nil {
		t.Fatal(err)
	}
	request := timeApplyRequest(t, f, timeSelection(file.ID, "create_time", "+05:45"))
	gen := timeGeneration(t, f, file.ID)
	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make(chan store.MySQLTimeReceipt, 2)
	failures := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			receipt, err := store.ApplyMySQLTime(t.Context(), f.db, f.cfg.MySQLDSN, request)
			if err != nil {
				failures <- err
			} else {
				results <- receipt
			}
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	close(failures)
	var receipt store.MySQLTimeReceipt
	for got := range results {
		if receipt.AuditID != 0 && !reflect.DeepEqual(got, receipt) {
			t.Fatal("concurrent calls committed different receipts")
		}
		receipt = got
	}
	if receipt.AuditID == 0 {
		t.Fatal("neither concurrent executor succeeded")
	}
	for err := range failures {
		if err != store.ErrMySQLTimeApply {
			t.Fatal("unexpected concurrent failure", err)
		}
	}
	create, update := timeRaw(t, f, file.ID)
	if create != "2025-12-31 17:45:00.123456" || update != "2020-01-02 03:04:05.000000" || timeGeneration(t, f, file.ID) != gen+1 {
		t.Fatal("microseconds lost or concurrent duplicate write")
	}
	if _, err := store.RollbackMySQLTime(t.Context(), f.db, f.cfg.MySQLDSN, receipt); err != nil {
		t.Fatal(err)
	}
	create, update = timeRaw(t, f, file.ID)
	if create != "2025-12-31 23:30:00.123456" || update != "2020-01-02 03:04:05.000000" {
		t.Fatal("microseconds not restored")
	}
}

// These helpers are used by the actual CLI test, not a substitute executable.
func timeCLI(t *testing.T, binary, dsn, command string, input any) store.MySQLTimeReceipt {
	t.Helper()
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, command)
	cmd.Dir = t.TempDir()
	cmd.Env = []string{"MYSQL_DSN=" + dsn}
	cmd.Stdin = bytes.NewReader(raw)
	out, err := cmd.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			t.Fatalf("time CLI: %v %s", err, exit.Stderr)
		}
		t.Fatal(err)
	}
	if strings.Contains(string(out), "disposable-test-password") {
		t.Fatal("CLI leaked credentials")
	}
	var receipt store.MySQLTimeReceipt
	if err := json.Unmarshal(out, &receipt); err != nil {
		t.Fatal(err)
	}
	return receipt
}

func buildTimeCLI(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "cloudnest")
	if out, err := exec.Command("go", "build", "-o", binary, "../cmd/server").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v %s", err, out)
	}
	return binary
}
