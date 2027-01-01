import QtQuick
import NextBox

// 断流与诊断: the stall monitor with what it recorded, and a report for a bug
// the user wants to tell about (NextBox writes it to a file and sends nothing
// itself). (3.1.1: a section of its own again, out of 日志与诊断.)
Column {
    id: root
    spacing: 14
    property string summary
    property string lastPath
    property bool working: false
    property bool advanced: false
    function unfold() { advanced = true }
    function probe(what) { if (what === "advanced") advanced = true; else if (what === "clear") stalls = stalls.filter(s => !s.end) }
    Component.onCompleted: { if (!AppInfo.mock) Api.diagnosticsSummary().then(s => summary = s, function () {}); loadStalls() }
    // the stalls the monitor has kept (internal/stall), the newest first
    property var stalls: []
    function loadStalls() {
        if (AppInfo.mock) { stalls = Mock.stalls; return }
        Api.stallRecords().then(l => stalls = l || [], function () {})
    }
    function stallDay(unix) {
        var d = new Date(unix * 1000), today = new Date(), day = 86400000
        var days = Math.round((new Date(today.getFullYear(), today.getMonth(), today.getDate()) - new Date(d.getFullYear(), d.getMonth(), d.getDate())) / day)
        var time = Qt.formatDateTime(d, "HH:mm:ss")
        return days === 0 ? I18n.t("今天 ") + time : days === 1 ? I18n.t("昨天 ") + time : Qt.formatDateTime(d, I18n.language === "en" ? "MMM d HH:mm" : "M 月 d 日 HH:mm")
    }
    Connections { target: Session; function onStallChanged() { root.loadStalls() } }

    NextboxCard {
        title: I18n.t("断流监控")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow {
                label: I18n.t("断流监控"); hint: I18n.t("连接着却不通的时候，记下当时的情况并判断原因。平时只看内核里的连接，不额外发请求")
                NextboxSwitch { checked: !Session.settings.stallMonitorOff; onToggled: on => Session.patch({ stallMonitorOff: !on }) }
            }
            // (3.1.1) what the monitor does about it by itself; off, it only watches and records
            NextboxSettingRow {
                label: I18n.t("自动恢复"); hint: I18n.t("查出只是旧连接断了时，重置当前节点的连接；不行再重置全部代理连接。直连的连接不动")
                shown: !Session.settings.stallMonitorOff
                NextboxSwitch { checked: !Session.settings.stallNoRecover; onToggled: on => Session.patch({ stallNoRecover: !on }) }
            }
            NextboxSettingRow {
                label: I18n.t("恢复后提示"); hint: I18n.t("断流结束后在首页提示一次"); last: true
                shown: !Session.settings.stallMonitorOff
                NextboxSwitch { checked: !Session.settings.stallQuiet; onToggled: on => Session.patch({ stallQuiet: !on }) }
            }
        }
    }

    NextboxCard {
        title: I18n.t("最近的断流")
        width: parent.width; height: implicitHeight
        actions: NextboxButton {
            visible: root.stalls.length > 0
            kind: "ghost"; small: true; icon: "trash"; text: I18n.t("清空")
            // (the record of a stall that is still going on stays: the core keeps it too)
            onClicked: { if (AppInfo.mock) root.stalls = root.stalls.filter(s => !s.end); else Api.clearStalls().then(root.loadStalls, Session.fail) }
        }
        Column {
            width: parent.width
            NextboxText { visible: root.stalls.length === 0; height: 40; verticalAlignment: Text.AlignVCenter; color: Theme.text3; text: I18n.t("还没有记录到断流") }
            Repeater {
                model: root.stalls
                Item {
                    id: stallRow
                    required property var modelData
                    required property int index
                    // (3.1.1) a stall shows from the moment it is declared: still going on (no end
                    // yet, and no verdict until its checks are through); and how it ended, when
                    // something other than the connection coming back ended it
                    readonly property bool going: !modelData.end
                    readonly property string how: modelData.interrupted ? I18n.t("程序退出时还没恢复") : modelData.endedBy ? I18n.tf("结束于：{0}", modelData.endedBy) : ""
                    width: parent.width; height: how ? 58 : 44
                    Rectangle { visible: stallRow.index > 0; width: parent.width; height: 1; color: Theme.line; opacity: 0.6 }
                    Item {
                        id: stallLine
                        y: stallRow.how ? 4 : 0
                        width: parent.width; height: stallRow.how ? 34 : 44
                        NextboxText { anchors.verticalCenter: parent.verticalCenter; width: 150; text: root.stallDay(stallRow.modelData.start); color: Theme.text2; font.pixelSize: Theme.fsSmall }
                        NextboxText { x: 158; anchors.verticalCenter: parent.verticalCenter; width: 96; text: stallRow.going ? I18n.t("还在断流") : stallRow.modelData.dur; color: stallRow.going ? Theme.mid : Theme.text; font.weight: Font.Bold }
                        NextboxBadge {
                            x: 262; anchors.verticalCenter: parent.verticalCenter
                            readonly property string v: stallRow.modelData.verdict || ""
                            text: stallRow.modelData.label || I18n.t("正在判断")
                            tone: Session.stallNodes(v) ? "mid" : Session.stallOurs(v) ? "bad" : v === "dns" || v === "tun" ? "accent" : "plain"
                        }
                        NextboxButton { anchors { right: parent.right; verticalCenter: parent.verticalCenter } kind: "ghost"; small: true; text: I18n.t("查看"); onClicked: Session.openStall(stallRow.modelData.id) }
                    }
                    NextboxText { visible: stallRow.how !== ""; y: 34; width: parent.width - 60; text: stallRow.how; color: Theme.text3; font.pixelSize: Theme.fsFaint }
                }
            }
            NextboxText {
                width: parent.width; wrapMode: Text.Wrap; topPadding: 8; color: Theme.text3; font.pixelSize: Theme.fsSmall
                text: I18n.t("记录只存在这台电脑上，保留最近 20 条、最多 7 天，不会自动发送。")
            }
        }
    }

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

    // 高级: what is for finding out why the interface itself misbehaves, folded away.
    // A search for one of these opens it (unfold).
    NextboxCard {
        title: I18n.t("高级")
        width: parent.width; height: implicitHeight
        NextboxSettingRow {
            label: I18n.t("渲染实验和调试"); hint: I18n.t("界面不流畅或显示不对时用，平时不用打开"); last: true
            NextboxButton { kind: "ghost"; small: true; text: root.advanced ? I18n.t("收起") : I18n.t("展开"); Accessible.name: I18n.t("高级"); onClicked: root.advanced = !root.advanced }
        }
    }
    NextboxReveal {
        shown: root.advanced
        width: parent.width
        contentHeight: advancedCards.height
        Column {
            id: advancedCards
            width: parent.width
            spacing: 14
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
                                  text: I18n.t("界面不流畅时，逐项换一种试：改一项，退出并重新打开 NextBox 再看。按 Ctrl+Shift+R 可以录一段帧时间，文件里记着当时用的是哪一套。") }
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
    }
}
