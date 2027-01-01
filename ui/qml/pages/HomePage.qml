import QtQuick
import NextBox
import "../Format.js" as Format

// 启动: one fixed page. It never scrolls and leaves no empty space at the
// bottom; the two lower cards take whatever height is left and adapt to it.
Item {
    id: root
    property bool entrance: true
    signal openPage(string page)
    // for the probes: 落地与解锁 while it is checked and when the answer comes (the sample figures are Mock's)
    function probe(what) {
        if (what === "unlocking") Session.unlockBusy = true
        else if (what === "unlocked") {
            Session.unlockBusy = true
            probeLater.run(function () {
                Mock.services = [{ name: "Netflix", text: "可用 · US", kind: "good" }, { name: "Disney+", text: "不可用", kind: "bad" }, { name: "YouTube Premium", text: "可用 · US", kind: "good" },
                                 { name: "ChatGPT", text: "部分可用 · US", kind: "mid" }, { name: "Gemini", text: I18n.t("未知"), kind: "none" }, { name: "TikTok", text: "可用 · US", kind: "good" }]
                Mock.checkedAgo = "刚刚检测"
                Session.unlockBusy = false
                Session.syncMock()
            }, 400)
        }
        else if (what === "exitcheck") { Mock.exit = Object.assign({}, Mock.exit, { checking: true }); Session.syncMock() }
        else if (what === "exitchecked") { probe("exitcheck"); probeLater.run(function () { Mock.exit = Object.assign({}, Mock.exit, { checking: false, ip: "198.51.100.24" }); Session.syncMock() }, 400) }
        else if (what === "autofail") Session.applyAutoFailed({ code: "NB-TUN-001", message: "TUN 模式需要管理员权限：NextBox 服务没有安装。", title: "TUN 模式缺少权限", detail: "在「设置 → TUN 模式」安装服务，或以管理员身份运行 NextBox，或先关闭 TUN 模式。", retry: true })
        else if (what === "autofail2") Session.applyAutoFailed({ code: "NB-CORE-003", message: "sing-box exited: FATAL[0000] decode config: outbounds[3].server: missing", retry: true })
        // (3.1.1) Two switches clicked one right after the other (clicks handed to the window as
        // Windows would, AppInfo.probeClick): what the sample core was sent, and what the switches
        // show at once and when it has answered.
        else if (what === "patch2") {
            var tun = side.probeSwitch("tun"), lan = side.probeSwitch("allowLan")
            AppInfo.probeClick(tun.x, tun.y, 0, 0); AppInfo.probeClick(lan.x, lan.y, 0, 0)
            console.log("probe home: two switches clicked -> sent " + JSON.stringify(Session.patchesSent) + "; shown at once: TUN " + side.probeSwitch("tun").on + ", LAN " + side.probeSwitch("allowLan").on + "; on their way: " + Session.patchesOut.length)
            probeLater.run(function () { console.log("probe home: later -> TUN " + side.probeSwitch("tun").on + ", LAN " + side.probeSwitch("allowLan").on + "; the sample core has TUN " + Mock.quick.tun + ", LAN " + Mock.quick.allowLan + "; on their way: " + Session.patchesOut.length) }, 500)
        }
        // 系统代理 switched off, and the core cannot take it back: the switch shows it on again and the reason is said
        else if (what === "sysproxy-fail") {
            Mock.refuse = { systemProxy: false }
            var sys = side.probeSwitch("systemProxy")
            AppInfo.probeClick(sys.x, sys.y, 0, 0)
            console.log("probe home: the system proxy switch clicked (was " + sys.on + ") -> sent " + JSON.stringify(Session.patchesSent) + "; shown at once: " + side.probeSwitch("systemProxy").on)
            probeLater.run(function () { console.log("probe home: later -> the switch shows " + side.probeSwitch("systemProxy").on + ", Session.systemProxy " + Session.systemProxy + ", settings.systemProxy " + Session.settings.systemProxy) }, 500)
        }
        // the link to the log: with warnings and errors as the sample has them, with errors alone, with neither
        else if (what === "loglink") logLink.clicked()
        else if (what === "errorsonly" || what === "errlink") { Session.logLines = Mock.logsErrors; if (what === "errlink") probeLater.run(function () { logLink.clicked() }, 300) }
        else if (what === "nowarn") Session.logLines = ["12:00:01 INFO a", "12:00:02 INFO b"]
        else if (what === "longnet") { Mock.exit = Object.assign({}, Mock.exit, { org: "Example Cloud Services International Holdings LLC" }); Session.syncMock() }
    }
    Timer { id: probeLater; property var fn; function run(f, ms) { fn = f; interval = ms; restart() } onTriggered: fn() }

    HomeSide {
        id: side
        height: parent.height
        onOpenPage: p => root.openPage(p)
    }

    Item {
        id: content
        anchors { left: side.right; right: parent.right; top: parent.top; bottom: parent.bottom }
        anchors { leftMargin: 24; rightMargin: 24; topMargin: 20; bottomMargin: 20 }
        readonly property real gap: 16
        readonly property real half: (width - gap) / 2
        // The quick actions keep their height. Of the rest the upper cards take what they need and
        // the lower ones 196 (they adapt down to that); what is left over, in a taller window, is
        // shared equally, so the chart grows and the lower cards show more rows.
        readonly property real rest: height - quickCard.height - 2 * gap
        readonly property real topNeed: Math.max(speedCard.implicitHeight, sessionCard.implicitHeight)
        readonly property real extra: Math.max(0, rest - topNeed - 196)
        readonly property real topHeight: topNeed + Math.round(extra / 2)

        NextboxCard {
            glass: true
            id: speedCard
            title: I18n.t("实时速度")
            index: 1
            entrance: root.entrance
            width: content.half
            height: content.topHeight
            bodyImplicitHeight: speeds.height + 6 + 66
            Column {
                id: speedCol
                width: parent.width
                spacing: 6
                Row {
                    id: speeds
                    spacing: 24
                    Repeater {
                        model: [
                            { label: I18n.t("下载"), icon: "down", color: Theme.accent, value: Session.down },
                            { label: I18n.t("上传"), icon: "up", color: Theme.chartUp, value: Session.up }
                        ]
                        Column {
                            required property var modelData
                            spacing: 2
                            Row {
                                spacing: 4
                                NextboxIcon { name: modelData.icon; size: 14; color: modelData.color; anchors.verticalCenter: parent.verticalCenter }
                                NextboxText { text: modelData.label; color: modelData.color; font.pixelSize: Theme.fsSmall }
                            }
                            NextboxText { text: Format.speed(modelData.value); font.pixelSize: Theme.fsFigure; font.weight: Font.Bold; tabular: true }
                        }
                    }
                }
                NextboxSparkline {
                    width: parent.width
                    height: Math.max(66, speedCard.bodyHeight - speeds.height - 6)
                    up: Session.history.map(h => h.up)
                    down: Session.history.map(h => h.down)
                }
            }
        }

        NextboxCard {
            glass: true
            id: sessionCard
            title: I18n.t("本次会话")
            index: 2
            entrance: root.entrance
            x: content.half + content.gap
            width: content.half
            height: content.topHeight
            bodyImplicitHeight: stats.height
            Grid {
                id: stats
                width: parent.width
                columns: 2
                columnSpacing: 16
                rowSpacing: 9
                Repeater {
                    model: [
                        { label: I18n.t("状态"), value: Session.running ? I18n.t("已连接") : I18n.t("未连接"), ok: Session.running, mono: false },
                        { label: I18n.t("运行时长"), value: Session.running ? Format.duration(Session.now - Session.startedAt) : "--:--", ok: false, mono: true },
                        { label: I18n.t("总下载"), value: Format.bytes(Session.running ? Session.totalDown : 0), ok: false, mono: false },
                        { label: I18n.t("总上传"), value: Format.bytes(Session.running ? Session.totalUp : 0), ok: false, mono: false },
                        { label: I18n.t("活动连接"), value: Session.running ? Session.connections : 0, ok: false, mono: false },
                        { label: I18n.t("代理端口"), value: Session.listen, ok: false, mono: true }
                    ]
                    Column {
                        required property var modelData
                        width: (stats.width - 16) / 2
                        spacing: 2
                        NextboxText { text: modelData.label; color: Theme.text3; font.pixelSize: Theme.fsSmall }
                        NextboxText {
                            width: parent.width
                            text: modelData.value
                            color: modelData.ok ? Theme.good : Theme.text
                            font.family: modelData.mono ? Theme.mono : Theme.font
                            font.pixelSize: Theme.fsHero; font.weight: Font.Bold; tabular: true
                        }
                    }
                }
            }
        }

        NextboxCard {
            glass: true
            id: quickCard
            title: I18n.t("快捷操作")
            index: 3
            entrance: root.entrance
            y: content.topHeight + content.gap
            width: parent.width
            bodyImplicitHeight: 46
            height: implicitHeight
            // The link to the log says how many warnings there are (errors among them), or how
            // many errors when there is nothing else, and opens the log at that level: the
            // number here is the number of rows there. With neither, the log opens as it was left.
            actions: NextboxButton {
                id: logLink
                readonly property bool errorsOnly: Session.logErrors > 0 && Session.logErrors === Session.logWarnings
                kind: "ghost"; small: true; iconAfter: "chevron"
                icon: Session.logWarnings > 0 ? "warn" : "logs"
                text: errorsOnly ? I18n.tf("日志 · {0} 条错误", Session.logErrors) : Session.logWarnings > 0 ? I18n.tf("日志 · {0} 条警告", Session.logWarnings) : I18n.t("日志")
                textColor: errorsOnly ? Theme.bad : Session.logWarnings > 0 ? Theme.mid : Theme.text
                onClicked: { if (Session.logWarnings > 0) Session.logsLevel = errorsOnly ? "error" : "warn"; root.openPage("logs") }
            }
            Row {
                width: parent.width
                spacing: content.gap
                Repeater {
                    model: [
                        { icon: "clipboard", label: I18n.t("从剪贴板导入", "tile"), run: () => Session.importClipboard(AppInfo.clipboardText()) },
                        { icon: "refresh", label: I18n.t("更新全部订阅", "tile"), run: () => Session.updateSubscriptions() },
                        { icon: "zap", label: I18n.t("测试当前分组", "tile"), run: () => { Session.testGroup(); root.openPage("nodes") } },
                        { icon: "folder", label: I18n.t("打开数据目录", "tile"), run: () => Session.openDataDir() }
                    ]
                    NextboxPressable {
                        id: action
                        required property var modelData
                        width: (parent.width - 3 * content.gap) / 4
                        height: 46
                        pressScale: 0.96
                        Accessible.name: modelData.label
                        onClicked: modelData.run()
                        Rectangle {
                            id: face
                            anchors.fill: parent
                            radius: Theme.radius
                            color: action.pressed ? Theme.fillPress : action.hovered ? Theme.fillHover : Theme.fill
                            border.width: 1; border.color: Theme.stroke
                            Behavior on color { ColorAnimation { duration: Motion.fast } }
                            Item {
                                opacity: action.pressed ? 0 : 1
                                Behavior on opacity { NumberAnimation { duration: Motion.press } }
                                anchors { left: parent.left; right: parent.right; bottom: parent.bottom }
                                height: 6; clip: true
                                Rectangle { width: face.width; height: face.height; y: parent.height - height; radius: face.radius; color: "transparent"; border.width: 1; border.color: Theme.strokeBottom }
                            }
                        }
                        NextboxTip { visible: action.hovered && actionLabel.truncated; text: action.modelData.label }
                        Row {
                            anchors.centerIn: parent
                            spacing: 8
                            NextboxIcon { name: action.modelData.icon; size: 17; color: action.hovered ? Theme.text : Theme.text2; anchors.verticalCenter: parent.verticalCenter; Behavior on color { ColorAnimation { duration: Motion.fast } } }
                            NextboxText { id: actionLabel; width: Math.min(implicitWidth, action.width - 17 - 8 - 20); elide: Text.ElideRight; text: action.modelData.label; font.pixelSize: Theme.fsSmall; color: action.hovered ? Theme.accent : Theme.text; anchors.verticalCenter: parent.verticalCenter; Behavior on color { ColorAnimation { duration: Motion.fast } } }
                        }
                    }
                }
            }
        }

        ExitCard {
            index: 5
            entrance: root.entrance
            y: quickCard.y + quickCard.height + content.gap
            width: content.half
            height: content.height - y
        }
        RouteCard {
            index: 6
            entrance: root.entrance
            x: content.half + content.gap
            y: quickCard.y + quickCard.height + content.gap
            width: content.half
            height: content.height - y
            onOpenRules: root.openPage("route")
        }
    }

    // A banner lies over the top of the page. It comes down into its place
    // and fades out of it, instead of being there from one frame to the next.
    component Banner: NextboxReveal {
        along: ""; slide: -8; grow: Motion.arrive
        z: 20
        anchors { left: parent.left; right: parent.right; top: parent.top; leftMargin: Theme.sideWidth + 20; rightMargin: 20; topMargin: 12 }
    }
    // 连接失败: what stopped the connection, what to do, and the way there.
    // It lies over the top of the page and goes when a connection works.
    Banner {
    shown: !Session.coreFound && !Session.connectError
    Rectangle {
        // the sing-box program is missing: nothing can connect until it is where it belongs
        id: coreBanner
        width: parent.width
        height: coreText.height + 24
        radius: Theme.radius
        color: Theme.mix(Theme.mid, Theme.cardSolid, 0.12)
        border.width: 1
        border.color: Theme.mix(Theme.mid, Theme.cardSolid, 0.5)
        NextboxIcon { id: coreIcon; x: 14; y: 14; name: "warn"; size: 18; color: Theme.mid }
        Column {
            id: coreText
            anchors { left: coreIcon.right; leftMargin: 10; right: coreOpen.left; rightMargin: 12 }
            y: 12
            spacing: 3
            NextboxText { text: I18n.t("未找到 sing-box 内核"); font.weight: Font.Bold }
            NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text2; font.pixelSize: Theme.fsSmall; text: I18n.t("请把 sing-box 1.12 或更新版本的可执行文件放到：") }
            NextboxText { width: parent.width; wrapMode: Text.WrapAnywhere; color: Theme.text3; font.family: Theme.monoFor(text); font.pixelSize: Theme.fsFaint; text: Session.corePath }
        }
        NextboxButton { id: coreOpen; anchors { right: parent.right; rightMargin: 10; verticalCenter: parent.verticalCenter } small: true; kind: "primary"; icon: "folder"; text: I18n.t("打开内核目录"); onClicked: Api.openCoreDir().catch(Session.fail) }
    }
    }
    readonly property bool serviceShown: !!Session.oldService && Session.coreFound && !Session.connectError
    Banner {
    shown: root.serviceShown
    Rectangle {
        // the NextBox service here is the one of NextBox 2.x (Session.oldService): said once
        id: serviceBanner
        width: parent.width
        height: serviceText.height + 24
        radius: Theme.radius
        color: Theme.mix(Theme.mid, Theme.cardSolid, 0.12)
        border.width: 1
        border.color: Theme.mix(Theme.mid, Theme.cardSolid, 0.5)
        NextboxIcon { id: serviceIcon; x: 14; y: 14; name: "warn"; size: 18; color: Theme.mid }
        Column {
            id: serviceText
            anchors { left: serviceIcon.right; leftMargin: 10; right: serviceButtons.left; rightMargin: 12 }
            y: 12
            spacing: 3
            NextboxText { text: I18n.t("这台电脑上的 NextBox 服务是旧版本的"); font.weight: Font.Bold }
            NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text2; font.pixelSize: Theme.fsSmall; text: I18n.t("它由 NextBox 2.x 安装，不能运行这个版本的内核：更新后 TUN 模式才能通过服务使用。更新需要一次管理员授权。") }
        }
        Row {
            id: serviceButtons
            anchors { right: parent.right; rightMargin: 10; verticalCenter: parent.verticalCenter }
            spacing: 6
            NextboxButton { small: true; kind: "primary"; enabled: !Session.oldServiceBusy; text: Session.oldServiceBusy ? I18n.t("请稍候…") : I18n.t("更新服务"); onClicked: Session.updateOldService() }
            NextboxButton { small: true; kind: "ghost"; icon: "close"; Accessible.name: I18n.t("关闭"); onClicked: Session.dismissOldService() }
        }
    }
    }
    Banner {
    shown: stallBanner.any && !root.serviceShown && !Session.connectError
    Rectangle {
        // the stall monitor: a stall going on (two ways out), or the one that just ended
        // (how long, whose fault). Never a window of its own.
        id: stallBanner
        // (what it showed last stays while it fades away: nowKept, lastKept)
        readonly property var nowLive: Session.stall.now || null
        readonly property var lastLive: nowLive ? null : (Session.stall.last || null)
        readonly property bool any: !!(nowLive || lastLive)
        property var nowKept: null
        property var lastKept: null
        function keep() { if (any) { nowKept = nowLive; lastKept = lastLive } }
        onNowLiveChanged: keep()
        onLastLiveChanged: keep()
        Component.onCompleted: keep()
        readonly property var now: any ? nowLive : nowKept
        readonly property var last: any ? lastLive : lastKept
        readonly property var it: now || last
        readonly property string verdict: it ? it.verdict || "" : ""
        readonly property bool ours: Session.stallOurs(verdict)
        readonly property bool nodes: Session.stallNodes(verdict)
        readonly property color tone: now || nodes ? Theme.mid : ours ? Theme.bad : Theme.text2
        readonly property int lasting: now ? Math.max(0, Math.round(Session.now / 1000 - now.start)) : 0
        function clock(unix) { return Qt.formatDateTime(new Date(unix * 1000), "HH:mm:ss") }
        function span(seconds) {
            return seconds < 60 ? I18n.t("%1 秒").arg(seconds) : I18n.t("%1 分 %2 秒").arg(Math.floor(seconds / 60)).arg(("0" + seconds % 60).slice(-2))
        }
        width: parent.width
        height: Math.max(stallText.height, 32) + 24
        radius: Theme.radius
        color: now ? Theme.mix(Theme.mid, Theme.cardSolid, 0.13) : Theme.cardSolid
        border.width: 1
        border.color: now ? Theme.mix(Theme.mid, Theme.cardSolid, 0.5) : Theme.line
        Rectangle {
            id: stallMark
            x: 12; y: 12; width: 32; height: 32; radius: 9
            color: Theme.mix(stallBanner.tone, Theme.cardSolid, 0.16)
            NextboxIcon { anchors.centerIn: parent; name: "pulse"; size: 18; color: stallBanner.tone }
        }
        Column {
            id: stallText
            anchors { left: stallMark.right; leftMargin: 10; right: stallButtons.left; rightMargin: 12 }
            y: 12
            spacing: 3
            Row {
                spacing: 8
                NextboxText {
                    text: stallBanner.now ? I18n.t("连接好像断了 · 已经 %1").arg(stallBanner.span(stallBanner.lasting))
                        : stallBanner.last ? I18n.t("刚才断流了 %1").arg(stallBanner.last.dur) : ""
                    font.weight: Font.Bold
                }
                NextboxBadge {
                    visible: stallBanner.verdict !== ""
                    anchors.verticalCenter: parent.verticalCenter
                    text: stallBanner.it ? stallBanner.it.label || "" : ""
                    tone: stallBanner.nodes ? "mid" : stallBanner.ours ? "bad" : stallBanner.verdict === "dns" || stallBanner.verdict === "tun" ? "accent" : "plain"
                }
                NextboxText {
                    visible: !!stallBanner.last
                    anchors.verticalCenter: parent.verticalCenter
                    text: stallBanner.last ? stallBanner.clock(stallBanner.last.start) + " – " + stallBanner.clock(stallBanner.last.end) : ""
                    color: Theme.text3; font.pixelSize: Theme.fsSmall
                }
            }
            NextboxText {
                width: parent.width; wrapMode: Text.Wrap; color: Theme.text2; font.pixelSize: Theme.fsSmall
                text: stallBanner.it && stallBanner.it.text ? stallBanner.it.text : I18n.t("正在检查原因…")
            }
        }
        Row {
            id: stallButtons
            anchors { right: parent.right; rightMargin: 10; verticalCenter: parent.verticalCenter }
            spacing: 6
            NextboxButton { visible: !!stallBanner.now; small: true; icon: "swap"; text: I18n.t("换一个节点"); onClicked: Session.goPage("nodes") }
            NextboxButton { visible: !!stallBanner.now; small: true; icon: "refresh"; enabled: !Session.busy; text: I18n.t("重新连接"); onClicked: Session.reconnect() }
            NextboxButton { visible: !!stallBanner.last; small: true; text: I18n.t("查看"); onClicked: Session.openStall(stallBanner.last.id) }
            NextboxButton { visible: Session.stallToReport(stallBanner.last); small: true; icon: "bug"; kind: stallBanner.ours ? "primary" : "normal"; text: I18n.t("去反馈"); onClicked: Session.feedbackStall(stallBanner.last.id, false) }
            NextboxButton { visible: !!stallBanner.last; small: true; kind: "ghost"; icon: "close"; Accessible.name: I18n.t("关闭"); onClicked: Session.dismissStall() }
        }
    }
    }
    Banner {
    shown: !!Session.connectError
    Rectangle {
        id: banner
        // (the error it showed stays while it fades away)
        property var errKept: null
        readonly property var errLive: Session.connectError
        onErrLiveChanged: if (errLive) errKept = errLive
        Component.onCompleted: if (errLive) errKept = errLive
        readonly property var err: errLive || errKept
        readonly property var help: err ? (Session.errorHelp[err.code] || { title: I18n.t("连接失败"), fix: "", page: "logs" }) : null
        // 打开时自动连接 that did not work: the same card under its own title, with what
        // the core says about it, and the way to try again
        readonly property bool auto: !!err && !!err.auto
        width: parent.width
        height: bannerText.height + 24
        radius: Theme.radius
        color: Theme.mix(Theme.bad, Theme.cardSolid, 0.10)
        border.width: 1
        border.color: Theme.mix(Theme.bad, Theme.cardSolid, 0.45)
        NextboxIcon { id: bi; x: 14; y: 14; name: "warn"; size: 18; color: Theme.bad }
        Column {
            id: bannerText
            anchors { left: bi.right; leftMargin: 10; right: bannerButtons.left; rightMargin: 12 }
            y: 12
            spacing: 3
            Row {
                spacing: 8
                NextboxText { text: banner.auto ? I18n.t("打开时自动连接没有成功") : banner.help ? banner.help.title : ""; font.weight: Font.Bold }
                NextboxText { visible: !!banner.err && banner.err.code !== ""; text: banner.err ? banner.err.code : ""; color: Theme.text3; font.family: Theme.mono; font.pixelSize: Theme.fsFaint; anchors.verticalCenter: parent.verticalCenter }
            }
            NextboxText {
                visible: text !== ""; width: parent.width; wrapMode: Text.Wrap; color: Theme.text2; font.pixelSize: Theme.fsSmall
                text: !banner.help ? "" : banner.auto ? [banner.err.title || (Session.errorHelp[banner.err.code] ? banner.help.title : ""), banner.err.detail || banner.help.fix].filter(x => x).join("：") : banner.help.fix
            }
            NextboxText { width: parent.width; maximumLineCount: 2; wrapMode: Text.WrapAnywhere; color: Theme.text3; font.family: Theme.monoFor(text); font.pixelSize: Theme.fsFaint; text: banner.err ? banner.err.message.split("\n").slice(0, 2).join(" ") : "" }
        }
        Row {
            id: bannerButtons
            anchors { right: parent.right; rightMargin: 10; verticalCenter: parent.verticalCenter }
            spacing: 6
            NextboxButton { visible: banner.auto; small: true; kind: "primary"; text: I18n.t("重试"); enabled: !Session.busy; onClicked: Session.toggle() }
            NextboxButton { visible: !banner.auto || (banner.help ? banner.help.page : "") !== "logs"; small: true; text: I18n.t("去处理"); kind: banner.auto ? "normal" : "primary"; onClicked: { if (banner.help.section) Session.settingsSection = banner.help.section; root.openPage(banner.help.page) } }
            NextboxButton { visible: banner.auto; small: true; text: I18n.t("看日志"); onClicked: root.openPage("logs") }
            NextboxButton { visible: !banner.auto; small: true; text: I18n.t("复制"); onClicked: { AppInfo.setClipboardText(banner.err.code + " " + banner.err.message); Session.notice(I18n.t("已复制错误信息"), "success") } }
            NextboxButton { small: true; kind: "ghost"; icon: "close"; Accessible.name: I18n.t("关闭"); onClicked: Session.closeConnectError() }
        }
    }
    }
}
