import QtQuick
import NextBox

// The User-Agent a subscription is downloaded with: one of the common ones,
// or typed. "" follows the one of the settings.
Row {
    id: root
    property string value: ""
    spacing: 8
    readonly property var known: [
        { value: "", label: I18n.t("跟随设置") },
        { value: "clash-verge/v2.4.2", label: "Clash Verge" },
        { value: "clash.meta", label: "Clash Meta" },
        { value: "sing-box", label: "sing-box" },
        { value: "v2rayN", label: "v2rayN" }
    ]
    readonly property bool own: !known.some(k => k.value === value)
    property bool typing: false
    function set(v) { value = v; typing = !known.some(k => k.value === v); field.text = v }
    NextboxSelect {
        id: pick
        width: 150
        value: root.typing || root.own ? "own" : root.value
        options: root.known.concat([{ value: "own", label: I18n.t("自己填") }])
        onChosen: v => {
            if (v === "own") { root.typing = true; field.input.forceActiveFocus(); return }
            root.typing = false; root.value = v; field.text = v
        }
    }
    NextboxTextField {
        id: field
        width: root.width - pick.width - root.spacing
        mono: true
        enabled: root.typing || root.own
        opacity: enabled ? 1 : 0.6
        placeholder: Session.settings.subUserAgent || ""
        onEdited: t => root.value = t.trim()
    }
}
