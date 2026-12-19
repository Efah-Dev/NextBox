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

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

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
}

// sameMajor reports whether two versions have the same first number. The
// updater replaces this program's files with those of a release and starts
// it again, which holds within one major version only: NextBox 3 is built
// in another way (other files, another start), so a 2.x never installs it
// over itself.
func sameMajor(a, b string) bool {
	major := func(v string) string {
		v, _, _ = strings.Cut(strings.TrimPrefix(strings.TrimSpace(v), "v"), ".")
		return v
	}
	return major(a) == major(b)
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
	wruntime.EventsEmit(a.ctx, "update-state", st)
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
	if !sameMajor(rel.Version, Version) {
		return errors.New(i18n.T("这个版本需要手动更新，请到发布页下载"))
	}
	name := "NextBox-v" + rel.Version + "-windows-amd64.zip"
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
			a.setUpdateState(UpdateState{Phase: "ready", Version: rel.Version, Done: asset.Size, Total: asset.Size})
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

// afterUpdate runs at start: after an update it marks the start for the
// updater, keeps what the page shows and cleans up; the service, when
// installed, is brought to the new version (one administrator prompt).
func (a *App) afterUpdate() {
	var from string
	failed := false
	for _, arg := range os.Args[1:] {
		if v, ok := strings.CutPrefix(arg, "--updated="); ok {
			from = v
		}
		if arg == "--update-failed" {
			failed = true
		}
	}
	dir := installDir()
	if from == "" && !failed {
		// an update that was downloaded but never applied stays for ApplyUpdate
		// only in this run: start clean
		selfupdate.Cleanup(dir)
		return
	}
	os.WriteFile(selfupdate.StartedMarker(dir), nil, 0o644)
	notes, _ := os.ReadFile(filepath.Join(selfupdate.Dir(dir), "notes.md"))
	a.upd.mu.Lock()
	a.upd.updated = &Updated{From: from, To: Version, Notes: string(notes), Failed: failed}
	a.upd.mu.Unlock()
	go func() {
		time.Sleep(5 * time.Second) // the updater has seen the marker
		selfupdate.Cleanup(dir)
		if !failed {
			if info := a.GetServiceInfo(); info.Installed && info.Problem == "outdated" {
				a.log(i18n.T("正在更新 NextBox 服务"))
				if _, err := a.InstallService(); err != nil {
					a.log(i18n.T("更新服务失败: ") + err.Error())
				}
			}
		}
	}()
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
