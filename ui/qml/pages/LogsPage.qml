import QtQuick
import QtQuick.Controls.Basic
import NextBox

// 日志: what NextBox and the core report, newest at the bottom. The view
// follows new lines while it is scrolled to the end.
Item {
    id: root
    property bool entrance: true
    property string query: ""
    property string level: "all"         // all, warn (warnings and errors) or error
    property string way: "all"           // all, or where the connection of a line went: proxy, direct, block

    // A line's level is the one the core wrote. NextBox's own lines have none:
    // they count as errors when they report a failure.
    function isError(l) { return /\b(FATAL|ERROR|PANIC)\b/.test(l) || (l.indexOf("[GUI]") >= 0 && /失败|错误|意外退出/.test(l)) }
    function isWarn(l) { return isError(l) || /\bWARN(ING)?\b/.test(l) }
    // Where the connection a line is about went, from the outbound the core names
    // ("outbound/vless[Tokyo 01]: …"); "" for lines that are not about a connection.
    function wayOf(l) {
        if (/outbound\/block|\breject(ed|ing)?\b/i.test(l)) return "block"
        if (/outbound\/direct\b/.test(l)) return "direct"
        if (/outbound\/[a-z0-9_-]+\[/.test(l)) return "proxy"
        return ""
    }
    // What a line is about, for the tag in front of it: where a connection went
    // (wayOf), or else the part of the core that wrote it: a connection handed over
    // by a program ("in"), a name looked up ("dns"), a routing decision ("route"),
    // NextBox itself ("app"), anything else of the core ("core").
    function kindOf(l) {
        var w = wayOf(l)
        if (w) return w
        if (l.indexOf("[GUI]") >= 0) return "app"
        if (/(^|\s)inbound\/[a-z0-9_-]+\[/.test(l)) return "in"
        if (/(^|\s)dns(\/[^\s:]*)?: /.test(l)) return "dns"
        if (/(^|\s)router: /.test(l)) return "route"
        return "core"
    }
    readonly property var kinds: ({
        proxy: { text: I18n.t("代理"), tone: Theme.accent }, direct: { text: I18n.t("直连"), tone: Theme.good }, block: { text: I18n.t("屏蔽"), tone: Theme.bad },
        "in": { text: I18n.t("入站"), tone: Theme.text2 }, dns: { text: "DNS", tone: Theme.dark ? "#7cb0ff" : "#3b82f6" }, route: { text: I18n.t("路由"), tone: Theme.dark ? "#b39dfa" : "#8b5cf6" },
        app: { text: I18n.t("软件"), tone: Theme.text3 }, core: { text: I18n.t("内核"), tone: Theme.text3 }
    })
    // A line as the list shows it: the core's "+0800 2026-12-23 20:56:25" in front is
    // the time alone. (Copied lines and the log file keep all of it.)
    function shortLine(l) { return l.replace(/^[+-]\d{4} \d{4}-\d{2}-\d{2} (\d{2}:\d{2}:\d{2})/, "$1") }
    readonly property var rows: {
        var q = query.trim().toLowerCase(), list = Session.logLines
        if (level === "warn") list = list.filter(isWarn)
        else if (level === "error") list = list.filter(isError)
        if (way !== "all") list = list.filter(l => wayOf(l) === way)
        if (q) list = list.filter(l => l.toLowerCase().indexOf(q) >= 0)
        return list
    }
    property bool follow: true

    // ---- The view keeps its lines. rows is a new list whenever a line arrives;
    // shown as it is, every line on screen was made anew each time. The usual
    // change is lines dropped at the start and new ones at the end: the model
    // (shown) is changed by just that, and the new lines come in. Any other
    // change (a filter, a search, 清空) gives the view the list anew. What the
    // view shows is, line for line, rows.
    ListModel { id: shown }
    NextboxListMotion { id: lineMotion }
    property var had: []             // the lines in shown
    onRowsChanged: { sync(); if (follow) Qt.callLater(root.toEnd) }
    Component.onCompleted: { sync(); if (follow) Qt.callLater(root.toEnd) }
    // Out of sight (another page in front, the window minimised or in the tray)
    // the view is left as it is, and given the list anew when it is back: lines
    // that come in with a movement nobody draws stayed see-through (see ConnectionsPage).
    readonly property bool inFront: visible && Session.windowVisible && !Session.windowMinimized
    property bool stale: false
    onInFrontChanged: if (inFront && stale) { sync(); if (follow) Qt.callLater(root.toEnd) }
    function sync() {
        if (!inFront) { stale = true; return }
        var list = rows, n = list.length, old = had, m = old.length, cut = -1, i
        if (list === old && !stale) return
        // how many lines went from the start: the rest of the old ones must be the start of the new list
        if (m > 0 && n > 0) {
            for (var c = 0; c < m && cut < 0; c++) {
                var len = m - c
                if (len > n) continue
                for (i = 0; i < len && old[c + i] === list[i]; i++) {}
                if (i === len) cut = c
            }
        }
        var fresh = cut < 0 ? n : n - (m - cut)
        if (stale || cut < 0 || fresh > 300) {
            stale = false
            // (the lines the view keeps to use again go first: used again after the list was
            // given anew, one could keep the text it showed before, see ConnectionsPage)
            view.reuseItems = false
            view.model = null
            shown.clear()
            if (n) shown.append(list.map(function (l) { return { entry: l } }))
            view.model = shown
            view.reuseItems = true
        } else {
            if (cut > 0) shown.remove(0, cut)
            if (fresh > 0) shown.append(list.slice(n - fresh).map(function (l) { return { entry: l } }))
        }
        had = list
        // (for the probes) the model must say what the list says
        if (AppInfo.mock) {
            var ok = shown.count === n
            for (i = 0; ok && i < n; i++) ok = shown.get(i).entry === list[i]
            if (!ok) console.warn("logs: the model does not match the list")
        }
    }
    // To the newest line. A few new lines are scrolled to, a long way is not.
    function toEnd() {
        if (view.count === 0) return
        // (where the end is, in the view's own measure as it is now: the lines at the end are made, so it is known)
        view.forceLayout()
        var from = view.contentY, to = view.originY + Math.max(0, view.contentHeight - view.height)
        if (!root.visible || Motion.reduced || to - from < 1 || to - from > view.height) { glide.stop(); view.positionViewAtEnd(); return }
        glide.from = from; glide.to = to
        glide.restart()
    }
    NumberAnimation { id: glide; target: view; property: "contentY"; duration: Motion.base; easing.type: Easing.OutCubic; onFinished: if (root.follow) view.positionViewAtEnd() }
    // for the probes: lines keep arriving
    property int fed: 0
    Timer {
        id: feeder
        interval: 700; repeat: true
        onTriggered: { root.fed += 1; var t = Qt.formatTime(new Date(), "HH:mm:ss"); Session.appendLogs({ next: Session.logNext + 2, lines: [t + " INFO outbound/vless[Tokyo 01]: outbound connection to example.com:443 #" + root.fed, t + (root.fed % 3 ? " INFO router: found process path: C:\\Program Files\\Example\\example.exe" : " WARN dns: lookup failed for example.org, retrying with the next server; this line is long enough to take two lines in the window as it is")] }) }
    }
    function probe(what) { if (what === "feed" && AppInfo.mock) feeder.start() }

    Item {
        anchors { fill: parent; leftMargin: 24; rightMargin: 24; topMargin: 20; bottomMargin: 20 }
        Item {
            id: bar
            width: parent.width
            height: Theme.control * 2 + 10
            Row {
                y: Theme.control + 10
                height: Theme.control
                spacing: 8
                NextboxText { anchors.verticalCenter: parent.verticalCenter; text: I18n.t("级别"); color: Theme.text3; font.pixelSize: Theme.fsSmall }
                NextboxSegmented {
                    width: 190
                    value: root.level
                    options: [{ value: "all", label: I18n.t("全部") }, { value: "warn", label: I18n.t("警告") }, { value: "error", label: I18n.t("错误") }]
                    onChosen: v => root.level = v
                }
                Item { width: 8; height: 1 }
                NextboxText { anchors.verticalCenter: parent.verticalCenter; text: I18n.t("去向"); color: Theme.text3; font.pixelSize: Theme.fsSmall }
                NextboxSegmented {
                    width: 250
                    value: root.way
                    options: [{ value: "all", label: I18n.t("全部") }, { value: "proxy", label: I18n.t("代理") }, { value: "direct", label: I18n.t("直连") }, { value: "block", label: I18n.t("屏蔽") }]
                    onChosen: v => root.way = v
                }
            }
            Row {
                height: Theme.control
                spacing: 8
                NextboxTextField { width: 200; placeholder: I18n.t("搜索日志"); onEdited: t => root.query = t }
                NextboxText { anchors.verticalCenter: parent.verticalCenter; text: root.rows.length + I18n.t(" 行"); color: Theme.text3; font.pixelSize: Theme.fsSmall; leftPadding: 2 }
            }
            Row {
                anchors.right: parent.right
                spacing: 8
                // how many lines the page keeps (日志页最多显示的条数)
                NextboxSelect {
                    width: 124
                    value: [200, 500, 1000, 2000].indexOf(Session.settings.logViewLimit) >= 0 ? Session.settings.logViewLimit : 1000
                    options: [200, 500, 1000, 2000].map(n => ({ value: n, label: I18n.tf("最多 {0} 条", n) }))
                    Accessible.description: I18n.t("日志页最多显示的条数")
                    onChosen: v => Session.patch({ logViewLimit: v })
                }
                Row {
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 6
                    NextboxText { anchors.verticalCenter: parent.verticalCenter; text: I18n.t("自动滚动"); color: Theme.text2 }
                    NextboxSwitch { checked: root.follow; Accessible.name: I18n.t("自动滚动"); onToggled: on => { root.follow = on; if (on) view.positionViewAtEnd() } }
                }
                Rectangle { width: 1; height: 20; anchors.verticalCenter: parent.verticalCenter; color: Theme.line }
                NextboxButton { text: I18n.t("复制"); icon: "copy"; enabled: root.rows.length > 0; onClicked: { AppInfo.setClipboardText(root.rows.join("\n")); Session.notice(I18n.t("已复制 ") + root.rows.length + I18n.t(" 行日志"), "success") } }
                NextboxButton { text: I18n.t("清空"); icon: "eraser"; onClicked: Session.clearLogs() }
                NextboxButton { text: I18n.t("日志文件"); icon: "folder"; onClicked: Api.openLogDir().catch(Session.fail) }
            }
        }
        Rectangle {
            anchors { left: parent.left; right: parent.right; top: bar.bottom; topMargin: 14; bottom: parent.bottom }
            radius: Theme.radius
            color: Theme.card
            border.width: 1
            border.color: Theme.cardBorder
            ListView {
                acceptedButtons: Qt.NoButton     // the wheel, the touchpad and the bar scroll; a press and drag with the mouse does not
                id: view
                anchors { fill: parent; margins: 10; rightMargin: 4 }
                clip: true
                model: shown
                add: lineMotion.add
                remove: lineMotion.remove
                displaced: lineMotion.displaced
                boundsBehavior: Flickable.StopAtBounds
                reuseItems: true
                // (the hand on the list: it is not pulled to the end under it)
                onMovementStarted: glide.stop()
                onMovementEnded: root.follow = atYEnd
                ScrollBar.vertical: NextboxScrollBar {
                    room: 14
                    onPressedChanged: { if (pressed) glide.stop(); else root.follow = view.atYEnd }
                }
                delegate: Item {
                    id: line
                    required property string entry
                    readonly property string modelData: entry
                    readonly property var kind: root.kinds[root.kindOf(modelData)]
                    width: view.width - 12
                    height: lineText.height
                    TapHandler { acceptedButtons: Qt.RightButton; onTapped: ev => { lineMenu.text = line.modelData; lineMenu.openAt(line, ev.position.x, ev.position.y) } }
                    // (a line that left faded out: it does not come back see-through for another line)
                    ListView.onReused: line.opacity = 1
                    Rectangle {
                        y: 2; width: 34; height: 16; radius: 5
                        color: Theme.fade(line.kind.tone, 0.14)
                        NextboxText {
                            anchors.centerIn: parent
                            text: line.kind.text
                            color: line.kind.tone; font.pixelSize: 10; font.weight: Font.Bold
                        }
                    }
                    Text {
                        id: lineText
                        x: 42
                        width: parent.width - 42
                        text: root.shortLine(line.modelData)
                        textFormat: Text.PlainText
                        wrapMode: Text.WrapAnywhere
                        // the level decides the colour: warnings amber, errors red
                        color: root.isError(line.modelData) ? Theme.bad : root.isWarn(line.modelData) ? Theme.mid : line.modelData.indexOf("[GUI]") >= 0 ? Theme.text : Theme.text2
                        font.family: Theme.mono
                        font.pixelSize: Theme.fsSmall
                        lineHeight: 1.35
                    }
                }
                NextboxText {
                    visible: root.rows.length === 0
                    anchors.centerIn: parent
                    text: root.query || root.level !== "all" || root.way !== "all" ? I18n.t("没有符合条件的日志") : I18n.t("暂无日志")
                    color: Theme.text3
                }
                NextboxMenu {
                    id: lineMenu
                    property string text
                    items: [
                        { label: I18n.t("复制这一行"), icon: "copy", run: () => { AppInfo.setClipboardText(lineMenu.text); Session.notice(I18n.t("已复制这一行"), "success") } },
                        { label: I18n.t("复制显示的全部日志"), icon: "copy", disabled: root.rows.length === 0, run: () => { AppInfo.setClipboardText(root.rows.join("\n")); Session.notice(I18n.t("日志已复制"), "success") } }
                    ]
                }
            }
        }
    }
}
