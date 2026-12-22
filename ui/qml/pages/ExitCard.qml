import QtQuick
import NextBox

// 落地与解锁: where the traffic of the node in use leaves, and which services
// it reaches. Two blocks: the exit (one panel: flag, node, address and
// network, a status light, reveal and copy) and the services (a grid of one
// line each: a light, the name, the result). The card adapts to the height
// it gets: a short one shows the services as one line and drops the footer.
NextboxCard {
    id: root
    glass: true
    title: I18n.t("落地与解锁")
    actions: [
        // when the services were last checked, and a button to check them again
        // (both stand on the title's line: NextboxCard places them)
        NextboxSwapText {
            visible: root.h > 126 && Session.hasNode
            value: root.pending ? I18n.t("检测中…") : Session.checkedShort
            tone: Theme.text3
            font.pixelSize: Theme.fsSmall
        },
        NextboxButton { visible: Session.hasNode; kind: "ghost"; small: true; icon: "refresh"; text: I18n.t("检测"); enabled: !Session.unlockBusy; spinning: root.pending; onClicked: Session.checkUnlock() }
    ]

    // ---- 检测 was pressed: until the answer is here every service waits (a
    // grey light, 检测中), and the button's icon turns. The core answers for
    // the node as a whole, so the results come together: each row's text is
    // exchanged and its light fades in, all at the same moment.
    // (The answer is two steps a moment apart: the check ends, then the node
    // is read again with its results. `pending` lasts until the second, or,
    // when a check failed and nothing new comes, a little after the first.)
    property bool pending: Session.unlockBusy
    Connections {
        target: Session
        function onUnlockBusyChanged() { if (Session.unlockBusy) { settle.stop(); root.pending = true } else settle.restart() }
        function onServicesChanged() { if (root.pending && !Session.unlockBusy) { settle.stop(); root.pending = false } }
    }
    Timer { id: settle; interval: 800; onTriggered: root.pending = false }

    readonly property real h: bodyHeight
    readonly property bool full: h > 126
    // a tall card has fewer columns and so more, taller rows: it is not left half empty
    readonly property int columns: width >= 430 ? (h > 300 ? 2 : 3) : (h > 420 ? 1 : 2)
    readonly property real gap: Math.max(10, Math.min(26, h * 0.07))
    readonly property real panelH: Math.max(48, Math.min(60, h * 0.16))
    readonly property real rowH: Math.max(22, Math.min(46, (h - panelH - gap) / Math.ceil(Math.max(1, Session.services.length) / columns) - 2))
    property bool reveal: false
    function masked(ip) { var p = ip.split("."); return p.length === 4 ? p[0] + "." + p[1] + ".•••." + p[3] : ip }

    readonly property bool waiting: Session.exit.checking || (!Session.exit.ip && !Session.exit.error)
    readonly property bool known: Session.running && !waiting && !Session.exit.error && Session.exit.failed !== "test"
    readonly property string address: !Session.running ? I18n.t("连接后检测落地 IP 和地区")
        : waiting ? I18n.t("检测中…") : Session.exit.failed === "test" ? I18n.t("节点连不上")
        : Session.exit.error ? I18n.t("落地未知") : reveal ? Session.exit.ip : masked(Session.exit.ip)
    readonly property string network: known ? [Session.exit.place, Session.exit.asn ? "AS" + Session.exit.asn + " " + Session.exit.org : ""].filter(x => x).join(" · ") : ""
    // (the line goes on showing what it said while it fades away)
    property string networkKept: network
    onNetworkChanged: if (network !== "") networkKept = network
    readonly property color light: !Session.running || waiting ? Theme.text3 : Session.exit.failed === "test" || Session.exit.latency < 0 ? Theme.bad
        : Session.exit.error || Session.exit.latency >= 300 ? Theme.mid : Theme.good
    // the result in a word: a service that works says where it thinks one is
    // ("US"), which the green light already says is good news
    function brief(s) { var i = s.text.indexOf(" · "); return s.kind === "good" && i >= 0 ? s.text.slice(i + 3) : s.text }
    function tone(kind) { return kind === "good" ? Theme.good : kind === "mid" ? Theme.mid : kind === "bad" ? Theme.bad : Theme.text3 }

    readonly property var noService: ({ name: "", text: "", kind: "none" })
    // The light of a service: grey while there is nothing to say (not checked,
    // being checked), and its colour over that, which only fades (a grey that
    // is half clear turning into a solid colour would pass through a dark one).
    component Light: Rectangle {
        id: light
        property color tint
        property bool lit: false
        width: 7; height: 7; radius: 3.5
        color: Theme.fade(Theme.text3, 0.45)
        NextboxTint { radius: light.radius; color: light.tint; shown: light.lit }
    }
    component Tool: NextboxPressable {
        id: tool
        property string icon
        property string tip
        width: 26; height: 26
        pressScale: 0.9
        Accessible.name: tip
        Rectangle { anchors.fill: parent; radius: 7; color: Theme.fade(Theme.text, tool.hovered ? (Theme.dark ? 0.10 : 0.07) : 0); Behavior on color { ColorAnimation { duration: Motion.fast } } }
        NextboxIcon { anchors.centerIn: parent; name: tool.icon; size: 14; color: tool.hovered ? Theme.accent : Theme.text3; Behavior on color { ColorAnimation { duration: Motion.fast } } }
    }

    Column {
        width: parent.width
        anchors.verticalCenter: parent.verticalCenter
        spacing: root.gap

        // ---- the exit
        Rectangle {
            id: exit
            width: parent.width
            height: root.panelH
            radius: Theme.radiusSm + 2
            color: Theme.fade(Theme.text, exitHover.hovered && Session.running ? (Theme.dark ? 0.075 : 0.05) : (Theme.dark ? 0.05 : 0.032))
            Behavior on color { ColorAnimation { duration: Motion.fast } }
            HoverHandler { id: exitHover }
            TapHandler { enabled: Session.running; onTapped: Session.refreshExit() }

            Item {
                id: mark
                x: 12
                width: 24; height: 24
                anchors.verticalCenter: parent.verticalCenter
                NextboxFlag { id: flag; anchors.centerIn: parent; code: Session.running && Session.exit.country ? Session.exit.country : Session.hasNode ? Session.node.country : ""; size: 22; visible: code !== "" }
                NextboxIcon { anchors.centerIn: parent; visible: !flag.visible; name: "nodes"; size: 18; color: Theme.text3 }
                // the status light, on the corner of the flag
                Rectangle {
                    visible: Session.running
                    x: 16; y: 15
                    width: 11; height: 11; radius: 5.5
                    color: Theme.cardSolid
                    Rectangle { anchors.centerIn: parent; width: 7; height: 7; radius: 3.5; color: root.light; Behavior on color { ColorAnimation { duration: Motion.base } } }
                }
            }
            Column {
                anchors { left: mark.right; leftMargin: 11; right: tools.left; rightMargin: 8; verticalCenter: parent.verticalCenter }
                spacing: 1
                NextboxText {
                    width: parent.width
                    text: Session.usedPolicy !== null ? (Session.hasNode ? Session.usedPolicy.name + " → " + Session.node.name : Session.usedPolicy.name)
                        : Session.hasNode ? Session.node.name : I18n.t("未选择节点")
                    color: Session.targetName !== "" ? Theme.text : Theme.text2
                    font.weight: Font.Bold
                }
                Row {
                    width: parent.width
                    spacing: 6
                    // checked again (a tap on the panel): 检测中… takes the address's place and the
                    // light turns grey; the answer is exchanged for it, and the network line fades in
                    NextboxSwapText {
                        id: addr
                        value: root.address
                        tone: root.known ? Theme.text2 : Theme.text3
                        font.family: Theme.monoFor(text); font.pixelSize: Theme.fsFaint
                        width: Math.min(implicitWidth, parent.width)
                    }
                    // place · AS number · operator; cut short, the whole of it shows while the pointer rests on it
                    NextboxText {
                        id: net
                        readonly property bool shown: root.network !== ""
                        visible: opacity > 0 && width > 30
                        opacity: shown ? 1 : 0
                        Behavior on opacity { NumberAnimation { duration: net.shown ? Motion.appear : Motion.leave; easing.type: net.shown ? Easing.OutCubic : Easing.InQuad } }
                        width: parent.width - addr.width - 6
                        text: root.networkKept
                        color: Theme.text3
                        font.pixelSize: Theme.fsFaint
                        HoverHandler { id: netHover }
                        NextboxTip { visible: netHover.hovered && net.truncated && net.shown; text: root.network; x: 0; y: net.height + 6 }   // (under the line: above it is the node's name)
                    }
                }
            }
            Row {
                id: tools
                opacity: root.known ? 1 : 0
                visible: opacity > 0
                Behavior on opacity { NumberAnimation { duration: root.known ? Motion.appear : Motion.leave } }
                anchors { right: parent.right; rightMargin: 8; verticalCenter: parent.verticalCenter }
                spacing: 2
                Tool { icon: root.reveal ? "eye-off" : "eye"; tip: root.reveal ? I18n.t("隐藏") : I18n.t("显示"); onClicked: root.reveal = !root.reveal }
                Tool { icon: "copy"; tip: I18n.t("复制"); onClicked: { AppInfo.setClipboardText(Session.exit.ip); Session.notice(I18n.t("已复制到剪贴板"), "success") } }
            }
        }

        // ---- the services
        Grid {
            visible: root.full
            width: parent.width
            columns: root.columns
            columnSpacing: 14
            rowSpacing: 2
            Repeater {
                // (by their number, each row reading its own service: the list is given anew
                // with every answer, and rows that were made again could not show a change)
                model: Session.services.length
                Item {
                    id: svc
                    required property int index
                    readonly property var modelData: Session.services[index] || root.noService
                    readonly property bool has: !root.pending && modelData.kind !== "none"
                    width: (parent.width - 14 * (root.columns - 1)) / root.columns
                    height: root.rowH
                    Light { id: dot; x: 2; anchors.verticalCenter: parent.verticalCenter; tint: root.tone(svc.modelData.kind); lit: svc.has }
                    NextboxText { anchors { left: dot.right; leftMargin: 9; right: result.left; rightMargin: 8; verticalCenter: parent.verticalCenter } text: svc.modelData.name }
                    NextboxSwapText {
                        id: result
                        anchors { right: parent.right; rightMargin: 2; verticalCenter: parent.verticalCenter }
                        width: Math.min(implicitWidth, parent.width * 0.5)
                        value: root.pending ? I18n.t("检测中") : root.brief(svc.modelData)
                        tone: root.pending ? Theme.text3 : root.tone(svc.modelData.kind)
                        font.pixelSize: Theme.fsSmall
                        // (the weight belongs to the text: it changes when the text does, not before)
                        onTextChanged: font.weight = svc.has ? Theme.semiBold : Font.Medium
                    }
                }
            }
        }
        // a short card: the services in one line, as many as fit whole
        Flow {
            visible: !root.full && root.h > 84
            width: parent.width
            height: 20
            spacing: 14
            clip: true
            Repeater {
                model: Session.services.length
                Row {
                    id: mini
                    required property int index
                    readonly property var modelData: Session.services[index] || root.noService
                    height: 20
                    spacing: 6
                    Light { anchors.verticalCenter: parent.verticalCenter; tint: root.tone(mini.modelData.kind); lit: !root.pending && mini.modelData.kind !== "none" }
                    NextboxText { text: mini.modelData.name; font.pixelSize: Theme.fsSmall; anchors.verticalCenter: parent.verticalCenter }
                }
            }
        }
    }
}
