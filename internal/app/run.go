//go:build !nextbox_core

package app

// Starting the window. The Wails options live here because they hand the
// App's unexported lifecycle methods to Wails: exported ones would be bound
// to the UI as well.

import (
	"io/fs"

	"nextbox/internal/i18n"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

// Run shows the window (or only the tray with startMinimised, when started
// by Windows) and returns when NextBox quits. assets is the built UI.
func Run(assets fs.FS, startMinimised, reconnect bool) error {
	app := NewApp()
	app.autoStarted = startMinimised
	app.reconnect = reconnect
	app.ui, _ = fs.Sub(assets, "frontend/dist")
	app.shell = wailsShell{app}
	// Where Windows draws Mica, the window is translucent and the page paints
	// its own background: opaque, or see-through with Settings.Mica (the
	// switch needs no restart).
	background := &options.RGBA{R: 250, G: 241, B: 246, A: 255}
	winOptions := &windows.Options{Theme: windows.SystemDefault}
	if micaSupported() {
		background = &options.RGBA{}
		winOptions.WebviewIsTransparent = true
		winOptions.WindowIsTranslucent = true
		winOptions.BackdropType = windows.Mica
	}
	return wails.Run(&options.App{
		Title:     "NextBox",
		Width:     1080,
		Height:    680,
		MinWidth:  920,
		MinHeight: 620,
		Frameless: true,
		// hidden until the page has drawn its first screen (UIReady); a start
		// by Windows stays in the tray
		StartHidden:      true,
		BackgroundColour: background,
		AssetServer: &assetserver.Options{
			Assets: assets,
			// the background picture (wallpaper.go)
			Handler: app.assetHandler(),
		},
		OnStartup:     app.startup,
		OnBeforeClose: app.beforeClose,
		OnShutdown:    app.shutdown,
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "nextbox-7d0f3c4e-single-instance",
			OnSecondInstanceLaunch: app.onSecondInstance,
		},
		Bind: []interface{}{app},
		// files dragged into the window are imported (frontend DropZone.vue)
		DragAndDrop: &options.DragAndDrop{EnableFileDrop: true},
		Windows:     winOptions,
	})
}

// onSecondInstance shows the window when NextBox is opened again, except for
// the start by Windows arriving after the user opened it by hand.
func (a *App) onSecondInstance(data options.SecondInstanceData) {
	for _, arg := range data.Args {
		if arg == "--minimized" {
			if a.autoStartAt == 0 {
				a.recordAutoStart("started", i18n.T("NextBox 已经在运行"))
			}
			return
		}
	}
	a.ShowWindow()
}
