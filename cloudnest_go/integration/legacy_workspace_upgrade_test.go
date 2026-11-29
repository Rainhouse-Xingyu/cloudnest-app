//go:build integration && legacyupgrade

package integration

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"testing"
	"time"

	"cloudenest_go/internal/config"
	"cloudenest_go/internal/store"
	"cloudenest_go/model"
	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/gorm"
)

// Both binaries are real source builds. Ordinary integration never executes
// this opt-in rehearsal, and its guarded database must initially be empty.
func TestLegacyWorkspaceUpgradePreservesFilesAndAuthorization(t *testing.T) {
	cfg := disposableConfig(t)
	started := time.Now()
	report := map[string]any{"schema": "cloudnest-legacy-workspace-upgrade-v1", "started_utc": started.UTC().Format(time.RFC3339Nano), "completed": false, "passed": false, "go_version": runtime.Version(), "platform": runtime.GOOS + "/" + runtime.GOARCH}
	sourceBefore, err := legacyUpgradeFileHash("legacy_workspace_upgrade_test.go")
	if err != nil {
		t.Fatal(err)
	}
	report["harness_sha256"] = sourceBefore
	if reportPath := os.Getenv("CLOUDNEST_TEST_UPGRADE_REPORT"); reportPath != "" {
		if !filepath.IsAbs(reportPath) {
			t.Fatal("absolute new upgrade report path required")
		}
		out, err := os.OpenFile(reportPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			sourceAfter, err := legacyUpgradeFileHash("legacy_workspace_upgrade_test.go")
			if err != nil || sourceAfter != sourceBefore {
				t.Error("upgrade harness changed during execution", err)
			}
			report["finished_utc"] = time.Now().UTC().Format(time.RFC3339Nano)
			report["seconds"] = time.Since(started).Seconds()
			report["passed"] = report["completed"] == true && !t.Failed()
			if err := json.NewEncoder(out).Encode(report); err != nil {
				t.Error(err)
			}
			if err := out.Sync(); err != nil {
				t.Error(err)
			}
			if err := out.Close(); err != nil {
				t.Error(err)
			}
		}()
	}
	before, after := os.Getenv("CLOUDNEST_TEST_WORKSPACE_BEFORE"), os.Getenv("CLOUDNEST_TEST_WORKSPACE_AFTER")
	if !filepath.IsAbs(before) || !filepath.IsAbs(after) || before == after {
		t.Fatal("explicit distinct before/after binaries required")
	}
	for name, path := range map[string]string{"before_binary_sha256": before, "after_binary_sha256": after} {
		hash, err := legacyUpgradeFileHash(path)
		if err != nil {
			t.Fatal(err)
		}
		report[name] = hash
	}
	if manifestPath := os.Getenv("CLOUDNEST_TEST_WORKSPACE_MANIFEST"); manifestPath != "" {
		data, err := os.ReadFile(manifestPath)
		if err != nil || len(data) > 64<<10 {
			t.Fatal("invalid build manifest", err)
		}
		var manifest map[string]any
		if err := json.Unmarshal(data, &manifest); err != nil {
			t.Fatal(err)
		}
		if manifest["before_commit"] != "6e2c8792b343f41348bc728f6eb2accab51a010b" || manifest["before_binary_sha256"] != report["before_binary_sha256"] || manifest["after_binary_sha256"] != report["after_binary_sha256"] {
			t.Fatal("upgrade binary build manifest mismatch")
		}
		for _, key := range []string{"before_commit", "after_commit", "before_archive_sha256", "go_version"} {
			report["build_"+key] = manifest[key]
		}
	}
	db, err := store.NewMySQL(cfg)
	if err != nil {
		t.Fatal(err)
	}
	connection, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { connection.Close() })
	var tables int64
	if err := db.Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE()").Scan(&tables).Error; err != nil || tables != 0 {
		t.Fatal("refusing nonempty upgrade fixture", tables, err)
	}
	var serverVersion string
	if err := db.Raw("SELECT VERSION()").Scan(&serverVersion).Error; err != nil {
		t.Fatal(err)
	}
	report["mysql_server_version"] = serverVersion
	work := t.TempDir()
	cfg.DataDir = filepath.Join(work, "data")
	const password = "Legacy-upgrade-Fixture-Password-2026!"
	invoke := func(binary string, args ...string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, binary, args...)
		cmd.Dir = work
		cmd.Env = append(legacyUpgradeEnvironment(cfg), "CLOUDNEST_BOOTSTRAP_PASSWORD="+password)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("isolated %s failed: %v\n%s", args[0], err, output)
		}
	}
	invoke(before, "migrate")
	invoke(before, "migrate-file-names")
	invoke(before, "migrate-storage-references")
	if db.Migrator().HasColumn("workspace", "root_file_id") {
		t.Fatal("before binary did not create the pre-root schema")
	}
	invoke(before, "bootstrap-admin")
	old, stopOld := startLegacyUpgradeHTTP(t, cfg, before)
	login := func(api *legacyUpgradeHTTP, username string) string {
		var out struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal(api.json(t, "POST", "/api/auth/login", "", map[string]any{"username": username, "password": password}, 200), &out); err != nil || out.Token == "" {
			t.Fatal("fixture login failed", err)
		}
		return out.Token
	}
	admin := login(old, "admin")
	users := map[string]int64{}
	for _, name := range []string{"upgrade-alice", "upgrade-bob"} {
		var out struct {
			ID int64 `json:"id"`
		}
		if err := json.Unmarshal(old.json(t, "POST", "/api/admin/users", admin, map[string]any{"username": name, "password": password, "role_name": "user"}, 200), &out); err != nil || out.ID <= 0 {
			t.Fatal("create legacy user", err)
		}
		users[name] = out.ID
	}
	alice, bob := login(old, "upgrade-alice"), login(old, "upgrade-bob")
	var workspace struct {
		Item struct {
			ID         int64
			RootFileID *int64 `json:"root_file_id"`
		}
	}
	if err := json.Unmarshal(old.json(t, "POST", "/api/workspaces", alice, map[string]any{"name": "Legacy workspace"}, 200), &workspace); err != nil || workspace.Item.ID <= 0 || workspace.Item.RootFileID != nil {
		t.Fatal("legacy workspace", err)
	}
	old.json(t, "POST", fmt.Sprintf("/api/workspaces/%d/members", workspace.Item.ID), alice, map[string]any{"user_id": users["upgrade-bob"], "role": "member"}, 200)
	first, shared, replacement := []byte("Original private legacy version.\n"), []byte("Explicitly shared legacy content.\n"), []byte("Second private legacy version.\n")
	private := old.upload(t, alice, "private-legacy.txt", first)
	public := old.upload(t, alice, "shared-legacy.txt", shared)
	newSource := old.upload(t, alice, "replacement-source.txt", replacement)
	old.json(t, "POST", fmt.Sprintf("/api/files/%d/versions", private.ID), alice, map[string]any{"storage_id": newSource.StorageID, "base_version": 1}, 200)
	// The historical API had no workspace file-assignment route. These two
	// explicit SQL tags model historical records, not an invented API capability.
	if err := db.Model(&model.File{}).Where("id IN ?", []int64{private.ID, public.ID}).Update("workspace_id", workspace.Item.ID).Error; err != nil {
		t.Fatal(err)
	}
	old.json(t, "POST", fmt.Sprintf("/api/files/%d/collaborators", public.ID), alice, map[string]any{"user_id": users["upgrade-bob"], "permission": "read"}, 200)
	checkDownloads := func(api *legacyUpgradeHTTP) {
		t.Helper()
		for _, c := range []struct {
			id      int64
			version int
			token   string
			body    []byte
		}{{private.ID, 1, alice, first}, {private.ID, 2, alice, replacement}, {public.ID, 1, bob, shared}} {
			body := api.send(t, "GET", fmt.Sprintf("/api/files/%d/versions/%d/download", c.id, c.version), c.token, "", nil, 200)
			if !bytes.Equal(body, c.body) {
				t.Fatal("legacy bytes changed", c.id, c.version)
			}
		}
		api.send(t, "GET", fmt.Sprintf("/api/files/%d/download", private.ID), bob, "", nil, 403)
	}
	checkDownloads(old)
	stopOld()
	snapshot := legacyWorkspaceSnapshot(t, db)
	schemaBefore := legacyUpgradeSchemaSnapshot(t, db)
	gateBefore := legacyUpgradeRejectsUnmigratedStartup(t, cfg, after)
	if !bytes.Equal(schemaBefore, legacyUpgradeSchemaSnapshot(t, db)) {
		t.Fatal("failed normal startup mutated schema")
	}
	if db.Migrator().HasColumn("workspace", "root_file_id") {
		t.Fatal("normal startup implicitly migrated legacy database")
	}
	backup := filepath.Join(work, "offline-backup")
	if err := os.Mkdir(backup, 0700); err != nil {
		t.Fatal(err)
	}
	dump := filepath.Join(backup, "database.sql")
	legacyUpgradeDump(t, cfg, dump)
	dumpVersion, err := legacyUpgradeSQLCommand(t, cfg, "mysqldump", "--version").Output()
	if err != nil {
		t.Fatal(err)
	}
	report["mysqldump_version"] = string(bytes.TrimSpace(dumpVersion))
	dumpBytes, err := os.ReadFile(dump)
	if err != nil {
		t.Fatal(err)
	}
	dumpHash := sha256.Sum256(dumpBytes)
	files := legacyUpgradeCopyTree(t, cfg.DataDir, filepath.Join(backup, "data"))
	invoke(after, "migrate")
	invoke(after, "migrate")
	if err := store.CheckWorkspaceRootSchema(db); err != nil {
		t.Fatal(err)
	}
	var root *int64
	if err := db.Raw("SELECT root_file_id FROM workspace WHERE id=?", workspace.Item.ID).Scan(&root).Error; err != nil || root != nil {
		t.Fatal("legacy workspace unexpectedly activated", root, err)
	}
	if got := legacyWorkspaceSnapshot(t, db); !bytes.Equal(got, snapshot) {
		t.Fatal("upgrade changed legacy business records")
	}
	current, stopCurrent := startLegacyUpgradeHTTP(t, cfg, after)
	checkDownloads(current)
	current.json(t, "GET", "/api/auth/me", alice, nil, 200)
	current.json(t, "GET", "/api/auth/me", bob, nil, 200)
	var fresh struct{ Item model.Workspace }
	if err := json.Unmarshal(current.json(t, "POST", "/api/workspaces", alice, map[string]any{"name": "New rooted workspace"}, 200), &fresh); err != nil || fresh.Item.RootFileID == nil {
		t.Fatal("new workspace has no root", err)
	}
	current.send(t, "GET", fmt.Sprintf("/api/files?parent_id=%d", *fresh.Item.RootFileID), bob, "", nil, 403)
	stopCurrent()
	badDump := filepath.Join(backup, "damaged.sql")
	damaged := append([]byte(nil), dumpBytes...)
	damaged = append(damaged, []byte("\n-- injected corruption\n")...)
	if err := os.WriteFile(badDump, damaged, 0600); err != nil {
		t.Fatal(err)
	}
	if err := legacyUpgradeRestore(t, cfg, badDump, dumpHash); err == nil {
		t.Fatal("corrupt SQL backup accepted")
	}
	report["corrupt_sql_rejected_before_execution"] = true
	var newRootCount int64
	if err := db.Raw("SELECT COUNT(*) FROM workspace WHERE root_file_id IS NOT NULL").Scan(&newRootCount).Error; err != nil || newRootCount != 1 {
		t.Fatal("corrupt restore altered database", newRootCount, err)
	}
	staging := cfg.DataDir + "-restore-stage"
	if restored := legacyUpgradeCopyTree(t, filepath.Join(backup, "data"), staging); !equalUpgradeManifest(files, restored) {
		t.Fatal("staged file manifest differs")
	}
	// Keep the post-upgrade bytes in a separate private directory. Restoration
	// reuses the original absolute DATA_DIR, without rewriting storage paths.
	if err := connection.Close(); err != nil {
		t.Fatal(err)
	}
	retained := cfg.DataDir + "-post-upgrade"
	if err := os.Rename(cfg.DataDir, retained); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(staging, cfg.DataDir); err != nil {
		t.Fatal(err)
	}
	if err := legacyUpgradeRestore(t, cfg, dump, dumpHash); err != nil {
		t.Fatal(err)
	}
	restoredDB, err := store.NewMySQL(cfg)
	if err != nil {
		t.Fatal(err)
	}
	restoredConnection, err := restoredDB.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { restoredConnection.Close() })
	if restoredDB.Migrator().HasColumn("workspace", "root_file_id") {
		t.Fatal("restore did not recover old schema")
	}
	if got := legacyWorkspaceSnapshot(t, restoredDB); !bytes.Equal(got, snapshot) {
		t.Fatal("restored legacy business records differ")
	}
	restoredSchema := legacyUpgradeSchemaSnapshot(t, restoredDB)
	if !bytes.Equal(schemaBefore, restoredSchema) {
		t.Fatal("restored schema definitions differ from offline snapshot")
	}
	gateRestored := legacyUpgradeRejectsUnmigratedStartup(t, cfg, after)
	if !bytes.Equal(restoredSchema, legacyUpgradeSchemaSnapshot(t, restoredDB)) {
		t.Fatal("failed normal startup mutated restored schema")
	}
	if restoredDB.Migrator().HasColumn("workspace", "root_file_id") {
		t.Fatal("normal startup changed restored schema")
	}
	recovered, stopRecovered := startLegacyUpgradeHTTP(t, cfg, before)
	checkDownloads(recovered)
	stopRecovered()
	// A restored backup is upgraded again and served by the new binary. This
	// checks both recovery directions, not only whether a dump command exited0.
	invoke(after, "migrate")
	if got := legacyWorkspaceSnapshot(t, restoredDB); !bytes.Equal(got, snapshot) {
		t.Fatal("second upgrade changed restored records")
	}
	restarted, stopRestarted := startLegacyUpgradeHTTP(t, cfg, after)
	checkDownloads(restarted)
	stopRestarted()
	report["completed"] = true
	report["unmigrated_startup_gates"] = []string{gateBefore, gateRestored}
	report["original_schema_sha256"] = fmt.Sprintf("%x", sha256.Sum256(schemaBefore))
	report["restored_schema_sha256"] = fmt.Sprintf("%x", sha256.Sum256(restoredSchema))
	report["sql_bytes"] = len(dumpBytes)
	report["sql_sha256"] = fmt.Sprintf("%x", dumpHash)
	report["physical_files"] = files
	report["business_snapshot_sha256"] = fmt.Sprintf("%x", sha256.Sum256(snapshot))
	report["checks"] = []string{"old binary created pre-root schema", "actual legacy API users/workspace/membership/upload/version/grant", "owner versions1/2 and explicit-reader version1 byte equality in four server phases", "ungranted legacy member denied private file in all four phases", "checked legacy business records unchanged after migration twice", "old workspace root remains NULL", "new workspace gets isolated root", "unmigrated and restored schema rejected by actual new startup without implicit migration", "corrupt SQL rejected without changing current database", "SQL plus staged physical manifest restored", "old binary serves restored backup", "restored backup re-upgraded and served by new binary"}
	report["limitations"] = []string{"Synthetic private database, not a production-data migration", "Offline same absolute DATA_DIR, not portable path relocation or online backup", "64MiB/1024-file fixture copy limits, not large-backup throughput", "No real power-loss, multi-volume or concurrent malicious filesystem guarantee", "Plain SHA256 detects corruption but is not a signed/authenticated backup"}
	t.Logf("offline SQL backup bytes=%d sha256=%x; physical files=%d; business snapshot=%x; old/new recovery verified", len(dumpBytes), sha256.Sum256(dumpBytes), len(files), sha256.Sum256(snapshot))
	t.Logf("actual pre-root upgrade: owner versions1/2 and explicit-reader version1 retain hashes %x/%x/%x; legacy root remains NULL; new root=%d", sha256.Sum256(first), sha256.Sum256(replacement), sha256.Sum256(shared), *fresh.Item.RootFileID)
}

