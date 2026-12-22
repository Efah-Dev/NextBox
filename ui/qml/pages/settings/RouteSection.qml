import QtQuick
import QtQuick.Controls.Basic
import NextBox
import "../../Labels.js" as Labels
import "../../Data.js" as Data

// 分流规则 as a path: traffic comes in at the top and meets the steps in
// order; the first one that matches decides where it goes, and what matches
// none takes the last step. Each step can be switched off, moved, sent
// somewhere else or removed.
Column {
    id: root
    spacing: 14

    // The rules the steps are made of. Every change of any setting hands the page a new list;
    // the steps are only made again when the rules themselves changed (otherwise a change of
    // the mode rebuilt them all in the middle of the path's opening or closing).
    property var rules: []
    property string rulesText: "[]"
    function takeRules() {
        var t = JSON.stringify(Session.settings.rules || [])
        if (t === rulesText) return
        rulesText = t
        rules = Session.settings.rules || []
    }
    Connections { target: Session; function onSettingsChanged() { root.takeRules() } }
    // the mode as chosen here: it is followed at once, before the core has answered
    property string modeNow: Session.routeMode
    Connections { target: Session; function onRouteModeChanged() { root.modeNow = Session.routeMode } }
    function chooseMode(v) { modeNow = v; Session.setRouteMode(v) }
    readonly property var scenes: Session.settings.scenes || []
    property var policies: []
    property var setStatus: null
    function loadSetStatus() { if (!AppInfo.mock) Api.ruleSetStatus().then(s => setStatus = s, function () {}); else setStatus = { needed: 12, present: 12, updatedAt: Date.now() / 1000 - 3600 * 6 } }
    Component.onCompleted: {
        takeRules()
        loadSetStatus()
        loadNodes()
        if (!AppInfo.mock) { Api.getPolicies().then(p => policies = p || [], function () {}); Api.adBlockSources().then(l => { if (l && l.length) root.adSources = l }, function () {}) }
        else adSources = [{ id: "", name: "", note: "" }, { id: "anti-ad", name: "anti-AD", note: "" }, { id: "adrules", name: "AdRules", note: "" }]
    }
    // ---- a step is moved by dragging its grip: from its place to before the step at dragTo
    property int dragFrom: -1
    property int dragTo: -1
    property real dragDy: 0             // how far the dragged step has been moved
    readonly property real stepHeight: 54
    readonly property bool dragMoves: dragFrom >= 0 && dragTo >= 0 && dragTo !== dragFrom && dragTo !== dragFrom + 1
    function dragOver(y) {
        var to = rules.length
        for (var i = 0; i < rules.length; i++) {
            var it = steps.itemAt(i)
            if (it && it.visible && y < it.y + it.height / 2) { to = i; break }
        }
        dragTo = to
    }
    // let go: the step settles into its new place (or back into its own), then the path is the new order
    function dropStep() {
        if (dragFrom < 0 || settle.running) return
        var here = steps.itemAt(dragFrom), there = dragMoves ? steps.itemAt(dragTo > dragFrom ? dragTo - 1 : dragTo) : here
        settle.to = here && there ? there.y - here.y : 0
        settle.restart()
    }
    NumberAnimation { id: settle; target: root; property: "dragDy"; duration: Motion.fast; easing.type: Easing.OutCubic; onFinished: root.stepLanded() }
    function stepLanded() {
        var from = dragFrom, to = dragTo, moves = dragMoves
        dragFrom = -1; dragTo = -1; dragDy = 0
        if (!moves) return
        var list = copyRules(), item = list.splice(from, 1)[0]
        list.splice(to > from ? to - 1 : to, 0, item)
        rules = list; rulesText = JSON.stringify(list)   // shown at once; the saved settings follow
        saveRules(list)
    }

    // Every node, for the targets that name one ("node:<id>": the traffic of
    // that rule always goes through this node, whichever is selected).
    property var allNodes: []
    property var nodeNames: ({})
    // nodes chosen here that no saved rule names yet (a dialog still open)
    property var pickedNodes: []
    function loadNodes() {
        if (AppInfo.mock) {
            allNodes = [["Tokyo 01 IEPL", "JP"], ["日本 东京 02", "JP"], ["SG-Premium 03", "SG"], ["台湾 家宽 01", "TW"], ["HK 移动优化 05", "HK"], ["Los Angeles 01", "US"]].map((n, i) => ({ id: i + 1, name: n[0], country: n[1], type: "vless", groupId: 1 }))
            var mm = {}; allNodes.forEach(n => mm[n.id] = n.name); nodeNames = mm; return
        }
        Api.getProfiles(0).then(function (list) {
            var m = {}
            ;(list || []).forEach(n => m[n.id] = n.name)
            allNodes = list || []; nodeNames = m
        }, function () {})
    }
    function nodeOf(t) { return String(t).indexOf("node:") === 0 ? Number(String(t).slice(5)) : 0 }
    readonly property var nodeTargets: {
        var seen = {}, out = []
        function add(t) { var id = nodeOf(t); if (id && !seen[id]) { seen[id] = true; out.push(id) } }
        rules.forEach(r => add(r.target))
        scenes.forEach(sc => add(sc.target))
        add(Session.settings.finalTarget || "")
        pickedNodes.forEach(id => add("node:" + id))
        return out
    }
    function targetOptions(withBlock) {
        var out = [{ value: "proxy", label: I18n.t("当前节点") }, { value: "direct", label: I18n.t("直连") }]
        if (withBlock) out.push({ value: "block", label: I18n.t("拦截") })
        policies.forEach(p => out.push({ value: "policy:" + p.id, label: I18n.t("分组 ") + p.name }))
        // the nodes that are a target somewhere, then the way to name another one
        nodeTargets.forEach(id => out.push({ value: "node:" + id, label: "→ " + (nodeNames[id] ? Session.bareName(nodeNames[id]) : I18n.t("已删除的节点")) }))
        out.push({ value: "pick-node", label: I18n.t("指定节点…") })
        return out
    }
    // what a target list's choice does: 指定节点… asks which node first
    function chooseTarget(v, apply) {
        if (v !== "pick-node") { apply(v); return }
        nodePicker.apply = apply
        nodePicker.open()
    }
    function sceneOf(id) { return scenes.find(s => s.id === id) || { id: id, enabled: false, target: "proxy" } }
    function saveRules(list) { Session.patch({ rules: list }) }
    function copyRules() { return JSON.parse(JSON.stringify(rules)) }
    function setScene(id, change) {
        var list = JSON.parse(JSON.stringify(scenes)), s = list.find(x => x.id === id)
        if (!s) { s = { id: id, enabled: false, target: id === "cn" || id === "games" ? "direct" : "proxy" }; list.push(s) }
        Object.assign(s, change)
        Session.patch({ scenes: list })
    }
    // what a step shows: its title, a line about it, whether it is on, where it sends
    function describe(r, i) {
        if (r.kind === "ads") return { title: I18n.t("屏蔽广告"), sub: I18n.t("拦截广告和跟踪域名"), on: !!Session.settings.blockAds, target: "block", fixed: true, kind: "ads" }
        if (r.kind === "scene") {
            var id = r.values[0], s = sceneOf(id)
            var sub = ({ cn: I18n.t("国内网站和国内 IP"), ai: "ChatGPT · Claude · Gemini", media: "YouTube · Netflix · Disney+", games: I18n.t("Steam 等国内下载节点") })[id] || ""
            return { title: Labels.scenes[id] || id, sub: sub, on: !!s.enabled, target: id === "cn" ? "direct" : s.target, fixed: id === "cn", kind: "scene", scene: id }
        }
        var count = r.kind === "set" ? (r.items || []).reduce((n, it) => n + it.values.length, 0) : (r.values || []).length
        return { title: Labels.rule({ kind: r.kind, values: r.values, name: r.name, app: r.app, count: count }),
                 sub: r.kind === "set" ? I18n.t("规则集 · ") + count + I18n.t(" 项") : Labels.kind(r.kind) + (count > 2 ? " · " + count + I18n.t(" 项") : ""),
                 on: !r.disabled, target: r.target, fixed: false, kind: "rule" }
    }
    // the dialog adds a rule (index -1) or changes the one at index
    function editRule(index) {
        var r = index >= 0 ? rules[index] : null
        addDialog.index = index
        addKind.value = r ? r.kind : "suffix"
        addValues.text = r ? (r.values || []).join("\n") : ""
        addTarget.value = r ? r.target : "proxy"
        addName.text = r && r.name ? r.name : ""
        addDialog.open()
    }
    // a rule set: several kinds of entries under one name and one target
    readonly property var setKinds: ["suffix", "domain", "keyword", "regex", "cidr", "process", "port", "geosite", "geoip", "url"]
    function editSet(index) {
        var r = index >= 0 ? rules[index] : null
        setDialog.index = index
        setName.text = r && r.name ? r.name : ""
        setTarget.value = r ? r.target : "proxy"
        var texts = {}
        if (r) (r.items || []).forEach(it => texts[it.kind] = (it.values || []).join("\n"))
        setDialog.texts = texts
        setDialog.checks = ({})
        setDialog.shown = setKinds.filter(k => texts[k] !== undefined)
        if (!setDialog.shown.length) setDialog.shown = ["suffix"]
        setDialog.open()
    }
    // What was typed into a value box, as it will be saved: for the two kinds
    // that hold domain names, an address gives its name ("https://a.example/x"
    // → "a.example"). done gets the new text, a line saying what was done and
    // whether some lines could not be used (they are kept, to be corrected).
    function tidy(kind, text, joiner, done) {
        if (AppInfo.mock || (kind !== "suffix" && kind !== "domain") || text.trim() === "") return
        var lines = text.split(/[,\n]/)
        Api.tidyRuleValues(kind, lines).then(function (r) {
            var bad = (r.bad || []).map(n => lines[n - 1].trim()).filter(l => l !== "")
            var out = (r.values || []).concat(bad).join(joiner)
            var note = r.changed > 0 ? I18n.tf("已整理 {0} 条：去掉了 https://、路径、端口和开头的 *.", r.changed) : ""
            if (bad.length) note = I18n.tf("有 {0} 行不是域名：{1}", bad.length, bad.join("、"))
            done(out, note, bad.length > 0)
        }, function () {})
    }

    // ---- 试一试: where a domain name or an address would go
    property var match: null
    property bool probing: false
    function tryRoute(text) {
        if (!text.trim() || probing) return
        if (AppInfo.mock) { match = { source: "scene", scene: "ai", index: 1, target: "proxy", note: "" }; return }
        probing = true
        Api.testRoute(text.trim()).then(function (m) { root.probing = false; root.match = m }, function (e) { root.probing = false; root.match = null; Session.fail(e) })
    }
    // a change to the rules makes the answer stale
    readonly property string rulesKey: JSON.stringify([rules, scenes, Session.settings.routeMode, Session.settings.blockAds, Session.settings.tunExclude, Session.settings.finalTarget])
    onRulesKeyChanged: match = null
    readonly property string verdict: {
        var m = match
        if (!m) return ""
        var mode = Session.settings.routeMode
        var where = m.target === "final" ? targetLabel(mode === "global" ? "proxy" : mode === "direct" ? "direct" : (Session.settings.finalTarget || "proxy")) : targetLabel(m.target)
        switch (m.source) {
        case "excluded": return I18n.tf("在 TUN 排除网段里，不经过分流 → {0}", Session.settings.tunEnabled ? I18n.t("Windows 路由") : I18n.t("直连"))
        case "ads": return I18n.t("命中「屏蔽广告」 → 拦截")
        case "private": return I18n.t("局域网 / 本机地址 → 直连")
        case "rule": return rules[m.index] ? I18n.tf("命中「{0}」 → {1}", describe(rules[m.index], m.index).title, where) : I18n.tf("命中第 {0} 条规则 → {1}", m.index + 1, where)
        case "scene": return I18n.tf("命中常用场景「{0}」 → {1}", Labels.scenes[m.scene] || m.scene, where)
        case "final": return I18n.tf("前面都没有命中，走最后一步「其余流量」 → {0}", where)
        }
        return I18n.tf("没有命中任何规则 → {0}", where)
    }
    // ---- the lists ads are blocked by, and where rule-sets are downloaded from
    property var adSources: [{ id: "", name: "", note: "" }]
    readonly property var mirrors: [
        { value: "local", label: I18n.t("本地内置") },
        { value: "https://testingcf.jsdelivr.net/gh/SagerNet/sing-{kind}@rule-set/{name}.srs", label: "jsDelivr（Cloudflare）" },
        { value: "https://cdn.jsdelivr.net/gh/SagerNet/sing-{kind}@rule-set/{name}.srs", label: "jsDelivr" },
        { value: "https://raw.githubusercontent.com/SagerNet/sing-{kind}/rule-set/{name}.srs", label: "GitHub Raw" }
    ]
    readonly property string resolveMode: { var v = Session.settings.bypassResolve; return v === "direct" || v === "remote" ? v : "smart" }
    readonly property var resolveChoices: [
        { value: "smart", label: I18n.t("智能解析（推荐）"), hint: I18n.t("先问直连 DNS，是国内地址就用它，否则改用远程 DNS") },
        { value: "remote", label: I18n.t("接管 DNS 解析"), hint: I18n.t("经代理用远程 DNS 解析，不会被污染") },
        { value: "direct", label: I18n.t("直连 DNS 解析"), hint: I18n.t("能认出国内 CDN，被封锁的网站可能解析出错") }
    ]
    function when(at) {
        var d = new Date(at * 1000), hm = Qt.formatTime(d, "HH:mm")
        var day = new Date(); day.setHours(0, 0, 0, 0)
        var that = new Date(d); that.setHours(0, 0, 0, 0)
        var diff = Math.round((day.getTime() - that.getTime()) / 86400000)
        if (diff === 0) return I18n.tf("今天 {0}", hm)
        if (diff === 1) return I18n.tf("昨天 {0}", hm)
        return Qt.formatDate(d, "yyyy-MM-dd")
    }
    function resetRules() {
        Session.patch({
            rules: [{ kind: "ads", values: [], target: "" }].concat(["ai", "media", "games", "cn"].map(id => ({ kind: "scene", values: [id], target: "" }))),
            scenes: [{ id: "cn", enabled: true, target: "direct" }, { id: "ai", enabled: false, target: "proxy" }, { id: "media", enabled: false, target: "proxy" }, { id: "games", enabled: false, target: "direct" }]
        })
        Session.notice(I18n.t("已恢复默认分流规则"), "success")
    }
    // an address sent here from a connection: asked at once
    function takeTry() { if (!Session.tryHost) return; tryField.text = Session.tryHost; Session.tryHost = ""; tryRoute(tryField.text) }
    Timer { interval: 500; running: true; onTriggered: root.takeTry() }
    Connections { target: Session; function onTryHostChanged() { root.takeTry() } }
    function probe(what) {
        if (what === "path") {
            Session.patch({ routeMode: "rule", blockAds: true, routeHideOff: false, tunExclude: "100.64.0.0/10", rules: [{ kind: "ads", values: [], target: "" }, { kind: "scene", values: ["ai"], target: "" }, { kind: "scene", values: ["media"], target: "" }, { kind: "suffix", values: ["example.com"], target: "direct", name: "公司" }, { kind: "scene", values: ["cn"], target: "" }],
                            scenes: [{ id: "cn", enabled: true, target: "direct" }, { id: "ai", enabled: true, target: "proxy", only: ["claude"] }, { id: "media", enabled: false, target: "proxy" }] })
            tryField.text = "claude.ai"; tryRoute(tryField.text)
        }
        else if (what === "only") onlyDialog.ask("ai", "AI 服务")
        else if (what === "picknode") { probe("path"); nodePicker.open() }
        else if (what === "setcheck") { editSet(-1); setName.text = "流媒体"; setDialog.texts = { url: "https://example.com/rules/media.srs\nhttps://example.com/rules/extra.yaml" }; setDialog.shown = ["url"]; Qt.callLater(function () { setDialog.checkAll(["https://example.com/rules/media.srs", "https://example.com/rules/extra.yaml"]) }) }
        else if (what === "proc") procPicker.ask(["steam.exe"])
        else if (what === "try") { tryField.text = "chat.openai.com"; tryRoute(tryField.text) }
        else if (what === "reset") ask.ask(I18n.t("恢复默认分流规则"), I18n.t("会删除你添加的所有规则，常用场景和步骤顺序恢复成刚安装时的样子（只开启「绕过中国大陆」）。路由模式、屏蔽广告开关和分组代理不受影响。"), I18n.t("恢复默认"), root.resetRules)
    }
    // ---- the path as 2.7 shows it: numbered steps, the fixed first one, steps that are off hidden on request
    readonly property bool hideOff: !!Session.settings.routeHideOff
    readonly property int offCount: rules.filter((r, i) => !describe(r, i).on).length
    readonly property var excludedRanges: String(Session.settings.tunExclude || "").split("\n").map(l => l.split("#")[0].trim()).filter(l => l)
    // the number a step shows: the fixed first step is 1, hidden steps are not counted
    function stepNo(index) {
        var n = 2
        for (var i = 0; i < index; i++) if (!hideOff || describe(rules[i], i).on) n++
        return n
    }
    readonly property int stepCount: 2 + rules.filter((r, i) => !hideOff || describe(r, i).on).length
    // where the tried address was caught: "excluded", "private", "final", or the index of the step
    function hitAt(index, d) {
        var m = match
        if (!m) return false
        if (m.source === "scene") return d.kind === "scene" && d.scene === m.scene
        return (m.source === "rule" || m.source === "ads") && m.index === index
    }
    // the services a scene can be narrowed to (AI 服务: only Claude)
    readonly property var sceneServices: ({ ai: ["chatgpt", "claude", "gemini", "perplexity", "copilot", "grok", "poe"], media: ["youtube", "netflix", "disney", "spotify", "hbo", "primevideo", "tiktok"] })
    function targetLabel(t) {
        var o = targetOptions(true).find(x => x.value === t)
        return o ? o.label : t
    }

    NextboxCard {
        title: I18n.t("路由模式")
        width: parent.width; height: implicitHeight
        NextboxSettingRow {
            label: I18n.t("模式"); last: true
            hint: root.modeNow === "rule" ? I18n.t("按下面的路径逐步匹配") : root.modeNow === "global" ? I18n.t("除局域网和广告拦截外，全部流量经当前节点；规则与场景暂不生效") : I18n.t("不经过代理；规则与场景暂不生效")
            NextboxSegmented {
                width: 260
                value: root.modeNow
                options: [{ value: "global", label: I18n.t("全局代理") }, { value: "rule", label: I18n.t("规则分流") }, { value: "direct", label: I18n.t("全部直连") }]
                onChosen: v => root.chooseMode(v)
            }
        }
    }

    // above the path: the step a test hits lights up right below it
    NextboxCard {
        title: I18n.t("试一试")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow {
                label: I18n.t("这个地址会走哪里"); hint: I18n.t("输入网址或 IP，例如 www.youtube.com；按现在的规则逐步匹配，不发出任何请求")
                last: true
                NextboxTextField { id: tryField; width: 240; mono: true; placeholder: "www.youtube.com"; onCommitted: t => root.tryRoute(t) }
                NextboxButton { kind: "primary"; text: root.probing ? I18n.t("测试中…") : I18n.t("测试"); enabled: !root.probing && tryField.text.trim() !== ""; onClicked: root.tryRoute(tryField.text) }
            }
            // (the answer opens under the field; while it closes it keeps what it said)
            NextboxReveal {
            id: answer
            property string kept: ""
            readonly property string now: root.verdict
            onNowChanged: if (now !== "") kept = now
            Component.onCompleted: kept = now
            shown: root.verdict !== ""
            width: parent.width
            Rectangle {
                width: parent.width; height: said.height + 20
                radius: Theme.radiusSm; color: Theme.accentSoft
                Column {
                    id: said
                    x: 14; y: 10; width: parent.width - 28; spacing: 4
                    NextboxText { width: parent.width; wrapMode: Text.Wrap; text: answer.kept; color: Theme.accent; font.weight: Theme.semiBold }
                    NextboxText { visible: !!root.match && !!root.match.resolved; width: parent.width; wrapMode: Text.Wrap; color: Theme.text2; font.pixelSize: Theme.fsFaint; text: root.match && root.match.resolved ? I18n.tf("按 IP 判断的步骤用直连 DNS 解析出的 {0}", root.match.resolved) : "" }
                    NextboxText { visible: !!root.match && !!root.match.note; width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; color: Theme.text2; font.pixelSize: Theme.fsFaint; text: root.match ? root.match.note || "" : "" }
                }
            }
            }
        }
    }
    // The path applies in rule mode only, and is only shown then (in the other
    // two modes nothing on it has any effect): it opens and closes with the mode.
    NextboxReveal {
        id: pathHolder
        shown: root.modeNow === "rule"
        grow: Motion.morph
        width: parent.width
        contentHeight: pathCard.implicitHeight
        NextboxCard {
            id: pathCard
            title: I18n.t("路由路径")
            width: parent.width; height: implicitHeight
            actions: [
                NextboxText { anchors.verticalCenter: parent.verticalCenter; text: I18n.tf("共 {0} 步", root.stepCount); color: Theme.text3; font.pixelSize: Theme.fsSmall },
                NextboxButton {
                    visible: root.offCount > 0
                    small: true; kind: "ghost"; icon: root.hideOff ? "eye" : "eye-off"
                    text: root.hideOff ? I18n.tf("已隐藏 {0} 个", root.offCount) : I18n.t("隐藏未开启的步骤")
                    onClicked: Session.patch({ routeHideOff: !root.hideOff })
                },
                NextboxButton { small: true; icon: "layers"; text: I18n.t("新建规则集"); onClicked: root.editSet(-1) },
                NextboxButton { kind: "primary"; small: true; icon: "plus"; text: I18n.t("添加规则"); onClicked: root.editRule(-1) }
            ]

            Column {
                id: path
                width: parent.width

                component Node: Item {
                    // the line of the path with a dot on it, at the left of every step
                    property color dot: Theme.accent
                    property bool first: false
                    property bool lastOne: false
                    property string no            // the step's number, in place of the dot
                    property bool hit: false      // the tried address was caught here
                    width: 28; height: parent.height
                    Rectangle { x: 13; y: first ? parent.height / 2 : 0; width: 2; height: lastOne ? parent.height / 2 : parent.height - y; color: Theme.line }
                    Rectangle { visible: parent.no === ""; x: 8; anchors.verticalCenter: parent.verticalCenter; width: 12; height: 12; radius: 6; color: Theme.card; border.width: 3; border.color: parent.dot }
                    Rectangle {
                        visible: parent.no !== ""
                        x: 4; anchors.verticalCenter: parent.verticalCenter
                        width: 20; height: 20; radius: 10
                        color: parent.hit ? parent.dot : Theme.card
                        border.width: 2
                        border.color: parent.dot
                        Behavior on color { ColorAnimation { duration: Motion.base } }
                        NextboxText { anchors.centerIn: parent; text: parent.parent.no; color: parent.parent.hit ? Theme.white : Theme.text2; font.pixelSize: 10; font.weight: Font.Bold }
                    }
                }

                Item {
                    width: parent.width; height: 38
                    Node { first: true; dot: Theme.text3 }
                    NextboxText { x: 36; anchors.verticalCenter: parent.verticalCenter; text: I18n.t("流量进入"); font.weight: Font.Bold }
                    NextboxText { x: 100; anchors.verticalCenter: parent.verticalCenter; text: I18n.t("自上而下匹配，命中第一步后不再往下。按住左边的把手拖动可以调整顺序"); color: Theme.text3; font.pixelSize: Theme.fsSmall }
                }

                // ---- what never reaches the rules: the ranges kept out of the TUN
                Item {
                    visible: root.excludedRanges.length > 0
                    width: parent.width; height: visible ? 54 : 0
                    Node { dot: Theme.text3 }
                    Rectangle {
                        x: 34; y: 4; width: parent.width - 34; height: 46
                        radius: Theme.radiusSm + 2
                        color: Theme.fill
                        border.width: 1; border.color: root.match && root.match.source === "excluded" ? Theme.accent : Theme.stroke
                        NextboxIcon { id: exIcon; x: 12; anchors.verticalCenter: parent.verticalCenter; name: "tun"; size: 15; color: Theme.text2 }
                        Column {
                            anchors { left: exIcon.right; leftMargin: 10; right: exTo.left; rightMargin: 10; verticalCenter: parent.verticalCenter }
                            spacing: 1
                            NextboxText { text: I18n.t("TUN 排除网段"); font.weight: Theme.semiBold }
                            NextboxText { width: parent.width; text: root.excludedRanges.slice(0, 3).join("  ") + (root.excludedRanges.length > 3 ? I18n.tf(" 等 {0} 个", root.excludedRanges.length) : ""); color: Theme.text3; font.family: Theme.mono; font.pixelSize: Theme.fsFaint }
                        }
                        NextboxText { id: exTo; anchors { right: parent.right; rightMargin: 14; verticalCenter: parent.verticalCenter } text: Session.settings.tunEnabled ? I18n.t("Windows 路由") : I18n.t("直连"); color: Theme.text2; font.pixelSize: Theme.fsSmall; font.weight: Font.Bold }
                    }
                }
                // ---- step 1, fixed: the local network and this computer
                Item {
                    width: parent.width; height: 54
                    Node { dot: Theme.good; no: "1"; hit: !!root.match && root.match.source === "private" }
                    Rectangle {
                        x: 34; y: 4; width: parent.width - 34; height: 46
                        radius: Theme.radiusSm + 2
                        color: Theme.fill
                        border.width: 1; border.color: root.match && root.match.source === "private" ? Theme.accent : Theme.stroke
                        NextboxIcon { id: lanLock; x: 12; anchors.verticalCenter: parent.verticalCenter; name: "lock"; size: 13; color: Theme.text3; Accessible.name: I18n.t("固定在第一步") }
                        Column {
                            anchors { left: lanLock.right; leftMargin: 10; verticalCenter: parent.verticalCenter }
                            spacing: 1
                            NextboxText { text: I18n.t("局域网和本机地址"); font.weight: Theme.semiBold }
                            NextboxText { text: I18n.t("192.168.x.x、10.x.x.x、127.0.0.1 等"); color: Theme.text3; font.pixelSize: Theme.fsFaint }
                        }
                        NextboxText { anchors { right: parent.right; rightMargin: 14; verticalCenter: parent.verticalCenter } text: I18n.t("直连"); color: Theme.good; font.pixelSize: Theme.fsSmall; font.weight: Font.Bold }
                    }
                }

                Repeater {
                    id: steps
                    model: root.rules
                    Item {
                        id: step
                        required property var modelData
                        required property int index
                        readonly property var d: root.describe(modelData, index)
                        readonly property bool hit: root.hitAt(index, d)
                        readonly property bool shownStep: d.on || !root.hideOff
                        // which of the scene's services it covers, when it can be narrowed
                        readonly property var choice: d.kind === "scene" && root.sceneServices[d.scene] ? (root.sceneOf(d.scene).only || []) : null
                        width: path.width
                        // (隐藏未开启的步骤: the steps close and open, the path does not jump)
                        property real room: shownStep ? 1 : 0
                        Behavior on room { enabled: root.dragFrom < 0; NumberAnimation { duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeDecel } }
                        visible: room > 0
                        height: 54 * room
                        opacity: room
                        clip: room > 0 && room < 1
                        // dragged: with the pointer, over the others. The others step aside as it
                        // passes: those between its old place and the new one move by one step.
                        readonly property bool dragged: root.dragFrom === index
                        readonly property real aside: dragged || root.dragFrom < 0 || !root.dragMoves ? 0
                            : (root.dragFrom < index && index < root.dragTo) ? -root.stepHeight
                            : (root.dragTo <= index && index < root.dragFrom) ? root.stepHeight : 0
                        property real asideNow: aside
                        Behavior on asideNow { enabled: root.dragFrom >= 0; NumberAnimation { duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut } }
                        z: dragged ? 10 : 0
                        readonly property real moved: step.dragged ? root.dragDy : step.asideNow
                        transform: Translate { y: step.moved }
                        // The line of the path and the numbered dot stay where they are: only
                        // the card of a step is picked up, or steps aside. (Moving with the
                        // step, the line had a gap where the step was taken from.)
                        Node { transform: Translate { y: -step.moved } no: String(root.stepNo(step.index)); hit: step.hit; dot: !step.d.on ? Theme.text3 : step.d.target === "direct" ? Theme.good : step.d.target === "block" ? Theme.bad : Theme.accent }
                        HoverHandler { id: hover }
                        Rectangle {
                            x: 34; y: 4; width: parent.width - 34; height: 46
                            radius: Theme.radiusSm + 2
                            color: hover.hovered || root.dragFrom === step.index ? Theme.fillHover : Theme.fill
                            Behavior on color { ColorAnimation { duration: Motion.fast } }
                            border.width: 1; border.color: step.hit || root.dragFrom === step.index ? Theme.accent : Theme.stroke
                            Behavior on border.color { ColorAnimation { duration: Motion.fast } }
                            // the step a test hits: a layer that fades in (see NextboxTint)
                            NextboxTint { anchors.margins: 1; radius: parent.radius - 1; color: Theme.accentSoft; shown: step.hit; duration: Motion.base }
                            opacity: root.dragFrom === step.index ? 1 : step.d.on ? 1 : 0.6
                            scale: root.dragFrom === step.index ? 1.01 : 1
                            Behavior on scale { NumberAnimation { duration: Motion.fast } }
                            // the grip: the step is dragged by it to another place
                            Item {
                                id: grip
                                x: 2; width: 24; height: parent.height
                                visible: root.rules.length > 1
                                Accessible.name: I18n.t("拖动调整顺序")
                                NextboxIcon { anchors.centerIn: parent; name: "grip"; size: 16; stroke: 2.4; color: gripHover.hovered || root.dragFrom === step.index ? Theme.accent : Theme.text3 }
                                HoverHandler { id: gripHover; cursorShape: Qt.SizeVerCursor }
                                DragHandler {
                                    target: null
                                    xAxis.enabled: false
                                    dragThreshold: 3
                                    onActiveChanged: { if (active) { settle.stop(); root.dragFrom = step.index; root.dragTo = step.index } else root.dropStep() }
                                    onCentroidChanged: if (active && !settle.running) {
                                        // within the list: not above the first step that can move, not below the last
                                        var dy = centroid.scenePosition.y - centroid.scenePressPosition.y
                                        var first = steps.itemAt(0), last = steps.itemAt(root.rules.length - 1)
                                        if (first && last) dy = Math.max(first.y - step.y - 6, Math.min(last.y - step.y + 6, dy))
                                        root.dragDy = dy
                                        root.dragOver(step.y + dy + step.height / 2)
                                    }
                                }
                            }
                            Column {
                                x: grip.visible ? 30 : 12; anchors.verticalCenter: parent.verticalCenter
                                width: parent.width - x - controls.width - 16
                                spacing: 1
                                NextboxText { width: parent.width; text: step.d.title; font.weight: Theme.semiBold }
                                NextboxText { width: parent.width; text: step.d.sub; color: Theme.text3; font.pixelSize: Theme.fsFaint }
                            }
                            Row {
                                id: controls
                                anchors { right: parent.right; rightMargin: 10; verticalCenter: parent.verticalCenter }
                                spacing: 6
                                // 全部服务, or the ones this scene is narrowed to
                                NextboxButton {
                                    visible: step.choice !== null && step.d.on
                                    small: true; iconAfter: "down"
                                    text: !step.choice || step.choice.length === 0 ? I18n.t("全部服务") : step.choice.length === 1 ? (Data.services[step.choice[0]] || step.choice[0]) : I18n.tf("{0} 个服务", step.choice.length)
                                    Accessible.description: I18n.t("只让选中的服务走这个场景")
                                    onClicked: onlyDialog.ask(step.d.scene, step.d.title)
                                }
                                // 屏蔽广告: which list it blocks by (the same choice as 规则数据 → 广告规则来源)
                                NextboxSelect {
                                    visible: step.d.kind === "ads" && step.d.on
                                    small: true; width: 132
                                    anchors.verticalCenter: parent.verticalCenter
                                    Accessible.name: I18n.t("广告规则来源")
                                    value: Session.settings.adBlockSource || ""
                                    options: root.adSources.map(s => ({ value: s.id, label: s.id ? s.name : I18n.t("内置规则") }))
                                    onChosen: v => Session.patch({ adBlockSource: v })
                                }
                                NextboxButton {
                                    opacity: hover.hovered && step.d.kind === "rule" ? 1 : 0
                                    visible: opacity > 0
                                    kind: "ghost"; small: true; icon: "edit"; Accessible.name: I18n.t("编辑")
                                    onClicked: step.modelData.kind === "set" ? root.editSet(step.index) : root.editRule(step.index)
                                }
                                NextboxButton {
                                    opacity: hover.hovered && step.d.kind === "rule" ? 1 : 0
                                    visible: opacity > 0
                                    kind: "ghost"; small: true; icon: "trash"; Accessible.name: I18n.t("删除")
                                    onClicked: { var l = root.copyRules(); l.splice(step.index, 1); root.saveRules(l) }
                                }
                                NextboxText { visible: step.d.fixed; anchors.verticalCenter: parent.verticalCenter; text: root.targetLabel(step.d.target); color: step.d.target === "block" ? Theme.bad : Theme.good; font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold; rightPadding: 4 }
                                NextboxSelect {
                                    visible: !step.d.fixed
                                    small: true; width: 116
                                    anchors.verticalCenter: parent.verticalCenter
                                    value: step.d.target
                                    options: root.targetOptions(step.d.kind === "rule")
                                    onChosen: picked => root.chooseTarget(picked, v => {
                                        if (step.d.kind === "scene") root.setScene(step.d.scene, { target: v })
                                        else { var l = root.copyRules(); l[step.index].target = v; root.saveRules(l) }
                                    })
                                }
                                NextboxSwitch {
                                    anchors.verticalCenter: parent.verticalCenter
                                    checked: step.d.on
                                    Accessible.name: step.d.title
                                    onToggled: on => {
                                        if (step.d.kind === "ads") Session.patch({ blockAds: on })
                                        else if (step.d.kind === "scene") root.setScene(step.d.scene, { enabled: on })
                                        else { var l = root.copyRules(); l[step.index].disabled = !on; root.saveRules(l) }
                                    }
                                }
                            }
                        }
                    }
                }

                Item {
                    width: parent.width; height: 54
                    // a step dragged below all the others lands above this one
                    Node { lastOne: true; no: String(root.stepCount); hit: !!root.match && root.match.source === "final"; dot: (Session.settings.finalTarget || "proxy") === "direct" ? Theme.good : Theme.accent }
                    Rectangle {
                        x: 34; y: 4; width: parent.width - 34; height: 46
                        radius: Theme.radiusSm + 2
                        color: Theme.accentSoft
                        border.width: 1; border.color: Theme.accentLine
                        Column {
                            x: 12; anchors.verticalCenter: parent.verticalCenter; spacing: 1
                            NextboxText { text: I18n.t("其余流量"); font.weight: Theme.semiBold }
                            NextboxText { text: I18n.t("以上各步都没有命中"); color: Theme.text3; font.pixelSize: Theme.fsFaint }
                        }
                        NextboxSelect {
                            anchors { right: parent.right; rightMargin: 10; verticalCenter: parent.verticalCenter }
                            small: true; width: 116
                            value: Session.settings.finalTarget || "proxy"
                            options: root.targetOptions(false)
                            onChosen: picked => root.chooseTarget(picked, v => Session.patch({ finalTarget: v === "proxy" ? "" : v }))
                        }
                    }
                }
            }
        }
    }

    NextboxCard {
        title: I18n.t("规则数据")
        width: parent.width; height: implicitHeight
        actions: NextboxButton { kind: "ghost"; small: true; icon: "refresh"; text: I18n.t("恢复默认分流规则"); onClicked: root.probe("reset") }
        Column {
            width: parent.width
            NextboxSettingRow {
                shown: !!Session.settings.blockAds
                label: I18n.t("广告规则来源")
                hint: { var s = root.adSources.find(x => x.id === (Session.settings.adBlockSource || "")); return s && s.id && s.note ? I18n.t(s.note) : I18n.t("「屏蔽广告」这一步用哪份列表") }
                NextboxSelect { width: Theme.controlWidth; value: Session.settings.adBlockSource || ""; options: root.adSources.map(s => ({ value: s.id, label: s.id ? s.name : I18n.t("内置规则") })); onChosen: v => Session.patch({ adBlockSource: v }) }
            }
            NextboxSettingRow {
                label: I18n.t("绕过中国大陆的解析方式")
                hint: { var c = root.resolveChoices.find(x => x.value === root.resolveMode); return c ? c.hint : "" }
                NextboxSelect {
                    width: Theme.controlWidth
                    value: root.resolveMode
                    options: root.resolveChoices.map(c => ({ value: c.value, label: c.label }))
                    onChosen: v => {
                        if (v === root.resolveMode) return
                        if (v === "direct") ask.ask(I18n.t("改用直连 DNS 解析？"), I18n.t("直连 DNS 会把一些被封锁的网站解析成错误的地址，代理随后连到这些地址，表现为已连接却打不开网页。已知的境外网站不受影响，冷门网站可能受影响。只有在国内网站被误判走代理、又确实需要直连时再用。"), I18n.t("仍然使用"), () => Session.patch({ bypassResolve: "direct" }))
                        else Session.patch({ bypassResolve: v })
                    }
                }
            }
            NextboxSettingRow {
                label: I18n.t("规则集下载源"); hint: I18n.t("网站分类与 IP 归属地规则集从哪里下载")
                NextboxSelect {
                    width: Theme.controlWidth
                    value: Session.settings.ruleSetMirror || "local"
                    options: root.mirrors.concat(root.mirrors.some(m => m.value === (Session.settings.ruleSetMirror || "local")) ? [] : [{ value: Session.settings.ruleSetMirror, label: I18n.t("自定义") }])
                    onChosen: v => Session.patch({ ruleSetMirror: v })
                }
            }
            NextboxSettingRow {
                id: setRow
                property bool updating: false
                label: I18n.t("规则集"); last: true
                hint: {
                    var st = root.setStatus
                    if (!st) return I18n.t("场景和网站分类使用的域名与 IP 列表")
                    if (st.needed === 0) return I18n.t("当前设置不需要规则集")
                    var head = st.present >= st.needed ? I18n.tf("{0} 个规则集都已就绪", st.needed) : I18n.tf("需要 {0} 个规则集，还缺 {1} 个", st.needed, st.needed - st.present)
                    return st.updatedAt > 0 ? head + " · " + I18n.tf("上次更新 {0}", root.when(st.updatedAt)) : head
                }
                Item {
                    width: Theme.controlWidth; height: updateButton.height
                    NextboxButton {
                        id: updateButton
                        anchors.right: parent.right
                        icon: "refresh"; enabled: !setRow.updating
                        text: setRow.updating ? I18n.t("正在更新…") : I18n.t("立即更新")
                        onClicked: {
                            setRow.updating = true
                            Api.updateRuleSets().then(function (m) { setRow.updating = false; root.loadSetStatus(); Session.notice(m, "success") }, function (e) { setRow.updating = false; root.loadSetStatus(); Session.fail(e) })
                        }
                    }
                }
            }
        }
    }
    ProcessPicker {
        id: procPicker
        onChosen: names => { var t = addValues.text.replace(/[\s,]+$/, ""); addValues.text = (t ? t + "\n" : "") + names.join("\n") }
    }
    // 只让选中的服务走这个场景: all of them ticked means the whole category
    NextboxDialog {
        id: onlyDialog
        property string scene
        property var picked: []
        readonly property var all: root.sceneServices[scene] || []
        function ask(id, name) {
            scene = id
            title = name
            var only = root.sceneOf(id).only || []
            picked = only.length ? only.slice() : (root.sceneServices[id] || []).slice()
            open()
        }
        function flip(id) { var l = picked.slice(), i = l.indexOf(id); if (i >= 0) l.splice(i, 1); else l.push(id); picked = l }
        width: 380
        confirmText: I18n.t("保存")
        confirmEnabled: picked.length > 0
        onConfirmed: { var p = picked.length === all.length ? [] : all.filter(s => picked.indexOf(s) >= 0); close(); root.setScene(scene, { only: p }) }
        NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsSmall; text: I18n.t("只让选中的服务走这个场景") + I18n.t("；全部勾选即整个分类。") }
        Grid {
            width: parent.width
            columns: 2
            columnSpacing: 8
            rowSpacing: 4
            Repeater {
                model: onlyDialog.all
                Item {
                    id: svc
                    required property string modelData
                    readonly property bool on: onlyDialog.picked.indexOf(modelData) >= 0
                    width: (parent.width - 8) / 2; height: 32
                    Accessible.role: Accessible.CheckBox
                    Accessible.name: Data.services[modelData] || modelData
                    Accessible.checked: on
                    HoverHandler { id: svcHover; cursorShape: Qt.PointingHandCursor }
                    TapHandler { onTapped: onlyDialog.flip(svc.modelData) }
                    Rectangle { anchors.fill: parent; radius: Theme.radiusSm; color: Theme.fill }
                    NextboxTint { radius: Theme.radiusSm; color: Theme.hover; shown: svcHover.hovered && !svc.on }
                    NextboxTint { radius: Theme.radiusSm; color: Theme.accentSoft; shown: svc.on }
                    NextboxTick { id: svcBox; x: 8; anchors.verticalCenter: parent.verticalCenter; checked: svc.on }
                    NextboxText { anchors { left: svcBox.right; leftMargin: 8; verticalCenter: parent.verticalCenter } text: Data.services[svc.modelData] || svc.modelData }
                }
            }
        }
    }
    NextboxDialog {
        id: ask
        property var action: null
        property string detail
        function ask(question, more, button, run) { title = question; detail = more; confirmText = button; action = run; open() }
        width: 460
        danger: true
        onConfirmed: { var run = action; close(); run() }
        NextboxText { width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.3; color: Theme.text2; text: ask.detail }
    }

    NextboxDialog {
        id: addDialog
        property int index: -1
        title: index >= 0 ? I18n.t("编辑规则") : I18n.t("添加规则")
        confirmText: index >= 0 ? I18n.t("保存") : I18n.t("添加")
        confirmEnabled: addValues.text.trim() !== ""
        NextboxText { text: I18n.t("匹配方式"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxSelect {
            id: addKind
            width: parent.width
            value: "suffix"
            options: ["suffix", "domain", "keyword", "regex", "cidr", "process", "port", "network", "geosite", "geoip"].map(k => ({ value: k, label: Data.ruleKinds[k] || k }))
            onChosen: v => value = v
        }
        NextboxText { text: I18n.t("内容（多个用逗号或换行分隔）"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxTextArea {
            id: addValues
            width: parent.width; height: 90
            placeholder: ({ suffix: "google.com, youtube.com", domain: "www.google.com", keyword: "google, youtube", regex: "^ads?\\.", cidr: "8.8.8.8, 1.2.3.0/24", process: "chrome.exe, Telegram.exe", port: "443, 8000-9000", network: "tcp, udp", geosite: "netflix, openai", geoip: "cn, us" })[addKind.value] || ""
        }
        NextboxText { id: addTidied; property bool bad: false; visible: text !== ""; width: parent.width; wrapMode: Text.Wrap; color: bad ? Theme.bad : Theme.good; font.pixelSize: Theme.fsFaint }
        Connections {
            target: addValues.input
            function onActiveFocusChanged() {
                if (addValues.input.activeFocus) { addTidied.text = ""; return }
                root.tidy(addKind.value, addValues.text, ", ", function (text, note, bad) { addValues.text = text; addTidied.text = note; addTidied.bad = bad })
            }
        }
        // a rule by program: pick from what is running instead of typing file names
        NextboxButton {
            visible: addKind.value === "process"
            small: true; icon: "list"; text: I18n.t("选择程序")
            onClicked: procPicker.ask(addValues.text.split(/[,\n]/).map(s => s.trim()).filter(s => s))
        }
        NextboxText { text: I18n.t("名称（可不填）"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxTextField { id: addName; width: parent.width }
        NextboxText { text: I18n.t("去向"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxSelect { id: addTarget; width: parent.width; value: "proxy"; options: root.targetOptions(true); onChosen: picked => root.chooseTarget(picked, v => addTarget.value = v) }
        onConfirmed: {
            var values = addValues.text.split(/[,\n]/).map(s => s.trim()).filter(s => s)
            var list = root.copyRules()
            // new rules go before the mainland China bypass, as they would be shadowed after it
            var cn = list.findIndex(r => r.kind === "scene" && r.values[0] === "cn")
            var rule = { kind: addKind.value, values: values, target: addTarget.value }
            if (addName.text.trim()) rule.name = addName.text.trim()
            if (index >= 0) list[index] = Object.assign({}, list[index], rule, addName.text.trim() ? {} : { name: undefined })
            else list.splice(cn < 0 ? list.length : cn, 0, rule)
            root.saveRules(list)
            close()
        }
    }

    NextboxDialog {
        id: setDialog
        property int index: -1
        property var texts: ({})
        property var shown: []
        // each address checked: "checking", "ok" or what went wrong
        property var checks: ({})
        property bool checking: false
        function mark(u, state) { var c = Object.assign({}, checks); c[u] = state; checks = c }
        function checkAll(urls) {
            checks = ({})
            var i = 0
            var next = function () {
                if (i >= urls.length) { setDialog.checking = false; return }
                var u = urls[i++]
                setDialog.mark(u, "checking")
                if (AppInfo.mock) { setDialog.mark(u, i % 2 ? "ok" : "404 Not Found"); next(); return }
                Api.checkRuleSetURL(u).then(function () { setDialog.mark(u, "ok"); next() }, function (e) { setDialog.mark(u, String(e && e.message ? e.message : e).split("\n")[0]); next() })
            }
            checking = urls.length > 0
            next()
        }
        title: index >= 0 ? I18n.t("编辑规则集") : I18n.t("新建规则集")
        confirmText: I18n.t("保存")
        width: 560
        confirmEnabled: setName.text.trim() !== ""
        NextboxText { text: I18n.t("名称"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxTextField { id: setName; width: parent.width; placeholder: I18n.t("例如 公司内网、流媒体") }
        NextboxText { text: I18n.t("去向"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxSelect { id: setTarget; width: parent.width; value: "proxy"; options: root.targetOptions(true); onChosen: picked => root.chooseTarget(picked, v => setTarget.value = v) }
        Flickable {
            acceptedButtons: Qt.NoButton     // the wheel, the touchpad and the bar scroll; a press and drag with the mouse does not
            ScrollBar.vertical: NextboxScrollBar {}
            width: parent.width
            height: Math.min(260, kinds.height)
            contentHeight: kinds.height
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            Column {
                id: kinds
                width: parent.width
                spacing: 8
                Repeater {
                    model: setDialog.shown
                    Column {
                        id: kindBox
                        required property string modelData
                        width: kinds.width
                        spacing: 4
                        Item {
                            width: parent.width; height: 22
                            NextboxText { anchors.verticalCenter: parent.verticalCenter; text: (Data.ruleKinds[kindBox.modelData] || kindBox.modelData) + I18n.t("（每行一条）"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
                            NextboxButton {
                                anchors.right: parent.right; small: true; kind: "ghost"; text: I18n.t("移除这一类")
                                onClicked: { var t = Object.assign({}, setDialog.texts); delete t[kindBox.modelData]; setDialog.texts = t; setDialog.shown = setDialog.shown.filter(k => k !== kindBox.modelData) }
                            }
                        }
                        NextboxTextArea {
                            id: kindText
                            width: parent.width; height: 70
                            Component.onCompleted: text = setDialog.texts[kindBox.modelData] || ""
                            onTextChanged: { setDialog.texts[kindBox.modelData] = text; if (kindBox.modelData === "url") setDialog.checks = ({}) }
                            // a pasted address becomes its domain name (store.NormalizeValue)
                            property string tidied: ""
                            property bool tidyBad: false
                            Connections {
                                target: kindText.input
                                function onActiveFocusChanged() {
                                    if (kindText.input.activeFocus) { kindText.tidied = ""; return }
                                    root.tidy(kindBox.modelData, kindText.text, "\n", function (text, note, bad) { kindText.text = text; kindText.tidied = note; kindText.tidyBad = bad })
                                }
                            }
                        }
                        NextboxText { visible: kindText.tidied !== ""; width: parent.width; wrapMode: Text.Wrap; text: kindText.tidied; color: kindText.tidyBad ? Theme.bad : Theme.good; font.pixelSize: Theme.fsFaint }
                        // rule-sets at an address are downloaded once, to see that they work
                        Column {
                            visible: kindBox.modelData === "url"
                            width: parent.width
                            spacing: 4
                            Row {
                                spacing: 10
                                NextboxButton {
                                    small: true; icon: "refresh"
                                    text: setDialog.checking ? I18n.t("检查中…") : I18n.t("检查")
                                    enabled: !setDialog.checking && kindText.text.trim() !== ""
                                    Accessible.description: I18n.t("现在下载一次，确认能用")
                                    onClicked: setDialog.checkAll(kindText.text.split("\n").map(s => s.trim()).filter(s => s))
                                }
                                NextboxText { anchors.verticalCenter: parent.verticalCenter; text: I18n.t("现在下载一次，确认能用"); color: Theme.text3; font.pixelSize: Theme.fsFaint }
                            }
                            Repeater {
                                model: Object.keys(setDialog.checks)
                                NextboxText {
                                    required property string modelData
                                    readonly property string state: setDialog.checks[modelData]
                                    width: parent.width; wrapMode: Text.WrapAnywhere; font.pixelSize: Theme.fsFaint
                                    color: state === "ok" ? Theme.good : state === "checking" ? Theme.text3 : Theme.bad
                                    text: (state === "ok" ? "✓ " : state === "checking" ? "… " : "✕ ") + modelData + (state !== "ok" && state !== "checking" ? "\n" + state : "")
                                }
                            }
                            NextboxText { width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; color: Theme.text3; font.pixelSize: Theme.fsFaint; text: I18n.t("规则集网址支持 sing-box 的 .srs、.json 规则集，以及 Clash 规则源（YAML 或文本，不支持 mrs）。连接时下载，「更新规则集」时重新下载。") }
                        }
                    }
                }
            }
        }
        NextboxSelect {
            width: 220
            value: ""
            options: [{ value: "", label: I18n.t("添加一类内容…") }].concat(root.setKinds.filter(k => setDialog.shown.indexOf(k) < 0).map(k => ({ value: k, label: Data.ruleKinds[k] || k })))
            onChosen: v => { if (v) setDialog.shown = setDialog.shown.concat([v]) }
        }
        onConfirmed: {
            var items = shown.map(k => ({ kind: k, values: String(texts[k] || "").split(/[,\n]/).map(s => s.trim()).filter(s => s) })).filter(it => it.values.length)
            var list = root.copyRules()
            var rule = { kind: "set", name: setName.text.trim(), values: [], items: items, target: setTarget.value }
            if (index >= 0) list[index] = Object.assign({}, list[index], rule)
            else { var cn = list.findIndex(r => r.kind === "scene" && r.values[0] === "cn"); list.splice(cn < 0 ? list.length : cn, 0, rule) }
            root.saveRules(list)
            close()
        }
    }
    // 指定节点…: the node a rule sends its traffic to, whichever node is selected
    NextboxDialog {
        id: nodePicker
        property var apply: null
        property string search: ""
        property double chosen: 0
        // words separated by spaces must all be there, as in the node search
        readonly property var found: {
            var words = search.trim().toLowerCase().split(/\s+/).filter(w => w !== "")
            return root.allNodes.filter(function (n) {
                if (n.info) return false
                var h = (n.name + " " + n.type + " " + (Places.guess(n.name) || n.country || "")).toLowerCase()
                return words.every(w => h.indexOf(w) >= 0)
            })
        }
        title: I18n.t("指定节点")
        width: 480
        confirmEnabled: chosen !== 0
        onOpened: { chosen = 0; search = ""; pickSearch.text = ""; root.loadNodes(); pickSearch.input.forceActiveFocus() }
        onConfirmed: {
            root.pickedNodes = root.pickedNodes.concat([chosen])
            if (apply) apply("node:" + chosen)
            close()
        }
        NextboxText { width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; text: I18n.t("这条规则的流量固定走选中的节点，不跟着首页选中的节点变。"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxTextField { id: pickSearch; width: parent.width; placeholder: I18n.t("搜索节点"); onEdited: t => nodePicker.search = t }
        Rectangle {
            width: parent.width; height: 300
            radius: Theme.radiusSm
            color: Theme.inputBg
            border.width: 1; border.color: Theme.inputBorder
            ListView {
                id: pickList
                anchors { fill: parent; margins: 4 }
                clip: true
                boundsBehavior: Flickable.StopAtBounds
                ScrollBar.vertical: NextboxScrollBar {}
                model: nodePicker.found
                delegate: Item {
                    id: pickRow
                    required property var modelData
                    readonly property bool on: nodePicker.chosen === modelData.id
                    width: pickList.width; height: 34
                    HoverHandler { id: pickHover; cursorShape: Qt.PointingHandCursor }
                    TapHandler { onTapped: nodePicker.chosen = pickRow.modelData.id; onDoubleTapped: { nodePicker.chosen = pickRow.modelData.id; nodePicker.confirmed() } }
                    NextboxTint { radius: 6; color: Theme.hover; shown: pickHover.hovered && !pickRow.on }
                    NextboxTint { radius: 6; color: Theme.accentSoft; shown: pickRow.on }
                    NextboxFlag { id: pickFlag; x: 8; anchors.verticalCenter: parent.verticalCenter; code: pickRow.modelData.country || Places.guess(pickRow.modelData.name); size: 14 }
                    NextboxText {
                        anchors { left: pickFlag.right; leftMargin: 8; right: pickGroup.left; rightMargin: 8; verticalCenter: parent.verticalCenter }
                        text: Session.bareName(pickRow.modelData.name)
                        color: pickRow.on ? Theme.accent : Theme.text
                        Behavior on color { ColorAnimation { duration: Motion.fast } }
                        font.weight: pickRow.on ? Font.Bold : Font.Medium
                    }
                    NextboxText {
                        id: pickGroup
                        anchors { right: parent.right; rightMargin: 10; verticalCenter: parent.verticalCenter }
                        readonly property var group: Session.groupList.find(g => g.id === pickRow.modelData.groupId)
                        text: group ? group.name : ""
                        color: Theme.text3; font.pixelSize: Theme.fsFaint
                    }
                }
                NextboxText { visible: pickList.count === 0; anchors.centerIn: parent; text: I18n.t("没有找到节点"); color: Theme.text3 }
            }
        }
    }
}
