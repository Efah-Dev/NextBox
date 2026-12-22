import QtQuick
import NextBox

// How the rows of a list come, go and make room, the same in every list:
//
//     NextboxListMotion { id: motion }
//     ListView { add: motion.add; remove: motion.remove; displaced: motion.displaced … }
//
// They only run when the model says what changed (a ListModel that is
// inserted into, removed from and moved in). A model that is replaced as a
// whole has nothing to animate: keep the rows by an id and change the model
// to match the new list (see ConnectionsPage). A list that is filled as a
// whole is given to the view anew (model = null, fill, model = the list):
// nothing moves then.
QtObject {
    id: root
    // how far a row comes in from, and leaves to, along x
    property real slide: 0

    readonly property Transition add: Transition {
        ParallelAnimation {
            NumberAnimation { property: "opacity"; from: 0; to: 1; duration: Motion.appear; easing.type: Easing.OutCubic }
            NumberAnimation { property: "x"; from: root.slide; duration: root.slide ? Motion.arrive : 0; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeArrive }
        }
    }
    readonly property Transition remove: Transition {
        ParallelAnimation {
            NumberAnimation { property: "opacity"; to: 0; duration: Motion.leave; easing.type: Easing.InQuad }
            NumberAnimation { property: "x"; to: root.slide; duration: root.slide ? Motion.leave : 0; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeAccel }
        }
    }
    // a row that changes its place in the list glides there
    readonly property Transition move: Transition {
        NumberAnimation { properties: "y"; duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut }
        NumberAnimation { property: "opacity"; to: 1; duration: Motion.fast }
    }
    // the others make room, or close up; a row whose arrival this cuts short still ends in place
    readonly property Transition displaced: Transition {
        NumberAnimation { properties: "y"; duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut }
        NumberAnimation { property: "opacity"; to: 1; duration: Motion.fast }
    }
}