func legacyUpgradeRejectsUnmigratedStartup(t *testing.T, cfg config.Config, binary string) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	listener.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, binary)
	command.Dir = t.TempDir()
	command.Env = append(legacyUpgradeEnvironment(cfg), "APP_PORT="+port)
	output, err := command.CombinedOutput()
	gate := ""
	for message, code := range map[string]string{"version upload binding schema missing or changed; review explicit migrate before starting": "version_upload_binding", "workspace root schema missing or invalid; run explicit migrate": "workspace_root"} {
		if bytes.Contains(output, []byte(message)) {
			gate = code
		}
	}
	if err == nil || ctx.Err() != nil || gate == "" {
		output = bytes.ReplaceAll(output, []byte(cfg.MySQLDSN), []byte("[fixture DSN]"))
		output = bytes.ReplaceAll(output, []byte(cfg.JWTSecret), []byte("[fixture key]"))
		if len(output) > 2048 {
			output = output[:2048]
		}
		t.Fatalf("unmigrated startup did not fail at an explicit schema migration gate: %v; diagnostic: %s", err, output)
	}
	return gate
}

func legacyUpgradeSchemaSnapshot(t *testing.T, db *gorm.DB) []byte {
	t.Helper()
	queries := []string{
		"SELECT table_name,table_type,engine,table_collation,create_options FROM information_schema.tables WHERE table_schema=DATABASE() ORDER BY table_name",
		"SELECT table_name,column_name,ordinal_position,column_type,is_nullable,column_default,extra,generation_expression FROM information_schema.columns WHERE table_schema=DATABASE() ORDER BY table_name,ordinal_position",
		"SELECT table_name,index_name,non_unique,seq_in_index,column_name,sub_part,index_type,is_visible,expression FROM information_schema.statistics WHERE table_schema=DATABASE() ORDER BY table_name,index_name,seq_in_index",
		"SELECT constraint_name,table_name,referenced_table_name,match_option,update_rule,delete_rule FROM information_schema.referential_constraints WHERE constraint_schema=DATABASE() ORDER BY table_name,constraint_name",
		"SELECT constraint_name,check_clause FROM information_schema.check_constraints WHERE constraint_schema=DATABASE() ORDER BY constraint_name",
		"SELECT trigger_name,event_manipulation,event_object_table,action_statement,action_timing FROM information_schema.triggers WHERE trigger_schema=DATABASE() ORDER BY trigger_name",
	}
	return legacyUpgradeSnapshotQueries(t, db, queries)
}

