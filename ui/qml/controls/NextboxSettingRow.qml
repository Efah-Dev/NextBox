import QtQuick
import NextBox

// One setting: what it is and a line about it on the left, its control on
// the right. Every settings page is made of these, so the controls line up.
NextboxReveal {
    id: root
    property string label
    property string hint
    property bool last: false
    // depends on the setting above it: set in, under it
    property bool sub: false
    default property alias control: slot.data

    // A row that only applies in some state (a second colour for a two-colour
    // theme, the options of a background picture) opens and closes instead of
    // being there or not from one frame to the next: `shown`, not `visible`
    // (it is a NextboxReveal).
    width: parent ? parent.width : 0
    contentHeight: Math.max(left.height, slot.height) + 20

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
