// Package backups keeps backups for the user (v2.7), the same way in both
// apps: a daily copy on the device, and the state of the WebDAV backups.
// The backup documents themselves are made by each app (its own options
// and preferences); this package stores, lists and compares them.
package backups

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"nextbox/internal/i18n"
	"nextbox/internal/store"
	"nextbox/internal/webdav"
)

// Keep is how many daily backups stay on the device.
const Keep = 7

// Local is a daily backup on the device.
type Local struct {
	Name string `json:"name"`
	Time int64  `json:"time"` // unix seconds
	Size int64  `json:"size"`
}

// Dir is where the daily backups of the data in dataDir go.
func Dir(dataDir string) string { return filepath.Join(dataDir, "backups") }

// TodayName is the name of today's backup.
func TodayName() string { return "auto-" + time.Now().Format("2006-01-02") + ".json" }

// HasData reports whether the store holds anything worth keeping: a backup
// of an empty list (a fresh or wiped config) must not push out good ones.
func HasData(s *store.Store) bool {
	for _, g := range s.Groups() {
		if len(s.Profiles(g.ID)) > 0 {
			return true
		}
	}
	return false
}

// Due reports whether today's backup is still to be made.
func Due(dataDir string) bool {
	_, err := os.Stat(filepath.Join(Dir(dataDir), TodayName()))
	return err != nil
}

// WriteDaily keeps plain (a backup document) as today's backup, sealed the
// way the node list is kept, and drops the oldest beyond Keep.
func WriteDaily(s *store.Store, dataDir string, plain []byte) error {
	sealed, err := s.SealAtRest(plain)
	if err != nil {
		return err
	}
	dir := Dir(dataDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, TodayName()), sealed, 0o600); err != nil {
		return err
	}
	list := List(dataDir)
	for _, b := range list[min(len(list), Keep):] {
		os.Remove(filepath.Join(dir, b.Name))
	}
	return nil
}

// List gives the daily backups, newest first.
func List(dataDir string) []Local {
	entries, _ := os.ReadDir(Dir(dataDir))
	var out []Local
	for _, e := range entries {
		if e.IsDir() || !strings.HasPrefix(e.Name(), "auto-") || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, Local{Name: e.Name(), Time: info.ModTime().Unix(), Size: info.Size()})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out
}

// Read opens a daily backup: the backup document.
func Read(s *store.Store, dataDir, name string) ([]byte, error) {
	if name != filepath.Base(name) || !strings.HasPrefix(name, "auto-") {
		return nil, errors.New(i18n.T("不是有效的备份文件"))
	}
	b, err := os.ReadFile(filepath.Join(Dir(dataDir), name))
	if err != nil {
		return nil, err
	}
	return s.OpenAtRest(b)
}

// ---- WebDAV ----

func webdavPath(dataDir string) string { return filepath.Join(dataDir, "webdav.json") }
func statePath(dataDir string) string  { return filepath.Join(dataDir, "webdav-state.json") }

// State is what the last WebDAV upload did.
type State struct {
	Last  int64  `json:"last"`  // unix seconds of the last upload
	Hash  string `json:"hash"`  // of what was uploaded, without test results
	Error string `json:"error"` // the last failure, "" after a success
}

// WebDAV reads the WebDAV settings (kept like the node list: they hold a password).
func WebDAV(s *store.Store, dataDir string) webdav.Config {
	c := webdav.Config{Dir: webdav.DefaultDir}
	b, err := os.ReadFile(webdavPath(dataDir))
	if err != nil {
		return c
	}
	plain, err := s.OpenAtRest(b)
	if err != nil || json.Unmarshal(plain, &c) != nil {
		return webdav.Config{Dir: webdav.DefaultDir}
	}
	return c
}

// SaveWebDAV keeps the WebDAV settings. With another server, account or
// folder than before, what is known of the last upload is forgotten (State):
// it went somewhere else, and the new place has no backup yet. (Before, the
// first backup to a new place waited for the next change of the data, or,
// backing up daily, for the next day.)
func SaveWebDAV(s *store.Store, dataDir string, c webdav.Config) error {
	c.URL, c.User, c.Dir = strings.TrimSpace(c.URL), strings.TrimSpace(c.User), strings.Trim(strings.TrimSpace(c.Dir), "/")
	if c.Dir == "" {
		c.Dir = webdav.DefaultDir
	}
	old := WebDAV(s, dataDir)
	plain, _ := json.Marshal(c)
	sealed, err := s.SealAtRest(plain)
	if err != nil {
		return err
	}
	if err := os.WriteFile(webdavPath(dataDir), sealed, 0o600); err != nil {
		return err
	}
	if old.URL != c.URL || old.User != c.User || old.Dir != c.Dir {
		SaveState(dataDir, State{})
	}
	return nil
}

// AtRest is what this package keeps sealed the way the node list is (the
// WebDAV settings and the daily backups), opened: ReadAtRest before the way
// changes (store.SetEncryption), Write after it. Without that a new start-up
// password, or none, left them sealed with a key nobody has any more: the
// WebDAV settings read as empty and the backups could not be opened.
type AtRest struct {
	files []restFile
}

