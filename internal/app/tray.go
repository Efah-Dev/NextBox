package app

import (
	"fmt"
	"log"
	"nextbox/internal/i18n"
	goruntime "runtime"
	"strings"
	"sync"
	"time"

	"nextbox/internal/icon"
	"nextbox/internal/store"
	"nextbox/internal/sys"

	"fyne.io/systray"
)

// trayState is the Windows notification-area icon. Its menu is not here: the
// interface draws it (openTrayMenu).
type trayState struct {
	mu    sync.Mutex
	draw  sync.Mutex // one drawTray at a time
	ready bool
	timer *time.Timer
	sig   string            // what the icon shows, see drawTray
	icons map[string][]byte // keyed by proxy mode: "", "system", "tun"
}

func (a *App) startTray() {
	sizes := []int{16, 20, 24, 32, 48}
	a.tray.icons = map[string][]byte{
		"":       icon.ICO(sizes, nil),
		"system": icon.ICO(sizes, &icon.Green),
		"tun":    icon.ICO(sizes, &icon.Red),
	}
	// the tray library reports its failures through the standard logger
	log.SetFlags(0)
	log.SetOutput(logLine(func(s string) { a.log(strings.TrimSpace(s)) }))
	go func() {
		// Right after logon (a start by Windows or by the NextBox service)
		// Explorer runs before its taskbar answers. Adding the icon then can
		// time out: Windows still shows an empty icon, but the tray library
		// takes the time-out for a failure and never sets the picture or the
		// click handlers, which left a blank icon that did nothing. So the
		// icon is added once the taskbar answers.
		if !sys.TaskbarReady() {
			a.log(i18n.T("等待任务栏就绪后再显示托盘图标"))
			if !sys.WaitTaskbar(3 * time.Minute) {
				a.log(i18n.T("任务栏 3 分钟内没有就绪，仍然尝试显示托盘图标"))
			}
			time.Sleep(2 * time.Second) // the notification area comes a moment after the bar
		}
		// if the icon still could not be added, the window is the only way in
		time.AfterFunc(30*time.Second, func() {
			a.tray.mu.Lock()
			ready := a.tray.ready
			a.tray.mu.Unlock()
			if !ready {
				a.log(i18n.T("托盘图标创建失败，已显示主窗口"))
				a.ShowWindow()
			}
		})
		// The tray window and its message loop must live on one OS thread.
		goruntime.LockOSThread()
		systray.Run(a.onTrayReady, a.onTrayExit)
	}()
}

// logLine is an io.Writer that hands each write to fn.
type logLine func(string)

func (f logLine) Write(p []byte) (int, error) {
	f(string(p))
	return len(p), nil
}

func (a *App) stopTray() { systray.Quit() }

// onTrayExit runs when the tray goes away: on a normal quit (after shutdown
// already cleaned up) and when Windows logs off or shuts down. Restoring the
// system proxy here keeps browsers from pointing at a dead port after a
// reboot. It must not take opMu: shutdown holds it while calling stopTray.
func (a *App) onTrayExit() {
	a.applySystemProxy(store.Settings{}, false)
	if a.store != nil {
		a.store.Flush()
	}
	if w := a.fileLog.Load(); w != nil {
		w.Close()
	}
}

func (a *App) onTrayReady() {
	systray.SetOnTapped(a.ShowWindow)            // left click opens the window,
	systray.SetOnSecondaryTapped(a.openTrayMenu) // right click NextBox's menu
	a.tray.mu.Lock()
	a.tray.ready = true
	a.tray.mu.Unlock()
	a.drawTray()
}

// refreshTray schedules drawTray; bursts of state changes are coalesced.
func (a *App) refreshTray() {
	a.tray.mu.Lock()
	defer a.tray.mu.Unlock()
	if !a.tray.ready {
		return
	}
	if a.tray.timer != nil {
		a.tray.timer.Stop()
	}
	a.tray.timer = time.AfterFunc(250*time.Millisecond, a.drawTray)
}

// drawTray sets the icon (its colour says how traffic is taken) and the line
// shown when the pointer rests on it.
func (a *App) drawTray() {
	a.tray.draw.Lock()
	defer a.tray.draw.Unlock()
	st := a.GetState()
	selected, hasSelected := a.store.Profile(st.SelectedID)

	tip := i18n.T("NextBox · 未连接")
	if st.Running {
		mode := map[string]string{"system": i18n.T("系统代理"), "tun": i18n.T("TUN 模式"), "": i18n.T("仅端口")}[st.ProxyMode]
		tip = "NextBox · " + mode
		if hasSelected {
			tip += " · " + selected.Name
		}
	}

	// nothing that is shown changed (most state updates are about something else)
	sig := st.ProxyMode + "\x00" + tip
	a.tray.mu.Lock()
	if sig == a.tray.sig {
		a.tray.mu.Unlock()
		return
	}
	a.tray.sig = sig
	a.tray.mu.Unlock()

	systray.SetIcon(a.tray.icons[st.ProxyMode])
	systray.SetTooltip(tip)
}

// openTrayMenu is the right click on the icon. The menu is the interface's:
// it draws it from the state it has, at the place of the click (the pointer
// may have moved on by the time the interface hears of it).
// It runs on the tray's thread, which must not wait.
func (a *App) openTrayMenu() {
	x, y := sys.CursorPos()
	sys.AllowForeground()
	if cs, ok := a.shell.(*coreShell); ok && cs.srv.Clients() == 0 {
		// no interface is running: one is started for the menu alone
		// (its report that it is ready must not bring the window up)
		a.firstShow.Do(func() {})
		cs.startInterface(fmt.Sprintf("--tray-menu=%d,%d", x, y))
		return
	}
	a.emit("tray-menu", map[string]int{"x": x, "y": y})
}
