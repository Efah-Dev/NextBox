import QtQuick
import NextBox

// The one button. kind: "normal" (neutral fill with a darker bottom edge),
// "primary" (the accent), "ghost" (no fill until hovered), "danger".
// small: the 26px height used beside small fields.
NextboxPressable {
    id: root
    property string text
    property string icon
    property string iconAfter
    property string kind: "normal"
    property bool small: false
    property color textColor: kind === "primary" ? Theme.white : kind === "danger" && hovered ? Theme.bad : Theme.text
    property real iconSize: small ? 13 : 16

    implicitHeight: small ? Theme.controlSm : Theme.control
    implicitWidth: row.implicitWidth + (text ? (small ? 20 : 24) : 0) + (text ? 0 : implicitHeight - row.implicitWidth)
    Accessible.name: text

    Rectangle {
        id: face
        anchors.fill: parent
        radius: Theme.radiusSm
        visible: root.kind !== "primary"
        color: root.kind === "ghost"
               ? (root.pressed ? Theme.fillPress : root.hovered ? Theme.hover : "transparent")
               : root.kind === "danger" && root.hovered ? Theme.mix(Theme.bad, Theme.card, 0.10)
               : root.pressed ? Theme.fillPress : root.hovered ? Theme.fillHover : Theme.fill
        border.width: root.kind === "ghost" ? 0 : 1
        border.color: Theme.stroke
        Behavior on color { ColorAnimation { duration: Motion.fast } }

        // the darker bottom edge
        Item {
            visible: root.kind !== "ghost" && !root.pressed
            anchors { left: parent.left; right: parent.right; bottom: parent.bottom }
            height: face.radius / 2
            clip: true
            Rectangle {
                width: face.width
                height: face.height
                y: parent.height - height
                radius: face.radius
                color: "transparent"
                border.width: 1
                border.color: Theme.strokeBottom
            }
        }
    }
    Rectangle {
        anchors.fill: parent
        radius: Theme.radiusSm
        visible: root.kind === "primary"
        gradient: Gradient {
            orientation: Gradient.Horizontal
            GradientStop { position: 0; color: Theme.btnAccent }
            GradientStop { position: 1; color: Theme.btnAccent2 }
        }
        border.width: 1
        border.color: Theme.mix(Theme.btnAccent, Theme.black, 0.82)
        opacity: root.pressed ? 0.92 : 1
        Rectangle {
            anchors.fill: parent
            radius: parent.radius
            color: Theme.white
            opacity: root.hovered && !root.pressed ? 0.07 : 0
        }
    }

    Row {
        id: row
        anchors.centerIn: parent
        spacing: 6
        NextboxIcon { visible: root.icon; name: root.icon; size: root.iconSize; color: root.textColor; anchors.verticalCenter: parent.verticalCenter }
        NextboxText {
            visible: root.text
            text: root.text
            color: root.textColor
            font.pixelSize: root.small ? Theme.fsSmall : Theme.fsBody
            anchors.verticalCenter: parent.verticalCenter
            Behavior on color { ColorAnimation { duration: Motion.fast } }
        }
        NextboxIcon { visible: root.iconAfter; name: root.iconAfter; size: 12; color: root.textColor; anchors.verticalCenter: parent.verticalCenter }
    }
}
