import QtQuick
import NextBox

NextboxPressable {
    id: root
    property bool checked: false
    signal toggled(bool checked)

    implicitWidth: 38
    implicitHeight: 22
    pressScale: 1
    Accessible.role: Accessible.CheckBox
    Accessible.checkable: true
    Accessible.checked: checked
    // the owner sets `checked` (usually bound to a setting): a click only asks for the change
    onClicked: toggled(!checked)

    Rectangle {
        anchors.fill: parent
        radius: height / 2
        color: root.checked ? Theme.accent : Theme.inputBorder
        Behavior on color { ColorAnimation { duration: Motion.base } }
    }
    Rectangle {
        id: knob
        y: 3
        x: root.checked ? 19 : 3
        width: 16
        height: 16
        radius: 8
        color: Theme.white
        // the knob's own shadow
        Rectangle { z: -1; anchors.fill: parent; anchors.topMargin: 1; anchors.bottomMargin: -1; radius: 8; color: Qt.rgba(0, 0, 0, 0.16) }
        Behavior on x { NumberAnimation { duration: Motion.spring; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeSpring } }
    }
}
