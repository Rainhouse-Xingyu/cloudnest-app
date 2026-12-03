//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"cloudenest_go/internal/store"
	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestSchemaAuditDetectsDefinitionAndLedgerDriftWithoutReadingData(t *testing.T) {
	f := newFixture(t)
	execSQL := func(t *testing.T, statement string, args ...any) {
		t.Helper()
		if err := f.db.Exec(statement, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	execSQL(t, "CREATE TABLE schema_audit_parent (id BIGINT PRIMARY KEY) ENGINE=InnoDB")
	execSQL(t, `CREATE TABLE schema_audit_probe (
		id BIGINT AUTO_INCREMENT PRIMARY KEY,parent_id BIGINT NULL,
		payload VARCHAR(64) NULL DEFAULT NULL,
		generated_value BIGINT GENERATED ALWAYS AS (parent_id+1) VIRTUAL,
		KEY audit_pair_idx(payload,parent_id),
		KEY audit_parent_support(parent_id),
		CONSTRAINT audit_parent_fk FOREIGN KEY(parent_id) REFERENCES schema_audit_parent(id) ON DELETE RESTRICT,
		CONSTRAINT audit_positive CHECK(parent_id IS NULL OR parent_id>0)) ENGINE=InnoDB`)
	const trigger = "CREATE TRIGGER schema_audit_probe_insert BEFORE INSERT ON schema_audit_probe FOR EACH ROW SET NEW.payload=COALESCE(NEW.payload,'private-probe-body')"
	execSQL(t, trigger)
	t.Cleanup(func() {
		f.db.Exec("DROP TABLE IF EXISTS schema_audit_probe")
		f.db.Exec("DROP TABLE IF EXISTS schema_audit_parent")
	})
	audit := func(t *testing.T) store.SchemaAudit {
		t.Helper()
		report, err := store.AuditSchema(context.Background(), f.db)
		if err != nil {
			t.Fatal(err)
		}
		if !report.Stable || len(report.SHA256) != 64 || report.Database != "cloudnest_test" || report.ServerUUID == "" || report.ProvenanceNote == "" || len(report.Groups) < 12 {
			t.Fatal("missing identity, fingerprint or visibility boundary")
		}
		return report
	}
	before := audit(t)
	execSQL(t, "INSERT INTO schema_audit_parent(id) VALUES(1)")
	execSQL(t, "INSERT INTO schema_audit_probe(parent_id) VALUES(1)")
	if after := audit(t); after.SHA256 != before.SHA256 {
		t.Fatal("row values or AUTO_INCREMENT counters contaminated schema fingerprint")
	}
	for _, test := range []struct{ name, change, restore string }{
		{"null-default-versus-empty", "ALTER TABLE schema_audit_probe ALTER payload SET DEFAULT ''", "ALTER TABLE schema_audit_probe ALTER payload SET DEFAULT NULL"},
		{"column-width", "ALTER TABLE schema_audit_probe MODIFY payload VARCHAR(128) NULL DEFAULT NULL", "ALTER TABLE schema_audit_probe MODIFY payload VARCHAR(64) NULL DEFAULT NULL"},
		{"index-column-order", "ALTER TABLE schema_audit_probe DROP INDEX audit_pair_idx,ADD INDEX audit_pair_idx(parent_id,payload)", "ALTER TABLE schema_audit_probe DROP INDEX audit_pair_idx,ADD INDEX audit_pair_idx(payload,parent_id)"},
		{"index-visibility", "ALTER TABLE schema_audit_probe ALTER INDEX audit_pair_idx INVISIBLE", "ALTER TABLE schema_audit_probe ALTER INDEX audit_pair_idx VISIBLE"},
		{"generated-expression", "ALTER TABLE schema_audit_probe MODIFY generated_value BIGINT GENERATED ALWAYS AS (parent_id+2) VIRTUAL", "ALTER TABLE schema_audit_probe MODIFY generated_value BIGINT GENERATED ALWAYS AS (parent_id+1) VIRTUAL"},
		{"check-enforcement", "ALTER TABLE schema_audit_probe ALTER CHECK audit_positive NOT ENFORCED", "ALTER TABLE schema_audit_probe ALTER CHECK audit_positive ENFORCED"},
	} {
		t.Run(test.name, func(t *testing.T) {
			execSQL(t, test.change)
			if audit(t).SHA256 == before.SHA256 {
				t.Fatal("definition drift was invisible")
			}
			execSQL(t, test.restore)
			if audit(t).SHA256 != before.SHA256 {
				t.Fatal("restored definition did not recover its original fingerprint")
			}
		})
	}
	t.Run("foreign-key-delete-rule", func(t *testing.T) {
		execSQL(t, "ALTER TABLE schema_audit_probe DROP FOREIGN KEY audit_parent_fk")
		execSQL(t, "ALTER TABLE schema_audit_probe ADD CONSTRAINT audit_parent_fk FOREIGN KEY(parent_id) REFERENCES schema_audit_parent(id) ON DELETE CASCADE")
		if audit(t).SHA256 == before.SHA256 {
			t.Fatal("foreign-key action drift was invisible")
		}
		execSQL(t, "ALTER TABLE schema_audit_probe DROP FOREIGN KEY audit_parent_fk")
		execSQL(t, "ALTER TABLE schema_audit_probe ADD CONSTRAINT audit_parent_fk FOREIGN KEY(parent_id) REFERENCES schema_audit_parent(id) ON DELETE RESTRICT")
		if audit(t).SHA256 != before.SHA256 {
			t.Fatal("restored foreign-key action did not recover fingerprint")
		}
	})
	t.Run("trigger-body", func(t *testing.T) {
		execSQL(t, "DROP TRIGGER schema_audit_probe_insert")
		execSQL(t, strings.Replace(trigger, "private-probe-body", "changed-private-probe-body", 1))
		if audit(t).SHA256 == before.SHA256 {
			t.Fatal("trigger drift was invisible")
		}
		execSQL(t, "DROP TRIGGER schema_audit_probe_insert")
		execSQL(t, trigger)
		if audit(t).SHA256 != before.SHA256 {
			t.Fatal("trigger creation timestamp contaminated fingerprint")
		}
	})
	t.Run("migration-checksum", func(t *testing.T) {
		var ledger struct{ Version, Checksum string }
		if err := f.db.Raw("SELECT version,checksum FROM cloudnest_schema_migration ORDER BY version LIMIT 1").Scan(&ledger).Error; err != nil || ledger.Version == "" {
			t.Fatal("fixture migration ledger missing", err)
		}
		execSQL(t, "UPDATE cloudnest_schema_migration SET checksum=? WHERE version=?", strings.Repeat("f", 64), ledger.Version)
		if audit(t).SHA256 == before.SHA256 {
			t.Fatal("ledger drift was invisible")
		}
		execSQL(t, "UPDATE cloudnest_schema_migration SET checksum=? WHERE version=?", ledger.Checksum, ledger.Version)
	})
	var logsBefore int64
	if err := f.db.Table("operation_log").Count(&logsBefore).Error; err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(t.TempDir(), "cloudnest")
	if output, err := exec.Command("go", "build", "-o", binary, "../cmd/server").CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, output)
	}
	command := exec.Command(binary, "audit-schema")
	command.Dir = t.TempDir()
	command.Env = []string{"MYSQL_DSN=" + f.cfg.MySQLDSN, "CLOUDNEST_FRP_KEY_FILE=" + filepath.Join(t.TempDir(), "unrelated-missing-key.json")}
	var output, diagnostic bytes.Buffer
	command.Stdout, command.Stderr = &output, &diagnostic
	if err := command.Run(); err != nil {
		t.Fatalf("read-only CLI needs more than DSN: %v %s", err, diagnostic.String())
	}
	var cli store.SchemaAudit
	if err := json.Unmarshal(output.Bytes(), &cli); err != nil || cli.SHA256 != before.SHA256 || !cli.Stable {
		t.Fatal("CLI changed report or schema", err)
	}
	if strings.Contains(output.String(), "private-probe-body") || strings.Contains(output.String(), "cloudnest-disposable-test") {
		t.Fatal("definition body or fixture password leaked")
	}
	var payload string
	if err := f.db.Raw("SELECT payload FROM schema_audit_probe WHERE id=1").Scan(&payload).Error; err != nil || payload != "private-probe-body" {
		t.Fatal("audit changed application data", err)
	}
	var logsAfter int64
	if err := f.db.Table("operation_log").Count(&logsAfter).Error; err != nil || logsAfter != logsBefore {
		t.Fatal("audit wrote business logs", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if result, err := store.AuditSchema(ctx, f.db); err == nil || result.SHA256 != "" {
		t.Fatal("cancelled inventory returned a trusted fingerprint")
	}
	t.Logf("actual schema metadata rows=%d groups=%d fingerprint=%s; nine restored drift cases and CLI verified", before.ObservedRows, len(before.Groups), before.SHA256)
}

func TestSchemaAuditRejectsOversizedDefinitionWithoutPartialFingerprint(t *testing.T) {
	f := newFixture(t)
	var values []string
	for i := range 600 {
		values = append(values, fmt.Sprintf("'enum-value-%04d'", i))
	}
	if err := f.db.Exec("CREATE TABLE schema_audit_large_enum (value ENUM(" + strings.Join(values, ",") + ") NULL)").Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.db.Exec("DROP TABLE schema_audit_large_enum") })
	if report, err := store.AuditSchema(context.Background(), f.db); !errors.Is(err, store.ErrSchemaAuditLimit) || report.SHA256 != "" || report.Stable {
		t.Fatal("oversized definition was truncated into an accepted fingerprint", err)
	}
}

