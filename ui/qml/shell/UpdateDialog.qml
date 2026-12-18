import QtQuick
import QtQuick.Controls.Basic
import NextBox
import "../Format.js" as Format

// A new version: what changed, the download with its progress, and the
// restart that installs it. Also what the last update did, once, after it.
NextboxDialog {
    id: root
    readonly property var done: Session.updated
    readonly property var info: Session.updateInfo
    readonly property string phase: Session.updateState.phase || ""
    // asked before a download without the proxy: from GitHub directly it may be slow or fail
    property bool unconnected: false
    onOpened: unconnected = false
    width: 520
    title: done ? (done.failed ? I18n.t("更新没有完成") : I18n.t("已更新到 ") + done.to) : info ? I18n.t("发现新版本 ") + info.latest : I18n.t("更新")
    cancelText: done ? I18n.t("关闭") : phase === "downloading" ? I18n.t("取消下载") : unconnected ? I18n.t("先连接") : I18n.t("稍后")
    confirmText: done ? I18n.t("好的") : phase === "ready" ? I18n.t("现在重启") : phase === "downloading" ? I18n.t("后台下载") : unconnected ? I18n.t("直接下载") : phase === "error" ? I18n.t("重试") : I18n.t("下载")
    // the left button: stops a download (the dialog stays), connects first, or just closes
    cancelCloses: phase !== "downloading"
    onRejected: {
        if (phase === "downloading") Api.cancelUpdate().catch(Session.fail)
        else if (unconnected && !done) { if (!Session.running && !Session.busy) Session.toggle() }
    }
    // closing does not stop a download: it goes on in the background, and the dialog comes back when it is ready
    onClosed: Session.updated = null

    NextboxText {
        width: parent.width; wrapMode: Text.Wrap; color: Theme.text2
        text: root.done ? (root.done.failed ? I18n.t("新版本没有能启动，已恢复到 ") + root.done.from + I18n.t("。可以在「设置 → 诊断」生成诊断包反馈这个问题。") : I18n.t("从 ") + root.done.from + I18n.t(" 更新而来。"))
            : root.unconnected && root.phase !== "downloading" && root.phase !== "ready" ? I18n.t("现在没有连接代理，从 GitHub 直接下载可能很慢或失败。") + "\n" + I18n.t("连接后再下载会经过代理。")
            : root.phase === "ready" ? I18n.t("重启 NextBox 即可完成更新。原来连着的会自动连回；装了服务的会弹一次管理员确认来更新服务。")
            : root.info ? I18n.tf("当前 {0}。下载后重启即可完成更新，设置和节点都会保留。", "v" + root.info.current) : ""
    }
    Rectangle {
        visible: notes.text !== "" && (root.done || ((root.phase === "" || root.phase === "error") && !root.unconnected))
        width: parent.width; height: Math.min(220, notes.implicitHeight + 20)
        radius: Theme.radiusSm; color: Theme.fill; clip: true
        Flickable {
            acceptedButtons: Qt.NoButton     // the wheel, the touchpad and the bar scroll; a press and drag with the mouse does not
            ScrollBar.vertical: NextboxScrollBar {}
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
        Item {
            width: parent.width; height: 16
            NextboxText { color: Theme.text3; font.family: Theme.mono; font.pixelSize: Theme.fsSmall; text: Format.bytes(Session.updateState.done || 0) + " / " + Format.bytes(Session.updateState.total || 0) }
            NextboxText { anchors.right: parent.right; color: Theme.text3; font.pixelSize: Theme.fsSmall; text: Session.updateState.viaProxy ? I18n.t("经代理") : I18n.t("直接下载") }
        }
        NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsFaint; text: I18n.t("可以关掉这个窗口，下载在后台继续；下载好后会再提醒你。") }
    }
    NextboxText { visible: !root.done && root.phase === "error"; width: parent.width; wrapMode: Text.Wrap; color: Theme.bad; text: "⚠ " + I18n.tf("上次下载失败：{0}", Session.updateState.error || "") }
    Row {
        visible: !root.done && (root.phase === "" || root.phase === "error") && !root.unconnected && !!root.info
        spacing: 12
        NextboxText { text: I18n.t("忽略这个版本"); color: skipHover.hovered ? Theme.accent : Theme.text3; font.pixelSize: Theme.fsSmall
                      HoverHandler { id: skipHover }
                      TapHandler { onTapped: { Session.patch({ updateIgnored: root.info.latest }); root.close() } } }
        NextboxText { text: I18n.t("查看发布页"); color: pageHover.hovered ? Theme.accent : Theme.text3; font.pixelSize: Theme.fsSmall
                      HoverHandler { id: pageHover }
                      TapHandler { onTapped: Api.openURL(root.info.url) } }
    }
    onConfirmed: {
        if (done) { close(); return }
        if (phase === "ready") Api.applyUpdate().catch(Session.fail)
        else if (phase === "downloading") close()
        else if (!Session.running && !unconnected && !AppInfo.mock) unconnected = true
        else { unconnected = false; Api.downloadUpdate().catch(Session.fail) }
    }
}
