package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// PowerShell's built-in COM adapter keeps Office references in a short-lived STA.
// Open an untitled, read-only copy. Never close the user's original deck or quit Office.
const exportScript = `
$ErrorActionPreference='Stop'
[Console]::OutputEncoding=[Text.Encoding]::UTF8
$app=New-Object -ComObject PowerPoint.Application
$deck=$app.Presentations.Open($env:DECK_INPUT,-1,-1,0)
try {
 $ratio=$deck.PageSetup.SlideWidth/$deck.PageSetup.SlideHeight
 $width=[double]$env:DECK_WIDTH
 $height=[double]$env:DECK_HEIGHT
 $w=[int][Math]::Min($width,$height*$ratio)
 $h=[int][Math]::Min($height,$width/$ratio)
 foreach($s in $deck.Slides){
  if(Test-Path -LiteralPath 'cancel'){break}
  if(!$s.SlideShowTransition.Hidden){
   $s.Export((Join-Path $pwd.Path "$($s.SlideIndex).png"),'PNG',$w,$h)
  }
 }
} finally { $deck.Close() }
`

// MoveFile fails if another writer created the output after our initial check.
func publishNew(from, to string) error {
	src, e := syscall.UTF16PtrFromString(from)
	if e != nil {
		return e
	}
	dst, e := syscall.UTF16PtrFromString(to)
	if e != nil {
		return e
	}
	return syscall.MoveFile(src, dst)
}

func command(ctx context.Context, dir, program string, args ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, program, args...)
	c.Dir = dir
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return c
}
func render(ctx context.Context, dir, input string, width, height int) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	c := command(ctx, dir, filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-STA", "-Command", exportScript)
	c.Env = append(os.Environ(), "DECK_INPUT="+input, fmt.Sprintf("DECK_WIDTH=%d", width), fmt.Sprintf("DECK_HEIGHT=%d", height))
	c.Cancel = func() error { return os.WriteFile(filepath.Join(dir, "cancel"), nil, 0600) }
	c.WaitDelay = 10 * time.Second
	b, e := c.CombinedOutput()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if e != nil {
		return fmt.Errorf("PowerPoint の画像出力に失敗しました (%v) %s", e, b)
	}
	return nil
}
