import QtQuick
import QtQuick.Controls.Basic
import NextBox
import "../Search.js" as Search
import "../Places.js" as Places

// A node chosen from all of them, with a search: for the front and landing
// proxy of a group. 无 comes first. ask(title, chosen, skip, then): then gets
// the node's ID, 0 for none; skip are the IDs left out of the list.
NextboxDialog {
    id: root
    property var then: null
    property var nodes: []
    property var skip: []
    property double chosen: 0
    property string search: ""
    width: 480
    confirmText: I18n.t("选择")
    readonly property var found: Search.filter(nodes.filter(n => !n.info && n.type !== "chain" && skip.indexOf(n.id) < 0), search)
    function ask(heading, now, without, run) {
        title = heading; chosen = now || 0; skip = without || []; then = run
        search = ""; field.text = ""
        if (AppInfo.mock) nodes = Session.profiles
        else Api.getProfiles(0).then(function (list) { (list || []).forEach(n => Session.dress(n)); root.nodes = list || [] }, Session.fail)
        open()
        field.input.forceActiveFocus()
    }
    onConfirmed: { var run = then; close(); if (run) run(chosen) }

    NextboxTextField { id: field; width: parent.width; placeholder: I18n.t("搜索节点"); onEdited: t => root.search = t }
    Rectangle {
        width: parent.width; height: 300
        radius: Theme.radiusSm
        color: Theme.inputBg
        border.width: 1; border.color: Theme.inputBorder
        ListView {
            id: list
            anchors { fill: parent; margins: 4 }
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            ScrollBar.vertical: NextboxScrollBar {}
            // (无 is a row of its own at the top, while nothing is searched for)
            model: (root.search.trim() === "" ? [{ id: 0, name: I18n.t("无"), none: true }] : []).concat(root.found)
            delegate: Item {
                id: row
                required property var modelData
                readonly property bool on: root.chosen === modelData.id
                width: list.width; height: 34
                HoverHandler { id: rowHover; cursorShape: Qt.PointingHandCursor }
                TapHandler { onTapped: root.chosen = row.modelData.id; onDoubleTapped: { root.chosen = row.modelData.id; root.confirmed() } }
                NextboxTint { radius: 6; color: Theme.hover; shown: rowHover.hovered && !row.on }
                NextboxTint { radius: 6; color: Theme.accentSoft; shown: row.on }
                NextboxFlag { id: flag; visible: !row.modelData.none; x: 8; anchors.verticalCenter: parent.verticalCenter; code: row.modelData.none ? "" : row.modelData.flag || row.modelData.country || Places.guess(row.modelData.name); width: 22; height: 15 }
                NextboxText {
                    anchors { left: parent.left; leftMargin: row.modelData.none ? 10 : 38; right: from.left; rightMargin: 8; verticalCenter: parent.verticalCenter }
                    text: row.modelData.none ? row.modelData.name : Session.bareName(row.modelData.name)
                    color: row.on ? Theme.accent : Theme.text
                    Behavior on color { ColorAnimation { duration: Motion.fast } }
                    font.weight: row.on ? Font.Bold : Font.Medium
                }
                NextboxText {
                    id: from
                    anchors { right: parent.right; rightMargin: 10; verticalCenter: parent.verticalCenter }
                    readonly property var group: row.modelData.none ? null : Session.groupList.find(g => g.id === row.modelData.groupId)
                    text: group ? Session.groupName(group) : ""
                    color: Theme.text3; font.pixelSize: Theme.fsFaint
                }
            }
            NextboxText { visible: list.count === 0; anchors.centerIn: parent; text: I18n.t("没有找到节点"); color: Theme.text3 }
        }
    }
}
