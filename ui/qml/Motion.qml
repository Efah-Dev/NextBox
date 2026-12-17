pragma Singleton
import QtQuick

// One set of durations and curves (frontend/src/motion/motion.css). Nothing
// else defines its own timing. `scale` slows everything down for inspection
// (debug overlay); `reduced` follows the system's "animation effects" switch.
QtObject {
    property real scale: 1
    property bool reduced: false
    readonly property real k: reduced ? 0.005 : scale

    readonly property int press: 80 * k    // a control pressed: it sinks in at once
    readonly property int fast: 120 * k    // colours, things leaving
    readonly property int base: 200 * k
    readonly property int slow: 300 * k    // pages and steps coming in
    readonly property int spring: 420 * k  // let go, sliders, the tab indicator
    readonly property int morph: 380 * k   // layout changes
    // Something arriving and something leaving are not the same movement run
    // backwards. What leaves gets out of the way: short, speeding up, a small
    // distance. What arrives is seen at once and then takes its time to
    // settle: it turns visible quickly (`appear`) while its movement (`arrive`)
    // starts fast and has a long, soft landing (easeArrive). And the two do
    // not overlap for long: two half-visible layers of text on top of each
    // other is what makes a change look like a glitch (`handover` is how long
    // the arriving one waits).
    readonly property int leave: 100 * k
    readonly property int handover: 80 * k
    readonly property int appear: 190 * k
    readonly property int arrive: 360 * k

    // cubic-bezier control points, as Easing.BezierSpline takes them
    readonly property list<real> easeOut: [0.2, 0.8, 0.3, 1, 1, 1]
    readonly property list<real> easeDecel: [0.2, 0, 0, 1, 1, 1]
    readonly property list<real> easeAccel: [0.4, 0, 1, 1, 1, 1]
    readonly property list<real> easeArrive: [0.05, 0.7, 0.1, 1, 1, 1]
    readonly property list<real> easeSpring: [0.2, 0.9, 0.3, 1.2, 1, 1]
    readonly property list<real> easeBounce: [0.3, 1.35, 0.5, 1, 1, 1]

    // What springs (the tab indicator, switches, segmented controls) uses the
    // `spring` duration with the easeSpring curve, which overshoots a little.
    // Not Qt's SpringAnimation: it moves in fixed steps of 16 ms, which is 60
    // steps a second on a screen of any refresh rate.
}
