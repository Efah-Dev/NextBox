import QtQuick
import QtQuick.Controls.Basic
import NextBox

// The whole of a text that had to be cut short, shown beside it while the
// pointer rests on it. Put it inside the item it belongs to and bind
// `visible` to that item's hover.
//
// One tip for many texts (the rows of a list, which come and go): put one
// beside the view and, in each text, a HoverHandler that tells it:
//
//     NextboxTip { id: tip }
//     NextboxText { id: name; …; HoverHandler { onHoveredChanged: tip.rest(name, hovered) } }
//
// It then shows the text of the one the pointer rests on, under it, and only
// when that text really is cut short (Text.truncated). `visible`, `text` and
// `parent` are the tip's own business in that case.
ToolTip {
    id: tip
    delay: 350
    padding: 8
    // a long text is broken into lines instead of running out of the window
    contentWidth: Math.min(Math.ceil(label.implicitWidth), 440)
    contentItem: NextboxText { id: label; text: tip.text; color: Theme.text; font.pixelSize: Theme.fsSmall; wrapMode: Text.Wrap; elide: Text.ElideNone }
    background: Rectangle { radius: Theme.radiusSm; color: Theme.cardSolid; border.width: 1; border.color: Theme.line }
    enter: Transition { NumberAnimation { property: "opacity"; from: 0; to: 1; duration: Motion.fast; easing.type: Easing.OutCubic } }
    exit: Transition { NumberAnimation { property: "opacity"; to: 0; duration: Motion.leave; easing.type: Easing.InQuad } }

    // ---- for many texts
    property Item over: null        // the text the pointer rests on
    property Item at: null          // the one the tip stands by (it stays there while it fades away)
    property bool quiet: false      // not now (a row is being dragged)
    function rest(item, on) { if (on) over = item; else if (over === item) over = null }
    onOverChanged: if (over) at = over
    Binding on parent { when: tip.at !== null; value: tip.at }
    Binding on x { when: tip.at !== null; value: 0 }
    Binding on y { when: tip.at !== null; value: tip.at ? tip.at.height + 6 : 0 }
    Binding on visible { when: tip.at !== null; value: tip.over !== null && tip.over.truncated === true && !tip.quiet }
    Binding on text { when: tip.over !== null; value: tip.over ? tip.over.text : ""; restoreMode: Binding.RestoreNone }
}