func TestSchemaAuditStoredObjectsAndHiddenDefinitionPrivileges(t *testing.T) {
	f := newFixture(t)
	execSQL := func(statement string) {
		t.Helper()
		if err := f.db.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	const procedure = "CREATE PROCEDURE schema_audit_routine(IN n INT) SELECT n,'private-routine-body'"
	const view = "CREATE VIEW schema_audit_view AS SELECT 'private-view-body' AS value"
	const event = "CREATE EVENT schema_audit_event ON SCHEDULE EVERY 1 DAY STARTS '2030-01-01 00:00:00' DISABLE DO SET @schema_audit_value='private-event-body'"
	execSQL(procedure)
	execSQL(view)
	execSQL(event)
	t.Cleanup(func() {
		f.db.Exec("DROP EVENT IF EXISTS schema_audit_event")
		f.db.Exec("DROP VIEW IF EXISTS schema_audit_view")
		f.db.Exec("DROP PROCEDURE IF EXISTS schema_audit_routine")
	})
	audit := func() store.SchemaAudit {
		t.Helper()
		report, err := store.AuditSchema(context.Background(), f.db)
		if err != nil || !report.Stable || len(report.SHA256) != 64 {
			t.Fatal("stored-object inventory failed", err)
		}
		return report
	}
	before := audit()
	for kind, name := range map[string]string{"views": "schema_audit_view", "routines": "schema_audit_routine", "parameters": "schema_audit_routine", "events": "schema_audit_event"} {
		found := false
		for _, group := range before.Groups {
			if group.Kind == kind {
				for _, row := range group.Rows {
					found = found || row[0] != nil && *row[0] == name
				}
			}
		}
		if !found {
			t.Fatal("stored object missing", kind)
		}
	}
	execSQL("DROP PROCEDURE schema_audit_routine")
	execSQL(strings.Replace(procedure, "private-routine-body", "changed-routine-body", 1))
	if audit().SHA256 == before.SHA256 {
		t.Fatal("routine body drift was invisible")
	}
	execSQL("DROP PROCEDURE schema_audit_routine")
	execSQL(procedure)
	execSQL("CREATE OR REPLACE VIEW schema_audit_view AS SELECT 'changed-view-body' AS value")
	if audit().SHA256 == before.SHA256 {
		t.Fatal("view body drift was invisible")
	}
	execSQL("DROP VIEW schema_audit_view")
	execSQL(view)
	execSQL("ALTER EVENT schema_audit_event DO SET @schema_audit_value='changed-event-body'")
	if audit().SHA256 == before.SHA256 {
		t.Fatal("event body drift was invisible")
	}
	execSQL("ALTER EVENT schema_audit_event DO SET @schema_audit_value='private-event-body'")
	if after := audit(); after.SHA256 != before.SHA256 {
		t.Fatal("stored-object creation/change timestamps contaminated fingerprint")
	}
	raw, err := json.Marshal(before)
	if err != nil || bytes.Contains(raw, []byte("private-routine-body")) || bytes.Contains(raw, []byte("private-view-body")) || bytes.Contains(raw, []byte("private-event-body")) {
		t.Fatal("stored definition plaintext was returned", err)
	}
	// A database-scoped SELECT/EXECUTE account can see a routine row while
	// ROUTINE_DEFINITION is NULL. Never accept a hash of that incomplete view.
	parsed, err := mysqldriver.ParseDSN(f.cfg.MySQLDSN)
	if err != nil {
		t.Fatal(err)
	}
	// Both disposable runners provision this account before handing control
	// to the ordinary fixture user, which deliberately lacks CREATE USER.
	parsed.User = "cloudnest_schema_reader"
	cfg := f.cfg
	cfg.MySQLDSN = parsed.FormatDSN()
	reader, err := store.NewMySQL(cfg)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := reader.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	var hidden int64
	if err := reader.Raw("SELECT COUNT(*) FROM information_schema.routines WHERE routine_schema=DATABASE() AND routine_name='schema_audit_routine' AND routine_definition IS NULL").Scan(&hidden).Error; err != nil || hidden != 1 {
		t.Fatal("restricted fixture did not expose the known hidden-definition case", err)
	}
	if report, err := store.AuditSchema(context.Background(), reader); !errors.Is(err, store.ErrSchemaAuditVisibility) || report.Stable || report.SHA256 != "" {
		t.Fatal("hidden definitions produced an accepted fingerprint", err)
	}
	if audit().SHA256 != before.SHA256 {
		t.Fatal("read-only audit or reader grants changed application definitions")
	}
}

type schemaDDLObserver struct {
	logger.Interface
	identityReads int
	change        func() error
	changeErr     error
}

func (observer *schemaDDLObserver) Trace(ctx context.Context, begin time.Time, query func() (string, int64), queryErr error) {
	statement, rows := query()
	observer.Interface.Trace(ctx, begin, func() (string, int64) { return statement, rows }, queryErr)
	if queryErr == nil && statement == "SELECT @@server_uuid,VERSION(),DATABASE(),CURRENT_USER()" {
		observer.identityReads++
		if observer.identityReads == 2 {
			observer.changeErr = observer.change()
		}
	}
}

func TestSchemaAuditRejectsDDLBetweenObservations(t *testing.T) {
	f := newFixture(t)
	if err := f.db.Exec("CREATE TABLE schema_audit_concurrent (id BIGINT PRIMARY KEY)").Error; err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.db.Exec("DROP TABLE schema_audit_concurrent") })
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	observer := &schemaDDLObserver{Interface: f.db.Logger, change: func() error {
		// The first read-only transaction has committed. Execute real DDL on
		// another connection at the second identity observation, without a
		// production test hook or a timing-dependent background loop.
		return f.db.WithContext(ctx).Exec("ALTER TABLE schema_audit_concurrent ADD COLUMN changed INT NULL").Error
	}}
	report, err := store.AuditSchema(ctx, f.db.Session(&gorm.Session{Logger: observer}))
	if observer.identityReads != 2 || observer.changeErr != nil || !errors.Is(err, store.ErrSchemaAuditChanged) || report.SHA256 != "" || report.Stable {
		t.Fatal("mixed schema observations produced an accepted fingerprint", observer.identityReads, observer.changeErr, err)
	}
}

