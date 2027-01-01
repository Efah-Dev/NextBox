package app

// Running the core: connecting, switching nodes without a restart,
// watching the process and the system proxy.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"nextbox/internal/i18n"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"nextbox/internal/config"
	"nextbox/internal/core"
	"nextbox/internal/service"
	"nextbox/internal/store"
	"nextbox/internal/sys"
)

// loadedNode is a node the running core was started with: its outbound tag,
// and the outbound it had then, to notice later edits.
type loadedNode struct {
	tag      string
	outbound string
}

// maxSwitchable caps how many nodes of the group are loaded into the core.
const maxSwitchable = 200

// outboundKey identifies what a node connects with, to notice edits. For a
// chain proxy that is the outbounds of its members, in order.
func (a *App) outboundKey(p store.Profile) string {
	v := any(p.Outbound)
	if p.IsChain() {
		hops := make([]any, 0, len(p.Chain))
		for _, m := range a.store.Members(p) {
			hops = append(hops, m.Outbound)
		}
		v = hops
	} else if p.Front != 0 || p.Landing != 0 {
		// with the nodes its group dials it through and out of
		hops := []any{p.Outbound}
		for _, m := range a.store.ProfilesByIDs([]int64{p.Front, p.Landing}) {
			hops = append(hops, m.ID, m.Outbound)
		}
		v = hops
	}
	b, _ := json.Marshal(v) // map keys are sorted, so this is stable
	return string(b)
}

// ---------------------------------------------------------------- core control

func (a *App) Connect() error {
	// what a connect NextBox made by itself said no longer holds: this one
	// has an answer of its own
	a.forgetAutoFail()
	a.refreshService()
	return a.connect()
}

// serviceAutoRefresh: a test switches it off (no test may raise an
// administrator prompt).
var serviceAutoRefresh = true

// refreshService brings an installed service up to this version before a
// connect the user asked for in TUN mode: one administrator prompt, in place
// of a refusal that sends the user to the settings. (3.1.1: a service whose
// core is another one than this program's is no longer used, since it would
// run the old core — after NextBox was updated by replacing its files, or
// when the prompt after an update was declined.) Declined or failed, the
// connect says why, as before. Not while connected, and not for a connect
// NextBox makes by itself.
func (a *App) refreshService() {
	if !serviceAutoRefresh || sys.IsElevated() || a.isRunning() || !a.store.Settings().TunEnabled {
		return
	}
	if info := a.GetServiceInfo(); info.Installed && info.CanInstall && info.Problem == "outdated" {
		a.log(i18n.T("正在更新 NextBox 服务"))
		if _, err := a.InstallService(); err != nil {
			a.log(i18n.T("更新服务失败: ") + err.Error())
		}
	}
}

// connect is Connect for the callers that say themselves how it went
// (connectByItself).
func (a *App) connect() error {
	a.connecting.Add(1)
	defer a.connecting.Add(-1)
	a.opMu.Lock()
	defer a.opMu.Unlock()
	return a.connectLocked()
}

// connectLocked starts the core (opMu is held).
//
// A start reads the settings and the nodes at its beginning and takes a
// moment. What was saved or edited in that moment is in the store and not
// in the core that comes up, and whoever changed it found no core to
// restart: so the start looks once more when it is done, and starts again
// when it is behind. Once only: a change during that second round is for
// the save that made it, which waits for opMu (followSettings).
func (a *App) connectLocked() error {
	a.connecting.Add(1)
	defer a.connecting.Add(-1)
	err := a.startLocked()
	if err == nil {
		if why := a.startedBehind(); why != "" {
			a.log(why)
			err = a.startLocked()
		}
	}
	a.emitState()
	if err == nil {
		// the chosen ad-blocking list, and what could not be had before
		// connecting, through the proxy now
		go a.refreshRuleSets(true)
	}
	return err
}

// startedBehind tells, in a line for the log, that the core which just
// started is not what the store says any more: a setting it depends on, or
// a node it works with, changed while it was starting. "" when it is.
func (a *App) startedBehind() string {
	a.mu.Lock()
	started := a.startedCore
	a.mu.Unlock()
	if started != "" && started != coreKey(a.store.Settings()) {
		return i18n.T("连接时设置改了，重新连接")
	}
	return a.usedChange()
}

func (a *App) Disconnect() error {
	a.opMu.Lock()
	defer a.opMu.Unlock()
	a.forgetAutoFail()
	a.stopLocked()
	a.emitState()
	return nil
}

func (a *App) isRunning() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.proc != nil
}

