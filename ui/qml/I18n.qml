pragma Singleton
import QtQuick
import "Strings.js" as Strings
import "Labels.js" as Labels
import "Format.js" as Format

// The interface's language. Texts are written in Simplified Chinese in the
// source; t() gives the same text in the chosen language, or the text itself
// when there is no translation. A binding that calls t() is evaluated again
// when the language changes.
QtObject {
    id: i18n
    property string language: "zh-CN"      // "zh-CN", "zh-TW" or "en"
    readonly property var table: language === "en" ? Strings.en : language === "zh-TW" ? Strings.tw : null
    // One Chinese word can be two things (连接: the page, and the button that
    // connects): `sense` picks the translation written for that use
    // ("连接@@action" in i18n/en-extra.json).
    function t(text, sense) {
        var tb = table
        if (!tb) return text
        if (sense !== undefined && tb[text + "@@" + sense] !== undefined) return tb[text + "@@" + sense]
        return tb[text] !== undefined ? tb[text] : text
    }
    // a text with places for values: tf("第 {0} 行", 3)
    function tf(text) {
        var s = t(text)
        for (var i = 1; i < arguments.length; i++) s = s.split("{" + (i - 1) + "}").join(String(arguments[i]))
        return s
    }
    // the libraries name things too (rule kinds, latency words)
    onTableChanged: { Labels.table = table; Format.table = table }
}
