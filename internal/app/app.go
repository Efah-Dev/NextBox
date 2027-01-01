package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"nextbox/internal/autotest"
	"nextbox/internal/clash"
	"nextbox/internal/geo"
	"nextbox/internal/i18n"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	goruntime "runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"nextbox/internal/config"
	"nextbox/internal/core"
	"nextbox/internal/logfile"
	"nextbox/internal/stall"
	"nextbox/internal/store"
	"nextbox/internal/sys"
)

// App is NextBox without its window. Every exported method can be called by
// the interface, over the pipe (internal/ipc; ui/qml/Api.qml lists them).
type App struct {
	ctx     context.Context
	baseDir string
	store   *store.Store
	logs    *logBuffer
	lookups config.LookupWatch // node names the core could not look up (nodedns.go)
	upd     selfUpdate         // updating NextBox itself (selfupdate.go)
	crashMu sync.Mutex
	crash   *CrashReport // a serious error the interface has not shown yet (crash.go)

	// when the user was last told that the node does not get to the remote DNS (unix seconds, nodedns.go)
	dnsDownTold atomic.Int64
	ovDownTold  sync.Map // server of a DNS override → when its silence was last told (unix seconds)

	// settingsMu serialises saving the settings, with all that follows a save
	// (saveSettingsLocked). Taken before opMu, never while holding it.
	settingsMu sync.Mutex

	opMu      sync.Mutex // serialises connect / disconnect / restart
	ruleSetMu sync.Mutex // serialises writes to the rule-set directory
	geoMu     sync.Mutex // one server-country lookup at a time

	mu            sync.Mutex // guards the fields below
	proc          *core.Process
	runningID     int64
	loaded        map[int64]loadedNode // nodes in the running core, by profile id
	used          map[int64]usedNode   // how each of them connected when the core started (inuse.go)
	nodeTags      map[int64]string     // outbound tags of every node in the running core
	policyTags    map[int64]string     // outbound tags of the policy groups in the running core
	pinFails      map[int64]int        // failed tests in a row of the members users fixed, by policy group
	quietStart    bool                 // the next start skips the tests at the start (restartQuietly)
	routeRules    []store.Rule         // Settings.Rules the running core was started with (see GetConnections)
	startedAt     time.Time
	sysProxyAddr  string
	stopTraffic   context.CancelFunc
	autoTest      *autotest.Clock // tests the automatic policy groups of the running core
	testCancel    context.CancelFunc
	speedTest     bool // the test that runs is a download test
	tunActive     bool
	exit          ExitInfo // see exit.go
	exitMu        sync.Mutex
	probe         *config.Probe           // the exit check's way into the running core
	asnCache      map[string]cachedASN    // see exit.go
	clashExtras   map[int64]*clash.Extras // the last Clash parts of each subscription, see clash.go
	holdRestart   int                     // > 0: restarts for changed routing wait (updateSubscriptions)
	heldRestart   bool                    // one waited
	heldUsed      bool                    // … and it was said that a node in use changed (reconnectIfUsed)
	startedCore   string                  // coreKey of the settings the running core was started with
	autoStarted   bool                    // started by Windows (--minimized)
	reconnect     bool                    // restarted while connected: connect again (Restart)
	firstShow     sync.Once               // the window shows once its page is drawn (window.go)
	autoStartAt   int64                   // when, as recorded in autostart.json
	autoLogMu     sync.Mutex
	fileLog       atomic.Pointer[logfile.Writer] // nil while file logging is off
	serviceOK     atomic.Bool                    // the service was usable when last asked (GetServiceInfo)
	hotkeys       *sys.Hotkeys                   // see hotkeys.go
	runningPolicy int64                          // the policy group the connection uses (policyuse.go)
	remoteDNS     remoteDNSOwner                 // whose DNS is the remote one of the running config (policyuse.go)
	// the duplicate nodes the last update of each group left out, by group
	// ID; 0 is the last of any group (nodes.go, GetDeduped)
	deduped map[int64]*store.Deduped
	// rule-sets (support.go): why the last download of each failed, by tag,
	// and the ones the running core was started without
	ruleSetWhy     map[string]string
	ruleSetFailed  map[string]time.Time
	ruleSetsUnused []config.MissingRuleSet

	// connecting by itself (autoconnect.go)
	connecting atomic.Int32   // connects being made now
	opening    atomic.Bool    // a connect for a second start of NextBox is on its way (Opened)
	uiUp       atomic.Bool    // an interface is connected and has drawn its page
	autoFail   *ConnectFailed // why the last connect NextBox made by itself failed; nil when it did not
	autoTold   bool           // an interface that was up has been told of autoFail

	// shell is the interface in front of the App (shell.go); headless: the
	// App runs as the core process, without a window of its own (core.go)
	shell    Shell
	headless bool

	tray trayState

	stall     *stall.Monitor // notices a connection that passes nothing (stall.go)
	debugAddr string         // the running core's debug pages, "" when it has none (under mu)
}