type restFile struct {
	path  string
	plain []byte
	mod   time.Time
}

// ReadAtRest opens them with the key there is now. A file that cannot be
// opened (sealed with an earlier password) is left out, and stays as it is.
func ReadAtRest(s *store.Store, dataDir string) *AtRest {
	paths := []string{webdavPath(dataDir)}
	for _, b := range List(dataDir) {
		paths = append(paths, filepath.Join(Dir(dataDir), b.Name))
	}
	k := &AtRest{}
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		plain, err := s.OpenAtRest(b)
		if err != nil {
			continue
		}
		k.files = append(k.files, restFile{path: p, plain: plain, mod: info.ModTime()})
	}
	return k
}

// Write seals them the way the node list is kept now. A daily backup keeps
// its date. It returns the first failure and goes on with the rest.
func (k *AtRest) Write(s *store.Store) error {
	var first error
	for _, f := range k.files {
		sealed, err := s.SealAtRest(f.plain)
		if err == nil {
			// beside the file first: a failed write must not cost the backup
			tmp := f.path + ".tmp"
			if err = os.WriteFile(tmp, sealed, 0o600); err == nil {
				err = os.Rename(tmp, f.path)
			}
			if err != nil {
				os.Remove(tmp)
			}
		}
		if err == nil {
			os.Chtimes(f.path, f.mod, f.mod)
		} else if first == nil {
			first = err
		}
	}
	return first
}

// LoadState says how the last upload went.
func LoadState(dataDir string) State {
	var st State
	if b, err := os.ReadFile(statePath(dataDir)); err == nil {
		json.Unmarshal(b, &st)
	}
	return st
}

// SaveState records an upload.
func SaveState(dataDir string, st State) {
	b, _ := json.Marshal(st)
	os.WriteFile(statePath(dataDir), b, 0o600)
}

// measured are the fields of a node, and updated those of a group, that
// change by themselves: what tests found (latency, speed, exit, unlock),
// traffic and detected countries; and what an update of a subscription notes
// about itself (when, how each link went, the traffic its server told). A
// new field of that kind belongs here: left out, every test or automatic
// update counts as a change of the data, and "back up after a change"
// uploads a copy each time (3.1.1: the exit lookup and the subscriptions'
// own updates did).
var (
	measured = []string{"latency", "latencyError", "latencyKind", "testedAt", "speed", "speedError", "speedReason", "speedAt",
		"exitIp", "exitCountry", "exitError", "exitAt", "exitFamily",
		"unlock", "unlockAt", "upload", "download", "country", "countryIp", "countrySource", "countryAt"}
	updated = []string{"updatedAt", "usage", "usageAt", "linkState", "updateError", "partial"}
)

// Hash sums what a backup holds, leaving out what changes by itself (test
// results, traffic, detected countries, the notes of subscription updates):
// an upload "after a change" skips a store that only has new test results.
func Hash(s *store.Store) string { return HashWith(s, nil) }

// HashWith is Hash for an app whose backups hold more than the store:
// extra is that part as it goes into the backup (NextBox for Android's own
// preferences), so that a change of it counts as a change too.
func HashWith(s *store.Store, extra []byte) string {
	raw, err := s.ExportData()
	if err != nil {
		return ""
	}
	var d map[string]any
	json.Unmarshal(raw, &d)
	strip := func(list any, keys []string) {
		items, _ := list.([]any)
		for _, it := range items {
			if m, ok := it.(map[string]any); ok {
				for _, k := range keys {
					delete(m, k)
				}
			}
		}
	}
	strip(d["profiles"], measured)
	strip(d["groups"], updated)
	set, _ := json.Marshal(s.Settings())
	b, _ := json.Marshal(d)
	h := sha256.New()
	h.Write(b)
	h.Write(set)
	h.Write(extra)
	return hex.EncodeToString(h.Sum(nil))
}

// AutoDue reports whether the automatic WebDAV backup should upload now,
// given the settings, the last upload and the store's hash; force is true
// for a daily backup (it uploads even without a change).
func AutoDue(c webdav.Config, st State, hash string) (due, force bool) {
	switch c.Auto {
	case webdav.AutoOnChange:
		return hash != st.Hash, false
	case webdav.AutoDaily:
		return time.Unix(st.Last, 0).Format("2006-01-02") != time.Now().Format("2006-01-02"), true
	}
	return false, false
}

// Delete removes a daily backup ("" removes all of them).
func Delete(dataDir, name string) error {
	if name == "" {
		for _, b := range List(dataDir) {
			if err := os.Remove(filepath.Join(Dir(dataDir), b.Name)); err != nil {
				return err
			}
		}
		return nil
	}
	if name != filepath.Base(name) || !strings.HasPrefix(name, "auto-") {
		return errors.New(i18n.T("不是有效的备份文件"))
	}
	return os.Remove(filepath.Join(Dir(dataDir), name))
}
