import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Effects
import NextBox

// A menu that opens at a point: items are { label, hint, icon, danger,
// disabled, separator, title, run }. hint is a second, smaller line under
// the label; title makes the entry a heading; keep leaves the menu open
// when the entry is chosen. It stays inside the window.
Popup {
    id: root
    property var items: []
    // The entries are made again when `items` changes while the menu is open (a
    // choice inside it, `keep`): the one under the pointer is then tinted at
    // once, as it was, and does not fade in a second time.
    property bool remade: false
    onItemsChanged: if (visible) { remade = true; remadeOver.restart() }
    property Timer remadeOver: Timer { interval: 150; onTriggered: root.remade = false }
    property real minWidth: 150
    // with an icon on any item, every label starts at the same place
    readonly property bool icons: items.some(i => !!i.icon)

    // A click on what opened the menu, while it is open, closes it: the press
    // closes it (it is outside the menu), and the click that follows, which
    // would open it again, is passed over.
    property Item opener
    property bool passOver: false
    onAboutToHide: Qt.callLater(function () { root.passOver = !!(root.opener && root.opener.pressed === true) })
    Connections {
        target: root.opener
        ignoreUnknownSignals: true
        function onPressedChanged() { if (!root.opener.pressed) Qt.callLater(function () { root.passOver = false }) }
    }
    function openAt(item, x, y) {
        if (passOver && item === opener) { passOver = false; return }
        opener = item
        var p = item.mapToItem(Overlay.overlay, x, y)
        root.x = Math.max(6, Math.min(p.x, Overlay.overlay.width - width - 6))
        root.y = Math.max(6, Math.min(p.y, Overlay.overlay.height - height - 6))
        open()
    }

    // For a box that shows a choice (NextboxSelect): the list opens under the
    // box, as wide as it, and above it when there is no room below. It never
    // lies over the box, whose value would show through the glass.
    function openUnder(item, gap) {
        if (passOver && item === opener) { passOver = false; return }
        opener = item
        var p = item.mapToItem(Overlay.overlay, 0, 0), h = implicitHeight > 0 ? implicitHeight : height
        var below = p.y + item.height + gap, above = p.y - h - gap
        var fits = below + h <= Overlay.overlay.height - 6
        root.x = Math.max(6, Math.min(p.x, Overlay.overlay.width - width - 6))
        root.y = fits || above < 6 ? Math.max(6, Math.min(below, Overlay.overlay.height - h - 6)) : above
        root.transformOrigin = fits || above < 6 ? Popup.TopLeft : Popup.BottomLeft
        open()
    }

    parent: Overlay.overlay
    padding: 4
    transformOrigin: Popup.TopLeft
    width: Math.max(minWidth, column.widest + 8)
    closePolicy: Popup.CloseOnEscape | Popup.CloseOnPressOutside
    // frosted: a menu lies over lists and cards, whose text would show through it
    background: NextboxGlass { radius: Theme.radiusSm + 2; shadowBlur: 24; shadowY: 8; frosted: true }
    enter: Transition {
        ParallelAnimation {
            NumberAnimation { property: "opacity"; from: 0; to: 1; duration: Motion.fast; easing.type: Easing.OutCubic }
            NumberAnimation { property: "scale"; from: 0.92; to: 1; duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeArrive }
        }
    }
    exit: Transition {
        ParallelAnimation {
            NumberAnimation { property: "opacity"; to: 0; duration: Motion.leave; easing.type: Easing.InQuad }
            NumberAnimation { property: "scale"; to: 0.97; duration: Motion.leave; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeAccel }
        }
    }

    contentItem: Column {
        id: column
        // The widest entry sets the width of all. Measured from what each entry
        // needs, again whenever that changes: a text gets its final weight, and
        // with it its width, just after it is made, and a width taken once at
        // that moment was too small (the longest entries ran over the edge).
        property real widest: 0
        function measure() {
            var m = 0
            for (var i = 0; i < children.length; i++) if (children[i].wants !== undefined) m = Math.max(m, children[i].wants)
            widest = m
        }
        Repeater {
            model: root.items
            Item {
                id: entry
                required property var modelData
                readonly property bool sep: !!modelData.separator
                readonly property bool head: !!modelData.title
                readonly property bool two: !!modelData.hint
                readonly property real wants: sep ? 0 : row.implicitWidth + 30
                onWantsChanged: column.measure()
                Component.onCompleted: column.measure()
                width: Math.max(root.minWidth - 8, column.widest)
                height: sep ? 9 : head ? 26 : two ? 46 : 30
                opacity: modelData.disabled ? 0.45 : 1
                Rectangle { visible: entry.sep; x: 6; y: 4; width: parent.width - 12; height: 1; color: Theme.line }
                HoverHandler { id: hover; enabled: !entry.sep && !entry.head && !entry.modelData.disabled }
                TapHandler {
                    id: tap
                    enabled: !entry.sep && !entry.head && !entry.modelData.disabled
                    // keep: the entry is a choice inside the menu, which stays open
                    onTapped: { if (!entry.modelData.keep) root.close(); entry.modelData.run() }
                }
                NextboxTint { radius: 6; color: Theme.hover; shown: hover.hovered; live: !root.remade }
                NextboxTint { radius: 6; color: Theme.hover; shown: tap.pressed; duration: Motion.press }
                Row {
                    id: row
                    visible: !entry.sep
                    x: 10
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 8
                    Item {
                        visible: root.icons && !entry.head
                        width: 15; height: 15
                        y: entry.two ? 3 : (parent.height - height) / 2
                        NextboxIcon { visible: !!entry.modelData.icon; name: entry.modelData.icon || ""; size: 15; color: label.color }
                    }
                    Column {
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: 1
                        NextboxText {
                            id: label
                            text: entry.modelData.label || ""
                            color: entry.head ? Theme.text3 : entry.modelData.danger ? Theme.bad : Theme.text
                            font.pixelSize: entry.head ? Theme.fsFaint : Theme.fsBody
                            font.weight: entry.head ? Font.Bold : Font.Medium
                        }
                        NextboxText { visible: entry.two; text: entry.modelData.hint || ""; color: Theme.text3; font.pixelSize: Theme.fsFaint }
                    }
                }
            }
        }
    }
}
