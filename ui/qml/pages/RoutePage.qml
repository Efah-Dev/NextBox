import QtQuick
import NextBox

// 分流: the routing mode, 试一试, the path with its schemes, and the rule data.
// A page of its own since 3.1.1 (before, the section 分流规则 of the settings):
// what it shows is RouteSection, as it was, in a page that scrolls.
Item {
    id: root
    property bool entrance: true
    function probe(what) { section.probe(what) }

    // The first time the page is on screen its cards come in one after another
    // (as a section of the settings does, see SettingsPage.arrive).
    onEntranceChanged: if (entrance) stagger()
    function stagger() {
        var n = 0, kids = section.children
        for (var i = 0; i < kids.length; i++) {
            var k = kids[i]
            if (k.entrance === undefined || !k.visible) continue
            k.index = n++
            k.entrance = false
            k.entrance = true
        }
    }

    // ---- A setting of this page found by 搜索设置 (on the settings page): the
    // page scrolls to it and it lights up for a moment (as SettingsPage.reveal).
    function take() {
        if (!Session.routeFind) return
        wanted = Session.routeFind
        Session.routeFind = ""
        showWanted.restart()
    }
    property string wanted: ""
    Component.onCompleted: take()
    Connections { target: Session; function onRouteFindChanged() { root.take() } }
    // (once the page has come in: it is placed by then, and so is what it shows)
    Timer { id: showWanted; interval: 420; onTriggered: root.reveal() }
    function find(item, label) {
        if (!item) return null
        if ((item.label === label && item.hint !== undefined) || (item.title === label && item.entrance !== undefined)) return item
        var kids = item.children
        for (var i = 0; kids && i < kids.length; i++) { var f = find(kids[i], label); if (f) return f }
        return null
    }
    function reveal() {
        var label = wanted
        wanted = ""
        var it = label ? find(section, label) : null
        if (!it || !it.visible) return
        var p = it.mapToItem(holder, 0, 0)
        var top = it.height > scroll.height ? p.y - 8 : p.y - (scroll.height - it.height) / 2
        glide.to = Math.max(0, Math.min(Math.max(0, scroll.contentHeight - scroll.height), top))
        glide.restart()
        flash.x = p.x - 8; flash.y = p.y; flash.width = it.width + 16; flash.height = it.height
        flashing.restart()
    }
    NumberAnimation { id: glide; target: scroll; property: "contentY"; duration: Motion.slow; easing.type: Easing.OutCubic }

    NextboxScroll {
        id: scroll
        // (the margins of the other pages; at the right the scroll bar's room is part of them)
        anchors { fill: parent; leftMargin: 24; rightMargin: 14; topMargin: 20; bottomMargin: 8 }
        Item {
            id: holder
            // in a wide window the rows do not stretch from edge to edge: a setting's name and its control stay in one look
            width: Math.min(parent.width, 1000)
            x: Math.max(0, (parent.width - width) / 2)
            height: section.height
            RouteSection { id: section; width: parent.width }
            Rectangle {
                id: flash
                z: 5
                radius: Theme.radiusSm
                color: Theme.fade(Theme.accent, 0.14)
                border.width: 1
                border.color: Theme.fade(Theme.accent, 0.5)
                opacity: 0
                SequentialAnimation {
                    id: flashing
                    NumberAnimation { target: flash; property: "opacity"; to: 1; duration: Motion.fast }
                    PauseAnimation { duration: 380 }
                    NumberAnimation { target: flash; property: "opacity"; to: 0.35; duration: Motion.base }
                    NumberAnimation { target: flash; property: "opacity"; to: 1; duration: Motion.base }
                    PauseAnimation { duration: 300 }
                    NumberAnimation { target: flash; property: "opacity"; to: 0; duration: Motion.slow }
                }
            }
        }
    }
}
