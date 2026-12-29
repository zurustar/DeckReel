package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"deckreel/frontend"
	"deckreel/internal/fftools"
)

func TestUpdate(t *testing.T) {
	if !newer("10.0", "9.1") || newer("9.1", "9.1") || newer("9.0", "9.1") || newer("invalid", "9.1") {
		t.Fatal("version comparison")
	}
}
func TestInstallArchive(t *testing.T) {
	if os.Getenv("DECKREEL_INSTALL_TEST") != "1" {
		t.Skip("requires network")
	}
	isolateCache(t, t.TempDir())
	a := App{ctx: t.Context()}
	status, err := a.ToolInfo(true)
	if err != nil || !status.Available || status.Current != "" {
		t.Fatal(status, err)
	}
	installed, err := a.UpdateTools(status.Latest)
	if err != nil || installed.Current != status.Latest {
		t.Fatal(installed, err)
	}
	t.Log("installed", installed.Current)
	local, err := a.ToolInfo(false)
	if err != nil || local.Current != installed.Current {
		t.Fatal(local, err)
	}
	dir := t.TempDir()
	v, err := prepareTools(dir)
	if err != nil || v != installed.Current {
		t.Fatal(v, err)
	}
	if err := checkTools(t.Context(), dir, v); err != nil {
		t.Fatal(err)
	}
	out, err := command(t.Context(), dir, filepath.Join(dir, fftools.Names[0]), "-v", "error", "-f", "lavfi", "-i", "color=size=768x432:rate=2:duration=1", "-f", "lavfi", "-i", "anullsrc=r=48000:cl=mono:d=1", "-c:v", "libx264", "-c:a", "aac", "test.mp4").CombinedOutput()
	if err != nil {
		t.Fatal(err, string(out))
	}
	out, err = command(t.Context(), dir, filepath.Join(dir, fftools.Names[1]), "-v", "error", "-show_entries", "stream=codec_name", "test.mp4").CombinedOutput()
	if err != nil || !strings.Contains(string(out), "h264") || !strings.Contains(string(out), "aac") {
		t.Fatal(err, string(out))
	}
	root, _ := updateRoot()
	r := active(root)
	if err := os.Remove(archive(root, r.Sum)); err != nil {
		t.Fatal(err)
	}
	if active(root).Version != "" {
		t.Fatal("missing archive accepted")
	}
	if _, err = a.UpdateTools(v); err != nil || active(root) != r {
		t.Fatal("reinstall failed", err)
	}
}
func TestGuide(t *testing.T) {
	b, e := frontend.Assets.ReadFile("index.html")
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
