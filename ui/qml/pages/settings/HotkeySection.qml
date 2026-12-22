import QtQuick
import NextBox

// 快捷键: global key combinations. A click on a field records the next
// combination; Esc cancels, Backspace clears.
Column {
    id: root
    spacing: 14
    readonly property var actions: [
        { id: "toggleProxy", label: I18n.t("连接 / 断开"), hint: "" },
        { id: "systemProxy", label: I18n.t("系统代理开关"), hint: "" },
        { id: "tun", label: I18n.t("TUN 模式开关"), hint: "" },
        { id: "routeMode", label: I18n.t("切换路由模式"), hint: I18n.t("规则分流 → 全局代理 → 全部直连") },
        { id: "showWindow", label: I18n.t("显示主界面"), hint: "" },
        { id: "testGroup", label: I18n.t("当前分组测延迟"), hint: "" }
    ]
    readonly property var keys: Session.settings.hotkeys || ({})
    property string recording: ""
    property var errors: ({})

    function setError(id, text) { var e = Object.assign({}, errors); e[id] = text; errors = e }
    function save(id, combo) {
        var next = Object.assign({}, keys)
        if (combo) next[id] = combo; else delete next[id]
        Session.patch({ hotkeys: next })
    }
    // a Qt key → the names the core knows (internal/sys/combo.go)
    function keyName(key, keypad) {
        if (key >= Qt.Key_A && key <= Qt.Key_Z) return String.fromCharCode(key)
        if (key >= Qt.Key_0 && key <= Qt.Key_9) return (keypad ? "Num" : "") + String.fromCharCode(key)
        if (key >= Qt.Key_F1 && key <= Qt.Key_F24) return "F" + (key - Qt.Key_F1 + 1)
        var names = {}
        names[Qt.Key_Space] = "Space"; names[Qt.Key_PageUp] = "PageUp"; names[Qt.Key_PageDown] = "PageDown"; names[Qt.Key_End] = "End"; names[Qt.Key_Home] = "Home"
        names[Qt.Key_Left] = "Left"; names[Qt.Key_Up] = "Up"; names[Qt.Key_Right] = "Right"; names[Qt.Key_Down] = "Down"; names[Qt.Key_Insert] = "Insert"; names[Qt.Key_Delete] = "Delete"
        names[Qt.Key_QuoteLeft] = "Backquote"; names[Qt.Key_Minus] = "Minus"; names[Qt.Key_Equal] = "Equal"; names[Qt.Key_BracketLeft] = "BracketLeft"; names[Qt.Key_BracketRight] = "BracketRight"
        names[Qt.Key_Backslash] = "Backslash"; names[Qt.Key_Semicolon] = "Semicolon"; names[Qt.Key_Apostrophe] = "Quote"; names[Qt.Key_Comma] = "Comma"; names[Qt.Key_Period] = "Period"; names[Qt.Key_Slash] = "Slash"
        return names[key] || ""
    }
    function pressed(id, event) {
        event.accepted = true
        if (event.key === Qt.Key_Escape) { recording = ""; return }
        var mods = []
        if (event.modifiers & Qt.ControlModifier) mods.push("Ctrl")
        if (event.modifiers & Qt.AltModifier) mods.push("Alt")
        if (event.modifiers & Qt.ShiftModifier) mods.push("Shift")
        if (event.modifiers & Qt.MetaModifier) mods.push("Win")
        if ((event.key === Qt.Key_Backspace || event.key === Qt.Key_Delete) && !mods.length) { recording = ""; save(id, ""); return }
        var key = keyName(event.key, !!(event.modifiers & Qt.KeypadModifier))
        if (!key) return // a modifier alone: wait for the key
        recording = ""
        var combo = mods.concat([key]).join("+")
        if (!mods.length && !/^F\d/.test(key)) { setError(id, I18n.t("组合键至少要有 Ctrl、Alt、Shift 或 Win 中的一个")); return }
        var other = actions.find(a => a.id !== id && keys[a.id] === combo)
        if (other) { setError(id, I18n.t("已用于「") + other.label + "」"); return }
        Api.testHotkey(combo).then(function () { setError(id, ""); save(id, combo) }, function (e) { setError(id, e.message) })
    }

    NextboxCard {
        title: I18n.t("全局快捷键")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            // not one of the global ones: it works in the window only and cannot be changed
            NextboxSettingRow {
                label: I18n.t("粘贴导入")
                hint: I18n.t("在「启动」或「节点」页按 Ctrl+V，读取剪贴板，自动判断是订阅链接还是节点链接并导入。") + I18n.t("仅在窗口内有效，不可修改")
                Row {
                    spacing: 4
                    Repeater {
                        model: ["Ctrl", "V"]
                        Rectangle {
                            required property string modelData
                            width: cap.implicitWidth + 16; height: 24; radius: 6
                            color: Theme.fill; border.width: 1; border.color: Theme.stroke
                            NextboxText { id: cap; anchors.centerIn: parent; text: parent.modelData; font.family: Theme.mono; font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold }
                        }
                    }
                }
            }
            Repeater {
                model: root.actions
                NextboxSettingRow {
                    id: row
                    required property var modelData
                    required property int index
                    label: modelData.label
                    hint: root.errors[modelData.id] || modelData.hint
                    last: index === root.actions.length - 1
                    Rectangle {
                        id: box
                        readonly property bool active: root.recording === row.modelData.id
                        width: 200; height: Theme.control; radius: Theme.radiusSm
                        color: Theme.inputBg
                        border.width: 1
                        border.color: active ? Theme.accent : root.errors[row.modelData.id] ? Theme.bad : Theme.inputBorder
                        Behavior on border.color { ColorAnimation { duration: Motion.fast } }
                        focus: active
                        Keys.onPressed: event => root.pressed(row.modelData.id, event)
                        TapHandler { onTapped: { root.setError(row.modelData.id, ""); root.recording = row.modelData.id; box.forceActiveFocus() } }
                        onActiveFocusChanged: if (!activeFocus && active) root.recording = ""
                        NextboxText {
                            anchors.centerIn: parent
                            text: box.active ? I18n.t("按下组合键…") : root.keys[row.modelData.id] || I18n.t("未设置")
                            color: box.active ? Theme.accent : root.keys[row.modelData.id] ? Theme.text : Theme.text3
                            font.family: root.keys[row.modelData.id] && !box.active ? Theme.mono : Theme.font
                        }
                    }
                    NextboxButton { visible: !!root.keys[row.modelData.id]; kind: "ghost"; small: true; text: I18n.t("清除"); anchors.verticalCenter: parent.verticalCenter; onClicked: root.save(row.modelData.id, "") }
                }
            }
        }
    }
    NextboxText { text: I18n.t("点一下输入框，再按下想用的组合键。Esc 取消，Backspace 清除。"); color: Theme.text3; font.pixelSize: Theme.fsSmall }
}