func legacyUpgradeFileHash(path string) (string, error) {
	in, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Size() > 256<<20 {
		return "", fmt.Errorf("unsupported fixture artifact")
	}
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(in, (256<<20)+1))
	if err != nil {
		return "", err
	}
	if n != info.Size() {
		return "", fmt.Errorf("fixture artifact changed")
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

func legacyUpgradeSQLCommand(t *testing.T, cfg config.Config, program string, args ...string) *exec.Cmd {
	t.Helper()
	parsed, err := mysqldriver.ParseDSN(cfg.MySQLDSN)
	if err != nil {
		t.Fatal(err)
	}
	host, port, err := net.SplitHostPort(parsed.Addr)
	if err != nil || os.Getenv("CLOUDNEST_TEST_DISPOSABLE") != "1" || parsed.Net != "tcp" || host != "127.0.0.1" || parsed.DBName != "cloudnest_test" || parsed.User != "cloudnest_test" || parsed.Passwd != "cloudnest-disposable-test" {
		t.Fatal("refusing SQL backup/restore outside the disposable fixture")
	}
	if _, err := strconv.Atoi(port); err != nil {
		t.Fatal(err)
	}
	var command *exec.Cmd
	// --no-defaults still reads .mylogin.cnf, while --no-login-paths is not
	// supported by the MySQL8.0 client. Override the documented login-file path
	// with an absent path in a fresh private directory on both client versions.
	loginFile := filepath.Join(t.TempDir(), "absent.mylogin.cnf")
	if container := os.Getenv("CLOUDNEST_TEST_MYSQL_CONTAINER"); container != "" {
		if len(container) != 64 {
			t.Fatal("expected the full disposable container ID")
		}
		for _, r := range container {
			if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
				t.Fatal("invalid disposable container ID")
			}
		}
		label, err := exec.CommandContext(t.Context(), "docker", "inspect", "--format", `{{index .Config.Labels "cloudnest.test"}}`, container).Output()
		if err != nil || !bytes.Equal(bytes.TrimSpace(label), []byte("true")) {
			t.Fatal("SQL client requires a disposable-labelled container")
		}
		mapping, err := exec.CommandContext(t.Context(), "docker", "port", container, "3306/tcp").Output()
		if err != nil || string(bytes.TrimSpace(mapping)) != parsed.Addr {
			t.Fatal("SQL container does not match guarded DSN")
		}
		base := []string{"exec", "-i", "-e", "MYSQL_PWD=" + parsed.Passwd, "-e", "MYSQL_TEST_LOGIN_FILE=" + loginFile, container, program, "--no-defaults", "--protocol=TCP", "--host=127.0.0.1", "--port=3306", "--user=" + parsed.User}
		command = exec.CommandContext(t.Context(), "docker", append(base, args...)...)
	} else {
		binary := program
		prefix := os.Getenv("CLOUDNEST_TEST_MYSQL_CLIENT_PREFIX")
		if prefix == "" {
			prefix = os.Getenv("CLOUDNEST_TEST_MYSQL_PREFIX")
		}
		if prefix != "" {
			binary = filepath.Join(prefix, "bin", program)
		}
		base := []string{"--no-defaults", "--protocol=TCP", "--host=" + host, "--port=" + port, "--user=" + parsed.User}
		command = exec.CommandContext(t.Context(), binary, append(base, args...)...)
		command.Env = []string{"PATH=" + os.Getenv("PATH"), "MYSQL_PWD=" + parsed.Passwd, "MYSQL_TEST_LOGIN_FILE=" + loginFile}
	}
	return command
}

