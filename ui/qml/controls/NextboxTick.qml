import QtQuick
import NextBox

// The box of something that can be ticked (a row of a list, an option of a
// dialog). It only shows the state: what it stands in takes the click and
// says what it is to a screen reader. Ticked, it fills with the accent and
// the tick comes in; both fade, they are not there from one frame to the next.
//
// label: a figure in place of the tick (the place of a node in a chain).
// partial: some of several are ticked (the box at the head of a list).
// live: off while a view hands the row it stands in to another entry.
Rectangle {
    id: root
    property bool checked: false
    property bool partial: false
    property string label: ""
    property real size: 16
    property bool live: true

    width: size; height: size
    radius: 5
    // (the off state is the accent made clear, not "transparent": that is black, and the fill would come by way of a grey)
    color: checked ? Theme.accent : Theme.fade(Theme.accent, 0)
    border.width: 1.5
    border.color: checked || partial ? Theme.accent : Theme.text3
    Behavior on color { enabled: root.live; ColorAnimation { duration: Motion.fast } }
    Behavior on border.color { enabled: root.live; ColorAnimation { duration: Motion.fast } }

    NextboxIcon {
        anchors.centerIn: parent
        name: "check"; size: Math.round(root.size * 0.68); stroke: 3; color: Theme.white
        readonly property bool on: root.checked && root.label === ""
        opacity: on ? 1 : 0
        scale: on ? 1 : 0.5
        visible: opacity > 0
        Behavior on opacity { enabled: root.live; NumberAnimation { duration: Motion.fast } }
        Behavior on scale { enabled: root.live; NumberAnimation { duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeBounce } }
    }
    NextboxText {
        visible: root.checked && root.label !== ""
        anchors.centerIn: parent
        text: root.label
        color: Theme.white; font.pixelSize: 10; font.weight: Font.Bold
    }
    Rectangle {
        anchors.centerIn: parent
        width: root.size / 2; height: 2; radius: 1
        color: Theme.accent
        opacity: root.partial && !root.checked ? 1 : 0
        visible: opacity > 0
        Behavior on opacity { enabled: root.live; NumberAnimation { duration: Motion.fast } }
    }
}
