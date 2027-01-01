// nextbox-core is NextBox.exe of the Qt version: NextBox without a window —
// the node list, the sing-box core it runs, the tray icon, subscriptions,
// tests and backups. The interface (runtime\NextBoxUi.exe, Qt) is another
// process that this one starts and that connects over a pipe (internal/ipc);
// it can be closed while this one keeps the connection up.
//
//	NextBox                 run (one per Windows user) and open the window;
//	                        when NextBox runs already, show its window and
//	                        tell it that it was opened (App.Opened)
//	NextBox --minimized     started by Windows: no window is asked for
//	NextBox --no-window     started by the interface, which is open already
//	NextBox --describe      print the methods the interface can call, as JSON
//	NextBox --describe-service
//	                        print the service this program works with, in the
//	                        words of "NextBoxService --describe"
//
// ui/build-core.sh builds it, with its icon; ui/package.sh names it NextBox.exe:
//
//	go build -o build/bin/nextbox-core.exe ./cmd/nextbox-core
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"nextbox/internal/app"
	"nextbox/internal/geo"
	"nextbox/internal/i18n"
	"nextbox/internal/ipc"
	"nextbox/internal/ruleset"
	"nextbox/internal/selfupdate"
	"nextbox/internal/service"
	"nextbox/internal/sys"
	"nextbox/shared"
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
		launch := func(exe string, args ...string) (selfupdate.Program, error) {
			p, err := selfupdate.Start(exe, args...)
			if pipe, perr := ipc.PipeName(); perr == nil {
				p.Started = func() bool { return windowUp(pipe) }
			}
			return p, err
		}
		if selfupdate.Apply(zipPath, dir, old, wait, launch) != nil {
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
		case arg == "--describe-service":
			b, _ := json.Marshal(service.Describe(app.Version))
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
	if err := ruleset.LoadCatalog(shared.RuleSets); err != nil {
		log.Println("rule-sets:", err)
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
			// NextBox runs already. Started by the user: its window is shown
			// (the interface that is open comes to the front, or one opens
			// and connects to the core that is there). Started by the
			// interface or by Windows: nothing to do.
			if !o.Minimised && !o.NoWindow {
				if err := app.StartInterface(app.BaseDir()); err != nil {
					sys.MessageBox("NextBox", err.Error())
					os.Exit(1)
				}
				tellOpened(o.Pipe)
				return
			}
			os.Exit(3)
		}
		log.Fatal(err)
	}
}

// tellOpened tells the NextBox that runs already that the user opened it
// again: with 打开时自动连接 on it connects then (App.Opened), as a first
// start does. The window is on its way by now and does not depend on this:
// a core that does not answer in a few seconds, or speaks another version of
// the protocol, is simply not told.
func tellOpened(pipe string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cl, err := ipc.Dial(ctx, pipe)
	if err != nil {
		return
	}
	defer cl.Close()
	cl.Call(ctx, "Opened", nil)
}

// windowUp asks the NextBox that runs (the new version, for the updater)
// whether its window has drawn its page. No answer is a no.
func windowUp(pipe string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cl, err := ipc.Dial(ctx, pipe)
	if err != nil {
		return false
	}
	defer cl.Close()
	up := false
	return cl.Call(ctx, "WindowUp", &up) == nil && up
}

// restoreProxy removes a system proxy pointing at addr, unless something
// listens there again (NextBox may already be running and connected). The
// proxy the user had before NextBox set its own comes back.
func restoreProxy(addr string) {
	if conn, err := net.DialTimeout("tcp", addr, 300*time.Millisecond); err == nil {
		conn.Close()
		return
	}
	sys.ClearSystemProxy(addr, app.ProxyKeepFile())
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
