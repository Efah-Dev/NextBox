import QtQuick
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

    readonly property var rules: Session.settings.rules || []
    readonly property var scenes: Session.settings.scenes || []
    property var policies: []
    Component.onCompleted: if (!AppInfo.mock) { Api.getPolicies().then(p => policies = p, function () {}); Api.adBlockSources().then(l => { if (l && l.length) root.adSources = l }, function () {}) }

    function targetOptions(withBlock) {
        var out = [{ value: "proxy", label: I18n.t("当前节点") }, { value: "direct", label: I18n.t("直连") }]
        if (withBlock) out.push({ value: "block", label: I18n.t("拦截") })
        policies.forEach(p => out.push({ value: "policy:" + p.id, label: I18n.t("分组 ") + p.name }))
        return out
    }
    function sceneOf(id) { return scenes.find(s => s.id === id) || { id: id, enabled: false, target: "proxy" } }
    function saveRules(list) { Session.patch({ rules: list }) }
    function copyRules() { return JSON.parse(JSON.stringify(rules)) }
    function move(i, by) {
        var list = copyRules(), j = i + by
        if (j < 0 || j >= list.length) return
        var t = list[i]; list[i] = list[j]; list[j] = t
        saveRules(list)
    }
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
        { value: "local", label: I18n.t("本地内置（绕过中国域名和 IP）") },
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
        if (what === "setcheck") { editSet(-1); setName.text = "流媒体"; setDialog.texts = { url: "https://example.com/rules/media.srs\nhttps://example.com/rules/extra.yaml" }; setDialog.shown = ["url"]; Qt.callLater(function () { setDialog.checkAll(["https://example.com/rules/media.srs", "https://example.com/rules/extra.yaml"]) }) }
        else if (what === "proc") procPicker.ask(["steam.exe"])
        else if (what === "try") { tryField.text = "chat.openai.com"; tryRoute(tryField.text) }
        else if (what === "reset") ask.ask(I18n.t("恢复默认分流规则"), I18n.t("会删除你添加的所有规则，常用场景和步骤顺序恢复成刚安装时的样子（只开启「绕过中国大陆」）。路由模式、屏蔽广告开关和分组代理不受影响。"), I18n.t("恢复默认"), root.resetRules)
    }
    function targetLabel(t) {
        var o = targetOptions(true).find(x => x.value === t)
        return o ? o.label : t
    }

    NextboxCard {
        title: I18n.t("路由模式")
        width: parent.width; height: implicitHeight
        NextboxSettingRow {
            label: I18n.t("模式"); last: true
            hint: Session.routeMode === "rule" ? I18n.t("按下面的路径逐步匹配") : Session.routeMode === "global" ? I18n.t("除局域网和广告拦截外，全部流量经当前节点；规则与场景暂不生效") : I18n.t("不经过代理；规则与场景暂不生效")
            NextboxSegmented {
                width: 260
                value: Session.routeMode
                options: [{ value: "global", label: I18n.t("全局代理") }, { value: "rule", label: I18n.t("规则分流") }, { value: "direct", label: I18n.t("全部直连") }]
                onChosen: v => Session.setRouteMode(v)
            }
        }
    }

    // The path applies in rule mode only, and is only shown then (in the other
    // two modes nothing on it has any effect): it opens and closes with the mode.
    Item {
        id: pathHolder
        readonly property bool wanted: Session.routeMode === "rule"
        property real reveal: wanted ? 1 : 0
        property bool settled: false
        Component.onCompleted: settled = true
        Behavior on reveal { enabled: pathHolder.settled; NumberAnimation { duration: Motion.morph; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeDecel } }
        width: parent.width
        height: pathCard.implicitHeight * reveal
        visible: reveal > 0
        opacity: reveal
        clip: reveal < 1
        NextboxCard {
            id: pathCard
            title: I18n.t("路由路径")
            width: parent.width; height: implicitHeight
            actions: [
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
                    width: 28; height: parent.height
                    Rectangle { x: 13; y: first ? parent.height / 2 : 0; width: 2; height: lastOne ? parent.height / 2 : parent.height - y; color: Theme.line }
                    Rectangle { x: 8; anchors.verticalCenter: parent.verticalCenter; width: 12; height: 12; radius: 6; color: Theme.card; border.width: 3; border.color: parent.dot }
                }

                Item {
                    width: parent.width; height: 38
                    Node { first: true; dot: Theme.text3 }
                    NextboxText { x: 36; anchors.verticalCenter: parent.verticalCenter; text: I18n.t("流量进入"); font.weight: Font.Bold }
                    NextboxText { x: 100; anchors.verticalCenter: parent.verticalCenter; text: I18n.t("自上而下匹配，命中第一步后不再往下"); color: Theme.text3; font.pixelSize: Theme.fsSmall }
                }

                Repeater {
                    model: root.rules
                    Item {
                        id: step
                        required property var modelData
                        required property int index
                        readonly property var d: root.describe(modelData, index)
                        width: path.width
                        height: 54
                        Node { dot: !step.d.on ? Theme.text3 : step.d.target === "direct" ? Theme.good : step.d.target === "block" ? Theme.bad : Theme.accent }
                        HoverHandler { id: hover }
                        Rectangle {
                            x: 34; y: 4; width: parent.width - 34; height: 46
                            radius: Theme.radiusSm + 2
                            color: hover.hovered ? Theme.fillHover : Theme.fill
                            Behavior on color { ColorAnimation { duration: Motion.fast } }
                            border.width: 1; border.color: Theme.stroke
                            opacity: step.d.on ? 1 : 0.6
                            Column {
                                x: 12; anchors.verticalCenter: parent.verticalCenter
                                width: parent.width - 12 - controls.width - 16
                                spacing: 1
                                NextboxText { width: parent.width; text: step.d.title; font.weight: Font.DemiBold }
                                NextboxText { width: parent.width; text: step.d.sub; color: Theme.text3; font.pixelSize: Theme.fsFaint }
                            }
                            Row {
                                id: controls
                                anchors { right: parent.right; rightMargin: 10; verticalCenter: parent.verticalCenter }
                                spacing: 6
                                NextboxButton { visible: hover.hovered; kind: "ghost"; small: true; icon: "up"; enabled: step.index > 0; Accessible.name: I18n.t("上移"); onClicked: root.move(step.index, -1) }
                                NextboxButton { visible: hover.hovered; kind: "ghost"; small: true; icon: "down"; enabled: step.index < root.rules.length - 1; Accessible.name: I18n.t("下移"); onClicked: root.move(step.index, 1) }
                                NextboxButton {
                                    visible: hover.hovered && step.d.kind === "rule"
                                    kind: "ghost"; small: true; icon: "edit"; Accessible.name: I18n.t("编辑")
                                    onClicked: step.modelData.kind === "set" ? root.editSet(step.index) : root.editRule(step.index)
                                }
                                NextboxButton {
                                    visible: hover.hovered && step.d.kind === "rule"
                                    kind: "ghost"; small: true; icon: "trash"; Accessible.name: I18n.t("删除")
                                    onClicked: { var l = root.copyRules(); l.splice(step.index, 1); root.saveRules(l) }
                                }
                                NextboxText { visible: step.d.fixed; anchors.verticalCenter: parent.verticalCenter; text: root.targetLabel(step.d.target); color: step.d.target === "block" ? Theme.bad : Theme.good; font.pixelSize: Theme.fsSmall; font.weight: Font.DemiBold; rightPadding: 4 }
                                NextboxSelect {
                                    visible: !step.d.fixed
                                    small: true; width: 116
                                    anchors.verticalCenter: parent.verticalCenter
                                    value: step.d.target
                                    options: root.targetOptions(step.d.kind === "rule")
                                    onChosen: v => {
                                        if (step.d.kind === "scene") root.setScene(step.d.scene, { target: v })
                                        else { var l = root.copyRules(); l[step.index].target = v; root.saveRules(l) }
                                    }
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
                    Node { lastOne: true; dot: (Session.settings.finalTarget || "proxy") === "direct" ? Theme.good : Theme.accent }
                    Rectangle {
                        x: 34; y: 4; width: parent.width - 34; height: 46
                        radius: Theme.radiusSm + 2
                        color: Theme.accentSoft
                        border.width: 1; border.color: Theme.accentLine
                        Column {
                            x: 12; anchors.verticalCenter: parent.verticalCenter; spacing: 1
                            NextboxText { text: I18n.t("其余流量"); font.weight: Font.DemiBold }
                            NextboxText { text: I18n.t("以上各步都没有命中"); color: Theme.text3; font.pixelSize: Theme.fsFaint }
                        }
                        NextboxSelect {
                            anchors { right: parent.right; rightMargin: 10; verticalCenter: parent.verticalCenter }
                            small: true; width: 116
                            value: Session.settings.finalTarget || "proxy"
                            options: root.targetOptions(false)
                            onChosen: v => Session.patch({ finalTarget: v === "proxy" ? "" : v })
                        }
                    }
                }
            }
        }
    }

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
            Rectangle {
                visible: root.verdict !== ""
                width: parent.width; height: said.height + 20
                radius: Theme.radiusSm; color: Theme.accentSoft
                Column {
                    id: said
                    x: 14; y: 10; width: parent.width - 28; spacing: 4
                    NextboxText { width: parent.width; wrapMode: Text.Wrap; text: root.verdict; color: Theme.accent; font.weight: Font.DemiBold }
                    NextboxText { visible: !!root.match && !!root.match.resolved; width: parent.width; wrapMode: Text.Wrap; color: Theme.text2; font.pixelSize: Theme.fsFaint; text: root.match && root.match.resolved ? I18n.tf("按 IP 判断的步骤用直连 DNS 解析出的 {0}", root.match.resolved) : "" }
                    NextboxText { visible: !!root.match && !!root.match.note; width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; color: Theme.text2; font.pixelSize: Theme.fsFaint; text: root.match ? root.match.note || "" : "" }
                }
            }
        }
    }
    NextboxCard {
        title: I18n.t("规则数据")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow {
                shown: !!Session.settings.blockAds
                label: I18n.t("广告规则来源")
                hint: { var s = root.adSources.find(x => x.id === (Session.settings.adBlockSource || "")); return s && s.id ? I18n.t(s.note) : I18n.t("常见的广告和跟踪域名") }
                NextboxSelect { width: 220; value: Session.settings.adBlockSource || ""; options: root.adSources.map(s => ({ value: s.id, label: s.id ? s.name : I18n.t("内置规则") })); onChosen: v => Session.patch({ adBlockSource: v }) }
            }
            NextboxSettingRow {
                label: I18n.t("绕过中国大陆的解析方式")
                hint: { var c = root.resolveChoices.find(x => x.value === root.resolveMode); return c ? c.hint : "" }
                NextboxSelect {
                    width: 220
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
                label: I18n.t("规则集镜像"); hint: I18n.t("网站分类与 IP 归属地规则集的下载源")
                NextboxSelect {
                    width: 220
                    value: Session.settings.ruleSetMirror || "local"
                    options: root.mirrors.concat(root.mirrors.some(m => m.value === (Session.settings.ruleSetMirror || "local")) ? [] : [{ value: Session.settings.ruleSetMirror, label: I18n.t("自定义") }])
                    onChosen: v => Session.patch({ ruleSetMirror: v })
                }
            }
            NextboxSettingRow {
                label: I18n.t("更新规则集"); hint: I18n.t("场景和网站分类使用的域名与 IP 列表")
                NextboxButton { text: I18n.t("立即更新"); icon: "refresh"; onClicked: { Session.notice(I18n.t("正在更新规则集…"), "info"); Api.updateRuleSets().then(m => Session.notice(m, "success"), Session.fail) } }
            }
            NextboxSettingRow {
                label: I18n.t("恢复默认分流规则"); hint: I18n.t("删除自己的规则，场景和顺序恢复成刚安装时的样子"); last: true
                NextboxButton { kind: "danger"; text: I18n.t("恢复默认"); onClicked: root.probe("reset") }
            }
        }
    }
    ProcessPicker {
        id: procPicker
        onChosen: names => { var t = addValues.text.replace(/[\s,]+$/, ""); addValues.text = (t ? t + "\n" : "") + names.join("\n") }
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
        // a rule by program: pick from what is running instead of typing file names
        NextboxButton {
            visible: addKind.value === "process"
            small: true; icon: "list"; text: I18n.t("选择程序")
            onClicked: procPicker.ask(addValues.text.split(/[,\n]/).map(s => s.trim()).filter(s => s))
        }
        NextboxText { text: I18n.t("名称（可不填）"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxTextField { id: addName; width: parent.width }
        NextboxText { text: I18n.t("去向"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxSelect { id: addTarget; width: parent.width; value: "proxy"; options: root.targetOptions(true); onChosen: v => value = v }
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
        NextboxSelect { id: setTarget; width: parent.width; value: "proxy"; options: root.targetOptions(true); onChosen: v => value = v }
        Flickable {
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
                        }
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
}
