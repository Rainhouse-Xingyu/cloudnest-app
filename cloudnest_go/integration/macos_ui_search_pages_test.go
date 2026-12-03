//go:build integration && darwin

package integration

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"testing"
)

// Actual private API uploads for visible pagination acceptance. JPEGs decode;
// MOV bytes exercise only candidate pagination and must not be called playback.
func seedNativeUISearchPages(t *testing.T, f *fixture, manifest map[string]any) {
	t.Helper()
	parent := fixtureFolder(t, f, f.alice, "Paged media fixture", 0)
	var payload bytes.Buffer
	if err := jpeg.Encode(&payload, image.NewRGBA(image.Rect(0, 0, 16, 16)), nil); err != nil {
		t.Fatal(err)
	}
	photos := make([]int64, 127)
	for i := 126; i >= 0; i-- {
		row := f.uploadTo(t, f.alice, fmt.Sprintf("Paged-%03d.jpg", i), payload.Bytes(), parent.ID)
		photos[i] = row.ID
	}
	movies := make([]int64, 55)
	for i := 54; i >= 0; i-- {
		row := f.uploadTo(t, f.alice, fmt.Sprintf("Motion-Paged-%03d.mov", i), []byte("synthetic candidate metadata, not a playable movie"), parent.ID)
		movies[i] = row.ID
	}
	manifest["search_page_parent_id"], manifest["search_page_photo_ids"], manifest["search_page_motion_ids"] = parent.ID, photos, movies
}
