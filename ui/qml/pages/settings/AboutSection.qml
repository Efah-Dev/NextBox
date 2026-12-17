import QtQuick
import NextBox

Column {
    id: root
    spacing: 14
    property var core: null
    property var update: null
    property bool checking: false
    Component.onCompleted: if (!AppInfo.mock) Api.getCoreInfo().then(i => core = i, function () {})
    function check() {
        checking = true
        Api.checkUpdate().then(function (u) { checking = false; update = u; if (u.app.hasUpdate) { Session.updateInfo = u.app; Session.updateWanted() } }, function (e) { checking = false; Session.fail(e) })
    }

    NextboxCard {
        title: I18n.t("关于")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow {
                label: "NextBox"; hint: I18n.t("测试版 · Qt ") + AppInfo.qtVersion
                NextboxText { text: AppInfo.version; font.family: Theme.mono; anchors.verticalCenter: parent.verticalCenter }
            }
            NextboxSettingRow {
                label: I18n.t("内核进程")
                NextboxText { text: AppInfo.mock ? I18n.t("模拟数据") : Core.connected ? Core.version : I18n.t("未连接"); font.family: Theme.monoFor(text); anchors.verticalCenter: parent.verticalCenter }
            }
            NextboxSettingRow {
                label: "sing-box"; hint: root.core && root.core.found ? root.core.environment : ""
                NextboxText { text: !root.core ? "…" : root.core.found ? root.core.version : I18n.t("未找到"); font.family: Theme.monoFor(text); anchors.verticalCenter: parent.verticalCenter }
                NextboxButton { small: true; text: I18n.t("打开内核目录"); anchors.verticalCenter: parent.verticalCenter; onClicked: Api.openCoreDir().catch(Session.fail) }
            }
            NextboxSettingRow {
                label: I18n.t("更新")
                hint: !root.update ? "" : root.update.app.hasUpdate ? I18n.t("有新版本 ") + root.update.app.latest : I18n.t("已是最新版本") + (root.update.core.hasUpdate ? I18n.t("；sing-box 有新版本 ") + root.update.core.latest : "")
                NextboxButton { text: root.checking ? I18n.t("正在检查…") : I18n.t("检查更新"); enabled: !root.checking; onClicked: root.check() }
                NextboxButton { visible: !!root.update && root.update.app.hasUpdate; kind: "primary"; text: I18n.t("查看并更新"); onClicked: Session.updateWanted() }
            }
            NextboxSettingRow {
                label: I18n.t("数据目录"); hint: Session.dataDir
                last: true
                NextboxButton { text: I18n.t("打开"); icon: "folder"; onClicked: Session.openDataDir() }
            }
        }
    }
    NextboxCard {
        title: I18n.t("链接")
        width: parent.width; height: implicitHeight
        Row {
            spacing: 8
            NextboxButton { text: I18n.t("项目主页"); icon: "link"; onClicked: Api.openURL("https://github.com/Efah-Dev/NextBox") }
            NextboxButton { text: I18n.t("问题反馈"); icon: "info"; onClicked: Api.openURL("https://github.com/Efah-Dev/NextBox/issues") }
            NextboxButton { text: "sing-box"; icon: "link"; onClicked: Api.openURL("https://github.com/SagerNet/sing-box") }
        }
    }
}
