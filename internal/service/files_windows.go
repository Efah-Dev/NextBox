//go:build windows

package service

import (
	"io"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func unsafePointer(st *windows.SERVICE_STATUS_PROCESS) unsafe.Pointer { return unsafe.Pointer(st) }

const sizeofStatus = unsafe.Sizeof(windows.SERVICE_STATUS_PROCESS{})

// Files copies into the service's folder: the service, and the core it runs
// with the libraries the core loads from its own folder. Those are optional:
// libcronet.dll (NaiveProxy), and wintun.dll (the TUN driver's library, which
// a core on sing-box 1.15.0-beta.7 or later no longer carries inside; an
// older core has none).
// CoreName is the proxy core's file name (sys.CoreBinaryName on Windows).
const CoreName = "NextBoxCore.exe"

var Files = []string{ExeName, CoreName, "libcronet.dll", "wintun.dll"}

// optionalFiles may be missing where the files come from.
var optionalFiles = map[string]bool{"libcronet.dll": true, "wintun.dll": true}

// staleFiles are in the folder of a service that NextBox 2.x installed and
// are not used any more: its core had another name.
var staleFiles = []string{"sing-box.exe"}

func copyFiles(src, dst string) error {
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	for _, name := range Files {
		from := filepath.Join(src, name)
		if _, err := os.Stat(from); err != nil {
			if optionalFiles[name] {
				os.Remove(filepath.Join(dst, name))
				continue
			}
			return err
		}
		if err := copyFile(from, filepath.Join(dst, name)); err != nil {
			return err
		}
	}
	for _, name := range staleFiles {
		os.Remove(filepath.Join(dst, name))
	}
	return nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := to + ".new"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	// the old file may still be in use for a moment after the service stopped
	for i := 0; ; i++ {
		err = os.Rename(tmp, to)
		if err == nil || i == 20 {
			return err
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func removeDir(dir string) error {
	var err error
	for i := 0; i < 20; i++ {
		if err = os.RemoveAll(dir); err == nil {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return err
}
