//go:build !nextbox_core

package app

// The window opens where and as large as it was left (v2.7): its normal
// size and place and whether it was maximised are kept in config/window.json.
// A place on a screen that is gone (a second screen unplugged) becomes the
// centre of the main screen, and a size larger than the screen shrinks to it.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procFindWindowW        = user32.NewProc("FindWindowW")
	procGetWindowPlacement = user32.NewProc("GetWindowPlacement")
	procMonitorFromRect    = user32.NewProc("MonitorFromRect")
	procGetMonitorInfoW    = user32.NewProc("GetMonitorInfoW")
	procIsZoomed           = user32.NewProc("IsZoomed")
	procIsIconic           = user32.NewProc("IsIconic")
	windowPlaceMu          sync.Mutex
	mainHwnd               uintptr
)

type windowPlacement struct {
	Length, Flags, ShowCmd uint32
	MinPos, MaxPos         struct{ X, Y int32 }
	Normal                 rect
	Device                 rect
}

type monitorInfo struct {
	Size          uint32
	Monitor, Work rect
	Flags         uint32
}

// WindowState is the window as it was left, in screen pixels.
type WindowState struct {
	X, Y, W, H int32
	Maximised  bool
}

func (a *App) windowStatePath() string { return filepath.Join(a.dataDir(), "window.json") }

// hwnd finds the main window (Wails names its class "wailsWindow").
func hwnd() uintptr {
	windowPlaceMu.Lock()
	defer windowPlaceMu.Unlock()
	if mainHwnd == 0 {
		class, _ := windows.UTF16PtrFromString("wailsWindow")
		title, _ := windows.UTF16PtrFromString("NextBox")
		mainHwnd, _, _ = procFindWindowW.Call(uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)))
	}
	return mainHwnd
}

// saveWindow remembers the window's place; a minimised window keeps the
// normal place Windows tracks for it.
func (a *App) saveWindow() {
	if a.headless {
		return // the interface process keeps its own window's place
	}
	h := hwnd()
	if h == 0 {
		return
	}
	wp := windowPlacement{Length: uint32(unsafe.Sizeof(windowPlacement{}))}
	if ok, _, _ := procGetWindowPlacement.Call(h, uintptr(unsafe.Pointer(&wp))); ok == 0 {
		return
	}
	r := wp.Normal
	if r.Right-r.Left < 200 || r.Bottom-r.Top < 150 {
		return
	}
	zoomed, _, _ := procIsZoomed.Call(h)
	iconic, _, _ := procIsIconic.Call(h)
	st := WindowState{X: r.Left, Y: r.Top, W: r.Right - r.Left, H: r.Bottom - r.Top, Maximised: zoomed != 0}
	if iconic != 0 {
		st.Maximised = wp.Flags&0x2 != 0 // WPF_RESTORETOMAXIMIZED
	}
	b, _ := json.Marshal(st)
	os.WriteFile(a.windowStatePath(), b, 0o600)
}

// restoreWindow puts the window back where it was, before it first shows.
func (a *App) restoreWindow() {
	b, err := os.ReadFile(a.windowStatePath())
	if err != nil {
		return
	}
	var st WindowState
	if json.Unmarshal(b, &st) != nil || st.W <= 0 || st.H <= 0 {
		return
	}
	var h uintptr
	for i := 0; i < 20 && h == 0; i++ {
		if h = hwnd(); h == 0 {
			time.Sleep(50 * time.Millisecond)
		}
	}
	if h == 0 {
		return
	}
	r := rect{st.X, st.Y, st.X + st.W, st.Y + st.H}
	const defaultToNull, defaultToPrimary = 0, 1
	mon, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), defaultToNull)
	centre := mon == 0
	if centre {
		mon, _, _ = procMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), defaultToPrimary)
	}
	mi := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if ok, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		return
	}
	work := mi.Work
	ww, wh := work.Right-work.Left, work.Bottom-work.Top
	w, hgt := min(st.W, ww), min(st.H, wh)
	x, y := st.X, st.Y
	if centre {
		x, y = work.Left+(ww-w)/2, work.Top+(wh-hgt)/2
	}
	// keep it on that screen
	x = max(work.Left, min(x, work.Right-w))
	y = max(work.Top, min(y, work.Bottom-hgt))
	const noZOrder, noActivate = 0x0004, 0x0010
	procSetWindowPos.Call(h, 0, uintptr(x), uintptr(y), uintptr(w), uintptr(hgt), noZOrder|noActivate)
	if st.Maximised {
		a.maximiseOnShow = true
	}
}

// showRestored shows the window the first time, maximised when it was.
func (a *App) showRestored() {
	maximised := a.maximiseOnShow
	a.maximiseOnShow = false
	a.shell.Show(maximised)
}
