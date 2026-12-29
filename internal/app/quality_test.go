package app

import (
	"os"
	"path/filepath"
	"testing"
)

// Opt in: renders the quality deck with the production renderer of the current
// OS (Mac: PDF route, Windows: direct PNG) and keeps the images for comparison.
//
//	DECKREEL_QUALITY_DECK=quality.pptx DECKREEL_QUALITY_OUTPUT=empty-dir go test -count=1 -run '^TestRenderQuality$' ./internal/app
func TestRenderQuality(t *testing.T) {
	deck, out := os.Getenv("DECKREEL_QUALITY_DECK"), os.Getenv("DECKREEL_QUALITY_OUTPUT")
	if deck == "" || out == "" {
		t.Skip("set DECKREEL_QUALITY_DECK and DECKREEL_QUALITY_OUTPUT")
	}
	dir := t.TempDir()
	if err := render(t.Context(), dir, deck, 1920, 1080); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"1.png", "2.png", "4.png"} {
		data, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, n), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "3.png")); !os.IsNotExist(err) {
		t.Fatal("hidden slide 3 was rendered")
	}
}
