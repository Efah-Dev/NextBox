import QtQuick
import QtQuick.Controls.Basic
import NextBox

// 日志: what NextBox and the core report, newest at the bottom. The view
// follows new lines while it is scrolled to the end.
Item {
    id: root
    property bool entrance: true
    property string query: ""
    property string level: "all"         // all, or warn: warnings and errors only

    function isWarn(l) { return /(WARN|ERROR|FATAL)|失败|错误/.test(l) }
    readonly property var rows: {
        var q = query.trim().toLowerCase(), list = Session.logLines
        if (level === "warn") list = list.filter(isWarn)
        if (q) list = list.filter(l => l.toLowerCase().indexOf(q) >= 0)
        return list
    }
    onRowsChanged: if (follow) Qt.callLater(list.positionViewAtEnd)
    property bool follow: true

    Item {
        anchors { fill: parent; leftMargin: 20; rightMargin: 20; topMargin: 18; bottomMargin: 16 }
        Item {
            id: bar
            width: parent.width
            height: Theme.control
            Row {
                anchors.verticalCenter: parent.verticalCenter
                spacing: 8
                NextboxSegmented {
                    width: 190
                    value: root.level
                    options: [{ value: "all", label: I18n.t("全部") }, { value: "warn", label: I18n.t("警告与错误") }]
                    onChosen: v => root.level = v
                }
                NextboxText { anchors.verticalCenter: parent.verticalCenter; text: root.rows.length + I18n.t(" 行"); color: Theme.text3; font.pixelSize: Theme.fsSmall; leftPadding: 6 }
            }
            Row {
                anchors.right: parent.right
                spacing: 8
                NextboxTextField { width: 220; placeholder: I18n.t("搜索日志"); onEdited: t => root.query = t }
                NextboxButton { text: Session.logPaused ? I18n.t("继续") : I18n.t("暂停"); icon: Session.logPaused ? "refresh" : "pause"; onClicked: Session.logPaused = !Session.logPaused }
                NextboxButton { text: I18n.t("复制"); icon: "copy"; enabled: root.rows.length > 0; onClicked: { AppInfo.setClipboardText(root.rows.join("\n")); Session.notice(I18n.t("已复制 ") + root.rows.length + I18n.t(" 行日志"), "success") } }
                NextboxButton { text: I18n.t("清空"); icon: "eraser"; onClicked: Session.clearLogs() }
                NextboxButton { text: I18n.t("日志文件"); icon: "folder"; onClicked: Api.openLogDir().catch(Session.fail) }
            }
        }
        Rectangle {
            anchors { left: parent.left; right: parent.right; top: bar.bottom; topMargin: 12; bottom: parent.bottom }
            radius: Theme.radius
            color: Theme.card
            border.width: 1
            border.color: Theme.cardBorder
            ListView {
                id: list
                anchors { fill: parent; margins: 10; rightMargin: 4 }
                clip: true
                model: root.rows
                boundsBehavior: Flickable.StopAtBounds
                reuseItems: true
                onMovementEnded: root.follow = atYEnd
                ScrollBar.vertical: ScrollBar {
                    id: sb; width: 8
                    onPressedChanged: if (!pressed) root.follow = list.atYEnd
                    contentItem: Rectangle { radius: 4; color: Theme.fade(Theme.text3, sb.pressed || sb.hovered ? 1 : 0.45); Behavior on color { ColorAnimation { duration: Motion.fast } } }
                }
                delegate: Text {
                    required property string modelData
                    width: list.width - 12
                    text: modelData
                    textFormat: Text.PlainText
                    wrapMode: Text.WrapAnywhere
                    color: /ERROR|FATAL|失败|错误/.test(modelData) ? Theme.bad : /WARN/.test(modelData) ? Theme.mid : modelData.indexOf("[GUI]") >= 0 ? Theme.text : Theme.text2
                    font.family: Theme.mono
                    font.pixelSize: Theme.fsSmall
                    lineHeight: 1.35
                }
                NextboxText {
                    visible: root.rows.length === 0
                    anchors.centerIn: parent
                    text: root.query || root.level !== "all" ? I18n.t("没有符合条件的日志") : I18n.t("还没有日志")
                    color: Theme.text3
                }
            }
        }
    }
}
