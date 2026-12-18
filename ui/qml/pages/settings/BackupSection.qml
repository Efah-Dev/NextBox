import QtQuick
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


    NextboxCard {
        title: I18n.t("备份与恢复")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow {
                label: I18n.t("包含的内容"); hint: I18n.t("导出的备份包含这些内容")
                Grid {
                    id: parts
                    // four in a line where the card is wide enough, two by two otherwise
                    columns: root.width >= 4 * cell + 3 * spacing + 230 ? 4 : 2
                    spacing: 8
                    readonly property real cell: Math.max(pNodes.implicitWidth, pRules.implicitWidth, pLook.implicitWidth, pRest.implicitWidth) + 22
                    Part { id: pNodes; width: parts.cell; icon: "nodes"; label: I18n.t("节点与分组"); checked: root.optNodes; onToggled: on => root.optNodes = on }
                    Part { id: pRules; width: parts.cell; icon: "route"; label: I18n.t("分流规则"); checked: root.optRules; onToggled: on => root.optRules = on }
                    Part { id: pLook; width: parts.cell; icon: "palette"; label: I18n.t("外观"); checked: root.optAppearance; onToggled: on => root.optAppearance = on }
                    Part { id: pRest; width: parts.cell; icon: "settings"; label: I18n.t("其他设置"); checked: root.optSettings; onToggled: on => root.optSettings = on }
                }
            }
            NextboxSettingRow {
                label: I18n.t("备份密码"); hint: I18n.t("填写后备份文件会加密；节点里含有密码，建议填写")
                NextboxTextField { id: password; width: Theme.controlWidth; password: true; placeholder: I18n.t("可不填") }
            }
            NextboxSettingRow {
                shown: password.text !== ""
                label: I18n.t("再次输入")
                hint: I18n.t("AES-256 加密，和 Android 版的备份格式相同。忘记密码将无法恢复。")
                // how strong the password is, in four steps
                Row {
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 3
                    Repeater {
                        model: 4
                        Rectangle {
                            required property int index
                            width: 14; height: 4; radius: 2
                            color: index < root.strength ? (root.strength <= 1 ? Theme.bad : root.strength === 2 ? Theme.mid : Theme.good) : Theme.fill
                        }
                    }
                }
                NextboxTextField { id: password2; width: Theme.controlWidth; password: true }
            }
            NextboxSettingRow {
                label: I18n.t("导出")
                hint: root.exportProblem !== "" ? root.exportProblem : password.text === "" ? I18n.t("不加密的备份里，节点密码和订阅链接都是明文，请勿发给别人或上传到网盘。") : I18n.t("保存为一个 JSON 文件，NextBox for Android 也能导入")
                NextboxButton { kind: "primary"; icon: password.text !== "" ? "lock" : "upload"; text: password.text !== "" ? I18n.t("加密导出") : I18n.t("导出到文件"); enabled: root.exportProblem === ""; onClicked: root.exportToFile() }
            }
            NextboxSettingRow {
                label: I18n.t("导入"); hint: I18n.t("选好文件后，先显示备份里有什么，再选择要导入的内容，合并或替换现有节点"); last: true
                NextboxButton { icon: "download"; text: I18n.t("导入…"); onClicked: root.importFromFile(false) }
            }
        }
    }

    NextboxCard {
        title: I18n.t("本机的自动备份")
        width: parent.width; height: implicitHeight
        actions: NextboxButton { kind: "ghost"; small: true; icon: "folder"; text: I18n.t("打开目录"); onClicked: Api.openLocalBackupDir().catch(Session.fail) }
        Column {
            width: parent.width
            NextboxSettingRow {
                label: I18n.t("每天自动备份"); hint: I18n.t("保存在数据目录里，用于误操作后找回")
                NextboxSwitch { checked: !Session.settings.noLocalBackup; onToggled: on => Session.patch({ noLocalBackup: !on }) }
            }
            Repeater {
                model: root.locals
                NextboxSettingRow {
                    required property var modelData
                    required property int index
                    label: new Date(modelData.time * 1000).toLocaleString(Qt.locale("zh_CN"), "yyyy-MM-dd HH:mm")
                    hint: Format.bytes(modelData.size)
                    last: index === root.locals.length - 1
                    NextboxButton {
                        small: true; text: I18n.t("恢复")
                        onClicked: Api.openLocalBackup(modelData.name).then(p => root.importFrom(p, false, ""), Session.fail)
                    }
                    NextboxButton { small: true; kind: "ghost"; text: I18n.t("删除"); onClicked: Api.deleteLocalBackup(modelData.name).then(root.refresh, Session.fail) }
                }
            }
            NextboxText { visible: root.locals.length === 0; text: I18n.t("还没有自动备份"); color: Theme.text3; topPadding: 10; bottomPadding: 4 }
        }
    }

    // 局域网分享: a phone on the same network gives or takes the configuration,
    // with the six-digit code it shows
    NextboxCard {
        id: lan
        title: I18n.t("局域网分享")
        width: parent.width; height: implicitHeight
        property var found: []
        property bool searching: false
        property var device: null
        function manual(mode) {
            var addr = lanAddr.text.trim()
            device = { host: addr, device: addr, mode: mode, addrs: [], port: 0, summary: { nodes: 0 } }
            lanCode.text = ""
            lanDialog.open()
            lanCode.input.forceActiveFocus()
        }
        function hostsOf(m) { return [m.host].concat((m.addrs || []).map(a => a + ":" + m.port).filter(h => h !== m.host)) }
        function search() {
            searching = true
            Api.findShares().then(function (l) { searching = false; found = l || []; if (!found.length) Session.notice(I18n.t("没有找到。请确认手机已打开分享或「从电脑接收」，并且和电脑在同一个局域网"), "info") },
                                  function (e) { searching = false; Session.fail(e) })
        }
        actions: NextboxButton { kind: "ghost"; small: true; icon: "search"; text: lan.searching ? I18n.t("正在查找…") : I18n.t("查找设备"); enabled: !lan.searching; onClicked: lan.search() }
        Column {
            width: parent.width
            NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsSmall; bottomPadding: 6
                          text: I18n.t("在手机上的 NextBox 里打开「分享到电脑」或「从电脑接收」，再点右上角查找。两台设备需要在同一个局域网。配对码只有 6 位，请只在可信的网络里使用。") }
            // the address the phone shows, when it is not found by itself
            NextboxSettingRow {
                label: I18n.t("手动输入地址"); hint: I18n.t("手机上显示的地址，例如 192.168.1.8:47123")
                last: lan.found.length === 0
                NextboxTextField { id: lanAddr; width: Theme.controlWidth; mono: true; placeholder: "192.168.1.8:47123" }
                NextboxButton { text: I18n.t("从手机接收"); enabled: lanAddr.text.trim() !== ""; onClicked: lan.manual("share") }
                NextboxButton { text: I18n.t("发送到手机"); enabled: lanAddr.text.trim() !== ""; onClicked: lan.manual("receive") }
            }
            Repeater {
                model: lan.found
                NextboxSettingRow {
                    id: dev
                    required property var modelData
                    required property int index
                    label: modelData.device || modelData.host
                    hint: (modelData.mode === "receive" ? I18n.t("等待接收") : I18n.t("正在分享 · ") + modelData.summary.nodes + I18n.t(" 个节点")) + " · " + modelData.host
                    last: index === lan.found.length - 1
                    NextboxButton {
                        kind: "primary"
                        text: dev.modelData.mode === "receive" ? I18n.t("发送到这台设备") : I18n.t("从这台设备导入")
                        onClicked: { lan.device = dev.modelData; lanCode.text = ""; lanDialog.open(); lanCode.input.forceActiveFocus() }
                    }
                }
            }
        }
        NextboxDialog {
            id: lanDialog
            readonly property bool sending: !!lan.device && lan.device.mode === "receive"
            title: sending ? I18n.t("发送到 ") + (lan.device ? lan.device.device : "") : I18n.t("从 ") + (lan.device ? lan.device.device : "") + I18n.t(" 导入")
            confirmText: sending ? I18n.t("发送") : I18n.t("导入")
            confirmEnabled: lanCode.text.replace(/\s/g, "").length === 6
            NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text2; text: I18n.t("输入手机上显示的 6 位配对码。") }
            NextboxTextField { id: lanCode; width: 160; mono: true; placeholder: "000000" }
            Row {
                visible: lanDialog.sending
                spacing: 8
                NextboxSwitch { id: lanAll; property bool on: true; checked: on; onToggled: v => on = v }
                NextboxText { text: I18n.t("连同设置和规则一起发送"); anchors.verticalCenter: parent.verticalCenter }
            }
            onConfirmed: {
                busy = true
                var hosts = lan.hostsOf(lan.device), code = lanCode.text.replace(/\s/g, "")
                if (sending) Api.sendToPhone(lan.device.host, hosts, code, lanAll.on).then(function (m) { lanDialog.busy = false; lanDialog.close(); Session.notice(m, "success"); lan.found = [] }, function (e) { lanDialog.busy = false; Session.fail(e) })
                // what the phone sent is looked at like any other backup before anything is taken from it
                else Api.receiveShare(lan.device.host, hosts, code).then(function (p) { lanDialog.busy = false; lanDialog.close(); lan.found = []; root.importFrom(p, false, "") }, function (e) { lanDialog.busy = false; Session.fail(e) })
            }
        }
    }

    function exportToFile() {
        var path = AppInfo.pickSave(I18n.t("导出配置"), "JSON (*.json)|*.json", I18n.t("NextBox-备份-") + Qt.formatDate(new Date(), "yyyy-MM-dd") + ".json", "json")
        if (path) Api.exportBackupTo(path, root.options(password.text, false)).then(p => Session.notice(I18n.t("已导出到 ") + p, "success"), Session.fail)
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
        Rectangle {
            id: box
            anchors.verticalCenter: parent.verticalCenter
            width: 18; height: 18; radius: 5
            color: tick.checked ? Theme.accent : "transparent"
            border.width: tick.checked ? 0 : 1.5
            border.color: Theme.text3
            NextboxIcon { visible: tick.checked; anchors.centerIn: parent; name: "check"; size: 12; stroke: 3; color: Theme.white }
        }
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
            Tick { visible: !!importDialog.info && importDialog.info.hasRules; label: I18n.t("分流规则"); detail: importDialog.info ? I18n.tf("{0} 条，会替换现有规则", importDialog.info.rules) : ""; checked: importDialog.rules; onToggled: on => importDialog.rules = on }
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
