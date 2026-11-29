package app

// The main window: it appears once its page has drawn its first screen, never
// as an empty page with a spinner, and on Windows 11 it can let the desktop
// show through (Mica, Settings.Mica).

import (
	"time"

	"golang.org/x/sys/windows"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// UIReady is called by the page once its first screen is drawn: the window
// shows then (it starts hidden). A start by Windows stays in the tray.
func (a *App) UIReady() {
	if a.autoStarted {
		return
	}
	a.firstShow.Do(func() { wruntime.WindowShow(a.ctx) })
}

// showAnyway shows the window should the page never report that it is ready
// (a broken page still gets a window, with its error).
func (a *App) showAnyway() {
	time.Sleep(4 * time.Second)
	a.UIReady()
}

// micaSupported tells whether Windows draws the Mica backdrop behind a
// window: Windows 11 22H2 (build 22621) and later. Older systems keep an
// opaque window; the setting is not offered there.
func micaSupported() bool {
	return windows.RtlGetVersion().BuildNumber >= 22621
}
