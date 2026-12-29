package main

import (
	"context"

	"deckreel/internal/voicevox"
	"embed"
	"errors"
	"fmt"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

//go:embed frontend
var web embed.FS

type App struct {
	ctx    context.Context
	mu     sync.Mutex
	cancel context.CancelFunc
}

func (a *App) Speakers() ([]voicevox.Speaker, error) { return voicevox.Local().Speakers(a.ctx) }
func (a *App) Choose(ext string) (string, error) {
	filter := []runtime.FileFilter{{DisplayName: strings.ToUpper(ext), Pattern: "*." + ext}}
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Filters: filter})
}
func outputOptions(output string) runtime.SaveDialogOptions {
	options := runtime.SaveDialogOptions{
		Filters:         []runtime.FileFilter{{DisplayName: "MP4", Pattern: "*.mp4"}},
		DefaultFilename: "DeckReel.mp4",
	}
	if filepath.IsAbs(output) && strings.EqualFold(filepath.Ext(output), ".mp4") {
		options.DefaultFilename = filepath.Base(output)
		dir := filepath.Dir(output)
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			options.DefaultDirectory = dir
		}
	}
	return options
}
func (a *App) ChooseOutput(output string) (string, error) {
	return runtime.SaveFileDialog(a.ctx, outputOptions(output))
}

func (a *App) Cancel() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel != nil {
		a.cancel()
	}
}
func (a *App) Create(job Job) (string, error) {
	a.mu.Lock()
	if a.cancel != nil {
		a.mu.Unlock()
		return "", errors.New("処理中です")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.cancel = cancel
	a.mu.Unlock()
	defer func() { cancel(); a.mu.Lock(); a.cancel = nil; a.mu.Unlock() }()
	job.checkCredit = true
	err := convert(ctx, job, func(msg string) { runtime.EventsEmit(a.ctx, "progress", msg) })
	if err != nil && ctx.Err() != nil {
		return "", errors.New("中止しました")
	}
	if warning, ok := err.(creditWarning); ok {
		return string(warning), nil
	}
	return "", err
}
func main() {
	app := &App{}
	assets, _ := fs.Sub(web, "frontend")
	err := wails.Run(&options.App{Title: "DeckReel", Width: 720, Height: 740, MinWidth: 540, MinHeight: 620,
		AssetServer: &assetserver.Options{Assets: assets},
		DragAndDrop: &options.DragAndDrop{EnableFileDrop: true, DisableWebViewDrop: true},
		OnStartup:   func(ctx context.Context) { app.ctx = ctx },
		OnBeforeClose: func(ctx context.Context) bool {
			app.mu.Lock()
			defer app.mu.Unlock()
			if app.cancel != nil {
				app.cancel()
				return true
			}
			return false
		},
		Bind: []interface{}{app}})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}
