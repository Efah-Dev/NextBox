import QtQuick
import NextBox

// A tint over a row, a card or a button (what is chosen, what is under the
// pointer, what is pressed). Each tint is a layer of its own that only fades:
// one colour changing into another passes through a dark grey on the way
// when one of the two is nearly clear (the faint tint of the pointer is a
// dark colour at 6 %, "transparent" is black at 0 %). So: one of these per
// state, on top of each other, and never a Behavior on a fill's colour
// between such colours.
//
// strength: how solid it is when shown. live: off while a view hands the row
// it lies on to another entry, so that nothing of the old one fades into the new.
Rectangle {
    id: root
    property bool shown: false
    property bool live: true
    property real strength: 1
    property int duration: Motion.fast
    anchors.fill: parent
    opacity: shown ? strength : 0
    visible: opacity > 0
    Behavior on opacity { enabled: root.live; NumberAnimation { duration: root.duration; easing.type: Easing.OutCubic } }
}
