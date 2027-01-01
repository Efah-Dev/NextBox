package app

// Backups (导入 / 导出配置) and encryption of the node list on disk.
//
// A backup is the document NextBox for Android makes (see its nbcore.go
// Backup): {"app":"NextBox","version":…,"profiles":<profiles.json>,
// "settings":<settings.json>}, usually sealed with a password in the
// envelope of internal/vault. Version 2 adds "platform", so that settings
// that only make sense on one system (ports, TUN, autostart) stay there.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"nextbox/internal/backups"
	"nextbox/internal/config"
	"nextbox/internal/i18n"
	"nextbox/internal/store"
	"nextbox/internal/vault"
)

const backupPlatform = "windows"

type backupDoc struct {
	App      string          `json:"app"`
	Version  int             `json:"version"`
	Platform string          `json:"platform,omitempty"`
	Profiles json.RawMessage `json:"profiles,omitempty"`
	Settings json.RawMessage `json:"settings,omitempty"`
	// Android holds preferences of NextBox for Android (the apps that use
	// the VPN and the like). They mean nothing here but are kept, so that a
	// backup that went through this computer still has them.
	Android json.RawMessage `json:"android,omitempty"`
}

// androidPrefsPath is where the Android preferences of an imported backup
// are kept until the next export.
func (a *App) androidPrefsPath() string { return filepath.Join(a.dataDir(), "android.json") }

// The look of the app (外观), a part of its own: a backup takes it along by
// default, also to and from the other system.
var appearanceSettings = []string{
	"theme", "accentColor", "themeStyle", "accentColor2", "language", "lightLevel", "darkLevel", "themeScale", "recentColors",
	"nodeView", "trayItems", "trayScheme", "mica", "solidUI", // Windows only
	"glassLevel", "background", "backgroundOpacity", "backgroundBlur", // Windows only
	"hideServer", "hideRisk",
}

// Other settings that mean the same on every platform: everything else
// (ports, TUN, system proxy, autostart, window behaviour, logs) stays local
// when a backup comes from another system.
var portableSettings = []string{
	"remoteDns", "remoteDnsBackup", "directDns", "dnsOverrides", "fakeOverSubDns", "enableIpv6", "sniff",
	"stallMonitorOff", "stallQuiet", "stallNoRecover",
	"testUrl", "testTimeout", "testConcurrency", "testMode",
	"subUserAgent", "subUpdateByProxy", "subFetch", "subAutoUpdate", "subUpdateHours", "keepDuplicates",
	"countrySource", "autoCheckUpdate", "updateMode", "sortAfterTest",
	"speedTestUrl", "speedTestSeconds", "speedTestMb",
}

// Settings that make up the routing rules (分流规则).
var ruleSettings = []string{
	"routeMode", "blockAds", "adBlockSource", "rules", "scenes", "finalTarget", "schemes", "schemeId", "ruleSetMirror", "bypassResolve", "bypassDns",
	"routeView", "routeHideOff", // how the page looks
	"directRules", "proxyRules", "blockRules", // v1.2 and Android
}

// BackupOptions says what goes into a backup or is taken from one.
type BackupOptions struct {
	Nodes      bool   `json:"nodes"`      // groups, nodes, chain proxies, policy groups
	Rules      bool   `json:"rules"`      // routing rules
	Appearance bool   `json:"appearance"` // theme, colours, language (appearanceSettings)
	Settings   bool   `json:"settings"`   // the other settings
	Password   string `json:"password"`   // "" = not encrypted (export) / not given yet (import)
	// Import only: replace the current node list instead of adding to it.
	Replace bool `json:"replace"`
}

// backupBytes makes a backup document of the parts o asks for, sealed with
// o.Password when it has one.
func (a *App) backupBytes(o BackupOptions) ([]byte, error) {
	doc := backupDoc{App: "NextBox", Version: 2, Platform: backupPlatform}
	if o.Nodes {
		a.store.Flush()
		raw, err := a.store.ExportData()
		if err != nil {
			return nil, err
		}
		doc.Profiles = raw
	}
	if o.Rules || o.Appearance || o.Settings {
		raw, err := json.Marshal(a.store.Settings())
		if err != nil {
			return nil, err
		}
		if raw, err = keepParts(raw, o); err != nil {
			return nil, err
		}
		doc.Settings = raw
	}
	if o.Appearance || o.Settings {
		if b, err := os.ReadFile(a.androidPrefsPath()); err == nil && json.Valid(b) {
			doc.Android = b
		}
	}
	plain, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	if o.Password != "" {
		return vault.Encrypt(plain, o.Password)
	}
	return plain, nil
}

