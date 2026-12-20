package app

// NextBox as a process of its own (the "core process"): everything the App
// does, without a window. The interface is another process, connected over
// a pipe (internal/ipc); it may come and go while the core, the tray icon and
// the connection stay.

import (
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"nextbox/internal/i18n"
	"nextbox/internal/ipc"
	"nextbox/internal/sys"
)

// CoreOptions are how the core process was started.
type CoreOptions struct {
	Pipe      string // the pipe to listen on (ipc.PipeName)
	Minimised bool   // started by Windows: no window is asked for
	Reconnect bool   // restarted while connected: connect again
	NoWindow  bool   // started by the interface, which is there already
}

// RunCore runs the App as the core process and returns when it quits.
func RunCore(o CoreOptions) error {
	a := NewApp()
	a.headless = true
	a.autoStarted = o.Minimised
	a.reconnect = o.Reconnect
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	// the pipe first: it is also what makes this the only core of the user
	srv, err := ipc.Listen(o.Pipe, a, Version)
	if err != nil {
		return err
	}
	defer srv.Close()
	a.shell = &coreShell{a: a, srv: srv, quit: cancel}
	a.leaveOldLayout()
	a.startup(ctx)
	go srv.Serve()
	// started by Windows: the window opens only when the user asked for that (设置 → 启动)
	if (!o.Minimised || a.store.Settings().AutoStartShow) && !o.NoWindow {
		a.shell.Show(false)
	}
	<-ctx.Done()
	a.shutdown(ctx)
	return nil
}

// leaveOldLayout: the first Beta builds had the core in nextbox-core.exe and a
// small NextBox.exe that only started the interface. After an update from one
// of those the old core is still in the folder, and Windows may still start it
// at sign-in: it is removed, and the start entry is written again for this
// program.
func (a *App) leaveOldLayout() {
	// the proxy core under its former name, once the new one is there
	if _, err := os.Stat(a.corePath()); err == nil {
		os.Remove(filepath.Join(a.baseDir, "core", "sing-box.exe"))
	}
	old := filepath.Join(a.baseDir, "nextbox-core.exe")
	if exe, err := os.Executable(); err != nil || strings.EqualFold(filepath.Base(exe), "nextbox-core.exe") {
		return
	}
	if _, err := os.Stat(old); err != nil {
		return
	}
	os.Remove(old)
	if s := a.store.Settings(); s.AutoStart {
		a.applyAutoStart(s)
	}
}

// ErrNeedsInterface: the core has no dialogs; the interface asks for the
// file and passes its path.
var ErrNeedsInterface = errors.New("this is chosen in the NextBox window")

// coreShell passes what the App wants from its interface on to the interface
// process, and starts that process when the window is wanted and none is
// connected.
type coreShell struct {
	a    *App
	srv  *ipc.Server
	quit context.CancelFunc
}

func (s *coreShell) Emit(event string, data ...any) { s.srv.Emit(event, data...) }

func (s *coreShell) OpenFile(string, []FileFilter) (string, error) { return "", ErrNeedsInterface }
func (s *coreShell) SaveFile(string, string, []FileFilter) (string, error) {
	return "", ErrNeedsInterface
}

// Fatal has no window to show the message in: it goes to the log, which the
// interface shows once it connects.
func (s *coreShell) Fatal(message string) { s.a.log(message) }

func (s *coreShell) Show(maximised bool) {
	sys.AllowForeground()
	if s.srv.Clients() == 0 {
		s.startInterface()
		return
	}
	s.srv.Emit("window", map[string]any{"show": true, "maximised": maximised})
}

func (s *coreShell) Raise() {
	sys.AllowForeground()
	if s.srv.Clients() > 0 {
		s.srv.Emit("window", map[string]any{"show": true, "raise": true})
	}
}

func (s *coreShell) Hide() { s.srv.Emit("window", map[string]any{"show": false}) }

func (s *coreShell) Quit() {
	s.srv.Emit("quit") // the interface goes with the core
	s.quit()
}

// OpenURL opens a web address in the user's browser. Only web addresses:
// anything else would be run as a program or a document.
func (s *coreShell) OpenURL(raw string) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		s.a.log(i18n.T("无法打开链接: ") + raw)
		return
	}
	if err := sys.OpenURL(u.String()); err != nil {
		s.a.log(i18n.T("无法打开链接: ") + err.Error())
	}
}

// startInterface starts the interface process; it connects to the pipe by
// itself.
func (s *coreShell) startInterface(args ...string) {
	if err := StartInterface(s.a.baseDir, args...); err != nil {
		s.a.log(err.Error())
	}
}

// InterfacePath is where the interface is: NextBoxUi.exe in the "runtime"
// folder beside NextBox.exe, with Qt's libraries, plugins and QML modules.
// (Windows looks for a program's libraries next to the program itself, so
// they stay out of NextBox's own folder.)
func InterfacePath(baseDir string) string {
	return filepath.Join(baseDir, "runtime", "NextBoxUi.exe")
}

// StartInterface starts the interface and does not wait for it. A second
// interface of the same user shows the first one's window and leaves, so
// this is also how a running NextBox is brought to the front.
func StartInterface(baseDir string, args ...string) error {
	exe := InterfacePath(baseDir)
	if _, err := os.Stat(exe); err != nil {
		return errors.New(i18n.T("找不到界面程序: ") + exe)
	}
	cmd := exec.Command(exe, args...)
	cmd.Dir = baseDir
	if err := cmd.Start(); err != nil {
		return errors.New(i18n.T("无法启动界面程序: ") + err.Error())
	}
	go cmd.Wait()
	return nil
}

// BaseDir is the folder NextBox is installed in (where NextBox.exe is).
func BaseDir() string { return NewApp().baseDir }
