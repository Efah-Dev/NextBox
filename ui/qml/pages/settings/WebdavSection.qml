import QtQuick
import NextBox
import "../../Format.js" as Format

// WebDAV 云备份: backups kept on a WebDAV server of the user's. It shows
// nothing by itself: 备份与安全 has one row for it, with what `summary` says,
// and opens the settings and the list of the server's backups from there.
Item {
    id: root
    width: 0; height: 0
    // a backup was fetched from the server: where it is, and its password
    signal restored(string path, string pwd)
    property var cfg: ({ url: "", user: "", password: "", dir: "", auto: "", backupPassword: "" })
    property var files: []
    property var state: null
    property bool working: false
    readonly property bool ready: String(cfg.url || "").trim() !== ""
    readonly property string host: String(cfg.url || "").replace(/^[a-z]+:\/\//i, "").split("/")[0]
    readonly property string summary: {
        if (!ready) return I18n.t("把备份存到自己的 WebDAV 服务器上，例如坚果云、Nextcloud")
        var auto = cfg.auto === "change" ? I18n.t("内容变化后自动备份") : cfg.auto === "daily" ? I18n.t("每天自动备份一次") : I18n.t("不自动备份")
        var last = state && state.error ? I18n.t("上次备份失败：") + state.error : state && state.last ? I18n.t("上次备份 ") + Session.ago(state.last) : I18n.t("还没有备份过")
        return host + " · " + last + " · " + auto
    }

    function load() {
        if (AppInfo.mock) return
        Api.getWebDAV().then(function (c) { cfg = c }, function () {})
        Api.getWebDAVState().then(s => state = s, function () {})
    }
    Component.onCompleted: load()
    function current() { return { url: url.text.trim(), user: user.text.trim(), password: pass.text, dir: dir.text.trim(), auto: auto.value || "", backupPassword: bpass.text } }
    function run(call, done) {
        working = true
        call.then(function (r) { working = false; done(r) }, function (e) { working = false; Session.fail(e) })
    }
    function openSettings() {
        url.text = cfg.url || ""; user.text = cfg.user || ""; pass.text = cfg.password || ""; dir.text = cfg.dir || ""; bpass.text = cfg.backupPassword || ""
        auto.value = cfg.auto || ""
        tested = ""
        settingsDialog.open()
    }
    function openFiles() {
        if (AppInfo.mock) { files = [{ name: "NextBox-desktop.json", device: "DESKTOP-EXAMPLE", modified: Date.now() - 3600000, size: 48211 }]; filesDialog.open(); return }
        run(Api.webDAVList(), function (l) { root.files = l || []; filesDialog.open() })
    }
    function backupNow() { run(Api.webDAVBackupNow(), function (m) { Session.notice(m, "success"); root.load() }) }
    // what the last 测试连接 said: "", "ok" or the error
    property string tested: ""

    NextboxDialog {
        id: settingsDialog
        width: 540
        title: I18n.t("WebDAV 云备份")
        confirmText: I18n.t("保存")
        busy: root.working
        onConfirmed: root.run(Api.saveWebDAV(root.current()), function () { Session.notice(I18n.t("WebDAV 设置已保存"), "success"); settingsDialog.close(); root.load() })
        NextboxSettingRow { label: I18n.t("地址"); hint: I18n.t("例如坚果云、Nextcloud 的 WebDAV 地址"); NextboxTextField { id: url; width: 280; mono: true; placeholder: "https://…" } }
        NextboxSettingRow { label: I18n.t("用户名"); NextboxTextField { id: user; width: Theme.controlWidth } }
        NextboxSettingRow { label: I18n.t("密码"); hint: I18n.t("多数服务要求使用单独生成的应用密码"); NextboxTextField { id: pass; width: Theme.controlWidth; password: true } }
        NextboxSettingRow { label: I18n.t("目录"); hint: I18n.t("备份放在服务器上的这个文件夹里"); NextboxTextField { id: dir; width: Theme.controlWidth; mono: true; placeholder: "NextBox" } }
        NextboxSettingRow { label: I18n.t("备份密码"); hint: I18n.t("填写后上传的备份会加密；备份里含有订阅地址，建议填写"); NextboxTextField { id: bpass; width: Theme.controlWidth; password: true; placeholder: I18n.t("可不填") } }
        NextboxSettingRow {
            label: I18n.t("自动备份")
            NextboxSelect {
                id: auto
                width: Theme.controlWidth
                options: [{ value: "", label: I18n.t("关闭") }, { value: "change", label: I18n.t("内容变化后") }, { value: "daily", label: I18n.t("每天一次") }]
                onChosen: v => value = v
            }
        }
        NextboxSettingRow {
            label: I18n.t("测试连接"); last: true
            hint: root.tested === "ok" ? I18n.t("连接成功") : root.tested !== "" ? root.tested : I18n.t("用上面填写的地址和账户试着连一次")
            NextboxButton {
                text: I18n.t("测试"); enabled: !root.working && url.text.trim() !== ""
                onClicked: { root.working = true; Api.testWebDAV(root.current()).then(function () { root.working = false; root.tested = "ok" }, function (e) { root.working = false; root.tested = String(e && e.message ? e.message : e).split("\n")[0] }) }
            }
        }
    }
    NextboxDialog {
        id: filesDialog
        width: 480
        title: I18n.t("服务器上的备份")
        confirmText: I18n.t("关闭")
        cancelText: ""
        onConfirmed: close()
        NextboxText { visible: root.files.length === 0; text: I18n.t("服务器上还没有备份"); color: Theme.text3 }
        Repeater {
            model: root.files
            Item {
                id: f
                required property var modelData
                required property int index
                width: parent.width; height: 44
                Rectangle { visible: f.index > 0; width: parent.width; height: 1; color: Theme.line }
                Column {
                    anchors { left: parent.left; right: get.left; rightMargin: 10; verticalCenter: parent.verticalCenter }
                    spacing: 1
                    NextboxText { width: parent.width; elide: Text.ElideMiddle; text: f.modelData.device || f.modelData.name }
                    NextboxText { text: new Date(f.modelData.modified).toLocaleString(Qt.locale("zh_CN"), "yyyy-MM-dd HH:mm") + " · " + Format.bytes(f.modelData.size); color: Theme.text3; font.pixelSize: Theme.fsFaint }
                }
                NextboxButton {
                    id: get
                    anchors { right: parent.right; verticalCenter: parent.verticalCenter }
                    small: true; text: I18n.t("恢复"); enabled: !root.working
                    // downloaded, then looked at like any other backup before anything is taken from it
                    onClicked: root.run(Api.webDAVRestore(f.modelData.name), function (r) { filesDialog.close(); root.restored(r.path, r.password || "") })
                }
            }
        }
    }
}