func legacyUpgradeDump(t *testing.T, cfg config.Config, destination string) {
	t.Helper()
	out, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	command := legacyUpgradeSQLCommand(t, cfg, "mysqldump", "--single-transaction", "--quick", "--no-tablespaces", "--set-gtid-purged=OFF", "--routines", "--events", "--triggers", "--column-statistics=0", "--add-drop-database", "--databases", "cloudnest_test")
	command.Stdout = out
	var diagnostic bytes.Buffer
	command.Stderr = &diagnostic
	if err := command.Run(); err != nil {
		t.Fatalf("private mysqldump failed: %v %s", err, diagnostic.String())
	}
	if err := out.Sync(); err != nil {
		t.Fatal(err)
	}
}

func legacyUpgradeRestore(t *testing.T, cfg config.Config, source string, expected [32]byte) error {
	t.Helper()
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > 64<<20 {
		return fmt.Errorf("unsupported SQL backup")
	}
	hash := sha256.New()
	n, err := io.Copy(hash, io.LimitReader(in, (64<<20)+1))
	if err != nil {
		return err
	}
	if n != info.Size() || !bytes.Equal(hash.Sum(nil), expected[:]) {
		return fmt.Errorf("SQL backup digest mismatch")
	}
	if _, err := in.Seek(0, io.SeekStart); err != nil {
		return err
	}
	command := legacyUpgradeSQLCommand(t, cfg, "mysql", "--binary-mode=1", "--default-character-set=utf8mb4")
	command.Stdin = in
	if diagnostic, err := command.CombinedOutput(); err != nil {
		return fmt.Errorf("private SQL restore failed: %v %s", err, diagnostic)
	}
	return nil
}

