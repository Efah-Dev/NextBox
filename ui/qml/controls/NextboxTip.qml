import QtQuick
import QtQuick.Controls.Basic
import NextBox

// The whole of a text that had to be cut short, shown beside it while the
// pointer rests on it. Put it inside the item it belongs to and bind
// `visible` to that item's hover.
ToolTip {
    id: tip
    delay: 350
    padding: 8
    contentItem: NextboxText { text: tip.text; color: Theme.text; font.pixelSize: Theme.fsSmall }
    background: Rectangle { radius: Theme.radiusSm; color: Theme.cardSolid; border.width: 1; border.color: Theme.line }
    enter: Transition { NumberAnimation { property: "opacity"; from: 0; to: 1; duration: Motion.fast; easing.type: Easing.OutCubic } }
    exit: Transition { NumberAnimation { property: "opacity"; to: 0; duration: Motion.leave; easing.type: Easing.InQuad } }
}
