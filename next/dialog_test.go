package main

import (
	"path/filepath"
	"testing"
)

func TestOutputOptions(t *testing.T) {
	dir := t.TempDir()
	name := "資料 改訂版.MP4"
	for _, tc := range []struct{ path, folder, file string }{
		{"", "", "DeckReel.mp4"},
		{filepath.Join(dir, name), dir, name},
		{filepath.Join(dir, "missing", name), "", name},
		{filepath.Join(dir, "source.pptx"), "", "DeckReel.mp4"},
	} {
		opts := outputOptions(tc.path)
		if opts.DefaultDirectory != tc.folder || opts.DefaultFilename != tc.file || len(opts.Filters) != 1 || opts.Filters[0].Pattern != "*.mp4" {
			t.Errorf("%q: %+v", tc.path, opts)
		}
	}
}
