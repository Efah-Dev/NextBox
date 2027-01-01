//go:build windows

package sys

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const internetSettings = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

// SetSystemProxy points the WinINet (IE / Edge / Chrome) proxy at addr
// ("host:port"). keep is the file the proxy the user had before is written
// to (see proxykeep.go); "" keeps nothing.
func SetSystemProxy(addr, keep string) error { return setProxy(winINet{}, addr, keep) }

// ClearSystemProxy takes the system proxy away again, but only if it still
// points to addr, so a proxy configured by another program is left alone.
// What keep holds is put back (the user's own proxy and exceptions); without
// it the proxy is switched off and its address removed.
func ClearSystemProxy(addr, keep string) error { return clearProxy(winINet{}, addr, keep) }

// winINet is the proxy settings of Windows (proxyConns).
type winINet struct{}

func (winINet) entries() []string {
	var out []string
	for _, conn := range rasConnections() {
		out = append(out, windows.UTF16PtrToString(conn))
	}
	return out
}

// connName is a connection as WinINet names it: nil for the LAN connection.
// (An entry's name that cannot be passed on must not end up as nil: that
// would write the LAN connection.)
func connName(name string) (*uint16, bool) {
	if name == "" {
		return nil, true
	}
	p, err := windows.UTF16PtrFromString(name)
	return p, err == nil
}

func (winINet) get(name string) ConnProxy {
	conn, ok := connName(name)
	if !ok {
		return ConnProxy{Name: name, Flags: proxyTypeDirect}
	}
	return ConnProxy{Name: name, Flags: connFlags(conn), Server: connString(conn, perConnProxyServer), Bypass: connString(conn, perConnProxyBypass)}
}

