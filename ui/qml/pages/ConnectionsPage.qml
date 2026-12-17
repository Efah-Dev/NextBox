import QtQuick
import QtQuick.Controls.Basic
import NextBox
import "../Format.js" as Format

// 连接: what is open through the core right now: where to, which program,
// the routing step it matched and where it leaves, speed, traffic and age.
Item {
    id: root
    property bool entrance: true
    property string query: ""
    property string sortBy: "start"      // start, down, speed

    // a rule made from a connection goes before the mainland China bypass, as on the rules page
    function addRule(kind, value, target) {
        var list = JSON.parse(JSON.stringify(Session.settings.rules || []))
        var cn = list.findIndex(r => r.kind === "scene" && r.values[0] === "cn")
        list.splice(cn < 0 ? list.length : cn, 0, { kind: kind, values: [value], target: target })
        Session.patch({ rules: list })
        Session.notice(I18n.t("已新建规则：") + value + " → " + ({ proxy: I18n.t("当前节点"), direct: I18n.t("直连"), block: I18n.t("拦截") })[target], "success")
    }
    function ruleFor(conn, target) {
        var host = conn.host.replace(/:\d+$/, "")
        var isIP = /^[\d.]+$/.test(host) || host.indexOf(":") >= 0
        if (isIP) { addRule("cidr", host, target); return }
        Api.rootDomain(host).then(root_ => addRule("suffix", root_ || host, target), function () { addRule("suffix", host, target) })
    }

    readonly property var rows: {
        var q = query.trim().toLowerCase(), list = Session.connList
        if (q) list = list.filter(c => (c.host + " " + c.process + " " + c.step + " " + c.exit).toLowerCase().indexOf(q) >= 0)
        list = list.slice()
        if (sortBy === "down") list.sort((a, b) => b.up + b.down - (a.up + a.down))
        else if (sortBy === "speed") list.sort((a, b) => b.upSpeed + b.downSpeed - (a.upSpeed + a.downSpeed))
        else list.sort((a, b) => b.start - a.start)
        return list
    }

    Item {
        anchors { fill: parent; leftMargin: 20; rightMargin: 20; topMargin: 18; bottomMargin: 16 }

        Item {
            id: bar
            width: parent.width
            height: Theme.control
            Row {
                anchors.verticalCenter: parent.verticalCenter
                spacing: 10
                NextboxText { text: Session.connections; font.pixelSize: 16; font.weight: Font.Bold; anchors.verticalCenter: parent.verticalCenter; tabular: true }
                NextboxText { text: I18n.t("个连接"); color: Theme.text3; font.pixelSize: Theme.fsSmall; anchors.verticalCenter: parent.verticalCenter }
                Rectangle { width: 1; height: 14; color: Theme.line; anchors.verticalCenter: parent.verticalCenter }
                NextboxText { text: "↓ " + Format.bytes(Session.totalDown); color: Theme.accent; font.family: Theme.mono; font.pixelSize: Theme.fsSmall; font.weight: Font.DemiBold; anchors.verticalCenter: parent.verticalCenter }
                NextboxText { text: "↑ " + Format.bytes(Session.totalUp); color: Theme.chartUp; font.family: Theme.mono; font.pixelSize: Theme.fsSmall; font.weight: Font.DemiBold; anchors.verticalCenter: parent.verticalCenter }
            }
            Row {
                anchors.right: parent.right
                spacing: 8
                NextboxTextField { width: 220; placeholder: I18n.t("过滤主机、进程、规则"); onEdited: t => root.query = t }
                NextboxSelect {
                    width: 110
                    value: root.sortBy
                    options: [{ value: "start", label: I18n.t("最新") }, { value: "speed", label: I18n.t("速度") }, { value: "down", label: I18n.t("流量") }]
                    onChosen: v => root.sortBy = v
                }
                NextboxButton { text: Session.connPaused ? I18n.t("继续") : I18n.t("暂停"); icon: Session.connPaused ? "refresh" : "pause"; onClicked: Session.connPaused = !Session.connPaused }
                NextboxButton { text: I18n.t("全部关闭"); icon: "close"; enabled: Session.connections > 0; onClicked: Api.closeConnection("").catch(Session.fail) }
            }
        }

        Rectangle {
            anchors { left: parent.left; right: parent.right; top: bar.bottom; topMargin: 12; bottom: parent.bottom }
            radius: Theme.radius
            color: Theme.card
            border.width: 1
            border.color: Theme.cardBorder

            // column widths, shared by the header and the rows
            readonly property real wProcess: 150
            readonly property real wRule: Math.max(170, width * 0.24)
            readonly property real wSpeed: 96
            readonly property real wTraffic: 96
            readonly property real wAge: 64
            id: table

            Item {
                id: head
                x: 14; width: parent.width - 28; height: 34
                component Head: NextboxText { color: Theme.text3; font.pixelSize: Theme.fsFaint; font.weight: Font.DemiBold; anchors.verticalCenter: parent.verticalCenter }
                Head { text: I18n.t("目标") }
                Head { x: head.width - table.wAge - table.wTraffic - table.wSpeed - table.wRule - table.wProcess; text: I18n.t("进程") }
                Head { x: head.width - table.wAge - table.wTraffic - table.wSpeed - table.wRule; text: I18n.t("命中规则 / 出口") }
                Head { x: head.width - table.wAge - table.wTraffic - table.wSpeed; width: table.wSpeed - 12; horizontalAlignment: Text.AlignHCenter; text: I18n.t("速度") }
                Head { x: head.width - table.wAge - table.wTraffic; width: table.wTraffic - 12; horizontalAlignment: Text.AlignHCenter; text: I18n.t("流量") }
                Head { x: head.width - table.wAge; width: table.wAge; horizontalAlignment: Text.AlignHCenter; text: I18n.t("时长") }
                Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: Theme.line }
            }

            ListView {
                id: list
                anchors { left: parent.left; right: parent.right; top: head.bottom; bottom: parent.bottom; margins: 1; leftMargin: 6; rightMargin: 6 }
                clip: true
                model: root.rows
                boundsBehavior: Flickable.StopAtBounds
                reuseItems: true
                ScrollBar.vertical: ScrollBar { id: sb; width: 8; contentItem: Rectangle { radius: 4; color: Theme.fade(Theme.text3, sb.pressed || sb.hovered ? 1 : 0.45); Behavior on color { ColorAnimation { duration: Motion.fast } } } }

                delegate: Item {
                    id: row
                    required property var modelData
                    width: list.width - 8
                    height: 42
                    HoverHandler { id: hover }
                    TapHandler {
                        acceptedButtons: Qt.RightButton
                        onTapped: ev => { connMenu.conn = row.modelData; connMenu.openAt(row, ev.position.x, ev.position.y) }
                    }
                    Rectangle { anchors.fill: parent; radius: Theme.radiusSm; color: hover.hovered ? Theme.hover : Theme.fade(Theme.hover, 0); Behavior on color { ColorAnimation { duration: Motion.fast } } }
                    readonly property real inner: width - 16
                    Item {
                        x: 8; width: row.inner; height: parent.height
                        Rectangle {
                            id: net
                            width: 34; height: 17; radius: 5; anchors.verticalCenter: parent.verticalCenter
                            color: row.modelData.network === "UDP" ? Theme.mix(Theme.mid, Theme.card, 0.16) : Theme.accentSoft
                            NextboxText { anchors.centerIn: parent; text: row.modelData.network; color: row.modelData.network === "UDP" ? Theme.mid : Theme.accent; font.pixelSize: 10; font.weight: Font.Bold }
                        }
                        NextboxText {
                            anchors { left: net.right; leftMargin: 8; verticalCenter: parent.verticalCenter }
                            width: row.inner - table.wAge - table.wTraffic - table.wSpeed - table.wRule - table.wProcess - 54
                            text: row.modelData.host
                            font.family: Theme.mono; font.pixelSize: Theme.fsSmall
                        }
                        NextboxText {
                            x: row.inner - table.wAge - table.wTraffic - table.wSpeed - table.wRule - table.wProcess
                            width: table.wProcess - 10; anchors.verticalCenter: parent.verticalCenter
                            text: row.modelData.process || "—"; color: row.modelData.process ? Theme.text : Theme.text3
                            font.pixelSize: Theme.fsSmall
                        }
                        Column {
                            x: row.inner - table.wAge - table.wTraffic - table.wSpeed - table.wRule
                            width: table.wRule - 10
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: 1
                            Row {
                                spacing: 5
                                Rectangle {
                                    visible: row.modelData.tag
                                    width: tagText.implicitWidth + 10; height: 15; radius: 4; color: Theme.hover; anchors.verticalCenter: parent.verticalCenter
                                    NextboxText { id: tagText; anchors.centerIn: parent; text: row.modelData.tag; color: Theme.text2; font.pixelSize: 10; font.weight: Font.Bold }
                                }
                                NextboxText { text: row.modelData.step; font.pixelSize: Theme.fsSmall; width: Math.min(implicitWidth, table.wRule - 10 - (row.modelData.tag ? tagText.implicitWidth + 15 : 0)) }
                            }
                            Row {
                                spacing: 3
                                NextboxFlag { visible: !row.modelData.direct && row.modelData.code; code: row.modelData.code; size: 10; anchors.verticalCenter: parent.verticalCenter }
                                NextboxText { text: row.modelData.exit; width: Math.min(implicitWidth, table.wRule - 26); color: row.modelData.direct ? Theme.good : Theme.accent; font.pixelSize: Theme.fsFaint; font.weight: Font.DemiBold }
                            }
                        }
                        Column {
                            x: row.inner - table.wAge - table.wTraffic - table.wSpeed
                            width: table.wSpeed - 12
                            anchors.verticalCenter: parent.verticalCenter
                            NextboxText { width: parent.width; horizontalAlignment: Text.AlignHCenter; text: "↓ " + Format.speed(row.modelData.downSpeed); color: row.modelData.downSpeed > 0 ? Theme.accent : Theme.text3; font.family: Theme.mono; font.pixelSize: 10 }
                            NextboxText { width: parent.width; horizontalAlignment: Text.AlignHCenter; text: "↑ " + Format.speed(row.modelData.upSpeed); color: row.modelData.upSpeed > 0 ? Theme.chartUp : Theme.text3; font.family: Theme.mono; font.pixelSize: 10 }
                        }
                        Column {
                            x: row.inner - table.wAge - table.wTraffic
                            width: table.wTraffic - 12
                            anchors.verticalCenter: parent.verticalCenter
                            NextboxText { width: parent.width; horizontalAlignment: Text.AlignHCenter; text: Format.bytes(row.modelData.down); font.family: Theme.mono; font.pixelSize: Theme.fsFaint; font.weight: Font.DemiBold }
                            NextboxText { width: parent.width; horizontalAlignment: Text.AlignHCenter; text: Format.bytes(row.modelData.up); color: Theme.text3; font.family: Theme.mono; font.pixelSize: 10 }
                        }
                        NextboxText {
                            visible: !hover.hovered
                            x: row.inner - table.wAge; width: table.wAge; horizontalAlignment: Text.AlignHCenter
                            anchors.verticalCenter: parent.verticalCenter
                            text: Format.duration(Session.now - row.modelData.start)
                            font.family: Theme.mono; font.pixelSize: Theme.fsFaint; font.weight: Font.DemiBold
                        }
                        NextboxButton {
                            visible: hover.hovered
                            x: row.inner - table.wAge + (table.wAge - width) / 2
                            anchors.verticalCenter: parent.verticalCenter
                            kind: "ghost"; small: true; icon: "close"
                            Accessible.name: I18n.t("关闭这个连接")
                            onClicked: Api.closeConnection(row.modelData.id).catch(Session.fail)
                        }
                    }
                }

                NextboxText {
                    visible: root.rows.length === 0
                    anchors.centerIn: parent
                    text: !Session.running ? I18n.t("未连接") : root.query ? I18n.t("没有符合过滤条件的连接") : I18n.t("现在没有打开的连接")
                    color: Theme.text3
                }
            }
        }
    }

    NextboxMenu {
        id: connMenu
        property var conn: null
        readonly property string host: conn ? conn.host.replace(/:\d+$/, "") : ""
        items: [
            { label: I18n.t("这个网站走当前节点"), icon: "send", run: () => root.ruleFor(connMenu.conn, "proxy") },
            { label: I18n.t("这个网站直连"), icon: "connections", run: () => root.ruleFor(connMenu.conn, "direct") },
            { label: I18n.t("拦截这个网站"), icon: "shield", danger: true, run: () => root.ruleFor(connMenu.conn, "block") },
            { separator: true },
            { label: I18n.t("这个程序走当前节点"), disabled: !conn || !conn.process, run: () => root.addRule("process", connMenu.conn.process, "proxy") },
            { label: I18n.t("这个程序直连"), disabled: !conn || !conn.process, run: () => root.addRule("process", connMenu.conn.process, "direct") },
            { separator: true },
            { label: I18n.t("在「试一试」里查看路径"), icon: "route", run: () => { Session.tryHost = connMenu.host; Session.settingsSection = "route"; Session.goPage("settings") } },
            { label: I18n.t("复制地址"), icon: "copy", run: () => { AppInfo.setClipboardText(connMenu.host); Session.notice(I18n.t("已复制 ") + connMenu.host, "success") } },
            { label: I18n.t("关闭这个连接"), icon: "close", run: () => Api.closeConnection(connMenu.conn.id).catch(Session.fail) }
        ]
    }
}
