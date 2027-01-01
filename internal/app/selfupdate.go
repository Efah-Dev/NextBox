package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"nextbox/internal/i18n"
	"nextbox/internal/selfupdate"
	"nextbox/internal/update"
)

// Updating NextBox itself (设置 → 关于, and the title bar): the release found
// by CheckUpdate is downloaded on request, through the proxy while connected,
// into update\ of the install folder and checked against its .sha256; then
// ApplyUpdate hands over to the updater (package selfupdate), which replaces
// the files and starts the new version. A cancelled or failed download
// leaves nothing behind.

// UpdateState is where an update of NextBox stands ("update-state" event).
type UpdateState struct {
	Phase    string `json:"phase"` // "", "downloading", "ready", "error"
	Version  string `json:"version,omitempty"`
	Done     int64  `json:"done,omitempty"`
	Total    int64  `json:"total,omitempty"`
	ViaProxy bool   `json:"viaProxy,omitempty"`
	Error    string `json:"error,omitempty"`
}

// Updated is what the first start after an update tells the page ("已更新到…").
type Updated struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Notes  string `json:"notes,omitempty"`
	Failed bool   `json:"failed,omitempty"` // the new version did not start: back to the old one
}

type selfUpdate struct {
	mu      sync.Mutex
	release update.Release // the newer release CheckUpdate found
	state   UpdateState
	cancel  context.CancelFunc
	zip     string
	updated *Updated // set at start after an update, until the page asked
	// startedDir: started by the updater, which waits for the marker in this
	// install folder; "" once it is written (markStarted). windowUp: the
	// interface said that its page is drawn; retrying: a marker that could
	// not be written is being tried again.
	startedDir string
	windowUp   bool
	retrying   bool
}

func installDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}

func (a *App) setUpdateState(st UpdateState) {
	a.upd.mu.Lock()
	a.upd.state = st
	a.upd.mu.Unlock()
	a.emit("update-state", st)
}

// GetUpdateState returns where an update stands.
func (a *App) GetUpdateState() UpdateState {
	a.upd.mu.Lock()
	defer a.upd.mu.Unlock()
	return a.upd.state
}

// DownloadUpdate starts downloading the release CheckUpdate found (through
// the proxy while connected; the page asks first when not connected). It
// returns at once; "update-state" events tell the progress.
func (a *App) DownloadUpdate() error {
	a.upd.mu.Lock()
	rel := a.upd.release
	if a.upd.state.Phase == "downloading" {
		a.upd.mu.Unlock()
		return nil
	}
	a.upd.mu.Unlock()
	if rel.Version == "" {
		return errors.New(i18n.T("没有可以下载的新版本，请先检查更新"))
	}
	// Not "-windows-amd64.zip", the name NextBox 2.x looks for: a 2.x must
	// not find a 3.x package and unpack it over itself (2.7.2 and later say
	// so themselves; older ones are stopped by the name).
	name := "NextBox-v" + rel.Version + "-windows-x64.zip"
	asset, ok := rel.Asset(name)
	sums, okSums := rel.Asset(name + ".sha256")
	if !ok || !okSums {
		return fmt.Errorf(i18n.T("这个版本没有 Windows 安装包：%s"), name)
	}
	ctx, cancel := context.WithCancel(a.ctx)
	a.upd.mu.Lock()
	a.upd.cancel = cancel
	a.upd.mu.Unlock()

	transport := http.DefaultTransport.(*http.Transport).Clone()
	viaProxy := a.isRunning()
	if viaProxy {
		if pu, err := url.Parse("http://" + proxyAddr(a.store.Settings())); err == nil {
			transport.Proxy = http.ProxyURL(pu)
		}
	}
	client := &http.Client{Transport: transport}
	dir := selfupdate.Dir(installDir())
	dest := filepath.Join(dir, name)
	a.setUpdateState(UpdateState{Phase: "downloading", Version: rel.Version, Total: asset.Size, ViaProxy: viaProxy})
	go func() {
		defer transport.CloseIdleConnections()
		err := os.MkdirAll(dir, 0o755)
		if err == nil {
			err = update.Download(ctx, client, asset.URL, dest, func(done, total int64) {
				if total == 0 {
					total = asset.Size
				}
				a.setUpdateState(UpdateState{Phase: "downloading", Version: rel.Version, Done: done, Total: total, ViaProxy: viaProxy})
			})
		}
		if err == nil {
			var sum string
			sum, err = fetchText(ctx, client, sums.URL)
			if err == nil {
				err = update.VerifySHA256(dest, sum)
			}
		}
		if err == nil {
			// the notes come along for the "已更新" dialog after the restart
			os.WriteFile(filepath.Join(dir, "notes.md"), []byte(rel.Notes), 0o644)
		}
		a.upd.mu.Lock()
		a.upd.cancel = nil
		a.upd.mu.Unlock()
		switch {
		case errors.Is(err, context.Canceled):
			os.RemoveAll(dir) // nothing left behind
			a.setUpdateState(UpdateState{})
		case err != nil:
			os.RemoveAll(dir)
			a.log(i18n.T("下载更新失败: ") + err.Error())
			a.setUpdateState(UpdateState{Phase: "error", Version: rel.Version, Error: err.Error()})
		default:
			a.upd.mu.Lock()
			a.upd.zip = dest
			a.upd.mu.Unlock()
			a.log(fmt.Sprintf(i18n.T("NextBox %s 已下载，重启后完成更新"), rel.Version))
			// (a release read from GitHub's pages does not say how large its files are)
			size := asset.Size
			if fi, err := os.Stat(dest); err == nil && size == 0 {
				size = fi.Size()
			}
			a.setUpdateState(UpdateState{Phase: "ready", Version: rel.Version, Done: size, Total: size})
		}
	}()
	return nil
}

