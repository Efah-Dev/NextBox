import QtQuick
import NextBox
import "../../Format.js" as Format

Column {
    id: root
    spacing: 14
    property var files: null
    function refresh() { Api.getLogFilesInfo().then(i => files = i, function () {}) }
    Component.onCompleted: if (!AppInfo.mock) refresh()

    NextboxCard {
        title: I18n.t("日志")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow {
                label: I18n.t("内核日志级别"); hint: I18n.t("排查问题时用 debug，平时用 info 或 warn")
                KeySelect { key: "logLevel"; width: Theme.controlWidth; options: ["trace", "debug", "info", "warn", "error"].map(v => ({ value: v, label: v })) }
            }
            NextboxSettingRow { label: I18n.t("日志页保留的行数"); KeyField { key: "logViewLimit"; width: Theme.controlWidth; mono: true; number: true; min: 100; max: 20000 } }
            NextboxSettingRow { label: I18n.t("记录日志到文件"); KeySwitch { key: "logToFile" } }
            NextboxSettingRow { label: I18n.t("单个文件上限"); KeyField { suffix: "MB"; key: "logFileMaxMb"; width: Theme.controlWidth; mono: true; number: true; min: 1; max: 1024; enabled: !!Session.settings.logToFile } }
            NextboxSettingRow { label: I18n.t("保留天数"); hint: I18n.t("0 表示一直保留"); KeyField { suffix: I18n.t("天"); key: "logKeepDays"; width: Theme.controlWidth; mono: true; number: true; min: 0; max: 3650 } }
            NextboxSettingRow {
                label: I18n.t("日志文件")
                hint: root.files ? root.files.count + I18n.t(" 个文件，共 ") + Format.bytes(root.files.bytes) : ""
                last: true
                NextboxButton { text: I18n.t("打开目录"); icon: "folder"; onClicked: Api.openLogDir().catch(Session.fail) }
                NextboxButton { text: I18n.t("全部删除"); enabled: !!root.files && root.files.count > 0; onClicked: Api.clearLogFiles().then(function (n) { Session.notice(I18n.t("已删除 ") + n + I18n.t(" 个日志文件"), "success"); root.refresh() }, Session.fail) }
            }
        }
    }
}