func TestSchemaAuditBoundsTotalMetadataRows(t *testing.T) {
	f := newFixture(t)
	for n := range 8 {
		table := fmt.Sprintf("schema_audit_wide_%d", n)
		var columns []string
		for i := range 500 {
			columns = append(columns, fmt.Sprintf("`c%03d` TINYINT NULL", i))
		}
		if err := f.db.Exec("CREATE TABLE `" + table + "`(" + strings.Join(columns, ",") + ") ENGINE=InnoDB").Error; err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { f.db.Exec("DROP TABLE `" + table + "`") })
	}
	if report, err := store.AuditSchema(context.Background(), f.db); !errors.Is(err, store.ErrSchemaAuditLimit) || report.SHA256 != "" || report.Stable {
		t.Fatal("over-budget catalog produced an accepted fingerprint", err)
	}
}

func TestSchemaAuditDatabaseDefaultsAndPartitionDrift(t *testing.T) {
	f := newFixture(t)
	execSQL := func(statement string) {
		t.Helper()
		if err := f.db.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	var charset, collation string
	if err := f.db.Raw("SELECT default_character_set_name,default_collation_name FROM information_schema.schemata WHERE schema_name=DATABASE()").Row().Scan(&charset, &collation); err != nil {
		t.Fatal(err)
	}
	safeIdentifier := regexp.MustCompile(`^[a-zA-Z0-9_]{1,64}$`)
	if !safeIdentifier.MatchString(charset) || !safeIdentifier.MatchString(collation) {
		t.Fatal("unexpected fixture identifiers")
	}
	restoreDefaults := "ALTER DATABASE cloudnest_test CHARACTER SET " + charset + " COLLATE " + collation
	t.Cleanup(func() { f.db.Exec(restoreDefaults) })
	audit := func() string {
		t.Helper()
		report, err := store.AuditSchema(context.Background(), f.db)
		if err != nil || !report.Stable {
			t.Fatal("metadata inventory failed", err)
		}
		return report.SHA256
	}
	before := audit()
	target := "utf8mb4_bin"
	if collation == target {
		target = "utf8mb4_general_ci"
	}
	execSQL("ALTER DATABASE cloudnest_test CHARACTER SET utf8mb4 COLLATE " + target)
	if audit() == before {
		t.Fatal("database default drift was invisible")
	}
	execSQL(restoreDefaults)
	if audit() != before {
		t.Fatal("restored database defaults did not recover fingerprint")
	}
	execSQL("CREATE TABLE schema_audit_partitioned(id BIGINT PRIMARY KEY) ENGINE=InnoDB PARTITION BY RANGE(id)(PARTITION p0 VALUES LESS THAN(100),PARTITION pmax VALUES LESS THAN MAXVALUE)")
	t.Cleanup(func() { f.db.Exec("DROP TABLE schema_audit_partitioned") })
	before = audit()
	execSQL("ALTER TABLE schema_audit_partitioned REORGANIZE PARTITION p0 INTO(PARTITION p0 VALUES LESS THAN(50),PARTITION p50 VALUES LESS THAN(100))")
	if audit() == before {
		t.Fatal("partition boundary drift was invisible")
	}
	execSQL("ALTER TABLE schema_audit_partitioned REORGANIZE PARTITION p0,p50 INTO(PARTITION p0 VALUES LESS THAN(100))")
	if audit() != before {
		t.Fatal("restored partition boundaries did not recover fingerprint")
	}
}
