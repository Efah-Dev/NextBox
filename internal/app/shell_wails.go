//go:build !nextbox_core

package app

import (
	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// wailsShell is the window of NextBox 2.x: the page in the same process.
type wailsShell struct{ a *App }

func (w wailsShell) Emit(event string, data ...any) {
	wruntime.EventsEmit(w.a.ctx, event, data...)
}

func wailsFilters(filters []FileFilter) []wruntime.FileFilter {
	out := make([]wruntime.FileFilter, 0, len(filters))
	for _, f := range filters {
		out = append(out, wruntime.FileFilter{DisplayName: f.Name, Pattern: f.Pattern})
	}
	return out
}

func (w wailsShell) OpenFile(title string, filters []FileFilter) (string, error) {
	return wruntime.OpenFileDialog(w.a.ctx, wruntime.OpenDialogOptions{Title: title, Filters: wailsFilters(filters)})
}

func (w wailsShell) SaveFile(title, name string, filters []FileFilter) (string, error) {
	return wruntime.SaveFileDialog(w.a.ctx, wruntime.SaveDialogOptions{Title: title, DefaultFilename: name, Filters: wailsFilters(filters)})
}

func (w wailsShell) Fatal(message string) {
	wruntime.MessageDialog(w.a.ctx, wruntime.MessageDialogOptions{Type: wruntime.ErrorDialog, Title: "NextBox", Message: message})
}

func (w wailsShell) Show(maximised bool) {
	wruntime.WindowShow(w.a.ctx)
	if maximised {
		wruntime.WindowMaximise(w.a.ctx)
	}
}

func (w wailsShell) Raise() {
	wruntime.WindowUnminimise(w.a.ctx)
	wruntime.WindowSetAlwaysOnTop(w.a.ctx, true)
	wruntime.WindowSetAlwaysOnTop(w.a.ctx, false)
}

func (w wailsShell) Hide()              { wruntime.WindowHide(w.a.ctx) }
func (w wailsShell) Quit()              { wruntime.Quit(w.a.ctx) }
func (w wailsShell) OpenURL(url string) { wruntime.BrowserOpenURL(w.a.ctx, url) }
