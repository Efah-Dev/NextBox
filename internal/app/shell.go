package app

// What the App needs from the interface in front of it, and nothing more:
// telling it what changed and showing its window. The App itself has no
// window and no dialogs: where a file is to be chosen, the interface asks the
// user and passes the path (ExportBackupTo, SetBackgroundFrom).
//
// There is one shell, coreShell (core.go): NextBox runs as a process of its
// own and passes everything on to the interface process connected over the
// pipe (internal/ipc). Tests run the App without one.

// Shell is the interface in front of the App.
type Shell interface {
	// Emit tells the interface that something changed; data is one value or
	// none.
	Emit(event string, data ...any)

	// Fatal shows a message when there may be no window to show it in.
	Fatal(message string)

	// Show shows the window (maximised when it was left so), Raise brings a
	// shown window to the front.
	Show(maximised bool)
	Raise()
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
