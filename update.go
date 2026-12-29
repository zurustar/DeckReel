package main

import (
	"context"
	"debug/macho"
	"deckreel/internal/fftools"
	"encoding/json"
	"errors"
	"fmt"
	"go/version"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

type release struct{ Version, Sum, ProbeSum string }
type ToolStatus struct {
	Current, Latest string
	Available       bool
}

var number = regexp.MustCompile(`^[0-9]+\.[0-9]+(\.[0-9]+)?$`)

func newer(candidate, current string) bool {
	return number.MatchString(candidate) && (current == "" || version.Compare("go"+candidate, "go"+current) > 0)
}
func updateRoot() (string, error) {
	base, e := os.UserCacheDir()
	return filepath.Join(base, "DeckReel", "ffmpeg"), e
}
func archive(root, sum string) string { return filepath.Join(root, sum+".zip") }

// Windows stores both tools in one ZIP. Keep its existing active.json valid.
func (r release) verify(root string) bool {
	if !number.MatchString(r.Version) || !fftools.Verify(archive(root, r.Sum), r.Sum) {
		return false
	}
	if runtime.GOOS == "windows" {
		return r.ProbeSum == ""
	}
	return fftools.Verify(archive(root, r.ProbeSum), r.ProbeSum)
}
func (r release) extract(root, dir string) error {
	if r.ProbeSum == "" {
		return fftools.Extract(archive(root, r.Sum), dir, fftools.Names...)
	}
	if err := fftools.Extract(archive(root, r.Sum), dir, fftools.Names[0]); err != nil {
		return err
	}
	return fftools.Extract(archive(root, r.ProbeSum), dir, fftools.Names[1])
}
func active(root string) release {
	data, e := os.ReadFile(filepath.Join(root, "active.json"))
	var r release
	if e == nil && json.Unmarshal(data, &r) == nil && r.verify(root) {
		return r
	}
	return release{}
}
func (a *App) ToolInfo(check bool) (ToolStatus, error) {
	status, _, e := a.toolInfo(check)
	return status, e
}
func (a *App) toolInfo(check bool) (ToolStatus, fftools.Source, error) {
	var source fftools.Source
	root, e := updateRoot()
	if e != nil {
		return ToolStatus{}, source, e
	}
	status := ToolStatus{Current: active(root).Version}
	if check {
		source, e = fftools.Latest(a.ctx, runtime.GOOS)
		if e != nil {
			return status, source, e
		}
		if !number.MatchString(source.Version) {
			return status, source, errors.New("配布バージョンを確認できません")
		}
		status.Latest = source.Version
		status.Available = newer(status.Latest, status.Current)
	}
	return status, source, nil
}
func (a *App) UpdateTools(expected string) (ToolStatus, error) {
	status, source, e := a.toolInfo(true)
	if e != nil || !status.Available {
		return status, e
	}
	if expected != status.Latest {
		return status, errors.New("配布版が変更されました。もう一度確認してください")
	}
	root, e := updateRoot()
	if e != nil {
		return status, e
	}
	if e = os.MkdirAll(root, 0700); e != nil {
		return status, e
	}
	r := release{Version: expected}
	sums := []*string{&r.Sum, &r.ProbeSum}
	for i, url := range source.Archives {
		sum, err := fftools.Metadata(a.ctx, url+".sha256")
		if err != nil {
			return status, err
		}
		if !fftools.Valid(sum) {
			return status, errors.New("不正な SHA256 です")
		}
		if err = fftools.Download(a.ctx, url, archive(root, sum), sum); err != nil {
			return status, err
		}
		*sums[i] = sum
	}
	if e = activate(a.ctx, root, r); e != nil {
		return status, e
	}
	return ToolStatus{Current: expected, Latest: expected}, nil
}

// Publish the pointer only after both tools pass their smoke tests.
func activate(ctx context.Context, root string, r release) error {
	return install(root, r, func(dir string) error { return checkTools(ctx, dir, r.Version) })
}
func install(root string, r release, check func(string) error) error {
	if !r.verify(root) {
		return errors.New("更新ファイルを検証できません")
	}
	dir, e := os.MkdirTemp(root, "verify-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	if e = r.extract(root, dir); e != nil {
		return e
	}
	if e = check(dir); e != nil {
		return e
	}
	// Restoring a missing ZIP can make the existing active.json valid again.
	current := active(root)
	if current == r {
		return nil
	}
	if !newer(r.Version, current.Version) {
		return errors.New("更新済みです")
	}
	data, e := json.Marshal(r)
	if e != nil {
		return e
	}
	tmp := filepath.Join(dir, "active.json")
	if e = os.WriteFile(tmp, data, 0600); e != nil {
		return e
	}
	return os.Rename(tmp, filepath.Join(root, "active.json"))
}
func checkTools(ctx context.Context, dir, expected string) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	for _, name := range fftools.Names {
		path := filepath.Join(dir, name)
		if runtime.GOOS == "darwin" {
			f, err := macho.Open(path)
			if err != nil {
				return err
			}
			f.Close()
			if f.Cpu != macho.CpuArm64 {
				return errors.New("Apple Silicon 用の実行ファイルが必要です")
			}
		}
		data, e := command(ctx, dir, path, "-version").Output()
		if e != nil || !strings.HasPrefix(string(data), strings.TrimSuffix(name, ".exe")+" version "+expected+"-") {
			return fmt.Errorf("%s のバージョン検証に失敗しました", name)
		}
	}
	out, err := command(ctx, dir, filepath.Join(dir, fftools.Names[0]), "-hide_banner", "-encoders").Output()
	if err != nil || !strings.Contains(string(out), " libx264 ") {
		return errors.New("H.264 エンコーダーを確認できません")
	}
	return nil
}
