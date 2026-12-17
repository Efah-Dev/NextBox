import QtQuick
import NextBox

// A pane of clear glass: what lies behind it in the window shows through,
// sharp, under a light tint — not frosted. A fine bright rim and a soft
// shadow around it are what make it a pane. Menus, dialogs and messages are
// made of it. (It was frosted once: a blurred copy of the scene behind it.
// Clear glass needs no copy and no blur, so a pane costs what a rectangle does.)
Item {
    id: root
    property real radius: 14
    // how solid the tint is: higher reads better over text, lower shows more
    // (with the glass switched off in 设置 → 外观 the pane is opaque)
    property real tint: !Theme.glassOn ? 1 : Theme.dark ? 0.72 : 0.76
    property color rim: Theme.dark ? Qt.rgba(1, 1, 1, 0.16) : Qt.rgba(1, 1, 1, 0.85)
    // the shadow: how far it reaches and how far below the pane it lies
    property real shadowBlur: 28
    property real shadowY: 10

    // The shadow is drawn around the pane and not under it (it would show
    // through the glass and grey it): rings that fade outwards, lower at the
    // bottom than at the top.
    Repeater {
        model: Theme.xNoShadow ? 0 : Math.max(4, Math.min(9, Math.round(root.shadowBlur / 4)))
        Rectangle {
            required property int index
            readonly property real drop: Math.min(index + 1, root.shadowY * (index + 1) / 9)
            anchors { fill: parent; margins: -1 - index; topMargin: -1 - index + drop * 0.6; bottomMargin: -1 - index - drop }
            radius: root.radius + 1 + index
            color: "transparent"
            border.width: 1
            border.color: Theme.fade(Theme.glassShade, (Theme.dark ? 0.30 : 0.11) / (1 + index * 0.75))
        }
    }
    // the tint, lighter towards the top as if lit from above
    Rectangle {
        anchors.fill: parent
        radius: root.radius
        gradient: Gradient {
            GradientStop { position: 0; color: Theme.fade(Theme.dark ? Theme.mix(Theme.white, Theme.cardSolid, 0.10) : Theme.white, Math.min(1, root.tint + 0.06)) }
            GradientStop { position: 1; color: Theme.fade(Theme.cardSolid, root.tint) }
        }
    }
    // the rim: a fine dark line outside, a bright one inside it
    Rectangle {
        anchors.fill: parent
        radius: root.radius
        color: "transparent"
        border.width: 1
        border.color: Theme.dark ? Qt.rgba(1, 1, 1, 0.07) : Qt.rgba(20 / 255, 40 / 255, 80 / 255, 0.10)
    }
    Rectangle {
        anchors { fill: parent; margins: 1 }
        radius: root.radius - 1
        color: "transparent"
        border.width: 1
        border.color: root.rim
        opacity: 0.9
    }
}