// BackupInfo describes a backup file before it is imported.
type BackupInfo struct {
	Encrypted    bool   `json:"encrypted"`
	NeedPassword bool   `json:"needPassword"` // encrypted and no password given yet
	Platform     string `json:"platform"`     // "windows", "android" or "" (unknown)
	Version      int    `json:"version"`
	HasNodes     bool   `json:"hasNodes"`
	HasRules     bool   `json:"hasRules"`
	HasSettings  bool   `json:"hasSettings"`
	// HasAppearance: the backup has the look of the app (backups made before
	// it was a part of its own have it with the other settings).
	HasAppearance bool              `json:"hasAppearance"`
	Summary       store.DataSummary `json:"summary"`
	Rules         int               `json:"rules"` // of every scheme
	Schemes       int               `json:"schemes"`
	// AndroidRules counts the rules by app, which only NextBox for Android
	// can use; they are kept anyway.
	AndroidRules int `json:"androidRules"`
}

// readBackup opens a backup (or a plain profiles.json).
func readBackup(path, password string) (backupDoc, bool, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return backupDoc{}, false, err
	}
	encrypted := false
	if env, ok := vault.Parse(b); ok {
		encrypted = true
		if env.KDF == vault.KDFWindows {
			return backupDoc{}, true, errors.New(i18n.T("这是本机加密保存的 profiles.json，不是备份文件：请在 NextBox 里用「导出配置」生成备份"))
		}
		if password == "" {
			return backupDoc{}, true, nil
		}
		plain, _, err := vault.Decrypt(env, password)
		if errors.Is(err, vault.ErrPassword) {
			return backupDoc{}, true, errors.New(i18n.T("密码错误"))
		}
		if err != nil {
			return backupDoc{}, true, err
		}
		b = plain
	}
	var doc backupDoc
	if err := json.Unmarshal(b, &doc); err != nil {
		return doc, encrypted, errors.New(i18n.T("不是有效的备份文件"))
	}
	if len(doc.Profiles) == 0 && len(doc.Settings) == 0 {
		// a bare profiles.json
		var probe struct {
			Profiles []json.RawMessage `json:"profiles"`
		}
		if json.Unmarshal(b, &probe) != nil || probe.Profiles == nil {
			return doc, encrypted, errors.New(i18n.T("不是有效的备份文件"))
		}
		doc = backupDoc{App: "NextBox", Profiles: b}
	}
	if doc.Platform == "" && doc.Version == 1 {
		doc.Platform = "android" // only the Android version wrote version 1
	}
	return doc, encrypted, nil
}

func (a *App) InspectBackup(path, password string) (BackupInfo, error) {
	doc, encrypted, err := readBackup(path, password)
	info := BackupInfo{Encrypted: encrypted}
	if err != nil {
		return info, err
	}
	if encrypted && password == "" {
		info.NeedPassword = true
		return info, nil
	}
	info.Platform, info.Version = doc.Platform, doc.Version
	if len(doc.Profiles) > 0 {
		sum, err := store.SummarizeData(doc.Profiles)
		if err != nil {
			return info, errors.New(i18n.T("备份里的节点数据已损坏"))
		}
		info.HasNodes, info.Summary = true, sum
	}
	if len(doc.Settings) > 0 {
		var keys map[string]json.RawMessage
		json.Unmarshal(doc.Settings, &keys)
		for k := range keys {
			switch settingsPart(k) {
			case "rules":
				info.HasRules = true
			case "appearance":
				info.HasAppearance = true
			default:
				info.HasSettings = true
			}
		}
		s := store.DefaultSettings()
		s.Rules = nil
		if json.Unmarshal(doc.Settings, &s) == nil {
			s.Normalize()
			info.Schemes = s.SchemeCount()
			for _, r := range s.AllRules() {
				switch {
				case r.IsStep():
				case r.Kind == "package":
					info.AndroidRules++
					info.Rules++
				default:
					info.Rules++
				}
			}
		}
	}
	return info, nil
}

