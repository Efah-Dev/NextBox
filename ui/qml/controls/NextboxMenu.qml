import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Effects
import NextBox

// A menu that opens at a point: items are { label, hint, icon, danger,
// disabled, separator, title, run }. hint is a second, smaller line under
// the label; title makes the entry a heading (of a section of the list);
// keep leaves the menu open when the entry is chosen. checked: the entry is
// the chosen one of a list of choices (tinted, a tick at its right end; a
// list that says `checked` for its entries keeps room for the tick).
// accent: an entry that does something else than choosing (新建…), in the
// accent colour. It stays inside the window; a list taller than the window
// has room for scrolls.
//
// It stays with what it was opened at: when that moves (the page under the
// menu is scrolled, something above it changes its height) or the window is
// resized, the menu closes, as it always closes. It never stands where its
// box no longer is. A turn of the wheel on the menu itself scrolls the menu,
// or does nothing: it does not reach the page.
Popup {
    id: root
    property var items: []
    // The entries are made again when `items` changes while the menu is open (a
    // choice inside it, `keep`): the one under the pointer is then tinted at
    // once, as it was, and does not fade in a second time.
    property bool remade: false
    // What it shows: the items, except while it is on its way out. Whoever opens
    // it for something else (a right click on another row) sets the new items
    // first, and the menu that is leaving would show them where it still is.
    property var shown: items
    property bool leaving: false
    onItemsChanged: if (!leaving) { shown = items; if (visible) { remade = true; remadeOver.restart() } }
    property Timer remadeOver: Timer { interval: 150; onTriggered: root.remade = false }
    property real minWidth: 150
    // with an icon on any item, every label starts at the same place
    readonly property bool icons: shown.some(i => !!i.icon)
    readonly property bool ticks: shown.some(i => i.checked !== undefined)
    // the most room the list takes; with more entries than that it scrolls
    // (under a box, or above it: no more than there is room for on that side, see openUnder)
    property real roomHere: 0
    readonly property real mostHeight: Math.max(90, Math.min(480, (Overlay.overlay ? Overlay.overlay.height : 600) - 20, roomHere > 0 ? roomHere - topPadding - bottomPadding : 1e6))

    // ---- where what it was opened at stands (its middle: a button that is let go
    // springs back around it), and how large the window is: looked at while open
    property point openedAt: Qt.point(0, 0)
    property size openedIn: Qt.size(0, 0)
    function whereNow() { return opener ? opener.mapToItem(Overlay.overlay, opener.width / 2, opener.height / 2) : Qt.point(0, 0) }
    function overlaySize() { return Qt.size(Overlay.overlay.width, Overlay.overlay.height) }
    function noteWhere() { openedAt = whereNow(); openedIn = overlaySize() }
    property FrameAnimation stay: FrameAnimation {
        running: root.visible && !root.leaving
        onTriggered: {
            var now = root.whereNow()
            if (Math.abs(now.x - root.openedAt.x) > 0.5 || Math.abs(now.y - root.openedAt.y) > 0.5
                || root.overlaySize().width !== root.openedIn.width || root.overlaySize().height !== root.openedIn.height) root.close()
        }
    }

    // A click on what opened the menu, while it is open, closes it: the press
    // closes it (it is outside the menu), and the click that follows, which
    // would open it again, is passed over.
    property Item opener
    property bool passOver: false
    onAboutToHide: { leaving = true; Qt.callLater(function () { root.passOver = !!(root.opener && root.opener.pressed === true) }) }
    Connections {
        target: root.opener
        ignoreUnknownSignals: true
        function onPressedChanged() { if (!root.opener.pressed) Qt.callLater(function () { root.passOver = false }) }
    }
    function openAt(item, x, y) {
        if (passOver && item === opener) { passOver = false; return }
        opener = item
        var p = item.mapToItem(Overlay.overlay, x, y)
        // Asked for at another place while it is open (a right click elsewhere), or
        // while it is on its way out (the press of that click closed it): it leaves
        // where it is, as it always leaves, and comes in at the new place as it
        // always comes. Opened at once, it only jumped there, half faded.
        if (visible) { next = p; close(); return }
        next = null
        roomHere = 0
        placeAt(p)
        open()
    }
    property var next: null
    // How high it will be. Worked out from the entries: the entries themselves are
    // only made when the menu first opens, and are not yet laid out at the moment
    // its place is chosen (a list near the lower edge opened downwards the first
    // time, out of the window).
    function wantHeight() {
        var h = 0
        for (var i = 0; i < shown.length; i++) { var it = shown[i]; h += it.separator ? 9 : it.title ? 26 : it.hint ? 46 : 30 }
        return Math.min(h, mostHeight) + topPadding + bottomPadding
    }
    function placeAt(p) {
        root.x = Math.max(6, Math.min(p.x, Overlay.overlay.width - width - 6))
        root.y = Math.max(6, Math.min(p.y, Overlay.overlay.height - wantHeight() - 6))
    }
    // (its width is known once its entries are measured: it stays inside the window then too)
    onWidthChanged: if (visible && !leaving && x + width > Overlay.overlay.width - 6) x = Math.max(6, Overlay.overlay.width - width - 6)
    // (a moment later, not from the signal itself: having said that it is closed, the
    // popup puts its opacity and scale back to what they were before it left, which
    // would show the menu whole for a frame at the start of its coming in)
    onClosed: { leaving = false; if (shown !== items) shown = items; if (next) Qt.callLater(root.openNext) }
    onAboutToShow: {
        if (leaving) { leaving = false; if (shown !== items) shown = items }     // (opened again before it had gone)
        noteWhere()
        Qt.callLater(root.showChosen)
    }
    // a long list opens with the chosen entry in sight
    function showChosen() {
        if (flick.contentHeight <= flick.height) { flick.contentY = 0; return }
        for (var i = 0; i < column.children.length; i++) {
            var c = column.children[i]
            if (c.chosen === true) { flick.contentY = Math.max(0, Math.min(flick.contentHeight - flick.height, c.y - (flick.height - c.height) / 2)); return }
        }
        flick.contentY = 0
    }
    function openNext() { if (!next || visible) return; var p = next; next = null; placeAt(p); open() }

    // For a box that shows a choice (NextboxSelect): the list opens under the
    // box, as wide as it, and above it when there is no room below. It never
    // lies over the box, whose value would show through the glass.
    function openUnder(item, gap) {
        if (passOver && item === opener) { passOver = false; return }
        opener = item
        var p = item.mapToItem(Overlay.overlay, 0, 0)
        // the room under the box and above it: the list goes where it fits, under the box
        // first; where it fits on neither side it takes the larger one and scrolls
        var under = Overlay.overlay.height - 6 - (p.y + item.height + gap), over = p.y - gap - 6
        roomHere = 0
        var h = wantHeight()
        var down = h <= under || (h > over && under >= over)
        if (h > (down ? under : over)) { roomHere = Math.max(98, down ? under : over); h = wantHeight() }
        root.x = Math.max(6, Math.min(p.x, Overlay.overlay.width - width - 6))
        root.y = down ? p.y + item.height + gap : p.y - gap - h
        root.transformOrigin = down ? Popup.TopLeft : Popup.BottomLeft
        open()
    }

    parent: Overlay.overlay
    padding: 4
    transformOrigin: Popup.TopLeft
    width: Math.max(minWidth, column.widest + 8)
    closePolicy: Popup.CloseOnEscape | Popup.CloseOnPressOutside
    // frosted: a menu lies over lists and cards, whose text would show through it
    background: NextboxGlass {
        radius: Theme.radiusSm + 2; shadowBlur: 24; shadowY: 8; frosted: true
        // A click on the menu is the menu's alone. An entry takes its click with a
        // handler that leaves the press free for others, and Qt then hands the
        // press on to the handlers of whatever lies under the menu as well: a
        // click on 测延迟 also chose the row of the list under it, and with it
        // another node. This one, under the entries, takes the press for itself,
        // which ends it here (it gives it up to anything that asks).
        TapHandler { gesturePolicy: TapHandler.ReleaseWithinBounds; grabPermissions: PointerHandler.ApprovesTakeOverByAnything }
        // (and so is a turn of the wheel: the list takes it when it scrolls, nothing under the menu does)
        WheelHandler { onWheel: wheel => wheel.accepted = true }
    }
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

    contentItem: Flickable {
        id: flick
        acceptedButtons: Qt.NoButton     // the wheel, the touchpad and the bar scroll; a press and drag with the mouse does not
        ScrollBar.vertical: NextboxScrollBar { room: 8; visible: flick.contentHeight > flick.height }
        implicitHeight: Math.min(column.height, root.mostHeight)
        contentHeight: column.height
        clip: column.height > height + 0.5
        boundsBehavior: Flickable.StopAtBounds
    Column {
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
            model: root.shown
            Item {
                id: entry
                required property var modelData
                readonly property bool sep: !!modelData.separator
                readonly property bool head: !!modelData.title
                readonly property bool two: !!modelData.hint
                readonly property bool chosen: modelData.checked === true
                readonly property real wants: sep ? 0 : row.implicitWidth + 30 + (root.ticks && !head ? 24 : 0)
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
                NextboxTint { radius: 6; color: Theme.accentSoft; shown: entry.chosen; live: !root.remade }
                NextboxTint { radius: 6; color: Theme.hover; shown: hover.hovered && !entry.chosen; live: !root.remade }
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
                            color: entry.head ? Theme.text3 : entry.modelData.danger ? Theme.bad : entry.chosen || entry.modelData.accent ? Theme.accent : Theme.text
                            font.pixelSize: entry.head ? Theme.fsFaint : Theme.fsBody
                            font.weight: entry.head ? Font.Bold : entry.chosen ? Theme.semiBold : Font.Medium
                        }
                        NextboxText { visible: entry.two; text: entry.modelData.hint || ""; color: Theme.text3; font.pixelSize: Theme.fsFaint }
                    }
                }
                NextboxIcon { visible: entry.chosen; anchors { right: parent.right; rightMargin: 10; verticalCenter: parent.verticalCenter } name: "check"; size: 14; stroke: 2.4; color: Theme.accent }
            }
        }
    }
    }
}
