import QtQuick
import NextBox

// A text or number field bound to one setting: saved when the field is left
// or Enter is pressed. A number outside min..max is put back.
NextboxTextField {
    id: field
    property string key
    property bool number: false
    property int min: 0
    property int max: 65535
    // 0 means "the default": shown as an empty field with the default as its placeholder
    property bool zeroBlank: false

    function show() { if (!input.activeFocus) text = Session.settings[key] === undefined || (zeroBlank && !Session.settings[key]) ? "" : String(Session.settings[key]) }
    Component.onCompleted: show()
    Connections { target: Session; function onSettingsChanged() { field.show() } }
    onCommitted: t => {
        var c = {}
        if (number && zeroBlank && t.trim() === "") c[key] = 0
        else if (number) {
            var n = parseInt(t)
            if (isNaN(n) || n < min || n > max) { Session.notice(I18n.t("请输入 ") + min + I18n.t(" 到 ") + max + I18n.t(" 之间的数字"), "error"); show(); return }
            c[key] = n
        } else c[key] = t.trim()
        Session.patch(c)
    }
}
