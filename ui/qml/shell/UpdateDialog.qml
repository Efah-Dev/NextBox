import QtQuick
import NextBox
import "../Format.js" as Format

// A new version: what changed, the download with its progress, and the
// restart that installs it. Also what the last update did, once, after it.
NextboxDialog {
    id: root
    readonly property var done: Session.updated
    readonly property var info: Session.updateInfo
    readonly property string phase: Session.updateState.phase || ""
    width: 520
    title: done ? (done.failed ? I18n.t("更新没有完成") : I18n.t("已更新到 ") + done.to) : info ? I18n.t("发现新版本 ") + info.latest : I18n.t("更新")
    cancelText: done ? I18n.t("关闭") : phase === "downloading" ? I18n.t("取消下载") : I18n.t("以后再说")
    confirmText: done ? I18n.t("好的") : phase === "ready" ? I18n.t("重启并安装") : phase === "downloading" ? I18n.t("正在下载…") : phase === "error" ? I18n.t("重试") : I18n.t("下载更新")
    confirmEnabled: phase !== "downloading"
    onClosed: { if (phase === "downloading") Api.cancelUpdate(); Session.updated = null }

    NextboxText {
        width: parent.width; wrapMode: Text.Wrap; color: Theme.text2
        text: root.done ? (root.done.failed ? I18n.t("新版本没有能启动，已恢复到 ") + root.done.from + I18n.t("。可以在「设置 → 诊断」生成诊断包反馈这个问题。") : I18n.t("从 ") + root.done.from + I18n.t(" 更新而来。"))
            : root.info ? I18n.t("当前版本 ") + root.info.current + I18n.t("。更新会保留节点和设置。") : ""
    }
    Rectangle {
        visible: notes.text !== ""
        width: parent.width; height: Math.min(220, notes.implicitHeight + 20)
        radius: Theme.radiusSm; color: Theme.fill; clip: true
        Flickable {
            anchors { fill: parent; margins: 10 }
            contentHeight: notes.implicitHeight
            boundsBehavior: Flickable.StopAtBounds
            Text {
                id: notes
                width: parent.width
                text: root.done ? root.done.notes || "" : root.info ? root.info.notes || "" : ""
                textFormat: Text.MarkdownText
                wrapMode: Text.Wrap
                color: Theme.text
                font.family: Theme.font; font.pixelSize: Theme.fsSmall
            }
        }
    }
    Column {
        visible: !root.done && root.phase === "downloading"
        width: parent.width; spacing: 6
        Rectangle {
            width: parent.width; height: 6; radius: 3; color: Theme.inputBorder
            Rectangle { width: parent.width * (Session.updateState.total > 0 ? Session.updateState.done / Session.updateState.total : 0); height: 6; radius: 3; color: Theme.accent }
        }
        NextboxText { color: Theme.text3; font.pixelSize: Theme.fsSmall; text: Format.bytes(Session.updateState.done || 0) + " / " + Format.bytes(Session.updateState.total || 0) + (Session.updateState.viaProxy ? I18n.t(" · 经代理下载") : "") }
    }
    NextboxText { visible: !root.done && root.phase === "error"; width: parent.width; wrapMode: Text.Wrap; color: Theme.bad; text: I18n.t("下载失败：") + (Session.updateState.error || "") }
    NextboxText { visible: !root.done && root.phase === "ready"; width: parent.width; wrapMode: Text.Wrap; color: Theme.good; text: I18n.t("已下载并校验。安装时 NextBox 会退出，当前连接会断开，完成后自动重新打开。") }
    Row {
        visible: !root.done && root.phase === "" && !!root.info
        spacing: 12
        NextboxText { text: I18n.t("不再提示这个版本"); color: skipHover.hovered ? Theme.accent : Theme.text3; font.pixelSize: Theme.fsSmall
                      HoverHandler { id: skipHover }
                      TapHandler { onTapped: { Session.patch({ updateIgnored: root.info.latest }); root.close() } } }
        NextboxText { text: I18n.t("查看发布页"); color: pageHover.hovered ? Theme.accent : Theme.text3; font.pixelSize: Theme.fsSmall
                      HoverHandler { id: pageHover }
                      TapHandler { onTapped: Api.openURL(root.info.url) } }
    }
    onConfirmed: {
        if (done) { close(); return }
        if (phase === "ready") Api.applyUpdate().catch(Session.fail)
        else Api.downloadUpdate().catch(Session.fail)
    }
}
