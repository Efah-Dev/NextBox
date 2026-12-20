import QtQuick
import QtQuick.Effects
import NextBox

// A pane of glass: what lies behind it in the window shows through under a
// light tint. A fine bright rim and a soft shadow around it are what make it
// a pane. Menus, dialogs and messages are made of it.
//
// Clear by default: what is behind stays sharp, and a pane costs what a
// rectangle does. frosted blurs the part of the window behind the pane, for
// panes whose text lies over other text (a menu over a list: sharp, the two
// ran into each other and neither could be read). It costs a copy of the
// scene and a blur, only while the pane is shown.
Item {
    id: root
    property real radius: 14
    // how solid the tint is: higher reads better over text, lower shows more
    // (with the glass switched off in 设置 → 外观 the pane is opaque)
    property real tint: Theme.glassPane
    property color rim: Theme.dark ? Qt.rgba(1, 1, 1, 0.16) : Qt.rgba(1, 1, 1, 0.85)
    // the shadow: how far it reaches and how far below the pane it lies
    property real shadowBlur: 28
    property real shadowY: 10

    property bool frosted: false
    // nothing to blur behind an opaque pane (glass switched off)
    readonly property bool frostOn: frosted && Theme.glassOn && Theme.backdrop !== null && visible && width > 0 && height > 0
    // the blurred copy reaches past the pane, so that its edge is blurred
    // from what lies beyond it and not from nothing
    readonly property real frostPad: 24
    property rect behind: Qt.rect(0, 0, 1, 1)
    function place() {
        if (!frostOn) return
        var p = root.mapToItem(Theme.backdrop, 0, 0)
        behind = Qt.rect(p.x - frostPad, p.y - frostPad, width + 2 * frostPad, height + 2 * frostPad)
    }
    onFrostOnChanged: { place(); if (frostOn) settle.restart() }
    onWidthChanged: place()
    onHeightChanged: place()
    // a pane opens with a short motion: the copy follows it until it rests
    Timer { id: settle; interval: 500 }
    FrameAnimation { running: settle.running && root.frostOn; onTriggered: root.place() }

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
    Loader {
        active: root.frostOn
        x: -root.frostPad; y: -root.frostPad
        width: root.width + 2 * root.frostPad; height: root.height + 2 * root.frostPad
        sourceComponent: Item {
            ShaderEffectSource { id: copy; anchors.fill: parent; sourceItem: Theme.backdrop; sourceRect: root.behind; visible: false }
            Item {
                id: shape
                anchors.fill: parent
                visible: false
                layer.enabled: true
                Rectangle { x: root.frostPad; y: root.frostPad; width: root.width; height: root.height; radius: root.radius }
            }
            MultiEffect {
                anchors.fill: parent
                source: copy
                blurEnabled: true; blur: 1; blurMax: 48
                autoPaddingEnabled: false
                maskEnabled: true; maskSource: shape
            }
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
