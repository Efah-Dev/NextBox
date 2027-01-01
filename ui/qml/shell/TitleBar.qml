import QtQuick
import NextBox

// The title bar: brand and status dot, the page tabs with a white indicator
// that springs to the open page, and the window buttons. Dragging it moves
// the window; a double click maximises.
Rectangle {
    id: root
    required property Window window
    property string page
    signal chosen(string page)

    readonly property var tabs: [
        { id: "home", label: I18n.t("启动"), icon: "home" },
        { id: "nodes", label: I18n.t("节点"), icon: "nodes" },
        { id: "route", label: I18n.t("分流"), icon: "route" },
        { id: "connections", label: I18n.t("连接"), icon: "connections" },
        { id: "logs", label: I18n.t("日志"), icon: "logs" },
        { id: "settings", label: I18n.t("设置"), icon: "settings" }
    ]
    function indexOf(id) { return tabs.findIndex(t => t.id === id) }
    // tells each tab whether it is the open one
    function mark() { for (var i = 0; i < tabRep.count; i++) { var t = tabRep.itemAt(i); if (t) t.isOpen = tabs[i].id === page } }
    onPageChanged: mark()

    height: Theme.titleBar
    z: 10
    gradient: Gradient {
        orientation: Gradient.Horizontal
        // over a background picture the bar is tinted glass: the picture shows through
        GradientStop { position: 0; color: Theme.fade(Theme.accent, root.solid) }
        GradientStop { position: 1; color: Theme.fade(Theme.accent2, root.solid) }
    }
    // (Not with Mica: Windows draws its own caption buttons in the frame behind
    // the window's top right corner, and they would show through the bar.)
    readonly property real solid: Theme.hasBackground && Theme.glassOn ? 0.6 : 1

    DragHandler {
        target: null
        grabPermissions: PointerHandler.CanTakeOverFromAnything
        onActiveChanged: if (active) root.window.startSystemMove()
    }
    TapHandler {
        onDoubleTapped: root.window.visibility === Window.Maximized ? root.window.showNormal() : root.window.showMaximized()
    }

    Row {
        id: brand
        x: 12
        anchors.verticalCenter: parent.verticalCenter
        spacing: 9
        Rectangle {
            width: 30; height: 30; radius: 9; color: Theme.white
            anchors.verticalCenter: parent.verticalCenter
            Image { anchors.centerIn: parent; width: 22; height: 22; sourceSize: Qt.size(44, 44); source: "qrc:/qt/qml/NextBox/assets/paw.svg" }
        }
        NextboxText {
            anchors.verticalCenter: parent.verticalCenter
            text: "NextBox"; color: Theme.white
            font.pixelSize: 16; font.weight: Font.ExtraBold
        }
        Item {
            width: 8; height: 8
            anchors.verticalCenter: parent.verticalCenter
            readonly property color on: Session.proxyMode === "tun" ? "#ff6b6b" : "#6dffb0"
            Rectangle {
                anchors.centerIn: parent; width: 14; height: 14; radius: 7; color: Theme.fade(parent.on, 0.25)
                // (with the dot it surrounds)
                opacity: Session.running ? 1 : 0
                visible: opacity > 0
                Behavior on opacity { NumberAnimation { duration: Motion.slow } }
            }
            Rectangle {
                anchors.fill: parent; radius: 4
                color: Session.running ? parent.on : Qt.rgba(1, 1, 1, 0.35)
                Behavior on color { ColorAnimation { duration: Motion.slow } }
            }
        }
    }

    Item {
        id: nav
        // In the middle of the bar, as long as there is room for it there; in a
        // narrow window it moves aside, between the name and the buttons. Where
        // the tabs with their names do not fit even so (six tabs in English, at the
        // smallest width), they are icons alone and say their names when pointed at.
        readonly property real from: brand.x + brand.width + 14
        readonly property real to: (updPill.visible ? updPill.x : winButtons.x) - 14
        // what the tabs need with their names (each tab's own measure, see wide)
        property real wide: 0
        function measure() { var w = 0; for (var i = 0; i < tabRep.count; i++) { var t = tabRep.itemAt(i); if (t) w += t.wide + (i ? tabRow.spacing : 0) } wide = w }
        readonly property bool iconsOnly: wide + 8 > to - from
        // (told to each tab, as mark() tells it whether it is the open one: see isOpen)
        function tell() { for (var i = 0; i < tabRep.count; i++) { var t = tabRep.itemAt(i); if (t) t.iconOnly = iconsOnly } }
        onIconsOnlyChanged: tell()
        x: Math.round(Math.max(from + 4, Math.min((parent.width - width) / 2, to - 4 - width)))
        y: Math.round((parent.height - height) / 2)
        width: tabRow.width
        height: 32
        // the tabs lie in a capsule of glass
        Rectangle {
            anchors { fill: parent; margins: -4 }
            radius: height / 2
            color: Qt.rgba(1, 1, 1, 0.14)
            border.width: 1
            border.color: Qt.rgba(1, 1, 1, 0.30)
        }
        Rectangle {
            id: pill
            readonly property Item target: tabRep.count ? tabRep.itemAt(Math.max(0, root.indexOf(root.page))) : null
            x: target ? target.x : 0
            width: target ? target.width : 0
            height: 32
            radius: 16
            color: Theme.white
            Rectangle { z: -1; anchors.fill: parent; anchors.topMargin: 2; anchors.bottomMargin: -2; radius: 16; color: Qt.rgba(0, 0, 0, 0.08) }
            Behavior on x { enabled: nav.ready; NumberAnimation { duration: Motion.spring; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeSpring } }
            Behavior on width { enabled: nav.ready; NumberAnimation { duration: Motion.spring; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeSpring } }
        }
        property bool ready: false
        Component.onCompleted: Qt.callLater(() => nav.ready = true)
        Row {
            id: tabRow
            spacing: 4
            Repeater {
                id: tabRep
                onItemAdded: (index, item) => { item.isOpen = root.tabs[index].id === root.page; item.iconOnly = nav.iconsOnly; item.wideChanged.connect(nav.measure); nav.measure() }
                onItemRemoved: nav.measure()
                model: root.tabs
                NextboxPressable {
                    id: tab
                    required property var modelData
                    // set by mark() below, not bound here: bound to the page through an id
                    // of this file, it failed while the tab was being made ("nav is
                    // undefined") and no tab was the open one
                    property bool isOpen: false
                    // its icon alone (set from outside, like isOpen), and what it needs with its name
                    property bool iconOnly: false
                    readonly property real wide: 16 + 6 + Math.ceil(label.implicitWidth) + 32
                    width: iconOnly ? 44 : tabContent.width + 32
                    height: 32
                    pressScale: 0.95
                    Accessible.role: Accessible.PageTab
                    Accessible.name: modelData.label
                    onClicked: root.chosen(modelData.id)
                    Rectangle {
                        anchors.fill: parent; radius: 16
                        color: Qt.rgba(1, 1, 1, tab.hovered && !tab.isOpen ? 0.16 : 0)
                        Behavior on color { ColorAnimation { duration: Motion.fast } }
                    }
                    Row {
                        id: tabContent
                        anchors.centerIn: parent
                        spacing: 6
                        NextboxIcon { name: tab.modelData.icon; size: 16; color: label.color; anchors.verticalCenter: parent.verticalCenter }
                        NextboxText {
                            id: label
                            visible: !tab.iconOnly
                            text: tab.modelData.label
                            color: tab.isOpen ? Theme.tabActive : Qt.rgba(1, 1, 1, 0.92)
                            font.weight: Font.Bold
                            anchors.verticalCenter: parent.verticalCenter
                            Behavior on color { ColorAnimation { duration: Motion.base } }
                        }
                    }
                    // (made only where the names are not shown)
                    Loader { active: tab.iconOnly; sourceComponent: NextboxTip { visible: tab.hovered; text: tab.modelData.label; y: tab.height + 10 } }
                }
            }
        }
    }

    // a new version: offered, being downloaded (with how far), or ready to install; a click opens the update dialog
    NextboxPressable {
        id: updPill
        readonly property string phase: Session.updateState.phase || ""
        readonly property int percent: Session.updateState.total > 0 ? Math.round((Session.updateState.done || 0) / Session.updateState.total * 100) : 0
        // (it fades in and out: a NextboxPressable eases its opacity)
        opacity: phase === "downloading" || phase === "ready" || (!!Session.updateInfo && !!Session.updateInfo.latest) ? 1 : 0
        visible: opacity > 0
        anchors { right: winButtons.left; rightMargin: 8; verticalCenter: parent.verticalCenter }
        width: pillRow.implicitWidth + 20; height: 26
        activeFocusOnTab: false
        Accessible.name: I18n.t("更新 NextBox")
        onClicked: Session.updateWanted()
        Rectangle {
            anchors.fill: parent; radius: 13
            color: Qt.rgba(1, 1, 1, updPill.hovered ? 0.30 : 0.20)
            Behavior on color { ColorAnimation { duration: Motion.fast } }
            border.width: 1
            border.color: Qt.rgba(1, 1, 1, 0.35)
            clip: true
            // how far the download is
            Rectangle { visible: updPill.phase === "downloading"; anchors.bottom: parent.bottom; x: 0; width: parent.width * updPill.percent / 100; height: 2; color: Theme.white; Behavior on width { NumberAnimation { duration: Motion.base } } }
        }
        Row {
            id: pillRow
            anchors.centerIn: parent
            spacing: 5
            NextboxIcon { anchors.verticalCenter: parent.verticalCenter; name: updPill.phase === "ready" ? "refresh" : "download"; size: 13; color: Theme.white }
            NextboxText {
                text: updPill.phase === "downloading" ? (Session.updateState.total > 0 ? updPill.percent + "%" : I18n.t("下载中")) : updPill.phase === "ready" ? I18n.t("重启更新") : Session.updateInfo ? I18n.tf("新版本 {0}", Session.updateInfo.latest) : ""
                color: Theme.white; font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold
            }
        }
    }
    Row {
        id: winButtons
        anchors { right: parent.right; rightMargin: 6; verticalCenter: parent.verticalCenter }
        Repeater {
            model: [
                { icon: "minus", size: 16, name: I18n.t("最小化") },
                { icon: "maximize", size: 14, name: I18n.t("最大化") },
                { icon: "close", size: 16, name: I18n.t("关闭") }
            ]
            NextboxPressable {
                id: wb
                required property var modelData
                required property int index
                width: 40; height: 34
                pressScale: 1
                activeFocusOnTab: false
                Accessible.name: modelData.name
                onClicked: index === 0 ? root.window.showMinimized()
                         : index === 1 ? (root.window.visibility === Window.Maximized ? root.window.showNormal() : root.window.showMaximized())
                         : root.window.close()
                // the maximise button is hit-tested by Windows (snap layouts):
                // its hover comes from the frame, and so does its click
                readonly property bool over: index === 1 ? WindowFrame.maxHovered : hovered
                function report() {
                    if (index !== 1) return
                    var p = mapToItem(null, 0, 0)
                    WindowFrame.setMaxButton(p.x, p.y, width, height)
                }
                Component.onCompleted: report()
                Connections { target: root; function onWidthChanged() { wb.report() } }
                // (layers that fade: from "transparent", which is black, the red came by way of a dark one)
                NextboxTint { radius: 6; color: wb.index === 2 ? Theme.bad : Qt.rgba(1, 1, 1, 0.18); shown: wb.over }
                NextboxTint { radius: 6; color: Qt.rgba(1, 1, 1, 0.12); shown: wb.over && wb.index === 1 && WindowFrame.maxPressed; duration: Motion.press }
                NextboxIcon { anchors.centerIn: parent; name: wb.modelData.icon; size: wb.modelData.size; color: Theme.white }
            }
        }
    }
}
