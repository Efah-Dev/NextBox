import QtQuick
import QtQuick.Controls.Basic
import NextBox

// 日志: what NextBox and the core report, newest at the bottom. The view
// follows new lines while it is scrolled to the end.
Item {
    id: root
    property bool entrance: true
    property string query: ""
    property string level: "all"         // all, warn (warnings and errors) or error
    property string way: "all"           // all, or where the connection of a line went: proxy, direct, block

    // A line's level is the one the core wrote. NextBox's own lines have none:
    // they count as errors when they report a failure.
    function isError(l) { return /\b(FATAL|ERROR|PANIC)\b/.test(l) || (l.indexOf("[GUI]") >= 0 && /失败|错误|意外退出/.test(l)) }
    function isWarn(l) { return isError(l) || /\bWARN(ING)?\b/.test(l) }
    // Where the connection a line is about went, from the outbound the core names
    // ("outbound/vless[Tokyo 01]: …"); "" for lines that are not about a connection.
    function wayOf(l) {
        if (/outbound\/block|\breject(ed|ing)?\b/i.test(l)) return "block"
        if (/outbound\/direct\b/.test(l)) return "direct"
        if (/outbound\/[a-z0-9_-]+\[/.test(l)) return "proxy"
        return ""
    }
    readonly property var rows: {
        var q = query.trim().toLowerCase(), list = Session.logLines
        if (level === "warn") list = list.filter(isWarn)
        else if (level === "error") list = list.filter(isError)
        if (way !== "all") list = list.filter(l => wayOf(l) === way)
        if (q) list = list.filter(l => l.toLowerCase().indexOf(q) >= 0)
        return list
    }
    onRowsChanged: if (follow) Qt.callLater(list.positionViewAtEnd)
    property bool follow: true

    Item {
        anchors { fill: parent; leftMargin: 24; rightMargin: 24; topMargin: 20; bottomMargin: 20 }
        Item {
            id: bar
            width: parent.width
            height: Theme.control * 2 + 10
            Row {
                y: Theme.control + 10
                height: Theme.control
                spacing: 8
                NextboxText { anchors.verticalCenter: parent.verticalCenter; text: I18n.t("级别"); color: Theme.text3; font.pixelSize: Theme.fsSmall }
                NextboxSegmented {
                    width: 190
                    value: root.level
                    options: [{ value: "all", label: I18n.t("全部") }, { value: "warn", label: I18n.t("警告") }, { value: "error", label: I18n.t("错误") }]
                    onChosen: v => root.level = v
                }
                Item { width: 8; height: 1 }
                NextboxText { anchors.verticalCenter: parent.verticalCenter; text: I18n.t("去向"); color: Theme.text3; font.pixelSize: Theme.fsSmall }
                NextboxSegmented {
                    width: 250
                    value: root.way
                    options: [{ value: "all", label: I18n.t("全部") }, { value: "proxy", label: I18n.t("代理") }, { value: "direct", label: I18n.t("直连") }, { value: "block", label: I18n.t("屏蔽") }]
                    onChosen: v => root.way = v
                }
            }
            Row {
                height: Theme.control
                spacing: 8
                NextboxTextField { width: 200; placeholder: I18n.t("搜索日志"); onEdited: t => root.query = t }
                NextboxText { anchors.verticalCenter: parent.verticalCenter; text: root.rows.length + I18n.t(" 行"); color: Theme.text3; font.pixelSize: Theme.fsSmall; leftPadding: 2 }
            }
            Row {
                anchors.right: parent.right
                spacing: 8
                // how many lines the page keeps (日志页最多显示的条数)
                NextboxSelect {
                    width: 124
                    value: [200, 500, 1000, 2000].indexOf(Session.settings.logViewLimit) >= 0 ? Session.settings.logViewLimit : 1000
                    options: [200, 500, 1000, 2000].map(n => ({ value: n, label: I18n.tf("最多 {0} 条", n) }))
                    Accessible.description: I18n.t("日志页最多显示的条数")
                    onChosen: v => Session.patch({ logViewLimit: v })
                }
                Row {
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 6
                    NextboxText { anchors.verticalCenter: parent.verticalCenter; text: I18n.t("自动滚动"); color: Theme.text2 }
                    NextboxSwitch { checked: root.follow; Accessible.name: I18n.t("自动滚动"); onToggled: on => { root.follow = on; if (on) list.positionViewAtEnd() } }
                }
                Rectangle { width: 1; height: 20; anchors.verticalCenter: parent.verticalCenter; color: Theme.line }
                NextboxButton { text: I18n.t("复制"); icon: "copy"; enabled: root.rows.length > 0; onClicked: { AppInfo.setClipboardText(root.rows.join("\n")); Session.notice(I18n.t("已复制 ") + root.rows.length + I18n.t(" 行日志"), "success") } }
                NextboxButton { text: I18n.t("清空"); icon: "eraser"; onClicked: Session.clearLogs() }
                NextboxButton { text: I18n.t("日志文件"); icon: "folder"; onClicked: Api.openLogDir().catch(Session.fail) }
            }
        }
        Rectangle {
            anchors { left: parent.left; right: parent.right; top: bar.bottom; topMargin: 14; bottom: parent.bottom }
            radius: Theme.radius
            color: Theme.card
            border.width: 1
            border.color: Theme.cardBorder
            ListView {
                acceptedButtons: Qt.NoButton     // the wheel, the touchpad and the bar scroll; a press and drag with the mouse does not
                id: list
                anchors { fill: parent; margins: 10; rightMargin: 4 }
                clip: true
                model: root.rows
                boundsBehavior: Flickable.StopAtBounds
                reuseItems: true
                onMovementEnded: root.follow = atYEnd
                ScrollBar.vertical: ScrollBar {
                    id: sb; width: 8; visible: size < 1
                    onPressedChanged: if (!pressed) root.follow = list.atYEnd
                    contentItem: Rectangle { radius: 4; color: Theme.fade(Theme.text3, sb.pressed || sb.hovered ? 1 : 0.45); Behavior on color { ColorAnimation { duration: Motion.fast } } }
                }
                delegate: Item {
                    id: line
                    required property string modelData
                    readonly property string way: root.wayOf(modelData)
                    width: list.width - 12
                    height: lineText.height
                    TapHandler { acceptedButtons: Qt.RightButton; onTapped: ev => { lineMenu.text = line.modelData; lineMenu.openAt(line, ev.position.x, ev.position.y) } }
                    Rectangle {
                        visible: line.way !== ""
                        y: 2; width: 34; height: 16; radius: 5
                        readonly property color tone: line.way === "direct" ? Theme.good : line.way === "block" ? Theme.bad : Theme.accent
                        color: Theme.fade(tone, 0.14)
                        NextboxText {
                            anchors.centerIn: parent
                            text: line.way === "direct" ? I18n.t("直连") : line.way === "block" ? I18n.t("屏蔽") : I18n.t("代理")
                            color: parent.tone; font.pixelSize: 10; font.weight: Font.Bold
                        }
                    }
                    Text {
                        id: lineText
                        x: 42
                        width: parent.width - 42
                        text: line.modelData
                        textFormat: Text.PlainText
                        wrapMode: Text.WrapAnywhere
                        // the level decides the colour: warnings amber, errors red
                        color: root.isError(line.modelData) ? Theme.bad : root.isWarn(line.modelData) ? Theme.mid : line.modelData.indexOf("[GUI]") >= 0 ? Theme.text : Theme.text2
                        font.family: Theme.mono
                        font.pixelSize: Theme.fsSmall
                        lineHeight: 1.35
                    }
                }
                NextboxText {
                    visible: root.rows.length === 0
                    anchors.centerIn: parent
                    text: root.query || root.level !== "all" || root.way !== "all" ? I18n.t("没有符合条件的日志") : I18n.t("暂无日志")
                    color: Theme.text3
                }
                NextboxMenu {
                    id: lineMenu
                    property string text
                    items: [
                        { label: I18n.t("复制这一行"), icon: "copy", run: () => { AppInfo.setClipboardText(lineMenu.text); Session.notice(I18n.t("已复制这一行"), "success") } },
                        { label: I18n.t("复制显示的全部日志"), icon: "copy", disabled: root.rows.length === 0, run: () => { AppInfo.setClipboardText(root.rows.join("\n")); Session.notice(I18n.t("日志已复制"), "success") } }
                    ]
                }
            }
        }
    }
}
