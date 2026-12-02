//go:build integration && legacyupgrade && recoverydrill

package integration

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"cloudenest_go/internal/agentauth"
	"cloudenest_go/internal/app"
	"cloudenest_go/internal/config"
	storageMysql "cloudenest_go/internal/storage/mysql"
	"cloudenest_go/internal/store"
	"cloudenest_go/model"
)

// Real SQL rollback plus real loopback TLS. This is an offline recovery-policy
// drill, not a claim that restoring an old snapshot preserves later revocations.
func TestRecoveryDrillRotatesSessionsAndReenrollsAgents(t *testing.T) {
	output := os.Getenv("CLOUDNEST_TEST_RECOVERY_REPORT")
	if !filepath.IsAbs(output) {
		t.Fatal("set a new absolute CLOUDNEST_TEST_RECOVERY_REPORT")
	}
	guard := disposableConfig(t)
	probe, err := store.NewMySQL(guard)
	if err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := probe.Raw("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE()").Scan(&count).Error; err != nil || count != 0 {
		t.Fatal("recovery drill requires a new empty private database", err)
	}
	probePool, err := probe.DB()
	if err != nil {
		t.Fatal(err)
	}
	probePool.Close()
	f := newFixture(t)
	f.cfg.FRPKeyFile, f.cfg.FRPKeys = frpTestKeys(t, "retained", map[string][]byte{"retained": bytes.Repeat([]byte{11}, 32)})
	device := agentDevice(t, f)
	role := model.Role{RoleName: "recovery-member"}
	if err := f.db.Create(&role).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Create(&model.UserRole{UserID: f.aliceID, RoleID: role.ID}).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Create(&model.UserPathPermission{UserID: f.bobID, Path: "/api/files/*", Method: "GET"}).Error; err != nil {
		t.Fatal(err)
	}
	open := func(cfg config.Config) (*legacyUpgradeHTTP, *httptest.Server) {
		t.Helper()
		server := httptest.NewTLSServer(fixtureRouter(app.NewContainer(cfg, f.db, f.rdb).NewRouter()))
		t.Cleanup(server.Close)
		return &legacyUpgradeHTTP{base: server.URL, client: server.Client()}, server
	}
	api, server := open(f.cfg)
	const password = "disposable-fixture-password"
	issuePath := fmt.Sprintf("/api/frp/devices/%d/enrollment", device)
	revokePath := fmt.Sprintf("/api/frp/devices/%d/credential/revoke", device)
	issue := func(api *legacyUpgradeHTTP, token string) agentauth.Issued {
		t.Helper()
		var out agentauth.Issued
		if err := json.Unmarshal(api.json(t, "POST", issuePath, token, map[string]string{"password": password}, 201), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	register := func(api *legacyUpgradeHTTP, enrollment string) agentauth.Registered {
		t.Helper()
		var out agentauth.Registered
		if err := json.Unmarshal(api.json(t, "POST", "/api/agent/enroll", "", map[string]string{"enrollment": enrollment}, 201), &out); err != nil {
			t.Fatal(err)
		}
		if out.Credential == "" {
			t.Fatal("missing Agent credential")
		}
		return out
	}
	login := func(api *legacyUpgradeHTTP, id int64) string {
		t.Helper()
		var user model.User
		if err := f.db.First(&user, id).Error; err != nil {
			t.Fatal(err)
		}
		var out struct {
			Token string `json:"token"`
		}
		if err := json.Unmarshal(api.json(t, "POST", "/api/auth/login", "", map[string]string{"username": user.Username, "password": password}, 200), &out); err != nil || out.Token == "" {
			t.Fatal("recovered account login failed", err)
		}
		return out.Token
	}
	beat := map[string]string{"client_version": "v1.0"}
	registered := register(api, issue(api, f.alice).Enrollment)
	api.json(t, "POST", "/api/agent/heartbeat", registered.Credential, beat, 200)
	pending := issue(api, f.alice)
	payload := []byte("recovery drill retained private bytes")
	file := api.upload(t, f.alice, "recovery-retained.txt", payload)
	var share struct {
		Code string `json:"share_code"`
	}
	if err := json.Unmarshal(api.json(t, "POST", fmt.Sprintf("/api/files/%d/share", file.ID), f.alice, map[string]any{}, 200), &share); err != nil || share.Code == "" {
		t.Fatal("share creation failed", err)
	}
	sharePath := "/api/public/shares/" + share.Code
	const configCanary = "recovery-private-canary"
	plain := "serverAddr: 127.0.0.1\nserverPort: 7000\nauth:\n  method: token\n  token: " + configCanary + "\nproxies: []\n"
	saved, err := storageMysql.NewFrpRepo(f.db, f.cfg.FRPKeys).CreateConfig(t.Context(), f.aliceID, false, model.FrpConfig{DeviceID: &device, ConfigText: plain})
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(registered.Credential, ".")
	if len(parts) != 3 {
		t.Fatal("unexpected private credential format")
	}
	// Explicit synthetic uncertain hold; no tunnel is started in this drill.
	hold := model.FrpReservation{OwnerID: f.aliceID, DeviceID: device, CredentialID: parts[1], Reference: "recovery-drill-hold", ConfigID: saved.ID, Kind: "unknown"}
	if err := f.db.Create(&hold).Error; err != nil {
		t.Fatal(err)
	}
	securityQueries := []string{"SELECT id,username,password,status,auth_version FROM user ORDER BY id", "SELECT id,role_name,description FROM role ORDER BY id", "SELECT id,user_id,role_id FROM user_role ORDER BY id", "SELECT id,user_id,path,method FROM user_path_permission ORDER BY id"}
	securitySnapshot := legacyUpgradeSnapshotQueries(t, f.db, securityQueries)
	server.Close()
	backup := filepath.Join(t.TempDir(), "private.sql")
	legacyUpgradeDump(t, f.cfg, backup)
	dump, err := os.ReadFile(backup)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(dump, []byte(configCanary)) || bytes.Contains(dump, []byte(registered.Credential)) || bytes.Contains(dump, []byte(password)) {
		t.Fatal("SQL backup exposed a plaintext test secret")
	}
	backupSHA := sha256.Sum256(dump)
	api, server = open(f.cfg)
	api.json(t, "POST", "/api/auth/logout-all", f.alice, nil, 200)
	api.json(t, "GET", "/api/auth/me", f.alice, nil, 401)
	owner := login(api, f.aliceID)
	api.json(t, "POST", revokePath, owner, map[string]string{"password": password}, 204)
	api.json(t, "POST", "/api/agent/heartbeat", registered.Credential, beat, 401)
	api.json(t, "POST", "/api/agent/enroll", "", map[string]string{"enrollment": pending.Enrollment}, 401)
	api.json(t, "DELETE", "/api/shares/"+share.Code, owner, nil, 200)
	api.json(t, "GET", sharePath, "", nil, 404)
	server.Close()
	if err := legacyUpgradeRestore(t, f.cfg, backup, backupSHA); err != nil {
		t.Fatal(err)
	}
	if err := store.CheckModelMigrationReady(f.db); err != nil {
		t.Fatal(err)
	}
	if err := store.CheckAgentSchema(f.db); err != nil {
		t.Fatal(err)
	}
	observe := func(api *legacyUpgradeHTTP, method, path, token string, body any) int {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequestWithContext(t.Context(), method, api.base+path, bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := api.client.Do(req)
		if err != nil {
			t.Fatal("loopback TLS observation failed")
		}
		defer res.Body.Close()
		io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
		return res.StatusCode
	}
	// Never expose this compatibility stage outside loopback. Record whether
	// stale capabilities revived; a future stronger fence may already reject them.
	api, server = open(f.cfg)
	userAfterRestore := observe(api, "GET", "/api/auth/me", f.alice, nil)
	agentAfterRestore := observe(api, "POST", "/api/agent/heartbeat", registered.Credential, beat)
	shareAfterRestore := observe(api, "GET", sharePath, "", nil)
	for _, status := range []int{userAfterRestore, agentAfterRestore, shareAfterRestore} {
		if status != 200 && status != 401 && status != 404 {
			t.Fatal("unexpected restored capability status", status)
		}
	}
	server.Close()
	var restored model.FrpConfig
	if err := f.db.First(&restored, saved.ID).Error; err != nil || restored.ConfigText != saved.ConfigText {
		t.Fatal("restored encrypted configuration changed", err)
	}
	_, wrong := frpTestKeys(t, "different", map[string][]byte{"different": bytes.Repeat([]byte{12}, 32)})
	if text, err := wrong.OpenConfig(device, restored.ID, restored.ServerID, restored.ServerRevisionID, restored.ConfigText); err == nil || text != "" {
		t.Fatal("unavailable historical key yielded plaintext")
	}
	if text, err := f.cfg.FRPKeys.OpenConfig(device, restored.ID, restored.ServerID, restored.ServerRevisionID, restored.ConfigText); err != nil || text != plain {
		t.Fatal("separately retained key did not decrypt restored ciphertext", err)
	}
	var secret [32]byte
	if _, err := rand.Read(secret[:]); err != nil {
		t.Fatal(err)
	}
	recoveryCfg := f.cfg
	recoveryCfg.JWTSecret = hex.EncodeToString(secret[:])
	api, server = open(recoveryCfg)
	api.json(t, "GET", "/api/auth/me", f.alice, nil, 401)
	api.json(t, "GET", "/api/auth/me", f.bob, nil, 401)
	agentAfterKeyRotation := observe(api, "POST", "/api/agent/heartbeat", registered.Credential, beat)
	shareAfterKeyRotation := observe(api, "GET", sharePath, "", nil)
	for _, status := range []int{agentAfterKeyRotation, shareAfterKeyRotation} {
		if status != 200 && status != 401 && status != 404 {
			t.Fatal("unexpected independent credential status", status)
		}
	}
	owner = login(api, f.aliceID)
	api.json(t, "POST", revokePath, owner, map[string]string{"password": password}, 204)
	api.json(t, "POST", "/api/agent/heartbeat", registered.Credential, beat, 401)
	api.json(t, "POST", "/api/agent/enroll", "", map[string]string{"enrollment": pending.Enrollment}, 401)
	api.json(t, "DELETE", "/api/shares/"+share.Code, owner, nil, 200)
	api.json(t, "GET", sharePath, "", nil, 404)
	newCredential := register(api, issue(api, owner).Enrollment)
	if newCredential.Credential == registered.Credential {
		t.Fatal("reenrollment reused revoked secret")
	}
	api.json(t, "POST", "/api/agent/heartbeat", newCredential.Credential, beat, 200)
	api.json(t, "POST", "/api/agent/heartbeat", registered.Credential, beat, 401)
	if err := f.db.Model(&model.FrpReservation{}).Where("reference=?", hold.Reference).Count(&count).Error; err != nil || count != 1 {
		t.Fatal("credential recovery released an uncertain runtime claim", err)
	}
	var retainedHold model.FrpReservation
	if err := f.db.First(&retainedHold, hold.ID).Error; err != nil || !reflect.DeepEqual(retainedHold, hold) {
		t.Fatal("credential recovery changed the uncertain claim identity", err)
	}
	download := api.send(t, "GET", fmt.Sprintf("/api/files/%d/download", file.ID), owner, "", nil, 200)
	if !bytes.Equal(download, payload) {
		t.Fatal("recovery changed file bytes")
	}
	member := login(api, f.bobID)
	api.json(t, "GET", "/api/auth/me", member, nil, 200)
	api.send(t, "GET", fmt.Sprintf("/api/files/%d/download", file.ID), member, "", nil, 403)
	api.json(t, "POST", "/api/files/upload/init", member, map[string]any{"filename": "not-permitted.txt", "total_size": 1, "chunk_size": 1, "total_chunks": 1}, 403)
	api.json(t, "POST", "/api/admin/users", owner, map[string]any{"username": "must-not-create", "password": password}, 403)
	api.upload(t, owner, "recovery-new-upload.txt", []byte("new upload after recovery"))
	if !bytes.Equal(securitySnapshot, legacyUpgradeSnapshotQueries(t, f.db, securityQueries)) {
		t.Fatal("recovery changed retained passwords, user status, roles or custom policy")
	}
	report := map[string]any{"schema": 1, "passed": true, "go_version": runtime.Version(), "sql_bytes": len(dump), "sql_sha256": fmt.Sprintf("%x", backupSHA), "after_unsafe_restore_status": map[string]int{"user_session": userAfterRestore, "agent_credential": agentAfterRestore, "anonymous_share": shareAfterRestore}, "remediated": []string{"fresh JWT signing secret rejects both old user sessions despite retained Redis", "owner reauthentication revokes restored active and pending Agent identities", "old anonymous share revoked before public exposure", "new Agent enrollment and heartbeat accepted, old credential denied", "historical uncertain hold retained", "wrong historical encryption key fails closed; retained key decrypts unchanged ciphertext", "file bytes, cross-user denial and fresh upload verified over real loopback TLS"}, "limits": []string{"Synthetic private SQL snapshot, physical files and Redis deliberately retained", "All servers bound to loopback; no public production recovery or live tunnel shutdown claimed", "No real Keychain migration or FRPS credential/certificate rotation in this case", "Owner credentials available in fixture; real recovery must retain isolation until owner verification and ACL/share review finish"}}
	report["after_jwt_rotation_before_owner_revoke"] = map[string]int{"agent_credential": agentAfterKeyRotation, "anonymous_share": shareAfterKeyRotation}
	report["preserved_security_snapshot_sha256"] = fmt.Sprintf("%x", sha256.Sum256(securitySnapshot))
	receipt, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{password, registered.Credential, pending.Enrollment, newCredential.Credential, recoveryCfg.JWTSecret, configCanary, share.Code} {
		if bytes.Contains(receipt, []byte(secret)) {
			t.Fatal("recovery receipt contained a private test capability")
		}
	}
	result, err := os.OpenFile(output, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		t.Fatal(err)
	}
	encoder := json.NewEncoder(result)
	encoder.SetIndent("", "  ")
	err = encoder.Encode(report)
	closeErr := result.Close()
	if err != nil || closeErr != nil {
		t.Fatal("recovery receipt write failed", err, closeErr)
	}
	t.Logf("actual SQL rollback statuses: user=%d agent=%d share=%d; fresh signing key, owner credential/share revocation and Agent reenrollment passed; uncertain hold retained", userAfterRestore, agentAfterRestore, shareAfterRestore)
}
