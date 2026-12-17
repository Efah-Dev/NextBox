//go:build nextbox_core

package app

// The core process has no window: the interface process keeps its own
// window's place and size.

func (a *App) saveWindow()    {}
func (a *App) restoreWindow() {}

// showRestored asks the interface to show its window.
func (a *App) showRestored() { a.shell.Show(false) }
