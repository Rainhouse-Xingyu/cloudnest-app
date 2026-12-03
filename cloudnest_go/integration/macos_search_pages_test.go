//go:build integration && darwin

package integration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"cloudenest_go/model"
)

func TestMacOSClientSearchPages(t *testing.T) {
	if os.Getenv("CLOUDNEST_TEST_SWIFT") != "1" {
		t.Skip("set CLOUDNEST_TEST_SWIFT=1 for actual Core search paging")
	}
	f := newFixture(t)
	var payload bytes.Buffer
	if err := jpeg.Encode(&payload, image.NewRGBA(image.Rect(0, 0, 16, 16)), nil); err != nil {
		t.Fatal(err)
	}
	ids := make([]int64, 127)
	for i := 126; i >= 0; i-- {
		row := f.upload(t, f.alice, fmt.Sprintf("Paged-%03d.jpg", i), payload.Bytes())
		ids[i] = row.ID
	}
	f.upload(t, f.bob, "Paged-private.jpg", payload.Bytes())
	movies := make([]int64, 55)
	for i := 54; i >= 0; i-- {
		row := f.upload(t, f.alice, fmt.Sprintf("Motion-Paged-%03d.mov", i), []byte("synthetic candidate metadata; no video playback claim"))
		movies[i] = row.ID
	}
	server := newNativeTLSServer(f, f.router)
	defer server.Close()
	root := t.TempDir()
	certificate := filepath.Join(root, "server.der")
	if err := os.WriteFile(certificate, server.Certificate().Raw, 0600); err != nil {
		t.Fatal(err)
	}
	var user model.User
	if err := f.db.First(&user, f.aliceID).Error; err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]any{"origin": server.URL, "certificate": certificate, "username": user.Username, "password": "disposable-fixture-password", "photos": ids, "movies": movies})
	if err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(root, "fixture.json")
	if err := os.WriteFile(manifest, data, 0600); err != nil {
		t.Fatal(err)
	}
	packagePath, err := filepath.Abs("../../cloudnest_macos")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command("swift", "test", "--package-path", packagePath, "--filter", "realBackendSearchPages")
	command.Env = append(os.Environ(), "CLOUDNEST_SWIFT_SEARCH_PAGE_FIXTURE="+manifest)
	output, err := command.CombinedOutput()
	t.Log(string(output))
	if err != nil {
		t.Fatal(err)
	}
}
