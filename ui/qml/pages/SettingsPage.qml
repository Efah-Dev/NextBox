import QtQuick
import NextBox
import "../SearchIndex.js" as SearchIndex

// 设置: the sections on the left, the open one on the right.
Item {
    id: root
    property bool entrance: true
    property string section: "general"
    function probe(what) {
        if (what.indexOf("search:") === 0) { query = what.slice(7); searchField.text = query }
        else if (what.indexOf("goto:") === 0) { query = what.slice(5); searchField.text = query; Qt.callLater(function () { if (root.hits.length) root.goTo(root.hits[0]) }) }
        // the end of the section that is open
        else if (what === "bottom") scroll.contentY = Math.max(0, scroll.contentHeight - scroll.height)
        else if (loader.item && loader.item.probe) loader.item.probe(what)
    }

    // ---- 搜索设置: the settings by their names and the lines under them
    // (SearchIndex.js, made from the sections by tools/gen-search.mjs), in the
    // language shown; a section is also found by its own name.
    property string query: ""
    // (分流 is a page of its own; its settings are found here all the same, and lead there)
    readonly property var sectionNames: { var m = { route: I18n.t("分流") }; groups.forEach(g => g.items.forEach(i => m[i.id] = i.label)); return m }
    readonly property var hits: {
        var q = query.trim().toLowerCase()
        if (!q) return []
        var out = [], named = {}
        SearchIndex.rows.forEach(function (r) {
            var label = I18n.t(r.l), hint = r.h ? I18n.t(r.h) : ""
            if ((label + " " + hint + " " + r.l + " " + r.h).toLowerCase().indexOf(q) >= 0) { out.push({ s: r.s, label: label, hint: hint }); named[r.s] = true }
        })
        Object.keys(sectionNames).forEach(function (id) { if (!named[id] && sectionNames[id].toLowerCase().indexOf(q) >= 0) out.push({ s: id, label: sectionNames[id], hint: "" }) })
        return out.slice(0, 40)
    }
    // The setting that was picked: its section opens, the page scrolls to it and it lights up for a moment.
    property var wanted: null
    property int tries: 0
    function goTo(h) {
        if (place(h.s) === "route") { Session.routeFind = h.label; Session.goPage("route"); return }
        wanted = h
        tries = 0
        if (shownSection === place(h.s) && section === place(h.s) && loader.status === Loader.Ready && !leave.running) showWanted.restart()
        else if (section !== place(h.s)) section = place(h.s)
    }
    Timer { id: showWanted; interval: 420; onTriggered: root.reveal() }
    function find(item, label) {
        if (!item) return null
        if ((item.label === label && item.hint !== undefined) || (item.title === label && item.entrance !== undefined)) return item
        var kids = item.children
        for (var i = 0; kids && i < kids.length; i++) { var f = find(kids[i], label); if (f) return f }
        return null
    }
    function reveal() {
        var h = wanted
        wanted = null
        if (!h || !loader.item) return
        // what is folded away (高级) opens for the setting that was looked for
        function open(item, depth) {
            if (item.unfold) item.unfold()
            for (var i = 0; depth < 1 && item.children && i < item.children.length; i++) open(item.children[i], depth + 1)
        }
        open(loader.item, 0)
        var it = find(loader.item, h.label)
        // (what was folded away a moment ago is not there yet: looked for once more when it has opened)
        if (it && !it.visible && tries < 2) { tries++; wanted = h; showWanted.restart(); return }
        if (!it || !it.visible) return
        var p = it.mapToItem(holder, 0, 0)
        var top = it.height > scroll.height ? p.y - 8 : p.y - (scroll.height - it.height) / 2
        glide.to = Math.max(0, Math.min(Math.max(0, scroll.contentHeight - scroll.height), top))
        glide.restart()
        flash.x = p.x - 8; flash.y = p.y; flash.width = it.width + 16; flash.height = it.height
        flashing.restart()
    }
    NumberAnimation { id: glide; target: scroll; property: "contentY"; duration: Motion.slow; easing.type: Easing.OutCubic }
    Shortcut { sequences: [StandardKey.Find]; enabled: root.visible; onActivated: { searchField.input.forceActiveFocus(); searchField.input.selectAll() } }
    Shortcut { sequences: ["Return", "Enter"]; enabled: searchField.input.activeFocus && root.hits.length > 0; onActivated: root.goTo(root.hits[0]) }
    Shortcut { sequence: "Esc"; enabled: searchField.input.activeFocus && root.query !== ""; onActivated: { root.query = ""; searchField.text = "" } }
    function take() {
        if (!Session.settingsSection) return
        var to = place(Session.settingsSection)
        Session.settingsSection = ""
        if (to === "route") Session.goPage("route"); else section = to
    }
    Component.onCompleted: { take(); shownSection = section }
    Connections { target: Session; function onSettingsSectionChanged() { root.take() } }

    // Thirteen sections. Two short ones were folded into their neighbour (WebDAV 备份 and 安全
    // into 备份与安全) and 分组代理, which only led to the node page, is gone; what still asks
    // for one of those by its old name is taken to where it went. (3.1.1) 分流规则 is the page
    // 分流 ("route": see take and goTo), 订阅与测试 is 订阅 ("sub") and 测试 ("test"), and
    // 日志与诊断 is 日志 ("logs") and 断流与诊断 ("diag").
    readonly property var moved: ({ webdav: "backup", security: "backup", policy: "route" })
    function place(id) { return moved[id] || id }
    readonly property var groups: [
        { label: I18n.t("基础"), items: [{ id: "general", label: I18n.t("常规"), icon: "settings" }, { id: "appearance", label: I18n.t("外观"), icon: "palette" },
                             { id: "hotkeys", label: I18n.t("快捷键"), icon: "key" }, { id: "tray", label: I18n.t("托盘菜单"), icon: "tray" }] },
        { label: I18n.t("代理"), items: [{ id: "inbound", label: I18n.t("端口与系统代理"), icon: "inbound" }, { id: "tun", label: I18n.t("TUN 模式"), icon: "tun" },
                                { id: "dns", label: "DNS", icon: "dns" }] },
        { label: I18n.t("节点"), items: [{ id: "sub", label: I18n.t("订阅"), icon: "rss" }, { id: "test", label: I18n.t("测试", "section"), icon: "zap" }] },
        { label: I18n.t("数据"), items: [{ id: "backup", label: I18n.t("备份与安全"), icon: "backup" }, { id: "logs", label: I18n.t("日志"), icon: "logs" },
                                { id: "diag", label: I18n.t("断流与诊断"), icon: "pulse" }, { id: "about", label: I18n.t("关于"), icon: "info" }] }
    ]
    readonly property var files: ({
        general: "settings/GeneralSection.qml", appearance: "settings/AppearanceSection.qml", inbound: "settings/InboundSection.qml",
        tun: "settings/TunSection.qml", dns: "settings/DnsSection.qml", sub: "settings/SubSection.qml", test: "settings/TestSection.qml",
        hotkeys: "settings/HotkeySection.qml", tray: "settings/TraySection.qml",
        backup: "settings/BackupAllSection.qml", logs: "settings/LogSection.qml", diag: "settings/DiagSection.qml", about: "settings/AboutSection.qml"
    })

    Rectangle {
        id: side
        width: Theme.sideWidth
        height: parent.height
        color: Theme.panel
        Rectangle { anchors.right: parent.right; width: 1; height: parent.height; color: Theme.cardBorder }
        NextboxScroll {
            x: 16; y: 10
            width: parent.width - 22
            height: parent.height - 16
            spacing: 0
          // the page's name, above the search (as 2.x had it)
          NextboxText { x: 12; height: 30; verticalAlignment: Text.AlignVCenter; text: I18n.t("设置"); font.pixelSize: Theme.fsTitle; font.weight: Font.Bold }
          // (as high as the field: the first group's own room above its name is then
          // what is between the field and it, the same as between two groups)
          Item {
            width: parent.width - 6
            height: searchField.height
            NextboxTextField {
                id: searchField
                width: parent.width
                small: true
                placeholder: I18n.t("搜索设置")
                onEdited: t => root.query = t
            }
            NextboxPressable {
                visible: root.query !== ""
                anchors { right: searchField.right; rightMargin: 6; verticalCenter: searchField.verticalCenter }
                width: 20; height: 20
                Accessible.name: I18n.t("清除")
                onClicked: { root.query = ""; searchField.text = "" }
                NextboxIcon { anchors.centerIn: parent; name: "close"; size: 11; color: parent.hovered ? Theme.text : Theme.text3; Behavior on color { ColorAnimation { duration: Motion.fast } } }
            }
          }
          Column {
            id: results
            // (what a search finds and the list of the sections take each other's place: the one that comes fades in)
            readonly property bool on: root.query.trim() !== ""
            visible: on
            opacity: on ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Motion.fast } }
            width: parent.width - 6
            spacing: 2
            topPadding: 12
            Repeater {
                model: root.hits
                NextboxPressable {
                    id: hit
                    required property var modelData
                    width: results.width; height: 46
                    pressScale: 0.98
                    Accessible.role: Accessible.ListItem
                    Accessible.name: modelData.label
                    Accessible.description: modelData.hint
                    onClicked: root.goTo(hit.modelData)
                    Rectangle { anchors.fill: parent; radius: Theme.radiusSm; color: Theme.fade(Theme.text, hit.hovered ? (Theme.dark ? 0.07 : 0.045) : 0); Behavior on color { ColorAnimation { duration: Motion.fast } } }
                    Column {
                        x: 12; width: parent.width - 20
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: 1
                        NextboxText { width: parent.width; text: hit.modelData.label; font.weight: Theme.semiBold }
                        NextboxText { width: parent.width; text: root.sectionNames[hit.modelData.s] || ""; color: Theme.text3; font.pixelSize: Theme.fsFaint }
                    }
                }
            }
            NextboxText { visible: root.hits.length === 0; x: 12; topPadding: 10; text: I18n.t("没有找到相关设置"); color: Theme.text3 }
          }
          Item {
            id: navArea
            readonly property bool on: root.query.trim() === ""
            visible: on
            opacity: on ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Motion.fast } }
            width: parent.width - 6
            height: visible ? navCol.height : 0
            // The mark of the open section: one piece that glides from the row
            // it was on to the row that was chosen, instead of going out on one
            // and coming on at the other.
            property Item current
            property bool settled: false
            function place() { if (current) mark.y = current.mapToItem(navArea, 0, 0).y }
            onCurrentChanged: place()
            Rectangle {
                id: mark
                width: parent.width; height: 32
                radius: Theme.radiusSm
                color: Theme.accentSoft
                visible: !!navArea.current
                Behavior on y { enabled: navArea.settled; NumberAnimation { duration: Motion.arrive; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeArrive } }
                Rectangle {
                    id: markBar
                    y: 10; width: 3; height: 18; radius: 2; color: Theme.accent
                    // it stretches a little while the mark is on its way
                    transform: Scale { origin.y: 9; yScale: markMove.running ? 1.35 : 1; Behavior on yScale { NumberAnimation { duration: Motion.fast } } }
                }
                onYChanged: markMove.restart()
                Timer { id: markMove; interval: 120 }
            }
            Column {
                id: navCol
                width: parent.width
                onHeightChanged: navArea.place()
                Component.onCompleted: Qt.callLater(function () { navArea.place(); navArea.settled = true })
                Repeater {
                    model: root.groups
                    Column {
                        id: grp
                        required property var modelData
                        width: parent.width
                        topPadding: 4
                        NextboxText { visible: grp.modelData.label !== ""; x: 12; text: grp.modelData.label; color: Theme.text3; font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold; topPadding: 8; bottomPadding: 6 }
                        Repeater {
                            model: grp.modelData.items
                            NextboxPressable {
                                id: nav
                                required property var modelData
                                readonly property bool active: root.section === modelData.id
                                onActiveChanged: if (active) navArea.current = nav
                                Component.onCompleted: if (active) navArea.current = nav
                                width: grp.width; height: 32
                                pressScale: 0.98
                                Accessible.role: Accessible.PageTab
                                Accessible.name: modelData.label
                                onClicked: root.section = nav.modelData.id
                                Rectangle {
                                    anchors.fill: parent; radius: Theme.radiusSm
                                    color: Theme.fade(Theme.text, nav.hovered && !nav.active ? (Theme.dark ? 0.07 : 0.045) : 0)
                                    Behavior on color { ColorAnimation { duration: Motion.fast } }
                                }
                                NextboxIcon {
                                    id: ni; x: 12; anchors.verticalCenter: parent.verticalCenter; name: nav.modelData.icon; size: 16
                                    color: nav.active ? Theme.accent : Theme.text2
                                    Behavior on color { ColorAnimation { duration: Motion.base } }
                                }
                                NextboxText {
                                    anchors { left: ni.right; leftMargin: 10; verticalCenter: parent.verticalCenter }
                                    text: nav.modelData.label
                                    color: nav.active ? Theme.accent : Theme.text2
                                    font.weight: nav.active ? Theme.semiBold : Font.Medium
                                    Behavior on color { ColorAnimation { duration: Motion.base } }
                                }
                            }
                        }
                    }
                }
            }
          }
        }
    }

    // The section on the right. A change of section: what is there goes out
    // quickly, the new one is built while nothing shows (in the background, so
    // that the mark on the left keeps moving), and its cards come in one after
    // another.
    // (set once the page is made, then only by the animation: bound to `section`
    // it changed together with it, and the section left without one arriving)
    property string shownSection: ""
    onSectionChanged: if (shownSection !== "" && section !== shownSection) leave.restart()
    SequentialAnimation {
        id: leave
        ParallelAnimation {
            NumberAnimation { target: holder; property: "opacity"; to: 0; duration: Motion.leave; easing.type: Easing.InQuad }
            NumberAnimation { target: holderShift; property: "y"; to: -5; duration: Motion.leave; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeAccel }
        }
        ScriptAction {
            script: {
                scroll.contentY = 0
                if (root.shownSection === root.section) { holderShift.y = 0; come.restart() }  // back to the one that was leaving
                else root.shownSection = root.section
            }
        }
    }
    function arrive() {
        var n = 0
        function walk(item, depth) {
            var kids = item ? item.children : []
            for (var i = 0; i < kids.length; i++) {
                var k = kids[i]
                if (k.entrance === undefined) { if (depth < 1 && k.probe !== undefined || depth < 1 && k.spacing !== undefined) walk(k, depth + 1); continue }
                if (!k.visible) continue
                k.index = n++
                k.entrance = false
                k.entrance = true
            }
        }
        walk(loader.item, 0)
        holderShift.y = 0
        come.restart()
        if (wanted) showWanted.restart()
    }
    NumberAnimation { id: come; target: holder; property: "opacity"; to: 1; duration: Motion.fast }

    NextboxScroll {
        id: scroll
        anchors { left: side.right; right: parent.right; top: parent.top; bottom: parent.bottom; leftMargin: 24; rightMargin: 8; topMargin: 20; bottomMargin: 8 }
        Item {
            id: holder
            width: Math.min(parent.width - 16, 880)
            x: Math.max(0, (parent.width - 16 - width) / 2)
            height: loader.height
            transform: Translate { id: holderShift }
            Loader {
                id: loader
                width: parent.width
                asynchronous: true
                source: (root.shownSection && root.files[root.shownSection]) || ""
                onLoaded: root.arrive()
            }
            // the setting a search led to, lit for a moment
            Rectangle {
                id: flash
                z: 5
                radius: Theme.radiusSm
                color: Theme.fade(Theme.accent, 0.14)
                border.width: 1
                border.color: Theme.fade(Theme.accent, 0.5)
                opacity: 0
                SequentialAnimation {
                    id: flashing
                    // (lit, a blink, and away: the fades by the tokens, so that they follow the
                    // system's setting; the two rests are what makes it seen, and stay)
                    NumberAnimation { target: flash; property: "opacity"; to: 1; duration: Motion.fast }
                    PauseAnimation { duration: 380 }
                    NumberAnimation { target: flash; property: "opacity"; to: 0.35; duration: Motion.base }
                    NumberAnimation { target: flash; property: "opacity"; to: 1; duration: Motion.base }
                    PauseAnimation { duration: 300 }
                    NumberAnimation { target: flash; property: "opacity"; to: 0; duration: Motion.slow }
                }
            }
        }
    }
}