func (a *App) ImportBackup(path string, o BackupOptions) (string, error) {
	doc, encrypted, err := readBackup(path, o.Password)
	if err != nil {
		return "", err
	}
	if encrypted && o.Password == "" {
		return "", errors.New(i18n.T("请输入备份密码"))
	}
	takeNodes := o.Nodes && len(doc.Profiles) > 0
	takeSettings := (o.Rules || o.Appearance || o.Settings) && len(doc.Settings) > 0
	if !takeNodes && !takeSettings {
		return "", errors.New(i18n.T("备份里没有选中的内容"))
	}
	// Everything that can be wrong with the backup is found before anything
	// of it is taken (3.1.1). Before, the node list went in first: a backup
	// whose settings could not be read answered "the settings are damaged"
	// with the list already replaced by the backup's, and the rules here
	// pointing at nodes that were gone.
	var sum store.DataSummary
	if takeNodes {
		if sum, err = store.SummarizeData(doc.Profiles); err != nil {
			return "", unchanged(errors.New(i18n.T("备份里的节点数据已损坏")))
		}
	}
	// The settings are read here and saved much further down, whole: nothing
	// else may save settings in between (it would be undone), so the lock of
	// the settings is held from the reading to the saving.
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	var keys []string
	var next store.Settings
	if takeSettings {
		cur := a.store.Settings()
		keys = importKeys(doc, o)
		if next, err = mergeSettings(cur, doc.Settings, keys, o.Rules); err != nil {
			return "", unchanged(err)
		}
		if next.RemoteDNSBackup != cur.RemoteDNSBackup {
			if err := config.CheckBackupDNS(next.RemoteDNSBackup); err != nil {
				return "", unchanged(err)
			}
		}
	}
	// And what is here is kept until all of it is in: a step that fails
	// after the first (a file that cannot be written) puts it back.
	snap, err := a.store.Snapshot()
	if err != nil {
		return "", unchanged(err)
	}
	undo := func(err error) (string, error) {
		if rerr := a.store.Restore(snap); rerr != nil {
			a.log(rerr.Error())
		}
		a.emitState()
		a.emitProfiles(a.store.CurrentGroupID())
		return "", unchanged(err)
	}
	var done []string // the parts taken besides the node list
	nodes := ""       // what happened to the node list
	var ids store.IDMap
	imported := false
	if takeNodes {
		m, err := a.store.ImportData(doc.Profiles, o.Replace)
		if err != nil {
			return undo(fmt.Errorf(i18n.T("导入节点失败: %w"), err))
		}
		ids, imported = m, true
		nodes = ids.Stats.Told(sum.Nodes + sum.Chains)
	}
	if takeSettings {
		store.RemapImported(&next, a.backupIDs(doc, ids, imported), ids,
			o.Rules && hasAny(keys, "rules", "scenes", "finalTarget", "schemes"), slices.Contains(keys, "trayHiddenGroups"), slices.Contains(keys, "dnsOverrides"))
		if o.Settings {
			legacyTestMode(&next, doc)
		}
		// A backup names the background picture and does not hold it: one
		// from another computer names a file that is not here. The picture
		// that is here stays then (none: no background), the rest of the
		// look is taken.
		if next.Background != "" {
			if _, err := os.Stat(filepath.Join(a.dataDir(), next.Background)); err != nil {
				next.Background = a.store.Settings().Background
			}
		}
		before := a.store.Settings()
		if err := a.saveSettingsLocked(next); err != nil {
			if sameJSON(before, a.store.Settings()) {
				return undo(err) // they were not taken
			}
			// taken and saved; what failed is bringing the running core to
			// them, which is no reason to take the backup out again
			a.log(err.Error())
		}
		if (o.Appearance || o.Settings) && len(doc.Android) > 0 && json.Valid(doc.Android) {
			os.WriteFile(a.androidPrefsPath(), doc.Android, 0o600)
		}
		if o.Rules {
			done = append(done, i18n.T("分流规则"))
		}
		if o.Appearance {
			done = append(done, i18n.T("外观"))
		}
		if o.Settings {
			done = append(done, i18n.T("设置"))
		}
	} else if imported {
		// only the node list: the routing here stays, and has to find its
		// policy groups and nodes again when the list under it was replaced
		if s := a.store.Settings(); store.RemapImported(&s, ids, ids, false, false, false) {
			if err := a.store.SaveSettings(s); err != nil {
				return undo(err)
			}
		}
	}
	a.store.Flush()
	a.emitState()
	a.emitProfiles(a.store.CurrentGroupID())
	go a.restartIfRunning()
	a.dropIncoming(path)
	msg := store.ImportMessage(nodes, done, ids.Stats)
	a.log(msg)
	return msg, nil
}