func (winINet) set(p ConnProxy) error {
	conn, ok := connName(p.Name)
	if !ok {
		return errors.New("connection name: " + p.Name)
	}
	err := procSetOption.Find()
	if err == nil {
		err = setConnOptions(conn, p.Flags, p.Server, p.Bypass)
	}
	if err == nil || p.Name != "" {
		return err
	}
	// WinINet refused: write the legacy values ourselves.
	k, _, err := registry.CreateKey(registry.CURRENT_USER, internetSettings, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	for name, value := range map[string]string{"ProxyServer": p.Server, "ProxyOverride": p.Bypass} {
		if value != "" {
			err = k.SetStringValue(name, value)
		} else if err = k.DeleteValue(name); err == registry.ErrNotExist {
			err = nil
		}
		if err != nil {
			return err
		}
	}
	enable := uint32(0)
	if p.Flags&proxyTypeProxy != 0 {
		enable = 1
	}
	return k.SetDWordValue("ProxyEnable", enable)
}

func (winINet) notify() { notifyProxyChanged() }

const (
	optionRefresh         = 37
	optionSettingsChanged = 39
	optionPerConnection   = 75

	perConnFlags       = 1
	perConnProxyServer = 2
	perConnProxyBypass = 3
	perConnFlagsUI     = 10
)

var (
	wininet         = windows.NewLazySystemDLL("wininet.dll")
	procSetOption   = wininet.NewProc("InternetSetOptionW")
	procQueryOption = wininet.NewProc("InternetQueryOptionW")

	dnsapi                    = windows.NewLazySystemDLL("dnsapi.dll")
	procDnsFlushResolverCache = dnsapi.NewProc("DnsFlushResolverCache")

	rasapi32           = windows.NewLazySystemDLL("rasapi32.dll")
	procRasEnumEntries = rasapi32.NewProc("RasEnumEntriesW")

	kernel32          = windows.NewLazySystemDLL("kernel32.dll")
	procGlobalFree    = kernel32.NewProc("GlobalFree")
	procAttachConsole = kernel32.NewProc("AttachConsole")
	procFreeConsole   = kernel32.NewProc("FreeConsole")
)

// perConnOption is INTERNET_PER_CONN_OPTIONW; value is its DWORD / LPWSTR /
// FILETIME union (uint64 gives the right size and alignment on 32 and 64 bit).
type perConnOption struct {
	option uint32
	value  uint64
}

// perConnOptionList is INTERNET_PER_CONN_OPTION_LISTW. A nil connection means
// the default (LAN) connection, anything else names a dial-up / VPN entry.
type perConnOptionList struct {
	size       uint32
	connection *uint16
	count      uint32
	optErr     uint32
	options    *perConnOption
}

// setConnProxy changes the proxy of one connection through WinINet, which
// keeps the binary settings blob and (for the LAN connection) the legacy
// registry values in step. Other settings (auto detect, PAC) are left alone.
func setConnProxy(conn *uint16, enable bool, server, bypass string) error {
	if err := procSetOption.Find(); err != nil {
		return err
	}
	flags := connFlags(conn) | proxyTypeDirect
	if enable {
		flags |= proxyTypeProxy
	} else {
		flags &^= proxyTypeProxy
	}
	return setConnOptions(conn, flags, server, bypass)
}

// resyncDefault writes the LAN connection's settings back unchanged. WinINet
// mirrors whichever connection was written last into the legacy registry
// values (ProxyEnable / ProxyServer), so after changing a dial-up / VPN entry
// this makes them describe the LAN connection again.
func resyncDefault() error {
	return setConnOptions(nil, connFlags(nil)|proxyTypeDirect,
		connString(nil, perConnProxyServer), connString(nil, perConnProxyBypass))
}

func setConnOptions(conn *uint16, flags uint32, server, bypass string) error {
	var srv, byp *uint16
	var err error
	if server != "" {
		if srv, err = windows.UTF16PtrFromString(server); err != nil {
			return err
		}
	}
	if bypass != "" {
		if byp, err = windows.UTF16PtrFromString(bypass); err != nil {
			return err
		}
	}
	opts := [3]perConnOption{
		{perConnFlags, uint64(flags)},
		{perConnProxyServer, uint64(uintptr(unsafe.Pointer(srv)))},
		{perConnProxyBypass, uint64(uintptr(unsafe.Pointer(byp)))},
	}
	list := perConnOptionList{connection: conn, count: uint32(len(opts)), options: &opts[0]}
	list.size = uint32(unsafe.Sizeof(list))
	r, _, callErr := procSetOption.Call(0, optionPerConnection, uintptr(unsafe.Pointer(&list)), uintptr(list.size))
	runtime.KeepAlive(srv)
	runtime.KeepAlive(byp)
	if r == 0 {
		return callErr
	}
	return nil
}

// connFlags returns the PROXY_TYPE_* flags of a connection.
func connFlags(conn *uint16) uint32 {
	if procQueryOption.Find() != nil {
		return proxyTypeDirect
	}
	opt := perConnOption{option: perConnFlagsUI}
	if !queryConnOption(conn, &opt) {
		return proxyTypeDirect
	}
	return uint32(opt.value)
}

// connServer returns the proxy address stored for a connection, even when the
// proxy is switched off.
func connServer(conn *uint16) string { return connString(conn, perConnProxyServer) }

func connString(conn *uint16, option uint32) string {
	if procQueryOption.Find() != nil {
		return ""
	}
	opt := perConnOption{option: option}
	if !queryConnOption(conn, &opt) {
		return ""
	}
	// WinINet hands the string over in a buffer the caller has to free.
	p := *(**uint16)(unsafe.Pointer(&opt.value))
	if p == nil {
		return ""
	}
	defer procGlobalFree.Call(uintptr(unsafe.Pointer(p)))
	return windows.UTF16PtrToString(p)
}

func queryConnOption(conn *uint16, opt *perConnOption) bool {
	list := perConnOptionList{connection: conn, count: 1, options: opt}
	list.size = uint32(unsafe.Sizeof(list))
	size := list.size
	r, _, _ := procQueryOption.Call(0, optionPerConnection, uintptr(unsafe.Pointer(&list)), uintptr(unsafe.Pointer(&size)))
	return r != 0
}

// rasEntryName is RASENTRYNAMEW.
type rasEntryName struct {
	size      uint32
	name      [257]uint16 // RAS_MaxEntryName + 1
	flags     uint32
	phonebook [261]uint16 // MAX_PATH + 1
}

// rasConnections lists the dial-up / VPN phone-book entries by name.
func rasConnections() []*uint16 {
	if procRasEnumEntries.Find() != nil {
		return nil
	}
	const errBufferTooSmall = 603
	entries := make([]rasEntryName, 1)
	for attempt := 0; attempt < 2; attempt++ {
		entrySize := uint32(unsafe.Sizeof(entries[0]))
		entries[0].size = entrySize
		bytes, count := entrySize*uint32(len(entries)), uint32(0)
		r, _, _ := procRasEnumEntries.Call(0, 0, uintptr(unsafe.Pointer(&entries[0])),
			uintptr(unsafe.Pointer(&bytes)), uintptr(unsafe.Pointer(&count)))
		if r == errBufferTooSmall {
			entries = make([]rasEntryName, bytes/entrySize+1)
			continue
		}
		if r != 0 || int(count) > len(entries) {
			return nil
		}
		out := make([]*uint16, 0, count)
		for i := range entries[:count] {
			out = append(out, &entries[i].name[0])
		}
		return out
	}
	return nil
}

func notifyProxyChanged() {
	if procSetOption.Find() != nil {
		return
	}
	procSetOption.Call(0, optionSettingsChanged, 0, 0)
	procSetOption.Call(0, optionRefresh, 0, 0)
}

// FlushDNSCache empties the Windows DNS cache (as ipconfig /flushdns does):
// after a TUN with FakeIP it still holds the fake addresses for minutes.
func FlushDNSCache() {
	if procDnsFlushResolverCache.Find() == nil {
		procDnsFlushResolverCache.Call()
	}
}

func IsElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

// RestartAsAdmin starts a new elevated instance (UAC prompt). The caller must
// quit afterwards; the new instance waits for this process to exit.
func RestartAsAdmin() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, _ := syscall.UTF16PtrFromString(exe)
	args, _ := syscall.UTF16PtrFromString("--wait-parent=" + strconv.Itoa(os.Getpid()))
	cwd, _ := os.Getwd()
	dir, _ := syscall.UTF16PtrFromString(cwd)
	return windows.ShellExecute(0, verb, file, args, dir, windows.SW_SHOWNORMAL)
}

