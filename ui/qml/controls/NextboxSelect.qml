import QtQuick
import NextBox

// A choice from a list: the box shows the chosen one, the list opens below.
// options: [{ value, label }]
NextboxPressable {
    id: root
    property var options: []
    property var value
    property bool small: false
    signal chosen(var value)

    readonly property var current: options.find(o => o.value === value)
    implicitWidth: 170
    implicitHeight: small ? Theme.controlSm : Theme.control
    pressScale: 1
    Accessible.role: Accessible.ComboBox
    Accessible.name: current ? current.label : ""
    onClicked: menu.openAt(root, 0, height + 4)

    Rectangle {
        anchors.fill: parent
        radius: Theme.radiusSm
        color: Theme.inputBg
        border.width: 1
        border.color: menu.opened ? Theme.accent : root.hovered ? Theme.mix(Theme.accent, Theme.inputBorder, 0.35) : Theme.inputBorder
        Behavior on border.color { ColorAnimation { duration: Motion.fast } }
    }
    NextboxText {
        anchors { left: parent.left; leftMargin: 10; right: arrow.left; rightMargin: 6; verticalCenter: parent.verticalCenter }
        text: root.current ? root.current.label : ""
        font.pixelSize: root.small ? Theme.fsSmall : Theme.fsBody
    }
    NextboxIcon {
        id: arrow
        anchors { right: parent.right; rightMargin: 8; verticalCenter: parent.verticalCenter }
        name: "chevron"; size: 12; color: menu.opened ? Theme.accent : Theme.text3
        rotation: menu.opened ? 270 : 90
        Behavior on rotation { NumberAnimation { duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut } }
        Behavior on color { ColorAnimation { duration: Motion.fast } }
    }
    NextboxMenu {
        id: menu
        minWidth: root.width
        items: root.options.map(o => ({ label: o.label, icon: o.value === root.value ? "check" : "", run: () => root.chosen(o.value) }))
    }
}
