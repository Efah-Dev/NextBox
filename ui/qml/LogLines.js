.pragma library

// What a line of the log is: an error, a warning, and the hosts it names.
// One test for the home page's count (Session.logCounts) and the log page's
// levels, so that the number on the link is the number of rows it opens.
// Checked by tools/check-logs.mjs.

// A line's level is the one the core wrote. NextBox's own lines have none:
// they count as errors when they report a failure.
function isError(l) { return /\b(FATAL|ERROR|PANIC)\b/.test(l) || (l.indexOf("[GUI]") >= 0 && /失败|错误|意外退出/.test(l)) }
// (an error is a warning too: the level 警告 shows both)
function isWarn(l) { return isError(l) || /\bWARN(ING)?\b/.test(l) }

// How many of the lines the level 警告 shows, and how many the level 错误.
function counts(lines) {
    var warn = 0, error = 0
    for (var i = 0; i < lines.length; i++) {
        if (isError(lines[i])) { warn++; error++ }
        else if (/\bWARN(ING)?\b/.test(lines[i])) warn++
    }
    return { warn: warn, error: error }
}

// ---- the domain names and addresses a line names, in the order they stand, each once
// and without its port; at most `most` of them.

// what ends like a domain name and is a file
var files = { exe: 1, dll: 1, sys: 1, json: 1, txt: 1, log: 1, srs: 1, db: 1, dat: 1, ini: 1, yaml: 1, yml: 1, zip: 1, go: 1, html: 1, js: 1 }

function isIPv4(s) {
    var m = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(s)
    return !!m && m.slice(1).every(function (n) { return Number(n) <= 255 })
}
function isIPv6(s) {
    var halves = s.split("::")
    if (halves.length > 2) return false
    var groups = []
    for (var h = 0; h < halves.length; h++) if (halves[h] !== "") groups = groups.concat(halves[h].split(":"))
    if (!groups.every(function (g) { return /^[0-9a-fA-F]{1,4}$/.test(g) })) return false
    // (two groups at least: "::" alone and "::1" say nothing worth copying)
    return halves.length === 2 ? groups.length >= 2 && groups.length <= 7 : groups.length === 8
}
function isDomain(s) {
    if (!/^(?:[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?\.)+[A-Za-z]{2,}$/.test(s)) return false
    var end = s.slice(s.lastIndexOf(".") + 1)
    // (a name of the program's own code, "net.OpError", is not one: a domain's ending is of one case)
    if (end !== end.toLowerCase() && end !== end.toUpperCase()) return false
    return !files[end.toLowerCase()]
}
function hosts(line, most) {
    var out = [], seen = {}
    // the time in front is not an address
    var l = String(line), lead = /^(?:[+-]\d{4} )?(?:\d{4}-\d{2}-\d{2} )?\d{2}:\d{2}:\d{2}(?:\.\d+)?/.exec(l)
    var re = /[A-Za-z0-9.:_-]+/g, m
    re.lastIndex = lead ? lead[0].length : 0
    while ((m = re.exec(l)) !== null && out.length < (most || 3)) {
        var before = l.charAt(m.index - 1), after = l.charAt(m.index + m[0].length)
        // part of a path ("C:\x\a.exe", "a/b.go"; not what follows "//"), or a call ("a.b(")
        if (before === "\\" || (before === "/" && l.charAt(m.index - 2) !== "/") || after === "(") continue
        var t = m[0].replace(/^[.:]+|[.:]+$/g, ""), host = ""
        if (t.indexOf("::") >= 0 || t.split(":").length > 5) host = isIPv6(t) ? t : ""
        else {
            var port = /^([^:]*):\d{1,5}$/.exec(t)
            if (port) t = port[1]
            if (isIPv4(t) || isDomain(t)) host = t
        }
        if (host && !seen[host.toLowerCase()]) { seen[host.toLowerCase()] = true; out.push(host) }
    }
    return out
}
