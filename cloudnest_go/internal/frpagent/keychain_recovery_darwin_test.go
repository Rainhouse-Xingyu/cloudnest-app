//go:build darwin && cgo && keychainnative

package frpagent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Separate processes must fetch the original Keychain key; this must not pass
// merely because the parent retained an AEAD/key in memory. No login Keychain
// or search-list/default changes are involved.
func TestDarwinKeychainBackupRestore(t *testing.T) {
	if path := os.Getenv("CLOUDNEST_KEYCHAIN_RESTORE_CHILD"); path != "" {
		s, err := OpenStore(path)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		mode := os.Getenv("CLOUDNEST_KEYCHAIN_RESTORE_EXPECT")
		err = UnlockVault(s, VaultOptions{}, false)
		if mode == "unavailable" {
			if !errors.Is(err, ErrVault) || s.vault != nil {
				t.Fatal("unavailable Keychain was bypassed", err)
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		identity, err := s.ReadSecret("identity.json")
		if mode == "wrong-key" {
			if !errors.Is(err, ErrVault) || len(identity) != 0 {
				t.Fatal("wrong recovered key authenticated ciphertext")
			}
			return
		}
		if mode != "read" || err != nil || !bytes.Equal(identity, []byte("synthetic-backed-up-identity")) {
			t.Fatal("restored identity differs", err)
		}
		state, err := s.ReadSecret("state.json")
		if err != nil || !bytes.Equal(state, []byte("synthetic-backed-up-journal")) {
			t.Fatal("restored journal differs", err)
		}
		return
	}

	newChain := func(name string) (string, []byte) {
		t.Helper()
		password, err := randomID()
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), name+".keychain")
		if err := testKeychainOperation(path, []byte(password), 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := testKeychainOperation(path, []byte(password), 3); err != nil {
				t.Error(err)
			}
		})
		return path, []byte(password)
	}
	chain, chainPassword := newChain("original")
	s, err := OpenStore(filepath.Join(t.TempDir(), "original-state"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := UnlockVault(s, VaultOptions{Keychain: chain}, true); err != nil {
		t.Fatal(err)
	}
	for name, plain := range map[string]string{"identity.json": "synthetic-backed-up-identity", "state.json": "synthetic-backed-up-journal"} {
		if err := s.WriteSecret(name, []byte(plain)); err != nil {
			t.Fatal(err)
		}
	}
	meta := s.vault.metadata
	backup := map[string][]byte{}
	for _, name := range []string{"vault.json", "identity.json", "state.json"} {
		raw, err := s.Read(name, 8192)
		if err != nil || bytes.Contains(raw, []byte("synthetic-backed-up")) {
			t.Fatal("backup was unreadable or exposed plaintext", err)
		}
		backup[name] = raw
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	restored, err := OpenStore(filepath.Join(t.TempDir(), "restored-state"))
	if err != nil {
		t.Fatal(err)
	}
	for name, raw := range backup {
		if err := restored.Write(name, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	restored.Close()
	// Keep original state and original key intact; all damage is confined to
	// the copied backup or to a second throwaway Keychain.
	checkUnchanged := func() {
		t.Helper()
		for name, want := range backup {
			got, err := os.ReadFile(filepath.Join(restored.Path, name))
			if err != nil || !bytes.Equal(got, want) {
				t.Fatal("backup recovery rewrote ciphertext/metadata", name, err)
			}
		}
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	child := func(mode string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, executable, "-test.run=^TestDarwinKeychainBackupRestore$", "-test.timeout=15s", "-test.v")
		cmd.Env = append(os.Environ(), "CLOUDNEST_KEYCHAIN_RESTORE_CHILD="+restored.Path, "CLOUDNEST_KEYCHAIN_RESTORE_EXPECT="+mode)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("new-process recovery %s failed: %v %s", mode, err, out)
		}
	}
	child("read")
	checkUnchanged()
	if err := testKeychainOperation(chain, chainPassword, 1); err != nil {
		t.Fatal(err)
	}
	child("unavailable")
	checkUnchanged()
	if err := testKeychainOperation(chain, chainPassword, 2); err != nil {
		t.Fatal(err)
	}
	child("read")
	checkUnchanged()
	// Restored metadata refers to a missing key in a real, isolated Keychain.
	other, _ := newChain("unrelated")
	meta.Keychain = other
	raw, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(restored.Path, "vault.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	child("unavailable")
	if err := keychainKey(other, meta.ID, bytes.Repeat([]byte{0x44}, 32), true); err != nil {
		t.Fatal(err)
	}
	child("wrong-key")
	if err := os.WriteFile(filepath.Join(restored.Path, "vault.json"), backup["vault.json"], 0600); err != nil {
		t.Fatal(err)
	}
	child("read")
	checkUnchanged()
	// Missing metadata cannot cause protect-state to mint a replacement key
	// for already encrypted backups. Preserve the original metadata off-path.
	metaPath := filepath.Join(restored.Path, "vault.json")
	if err := os.Rename(metaPath, metaPath+".retained"); err != nil {
		t.Fatal(err)
	}
	copyStore, err := OpenStore(restored.Path)
	if err != nil {
		t.Fatal(err)
	}
	err = ProtectState(copyStore, VaultOptions{Keychain: chain})
	copyStore.Close()
	if !errors.Is(err, ErrPlainState) {
		t.Fatal("missing metadata generated a replacement vault", err)
	}
	if _, err := os.Stat(metaPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("missing metadata was silently recreated", err)
	}
	if err := os.Rename(metaPath+".retained", metaPath); err != nil {
		t.Fatal(err)
	}
	child("read")
	checkUnchanged()
}