func NewApp() *App {
	exe, err := os.Executable()
	base := "."
	if err == nil {
		base = filepath.Dir(exe)
	}
	return &App{baseDir: base, logs: newLogBuffer(2000)}
}

func (a *App) dataDir() string    { return filepath.Join(a.baseDir, "config") }
func (a *App) runDir() string     { return filepath.Join(a.dataDir(), "run") }
func (a *App) cacheDir() string   { return filepath.Join(a.dataDir(), "cache") } // latency tests
func (a *App) ruleSetDir() string { return filepath.Join(a.dataDir(), "rule-set") }
func (a *App) logDir() string     { return filepath.Join(a.dataDir(), "logs") }
func (a *App) corePath() string   { return filepath.Join(a.baseDir, "core", sys.CoreBinaryName()) }

// ---------------------------------------------------------------- lifecycle

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	st, err := store.Open(a.dataDir())
	if err != nil {
		a.shell.Fatal(i18n.T("读取配置失败: ") + err.Error())
		st, _ = store.Open(filepath.Join(os.TempDir(), "NextBox"))
	}
	a.store = st
	a.armCrashOutput()
	a.afterUpdate()
	// sorting by region: the detected country, else the one the name says
	st.SetRegionFunc(func(p store.Profile) string {
		if p.Country != "" {
			return p.Country
		}
		return geo.Guess(p.Name)
	})
	s := st.Settings()
	i18n.SetLang(s.Language)
	a.startStallMonitor(s)
	a.logs.sink = func(line string) {
		if w := a.fileLog.Load(); w != nil {
			w.WriteLine(line)
		}
		a.stall.Log(line)
	}
	// also prunes files older than the retention period
	a.applyLogFile(store.Settings{}, s)
	a.startTray()
	a.startHotkeys()
	a.logs.onFlush = func(b LogBatch) { a.emit("logs", b) }

	a.clearLeftoverProxy(s)
	a.removeLeftovers()

	a.log("NextBox " + Version + i18n.T(" 已启动"))
	if _, err := os.Stat(a.corePath()); err != nil {
		a.log(i18n.T("未找到内核: ") + a.corePath())
	}
	// Get the rule-sets ready in the background; a failure (no network, a
	// timeout) is only logged, connecting simply skips the affected rules.
	go a.ensureRuleSets()
	go func() { a.GetServiceInfo(); a.emitState() }()
	go a.backgroundLoop(ctx)
	go a.watchWake(ctx)
	go a.backupLoop(ctx)
	os.RemoveAll(a.incomingDir()) // left by an import that was not finished
	sys.OnSessionEnd(a.onSessionEnd)
	switch {
	case a.autoStarted && st.Locked():
		// the start-up password is needed before anything else
		a.autoStartFailed("locked", "")
	case a.autoStarted && s.AutoStartConnect && !a.hasTarget():
		a.autoStartFailed("noNode", "")
	case a.autoStarted && s.AutoStartConnect:
		a.recordAutoStart("started", "")
		go a.autoConnect()
	case a.autoStarted:
		a.recordAutoStart("started", "")
	case a.reconnect, s.ConnectOnStart && a.hasTarget():
		go a.autoConnect()
	}
	if !a.autoStarted {
		go a.checkMissedAutoStart()
		if !a.headless {
			go a.showAnyway()
		}
	}
}

