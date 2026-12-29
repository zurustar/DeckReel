package main

import (
	"context"
	"deckreel/internal/fftools"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func main() {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		panic("Windows x64 only")
	}
	buildWindows()
}

func buildWindows() {
	check(os.MkdirAll("work", 0755))
	file := "work/ffmpeg.zip"

	if len(os.Args) == 1 {
		sum, e := fftools.Metadata(context.Background(), ".sha256")
		check(e)
		check(fftools.Download(context.Background(), file, sum))
		check(os.WriteFile(file+".sha256", []byte(sum), 0644))
	} else {
		if len(os.Args) != 2 || os.Args[1] != "-offline" {
			panic("expected -offline")
		}
		raw, e := os.ReadFile(file + ".sha256")
		check(e)
		if !fftools.Verify(file, string(raw)) {
			panic("invalid cache")
		}
	}
	check(os.MkdirAll("work/bin", 0755))
	check(fftools.Extract(file, "work/bin"))
	var version string
	for _, name := range fftools.Names {
		b, e := exec.Command(filepath.Join("work/bin", name), "-version").Output()
		check(e)
		fields := strings.Fields(string(b))
		if len(fields) < 3 {
			panic("unknown FFmpeg version")
		}
		v, _, _ := strings.Cut(fields[2], "-")
		if version != "" && version != v {
			panic("FFmpeg/FFprobe version mismatch")
		}
		version = v
	}
	check(os.WriteFile("work/bin/version.txt", []byte(version), 0644))
	cmd := exec.Command("go", "build", "-tags", "production,desktop", "-ldflags", "-s -w -H windowsgui", "-o", "work/DeckReel.exe", ".")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	check(cmd.Run())
}
