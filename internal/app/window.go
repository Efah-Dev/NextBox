package app

// The main window, which is the interface's (another process, see core.go):
// it is asked to show once the interface has drawn its first screen, and on
// Windows 11 it can let the desktop show through (Mica, Settings.Mica). The
// interface keeps the window's place and size itself.

import (
	"time"

	"golang.org/x/sys/windows"
)

// UIReady is called by the page once its first screen is drawn: the window
// shows then (it starts hidden). A start by Windows stays in the tray. An
// interface that was not there when a connect NextBox made by itself failed
// is told now (autoconnect.go).
func (a *App) UIReady() {
	// a page that is drawn is what an update waits for to count as started
	a.updateStarted()
	a.pageReady()
}

// pageReady is UIReady without its word on an update: also for the window
// that is shown although no page ever reported (showAnyway), which proves
// nothing about the new version.
func (a *App) pageReady() {
	a.uiUp.Store(true)
	a.tellAutoFail()
	if a.autoStarted {
		return
	}
	a.firstShow.Do(a.showRestored)
}

// showRestored asks the interface to show its window.
func (a *App) showRestored() { a.shell.Show(false) }

// showAnyway shows the window should the page never report that it is ready
// (a broken page still gets a window, with its error).
func (a *App) showAnyway() {
	time.Sleep(4 * time.Second)
	a.pageReady()
}

// micaSupported tells whether Windows draws the Mica backdrop behind a
// window: Windows 11 22H2 (build 22621) and later. Older systems keep an
// opaque window; the setting is not offered there.
func micaSupported() bool {
	return windows.RtlGetVersion().BuildNumber >= 22621
}