// autoConnect connects at start-up (连接 on start, or after a start by
// Windows); a failure after a start by Windows shows the window, one after a
// start by the user reaches the interface (connectByItself). Right after
// Windows started, the network or the TUN driver may not be ready yet: a
// start by Windows tries twice more before giving up.
func (a *App) autoConnect() {
	if !a.autoStarted {
		a.connectByItself()
		return
	}
	// (not Connect: nothing asks for administrator rights when nobody is there to answer)
	a.forgetAutoFail()
	err := a.connect()
	for _, wait := range []time.Duration{5 * time.Second, 15 * time.Second} {
		if err == nil || a.isRunning() {
			break
		}
		a.log(fmt.Sprintf(i18n.T("开机自启后自动连接失败，%d 秒后重试: %s"), int(wait.Seconds()), err))
		time.Sleep(wait)
		if a.isRunning() { // connected by hand meanwhile
			err = nil
			break
		}
		err = a.connect()
	}
	if err != nil {
		a.autoStartFailed("failed", err.Error())
		return
	}
	a.recordAutoStart("connected", "")
}

func (a *App) shutdown(ctx context.Context) {
	a.opMu.Lock()
	defer a.opMu.Unlock()
	a.mu.Lock()
	if a.testCancel != nil {
		a.testCancel()
	}
	a.mu.Unlock()
	a.stopLocked()
	if a.store != nil {
		a.store.Flush()
	}
	a.stopTray()
	if w := a.fileLog.Load(); w != nil {
		w.Close()
	}
}

// proxyModeLocked reports how traffic is captured: "tun", "system" or "".
func (a *App) proxyModeLocked() string {
	switch {
	case a.proc == nil:
		return ""
	case a.tunActive:
		return "tun"
	case a.sysProxyAddr != "":
		return "system"
	}
	return ""
}

func (a *App) log(line string) {
	a.logs.Append(time.Now().Format("15:04:05") + " [GUI] " + line)
}

// ---------------------------------------------------------------- state

type StateInfo struct {
	Version    string `json:"version"`
	Running    bool   `json:"running"`
	RunningID  int64  `json:"runningId"`
	SelectedID int64  `json:"selectedId"`
	// SelectedPolicy is the policy group the connection uses instead of the
	// node SelectedID (0 = the node); RunningID is then its member in use.
	SelectedPolicy int64 `json:"selectedPolicy"`
	CurrentGroupID int64 `json:"currentGroupId"`
	StartedAt      int64 `json:"startedAt"`
	Testing        bool  `json:"testing"`
	// SpeedTesting: the test that runs is a download test (Testing is set for both kinds)
	SpeedTesting bool   `json:"speedTesting"`
	ProxyMode    string `json:"proxyMode"` // "", "system" or "tun"
	Elevated     bool   `json:"elevated"`
	// ServiceReady: the NextBox service can run TUN mode (see servicemode.go)
	ServiceReady bool           `json:"serviceReady"`
	CoreFound    bool           `json:"coreFound"`
	CorePath     string         `json:"corePath"`
	DataDir      string         `json:"dataDir"`
	Settings     store.Settings `json:"settings"`
	Groups       []store.Group  `json:"groups"`
	Locked       bool           `json:"locked"`     // the node list waits for its password
	Encryption   string         `json:"encryption"` // store.Encrypt*
	// MicaSupported: Windows draws Mica behind the window (Settings.Mica)
	MicaSupported bool `json:"micaSupported"`
	// AutoConnectFailed: NextBox tried to connect by itself (打开时自动连接)
	// and could not; nil once a connect worked or the user disconnected. The
	// same as the event "auto-connect-failed" carries.
	AutoConnectFailed *ConnectFailed `json:"autoConnectFailed,omitempty"`
	// RuleSetsUnused: the rule-sets the core was started without at the last
	// connect, because their files are missing or are no rule-sets (the rules
	// that use them match less, or nothing); absent after a clean connect.
	// The event "rulesets-unused" carries the same list as {"items": […]}.
	RuleSetsUnused []config.MissingRuleSet `json:"ruleSetsUnused,omitempty"`
	// Schemes are the routing schemes with their names (Settings.Schemes has
	// the tables); SchemesMixed as SchemesInfo.Mixed.
	Schemes      []store.SchemeInfo `json:"schemes"`
	SchemesMixed int                `json:"schemesMixed"`
}

