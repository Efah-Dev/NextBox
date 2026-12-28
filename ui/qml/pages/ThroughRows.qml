import QtQuick
import NextBox

// 前置代理 and 落地代理 of a group (3.1): the node every node of the group is
// dialed through, and the node its traffic leaves through. Both are chosen
// from all nodes; the dialog that shows this holds a NodePickDialog (picker).
Column {
    id: root
    property double front: 0
    property double landing: 0
    property var picker: null
    // the names of the two nodes, looked up when the group is shown
    property var names: ({})
    function show(g) {
        front = g && g.front ? g.front : 0
        landing = g && g.landing ? g.landing : 0
        names = ({})
        if (AppInfo.mock || (!front && !landing)) return
        Api.getProfiles(0).then(function (list) {
            var m = {}
            ;(list || []).forEach(n => { if (n.id === root.front || n.id === root.landing) m[n.id] = Session.bareName(n.name) })
            root.names = m
        }, function () {})
    }
    function nameOf(id) { return !id ? I18n.t("无") : names[id] || I18n.t("节点已不存在") }
    function pick(which) {
        if (!picker) return
        var other = which === "front" ? landing : front
        picker.ask(which === "front" ? I18n.t("前置代理") : I18n.t("落地代理"), which === "front" ? front : landing, other ? [other] : [], function (id) {
            var n = picker.nodes.find(x => x.id === id)
            var m = Object.assign({}, names); if (n) m[id] = Session.bareName(n.name); names = m
            if (which === "front") front = id; else landing = id
        })
    }
    spacing: 6

    component Pick: NextboxPressable {
        id: box
        property string label
        property double node: 0
        width: (root.width - 10) / 2
        height: 50
        pressScale: 1
        Accessible.role: Accessible.Button
        Accessible.name: label + " " + root.nameOf(node)
        NextboxText { text: box.label; color: Theme.text2; font.pixelSize: Theme.fsSmall }
        Rectangle {
            y: 20; width: parent.width; height: Theme.control
            radius: Theme.radiusSm
            color: Theme.inputBg
            border.width: 1
            border.color: box.hovered ? Theme.mix(Theme.accent, Theme.inputBorder, 0.35) : Theme.inputBorder
            Behavior on border.color { ColorAnimation { duration: Motion.fast } }
            NextboxText {
                anchors { left: parent.left; leftMargin: 10; right: arrow.left; rightMargin: 6; verticalCenter: parent.verticalCenter }
                text: root.nameOf(box.node)
                color: box.node ? Theme.text : Theme.text3
            }
            NextboxIcon { id: arrow; anchors { right: parent.right; rightMargin: 8; verticalCenter: parent.verticalCenter } name: "chevron"; size: 12; color: Theme.text3 }
        }
    }
    Row {
        width: parent.width; spacing: 10
        Pick { label: I18n.t("前置代理"); node: root.front; onClicked: root.pick("front") }
        Pick { label: I18n.t("落地代理"); node: root.landing; onClicked: root.pick("landing") }
    }
    NextboxText {
        visible: root.front !== 0 || root.landing !== 0
        width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsFaint
        text: root.front && root.landing ? I18n.t("先连前置，再连本组节点，最后经落地节点出去。")
            : root.front ? I18n.t("先连前置，再连本组节点。前置要支持 UDP，本组里走 UDP 的节点才连得上。") : I18n.t("先连本组节点，再经落地节点出去。")
    }
}
