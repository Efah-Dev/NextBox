import QtQuick
import QtQuick.Controls.Basic
import NextBox

// One stall, as the monitor recorded it (internal/stall): how long, whose
// fault, every probe on a time line, what each check found, and the log of
// that time. It can be copied, goes into a diagnostics package, and leads to
// where problems are reported. Nothing is sent by itself.
NextboxDialog {
    id: root
    property var record: null
    readonly property var info: record ? record.info || {} : ({})
    readonly property string verdict: record ? record.verdict || "" : ""
    readonly property bool ours: Session.stallOurs(verdict)
    readonly property var probes: record ? record.probes || [] : []
    function stamp(unix, form) { return Qt.formatDateTime(new Date(unix * 1000), form) }
    width: 640
    // (a stall that is still going on has no length yet)
    title: !record ? "" : record.end ? I18n.t("断流 %1").arg(record.dur) : I18n.t("还在断流")
    // what the node or the network did is not for us, nor is a record that says so itself
    // (noReport): such a record only closes (its report can still be copied)
    readonly property bool reportable: Session.stallToReport(record)
    // A note of this time that tells of something gone wrong. The others (连接 that were
    // reset, as the monitor does by itself) are what happened, not a failure. The note is a
    // text of the core, in the language it had then: known in Chinese and in the language shown.
    function badNote(text) { var zh = "重置没有成功"; return String(text).indexOf(zh) === 0 || String(text).indexOf(I18n.t(zh)) === 0 }
    readonly property bool notesBad: !!record && (record.notes || []).some(n => badNote(n.text))
    cancelText: reportable ? I18n.t("关闭") : ""
    confirmText: reportable ? I18n.t("去反馈") : I18n.t("知道了")
    onConfirmed: { if (record && reportable) Session.feedbackStall(record.id, Session.stallKeepHosts); close() }

    footLeft: [
        NextboxButton { text: I18n.t("复制报告"); icon: "copy"; onClicked: if (root.record) Session.copyStall(root.record.id, Session.stallKeepHosts) },
        NextboxButton {
            text: I18n.t("导出诊断包"); icon: "download"
            onClicked: {
                if (AppInfo.mock || !root.record) return
                Api.exportStallDiagnostics(root.record.id).then(function () { Session.notice(I18n.t("诊断包已生成"), "success"); Api.openDiagnosticsDir() }, Session.fail)
            }
        }
    ]

    // when, and what was going on
    Row {
        width: parent.width
        spacing: 8
        NextboxBadge {
            anchors.verticalCenter: parent.verticalCenter
            text: root.record ? root.record.label || I18n.t("正在判断") : ""
            tone: Session.stallNodes(root.verdict) ? "mid" : root.ours ? "bad" : root.verdict === "dns" || root.verdict === "tun" ? "accent" : "plain"
        }
        NextboxText {
            anchors.verticalCenter: parent.verticalCenter
            width: parent.width - x; elide: Text.ElideRight
            color: Theme.text2; font.pixelSize: Theme.fsSmall
            text: !root.record ? "" : [
                root.stamp(root.record.start, I18n.language === "en" ? "MMM d HH:mm:ss" : "M 月 d 日 HH:mm:ss") + (root.record.end ? " – " + root.stamp(root.record.end, "HH:mm:ss") : ""),
                root.info.mode, root.info.route, root.info.nodeType ? I18n.t("节点类型 ") + root.info.nodeType : ""
            ].filter(t => !!t).join(" · ")
        }
    }
    NextboxText {
        width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.35
        text: root.record ? root.record.text || "" : ""
    }

    // every probe, in order
    Rectangle {
        width: parent.width; height: 84
        radius: Theme.radiusSm; color: Theme.fill
        NextboxText { x: 14; y: 10; text: I18n.t("每一格是一次探测"); color: Theme.text3; font.pixelSize: Theme.fsFaint; font.weight: Font.Bold }
        Row {
            anchors { right: parent.right; rightMargin: 14 }
            y: 10
            spacing: 12
            Repeater {
                model: [{ c: Theme.good, t: I18n.t("通") }, { c: Theme.bad, t: I18n.t("不通") }, { c: Theme.text3, t: I18n.t("没探测") }]
                Row {
                    required property var modelData
                    spacing: 4
                    Rectangle { width: 8; height: 8; radius: 4; anchors.verticalCenter: parent.verticalCenter; color: modelData.c; opacity: modelData.c === Theme.text3 ? 0.45 : 1 }
                    NextboxText { text: modelData.t; color: Theme.text3; font.pixelSize: Theme.fsFaint }
                }
            }
        }
        Row {
            id: bars
            x: 14; y: 32; width: parent.width - 28; height: 26
            spacing: 3
            Repeater {
                model: root.probes
                Rectangle {
                    required property var modelData
                    width: Math.max(2, (bars.width - (root.probes.length - 1) * 3) / Math.max(1, root.probes.length))
                    height: modelData.s === 2 ? 9 : 26
                    anchors.bottom: parent.bottom
                    radius: 2
                    color: modelData.s === 1 ? Theme.good : modelData.s === 0 ? Theme.bad : Theme.text3
                    opacity: modelData.s === 2 ? 0.35 : 0.9
                }
            }
        }
        NextboxText { x: 14; y: 62; visible: root.probes.length > 0; text: root.probes.length ? root.stamp(root.probes[0].at, "HH:mm:ss") : ""; color: Theme.text3; font.pixelSize: Theme.fsFaint }
        NextboxText {
            anchors { right: parent.right; rightMargin: 14 }
            y: 62
            visible: root.probes.length > 0
            text: root.probes.length ? root.stamp(root.probes[root.probes.length - 1].at, "HH:mm:ss") : ""
            color: Theme.text3; font.pixelSize: Theme.fsFaint
        }
    }

    // what each check found
    Rectangle {
        width: parent.width; height: checkList.height + 12
        radius: Theme.radiusSm; color: Theme.fill
        Column {
            id: checkList
            x: 14; y: 6; width: parent.width - 28
            Repeater {
                model: !root.record ? [] : (root.record.checks || []).map(c => ({
                    ok: c.ok, label: c.kind === "node" && root.info.nodeName ? c.label + " · " + root.info.nodeName : c.label,
                    result: c.err ? c.result + "（" + c.err + "）" : c.result
                })).concat(root.record.pending > 0 ? [{ ok: false, label: I18n.t("卡住的连接"), result: I18n.t("%1 条一直没有收到数据").arg(root.record.pending) }] : [], [{
                    ok: !root.notesBad, label: I18n.t("这段时间里的变动"),
                    result: root.record.notes && root.record.notes.length ? root.record.notes.map(n => root.stamp(n.at, "HH:mm:ss") + " " + n.text).join("；") : I18n.t("没有换节点、换网络或休眠")
                }], root.record.endedBy ? [{ ok: true, label: I18n.t("结束于"), result: root.record.endedBy }] : [])
                Item {
                    required property var modelData
                    required property int index
                    width: checkList.width; height: 32
                    Rectangle { visible: index > 0; width: parent.width; height: 1; color: Theme.line; opacity: 0.6 }
                    Rectangle {
                        id: mark
                        width: 18; height: 18; radius: 9
                        anchors.verticalCenter: parent.verticalCenter
                        color: Theme.mix(modelData.ok ? Theme.good : Theme.bad, Theme.cardSolid, 0.16)
                        NextboxIcon { anchors.centerIn: parent; name: modelData.ok ? "check" : "close"; size: 11; color: modelData.ok ? Theme.good : Theme.bad }
                    }
                    NextboxText { x: 28; width: Math.min(implicitWidth, parent.width * 0.55); elide: Text.ElideRight; anchors.verticalCenter: parent.verticalCenter; text: modelData.label }
                    NextboxText {
                        anchors { right: parent.right; verticalCenter: parent.verticalCenter }
                        width: Math.min(implicitWidth, parent.width * 0.45 - 28); elide: Text.ElideRight
                        horizontalAlignment: Text.AlignRight
                        text: modelData.result
                        color: modelData.ok ? Theme.text3 : Theme.bad
                        font.weight: modelData.ok ? Font.Medium : Font.Bold
                        font.pixelSize: Theme.fsSmall
                    }
                }
            }
        }
    }

    // the log of that time
    Rectangle {
        width: parent.width; height: 150
        radius: Theme.radiusSm; color: Theme.dark ? "#14161c" : "#1f2430"; clip: true
        Flickable {
            acceptedButtons: Qt.NoButton
            ScrollBar.vertical: NextboxScrollBar {}
            anchors { fill: parent; margins: 10 }
            contentHeight: logText.implicitHeight
            boundsBehavior: Flickable.StopAtBounds
            Text {
                id: logText
                width: parent.width - 8
                text: root.record && root.record.logs ? root.record.logs.join("\n") : ""
                textFormat: Text.PlainText
                wrapMode: Text.WrapAnywhere
                color: "#e5e7eb"
                font.family: Theme.mono; font.pixelSize: Theme.fsFaint; lineHeight: 1.35
            }
        }
    }
    Item {
        width: parent.width; height: Math.max(keep.height, privacy.height)
        NextboxText {
            id: privacy
            anchors.verticalCenter: parent.verticalCenter
            width: parent.width - keep.width - 16; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsFaint
            text: (root.record && root.record.snapshot ? I18n.t("这条记录带有内核当时的运行快照，在诊断包里。") : "")
                + I18n.t("节点地址、密码和订阅链接都已遮住，节点名不会写进报告。报告不会自动发送。")
        }
        Row {
            id: keep
            anchors { right: parent.right; verticalCenter: parent.verticalCenter }
            spacing: 8
            NextboxText { anchors.verticalCenter: parent.verticalCenter; text: I18n.t("保留访问的域名"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
            NextboxSwitch { anchors.verticalCenter: parent.verticalCenter; checked: Session.stallKeepHosts; onToggled: on => Session.stallHosts(on) }
        }
    }
}