// unchanged is the error of an import that took nothing: it says so, since
// "failed" alone leaves the user wondering what of the backup is in now.
func unchanged(err error) error {
	return fmt.Errorf(i18n.T("没有导入，原来的节点和设置都没有改动: %w"), err)
}

// backupIDs says what the IDs of a backup mean here, for the rules taken
// from it: how its node list was imported, or, when it was not, which of its
// policy groups and nodes are here already (none for a backup without a node
// list: its rules then go to the selected node, as they always did).
func (a *App) backupIDs(doc backupDoc, ids store.IDMap, imported bool) store.IDMap {
	if imported || len(doc.Profiles) == 0 {
		return ids
	}
	m, _ := a.store.MatchData(doc.Profiles)
	return m
}

// hasAny reports whether list has one of keys.
func hasAny(list []string, keys ...string) bool {
	for _, k := range keys {
		if slices.Contains(list, k) {
			return true
		}
	}
	return false
}

// mergeSettings applies the given keys of an imported settings document (all
// of them for keys == nil, except the rules unless withRules).
func mergeSettings(cur store.Settings, imported json.RawMessage, keys []string, withRules bool) (store.Settings, error) {
	var in map[string]json.RawMessage
	if err := json.Unmarshal(imported, &in); err != nil {
		return cur, errors.New(i18n.T("备份里的设置已损坏"))
	}
	b, _ := json.Marshal(cur)
	var out map[string]json.RawMessage
	json.Unmarshal(b, &out)
	for k, v := range in {
		if keys != nil && !slices.Contains(keys, k) {
			continue
		}
		if keys == nil && !withRules && slices.Contains(ruleSettings, k) {
			continue
		}
		out[k] = v
	}
	// a backup from before 2.6 has the resolve choice under its old key
	if _, old := out["bypassDns"]; old {
		if _, cur := in["bypassResolve"]; !cur {
			if _, took := in["bypassDns"]; took {
				delete(out, "bypassResolve")
			}
		}
	}
	// levels of a backup made before the v2.1 scales are converted (see
	// store.Settings.ThemeScale)
	_, light := in["lightLevel"]
	_, dark := in["darkLevel"]
	if _, scale := in["themeScale"]; (light || dark) && !scale && (keys == nil || slices.Contains(keys, "lightLevel")) {
		out["themeScale"] = json.RawMessage("0")
	}
	if withRules {
		// rules from the backup replace the current ones
		if _, ok := in["rules"]; !ok {
			out["rules"] = json.RawMessage("[]")
		}
		// so does its last step (a backup without one: the selected node)
		if _, ok := in["finalTarget"]; !ok {
			out["finalTarget"] = json.RawMessage(`""`)
		}
		// and its schemes (a backup made before there were any has one)
		if _, ok := in["schemes"]; !ok {
			delete(out, "schemes")
			delete(out, "schemeId")
		}
	}
	b, _ = json.Marshal(out)
	next := store.DefaultSettings()
	if err := json.Unmarshal(b, &next); err != nil {
		return cur, errors.New(i18n.T("备份里的设置已损坏"))
	}
	return next, nil
}

// legacyTestMode takes the speed test method of an Android backup made
// before it was a shared setting (the "latencyMode" of its preferences).
func legacyTestMode(s *store.Settings, doc backupDoc) {
	var in map[string]json.RawMessage
	json.Unmarshal(doc.Settings, &in)
	if _, ok := in["testMode"]; ok {
		return
	}
	var prefs struct {
		LatencyMode string `json:"latencyMode"`
	}
	if json.Unmarshal(doc.Android, &prefs) == nil && (prefs.LatencyMode == store.TestTCP || prefs.LatencyMode == store.TestURL) {
		s.TestMode = prefs.LatencyMode
	}
}

