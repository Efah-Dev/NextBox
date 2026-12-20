import QtQuick
import QtQuick.Controls.Basic
import NextBox

// The report of a serious error, or of an error the user wants to tell about:
// what happened, with what, and the lines that say more. It can be copied,
// goes into a diagnostics package, and leads to where problems are reported.
// Nothing is sent by itself.
// report: { kind: "core" | "app" | "ui" | "error", what, time, version, doing, detail }
NextboxDialog {
    id: root
    property var report: null
    readonly property string kind: report ? report.kind : ""
    readonly property bool serious: kind !== "" && kind !== "error"
    width: 560
    title: serious ? I18n.t("啊哦，NextBox 遇到了严重错误") : I18n.t("报告这个问题")
    cancelText: kind === "core" && !Session.running ? I18n.t("关闭") : ""
    confirmText: kind === "core" && !Session.running ? I18n.t("重新连接") : I18n.t("好的")
    onConfirmed: { if (kind === "core" && !Session.running && !Session.busy) Session.toggle(); close() }
    readonly property string when: report ? Qt.formatDateTime(new Date(report.time * 1000), "yyyy-MM-dd HH:mm:ss") : ""
    readonly property string asText: !report ? "" : [
        (serious ? "NextBox crash report" : "NextBox error report"),
        "what: " + report.what, "time: " + when, "version: " + report.version,
        report.doing ? "running: " + report.doing : "", "", report.detail || ""
    ].filter((l, i) => l !== "" || i === 5).join("\n")

    footLeft: [
        NextboxButton { text: I18n.t("复制报告"); icon: "copy"; onClicked: { AppInfo.setClipboardText(root.asText); Session.notice(I18n.t("报告已复制"), "success") } },
        NextboxButton {
            text: I18n.t("导出诊断包"); icon: "download"
            onClicked: Api.exportDiagnostics(root.report ? root.report.what : "").then(function () { Session.notice(I18n.t("诊断包已生成"), "success"); Api.openDiagnosticsDir() }, Session.fail)
        },
        NextboxButton { text: I18n.t("去反馈"); onClicked: Api.openURL("https://github.com/Efah-Dev/NextBox/issues/new") }
    ]

    NextboxText {
        width: parent.width; wrapMode: Text.Wrap; color: Theme.text2
        text: root.kind === "core" ? I18n.t("代理内核意外退出，连接已经断开。你的节点和设置没有丢。")
            : root.kind === "app" ? I18n.t("NextBox 上次运行时意外退出了。你的节点和设置没有丢，可以继续使用。")
            : root.kind === "ui" ? I18n.t("界面上次意外退出了。你的节点和设置没有丢，可以继续使用。")
            : I18n.t("把下面的报告和诊断包一起发给我们，方便查出原因。")
    }
    Rectangle {
        width: parent.width; height: facts.height + 20
        radius: Theme.radiusSm; color: Theme.fill
        Column {
            id: facts
            x: 14; y: 10; width: parent.width - 28; spacing: 4
            Repeater {
                model: !root.report ? [] : [
                    { k: I18n.t("发生了什么"), v: root.report.what },
                    { k: I18n.t("时间"), v: root.when },
                    { k: I18n.t("版本"), v: root.report.version },
                    { k: I18n.t("当时在做"), v: root.report.doing || "" }
                ].filter(r => r.v !== "")
                Item {
                    required property var modelData
                    width: facts.width; height: Math.max(20, factValue.height)
                    NextboxText { width: 84; text: modelData.k; color: Theme.text3; font.pixelSize: Theme.fsSmall }
                    NextboxText { id: factValue; x: 92; width: parent.width - 92; wrapMode: Text.Wrap; text: modelData.v; font.pixelSize: Theme.fsSmall }
                }
            }
        }
    }
    Rectangle {
        visible: !!root.report && !!root.report.detail
        width: parent.width; height: 170
        radius: Theme.radiusSm; color: Theme.dark ? "#14161c" : "#1f2430"; clip: true
        Flickable {
            acceptedButtons: Qt.NoButton
            ScrollBar.vertical: NextboxScrollBar {}
            anchors { fill: parent; margins: 10 }
            contentHeight: detailText.implicitHeight
            boundsBehavior: Flickable.StopAtBounds
            Text {
                id: detailText
                width: parent.width - 8
                text: root.report ? root.report.detail || "" : ""
                textFormat: Text.PlainText
                wrapMode: Text.WrapAnywhere
                color: "#e5e7eb"
                font.family: Theme.mono; font.pixelSize: Theme.fsFaint; lineHeight: 1.35
            }
        }
    }
    NextboxText {
        width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsFaint
        text: I18n.t("报告里不含节点地址、密码和订阅链接，这些都会被遮住。报告不会自动发送，是否反馈由你决定。")
    }
}