func (a *App) GetState() StateInfo {
	a.mu.Lock()
	running := a.proc != nil
	info := StateInfo{
		Running:           running,
		RunningID:         a.runningID,
		Testing:           a.testCancel != nil,
		SpeedTesting:      a.testCancel != nil && a.speedTest,
		AutoConnectFailed: a.autoFail,
		RuleSetsUnused:    a.ruleSetsUnused,
	}
	if running {
		info.StartedAt = a.startedAt.UnixMilli()
		info.ProxyMode = a.proxyModeLocked()
	}
	a.mu.Unlock()
	_, err := os.Stat(a.corePath())
	info.Version = Version
	info.SelectedID = a.store.SelectedID()
	info.SelectedPolicy = a.store.SelectedPolicy()
	info.CurrentGroupID = a.store.CurrentGroupID()
	info.Elevated = sys.IsElevated()
	info.ServiceReady = a.serviceOK.Load()
	info.CoreFound = err == nil
	info.CorePath = a.corePath()
	info.DataDir = a.dataDir()
	info.Settings = a.store.Settings()
	info.Groups = a.store.Groups()
	sch := a.Schemes()
	info.Schemes, info.SchemesMixed = sch.List, sch.Mixed
	info.Locked = a.store.Locked()
	info.Encryption = a.store.Encryption()
	info.MicaSupported = micaSupported()
	return info
}

func (a *App) emitState() {
	a.emit("state", a.GetState())
	a.refreshTray()
}

func (a *App) emitError(msg string) { a.notice(msg, "error") }

func (a *App) emitProfiles(groupID int64) {
	a.emit("profiles", groupID)
	a.refreshTray()
}

// ---------------------------------------------------------------- settings

// SaveSettings saves the settings as the interface edited them. Rules that
// name a site category or an IP region which does not exist are refused,
// with the name (config.CheckRuleNames).
//
// It replaces every setting with what the caller has, so a caller whose copy
// is a moment old undoes what was saved since: the interface uses
// PatchSettings.
func (a *App) SaveSettings(s store.Settings) error {
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	// The interface edits the table in use and never the list of schemes
	// (schemes.go). Settings it kept from before another scheme came into
	// use hold that scheme's table: its rules must not land in this one.
	cur := a.store.Settings()
	if s.SchemeID != cur.SchemeID {
		s.Rules, s.Scenes, s.FinalTarget = cur.Rules, cur.Scenes, cur.FinalTarget
	}
	s.Schemes, s.SchemeID = cur.Schemes, cur.SchemeID
	if err := config.CheckRuleNames(cur, s); err != nil {
		return err
	}
	return a.saveSettingsLocked(s)
}

// PatchSettings changes the settings named in changes (by their JSON names,
// each with its new value) and leaves every other one as it is stored now.
// Two changes made right after each other both stay, whatever the caller
// knew of the first when it sent the second: nothing is sent back that was
// not changed. Rules are checked as SaveSettings checks them.
//
// "schemeId" is never changed here (UseScheme does that). Sent along with
// "rules", "scenes" or "finalTarget", it says which scheme's table they are:
// when another scheme is in use by now, they are left out.
func (a *App) PatchSettings(changes map[string]json.RawMessage) error {
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	cur := a.store.Settings()
	next, err := patchSettings(cur, changes)
	if err != nil {
		return err
	}
	if err := config.CheckRuleNames(cur, next); err != nil {
		return err
	}
	return a.saveSettingsLocked(next)
}

