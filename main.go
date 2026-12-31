//go:build windows

package main

import (
	"embed"
	"fmt"
	"image"
	"image/png"
	"lune/internal/config"
	"os"
	"runtime/debug"
	"strconv"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/logger"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

const (
	AppName = "Lune"
	Version = "0.19.2"
)

//go:embed all:frontend
var assets embed.FS

func main() {
	startCrashLog()
	defer func() {
		if r := recover(); r != nil {
			logFile("error", fmt.Sprintf("Crashed: %v\n%s", r, debug.Stack()))
			panic(r)
		}
	}()
	app := NewApp()
	w, h := config.WinSize(app.cfg)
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
		Logger:           wailsLog{},
		LogLevel:         logger.WARNING,
		OnBeforeClose:    app.beforeClose,
		Bind:             []interface{}{app},
		Windows:          &windows.Options{Theme: windows.Dark},
	})
	if err != nil {
		logFile("error", "Window error: "+err.Error())
		println("Error:", err.Error())
	}
	logFile("info", "Lune closed")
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
