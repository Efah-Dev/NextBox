import QtQuick
import NextBox

// The one button. kind: "normal" (neutral fill with a darker bottom edge),
// "primary" (the accent), "soft" (a tint of the accent: the first choice
// among small buttons, where the accent itself would shout), "ghost" (no
// fill until hovered), "danger".
// small: the 26px height used beside small fields.
NextboxPressable {
    id: root
    property string text
    property string icon
    property string iconAfter
    property string kind: "normal"
    property bool small: false
    property color textColor: kind === "primary" ? Theme.white : kind === "soft" ? (Theme.dark ? Theme.mix(Theme.accent, Theme.white, 0.75) : Theme.btnAccent) : kind === "danger" && hovered ? Theme.bad : Theme.text
    property real iconSize: small ? 13 : 16

    implicitHeight: small ? Theme.controlSm : Theme.control
    // what it needs: the label in full with its icons. Given less (two buttons
    // sharing a narrow row, a longer label in another language), the label
    // is cut with an ellipsis inside the button instead of running over its edge.
    readonly property real pad: small ? 20 : 24
    readonly property real beside: (icon ? iconSize + 6 : 0) + (iconAfter ? 18 : 0)
    implicitWidth: text ? Math.ceil(label.implicitWidth) + beside + pad : implicitHeight
    Accessible.name: text

    Rectangle {
        id: face
        anchors.fill: parent
        radius: Theme.radiusSm
        visible: root.kind !== "primary"
        // (a ghost's fill and the red of a danger button are tints of their own, below:
        // faded from one of these colours they would pass through a grey, see NextboxTint)
        color: root.kind === "ghost" ? Theme.fade(Theme.hover, 0)
               : root.kind === "soft" ? (root.pressed || root.hovered ? Theme.accentSoft2 : Theme.accentSoft)
               : root.pressed ? Theme.fillPress : root.hovered ? Theme.fillHover : Theme.fill
        border.width: root.kind === "ghost" || root.kind === "soft" ? 0 : 1
        border.color: Theme.stroke
        Behavior on color { ColorAnimation { duration: Motion.fast } }
        NextboxTint { radius: face.radius; color: Theme.hover; shown: root.kind === "ghost" && root.hovered && !root.pressed }
        NextboxTint { radius: face.radius; color: Theme.fillPress; shown: root.kind === "ghost" && root.pressed; duration: Motion.press }
        NextboxTint { anchors.margins: 1; radius: face.radius - 1; color: Theme.mix(Theme.bad, Theme.card, 0.10); shown: root.kind === "danger" && root.hovered }

        // the darker bottom edge
        Item {
            visible: root.kind !== "ghost" && root.kind !== "soft"
            opacity: root.pressed ? 0 : 1
            Behavior on opacity { NumberAnimation { duration: Motion.press } }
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
        Behavior on opacity { NumberAnimation { duration: Motion.press } }
        Rectangle {
            anchors.fill: parent
            radius: parent.radius
            color: Theme.white
            opacity: root.hovered && !root.pressed ? 0.07 : 0
            Behavior on opacity { NumberAnimation { duration: Motion.fast } }
        }
    }

    Row {
        id: row
        anchors.centerIn: parent
        spacing: 6
        // (the icons take the label's colour as it changes, not the one it will end at)
        NextboxIcon { visible: root.icon; name: root.icon; size: root.iconSize; color: label.color; anchors.verticalCenter: parent.verticalCenter }
        NextboxText {
            id: label
            visible: root.text
            width: Math.min(Math.ceil(implicitWidth), Math.max(0, root.width - root.beside - root.pad))
            text: root.text
            color: root.textColor
            font.pixelSize: root.small ? Theme.fsSmall : Theme.fsBody
            anchors.verticalCenter: parent.verticalCenter
            Behavior on color { ColorAnimation { duration: Motion.fast } }
        }
        NextboxIcon { visible: root.iconAfter; name: root.iconAfter; size: 12; color: label.color; anchors.verticalCenter: parent.verticalCenter }
    }
}
