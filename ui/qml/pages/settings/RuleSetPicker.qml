import QtQuick
import QtQuick.Controls.Basic
import NextBox

// 选择规则集: the site categories and the regions of addresses there are
// (RuleSets.js), to tick. With nothing searched for: the three that come with
// the program, the common ones, then all of them; a search shows what it
// finds, by name, by the line about a category and by a region's country.
//
//     picker.ask("geosite", ["netflix"], function (chosen) { … })   // chosen: [{ kind, name }]
//
// The first argument is the kind to choose from, or "" for both (the filter
// 全部 / 网站 / IP is then shown).
NextboxDialog {
    id: root
    property string only: ""
    property string filter: ""          // "" | "geosite" | "geoip"
    property string query: ""
    property var picked: ({})           // key → true
    property var order: []              // the keys as they were ticked
    property var done: null
    function ask(kind, chosen, then) {
        only = kind || ""
        filter = only
        var p = {}, o = []
        ;(chosen || []).forEach(function (c) { var k = c.kind + ":" + c.name; if (!p[k]) { p[k] = true; o.push(k) } })
        picked = p; order = o; done = then
        query = ""; search.text = ""
        open()
        search.input.forceActiveFocus()
    }
    function flip(key) {
        var p = Object.assign({}, picked), o = order.slice()
        if (p[key]) { delete p[key]; o.splice(o.indexOf(key), 1) } else { p[key] = true; o.push(key) }
        picked = p; order = o
    }

    // ---- the list. Every rule set once, with what it is looked for in (made when
    // the dialog first opens, in the language shown); the rows are what the search
    // and the filter leave of it, with headings in between. Only the rows on
    // screen exist: a row finds its entry by its place, and whether it is ticked
    // in `picked`.
    property var entries: []
    function build() {
        if (entries.length) return
        var lang = I18n.language
        entries = RuleSets.entries().map(function (e) {
            var code = e.kind === "geoip" ? e.name.toUpperCase() : ""
            var line = code ? (Places.name(code, lang) !== code ? Places.name(code, lang) : "") : (e.hint ? I18n.t(e.hint) : "")
            var words = code ? [Places.name(code, "zh-CN"), Places.name(code, "en"), line].join(" ") : e.hint + " " + line
            return { key: e.key, kind: e.kind, name: e.name, line: line, flag: code, bundled: e.bundled, common: e.common, hay: (e.name + " " + words).toLowerCase() }
        })
    }
    onAboutToShow: build()
    readonly property var rows: {
        var kind = filter, list = entries
        if (kind) list = list.filter(e => e.kind === kind)
        var words = query.trim().toLowerCase().split(/\s+/).filter(w => w !== "")
        if (words.length) {
            // what is found, the nearest first: the name itself, a name that begins so, a name with it, then the rest
            var first = words[0]
            var near = e => e.name === first ? 0 : e.name.indexOf(first) === 0 ? 1 : e.name.indexOf(first) > 0 ? 2 : 3
            return list.filter(e => words.every(w => e.hay.indexOf(w) >= 0)).map((e, i) => ({ entry: e, near: near(e), at: i })).sort((a, b) => a.near - b.near || a.at - b.at)
        }
        var out = [], own = list.filter(e => e.bundled), usual = list.filter(e => e.common > 0 && !e.bundled).sort((a, b) => a.common - b.common)
        if (own.length) out.push({ head: I18n.t("随程序自带，不用下载"), count: I18n.tf("{0} 个", own.length) })
        own.forEach(e => out.push({ entry: e }))
        if (usual.length) out.push({ head: I18n.t("常用"), count: "" })
        usual.forEach(e => out.push({ entry: e }))
        out.push({ head: I18n.t("全部"), count: I18n.tf("{0} 个", list.length.toLocaleString(Qt.locale("en_US"), "f", 0)) + " · " + I18n.t("往下滚动或直接搜索") })
        list.forEach(e => out.push({ entry: e }))
        return out
    }
    readonly property int found: query.trim() !== "" ? rows.length : 0
    function probe(what) { query = what; search.text = what }

    width: 580
    title: I18n.t("选择规则集")
    onConfirmed: {
        var out = order.map(function (k) { var i = k.indexOf(":"); return { kind: k.slice(0, i), name: k.slice(i + 1) } })
        var f = done
        close()
        if (f) f(out)
    }
    footLeft: NextboxText {
        anchors.verticalCenter: parent ? parent.verticalCenter : undefined
        text: I18n.tf("已选 {0} 个", root.order.length) + " · " + I18n.t("没内置的在第一次用到时下载")
        color: Theme.text3; font.pixelSize: Theme.fsSmall
    }

    Row {
        width: parent.width
        spacing: 8
        NextboxTextField {
            id: search
            width: parent.width - (pickKind.visible ? pickKind.width + 8 : 0)
            placeholder: I18n.tf("搜索 {0} 个规则集，例如 netflix、游戏、荷兰", RuleSets.total().toLocaleString(Qt.locale("en_US"), "f", 0))
            onEdited: t => root.query = t
        }
        NextboxSegmented {
            id: pickKind
            visible: root.only === ""
            width: 200
            value: root.filter === "" ? "all" : root.filter
            options: [{ value: "all", label: I18n.t("全部") }, { value: "geosite", label: I18n.t("网站") }, { value: "geoip", label: "IP" }]
            onChosen: v => root.filter = v === "all" ? "" : v
        }
    }
    // what is ticked, to be taken off again without looking for it
    Flow {
        visible: root.order.length > 0
        width: parent.width
        spacing: 6
        Repeater {
            model: root.order
            Rectangle {
                id: chosenChip
                required property string modelData
                readonly property string name: modelData.slice(modelData.indexOf(":") + 1)
                readonly property bool ip: modelData.indexOf("geoip:") === 0
                width: chipName.implicitWidth + 34; height: 24; radius: 12
                color: Theme.accentSoft
                NextboxText { id: chipName; x: 10; anchors.verticalCenter: parent.verticalCenter; text: chosenChip.ip && root.only === "" ? "IP " + chosenChip.name : chosenChip.name; color: Theme.accent; font.family: Theme.mono; font.pixelSize: Theme.fsSmall; font.weight: Font.Bold }
                NextboxPressable {
                    anchors { right: parent.right; rightMargin: 4; verticalCenter: parent.verticalCenter }
                    width: 18; height: 18
                    Accessible.name: I18n.tf("去掉 {0}", chosenChip.name)
                    onClicked: root.flip(chosenChip.modelData)
                    NextboxIcon { anchors.centerIn: parent; name: "close"; size: 10; stroke: 2.4; color: parent.hovered ? Theme.text : Theme.accent }
                }
            }
        }
    }
    Rectangle {
        width: parent.width; height: 306
        radius: Theme.radiusSm
        color: Theme.inputBg
        border.width: 1; border.color: Theme.inputBorder
        ListView {
            id: list
            acceptedButtons: Qt.NoButton     // the wheel, the touchpad and the bar scroll; a press and drag with the mouse does not
            ScrollBar.vertical: NextboxScrollBar {}
            anchors { fill: parent; margins: 4 }
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            reuseItems: true
            model: root.rows
            delegate: Item {
                id: row
                required property var modelData
                readonly property bool head: modelData.head !== undefined
                readonly property var entry: modelData.entry || null
                readonly property bool on: !!entry && root.picked[entry.key] === true
                // (off while the view hands the row to another entry: nothing of the old one fades into the new)
                property bool live: true
                ListView.onPooled: live = false
                ListView.onReused: Qt.callLater(function () { row.live = true })
                width: list.width
                height: head ? 30 : 34
                // ---- a heading
                NextboxText { id: headText; visible: row.head; x: 8; y: 10; text: row.head ? row.modelData.head : ""; color: Theme.text2; font.pixelSize: Theme.fsSmall; font.weight: Font.Bold }
                NextboxText { visible: row.head; anchors { left: headText.right; leftMargin: 8; baseline: headText.baseline } text: row.head ? row.modelData.count : ""; color: Theme.text3; font.pixelSize: Theme.fsFaint }
                // ---- a rule set
                Item {
                    visible: !row.head
                    anchors.fill: parent
                    Accessible.role: Accessible.CheckBox
                    Accessible.name: row.entry ? row.entry.name + (row.entry.line ? " " + row.entry.line : "") : ""
                    Accessible.checked: row.on
                    HoverHandler { id: rowHover; cursorShape: Qt.PointingHandCursor }
                    TapHandler { onTapped: if (row.entry) root.flip(row.entry.key) }
                    NextboxTint { live: row.live; radius: 6; color: Theme.hover; shown: rowHover.hovered && !row.on }
                    NextboxTint { live: row.live; radius: 6; color: Theme.accentSoft; shown: row.on }
                    NextboxTick { id: tick; live: row.live; x: 8; anchors.verticalCenter: parent.verticalCenter; checked: row.on }
                    NextboxText {
                        id: setName
                        anchors { left: tick.right; leftMargin: 10; verticalCenter: parent.verticalCenter }
                        width: Math.min(Math.ceil(implicitWidth), parent.width - 190)
                        text: row.entry ? row.entry.name : ""
                        color: row.on ? Theme.accent : Theme.text
                        font.family: Theme.mono; font.weight: Theme.semiBold
                    }
                    NextboxFlag { id: setFlag; visible: !!row.entry && row.entry.flag !== ""; anchors { left: setName.right; leftMargin: 10; verticalCenter: parent.verticalCenter } code: row.entry ? row.entry.flag : ""; size: 14 }
                    NextboxText {
                        anchors { left: setFlag.visible ? setFlag.right : setName.right; leftMargin: setFlag.visible ? 6 : 10; right: tags.left; rightMargin: 8; verticalCenter: parent.verticalCenter }
                        text: row.entry ? row.entry.line : ""
                        color: Theme.text2; font.pixelSize: Theme.fsSmall
                    }
                    Row {
                        id: tags
                        anchors { right: parent.right; rightMargin: 10; verticalCenter: parent.verticalCenter }
                        spacing: 6
                        NextboxBadge { visible: !!row.entry && row.entry.bundled; tone: "good"; text: I18n.t("内置") }
                        NextboxBadge { tone: row.entry && row.entry.kind === "geoip" ? "plain" : "accent"; text: row.entry && row.entry.kind === "geoip" ? "IP" : I18n.t("网站") }
                    }
                }
            }
            NextboxText { visible: list.count === 0; anchors.centerIn: parent; text: I18n.tf("没有名称或说明里带“{0}”的规则集", root.query.trim()); color: Theme.text3 }
        }
    }
}
