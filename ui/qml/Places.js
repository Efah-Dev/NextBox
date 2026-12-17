.pragma library
.import "Data.js" as Data

// Countries of nodes: guessing one from a node's name, and its name in the
// interface's language. The same rules as internal/geo (Go) and the web
// interface's country.ts; the words come from places.json through Data.js.

// "DE" → the country's name ("德国"); the code itself when there is none
function name(code, lang) {
    if (!code) return ""
    var table = Data.countryNames[lang || "zh-CN"] || Data.countryNames["zh-CN"]
    return table[code] || code
}

var codes = {}
var latin = []
;(function () {
    function escape(s) { return s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&") }
    for (var i = 0; i < Data.places.length; i++) {
        var p = Data.places[i]
        codes[p[0]] = true
        latin.push(p[2].length ? new RegExp("(^|[^a-z])(" + p[2].map(escape).join("|") + ")($|[^a-z])") : null)
    }
})()

// bare codes count as "UK" does for Great Britain
var aliases = { UK: "GB" }
var cache = {}

// Guesses the country from a node name; "" when nothing points to one.
function guess(nodeName) {
    var hit = cache[nodeName]
    if (hit === undefined) hit = cache[nodeName] = find(String(nodeName))
    return hit
}

function find(s) {
    // a flag emoji says it best: two regional indicators (U+1F1E6..1F1FF)
    var flag = /\uD83C([\uDDE6-\uDDFF])\uD83C([\uDDE6-\uDDFF])/.exec(s)
    if (flag) return String.fromCharCode(flag[1].charCodeAt(0) - 0xDDE6 + 65, flag[2].charCodeAt(0) - 0xDDE6 + 65)
    var i, m
    // Chinese words match anywhere, a more specific place before one it contains
    for (i = 0; i < Data.places.length; i++) {
        var zh = Data.places[i][1]
        for (var j = 0; j < zh.length; j++) if (s.indexOf(zh[j]) >= 0) return Data.places[i][0]
    }
    // Latin words only as whole words
    var lower = s.toLowerCase()
    for (i = 0; i < latin.length; i++) if (latin[i] && latin[i].test(lower)) return Data.places[i][0]
    // bare codes (HK, JP-01, [US]) count only when written in upper case
    var re = /(?:^|[^A-Za-z])([A-Z]{2})(?=$|[^A-Za-z])/g
    while ((m = re.exec(s)) !== null) {
        var code = aliases[m[1]] || m[1]
        // "GB" right after a number ("123.45 GB", "500GB") is a size
        if (code === "GB" && /\d\s*$/.test(s.slice(0, m.index + m[0].length - 2))) continue
        if (codes[code]) return code
    }
    return lowerCode(s)
}

// Lower case codes count only where node names put a code, not a word: in
// brackets ("[tw]"), before a number ("us-01", "jp1"), or at the start
// before a dash ("us-lax-01").
var lowerWords = { to: 1, "in": 1, is: 1, it: 1, on: 1, or: 1, of: 1, at: 1, as: 1, by: 1, be: 1, "do": 1, go: 1, me: 1, my: 1, no: 1, so: 1, up: 1, an: 1, am: 1, we: 1, he: 1, "if": 1 }
function lowerCode(s) {
    var patterns = [/[[(【（|]\s*([a-z]{2})\s*[\])】）|]/g, /(?:^|[^a-z0-9])([a-z]{2})[-_ .]?[0-9]/g, /^([a-z]{2})-[a-z]/g]
    for (var i = 0; i < patterns.length; i++) {
        var m
        while ((m = patterns[i].exec(s)) !== null) {
            if (i === 2 && lowerWords[m[1]]) continue
            var up = m[1].toUpperCase()
            var code = aliases[up] || up
            if (codes[code]) return code
        }
    }
    return ""
}

// Where a node is, as shown: the detection that matches the chosen source
// (Settings.countrySource), otherwise a guess from the name. A chain proxy
// without its own answer falls back to its last hop.
function ofNode(p, countrySource) {
    var source = countrySource || "exit"
    if (p.country && p.countrySource === source) return p.country
    var members = p.members || []
    var last = members.length ? members[members.length - 1] : null
    if (last && !last.missing && last.country && last.countrySource === source) return last.country
    return guess(p.name) || (last && !last.missing ? guess(last.name) : "")
}