// restartIfRunning applies new settings / node to a running core. Whether
// one runs is looked at when its turn has come (opMu), not when it was
// asked: a restart that waited behind the disconnect of the user must not
// connect again, and one asked for while a connect was starting the core
// (none yet) must not be dropped.
func (a *App) restartIfRunning() error {
	a.opMu.Lock()
	defer a.opMu.Unlock()
	if !a.isRunning() {
		return nil
	}
	a.forgetAutoFail()
	return a.connectLocked()
}

// restartQuietly is restartIfRunning for a member the user picked in a policy
// group: the tests every automatic group has right after connecting are
// skipped (the last results stand); the groups' own clock goes on.
func (a *App) restartQuietly() error {
	a.mu.Lock()
	a.quietStart = true
	a.mu.Unlock()
	err := a.restartIfRunning()
	a.mu.Lock()
	a.quietStart = false
	a.mu.Unlock()
	return err
}

func (a *App) startLocked() error {
	a.stopLocked()
	s := a.store.Settings()
	// TUN mode needs administrator rights: this process has them, or the
	// NextBox service runs the core
	viaService := s.TunEnabled && !sys.IsElevated()
	if viaService {
		if err := a.serviceUsable(); err != nil {
			return coded(CodeTunRights, err)
		}
	}
	var node *store.Profile
	if id := a.store.SelectedID(); id != 0 {
		if p, ok := a.store.Profile(id); ok {
			node = &p
		}
	}
	// a policy group instead of the node: its first member stands in when
	// no node was ever chosen
	policy, members, err := a.policyForConnect()
	if err != nil {
		return coded(CodeConfig, err)
	}
	if policy.ID != 0 && node == nil {
		node = &members[0]
	}
	port, err := core.FreePort()
	if err != nil {
		return err
	}
	api := core.NewAPI("127.0.0.1:"+strconv.Itoa(port), core.RandomSecret())
	// what cannot be had now is left out of the config, and said after the
	// start (setRuleSetsUnused)
	a.ensureRuleSets()
	// The rest of the node's group is loaded too, so that switching to one of
	// them does not need a restart (see switchNode).
	in := config.Input{
		Settings: s, Node: node, Member: a.store.Profile, ClashAPI: api.Addr, Secret: api.Secret,
		RuleSetDir: a.ruleSetDir(), SkipMissingRuleSets: true, GroupDNS: a.store.GroupDNS(),
	}
	// the stall monitor asks the core what its tasks are doing when it seems stuck
	if !s.StallMonitorOff {
		if debugPort, err := core.FreePort(); err == nil {
			in.DebugListen = "127.0.0.1:" + strconv.Itoa(debugPort)
		}
	}
	// the exit check gets its own port, straight to the node (see exit.go)
	if probePort, err := core.FreePort(); err == nil {
		in.Probe = &config.Probe{Port: probePort, User: "nextbox", Password: core.RandomSecret()}
	}
	if node != nil {
		in.Policies = a.policyInputs(s)
		in.Pinned = config.PinnedNodes(s, a.store.Profile) // rules sent to one node
		if policy.ID != 0 {
			in.Main = policy.ID
			if !slices.ContainsFunc(in.Policies, func(pi config.PolicyInput) bool { return pi.Policy.ID == policy.ID }) {
				in.Policies = append(in.Policies, config.PolicyInput{Policy: policy, Members: members})
			}
		}
	}
	if node != nil {
		for _, p := range a.store.Profiles(node.GroupID) {
			if p.ID != node.ID && len(in.Nodes) < maxSwitchable-1 && a.chainError(p) == nil {
				in.Nodes = append(in.Nodes, p)
			}
		}
	}
	var missingNIC, skippedDNS, unusedSets []string
	in.MissingNIC, in.SkippedDNS, in.UnusedRuleSets = &missingNIC, &skippedDNS, &unusedSets
	cfg, err := config.Build(in)
	if err != nil {
		if node == nil {
			return coded(CodeNoNode, err)
		}
		return coded(CodeConfig, err)
	}
	a.watchLookups(in)
	// an override whose address cannot be used is left out, not a reason to
	// stay disconnected: said once, with the way to it
	for _, d := range skippedDNS {
		a.log(i18n.T("DNS 复写没有生效 · ") + d)
	}
	if n := len(skippedDNS); n > 0 {
		a.notice(fmt.Sprintf(i18n.T("有 %d 条 DNS 复写没有生效：%s"), n, skippedDNS[0]), "warn")
	}
	if len(missingNIC) > 0 {
		msg := fmt.Sprintf(i18n.T("节点 %s 绑定的网卡现在不在线，暂时改用默认网卡"), strings.Join(missingNIC, i18n.T("、")))
		a.log(msg)
		a.notice(msg, "warn")
	}

	if policy.ID != 0 {
		a.log(i18n.T("正在连接分组代理: ") + policy.Name)
	} else if node != nil {
		a.log(i18n.T("正在连接: ") + node.Name)
	} else {
		a.log(i18n.T("正在启动直连模式"))
	}
	if viaService {
		a.log(i18n.T("TUN 模式由 NextBox 服务运行内核"))
	}
	proc, err := a.startCore(cfg, api, viaService)
	var notReady *core.NotReadyError
	if err != nil && len(in.Nodes) > 0 && !errors.As(err, &notReady) && nodeConfigError(err) {
		// The core rejected one of the nodes: most likely one of the other
		// nodes has settings it does not accept, and the selected node must
		// still be usable on its own. (A core that only took too long to
		// start, or that rejected the DNS or routing part, would not do
		// better with fewer nodes.)
		a.log(i18n.T("内核未能加载分组里的全部节点，改为只加载当前节点（切换节点时会重启内核）"))
		in.Nodes = nil
		if cfg, err = config.Build(in); err != nil {
			return err
		}
		proc, err = a.startCore(cfg, api, viaService)
	}
	if err != nil {
		a.log(err.Error())
		return a.codeStart(err)
	}

	var nodeID int64
	loaded := map[int64]loadedNode{}
	used := a.usedNodes(in)
	var nodeTags, policyTags map[int64]string
	if node != nil {
		nodeID = node.ID
		_, nodeTags, policyTags = in.Tags()
		for _, p := range in.Switchable() {
			loaded[p.ID] = loadedNode{tag: nodeTags[p.ID], outbound: a.outboundKey(p)}
		}
		// The core remembers the last selection in its cache file and would
		// prefer it over the configured default.
		main := nodeTags[nodeID]
		if tag := policyTags[policy.ID]; tag != "" {
			main = tag
		}
		if err := proc.API.SelectProxy(a.ctx, config.TagProxy, main); err != nil {
			proc.Stop()
			a.log(err.Error())
			return err
		}
		for _, pi := range in.Policies {
			if pi.Policy.Mode == store.PolicySelect && pi.Policy.Selected != 0 {
				proc.API.SelectProxy(a.ctx, policyTags[pi.Policy.ID], nodeTags[pi.Policy.Selected])
			}
		}
	}
	a.mu.Lock()
	a.proc = proc
	a.probe = in.Probe
	a.runningID = nodeID
	a.loaded = loaded
	a.used = used
	a.startedCore = coreKey(s)
	a.nodeTags, a.policyTags = nodeTags, policyTags
	a.runningPolicy = 0
	if policyTags[policy.ID] != "" {
		a.runningPolicy = policy.ID
	}
	a.remoteDNS = remoteDNSOwner{}
	if node != nil && s.RouteMode != "direct" {
		a.remoteDNS = remoteDNSOwner{group: in.RemoteDNSGroup(a.runningPolicy, node.GroupID), of: in.RemoteDNSGroup}
	}
	a.routeRules = s.Rules
	a.tunActive = s.TunEnabled
	a.debugAddr = in.DebugListen
	a.startedAt = time.Now()
	groups := config.AutoTestGroups(in, cfg)
	if a.quietStart {
		// a restart for a member the user picked: the last results stand
		for i := range groups {
			groups[i].Now = false
		}
	}
	a.autoTest = a.startAutoTest(proc, groups, s.TestTimeout)
	trafficCtx, cancel := context.WithCancel(a.ctx)
	a.stopTraffic = cancel
	// read here, under the lock: the loops started below change them
	viaPolicy, autoTests := a.runningPolicy != 0, a.autoTest.Len() > 0
	a.mu.Unlock()

	a.systemProxyAtStart(s)
	a.setRuleSetsUnused(s, unusedSets)
	go a.trafficLoop(trafficCtx, proc)
	go a.exitLoop(trafficCtx)
	go a.policyLoop(trafficCtx)
	if viaPolicy {
		go a.followPolicy()
	}
	if autoTests {
		go a.networkLoop(trafficCtx)
	}
	go a.watch(proc)
	// with everything direct there is no proxy to stall
	a.stall.Connected(node != nil && s.RouteMode != "direct")
	a.log(i18n.T("内核已启动，混合代理端口 ") + strconv.Itoa(s.MixedPort))
	return nil
}

