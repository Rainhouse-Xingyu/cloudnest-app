package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestActualInventoryNeedsNoEnvironmentOrFilesystemState(t *testing.T) {
	directory := t.TempDir()
	t.Chdir(directory)
	t.Setenv("MYSQL_DSN", "invalid-and-must-not-be-opened")
	t.Setenv("REDIS_ADDR", "invalid-and-must-not-be-contacted")
	var out, diagnostics bytes.Buffer
	if run(nil, &out, &diagnostics) != 0 {
		t.Fatal(diagnostics.String())
	}
	var entries []routeEntry
	if err := json.Unmarshal(out.Bytes(), &entries); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, entry := range entries {
		seen[entry.Method+" "+entry.Path] = true
	}
	for _, critical := range []string{"GET /healthz", "GET /readyz", "GET /api/auth/me", "POST /api/auth/logout", "POST /api/agent/commands/claim", "POST /api/ai/search/nl", "POST /api/files/upload/complete", "GET /api/frp/devices/:id/commands/next"} {
		if !seen[critical] {
			t.Fatal("actual critical registration missing", critical)
		}
	}
	files, err := os.ReadDir(directory)
	if err != nil || len(files) != 0 {
		t.Fatal("inventory created runtime state", err)
	}
}

func TestDocumentationDriftAndMalformedInventoriesFail(t *testing.T) {
	actual, err := actualRoutes()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "routes.json")
	good, err := json.Marshal(actual)
	if err != nil {
		t.Fatal(err)
	}
	missing, err := json.Marshal(actual[1:])
	if err != nil {
		t.Fatal(err)
	}
	duplicate, err := json.Marshal(append(append([]routeEntry{}, actual...), actual[0]))
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name  string
		input []byte
		want  int
	}{
		{"complete", good, 0}, {"missing-registered-route", missing, 1}, {"duplicate", duplicate, 1},
		{"unknown-fields", []byte(`[{"method":"GET","path":"/healthz","handler":"invented"}]`), 1},
		{"trailing-document", append(append([]byte{}, good...), []byte(` []`)...), 1},
		{"oversized", []byte(strings.Repeat(" ", (1<<20)+1)), 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := os.WriteFile(path, test.input, 0600); err != nil {
				t.Fatal(err)
			}
			var out, diagnostics bytes.Buffer
			if got := run([]string{"--check", path}, &out, &diagnostics); got != test.want {
				t.Fatalf("exit=%d want=%d diagnostics=%s", got, test.want, diagnostics.String())
			}
		})
	}
}
