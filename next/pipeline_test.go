package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMovie(t *testing.T) {
	root := os.Getenv("DECKREEL_FIXTURE")
	if root == "" || os.Getenv("DECKREEL_MOVIE") != "1" {
		t.Skip()
	}
	isolateCache(t, t.TempDir())
	a := App{ctx: t.Context()}
	info, err := a.ToolInfo(true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.UpdateTools(info.Latest); err != nil {
		t.Fatal(err)
	}
	j := Job{Input: filepath.Join(root, "720.pptx"), Output: filepath.Join(t.TempDir(), "test.mp4"), Speed: 1, Style: 3}
	for i, width := range []int{0, 1280, 960, 768, 768} {
		j.Width = width
		t.Log("width", width)
		hits := 0
		err := convert(context.Background(), j, func(s string) {
			t.Log(s)
			if strings.Contains(s, "キャッシュを使用") {
				hits++
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		j.Overwrite = true
		if i == 4 && hits != 2 || i < 4 && hits != 0 {
			t.Fatal(hits)
		}
	}
	j.Overwrite = false
	if convert(context.Background(), j, func(string) {}) == nil {
		t.Fatal("overwrite")
	}
}

func isolateCache(t *testing.T, root string) {
	t.Helper()
	t.Setenv("LocalAppData", root)
	t.Setenv("HOME", root)
}
