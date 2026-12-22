import QtQuick
import QtQuick.Controls.Basic
import NextBox

// The duplicate nodes an update of a subscription (or the import of a
// configuration) left out, each with the node it is a copy of: to see whether
// something was taken for a duplicate that is none, such as the entries a
// provider adds to say how much traffic is left. Opened from the 查看 of the
// message about that update (Session.deduped).
NextboxDialog {
    id: root
    readonly property var info: Session.deduped
    readonly property var items: info && info.items ? info.items : []
    width: 560
    title: info ? I18n.tf("去掉了 {0} 个重复节点", info.count) : ""
    cancelText: ""
    confirmText: I18n.t("知道了")
    onConfirmed: close()
    footLeft: NextboxButton {
        kind: "ghost"; small: true; icon: "settings"; text: I18n.t("去重设置")
        Accessible.description: I18n.t("更新订阅时去掉重复节点")
        onClicked: { root.close(); Session.settingsSection = "test"; Session.goPage("settings") }
    }

    NextboxText {
        width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.3; color: Theme.text2
        text: (root.info && root.info.group ? I18n.tf("「{0}」这次更新里，", root.info.group) : "") + I18n.t("下面这些节点的协议和连接参数与另一个节点完全相同，只留了第一个。名称不同也算重复。")
    }
    Rectangle {
        width: parent.width; height: Math.min(280, Math.max(40, list.contentHeight + 12))
        radius: Theme.radiusSm; color: Theme.fill
        ListView {
            id: list
            acceptedButtons: Qt.NoButton     // the wheel, the touchpad and the bar scroll; a press and drag with the mouse does not
            ScrollBar.vertical: NextboxScrollBar {}
            anchors { fill: parent; margins: 6 }
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            model: root.items
            delegate: Item {
                id: row
                required property var modelData
                width: list.width; height: 44
                Column {
                    x: 8; width: parent.width - 16
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 1
                    Row {
                        width: parent.width; spacing: 8
                        NextboxBadge { id: gone; tone: "mid"; text: I18n.t("去掉") }
                        NextboxText { width: parent.width - gone.width - 8; anchors.verticalCenter: parent.verticalCenter; text: row.modelData.name; font.weight: Theme.semiBold; font.pixelSize: Theme.fsSmall }
                    }
                    NextboxText { x: gone.width + 8; width: parent.width - x; text: I18n.tf("和「{0}」相同", row.modelData.same); color: Theme.text3; font.pixelSize: Theme.fsFaint }
                }
            }
        }
    }
    NextboxText {
        visible: !!root.info && root.info.count > root.items.length
        text: root.info ? I18n.tf("……另有 {0} 个没有列出", root.info.count - root.items.length) : ""
        color: Theme.text3; font.pixelSize: Theme.fsFaint
    }
}
