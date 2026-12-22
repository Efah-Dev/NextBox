import QtQuick
import QtQuick.Controls.Basic
import NextBox
import "../Format.js" as Format

// Updating NextBox, step by step as NextBox 2 did it: a new version with
// what changed, the question before a download without the proxy, the
// download with its progress, the restart that installs it, and what the
// update did, once, after it. Closing never stops a download.
NextboxDialog {
    id: root
    readonly property var done: Session.updated
    readonly property var info: Session.updateInfo
    readonly property string phase: Session.updateState.phase || ""
    // asked before a download without the proxy: from GitHub directly it may be slow or fail
    property bool unconnected: false
    onAboutToShow: { unconnected = false; view = step }
    // What the dialog shows of a step. It follows `step`, a moment later while
    // the dialog is open: the old content goes, then the new comes, and the
    // dialog eases to its height (NextboxDialog.swap). The title and the
    // buttons say the step itself: they are what a click acts on.
    property string view: ""
    Component.onCompleted: view = step
    onStepChanged: swap(function () { root.view = root.step })
    readonly property string step: done ? (done.failed ? "failed" : "updated") : phase === "downloading" ? "downloading" : phase === "ready" ? "ready" : unconnected ? "unconnected" : "offer"
    readonly property string version: step === "downloading" || step === "ready" ? (Session.updateState.version || (info ? info.latest : "")) : info ? info.latest : ""
    width: 460
    title: step === "failed" ? I18n.t("更新没有完成") : step === "updated" ? I18n.tf("已更新到 NextBox {0}", done.to)
         : step === "downloading" ? I18n.tf("正在下载 NextBox {0}", version) : step === "ready" ? I18n.tf("NextBox {0} 已下载好", version)
         : step === "unconnected" ? I18n.t("未连接代理") : info ? I18n.tf("发现新版本 NextBox {0}", info.latest) : I18n.t("更新")
    cancelText: step === "updated" ? "" : step === "failed" ? I18n.t("去反馈") : step === "downloading" ? I18n.t("取消下载") : step === "unconnected" ? I18n.t("先连接") : I18n.t("稍后")
    confirmText: step === "updated" || step === "failed" ? I18n.t("好的") : step === "ready" ? I18n.t("现在重启") : step === "downloading" ? I18n.t("后台下载") : step === "unconnected" ? I18n.t("直接下载") : phase === "error" ? I18n.t("重试") : I18n.t("下载")
    // the second button stops a download (the dialog stays), connects first, opens the place for reports, or just closes
    cancelCloses: step !== "downloading" && step !== "failed"
    onRejected: {
        if (step === "downloading") Api.cancelUpdate().catch(Session.fail)
        else if (step === "failed") Api.openURL("https://github.com/Efah-Dev/NextBox/issues/new")
        else if (step === "unconnected") { if (!Session.running && !Session.busy) Session.toggle() }
    }
    onClosed: Session.updated = null
    onConfirmed: {
        if (done) { close(); return }
        if (phase === "ready") Api.applyUpdate().catch(Session.fail)
        else if (phase === "downloading") close()
        else if (!Session.running && !unconnected && !AppInfo.mock) unconnected = true
        else { unconnected = false; Api.downloadUpdate().catch(Session.fail) }
    }

    footLeft: [
        NextboxButton {
            visible: root.step === "offer" && !!root.info
            kind: "ghost"; text: I18n.t("忽略这个版本")
            onClicked: { Session.patch({ updateIgnored: root.info.latest }); root.close() }
        },
        NextboxButton {
            visible: root.step === "failed"
            kind: "ghost"; icon: "download"; text: I18n.t("导出诊断信息")
            onClicked: Api.exportDiagnostics(I18n.t("更新没有完成")).then(function () { Session.notice(I18n.t("诊断包已生成"), "success"); Api.openDiagnosticsDir() }, Session.fail)
        }
    ]

    // ---- the release notes, in the language of the interface. Two forms are read
    // (as NextBox 2 did): an item in English with its Chinese on the next, indented
    // line, and "English · 中文" on one line; headings "English / 中文" give the parts.
    readonly property var cjk: /[\u3400-\u9fff]/
    function pick(text, sep, zh) {
        var halves = text.split(sep)
        if (halves.length !== 2) return text
        var cn = halves.find(h => cjk.test(h)), en = halves.find(h => !cjk.test(h))
        if (!cn || !en) return text
        return (zh ? cn : en).trim()
    }
    function notesFor(md, zh) {
        var out = [], item = null, inPart = false
        function close() {
            if (!item) return
            var mine = item.length > 1 ? (item.find(l => cjk.test(l) === zh) || item[0]) : pick(item[0], " · ", zh)
            out.push("- " + mine)
            item = null
        }
        var lines = String(md || "").split("\n")
        for (var i = 0; i < lines.length; i++) {
            var raw = lines[i], line = raw.trim()
            if (/^#+\s*(Install|安装|Checksum|校验)/i.test(line)) break
            if (/^#{3,}\s/.test(line)) { close(); out.push(""); out.push("**" + pick(line.replace(/^#+\s*/, ""), " / ", zh) + "**"); out.push(""); inPart = true }
            else if (/^#{1,2}\s/.test(line)) continue
            else if (line.indexOf("- ") === 0 || line.indexOf("• ") === 0) { close(); item = [line.slice(2).trim()] }
            else if (line && item && /^\s/.test(raw)) item.push(line)
            else if (line) { close(); if (!inPart && cjk.test(line) === zh) { out.push(line.replace(/\*\*/g, "")); out.push("") } }
        }
        close()
        return out.join("\n").trim()
    }
    readonly property string notes: notesFor(done ? done.notes : info ? info.notes : "", I18n.language !== "en")

    // how fast the download goes, from two looks at its progress
    property real rate: 0
    property real lastDone: 0
    property double lastAt: 0
    Connections {
        target: Session
        function onUpdateStateChanged() {
            var now = Date.now(), d = Session.updateState.done || 0
            if (root.phase !== "downloading") { root.rate = 0; root.lastAt = 0; return }
            if (root.lastAt === 0 || d < root.lastDone) { root.lastDone = d; root.lastAt = now; return }
            if (now - root.lastAt >= 800) { root.rate = (d - root.lastDone) * 1000 / (now - root.lastAt); root.lastDone = d; root.lastAt = now }
        }
    }

    NextboxText {
        width: parent.width; wrapMode: Text.Wrap
        color: root.view === "failed" ? Theme.bad : root.view === "unconnected" || root.view === "ready" ? Theme.text : Theme.text2
        text: root.view === "failed" ? (root.done ? I18n.tf("新版本没能正常启动，已换回原来的 v{0}。", root.done.from) : "")
            : root.view === "updated" ? (root.done ? I18n.tf("从 v{0} 更新到 v{1}。", root.done.from, root.done.to) : "")
            : root.view === "unconnected" ? I18n.t("现在没有连接代理，从 GitHub 直接下载可能很慢或失败。")
            : root.view === "ready" ? I18n.t("重启 NextBox 即可完成更新。")
            : root.view === "downloading" ? "" : root.info ? I18n.tf("当前 {0}。下载后重启即可完成更新，设置和节点都会保留。", "v" + root.info.current) : ""
        visible: text !== ""
    }
    NextboxText {
        visible: text !== ""
        width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsSmall
        text: root.view === "failed" ? I18n.t("你的节点和设置没有变化。可以稍后再试，或者把诊断信息反馈给我们。")
            : root.view === "unconnected" ? I18n.t("连接后再下载会经过代理。")
            : root.view === "ready" ? I18n.t("原来连着的会自动连回；装了服务的会弹一次管理员确认来更新服务。") : ""
    }
    Column {
        visible: root.view === "downloading"
        width: parent.width; spacing: 8
        Rectangle {
            width: parent.width; height: 8; radius: 4; color: Theme.line
            Rectangle {
                width: parent.width * (Session.updateState.total > 0 ? Math.min(1, Session.updateState.done / Session.updateState.total) : 0); height: 8; radius: 4; color: Theme.accent
                Behavior on width { NumberAnimation { duration: Motion.base } }
            }
        }
        Item {
            width: parent.width; height: 18
            NextboxText { color: Theme.text3; font.pixelSize: Theme.fsSmall; tabular: true; text: Format.bytes(Session.updateState.done || 0) + " / " + Format.bytes(Session.updateState.total || 0) }
            NextboxText {
                anchors.horizontalCenter: parent.horizontalCenter
                visible: root.rate > 0
                color: Theme.text3; font.pixelSize: Theme.fsSmall; tabular: true
                text: Format.speed(root.rate) + (Session.updateState.total > 0 ? " · " + I18n.tf("还要约 {0} 秒", Math.max(1, Math.round((Session.updateState.total - Session.updateState.done) / root.rate))) : "")
            }
            NextboxText { anchors.right: parent.right; color: Theme.text3; font.pixelSize: Theme.fsSmall; text: Session.updateState.viaProxy ? I18n.t("经代理") : I18n.t("直接下载") }
        }
        NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsSmall; text: I18n.t("可以关掉这个窗口，下载在后台继续；下载好后会再提醒你。") }
    }
    NextboxText { visible: root.view === "offer" && root.phase === "error"; width: parent.width; wrapMode: Text.Wrap; color: Theme.bad; text: I18n.tf("上次下载失败：{0}", Session.updateState.error || "") }
    // what changed: under a line, as part of the dialog (it scrolls with it when long)
    Rectangle { visible: notesText.visible; width: parent.width; height: 1; color: Theme.line }
    Text {
        id: notesText
        visible: root.notes !== "" && (root.view === "offer" || root.view === "updated")
        width: parent.width
        text: root.notes
        textFormat: Text.MarkdownText
        wrapMode: Text.Wrap
        color: Theme.text
        font.family: Theme.font; font.pixelSize: Theme.fsSmall
        lineHeight: 1.25
    }
}
