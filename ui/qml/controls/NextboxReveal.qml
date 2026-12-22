import QtQuick
import NextBox

// Something that is there in one state and not in another (a hint under a
// field, a banner, a button of the toolbar): it opens and closes instead of
// being there or not from one frame to the next. `shown`, not `visible`.
//
// Coming: it takes its room (`grow`, slowing down) and turns visible
// (Motion.appear). Going: it fades at once (Motion.leave) and gives its room
// back (`shrink`). While it moves it is clipped; settled, it is an Item like
// any other, and not drawn at all while closed.
//
// along: "height" (in a column), "width" (in a row), or "" for what lies
// over the page and takes no room: that only fades, and comes in from
// `slide` pixels away.
// gap: the spacing of the column or row it stands in, which then closes
// with it (a closed item is skipped by the column, an open one has the gap);
// not for the only item of a column. pad: room of its own after the content,
// for a column without spacing.
// In a column give it a width (its content usually fills it).
Item {
    id: root
    property bool shown: true
    property string along: "height"
    property int grow: Motion.base
    property int shrink: Motion.base
    property real gap: 0
    property real pad: 0
    property real slide: 0
    // coming, it waits this long (Motion.handover where something else leaves the same place first)
    property int wait: 0
    default property alias content: slot.data
    // what the content needs (its children's, unless said)
    property real contentWidth: slot.childrenRect.width
    property real contentHeight: slot.childrenRect.height
    // 0 closed … 1 open: its room, and how visible it is
    property real room: shown ? 1 : 0
    property real ink: shown ? 1 : 0
    readonly property bool moving: room > 0 && room < 1
    // nothing moves while it is being made: it starts as it is
    property bool settled: false
    Component.onCompleted: settled = true

    Behavior on room {
        enabled: root.settled
        SequentialAnimation {
            PauseAnimation { duration: root.shown ? root.wait : 0 }
            NumberAnimation { duration: root.shown ? root.grow : root.shrink; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeDecel }
        }
    }
    Behavior on ink {
        enabled: root.settled
        SequentialAnimation {
            PauseAnimation { duration: root.shown ? root.wait : 0 }
            NumberAnimation { duration: root.shown ? Motion.appear : Motion.leave; easing.type: root.shown ? Easing.OutCubic : Easing.InQuad }
        }
    }

    visible: room > 0 || ink > 0
    opacity: ink
    clip: along !== "" && room < 1
    implicitWidth: along === "width" ? (contentWidth + pad + gap) * room - gap : contentWidth
    implicitHeight: along === "height" ? (contentHeight + pad + gap) * room - gap : contentHeight

    Item {
        id: slot
        width: root.along === "width" ? root.contentWidth : root.width
        height: root.along === "height" ? root.contentHeight : root.height
        // in a row it opens from its left edge, in a column from its top
        transform: Translate { y: root.along === "" ? root.slide * (1 - root.room) : 0 }
    }
}
