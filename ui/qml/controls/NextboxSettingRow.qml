import QtQuick
import NextBox

// One setting: what it is and a line about it on the left, its control on
// the right. Every settings page is made of these, so the controls line up.
Item {
    id: root
    property string label
    property string hint
    property bool last: false
    // depends on the setting above it: set in, under it
    property bool sub: false
    default property alias control: slot.data

    // A row that only applies in some state (a second colour for a two-colour
    // theme, the options of a background picture) opens and closes instead of
    // being there or not from one frame to the next: `shown`, not `visible`.
    property bool shown: true
    property real reveal: shown ? 1 : 0
    property bool settled: false
    Component.onCompleted: settled = true
    Behavior on reveal { enabled: root.settled; NumberAnimation { duration: Motion.morph; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeDecel } }
    visible: reveal > 0
    opacity: reveal
    clip: reveal < 1

    width: parent ? parent.width : 0
    implicitHeight: (Math.max(left.height, slot.height) + 20) * reveal

    Column {
        id: left
        // what the control leaves, so that a long hint has room
        x: root.sub ? 22 : 0
        width: Math.max(160, parent.width - slot.width - 24 - x)
        y: (Math.max(left.height, slot.height) + 20 - height) / 2
        spacing: 2
        NextboxText { width: parent.width; text: root.label; wrapMode: Text.Wrap }
        NextboxText { visible: root.hint; width: parent.width; text: root.hint; color: Theme.text3; font.pixelSize: Theme.fsFaint; wrapMode: Text.Wrap; lineHeight: 1.25 }
    }
    Row {
        id: slot
        // against the right edge of the card: the eye finds every control in one column
        anchors.right: parent.right
        y: (Math.max(left.height, slot.height) + 20 - height) / 2
        spacing: 8
        layoutDirection: Qt.LeftToRight
    }
    // the dashed rule between rows
    Row {
        visible: !root.last
        anchors.bottom: parent.bottom
        width: parent.width
        clip: true
        spacing: 4
        Repeater { model: Math.max(0, Math.ceil(root.width / 8)); Rectangle { width: 4; height: 1; color: Theme.line } }
    }
}
