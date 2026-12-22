import QtQuick
import NextBox

// What every clickable control shares: hover, press, keyboard focus, and the
// press that sinks in at once and springs back when let go.
Item {
    id: root
    property bool enabledLook: enabled
    property real pressScale: 0.955
    readonly property bool hovered: hover.hovered && enabled
    readonly property bool pressed: tap.pressed && enabled
    signal clicked()

    opacity: enabled ? 1 : 0.5
    // (a control that turns usable, or stops being so, does not blink)
    Behavior on opacity { NumberAnimation { duration: Motion.fast } }
    activeFocusOnTab: true
    Keys.onSpacePressed: clicked()
    Keys.onReturnPressed: clicked()
    Accessible.role: Accessible.Button
    Accessible.onPressAction: clicked()

    scale: pressed ? pressScale : 1
    Behavior on scale {
        NumberAnimation {
            duration: root.pressed ? Motion.press : Motion.spring
            easing.type: root.pressed ? Easing.OutQuad : Easing.BezierSpline
            easing.bezierCurve: Motion.easeBounce
        }
    }

    HoverHandler { id: hover; cursorShape: Qt.ArrowCursor }
    TapHandler {
        id: tap
        enabled: root.enabled
        gesturePolicy: TapHandler.ReleaseWithinBounds
        onTapped: root.clicked()
    }

    // keyboard focus only (Tab), never after a click
    Rectangle {
        anchors.fill: parent
        anchors.margins: -3
        radius: Theme.radiusSm + 3
        color: "transparent"
        border.width: 2
        border.color: Theme.accent
        readonly property bool on: root.activeFocus && root.focusReason !== Qt.MouseFocusReason
        opacity: on ? 1 : 0
        visible: opacity > 0
        Behavior on opacity { NumberAnimation { duration: Motion.fast } }
    }
}
