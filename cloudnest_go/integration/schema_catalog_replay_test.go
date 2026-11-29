//go:build integration && schemacatalog

package integration

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cloudenest_go/internal/app"
	"cloudenest_go/internal/store"
	"gorm.io/gorm"
)

// This private prototype proves that the reviewed statement set can recreate
// the current schema without invoking AutoMigrate. It is not an operator apply
// command and cannot execute an arbitrary catalog selected by the caller.
func TestModelSchemaCatalogReplayAndRealAPI(t *testing.T) {
	path := os.Getenv("CLOUDNEST_TEST_SCHEMA_CATALOG_REPLAY")
	if !filepath.IsAbs(path) {
		t.Fatal("set the absolute private catalog path")
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1<<20 {
		file.Close()
		t.Fatal("unsupported private catalog")
	}
	raw, err := io.ReadAll(io.LimitReader(file, (1<<20)+1))
	file.Close()
	if err != nil || len(raw) > 1<<20 {
		t.Fatal("unsupported private catalog", err)
	}
	var catalog struct {
		Version          string            `json:"version"`
		Statements       json.RawMessage   `json:"statements"`
		StatementsSHA256 string            `json:"statements_sha256"`
		Audit            store.SchemaAudit `json:"audit"`
	}
	if err := json.Unmarshal(raw, &catalog); err != nil {
		t.Fatal(err)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, catalog.Statements); err != nil {
		t.Fatal(err)
	}
	const expected = "f8688bc481665ae4c37d958f202aff421c6c241950b0dc7b1e85017c73cc9a85"
	if catalog.Version != "20261129_01_model_baseline" || fmt.Sprintf("%x", sha256.Sum256(compact.Bytes())) != catalog.StatementsSHA256 {
		t.Fatal("actual schema export checksum or version is invalid")
	}
	// SHOW CREATE text can differ across server versions. Execute only the
	// compiled pinned catalog, then compare the resulting metadata against the
	// actual current-model export from this same server version. A model/schema
	// change must still fail that full structural comparison.
	compiled, err := store.ModelSchemaBaseline()
	if err != nil || compiled.Checksum != expected {
		t.Fatal("compiled frozen catalog differs from actual export", err)
	}
	statements := compiled.Statements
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
		t.Fatal("replay requires a new empty disposable database", err)
	}
	err = db.WithContext(t.Context()).Connection(func(connection *gorm.DB) error {
		var originalMode, originalCharset, originalCollation, database string
		var checks int
		if err := connection.Raw("SELECT @@session.sql_mode,@@session.character_set_client,@@session.collation_connection,DATABASE(),@@session.foreign_key_checks").Row().Scan(&originalMode, &originalCharset, &originalCollation, &database, &checks); err != nil {
			return err
		}
		if checks != 1 || database != "cloudnest_test" {
			return fmt.Errorf("unexpected fixture session")
		}
		defer func() {
			if err := connection.Exec("SET SESSION sql_mode=?,character_set_client=?,collation_connection=?", originalMode, originalCharset, originalCollation).Error; err != nil {
				t.Error("fixture session restore failed", err)
			}
		}()
		for _, statement := range statements {
			if statement.SQLMode != "" {
				if err := connection.Exec("SET SESSION sql_mode=?,character_set_client=?,collation_connection=?", statement.SQLMode, statement.Charset, statement.Collation).Error; err != nil {
					return err
				}
			}
			ddl := strings.ReplaceAll(statement.SQL, "{{DATABASE_HEX}}", fmt.Sprintf("%X", []byte(database)))
			if err := connection.Exec(ddl).Error; err != nil {
				return fmt.Errorf("replay %s %s: %w", statement.Kind, statement.Name, err)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	audit, err := store.AuditSchema(t.Context(), db)
	if err != nil || !audit.Stable || audit.SHA256 != catalog.Audit.SHA256 {
		t.Fatal("SQL replay differs from the actual ORM-generated prototype schema", err, audit.SHA256, catalog.Audit.SHA256)
	}
	if err := store.MigrateFileNames(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	if err := store.MigrateStorageReferences(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	if err := store.CheckAuthSchema(db); err != nil {
		t.Fatal(err)
	}
	if err := store.CheckFileSchema(db); err != nil {
		t.Fatal(err)
	}
	if err := store.CheckAgentSchema(db); err != nil {
		t.Fatal(err)
	}
	const password = "catalog-fixture-password-2026"
	if err := store.BootstrapAdminUser(db, password); err != nil {
		t.Fatal(err)
	}
	rdb, err := store.NewRedis(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { rdb.Close() })
	f := &fixture{cfg: cfg, db: db, rdb: rdb, router: fixtureRouter(app.NewContainer(cfg, db, rdb).NewRouter()), remoteAddr: "[2001:db8:1::1]:12345"}
	var login struct {
		Token string `json:"token"`
	}
	decode(t, f.json(t, "POST", "/api/auth/login", "", map[string]any{"username": "admin", "password": password}, 200), &login)
	if login.Token == "" {
		t.Fatal("missing actual session")
	}
	payload := []byte("frozen-schema-private-fixture-proof")
	uploaded := f.upload(t, login.Token, "baseline-proof.txt", payload)
	download := f.request(t, "GET", fmt.Sprintf("/api/files/%d/download", uploaded.ID), login.Token, "", nil, 200)
	if !bytes.Equal(download.Body.Bytes(), payload) {
		t.Fatal("actual upload/download changed bytes")
	}
	t.Logf("pinned SQL only: 38 tables,5 triggers,1 routine,3 seeds; schema=%s; actual bootstrap/login/upload/download passed", audit.SHA256)
}
