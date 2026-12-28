package main

import (
	"context"
	"deckreel/internal/fftools"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestUpdate(t *testing.T) {
	if !newer("10.0", "9.1") || newer("9.1", "9.1") || newer("9.0", "9.1") || newer("invalid", "9.1") {
		t.Fatal("version comparison")
	}
}
func TestInstallArchive(t *testing.T) {
	if os.Getenv("DECKREEL_INSTALL_TEST") != "1" {
		t.Skip("requires production build and cached archive")
	}
	root := t.TempDir()
	sum, e := os.ReadFile("work/ffmpeg.zip.sha256")
	if e != nil {
		t.Fatal(e)
	}
	r := release{bundled, string(sum)}
	if !fftools.Valid(r.Sum) {
		t.Fatal("invalid cache")
	}
	if e = os.Link("work/ffmpeg.zip", r.path(root)); e != nil {
		t.Fatal(e)
	}
	old := bundled
	defer func() { bundled = old }()
	bundled = "1.0"
	if e = activate(context.Background(), root, r); e != nil {
		t.Fatal(e)
	}
	if active(root) != r {
		t.Fatal("not active")
	}
	if activate(context.Background(), root, release{"99.0", strings.Repeat("0", 64)}) == nil || active(root) != r {
		t.Fatal("invalid update replaced active tools")
	}
	if e = os.Remove(r.path(root)); e != nil {
		t.Fatal(e)
	}
	if active(root).Version != bundled {
		t.Fatal("no fallback")
	}
}
func TestGuide(t *testing.T) {
	b, e := web.ReadFile("frontend/index.html")
	if e != nil {
		t.Fatal(e)
	}
	_, s, _ := strings.Cut(string(b), `id="example">`)
	ex, _, _ := strings.Cut(s, "</pre>")
	var rules []reading
	if json.Unmarshal([]byte(ex), &rules) != nil || script("生成AI API", rules) != "せいせいエーアイ エーピーアイ" {
		t.Fatal(ex)
	}
}
func TestReleaseInfo(t *testing.T) {
	if os.Getenv("DECKREEL_CHECK") != "1" {
		t.Skip()
	}
	status, e := (&App{ctx: context.Background()}).ToolInfo(true)
	if e != nil {
		t.Fatal(e)
	}
	t.Logf("%+v", status)
}
