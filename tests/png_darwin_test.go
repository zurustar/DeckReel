//go:build arm64

package tests

import (
	"context"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Keep this opt-in probe separate from the production renderer. PowerPoint may
// return an error, a single file, or a directory with localized slide names.
const pngProbe = `on run argv
 set src to POSIX file (item 1 of argv)
 set dst to (POSIX file (item 2 of argv)) as text
 set deckName to item 3 of argv
 tell application "Microsoft PowerPoint"
  with timeout of 30 seconds
   log "open:start"
   open src
   set deck to presentation deckName
   log "open:done"
   try
    log "png:start"
    save deck in dst as save as PNG
    log "png:done"
    delay 2
   on error msg number n
    log ("png:error " & n & " " & msg)
    close deck saving no
    error msg number n
   end try
   log "close:start"
   close deck saving no
   log "close:done"
  end timeout
 end tell
end run`

func TestDirectPNG(t *testing.T) {
	root := os.Getenv("DECKREEL_PNG_FIXTURE")
	if root == "" {
		t.Skip("requires disposable PowerPoint fixtures")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, width := range []int{960, 720} {
		data, err := os.ReadFile(filepath.Join(root, fmt.Sprintf("%d.pptx", width)))
		if err != nil {
			t.Fatal(err)
		}
		dir, err := os.MkdirTemp(root, "png-probe-")
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Base(dir) + ".pptx"
		src := filepath.Join(dir, name)
		if err := os.WriteFile(src, data, 0600); err != nil {
			t.Fatal(err)
		}
		t.Log("input", src)
		dst := filepath.Join(dir, "slides.png")
		ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
		cmd := exec.CommandContext(ctx, "/usr/bin/osascript", "-e", pngProbe, src, dst, name)
		cmd.Dir = dir
		result, runErr := cmd.CombinedOutput()
		cancel()
		t.Log(string(result))
		count := 0
		err = filepath.WalkDir(dir, func(path string, d os.DirEntry, e error) error {
			if e != nil {
				return e
			}
			if d.IsDir() || !strings.EqualFold(filepath.Ext(path), ".png") {
				return nil
			}
			f, e := os.Open(path)
			if e != nil {
				return e
			}
			defer f.Close()
			cfg, e := png.DecodeConfig(f)
			if e != nil {
				return e
			}
			count++
			t.Log(path, cfg.Width, cfg.Height)
			if cfg.Width < width*2 || cfg.Height < 1080 || cfg.Width*540 != cfg.Height*width {
				t.Errorf("unexpected size %dx%d", cfg.Width, cfg.Height)
			}
			return nil
		})
		if err != nil {
			t.Error(err)
		}
		if runErr != nil {
			t.Error(runErr)
			if !strings.Contains(string(result), "open:done") || strings.Contains(string(result), "-1712") {
				return
			}
		}
		if count != 2 && count != 3 {
			t.Errorf("unexpected PNG count: %d", count)
		}
	}
}
