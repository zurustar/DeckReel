package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

const plist = `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>DeckReel</string>
<key>CFBundleIdentifier</key><string>local.deckreel.next</string>
<key>CFBundleName</key><string>DeckReel</string>
<key>CFBundleIconFile</key><string>DeckReel</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>NSHighResolutionCapable</key><true/>
<key>NSAppleEventsUsageDescription</key><string>スライドを画像に変換するため、PowerPoint で資料のコピーを開いて PDF に保存します。</string>
</dict></plist>`

const sysoPath = "cmd/deckreel/rsrc_windows_amd64.syso"

func build(platform, arch string, offline bool) error {
	flags := "-s -w"
	output := "dist/DeckReel.exe"
	switch platform + "/" + arch {
	case "windows/amd64":
		flags += " -H windowsgui"
	case "darwin/arm64":
		output = "dist/DeckReel.app/Contents/MacOS/DeckReel"
	default:
		return fmt.Errorf("unsupported target: %s/%s", platform, arch)
	}
	if err := os.MkdirAll(filepath.Dir(output), 0755); err != nil {
		return err
	}
	if platform == "windows" {
		// アイコンのリソースは main パッケージに一時的に置き、ビルド後に消す
		res, err := syso()
		if err != nil {
			return err
		}
		if err := os.WriteFile(sysoPath, res, 0644); err != nil {
			return err
		}
		defer os.Remove(sysoPath)
	}
	cmd := exec.Command("go", "build", "-tags", "production,desktop", "-ldflags", flags, "-o", output, "./cmd/deckreel")
	if offline {
		cmd.Env = append(os.Environ(), "GOPROXY=off")
	}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	if platform == "darwin" {
		if err := os.WriteFile("dist/DeckReel.app/Contents/Info.plist", []byte(plist), 0644); err != nil {
			return err
		}
		icon, err := icns()
		if err != nil {
			return err
		}
		if err := os.MkdirAll("dist/DeckReel.app/Contents/Resources", 0755); err != nil {
			return err
		}
		if err := os.WriteFile("dist/DeckReel.app/Contents/Resources/DeckReel.icns", icon, 0644); err != nil {
			return err
		}
		sign := exec.Command("/usr/bin/codesign", "--force", "--sign", "-", "dist/DeckReel.app")
		sign.Stderr = os.Stderr
		return sign.Run()
	}
	return nil
}

func main() {
	if len(os.Args) > 1 && (len(os.Args) != 2 || os.Args[1] != "-offline") {
		panic("expected -offline")
	}
	if err := build(runtime.GOOS, runtime.GOARCH, len(os.Args) > 1); err != nil {
		panic(err)
	}
}
