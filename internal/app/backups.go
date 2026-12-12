package app

// Backups kept for the user (v2.7): a daily copy on this computer, and
// backups on a WebDAV server. Both hand a downloaded backup to the usual
// import (InspectBackup / ImportBackup) through a file in config/incoming.

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"nextbox/internal/backups"
	"nextbox/internal/i18n"
	"nextbox/internal/webdav"
)

var allParts = BackupOptions{Nodes: true, Rules: true, Appearance: true, Settings: true}

func (a *App) localBackupDir() string { return backups.Dir(a.dataDir()) }
func (a *App) incomingDir() string    { return filepath.Join(a.dataDir(), "incoming") }

// incoming keeps a backup that came from elsewhere for the import dialog.
func (a *App) incoming(b []byte, name string) (string, error) {
	dir := a.incomingDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	path := filepath.Join(dir, filepath.Base(name))
	return path, os.WriteFile(path, b, 0o600)
}

// dropIncoming removes a file of config/incoming once it was imported.
func (a *App) dropIncoming(path string) {
	if strings.EqualFold(filepath.Dir(filepath.Clean(path)), filepath.Clean(a.incomingDir())) {
		os.Remove(path)
	}
}

// ---------------------------------------------------------------- this computer

// localBackupDaily writes today's backup when there is none yet (and the
// setting is on), and keeps the newest backups.Keep.
func (a *App) localBackupDaily() {
	if a.store.Settings().NoLocalBackup || a.store.Locked() || !backups.HasData(a.store) || !backups.Due(a.dataDir()) {
		return
	}
	a.store.Flush()
	plain, err := a.backupBytes(allParts)
	if err == nil {
		err = backups.WriteDaily(a.store, a.dataDir(), plain)
	}
	if err != nil {
		a.log(i18n.T("本机自动备份失败: ") + err.Error())
	}
}

// LocalBackups lists the backups on this computer, newest first.
func (a *App) LocalBackups() []backups.Local { return backups.List(a.dataDir()) }

// OpenLocalBackup gets a backup of this computer ready for the import
// dialog and returns its path.
func (a *App) OpenLocalBackup(name string) (string, error) {
	plain, err := backups.Read(a.store, a.dataDir(), name)
	if err != nil {
		return "", err
	}
	return a.incoming(plain, name)
}

// DeleteLocalBackup removes a backup of this computer ("" removes all).
func (a *App) DeleteLocalBackup(name string) error { return backups.Delete(a.dataDir(), name) }

// OpenLocalBackupDir shows the folder of the backups.
func (a *App) OpenLocalBackupDir() error {
	os.MkdirAll(a.localBackupDir(), 0o700)
	return exec.Command("explorer", a.localBackupDir()).Start()
}

// ---------------------------------------------------------------- WebDAV

// GetWebDAV returns the WebDAV settings (kept like the node list).
func (a *App) GetWebDAV() webdav.Config { return backups.WebDAV(a.store, a.dataDir()) }

// SaveWebDAV keeps the WebDAV settings.
func (a *App) SaveWebDAV(c webdav.Config) error { return backups.SaveWebDAV(a.store, a.dataDir(), c) }

// TestWebDAV checks a server (and makes the folder).
func (a *App) TestWebDAV(c webdav.Config) error {
	ctx, cancel := context.WithTimeout(a.ctx, 20*time.Second)
	defer cancel()
	return webdav.New(c, nil).Check(ctx)
}

// GetWebDAVState says how the last upload went.
func (a *App) GetWebDAVState() backups.State { return backups.LoadState(a.dataDir()) }

func (a *App) setWebDAVState(st backups.State) {
	backups.SaveState(a.dataDir(), st)
	a.emitState()
}

var webdavMu sync.Mutex // one upload at a time

func deviceName() string {
	h, err := os.Hostname()
	if err != nil || h == "" {
		return "Windows"
	}
	return h
}

// WebDAVBackupNow uploads a backup at once; it returns the file name.
func (a *App) WebDAVBackupNow() (string, error) {
	return a.webdavUpload(a.ctx, true)
}

// webdavUpload uploads a backup; unless forced, only when the nodes, rules
// or settings changed since the last one.
func (a *App) webdavUpload(ctx context.Context, force bool) (string, error) {
	webdavMu.Lock()
	defer webdavMu.Unlock()
	c := a.GetWebDAV()
	if !c.Ready() {
		return "", errors.New(i18n.T("请先填写 WebDAV 地址"))
	}
	if a.store.Locked() {
		return "", errors.New(i18n.T("配置已锁定"))
	}
	a.store.Flush()
	st := a.GetWebDAVState()
	hash := backups.Hash(a.store)
	if !force && (hash == st.Hash || !backups.HasData(a.store)) {
		return "", nil
	}
	o := allParts
	o.Password = c.BackupPassword
	data, err := a.backupBytes(o)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cl := webdav.New(c, nil)
	name := webdav.FileName(deviceName(), time.Now())
	if err := cl.Upload(ctx, name, data); err != nil {
		st.Error = err.Error()
		a.setWebDAVState(st)
		a.log(i18n.T("WebDAV 备份失败: ") + err.Error())
		return "", err
	}
	cl.Prune(ctx, deviceName(), webdav.Keep)
	a.setWebDAVState(backups.State{Last: time.Now().Unix(), Hash: hash})
	a.log(i18n.T("已备份到 WebDAV: ") + name)
	return name, nil
}

// WebDAVList lists the backups on the server, newest first.
func (a *App) WebDAVList() ([]webdav.File, error) {
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()
	return webdav.New(a.GetWebDAV(), nil).List(ctx)
}

// WebDAVRestore downloads a backup for the import dialog. It returns its
// path and the backup password of the settings, to try first.
func (a *App) WebDAVRestore(name string) (map[string]string, error) {
	ctx, cancel := context.WithTimeout(a.ctx, time.Minute)
	defer cancel()
	c := a.GetWebDAV()
	b, err := webdav.New(c, nil).Download(ctx, name)
	if err != nil {
		return nil, err
	}
	path, err := a.incoming(b, name)
	if err != nil {
		return nil, err
	}
	return map[string]string{"path": path, "password": c.BackupPassword}, nil
}

// backupLoop makes the daily backup on this computer and the automatic
// WebDAV backups while NextBox runs.
func (a *App) backupLoop(ctx context.Context) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(20 * time.Second): // let the start settle
	}
	for {
		a.localBackupDaily()
		c := a.GetWebDAV()
		if c.Ready() && !a.store.Locked() {
			if due, force := backups.AutoDue(c, a.GetWebDAVState(), backups.Hash(a.store)); due {
				a.webdavUpload(ctx, force)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Minute):
		}
	}
}
