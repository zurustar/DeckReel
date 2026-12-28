package main

import (
	"context"
	"deckreel/internal/fftools"
	"encoding/json"
	"errors"
	"fmt"
	"go/version"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type release struct{ Version, Sum string }
type ToolStatus struct {
	Current, Latest string
	Available       bool
}

var number = regexp.MustCompile(`^[0-9]+\.[0-9]+(\.[0-9]+)?$`)

func newer(candidate, current string) bool {
	return number.MatchString(candidate) && version.Compare("go"+candidate, "go"+current) > 0
}
func updateRoot() (string, error) {
	base, e := os.UserCacheDir()
	return filepath.Join(base, "DeckReel", "ffmpeg"), e
}
func (r release) path(root string) string { return filepath.Join(root, r.Sum+".zip") }
func active(root string) release {
	data, e := os.ReadFile(filepath.Join(root, "active.json"))
	var r release
	if e == nil && json.Unmarshal(data, &r) == nil && newer(r.Version, bundled) && fftools.Verify(r.path(root), r.Sum) {
		return r
	}
	return release{Version: bundled}
}
func (a *App) ToolInfo(check bool) (ToolStatus, error) {
	root, e := updateRoot()
	if e != nil {
		return ToolStatus{}, e
	}
	status := ToolStatus{Current: active(root).Version}
	if check {
		v, e := fftools.Metadata(a.ctx, ".ver")
		if e != nil {
			return status, e
		}
		if !number.MatchString(v) {
			return status, errors.New("配布バージョンを確認できません")
		}
		status.Latest = v
		status.Available = newer(v, status.Current)
	}
	return status, nil
}
func (a *App) UpdateTools(expected string) (ToolStatus, error) {
	status, e := a.ToolInfo(true)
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
	sum, e := fftools.Metadata(a.ctx, ".sha256")
	if e != nil {
		return status, e
	}
	r := release{expected, sum}
	if !fftools.Valid(sum) {
		return status, errors.New("不正な SHA256 です")
	}
	if e = fftools.Download(a.ctx, r.path(root), sum); e != nil {
		return status, e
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
	if !fftools.Verify(r.path(root), r.Sum) {
		return errors.New("更新ファイルを検証できません")
	}
	dir, e := os.MkdirTemp(root, "verify-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	if e = fftools.Extract(r.path(root), dir); e != nil {
		return e
	}
	if e = check(dir); e != nil {
		return e
	}
	if !newer(r.Version, active(root).Version) {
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
		data, e := command(ctx, dir, filepath.Join(dir, name), "-version").Output()
		if e != nil || !strings.HasPrefix(string(data), strings.TrimSuffix(name, ".exe")+" version "+expected+"-") {
			return fmt.Errorf("%s のバージョン検証に失敗しました", name)
		}
	}
	return nil
}
