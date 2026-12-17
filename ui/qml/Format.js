.pragma library

// the chosen language's texts (I18n.qml sets it); t() as there
var table = null
function t(text) { return table && table[text] !== undefined ? table[text] : text }

function bytes(n) {
    if (!n || n < 0) return "0 B"
    var units = ["B", "KB", "MB", "GB", "TB"], i = 0
    while (n >= 1024 && i < units.length - 1) { n /= 1024; i++ }
    return (n < 10 && i > 0 ? n.toFixed(2) : n < 100 && i > 0 ? n.toFixed(1) : Math.round(n)) + " " + units[i]
}

function speed(n) { return bytes(n) + "/s" }

function duration(ms) {
    var s = Math.max(0, Math.floor(ms / 1000))
    var h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60), sec = s % 60
    function pad(x) { return x < 10 ? "0" + x : "" + x }
    return h > 0 ? h + ":" + pad(m) + ":" + pad(sec) : pad(m) + ":" + pad(sec)
}

// "12/17 19:04", with the year instead of the time when it is another year
function shortTime(unixSeconds) {
    var d = new Date(unixSeconds * 1000), pad = function (x) { return (x < 10 ? "0" : "") + x }
    if (d.getFullYear() !== new Date().getFullYear()) return d.getFullYear() + "/" + (d.getMonth() + 1) + "/" + d.getDate()
    return (d.getMonth() + 1) + "/" + d.getDate() + " " + pad(d.getHours()) + ":" + pad(d.getMinutes())
}
function latency(ms) { return ms > 0 ? ms + " ms" : ms < 0 ? t("超时") : t("未测试") }

// "DE" → the two regional indicator symbols of its flag
function flag(code) {
    if (!code || code.length !== 2) return ""
    var up = code.toUpperCase()
    return String.fromCodePoint(0x1F1E6 + up.charCodeAt(0) - 65, 0x1F1E6 + up.charCodeAt(1) - 65)
}
