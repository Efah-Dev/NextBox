import QtQuick
import NextBox
import "../../Format.js" as Format

// WebDAV 备份: backups kept on a WebDAV server of the user's.
Column {
    id: root
    spacing: 14
    property var cfg: ({ url: "", user: "", password: "", dir: "", auto: "", backupPassword: "" })
    property var files: []
    property var state: null
    property bool working: false

    function load() {
        Api.getWebDAV().then(function (c) { cfg = c; url.text = c.url; user.text = c.user; pass.text = c.password; dir.text = c.dir; bpass.text = c.backupPassword || "" }, function () {})
        Api.getWebDAVState().then(s => state = s, function () {})
    }
    Component.onCompleted: if (!AppInfo.mock) load()
    function current() { return { url: url.text.trim(), user: user.text.trim(), password: pass.text, dir: dir.text.trim(), auto: cfg.auto || "", backupPassword: bpass.text } }
    function run(call, done) {
        working = true
        call.then(function (r) { working = false; done(r) }, function (e) { working = false; Session.fail(e) })
    }

    NextboxCard {
        title: I18n.t("WebDAV 服务器")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow { label: I18n.t("地址"); hint: I18n.t("例如坚果云、Nextcloud 的 WebDAV 地址"); NextboxTextField { id: url; width: 320; mono: true; placeholder: "https://…" } }
            NextboxSettingRow { label: I18n.t("用户名"); NextboxTextField { id: user; width: Theme.controlWidth } }
            NextboxSettingRow { label: I18n.t("密码"); hint: I18n.t("多数服务要求使用单独生成的应用密码"); NextboxTextField { id: pass; width: Theme.controlWidth; password: true } }
            NextboxSettingRow { label: I18n.t("目录"); hint: I18n.t("备份放在服务器上的这个文件夹里"); NextboxTextField { id: dir; width: Theme.controlWidth; mono: true; placeholder: "NextBox" } }
            NextboxSettingRow { label: I18n.t("备份密码"); hint: I18n.t("填写后上传的备份会加密；备份里含有订阅地址，建议填写"); NextboxTextField { id: bpass; width: Theme.controlWidth; password: true; placeholder: I18n.t("可不填") } }
            NextboxSettingRow {
                label: I18n.t("自动备份")
                NextboxSelect {
                    width: Theme.controlWidth
                    value: root.cfg.auto || ""
                    options: [{ value: "", label: I18n.t("关闭") }, { value: "change", label: I18n.t("内容变化后") }, { value: "daily", label: I18n.t("每天一次") }]
                    onChosen: v => { root.cfg = Object.assign({}, root.cfg, { auto: v }); Api.saveWebDAV(root.current()).catch(Session.fail) }
                }
            }
            NextboxSettingRow {
                label: I18n.t("操作")
                hint: root.state && root.state.error ? I18n.t("上次备份失败：") + root.state.error : root.state && root.state.last ? I18n.t("上次备份 ") + Session.ago(root.state.last) : ""
                last: true
                NextboxButton { text: I18n.t("保存"); kind: "primary"; enabled: !root.working; onClicked: root.run(Api.saveWebDAV(root.current()), function () { Session.notice(I18n.t("WebDAV 设置已保存"), "success") }) }
                NextboxButton { text: I18n.t("测试连接"); enabled: !root.working && url.text.trim() !== ""; onClicked: root.run(Api.testWebDAV(root.current()), function () { Session.notice(I18n.t("连接成功"), "success") }) }
                NextboxButton { text: I18n.t("立即备份"); enabled: !root.working && url.text.trim() !== ""; onClicked: root.run(Api.saveWebDAV(root.current()).then(() => Api.webDAVBackupNow()), function (m) { Session.notice(m, "success"); root.load() }) }
                NextboxButton { text: I18n.t("查看服务器上的备份"); enabled: !root.working && url.text.trim() !== ""; onClicked: root.run(Api.webDAVList(), function (l) { root.files = l || []; if (!l.length) Session.notice(I18n.t("服务器上还没有备份"), "info") }) }
            }
        }
    }
    NextboxCard {
        visible: root.files.length > 0
        title: I18n.t("服务器上的备份")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            Repeater {
                model: root.files
                NextboxSettingRow {
                    required property var modelData
                    required property int index
                    label: modelData.device || modelData.name
                    hint: new Date(modelData.modified).toLocaleString(Qt.locale("zh_CN"), "yyyy-MM-dd HH:mm") + " · " + Format.bytes(modelData.size)
                    last: index === root.files.length - 1
                    NextboxButton {
                        small: true; text: I18n.t("恢复")
                        // downloaded, then handed to 数据与备份, where what it holds is shown before anything is taken
                        onClicked: root.run(Api.webDAVRestore(modelData.name), function (r) { Session.backupPassword = r.password || ""; Session.backupFile = r.path; Session.settingsSection = "backup" })
                    }
                }
            }
        }
    }
}
