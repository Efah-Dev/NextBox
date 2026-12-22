.pragma library
.import "Data.js" as Data

// The rule sets there are to choose from (Data.ruleSets, from
// shared/rule-sets.json): the site categories ("geosite") and the regions of
// addresses ("geoip") by name. A rule names them by kind and name; the three
// that come with the program are told by their tags ("geosite-cn").

var sets = Data.ruleSets
var known = null
function index() {
    if (known) return known
    known = { geosite: {}, geoip: {} }
    for (var i = 0; i < sets.geosite.length; i++) known.geosite[sets.geosite[i]] = true
    for (var j = 0; j < sets.geoip.length; j++) known.geoip[sets.geoip[j]] = true
    return known
}
// is there a rule set of this kind and name
function has(kind, name) { var k = index()[kind]; return !!(k && k[name]) }
function bundled(kind, name) { return sets.bundled.indexOf(kind + "-" + name) >= 0 }
function total() { return sets.geosite.length + sets.geoip.length }
// a name as a rule keeps it: without spaces, in small letters (the names of the categories and the codes of the regions are)
function tidy(name) { return String(name || "").trim().toLowerCase() }

// Every rule set, in the order the picker lists them: { key, kind, name, hint
// (the Chinese line about a category, "" for most; nothing for a region, whose
// line is its country's name), bundled, common }.
var all = null
function entries() {
    if (all) return all
    var common = {}
    for (var c = 0; c < sets.common.length; c++) common[sets.common[c]] = c + 1
    all = []
    for (var i = 0; i < sets.geosite.length; i++) {
        var n = sets.geosite[i]
        all.push({ key: "geosite:" + n, kind: "geosite", name: n, hint: sets.hints[n] || "", bundled: bundled("geosite", n), common: common[n] || 0 })
    }
    for (var j = 0; j < sets.geoip.length; j++) {
        var code = sets.geoip[j]
        all.push({ key: "geoip:" + code, kind: "geoip", name: code, hint: "", bundled: bundled("geoip", code), common: 0 })
    }
    return all
}
