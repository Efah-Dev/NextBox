import QtQuick
import NextBox

// 安全: how the node list is kept on disk.
Column {
    id: root
    spacing: 14
    readonly property string mode: Session.encryption

    function change(to, password) {
        Api.setEncryption(to, password).then(function () {
            Session.notice(to === "" ? I18n.t("已改为不加密") : to === "windows" ? I18n.t("已改为由 Windows 账户保护") : I18n.t("已设置启动密码"), "success")
            pass1.text = ""; pass2.text = ""
        }, Session.fail)
    }

    NextboxCard {
        title: I18n.t("节点列表的保存方式")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow {
                label: I18n.t("加密方式")
                hint: root.mode === "windows" ? I18n.t("只有这台电脑上的这个 Windows 账户能读取，无需输入密码")
                    : root.mode === "password" ? I18n.t("每次启动 NextBox 时输入密码后才能读取节点") : I18n.t("节点和订阅地址以明文保存在数据目录")
                NextboxSegmented {
                    width: 330
                    value: root.mode
                    options: [{ value: "", label: I18n.t("不加密") }, { value: "windows", label: I18n.t("Windows 账户") }, { value: "password", label: I18n.t("启动密码") }]
                    onChosen: v => { if (v === "password") { pass1.input.forceActiveFocus(); wantPassword = true } else { wantPassword = false; if (v !== root.mode) root.change(v, "") } }
                }
            }
            NextboxSettingRow {
                shown: wantPassword || root.mode === "password"
                label: root.mode === "password" ? I18n.t("修改启动密码") : I18n.t("设置启动密码")
                hint: I18n.t("忘记密码后无法找回节点，请先导出一份备份")
                last: true
                Column {
                    spacing: 8
                    NextboxTextField { id: pass1; width: Theme.controlWidth; password: true; placeholder: I18n.t("新密码") }
                    NextboxTextField { id: pass2; width: Theme.controlWidth; password: true; placeholder: I18n.t("再输入一次") }
                    NextboxButton {
                        kind: "primary"; text: I18n.t("保存密码")
                        enabled: pass1.text.length > 0 && pass1.text === pass2.text
                        onClicked: root.change("password", pass1.text)
                    }
                    NextboxText { visible: pass2.text.length > 0 && pass1.text !== pass2.text; text: I18n.t("两次输入的密码不一致"); color: Theme.bad; font.pixelSize: Theme.fsSmall }
                }
            }
        }
    }
    property bool wantPassword: false
}
