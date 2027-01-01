import QtQuick
import NextBox
import "../Format.js" as Format

// The home page's side panel: the node in use, the routing mode, the quick
// switches, and the connect button at the bottom.
Rectangle {
    id: root
    signal openPage(string page)
    color: Theme.panel
    width: Theme.sideWidth

    Rectangle { anchors.right: parent.right; width: 1; height: parent.height; color: Theme.cardBorder }

    component SectionTitle: NextboxText {
        color: Theme.text3
        font.pixelSize: Theme.fsSmall
        font.weight: Theme.semiBold
        bottomPadding: 8
    }

    Column {
        id: col
        x: 16; y: 16
        width: parent.width - 32
        spacing: 16

        Column {
            width: parent.width
            SectionTitle { text: I18n.t("当前节点") }
            Item {
                id: hero
                width: parent.width
                height: heroCol.height + 28
                HoverHandler { id: heroHover }
                TapHandler { onTapped: root.openPage("nodes") }
                Rectangle {
                    anchors.fill: parent
                    radius: Theme.radius
                    color: Theme.card
                    border.width: 1
                    border.color: heroHover.hovered ? Theme.accentLine : Theme.cardBorder
                    Behavior on border.color { ColorAnimation { duration: Motion.base } }
                }
                Column {
                    id: heroCol
                    x: 14; y: 14
                    width: parent.width - 48
                    spacing: 6
                    Row {
                        spacing: 8
                        NextboxBadge { visible: Session.usedPolicy !== null; text: I18n.t("分组代理") }
                        NextboxBadge { visible: Session.hasNode && Session.usedPolicy === null; text: Session.node.type }
                        NextboxText {
                            anchors.verticalCenter: parent.verticalCenter
                            visible: Session.hasNode
                            text: Format.latency(Session.node.latency)
                            color: Theme.latencyColor(Session.node.latency)
                            font.family: Theme.mono; font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold
                        }
                    }
                    Row {
                        width: parent.width
                        spacing: 7
                        NextboxFlag { id: heroFlag; visible: Session.hasNode && Session.usedPolicy === null; code: Session.node.country; size: 18; anchors.verticalCenter: parent.verticalCenter }
                        NextboxText {
                            width: parent.width - (heroFlag.visible ? heroFlag.width + 7 : 0)
                            text: Session.targetName !== "" ? Session.targetName : I18n.t("尚未选择节点")
                            color: Session.targetName !== "" ? Theme.text : Theme.text2
                            font.pixelSize: Theme.fsHero; font.weight: Font.Bold
                        }
                    }
                    NextboxText {
                        width: parent.width
                        text: Session.usedPolicy !== null ? (Session.hasNode ? "→ " + Session.node.name : Session.usedPolicy.nodes.length + I18n.t(" 个节点"))
                            : Session.hasNode ? (Session.settings.hideServer ? Session.node.type : Session.node.server) : I18n.t("点击这里去选择一个节点")
                        color: Theme.text3
                        font.family: Theme.monoFor(text); font.pixelSize: Theme.fsFaint
                    }
                }
                NextboxIcon { anchors { right: parent.right; rightMargin: 12; verticalCenter: parent.verticalCenter } name: "chevron"; size: 16; color: Theme.text3 }
            }
        }

        Column {
            width: parent.width
            SectionTitle { text: I18n.t("路由模式") }
            NextboxSegmented {
                width: parent.width
                value: Session.routeMode
                options: [{ value: "global", label: I18n.t("全局代理") }, { value: "rule", label: I18n.t("规则分流") }, { value: "direct", label: I18n.t("全部直连") }]
                onChosen: v => Session.setRouteMode(v)
            }
            Item {
                width: parent.width
                height: 24
                Row {
                    y: 6
                    spacing: 2
                    NextboxText {
                        id: hint
                        text: Session.routeMode === "rule" ? I18n.t("按自定义规则分流") : Session.routeMode === "global" ? I18n.t("全部流量走代理") : I18n.t("不使用代理")
                        color: hintHover.hovered && Session.routeMode === "rule" ? Theme.accent : Theme.text3
                        Behavior on color { ColorAnimation { duration: Motion.fast } }
                        font.pixelSize: 12
                    }
                    NextboxIcon { visible: Session.routeMode === "rule"; name: "chevron"; size: 11; color: hint.color; anchors.verticalCenter: parent.verticalCenter }
                    HoverHandler { id: hintHover }
                    TapHandler { enabled: Session.routeMode === "rule"; onTapped: root.openPage("route") }
                }
            }
        }

        Column {
            id: quickSection
            width: parent.width
            // (3.1.1) six rows since 系统代理 came: in a window too low for them above the
            // connect button, 记录日志到文件 gives way (it stays in 设置 → 日志)
            readonly property bool roomy: col.y + y + quickCard.y + 6 * 36 + 2 + 12 <= launch.y
            SectionTitle { text: I18n.t("快捷设置") }
            Rectangle {
                id: quickCard
                width: parent.width
                height: quickRows.height + 2
                radius: Theme.radius
                color: Theme.card
                border.width: 1; border.color: Theme.cardBorder
            Column {
                id: quickRows
                x: 1; y: 1
                width: parent.width - 2
                Repeater {
                    id: quickRep
                    model: [
                        { key: "tun", label: I18n.t("TUN 模式"), icon: "tun" },
                        // (3.1.1) the switch of 设置 → 端口与系统代理, here as well
                        { key: "systemProxy", label: I18n.t("系统代理"), icon: "swap" },
                        { key: "allowLan", label: I18n.t("允许局域网连接", "quick"), icon: "nodes" },
                        { key: "blockAds", label: I18n.t("屏蔽广告"), icon: "shield" },
                        { key: "autoStart", label: I18n.t("开机自启"), icon: "power" },
                        { key: "logToFile", label: I18n.t("记录日志到文件"), icon: "logs" }
                    ].filter(r => quickSection.roomy || r.key !== "logToFile")
                    Item {
                        id: row
                        required property var modelData
                        required property int index
                        readonly property bool on: modelData.key === "systemProxy" ? Session.systemProxy : !!Session.quick[modelData.key]
                        function set(v) { if (modelData.key === "systemProxy") Session.setSystemProxy(v); else Session.setQuick(modelData.key, v) }
                        // With the TUN on, the system proxy is not used: its row is dimmed and says so.
                        // What was chosen stays as it is, and shows again as usual when the TUN is off.
                        readonly property bool idle: modelData.key === "systemProxy" && !!Session.quick.tun
                        readonly property Item toggle: sw
                        width: parent.width
                        height: 36
                        HoverHandler { id: rowHover }
                        Rectangle { visible: row.index > 0; x: 12; width: parent.width - 24; height: 1; color: Theme.line }
                        TapHandler { enabled: !row.idle; onTapped: row.set(!row.on) }
                        Rectangle { anchors.fill: parent; radius: Theme.radiusSm; color: rowHover.hovered && !row.idle ? Theme.hover : Theme.fade(Theme.hover, 0); Behavior on color { ColorAnimation { duration: Motion.fast } } }
                        NextboxIcon { id: rowIcon; x: 12; anchors.verticalCenter: parent.verticalCenter; name: row.modelData.icon; size: 16; color: Theme.text2; opacity: row.idle ? 0.5 : 1; Behavior on opacity { NumberAnimation { duration: Motion.fast } } }
                        // (the hint under the name: beside it there is no room for both)
                        Column {
                            anchors { left: rowIcon.right; leftMargin: 8; right: sw.left; rightMargin: 8; verticalCenter: parent.verticalCenter }
                            NextboxText {
                                width: parent.width
                                text: row.modelData.label
                                opacity: row.idle ? 0.5 : 1
                                Behavior on opacity { NumberAnimation { duration: Motion.fast } }
                            }
                            NextboxText { visible: row.idle; width: parent.width; text: I18n.t("TUN 模式下不用"); color: Theme.text3; font.pixelSize: 10 }
                        }
                        // the TUN cannot start without the service or administrator rights: said here, with the way out
                        NextboxIcon {
                            visible: row.modelData.key === "tun" && !Session.elevated && !Session.serviceReady && !AppInfo.mock
                            anchors { right: sw.left; rightMargin: 8; verticalCenter: parent.verticalCenter }
                            name: "admin"; size: 15; color: adminHover.hovered ? Theme.accent : Theme.mid
                            Behavior on color { ColorAnimation { duration: Motion.fast } }
                            Accessible.role: Accessible.Button; Accessible.name: I18n.t("TUN 模式需要管理员权限")
                            HoverHandler { id: adminHover; cursorShape: Qt.PointingHandCursor }
                            TapHandler { onTapped: { Session.settingsSection = "tun"; Session.goPage("settings") } }
                        }
                        NextboxSwitch {
                            id: sw
                            anchors { right: parent.right; rightMargin: 12; verticalCenter: parent.verticalCenter }
                            checked: row.on
                            enabled: !row.idle
                            Accessible.name: row.modelData.label
                            Accessible.description: row.idle ? I18n.t("TUN 模式下不用") : ""
                            onToggled: on => row.set(on)
                        }
                    }
                }
            }
            }
        }
    }

    // for the probes: where in the window the switch of a quick setting is, and whether it is on
    function probeSwitch(key) {
        for (var i = 0; i < quickRep.count; i++) {
            var r = quickRep.itemAt(i)
            if (r && r.modelData.key === key) { var p = r.toggle.mapToItem(null, r.toggle.width / 2, r.toggle.height / 2); return { x: p.x, y: p.y, on: r.toggle.checked } }
        }
        return null
    }

    // the connect button
    NextboxPressable {
        id: launch
        anchors { left: parent.left; right: parent.right; bottom: parent.bottom; margins: 16 }
        height: 68
        pressScale: 0.98
        enabled: !Session.busy
        opacity: 1
        Accessible.name: main.value
        onClicked: Session.toggle()

        // The two faces of the button (to connect: the colours; connected: an
        // outline) fade into each other.
        Rectangle {
            anchors.fill: parent
            radius: Theme.radius
            gradient: Gradient {
                orientation: Gradient.Horizontal
                GradientStop { position: 0; color: Theme.accent }
                GradientStop { position: 1; color: Theme.launch2 }
            }
            opacity: Session.running ? 0 : Session.busy ? 0.8 : 1
            visible: opacity > 0
            Behavior on opacity { NumberAnimation { duration: Motion.base; easing.type: Easing.OutCubic } }
        }
        Rectangle {
            anchors.fill: parent
            radius: Theme.radius
            color: Theme.card
            border.width: 1.5
            border.color: Theme.accent
            opacity: Session.running ? 1 : 0
            visible: opacity > 0
            Behavior on opacity { NumberAnimation { duration: Motion.base; easing.type: Easing.OutCubic } }
        }
        // the sheen that crosses the button when the pointer comes over it
        Item {
            anchors.fill: parent
            clip: true
            Rectangle {
                id: sheen
                width: parent.width * 0.4
                height: parent.height * 2
                y: -parent.height / 2
                rotation: 20
                // once across when the pointer arrives; it does not come back when the pointer leaves
                x: -width * 1.4
                gradient: Gradient {
                    orientation: Gradient.Horizontal
                    GradientStop { position: 0; color: Qt.rgba(1, 1, 1, 0) }
                    GradientStop { position: 0.5; color: Qt.rgba(1, 1, 1, 0.22) }
                    GradientStop { position: 1; color: Qt.rgba(1, 1, 1, 0) }
                }
                NumberAnimation { id: sweep; target: sheen; property: "x"; from: -sheen.width * 1.4; to: launch.width * 1.1; duration: Motion.spring; easing.type: Easing.OutQuad }
                Connections { target: launch; function onHoveredChanged() { if (launch.hovered && !Motion.reduced) sweep.restart() } }
            }
        }
        Column {
            anchors.centerIn: parent
            spacing: 3
            NextboxSwapText {
                id: main
                anchors.horizontalCenter: parent.horizontalCenter
                value: Session.busy ? I18n.t("请稍候") : Session.running ? I18n.t("断开连接") : I18n.t("连接", "action")
                tone: Session.running ? Theme.accent : Theme.white
                font.pixelSize: Theme.fsLaunch; font.weight: Font.Bold; font.letterSpacing: 2
                leftPadding: 2.2
            }
            NextboxText {
                anchors.horizontalCenter: parent.horizontalCenter
                width: Math.min(implicitWidth, launch.width * 0.9)
                text: Session.running ? (Session.proxyMode === "tun" ? I18n.t("TUN 模式") : Session.proxyMode === "system" ? I18n.t("系统代理") : I18n.t("仅本地端口")) + I18n.t(" · 已运行 ") + Format.duration(Session.now - Session.startedAt)
                    : Session.targetName !== "" ? Session.targetName : Session.routeMode === "direct" ? I18n.t("直连模式") : I18n.t("请先选择节点")
                color: Session.running ? Theme.accent : Theme.white
                Behavior on color { ColorAnimation { duration: Motion.base } }
                opacity: 0.85
                font.pixelSize: Theme.fsSmall
                tabular: true
            }
        }
    }

    // 已切换到规则分流: shown once, over the quick settings below the mode switch
    Rectangle {
        id: tip
        // it comes up a little larger than it rests, and fades away
        opacity: Session.ruleTip ? 1 : 0
        visible: opacity > 0
        scale: Session.ruleTip ? 1 : 0.96
        transformOrigin: Item.Top
        Behavior on opacity { NumberAnimation { duration: Session.ruleTip ? Motion.appear : Motion.leave; easing.type: Session.ruleTip ? Easing.OutCubic : Easing.InQuad } }
        Behavior on scale { NumberAnimation { duration: Session.ruleTip ? Motion.arrive : Motion.leave; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeArrive } }
        z: 30
        x: 16; y: 292
        width: parent.width - 32
        height: tipColumn.height + 24
        radius: Theme.radius
        color: Theme.cardSolid
        border.width: 1
        border.color: Theme.accentLine
        Column {
            id: tipColumn
            x: 12; y: 12
            width: parent.width - 24
            spacing: 6
            NextboxText { text: I18n.t("已切换到规则分流"); font.weight: Font.Bold }
            NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text2; font.pixelSize: Theme.fsSmall; lineHeight: 1.35; text: I18n.t("默认绕过中国大陆的网站和 IP，其余走代理，无需配置。有其他需求可以自己添加规则。") }
            Row {
                anchors.right: parent.right
                spacing: 6
                NextboxButton { kind: "ghost"; small: true; text: I18n.t("知道了"); onClicked: Session.ruleTip = false }
                NextboxButton { kind: "primary"; small: true; text: I18n.t("添加规则"); onClicked: { Session.ruleTip = false; root.openPage("route") } }
            }
        }
    }
}
