//go:build integration && schemacatalog

package integration

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"cloudenest_go/internal/store"
)

// This opt-in exporter builds only a fresh guarded fixture. It does not read a
// project .env, adopt a historical schema, export business rows, or apply the
// resulting SQL elsewhere. A frozen catalog is reviewed before an engine uses it.
func TestModelSchemaCatalogExport(t *testing.T) {
	output := os.Getenv("CLOUDNEST_TEST_SCHEMA_CATALOG_EXPORT")
	if !filepath.IsAbs(output) {
		t.Fatal("set a new absolute CLOUDNEST_TEST_SCHEMA_CATALOG_EXPORT path")
	}
	sourceHashes := func() map[string]string {
		t.Helper()
		files := []string{"schema_catalog_export_test.go", "../go.mod", "../go.sum"}
		catalogs, err := filepath.Glob("../internal/store/migrations/*.json")
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, catalogs...)
		for _, directory := range []string{"../model", "../internal/store"} {
			entries, err := os.ReadDir(directory)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") && !strings.HasSuffix(entry.Name(), "_test.go") {
					files = append(files, filepath.Join(directory, entry.Name()))
				}
			}
		}
		result := map[string]string{}
		for _, file := range files {
			raw, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			result[file] = fmt.Sprintf("%x", sha256.Sum256(raw))
		}
		return result
	}
	sources := sourceHashes()
	cfg := disposableConfig(t)
	db, err := store.NewMySQL(cfg)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	var count int64
	if err := db.Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE()").Scan(&count).Error; err != nil || count != 0 {
		t.Fatal("catalog export requires a new empty disposable database", err)
	}
	catalogVersion := "20261129_01_model_baseline"
	initializer := map[string]any{"kind": "current_models"}
	if binary := os.Getenv("CLOUDNEST_TEST_SCHEMA_CATALOG_LEGACY_BINARY"); binary != "" {
		if !filepath.IsAbs(binary) {
			t.Fatal("legacy initializer must be an absolute prepared binary")
		}
		manifestBytes, err := os.ReadFile(filepath.Join(filepath.Dir(binary), "manifest.json"))
		if err != nil {
			t.Fatal(err)
		}
		var manifest struct {
			BeforeCommit string `json:"before_commit"`
			ArchiveSHA   string `json:"before_archive_sha256"`
			BinarySHA    string `json:"before_binary_sha256"`
		}
		allowedArchives := map[string]string{
			"6e2c8792b343f41348bc728f6eb2accab51a010b": "d993c09d17f7b9a4325578f5dddbd76cd675d23bdea774d32c5c312aff023953",
			"cbad48baded392fd214150545c5ef861cecc030d": "a0873005501b35c63ecc77cc9fc5228eb7cc2c24917d9e77dc23fcaf77f0a5a2",
		}
		if json.Unmarshal(manifestBytes, &manifest) != nil || allowedArchives[manifest.BeforeCommit] == "" || manifest.ArchiveSHA != allowedArchives[manifest.BeforeCommit] {
			t.Fatal("legacy initializer lacks the pinned source archive provenance")
		}
		binaryBytes, err := os.ReadFile(binary)
		if err != nil || fmt.Sprintf("%x", sha256.Sum256(binaryBytes)) != manifest.BinarySHA {
			t.Fatal("legacy binary differs from prepared artifact", err)
		}
		command := exec.CommandContext(t.Context(), binary, "migrate")
		command.Dir = t.TempDir()
		command.Env = []string{"CLOUDNEST_TEST_DISPOSABLE=1", "MYSQL_DSN=" + cfg.MySQLDSN, "REDIS_ADDR=" + cfg.RedisAddr, "JWT_SECRET=" + cfg.JWTSecret, "JWT_EXPIRE_HOURS=1", "DATA_DIR=" + cfg.DataDir}
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("legacy fixture initialization failed: %v %s", err, output)
		}
		catalogVersion = "legacy_" + manifest.BeforeCommit[:7] + "_model_schema"
		initializer = map[string]any{"kind": "pinned_legacy_binary", "source_commit": manifest.BeforeCommit, "source_archive_sha256": manifest.ArchiveSHA, "binary_sha256": manifest.BinarySHA}
	} else if err := store.MigrateReferenceModels(db); err != nil {
		t.Fatal(err)
	}
	type statement struct {
		Kind        string `json:"kind"`
		Name        string `json:"name"`
		SQL         string `json:"sql"`
		SQLMode     string `json:"sql_mode,omitempty"`
		Charset     string `json:"charset,omitempty"`
		Collation   string `json:"collation,omitempty"`
		Table       string `json:"table,omitempty"`
		ActionOrder int    `json:"action_order,omitempty"`
	}
	statements := []statement{}
	var tables []string
	if err := db.Raw("SELECT table_name FROM information_schema.tables WHERE table_schema=DATABASE() AND table_type='BASE TABLE' ORDER BY BINARY table_name").Scan(&tables).Error; err != nil {
		t.Fatal(err)
	}
	identifier := regexp.MustCompile(`^[a-zA-Z0-9_]{1,64}$`)
	quote := func(name string) string {
		t.Helper()
		if !identifier.MatchString(name) {
			t.Fatal("unexpected fixture identifier")
		}
		return "`" + name + "`"
	}
	// Preserve FK enforcement and order parents before children. Never disable
	// checks to conceal cycles or dependencies outside the fixture database.
	var references []struct{ TableName, ReferencedTableName, ReferencedTableSchema string }
	if err := db.Raw("SELECT table_name,referenced_table_name,referenced_table_schema FROM information_schema.key_column_usage WHERE table_schema=DATABASE() AND referenced_table_name IS NOT NULL ORDER BY BINARY table_name,BINARY referenced_table_name").Scan(&references).Error; err != nil {
		t.Fatal(err)
	}
	tableSet, done := map[string]bool{}, map[string]bool{}
	for _, name := range tables {
		tableSet[name] = true
	}
	for _, reference := range references {
		if !tableSet[reference.TableName] || !tableSet[reference.ReferencedTableName] || reference.ReferencedTableSchema != "cloudnest_test" {
			t.Fatal("external or unknown bootstrap FK dependency")
		}
	}
	ordered := make([]string, 0, len(tables))
	for len(ordered) != len(tables) {
		progress := false
		for _, name := range tables {
			if done[name] {
				continue
			}
			ready := true
			for _, reference := range references {
				if reference.TableName == name && reference.ReferencedTableName != name && !done[reference.ReferencedTableName] {
					ready = false
				}
			}
			if ready {
				ordered = append(ordered, name)
				done[name] = true
				progress = true
			}
		}
		if !progress {
			t.Fatal("bootstrap FK cycle requires a reviewed export strategy")
		}
	}
	tables = ordered
	counter := regexp.MustCompile(` AUTO_INCREMENT=[0-9]+`)
	for _, table := range tables {
		var name, ddl string
		if err := db.Raw("SHOW CREATE TABLE "+quote(table)).Row().Scan(&name, &ddl); err != nil || name != table {
			t.Fatal("table export failed", err)
		}
		if err := db.Raw("SELECT COUNT(*) FROM " + quote(table)).Scan(&count).Error; err != nil {
			t.Fatal(err)
		}
		expected := int64(0)
		if table == "frp_mapping_pool" || table == "frp_reservation_schema" || table == "storage_quota_policy" {
			expected = 1
		}
		if count != expected {
			t.Fatal("unrecognized bootstrap rows; no business data may enter a catalog", table)
		}
		statements = append(statements, statement{Kind: "table", Name: table, SQL: counter.ReplaceAllString(ddl, "")})
	}
	var triggers []struct {
		Name, TableName, Event, Timing, Body, SQLMode, Charset, Collation string
		ActionOrder                                                       int
	}
	if err := db.Raw(`SELECT trigger_name AS name,event_object_table AS table_name,event_manipulation AS event,action_timing AS timing,action_statement AS body,sql_mode,character_set_client AS charset,collation_connection AS collation,action_order FROM information_schema.triggers WHERE trigger_schema=DATABASE() ORDER BY BINARY event_object_table,BINARY action_timing,BINARY event_manipulation,action_order`).Scan(&triggers).Error; err != nil {
		t.Fatal(err)
	}
	for _, trigger := range triggers {
		if trigger.Timing != "AFTER" || trigger.Event != "UPDATE" && trigger.Event != "DELETE" {
			t.Fatal("unrecognized bootstrap trigger")
		}
		statements = append(statements, statement{Kind: "trigger", Name: trigger.Name, Table: trigger.TableName, ActionOrder: trigger.ActionOrder,
			SQL:     "CREATE TRIGGER " + quote(trigger.Name) + " " + trigger.Timing + " " + trigger.Event + " ON " + quote(trigger.TableName) + " FOR EACH ROW " + trigger.Body,
			SQLMode: trigger.SQLMode, Charset: trigger.Charset, Collation: trigger.Collation})
	}
	var routines []string
	if err := db.Raw("SELECT routine_name FROM information_schema.routines WHERE routine_schema=DATABASE() AND routine_type='PROCEDURE' ORDER BY BINARY routine_name").Scan(&routines).Error; err != nil {
		t.Fatal(err)
	}
	var user string
	if err := db.Raw("SELECT CURRENT_USER()").Row().Scan(&user); err != nil {
		t.Fatal(err)
	}
	if user != "cloudnest_test@127.0.0.1" && user != "cloudnest_test@%" {
		t.Fatal("unexpected disposable definer")
	}
	parts := strings.Split(user, "@")
	definer := "CREATE DEFINER=`" + parts[0] + "`@`" + parts[1] + "` "
	for _, name := range routines {
		if name != "cn_agent_trigger_check_v2" {
			t.Fatal("unrecognized bootstrap routine")
		}
		rows, err := db.Raw("SHOW CREATE PROCEDURE " + quote(name)).Rows()
		if err != nil {
			t.Fatal(err)
		}
		columns, err := rows.Columns()
		if err != nil || !rows.Next() {
			rows.Close()
			t.Fatal("procedure export failed", err)
		}
		values := make([]sql.NullString, len(columns))
		pointers := make([]any, len(values))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		item := statement{Kind: "procedure", Name: name}
		for i, column := range columns {
			switch strings.ToLower(column) {
			case "create procedure":
				item.SQL = values[i].String
			case "sql_mode":
				item.SQLMode = values[i].String
			case "character_set_client":
				item.Charset = values[i].String
			case "collation_connection":
				item.Collation = values[i].String
			}
		}
		if rows.Next() || rows.Err() != nil {
			rows.Close()
			t.Fatal("ambiguous procedure export")
		}
		rows.Close()
		if !strings.HasPrefix(item.SQL, definer) {
			t.Fatal("procedure definer was not explicit")
		}
		item.SQL = "CREATE " + strings.TrimPrefix(item.SQL, definer)
		hexDatabase := fmt.Sprintf("%X", []byte("cloudnest_test"))
		if strings.Count(item.SQL, hexDatabase) != 1 {
			t.Fatal("expected one fixed schema identity in verifier")
		}
		item.SQL = strings.Replace(item.SQL, hexDatabase, "{{DATABASE_HEX}}", 1)
		statements = append(statements, item)
	}
	for _, seed := range []statement{
		statement{Kind: "seed", Name: "frp_mapping_pool", SQL: "INSERT INTO frp_mapping_pool(id) VALUES(1)"},
		statement{Kind: "seed", Name: "frp_reservation_schema", SQL: "INSERT INTO frp_reservation_schema(id,version) VALUES(1,1)"},
		statement{Kind: "seed", Name: "storage_quota_policy", SQL: "INSERT INTO storage_quota_policy(id) VALUES(1)"}} {
		if tableSet[seed.Name] {
			statements = append(statements, seed)
		}
	}
	audit, err := store.AuditSchema(t.Context(), db)
	if err != nil || !audit.Stable {
		t.Fatal("catalog schema audit failed", err)
	}
	commit, err := exec.Command("git", "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(statements)
	if err != nil {
		t.Fatal(err)
	}
	report := map[string]any{"version": catalogVersion, "initializer": initializer, "generated_at": time.Now().UTC(), "source_commit": strings.TrimSpace(string(commit)),
		"go_version": runtime.Version(), "mysql_version": audit.ServerVersion, "statements": statements, "statements_sha256": fmt.Sprintf("%x", sha256.Sum256(encoded)),
		"source_sha256": sources,
		"audit":         audit, "limitations": []string{"Fresh synthetic database only; no historical schema was adopted.", "Independent file-name and storage-reference migrations are excluded.", "Catalog export is not a reviewed migration engine or upgrade acceptance."}}
	finalSources := sourceHashes()
	for name, hash := range sources {
		if finalSources[name] != hash {
			t.Fatal("catalog sources changed during export")
		}
	}
	if len(sources) != len(finalSources) {
		t.Fatal("catalog source set changed during export")
	}
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil || len(raw) > 1<<20 {
		t.Fatal("unsupported catalog size", err)
	}
	file, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(append(raw, '\n')); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	t.Logf("private fresh catalog tables=%d triggers=%d procedures=%d statements=%d checksum=%x", len(tables), len(triggers), len(routines), len(statements), sha256.Sum256(encoded))
}
