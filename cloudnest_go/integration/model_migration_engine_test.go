//go:build integration && modelmigration

package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"cloudenest_go/internal/app"
	"cloudenest_go/internal/store"

	mysqldriver "github.com/go-sql-driver/mysql"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type modelMigrationBoundary struct {
	logger.Interface
	match  string
	cancel context.CancelFunc
	after  func()
	fired  bool
}

func (l *modelMigrationBoundary) LogMode(level logger.LogLevel) logger.Interface {
	l.Interface = l.Interface.LogMode(level)
	return l
}

func (l *modelMigrationBoundary) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	query, rows := fc()
	if !l.fired && err == nil && strings.HasPrefix(query, l.match) {
		l.fired = true
		if l.after != nil {
			l.after()
		} else {
			l.cancel()
		}
	}
	l.Interface.Trace(ctx, begin, func() (string, int64) { return query, rows }, err)
}

// This opt-in suite owns a brand-new guarded database. It never removes tables
// from an existing fixture/project database; each reset follows the initial
// zero-object proof and touches only this suite's private schema.
func TestVersionedModelMigration(t *testing.T) {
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
	var initial int64
	if err := db.Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE()").Scan(&initial).Error; err != nil || initial != 0 {
		t.Fatal("model migration suite requires a new empty disposable database", err)
	}
	reset := func(t *testing.T) {
		t.Helper()
		// The sole model FK points from storage_read_lease to storage.
		if err := db.Exec("DROP TABLE IF EXISTS storage_read_lease").Error; err != nil {
			t.Fatal(err)
		}
		var tables []string
		if err := db.Raw("SELECT table_name FROM information_schema.tables WHERE table_schema=DATABASE()").Scan(&tables).Error; err != nil {
			t.Fatal(err)
		}
		for _, table := range tables {
			if strings.ContainsAny(table, "`\\\x00") {
				t.Fatal("unexpected private table identifier")
			}
			if err := db.Exec("DROP TABLE `" + table + "`").Error; err != nil {
				t.Fatal(err)
			}
		}
		if err := db.Exec("DROP PROCEDURE IF EXISTS cn_agent_trigger_check_v2").Error; err != nil {
			t.Fatal(err)
		}
	}
	apply := func(t *testing.T) store.ModelMigrationPlan {
		t.Helper()
		plan, err := store.PlanModelMigration(t.Context(), db)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := json.Marshal(plan)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := store.DecodeModelMigrationPlan(strings.NewReader(string(encoded)))
		if err != nil {
			t.Fatal(err)
		}
		if err := store.ApplyModelMigration(t.Context(), db, decoded); err != nil {
			t.Fatal(err)
		}
		if err := store.CheckModelMigrationReady(db); err != nil {
			t.Fatal(err)
		}
		return plan
	}
	loadLegacy := func(t *testing.T, name string) {
		t.Helper()
		raw, err := os.ReadFile("../internal/store/migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		var catalog struct {
			Statements []store.ModelMigrationStatement `json:"statements"`
			Checksum   string                          `json:"statements_sha256"`
		}
		if err := json.Unmarshal(raw, &catalog); err != nil {
			t.Fatal(err)
		}
		canonical, _ := json.Marshal(catalog.Statements)
		if strings.ToLower(catalog.Checksum) != strings.ToLower(shaHex(canonical)) {
			t.Fatal("legacy fixture checksum mismatch")
		}
		if err := db.Connection(func(conn *gorm.DB) error {
			var mode, charset, collation, database string
			if err := conn.Raw("SELECT @@session.sql_mode,@@session.character_set_client,@@session.collation_connection,DATABASE()").Row().Scan(&mode, &charset, &collation, &database); err != nil {
				return err
			}
			defer conn.Exec("SET SESSION sql_mode=?,character_set_client=?,collation_connection=?", mode, charset, collation)
			for _, statement := range catalog.Statements {
				if statement.SQLMode != "" {
					if err := conn.Exec("SET SESSION sql_mode=?,character_set_client=?,collation_connection=?", statement.SQLMode, statement.Charset, statement.Collation).Error; err != nil {
						return err
					}
				}
				if err := conn.Exec(strings.ReplaceAll(statement.SQL, "{{DATABASE_HEX}}", strings.ToUpper(shaDatabaseHex(database)))).Error; err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("fresh_roundtrip_idempotency_and_drift", func(t *testing.T) {
		plan := apply(t)
		if plan.Mode != "migrate" || len(plan.Actions) != 47 {
			t.Fatalf("unexpected fresh plan: %s %d", plan.Mode, len(plan.Actions))
		}
		current, err := store.PlanModelMigration(t.Context(), db)
		if err != nil || current.Mode != "current" || len(current.Actions) != 0 {
			t.Fatal("not current", err)
		}
		if err := store.ApplyModelMigration(t.Context(), db, current); err != nil {
			t.Fatal(err)
		}
		if err := db.Exec("ALTER TABLE workspace DROP INDEX uq_workspace_root_v1").Error; err != nil {
			t.Fatal(err)
		}
		if err := store.CheckModelMigrationReady(db); !errors.Is(err, store.ErrModelMigrationDrift) {
			t.Fatal("startup accepted drift", err)
		}
		if _, err := store.PlanModelMigration(t.Context(), db); !errors.Is(err, store.ErrModelMigrationDrift) {
			t.Fatal("planner repaired drift", err)
		}
	})
	t.Run("connection_settings_restored_and_fk_disable_refused", func(t *testing.T) {
		reset(t)
		pool.SetMaxOpenConns(1)
		defer pool.SetMaxOpenConns(0)
		var mode, charset, collation string
		if err := db.Raw("SELECT @@session.sql_mode,@@session.character_set_client,@@session.collation_connection").Row().Scan(&mode, &charset, &collation); err != nil {
			t.Fatal(err)
		}
		defer db.Exec("SET SESSION sql_mode=?,character_set_client=?,collation_connection=?", mode, charset, collation)
		if err := db.Exec("SET SESSION foreign_key_checks=0").Error; err != nil {
			t.Fatal(err)
		}
		if _, err := store.PlanModelMigration(t.Context(), db); !errors.Is(err, store.ErrModelMigration) {
			t.Fatal("disabled foreign key checks accepted", err)
		}
		if err := db.Exec("SET SESSION foreign_key_checks=1,sql_mode='',character_set_client='utf8mb4',collation_connection='utf8mb4_bin'").Error; err != nil {
			t.Fatal(err)
		}
		apply(t)
		var afterMode, afterCharset, afterCollation string
		if err := db.Raw("SELECT @@session.sql_mode,@@session.character_set_client,@@session.collation_connection").Row().Scan(&afterMode, &afterCharset, &afterCollation); err != nil {
			t.Fatal(err)
		}
		if afterMode != "" || afterCharset != "utf8mb4" || afterCollation != "utf8mb4_bin" {
			t.Fatal("migration leaked connection settings", afterMode, afterCharset, afterCollation)
		}
	})
	t.Run("equivalent_explicit_charset_preserves_identity_but_real_drift_fails", func(t *testing.T) {
		reset(t)
		apply(t)
		if err := db.Exec("ALTER TABLE file MODIFY filename VARCHAR(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci NOT NULL").Error; err != nil {
			t.Fatal(err)
		}
		var name, definition string
		if err := db.Raw("SHOW CREATE TABLE file").Row().Scan(&name, &definition); err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(definition, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "`filename`") {
				t.Logf("restored equivalent definition: %s", strings.TrimSpace(line))
			}
		}
		if err := store.CheckModelMigrationReady(db); err != nil {
			t.Fatal("equivalent explicit defaults changed model identity", err)
		}
		current, err := store.PlanModelMigration(t.Context(), db)
		if err != nil || current.Mode != "current" {
			t.Fatal("equivalent defaults forced re-adoption", err)
		}
		if err := db.Exec("ALTER TABLE file MODIFY filename VARCHAR(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL").Error; err != nil {
			t.Fatal(err)
		}
		if err := store.CheckModelMigrationReady(db); err == nil {
			t.Fatal("actual comparison change bypassed the recorded schema fingerprint")
		}
	})
	t.Run("adopt_existing_binary_filename_without_changing_comparison", func(t *testing.T) {
		reset(t)
		loadLegacy(t, "20261114_00_legacy_models.json")
		if err := db.Exec("ALTER TABLE file MODIFY filename VARCHAR(255) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL").Error; err != nil {
			t.Fatal(err)
		}
		if err := store.MigrateFileNames(t.Context(), db); err != nil {
			t.Fatal(err)
		}
		if err := db.Exec("INSERT INTO file(user_id,filename,is_folder) VALUES(801,'Case-sensitive',1),(801,'CASE-SENSITIVE',1)").Error; err != nil {
			t.Fatal(err)
		}
		plan := apply(t)
		for _, action := range plan.Actions {
			if action.Table == "file" && action.Name == "filename" {
				t.Fatal("plan attempted to convert existing filename comparison")
			}
		}
		var count int64
		if err := db.Raw("SELECT COUNT(*) FROM file WHERE user_id=801 AND filename='Case-sensitive'").Scan(&count).Error; err != nil || count != 1 {
			t.Fatal("binary comparison changed", err)
		}
		if err := db.Raw("SELECT COUNT(*) FROM file WHERE user_id=801").Scan(&count).Error; err != nil || count != 2 {
			t.Fatal("case-distinct history was rewritten", err)
		}
	})
	t.Run("ddl_commit_before_checkpoint_resumes", func(t *testing.T) {
		reset(t)
		plan, err := store.PlanModelMigration(t.Context(), db)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		boundary := &modelMigrationBoundary{Interface: logger.Default.LogMode(logger.Silent), match: plan.ReviewSQL[0], cancel: cancel}
		err = store.ApplyModelMigration(ctx, db.Session(&gorm.Session{Logger: boundary}), plan)
		if err == nil || !boundary.fired {
			t.Fatal("DDL boundary was not exercised", err)
		}
		var step uint64
		if err := db.Raw("SELECT step FROM cloudnest_model_migration").Scan(&step).Error; err != nil || step != 0 {
			t.Fatal("DDL was falsely checkpointed", step, err)
		}
		var count int64
		if err := db.Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name=?", plan.Actions[0].Table).Scan(&count).Error; err != nil || count != 1 {
			t.Fatal("DDL did not commit", err)
		}
		if err := store.CheckModelMigrationReady(db); err == nil {
			t.Fatal("incomplete migration allowed startup")
		}
		resumed := apply(t)
		if resumed.Mode != "resume" || resumed.JournalStep != 0 || resumed.JournalPlanSHA != plan.SHA256 {
			t.Fatal("resume did not retain original intent")
		}
	})
	t.Run("forged_stale_and_cross_target_plans_write_nothing", func(t *testing.T) {
		reset(t)
		plan, err := store.PlanModelMigration(t.Context(), db)
		if err != nil {
			t.Fatal(err)
		}
		before, err := store.AuditSchema(t.Context(), db)
		if err != nil {
			t.Fatal(err)
		}
		for _, change := range []func(*store.ModelMigrationPlan){
			func(p *store.ModelMigrationPlan) { p.ServerUUID = "unrelated-server" },
			func(p *store.ModelMigrationPlan) { p.DatabaseUser = "other@localhost" },
			func(p *store.ModelMigrationPlan) { p.Database = "other_database" },
			func(p *store.ModelMigrationPlan) { p.ReviewSQL = append(p.ReviewSQL, "DROP TABLE user") },
			func(p *store.ModelMigrationPlan) { p.Actions[0].Kind = "arbitrary_sql" },
			func(p *store.ModelMigrationPlan) { p.Mode = "current" },
		} {
			encoded, _ := json.Marshal(plan)
			var forged store.ModelMigrationPlan
			if err := json.Unmarshal(encoded, &forged); err != nil {
				t.Fatal(err)
			}
			change(&forged)
			forged.SHA256 = ""
			encoded, _ = json.Marshal(forged)
			forged.SHA256 = shaHex(encoded)
			if err := store.ApplyModelMigration(t.Context(), db, forged); !errors.Is(err, store.ErrModelMigration) {
				t.Fatal("forged plan accepted or failed without validation", err)
			}
			after, err := store.AuditSchema(t.Context(), db)
			if err != nil || after.SHA256 != before.SHA256 {
				t.Fatal("forged plan modified database", err)
			}
		}
		if err := db.Exec("CREATE TABLE stale_plan_sentinel(id BIGINT PRIMARY KEY) ENGINE=InnoDB").Error; err != nil {
			t.Fatal(err)
		}
		if err := store.ApplyModelMigration(t.Context(), db, plan); !errors.Is(err, store.ErrModelMigration) {
			t.Fatal("stale plan accepted", err)
		}
		var count int64
		if err := db.Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE()").Scan(&count).Error; err != nil || count != 1 {
			t.Fatal("stale plan started application DDL", err)
		}
	})
	t.Run("independent_connection_lock_blocks_second_executor", func(t *testing.T) {
		reset(t)
		plan, err := store.PlanModelMigration(t.Context(), db)
		if err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256([]byte(strings.ToLower(plan.Database)))
		lock := fmt.Sprintf("cn:model:%x", digest[:20])
		if err := db.Connection(func(owner *gorm.DB) error {
			var acquired int
			if err := owner.Raw("SELECT GET_LOCK(?,0)", lock).Row().Scan(&acquired); err != nil {
				return err
			}
			if acquired != 1 {
				return fmt.Errorf("fixture did not acquire lock")
			}
			defer owner.Exec("DO RELEASE_LOCK(?)", lock)
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			if err := store.ApplyModelMigration(ctx, db, plan); !errors.Is(err, store.ErrModelMigrationBusy) {
				return fmt.Errorf("second executor bypassed lock: %w", err)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		apply(t)
	})
	t.Run("sigkill_after_ddl_is_recoverable", func(t *testing.T) {
		reset(t)
		plan, err := store.PlanModelMigration(t.Context(), db)
		if err != nil {
			t.Fatal(err)
		}
		private := t.TempDir()
		planPath, signalPath := filepath.Join(private, "plan.json"), filepath.Join(private, "ddl-committed")
		encoded, _ := json.Marshal(plan)
		if err := os.WriteFile(planPath, encoded, 0600); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		child := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestModelMigrationCrashChild$")
		child.Env = append(os.Environ(), "CLOUDNEST_MODEL_MIGRATION_CRASH_PLAN="+planPath, "CLOUDNEST_MODEL_MIGRATION_CRASH_SIGNAL="+signalPath)
		if err := child.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if child.ProcessState == nil {
				child.Process.Kill()
				child.Wait()
			}
		})
		deadline := time.Now().Add(10 * time.Second)
		for {
			if _, err := os.Stat(signalPath); err == nil {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("child did not reach committed DDL boundary")
			}
			time.Sleep(20 * time.Millisecond)
		}
		if err := child.Process.Kill(); err != nil {
			t.Fatal(err)
		}
		if err := child.Wait(); err == nil {
			t.Fatal("child was not killed")
		}
		if err := store.CheckModelMigrationReady(db); err == nil {
			t.Fatal("SIGKILL left an accepted incomplete database")
		}
		resumed := apply(t)
		if resumed.Mode != "resume" || resumed.JournalStep != 0 || resumed.JournalPlanSHA != plan.SHA256 {
			t.Fatal("SIGKILL lost intent/checkpoint")
		}
	})
	t.Run("history_dml_marker_and_checkpoint_roll_back_together", func(t *testing.T) {
		reset(t)
		loadLegacy(t, "20261114_00_legacy_models.json")
		for _, query := range []string{
			"INSERT INTO device(id,user_id,device_name) VALUES(701,702,'legacy-device')",
			"INSERT INTO frp_config(id,device_id,config_text) VALUES(703,701,'opaque-private-config-sentinel')",
			"DELETE FROM frp_reservation_schema",
			"INSERT INTO agent_command(id,device_id,credential_id,request_id,action,requested_config_id,config_id,config_sha256,status,attempts,claim_id,lease_id,expires_at,created_at,result_code) VALUES(REPEAT('a',32),701,REPEAT('b',32),REPEAT('c',32),'deploy_config',703,703,REPEAT('d',64),'pending',0,'','',UTC_TIMESTAMP(6)+INTERVAL 1 HOUR,UTC_TIMESTAMP(6),'')",
		} {
			if err := db.Exec(query).Error; err != nil {
				t.Fatal(err)
			}
		}
		plan, err := store.PlanModelMigration(t.Context(), db)
		if err != nil {
			t.Fatal(err)
		}
		encoded, _ := json.Marshal(plan)
		if strings.Contains(string(encoded), "opaque-private-config-sentinel") {
			t.Fatal("plan disclosed configuration content")
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		boundary := &modelMigrationBoundary{Interface: logger.Default.LogMode(logger.Silent), match: "INSERT INTO frp_reservation_schema(id,version)", cancel: cancel}
		if err := store.ApplyModelMigration(ctx, db.Session(&gorm.Session{Logger: boundary}), plan); err == nil || !boundary.fired {
			t.Fatal("DML failure boundary not exercised", err)
		}
		var count int64
		for _, table := range []string{"frp_reservation", "frp_reservation_schema"} {
			if err := db.Table(table).Count(&count).Error; err != nil || count != 0 {
				t.Fatal("history or marker survived rollback", table, count, err)
			}
		}
		var status string
		if err := db.Raw("SELECT status FROM agent_command WHERE id=REPEAT('a',32)").Scan(&status).Error; err != nil || status != "pending" {
			t.Fatal("queue cancellation survived rollback", err)
		}
		resumed := apply(t)
		if resumed.Mode != "resume" {
			t.Fatal("not resumed")
		}
		if err := db.Raw("SELECT COUNT(*) FROM frp_reservation WHERE owner_id=702 AND device_id=701 AND config_id=703 AND server_id=0 AND credential_id='' AND kind='unknown' AND resource='' AND reference='legacy-config:703'").Scan(&count).Error; err != nil || count != 1 {
			t.Fatal("historical claim not retained exactly once", err)
		}
		if err := db.Raw("SELECT status FROM agent_command WHERE id=REPEAT('a',32)").Scan(&status).Error; err != nil || status != "cancelled" {
			t.Fatal("old unreserved command not cancelled", err)
		}
	})
	for _, conflict := range []string{"live_photo", "frp_domain", "workspace_root", "missing_required_column"} {
		t.Run("preflight_"+conflict+"_preserves_rows_and_schema", func(t *testing.T) {
			reset(t)
			loadLegacy(t, "20261021_00_legacy_models.json")
			queries := map[string][]string{
				"live_photo":              {"INSERT INTO live_photo(image_file_id,video_file_id) VALUES(10,20),(20,30)"},
				"frp_domain":              {"INSERT INTO frp_mapping(device_id,local_port,remote_port,domain) VALUES(1,80,20080,'EXAMPLE.COM.'),(2,80,20081,'http://example.com')"},
				"workspace_root":          {"ALTER TABLE workspace ADD COLUMN root_file_id BIGINT DEFAULT NULL", "INSERT INTO workspace(name,owner_id,root_file_id) VALUES('one',1,99),('two',2,99)"},
				"missing_required_column": {"INSERT INTO user(username,password) VALUES('retained-identity','retained-hash')", "ALTER TABLE user DROP COLUMN username"},
			}[conflict]
			for _, query := range queries {
				if err := db.Exec(query).Error; err != nil {
					t.Fatal(err)
				}
			}
			before, err := store.AuditSchema(t.Context(), db)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := store.PlanModelMigration(t.Context(), db); !errors.Is(err, store.ErrModelMigrationDrift) {
				t.Fatal("conflict not rejected", err)
			}
			after, err := store.AuditSchema(t.Context(), db)
			if err != nil || after.SHA256 != before.SHA256 {
				t.Fatal("preflight changed schema", err)
			}
		})
	}
	for _, name := range []string{"20261021_00_legacy_models.json", "20261114_00_legacy_models.json"} {
		t.Run("legacy_"+name, func(t *testing.T) {
			reset(t)
			loadLegacy(t, name)
			for _, query := range []string{
				"INSERT INTO user(id,username,password,status) VALUES(9001,'legacy-member','opaque-existing-password-hash',1)",
				"INSERT INTO role(id,role_name) VALUES(9001,'legacy-reader')",
				"INSERT INTO user_role(user_id,role_id) VALUES(9001,9001)",
				"INSERT INTO user_path_permission(user_id,path,method) VALUES(9001,'/api/files','GET')",
				"INSERT INTO workspace(id,name,owner_id) VALUES(9001,'old-space',9001)",
				"INSERT INTO file(id,user_id,filename,workspace_id,is_folder) VALUES(9001,9001,'retained.txt',9001,0)",
			} {
				if err := db.Exec(query).Error; err != nil {
					t.Fatal(err)
				}
			}
			if strings.Contains(name, "20261114") {
				if err := db.Exec("UPDATE user SET auth_version=17 WHERE id=9001").Error; err != nil {
					t.Fatal(err)
				}
			}
			plan := apply(t)
			if len(plan.Actions) == 0 {
				t.Fatal("legacy upgrade did no work")
			}
			var row struct {
				Username, Password string
				AuthVersion        uint64
			}
			if err := db.Raw("SELECT username,password,auth_version FROM user WHERE id=9001").Scan(&row).Error; err != nil {
				t.Fatal(err)
			}
			wantedVersion := uint64(0)
			if strings.Contains(name, "20261114") {
				wantedVersion = 17
			}
			if row.Username != "legacy-member" || row.Password != "opaque-existing-password-hash" || row.AuthVersion != wantedVersion {
				t.Fatal("upgrade changed credentials/revocations")
			}
			var count int64
			if err := db.Raw("SELECT COUNT(*) FROM workspace WHERE id=9001 AND root_file_id IS NULL").Scan(&count).Error; err != nil || count != 1 {
				t.Fatal("upgrade inferred legacy root access", err)
			}
			if err := db.Raw("SELECT COUNT(*) FROM user_role ur JOIN role r ON r.id=ur.role_id WHERE ur.user_id=9001 AND r.role_name='legacy-reader'").Scan(&count).Error; err != nil || count != 1 {
				t.Fatal("role changed", err)
			}
			if err := db.Raw("SELECT COUNT(*) FROM file WHERE id=9001 AND filename='retained.txt' AND workspace_id=9001").Scan(&count).Error; err != nil || count != 1 {
				t.Fatal("file was modified", err)
			}
		})
	}
	t.Run("independent_extension_ddl_before_ledger_remains_recoverable", func(t *testing.T) {
		reset(t)
		loadLegacy(t, "20261114_00_legacy_models.json")
		if err := store.MigrateFileNames(t.Context(), db); err != nil {
			t.Fatal(err)
		}
		if err := db.Exec("ALTER TABLE file ADD INDEX idx_cn_file_storage_v1(storage_id), ADD CONSTRAINT cn_file_storage_v1 FOREIGN KEY(storage_id) REFERENCES storage(id) ON DELETE RESTRICT ON UPDATE RESTRICT").Error; err != nil {
			t.Fatal(err)
		}
		apply(t)
		if err := store.CheckFileSchema(db); err == nil {
			t.Fatal("partial independent migrations allowed normal startup")
		}
		if err := store.MigrateStorageReferences(t.Context(), db); err != nil {
			t.Fatal("independent DDL/ledger recovery was blocked", err)
		}
		if err := store.CheckFileSchema(db); err != nil {
			t.Fatal(err)
		}
		if err := store.CheckModelMigrationReady(db); err != nil {
			t.Fatal(err)
		}
	})
	for _, query := range []string{
		"UPDATE cloudnest_model_migration SET version='unknown-future-version'",
		"UPDATE cloudnest_model_migration SET program_checksum=REPEAT('0',64)",
		"UPDATE cloudnest_model_migration SET step=999",
		"UPDATE cloudnest_model_migration SET plan_json='{}'",
		"UPDATE cloudnest_model_migration SET plan_json=REPEAT(CONVERT(0xE4B8AD USING utf8mb4),400000)",
		"ALTER TABLE cloudnest_model_migration ALTER COLUMN step SET DEFAULT 5",
	} {
		t.Run("invalid_journal_"+shaHex([]byte(query))[:8], func(t *testing.T) {
			reset(t)
			apply(t)
			if err := db.Exec(query).Error; err != nil {
				t.Fatal(err)
			}
			if err := store.CheckModelMigrationReady(db); err == nil {
				t.Fatal("startup accepted invalid journal")
			}
			if _, err := store.PlanModelMigration(t.Context(), db); err == nil {
				t.Fatal("planner rewrote invalid journal")
			}
		})
	}
	t.Run("production_cli_and_actual_file_api", func(t *testing.T) {
		reset(t)
		binary := filepath.Join(t.TempDir(), "cloudnest")
		if output, err := exec.CommandContext(t.Context(), "go", "build", "-o", binary, "../cmd/server").CombinedOutput(); err != nil {
			t.Fatalf("build production CLI: %v %s", err, output)
		}
		work := t.TempDir()
		command := func(kind string, input []byte) ([]byte, error) {
			cmd := exec.CommandContext(t.Context(), binary, kind)
			cmd.Dir = work
			cmd.Env = []string{"MYSQL_DSN=" + cfg.MySQLDSN, "CLOUDNEST_FRP_KEY_FILE=" + filepath.Join(work, "unrelated-missing-key")}
			if input != nil {
				cmd.Stdin = bytes.NewReader(input)
			}
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			err := cmd.Run()
			if err != nil {
				return nil, fmt.Errorf("%s: %w %s", kind, err, stderr.String())
			}
			return stdout.Bytes(), nil
		}
		if _, err := command("migrate", nil); err == nil {
			t.Fatal("old unplanned migrate succeeded")
		}
		v1, err := command("plan-model-schema", nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := command("apply-model-migrations", v1); err == nil {
			t.Fatal("review-only v1 artifact became write authority")
		}
		plan, err := command("plan-model-migrations", nil)
		if err != nil {
			t.Fatal(err)
		}
		var count int64
		if err := db.Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE()").Scan(&count).Error; err != nil || count != 0 {
			t.Fatal("planning or rejected input wrote schema", err)
		}
		if _, err := command("apply-model-migrations", plan); err != nil {
			t.Fatal(err)
		}
		if _, err := command("migrate", plan); err == nil {
			t.Fatal("stale original plan replayed")
		}
		current, err := command("plan-model-migrations", nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := command("migrate", current); err != nil {
			t.Fatal("reviewed current alias failed", err)
		}
		for _, migrate := range []func(context.Context, *gorm.DB) error{store.MigrateFileNames, store.MigrateStorageReferences} {
			if err := migrate(t.Context(), db); err != nil {
				t.Fatal(err)
			}
		}
		if err := store.CheckFileSchema(db); err != nil {
			t.Fatal(err)
		}
		if err := store.CheckAgentSchema(db); err != nil {
			t.Fatal(err)
		}
		if err := store.CheckModelMigrationReady(db); err != nil {
			t.Fatal(err)
		}
		// A SELECT/EXECUTE account can use the read-only startup gate without
		// seeing routine bodies or gaining DDL privileges for normal runtime.
		parsed, err := mysqldriver.ParseDSN(cfg.MySQLDSN)
		if err != nil {
			t.Fatal(err)
		}
		parsed.User = "cloudnest_schema_reader"
		readerCfg := cfg
		readerCfg.MySQLDSN = parsed.FormatDSN()
		reader, err := store.NewMySQL(readerCfg)
		if err != nil {
			t.Fatal(err)
		}
		readerPool, err := reader.DB()
		if err != nil {
			t.Fatal(err)
		}
		defer readerPool.Close()
		if err := store.CheckModelMigrationReady(reader); err != nil {
			t.Fatal("read-only startup required migration privileges", err)
		}
		if _, err := store.PlanModelMigration(t.Context(), reader); !errors.Is(err, store.ErrSchemaAuditVisibility) {
			t.Fatal("operator plan accepted hidden definitions", err)
		}
		const password = "versioned-engine-fixture-password-2026"
		if err := store.BootstrapAdminUser(db, password); err != nil {
			t.Fatal(err)
		}
		rdb, err := store.NewRedis(t.Context(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer rdb.Close()
		f := &fixture{cfg: cfg, db: db, rdb: rdb, router: fixtureRouter(app.NewContainer(cfg, db, rdb).NewRouter()), remoteAddr: "[2001:db8:1::999]:12345"}
		var login struct {
			Token string `json:"token"`
		}
		decode(t, f.json(t, "POST", "/api/auth/login", "", map[string]any{"username": "admin", "password": password}, 200), &login)
		if login.Token == "" {
			t.Fatal("missing actual login")
		}
		payload := []byte("production versioned migration actual file bytes")
		file := f.upload(t, login.Token, "versioned-proof.txt", payload)
		download := f.request(t, "GET", fmt.Sprintf("/api/files/%d/download", file.ID), login.Token, "", nil, 200)
		if !bytes.Equal(download.Body.Bytes(), payload) {
			t.Fatal("versioned migration broke file bytes")
		}
	})
}

func shaHex(raw []byte) string              { return fmt.Sprintf("%x", sha256.Sum256(raw)) }
func shaDatabaseHex(database string) string { return fmt.Sprintf("%x", []byte(database)) }

func TestModelMigrationCrashChild(t *testing.T) {
	path := os.Getenv("CLOUDNEST_MODEL_MIGRATION_CRASH_PLAN")
	if path == "" {
		t.Skip("owned crash child only")
	}
	cfg := disposableConfig(t)
	input, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	plan, err := store.DecodeModelMigrationPlan(input)
	if err != nil {
		t.Fatal(err)
	}
	db, err := store.NewMySQL(cfg)
	if err != nil {
		t.Fatal(err)
	}
	boundary := &modelMigrationBoundary{Interface: logger.Default.LogMode(logger.Silent), match: plan.ReviewSQL[0], after: func() {
		if err := os.WriteFile(os.Getenv("CLOUDNEST_MODEL_MIGRATION_CRASH_SIGNAL"), []byte("DDL committed; checkpoint pending"), 0600); err != nil {
			t.Fatal(err)
		}
		select {}
	}}
	if err := store.ApplyModelMigration(t.Context(), db.Session(&gorm.Session{Logger: boundary}), plan); err != nil {
		t.Fatal(err)
	}
	t.Fatal("crash child unexpectedly completed")
}
