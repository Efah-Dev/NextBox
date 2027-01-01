pragma Singleton
import QtQuick
import NextBox
import "Format.js" as Format
import "Places.js" as Places
import "Labels.js" as Labels
import "LogLines.js" as LogLines

// What the pages show, in one place: the state of the core, kept up to date
// by its events. Pages read these properties and call these functions; they
// never talk to the core themselves.
//
// With --mock there is no core: the same properties are filled from Mock.qml,
// to work on the interface alone.
QtObject {
    id: session

    readonly property bool mock: AppInfo.mock
    property bool ready: false            // the first state has arrived
    property bool windowVisible: true     // hidden to the tray: nothing is polled
    property bool windowMinimized: false  // minimised: nobody sees it either
    // Something of the interface can be seen. While nothing can, the figures that arrive
    // every second are kept aside (quiet) and reach the pages when it is back: each change
    // of them redraws the pages' texts and the graph, and that work, done for nobody,
    // also takes back the memory handed to the system when the window left (AppInfo.rest).
    readonly property bool onScreen: (windowVisible && !windowMinimized) || trayOpen
    property var quiet: ({ up: 0, down: 0, history: [] })
    onOnScreenChanged: if (onScreen && !mock) { up = quiet.up; down = quiet.down; history = quiet.history.slice() }

    // ---- the connection
    property bool running: false
    property bool busy: false             // connecting or disconnecting
    // why the last attempt to connect failed: { code, message }, null when it worked
    property var connectError: null
    readonly property var errorHelp: ({
        "NB-NODE-001": { title: I18n.t("还没有选择节点"), fix: I18n.t("到「节点」页选一个节点，或添加订阅。"), page: "nodes" },
        "NB-NODE-002": { title: I18n.t("内核不接受这个节点的配置"), fix: I18n.t("节点的参数可能有误，或当前内核不支持它的协议。换一个节点，或编辑它。"), page: "nodes" },
        "NB-TUN-001": { title: I18n.t("TUN 模式缺少权限"), fix: I18n.t("在「设置 → TUN 模式」安装服务，或以管理员身份运行 NextBox，或先关闭 TUN 模式。"), page: "settings", section: "tun" },
        "NB-CORE-001": { title: I18n.t("找不到 sing-box 内核"), fix: I18n.t("程序目录的 core 文件夹里缺少 sing-box.exe，请重新解压完整的安装包。"), page: "settings", section: "about" },
        "NB-CORE-002": { title: I18n.t("内核启动超时"), fix: I18n.t("内核已启动但没有响应。重试一次；仍然失败时在「设置 → 断流与诊断」生成诊断包。"), page: "settings", section: "diag" },
        "NB-CORE-003": { title: I18n.t("内核启动后立即退出"), fix: I18n.t("通常是配置被内核拒绝。日志页有内核给出的原因。"), page: "logs" },
        "NB-NET-001": { title: I18n.t("代理端口被占用"), fix: I18n.t("另一个程序（或另一个 NextBox）正在使用这个端口。关闭它，或在「设置 → 代理端口」换一个端口。"), page: "settings", section: "inbound" },
        "NB-CONF-001": { title: I18n.t("无法生成配置"), fix: I18n.t("分流规则、DNS 或分组代理的设置有问题，错误信息里有具体原因。"), page: "route" },
        "NB-IPC-010": { title: I18n.t("内核进程没有响应"), fix: I18n.t("界面和内核的连接断了。退出 NextBox 后重新打开。"), page: "settings", section: "diag" }
    })
    // an update: what the core found (UpdateInfo.app), where the download stands, and what the last update did
    property var updateInfo: null
    property var updateState: ({ phase: "" })
    property var updated: null
    signal updateWanted()
    // the stall monitor (internal/stall): { now, last }, a stall going on and the last one whose
    // card is still up; stallRecord is the record shell/StallDialog.qml shows
    property var stall: ({})
    property var stallRecord: null
    property bool stallKeepHosts: false
    signal stallWanted()
    function loadStall() { if (!mock) Api.stallState().then(function (s) { stall = s || {} }, function () {}) }
    function openStall(id) {
        stallKeepHosts = false
        if (mock) { stallRecord = Mock.stallRecordOf(id); stallWanted(); return }
        Api.stallRecord(id, false).then(function (r) { stallRecord = r; stallWanted() }, fail)
    }
    // the sites its log lines name, shown or hidden
    function stallHosts(keep) {
        stallKeepHosts = keep
        if (!mock && stallRecord) Api.stallRecord(stallRecord.id, keep).then(function (r) { stallRecord = r }, fail)
    }
    function dismissStall() {
        stall = Object.assign({}, stall, { last: null })
        if (!mock) Api.dismissStall()
    }
    // the report into the clipboard, and the page where problems are told
    function feedbackStall(id, keepHosts) {
        var done = I18n.t("报告已复制，粘贴到打开的页面里就可以")
        if (mock) { notice(done, "success"); return }
        Api.stallReport(id, !!keepHosts).then(function (r) { AppInfo.setClipboardText(r.body); Api.openURL(r.url); notice(done, "success") }, fail)
    }
    function copyStall(id, keepHosts) {
        if (mock) { notice(I18n.t("报告已复制"), "success"); return }
        Api.stallReport(id, !!keepHosts).then(function (r) { AppInfo.setClipboardText(r.title + "\n\n" + r.body); notice(I18n.t("报告已复制"), "success") }, fail)
    }
    function reconnect() {
        if (busy || mock) return
        busy = true
        Api.disconnect().then(function () { return Api.connect() }).then(function () { busy = false; connectError = null; notice(I18n.t("已重新连接"), "success") },
            function (e) { busy = false; connectError = { code: e.code || "", message: String(e.message) } })
    }
    // 打开时自动连接 that failed: the home page's card for a failed connection, under
    // its own title, with 重试. It is there as long as the state has it (a connection
    // that is tried again, or switched off, takes it away) unless it was closed.
    property string autoFailedClosed: ""
    function applyAutoFailed(f) {
        if (!f) { autoFailedClosed = ""; if (connectError && connectError.auto) connectError = null; return }
        var key = (f.code || "") + " " + (f.message || "")
        if (key === autoFailedClosed || (connectError && !connectError.auto)) return
        if (!connectError || connectError.key !== key) connectError = { code: f.code || "", message: String(f.message || ""), auto: true, key: key, title: f.title || "", detail: f.detail || "" }
    }
    function closeConnectError() { if (connectError && connectError.auto) autoFailedClosed = connectError.key; connectError = null }
    // Rule sets the last connection went without (a file that could not be had, a
    // name there is none of): [{ name, tag, reason }], said once per connection.
    property var unusedSets: []
    signal unusedNotice()
    property string unusedSaid: ""
    property double unusedSaidAt: 0
    function applyUnused(items, say) {
        var list = items || [], key = JSON.stringify(list)
        var same = key === JSON.stringify(unusedSets)
        unusedSets = list
        // (the event and the state that follows it say the same thing: said once)
        if (!list.length || (same && !say) || (key === unusedSaid && Date.now() - unusedSaidAt < 5000)) return
        unusedSaid = key; unusedSaidAt = Date.now()
        unusedNotice()
    }
    // a serious error to show, or an error the user reports: see shell/ReportDialog.qml
    property var crash: null
    signal reportWanted()
    function report(what) {
        if (mock) { crash = { kind: "error", what: what, time: Date.now() / 1000, version: "NextBox " + AppInfo.version, doing: "", detail: logLines.slice(-12).join("\n") }; reportWanted(); return }
        Api.errorReport(what).then(function (r) { crash = r; reportWanted() }, fail)
    }
    function checkUpdate(quiet) {
        if (mock) return
        Api.checkUpdate().then(function (u) {
            if (u.app.hasUpdate) { updateInfo = u.app; updateWanted() }
            else if (!quiet) notice(I18n.t("已是最新版本 ") + u.app.current, "success")
        }, function (e) { if (!quiet) fail(e) })
    }
    property string proxyMode: ""         // "", "system" or "tun"
    property string routeMode: "rule"
    property double startedAt: 0
    property double now: Date.now()

    // ---- settings the home page and the tray switch
    property var settings: ({})
    // the routing schemes (分流方案) with their names, and how many subscriptions
    // still have their rules in a table that is not their own scheme
    property var schemes: []
    property int schemesMixed: 0
    readonly property var schemeNow: schemes.find(s => s.active) || { id: 0, name: I18n.t("默认"), from: 0, active: true }
    function useScheme(id) {
        if (mock || id === schemeNow.id) return
        var to = schemes.find(s => s.id === id)
        Api.useScheme(id).then(function () { notice(I18n.tf("已切换到方案「{0}」", to ? to.name : ""), "success") }, fail)
    }
    property var quick: ({ tun: false, allowLan: false, blockAds: false, autoStart: false, logToFile: false })
    property bool systemProxy: false
    property bool trayFolded: false
    property string listen: ""
    // how the node list is kept ("", "windows", "password"); locked: it waits for its password
    property string encryption: ""
    property bool locked: false
    // the policy group the connection uses instead of a node (0 = the node)
    property double selectedPolicy: 0
    property var policies: []
    function trayShows(part) { var t = settings.trayItems; return !t || t.indexOf(part) >= 0 }
    // the list is replaced only when something in it changed: the pages built from it keep what is open
    property string policiesSeen: ""
    function loadPolicies() {
        if (mock) return
        Api.getPolicies().then(function (p) {
            p = p || []
            var seen = JSON.stringify(p)
            if (seen === policiesSeen) return
            policiesSeen = seen; policies = p; policyCount = p.length
        }, function () {})
    }
    // the policy group the connection uses instead of one node, and the member it uses now
    // (the fixed one, the one the core picked, or the one chosen by hand)
    readonly property var usedPolicy: selectedPolicy !== 0 ? (policies.find(function (p) { return p.id === selectedPolicy }) || null) : null
    readonly property var usedMember: {
        var p = usedPolicy
        if (!p || !p.nodes) return null
        var pinned = p.mode !== "select" && p.pinned && p.nodes.some(function (n) { return n.id === p.pinned })
        var id = pinned ? p.pinned : (p.now || p.selected)
        return p.nodes.find(function (n) { return n.id === id }) || (p.mode === "select" && p.nodes.length ? p.nodes[0] : null)
    }
    // the node the home page and the tray are about: that member, or the selected node
    readonly property double shownNode: selectedPolicy !== 0 ? (usedMember ? usedMember.id : 0) : selectedNode
    onShownNodeChanged: if (ready) loadNode()
    // what the connection goes through, in a few words
    readonly property string targetName: usedPolicy ? usedPolicy.name : hasNode ? node.name : ""
    function usePolicy(id) { if (!mock) Api.usePolicy(id).catch(fail) }
    property string dataDir: ""
    // The file the interface keeps its own small state in (what was searched for in each group, the
    // widths of the node list's columns, that the privacy notice was read): config\ui.ini, read and
    // written by the interface alone. The sample interface keeps none, unless it is given a file to
    // try this with (--ui-state <file>). "" while there is none.
    readonly property string uiStateFile: {
        if (!mock) return dataDir !== "" ? dataDir.replace(/\\/g, "/") + "/ui.ini" : ""
        var a = Qt.application.arguments, i = a.indexOf("--ui-state")
        return i >= 0 && i + 1 < a.length ? String(a[i + 1]).replace(/\\/g, "/") : ""
    }
    property string corePath: ""
    // the sing-box program is where it belongs (false: nothing can connect until it is put there)
    property bool coreFound: true
    // How many of the log's lines are warnings or errors, and how many are errors (the home
    // page's link to the log says so). Counted by the test the log page filters with
    // (LogLines.js): the number on the link is the number of rows the level it opens shows.
    readonly property var logCounts: LogLines.counts(logLines)
    readonly property int logWarnings: logCounts.warn
    readonly property int logErrors: logCounts.error
    // the level the log page opens with next ("warn" or "error": the home page's link); "" = as it was left
    property string logsLevel: ""
    // this program runs as administrator; the NextBox service is installed and answers
    property bool elevated: false
    property bool serviceReady: false
    // the groups the tray menu lists (托盘菜单显示的分组)
    readonly property var trayGroups: { var hide = settings.trayHiddenGroups || []; return hide.length ? groups.filter(g => hide.indexOf(g.id) < 0) : groups }
    // the settings section to open next (a link from another page)
    property string settingsSection: ""
    // the setting of the 分流 page to show next, by its name (搜索设置 found it there)
    property string routeFind: ""

    // ---- nodes
    property var groupList: []            // the subscriptions and groups
    property double currentGroupId: 0
    property var profiles: []             // the nodes of the current group
    property double selectedNode: 0
    property bool hasNode: false
    property var node: ({ id: 0, name: "", type: "", latency: 0, server: "", country: "" })
    property var groups: []               // for the tray menu: groups with their nodes
    // the nodes with a star, of every group: the tray menu lists them first (3.0.6)
    readonly property var trayFavorites: { var out = []; groups.forEach(g => { if (g) g.nodes.forEach(n => { if (n.fav) out.push(n) }) }); return out }
    property int policyCount: 0
    property bool testing: false
    // download speed results, by node id ({ speed, error, at }); kept by the core between runs
    property var speeds: ({})
    // counts up when a result in speeds changes (the map itself is changed in place)
    property int speedRev: 0
    // Why a node's download test failed, in a word, for the place the speed
    // would be in; "" when it did not fail. speedError is the whole message.
    function speedWhy(id) {
        speedRev
        var r = speeds[id]
        if (!r || r.speed > 0 || (!r.error && !r.reason)) return ""
        var why = String(r.reason || "")
        if (why === "timeout") return I18n.t("超时")
        if (why.indexOf("http:") === 0) return I18n.t("被拒 ") + why.slice(5)
        if (why === "connect") return I18n.t("连不上")
        if (why === "nodata") return I18n.t("无数据")
        if (why === "stalled") return I18n.t("被限速")
        // (3.1.1) the download broke off before it was long enough to count
        if (why === "cut") return I18n.t("中断")
        return I18n.t("失败")
    }
    function speedError(id) { speedRev; var r = speeds[id]; return r && r.error ? r.error : "" }
    property bool speedTesting: false
    // (3.1.1) 查出口 IP is running: how many nodes, how many answered
    property bool exitTesting: false
    property int exitTotal: 0
    property int exitDone: 0
    signal nodeExit(double id, string ip, string country, string note)
    signal nodeSpeed(double id, double speed)   // -1 = failed, 0 = no result
    signal nodeBusy(double id, int busy)        // 1 = latency, 2 = download speed, 0 = over; id 0 = all over
    signal speedsLoaded()
    function loadSpeeds() {
        if (mock) return
        Api.getSpeeds().then(function (list) { var m = {}; (list || []).forEach(r => m[r.id] = r); speeds = m; speedRev++; speedsLoaded() }, function () {})
    }

    // ---- traffic of this connection
    property real down: 0
    property real up: 0
    property var history: []
    property real totalDown: 0
    property real totalUp: 0
    property int connections: 0

    // ---- where the traffic leaves, and what the node unlocks
    property var exit: ({ ip: "", country: "", place: "", asn: 0, org: "", latency: 0, checking: false, error: "" })
    property var unlockServices: []
    property var services: []
    property string checkedAgo: ""
    // the same in two or three words, for beside the card's title
    property string checkedShort: ""
    // the services of the node in use are being checked
    property bool unlockBusy: false
    // a check of any nodes is running, and the ones still waiting for it
    property bool unlockRunning: false
    property var unlockIds: []
    signal nodeUnlock(double id)
    // 隐私说明 is asked for (设置 → 关于): Main.qml shows it
    signal privacyWanted()
    // The first time nodes are added: where the flags before the names come from, asked once
    signal countryAsk()
    // after nodes were added: a new Clash subscription is asked what else of it to take, then (once) where the flags come from
    signal clashAsk()
    function nodesAdded() { if (!mock) clashAsk() }
    function countryCheck() { if (!mock && !settings.countryNoticeShown) countryAsk() }
    function checkUnlock() {
        if (mock || !hasNode || unlockBusy) return
        unlockBusy = true
        Api.checkUnlock([node.id]).catch(function (e) { unlockBusy = false; fail(e) })
    }

    // ---- the open connections (连接), with the speed since the last look
    property var connList: []
    property var connPrev: ({})
    property bool connPaused: false

    // ---- the log (日志): the last lines, newest last
    property var logLines: []
    property double logNext: 0
    property bool logPaused: false
    readonly property int logLimit: settings.logViewLimit > 0 ? settings.logViewLimit : 1000
    function appendLogs(batch) {
        if (!batch || !batch.lines || !batch.lines.length) return
        // a batch may repeat lines the first load already had
        var fresh = batch.lines
        if (batch.next - fresh.length < logNext) fresh = fresh.slice(Math.max(0, logNext - (batch.next - fresh.length)))
        logNext = batch.next
        if (logPaused || !fresh.length) return
        var all = logLines.concat(fresh)
        logLines = all.length > logLimit ? all.slice(all.length - logLimit) : all
    }
    function clearLogs() { logLines = []; if (!mock) Api.clearLogs() }

    // ---- how this connection's traffic was routed
    property real routeProxy: 0
    property real routeDirect: 0
    property var steps: []

    // a message for the user: kind is "info", "success" or "error"
    signal notice(string text, string kind)
    // a failure with what it means: { text, title, detail, call } (call: what 重试 makes again, or null)
    signal failed(var what)
    // the core asks for the window, the tray menu, or the end
    signal windowWanted(bool show)
    signal trayMenuWanted(int x, int y)
    // an import left entries out: { count, reasons: [{ reason, count }], items: [{ name, reason }] }
    property var skipped: null
    // Shown as a dialog when the import was the user's own doing (a paste, a
    // new subscription, the update button): what every call of that action
    // left out is gathered and shown once it is over. A subscription that the
    // core updates by itself every few hours only says so in its message.
    property int userImports: 0
    property var gathered: null
    // after an import of the user's own: the message about it gets a 查看 button
    signal skippedOffer()
    // the list itself, opened (the button of a message, the mark of a subscription)
    signal skippedOpen()
    function showSkipped(summary) { if (summary) { skipped = summary; skippedOpen() } }
    // An update or an import left duplicate nodes out (更新订阅时去掉重复节点):
    // { group, groupId, count, items: [{ name, same }] }. Offered with 查看 on the
    // message of an update the user started; one the core made by itself says
    // nothing here (the last one can still be looked at: Api.getDeduped(0)).
    property var deduped: null
    signal dedupedOffer()
    signal dedupedOpen()
    function showDeduped() {
        if (mock) { dedupedOpen(); return }
        Api.getDeduped(0).then(function (d) { if (d && d.count > 0) { deduped = d; dedupedOpen() } }, fail)
    }
    function tracked(promise) {
        if (userImports === 0) gathered = null
        userImports++
        var over = function () {
            userImports = Math.max(0, userImports - 1)
            if (userImports === 0 && gathered) { skipped = gathered; gathered = null; skippedOffer() }
        }
        promise.then(over, over)
        return promise
    }
    function gatherSkipped(d) {
        if (userImports === 0 || !d) return
        if (!gathered) { gathered = JSON.parse(JSON.stringify(d)); return }
        var g = gathered
        g.count += d.count
        d.reasons.forEach(function (r) {
            var have = g.reasons.find(x => x.reason === r.reason)
            if (have) have.count += r.count; else g.reasons.push({ reason: r.reason, count: r.count })
        })
        g.reasons.sort((x, y) => y.count - x.count)
        g.items = g.items.concat(d.items).slice(0, 200)
        gathered = g
    }
    // the debug overlay shows or hides (设置 → 诊断)
    signal debugToggle()
    // one node's test result arrived (the list changes that row alone)
    signal nodeLatency(double id, int latency)
    // the same with how it was measured ("tcp" / "url") and why it failed
    signal nodeResult(double id, int latency, string kind, string note)
    // ---- the test that is running, for the strip above the node list
    property string testKind: ""          // "tcp" or "url" while a latency test runs
    property int testTotal: 0
    property int testDone: 0
    property int testActive: 0
    property var testNames: ({})
    property string testGroup: ""
    property double testCurrent: 0
    property int speedTotal: 0
    property int speedDone: 0
    property var speedNames: ({})
    property string speedGroup: ""
    property double speedCurrent: 0
    function testingText(names, current, group, others) {
        var name = names[current]
        if (!name) return ""
        var what = others > 1 ? I18n.tf("正在测试：{0} 等 {1} 个节点", bareName(name), others) : I18n.tf("正在测试：{0}", bareName(name))
        return group ? group + " · " + what : what
    }
    // what a node adds to its protocol: "WS · TLS", "Reality", "gRPC · TLS"; "" for plain TCP
    // whether a node reaches its server over UDP only, so that a TCP handshake says nothing about it
    // (as link.OverUDP of the core process)
    function overUDP(type, ob) {
        if (type === "juicity") return true
        if (type === "trusttunnel") return ["http3", "h3"].indexOf((ob.upstream_protocol || "").toLowerCase()) >= 0
        if (type === "mieru") {
            var bindings = ob.port_bindings || []
            if (!bindings.length) return (ob.transport || "").toLowerCase() === "udp"
            return bindings.every(b => (b.transport || "").toLowerCase() === "udp")
        }
        var alpn = (ob.tls && ob.tls.alpn) || []
        return !!(ob.transport && ob.transport.type === "xhttp" && alpn.length === 1 && alpn[0] === "h3")
    }
    readonly property var transportNames: ({ ws: "WS", grpc: "gRPC", http: "HTTP", httpupgrade: "HTTPUpgrade", xhttp: "XHTTP", quic: "QUIC" })
    function transportLabel(type, ob) {
        var parts = [], tr = ob.transport, tls = ob.tls
        if (tr && tr.type) parts.push(transportNames[tr.type] || tr.type)
        // what a node of the newer protocols travels over
        if (type === "mieru") parts.push(overUDP(type, ob) ? "UDP" : "TCP")
        if (type === "trusttunnel") parts.push(overUDP(type, ob) ? "HTTP/3" : (ob.upstream_protocol || "").toLowerCase() === "auto" ? "HTTP/3 · HTTP/2" : "HTTP/2")
        if (ob.shadowtls) parts.push("ShadowTLS")
        if (tls && tls.enabled) {
            if (tls.reality && tls.reality.enabled) parts.push("Reality")
            else if (["hysteria", "hysteria2", "tuic", "anytls", "naive", "shadowtls", "juicity", "trusttunnel", "masque-client"].indexOf(type) < 0) parts.push("TLS")
        }
        if (ob.nextbox_via) parts.push(I18n.t("中转"))
        return parts.join(" · ")
    }
    // what the list shows of a node besides its fields: flag, name, transport, and for a chain its hops
    function dress(p) {
        p.flag = flagOf(p)
        p.shown = bareName(p.name)
        p.transport = transportLabel(p.type, p.outbound || {})
        var gone = []
        ;(p.members || []).forEach(function (m, i) { if (m.missing) gone.push(i + 1) })
        p.special = gone.length ? 3 : p.type === "chain" ? 1 : p.info ? 2 : 0
        p.route = gone.length ? I18n.tf("第 {0} 跳的节点已不存在", gone.join("、")) : p.type === "chain" ? (p.members || []).map(m => bareName(m.name)).join(" → ") : ""
    }

    // ------------------------------------------------------------ what pages call

    function toggle() {
        if (busy) return
        if (mock) { Mock.toggle(); return }
        busy = true
        var began = Date.now(), was = running
        ;(was ? Api.disconnect() : Api.connect()).then(function () {
            busy = false
            connectError = null
            notice(was ? I18n.t("已断开") : I18n.t("已连接 · 用时 ") + ((Date.now() - began) / 1000).toFixed(1) + I18n.t(" 秒"), was ? "info" : "success")
        }, function (e) {
            busy = false
            if (!was) connectError = { code: e.code || "", message: String(e.message) }
            else notice(I18n.t("断开失败：") + String(e.message).split("\n")[0], "error")
        })
    }

    // ---- One or a few settings changed (3.1.1: PatchSettings). Only what changed is sent,
    // by its name: the core puts it into the settings as it has them, so a second change
    // made before the first was answered does not take the first back (sent whole, the
    // settings of the second still had the old value of the first).
    //
    // The change shows here at once. Until the core has answered, it is laid over every
    // state the core sends (the state after the first of two changes knows nothing of the
    // second, and the second switch would flick back for a moment). When the core refuses
    // a change, its state is asked for again: every switch then shows what is really set
    // (系统代理 that could not be taken back stays on), and the caller says why.
    property var patchesOut: []
    function withPatches(s) {
        var out = s
        for (var i = 0; i < patchesOut.length; i++) out = Object.assign({}, out, patchesOut[i])
        return out
    }
    // what is shown beside the settings themselves (the home page's and the tray's switches)
    function showSettings(s) {
        settings = s
        if (mock) return    // (the sample interface keeps these in Mock: see mockShow)
        routeMode = s.routeMode || "rule"
        quick = { tun: !!s.tunEnabled, allowLan: !!s.allowLan, blockAds: !!s.blockAds, autoStart: !!s.autoStart, logToFile: !!s.logToFile }
        systemProxy = !!s.systemProxy
        trayFolded = !!s.trayNodesFolded
        listen = s.listenAddress + ":" + s.mixedPort
    }
    // Sends the changes; the Promise is the core's answer. (A table of rules belongs to a
    // routing scheme: it goes with the scheme it is of, and the core leaves it out when
    // another scheme is in use by then. Whoever kept a table for a while names its scheme.)
    function patchThen(changes) {
        var sent = Object.assign({}, changes)
        if ((sent.rules !== undefined || sent.scenes !== undefined || sent.finalTarget !== undefined) && sent.schemeId === undefined) sent.schemeId = settings.schemeId || 0
        var shown = Object.assign({}, sent), before = {}
        delete shown.schemeId
        for (var k in shown) before[k] = settings[k]
        patchesOut = patchesOut.concat([shown])
        showSettings(Object.assign({}, settings, shown))
        if (mock) mockShow()
        function done() { patchesOut = patchesOut.filter(p => p !== shown) }
        return (mock ? mockPatch(sent) : Api.patchSettings(sent)).then(function (r) { done(); if (mock) mockShow(); return r }, function (e) {
            done()
            if (mock) { settings = Object.assign({}, settings, before); mockShow() }
            else Api.getState().then(applyState, function () {})
            throw e
        })
    }
    function patch(changes) { patchThen(changes).catch(fail) }
    // ---- the sample interface's core: it notes every call for the probes, keeps the switches
    // of the home page in Mock (as before), and refuses what a probe told it to (Mock.refuse:
    // a setting's name with the value it will not take).
    property var patchesSent: []
    readonly property var mockNames: ({ tunEnabled: "tun", allowLan: "allowLan", blockAds: "blockAds", autoStart: "autoStart", logToFile: "logToFile" })
    function mockPatch(sent) {
        patchesSent = patchesSent.concat([sent])
        return new Promise(function (resolve, reject) {
            for (var k in sent) if (Mock.refuse[k] !== undefined && Mock.refuse[k] === sent[k]) { reject({ code: "NB-SYS-001", message: Mock.refuseWhy, method: "PatchSettings", params: [sent] }); return }
            for (var n in mockNames) if (sent[n] !== undefined) Mock.setQuick(mockNames[n], !!sent[n])
            if (sent.systemProxy !== undefined) Mock.systemProxy = !!sent.systemProxy
            if (sent.routeMode !== undefined) Mock.routeMode = sent.routeMode
            if (sent.trayNodesFolded !== undefined) Mock.trayFolded = !!sent.trayNodesFolded
            resolve(null)
        })
    }
    // the switches as the sample core has them, with the changes it has not answered yet
    function mockShow() {
        var q = Object.assign({}, Mock.quick), sys = Mock.systemProxy, mode = Mock.routeMode, folded = Mock.trayFolded
        for (var i = 0; i < patchesOut.length; i++) {
            var c = patchesOut[i]
            for (var n in mockNames) if (c[n] !== undefined) q[mockNames[n]] = !!c[n]
            if (c.systemProxy !== undefined) sys = !!c.systemProxy
            if (c.routeMode !== undefined) mode = c.routeMode
            if (c.trayNodesFolded !== undefined) folded = !!c.trayNodesFolded
        }
        quick = q; systemProxy = sys; routeMode = mode; trayFolded = folded
    }
    function setQuick(key, on) {
        var change = {}
        change[key === "tun" ? "tunEnabled" : key] = on
        patch(change)
    }
    // The NextBox service on this computer is the one NextBox 2.x installed:
    // it cannot run this version's core. The home page says so once, with
    // the way to put this version's in its place.
    property var oldService: null
    property bool oldServiceBusy: false
    function checkOldService() {
        if (mock || !settings || settings.serviceTipShown) return
        Api.getServiceInfo().then(function (i) { if (i && i.installed && i.older) oldService = i }, function () {})
    }
    function updateOldService() {
        if (oldServiceBusy) return
        oldServiceBusy = true
        Api.installService().then(function (i) {
            oldServiceBusy = false
            if (i && i.older) return // the administrator prompt was turned down: the banner stays
            oldService = null
            patch({ serviceTipShown: true })
            notice(I18n.t("NextBox 服务已更新"), "success")
        }, function (e) {
            oldServiceBusy = false
            notice(String(e && e.message ? e.message : e), "error")
        })
    }
    function dismissOldService() {
        oldService = null
        patch({ serviceTipShown: true })
    }
    // the first switch to rule mode explains what it does out of the box
    property bool ruleTip: false
    function setRouteMode(mode) {
        var first = mode === "rule" && !settings.ruleTipShown
        patch(first ? { routeMode: mode, ruleTipShown: true } : { routeMode: mode })
        ruleTip = first && !mock
    }
    // A stall's verdict (stall.Ours, stall.Reportable): the program may be at
    // fault; the node or its line is; the record is worth sending to us.
    function stallOurs(v) { return v === "core" || v === "stuck" }
    function stallNodes(v) { return v === "node" || v === "slow" || v === "conn" }
    function stallReportable(v) { return v === "core" || v === "stuck" || v === "tun" || v === "unknown" }
    // A record (or its brief) is to be sent to us (stall.Record.Reportable): its verdict says
    // so, and nothing about it says otherwise (noReport: it ended before its cause was found,
    // or by something the user did).
    function stallToReport(rec) { return !!rec && stallReportable(rec.verdict || "") && !rec.noReport }
    function setSystemProxy(on) { patch({ systemProxy: on }) }
    function setTrayFolded(on) { patch({ trayNodesFolded: on }) }

    function selectNode(id) {
        if (mock) { Mock.selectedNode = id; syncMock(); return }
        Api.selectProfile(id).catch(fail)
    }
    function openGroup(id) {
        if (mock) return
        if (allNodes) {
            allNodes = false
            if (id === currentGroupId) { loadProfiles(); return }
        } else if (id === currentGroupId) return
        Api.setCurrentGroup(id).catch(fail)
    }
    // 全部节点 (3.0.6): the nodes of every group in one list, to search and test together.
    // It is a way to look at them: the group that was open stays the current one.
    property bool allNodes: false
    function openAll() {
        if (mock || allNodes) return
        allNodes = true
        loadProfiles()
    }
    function testGroup() {
        if (mock || !profiles.length) return
        if (testing) { Api.stopTest(); return }
        testNodes(profiles.map(p => p.id), true)
    }
    // Tests nodes the way the settings say and orders their group afterwards
    // (测延迟后的排序); one node alone is never moved. Before the first test of
    // a whole group the order is asked for, once (sortAsk).
    signal sortAsk(var ids)
    function testNodes(ids, whole) {
        if (mock || !ids.length) return
        if (whole && ids.length > 1 && !settings.sortAfterTest) { sortAsk(ids); return }
        // The order after a test (测延迟后的排序) is for a whole group tested as one.
        // Some of its nodes (the chosen ones, what a search shows, the members of a
        // policy group) are tested without it: the test asked for the order of every
        // group these nodes are in, which threw away an order dragged by hand, or
        // sorted a group by results that only a few of its nodes had.
        var by = whole ? settings.sortAfterTest || "default" : ""
        // ("none" goes on as it is: a group sorted by a heading is sorted again by the new results)
        Api.testLatency(ids, settings.testMode || "url", ids.length < 2 ? "" : by).catch(fail)
    }
    // Pasted or dropped text is looked at first: node links go into the open
    // group, the address of a subscription becomes a group of its own.
    property bool importing: false
    signal subOrNode(string url, string text)          // an address that may be either: asked
    signal goPage(string page)
    property string tryHost: ""                        // an address to put to 试一试 (from a connection)
    property string backupPassword: ""                 // its password, when the one who hands it over knows it
    property string backupFile: ""                     // a backup dropped on the window, for 数据与备份
    function localPath(url) { return decodeURIComponent(String(url).replace(/^file:\/\/\//, "")) }
    function importClipboard(text) {
        if (mock) return
        if (!text.trim()) { notice(I18n.t("剪贴板是空的"), "error"); return }
        if (importing) return
        importing = true
        Api.classifyText(text).then(function (c) {
            importing = false
            if (c.kind === "subscription") addSubscriptionFrom(c, text)
            else if (c.kind === "nodes") importNodes(text)
            else notice(I18n.t("没有找到可以导入的节点或订阅"), "error")
        }, function () { importing = false; notice(I18n.t("没有找到可以导入的节点或订阅"), "error") })
    }
    function importNodes(text) { tracked(Api.importText(text, currentGroupId)).then(function (m) { notice(m, "success"); nodesAdded() }, fail) }
    function addSubscriptionFrom(c, text) {
        var url = c.url || ""
        if (c.likelyProxy) { subOrNode(url, text); return }
        // A name goes along only when the link itself carries one (c.named): without one
        // the core names the group after what the provider calls the subscription.
        var name = c.named && c.name ? c.name : ""
        notice(name ? I18n.tf("正在获取订阅「{0}」…", name) : I18n.t("正在获取订阅…"), "info")
        tracked(Api.addSubscriptionAuto(url, name)).then(function (r) {
            notice(r.message || I18n.t("订阅已添加"), "success")
            nodesAdded()
        }, fail)
    }
    // files dropped on the window or picked: what each of them is decides
    function importFiles(paths) {
        if (mock || !paths.length) return
        var path = paths[0], rest = paths.slice(1)
        var next = function () { importFiles(rest) }
        Api.inspectFile(path).then(function (f) {
            if (f.kind === "backup") { backupFile = path; settingsSection = "backup"; goPage("settings") }   // the import of 数据与备份 takes over
            else if (f.kind === "config") tracked(Api.importConfigFile(path)).then(function (m) { notice(m, "success"); goPage("nodes"); nodesAdded(); next() }, function (e) { fail(e); next() })
            else if (f.kind === "subscription") { addSubscriptionFrom(f.link, f.link.url || ""); next() }
            else if (f.kind === "nodes") tracked(Api.importLinksFile(path, currentGroupId)).then(function (m) { notice(m, "success"); nodesAdded(); next() }, function (e) { fail(e); next() })
            else next()
        }, function (e) { fail(e); next() })
    }
    function updateSubscriptions() {
        if (mock) return
        notice(I18n.t("正在更新全部订阅…"), "info")
        // (not a tick when one of them failed: its row says why)
        tracked(Api.updateAllSubscriptions()).then(m => notice(m, groupList.some(g => g.url && (g.updateError || g.partial)) ? "info" : "success"), fail)
    }
    function openDataDir() { if (!mock) Api.openDataDir().catch(fail) }
    function refreshExit() { if (!mock) Api.refreshExit() }
    function quit() { if (mock) Qt.exit(0); else Api.quit() }

    // the tray menu lists every group's nodes: fetched when it opens
    function loadTrayGroups() {
        if (mock) return
        var list = groupList, out = [], left = list.length
        if (!left) { groups = []; return }
        list.forEach(function (g, i) {
            Api.getProfiles(g.id).then(function (ps) {
                out[i] = { id: g.id, name: groupName(g), count: ps.length, nodes: ps.map(p => ({ id: p.id, name: bareName(p.name), country: flagOf(p), latency: p.latency, fav: !!p.favorite })) }
                if (--left === 0) groups = out
            }, function () { if (--left === 0) groups = out.filter(x => x) })
        })
        Api.getPolicies().then(ps => policyCount = ps.length, function () {})
    }

    // the country a node's flag shows (Settings.countrySource says which detection counts)
    function flagOf(p) { return Places.ofNode(p, settings.countrySource) }
    // the interface's language, for country names
    readonly property string language: settings.language || "zh-CN"

    // the look the user chose (设置 → 外观)
    // Main.qml sets this: it lays a picture of the window over it, calls what it is
    // given, and lets the picture fade away, so that a change of the whole look
    // (light / dark, one colour / two) comes in softly instead of all at once.
    property var themeFade: null
    property bool themeFading: false
    property string lookApplied: ""
    function applyTheme() {
        var s = settings
        var dark = s.theme === "dark" || (s.theme !== "light" && Qt.styleHints.colorScheme === Qt.ColorScheme.Dark)
        var duo = s.themeStyle === "duo" && !!s.accentColor2
        if (themeFading) return          // the change under way takes the newest settings when it is applied
        // Every choice that repaints the whole window comes in softly: light / dark, one
        // colour / two, the colours themselves, the background picture and its blur, glass or
        // solid, Mica. (Not what a slider sets: that changes with every step of the drag.)
        var look = [dark, duo, s.accentColor || "", duo ? s.accentColor2 || "" : "", !!s.mica, !!s.solidUI, s.background || "", s.backgroundBlur || ""].join("|")
        var changed = lookApplied !== "" && look !== lookApplied
        lookApplied = look
        if (themeFade && ready && windowVisible && changed) {
            themeFading = true
            themeFade(function () { themeFading = false; applyThemeNow() })
            return
        }
        applyThemeNow()
    }
    function applyThemeNow() {
        var s = settings
        Theme.dark = s.theme === "dark" || (s.theme !== "light" && Qt.styleHints.colorScheme === Qt.ColorScheme.Dark)
        if (s.accentColor) Theme.accent = s.accentColor
        Theme.duo = s.themeStyle === "duo" && !!s.accentColor2
        if (s.accentColor2) Theme.accentSecond = s.accentColor2
        Theme.mica = !!s.mica
        Theme.glassOn = !s.solidUI
        Theme.glassLevel = s.glassLevel || 0
        Theme.lightLevel = s.lightLevel === undefined ? 20 : s.lightLevel
        Theme.darkLevel = s.darkLevel === undefined ? 60 : s.darkLevel
        Theme.background = s.background && dataDir ? "file:///" + dataDir.replace(/\\/g, "/") + "/" + s.background : ""
        Theme.glass = Math.min(100, Math.max(30, s.backgroundOpacity || 78))
        Theme.backgroundBlur = s.backgroundBlur === "none" ? 0 : s.backgroundBlur === "strong" ? 24 : 8
    }
    property Connections systemTheme: Connections {
        target: Qt.styleHints
        enabled: !session.mock
        function onColorSchemeChanged() { session.applyTheme() }
    }

    // The calls whose failure offers 重试: asking again is all there is to them
    // (what they change reaches the interface by itself, and they answer with
    // the message to show).
    readonly property var retryable: ["UpdateSubscription", "UpdateAllSubscriptions"]
    function fail(e) {
        var text = String(e && e.message ? e.message : e).split("\n")[0]
        if (!e || !e.title) { notice(text, "error"); return }
        failed({ text: text, title: e.title, detail: e.detail || "", call: e.retry && retryable.indexOf(e.method) >= 0 ? { method: e.method, params: e.params } : null })
    }
    function again(call) { tracked(Api.call(call.method, call.params)).then(function (m) { if (m) notice(String(m), "success") }, fail) }
    function groupName(g) { return g.default ? I18n.t("默认分组") : g.name }

    // ------------------------------------------------------------ from the core

    readonly property var typeNames: ({
        shadowsocks: "Shadowsocks", vmess: "VMess", vless: "VLESS", trojan: "Trojan", hysteria2: "Hysteria2", hysteria: "Hysteria",
        tuic: "TUIC", anytls: "AnyTLS", socks: "SOCKS", http: "HTTP", wireguard: "WireGuard", ssh: "SSH", shadowtls: "ShadowTLS",
        naive: "NaiveProxy", mieru: "Mieru", juicity: "Juicity", trusttunnel: "TrustTunnel", "masque-client": "MASQUE", "openvpn-client": "OpenVPN", chain: I18n.t("链式")
    })
    // what a node's protocol is called (AmneziaWG is a WireGuard node with its own settings)
    function typeName(p) {
        if (!p) return ""
        if (p.type === "wireguard" && p.outbound && p.outbound.amnezia && Object.keys(p.outbound.amnezia).length > 0) return "AmneziaWG"
        return typeNames[p.type] || p.type
    }
    function serverOf(ob) {
        if (!ob) return ""
        var server = ob.server, port = ob.server_port
        // a WireGuard node (AmneziaWG too) has its servers as peers: the first one
        if (!server && ob.peers && ob.peers.length > 0 && ob.peers[0]) { server = ob.peers[0].address; port = ob.peers[0].port }
        if (!server) return ""
        var host = String(server).indexOf(":") >= 0 ? "[" + server + "]" : server
        return port ? host + ":" + port : host
    }
    // a name without the flag emoji some subscriptions put in front
    function bareName(name) { return String(name).replace(/^\s*(?:[\uD83C][\uDDE6-\uDDFF]){2}\s*/, "").trim() || name }

    function applyState(st) {
        var wasRunning = running, wasGroup = currentGroupId, wasSelected = selectedNode
        // (with the changes the core has not answered yet, see patchThen)
        var now = withPatches(st.settings)
        showSettings(now)
        schemes = st.schemes || []
        schemesMixed = st.schemesMixed || 0
        running = st.running
        if (running) connectError = null
        applyAutoFailed(st.autoConnectFailed || null)
        applyUnused(st.ruleSetsUnused || null, !ready)
        proxyMode = st.proxyMode
        startedAt = st.startedAt || 0
        I18n.language = now.language || "zh-CN"
        groupList = st.groups
        dataDir = st.dataDir || ""
        corePath = st.corePath || ""
        coreFound = st.coreFound !== false
        elevated = !!st.elevated
        serviceReady = !!st.serviceReady
        encryption = st.encryption || ""
        var wasLocked = locked
        locked = !!st.locked
        selectedPolicy = st.selectedPolicy || 0
        if (wasLocked && !locked) { loadProfiles(); loadNode() }
        applyTheme()
        currentGroupId = st.currentGroupId
        selectedNode = st.selectedId
        // "testing" is set for a download test too: the latency strip is not for that one
        testing = st.testing && !st.speedTesting
        if (!running) {
            down = 0; up = 0; totalDown = 0; totalUp = 0; connections = 0; connList = []; connPrev = ({})
            routeProxy = 0; routeDirect = 0; steps = []
            closedSteps = ({}); seenConns = ({}); closedProxy = 0; closedDirect = 0
        }
        if (!ready || wasGroup !== currentGroupId) loadProfiles()
        if (!ready || wasSelected !== selectedNode) loadNode()
        // which member a group in use has picked changes with the connection
        if (selectedPolicy !== 0) loadPolicies()
        if (running && !wasRunning) Api.getExitInfo().then(applyExit, function () {})
        ready = true
    }

    function loadProfiles() {
        var all = allNodes, group = all ? 0 : currentGroupId
        Api.getProfiles(group).then(function (list) {
            if (all !== allNodes || (!all && group !== currentGroupId)) return
            list = list || []
            // the flag each row shows: detected, or read from the name
            list.forEach(dress)
            profiles = list
        }, function () {})
    }

    function loadNode() {
        if (mock) return
        var want = shownNode
        if (!want) { hasNode = false; node = { id: 0, name: "", type: "", latency: 0, server: "", country: "" }; services = unlockOf(null); checkedAgo = ""; checkedShort = ""; return }
        Api.getProfile(want).then(function (p) { if (want === shownNode) applyNode(p) }, function () { hasNode = false })
    }
    function applyNode(p) {
        hasNode = true
        node = { id: p.id, name: bareName(p.name), type: typeName(p), latency: p.latency, server: serverOf(p.outbound), country: flagOf(p) }
        services = unlockOf(p)
        checkedAgo = p.unlockAt ? ago(p.unlockAt) + I18n.t("检测", "after") : I18n.t("还没有检测过这个节点能解锁哪些服务")
        checkedShort = p.unlockAt ? checkedAgo : I18n.t("尚未检测")
    }
    function ago(at) {
        var s = Math.max(0, Date.now() / 1000 - at)
        return s < 60 ? I18n.t("刚刚") : s < 3600 ? Math.floor(s / 60) + I18n.t(" 分钟前") : s < 86400 ? Math.floor(s / 3600) + I18n.t(" 小时前") : Math.floor(s / 86400) + I18n.t(" 天前")
    }
    // every service, checked or not, so that the card keeps its shape
    function unlockOf(p) {
        return unlockServices.map(function (sv) {
            var r = p && p.unlock ? p.unlock.find(x => x.service === sv.id) : null
            if (!r) return { name: sv.name, text: I18n.t("未检测"), kind: "none" }
            var region = r.region ? " · " + r.region : ""
            if (r.status === "yes") return { name: sv.name, text: I18n.t("可用") + region, kind: "good" }
            if (r.status === "partial") return { name: sv.name, text: (r.note === "originals" ? I18n.t("仅自制剧") : I18n.t("部分可用")) + region, kind: "mid" }
            if (r.status === "no") return { name: sv.name, text: I18n.t("不可用"), kind: "bad" }
            // (the check could not tell: neither works nor fails)
            if (r.status === "unknown") return { name: sv.name, text: I18n.t("未知"), kind: "none" }
            return { name: sv.name, text: I18n.t("检测失败"), kind: "none" }
        })
    }
    function applyExit(e) {
        exit = { ip: e.ip || "", country: e.country || "", place: Places.name(e.country || "", language), asn: e.asn || 0, org: e.org || "", latency: e.latency || 0, checking: !!e.checking, error: e.error || "", failed: e.failed || "" }
    }

    // ---- how the traffic was routed: connections that have closed still count
    property var closedSteps: ({})
    property var seenConns: ({})
    property real closedProxy: 0
    property real closedDirect: 0

    function stepOf(c) {
        var m = Labels.match(c)
        var hops = (c.chains || []).slice().reverse().filter(h => h.indexOf("nb-step:") !== 0 && h !== "proxy")
        var last = hops.length ? hops[hops.length - 1] : ""
        var direct = last === "direct" || !hops.length
        return { step: m.text, tag: m.tag, exit: direct ? I18n.t("直连") : hops.map(bareName).join(" → "), code: direct ? "" : Places.guess(last), direct: direct, bytes: c.upload + c.download }
    }
    function applyConnections(res) {
        totalDown = res.downloadTotal
        totalUp = res.uploadTotal
        connections = res.connections.length
        if (!connPaused) {
            var at = Date.now(), prev = connPrev, next = {}
            connList = res.connections.map(function (c) {
                var p = prev[c.id], dt = p ? Math.max(0.2, (at - p.at) / 1000) : 0
                next[c.id] = { up: c.upload, down: c.download, at: at }
                var step = stepOf(c), md = c.metadata || {}
                return { id: c.id, network: String(md.network || "").toUpperCase(), host: (md.host || md.destinationIP || "") + (md.destinationPort ? ":" + md.destinationPort : ""),
                         process: String(md.processPath || "").split(/[\\/]/).pop().replace(/ \(.*\)$/, ""), step: step.step, tag: step.tag, exit: step.exit, code: step.code, direct: step.direct,
                         up: c.upload, down: c.download, upSpeed: p ? (c.upload - p.up) / dt : 0, downSpeed: p ? (c.download - p.down) / dt : 0, start: Date.parse(c.start) }
            })
            connPrev = next
        }
        var now = {}, all = {}, proxy = closedProxy, direct = closedDirect
        function add(map, s) { var k = s.step + "\u0000" + s.exit; if (map[k]) map[k].bytes += s.bytes; else map[k] = Object.assign({}, s) }
        res.connections.forEach(function (c) { now[c.id] = true; seenConns[c.id] = stepOf(c) })
        for (var id in seenConns) {
            var s = seenConns[id]
            if (now[id]) continue
            add(closedSteps, s)
            if (s.direct) closedDirect += s.bytes; else closedProxy += s.bytes
            delete seenConns[id]
        }
        proxy = closedProxy; direct = closedDirect
        for (var k in closedSteps) add(all, closedSteps[k])
        for (var live in seenConns) { add(all, seenConns[live]); if (seenConns[live].direct) direct += seenConns[live].bytes; else proxy += seenConns[live].bytes }
        steps = Object.keys(all).map(k => all[k]).sort((a, b) => b.bytes - a.bytes).slice(0, 5)
        routeProxy = proxy
        routeDirect = direct
    }

    function onEvent(name, data) {
        switch (name) {
        case "state": applyState(data); break
        case "profiles": loadProfiles(); loadNode(); loadPolicies(); break
        case "traffic":
            quiet.up = data.up; quiet.down = data.down
            quiet.history.push({ up: data.up, down: data.down })
            if (quiet.history.length > 60) quiet.history.shift()
            if (onScreen) { down = data.down; up = data.up; history = quiet.history.slice() }
            break
        case "latency":
            if (data.skipped) break
            testDone = Math.min(testTotal, testDone + 1)
            testActive = Math.max(0, testActive - 1)
            nodeLatency(data.id, data.latency)
            nodeResult(data.id, data.latency, data.kind || "", data.error || "")
            var tested = profiles.find(x => x.id === data.id)
            if (tested) { tested.latency = data.latency; tested.latencyKind = data.kind || tested.latencyKind; tested.latencyError = data.error || "" }
            // the tray menu's copy of the nodes, only while it is open (it is read again when it opens)
            if (trayOpen) groups = groups.map(g => g.nodes.some(n => n.id === data.id) ? Object.assign({}, g, { nodes: g.nodes.map(n => n.id === data.id ? Object.assign({}, n, { latency: data.latency }) : n) }) : g)
            if (data.id === node.id) node = Object.assign({}, node, { latency: data.latency })
            break
        case "latency-begin":
            testing = true
            testKind = data.mode || settings.testMode || "url"
            testTotal = (data.ids || []).length; testDone = 0; testActive = 0; testCurrent = 0
            testNames = data.names || {}; testGroup = data.group || ""
            ;(data.ids || []).forEach(function (id) { nodeBusy(id, 3) })
            break
        case "latency-start": testCurrent = data; testActive++; nodeBusy(data, 1); break
        case "latency-done": testing = false; testKind = ""; testActive = 0; testCurrent = 0; nodeBusy(0, 0); loadProfiles(); break
        case "speed-begin":
            speedTesting = true
            speedTotal = (data.ids || []).length; speedDone = 0; speedCurrent = 0
            speedNames = data.names || {}; speedGroup = data.group || ""
            ;(data.ids || []).forEach(function (id) { delete speeds[id]; nodeSpeed(id, 0); nodeBusy(id, 4) })
            speedRev++
            break
        case "speed-start": speedCurrent = data; nodeBusy(data, 2); break
        case "speed-tick": nodeSpeed(data.id, data.speed); break
        case "speed": speeds[data.id] = data; speedRev++; speedDone = Math.min(speedTotal, speedDone + 1); if (speedCurrent === data.id) speedCurrent = 0; nodeBusy(data.id, 0); nodeSpeed(data.id, data.speed > 0 ? data.speed : -1); break
        case "speed-done": speedTesting = false; speedCurrent = 0; nodeBusy(0, 0); break
        case "exitlookup-begin":
            exitTesting = true; exitTotal = (data.ids || []).length; exitDone = 0
            ;(data.ids || []).forEach(function (id) { nodeBusy(id, 5) })
            break
        case "exitlookup":
            exitDone = Math.min(exitTotal, exitDone + 1)
            var looked = profiles.find(x => x.id === data.id)
            if (looked) { looked.exitIp = data.ip || ""; looked.exitCountry = data.country || ""; looked.exitError = data.error || ""; looked.exitFamily = settings.exitFamily || "" }
            nodeBusy(data.id, 0); nodeExit(data.id, data.ip || "", data.country || "", data.error || "")
            break
        case "exitlookup-done": exitTesting = false; nodeBusy(0, 0); loadProfiles(); break
        case "results-cleared":
            (data.ids || []).forEach(function (id) {
                if (data.speed) { delete speeds[id]; speedRev++; nodeSpeed(id, 0) }
                if (data.latency) nodeLatency(id, 0)
            })
            break
        case "exit": applyExit(data); break
        case "update": if (data.app && data.app.hasUpdate && data.app.latest !== settings.updateIgnored) { updateInfo = data.app; updateWanted() } break
        case "update-state":
            var was = updateState.phase || ""
            updateState = data
            if (data.phase === "ready" && was === "downloading") updateWanted()
            break
        case "logs": appendLogs(data); break
        case "import-skipped": gatherSkipped(data); break
        case "deduped": if (data && data.count > 0) { deduped = data; if (userImports > 0) dedupedOffer() } break
        // 打开时自动连接 did not work (also in the state: applyAutoFailed)
        case "auto-connect-failed": applyAutoFailed(data); break
        // rule sets the connection went without: { items: [{ name, tag, reason }] }
        case "rulesets-unused": applyUnused(data ? data.items : null, true); break
        case "navigate": goPage(String(data)); break
        // a node's server name could not be looked up with the direct DNS: its subscription may need a DNS of its own
        case "node-dns-failed":
            var failed = groupList.find(x => x.id === data.groupId)
            if (failed) notice(I18n.tf("无法解析节点地址 {0}。有的机场要求用它自己的 DNS 解析节点，可以给“{1}”单独设置节点域名 DNS，不影响其他订阅。", data.host, groupName(failed)), "error")
            break
        // one node's services were checked: its row keeps the result (the list is not rebuilt for it)
        case "unlock-begin": unlockRunning = true; unlockIds = data.ids || []; break
        case "unlock":
            var checked = profiles.find(x => x.id === data.id)
            if (checked && data.results) { checked.unlock = data.results; checked.unlockAt = data.at }
            unlockIds = unlockIds.filter(x => x !== data.id)
            nodeUnlock(data.id)
            break
        case "unlock-done": unlockBusy = false; unlockRunning = false; unlockIds = []; nodeUnlock(0); loadNode(); break
        case "error": notice(String(data), "error"); break
        // a serious error: the proxy core ended by itself (ReportDialog)
        case "crash": crash = data; reportWanted(); break
        case "stall": stall = data || {}; break
        case "notice":
            if (data.kind === "error" && data.title) failed({ text: data.text, title: data.title, detail: data.detail || "", call: null })
            else notice(data.text, data.kind === "warn" ? "info" : data.kind)
            break
        case "window": windowWanted(!!data.show); break
        case "tray-menu": trayMenuWanted(data && data.x !== undefined ? data.x : -1, data && data.y !== undefined ? data.y : -1); break
        case "quit": Qt.exit(0); break
        }
    }

    property Connections coreEvents: Connections {
        target: Core
        enabled: !session.mock
        function onEvent(name, data) { session.onEvent(name, data) }
        function onConnectedChanged() { if (Core.connected) session.start(); else session.ready = false }
    }

    function start() {
        Api.unlockServices().then(function (list) { unlockServices = list || [] }, function () {}).then(function () {
            return Api.getState()
        }).then(applyState, fail).then(checkOldService)
        loadStall()
        loadPolicies()
        Api.takeUpdated().then(function (u) { if (u) { updated = u; updateWanted() } }, function () {})
        // what a run that ended badly left: NextBox's own process, or the interface's
        Api.takeCrash().then(function (c) {
            if (c) { crash = c; reportWanted(); return }
            var ui = AppInfo.takeCrash()
            if (ui) { crash = { kind: "ui", what: I18n.t("界面意外退出"), time: Date.now() / 1000, version: "NextBox " + AppInfo.version, doing: "", detail: ui }; reportWanted() }
        }, function () {})
        Api.getUpdateState().then(function (s) { updateState = s }, function () {})
        Api.getLogs().then(function (b) { logLines = b.lines.slice(-logLimit); logNext = b.next }, function () {})
        Api.uiReady()
    }

    // the connections are asked for while connected and on screen
    property Timer poll: Timer {
        interval: 2000
        repeat: true
        running: !session.mock && session.running && session.windowVisible && !session.windowMinimized
        triggeredOnStart: true
        onTriggered: Api.getConnections().then(session.applyConnections, function () {})
    }
    // the clock of the running time: only while something that shows it is on screen
    property bool trayOpen: false
    onTrayOpenChanged: if (trayOpen) now = Date.now()
    onWindowVisibleChanged: if (windowVisible) now = Date.now()
    onWindowMinimizedChanged: if (!windowMinimized) now = Date.now()
    property Timer clock: Timer {
        interval: 1000
        repeat: true
        running: session.mock || session.onScreen
        onTriggered: { session.now = Date.now(); if (session.mock) session.syncMock() }
    }

    // ------------------------------------------------------------ --mock
    function syncMock() {
        running = Mock.running; busy = Mock.busy; proxyMode = Mock.proxyMode
        startedAt = Mock.startedAt
        mockShow()
        schemes = Mock.schemes
        listen = Mock.listen; hasNode = true; node = Object.assign({ id: Mock.selectedNode }, Mock.node); selectedNode = Mock.selectedNode
        groups = Mock.groups; policyCount = Mock.policyCount
        down = Mock.down; up = Mock.up; history = Mock.history
        totalDown = Mock.totalDown; totalUp = Mock.totalUp; connections = Mock.connections
        exit = Object.assign({ checking: false, error: "", place: Places.name(Mock.exit.country, "zh-CN") }, Mock.exit)
        services = Mock.services; checkedAgo = Mock.checkedAgo; checkedShort = Mock.checkedAgo
        routeProxy = Mock.routeProxy; routeDirect = Mock.routeDirect; steps = Mock.steps
        if (logLines.length === 0) logLines = Mock.logs
        ready = true
    }
    Component.onCompleted: {
        if (mock) syncMock()
        else if (Core.connected) start()
    }
}