// WaitPid blocks until the process exits (at most 10 seconds).
func WaitPid(pid int) {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	windows.WaitForSingleObject(h, 10_000)
}

var killJob windows.Handle

func init() {
	// Every child process is put into a job object that is closed when we exit,
	// so the core never outlives the GUI, even after a crash.
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	if err != nil {
		windows.CloseHandle(job)
		return
	}
	killJob = job
}

// PrepareCmd hides the console window of a child process. The child gets a
// process group of its own, so that Interrupt can reach it.
func PrepareCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NO_WINDOW | windows.CREATE_NEW_PROCESS_GROUP,
	}
}

var consoleMu sync.Mutex // a process can be attached to one console at a time

// Interrupt asks a child started with PrepareCmd to shut down by itself, like
// pressing Ctrl+Break in its (hidden) console. It fails when this process has
// a console of its own (go test); the caller then kills the child.
func Interrupt(pid int) error {
	consoleMu.Lock()
	defer consoleMu.Unlock()
	if r, _, err := procAttachConsole.Call(uintptr(pid)); r == 0 {
		return err
	}
	defer procFreeConsole.Call()
	return windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(pid))
}

// AttachCmd binds a started child process to the kill-on-exit job.
func AttachCmd(cmd *exec.Cmd) {
	if killJob == 0 || cmd.Process == nil {
		return
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	windows.AssignProcessToJobObject(killJob, h)
}

// CoreBinaryName is the file name of the proxy core. It is NextBox-core, a
// modified sing-box (https://github.com/Efah-Dev/NextBox-core): sing-box's
// licence asks derivative works not to use its name.
func CoreBinaryName() string { return "NextBoxCore.exe" }

// RunElevated starts this program again as administrator (a UAC prompt)
// with args, waits for it and returns its exit code. ErrCancelled means the
// user said no.
func RunElevated(args string) (uint32, error) {
	exe, err := os.Executable()
	if err != nil {
		return 0, err
	}
	verb, _ := syscall.UTF16PtrFromString("runas")
	file, _ := syscall.UTF16PtrFromString(exe)
	params, _ := syscall.UTF16PtrFromString(args)
	dir, _ := syscall.UTF16PtrFromString(filepath.Dir(exe))
	info := shellExecuteInfo{
		mask:       0x00000040 | 0x00000400, // SEE_MASK_NOCLOSEPROCESS | SEE_MASK_FLAG_NO_UI
		verb:       verb,
		file:       file,
		parameters: params,
		directory:  dir,
		show:       windows.SW_HIDE,
	}
	info.size = uint32(unsafe.Sizeof(info))
	if r, _, err := procShellExecuteEx.Call(uintptr(unsafe.Pointer(&info))); r == 0 {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return 0, ErrCancelled
		}
		return 0, err
	}
	if info.process == 0 {
		return 0, errors.New("no process")
	}
	defer windows.CloseHandle(info.process)
	windows.WaitForSingleObject(info.process, windows.INFINITE)
	var code uint32
	if err := windows.GetExitCodeProcess(info.process, &code); err != nil {
		return 0, err
	}
	return code, nil
}

