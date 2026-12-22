import QtQuick
import NextBox

// The node list is kept with a start-up password: nothing can be shown or
// connected until it is given.
Rectangle {
    id: root
    color: Theme.bgSolid
    onVisibleChanged: if (visible) { field.text = ""; field.input.forceActiveFocus() }
    property bool busy: false
    property string error

    function unlock() {
        if (!field.text || busy) return
        busy = true
        Api.unlock(field.text).then(function () { busy = false; error = "" }, function (e) { busy = false; error = e.message; field.input.selectAll() })
    }
    // nothing behind it reacts
    MouseArea { anchors.fill: parent; hoverEnabled: true; acceptedButtons: Qt.AllButtons; onWheel: wheel => wheel.accepted = true }

    Column {
        anchors.centerIn: parent
        spacing: 14
        width: 300
        Rectangle {
            anchors.horizontalCenter: parent.horizontalCenter
            width: 56; height: 56; radius: 16; color: Theme.card; border.width: 1; border.color: Theme.cardBorder
            NextboxIcon { anchors.centerIn: parent; name: "lock"; size: 26; color: Theme.accent }
        }
        NextboxText { anchors.horizontalCenter: parent.horizontalCenter; text: I18n.t("节点列表已加密"); font.pixelSize: 17; font.weight: Font.Bold }
        NextboxText { width: parent.width; horizontalAlignment: Text.AlignHCenter; wrapMode: Text.Wrap; color: Theme.text2; text: I18n.t("输入启动密码后才能查看节点和连接。") }
        NextboxTextField { id: field; width: parent.width; password: true; placeholder: I18n.t("启动密码"); input.onAccepted: root.unlock() }
        NextboxReveal {
            shown: root.error !== ""
            width: parent.width; gap: 14
            NextboxText { width: parent.width; horizontalAlignment: Text.AlignHCenter; wrapMode: Text.Wrap; color: Theme.bad; font.pixelSize: Theme.fsSmall; text: root.error }
        }
        NextboxButton { width: parent.width; kind: "primary"; text: root.busy ? I18n.t("正在解锁…") : I18n.t("解锁"); enabled: field.text.length > 0 && !root.busy; onClicked: root.unlock() }
    }
}
