import QtQuick
import QtQuick.Effects
import NextBox

// A titled card. Its content goes in the default slot; `actions` sits at the
// right of the title. index staggers the entrance when a page first opens.
Item {
    id: root
    property string title
    property int index: 0
    property bool entrance: true
    // A card of clear glass: what lies behind it (the background's glows, the
    // picture, the desktop with Mica) shows through almost untinted; a fine
    // bright rim and a soft shadow around it are what make it a pane. Nothing
    // is blurred for it: six of these cost no more than six plain cards.
    property bool glass: false
    readonly property bool clear: glass && Theme.glassOn
    readonly property real glassBase: Theme.hasBackground ? Theme.glass / 100 * 0.45 : Theme.glassCard
    property alias actions: actionSlot.data
    default property alias content: body.data
    readonly property alias body: body
    // the height the content gets (pages adapt to it)
    readonly property real bodyHeight: body.height
    property real bodyImplicitHeight: body.childrenRect.height

    readonly property real headTotal: head.height > 0 ? 40 : 0
    implicitHeight: headTotal + 12 + bodyImplicitHeight + 16

    RectangularShadow {
        // (a clear pane would show its own shadow through itself: it gets the rings below)
        visible: !Theme.xNoShadow && !root.clear
        anchors.fill: face
        radius: face.radius
        offset.y: hover.hovered ? 6 : root.clear ? 3 : 1
        blur: hover.hovered ? 18 : root.clear ? 12 : 3
        color: hover.hovered ? Theme.shadowHoverColor : root.clear ? Theme.glassShadow : Theme.shadowColor
        Behavior on blur { NumberAnimation { duration: Motion.base } }
        Behavior on offset.y { NumberAnimation { duration: Motion.base } }
    }
    // the shadow of a clear pane: three fine rings around it, fading outwards
    Repeater {
        model: root.clear && !Theme.xNoShadow ? 3 : 0
        Rectangle {
            required property int index
            anchors { fill: face; margins: -1 - index; topMargin: -index; bottomMargin: -2 - index }
            radius: face.radius + 1 + index
            color: "transparent"
            border.width: 1
            border.color: Theme.fade(Theme.glassShade, (hover.hovered ? 0.16 : 0.10) / (1 + index * 1.2))
            Behavior on border.color { ColorAnimation { duration: Motion.base } }
        }
    }
    Rectangle {
        id: face
        anchors.fill: parent
        radius: Theme.radius
        color: Theme.card
        gradient: root.clear ? pane : null
        border.width: 1
        border.color: hover.hovered ? Theme.accentLine : root.clear ? Theme.glassRim : Theme.cardBorder
        Behavior on border.color { ColorAnimation { duration: Motion.base } }
    }
    Gradient {
        id: pane
        GradientStop { position: 0; color: Theme.fade(Theme.glassTop, root.glassBase + 0.08) }
        GradientStop { position: 1; color: Theme.fade(Theme.cardSolid, root.glassBase * 0.7) }
    }
    HoverHandler { id: hover }

    Item {
        id: head
        x: 16
        y: 12
        width: parent.width - 32
        height: root.title || actionSlot.children.length ? 28 : 0
        visible: height > 0
        Rectangle { id: bar; width: 3; height: 14; radius: 2; color: Theme.accent; anchors.verticalCenter: parent.verticalCenter }
        NextboxText {
            id: titleText
            anchors { left: bar.right; leftMargin: 8; right: actionSlot.left; rightMargin: 8; verticalCenter: parent.verticalCenter }
            text: root.title
            font.pixelSize: Theme.fsTitle
            font.weight: Font.Bold
            onYChanged: actionSlot.align()
            onBaselineOffsetChanged: actionSlot.align()
        }
        // What stands at the right of the title is written on the title's line: a
        // smaller text, or a button's label. Centred in the header like the
        // title, a small text has its baseline a third of a pixel above the
        // title's, and at some scales (110 %, 175 %) that came out as a whole
        // pixel of the screen: three texts in one row at two heights.
        //
        // Text is drawn on whole pixels of the screen, in two steps: where the
        // baseline lies inside the text is rounded to them, and so is where the
        // text itself lies in the window. So an action is placed a whole number
        // of screen pixels from the title, the difference of the two rounded
        // baselines: they then share a row of pixels at every scale, wherever
        // the card is. A button stays on whole pixels of the interface, for its
        // edges, and moves its content by the rest (textShift). An action
        // without text (an icon) is centred. The actions say nothing about
        // their own y.
        Row {
            id: actionSlot
            anchors { right: parent.right; top: parent.top; bottom: parent.bottom }
            spacing: 8
            readonly property real dpr: Screen.devicePixelRatio
            onDprChanged: align()
            function align() {
                var onLine = Math.round(titleText.baselineOffset * dpr)
                for (var i = 0; i < children.length; i++) {
                    var c = children[i], y
                    if (!(c.baselineOffset > 0) || root.title === "") y = Math.round((height - c.height) / 2)
                    else if (c.textShift !== undefined) {
                        // the label's place in the header, then the button's on a whole pixel under it
                        var top = titleText.y + (onLine - Math.round(c.textBaseline * dpr)) / dpr
                        y = Math.round(top - c.textTop)
                        c.textShift = top - c.textTop - y
                    }
                    else y = titleText.y + (onLine - Math.round(c.baselineOffset * dpr)) / dpr
                    if (c.y !== y) c.y = y
                }
            }
            onPositioningComplete: align()
            onHeightChanged: align()
            Component.onCompleted: {
                for (var i = 0; i < children.length; i++) {
                    children[i].baselineOffsetChanged.connect(align)
                    children[i].heightChanged.connect(align)
                }
                align()
            }
        }
    }
    Item {
        id: body
        x: 16
        y: root.headTotal + 12
        width: parent.width - 32
        height: parent.height - y - 16
    }

    // the entrance: up from 10px below, one card after another
    opacity: entrance ? 0 : 1
    transform: Translate { id: lift; y: root.entrance ? 12 : 0 }
    SequentialAnimation {
        running: root.entrance
        // each a little after the one before, and less so the further down: the
        // last of six starts 150 ms after the first, not 270
        PauseAnimation { duration: 40 * Math.sqrt(root.index) * 1.5 * Motion.k }
        ParallelAnimation {
            NumberAnimation { target: root; property: "opacity"; to: 1; duration: Motion.appear; easing.type: Easing.OutCubic }
            NumberAnimation { target: lift; property: "y"; to: 0; duration: Motion.arrive; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeArrive }
        }
    }
}
