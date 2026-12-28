package main

import (
	"archive/zip"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const url = "https://www.gyan.dev/ffmpeg/builds/ffmpeg-release-essentials.zip"

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func fetch(s string) io.ReadCloser {
	r, e := (&http.Client{Timeout: 10 * time.Minute}).Get(s)
	check(e)
	if r.StatusCode != 200 {
		panic(r.Status)
	}
	return r.Body
}
func main() {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		panic("Windows x64 only")
	}
	check(os.MkdirAll("work", 0755))
	file := "work/ffmpeg.zip"
	if len(os.Args) == 1 {
		b := fetch(url + ".sha256")
		raw, e := io.ReadAll(io.LimitReader(b, 1024))
		b.Close()
		check(e)
		sum := strings.ToLower(strings.Fields(string(raw))[0])
		if len(sum) != 64 {
			panic("invalid SHA256")
		}
		if digest(file) != sum {
			fmt.Println("Downloading FFmpeg", sum)
			src := fetch(url)
			f, e := os.Create(file + ".part")
			check(e)
			_, e = io.Copy(f, src)
			src.Close()
			check(e)
			check(f.Close())
			if digest(file+".part") != sum {
				panic("FFmpeg checksum mismatch")
			}
			check(os.Rename(file+".part", file))
		}
		check(os.WriteFile(file+".sha256", []byte(sum), 0644))
	} else {
		if len(os.Args) != 2 || os.Args[1] != "-offline" {
			panic("expected -offline")
		}
		raw, e := os.ReadFile(file + ".sha256")
		check(e)
		if len(raw) != 64 || digest(file) != string(raw) {
			panic("invalid cache")
		}
	}
	z, e := zip.OpenReader(file)
	check(e)
	defer z.Close()
	check(os.MkdirAll("work/bin", 0755))
	for _, name := range []string{"ffmpeg.exe", "ffprobe.exe"} {
		found := false
		for _, item := range z.File {
			if !strings.HasSuffix(item.Name, "/bin/"+name) {
				continue
			}
			r, e := item.Open()
			check(e)
			dst := filepath.Join("work/bin", name)
			f, e := os.Create(dst)
			check(e)
			_, e = io.Copy(f, r)
			r.Close()
			check(e)
			check(f.Close())
			found = true
			break
		}
		if !found {
			panic(name)
		}
	}
	cmd := exec.Command("go", "build", "-tags", "production,desktop", "-ldflags", "-s -w -H windowsgui", "-o", "work/DeckReel.exe", ".")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	check(cmd.Run())
}
func digest(path string) string {
	f, e := os.Open(path)
	if e != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	_, e = io.Copy(h, f)
	check(e)
	return fmt.Sprintf("%x", h.Sum(nil))
}
