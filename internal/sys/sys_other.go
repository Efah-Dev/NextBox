//go:build !windows

package sys

import (
	"errors"
	"nextbox/internal/i18n"
	"os"
	"os/exec"
	"syscall"
	"time"
)

func errUnsupported() error { return errors.New(i18n.T("当前系统暂不支持此功能")) }

func SetSystemProxy(addr, keep string) error   { return errUnsupported() }
func ClearSystemProxy(addr, keep string) error { return nil }
func FlushDNSCache()                           {}
func CursorPos() (x, y int)                    { return 0, 0 }
func SeeRealPixels()                           {}
func AllowForeground()                         {}
func MessageBox(title, text string)            {}
func SeesRealPixels() bool                     { return true }
func IsElevated() bool                         { return os.Geteuid() == 0 }
func RestartAsAdmin() error                    { return errUnsupported() }

// Autostart and session handling are Windows only.
const (
	AutoStartRun  = "run"
	AutoStartTask = "task"
)

type AutoStartInfo struct {
	Method   string `json:"method"`
	Path     string `json:"path"`
	Disabled bool   `json:"disabled"`
	TaskUser string `json:"taskUser,omitempty"`
}

func SetAutoStart(method string) error {
	if method != "" {
		return errUnsupported()
	}
	return nil
}
func GetAutoStart() AutoStartInfo       { return AutoStartInfo{} }
func SameUser(account string) bool      { return true }
func BootTime() time.Time               { return time.Time{} }
func UnsteadyPath(path string) string   { return "" }
func SameExe(path string) bool          { return false }
func RepairAutoStart() error            { return errUnsupported() }
func SetProxyCleanup(addr string) error { return nil }
func OnSessionEnd(fn func())            {}

func WaitPid(pid int) {
	for i := 0; i < 100; i++ {
		p, err := os.FindProcess(pid)
		if err != nil || p.Signal(syscall.Signal(0)) != nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Interrupt asks a child process to shut down by itself.
func Interrupt(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Signal(os.Interrupt)
}

func PrepareCmd(cmd *exec.Cmd) {}
func AttachCmd(cmd *exec.Cmd)  {}
func CoreBinaryName() string   { return "nextbox-core" }

func Protect(data []byte) ([]byte, error)   { return nil, errUnsupported() }
func Unprotect(data []byte) ([]byte, error) { return nil, errUnsupported() }

// RunningProgram is a program that is running now (Windows only).
type RunningProgram struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

func RunningPrograms() ([]RunningProgram, error) { return nil, errUnsupported() }

var ErrCancelled = errors.New("cancelled")

func RunElevated(args string) (uint32, error) { return 0, errUnsupported() }

func DeleteAutoStartTask() {}

func TaskbarReady() bool             { return true }
func WaitTaskbar(time.Duration) bool { return true }

// Hotkeys does nothing outside Windows.
type Hotkeys struct{}

var ErrHotkeyTaken = errors.New("hotkey taken")

func StartHotkeys(on func(id int)) *Hotkeys             { return &Hotkeys{} }
func (h *Hotkeys) Set(list map[int]Combo) map[int]error { return nil }
func (h *Hotkeys) Test(c Combo) error                   { return nil }

// HeldProcess is a process this program started (see the Windows version).
type HeldProcess struct{ pid int }

func HoldProcess(pid int) *HeldProcess { return &HeldProcess{pid: pid} }
func (p *HeldProcess) Alive() bool     { return p.pid != 0 && processThere(p.pid) }
func (p *HeldProcess) End(dir string) bool {
	if !p.Alive() {
		return false
	}
	proc, err := os.FindProcess(p.pid)
	return err == nil && proc.Kill() == nil
}

// processThere reports whether a process is there.
func processThere(pid int) bool {
	proc, err := os.FindProcess(pid)
	return err == nil && proc.Signal(syscall.Signal(0)) == nil
}