func legacyUpgradeCopyTree(t *testing.T, source, destination string) map[string]string {
	t.Helper()
	if err := os.Mkdir(destination, 0700); err != nil {
		t.Fatal(err)
	}
	manifest := map[string]string{}
	var total int64
	err := filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := t.Context().Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		target := filepath.Join(destination, rel)
		if entry.IsDir() {
			return os.Mkdir(target, 0700)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || len(manifest) >= 1024 || info.Size() < 0 || info.Size() > 64<<20 || total+info.Size() > 64<<20 {
			return fmt.Errorf("unsupported or oversized synthetic backup entry")
		}
		total += info.Size()
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		hash := sha256.New()
		n, copyErr := io.CopyBuffer(io.MultiWriter(out, hash), io.LimitReader(in, info.Size()+1), make([]byte, 64<<10))
		if copyErr == nil {
			copyErr = out.Sync()
		}
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if n != info.Size() {
			return fmt.Errorf("backup source changed")
		}
		manifest[filepath.ToSlash(rel)] = fmt.Sprintf("%x", hash.Sum(nil))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return manifest
}

func equalUpgradeManifest(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for key, value := range a {
		if b[key] != value {
			return false
		}
	}
	return true
}

func legacyUpgradeEnvironment(cfg config.Config) []string {
	return []string{"PATH=" + os.Getenv("PATH"), "MYSQL_DSN=" + cfg.MySQLDSN, "REDIS_ADDR=" + cfg.RedisAddr, "JWT_SECRET=" + cfg.JWTSecret, "JWT_EXPIRE_HOURS=1", "DATA_DIR=" + cfg.DataDir, "APP_BIND_ADDR=127.0.0.1", "AI_OLLAMA_BASE_URL=http://127.0.0.1:1", "GIN_MODE=release"}
}

type legacyUpgradeHTTP struct {
	base   string
	client *http.Client
}

func (api *legacyUpgradeHTTP) send(t *testing.T, method, path, token, contentType string, body io.Reader, want int) []byte {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, api.base+path, body)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := api.client.Do(req)
	if err != nil {
		t.Fatal("isolated HTTP request failed", method, path, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (16<<20)+1))
	if err != nil || len(raw) > 16<<20 || resp.StatusCode != want {
		t.Fatalf("isolated %s %s: status=%d want=%d read=%v", method, path, resp.StatusCode, want, err)
	}
	return raw
}

