import QtQuick
import NextBox

// A value between from and to, set by dragging. `moved` follows the drag,
// `released` says when the hand lets go (which is when a setting is saved).
Item {
    id: root
    property real from: 0
    property real to: 100
    property real value: 0
    property real step: 1
    signal moved(real value)
    signal released(real value)

    implicitWidth: 220
    implicitHeight: 24
    readonly property real ratio: to > from ? (value - from) / (to - from) : 0
    activeFocusOnTab: true
    Accessible.role: Accessible.Slider
    Keys.onLeftPressed: { set(value - step); released(value) }
    Keys.onRightPressed: { set(value + step); released(value) }
    function set(v) {
        v = Math.max(from, Math.min(to, Math.round(v / step) * step))
        if (v !== value) { value = v; moved(v) }
    }

    Rectangle { id: track; anchors.verticalCenter: parent.verticalCenter; width: parent.width; height: 4; radius: 2; color: Theme.inputBorder }
    Rectangle { anchors.verticalCenter: parent.verticalCenter; width: knob.x + knob.width / 2; height: 4; radius: 2; color: Theme.accent }
    Rectangle {
        id: knob
        x: root.ratio * (root.width - width)
        anchors.verticalCenter: parent.verticalCenter
        width: 18; height: 18; radius: 9
        color: Theme.white
        border.width: 1; border.color: Theme.stroke
        scale: drag.active ? 1.15 : 1
        Behavior on scale { NumberAnimation { duration: Motion.fast } }
        Rectangle { anchors.centerIn: parent; width: 8; height: 8; radius: 4; color: Theme.accent }
    }
    DragHandler {
        id: drag
        target: null
        xAxis.enabled: true
        yAxis.enabled: false
        onCentroidChanged: if (active) root.set(root.from + (centroid.position.x - knob.width / 2) / (root.width - knob.width) * (root.to - root.from))
        onActiveChanged: if (!active) root.released(root.value)
    }
    TapHandler { onTapped: ev => { root.set(root.from + (ev.position.x - knob.width / 2) / (root.width - knob.width) * (root.to - root.from)); root.released(root.value) } }
}