// ErrCancelled is returned by RunElevated when the UAC prompt was declined.
var ErrCancelled = errors.New("cancelled")

var procShellExecuteEx = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

// SHELLEXECUTEINFOW
type shellExecuteInfo struct {
	size          uint32
	mask          uint32
	hwnd          windows.Handle
	verb          *uint16
	file          *uint16
	parameters    *uint16
	directory     *uint16
	show          int32
	instApp       windows.Handle
	idList        uintptr
	class         *uint16
	keyClass      windows.Handle
	hotKey        uint32
	iconOrMonitor windows.Handle
	process       windows.Handle
}

// OpenURL opens a web address with the user's default browser.
func OpenURL(address string) error {
	verb, _ := syscall.UTF16PtrFromString("open")
	file, err := syscall.UTF16PtrFromString(address)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, verb, file, nil, nil, windows.SW_SHOWNORMAL)
}

var procGetCursorPos = windows.NewLazySystemDLL("user32.dll").NewProc("GetCursorPos")

// CursorPos is where the pointer is, in screen pixels.
func CursorPos() (x, y int) {
	var p struct{ X, Y int32 }
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return int(p.X), int(p.Y)
}

var (
	procSetProcessDpiAwarenessContext = windows.NewLazySystemDLL("user32.dll").NewProc("SetProcessDpiAwarenessContext")
	procGetThreadDpiAwarenessContext  = windows.NewLazySystemDLL("user32.dll").NewProc("GetThreadDpiAwarenessContext")
	procGetAwarenessFromDpiContext    = windows.NewLazySystemDLL("user32.dll").NewProc("GetAwarenessFromDpiAwarenessContext")
)

// SeeRealPixels makes the process aware of each screen's scale (per monitor,
// version 2). A program that is not gets its coordinates from Windows divided
// by the scale: at 150 % the pointer at pixel 3000 is reported at 2000. The
// core has no manifest that would say so, and it is the core that knows where
// the tray icon was clicked. To be called before anything asks for a
// coordinate or makes a window.
func SeeRealPixels() {
	if procSetProcessDpiAwarenessContext.Find() != nil {
		return // before Windows 10 1703
	}
	const perMonitorV2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2, -4
	procSetProcessDpiAwarenessContext.Call(perMonitorV2)
}

// SeesRealPixels tells whether the calling thread gets real pixels (it is
// aware of each screen's scale).
func SeesRealPixels() bool {
	if procGetThreadDpiAwarenessContext.Find() != nil || procGetAwarenessFromDpiContext.Find() != nil {
		return false
	}
	ctx, _, _ := procGetThreadDpiAwarenessContext.Call()
	n, _, _ := procGetAwarenessFromDpiContext.Call(ctx)
	return int32(n) == 2 // DPI_AWARENESS_PER_MONITOR_AWARE
}

var procAllowSetForegroundWindow = windows.NewLazySystemDLL("user32.dll").NewProc("AllowSetForegroundWindow")

// AllowForeground lets any process bring its window to the front once. Windows
// only lets the process that received the last input do that, and a click on
// the tray icon is input to the core, while the menu belongs to the interface:
// without this the menu opens behind the keyboard's back, never has the focus,
// and so never learns that the user clicked somewhere else.
func AllowForeground() {
	const anyProcess = ^uintptr(0) // ASFW_ANY
	procAllowSetForegroundWindow.Call(anyProcess)
}

var procMessageBox = windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW")

// MessageBox shows an error in a window of Windows' own: for the few things
// that go wrong before NextBox has a window to say them in.
func MessageBox(title, text string) {
	t, _ := windows.UTF16PtrFromString(title)
	m, _ := windows.UTF16PtrFromString(text)
	const mbIconError = 0x10
	procMessageBox.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), mbIconError)
}
