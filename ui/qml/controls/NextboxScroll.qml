import QtQuick
import QtQuick.Controls.Basic
import NextBox

// A page that scrolls: its content in a column, a thin bar at the right.
Flickable {
    id: root
    default property alias content: column.data
    property alias spacing: column.spacing
    clip: true
    contentHeight: column.height + 8
    boundsBehavior: Flickable.StopAtBounds
    Column { id: column; width: root.width - 10; spacing: 14 }
    ScrollBar.vertical: ScrollBar {
        id: bar
        width: 8
        contentItem: Rectangle { radius: 4; color: Theme.fade(Theme.text3, bar.pressed || bar.hovered ? 1 : 0.45); Behavior on color { ColorAnimation { duration: Motion.fast } } }
    }
}
