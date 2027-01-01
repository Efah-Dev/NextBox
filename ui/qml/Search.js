.pragma library
.import "Places.js" as Places

// Looking for nodes, the same wherever there is a field to do it in: the node
// page, 指定节点 of a rule, the nodes offered to a chain, the members picked
// for a policy group by hand.
//
// A comma (also ， ; ； |) between words means any of them, a space all of
// them: "JP,SG,TW,HK" is the nodes of four regions, "香港 IEPL" the ones with
// both words. A word is looked for in the name, the protocol, the server and
// the region (its code and its names, so "JP" finds a node that only says
// 东京, or says nothing but has the flag).

// "JP, 香港 IEPL" → [["jp"], ["香港", "iepl"]]: the terms, each a list of words
function terms(query) {
    return String(query || "").split(/[,，;；|]+/).map(function (t) { return t.trim().toLowerCase().split(/\s+/).filter(function (w) { return w !== "" }) }).filter(function (t) { return t.length > 0 })
}
// the terms as they were typed, for showing them (the search itself does not mind the case)
function typed(query) {
    return String(query || "").split(/[,，;；|]+/).map(function (t) { return t.trim().replace(/\s+/g, " ") }).filter(function (t) { return t !== "" })
}
// What a node is looked for in. `flag` is its region as the lists show it
// (Session.dress sets it: detected, or read from the name).
function hay(p) {
    var code = p.flag || ""
    // (a WireGuard node has its server as its first peer; with AmneziaWG settings it is also found as that)
    var ob = p.outbound || {}, peer = (ob.peers || [])[0] || {}
    var port = ob.server_port || peer.port || ""
    return [p.name, p.type, p.type === "wireguard" && ob.amnezia ? "amneziawg" : "", ob.server || peer.address || "", code, code ? Places.name(code, "zh-CN") : "", code ? Places.name(code, "en") : "", port ? ":" + port : "", ""].join(" ").toLowerCase()
}
// (":443" is a port: the nodes on exactly that one, not on 4430 as well)
function termMatches(term, h) { return term.every(function (w) { return /^:\d+$/.test(w) ? h.indexOf(w + " ") >= 0 : h.indexOf(w) >= 0 }) }
// any of the terms; no terms at all find everything
function matches(terms, h) { return terms.length === 0 || terms.some(function (t) { return termMatches(t, h) }) }
// the nodes of a list that a query finds
function filter(list, query) {
    var t = terms(query)
    return t.length === 0 ? list : list.filter(function (p) { return matches(t, hay(p)) })
}
