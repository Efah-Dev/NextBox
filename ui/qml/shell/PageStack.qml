import QtQuick
import NextBox

// The pages lie side by side along the tab bar. The old one leaves quickly
// towards the far side while the new one comes in from its tab's side.
//
// A page is made once and kept: switching to it only moves it, which is what
// keeps the animation even. Pages that were not opened yet are made one by
// one while nothing else is going on, so that the first visit is as quick as
// the later ones. Hidden to the tray, all of them are let go.
Item {
    id: root
    property string page
    property var order: []
    property var sources: ({})
    property int dir: 1
    property Item currentItem: null
    // nothing is made while suspended (hidden to the tray, or no data yet)
    property bool suspended: false
    signal openPage(string page)
    clip: true

    onPageChanged: {
        var to = order.indexOf(page), from = order.indexOf(previous)
        dir = to >= from ? 1 : -1
        previous = page
    }
    property string previous: page

    // the pages not opened yet, made in the background
    property int warmed: 0
    Timer {
        interval: 350
        repeat: true
        running: !Theme.xNoWarm && !root.suspended && root.warmed < root.order.length
        onTriggered: {
            // not while a page is on its way in
            for (var i = 0; i < slots.count; i++) if (slots.itemAt(i).busy) return
            for (var j = 0; j < slots.count; j++) {
                var s = slots.itemAt(j)
                if (!s.alive) { s.alive = true; return }
            }
            root.warmed = root.order.length
        }
    }
    onSuspendedChanged: if (suspended) { warmed = 0; for (var i = 0; i < slots.count; i++) slots.itemAt(i).alive = false }

    Repeater {
        id: slots
        model: root.order
        Loader {
            id: slot
            required property string modelData
            readonly property bool current: root.page === modelData
            property bool alive: false
            property bool shown: false          // it has been on screen: no entrance of its cards again
            readonly property bool busy: status === Loader.Loading || enter.running
            width: root.width
            height: root.height
            asynchronous: !current              // the page asked for is made at once, the others in the background
            active: (alive || current) && !root.suspended
            source: active ? root.sources[modelData] : ""
            // a page that is not on screen is not drawn
            visible: opacity > 0
            opacity: 0

            function arrive() {
                if (status !== Loader.Ready || !current) return
                root.currentItem = item
                leave.stop()
                var first = item.hasOwnProperty("entrance") && !shown
                if (first) item.entrance = true
                shown = true
                // the first time, the page's cards come in one by one: the page itself
                // then stays put, so that two movements do not run on top of each other
                // (a page that is still on its way out comes back from where it is)
                if (first) x = 0
                else if (opacity === 0) x = root.dir * 22
                // one frame for the page to settle before it moves
                Qt.callLater(enter.restart)
            }
            onLoaded: {
                Qt.callLater(function () { slot.alive = true })
                if (item.hasOwnProperty("entrance")) item.entrance = false
                if (item.openPage) item.openPage.connect(root.openPage)
                arrive()
            }
            onCurrentChanged: {
                if (current) arrive()
                else if (status === Loader.Ready) {
                    enter.stop()
                    leaveX.to = -root.dir * 12
                    leave.restart()
                }
            }
            onStatusChanged: if (status === Loader.Null) { shown = false; opacity = 0 }

            // in: after the old page has had a moment to go, visible quickly, settling slowly
            SequentialAnimation {
                id: enter
                PauseAnimation { duration: slot.opacity > 0 ? 0 : Motion.handover }
                ParallelAnimation {
                    NumberAnimation { target: slot; property: "opacity"; to: 1; duration: Motion.appear; easing.type: Easing.OutCubic }
                    NumberAnimation { target: slot; property: "x"; to: 0; duration: Motion.arrive; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeArrive }
                }
            }
            // out: short, speeding up, a small step towards the far side
            ParallelAnimation {
                id: leave
                NumberAnimation { target: slot; property: "opacity"; to: 0; duration: Motion.leave; easing.type: Easing.InQuad }
                NumberAnimation { id: leaveX; target: slot; property: "x"; duration: Motion.leave; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeAccel }
            }
        }
    }
}