func (a *App) stopLocked() {
	a.stall.Connected(false)
	a.mu.Lock()
	proc := a.proc
	a.proc = nil
	a.runningID = 0
	a.loaded = nil
	a.nodeTags, a.policyTags = nil, nil
	if a.stopTraffic != nil {
		a.stopTraffic()
		a.stopTraffic = nil
	}
	a.autoTest.Stop()
	a.autoTest = nil
	a.mu.Unlock()
	// (also without a core: a system proxy that could not be taken away
	// when the last one stopped is tried again)
	a.applySystemProxy(store.Settings{}, false)
	if proc == nil {
		return
	}
	proc.Stop()
	// the fake addresses of a TUN with FakeIP must not outlive it
	sys.FlushDNSCache()
	a.store.Flush()
	a.log(i18n.T("内核已停止"))
}

// watch reports an unexpected core exit.
func (a *App) watch(proc *core.Process) {
	<-proc.Done()
	a.mu.Lock()
	unexpected := a.proc == proc
	if unexpected {
		a.proc = nil
		a.runningID = 0
		a.loaded = nil
		if a.stopTraffic != nil {
			a.stopTraffic()
			a.stopTraffic = nil
		}
		a.autoTest.Stop()
		a.autoTest = nil
	}
	a.mu.Unlock()
	if !unexpected {
		return
	}
	a.stall.Connected(false)
	a.applySystemProxy(store.Settings{}, false)
	sys.FlushDNSCache()
	msg := i18n.T("内核意外退出")
	reason := ""
	if err := proc.ExitErr(); err != nil {
		reason = err.Error()
		msg += ": " + reason
	}
	a.log(msg)
	a.emitState()
	// a report of its own, not a toast: what happened, and what to send along (crash.go)
	a.coreCrashed(reason)
}

