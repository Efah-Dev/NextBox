import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Effects
import QtQuick.Shapes
import NextBox
import "../Format.js" as Format

// The tray menu (internal/app/traymenu.html in 2.7.0): status and the main
// switch, speed and traffic, the two capture modes, the routing mode, the
// subscriptions with their nodes, restart and quit. A window of a fixed
// size holds the card against the taskbar; the card grows away from it.
Window {
    id: pop
    signal showMain()
    signal quit()
    signal showPolicies()

    readonly property int margin: 12
    readonly property bool up: edge === "bottom"      // the card grows upwards
    property string edge: "bottom"
    property string view: "main"                      // "main" or "group"
    property double groupId: 0
    readonly property var group: Session.groups.find(g => g.id === groupId) || null
    property bool shown: false
    property double openedAt: 0
    property int openMs: -1                           // click to first frame, for the debug overlay

    width: 288 + 2 * margin
    height: 620
    color: "transparent"
    flags: Qt.Tool | Qt.FramelessWindowHint | Qt.WindowStaysOnTopHint | Qt.NoDropShadowWindowHint
    // A window of its own, not one owned by the main window (which a Window declared
    // inside another becomes): Windows keeps an owner right below the window it owns,
    // so opening the menu brought the main window to the front of whatever covered it.
    transientParent: null

    // ---- colours of the menu, from the tokens
    readonly property color hoverFill: Theme.dark ? Qt.rgba(1, 1, 1, 0.05) : Theme.fade(Theme.accent, 0.09)
    readonly property color soft: Theme.mix(Theme.accent, Theme.card, Theme.dark ? 0.18 : 0.12)
    readonly property color soft2: Theme.mix(Theme.accent, Theme.card, Theme.dark ? 0.28 : 0.22)
    readonly property color offFill: Theme.fade(Theme.text3, 0.16)
    readonly property color rule: Theme.line

    // at the point of the click on the icon, in screen pixels (-1, -1: where the pointer is)
    function open(clickX, clickY) {
        openedAt = Date.now()
        openMs = -1
        view = "main"
        groupScroll.contentY = 0   // (opened anew: from the first group, not where the last look left the list)
        if (!AppInfo.mock) Session.applyTheme()
        Session.loadTrayGroups()
        shown = false
        show()
        edge = TrayIcon.moveToClick(pop, clickX === undefined ? -1 : clickX, clickY === undefined ? -1 : clickY, margin)
        if (!pop.noFocus) TrayIcon.bringToFront(pop)
        raise()
        requestActivate()
        shown = true
    }
    function close() {
        if (!visible || !shown) return
        shown = false
        hideTimer.restart()
    }
    Timer { id: hideTimer; interval: Motion.leave + 10; onTriggered: pop.hide() }   // (when the card has faded)
    onActiveChanged: if (!active && !noFocus) close()
    // (for a test: the menu never takes the focus, as when Windows refuses it)
    readonly property bool noFocus: Qt.application.arguments.indexOf("--x-tray-nofocus") >= 0
    // when it was last closed: a click on the tray icon that closed it must not open it again
    property double closedAt: 0
    onVisibleChanged: { Session.trayOpen = visible; if (!visible) closedAt = Date.now() }
    // a click anywhere else closes it, whether or not Windows gave it the focus
    Timer { interval: 50; repeat: true; running: pop.visible && pop.shown; onTriggered: if (Date.now() - pop.openedAt > 250 && TrayIcon.pressedOutside(pop)) pop.close() }  // (not the click that opened it)
    onFrameSwapped: if (openMs < 0 && openedAt > 0) openMs = Date.now() - openedAt
    Shortcut { sequence: "Esc"; onActivated: pop.view !== "main" ? pop.view = "main" : pop.close() }

    // a click beside the card closes the menu; one on the card never does
    TapHandler {
        onTapped: (point) => {
            var p = point.position
            if (p.x < card.x || p.x > card.x + card.width || p.y < card.y || p.y > card.y + card.height) pop.close()
        }
    }

    component MenuSwitch: Item {
        id: sw
        property bool on: false
        property bool small: false
        width: small ? 28 : 34
        height: small ? 16 : 19
        Rectangle { anchors.fill: parent; radius: height / 2; color: sw.on ? Theme.accent : pop.offFill; Behavior on color { ColorAnimation { duration: Motion.base } } }
        Rectangle {
            y: 2
            x: sw.on ? parent.width - width - 2 : 2
            width: sw.small ? 12 : 15; height: width; radius: width / 2
            color: Theme.white
            Behavior on x { NumberAnimation { duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut } }
        }
    }

    component MenuItem: Item {
        id: item
        property string icon
        property string label
        property string sub
        property string flag
        property bool selected: false
        default property alias trailing: tail.data
        signal clicked()
        width: parent ? parent.width : 0
        height: sub ? 46 : 32
        HoverHandler { id: itemHover }
        TapHandler { id: itemTap; onTapped: item.clicked() }
        NextboxTint { radius: 7; color: pop.hoverFill; shown: itemHover.hovered && !item.selected }
        NextboxTint { radius: 7; color: pop.soft; shown: item.selected }
        NextboxTint { radius: 7; color: pop.soft; shown: itemTap.pressed && !item.selected; duration: Motion.press }
        Item {
            id: mark
            x: 9; width: 14; height: 14
            anchors.verticalCenter: parent.verticalCenter
            NextboxIcon { anchors.centerIn: parent; visible: item.icon; name: item.icon; size: 14; stroke: item.icon === "check" ? 2.8 : 2; color: item.selected ? Theme.accent : Theme.text3; Behavior on color { ColorAnimation { duration: Motion.fast } } }
        }
        Row {
            anchors { left: mark.right; leftMargin: 8; right: tail.left; rightMargin: 8; verticalCenter: parent.verticalCenter }
            spacing: 6
            NextboxFlag { visible: item.flag; code: item.flag; size: 13; anchors.verticalCenter: parent.verticalCenter }
            Column {
                width: parent.width - (item.flag ? 23 : 0)
                anchors.verticalCenter: parent.verticalCenter
                NextboxText { width: parent.width; text: item.label; font.weight: item.selected ? Font.Bold : Font.Medium }
                NextboxText { visible: item.sub; width: parent.width; text: item.sub; color: Theme.text3; font.pixelSize: 11 }
            }
        }
        Row {
            id: tail
            anchors { right: parent.right; rightMargin: 9; verticalCenter: parent.verticalCenter }
            spacing: 4
        }
    }
    component Hairline: Item {
        width: parent ? parent.width : 0; height: 9
        Rectangle { x: 6; y: 4; width: parent.width - 12; height: 1; color: pop.rule }
    }
    component CurrentTag: Rectangle {
        width: tagText.implicitWidth + 12; height: 16; radius: 8; color: pop.soft2
        anchors.verticalCenter: parent ? parent.verticalCenter : undefined
        NextboxText { id: tagText; anchors.centerIn: parent; text: I18n.t("当前"); color: Theme.accent; font.pixelSize: 10; font.weight: Font.Bold }
    }
    component Latency: NextboxText {
        property int ms
        anchors.verticalCenter: parent ? parent.verticalCenter : undefined
        text: ms > 0 ? ms + " ms" : ms < 0 ? "—" : ""
        color: ms < 0 ? Theme.bad : ms < 300 ? Theme.good : ms < 800 ? Theme.mid : Theme.bad
        font.family: Theme.mono; font.pixelSize: 11; font.weight: Theme.semiBold
    }

    Item {
        id: card
        x: pop.margin
        width: 288
        height: stage.height + 16
        y: pop.up ? pop.height - height : 0
        opacity: pop.shown ? 1 : 0
        transform: Translate { y: pop.shown ? 0 : (pop.up ? 6 : -6); Behavior on y { NumberAnimation { duration: pop.shown ? Motion.base : Motion.leave; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut } } }
        Behavior on opacity { NumberAnimation { duration: pop.shown ? Motion.fast : Motion.leave } }

        RectangularShadow { anchors.fill: face; radius: 10; offset.y: 3; blur: 10; color: Theme.dark ? Qt.rgba(0, 0, 0, 0.45) : Qt.rgba(17 / 255, 30 / 255, 52 / 255, 0.16) }
        Rectangle {
            id: face
            anchors.fill: parent
            radius: 10
            color: Theme.cardSolid
            border.width: 1
            border.color: Theme.dark ? Qt.rgba(1, 1, 1, 0.09) : Qt.rgba(17 / 255, 30 / 255, 52 / 255, 0.10)
        }

        // the card eases to the height of the page shown
        Item {
            id: stage
            x: 8; y: 8
            width: parent.width - 16
            height: pop.view === "main" ? mainView.height : groupView.height
            clip: true
            Behavior on height { enabled: pop.shown; NumberAnimation { duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut } }

            // ------------------------------------------------ the first page
            Column {
                id: mainView
                width: parent.width
                y: pop.up ? parent.height - height : 0
                readonly property bool here: pop.view === "main"
                opacity: here ? 1 : 0
                enabled: here
                transform: Translate { x: mainView.here ? 0 : -24; Behavior on x { NumberAnimation { duration: mainView.here ? Motion.base : Motion.fast; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut } } }
                Behavior on opacity { NumberAnimation { duration: mainView.here ? Motion.base : Motion.fast } }

                Item {
                    width: parent.width
                    height: Math.max(paw.side + 14, headText.height + 14)
                    Rectangle {
                        id: paw
                        // The tile and the lines beside it are one height: the first line starts at
                        // its top edge and the last ends at its bottom edge (it was 44 at the top,
                        // and three lines of text reached below it). A name on two lines makes the
                        // text taller; the tile then sits in the middle of it.
                        readonly property real side: 52
                        x: 4; y: headText.y + (headText.height - side) / 2; width: side; height: side; radius: 14
                        Accessible.role: Accessible.Button
                        Accessible.name: Session.running ? I18n.t("断开连接") : I18n.t("连接")
                        color: Theme.fade(pop.offFill, 0)
                        scale: pawTap.pressed ? 0.94 : 1
                        Behavior on scale { NumberAnimation { duration: pawTap.pressed ? Motion.press : Motion.fast } }
                        // (the grey of "not connected" goes as the colours come, and the other way round)
                        Rectangle {
                            anchors.fill: parent; radius: parent.radius
                            color: pop.offFill
                            opacity: Session.running ? 0 : 1
                            Behavior on opacity { NumberAnimation { duration: Motion.base } }
                        }
                        // Connected: a white tile with the paw in its own pink and a ring in the
                        // accent, the paw of the title bar and of the tray icon (3.1; it was a tile in
                        // the two accent colours with the paw tinted white, which came out grey).
                        Rectangle {
                            anchors.fill: parent; radius: parent.radius
                            color: Theme.white
                            opacity: Session.running || Session.busy ? 1 : 0
                            Behavior on opacity { NumberAnimation { duration: Motion.base } }
                        }
                        Rectangle {
                            anchors.fill: parent; radius: parent.radius
                            color: "transparent"
                            border.width: 2; border.color: Theme.accent
                            opacity: Session.running && !Session.busy ? 1 : 0
                            Behavior on opacity { NumberAnimation { duration: Motion.base } }
                        }
                        // while it connects or disconnects the ring is an arc that turns
                        Loader {
                            anchors.centerIn: parent
                            active: Session.busy
                            sourceComponent: Item {
                                width: paw.side + 6; height: width
                                Shape {
                                    anchors.fill: parent
                                    preferredRendererType: Theme.xNoCurve ? Shape.GeometryRenderer : Shape.CurveRenderer
                                    ShapePath {
                                        strokeColor: Theme.accent; strokeWidth: 2; fillColor: "transparent"; capStyle: ShapePath.RoundCap
                                        PathAngleArc { centerX: (paw.side + 6) / 2; centerY: centerX; radiusX: paw.side / 2 + 2; radiusY: radiusX; startAngle: 0; sweepAngle: 100 }
                                    }
                                }
                                RotationAnimator on rotation { from: 0; to: 360; duration: 900; loops: Animation.Infinite }
                            }
                        }
                        // (the paw as drawn, pink, over the white; grey while not connected)
                        Image {
                            id: pawImage
                            anchors.centerIn: parent
                            width: Math.round(paw.side * 0.62); height: width
                            sourceSize: Qt.size(64, 64); source: "qrc:/qt/qml/NextBox/assets/paw.svg"
                            opacity: Session.running || Session.busy ? (Session.busy ? 0.55 : 1) : 0
                            Behavior on opacity { NumberAnimation { duration: Motion.base } }
                        }
                        MultiEffect {
                            anchors.fill: pawImage; source: pawImage
                            saturation: -1
                            brightness: Theme.dark ? 0.1 : -0.15
                            opacity: Session.running || Session.busy ? 0 : 0.75
                            Behavior on opacity { NumberAnimation { duration: Motion.base } }
                        }
                        HoverHandler { cursorShape: Qt.PointingHandCursor }
                        TapHandler { id: pawTap; onTapped: Session.toggle() }
                    }
                    Column {
                        id: headText
                        anchors { left: paw.right; leftMargin: 10; right: parent.right; rightMargin: 6 }
                        y: Math.max(7, (parent.height - height) / 2)
                        // the lines are spread over the tile's height
                        readonly property real lines: headLine1.height + headLine2.height + (headLine3.visible ? headLine3.height : 0)
                        spacing: Math.max(1, Math.min(6, (paw.side - lines) / (headLine3.visible ? 2 : 1)))
                        NextboxText { id: headLine1; width: parent.width; text: Session.running ? I18n.t("已连接 · ") + Format.duration(Session.now - Session.startedAt) : I18n.t("未连接"); font.weight: Font.Bold; tabular: true }
                        // the node's name in full: two lines when it needs them
                        NextboxText {
                            id: headLine2
                            width: parent.width
                            readonly property var policy: Session.selectedPolicy !== 0 ? Session.policies.find(p => p.id === Session.selectedPolicy) : null
                            text: policy ? policy.name : Session.hasNode ? Session.node.name : I18n.t("未选择节点")
                            wrapMode: Text.Wrap; maximumLineCount: 2
                            font.pixelSize: 12; font.weight: Theme.semiBold
                        }
                        NextboxText {
                            id: headLine3
                            visible: text !== ""
                            width: parent.width
                            text: !Session.hasNode ? "" : [Session.node.type, Session.node.latency > 0 ? Session.node.latency + " ms" : "", Session.running && Session.exit && Session.exit.place ? I18n.t("落地 ") + Session.exit.place : ""].filter(x => x).join(" · ")
                            color: Theme.text3; font.pixelSize: 11
                        }
                    }
                }

                // speed and traffic, while connected
                Item {
                    visible: Session.running && (Session.trayShows("speed") || Session.trayShows("traffic"))
                    width: parent.width; height: meters.height + 8
                    Rectangle {
                        id: meters
                        x: 2; width: parent.width - 4; height: meterRows.height + 12; radius: 9; color: pop.offFill
                        Column {
                            id: meterRows
                            x: 8; y: 6; width: parent.width - 16; spacing: 2
                            Repeater {
                                model: [
                                    { k: I18n.t("实时速度"), part: "speed", down: Format.speed(Session.down), up: Format.speed(Session.up) },
                                    { k: I18n.t("本次流量"), part: "traffic", down: Format.bytes(Session.totalDown), up: Format.bytes(Session.totalUp) }
                                ].filter(m => Session.trayShows(m.part))
                                Item {
                                    required property var modelData
                                    width: parent.width; height: 18
                                    NextboxText { anchors.verticalCenter: parent.verticalCenter; text: modelData.k; color: Theme.text3; font.pixelSize: 11 }
                                    NextboxText { anchors { right: upText.left; rightMargin: 8; verticalCenter: parent.verticalCenter } width: 76; horizontalAlignment: Text.AlignRight; text: "↓ " + modelData.down; color: Theme.accent; font.family: Theme.mono; font.pixelSize: 11; font.weight: Theme.semiBold }
                                    NextboxText { id: upText; anchors { right: parent.right; verticalCenter: parent.verticalCenter } width: 76; horizontalAlignment: Text.AlignRight; text: "↑ " + modelData.up; color: Theme.chartUp; font.family: Theme.mono; font.pixelSize: 11; font.weight: Theme.semiBold }
                                }
                            }
                        }
                    }
                }

                // the two ways traffic is captured
                Item {
                    visible: Session.trayShows("quick")
                    width: parent.width; height: 40
                    Row {
                        x: 2; spacing: 6
                        Repeater {
                            // (what is on is read in the pill, not here: a model that changed with it made
                            // both pills anew at every click, and nothing in them could move)
                            model: [
                                { label: I18n.t("设为系统代理"), key: "sys" },
                                { label: I18n.t("TUN 模式"), key: "tun" }
                            ]
                            Rectangle {
                                id: pill
                                required property var modelData
                                readonly property bool on: modelData.key === "sys" ? Session.systemProxy : !!Session.quick.tun
                                // With the TUN on, the system proxy is not used: its pill is dimmed and says so
                                // under its name. What was chosen stays, and shows as usual when the TUN is off.
                                readonly property bool idle: modelData.key === "sys" && !!Session.quick.tun
                                width: (mainView.width - 10) / 2; height: 32; radius: 9
                                color: pop.offFill
                                NextboxTint { radius: 9; color: pop.soft2; shown: pill.on && !pill.idle; duration: Motion.base }
                                TapHandler { enabled: !pill.idle; onTapped: pill.modelData.key === "sys" ? Session.setSystemProxy(!Session.systemProxy) : Session.setQuick("tun", !Session.quick.tun) }
                                NextboxText { x: 9; y: pill.idle ? 3 : Math.round((parent.height - height) / 2); width: parent.width - 50; text: pill.modelData.label; font.pixelSize: 12; color: pill.on && !pill.idle ? Theme.accent : Theme.text; font.weight: pill.on && !pill.idle ? Font.Bold : Font.Medium; opacity: pill.idle ? 0.5 : 1; Behavior on color { ColorAnimation { duration: Motion.fast } } }
                                NextboxText { visible: pill.idle; x: 9; y: 18; width: parent.width - 50; text: I18n.t("TUN 模式下不用"); font.pixelSize: 10; color: Theme.text3 }
                                MenuSwitch { anchors { right: parent.right; rightMargin: 9; verticalCenter: parent.verticalCenter } small: true; on: pill.on; opacity: pill.idle ? 0.5 : 1 }
                            }
                        }
                    }
                }

                // the routing mode
                Item {
                    visible: Session.trayShows("mode")
                    width: parent.width; height: 38
                    Rectangle {
                        x: 2; width: parent.width - 4; height: 30; radius: 9; color: pop.offFill
                        // the thumb slides to the mode chosen (as the segmented control of the window does)
                        Rectangle {
                            readonly property int at: ["global", "rule", "direct"].indexOf(Session.routeMode)
                            x: 2 + Math.max(0, at) * ((mainView.width - 12) / 3 + 2); y: 2
                            width: (mainView.width - 12) / 3; height: 26; radius: 7
                            color: Theme.card
                            opacity: at >= 0 ? 1 : 0
                            Behavior on x { enabled: pop.shown; NumberAnimation { duration: Motion.spring; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeSpring } }
                        }
                        Row {
                            x: 2; y: 2; spacing: 2
                            Repeater {
                                model: [{ v: "global", label: I18n.t("全局") }, { v: "rule", label: I18n.t("规则") }, { v: "direct", label: I18n.t("直连") }]
                                Item {
                                    id: seg
                                    required property var modelData
                                    readonly property bool on: Session.routeMode === modelData.v
                                    width: (mainView.width - 12) / 3; height: 26
                                    TapHandler { onTapped: Session.setRouteMode(seg.modelData.v) }
                                    NextboxText { anchors.centerIn: parent; text: seg.modelData.label; font.pixelSize: 12; color: seg.on ? Theme.accent : Theme.text2; font.weight: seg.on ? Font.Bold : Font.Medium; Behavior on color { ColorAnimation { duration: Motion.fast } } }
                                }
                            }
                        }
                    }
                }

                // the routing scheme, where there is more than one to choose from
                // (they only matter in rule mode)
                Item {
                    id: schemeBlock
                    readonly property bool there: Session.trayShows("mode") && Session.routeMode === "rule" && Session.schemes.length > 1
                    visible: there
                    width: parent.width; height: there ? schemeRows.height + 26 : 0
                    NextboxText { x: 6; y: 4; text: I18n.t("分流方案"); color: Theme.text3; font.pixelSize: 11; font.weight: Font.Bold }
                    Flickable {
                        id: schemeRows
                        y: 22; width: parent.width
                        height: Math.min(schemeList.height, 4 * 26)
                        contentHeight: schemeList.height
                        clip: true
                        acceptedButtons: Qt.NoButton
                        boundsBehavior: Flickable.StopAtBounds
                        ScrollBar.vertical: NextboxScrollBar { room: 8 }
                        Column {
                            id: schemeList
                            width: parent.width
                            Repeater {
                                model: schemeBlock.there ? Session.schemes : []
                                Item {
                                    id: schemeRow
                                    required property var modelData
                                    readonly property bool on: !!modelData.active
                                    width: parent.width; height: 26
                                    HoverHandler { id: schemeHover }
                                    TapHandler { onTapped: Session.useScheme(schemeRow.modelData.id) }
                                    NextboxTint { radius: 6; color: pop.hoverFill; shown: schemeHover.hovered && !schemeRow.on }
                                    NextboxTint { radius: 6; color: pop.soft2; shown: schemeRow.on; duration: Motion.base }
                                    NextboxIcon { id: schemeIcon; x: 7; anchors.verticalCenter: parent.verticalCenter; name: "route"; size: 13; color: schemeRow.on ? Theme.accent : Theme.text3 }
                                    NextboxText {
                                        anchors { left: schemeIcon.right; leftMargin: 7; right: schemeFrom.left; rightMargin: 6; verticalCenter: parent.verticalCenter }
                                        text: schemeRow.modelData.name; font.pixelSize: 12
                                        color: schemeRow.on ? Theme.accent : Theme.text
                                        font.weight: schemeRow.on ? Font.Bold : Font.Medium
                                        Behavior on color { ColorAnimation { duration: Motion.fast } }
                                    }
                                    NextboxText {
                                        id: schemeFrom
                                        anchors { right: parent.right; rightMargin: 8; verticalCenter: parent.verticalCenter }
                                        text: schemeRow.modelData.from ? I18n.t("订阅") : ""
                                        color: Theme.text3; font.pixelSize: 11
                                    }
                                }
                            }
                        }
                    }
                }

                Hairline {}
                // the node list can be folded away
                Item {
                    id: foldTitle
                    width: parent.width; height: 26
                    HoverHandler { id: foldHover }
                    TapHandler { onTapped: Session.setTrayFolded(!Session.trayFolded) }
                    NextboxTint { radius: 6; color: pop.hoverFill; shown: foldHover.hovered }
                    NextboxIcon {
                        id: twist
                        x: 5; anchors.verticalCenter: parent.verticalCenter
                        name: "chevron"; size: 12; stroke: 2.4; color: Theme.text3
                        rotation: Session.trayFolded ? 0 : 90
                        Behavior on rotation { NumberAnimation { duration: Motion.fast } }
                    }
                    NextboxText {
                        anchors { left: twist.right; leftMargin: 4; verticalCenter: parent.verticalCenter }
                        text: I18n.t("节点") + (Session.trayFolded ? " · " + (Session.trayGroups.length + (Session.policyCount ? 1 : 0)) + I18n.t(" 个分组") : "")
                        color: foldHover.hovered ? Theme.text2 : Theme.text3
                        Behavior on color { ColorAnimation { duration: Motion.fast } }
                        font.pixelSize: 11; font.weight: Font.Bold
                    }
                }
                Item {
                    width: parent.width
                    height: Session.trayFolded ? 0 : groupScroll.height
                    opacity: Session.trayFolded ? 0 : 1
                    clip: true
                    Behavior on height { enabled: pop.shown; NumberAnimation { duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut } }
                    Behavior on opacity { enabled: pop.shown; NumberAnimation { duration: Session.trayFolded ? Motion.leave : Motion.fast } }
                    // 3.0.5: the menu is a window of a set height (620), and with many groups the
                    // ones further down, and everything under them, were cut off (2.x used the
                    // system's menu, which scrolls by itself). The list is as tall as its
                    // groups up to eight rows and a bit of the ninth, and scrolls beyond that.
                    Flickable {
                        id: groupScroll
                        width: parent.width
                        height: Math.min(groupList.height, 264 - Math.min(schemeBlock.height, 104))
                        contentHeight: groupList.height
                        clip: true
                        acceptedButtons: Qt.NoButton     // the wheel, the touchpad and the bar scroll
                        boundsBehavior: Flickable.StopAtBounds
                        ScrollBar.vertical: NextboxScrollBar { room: 8 }
                    Column {
                        id: groupList
                        width: parent.width
                        // 3.0.6: the nodes with a star first, a click away
                        Repeater {
                            model: Session.trayShows("nodes") ? Session.trayFavorites : []
                            MenuItem {
                                id: favItem
                                required property var modelData
                                selected: modelData.id === Session.selectedNode
                                flag: modelData.country
                                label: modelData.name
                                onClicked: Session.selectNode(modelData.id)
                                NextboxIcon { anchors.verticalCenter: parent.verticalCenter; name: "star"; size: 11; color: Theme.mid; fill: Theme.mid }
                                Latency { visible: Session.trayShows("latency"); ms: favItem.modelData.latency }
                            }
                        }
                        Hairline { visible: Session.trayShows("nodes") && Session.trayFavorites.length > 0 }
                        Repeater {
                            model: Session.trayShows("nodes") ? Session.trayGroups : []
                            MenuItem {
                                id: groupItem
                                required property var modelData
                                readonly property bool current: modelData.nodes.some(n => n.id === Session.selectedNode)
                                icon: "folder"; label: modelData.name; selected: current
                                onClicked: { pop.groupId = modelData.id; pop.view = "group" }
                                CurrentTag { visible: groupItem.current }
                                NextboxText { anchors.verticalCenter: parent.verticalCenter; text: groupItem.modelData.count; color: Theme.text3; font.pixelSize: 11 }
                                NextboxIcon { anchors.verticalCenter: parent.verticalCenter; name: "chevron"; size: 12; stroke: 2.4; color: Theme.text3 }
                            }
                        }
                        MenuItem {
                            visible: Session.policyCount > 0 && Session.trayShows("policies")
                            selected: Session.selectedPolicy !== 0
                            onClicked: { pop.close(); pop.showPolicies() }
                            icon: "layers"; label: I18n.t("分组代理")
                            NextboxText { anchors.verticalCenter: parent.verticalCenter; text: Session.policyCount; color: Theme.text3; font.pixelSize: 11 }
                            NextboxIcon { anchors.verticalCenter: parent.verticalCenter; name: "chevron"; size: 12; stroke: 2.4; color: Theme.text3 }
                        }
                    }
                    }
                }
                Hairline {}
                MenuItem { visible: Session.trayShows("restart"); icon: "refresh"; label: I18n.t("重启 NextBox"); onClicked: { pop.close(); Api.restart().catch(Session.fail) } }
                MenuItem {
                    icon: "power"; label: I18n.t("退出")
                    onClicked: Session.quit()
                    NextboxText { anchors.verticalCenter: parent.verticalCenter; text: "v" + AppInfo.version; color: Theme.text3; font.pixelSize: 11 }
                }
            }

            // ------------------------------------------------ a subscription's nodes
            Column {
                id: groupView
                width: parent.width
                y: pop.up ? parent.height - height : 0
                readonly property bool here: pop.view === "group"
                opacity: here ? 1 : 0
                enabled: here
                transform: Translate { x: groupView.here ? 0 : 24; Behavior on x { NumberAnimation { duration: groupView.here ? Motion.base : Motion.fast; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut } } }
                Behavior on opacity { NumberAnimation { duration: groupView.here ? Motion.base : Motion.fast } }

                Item {
                    width: parent.width; height: 34
                    Item {
                        id: back
                        x: 2; y: 2; width: 26; height: 26
                        HoverHandler { id: backHover }
                        TapHandler { onTapped: pop.view = "main" }
                        NextboxTint { radius: 7; color: pop.hoverFill; shown: backHover.hovered }
                        NextboxIcon { anchors.centerIn: parent; name: "chevron"; size: 15; stroke: 2.4; rotation: 180; color: backHover.hovered ? Theme.text : Theme.text2; Behavior on color { ColorAnimation { duration: Motion.fast } } }
                    }
                    NextboxText { anchors { left: back.right; leftMargin: 6; right: testBtn.left; rightMargin: 6; verticalCenter: back.verticalCenter } text: pop.group ? pop.group.name : ""; font.weight: Font.Bold }
                    Rectangle {
                        id: testBtn
                        anchors { right: parent.right; rightMargin: 2; verticalCenter: back.verticalCenter }
                        width: testRow.width + 18; height: 26; radius: 7
                        color: pop.offFill
                        NextboxTint { radius: 7; color: pop.soft2; shown: testHover.hovered || Session.testing }
                        HoverHandler { id: testHover }
                        TapHandler { onTapped: { if (Session.testing) Api.stopTest(); else if (pop.group) Session.testNodes(pop.group.nodes.map(n => n.id), false) } }
                        Row {
                            id: testRow
                            anchors.centerIn: parent; spacing: 5
                            NextboxIcon { name: "zap"; size: 13; stroke: 2.2; color: testLabel.color; anchors.verticalCenter: parent.verticalCenter }
                            NextboxText { id: testLabel; text: Session.testing ? I18n.t("停止") : I18n.t("测延迟"); font.pixelSize: 12; color: testHover.hovered ? Theme.accent : Theme.text2; Behavior on color { ColorAnimation { duration: Motion.fast } } }
                        }
                    }
                }
                Flickable {
                    width: parent.width
                    height: Math.min(nodeList.height, pop.height - 16 - 34)
                    contentHeight: nodeList.height
                    clip: true
                    acceptedButtons: Qt.NoButton
                    boundsBehavior: Flickable.StopAtBounds
                    ScrollBar.vertical: NextboxScrollBar { room: 8 }
                    Column {
                        id: nodeList
                        width: parent.width
                        Repeater {
                            model: pop.group ? pop.group.nodes : []
                            MenuItem {
                                id: nodeItem
                                required property var modelData
                                selected: modelData.id === Session.selectedNode
                                icon: selected ? "check" : ""
                                flag: modelData.country
                                label: modelData.name
                                onClicked: Session.selectNode(modelData.id)
                                Latency { visible: Session.trayShows("latency"); ms: nodeItem.modelData.latency }
                            }
                        }
                    }
                }
            }
        }
    }
}
