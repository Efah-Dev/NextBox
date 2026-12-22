import QtQuick
import QtQuick.Controls.Basic
import NextBox

// A page that scrolls: its content in a column, a thin bar at the right.
Flickable {
    acceptedButtons: Qt.NoButton     // the wheel, the touchpad and the bar scroll; a press and drag with the mouse does not
    id: root
    default property alias content: column.data
    property alias spacing: column.spacing
    // how what is in it moves to a new place (unset: at once), see Column.move
    property alias move: column.move
    clip: true
    contentHeight: column.height + 8
    boundsBehavior: Flickable.StopAtBounds
    Column { id: column; width: root.width - 10; spacing: 14 }
    ScrollBar.vertical: ScrollBar {
        id: bar
        width: 8
        // only when there is something to scroll to
        visible: size < 1
        contentItem: Rectangle { radius: 4; color: Theme.fade(Theme.text3, bar.pressed || bar.hovered ? 1 : 0.45); Behavior on color { ColorAnimation { duration: Motion.fast } } }
    }
}
