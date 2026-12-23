import QtQuick
import QtQuick.Controls.Basic
import NextBox

// The thin bar at the right of whatever scrolls. It is there only while there
// is something to scroll to, and it is the way to scroll with the mouse
// besides the wheel: a press and drag on the content does not scroll.
//
// The strip the pointer can take it by (`room`) is wider than the bar drawn
// in it: 6 at rest, wider under the pointer or held (8; 10 where the room is
// 12 or more, as in the long lists of the pages). A list long enough to make
// the bar a sliver still gets one that can be held. Rows reach under the
// strip, so it is no wider than what they leave free at their right.
ScrollBar {
    id: bar
    property real room: 10
    readonly property bool held: pressed || hovered
    readonly property real thick: room >= 12 ? 10 : Math.min(8, room)
    width: room
    topPadding: 2; bottomPadding: 2
    rightPadding: room >= 12 ? 2 : 0
    leftPadding: width - rightPadding - (held ? thick : Math.min(6, thick))
    Behavior on leftPadding { NumberAnimation { duration: Motion.fast } }
    minimumSize: height > 0 ? Math.min(1, 28 / height) : 0
    visible: size < 1
    contentItem: Rectangle {
        radius: width / 2
        color: Theme.fade(Theme.text3, bar.held ? 1 : 0.45)
        Behavior on color { ColorAnimation { duration: Motion.fast } }
    }
}
