import QtQuick
import NextBox

// 诊断: a report for a bug the user wants to tell about. NextBox writes it
// to a file and sends nothing itself.
Column {
    id: root
    spacing: 14
    property string summary
    property string lastPath
    property bool working: false
    Component.onCompleted: if (!AppInfo.mock) Api.diagnosticsSummary().then(s => summary = s, function () {})

    NextboxCard {
        title: I18n.t("环境摘要")
        width: parent.width; height: implicitHeight
        actions: NextboxButton { kind: "ghost"; small: true; icon: "copy"; text: I18n.t("复制"); onClicked: { AppInfo.setClipboardText(root.summary); Session.notice(I18n.t("已复制环境摘要"), "success") } }
        Column {
            width: parent.width
            spacing: 8
            Rectangle {
                width: parent.width; height: sumText.implicitHeight + 20
                radius: Theme.radiusSm; color: Theme.fill
                Text { id: sumText; x: 10; y: 10; width: parent.width - 20; text: root.summary || "…"; color: Theme.text; font.family: Theme.mono; font.pixelSize: Theme.fsSmall; lineHeight: 1.5; wrapMode: Text.WrapAnywhere; textFormat: Text.PlainText }
            }
            NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsSmall; text: I18n.t("只有版本、系统和开关状态，可以直接贴到群里或问题反馈里。") }
        }
    }

    NextboxCard {
        title: I18n.t("诊断包")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            spacing: 10
            NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text2; lineHeight: 1.4
                          text: I18n.t("生成一个 zip 文件，里面是最近的日志、设置和节点的类型信息。NextBox 不会上传它：文件保存在本机，由你检查后决定发给谁。") }
            Grid {
                width: parent.width; columns: 2; columnSpacing: 20; rowSpacing: 4
                Column {
                    width: (parent.width - 20) / 2; spacing: 3
                    NextboxText { text: I18n.t("包含"); color: Theme.good; font.weight: Font.Bold; font.pixelSize: Theme.fsSmall }
                    Repeater {
                        model: [I18n.t("版本、系统、是否管理员、服务状态"), I18n.t("最近 2000 行日志（已脱敏）"), I18n.t("各项设置的开关和选项"), I18n.t("每个节点的协议、传输方式、延迟"), I18n.t("开机自启的记录")]
                        NextboxText { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "· " + modelData; font.pixelSize: Theme.fsSmall }
                    }
                }
                Column {
                    width: (parent.width - 20) / 2; spacing: 3
                    NextboxText { text: I18n.t("不包含"); color: Theme.bad; font.weight: Font.Bold; font.pixelSize: Theme.fsSmall }
                    Repeater {
                        model: [I18n.t("订阅地址"), I18n.t("节点的服务器地址、密码、UUID、密钥"), I18n.t("节点和分组的名称"), I18n.t("规则里的域名、DNS 覆盖的内容"), I18n.t("公网 IP 的后两段、Windows 用户名")]
                        NextboxText { required property string modelData; width: parent.width; wrapMode: Text.Wrap; text: "· " + modelData; font.pixelSize: Theme.fsSmall }
                    }
                }
            }
            NextboxText { text: I18n.t("出问题前在做什么（选填，同样会脱敏）"); color: Theme.text2; font.pixelSize: Theme.fsSmall; topPadding: 4 }
            NextboxTextArea { id: note; width: parent.width; height: 70; input.font.family: Theme.font }
            Row {
                spacing: 8
                NextboxButton {
                    kind: "primary"; icon: "download"
                    text: root.working ? I18n.t("正在生成…") : I18n.t("生成诊断包")
                    enabled: !root.working
                    onClicked: {
                        root.working = true
                        Api.exportDiagnostics(note.text).then(function (p) { root.working = false; root.lastPath = p; Session.notice(I18n.t("诊断包已生成"), "success") },
                                                              function (e) { root.working = false; Session.fail(e) })
                    }
                }
                NextboxButton { icon: "folder"; text: I18n.t("打开所在文件夹"); onClicked: Api.openDiagnosticsDir().catch(Session.fail) }
                NextboxButton { icon: "link"; text: I18n.t("去 GitHub 反馈"); onClicked: Api.openURL("https://github.com/Efah-Dev/NextBox/issues/new") }
            }
            NextboxText { visible: root.lastPath; width: parent.width; wrapMode: Text.WrapAnywhere; color: Theme.text3; font.family: Theme.mono; font.pixelSize: Theme.fsFaint; text: root.lastPath }
            NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsSmall
                          text: I18n.t("GitHub 上的问题是公开的。脱敏按已知的节点和规则内容进行，无法保证万无一失：发送前请打开 zip 看一眼 log.txt。") }
        }
    }

    // 流畅度: a measured answer to "is it running at the screen's rate?", and a
    // recording to send when it is not.
    NextboxCard {
        id: smoothCard
        title: I18n.t("流畅度")
        width: parent.width; height: implicitHeight
        property bool testing: false
        readonly property var sum: Perf.summary
        function num(v, digits) { return v === undefined ? "—" : Number(v).toFixed(digits === undefined ? 1 : digits) }
        Timer { id: testTimer; interval: 5000; onTriggered: { smoothCard.testing = false; Perf.stop() } }
        Column {
            width: parent.width
            spacing: 10
            NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text2; lineHeight: 1.4
                          text: I18n.t("「开始测试」会播放 5 秒连续动画并逐帧计时，结束后给出实测帧率。数字低于显示器刷新率时，把生成的文件发给开发者。") }
            // what moves during the test: a block across the card, a ring turning, a bar fading
            Rectangle {
                width: parent.width; height: 64; radius: Theme.radiusSm; color: Theme.fill; clip: true
                Rectangle {
                    id: runner
                    x: 12; y: 12; width: 40; height: 40; radius: 10
                    gradient: Gradient { orientation: Gradient.Horizontal; GradientStop { position: 0; color: Theme.accent } GradientStop { position: 1; color: Theme.duo ? Theme.accentSecond : Theme.accent } }
                    SequentialAnimation on x {
                        running: smoothCard.testing
                        loops: Animation.Infinite
                        NumberAnimation { from: 12; to: runner.parent.width - 52; duration: 1100; easing.type: Easing.InOutSine }
                        NumberAnimation { from: runner.parent.width - 52; to: 12; duration: 1100; easing.type: Easing.InOutSine }
                    }
                    RotationAnimation on rotation { running: smoothCard.testing; loops: Animation.Infinite; from: 0; to: 360; duration: 1600 }
                }
                // thin lines that pass quickly: a missed refresh shows as a jump
                Repeater {
                    model: 6
                    Rectangle {
                        required property int index
                        width: 2; height: 64; color: Theme.fade(Theme.text3, 0.5)
                        NumberAnimation on x { running: smoothCard.testing; loops: Animation.Infinite; from: -20 - index * 90; to: 1400 - index * 90; duration: 1800 }
                    }
                }
                NextboxText { visible: !smoothCard.testing; anchors.centerIn: parent; text: I18n.t("测试时这里会有方块和竖线匀速移动，可以同时用眼睛看是否平滑"); color: Theme.text3; font.pixelSize: Theme.fsSmall }
            }
            Row {
                spacing: 8
                NextboxButton {
                    kind: "primary"; icon: "zap"
                    text: smoothCard.testing ? I18n.t("正在测试…") : I18n.t("开始测试（5 秒）")
                    enabled: !Perf.recording
                    onClicked: { smoothCard.testing = true; Perf.start("smoothness test"); testTimer.restart() }
                }
                NextboxButton {
                    icon: Perf.recording && !smoothCard.testing ? "close" : "logs"
                    text: Perf.recording && !smoothCard.testing ? I18n.t("停止录制") : I18n.t("手动录制")
                    enabled: !smoothCard.testing
                    onClicked: { if (Perf.recording) Perf.stop(); else { Perf.start("manual"); Session.notice(I18n.t("开始录制。现在去操作觉得卡的地方，回来点「停止录制」，或按 Ctrl+Shift+R"), "info") } }
                }
                NextboxButton { icon: "folder"; text: I18n.t("打开文件夹"); onClicked: Perf.openFolder() }
            }
            NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsSmall
                          text: I18n.t("手动录制可以在任何页面用 Ctrl+Shift+R 开始和停止，Ctrl+Shift+M 打一个标记（比如「现在切页」）。录制中窗口右上角有红点。文件里只有计时和显示器、显卡信息。") }

            // the last result
            Rectangle {
                visible: smoothCard.sum.measured !== undefined && !Perf.recording
                width: parent.width; height: result.height + 20
                radius: Theme.radiusSm; color: Theme.fill
                Column {
                    id: result
                    x: 12; y: 10; width: parent.width - 24; spacing: 4
                    Row {
                        spacing: 10
                        NextboxText { text: smoothCard.num(smoothCard.sum.fps) + I18n.t(" 帧/秒"); font.pixelSize: 22; font.weight: Font.Bold
                                      color: smoothCard.sum.fps === undefined ? Theme.text : smoothCard.sum.fps >= smoothCard.sum.refreshHz * 0.95 ? Theme.good : smoothCard.sum.fps >= smoothCard.sum.refreshHz * 0.75 ? Theme.mid : Theme.bad }
                        NextboxText { anchors.baseline: parent.children[0].baseline; text: I18n.t("显示器 ") + smoothCard.num(smoothCard.sum.refreshHz, 0) + " Hz"; color: Theme.text2 }
                    }
                    NextboxText { width: parent.width; wrapMode: Text.Wrap; font.family: Theme.mono; font.pixelSize: Theme.fsSmall; color: Theme.text2; lineHeight: 1.4
                                  text: I18n.t("帧间隔 中位 ") + smoothCard.num(smoothCard.sum.medianMs, 2) + " ms · p95 " + smoothCard.num(smoothCard.sum.p95Ms, 2) + " · p99 " + smoothCard.num(smoothCard.sum.p99Ms, 2) + I18n.t(" · 最长 ") + smoothCard.num(smoothCard.sum.worstMs, 1) + " ms\n"
                                      + I18n.t("迟到 ") + (smoothCard.sum.late || 0) + I18n.t(" 帧（其中跳过两次刷新以上 ") + (smoothCard.sum.veryLate || 0) + I18n.t(" 帧） / 共 ") + (smoothCard.sum.measured || 0) + I18n.t(" 帧\n")
                                      + I18n.t("每帧耗时 同步 ") + smoothCard.num(smoothCard.sum.syncMs, 2) + I18n.t(" · 绘制 ") + smoothCard.num(smoothCard.sum.renderMs, 2) + I18n.t(" · 呈现 ") + smoothCard.num(smoothCard.sum.presentMs, 2) + " ms" }
                    NextboxText { width: parent.width; wrapMode: Text.WrapAnywhere; color: Theme.text3; font.family: Theme.mono; font.pixelSize: Theme.fsFaint; text: Perf.lastFile }
                }
            }
        }
    }

    // 渲染实验: other ways of drawing the interface, to find which one is smooth
    // on this computer. They take effect the next time NextBox starts.
    NextboxCard {
        id: lab
        title: I18n.t("渲染实验")
        width: parent.width; height: implicitHeight
        actions: NextboxButton { kind: "ghost"; small: true; text: I18n.t("全部恢复默认"); onClicked: Perf.resetOptions() }
        readonly property var rows: [
            { key: "backend", label: I18n.t("图形接口"), hint: I18n.t("默认 Direct3D 11"), options: [["", I18n.t("默认")], ["d3d11", "Direct3D 11"], ["d3d12", "Direct3D 12"], ["vulkan", "Vulkan"], ["opengl", "OpenGL"]] },
            { key: "renderLoop", label: I18n.t("渲染线程"), hint: I18n.t("默认在独立线程绘制"), options: [["", I18n.t("默认")], ["threaded", I18n.t("独立线程")], ["basic", I18n.t("界面线程")]] },
            { key: "animation", label: I18n.t("动画计时"), hint: I18n.t("默认按真实时间推进"), options: [["", I18n.t("默认")], ["elapsed", I18n.t("按真实时间")], ["vsync", I18n.t("按刷新间隔")]] },
            { key: "vsync", label: I18n.t("垂直同步"), hint: I18n.t("关闭后不等显示器刷新，可能撕裂"), options: [["", I18n.t("开启")], ["off", I18n.t("关闭")]] },
            { key: "alpha", label: I18n.t("透明窗口"), hint: I18n.t("关闭后 Mica 不可用，窗口合成方式不同"), options: [["", I18n.t("开启")], ["off", I18n.t("关闭")]] },
            { key: "text", label: I18n.t("文字渲染"), hint: I18n.t("默认使用系统渲染"), options: [["", I18n.t("默认")], ["native", I18n.t("系统")], ["qt", "Qt"], ["curve", I18n.t("曲线")]] }
        ]
        Column {
            width: parent.width
            NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text2; bottomPadding: 6; lineHeight: 1.4
                          text: I18n.t("流畅度不对时，逐项换一种试：改一项，退出并重新打开 NextBox，再跑一次上面的测试。每次测试的文件里都记着当时用的是哪一套。") }
            Repeater {
                model: lab.rows
                NextboxSettingRow {
                    id: labRow
                    required property var modelData
                    required property int index
                    label: modelData.label
                    hint: modelData.hint + I18n.t(" · 当前生效：") + (Perf.active[modelData.key] || I18n.t("默认"))
                    last: index === lab.rows.length - 1
                    NextboxSelect {
                        width: Theme.controlWidth
                        value: Perf.options[labRow.modelData.key] || ""
                        options: labRow.modelData.options.map(o => ({ value: o[0], label: o[1] }))
                        onChosen: v => Perf.setOption(labRow.modelData.key, v)
                    }
                    NextboxText { visible: (Perf.options[labRow.modelData.key] || "") !== "" ; anchors.verticalCenter: parent.verticalCenter; text: I18n.t("重启后生效"); color: Theme.mid; font.pixelSize: Theme.fsSmall }
                }
            }
            Row {
                topPadding: 8
                spacing: 8
                NextboxButton { text: I18n.t("退出 NextBox"); onClicked: Session.quit() }
                NextboxText { anchors.verticalCenter: parent.verticalCenter; text: I18n.t("退出后重新打开，新的设置才会生效"); color: Theme.text3; font.pixelSize: Theme.fsSmall }
            }
        }
    }

    NextboxCard {
        title: I18n.t("调试")
        width: parent.width; height: implicitHeight
        NextboxSettingRow {
            label: I18n.t("调试浮层"); hint: I18n.t("显示帧时间、内存、渲染方式和最近一次内核调用。快捷键 Ctrl+Shift+D"); last: true
            NextboxButton { text: I18n.t("显示 / 隐藏"); onClicked: Session.debugToggle() }
        }
    }
}
