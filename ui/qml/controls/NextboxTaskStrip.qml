import QtQuick
import NextBox

// A task that is running (a latency test, a download test): what it is, how
// far it has come, which node it is at, and a bar of its progress under that. It
// opens when the task starts and closes when it is over.
Item {
    id: root
    property bool shown: false
    property string icon
    property string title
    property string count
    property string now
    property string note
    property real percent: 0          // 0 … 1
    default property alias extra: slot.data

    width: parent ? parent.width : 0
    property real reveal: shown ? 1 : 0
    Behavior on reveal { NumberAnimation { duration: Motion.morph; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeDecel } }
    visible: reveal > 0
    height: 60 * reveal
    opacity: reveal
    clip: true

    Rectangle {
        width: parent.width; height: 60
        radius: Theme.radius
        color: Theme.card
        border.width: 1
        border.color: Theme.cardBorder
        clip: true
        Rectangle {
            id: ping
            x: 14; anchors.verticalCenter: parent.verticalCenter
            width: 28; height: 28; radius: 14
            color: Theme.accentSoft2
            NextboxIcon { anchors.centerIn: parent; name: root.icon; size: 14; color: Theme.accent }
            // a ring that widens and fades, as long as the task runs
            Rectangle {
                id: ring
                anchors.centerIn: parent
                width: 28; height: 28; radius: 14
                color: "transparent"
                border.width: 2
                border.color: Theme.accent
                ParallelAnimation {
                    running: root.shown
                    loops: Animation.Infinite
                    NumberAnimation { target: ring; property: "scale"; from: 1; to: 1.7; duration: 1400; easing.type: Easing.OutCubic }
                    NumberAnimation { target: ring; property: "opacity"; from: 0.6; to: 0; duration: 1400; easing.type: Easing.OutCubic }
                }
            }
        }
        Column {
            anchors { left: ping.right; leftMargin: 12; right: slot.left; rightMargin: 8; verticalCenter: parent.verticalCenter; verticalCenterOffset: -4 }
            spacing: 2
            Row {
                width: parent.width
                spacing: 10
                NextboxText { id: what; text: root.title; font.weight: Font.Bold }
                NextboxText { id: far; anchors.baseline: what.baseline; text: root.count; color: Theme.accent; font.family: Theme.mono; font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold }
                NextboxText { anchors.baseline: what.baseline; width: Math.max(0, parent.width - what.width - far.width - 20); text: root.now; color: Theme.text2 }
            }
            NextboxText { visible: root.note !== ""; width: parent.width; text: root.note; color: Theme.text3; font.pixelSize: Theme.fsFaint }
        }
        Row { id: slot; anchors { right: parent.right; rightMargin: 10; verticalCenter: parent.verticalCenter } spacing: 4 }
        Rectangle {
            x: 54; y: parent.height - 11
            width: parent.width - 54 - 14; height: 4; radius: 2
            color: Theme.line
            Rectangle {
                width: Math.max(parent.width * Math.max(0, Math.min(1, root.percent)), root.percent > 0 ? 4 : 0); height: 4; radius: 2
                color: Theme.accent
                Behavior on width { NumberAnimation { duration: Motion.base; easing.type: Easing.OutCubic } }
            }
        }
    }
}
