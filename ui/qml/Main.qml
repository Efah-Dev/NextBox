import QtQuick
import QtCore
import QtQuick.Shapes
import QtQuick.Effects
import NextBox

Window {
    id: win
    property string startPage: "home"
    property bool startDark: false
    // the section of the settings to open at (an interface opened again at another size)
    property string startSection: ""
    // ---- 界面大小: the sizes offered, those this screen has room for, and opening again at one
    readonly property var scaleSteps: [90, 100, 110, 125, 150]
    readonly property var scaleFits: scaleSteps.filter(s => s <= 100 || s <= AppInfo.uiScaleMax)
    // The interface opens again where it is now. Only this process: the core, the
    // connection and the tests it runs go on meanwhile.
    function reopenHere() {
        if (AppInfo.mock) return
        var args = ["--page", win.page]
        // the section of the settings that is open (the page keeps it; Session.settingsSection only hands one over)
        var section = win.page === "settings" && stack.currentItem && stack.currentItem.section ? stack.currentItem.section : ""
        if (section) args = args.concat(["--section", section])
        AppInfo.reopen(args)
    }
    // Ctrl + / − / 0: a size larger, smaller, or 100 %
    function stepScale(by) {
        if (AppInfo.mock) return
        var now = scaleFits.indexOf(AppInfo.uiScale)
        if (now < 0) now = scaleFits.indexOf(100)
        var next = by === 0 ? 100 : scaleFits[Math.max(0, Math.min(scaleFits.length - 1, now + by))]
        if (next === AppInfo.uiScale && next === AppInfo.uiScaleWanted) return
        AppInfo.wantUiScale(next)
        if (next !== AppInfo.uiScale) reopenHere()
    }
    Shortcut { sequences: ["Ctrl++", "Ctrl+="]; onActivated: win.stepScale(1) }
    Shortcut { sequence: "Ctrl+-"; onActivated: win.stepScale(-1) }
    Shortcut { sequence: "Ctrl+0"; onActivated: win.stepScale(0) }
    property bool startDebug: false
    property bool startOffline: false
    property string page: startPage

    // The window appears with its first page drawn from real data, not empty
    // and then filling in: it stays hidden until the core has answered (or a
    // few seconds have passed, when it shows why it cannot).
    // The window opens where it was, as large as it was, and maximised if it was
    // (its place is kept by WindowPlace, see main.cpp, which hands over startMaximized).
    property bool startMaximized: false
    // maximised when it was last on screen: hidden to the tray or minimised, it comes back so
    property bool wasMax: startMaximized
    onVisibilityChanged: { if (win.visibility === Window.Maximized) wasMax = true; else if (win.visibility === Window.Windowed) wasMax = false; Session.windowMinimized = win.visibility === Window.Minimized }
    function showAsWas() { if (wasMax) showMaximized(); else show() }
    visible: AppInfo.mock && !startMaximized
    property bool revealed: AppInfo.mock
    property string startTrayMenu: ""
    function reveal() { if (revealed) return; revealed = true; showAsWas() }
    // The state has arrived: the window appears, with its pages. Started for the
    // tray menu alone (--tray-menu=x,y, by the core when no interface ran), the
    // menu opens at that point instead and the window stays away until asked for.
    property bool begun: false
    function begin() {
        if (begun || !Session.ready) return
        begun = true
        if (startTrayMenu !== "") {
            var at = startTrayMenu.split(",")
            revealed = true
            Session.windowVisible = false
            stack.suspended = true
            openTray(parseInt(at[0]), parseInt(at[1]))
            return
        }
        stack.suspended = false
        Qt.callLater(reveal)
    }

    property Timer revealAnyway: Timer { interval: 3000; running: !AppInfo.mock && win.startTrayMenu === ""; onTriggered: { stack.suspended = false; win.reveal() } }
    title: "NextBox"
    minimumWidth: 920
    minimumHeight: 620
    // Where Windows can draw Mica behind a window it always does, and the window
    // is always see-through: the base below covers it unless Mica is chosen.
    // Switching it is then a fade of that base. (Asking Windows for the backdrop
    // and making the window see-through at the moment of the switch were two
    // steps a frame apart, and the window flashed between them.)
    color: WindowFrame.micaSupported ? "transparent" : Theme.hasBackground ? "#000000" : Theme.bg
    readonly property bool micaOn: WindowFrame.micaSupported
    readonly property bool micaDark: Theme.dark
    function applyMica() { WindowFrame.setMica(micaOn, micaDark) }
    onMicaOnChanged: applyMica()
    onMicaDarkChanged: applyMica()
    flags: Qt.Window | Qt.FramelessWindowHint | Qt.WindowMinMaxButtonsHint | Qt.WindowSystemMenuHint

    // the close button sends the window to the tray; 退出 in the tray menu quits
    onClosing: close => {
        close.accepted = false
        if (AppInfo.mock || Session.settings.closeToTray !== false) toTray()
        else Session.quit()
    }
    Component.onCompleted: { if (AppInfo.mock && startMaximized) showMaximized(); if (startSection !== "") Session.settingsSection = startSection; if (AppInfo.mock && Qt.application.arguments.indexOf("--en") >= 0) I18n.language = "en"; for (var i = 0; i < Qt.application.arguments.length; i++) if (Qt.application.arguments[i].indexOf("--tray-menu=") === 0) startTrayMenu = Qt.application.arguments[i].slice(12); if (startDark || AppInfo.mock) Theme.dark = startDark; win.applyMica(); if (Qt.application.arguments.indexOf("--x-solid") >= 0) Theme.glassOn = false; Qt.callLater(win.begin); if (Qt.application.arguments.indexOf("--mica") >= 0) Theme.mica = true; applyMica(); if (startOffline && AppInfo.mock) { Mock.running = false; Session.syncMock() } }
    // Closing to the tray keeps the process and lets everything else go: the
    // pages, and with them the scene graph and the graphics resources
    // (persistentSceneGraph and persistentGraphics are off, see main.cpp).
    function toTray() { Session.windowVisible = false; stack.suspended = true; hide(); AppInfo.trimSoon() }
    // In the background (another window has the focus, or this one is
    // minimised) for a few seconds: the memory left over from starting up and
    // from pages no longer shown goes back to the system (AppInfo.rest). The
    // wait is counted in C++: a QML Timer stands still while the window is minimised.
    readonly property bool inBackground: visible && (!active || visibility === Window.Minimized)
    onInBackgroundChanged: AppInfo.restSoon(inBackground)
    function fromTray() { Session.windowVisible = true; stack.suspended = !AppInfo.mock && !Session.ready; revealed = true; showAsWas(); raise(); requestActivate() }
    // --probe-act: what a click would do, for the probes
    function probeAct(what) {
        // film:<action>: the action five times slower, while the probe takes stills of it
        if (what.indexOf("film:") === 0) { Motion.scale = 5; probeAct(what.slice(5)); return }
        // clear:<action>: with the glass at its clearest, where what is behind a pane shows most
        if (what.indexOf("clear:") === 0) { Theme.glassLevel = 100; probeAct(what.slice(6)); return }
        if (what === "connect") Session.toggle()
        else if (what === "test") Session.testGroup()
        else if (what === "mode-rule") Session.setRouteMode("rule")
        else if (what === "mode-global") { Session.setRouteMode("global"); win.page = "route" }
        else if (what === "policy-home") { Session.policies = [{ id: 7, name: "新加坡 手选", mode: "select", selected: 2, now: 0, pinned: 0, nodes: [{ id: 2, name: "示例节点 新加坡 02", latency: 61 }, { id: 3, name: "示例节点 新加坡 03", latency: 88 }] }]; Session.selectedPolicy = 7 }
        else if (what === "rescale") { AppInfo.wantUiScale(125); reopenHere() }
        // to the tray and back (a maximised window comes back maximised)
        else if (what === "trayround") { toTray(); later.run(function () { win.fromTray() }, 1500) }
        else if (what === "stall-now") Session.stall = { now: { id: "20261220-211408", start: Session.now / 1000 - 18, end: 0, seconds: 18, dur: "", verdict: "", label: "", text: "" } }
        else if (what === "stall-last") Session.stall = { last: Mock.stalls.find(s => s.id === "20261220-211408") }
        else if (what === "stall-core") Session.stall = { last: Mock.stalls.find(s => s.id === "20261220-223140") }
        // (3.1.1) a record that says itself that it is not for us: no 去反馈, whatever its verdict
        else if (what === "stall-noreport") Session.stall = { last: Mock.stalls.find(s => s.id === "20261221-073000") }
        // stall-open:<id>: the record of that id (the sample has one for each state, see Mock.stallRecordOf)
        else if (what.indexOf("stall-open:") === 0) Session.openStall(what.slice(11))
        // (3.1.1) connections to the node that went dead: the node's line, so nothing asks for a report
        else if (what === "stall-conn") Session.stall = { last: { id: "20261229-073430", start: 1798500870, end: 1798500896, seconds: 26, dur: Mock.stalls[1].dur, verdict: "conn", label: "节点连接中断", text: "到这个节点的旧连接断了，新开一条是通的，已自动重新连接。偶尔出现不用管，经常出现可以换个节点。" } }
        else if (what === "stall-conn-open") { Session.stallRecord = Object.assign({}, Mock.stallRecord, { verdict: "conn", label: "节点连接中断", text: "到这个节点的旧连接断了，新开一条是通的，已自动重新连接。偶尔出现不用管，经常出现可以换个节点。" }); Session.stallWanted() }
        else if (what === "stall") Session.openStall("20261220-211408")
        else if (what === "report") Session.report(I18n.t("“示例.txt”不是 NextBox 能导入的文件"))
        else if (what === "crash") { Session.crash = { kind: "core", what: I18n.t("代理内核意外退出") + "（exit status 2）", time: 1797800048, version: "NextBox 3.0.0 · NextBox-core 1.0.0（sing-box 1.15.0-beta.1）", doing: I18n.t("TUN 模式") + " · " + I18n.t("规则分流") + " · " + I18n.t("节点类型 ") + "hysteria2", detail: "panic: runtime error: invalid memory address or nil pointer dereference\ngoroutine 412 [running]:\nprotocol/hysteria2.(*Outbound).DialContext(...)\n\tprotocol/hysteria2/outbound.go:142 +0x1f4" }; Session.reportWanted() }
        else if (what === "update") { Session.updateInfo = { current: "3.0.0-beta.1", latest: "3.0.0-beta.2", url: "", notes: I18n.t("### 修复\n- 示例条目一\n- 示例条目二") }; updateDialog.open() }
        else if (what === "smooth") { Session.settingsSection = "diag"; win.page = "settings"; smoothProbe.restart() }
        else if (what === "ruletip") Session.ruleTip = true
        // (3.1.1) the TUN on while 系统代理 is chosen: its row and its pill are dimmed
        else if (what === "tun-on") { Mock.setQuick("tun", true); Mock.systemProxy = true; Session.syncMock() }
        // the log opened by the home page's link, left, and opened again by its tab: the level stays
        else if (what === "loglink-back") { stack.currentItem.probe("loglink"); later.run(function () { win.page = "home"; later.run(function () { win.page = "logs" }, 700) }, 900) }
        // a setting of the 分流 page found by 搜索设置
        else if (what.indexOf("find-route:") === 0) { win.page = "settings"; later.run(function () { stack.currentItem.probe("goto:" + what.slice(11)) }, 700) }
        else if (what === "skipped") { Session.skipped = { count: 7, reasons: [{ reason: "mKCP 是 Xray 专有的传输方式，sing-box 内核不支持", count: 4 }, { reason: "暂不支持 XHTTP 的上下行分离（downloadSettings）", count: 2 }, { reason: "不支持的 ss 插件 xray-plugin", count: 1 }], items: [{ name: "香港 01 mKCP", reason: "mKCP 是 Xray 专有的传输方式，sing-box 内核不支持" }, { name: "香港 02 mKCP", reason: "mKCP 是 Xray 专有的传输方式，sing-box 内核不支持" }, { name: "日本 01", reason: "暂不支持 XHTTP 的上下行分离（downloadSettings）" }, { name: "美国 03 SS", reason: "不支持的 ss 插件 xray-plugin" }] }; skippedDialog.open() }
        else if (what === "toast-act") { toasts.offer("skipped", ""); toasts.show(I18n.t("“示例订阅”更新完成：128 个节点") + I18n.t("，%d 个未导入").replace("%d", 7), "success") }
        // the system's file dialogs (a script outside answers them)
        else if (what === "pickfile") console.log("picked " + JSON.stringify(AppInfo.pickFiles("NextBox pick test", "JSON (*.json)|*.json|All (*.*)|*.*", true)))
        else if (what === "picksave") console.log("saved " + JSON.stringify(AppInfo.pickSave("NextBox save test", "JSON (*.json)|*.json", "nextbox-test.json", "json")))
        else if (what === "updpill") { Session.updateInfo = { current: "3.0.0-beta.1", latest: "3.0.0-beta.2", url: "", notes: "" }; Session.updateState = { phase: "downloading", done: 31000000, total: 52000000, viaProxy: true } }
        else if (what === "nocore") { Session.coreFound = false; Session.corePath = "D:\\NextBox\\core\\sing-box.exe"; Session.logLines = ["12:00:01 WARN x", "12:00:02 ERROR y", "12:00:03 INFO z"] }
        else if (what === "country") countryDialog.open()
        else if (what === "privacy") privacyDialog.open()
        else if (what === "clash") { clashDialog.name = "示例订阅"; clashDialog.info = { nodes: 86, preview: { groups: ["自动选择", "香港", "日本", "流媒体", "AI"], rules: 412, ruleTotal: 430, sets: 6, dns: 4, subDns: { resolver: "223.5.5.5", remote: "https://dns.example.com/dns-query" }, skipped: ["a", "b"] }, current: null }; clashDialog.opt = { groups: true, rules: false, dns: true, subDns: true, subRemote: false }; clashDialog.open() }
        else if (what === "kind") { kindDialog.url = "http://203.0.113.8:8080"; kindDialog.open() }
        // duplicates an update left out: the message with 查看, and the list itself
        else if (what === "deduped" || what === "toast-dedup") {
            Session.deduped = { group: "示例订阅", groupId: 1, count: 6, items: [{ name: "香港 01 | 备用", same: "香港 01 IEPL" }, { name: "HK-01 (copy)", same: "香港 01 IEPL" }, { name: "日本 03 · 2 倍率", same: "日本 03" },
                                                                             { name: "剩余流量：120.5 GB", same: "套餐到期：2027-03-13" }, { name: "SG 02", same: "新加坡 02" }, { name: "US-LA-01", same: "Los Angeles 01" }] }
            if (what === "deduped") dedupedDialog.open()
            else { toasts.offer("deduped", ""); toasts.show("“示例订阅”更新完成：86 个节点，去掉了 6 个重复的", "success") }
        }
        // the longest message an import gives
        else if (what === "toast-import") toasts.show("已导入：分流规则、外观；更新了 2 个分组，新增 5 个节点、1 个分组代理", "success")
        // (3.1.1) an import that found nothing usable: the node it failed at and why, read whole
        else if (what === "toast-importfail") Session.fail({ message: Mock.importFail })
        else if (what === "toast-importfail2") Session.fail({ message: Mock.importFail2 })
        else if (what === "toast-unused") Session.applyUnused([{ name: "telegram", tag: "geosite-telegram", reason: "还没有下载到" }, { name: "流媒体", tag: "set-3", reason: "这个地址返回的是网页，不是规则文件。请找到文件的直接下载地址" }, { name: "zz", tag: "geoip-zz", reason: "没有这个 IP 归属地" }], true)
        else if (what === "toast-unused1") Session.applyUnused([{ name: "telegram", tag: "geosite-telegram", reason: "它的文件没能下载下来，这一步暂时被跳过。" }], true)
        else if (what === "duppolicies") { dupPolicyDialog.sets = [{ name: "日本 自动", count: 3, keep: 4, drop: [9, 14], used: true }, { name: "香港 下载最快", count: 2, keep: 5, drop: [10], used: false }, { name: "常用 手选", count: 2, keep: 6, drop: [11], used: true }]; dupPolicyDialog.open() }
        else if (what === "sortask") { sortDialog.ids = [1, 2, 3, 4, 5, 6, 7, 8]; sortDialog.open() }
        // the kinds of message there are: an offer, a success, a failure in one text, one the core explained (with 重试)
        else if (what === "toast") {
            toasts.push({ title: "有 3 个节点这个版本不支持", kind: "info", action: "skipped" })
            toasts.show(I18n.t("已复制到剪贴板"), "success")
            toasts.show("备用远程 DNS 的地址不能用：不支持的 DNS 协议 \"abc\"", "error")
            toasts.fail({ text: "下载订阅失败: Get \"https://example.com/sub\": context deadline exceeded", title: "下载订阅失败", detail: "对方在限定时间内没有回应。可以换个网络，或稍后再试。", call: { method: "UpdateSubscription", params: [1] } })
        }
        // the colour panel of 主题色, opened
        else if (what === "palette") { Session.settingsSection = "appearance"; win.page = "settings"; later.run(function () { stack.currentItem.probe("palette") }, 700) }
        // Mica on, then off again (the probe watches the screen meanwhile)
        else if (what === "mica") { Theme.mica = true; later.run(function () { Theme.mica = false }, 900) }
        // through the sections of the settings, while the frames are recorded
        else if (what === "sections") { win.page = "settings"; later.run(function () { Perf.start("sections"); sectionTour.step = 0; sectionTour.start() }, 500) }
        else if (what.indexOf("page-") === 0) win.page = what.slice(5)
        // there and back: the second visit shows the animation alone, without making the page
        else if (what.indexOf("bounce-") === 0) { var first = win.page; win.page = what.slice(7); bounce.back = first; bounce.restart() }
        else if (what === "error") Session.connectError = { code: "NB-NET-001", message: "listen tcp 127.0.0.1:2030: bind: Only one usage of each socket address is normally permitted." }
        // in-<section>:<what>: a section of the settings, then something opened in it
        else if (what.indexOf("in-") === 0) { var cut = what.indexOf(":"), inner = what.slice(cut + 1); Session.settingsSection = what.slice(3, cut); win.page = "settings"; later.run(function () { stack.currentItem.probe(inner) }, 900) }
        else if (what.indexOf("sec-") === 0) { Session.settingsSection = what.slice(4); win.page = "settings" }
        else if (stack.currentItem && stack.currentItem.probe) stack.currentItem.probe(what)
        else if (what === "ads") Session.setQuick("blockAds", !Session.quick.blockAds)
    }
    property Timer later: Timer { property var fn; function run(f, ms) { fn = f; interval = ms; restart() } onTriggered: fn() }
    property Timer sectionTour: Timer {
        property int step: 0
        readonly property var ids: ["dns", "appearance", "test", "general", "backup"]
        interval: 400; repeat: true
        onTriggered: { if (step >= ids.length) { stop(); Perf.stop(); return } stack.currentItem.section = ids[step++] }
    }
    // for the probe: a recording of two seconds, without anybody clicking
    property Timer smoothProbe: Timer { interval: 600; onTriggered: { Perf.start("probe"); smoothStop.restart() } }
    property Timer smoothStop: Timer { interval: 2200; onTriggered: Perf.stop() }
    property Timer bounce: Timer { property string back; interval: 900; onTriggered: { AppInfo.resetFrames(); win.page = back } }
    function probeScroll() { if (stack.currentItem && stack.currentItem.scrollForProbe) stack.currentItem.scrollForProbe() }

    // the two faint glows of the background, in the accent colours
    component Glow: Shape {
        property color tint
        property real rx
        property real ry
        width: ry * 2; height: ry * 2
        transform: Scale { xScale: rx / ry; origin.x: ry; origin.y: ry }
        ShapePath {
            strokeColor: "transparent"
            fillGradient: RadialGradient {
                centerX: ry; centerY: ry; focalX: ry; focalY: ry; centerRadius: ry
                GradientStop { position: 0; color: tint }
                GradientStop { position: 0.6; color: Theme.fade(tint, 0) }
            }
            PathAngleArc { centerX: ry; centerY: ry; radiusX: ry; radiusY: ry; startAngle: 0; sweepAngle: 360 }
        }
    }
    // The window's own edge, where Windows draws none (WindowFrame.ownEdge): a
    // fine line all around, over everything; not when the window fills the screen.
    Rectangle {
        z: 1000
        anchors.fill: parent
        visible: (WindowFrame.ownEdge || Theme.xp.indexOf("--x-ownedge") >= 0) && win.visibility !== Window.Maximized && win.visibility !== Window.FullScreen
        color: "transparent"
        border.width: 1
        border.color: Theme.dark ? Qt.rgba(1, 1, 1, 0.20) : Qt.rgba(31 / 255, 41 / 255, 55 / 255, 0.30)
    }
    // The scene: the background, the title bar and the pages. Glass panes
    // (menus, dialogs, messages) lie over it; they are clear, so it shows through.
    Item {
    id: scene
    anchors.fill: parent
    Component.onCompleted: Theme.backdrop = scene
    Rectangle {
        anchors.fill: parent
        visible: WindowFrame.micaSupported && !Theme.hasBackground && opacity > 0
        color: Theme.bgSolid
        opacity: Theme.seeThrough ? 0 : 1
        Behavior on opacity { NumberAnimation { duration: Motion.slow; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut } }
    }
    // a background picture lies under everything, blurred once; the cards over
    // it are see-through (Theme.card), dialogs stay solid
    Item {
        visible: Theme.hasBackground
        anchors.fill: parent
        Rectangle { anchors.fill: parent; color: "#000" }
        Image {
            id: picture
            anchors.fill: parent
            source: Theme.background
            fillMode: Image.PreserveAspectCrop
            asynchronous: true
            cache: false
            // decoded at the size it is shown: a large photo would hold tens of MB
            sourceSize: Qt.size(win.width, win.height)
            visible: Theme.backgroundBlur === 0
        }
        MultiEffect {
            visible: Theme.backgroundBlur > 0
            anchors.fill: parent
            source: picture
            blurEnabled: true
            blur: 1
            blurMax: Theme.backgroundBlur * 2
            autoPaddingEnabled: false
        }
        Rectangle { anchors.fill: parent; color: "#000"; opacity: Theme.dark ? 0.32 : 0 }
    }
    Item {
        visible: !Theme.hasBackground && !Theme.seeThrough && !Theme.xNoGlow
        anchors.fill: parent
        clip: true

        Glow { tint: Theme.bgDeco1; rx: 900; ry: 500; x: win.width * 1.05 - ry; y: win.height * -0.10 - ry }
        Glow { tint: Theme.bgDeco2; rx: 700; ry: 500; x: win.width * -0.10 - ry; y: win.height * 1.10 - ry }
    }

    TitleBar {
        id: bar
        width: parent.width
        window: win
        page: win.page
        onChosen: p => win.page = p
    }

    PageStack {
        id: stack
        suspended: !AppInfo.mock
        anchors { left: parent.left; right: parent.right; top: bar.bottom; bottom: parent.bottom }
        page: win.page
        order: ["home", "nodes", "route", "connections", "logs", "settings"]
        sources: ({
            home: "../pages/HomePage.qml",
            nodes: "../pages/NodesPage.qml",
            route: "../pages/RoutePage.qml",
            connections: "../pages/ConnectionsPage.qml",
            logs: "../pages/LogsPage.qml",
            settings: "../pages/SettingsPage.qml"
        })
        onOpenPage: p => win.page = p
    }

    }

    DebugOverlay {
        id: debug
        visible: win.startDebug
        anchors { right: parent.right; bottom: parent.bottom; margins: 12 }
        page: win.page
        trayMs: win.trayOpenMs
        z: 100
    }
    NextboxToasts {
        id: toasts
        onReport: what => Session.report(what)
        onAgain: call => Session.again(call)
        anchors { right: parent.right; bottom: parent.bottom; margins: 16 }
        z: 90
    }
    Connections {
        target: Session
        function onNotice(text, kind) { toasts.show(text, kind) }
        function onFailed(what) { toasts.fail(what) }
        function onWindowWanted(show) { show ? win.fromTray() : win.toTray() }
        function onTrayMenuWanted(x, y) { win.openTray(x, y) }
        // a new language: the pages are made again, so that every text is read anew
        function onLanguageChanged() { stack.suspended = true; Qt.callLater(function () { stack.suspended = false }) }
        function onReadyChanged() { win.begin() }
        function onDebugToggle() { debug.visible = !debug.visible }
        function onUpdateWanted() { win.fromTray(); updateDialog.open() }
    }

    // A change of the whole look fades: the window as it was lies over the new one for a moment.
    Image {
        id: lookShot
        property var grab: null
        anchors.fill: parent
        z: 500
        opacity: 0
        visible: opacity > 0
        NumberAnimation { id: lookFade; target: lookShot; property: "opacity"; from: 1; to: 0; duration: Motion.slow; easing.type: Easing.InOutQuad; onFinished: { lookShot.source = ""; lookShot.grab = null } }
        Component.onCompleted: Session.themeFade = function (apply) {
            var ok = win.visible && win.contentItem.grabToImage(function (r) {
                lookShot.grab = r; lookShot.source = r.url; lookShot.opacity = 1
                apply()
                lookFade.restart()
            })
            if (!ok) apply()
        }
    }
    UpdateDialog { id: updateDialog }
    ReportDialog { id: reportDialog; report: Session.crash; onClosed: Session.crash = null }
    StallDialog { id: stallDialog; record: Session.stallRecord }
    Connections {
        target: Session
        function onReportWanted() { win.fromTray(); reportDialog.open() }
        function onStallWanted() { stallDialog.open() }
    }
    SkippedDialog { id: skippedDialog }
    // ---- 隐私说明. Shown once: the first time a version that has it starts, to
    // those who install NextBox and to those who update alike, which is whenever
    // the note that it was read is missing. Over the window, once the window is
    // there with its pages and nothing is locked; not from the tray. The note is
    // the interface's own (config\ui.ini, [notices] privacy: the version it was
    // read in), not a setting of the core. Read, however it was closed.
    PrivacyDialog { id: privacyDialog; onClosed: if (notices.item && notices.item.privacy === "") notices.item.privacy = AppInfo.version }
    Loader {
        id: notices
        active: Session.uiStateFile !== ""
        sourceComponent: Component {
            Settings {
                location: "file:///" + Session.uiStateFile
                category: "notices"
                property string privacy: ""
            }
        }
    }
    readonly property bool privacyDue: !!notices.item && notices.item.privacy === "" && win.visible && win.revealed && Session.ready && !Session.locked && win.visibility !== Window.Minimized
    onPrivacyDueChanged: if (privacyDue) privacyOffer.restart(); else privacyOffer.stop()
    // (a moment after the window: it comes over a page that is there, not with it)
    property Timer privacyOffer: Timer { interval: 700; onTriggered: if (win.privacyDue && !privacyDialog.visible) privacyDialog.open() }
    Connections { target: Session; function onPrivacyWanted() { privacyDialog.open() } }
    // Ctrl+V on 启动 or 节点 imports what the clipboard holds: a subscription address or node links (a text field keeps its own paste)
    Shortcut { sequences: [StandardKey.Paste]; enabled: (win.page === "home" || win.page === "nodes") && !AppInfo.mock && !Session.locked; onActivated: Session.importClipboard(AppInfo.clipboardText()) }
    // 测延迟后的排序, asked before the first test of a whole group
    NextboxDialog {
        id: sortDialog
        property var ids: []
        property string pick: "default"
        width: 440
        title: I18n.t("测延迟")
        confirmText: I18n.t("开始测延迟")
        onConfirmed: { var list = ids; close(); Session.patch({ sortAfterTest: pick }); Api.testLatency(list, Session.settings.testMode || "url", pick).catch(Session.fail) }
        NextboxText { width: parent.width; wrapMode: Text.Wrap; text: I18n.tf("测试 {0} 个节点。测完以后节点怎么排？", sortDialog.ids.length) }
        NextboxChoice { width: parent.width; value: sortDialog.pick; options: [{ value: "default", label: I18n.t("默认顺序"), hint: I18n.t("恢复订阅中的原始顺序") }, { value: "latency", label: I18n.t("按延迟排序"), hint: I18n.t("按延迟从低到高排列") }, { value: "none", label: I18n.t("当前顺序"), hint: I18n.t("保持当前顺序") }]; onChosen: v => sortDialog.pick = v }
        NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsFaint; text: I18n.t("只问这一次。以后要改，前往「设置 → 测试 → 测延迟后的排序」。") }
    }
    Connections { target: Session; function onSortAsk(ids) { sortDialog.ids = ids; sortDialog.pick = "default"; sortDialog.open() } }
    Connections {
        target: Session
        function onSkippedOffer() { toasts.offer("skipped", I18n.tf("有 {0} 个节点没有导入", Session.skipped.count)) }
        function onSkippedOpen() { skippedDialog.open() }
        function onGoPage(page) { win.page = page }
        function onClashAsk() { clashDialog.look(Session.groupList.filter(g => g.url && !g.clash).map(g => g.id)) }
        function onCountryAsk() { if (!countryDialog.opened) { countryDialog.pick = Session.settings.countrySource === "server" ? "server" : "exit"; countryDialog.open() } }
        function onSubOrNode(url, text) { kindDialog.url = url; kindDialog.text = text; kindDialog.pick = "sub"; kindDialog.open() }
        function onDedupedOffer() { toasts.offer("deduped", I18n.tf("去掉了 {0} 个重复节点", Session.deduped ? Session.deduped.count : 0)) }
        function onDedupedOpen() { dedupedDialog.open() }
        // rule sets the connection went without: one message, with the two ways on
        function onUnusedNotice() {
            var l = Session.unusedSets
            if (!l.length) return
            toasts.push({ kind: "warn", title: l.length > 1 ? I18n.tf("规则集「{0}」等 {1} 个这次没有用上", l[0].name, l.length) : I18n.tf("规则集「{0}」这次没有用上", l[0].name),
                          detail: l[0].reason || "", action: "sets-update", actionText: I18n.t("重新下载"), action2: "sets-open", action2Text: I18n.t("去看看") })
        }
    }
    Connections {
        target: toasts
        function onActed(what) {
            if (what === "skipped") skippedDialog.open()
            else if (what === "deduped") dedupedDialog.open()
            else if (what === "sets-open") win.page = "route"
            else if (what === "sets-update" && !AppInfo.mock) Api.updateRuleSets().then(function (m) { Session.notice(m, "success") }, Session.fail)
        }
    }
    DedupedDialog { id: dedupedDialog }
    // ---- Policy groups of one name several times over (restoring a backup again
    // used to make them): asked once, when the interface is ready and the privacy
    // notice is not in the way. Whatever the answer, it is not asked again.
    NextboxDialog {
        id: dupPolicyDialog
        property var sets: []
        property bool answered: false
        readonly property int dropCount: sets.reduce((n, d) => n + (d.drop ? d.drop.length : Math.max(0, d.count - 1)), 0)
        function asked(then) {
            answered = true
            if (AppInfo.mock) { if (then) then(); return }
            // (the note first, then the merge: the merge changes rules, which a note saved after it would put back)
            Session.patchThen({ dupPoliciesAsked: true }).then(function () { if (then) then() }, Session.fail)
        }
        width: 480
        title: I18n.tf("发现 {0} 组同名的分组代理", sets.length)
        confirmText: I18n.t("合并")
        cancelText: I18n.t("暂不处理")
        onOpened: answered = false
        onConfirmed: {
            close()
            asked(function () {
                if (AppInfo.mock) { Session.notice(I18n.tf("已合并，删除了 {0} 个分组代理", dupPolicyDialog.dropCount), "success"); return }
                Api.mergeDuplicatePolicies().then(function (n) { Session.notice(I18n.tf("已合并，删除了 {0} 个分组代理", n), "success"); Session.loadPolicies() }, Session.fail)
            })
        }
        onClosed: if (!answered) asked(null)
        NextboxText { width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.35; color: Theme.text2; text: I18n.t("多次恢复备份留下的。合并后每组只保留规则正在使用的那一个，其余删除。") }
        Column {
            width: parent.width
            Repeater {
                model: dupPolicyDialog.sets.slice(0, 8)
                Item {
                    id: dupRow
                    required property var modelData
                    width: parent.width; height: 30
                    NextboxIcon { id: dupIcon; anchors.verticalCenter: parent.verticalCenter; name: "layers"; size: 15; color: Theme.text2 }
                    NextboxText { anchors { left: dupIcon.right; leftMargin: 8; right: dupCount.left; rightMargin: 8; verticalCenter: parent.verticalCenter } text: dupRow.modelData.name; font.weight: Theme.semiBold }
                    NextboxText { id: dupCount; anchors { right: parent.right; verticalCenter: parent.verticalCenter } text: I18n.tf("{0} 个同名", dupRow.modelData.count); color: Theme.text3; font.pixelSize: Theme.fsSmall }
                }
            }
            NextboxText { visible: dupPolicyDialog.sets.length > 8; topPadding: 4; text: I18n.tf("……另有 {0} 组", dupPolicyDialog.sets.length - 8); color: Theme.text3; font.pixelSize: Theme.fsFaint }
        }
    }
    readonly property bool dupPoliciesDue: !AppInfo.mock && Session.ready && !Session.locked && win.visible && win.revealed && !Session.settings.dupPoliciesAsked && !privacyDue && !privacyDialog.visible
    property bool dupPoliciesLooked: false
    onDupPoliciesDueChanged: if (dupPoliciesDue && !dupPoliciesLooked) dupPolicyLook.restart(); else dupPolicyLook.stop()
    property Timer dupPolicyLook: Timer {
        interval: 1500
        onTriggered: {
            if (!win.dupPoliciesDue || win.dupPoliciesLooked) return
            win.dupPoliciesLooked = true
            Api.duplicatePolicies().then(function (l) { if (l && l.length && win.dupPoliciesDue) { dupPolicyDialog.sets = l; dupPolicyDialog.open() } }, function () {})
        }
    }
    // 节点前的地区旗帜: shown once, the first time nodes are added (设置 → 测试 changes it later)
    NextboxDialog {
        id: countryDialog
        property string pick: "exit"
        width: 520
        title: I18n.t("节点前的地区旗帜是怎么来的")
        confirmText: I18n.t("好的")
        cancelText: I18n.t("以后再说")
        onConfirmed: { var p = pick; close(); Session.patch({ countrySource: p, countryNoticeShown: true }) }
        onRejected: Session.patch({ countryNoticeShown: true })
        NextboxText { width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.3; color: Theme.text2; text: I18n.t("NextBox 会在每个节点名称前显示地区旗帜，并支持按地区搜索，例如搜“香港”。检测出结果之前，先根据节点名称推测。请选择以哪个 IP 为准：") }
        NextboxChoice {
            width: parent.width
            value: countryDialog.pick
            options: [
                { value: "exit", label: I18n.t("按落地 IP（推荐）"), hint: I18n.t("显示网站实际看到的地区，中转节点也准确") + "\n" + I18n.t("在 URL 测试时顺便检测，每个节点多一次请求（经节点访问 Cloudflare）") },
                { value: "server", label: I18n.t("按服务器 IP"), hint: I18n.t("显示节点服务器所在地区，不经过节点，添加后马上就有") + "\n" + I18n.t("首次使用时下载约 4 MB 的 IP 数据库；中转节点会显示入口地区") }
            ]
            onChosen: v => countryDialog.pick = v
        }
        NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsFaint; text: I18n.t("以后可以在「设置 → 测试」里更改。") }
    }
    // 这是 Clash 订阅，要一起导入哪些？ — the proxy groups, rules and DNS of a subscription added just now
    NextboxDialog {
        id: clashDialog
        property double groupId: 0
        property string name
        property var info: null
        property var opt: ({ groups: true, rules: false, dns: true, subDns: true, subRemote: false })
        // the first of these subscriptions that has something besides nodes and was not asked about yet
        function look(ids) {
            if (!ids.length) { Session.countryCheck(); return }
            var id = ids[0], rest = ids.slice(1)
            Api.clashPreview(id, false).then(function (i) {
                if (!i || i.current) { clashDialog.look(rest); return }
                var p = i.preview || {}
                var g = Session.groupList.find(x => x.id === id)
                clashDialog.groupId = id
                clashDialog.name = g ? Session.groupName(g) : ""
                clashDialog.info = i
                clashDialog.opt = { groups: !!(p.groups && p.groups.length), rules: false, dns: p.dns > 0, subDns: !!(p.subDns && p.subDns.resolver), subRemote: false }
                clashDialog.open()
            }, function () { clashDialog.look(rest) })
        }
        function flip(key, on) { var o = Object.assign({}, opt); o[key] = on; opt = o }
        function apply(o) {
            var id = groupId
            close()
            Api.applyClash(id, o).then(function (m) { Session.notice(m || I18n.t("只导入节点"), "success"); Session.loadPolicies(); Session.countryCheck() }, function (e) { Session.fail(e); Session.countryCheck() })
        }
        readonly property var p: info ? info.preview || {} : ({})
        width: 500
        title: I18n.t("这是 Clash 订阅，要一起导入哪些？")
        cancelText: I18n.t("只导入节点")
        confirmText: I18n.t("导入")
        onRejected: apply({ groups: false, rules: false, dns: false, subDns: false, subRemote: false })
        cancelCloses: false
        onConfirmed: apply(opt)
        NextboxText { width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; color: Theme.text2; text: (clashDialog.name ? clashDialog.name + " · " : "") + I18n.t("节点总会导入。其余部分转换成 NextBox 自己的设置，以后每次更新订阅都会同步。") }
        Repeater {
            model: [
                { key: "groups", label: I18n.t("分组 → 分组代理"), has: !!(clashDialog.p.groups && clashDialog.p.groups.length), detail: clashDialog.p.groups && clashDialog.p.groups.length ? clashDialog.p.groups.slice(0, 4).join("、") + (clashDialog.p.groups.length > 4 ? I18n.t(" 等") : "") : I18n.t("没有含本订阅节点的分组") },
                { key: "rules", label: I18n.t("规则 → 规则集"), has: clashDialog.p.rules > 0, detail: clashDialog.p.rules > 0 ? I18n.tf("{0} 条规则，按去向分成 {1} 个规则集；能转换 {2} 条", clashDialog.p.ruleTotal || clashDialog.p.rules, clashDialog.p.sets || 0, clashDialog.p.rules) + " · " + I18n.t("放在你自己的规则之后") : "" },
                { key: "dns", label: I18n.t("DNS 设置 → DNS 复写"), has: clashDialog.p.dns > 0, detail: clashDialog.p.dns > 0 ? I18n.tf("{0} 条", clashDialog.p.dns) : I18n.t("订阅里没有可用的 DNS 设置") },
                { key: "subDns", label: I18n.t("订阅自带的 DNS → 解析这个订阅的节点地址"), has: !!(clashDialog.p.subDns && clashDialog.p.subDns.resolver), detail: I18n.t("只用于这个订阅的节点") },
                { key: "subRemote", label: I18n.t("订阅自带的远程 DNS → 连接它的节点时代替远程 DNS"), has: !!(clashDialog.p.subDns && clashDialog.p.subDns.remote), detail: I18n.t("机场的 DNS 可能不回答部分网站，一般不用打开") }
            ]
            Item {
                id: part
                required property var modelData
                visible: modelData.has
                width: parent.width; height: visible ? 44 : 0
                Column {
                    anchors { left: parent.left; right: partSwitch.left; rightMargin: 12; verticalCenter: parent.verticalCenter }
                    spacing: 1
                    NextboxText { width: parent.width; text: part.modelData.label; font.weight: Theme.semiBold }
                    NextboxText { width: parent.width; text: part.modelData.detail; color: Theme.text3; font.pixelSize: Theme.fsFaint }
                }
                NextboxSwitch { id: partSwitch; anchors { right: parent.right; verticalCenter: parent.verticalCenter } checked: !!clashDialog.opt[part.modelData.key]; Accessible.name: part.modelData.label; onToggled: on => clashDialog.flip(part.modelData.key, on) }
            }
        }
        NextboxText { visible: !!(clashDialog.p.skipped && clashDialog.p.skipped.length); width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsFaint; text: I18n.tf("{0} 条规则无法转换，导入时会跳过", clashDialog.p.skipped ? clashDialog.p.skipped.length : 0) }
    }
    // an address that could be a subscription or an HTTP proxy
    NextboxDialog {
        id: kindDialog
        property string url
        property string text
        property string pick: "sub"
        width: 460
        title: I18n.t("这是订阅还是代理节点？")
        onConfirmed: {
            var u = url, t = text, p = pick
            close()
            if (p === "node") Session.importNodes(t.indexOf("://") >= 0 ? t : "http://" + t)
            else Session.addSubscriptionFrom({ url: u, name: "", likelyProxy: false }, t)
        }
        NextboxText { width: parent.width; wrapMode: Text.WrapAnywhere; maximumLineCount: 3; elide: Text.ElideRight; color: Theme.text2; font.family: Theme.mono; font.pixelSize: Theme.fsSmall; text: kindDialog.url }
        NextboxChoice {
            width: parent.width
            value: kindDialog.pick
            options: [{ value: "sub", label: I18n.t("订阅地址"), hint: I18n.t("下载其中的节点，新建一个分组") }, { value: "node", label: I18n.t("HTTP 代理节点"), hint: I18n.t("作为一个节点加入当前分组") }]
            onChosen: v => kindDialog.pick = v
        }
    }
    // Files and text dropped on the window are imported: node links, a
    // subscription, a Clash or sing-box config, a NextBox backup.
    DropArea {
        id: dropZone
        anchors.fill: parent
        z: 80
        enabled: !Session.locked
        onEntered: drag => { if (drag.source) drag.accepted = false }
        onDropped: drop => {
            if (drop.hasUrls && drop.urls.some(u => String(u).indexOf("file:") === 0)) Session.importFiles(drop.urls.filter(u => String(u).indexOf("file:") === 0).map(u => Session.localPath(u)))
            else if (drop.hasText) Session.importClipboard(drop.text)
            else if (drop.hasUrls) Session.importClipboard(drop.urls.join("\n"))
        }
        Rectangle {
            anchors { fill: parent; margins: 10 }
            radius: Theme.radius + 4
            visible: opacity > 0
            opacity: dropZone.containsDrag ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Motion.fast } }
            color: Theme.fade(Theme.mix(Theme.accent, Theme.cardSolid, 0.12), 0.94)
            border.width: 2
            border.color: Theme.accent
            Column {
                anchors.centerIn: parent
                spacing: 8
                NextboxIcon { anchors.horizontalCenter: parent.horizontalCenter; name: "download"; size: 34; color: Theme.accent }
                NextboxText { anchors.horizontalCenter: parent.horizontalCenter; text: I18n.t("松开即可导入"); font.pixelSize: Theme.fsTitle; font.weight: Font.Bold; color: Theme.accent }
                NextboxText { anchors.horizontalCenter: parent.horizontalCenter; text: I18n.t("根据文件内容自动识别类型"); color: Theme.text2 }
            }
        }
    }

    LockScreen {
        readonly property bool wanted: !AppInfo.mock && Core.connected && Session.locked
        visible: opacity > 0
        opacity: wanted ? 1 : 0
        Behavior on opacity { NumberAnimation { duration: Motion.base } }
        anchors { fill: parent; topMargin: bar.height }
        z: 70
    }

    // no core: the pages have nothing to show, and say why
    Rectangle {
        opacity: !AppInfo.mock && !Core.connected ? 1 : 0
        visible: opacity > 0
        Behavior on opacity { NumberAnimation { duration: Motion.base } }
        anchors { fill: parent; topMargin: bar.height }
        color: Theme.bgSolid
        z: 80
        Column {
            anchors.centerIn: parent
            spacing: 10
            NextboxIcon { anchors.horizontalCenter: parent.horizontalCenter; name: Core.problem ? "warn" : "refresh"; size: 34; color: Theme.text3 }
            NextboxText { anchors.horizontalCenter: parent.horizontalCenter; text: Core.problem ? Core.problem : I18n.t("正在连接内核…"); color: Theme.text2 }
        }
    }

    Shortcut { sequence: "Ctrl+Shift+D"; onActivated: debug.visible = !debug.visible }
    // 性能记录, from any page
    Shortcut {
        sequence: "Ctrl+Shift+R"
        onActivated: {
            if (Perf.recording) { var f = Perf.stop(); toasts.show(I18n.t("录制已保存：") + f, "success") }
            else { Perf.start("manual"); Perf.mark("page " + win.page) }
        }
    }
    Shortcut { sequence: "Ctrl+Shift+M"; enabled: Perf.recording; onActivated: { marks += 1; Perf.mark("mark " + marks); toasts.show(I18n.t("已标记 ") + marks, "info") } }
    property int marks: 0
    onPageChanged: Perf.mark("page " + page)
    Rectangle {
        visible: Perf.recording
        z: 200
        anchors { right: parent.right; top: parent.top; rightMargin: 150; topMargin: 19 }
        width: 12; height: 12; radius: 6
        color: "#ff3b30"
        border.width: 2; border.color: Qt.rgba(1, 1, 1, 0.9)
        SequentialAnimation on opacity { running: Perf.recording; loops: Animation.Infinite; NumberAnimation { to: 0.35; duration: 600 } NumberAnimation { to: 1; duration: 600 } }
    }

    // the tray menu: made the first time the icon is clicked, kept afterwards
    Loader {
        id: tray
        active: false
        sourceComponent: TrayPopup {
            onQuit: Session.quit()
            onShowPolicies: { win.fromTray(); win.page = "nodes"; Qt.callLater(() => win.probeAct("policies")) }
        }
        onLoaded: item.open(win.trayClick.x, win.trayClick.y)
    }
    Connections {
        target: TrayIcon
        function onActivated() { win.openTray() }
        function onShowWindow() { win.fromTray() }
    }
    property point trayClick: Qt.point(-1, -1)
    function openTray(x, y) {
        trayClick = Qt.point(x === undefined ? -1 : x, y === undefined ? -1 : y)
        // (closed a moment ago: by the press of this very click on the icon)
        if (tray.active) tray.item.visible ? tray.item.close() : Date.now() - tray.item.closedAt > 300 ? tray.item.open(trayClick.x, trayClick.y) : undefined
        else tray.active = true
    }
    readonly property int trayOpenMs: tray.item ? tray.item.openMs : -1
    function trayShown() { return !!tray.item && tray.item.visible && tray.item.shown }
    function trayPlace() { return tray.item ? TrayIcon.placeOf(tray.item) : "" }
    function probeTray(shot) { if (tray.item) tray.item.contentItem.grabToImage(r => r.saveToFile(shot)) }
    Shortcut { sequences: ["Ctrl+1"]; onActivated: win.page = "home" }
    Shortcut { sequences: ["Ctrl+2"]; onActivated: win.page = "nodes" }
}