// settingNames are the JSON names of the settings.
var settingNames = func() map[string]bool {
	names := map[string]bool{}
	t := reflect.TypeOf(store.Settings{})
	for i := 0; i < t.NumField(); i++ {
		if name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ","); name != "" && name != "-" {
			names[name] = true
		}
	}
	return names
}()

// patchSettings is cur with the values of changes. A name that is no
// setting is an error, not skipped: the change would be lost without a word.
func patchSettings(cur store.Settings, changes map[string]json.RawMessage) (store.Settings, error) {
	b, err := json.Marshal(cur)
	if err != nil {
		return cur, err
	}
	all := map[string]json.RawMessage{}
	if err := json.Unmarshal(b, &all); err != nil {
		return cur, err
	}
	// the table of a scheme that is not in use any more (see SaveSettings)
	otherScheme := false
	if raw, ok := changes["schemeId"]; ok {
		var id int64
		otherScheme = json.Unmarshal(raw, &id) != nil || id != cur.SchemeID
	}
	for name, value := range changes {
		switch {
		case !settingNames[name]:
			return cur, fmt.Errorf("unknown setting %q", name)
		case strings.TrimSpace(string(value)) == "null":
			// (taken, it would quietly put the setting back to its default)
			return cur, fmt.Errorf("setting %q has no value", name)
		case name == "schemes" || name == "schemeId":
		case otherScheme && (name == "rules" || name == "scenes" || name == "finalTarget"):
		default:
			all[name] = value
		}
	}
	if b, err = json.Marshal(all); err != nil {
		return cur, err
	}
	// (into an empty one: a setting that is left out of the JSON when it has
	// no value must not keep the value of before)
	var next store.Settings
	if err := json.Unmarshal(b, &next); err != nil {
		return cur, err
	}
	return next, nil
}

// changeSettings is how NextBox itself changes settings (a hotkey, the tray,
// a scheme, a policy group that goes): fn gets the settings as they are
// stored now and changes them, and the result is saved, all under
// settingsMu. Reading the settings first and saving them whole later, as
// these callers did, waited behind a save that was restarting the core and
// then undid whatever was saved meanwhile. errNoChange from fn: nothing is
// saved.
func (a *App) changeSettings(fn func(s *store.Settings) error) error {
	a.settingsMu.Lock()
	defer a.settingsMu.Unlock()
	s := a.store.Settings()
	if err := fn(&s); err != nil {
		if errors.Is(err, errNoChange) {
			return nil
		}
		return err
	}
	return a.saveSettingsLocked(s)
}

var errNoChange = errors.New("no change")

// saveSettingsLocked saves the settings and has everything follow them: the
// start entry, the log file, the hotkeys, and a running core (restarted when
// a setting it depends on changed). settingsMu is held by the caller until
// all of that is done: a second save that came in meanwhile starts from what
// this one stored and finds the core this one left, so the file, the
// interface and the core cannot end up saying different things.
func (a *App) saveSettingsLocked(s store.Settings) error {
	old := a.store.Settings()
	if s.RemoteDNSBackup != old.RemoteDNSBackup {
		if err := config.CheckBackupDNS(s.RemoteDNSBackup); err != nil {
			return err
		}
	}
	if err := a.store.SaveSettings(s); err != nil {
		return err
	}
	s = a.store.Settings()
	if old.AutoStart != s.AutoStart || (s.AutoStart && old.TunEnabled != s.TunEnabled) {
		a.applyAutoStart(s)
	}
	i18n.SetLang(s.Language)
	a.applyLogFile(old, s)
	a.stall.Configure(!s.StallMonitorOff, !s.StallQuiet, !s.StallNoRecover)
	if !sameJSON(old.Hotkeys, s.Hotkeys) {
		a.applyHotkeys(s)
	}
	if old.CountrySource != s.CountrySource {
		go a.locateServers(nil, false)
	}
	if !sameJSON(config.RequiredRuleSets(old), config.RequiredRuleSets(s)) {
		go func() {
			a.ensureRuleSets() // for the rule tester, and a faster connect
			// a new ad-blocking list: the core started with the built-in one
			// until the list was downloaded
			if old.AdBlockSource != s.AdBlockSource && s.AdBlockSource != "" {
				a.restartIfRunning()
			}
		}()
	}
	defer a.emitState()
	// a system proxy that is set and should not be (not connected, switched
	// off, or under TUN): Windows refused to let go of it earlier, and any
	// save tries again
	a.mu.Lock()
	stuck := a.sysProxyAddr != "" && (a.proc == nil || !s.SystemProxy || s.TunEnabled)
	a.mu.Unlock()
	if sameJSON(coreSettings(old), coreSettings(s)) && old.SystemProxy == s.SystemProxy && !stuck {
		return nil
	}
	return a.followSettings()
}

