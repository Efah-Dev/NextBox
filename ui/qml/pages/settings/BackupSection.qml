import QtQuick
import NextBox
import "../../Format.js" as Format

Column {
    id: root
    spacing: 14
    property var locals: []
    function refresh() { Api.localBackups().then(l => locals = l, function () {}) }
    Component.onCompleted: if (!AppInfo.mock) refresh()
    function localPath(url) { return decodeURIComponent(String(url).replace(/^file:\/\/\//, "")) }

    // what goes into a backup, or is taken from one
    property bool optNodes: true
    property bool optRules: true
    property bool optAppearance: true
    property bool optSettings: true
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
                label: I18n.t("包含的内容"); hint: I18n.t("导出和导入都按这里的选择")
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
                NextboxTextField { id: password; width: 220; password: true; placeholder: I18n.t("可不填") }
            }
            NextboxSettingRow {
                label: I18n.t("导出"); hint: I18n.t("保存为一个 JSON 文件，NextBox for Android 也能导入")
                NextboxButton { kind: "primary"; icon: "upload"; text: I18n.t("导出到文件"); onClicked: root.exportToFile() }
            }
            NextboxSettingRow {
                label: I18n.t("导入"); hint: I18n.t("「替换」会先清空现有的节点"); last: true
                NextboxButton { icon: "download"; text: I18n.t("从文件导入"); onClicked: root.importFromFile(false) }
                NextboxButton { text: I18n.t("导入并替换节点"); onClicked: root.importFromFile(true) }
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
                        onClicked: Api.openLocalBackup(modelData.name).then(p => Api.importBackup(p, root.options("", true))).then(m => Session.notice(m, "success"), Session.fail)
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
                var work = sending ? Api.sendToPhone(lan.device.host, hosts, code, lanAll.on)
                                   : Api.receiveShare(lan.device.host, hosts, code).then(p => Api.importBackup(p, root.options("", false)))
                work.then(function (m) { busy = false; close(); Session.notice(m, "success"); lan.found = [] }, function (e) { busy = false; Session.fail(e) })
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
    function importFrom(path, replace) {
        Api.inspectBackup(path, password.text).then(function (info) {
            if (info.needPassword) { Session.notice(I18n.t("这个备份有密码：请先在「备份密码」里填写，再导入一次"), "error"); return }
            return Api.importBackup(path, root.options(password.text, replace)).then(m => { Session.notice(m, "success"); root.refresh() })
        }).catch(Session.fail)
    }
    // a backup dropped on the window: asked before anything is taken from it
    function takeDropped() {
        if (!Session.backupFile) return
        dropped.path = Session.backupFile
        Session.backupFile = ""
        dropped.open()
    }
    Connections { target: Session; function onBackupFileChanged() { root.takeDropped() } }
    Timer { interval: 400; running: true; onTriggered: root.takeDropped() }
    NextboxDialog {
        id: dropped
        property string path
        property string pick: "merge"
        width: 480
        title: I18n.t("导入这个备份？")
        confirmText: I18n.t("导入")
        onConfirmed: { var p = path, r = pick === "replace"; close(); root.importFrom(p, r) }
        NextboxText { width: parent.width; wrapMode: Text.WrapAnywhere; color: Theme.text2; font.family: Theme.monoFor(dropped.path); font.pixelSize: Theme.fsSmall; text: dropped.path }
        NextboxChoice {
            width: parent.width
            value: dropped.pick
            options: [{ value: "merge", label: I18n.t("合并"), hint: I18n.t("备份里的节点加进现有的分组，设置按上面勾选的内容取用") }, { value: "replace", label: I18n.t("替换节点"), hint: I18n.t("现有的节点和分组先清空，再放进备份里的") }]
            onChosen: v => dropped.pick = v
        }
    }
}
