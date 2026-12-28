//go:build windows

package main

import (
	"embed"
	"image"
	"image/png"
	"lune/internal/config"
	"os"
	"strconv"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

// Rebrand: change these (plus frontend/icon.png and build/icon.ico).
const (
	AppName = "Lune"
	Version = "0.11.4"
)

//go:embed all:frontend
var assets embed.FS

func main() {
	app := NewApp()
	w, h := config.WinSize(app.cfg) // fixed-size floating window, like Natro (no maximize, no drag-resize)
	err := wails.Run(&options.App{
		Title:            AppName,
		Width:            w,
		Height:           h,
		DisableResize:    true,
		AlwaysOnTop:      app.cfg.Settings.OnTop,
		Frameless:        true,
		BackgroundColour: &options.RGBA{R: 9, G: 9, B: 11, A: 255},
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		OnBeforeClose:    app.beforeClose,
		Bind:             []interface{}{app},
		Windows:          &windows.Options{Theme: windows.Dark},
	})
	if err != nil {
		println("Error:", err.Error())
	}
}

func itoa(n int) string { return strconv.Itoa(n) }

func savePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}