// coreKey is the settings a core depends on, as one text: what a running
// core was started with is compared with what is stored now by it.
func coreKey(s store.Settings) string {
	b, _ := json.Marshal(coreSettings(s))
	return string(b)
}

// followSettings brings the core, and the system proxy, to the settings
// that are stored now. It waits for a connect, restart or disconnect that
// is under way (opMu) and then looks at what the core was really started
// with: while a connect is starting the core there is none yet, and a save
// that only asked "is one running" was stored and never applied (the
// settings said one port, the core listened on another).
func (a *App) followSettings() error {
	a.opMu.Lock()
	defer a.opMu.Unlock()
	a.mu.Lock()
	running, started := a.proc != nil, a.startedCore
	a.mu.Unlock()
	if !running {
		a.applySystemProxy(store.Settings{}, false) // one left from before, if any
		return nil
	}
	s := a.store.Settings()
	if started != "" && started != coreKey(s) {
		a.forgetAutoFail()
		return a.connectLocked()
	}
	want := s.SystemProxy && !s.TunEnabled
	a.mu.Lock()
	have := a.sysProxyAddr
	a.mu.Unlock()
	if want == (have != "") && (!want || have == proxyAddr(s)) {
		return nil
	}
	err := a.applySystemProxy(s, want)
	if err != nil && !s.SystemProxy {
		// Switched off, and Windows did not let go: the proxy is still
		// NextBox's. The switch goes back on, which is the truth, and
		// switching it off again tries again. (Saved as off, nothing would:
		// off to off is no change.)
		s.SystemProxy = true
		if serr := a.store.SaveSettings(s); serr != nil {
			a.log(serr.Error())
		}
	}
	return err
}

// uiOnlySettings are the settings that do not reach the sing-box config:
// saving a change to one of them leaves a running core alone. Every field of
// store.Settings is named here or in coreSettingFields (a test checks it), so
// that a new setting cannot restart the core, and drop every connection,
// just because nobody listed it.
var uiOnlySettings = []string{
	// appearance
	"Theme", "AccentColor", "ThemeStyle", "AccentColor2", "LightLevel", "DarkLevel", "ThemeScale", "RecentColors",
	"Language", "Mica", "SolidUI", "Background", "BackgroundOpacity", "BackgroundBlur", "NodeView", "RouteView", "RouteHideOff", "HideRisk", "HideServer",
	// starting, the window and the tray
	"AutoStart", "AutoStartConnect", "AutoStartShow", "ConnectOnStart", "CloseToTray", "Hotkeys",
	"TrayItems", "TrayScheme", "TrayHiddenGroups", "TrayNodesFolded",
	// applied without a restart (SaveSettings)
	"SystemProxy",
	// tests, subscriptions, updates, backups, logs
	"TestURL", "TestURLScheme", "TestTimeout", "TestConcurrency", "TestMode", "SortAfterTest",
	"SpeedTestURL", "SpeedTestSeconds", "SpeedTestMB", "ExitFamily",
	// read by NextBox for Android only
	"LocalPort",
	"SubUserAgent", "SubUpdateByProxy", "SubFetch", "SubAutoUpdate", "SubUpdateHours", "KeepDuplicates",
	"AutoCheckUpdate", "UpdateMode", "UpdateIgnored", "NoLocalBackup", "DupPoliciesAsked",
	"LogToFile", "LogFileMaxMB", "LogKeepDays", "LogViewLimit",
	"CountrySource", "CountryNoticeShown", "RuleTipShown", "ServiceTipShown", "GlassLevel",
	"StallMonitorOff", "StallQuiet", "StallNoRecover",
	// the list of routing schemes: the table in use is Rules, Scenes and
	// FinalTarget, which the core does depend on
	"Schemes", "SchemeID",
	// NextBox for Android only
	"NoResetOnNetwork", "NoResetOnWake",
	// versions of defaults, and values read once when converting old settings
	"DNSScheme", "DefaultsScheme", "LegacyResolveDNS",
}

