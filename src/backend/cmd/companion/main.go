package main

import (
	"embed"
	"fmt"
	"os"
	"slices"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:ui/dist
var assets embed.FS

func main() {
	cleanupPreviousBinary()
	if delegated, err := ensureInstalledCopy(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
	} else if delegated {
		return
	}

	startHidden := slices.Contains(os.Args[1:], "--minimized")
	app := NewApp()

	err := wails.Run(&options.App{
		Title:             "Ohara Companion",
		Width:             480,
		Height:            680,
		MinWidth:          420,
		MinHeight:         520,
		StartHidden:       startHidden,
		HideWindowOnClose: true,
		BackgroundColour:  &options.RGBA{R: 8, G: 8, B: 8, A: 255},
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup:     app.startup,
		OnShutdown:    app.shutdown,
		OnBeforeClose: app.beforeClose,
		Bind:          []any{app},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "com.ohara.companion.v1",
			OnSecondInstanceLaunch: func(_ options.SecondInstanceData) {
				app.showWindow()
			},
		},
		Windows: &windows.Options{
			Theme:                windows.Dark,
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
		},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