func (api *legacyUpgradeHTTP) json(t *testing.T, method, path, token string, body any, want int) []byte {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return api.send(t, method, path, token, "application/json", bytes.NewReader(raw), want)
}

func (api *legacyUpgradeHTTP) upload(t *testing.T, token, name string, body []byte) model.File {
	t.Helper()
	var init struct {
		UploadID string `json:"upload_id"`
	}
	if err := json.Unmarshal(api.json(t, "POST", "/api/files/upload/init", token, map[string]any{"filename": name, "total_size": len(body), "chunk_size": len(body), "total_chunks": 1, "parent_id": 0}, 200), &init); err != nil || init.UploadID == "" {
		t.Fatal("old upload init", err)
	}
	var data bytes.Buffer
	writer := multipart.NewWriter(&data)
	for key, value := range map[string]string{"upload_id": init.UploadID, "chunk_index": "0", "chunk_md5": fmt.Sprintf("%x", md5.Sum(body))} {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatal(err)
		}
	}
	part, err := writer.CreateFormFile("chunk", name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write(body); err != nil {
		t.Fatal(err)
	}
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	api.send(t, "POST", "/api/files/upload/chunk", token, writer.FormDataContentType(), &data, 200)
	var out struct{ Item model.File }
	if err = json.Unmarshal(api.json(t, "POST", "/api/files/upload/complete", token, map[string]any{"upload_id": init.UploadID, "parent_id": 0}, 200), &out); err != nil || out.Item.ID <= 0 {
		t.Fatal("old upload complete", err)
	}
	return out.Item
}

