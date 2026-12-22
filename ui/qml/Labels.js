.pragma library
.import "Data.js" as Data

// the chosen language's texts (I18n.qml sets it); t() as there
var table = null
function t(text) { return table && table[text] !== undefined ? table[text] : text }

// How routing steps are named, the same everywhere they show (the home page,
// later the connections and the rules pages). From the web interface's
// policies.ts and connRules.ts.

var scenes = { cn: t("绕过中国大陆"), ai: t("AI 服务"), media: t("流媒体"), games: t("游戏下载直连") }

function kind(k) { return Data.ruleKinds[k] ? t(Data.ruleKinds[k]) : k }

// A rule: its own name, its service, or what it matches ("域名 a.com, b.com 等 5 个").
function rule(r) {
    if (r.name) return r.name
    if (r.app && Data.services[r.app]) return t(Data.services[r.app])
    if (r.kind === "set") return t("规则集")
    var values = r.values || []
    var count = r.count !== undefined && r.count !== 0 ? r.count : values.length
    var more = count - Math.min(values.length, 2)
    return kind(r.kind) + " " + values.slice(0, 2).join(", ") + (more > 0 ? t(" 等 ") + count + t(" 个") : "")
}

// The routing step a connection took: { text, tag } (tag: 规则集, 场景 or "").
function match(c) {
    var m = c.match || {}
    switch (m.source) {
    case "rule": return { text: rule({ kind: m.kind || "", values: m.values, name: m.name, app: m.app, count: m.count }), tag: m.kind === "set" ? t("规则集") : "" }
    case "scene": return { text: scenes[m.scene] || m.scene || "", tag: t("场景") }
    case "private": return { text: t("局域网和本机地址"), tag: "" }
    case "excluded": return { text: t("TUN 排除网段"), tag: "" }
    case "dns": return { text: t("DNS 查询"), tag: "" }
    case "probe": return { text: t("NextBox 的检测"), tag: "" }
    case "final": return { text: t("其余流量"), tag: "" }
    }
    return { text: String(c.rule || "").replace(/ => .*$/, "") || "—", tag: "" }
}
