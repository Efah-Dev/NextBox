import QtQuick
import QtQuick.Controls.Basic
import NextBox

// 删除重复节点: the nodes of all groups that connect the same way as another
// one (same server, port, password and so on, whatever their names), which
// one of each is kept, and the removal of the copies once confirmed.
NextboxDialog {
    id: root
    property var sets: null
    readonly property int dropCount: (sets || []).reduce((n, d) => n + d.drop.length, 0)
    function groupOf(id) { var g = Session.groupList.find(x => x.id === id); return g ? Session.groupName(g) : "" }
    function fromSub(id) { var g = Session.groupList.find(x => x.id === id); return !!(g && g.url) }
    // copies in a subscription come back with its next update when the node is kept in another group
    readonly property bool comeBack: (sets || []).some(d => d.drop.some(p => root.fromSub(p.groupId) && p.groupId !== d.keep.groupId))
    function ask() {
        sets = null
        open()
        Api.findDuplicates().then(s => root.sets = s || [], function (e) { Session.fail(e); root.close() })
    }

    width: 560
    title: I18n.t("删除重复节点")
    danger: dropCount > 0
    confirmText: dropCount ? I18n.tf("删除 {0} 个", dropCount) : I18n.t("关闭")
    confirmEnabled: sets !== null
    onConfirmed: {
        if (!dropCount) { close(); return }
        busy = true
        Api.deleteDuplicates().then(function (n) { root.busy = false; root.close(); Session.notice(I18n.tf("已删除 {0} 个重复节点", n), "success") },
                                    function (e) { root.busy = false; Session.fail(e) })
    }

    NextboxText { visible: root.sets === null; text: I18n.t("正在查找…"); color: Theme.text3 }
    NextboxText { visible: root.sets !== null && !root.dropCount; text: I18n.t("所有分组里的节点都各不相同。"); color: Theme.text2 }
    NextboxText {
        visible: root.dropCount > 0
        width: parent.width; wrapMode: Text.Wrap; color: Theme.text2
        text: I18n.tf("找到 {0} 个重复节点：服务器、端口、密码等连接参数完全一样，只是名字不同。每组保留一个，其余删除。", root.dropCount)
    }
    Rectangle {
        visible: root.dropCount > 0
        width: parent.width; height: Math.min(250, list.height + 16)
        radius: Theme.radiusSm; color: Theme.fill; clip: true
        Flickable {
            acceptedButtons: Qt.NoButton     // the wheel, the touchpad and the bar scroll; a press and drag with the mouse does not
            ScrollBar.vertical: NextboxScrollBar {}
            anchors { fill: parent; margins: 8 }
            contentHeight: list.height
            boundsBehavior: Flickable.StopAtBounds
            clip: true
            Column {
                id: list
                width: parent.width
                spacing: 10
                Repeater {
                    model: root.sets || []
                    Column {
                        id: set
                        required property var modelData
                        width: list.width
                        spacing: 3
                        Row {
                            width: parent.width; spacing: 8
                            NextboxBadge { id: kb; tone: "good"; text: set.modelData.running ? I18n.t("正在使用") : I18n.t("保留") }
                            NextboxText { width: Math.min(implicitWidth, parent.width - kb.width - kg.implicitWidth - 20); anchors.verticalCenter: parent.verticalCenter; text: set.modelData.keep.name; font.weight: Theme.semiBold; font.pixelSize: Theme.fsSmall }
                            NextboxText { id: kg; anchors.verticalCenter: parent.verticalCenter; text: root.groupOf(set.modelData.keep.groupId); color: Theme.text3; font.pixelSize: Theme.fsFaint }
                        }
                        Repeater {
                            model: set.modelData.drop
                            Row {
                                id: gone
                                required property var modelData
                                width: set.width; spacing: 8
                                NextboxBadge { id: db; tone: "bad"; text: I18n.t("删除") }
                                NextboxText { width: Math.min(implicitWidth, parent.width - db.width - dg.implicitWidth - 20); anchors.verticalCenter: parent.verticalCenter; text: gone.modelData.name; color: Theme.text2; font.pixelSize: Theme.fsSmall }
                                NextboxText { id: dg; anchors.verticalCenter: parent.verticalCenter; text: root.groupOf(gone.modelData.groupId); color: Theme.text3; font.pixelSize: Theme.fsFaint }
                            }
                        }
                    }
                }
            }
        }
    }
    NextboxText {
        visible: root.dropCount > 0
        width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsFaint; lineHeight: 1.25
        text: I18n.t("正在使用的节点不会被删除；分组代理和链式代理里用到被删节点的，会自动改用保留的那个。")
    }
    NextboxText {
        visible: root.comeBack
        width: parent.width; wrapMode: Text.Wrap; color: Theme.mid; font.pixelSize: Theme.fsFaint; lineHeight: 1.25
        // (what an update does with duplicates is a setting: 设置 → 订阅与测试 → 更新订阅时去掉重复节点)
        text: I18n.t("订阅里的节点在下次更新订阅时会重新出现。") + (Session.settings.keepDuplicates ? I18n.t("「更新订阅时去掉重复节点」现在是关着的，同一个订阅里的重复节点更新后也会留下。") : I18n.t("同一个订阅里的重复节点，更新时会自动去掉。"))
    }
}
