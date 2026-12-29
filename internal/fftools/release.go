// Package fftools downloads and verifies FFmpeg distributions.
package fftools

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

const URL = "https://www.gyan.dev/ffmpeg/builds/ffmpeg-release-essentials.zip"

var Names = []string{binary("ffmpeg"), binary("ffprobe")}

func binary(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

const MacURL = "https://ffmpeg.martin-riedl.de/"

type Source struct {
	Version  string
	Archives []string
}

var macRelease = regexp.MustCompile(`/download/macos/arm64/([0-9]+_([0-9]+[.][0-9]+(?:[.][0-9]+)?))/ffmpeg[.]zip"`)

func Latest(ctx context.Context, platform string) (Source, error) {
	if platform == "windows" {
		v, e := Metadata(ctx, URL+".ver")
		return Source{v, []string{URL}}, e
	}
	if platform != "darwin" {
		return Source{}, errors.New("未対応の OS です")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var page strings.Builder
	if e := fetch(ctx, MacURL, &page, 2<<20); e != nil {
		return Source{}, e
	}
	m := macRelease.FindStringSubmatch(page.String())
	if m == nil {
		return Source{}, errors.New("Mac 用の安定版を確認できません")
	}
	base := MacURL + "download/macos/arm64/" + m[1] + "/"
	return Source{m[2], []string{base + "ffmpeg.zip", base + "ffprobe.zip"}}, nil
}

func fetch(ctx context.Context, url string, target io.Writer, limit int64) error {
	req, e := http.NewRequestWithContext(ctx, "GET", url, nil)
	if e != nil {
		return e
	}
	client := http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || len(via) > 8 {
			return errors.New("転送先を確認できません")
		}
		return nil
	}}
	r, e := client.Do(req)
	if e != nil {
		return e
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("FFmpeg 配布元: %s", r.Status)
	}
	n, e := io.Copy(target, io.LimitReader(r.Body, limit+1))
	if n > limit {
		return errors.New("ダウンロードサイズが上限を超えました")
	}
	return e
}
func Metadata(ctx context.Context, url string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var s strings.Builder
	if e := fetch(ctx, url, &s, 1024); e != nil {
		return "", e
	}
	parts := strings.Fields(s.String())
	if len(parts) == 0 {
		return "", errors.New("配布情報が空です")
	}
	return strings.ToLower(parts[0]), nil
}
func Valid(sum string) bool {
	_, e := hex.DecodeString(sum)
	return e == nil && len(sum) == 64
}
func Verify(file, sum string) bool {
	if !Valid(sum) {
		return false
	}
	f, e := os.Open(file)
	if e != nil {
		return false
	}
	defer f.Close()
	h := sha256.New()
	_, e = io.Copy(h, f)
	return e == nil && hex.EncodeToString(h.Sum(nil)) == sum
}
func Download(ctx context.Context, url, file, sum string) error {
	if !Valid(sum) {
		return errors.New("SHA256 が不正です")
	}
	if Verify(file, sum) {
		return nil
	}
	f, e := os.CreateTemp(filepath.Dir(file), "download-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	e = fetch(ctx, url, f, 512<<20)
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	if !Verify(f.Name(), sum) {
		return errors.New("FFmpeg の SHA256 が一致しません")
	}
	return os.Rename(f.Name(), file)
}
func Extract(file, dir string, names ...string) error {
	z, e := zip.OpenReader(file)
	if e != nil {
		return e
	}
	defer z.Close()
	for _, name := range names {
		var match *zip.File
		for _, item := range z.File {
			if item.Name == name || strings.HasSuffix(item.Name, "/bin/"+name) {
				match = item
				break
			}
		}
		if match == nil || match.UncompressedSize64 > 512<<20 {
			return fmt.Errorf("%s が見つからないかサイズが不正です", name)
		}
		r, e := match.Open()
		if e != nil {
			return e
		}
		dst, e := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
		if e != nil {
			r.Close()
			return e
		}
		_, e = io.Copy(dst, r)
		r.Close()
		closeErr := dst.Close()
		if e != nil {
			return e
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
