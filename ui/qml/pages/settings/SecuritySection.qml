import QtQuick
import NextBox

// 安全: how the node list is kept on disk, and where the data is.
Column {
    id: root
    spacing: 14
    readonly property string mode: Session.encryption
    property bool wantPassword: false
    onModeChanged: wantPassword = false
    function probe(what) { if (what === "password") wantPassword = true }

    function change(to, password) {
        Api.setEncryption(to, password).then(function () {
            Session.notice(to === "" ? I18n.t("已改为不加密") : to === "windows" ? I18n.t("已改为由 Windows 账户保护") : I18n.t("已设置启动密码"), "success")
            pass1.text = ""; pass2.text = ""
        }, Session.fail)
    }

    // one of the two ways to keep it: a card that is chosen
    component Way: NextboxPressable {
        id: way
        property bool on: false
        property string title
        property string note
        property string badge
        height: wayText.height + 24
        pressScale: 0.985
        Accessible.role: Accessible.RadioButton
        Accessible.name: title
        Accessible.checked: on
        Rectangle {
            anchors.fill: parent
            radius: Theme.radiusSm + 2
            color: Theme.cardSolid
            border.width: 1
            border.color: way.on ? Theme.accent : Theme.inputBorder
            Behavior on border.color { ColorAnimation { duration: Motion.fast } }
            NextboxTint { anchors.margins: 1; radius: parent.radius - 1; color: Theme.fillHover; shown: way.hovered && !way.on }
            NextboxTint { anchors.margins: 1; radius: parent.radius - 1; color: Theme.accentSoft; shown: way.on }
        }
        Column {
            id: wayText
            x: 14; y: 12
            width: parent.width - 28
            spacing: 4
            Row {
                spacing: 8
                NextboxText { text: way.title; font.weight: Theme.semiBold }
                NextboxBadge { visible: way.badge !== ""; text: way.badge; anchors.verticalCenter: parent.verticalCenter }
            }
            NextboxText { width: parent.width; text: way.note; color: way.on ? Theme.text2 : Theme.text3; font.pixelSize: Theme.fsSmall; wrapMode: Text.Wrap; lineHeight: 1.25 }
        }
    }

    NextboxCard {
        title: I18n.t("安全")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow {
                label: I18n.t("加密保存节点和订阅")
                hint: root.mode === "" ? I18n.t("现在节点和订阅地址以明文保存在数据目录，别人拿到文件就能读取") : I18n.t("防止别人直接读取数据目录里的节点和订阅地址")
                last: root.mode !== "" || root.wantPassword
                NextboxSwitch { checked: root.mode !== "" || root.wantPassword; onToggled: on => { if (on) root.change("windows", ""); else { root.wantPassword = false; if (root.mode !== "") root.change("", "") } } }
            }
            NextboxReveal {
                id: ways
                shown: root.mode !== "" || root.wantPassword
                grow: Motion.morph
                width: parent.width
                contentHeight: Math.max(wayA.height, wayB.height) + 12
                Way {
                    id: wayA
                    x: 22; width: (parent.width - 22 - 12) / 2
                    on: root.mode === "windows" && !root.wantPassword
                    title: I18n.t("跟随 Windows 账户"); badge: I18n.t("推荐")
                    note: I18n.t("不用密码，只有这台电脑的当前账户能打开。换电脑前先导出备份。")
                    onClicked: { root.wantPassword = false; if (root.mode !== "windows") root.change("windows", "") }
                }
                Way {
                    id: wayB
                    x: wayA.x + wayA.width + 12; width: wayA.width
                    on: root.mode === "password" || root.wantPassword
                    title: I18n.t("启动密码")
                    note: I18n.t("每次打开 NextBox 都要输入；开机自启会停在解锁界面。忘记密码无法恢复。")
                    onClicked: { root.wantPassword = true; pass1.input.forceActiveFocus() }
                }
            }
            NextboxSettingRow {
                sub: true
                shown: root.wantPassword || root.mode === "password"
                label: root.mode === "password" ? I18n.t("修改启动密码") : I18n.t("设置启动密码")
                hint: I18n.t("忘记密码后无法找回节点，请先导出一份备份")
                Column {
                    spacing: 8
                    NextboxTextField { id: pass1; width: Theme.controlWidth; password: true; placeholder: I18n.t("新密码") }
                    NextboxTextField { id: pass2; width: Theme.controlWidth; password: true; placeholder: I18n.t("再输入一次") }
                    NextboxReveal {
                        shown: pass2.text.length > 0 && pass1.text !== pass2.text
                        gap: 8
                        NextboxText { text: I18n.t("两次输入的密码不一致"); color: Theme.bad; font.pixelSize: Theme.fsSmall }
                    }
                    NextboxButton {
                        kind: "primary"; text: I18n.t("保存密码")
                        enabled: pass1.text.length > 0 && pass1.text === pass2.text
                        onClicked: root.change("password", pass1.text)
                    }
                }
            }
            Row { visible: root.mode !== "" || root.wantPassword; width: parent.width; clip: true; spacing: 4; Repeater { model: Math.max(0, Math.ceil(root.width / 8)); Rectangle { width: 4; height: 1; color: Theme.line } } }
            NextboxSettingRow {
                label: I18n.t("数据目录"); last: true
                hint: Session.dataDir || I18n.t("节点、设置和备份都保存在这里")
                NextboxButton { icon: "folder"; text: I18n.t("打开"); onClicked: Session.openDataDir() }
            }
        }
    }
}