func legacyWorkspaceSnapshot(t *testing.T, db *gorm.DB) []byte {
	t.Helper()
	queries := []string{"SELECT id,username,password,status,auth_version FROM user ORDER BY id", "SELECT id,name,owner_id,create_time FROM workspace ORDER BY id", "SELECT id,workspace_id,user_id,role FROM workspace_user ORDER BY id", "SELECT id,user_id,filename,parent_id,is_folder,file_type,size,storage_id,workspace_id,current_version,is_deleted,create_time,update_time FROM file ORDER BY id", "SELECT id,file_id,version,storage_id,size,create_user,comment,create_time FROM file_version ORDER BY id", "SELECT id,file_id,user_id,permission FROM file_permission ORDER BY id", "SELECT id,file_hash,file_path,file_size,state FROM storage ORDER BY id"}
	return legacyUpgradeSnapshotQueries(t, db, queries)
}

func legacyUpgradeSnapshotQueries(t *testing.T, db *gorm.DB, queries []string) []byte {
	t.Helper()
	out := make([][]map[string]any, 0, len(queries))
	for _, query := range queries {
		var rows []map[string]any
		if err := db.Raw(query).Scan(&rows).Error; err != nil {
			t.Fatal(err)
		}
		out = append(out, rows)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func startLegacyUpgradeHTTP(t *testing.T, cfg config.Config, binary string) (*legacyUpgradeHTTP, func()) {
	t.Helper()
	dir := t.TempDir()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	certificate := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IsCA: true, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, certificate, certificate, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	certFile, keyFile := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	if err = os.WriteFile(certFile, certPEM, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0600); err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(certPEM) {
		t.Fatal("private test CA")
	}
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}}
	t.Cleanup(client.CloseIdleConnections)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		t.Fatal(err)
	}
	listener.Close()
	cmd := exec.Command(binary)
	cmd.Dir = dir
	cmd.Env = append(legacyUpgradeEnvironment(cfg), "APP_PORT="+port, "CLOUDNEST_TLS_CERT_FILE="+certFile, "CLOUDNEST_TLS_KEY_FILE="+keyFile)
	logFile, err := os.OpenFile(filepath.Join(dir, "server.log"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stdout, cmd.Stderr = logFile, logFile
	if err = cmd.Start(); err != nil {
		logFile.Close()
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		_ = cmd.Process.Signal(syscall.SIGTERM)
		select {
		case err := <-done:
			if err != nil {
				t.Error("upgrade server shutdown", err)
			}
		case <-time.After(15 * time.Second):
			_ = cmd.Process.Kill()
			<-done
			t.Error("upgrade server stop deadline")
		}
		logFile.Close()
		client.CloseIdleConnections()
	}
	t.Cleanup(stop)
	api := &legacyUpgradeHTTP{base: "https://" + addr, client: client}
	for until := time.Now().Add(15 * time.Second); time.Now().Before(until); time.Sleep(50 * time.Millisecond) {
		select {
		case err := <-done:
			stopped = true
			logFile.Close()
			t.Fatalf("upgrade server readiness failed: %v", err)
		default:
		}
		resp, err := client.Get(api.base + "/api/resource/health")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 401 {
				return api, stop
			}
		}
	}
	t.Fatal("upgrade TLS readiness deadline")
	return nil, nil
}