// CancelUpdate stops a download; its partial file is removed.
func (a *App) CancelUpdate() {
	a.upd.mu.Lock()
	cancel := a.upd.cancel
	a.upd.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// ApplyUpdate restarts NextBox into the downloaded version: the updater
// replaces the files once NextBox has quit (the connection is closed first).
func (a *App) ApplyUpdate() error {
	a.upd.mu.Lock()
	zip := a.upd.zip
	a.upd.mu.Unlock()
	if zip == "" {
		return errors.New(i18n.T("更新还没有下载好"))
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := selfupdate.Launch(exe, zip, installDir(), Version, os.Getpid()); err != nil {
		return fmt.Errorf(i18n.T("无法启动更新程序: %w"), err)
	}
	a.Quit()
	return nil
}

// afterUpdate runs at start: after an update it keeps what the page shows;
// the rest waits for the window (updateStarted, markStarted).
func (a *App) afterUpdate() { a.afterUpdateIn(installDir(), os.Args[1:]) }

func (a *App) afterUpdateIn(dir string, args []string) {
	var from string
	failed := false
	for _, arg := range args {
		if v, ok := strings.CutPrefix(arg, "--updated="); ok {
			from = v
		}
		if arg == "--update-failed" {
			failed = true
		}
	}
	if from == "" && !failed {
		// an update that was downloaded but never applied stays for ApplyUpdate
		// only in this run: start clean
		selfupdate.Cleanup(dir)
		return
	}
	notes, _ := os.ReadFile(filepath.Join(selfupdate.Dir(dir), "notes.md"))
	a.upd.mu.Lock()
	a.upd.updated = &Updated{From: from, To: Version, Notes: string(notes), Failed: failed}
	a.upd.mu.Unlock()
	if failed {
		// the old version again: nothing waits for it, nothing to go back to
		go func() {
			time.Sleep(updateSettle) // the updater has gone
			selfupdate.Cleanup(dir)
		}()
		return
	}
	a.upd.mu.Lock()
	a.upd.startedDir = dir
	a.upd.mu.Unlock()
}

// updateStarted runs when the interface says that its page is drawn
// (UIReady). After an update that is what makes the update count as started:
// the updater, which waits for the marker, would otherwise take a NextBox
// whose window never opens for one that works, and the files to go back to
// would be gone. Until then update\backup stays, and the updater puts it
// back when no window comes.
func (a *App) updateStarted() {
	a.upd.mu.Lock()
	a.upd.windowUp = true
	a.upd.mu.Unlock()
	a.markStarted()
}

// markStarted writes the marker once the window is up. Only a marker that
// is really written ends the waiting: when it cannot be written (a scanner
// holds the folder for a moment), update\ stays as it is, with the files to
// go back to, and the marker is tried again, every half second for a few
// minutes and whenever an interface connects. Removing update\ on a marker
// that was never written left the updater, at the end of its patience,
// ending a NextBox that worked and going back to files that were gone.
// The service, when installed, is brought to the new version afterwards
// (one administrator prompt).
func (a *App) markStarted() {
	a.upd.mu.Lock()
	defer a.upd.mu.Unlock()
	dir := a.upd.startedDir
	if dir == "" || !a.upd.windowUp {
		return
	}
	if err := os.WriteFile(selfupdate.StartedMarker(dir), nil, 0o644); err != nil {
		if !a.upd.retrying {
			a.upd.retrying = true
			a.log(err.Error())
			go func() {
				for i := 0; i < 600; i++ {
					time.Sleep(markerRetry)
					a.upd.mu.Lock()
					waiting := a.upd.startedDir != ""
					a.upd.mu.Unlock()
					if !waiting {
						return
					}
					a.markStarted()
				}
			}()
		}
		return
	}
	a.upd.startedDir = ""
	go func() {
		time.Sleep(updateSettle) // the updater has seen the marker
		selfupdate.Cleanup(dir)
		if !serviceAutoRefresh {
			return
		}
		if info := a.GetServiceInfo(); info.Installed && info.Problem == "outdated" {
			a.log(i18n.T("正在更新 NextBox 服务"))
			if _, err := a.InstallService(); err != nil {
				a.log(i18n.T("更新服务失败: ") + err.Error())
			}
		}
	}()
}

// WindowUp reports whether the interface has said, since NextBox started,
// that its page is drawn (UIReady). The updater asks this before it gives up
// a new version whose marker never came.
func (a *App) WindowUp() bool {
	a.upd.mu.Lock()
	defer a.upd.mu.Unlock()
	return a.upd.windowUp
}

// updateSettle is how long the updater gets to see the marker before
// update\ is removed (it looks every 300 ms; one that is held up for longer
// finds update\backup gone and takes that for the marker). markerRetry is
// how often a marker that could not be written is tried again.
var (
	updateSettle = 5 * time.Second
	markerRetry  = 500 * time.Millisecond
)

// clientsChanged is told how many interfaces are connected, whenever that
// changes (ipc.Server.OnClients).
func (a *App) clientsChanged(n int) {
	if n == 0 {
		// the last interface left: the next one has to say that it is ready again
		a.uiUp.Store(false)
		return
	}
	// (a connection alone is no window: the marker of an update waits for
	// UIReady. One that could not be written then is tried again here.)
	a.markStarted()
}

// TakeUpdated returns, once, what the page shows after an update; nil otherwise.
func (a *App) TakeUpdated() *Updated {
	a.upd.mu.Lock()
	defer a.upd.mu.Unlock()
	u := a.upd.updated
	a.upd.updated = nil
	return u
}

func fetchText(ctx context.Context, client *http.Client, u string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return string(b), err
}
