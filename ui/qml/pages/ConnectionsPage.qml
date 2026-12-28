import QtQuick
import QtQuick.Controls.Basic
import NextBox
import "../Format.js" as Format
import "../Keyed.js" as Keyed

// 连接: what is open through the core right now: where to, which program,
// the routing step it matched and where it leaves, speed, traffic and age.
Item {
    id: root
    property bool entrance: true
    property string query: ""
    property string sortBy: "start"      // start, down, speed
    // for the probes: the sample connections come, go and change places every second
    property int churn: 0
    Timer { interval: 1000; repeat: true; running: root.churn > 0; onTriggered: root.churn += 1 }

    // sample connections for the prototype and the probes (documentation names and addresses)
    readonly property var sample: {
        var t = Session.now, kb = 1024, mb = 1024 * 1024
        var all = [
            { id: "1", host: "api.chat.example.com:443", network: "TCP", process: "chrome.exe", tag: I18n.t("域名"), step: "example.com", exit: "US_Reality_01", code: "US", direct: false, down: 3.42 * mb, up: 212 * kb, downSpeed: 12.4 * kb, upSpeed: 1.2 * kb, start: t - 727000 },
            { id: "2", host: "cdn.video.example.net:443", network: "TCP", process: "chrome.exe", tag: I18n.t("场景"), step: I18n.t("流媒体"), exit: "Tokyo 01", code: "JP", direct: false, down: 96.8 * mb, up: 1.4 * mb, downSpeed: 2.31 * mb, upSpeed: 18.6 * kb, start: t - 521000 },
            { id: "3", host: "update.example.org:443", network: "TCP", process: "svchost.exe", tag: I18n.t("场景"), step: I18n.t("绕过中国大陆"), exit: I18n.t("直连"), code: "", direct: true, down: 25.1 * mb, up: 96 * kb, downSpeed: 0, upSpeed: 0, start: t - 1875000 },
            { id: "4", host: "198.51.100.24:8443", network: "UDP", process: "game.exe", tag: "", step: I18n.t("其余流量"), exit: "US_Reality_01", code: "US", direct: false, down: 18.3 * mb, up: 6.2 * mb, downSpeed: 86 * kb, upSpeed: 41.5 * kb, start: t - 5282000 }
        ]
        if (churn === 0) return all
        // (churn) two more, one of the six missing in turn, and the speeds changing
        all.push({ id: "5", host: "static.example.net:443", network: "TCP", process: "code.exe", tag: "", step: I18n.t("其余流量"), exit: "Tokyo 01", code: "JP", direct: false, down: 1.2 * mb, up: 40 * kb, downSpeed: 3 * kb, upSpeed: 0, start: t - 91000 })
        all.push({ id: "6", host: "203.0.113.77:443", network: "UDP", process: "", tag: "", step: I18n.t("其余流量"), exit: I18n.t("直连"), code: "", direct: true, down: 310 * kb, up: 12 * kb, downSpeed: 0, upSpeed: 0, start: t - 12000 })
        return all.filter((c, i) => (i + churn) % 4 !== 0).map((c, i) => Object.assign({}, c, { downSpeed: ((i * 7 + churn * 3) % 5) * 40 * kb }))
    }
    // a rule made from a connection goes before the mainland China bypass, as on the rules page
    readonly property var rows: {
        var q = query.trim().toLowerCase(), list = AppInfo.mock ? sample : Session.connList
        if (q) list = list.filter(c => (c.host + " " + c.process + " " + c.step + " " + c.exit).toLowerCase().indexOf(q) >= 0)
        list = list.slice()
        if (sortBy === "down") list.sort((a, b) => b.up + b.down - (a.up + a.down))
        else if (sortBy === "speed") list.sort((a, b) => b.upSpeed + b.downSpeed - (a.upSpeed + a.downSpeed))
        else list.sort((a, b) => b.start - a.start)
        return list
    }

    // ---- The list keeps its rows. rows is a new list every second; shown as it
    // is, every row was made anew each time: no row could come, go or change
    // its place visibly, and the tint under the pointer blinked. So the view
    // shows a model of ids (shown), which is changed to match the new list:
    // rows that are gone are taken out, new ones put in, the others moved to
    // where they now stand (Keyed.js). A row finds what it shows by its id
    // (byId). What the list shows is, row for row, rows.
    ListModel { id: shown }
    NextboxListMotion { id: rowMotion }
    property var order: []           // the ids in shown, in its order
    property var byId: ({})
    property var gone: ({})          // rows just taken out: they keep what they showed while they fade
    // what a row shows when its id is not there (a row waiting to be used again)
    readonly property var blank: ({ id: "", host: "", network: "", process: "", tag: "", step: "", exit: "", code: "", direct: false, down: 0, up: 0, downSpeed: 0, upSpeed: 0, start: 0 })
    onRowsChanged: sync()
    Component.onCompleted: sync()
    // Rows come, go and change places with a movement only while somebody can see
    // them. The list goes on changing behind another page and while the window is
    // minimised or in the tray, and there the movements do not run to their end: a
    // row that came stayed see-through (a gap in the list), one that went stayed
    // where it was with nothing left to show (a blank row). So out of sight the
    // view is left as it is, and given the list anew when it is back.
    readonly property bool inFront: visible && Session.windowVisible && !Session.windowMinimized
    property bool stale: false
    onInFrontChanged: if (inFront && stale) sync()
    function sync() {
        if (!inFront) { stale = true; return }
        var n = rows.length, ix = Keyed.index(rows), map = ix.map, keys = ix.keys, old = order, i, k
        var stay = Keyed.staying(old, keys)
        var now = Date.now(), left = {}
        for (k in gone) if (now - gone[k].at < 600 && map[k] === undefined) left[k] = gone[k]
        for (i = 0; i < old.length; i++) if (map[old[i]] === undefined && byId[old[i]] !== undefined) left[old[i]] = { at: now, was: byId[old[i]] }
        gone = left
        var all = {}
        for (k in left) all[k] = left[k].was
        for (k in map) all[k] = map[k]
        byId = all
        // filled or emptied as a whole, or mostly other rows than before: the view gets
        // the list anew and nothing moves; it stays scrolled to where it was
        if (stale || old.length === 0 || n === 0 || stay === 0 || (old.length - stay) + (n - stay) > 40) {
            stale = false
            var y = list.contentY
            // (The rows the view keeps to use again go first: one used again after the list was
            // given anew could keep the id of the connection it showed before, and then showed
            // that one's figures, or nothing once it was gone: the blank rows of 3.0.3.)
            list.reuseItems = false
            list.model = null
            Keyed.fill(shown, old, keys)
            list.model = shown
            list.reuseItems = true
            if (n && y > 0) { list.forceLayout(); list.contentY = Math.max(0, Math.min(y, n * 36 - list.height)) }
            return
        }
        Keyed.drop(shown, old, keys)
        Keyed.place(shown, old, keys)
        // the model must hold the list, row for row; should it ever not, the next look sets it right
        if (shown.count !== n || old.length !== n) stale = true
        // (for the probes) the model must say what the list says
        if (AppInfo.mock) {
            var ok = shown.count === n && old.length === n
            for (i = 0; ok && i < n; i++) ok = shown.get(i).uid === keys[i] && old[i] === keys[i]
            if (!ok) console.warn("connections: the model does not match the list")
        }
    }

    Item {
        anchors { fill: parent; leftMargin: 24; rightMargin: 24; topMargin: 20; bottomMargin: 20 }

        Item {
            id: bar
            width: parent.width
            height: Theme.control
            // how many are open and what went through, each as a label with its figure
            Row {
                id: stats
                anchors.verticalCenter: parent.verticalCenter
                spacing: 24
                Repeater {
                    model: [{ label: I18n.t("活动连接"), value: String(Session.connections), color: Theme.text },
                            { label: I18n.t("下载"), value: Format.bytes(Session.totalDown), color: Theme.accent },
                            { label: I18n.t("上传"), value: Format.bytes(Session.totalUp), color: Theme.chartUp }]
                    Row {
                        required property var modelData
                        spacing: 8
                        NextboxText { text: modelData.label; color: Theme.text3; font.pixelSize: Theme.fsSmall; anchors.baseline: figure.baseline }
                        NextboxText { id: figure; text: modelData.value; color: modelData.color; font.pixelSize: Theme.fsHero; font.weight: Font.Bold; tabular: true }
                    }
                }
            }
            Row {
                id: tools
                anchors.right: parent.right
                spacing: 8
                // (narrower where the figures at the left need the room: longer labels in another language)
                NextboxTextField { id: filter; width: Math.max(120, Math.min(220, bar.width - stats.width - 20 - (tools.width - filter.width))); placeholder: I18n.t("过滤主机、进程、规则"); onEdited: t => root.query = t }
                NextboxSelect {
                    width: 110
                    value: root.sortBy
                    options: [{ value: "start", label: I18n.t("最新") }, { value: "speed", label: I18n.t("速度") }, { value: "down", label: I18n.t("流量") }]
                    onChosen: v => root.sortBy = v
                }
                NextboxButton { text: Session.connPaused ? I18n.t("继续") : I18n.t("暂停"); icon: Session.connPaused ? "refresh" : "pause"; onClicked: Session.connPaused = !Session.connPaused }
                NextboxButton { text: I18n.t("全部关闭"); icon: "close"; kind: "danger"; enabled: Session.connections > 0; onClicked: Api.closeConnection("").catch(Session.fail) }
            }
        }

        Rectangle {
            anchors { left: parent.left; right: parent.right; top: bar.bottom; topMargin: 14; bottom: parent.bottom }
            radius: Theme.radius
            color: Theme.card
            border.width: 1
            border.color: Theme.cardBorder

            // column widths, shared by the header and the rows
            // One line to a row. The figures have columns of one width, the names take what is left; when the
            // window is narrow the process goes first, as the least needed.
            readonly property bool showProcess: width >= 980
            readonly property real wProcess: showProcess ? 132 : 0
            readonly property real wRule: Math.max(132, Math.min(210, width * 0.14))
            readonly property real wExit: Math.max(112, Math.min(180, width * 0.13))
            readonly property real wNum: 70
            readonly property real wAge: 62
            // what the columns right of the destination take
            readonly property real wRight: wProcess + wRule + wExit + 4 * wNum + wAge
            id: table

            Item {
                id: head
                // as wide as a row's content (the scroll bar has the rest), so that headings and figures end on one line
                x: 14; width: parent.width - 36; height: 34
                component Head: NextboxText { color: Theme.text3; font.pixelSize: Theme.fsFaint; font.weight: Theme.semiBold; anchors.verticalCenter: parent.verticalCenter }
                // a figure of a row, in its column
                component Figure: NextboxText { width: table.wNum - 10; horizontalAlignment: Text.AlignRight; anchors.verticalCenter: parent.verticalCenter; font.family: Theme.mono; font.pixelSize: Theme.fsFaint }
                Head { text: I18n.t("目标") }
                Head { visible: table.showProcess; x: head.width - table.wRight; text: I18n.t("进程") }
                Head { x: head.width - table.wRight + table.wProcess; text: I18n.t("命中规则") }
                Head { x: head.width - table.wRight + table.wProcess + table.wRule; text: I18n.t("出口") }
                Head { x: head.width - table.wAge - 4 * table.wNum; width: table.wNum - 10; horizontalAlignment: Text.AlignRight; text: "↓ " + I18n.t("速度") }
                Head { x: head.width - table.wAge - 3 * table.wNum; width: table.wNum - 10; horizontalAlignment: Text.AlignRight; text: "↑ " + I18n.t("速度") }
                Head { x: head.width - table.wAge - 2 * table.wNum; width: table.wNum - 10; horizontalAlignment: Text.AlignRight; text: "↓ " + I18n.t("流量") }
                Head { x: head.width - table.wAge - table.wNum; width: table.wNum - 10; horizontalAlignment: Text.AlignRight; text: "↑ " + I18n.t("流量") }
                Head { x: head.width - table.wAge; width: table.wAge; horizontalAlignment: Text.AlignRight; text: I18n.t("时长") }
                Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: Theme.line }
            }

            ListView {
                acceptedButtons: Qt.NoButton     // the wheel, the touchpad and the bar scroll; a press and drag with the mouse does not
                id: list
                anchors { left: parent.left; right: parent.right; top: head.bottom; bottom: parent.bottom; margins: 1; leftMargin: 6; rightMargin: 6 }
                clip: true
                model: shown
                add: rowMotion.add
                remove: rowMotion.remove
                move: rowMotion.move
                displaced: rowMotion.displaced
                boundsBehavior: Flickable.StopAtBounds
                reuseItems: true
                ScrollBar.vertical: NextboxScrollBar { room: 12 }

                delegate: Item {
                    id: row
                    required property string uid
                    readonly property var modelData: root.byId[uid] || root.blank
                    width: list.width - 8
                    height: 36
                    // off while the view hands the row to another connection (see NextboxTint)
                    property bool live: true
                    ListView.onPooled: live = false
                    // (a row that left faded out: it does not come back see-through for another connection)
                    ListView.onReused: { row.opacity = 1; Qt.callLater(function () { row.live = true }) }
                    HoverHandler { id: hover }
                    TapHandler {
                        acceptedButtons: Qt.RightButton
                        onTapped: ev => root.openMenu(row, row.modelData, ev.position.x, ev.position.y)
                    }
                    NextboxTint { live: row.live; radius: Theme.radiusSm; color: Theme.hover; shown: hover.hovered }
                    readonly property real inner: width - 16
                    Item {
                        x: 8; width: row.inner; height: parent.height
                        // a row without a connection (one waiting to be used again) shows nothing
                        visible: row.modelData.id !== ""
                        Rectangle {
                            id: net
                            width: 34; height: 17; radius: 5; anchors.verticalCenter: parent.verticalCenter
                            color: row.modelData.network === "UDP" ? Theme.mix(Theme.mid, Theme.card, 0.16) : Theme.accentSoft
                            NextboxText { anchors.centerIn: parent; text: row.modelData.network; color: row.modelData.network === "UDP" ? Theme.mid : Theme.accent; font.pixelSize: 10; font.weight: Font.Bold }
                        }
                        NextboxText {
                            anchors { left: net.right; leftMargin: 8; verticalCenter: parent.verticalCenter }
                            width: row.inner - table.wRight - 54
                            text: row.modelData.host
                            font.family: Theme.mono; font.pixelSize: Theme.fsSmall
                        }
                        NextboxText {
                            visible: table.showProcess
                            x: row.inner - table.wRight
                            width: table.wProcess - 12; anchors.verticalCenter: parent.verticalCenter
                            text: row.modelData.process || "—"; color: row.modelData.process ? Theme.text : Theme.text3
                            font.pixelSize: Theme.fsSmall
                        }
                        Row {
                            x: row.inner - table.wRight + table.wProcess
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: 5
                            Rectangle {
                                visible: row.modelData.tag
                                width: tagText.implicitWidth + 10; height: 15; radius: 4; color: Theme.hover; anchors.verticalCenter: parent.verticalCenter
                                NextboxText { id: tagText; anchors.centerIn: parent; text: row.modelData.tag; color: Theme.text2; font.pixelSize: 10; font.weight: Font.Bold }
                            }
                            NextboxText { text: row.modelData.step; font.pixelSize: Theme.fsSmall; anchors.verticalCenter: parent.verticalCenter; width: Math.min(implicitWidth, table.wRule - 12 - (row.modelData.tag ? tagText.implicitWidth + 15 : 0)) }
                        }
                        Row {
                            x: row.inner - table.wRight + table.wProcess + table.wRule
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: 4
                            NextboxFlag { visible: !row.modelData.direct && row.modelData.code; code: row.modelData.code; size: 11; anchors.verticalCenter: parent.verticalCenter }
                            NextboxText { text: row.modelData.exit; anchors.verticalCenter: parent.verticalCenter; width: Math.min(implicitWidth, table.wExit - 28); color: row.modelData.direct ? Theme.good : Theme.accent; font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold }
                        }
                        Figure { x: row.inner - table.wAge - 4 * table.wNum; text: Format.speed(row.modelData.downSpeed); color: row.modelData.downSpeed > 0 ? Theme.accent : Theme.text3 }
                        Figure { x: row.inner - table.wAge - 3 * table.wNum; text: Format.speed(row.modelData.upSpeed); color: row.modelData.upSpeed > 0 ? Theme.chartUp : Theme.text3 }
                        Figure { x: row.inner - table.wAge - 2 * table.wNum; text: Format.bytes(row.modelData.down); font.weight: Theme.semiBold }
                        Figure { x: row.inner - table.wAge - table.wNum; text: Format.bytes(row.modelData.up); color: Theme.text2 }
                        // under the pointer the age gives way to the button that closes the connection
                        NextboxText {
                            opacity: hover.hovered ? 0 : 1
                            visible: opacity > 0
                            Behavior on opacity { enabled: row.live; NumberAnimation { duration: Motion.fast } }
                            x: row.inner - table.wAge; width: table.wAge; horizontalAlignment: Text.AlignRight
                            anchors.verticalCenter: parent.verticalCenter
                            text: Format.duration(Session.now - row.modelData.start)
                            font.family: Theme.mono; font.pixelSize: Theme.fsFaint; font.weight: Theme.semiBold
                        }
                        NextboxButton {
                            opacity: hover.hovered ? 1 : 0
                            visible: opacity > 0
                            x: row.inner - width + 6
                            anchors.verticalCenter: parent.verticalCenter
                            kind: "ghost"; small: true; icon: "close"
                            Accessible.name: I18n.t("关闭这个连接")
                            onClicked: Api.closeConnection(row.modelData.id).catch(Session.fail)
                        }
                    }
                }

                NextboxText {
                    visible: root.rows.length === 0
                    anchors.centerIn: parent
                    text: !Session.running ? I18n.t("未连接") : root.query ? I18n.t("没有符合过滤条件的连接") : I18n.t("现在没有打开的连接")
                    color: Theme.text3
                }
            }
        }
    }

    // ---- a rule from a connection: what of it the rule matches by is chosen first
    // (its domain with the subdomains, the name alone, the address, the program),
    // then where the rule goes: a new rule to a target, or into a rule set.
    property var matches: []
    property int pickedMatch: 0
    function openMenu(item, conn, x, y) {
        connMenu.conn = conn
        if (!Session.policies.length) Session.loadPolicies()
        var host = connMenu.host, isIP = /^[\d.]+$/.test(host) || host.indexOf(":") >= 0
        var done = function (list) {
            if (conn.process) list.push({ kind: "process", value: conn.process, label: I18n.tf("程序 {0}", conn.process) })
            root.matches = list
            root.pickedMatch = 0
            connMenu.openAt(item, x, y)
        }
        var both = function (r) { var l = [{ kind: "suffix", value: r, label: I18n.tf("{0} 及子域名", r) }]; if (r !== host) l.push({ kind: "domain", value: host, label: I18n.tf("只有 {0}", host) }); done(l) }
        if (!host) done([])
        else if (isIP) done([{ kind: "cidr", value: host, label: I18n.tf("IP {0}", host) }])
        else if (AppInfo.mock) both(host.split(".").slice(-2).join("."))
        else Api.rootDomain(host).then(r => both(r || host), function () { both(host) })
    }
    function targetName(t) {
        if (t === "proxy") return I18n.t("当前节点")
        if (t === "direct") return I18n.t("直连")
        if (t === "block") return I18n.t("拦截")
        var p = Session.policies.find(x => "policy:" + x.id === t)
        return p ? p.name : t
    }
    function insertAt(list) { var cn = list.findIndex(r => r.kind === "scene" && r.values[0] === "cn"); return cn < 0 ? list.length : cn }
    function ruleFrom(m, target) {
        var list = JSON.parse(JSON.stringify(Session.settings.rules || []))
        list.splice(insertAt(list), 0, { kind: m.kind, values: [m.value], target: target })
        Session.patch({ rules: list })
        Session.notice(I18n.tf("已新建规则：{0} → {1}", m.value, targetName(target)), "success")
    }
    function addToSet(index, m) {
        var list = JSON.parse(JSON.stringify(Session.settings.rules || [])), set = list[index]
        if (!set || set.kind !== "set") return
        if (!set.items) set.items = []
        var item = set.items.find(i => i.kind === m.kind)
        if (!item) { item = { kind: m.kind, values: [] }; set.items.push(item) }
        if (item.values.indexOf(m.value) >= 0) { Session.notice(I18n.tf("「{0}」里已经有 {1}", set.name || "", m.value), "info"); return }
        item.values.push(m.value)
        Session.patch({ rules: list })
        Session.notice(I18n.tf("已把 {0} 加入「{1}」", m.value, set.name || ""), "success")
    }
    function newSet(m) {
        var list = JSON.parse(JSON.stringify(Session.settings.rules || []))
        list.splice(insertAt(list), 0, { kind: "set", name: m.value, values: [], items: [{ kind: m.kind, values: [m.value] }], target: "proxy" })
        Session.patch({ rules: list })
        Session.notice(I18n.tf("已新建规则集「{0}」，去向是当前节点，可在设置 → 分流规则里修改", m.value), "success")
    }

    NextboxMenu {
        id: connMenu
        property var conn: null
        readonly property string host: conn ? conn.host.replace(/:\d+$/, "") : ""
        readonly property bool named: host !== "" && !(/^[\d.]+$/.test(host) || host.indexOf(":") >= 0)
        readonly property var match: root.matches[root.pickedMatch] || null
        readonly property var sets: (Session.settings.rules || []).map((r, i) => ({ r: r, i: i })).filter(x => x.r.kind === "set").slice(0, 8)
        readonly property var targets: ["proxy", "direct", "block"].concat(Session.policies.slice(0, 6).map(p => "policy:" + p.id))
        minWidth: 230
        items: [{ title: true, label: host || "—" }]
            .concat(match ? [{ title: true, label: I18n.t("按什么匹配") }].concat(root.matches.map((m, i) => ({ label: m.label, icon: i === root.pickedMatch ? "check" : "", keep: true, run: () => root.pickedMatch = i })))
                .concat([{ separator: true }, { title: true, label: I18n.t("新建规则") + " · " + I18n.t("去向") }])
                .concat(targets.map(t => ({ label: root.targetName(t), icon: t === "direct" ? "connections" : t === "block" ? "shield" : t === "proxy" ? "send" : "layers", danger: t === "block", run: () => root.ruleFrom(connMenu.match, t) })))
                .concat([{ separator: true }, { title: true, label: I18n.t("加入规则集") }])
                .concat(sets.length ? sets.map(x => ({ label: x.r.name || I18n.t("未命名规则集"), hint: "→ " + root.targetName(x.r.target), icon: "layers", run: () => root.addToSet(x.i, connMenu.match) })) : [{ label: I18n.t("还没有规则集"), disabled: true, icon: "layers", run: () => {} }])
                .concat([{ label: I18n.t("新建规则集…"), icon: "plus", run: () => root.newSet(connMenu.match) }, { separator: true }]) : [])
            .concat(named ? [{ label: I18n.t("在「试一试」里查看路径"), icon: "route", run: () => { Session.tryHost = connMenu.host; Session.settingsSection = "route"; Session.goPage("settings") } }] : [])
            .concat([
                { label: named ? I18n.t("复制域名") : I18n.t("复制 IP"), icon: "copy", run: () => { AppInfo.setClipboardText(connMenu.host); Session.notice(I18n.tf("已复制 {0}", connMenu.host), "success") } },
                { label: I18n.t("断开这条连接"), icon: "close", danger: true, run: () => Api.closeConnection(connMenu.conn.id).catch(Session.fail) }
            ])
    }
    function probe(what) {
        if (what === "menu") openMenu(root, { id: "x", host: "api.chat.example.com:443", process: "chrome.exe" }, 420, 90)
        else if (what === "churn") churn = 1
        else if (what.indexOf("sort:") === 0) sortBy = what.slice(5)
    }
}
