import QtQuick
import QtQuick.Controls.Basic
import NextBox
import "../../Format.js" as Format

Column {
    id: root
    spacing: 14
    property var locals: []
    function refresh() { Api.localBackups().then(l => locals = l || [], function () {}) }
    Component.onCompleted: if (!AppInfo.mock) refresh()
    function localPath(url) { return decodeURIComponent(String(url).replace(/^file:\/\/\//, "")) }

    // what goes into a backup, or is taken from one
    property bool optNodes: true
    property bool optRules: true
    property bool optAppearance: true
    property bool optSettings: true
    // how strong the backup password is (0 … 4), and what keeps the export from starting
    readonly property int strength: {
        var p = password.text, s = 0
        if (p.length >= 8) s++
        if (p.length >= 12) s++
        if (/[a-z]/.test(p) && /[A-Z]/.test(p)) s++
        if (/\d/.test(p) && /[^A-Za-z0-9]/.test(p)) s++
        return p ? Math.max(1, s) : 0
    }
    readonly property string exportProblem: !optNodes && !optRules && !optAppearance && !optSettings ? I18n.t("请至少选择一项内容")
        : password.text === "" ? "" : password.text.length < 6 ? I18n.t("密码至少 6 位") : password.text !== password2.text ? I18n.t("两次输入的密码不一致") : ""
    function options(password, replace) { return { nodes: optNodes, rules: optRules, appearance: optAppearance, settings: optSettings, password: password, replace: replace } }

    // One thing a backup can hold: a tile that is on or off. Four of them of
    // one width stand in a grid, so the row reads as one control.
    component Part: NextboxPressable {
        id: part
        property bool checked: true
        property string label
        property string icon
        signal toggled(bool on)
        implicitWidth: partRow.implicitWidth + 26
        height: 34
        pressScale: 0.97
        Accessible.role: Accessible.CheckBox
        Accessible.name: label
        Accessible.checkable: true
        Accessible.checked: checked
        onClicked: toggled(!checked)
        Rectangle {
            anchors.fill: parent
            radius: Theme.radiusSm
            color: part.checked ? Theme.accentSoft : part.hovered ? Theme.fillHover : Theme.fill
            border.width: 1
            border.color: part.checked ? Theme.accentLine : Theme.fade(Theme.line, 0)
            Behavior on color { ColorAnimation { duration: Motion.fast } }
            Behavior on border.color { ColorAnimation { duration: Motion.fast } }
        }
        Row {
            id: partRow
            x: 10
            anchors.verticalCenter: parent.verticalCenter
            spacing: 8
            NextboxIcon {
                name: part.icon; size: 15; anchors.verticalCenter: parent.verticalCenter
                color: part.checked ? Theme.accent : Theme.text3
                Behavior on color { ColorAnimation { duration: Motion.fast } }
            }
            NextboxText {
                text: part.label; anchors.verticalCenter: parent.verticalCenter
                color: part.checked ? Theme.text : Theme.text3
                Behavior on color { ColorAnimation { duration: Motion.fast } }
            }
        }
        // the tick of a part that is included
        Rectangle {
            anchors { right: parent.right; rightMargin: 9; verticalCenter: parent.verticalCenter }
            width: 16; height: 16; radius: 8
            color: part.checked ? Theme.accent : Theme.fade(Theme.accent, 0)
            border.width: part.checked ? 0 : 1.5
            border.color: Theme.inputBorder
            Behavior on color { ColorAnimation { duration: Motion.fast } }
            NextboxIcon {
                anchors.centerIn: parent; name: "check"; size: 10; color: "#ffffff"
                scale: part.checked ? 1 : 0
                Behavior on scale { NumberAnimation { duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeBounce } }
            }
        }
    }


    // One of the page's main actions: a wide button with an icon tile, what it
    // does and a line about it. Two of them stand side by side.
    component Big: NextboxPressable {
        id: big
        property string icon
        property string title
        property string sub
        // what it needs; two side by side take the taller one's height
        readonly property real wanted: Math.max(72, bigText.height + 24)
        height: wanted
        pressScale: 0.985
        Accessible.name: title
        Accessible.description: sub
        Rectangle {
            anchors.fill: parent
            radius: Theme.radiusSm + 2
            color: big.pressed ? Theme.fillPress : big.hovered ? Theme.fillHover : Theme.cardSolid
            border.width: 1
            border.color: big.hovered ? Theme.accentLine : Theme.inputBorder
            Behavior on color { ColorAnimation { duration: Motion.fast } }
            Behavior on border.color { ColorAnimation { duration: Motion.fast } }
        }
        Rectangle {
            id: bigTile
            x: 14; anchors.verticalCenter: parent.verticalCenter
            width: 40; height: 40; radius: 10
            color: Theme.accentSoft
            NextboxIcon { anchors.centerIn: parent; name: big.icon; size: 20; color: Theme.accent }
        }
        Column {
            id: bigText
            anchors { left: bigTile.right; leftMargin: 12; right: parent.right; rightMargin: 14; verticalCenter: parent.verticalCenter }
            spacing: 2
            NextboxText { width: parent.width; text: big.title; font.weight: Theme.semiBold; elide: Text.ElideRight }
            NextboxText { width: parent.width; text: big.sub; color: Theme.text3; font.pixelSize: Theme.fsSmall; wrapMode: Text.Wrap; lineHeight: 1.2 }
        }
    }
    // a numbered step of a dialog: what to do, and what belongs to it under that
    // A step of a dialog that is done in order: its number on a line that runs
    // down to the next step, and what belongs to it beside the line. The dot
    // fills with a tick once the step is done.
    component Step: Item {
        id: stepBox
        property string no
        property string title
        property string note
        property bool done: false
        property bool last: false
        default property alias content: stepBody.data
        width: parent ? parent.width : 0
        height: stepCol.height + (last ? 0 : 18)
        Rectangle { visible: !stepBox.last; x: 11; y: 28; width: 2; height: parent.height - 32; radius: 1; color: Theme.inputBorder }
        Rectangle {
            width: 24; height: 24; radius: 12
            color: stepBox.done ? Theme.accent : Theme.accentSoft
            Behavior on color { ColorAnimation { duration: Motion.base } }
            NextboxText { anchors.centerIn: parent; text: stepBox.no; color: Theme.dark ? Theme.mix(Theme.accent, Theme.white, 0.75) : Theme.btnAccent; font.pixelSize: Theme.fsSmall; font.weight: Font.Bold; opacity: stepBox.done ? 0 : 1; Behavior on opacity { NumberAnimation { duration: Motion.fast } } }
            NextboxIcon { anchors.centerIn: parent; name: "check"; size: 14; stroke: 2.6; color: Theme.white; opacity: stepBox.done ? 1 : 0; scale: stepBox.done ? 1 : 0.6; Behavior on opacity { NumberAnimation { duration: Motion.fast } } Behavior on scale { NumberAnimation { duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeBounce } } }
        }
        Column {
            id: stepCol
            x: 38
            width: parent.width - 38
            spacing: 6
            NextboxText { width: parent.width; height: 24; verticalAlignment: Text.AlignVCenter; text: stepBox.title; font.weight: Theme.semiBold; elide: Text.ElideRight }
            NextboxText { visible: stepBox.note !== ""; width: parent.width; text: stepBox.note; color: Theme.text3; font.pixelSize: Theme.fsSmall; wrapMode: Text.Wrap; lineHeight: 1.25 }
            Column { id: stepBody; width: parent.width; spacing: 8; visible: children.length > 0 }
        }
    }
    // a quiet action in a line of text: a word, with an icon when it is the one to reach for
    component Quiet: NextboxPressable {
        id: quiet
        property string text
        property string icon
        property bool strong: false
        readonly property color tone: strong || hovered ? (Theme.dark ? Theme.mix(Theme.accent, Theme.white, 0.75) : Theme.btnAccent) : Theme.text3
        width: quietRow.width; height: 22
        Accessible.name: text
        Row {
            id: quietRow
            anchors.verticalCenter: parent.verticalCenter
            spacing: 4
            NextboxIcon { visible: quiet.icon !== ""; anchors.verticalCenter: parent.verticalCenter; name: quiet.icon; size: 13; color: quiet.tone }
            NextboxText { anchors.verticalCenter: parent.verticalCenter; text: quiet.text; color: quiet.tone; font.pixelSize: Theme.fsSmall; font.weight: quiet.strong ? Theme.semiBold : Font.Normal; Behavior on color { ColorAnimation { duration: Motion.fast } } }
        }
    }

    NextboxCard {
        title: I18n.t("备份文件")
        width: parent.width; height: implicitHeight
        // WebDAV: its settings, its files and its state (the dialogs are its own; it takes no room here)
        WebdavSection { id: dav; onRestored: (path, pwd) => root.importFrom(path, false, pwd) }
        Column {
            width: parent.width
            Row {
                width: parent.width
                spacing: 12
                bottomPadding: 12
                Big { id: bigOut; width: (parent.width - 12) / 2; height: Math.max(wanted, bigIn.wanted); icon: "upload"; title: I18n.t("导出备份…"); sub: I18n.t("节点、规则和设置存成一个文件，可加密码"); onClicked: exportDialog.open() }
                Big { id: bigIn; width: (parent.width - 12) / 2; height: Math.max(wanted, bigOut.wanted); icon: "download"; title: I18n.t("导入备份…"); sub: I18n.t("也能导入 NextBox for Android 的备份"); onClicked: root.importFromFile(false) }
            }
            NextboxDashes { width: parent.width }
            NextboxSettingRow {
                label: I18n.t("本机自动备份"); hint: I18n.t("每天第一次运行时保存一份，保留最近 7 份，用于误操作后找回")
                NextboxButton { text: I18n.t("查看和恢复…"); onClicked: { root.refresh(); localDialog.open() } }
                NextboxSwitch { anchors.verticalCenter: parent.verticalCenter; checked: !Session.settings.noLocalBackup; onToggled: on => Session.patch({ noLocalBackup: !on }) }
            }
            NextboxSettingRow {
                label: I18n.t("WebDAV 云备份"); last: true
                hint: dav.summary
                NextboxButton { text: I18n.t("设置…"); onClicked: dav.openSettings() }
                NextboxButton { visible: dav.ready; text: I18n.t("恢复…"); enabled: !dav.working; onClicked: dav.openFiles() }
                NextboxButton { visible: dav.ready; icon: "cloud"; text: dav.working ? I18n.t("请稍候…") : I18n.t("立即备份"); enabled: !dav.working; onClicked: dav.backupNow() }
            }
        }
    }

    NextboxCard {
        title: I18n.t("在电脑和手机之间传送")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            spacing: 10
            NextboxText { width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; color: Theme.text3; font.pixelSize: Theme.fsSmall
                          text: I18n.t("两台设备连同一个 Wi‑Fi 或热点，不经过任何服务器。手机上会显示 6 位数字，在电脑上输入即可。") }
            Row {
                width: parent.width
                spacing: 12
                Big { id: bigSend; width: (parent.width - 12) / 2; height: Math.max(wanted, bigTake.wanted); icon: "send"; title: I18n.t("发送到手机"); sub: I18n.t("把这台电脑的节点、规则发过去"); onClicked: lanDialog.start(true) }
                Big { id: bigTake; width: (parent.width - 12) / 2; height: Math.max(wanted, bigSend.wanted); icon: "download"; title: I18n.t("从手机接收"); sub: I18n.t("把手机上的节点、规则拿过来"); onClicked: lanDialog.start(false) }
            }
        }
    }

    // ---- 导出备份: what goes in, and the password
    NextboxDialog {
        id: exportDialog
        width: 520
        title: I18n.t("导出备份")
        confirmText: password.text !== "" ? I18n.t("加密导出") : I18n.t("导出到文件")
        confirmEnabled: root.exportProblem === ""
        onConfirmed: { if (root.exportToFile()) close() }
        NextboxText { text: I18n.t("包含的内容"); font.weight: Theme.semiBold }
        Grid {
            id: parts
            columns: 2
            spacing: 8
            readonly property real cell: (exportDialog.width - 40 - 8) / 2
            Part { id: pNodes; width: parts.cell; icon: "nodes"; label: I18n.t("节点与分组"); checked: root.optNodes; onToggled: on => root.optNodes = on }
            Part { id: pRules; width: parts.cell; icon: "route"; label: I18n.t("分流规则"); checked: root.optRules; onToggled: on => root.optRules = on }
            Part { id: pLook; width: parts.cell; icon: "palette"; label: I18n.t("外观"); checked: root.optAppearance; onToggled: on => root.optAppearance = on }
            Part { id: pRest; width: parts.cell; icon: "settings"; label: I18n.t("其他设置"); checked: root.optSettings; onToggled: on => root.optSettings = on }
        }
        NextboxText { text: I18n.t("备份密码"); font.weight: Theme.semiBold; topPadding: 6 }
        Row {
            spacing: 8
            NextboxTextField { id: password; width: parts.cell; password: true; placeholder: I18n.t("可不填") }
            NextboxTextField { id: password2; width: parts.cell; password: true; placeholder: I18n.t("再次输入"); enabled: password.text !== "" }
        }
        Row {
            visible: password.text !== ""
            spacing: 8
            // how strong the password is, in four steps
            Row {
                anchors.verticalCenter: parent.verticalCenter
                spacing: 3
                Repeater {
                    model: 4
                    Rectangle {
                        required property int index
                        width: 18; height: 4; radius: 2
                        color: index < root.strength ? (root.strength <= 1 ? Theme.bad : root.strength === 2 ? Theme.mid : Theme.good) : Theme.inputBorder
                    }
                }
            }
            NextboxText { text: I18n.t("AES-256 加密，和 Android 版的备份格式相同。忘记密码将无法恢复。"); color: Theme.text3; font.pixelSize: Theme.fsFaint }
        }
        NextboxText {
            width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; font.pixelSize: Theme.fsSmall
            color: root.exportProblem !== "" ? Theme.bad : password.text === "" ? Theme.mid : Theme.text3
            text: root.exportProblem !== "" ? root.exportProblem : password.text === "" ? I18n.t("不加密的备份里，节点密码和订阅链接都是明文，请勿发给别人或上传到网盘。") : I18n.t("保存为一个 JSON 文件，可以在另一台电脑或手机上的 NextBox 里导入。")
        }
    }

    // ---- 本机自动备份: the copies of the last days
    NextboxDialog {
        id: localDialog
        width: 480
        title: I18n.t("本机自动备份")
        confirmText: I18n.t("关闭")
        cancelText: I18n.t("打开目录")
        cancelCloses: false
        onRejected: Api.openLocalBackupDir().catch(Session.fail)
        onConfirmed: close()
        NextboxText { visible: root.locals.length === 0; text: I18n.t("还没有自动备份"); color: Theme.text3 }
        Repeater {
            model: root.locals
            Item {
                id: lb
                required property var modelData
                required property int index
                width: parent.width; height: 44
                Rectangle { visible: lb.index > 0; width: parent.width; height: 1; color: Theme.line }
                Column {
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 1
                    NextboxText { text: new Date(lb.modelData.time * 1000).toLocaleString(Qt.locale("zh_CN"), "yyyy-MM-dd HH:mm") }
                    NextboxText { text: Format.bytes(lb.modelData.size); color: Theme.text3; font.pixelSize: Theme.fsFaint }
                }
                Row {
                    anchors { right: parent.right; verticalCenter: parent.verticalCenter }
                    spacing: 6
                    NextboxButton { small: true; text: I18n.t("恢复"); onClicked: Api.openLocalBackup(lb.modelData.name).then(function (p) { localDialog.close(); root.importFrom(p, false, "") }, Session.fail) }
                    NextboxButton { small: true; kind: "ghost"; text: I18n.t("删除"); onClicked: Api.deleteLocalBackup(lb.modelData.name).then(root.refresh, Session.fail) }
                }
            }
        }
    }

    // ---- 发送到手机 / 从手机接收: the phone shows six digits; this computer
    // finds the phone, and the digits typed here open the transfer
    NextboxDialog {
        id: lanDialog
        property bool sending: true
        property var found: []
        property bool searching: false
        property bool searched: false     // a search has ended (so "none found" can be said)
        property var device: null
        property bool typing: false       // the address is typed in although phones were found
        property string searchProblem: "" // the search itself failed
        property string failure: ""       // the transfer failed
        readonly property string want: sending ? "receive" : "share"
        readonly property var shown: found.filter(d => d.mode === want)
        readonly property bool none: searched && !searching && shown.length === 0
        readonly property bool manual: typing || none
        readonly property string code: lanCode.text
        function hostsOf(m) { return [m.host].concat((m.addrs || []).map(a => a + ":" + m.port).filter(h => h !== m.host)) }
        function said(e) { return String(e && e.message ? e.message : e).split("\n")[0] }
        // what a found phone has to give, or that it waits
        function about(m) {
            if (m.mode !== "share") return I18n.t("正在等待接收")
            var u = m.summary || {}, parts = []
            if (u.nodes) parts.push(I18n.tf("{0} 个节点", u.nodes))
            if (u.rules) parts.push(I18n.t("规则"))
            if (u.settings) parts.push(I18n.t("设置"))
            return parts.length ? I18n.t("正在分享") + " · " + parts.join(I18n.t("、")) : I18n.t("正在分享")
        }
        function start(send) {
            sending = send; found = []; device = null; typing = false; searched = false; searchProblem = ""; failure = ""
            lanCode.text = ""; lanAddr.text = ""
            open()
            search()
        }
        function search() {
            searchProblem = ""; failure = ""
            if (AppInfo.mock) { found = [{ host: "192.168.1.37:47100", device: "示例手机", mode: want, addrs: ["192.168.1.37"], port: 47100, summary: { nodes: 56, rules: 14, settings: true } }, { host: "192.168.1.52:47100", device: "另一台手机", mode: want, addrs: ["192.168.1.52"], port: 47100, summary: { nodes: 12 } }]; device = found[0]; searched = true; lanCode.forceActiveFocus(); return }
            searching = true
            Api.findShares().then(function (l) {
                lanDialog.searching = false; lanDialog.searched = true
                lanDialog.found = l || []
                var s = lanDialog.shown
                lanDialog.device = s.length ? s[0] : null
                if (s.length) lanCode.forceActiveFocus(); else lanAddr.forceActiveFocus()
            }, function (e) { lanDialog.searching = false; lanDialog.searched = true; lanDialog.found = []; lanDialog.device = null; lanDialog.searchProblem = lanDialog.said(e) })
        }
        width: 480
        title: sending ? I18n.t("发送到手机") : I18n.t("从手机接收")
        confirmText: sending ? I18n.t("发送") : I18n.t("接收")
        confirmEnabled: code.length === 6 && (manual ? lanAddr.text.trim() !== "" : !!device)
        onConfirmed: {
            busy = true
            failure = ""
            var d = manual ? { host: lanAddr.text.trim(), addrs: [], port: 0 } : device
            var hosts = hostsOf(d)
            if (sending) Api.sendToPhone(d.host, hosts, code, lanAll.on).then(function (m) { lanDialog.busy = false; lanDialog.close(); Session.notice(m, "success") },
                                                                             function (e) { lanDialog.busy = false; lanDialog.failure = lanDialog.said(e) })
            // what the phone sent is looked at like any other backup before anything is taken from it
            else Api.receiveShare(d.host, hosts, code).then(function (p) { lanDialog.busy = false; lanDialog.close(); root.importFrom(p, false, "") },
                                                            function (e) { lanDialog.busy = false; lanDialog.failure = lanDialog.said(e) })
        }
        Column {
            width: parent.width
            Step {
                no: "1"
                done: lanDialog.shown.length > 0
                title: lanDialog.sending ? I18n.t("在手机上打开「从电脑接收」") : I18n.t("在手机上打开「分享到电脑」")
                note: lanDialog.sending ? I18n.t("手机上的 NextBox → 节点 → 添加 → 从电脑接收") : I18n.t("手机上的 NextBox → 设置 → 备份与恢复 → 分享到电脑")
            }
            Step {
                no: "2"
                done: lanDialog.manual ? lanAddr.text.trim() !== "" : !!lanDialog.device
                title: I18n.t("选择手机")
                // looking
                Row {
                    visible: lanDialog.searching
                    spacing: 8
                    height: 28
                    NextboxIcon { anchors.verticalCenter: parent.verticalCenter; name: "refresh"; size: 14; color: Theme.text3; RotationAnimation on rotation { from: 0; to: 360; duration: 900 / Math.max(0.05, Motion.k); loops: Animation.Infinite; running: lanDialog.searching && lanDialog.visible } }
                    NextboxText { anchors.verticalCenter: parent.verticalCenter; text: I18n.t("正在查找同一个网络里的手机…"); color: Theme.text3; font.pixelSize: Theme.fsSmall }
                }
                // the phones found
                Repeater {
                    model: lanDialog.searching || lanDialog.manual ? [] : lanDialog.shown
                    NextboxPressable {
                        id: devRow
                        required property var modelData
                        readonly property bool on: !!lanDialog.device && lanDialog.device.host === modelData.host
                        width: parent.width; height: 48
                        pressScale: 0.99
                        Accessible.role: Accessible.RadioButton
                        Accessible.name: modelData.device || modelData.host
                        Accessible.checked: on
                        onClicked: { lanDialog.device = modelData; lanCode.forceActiveFocus() }
                        Rectangle { anchors.fill: parent; radius: 10; color: Theme.cardSolid; border.width: 1; border.color: Theme.line }
                        Rectangle { anchors.fill: parent; radius: 10; color: Theme.hover; opacity: devRow.hovered && !devRow.on ? 1 : 0; Behavior on opacity { NumberAnimation { duration: Motion.fast } } }
                        Rectangle { anchors.fill: parent; radius: 10; color: Theme.accentSoft; border.width: 1; border.color: Theme.accentLine; opacity: devRow.on ? 1 : 0; Behavior on opacity { NumberAnimation { duration: Motion.fast } } }
                        NextboxIcon { id: devIcon; x: 12; anchors.verticalCenter: parent.verticalCenter; name: "phone"; size: 18; color: devRow.on ? Theme.accent : Theme.text3; Behavior on color { ColorAnimation { duration: Motion.fast } } }
                        Column {
                            anchors { left: devIcon.right; leftMargin: 10; right: devHost.left; rightMargin: 10; verticalCenter: parent.verticalCenter }
                            spacing: 1
                            NextboxText { width: parent.width; text: devRow.modelData.device || devRow.modelData.host; font.weight: Theme.semiBold; elide: Text.ElideRight }
                            NextboxText { width: parent.width; text: lanDialog.about(devRow.modelData); color: Theme.text3; font.pixelSize: Theme.fsFaint; elide: Text.ElideRight }
                        }
                        NextboxText { id: devHost; anchors { right: devTick.left; rightMargin: 8; verticalCenter: parent.verticalCenter } text: String(devRow.modelData.host).replace(/:\d+$/, ""); color: Theme.text3; font.pixelSize: Theme.fsSmall; font.family: Theme.mono }
                        NextboxIcon { id: devTick; anchors { right: parent.right; rightMargin: 12; verticalCenter: parent.verticalCenter } name: "check"; size: 16; stroke: 2.4; color: Theme.accent; opacity: devRow.on ? 1 : 0; Behavior on opacity { NumberAnimation { duration: Motion.fast } } }
                    }
                }
                // none found, or the search failed: why that may be, and the two ways on, right here
                Rectangle {
                    visible: lanDialog.none
                    width: parent.width
                    height: noneCol.height + 24
                    radius: 10
                    color: "transparent"
                    border.width: 1
                    border.color: Theme.inputBorder
                    Column {
                        id: noneCol
                        x: 14; y: 12
                        width: parent.width - 28
                        spacing: 8
                        Row {
                            spacing: 8
                            NextboxIcon { anchors.verticalCenter: parent.verticalCenter; name: "warn"; size: 15; color: Theme.mid }
                            NextboxText { anchors.verticalCenter: parent.verticalCenter; text: lanDialog.searchProblem !== "" ? I18n.t("查找手机时出错") : lanDialog.sending ? I18n.t("没有找到等待接收的手机") : I18n.t("没有找到正在分享的手机"); font.weight: Theme.semiBold }
                        }
                        NextboxText {
                            width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.3; color: Theme.text2; font.pixelSize: Theme.fsSmall
                            text: lanDialog.searchProblem !== "" ? lanDialog.searchProblem
                                : "· " + I18n.t("手机和电脑要连着同一个 Wi‑Fi 或热点") + "\n· " + (lanDialog.sending ? I18n.t("手机上要停在「从电脑接收」那一页，并允许它访问本地网络") : I18n.t("手机上要停在「分享到电脑」那一页，并允许它访问本地网络"))
                        }
                        Row {
                            spacing: 10
                            NextboxButton { small: true; icon: "refresh"; text: I18n.t("重新查找"); enabled: !lanDialog.busy; onClicked: lanDialog.search() }
                            NextboxText { anchors.verticalCenter: parent.verticalCenter; text: I18n.t("或者输入手机上显示的地址："); color: Theme.text3; font.pixelSize: Theme.fsSmall }
                        }
                    }
                }
                NextboxTextField { id: lanAddr; visible: lanDialog.manual && !lanDialog.searching; width: Math.min(300, parent.width); mono: true; placeholder: I18n.t("例如 192.168.1.8") }
                // found some: look again, or type the address after all
                Row {
                    visible: !lanDialog.searching && !lanDialog.none
                    spacing: 16
                    Quiet { strong: true; icon: "refresh"; text: I18n.t("重新查找"); enabled: !lanDialog.busy; onClicked: lanDialog.search() }
                    Quiet { text: lanDialog.typing ? I18n.t("从找到的手机里选") : I18n.t("手动输入地址"); onClicked: { lanDialog.typing = !lanDialog.typing; if (lanDialog.typing) lanAddr.forceActiveFocus() } }
                }
            }
            Step {
                no: "3"
                last: true
                done: lanDialog.code.length === 6
                title: I18n.t("输入手机上显示的 6 位数字")
                // six boxes over one field that takes the typing (and a paste, with whatever stands between the digits)
                Item {
                    width: 6 * 40 + 5 * 8; height: 46
                    TextInput {
                        id: lanCode
                        anchors.fill: parent
                        opacity: 0
                        maximumLength: 6
                        validator: RegularExpressionValidator { regularExpression: /[0-9]{0,6}/ }
                        inputMethodHints: Qt.ImhDigitsOnly
                        activeFocusOnTab: true
                        enabled: !lanDialog.busy
                        Accessible.name: I18n.t("输入手机上显示的 6 位数字")
                        Keys.onPressed: (event) => { if (event.matches(StandardKey.Paste)) { text = AppInfo.clipboardText().replace(/\D/g, "").slice(0, 6); event.accepted = true } }
                        onAccepted: if (lanDialog.confirmEnabled && !lanDialog.busy) lanDialog.confirmed()
                    }
                    Row {
                        spacing: 8
                        Repeater {
                            model: 6
                            Rectangle {
                                id: digit
                                required property int index
                                readonly property bool filled: index < lanCode.text.length
                                readonly property bool current: lanCode.activeFocus && index === Math.min(5, lanCode.text.length)
                                width: 40; height: 46; radius: 10
                                color: Theme.inputBg
                                border.width: current ? 2 : 1
                                border.color: current || filled ? Theme.accent : Theme.inputBorder
                                Behavior on border.color { ColorAnimation { duration: Motion.fast } }
                                Rectangle { anchors.fill: parent; anchors.margins: -3; radius: 13; color: "transparent"; border.width: 3; border.color: Theme.accentSoft2; opacity: digit.current ? 1 : 0; Behavior on opacity { NumberAnimation { duration: Motion.fast } } }
                                NextboxText { anchors.centerIn: parent; text: digit.filled ? lanCode.text.charAt(digit.index) : ""; font.pixelSize: 20; font.weight: Font.Bold }
                            }
                        }
                    }
                    TapHandler { onTapped: lanCode.forceActiveFocus() }
                    HoverHandler { cursorShape: Qt.IBeamCursor }
                }
                Row {
                    visible: lanDialog.sending
                    spacing: 8
                    NextboxSwitch { id: lanAll; property bool on: true; checked: on; onToggled: v => on = v }
                    NextboxText { text: I18n.t("连同设置和规则一起发送"); anchors.verticalCenter: parent.verticalCenter }
                }
                // what went wrong with the transfer
                Row {
                    visible: lanDialog.failure !== ""
                    width: parent.width
                    spacing: 6
                    NextboxIcon { y: 2; name: "warn"; size: 14; color: Theme.bad }
                    NextboxText { width: parent.width - 20; wrapMode: Text.Wrap; lineHeight: 1.25; color: Theme.bad; font.pixelSize: Theme.fsSmall; text: lanDialog.failure }
                }
            }
        }
        NextboxText { width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; color: Theme.text3; font.pixelSize: Theme.fsFaint
                      text: I18n.t("6 位数字只在几分钟内有效，请只在可信的网络里使用。Windows 弹出防火墙提示时请点「允许」。") }
    }

    function exportToFile() {
        var path = AppInfo.pickSave(I18n.t("导出配置"), "JSON (*.json)|*.json", I18n.t("NextBox-备份-") + Qt.formatDate(new Date(), "yyyy-MM-dd") + ".json", "json")
        if (!path) return false
        Api.exportBackupTo(path, root.options(password.text, false)).then(p => Session.notice(I18n.t("已导出到 ") + p, "success"), Session.fail)
        return true
    }
    function importFromFile(replace) {
        var files = AppInfo.pickFiles(I18n.t("导入配置"), "JSON (*.json)|*.json|" + I18n.t("所有文件") + " (*.*)|*.*", false)
        if (files.length) root.importFrom(files[0], replace)
    }
    // Every import goes through one dialog: what the backup holds is read
    // first, then what to take from it is chosen (as in 2.7).
    function importFrom(path, replace, pwd) { importDialog.ask(path, pwd || password.text, !!replace) }
    // a backup handed over from elsewhere (dropped on the window, restored from WebDAV)
    function takeOffered() {
        if (!Session.backupFile) return
        var p = Session.backupFile, w = Session.backupPassword
        Session.backupFile = ""
        Session.backupPassword = ""
        importDialog.ask(p, w, false)
    }
    Connections { target: Session; function onBackupFileChanged() { root.takeOffered() } }
    Timer { interval: 400; running: true; onTriggered: root.takeOffered() }
    function probe(what) {
        if (what === "export") { exportDialog.open(); return }
        if (what === "lan") { lanDialog.start(true); return }
        if (what === "lan-take") { lanDialog.start(false); lanCode.text = "4829"; return }
        if (what === "lan-fail") { lanDialog.start(false); lanDialog.found = []; lanDialog.device = null; return }
        if (what === "lan-wrong") { lanDialog.start(false); lanCode.text = "482913"; lanDialog.failure = "数字不对，或者已经过期：请看手机上现在显示的数字"; return }
        if (what === "local") { root.locals = [{ name: "auto-2026-12-19.json", time: Date.now() / 1000 - 3600, size: 48211 }, { name: "auto-2026-12-18.json", time: Date.now() / 1000 - 90000, size: 47102 }]; localDialog.open(); return }
        if (what === "webdav") { dav.openSettings(); return }
        // (3.1.1) import-fail: a restore that was refused, with the whole of what the core says
        if (what === "import-fail") { probe("import"); importDialog.error = Mock.restoreFail; return }
        if (what !== "import") return
        importDialog.path = "D:/NextBox-备份-2026-12-17.json"
        importDialog.info = { encrypted: true, needPassword: false, platform: "android", hasNodes: true, hasRules: true, hasSettings: true, hasAppearance: true, rules: 14, androidRules: 3, summary: { groups: 4, subscriptions: 2, nodes: 86, chains: 1, policies: 3 } }
        importDialog.nodes = importDialog.rules = importDialog.appearance = importDialog.settings = true
        importDialog.open()
    }

    // one thing of a backup that can be taken or left
    component Tick: Item {
        id: tick
        property bool checked: true
        property string label
        property string detail
        signal toggled(bool on)
        width: parent ? parent.width : 0
        height: 30
        Accessible.role: Accessible.CheckBox
        Accessible.name: label
        Accessible.checked: checked
        HoverHandler { cursorShape: Qt.PointingHandCursor }
        TapHandler { onTapped: tick.toggled(!tick.checked) }
        NextboxTick { id: box; anchors.verticalCenter: parent.verticalCenter; size: 18; checked: tick.checked }
        NextboxText { id: tickLabel; anchors { left: box.right; leftMargin: 10; verticalCenter: parent.verticalCenter } text: tick.label; font.weight: Theme.semiBold }
        NextboxText { anchors { left: tickLabel.right; leftMargin: 10; right: parent.right; verticalCenter: parent.verticalCenter } text: tick.detail; color: Theme.text3; font.pixelSize: Theme.fsSmall }
    }

    NextboxDialog {
        id: importDialog
        property string path
        property string pwd
        property var info: null
        property string error
        property bool nodes: true
        property bool rules: true
        property bool appearance: true
        property bool settings: true
        property bool replace: false
        readonly property bool foreign: !!info && info.platform !== "windows"
        function ask(p, w, rep) {
            path = p; pwd = w || ""; info = null; error = ""; replace = !!rep
            pwField.text = ""
            open()
            inspect()
        }
        function inspect() {
            busy = true
            error = ""
            Api.inspectBackup(path, pwd).then(function (i) {
                importDialog.busy = false
                importDialog.info = i
                if (!i.needPassword) { importDialog.nodes = i.hasNodes; importDialog.rules = i.hasRules; importDialog.appearance = i.hasAppearance; importDialog.settings = i.hasSettings }
                else if (importDialog.pwd) importDialog.error = I18n.t("密码不对，请再试一次")
            }, function (e) { importDialog.busy = false; importDialog.error = String(e && e.message ? e.message : e).split("\n")[0] })
        }
        function run() {
            busy = true
            Api.importBackup(path, { nodes: nodes && !!info.hasNodes, rules: rules && !!info.hasRules, appearance: appearance && !!info.hasAppearance, settings: settings && !!info.hasSettings, password: pwd, replace: replace })
               .then(function (m) { importDialog.busy = false; importDialog.close(); Session.notice(m, "success"); root.refresh() },
                     function (e) { importDialog.busy = false; importDialog.error = String(e && e.message ? e.message : e).split("\n")[0] })
        }
        width: 480
        title: I18n.t("导入配置")
        confirmText: I18n.t("导入")
        confirmEnabled: !!info && !info.needPassword && ((nodes && info.hasNodes) || (rules && info.hasRules) || (appearance && info.hasAppearance) || (settings && info.hasSettings))
        onConfirmed: { if (nodes && info.hasNodes && replace) replaceAsk.open(); else run() }

        Rectangle {
            width: parent.width; height: 34
            radius: Theme.radiusSm
            color: Theme.fill
            NextboxIcon { id: fileIcon; x: 10; anchors.verticalCenter: parent.verticalCenter; name: "backup"; size: 16; color: Theme.text2 }
            NextboxText { anchors { left: fileIcon.right; leftMargin: 8; right: parent.right; rightMargin: 10; verticalCenter: parent.verticalCenter } elide: Text.ElideMiddle; text: importDialog.path.split(/[\\/]/).pop(); font.family: Theme.monoFor(text); font.pixelSize: Theme.fsSmall }
        }
        NextboxText { visible: !importDialog.info && importDialog.error === ""; text: I18n.t("正在读取…"); color: Theme.text3 }
        // ---- an encrypted backup asks for its password first
        Column {
            visible: !!importDialog.info && importDialog.info.needPassword
            width: parent.width
            spacing: 8
            NextboxText { width: parent.width; wrapMode: Text.Wrap; text: I18n.t("这个备份已加密，请输入导出时设置的密码。") }
            Row {
                width: parent.width
                spacing: 8
                NextboxTextField { id: pwField; width: parent.width - openButton.width - 8; password: true; placeholder: I18n.t("备份密码"); onCommitted: t => { if (t) { importDialog.pwd = t; importDialog.inspect() } } }
                NextboxButton { id: openButton; kind: "primary"; text: I18n.t("打开"); enabled: pwField.text !== "" && !importDialog.busy; onClicked: { importDialog.pwd = pwField.text; importDialog.inspect() } }
            }
        }
        NextboxText { visible: importDialog.error !== ""; width: parent.width; wrapMode: Text.Wrap; color: Theme.bad; font.pixelSize: Theme.fsSmall; text: "⚠ " + importDialog.error }
        // ---- what it holds, and what to take
        Column {
            visible: !!importDialog.info && !importDialog.info.needPassword
            width: parent.width
            spacing: 4
            Row {
                spacing: 6
                bottomPadding: 6
                NextboxBadge { text: I18n.tf("来自 {0}", importDialog.info ? (importDialog.info.platform === "android" ? "Android" : importDialog.info.platform === "windows" ? "Windows" : I18n.t("未知")) : "") }
                NextboxBadge { visible: !!importDialog.info && importDialog.info.encrypted; tone: "good"; text: I18n.t("已加密") }
            }
            Tick {
                visible: !!importDialog.info && importDialog.info.hasNodes
                label: I18n.t("节点与订阅")
                detail: importDialog.info && importDialog.info.summary ? I18n.tf("{0} 个订阅、{1} 个节点", importDialog.info.summary.subscriptions, importDialog.info.summary.nodes + importDialog.info.summary.chains) + (importDialog.info.summary.policies ? I18n.tf("、{0} 个分组代理", importDialog.info.summary.policies) : "") : ""
                checked: importDialog.nodes
                onToggled: on => importDialog.nodes = on
            }
            Column {
                visible: !!importDialog.info && importDialog.info.hasNodes && importDialog.nodes
                x: 28; width: parent.width - 28
                spacing: 4
                bottomPadding: 4
                NextboxSegmented { width: 270; value: importDialog.replace ? "replace" : "merge"; options: [{ value: "merge", label: I18n.t("合并到现有节点") }, { value: "replace", label: I18n.t("替换现有节点") }]; onChosen: v => importDialog.replace = v === "replace" }
                NextboxText { text: importDialog.replace ? I18n.t("现有的分组和节点会被替换。") : I18n.t("已有的订阅不会重复添加。"); color: importDialog.replace ? Theme.mid : Theme.text3; font.pixelSize: Theme.fsFaint }
            }
            Tick { visible: !!importDialog.info && importDialog.info.hasRules; label: I18n.t("分流规则"); detail: !importDialog.info ? "" : importDialog.info.schemes > 1 ? I18n.tf("{0} 个方案，{1} 条，会替换现有规则", importDialog.info.schemes, importDialog.info.rules) : I18n.tf("{0} 条，会替换现有规则", importDialog.info.rules); checked: importDialog.rules; onToggled: on => importDialog.rules = on }
            Tick { visible: !!importDialog.info && importDialog.info.hasAppearance; label: I18n.t("外观"); detail: I18n.t("主题、主题色、语言"); checked: importDialog.appearance; onToggled: on => importDialog.appearance = on }
            Tick {
                visible: !!importDialog.info && importDialog.info.hasSettings
                label: I18n.t("其他设置")
                detail: importDialog.foreign ? I18n.t("来自其他系统：只导入 DNS、测试等通用设置") : I18n.t("包括 DNS、端口、TUN 等")
                checked: importDialog.settings
                onToggled: on => importDialog.settings = on
            }
            NextboxText {
                visible: importDialog.foreign && importDialog.rules && !!importDialog.info && importDialog.info.androidRules > 0
                width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; topPadding: 4; color: Theme.text3; font.pixelSize: Theme.fsFaint
                text: importDialog.info ? I18n.tf("其中 {0} 条按安卓应用分流，只在 Android 版生效，会原样保留，再导出给手机时不会丢。", importDialog.info.androidRules) : ""
            }
            NextboxText {
                visible: importDialog.foreign && (importDialog.rules || importDialog.settings)
                width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; color: Theme.text3; font.pixelSize: Theme.fsFaint
                text: I18n.t("首页的路由模式、端口、TUN、开机自启等本机设置不会被覆盖。")
            }
        }
    }
    NextboxDialog {
        id: replaceAsk
        danger: true
        title: I18n.t("替换现有节点")
        confirmText: I18n.t("替换")
        onConfirmed: { close(); importDialog.run() }
        NextboxText { width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.3; color: Theme.text2; text: I18n.t("现有的分组、节点和分组代理都会被备份里的内容替换，确定吗？") }
    }
}