// ---------------------------------------------------------------- at rest

// SetEncryption changes how the node list is kept on disk: "" (plain),
// "windows" (bound to this Windows account) or "password".
func (a *App) SetEncryption(mode, password string) error {
	// the WebDAV settings and the daily backups are kept the way the node
	// list is: they follow it to the new way
	kept := backups.ReadAtRest(a.store, a.dataDir())
	if err := a.store.SetEncryption(mode, password); err != nil {
		return err
	}
	if err := kept.Write(a.store); err != nil {
		a.log(i18n.T("备份没能按新的方式保存: ") + err.Error())
	}
	switch mode {
	case store.EncryptWindows:
		a.log(i18n.T("节点和订阅已改为加密保存（跟随 Windows 账户）"))
	case store.EncryptPassword:
		a.log(i18n.T("节点和订阅已改为加密保存（启动密码）"))
	default:
		a.log(i18n.T("节点和订阅已改为明文保存"))
	}
	a.emitState()
	return nil
}

// Unlock opens a node list kept with a start-up password.
func (a *App) Unlock(password string) error {
	if err := a.store.Unlock(password); err != nil {
		return err
	}
	a.log(i18n.T("已解锁"))
	a.emitState()
	a.emitProfiles(a.store.CurrentGroupID())
	s := a.store.Settings()
	switch {
	case a.autoStarted && s.AutoStartConnect && !a.hasTarget():
		a.recordAutoStart("noNode", "")
	case a.autoStarted && s.AutoStartConnect:
		a.recordAutoStart("started", "")
		go a.autoConnect()
	case s.ConnectOnStart && a.hasTarget():
		go a.autoConnect()
	}
	return nil
}

// settingsPart names the part of a backup a settings key belongs to:
// "rules", "appearance" or "settings" (the other settings).
func settingsPart(key string) string {
	switch {
	case slices.Contains(ruleSettings, key):
		return "rules"
	case slices.Contains(appearanceSettings, key):
		return "appearance"
	}
	return "settings"
}

// keepParts keeps the settings keys of the parts o asks for.
func keepParts(raw []byte, o BackupOptions) ([]byte, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	want := map[string]bool{"rules": o.Rules, "appearance": o.Appearance, "settings": o.Settings}
	for k := range m {
		if !want[settingsPart(k)] {
			delete(m, k)
		}
	}
	return json.Marshal(m)
}

// importKeys lists the settings keys of a backup to apply for the parts o
// asks for. From the other system only what means the same here is taken:
// the routing mode stays the home page's choice, and how the rules page
// looks there (its view, steps that are off hidden) is not this page's look.
func importKeys(doc backupDoc, o BackupOptions) []string {
	var in map[string]json.RawMessage
	json.Unmarshal(doc.Settings, &in)
	same := doc.Platform == backupPlatform
	keys := []string{} // not nil: mergeSettings takes nil for "everything"
	for k := range in {
		switch settingsPart(k) {
		case "rules":
			if o.Rules && (same || (k != "routeMode" && k != "routeView" && k != "routeHideOff")) {
				keys = append(keys, k)
			}
		case "appearance":
			if o.Appearance {
				keys = append(keys, k)
			}
		default:
			if o.Settings && (same || slices.Contains(portableSettings, k)) {
				keys = append(keys, k)
			}
		}
	}
	return keys
}

// ExportBackupTo writes the backup to path, which the interface asked the
// user for (the core process has no dialogs), and returns the path written.
func (a *App) ExportBackupTo(path string, o BackupOptions) (string, error) {
	if !o.Nodes && !o.Rules && !o.Appearance && !o.Settings {
		return "", errors.New(i18n.T("请至少选择一项内容"))
	}
	if strings.TrimSpace(path) == "" {
		return "", errors.New(i18n.T("请选择保存位置"))
	}
	out, err := a.backupBytes(o)
	if err != nil {
		return "", err
	}
	if !strings.HasSuffix(strings.ToLower(path), ".json") {
		path += ".json"
	}
	if err := os.WriteFile(path, out, 0o600); err != nil {
		return "", err
	}
	a.log(i18n.T("已导出配置: ") + path)
	return path, nil
}