func (a *App) trafficLoop(ctx context.Context, proc *core.Process) {
	// The speed comes from the core's total. What each node carried does
	// not (usage.go): the connections are looked at for that, once for every
	// second in which something passed and once more after the last.
	look := make(chan struct{}, 1)
	go a.usageLoop(ctx, proc, look)
	busy := false
	for ctx.Err() == nil {
		proc.API.StreamTraffic(ctx, func(up, down int64) {
			a.emit("traffic", map[string]int64{"up": up, "down": down})
			if passing := up+down > 0; passing || busy {
				busy = passing
				select {
				case look <- struct{}{}:
				default: // the look before is still being taken
				}
			}
		})
		select {
		case <-ctx.Done():
		case <-proc.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func proxyAddr(s store.Settings) string {
	host := s.ListenAddress
	if host == "" || host == "0.0.0.0" || host == "::" || s.AllowLAN {
		host = "127.0.0.1"
	}
	return host + ":" + strconv.Itoa(s.MixedPort)
}

// The system proxy of Windows, and the mark that has it taken away at the
// next logon should NextBox not get to it. The tests put their own here: none
// may change the proxy of the computer it runs on.
var (
	setSystemProxy   = sys.SetSystemProxy
	clearSystemProxy = sys.ClearSystemProxy
	setProxyCleanup  = sys.SetProxyCleanup
)

// proxyKeepFile is where the proxy the user had before NextBox became the
// system proxy is kept, to be put back afterwards (sys.SetSystemProxy).
func (a *App) proxyKeepFile() string { return filepath.Join(a.dataDir(), "sysproxy.json") }

// ProxyKeepFile is that file for the program started only to take the system
// proxy away (--restore-proxy).
func ProxyKeepFile() string { return NewApp().proxyKeepFile() }

func (a *App) applySystemProxy(s store.Settings, enable bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !enable {
		return a.clearSystemProxyLocked()
	}
	addr := proxyAddr(s)
	if a.sysProxyAddr != "" && a.sysProxyAddr != addr {
		// one that could not be taken away before, at another port
		a.clearSystemProxyLocked()
	}
	if err := setSystemProxy(addr, a.proxyKeepFile()); err != nil {
		return err
	}
	a.sysProxyAddr = addr
	if err := setProxyCleanup(addr); err != nil {
		a.logs.Append(time.Now().Format("15:04:05") + " [GUI] " + err.Error())
	}
	return nil
}

// systemProxyAtStart makes the core that just started the system proxy, when
// the settings ask for that. Windows refusing does not undo the connect (the
// local port works), and is told: the button alone, which then says that
// only the port is there, is easily missed by someone whose programs all
// follow the system proxy.
func (a *App) systemProxyAtStart(s store.Settings) {
	if !s.SystemProxy || s.TunEnabled {
		return
	}
	if err := a.applySystemProxy(s, true); err != nil {
		a.log(i18n.T("设置系统代理失败: ") + err.Error())
		a.notice(i18n.T("系统代理没有设置成功，现在只有本地端口可用"), "warn")
	}
}

// clearSystemProxyLocked takes NextBox's system proxy away. When Windows
// refuses, the address and the mark for the next logon stay: the proxy still
// points here, and the next disconnect, connect, quit or logon tries again.
func (a *App) clearSystemProxyLocked() error {
	if a.sysProxyAddr == "" {
		return nil
	}
	if err := clearSystemProxy(a.sysProxyAddr, a.proxyKeepFile()); err != nil {
		a.logs.Append(time.Now().Format("15:04:05") + " [GUI] " + i18n.T("清除系统代理失败: ") + err.Error())
		return err
	}
	a.sysProxyAddr = ""
	setProxyCleanup("")
	return nil
}

// clearLeftoverProxy runs at start: a crash may have left the system proxy
// pointing at us. The proxy the user had before that comes back with it. The
// mark for the next logon only goes once this worked.
func (a *App) clearLeftoverProxy(s store.Settings) {
	if err := clearSystemProxy(proxyAddr(s), a.proxyKeepFile()); err != nil {
		a.log(i18n.T("清除系统代理失败: ") + err.Error())
		return
	}
	setProxyCleanup("")
}

func (a *App) SelectProfile(id int64) error {
	if err := a.store.SetSelected(id); err != nil {
		return err
	}
	if a.switchNode(id) {
		a.emitState()
		return nil
	}
	a.emitState()
	return a.restartIfRunning()
}

// switchNode points the running core at another node it has already loaded,
// without a restart: open connections carry on, new ones use the new node.
// It reports false when the core has to be restarted instead (not running,
// node not loaded or edited since, or the core refused).
func (a *App) switchNode(id int64) bool {
	a.opMu.Lock()
	defer a.opMu.Unlock()
	p, ok := a.store.Profile(id)
	if !ok {
		return false
	}
	a.mu.Lock()
	proc, node, current := a.proc, a.loaded[id], a.runningID == id && a.runningPolicy == 0
	a.mu.Unlock()
	if proc == nil || node.tag == "" || node.outbound != a.outboundKey(p) {
		return false
	}
	if current {
		return true
	}
	if a.remoteDNSChanges(0, p.GroupID) {
		return false
	}
	if err := proc.API.SelectProxy(a.ctx, config.TagProxy, node.tag); err != nil {
		a.log(i18n.T("切换节点失败，将重启内核: ") + err.Error())
		return false
	}
	// (told before the new node is the running one: a reset the monitor has
	// on its way must not find the new node's tag under the old stall)
	a.stall.Calm(i18n.T("切换了节点"))
	a.mu.Lock()
	if a.proc == proc {
		a.runningID, a.runningPolicy = id, 0
	}
	a.mu.Unlock()
	a.log(i18n.T("已切换到节点: ") + p.Name)
	go a.checkExit()
	return true
}

// startCore runs the core, here or in the NextBox service. Right after
// Windows started, a core may need much longer than usual to come up (the
// network and the TUN driver are still starting), so a start by Windows
// waits longer for it.
func (a *App) startCore(cfg map[string]any, api *core.API, viaService bool) (*core.Process, error) {
	o := core.Options{OnLog: a.coreLog}
	if a.autoStarted && time.Since(sys.BootTime()) < 10*time.Minute {
		o.ReadyTimeout = 45 * time.Second
	}
	if !viaService {
		return core.Start(a.ctx, a.corePath(), a.runDir(), cfg, api, o)
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	// the service cannot read NextBox's folder: the rule-sets go along
	sets := map[string][]byte{}
	if r, ok := cfg["route"].(map[string]any); ok {
		list, _ := r["rule_set"].([]any)
		for _, rs := range list {
			p, _ := rs.(map[string]any)["path"].(string)
			data, err := os.ReadFile(p)
			if err != nil {
				return nil, err
			}
			sets[filepath.Base(p)] = data
		}
	}
	return core.Attach(a.ctx, api, o, func(line func(string)) (core.Backend, error) {
		r, err := service.StartCore(a.ctx, b, sets, line)
		if err != nil {
			return nil, serviceError(err)
		}
		return r, nil
	})
}

// nodeConfigError reports whether the core's start-up error is about a node
// (an outbound or endpoint) rather than another part of the config.
func nodeConfigError(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "outbound") || strings.Contains(msg, "endpoint")
}
