import QtQuick
import QtQuick.Controls.Basic
import NextBox

// The thin bar at the right of whatever scrolls. It is there only while there
// is something to scroll to, and it is the way to scroll with the mouse
// besides the wheel: a press and drag on the content does not scroll.
ScrollBar {
    id: bar
    width: 8
    visible: size < 1
    contentItem: Rectangle {
        radius: 4
        color: Theme.fade(Theme.text3, bar.pressed || bar.hovered ? 1 : 0.45)
        Behavior on color { ColorAnimation { duration: Motion.fast } }
    }
}
