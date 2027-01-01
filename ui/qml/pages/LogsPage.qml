import QtQuick
import QtQuick.Controls.Basic
import NextBox
import "../LogLines.js" as LogLines

// 日志: what NextBox and the core report, newest at the bottom. The view
// follows new lines while it is scrolled to the end and no line is selected.
Item {
    id: root
    property bool entrance: true
    property string query: ""
    property string level: "all"         // all, warn (warnings and errors) or error
    property string way: "all"           // all, or where the connection of a line went: proxy, direct, block

    // A line's level (LogLines.js: the test the home page counts its warnings with)
    function isError(l) { return LogLines.isError(l) }
    function isWarn(l) { return LogLines.isWarn(l) }
    // Opened by the home page's link (日志 · N 条警告): that level alone, nothing else
    // filtered, at the newest line. Opened any other way, it is as it was left.
    function take() {
        if (!Session.logsLevel) return
        level = Session.logsLevel
        Session.logsLevel = ""
        way = "all"; query = ""; searchField.text = ""
        clearSel()
        follow = true
        Qt.callLater(root.toEnd)
    }
    Connections { target: Session; function onLogsLevelChanged() { root.take() } }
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
    // (lines that are selected stay where they are: nothing scrolls under the hand)
    readonly property bool following: follow && selCount === 0
    // (a line taken while the list is on its way to the end stops it there)
    onFollowingChanged: { if (following) Qt.callLater(root.toEndIfFollowing); else glide.stop() }
    // (asked again when the call comes: a click that takes other lines lets the old ones go first,
    // and for that moment nothing is selected)
    function toEndIfFollowing() { if (following) toEnd() }

    // ---- Selected lines: a click takes one, Ctrl + click adds or removes one, Shift +
    // click takes the lines from the one clicked before. Kept in the model (sel), so it
    // stays with its lines while others come and go.
    property int selCount: 0
    property int anchor: -1          // the line clicked last, where a Shift + click starts
    function setSel(i, on) { if (shown.get(i).sel !== on) { shown.setProperty(i, "sel", on); selCount += on ? 1 : -1 } }
    function clearSel() {
        if (selCount > 0) for (var i = 0; i < shown.count; i++) if (shown.get(i).sel) shown.setProperty(i, "sel", false)
        selCount = 0; anchor = -1
    }
    function selectAll() { for (var i = 0; i < shown.count; i++) setSel(i, true); if (anchor < 0) anchor = shown.count - 1 }
    function click(i, mods) {
        if (i < 0 || i >= shown.count) return
        if (mods & Qt.ShiftModifier) {
            var from = anchor >= 0 && anchor < shown.count ? anchor : i
            if (!(mods & Qt.ControlModifier)) clearSel()
            for (var j = Math.min(from, i); j <= Math.max(from, i); j++) setSel(j, true)
            anchor = from
        }
        else if (mods & Qt.ControlModifier) { setSel(i, !shown.get(i).sel); anchor = i }
        else { clearSel(); setSel(i, true); anchor = i }
    }
    function selected() { var out = []; for (var i = 0; i < shown.count; i++) if (shown.get(i).sel) out.push(shown.get(i).entry); return out }
    function copyLines(lines) { AppInfo.setClipboardText(lines.join("\n")); Session.notice(I18n.t("已复制 ") + lines.length + I18n.t(" 行日志"), "success") }
    // the button and Ctrl+C: the selected lines, or all that are shown
    function copy() { if (selCount > 0) copyLines(selected()); else if (rows.length) copyLines(rows) }
    // (a text field keeps these keys for itself while it is typed in)
    Shortcut { sequences: [StandardKey.Copy]; enabled: root.visible && root.selCount > 0; onActivated: root.copy() }
    Shortcut { sequences: [StandardKey.SelectAll]; enabled: root.visible && shown.count > 0; onActivated: root.selectAll() }
    Shortcut { sequence: "Esc"; enabled: root.visible && root.selCount > 0; onActivated: root.clearSel() }

    // ---- The view keeps its lines. rows is a new list whenever a line arrives;
    // shown as it is, every line on screen was made anew each time. The usual
    // change is lines dropped at the start and new ones at the end: the model
    // (shown) is changed by just that, and the new lines come in. Any other
    // change (a filter, a search, 清空) gives the view the list anew. What the
    // view shows is, line for line, rows.
    ListModel { id: shown }
    NextboxListMotion { id: lineMotion }
    property var had: []             // the lines in shown
    onRowsChanged: { sync(); if (following) Qt.callLater(root.toEndIfFollowing) }
    Component.onCompleted: { sync(); take(); if (following) Qt.callLater(root.toEndIfFollowing) }
    // Out of sight (another page in front, the window minimised or in the tray)
    // the view is left as it is, and given the list anew when it is back: lines
    // that come in with a movement nobody draws stayed see-through (see ConnectionsPage).
    readonly property bool inFront: visible && Session.windowVisible && !Session.windowMinimized
    property bool stale: false
    onInFrontChanged: if (inFront && stale) { sync(); if (following) Qt.callLater(root.toEndIfFollowing) }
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
            // the selected lines that are still there (the same list, some gone from its start) stay selected
            var keep = {}, kept = 0
            if (cut >= 0 && selCount > 0) for (i = cut; i < m && i < shown.count; i++) if (shown.get(i).sel) { keep[i - cut] = true; kept++ }
            anchor = cut >= 0 && anchor >= cut ? anchor - cut : -1
            selCount = kept
            // (the lines the view keeps to use again go first: used again after the list was
            // given anew, one could keep the text it showed before, see ConnectionsPage)
            view.reuseItems = false
            view.model = null
            shown.clear()
            if (n) shown.append(list.map(function (l, at) { return { entry: l, sel: keep[at] === true } }))
            view.model = shown
            view.reuseItems = true
        } else {
            if (cut > 0) {
                for (i = 0; i < cut && selCount > 0; i++) if (shown.get(i).sel) selCount--
                anchor = anchor >= cut ? anchor - cut : -1
                shown.remove(0, cut)
            }
            if (fresh > 0) shown.append(list.slice(n - fresh).map(function (l) { return { entry: l, sel: false } }))
        }
        had = list
        // (for the probes) the model must say what the list says
        if (AppInfo.mock) {
            var ok = shown.count === n
            for (i = 0; ok && i < n; i++) ok = shown.get(i).entry === list[i]
            if (!ok) console.warn("logs: the model does not match the list")
            var sels = 0
            for (i = 0; i < shown.count; i++) if (shown.get(i).sel) sels++
            if (sels !== selCount) console.warn("logs: " + sels + " lines are selected, counted " + selCount)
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
    NumberAnimation { id: glide; target: view; property: "contentY"; duration: Motion.base; easing.type: Easing.OutCubic; onFinished: if (root.following) view.positionViewAtEnd() }
    // for the probes: lines keep arriving
    property int fed: 0
    Timer {
        id: feeder
        interval: 700; repeat: true
        onTriggered: { root.fed += 1; var t = Qt.formatTime(new Date(), "HH:mm:ss"); Session.appendLogs({ next: Session.logNext + 2, lines: [t + " INFO outbound/vless[Tokyo 01]: outbound connection to example.com:443 #" + root.fed, t + (root.fed % 3 ? " INFO router: found process path: C:\\Program Files\\Example\\example.exe" : " WARN dns: lookup failed for example.org, retrying with the next server; this line is long enough to take two lines in the window as it is")] }) }
    }
    // ---- for the probes: clicks and keys handed to the window as Windows would hand them
    // (AppInfo.probeClick / probeKey: a click with Ctrl held goes the whole way a real one
    // does from Qt's own door on), one step after another, each saying what it left.
    Timer { id: stepper; property var steps: []; interval: 180; repeat: true; onTriggered: { if (!steps.length) { stop(); return } steps.shift()() } }
    function probeSteps(list) { stepper.steps = list; stepper.start() }
    function probeLine(i, mods, button) {
        var it = view.itemAtIndex(i)
        if (!it) { console.log("probe logs: no line " + i); return }
        var p = it.mapToItem(null, 120, it.height / 2)
        AppInfo.probeClick(p.x, p.y, mods || 0, button || 0)
    }
    function probeSay(what) {
        var at = []
        for (var i = 0; i < shown.count; i++) if (shown.get(i).sel) at.push(i)
        console.log("probe logs: " + what + " -> lines " + JSON.stringify(at) + ", selCount " + selCount + ", following " + following + ", of " + shown.count)
    }
    function probe(what) {
        var ctrl = Qt.ControlModifier, shift = Qt.ShiftModifier
        if (what === "feed" && AppInfo.mock) feeder.start()
        // a click, Ctrl + clicks (one added, one removed), a Shift + click, one more added; then Ctrl+C
        else if (what === "select") probeSteps([
            () => probeLine(1, 0), () => probeSay("click line 1"),
            () => probeLine(3, ctrl), () => probeSay("Ctrl+click line 3"),
            () => probeLine(1, ctrl), () => probeSay("Ctrl+click line 1 again"),
            () => probeLine(6, shift), () => probeSay("Shift+click line 6"),
            () => probeLine(8, ctrl), () => probeSay("Ctrl+click line 8"),
            () => AppInfo.probeKey(Qt.Key_C, ctrl), () => console.log("probe logs: Ctrl+C -> clipboard has " + (AppInfo.clipboardText() ? AppInfo.clipboardText().split("\n").length : 0) + " lines, the first: " + AppInfo.clipboardText().split("\n")[0])])
        else if (what === "selectall") probeSteps([() => probeLine(2, 0), () => AppInfo.probeKey(Qt.Key_A, ctrl), () => probeSay("click line 2, Ctrl+A")])
        else if (what === "selesc") probeSteps([() => probeLine(2, 0), () => probeLine(4, ctrl), () => probeSay("two lines"), () => AppInfo.probeKey(Qt.Key_Escape, 0), () => probeSay("Esc")])
        // a click on the room under the last line
        else if (what === "selempty") probeSteps([() => probeLine(2, 0), () => probeSay("click line 2"), () => { var p = view.mapToItem(null, 120, view.height - 12); AppInfo.probeClick(p.x, p.y, 0, 0) }, () => probeSay("click under the last line")])
        // the button at the top, with lines selected
        else if (what === "selcopy") probeSteps([() => probeLine(2, 0), () => probeLine(4, shift), () => root.copy(), () => console.log("probe logs: the copy button with 3 selected -> clipboard has " + AppInfo.clipboardText().split("\n").length + " lines")])
        // lines keep arriving while some are selected: the list stays where it is
        else if (what === "selfeed") { for (var n = 0; n < 40; n++) Session.appendLogs({ next: Session.logNext + 1, lines: ["12:00:" + (n < 10 ? "0" : "") + n + " INFO outbound/vless[Tokyo 01]: outbound connection to example.com:443 #" + n] }); probeSteps([() => {}, () => {}, () => {}, () => view.positionViewAtBeginning(), () => probeLine(2, 0), () => probeLine(5, shift), () => feeder.start(), () => {}, () => {}, () => {}, () => {}, () => {}, () => {}, () => {}, () => {}, () => probeSay("lines arriving; at the end of the list: " + view.atYEnd)]) }
        // a click while the list is on its way to new lines: it stops there
        else if (what === "selglide") { for (var g = 0; g < 14; g++) Session.appendLogs({ next: Session.logNext + 1, lines: ["12:00:" + (g < 10 ? "0" : "") + g + " INFO outbound/vless[Tokyo 01]: outbound connection to example.com:443 #" + g] }); Motion.scale = 5; probeSteps([() => { for (var k = 0; k < 6; k++) Session.appendLogs({ next: Session.logNext + 1, lines: ["12:01:0" + k + " INFO dns: exchanged example.org #" + k] }) }, () => { console.log("probe logs: gliding " + glide.running + " at " + Math.round(view.contentY)); probeLine(view.indexAt(100, view.contentY + 60), 0) }, () => { probeSay("a click on the way; gliding " + glide.running + " at " + Math.round(view.contentY)) }, () => {}, () => {}, () => {}, () => console.log("probe logs: later at " + Math.round(view.contentY) + ", at the end: " + view.atYEnd)]) }
        // the menu of a line (a right click): with lines selected and one host in the line; with three hosts
        else if (what === "linemenu") probeSteps([() => probeLine(1, 0), () => probeLine(3, ctrl), () => probeLine(8, 0, Qt.RightButton), () => probeSay("right click on line 8")])
        else if (what === "linemenu3") { Session.appendLogs({ next: Session.logNext + 1, lines: ["12:00:00 INFO dns: lookup succeed for example.com: 198.51.100.7 2001:db8::7"] }); probeSteps([() => {}, () => probeLine(shown.count - 1, 0, Qt.RightButton)]) }
    }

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
            // how many lines are selected, and the way out of it
            NextboxReveal {
                along: ""
                shown: root.selCount > 0
                anchors.right: parent.right
                y: Theme.control + 10
                width: selRow.width; height: Theme.control
                Row {
                    id: selRow
                    height: Theme.control
                    spacing: 4
                    property int said: 0
                    readonly property int now: root.selCount
                    onNowChanged: if (now > 0) said = now
                    NextboxText { anchors.verticalCenter: parent.verticalCenter; text: I18n.tf("已选 {0} 行", selRow.said); color: Theme.accent; font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold }
                    NextboxPressable {
                        anchors.verticalCenter: parent.verticalCenter
                        width: 22; height: 22
                        Accessible.name: I18n.t("取消选择")
                        onClicked: root.clearSel()
                        NextboxTint { radius: 6; color: Theme.hover; shown: parent.hovered }
                        NextboxIcon { anchors.centerIn: parent; name: "close"; size: 12; color: parent.hovered ? Theme.text : Theme.text3; Behavior on color { ColorAnimation { duration: Motion.fast } } }
                        NextboxTip { visible: parent.hovered; text: I18n.t("取消选择") + "（Esc）" }
                    }
                }
            }
            Row {
                height: Theme.control
                spacing: 8
                NextboxTextField { id: searchField; width: 200; placeholder: I18n.t("搜索日志"); onEdited: t => root.query = t }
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
                    // (switched on while lines are selected, it lets them go: they are what holds the list)
                    NextboxSwitch { checked: root.following; Accessible.name: I18n.t("自动滚动"); onToggled: on => { if (on) root.clearSel(); root.follow = on; if (on) view.positionViewAtEnd() } }
                }
                Rectangle { width: 1; height: 20; anchors.verticalCenter: parent.verticalCenter; color: Theme.line }
                NextboxButton { text: root.selCount > 0 ? I18n.tf("复制 {0} 行", root.selCount) : I18n.t("复制"); icon: "copy"; enabled: root.rows.length > 0; onClicked: root.copy() }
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
                anchors { fill: parent; margins: 10; leftMargin: 4; rightMargin: 4 }
                clip: true
                // (the keys of the list, Ctrl+C and Ctrl+A, are the page's shortcuts: a click here takes the focus from the search field)
                activeFocusOnTab: false
                keyNavigationEnabled: false      // (the arrow keys would walk the view's own current line, from the first one)
                // a click on the room under the last line lets the selection go
                TapHandler { id: viewTap; onTapped: { view.forceActiveFocus(); if (view.indexAt(viewTap.point.position.x + view.contentX, viewTap.point.position.y + view.contentY) < 0) root.clearSel() } }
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
                    required property bool sel
                    required property int index
                    readonly property string modelData: entry
                    readonly property var kind: root.kinds[root.kindOf(modelData)]
                    width: view.width - 6
                    height: lineText.height
                    // (the keys held are the handler's to tell: the point handed to onTapped knows none)
                    TapHandler { id: lineTap; onTapped: { view.forceActiveFocus(); root.click(line.index, lineTap.point.modifiers) } }
                    TapHandler { acceptedButtons: Qt.RightButton; onTapped: ev => { lineMenu.text = line.modelData; lineMenu.openAt(line, ev.position.x, ev.position.y) } }
                    // (a line that left faded out: it does not come back see-through for another line)
                    ListView.onReused: line.opacity = 1
                    // selected: tinted, a bar of the accent colour at its left
                    Rectangle {
                        visible: line.sel
                        anchors.fill: parent
                        color: Theme.accentSoft
                        Rectangle { width: 2; height: parent.height; color: Theme.accent }
                    }
                    Rectangle {
                        x: 6; y: 2; width: 34; height: 16; radius: 5
                        color: Theme.fade(line.kind.tone, 0.14)
                        NextboxText {
                            anchors.centerIn: parent
                            text: line.kind.text
                            color: line.kind.tone; font.pixelSize: 10; font.weight: Font.Bold
                        }
                    }
                    Text {
                        id: lineText
                        x: 48
                        width: parent.width - 54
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
                    // the domain names and addresses of the line (three at most): one is offered as such, several each by its name
                    readonly property var hosts: LogLines.hosts(text, 3)
                    function copyHost(h) { AppInfo.setClipboardText(h); Session.notice(I18n.tf("已复制 {0}", h), "success") }
                    items: (root.selCount > 0 ? [{ label: I18n.tf("复制选中的 {0} 行", root.selCount), icon: "copy", run: () => root.copyLines(root.selected()) }] : []).concat([
                        { label: I18n.t("复制这一行"), icon: "copy", run: () => { AppInfo.setClipboardText(lineMenu.text); Session.notice(I18n.t("已复制这一行"), "success") } }
                    ]).concat(hosts.length === 1 ? [{ label: I18n.t("复制这一行里的域名 / 地址"), hint: hosts[0], icon: "link", run: () => lineMenu.copyHost(lineMenu.hosts[0]) }]
                              : hosts.map(h => ({ label: I18n.tf("复制 {0}", h), icon: "link", run: () => lineMenu.copyHost(h) }))).concat([
                        { label: I18n.t("复制显示的全部日志"), icon: "copy", disabled: root.rows.length === 0, run: () => { AppInfo.setClipboardText(root.rows.join("\n")); Session.notice(I18n.t("日志已复制"), "success") } },
                        { separator: true },
                        { label: I18n.t("全选"), icon: "check", disabled: shown.count === 0, run: () => root.selectAll() }
                    ])
                }
            }
        }
    }
}
