package app

// What the App needs from the interface in front of it, and nothing more:
// telling it what changed, asking it for a file, and moving its window. The
// App itself has no window and no dialogs.
//
// There are two shells. The Wails one (shell_wails.go) is the window NextBox
// 2.x has, in the same process. The core one (core.go) is for NextBox running
// as a process of its own: it passes everything on to the interface process
// connected over the pipe (internal/ipc).

// FileFilter is one line of a file dialog's type list.
type FileFilter struct {
	Name    string // "JSON (*.json)"
	Pattern string // "*.json", several separated by ";"
}

// Shell is the interface in front of the App.
type Shell interface {
	// Emit tells the interface that something changed; data is one value or
	// none.
	Emit(event string, data ...any)

	// OpenFile and SaveFile ask the user for a file; "" when cancelled.
	OpenFile(title string, filters []FileFilter) (string, error)
	SaveFile(title, name string, filters []FileFilter) (string, error)
	// Fatal shows a message when there may be no window to show it in.
	Fatal(message string)

	// Show shows the window (maximised when it was left so), Raise brings a
	// shown window to the front, Hide sends it to the tray.
	Show(maximised bool)
	Raise()
	Hide()
	// Quit ends the program.
	Quit()
	OpenURL(url string)
}

// emit is Shell.Emit for the callers that have no shell yet (a test, or a
// call before the start).
func (a *App) emit(event string, data ...any) {
	if a.shell != nil {
		a.shell.Emit(event, data...)
	}
}
