//go:build windows

package sys

import (
	"path/filepath"
	"sort"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// RunningProgram is a program that is running now, for picking one in a
// routing rule.
type RunningProgram struct {
	Name string `json:"name"` // e.g. "chrome.exe", what process rules match
	Path string `json:"path"` // full path when it can be read, else ""
}

// RunningPrograms lists the programs running now, one entry per program
// name, sorted by name. Windows' own idle and system processes are left
// out.
func RunningPrograms() ([]RunningProgram, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snap)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	byName := map[string]RunningProgram{}
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		name := windows.UTF16ToString(e.ExeFile[:])
		if e.ProcessID <= 4 || name == "" || !strings.EqualFold(filepath.Ext(name), ".exe") {
			continue
		}
		key := strings.ToLower(name)
		if p, ok := byName[key]; ok && p.Path != "" {
			continue
		}
		byName[key] = RunningProgram{Name: name, Path: processPath(e.ProcessID)}
	}
	out := make([]RunningProgram, 0, len(byName))
	for _, p := range byName {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

// processPath reads the full path of a process's program; "" for the
// processes of other users or of the system that cannot be opened.
func processPath(pid uint32) string {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return ""
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &size) != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:size])
}

// HeldProcess is a process this program started, held by a handle of its
// own. While the handle is open Windows gives the process's number to no
// other program, so what is done to it later is done to this process and to
// no other, whenever it ended.
type HeldProcess struct {
	pid uint32
	h   windows.Handle
}

// HoldProcess takes hold of a process right after it was started (while the
// caller still knows the number is its own). The handle stays open for the
// life of this program.
func HoldProcess(pid int) *HeldProcess {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return &HeldProcess{pid: uint32(pid)}
	}
	return &HeldProcess{pid: uint32(pid), h: h}
}

// Alive reports whether the process still runs. One that could not be held
// is not known to: false.
func (p *HeldProcess) Alive() bool {
	if p.h == 0 {
		return false
	}
	ev, err := windows.WaitForSingleObject(p.h, 0)
	return err == nil && ev == uint32(windows.WAIT_TIMEOUT)
}

// End ends the process, and of the programs it started those whose files
// are in dir or below it (with what they started there in turn): NextBox's
// interface and core, which keep its files open. Not its whole tree: what
// the user opened from it (a browser, Explorer) is a child too, and is not
// ours to end. Nothing is done, and false returned, when the process has
// ended already.
func (p *HeldProcess) End(dir string) bool {
	if !p.Alive() {
		return false
	}
	for _, child := range childrenIn(p.pid, p.h, dir) {
		if h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, child); err == nil {
			windows.TerminateProcess(h, 1)
			windows.CloseHandle(h)
		}
	}
	windows.TerminateProcess(p.h, 1)
	return true
}

// childrenIn lists the processes parent started whose programs are in dir,
// and theirs. A process older than the one that is said to have started it
// was started by an earlier owner of that number and is left out.
func childrenIn(parent uint32, parentHandle windows.Handle, dir string) []uint32 {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	byParent := map[uint32][]uint32{}
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		byParent[e.ParentProcessID] = append(byParent[e.ParentProcessID], e.ProcessID)
	}
	dir = strings.ToLower(filepath.Clean(dir)) + `\`
	var out []uint32
	var walk func(pid uint32, born int64)
	walk = func(pid uint32, born int64) {
		for _, child := range byParent[pid] {
			h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, child)
			if err != nil {
				continue
			}
			childBorn := created(h)
			path := imagePath(h)
			windows.CloseHandle(h)
			if childBorn < born || !strings.HasPrefix(strings.ToLower(filepath.Clean(path)), dir) {
				continue
			}
			out = append(out, child)
			walk(child, childBorn)
		}
	}
	walk(parent, created(parentHandle))
	return out
}

// created is when a process was started (in Windows' own count of time).
func created(h windows.Handle) int64 {
	var c, e, k, u windows.Filetime
	if windows.GetProcessTimes(h, &c, &e, &k, &u) != nil {
		return 0
	}
	return c.Nanoseconds()
}

func imagePath(h windows.Handle) string {
	buf := make([]uint16, windows.MAX_LONG_PATH)
	size := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &size) != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:size])
}