// coreSettingFields are the settings a running core depends on.
var coreSettingFields = []string{
	"ListenAddress", "MixedPort", "AllowLAN",
	"TunEnabled", "TunStack", "TunStrictRoute", "TunMTU", "TunFakeIP", "FakeIPExclude", "TunExclude",
	"RouteMode", "BlockAds", "AdBlockSource", "Rules", "Scenes", "FinalTarget",
	"DirectRules", "ProxyRules", "BlockRules", "RuleSetMirror",
	"ResolveDNS", "RemoteDNS", "RemoteDNSBackup", "DirectDNS", "DNSOverrides", "FakeOverSubDNS", "EnableIPv6", "Sniff", "LogLevel", "FindProcess",
}

// coreSettings keeps only the fields that end up in the sing-box config.
func coreSettings(s store.Settings) store.Settings {
	v := reflect.ValueOf(&s).Elem()
	for _, name := range uiOnlySettings {
		v.FieldByName(name).SetZero()
	}
	return s
}

// ---------------------------------------------------------------- misc

// RestartAsAdmin starts an elevated instance and exits this one, like
// nekoray. It must really quit: with close-to-tray on, a plain Quit would only
// hide the window, and the new instance would hand over to this one.
func (a *App) RestartAsAdmin() error {
	if err := sys.RestartAsAdmin(); err != nil {
		return err
	}
	go func() {
		time.Sleep(200 * time.Millisecond)
		a.Quit()
	}()
	return nil
}

func (a *App) OpenDataDir() error {
	dir := a.dataDir()
	if goruntime.GOOS == "windows" {
		return exec.Command("explorer", dir).Start()
	}
	return exec.Command("xdg-open", dir).Start()
}

func (a *App) OpenCoreDir() error {
	dir := filepath.Dir(a.corePath())
	os.MkdirAll(dir, 0o755)
	if goruntime.GOOS == "windows" {
		return exec.Command("explorer", dir).Start()
	}
	return exec.Command("xdg-open", dir).Start()
}

func (a *App) OpenURL(url string) { a.shell.OpenURL(url) }

// Quit exits the application (tray menu, or the close button when
// close-to-tray is off).
func (a *App) Quit() { a.shell.Quit() }

// ShowWindow brings the window back from the tray.
func (a *App) ShowWindow() {
	a.emit("window-visible", true)
	a.showRestored()
	a.shell.Raise()
}

// skipNote logs why entries were skipped during an import and returns a
// short suffix for the result message.
func (a *App) skipNote(skipped []string) string {
	if len(skipped) == 0 {
		return ""
	}
	for i, reason := range skipped {
		if i == 20 {
			a.log(fmt.Sprintf(i18n.T("……另有 %d 条被跳过"), len(skipped)-20))
			break
		}
		a.log(i18n.T("已跳过 ") + reason)
	}
	// the whole list, by reason, for the window: its message gets a button
	// that shows which nodes were left out and why
	a.emit("import-skipped", store.SummariseSkipped(skipped))
	return fmt.Sprintf(i18n.T("，%d 个未导入"), len(skipped))
}
