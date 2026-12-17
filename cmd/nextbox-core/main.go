// nextbox-core is NextBox without a window: the node list, the sing-box core
// it runs, the tray icon, subscriptions, tests and backups, as a process of
// its own. The interface (NextBox.exe, Qt) is another process and connects
// over a pipe (internal/ipc); it can be closed while this one keeps the
// connection up.
//
//	nextbox-core                 run (one per Windows user)
//	nextbox-core --minimized     started by Windows: no window is asked for
//	nextbox-core --no-window     started by the interface, which is open already
//	nextbox-core --describe      print the methods the interface can call, as JSON
//
// Build with the tag nextbox_core, which leaves the Wails window out:
//
//	go build -tags nextbox_core -o build/bin/nextbox-core.exe ./cmd/nextbox-core
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	shared "nextbox/frontend/src"
	"nextbox/internal/app"
	"nextbox/internal/geo"
	"nextbox/internal/i18n"
	"nextbox/internal/ipc"
	"nextbox/internal/selfupdate"
	"nextbox/internal/sys"
)

func main() {
	// real pixels from here on: the place of a click on the tray icon is passed
	// to the interface, which works in them
	sys.SeeRealPixels()
	// a copy of the core outside its folder, replacing NextBox's files (selfupdate)
	if zipPath, ok := argValue("--apply-update="); ok {
		dir, _ := argValue("--install-dir=")
		old, _ := argValue("--old-version=")
		wait := func() {
			if v, ok := argValue("--wait-parent="); ok {
				if pid, err := strconv.Atoi(v); err == nil {
					sys.WaitPid(pid)
				}
			}
		}
		if selfupdate.Apply(zipPath, dir, old, wait, selfupdate.Start) != nil {
			os.Exit(1)
		}
		return
	}
	o := app.CoreOptions{}
	for _, arg := range os.Args[1:] {
		switch {
		case arg == "--describe":
			b, _ := json.MarshalIndent(ipc.Describe(app.NewApp()), "", "  ")
			fmt.Println(string(b))
			return
		case arg == "--service-install" || arg == "--service-uninstall":
			// run as administrator by the core to install or remove the service
			os.Exit(app.ServiceHelper(os.Args[1:]))
		case arg == "--minimized":
			o.Minimised = true
		case arg == "--no-window":
			o.NoWindow = true
		case arg == "--reconnect":
			o.Reconnect = true
		case strings.HasPrefix(arg, "--wait-parent="):
			// restarted: wait for the old core to let go of the pipe
			if pid, err := strconv.Atoi(strings.TrimPrefix(arg, "--wait-parent=")); err == nil {
				sys.WaitPid(pid)
			}
		case strings.HasPrefix(arg, "--restore-proxy="):
			// the RunOnce safety net (sys.SetProxyCleanup): the last session
			// ended without the system proxy being removed
			restoreProxy(strings.TrimPrefix(arg, "--restore-proxy="))
			return
		case strings.HasPrefix(arg, "--pipe="):
			o.Pipe = strings.TrimPrefix(arg, "--pipe=") // tests
		}
	}
	if err := i18n.Init(shared.I18nEN, shared.I18nTW); err != nil {
		log.Println("i18n:", err)
	}
	if err := geo.LoadPlaces(shared.Places); err != nil {
		log.Println("places:", err)
	}
	if o.Pipe == "" {
		pipe, err := ipc.PipeName()
		if err != nil {
			log.Fatal(err)
		}
		o.Pipe = pipe
	}
	if err := app.RunCore(o); err != nil {
		if errors.Is(err, ipc.ErrRunning) {
			os.Exit(3) // the interface connects to the core that is there
		}
		log.Fatal(err)
	}
}

// restoreProxy removes a system proxy pointing at addr, unless something
// listens there again (NextBox may already be running and connected).
func restoreProxy(addr string) {
	if conn, err := net.DialTimeout("tcp", addr, 300*time.Millisecond); err == nil {
		conn.Close()
		return
	}
	sys.ClearSystemProxy(addr)
}

// argValue returns the value of the command-line option prefix ("--name=").
func argValue(prefix string) (string, bool) {
	for _, arg := range os.Args[1:] {
		if v, ok := strings.CutPrefix(arg, prefix); ok {
			return v, true
		}
	}
	return "", false
}
