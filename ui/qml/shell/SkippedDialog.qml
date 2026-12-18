import QtQuick
import QtQuick.Controls.Basic
import NextBox

// What an import or a subscription update left out, and why: the reasons
// with how many nodes each took, then the nodes one by one. It opens after
// an import the user started (Session.skippedReady), never for an update
// the core made by itself.
NextboxDialog {
    id: root
    readonly property var info: Session.skipped
    width: 560
    title: info ? I18n.tf("有 {0} 个节点没有导入", info.count) : ""
    cancelText: I18n.t("复制清单")
    confirmText: I18n.t("知道了")
    onConfirmed: close()
    // the left button copies instead of cancelling; the dialog stays
    cancelCloses: false
    onRejected: copyAll()
    function copyAll() {
        if (!info) return
        AppInfo.setClipboardText(info.items.map(i => (i.name ? i.name + "：" : "") + i.reason).join("\n"))
        Session.notice(I18n.t("已复制到剪贴板"), "success")
    }

    NextboxText {
        width: parent.width; wrapMode: Text.Wrap; color: Theme.text2
        text: I18n.t("这些节点用到了内核不支持的协议或选项，其余节点已正常导入。")
    }
    Column {
        width: parent.width
        spacing: 6
        Repeater {
            model: root.info ? root.info.reasons : []
            Row {
                required property var modelData
                width: parent.width
                spacing: 8
                Rectangle {
                    width: Math.max(26, n.implicitWidth + 12); height: 20; radius: 10
                    color: Theme.mix(Theme.mid, Theme.cardSolid, 0.14)
                    NextboxText { id: n; anchors.centerIn: parent; text: modelData.count; color: Theme.mid; font.pixelSize: Theme.fsFaint; font.weight: Font.Bold }
                }
                NextboxText { width: parent.width - 42; text: modelData.reason; wrapMode: Text.Wrap; elide: Text.ElideNone }
            }
        }
    }
    Rectangle {
        width: parent.width; height: Math.min(200, list.contentHeight + 16)
        radius: Theme.radiusSm; color: Theme.fill; clip: true
        ListView {
            acceptedButtons: Qt.NoButton     // the wheel, the touchpad and the bar scroll; a press and drag with the mouse does not
            ScrollBar.vertical: NextboxScrollBar {}
            id: list
            anchors { fill: parent; margins: 8 }
            model: root.info ? root.info.items : []
            boundsBehavior: Flickable.StopAtBounds
            delegate: Item {
                required property var modelData
                width: list.width; height: 24
                NextboxText { id: nm; width: Math.min(implicitWidth, parent.width * 0.42); anchors.verticalCenter: parent.verticalCenter; text: modelData.name || "—"; font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold }
                NextboxText { anchors { left: nm.right; leftMargin: 10; right: parent.right; verticalCenter: parent.verticalCenter } text: modelData.reason; color: Theme.text3; font.pixelSize: Theme.fsSmall }
            }
        }
    }
    NextboxText {
        visible: !!root.info && root.info.count > root.info.items.length
        text: root.info ? I18n.tf("……另有 {0} 个，见日志", root.info.count - root.info.items.length) : ""
        color: Theme.text3; font.pixelSize: Theme.fsFaint
    }
}
