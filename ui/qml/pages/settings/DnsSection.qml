import QtQuick
import NextBox

Column {
    id: dnsRoot
    spacing: 14
    property var path: []
    property string pathError
    readonly property string defaultDirect: "https://223.5.5.5/dns-query"
    property bool customDns: false
    // the backup NextBox picks for the remote DNS: Google's for Cloudflare's, Cloudflare's for any other (as config.AutoBackupDNS)
    readonly property string autoBackup: /^([a-z0-9]+:\/\/)?\[?(1\.1\.1\.1|1\.0\.0\.1|2606:4700:4700::1[01]{3}|cloudflare-dns\.com|one\.one\.one\.one|1dot1dot1dot1\.cloudflare-dns\.com)\]?(:\d+)?([\/?#]|$)/i.test((Session.settings.remoteDns || "").trim()) ? "https://8.8.8.8/dns-query" : "https://1.1.1.1/dns-query"
    readonly property string directMode: { var d = Session.settings.directDns || ""; return customDns ? "custom" : !d || d === defaultDirect ? "doh" : d === "local" ? "local" : "custom" }
    function probe(what) {
        if (what === "subdns") { subDns.sample = [{ id: 1, name: "机场 A", url: "x", suggestedDns: { resolver: "223.5.5.5", remote: "https://dns.example.com/dns-query" } }, { id: 2, name: "机场 B", url: "x", dns: { resolver: "10.0.0.53" } }, { id: 3, name: "机场 C", url: "x" }]; return }
        if (what !== "hits") return
        Session.settings = Object.assign({}, Session.settings, { dnsOverrides: [{ domains: ["corp.example.com"], server: "10.0.0.53" }, { domains: ["node.example.net"], ips: ["203.0.113.7"] }] })
        overrides.hits = [{ count: 0, names: [] }, { count: 3, names: ["hk.node.example.net", "jp.node.example.net"] }]
    }
    function loadPath() { if (!AppInfo.mock) Api.dnsPath(Session.settings).then(function (p) { path = p || []; pathError = "" }, function (e) { path = []; pathError = e.message }) }
    Component.onCompleted: loadPath()
    // a DNS address is edited by its parts (the protocol, the server, the common ones)
    DnsEditDialog { id: dnsEditor }
    component DnsBox: NextboxPressable {
        id: box
        property string key
        property string title
        property string placeholder
        property bool mayBeEmpty: false
        readonly property string value: Session.settings[key] || ""
        width: 300; height: Theme.control
        pressScale: 1
        Accessible.role: Accessible.Button
        Accessible.name: title + " " + value
        onClicked: dnsEditor.ask(title, value, placeholder, mayBeEmpty, function (a) { var c = {}; c[box.key] = a; Session.patch(c) })
        Rectangle {
            anchors.fill: parent
            radius: Theme.radiusSm
            color: Theme.inputBg
            border.width: 1
            border.color: box.hovered ? Theme.mix(Theme.accent, Theme.inputBorder, 0.35) : Theme.inputBorder
            Behavior on border.color { ColorAnimation { duration: Motion.fast } }
        }
        NextboxText {
            anchors { left: parent.left; leftMargin: 10; right: pen.left; rightMargin: 6; verticalCenter: parent.verticalCenter }
            text: box.value || box.placeholder
            color: box.value ? Theme.text : Theme.text3
            font.family: Theme.mono; font.pixelSize: Theme.fsSmall
        }
        NextboxIcon { id: pen; anchors { right: parent.right; rightMargin: 9; verticalCenter: parent.verticalCenter } name: "edit"; size: 13; color: box.hovered ? Theme.accent : Theme.text3 }
    }
    // an override a subscription brought, asked directly at a public server: left out
    // while FakeIP is on and the switch below says so (config.SubOverrideUnderFake)
    function underFake(o) {
        if (!Session.settings.fakeOverSubDns || !Session.settings.tunEnabled || !Session.settings.tunFakeIp) return false
        if (!o.from || o.disabled || o.viaProxy || (o.ips && o.ips.length) || !o.server || /^rcode:/i.test(o.server)) return false
        var host = String(o.server).replace(/^[a-z0-9]+:\/\//i, "").replace(/[\/?#].*$/, "").replace(/:\d+$/, "")
        return !/^(10\.|127\.|192\.168\.|169\.254\.|172\.(1[6-9]|2\d|3[01])\.|\[?f[cd][0-9a-f]{2}:|\[?fe80:|\[?::1\]?$)/i.test(host)
    }
    Connections { target: Session; function onSettingsChanged() { dnsRoot.loadPath() } }
    function stepText(s) {
        var who = ({ direct: I18n.t("直连 DNS"), remote: I18n.t("远程 DNS"), fakeip: "FakeIP", block: I18n.t("拦截"), hosts: I18n.t("固定地址"), override: I18n.t("指定的 DNS"), smart: I18n.t("先问直连 DNS，是大陆地址就用它，否则继续") })[s.server] || s.server
        var what = ({ hosts: I18n.t("域名覆盖里有固定地址的域名"), override: I18n.t("域名覆盖：") + (s.values || []).slice(0, 3).join(", "), "fakeip-exclude": I18n.t("不使用 FakeIP 的域名"), smart: I18n.t("其余域名"), fakeip: I18n.t("其余域名的地址查询"), final: I18n.t("其余查询"), node: I18n.t("节点的服务器地址") })[s.kind]
        if (s.kind === "entry") what = s.source === "ads" ? I18n.t("屏蔽广告") : s.source === "scene" ? I18n.t("场景：") + (({ cn: I18n.t("绕过中国大陆"), ai: I18n.t("AI 服务"), media: I18n.t("流媒体"), games: I18n.t("游戏下载直连") })[s.scene] || s.scene) : I18n.t("第 ") + (s.index + 1) + I18n.t(" 步规则")
        return { what: what || s.kind, who: who + (s.addr ? " " + s.addr : "") + (s.proxy ? I18n.t("（经代理）") : "") + (s.sub ? I18n.t(" · 订阅自带") : "") }
    }
    NextboxCard {
        title: "DNS"
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow { label: I18n.t("远程 DNS"); hint: I18n.t("解析经过代理访问的域名，查询本身也走代理"); DnsBox { key: "remoteDns"; title: I18n.t("远程 DNS") } }
            // asked when the remote DNS gives no answer (a node whose server does not get to it);
            // empty: NextBox picks one, the placeholder shows which (config.AutoBackupDNS)
            NextboxSettingRow { label: I18n.t("备用远程 DNS"); hint: I18n.t("远程 DNS 没有回答时改问它，查询同样走代理。留空自动选择"); DnsBox { key: "remoteDnsBackup"; title: I18n.t("备用远程 DNS"); mayBeEmpty: true; placeholder: dnsRoot.autoBackup } }
            NextboxSettingRow {
                label: I18n.t("直连 DNS")
                hint: dnsRoot.directMode === "doh" ? I18n.t("解析直连的域名和节点的服务器地址。加密 DNS（阿里 DNS）：有的宽带会拦截普通 DNS 查询")
                    : dnsRoot.directMode === "local" ? I18n.t("使用 Windows 的 DNS：公司、学校内网需要内网域名时选它") : I18n.t("解析直连的域名和节点的服务器地址")
                NextboxSegmented {
                    width: Theme.controlWidth
                    value: dnsRoot.directMode
                    options: [{ value: "doh", label: I18n.t("加密 DNS", "seg") }, { value: "local", label: I18n.t("系统 DNS", "seg") }, { value: "custom", label: I18n.t("自定义") }]
                    onChosen: m => {
                        dnsRoot.customDns = m === "custom"
                        if (m === "doh") Session.patch({ directDns: dnsRoot.defaultDirect })
                        else if (m === "local") Session.patch({ directDns: "local" })
                    }
                }
            }
            NextboxSettingRow {
                shown: dnsRoot.directMode === "custom"
                label: I18n.t("自定义直连 DNS")
                hint: I18n.t("支持 223.5.5.5、tcp://、tls://、quic://、https://、h3:// 地址") + (/^[a-z0-9]+:\/\/[^\/\d]*[a-z][^\/]*/i.test(Session.settings.directDns || "") ? "\n" + I18n.t("写成域名的 DNS 会先用 DNS 复写里给它写的 IP；没写时用 223.5.5.5 查它自己的地址") : "")
                DnsBox { key: "directDns"; title: I18n.t("自定义直连 DNS"); placeholder: dnsRoot.defaultDirect }
            }
            NextboxSettingRow { label: "IPv6"; hint: I18n.t("同时解析并使用 IPv6 地址"); KeySwitch { key: "enableIpv6" } }
            NextboxSettingRow { label: I18n.t("嗅探域名"); hint: I18n.t("从连接内容识别域名，按域名规则分流只有 IP 的连接"); KeySwitch { key: "sniff" } }
            NextboxSettingRow { label: I18n.t("识别进程"); hint: I18n.t("记录每个连接来自哪个程序，按程序分流需要它"); last: true; KeySwitch { key: "findProcess" } }
        }
    }

    // 域名覆盖: some domains get their own DNS server, or fixed addresses
    NextboxCard {
        id: overrides
        title: I18n.t("域名覆盖")
        width: parent.width; height: implicitHeight
        readonly property var list: Session.settings.dnsOverrides || []
        // for each override, the nodes whose server names it also resolves (含 N 个节点)
        property var hits: []
        function countHits() { if (AppInfo.mock) return; if (!list.length) { hits = []; return } Api.dnsOverrideHits(list).then(h => overrides.hits = h || [], function () { overrides.hits = [] }) }
        onListChanged: countHits()
        Component.onCompleted: countHits()
        function save(next) { Session.patch({ dnsOverrides: next }) }
        function copy() { return JSON.parse(JSON.stringify(list)) }
        actions: NextboxButton { kind: "primary"; small: true; icon: "plus"; text: I18n.t("添加"); onClicked: overrides.edit(-1) }
        function edit(i) {
            var o = i >= 0 ? list[i] : null
            ovDialog.index = i
            ovDomains.text = o ? (o.domains || []).join(", ") : ""
            ovServer.text = o && o.server ? o.server : ""
            ovIps.text = o && o.ips ? o.ips.join(", ") : ""
            ovKind.value = o && o.ips && o.ips.length ? "ips" : "server"
            ovProxy.on = !!(o && o.viaProxy)
            ovDialog.open()
        }
        Column {
            width: parent.width
            NextboxText { visible: overrides.list.length === 0; width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; text: I18n.t("没有覆盖。可以让公司内网域名使用内网 DNS，或给某个域名指定固定的 IP。"); bottomPadding: 4 }
            Repeater {
                model: overrides.list
                NextboxSettingRow {
                    id: ov
                    required property var modelData
                    required property int index
                    label: (modelData.domains || []).join(", ")
                    hint: (dnsRoot.underFake(modelData) ? I18n.t("FakeIP 开着时不使用") + " · " : "") + (modelData.ips && modelData.ips.length ? I18n.t("固定地址 ") + modelData.ips.join(", ") : "DNS " + modelData.server + (modelData.viaProxy ? I18n.t("（经代理查询）") : "")) + (modelData.from ? I18n.t(" · 来自订阅") : "")
                          + (overrides.hits[index] && overrides.hits[index].count ? " · " + I18n.tf("含 {0} 个节点", overrides.hits[index].count) + "（" + I18n.t("也用来解析这些节点的服务器地址：") + " " + (overrides.hits[index].names || []).join("、") + (overrides.hits[index].count > (overrides.hits[index].names || []).length ? I18n.t(" 等") : "") + "）" : "")
                    last: index === overrides.list.length - 1 && !fakeRow.shown
                    NextboxButton { kind: "ghost"; small: true; icon: "edit"; anchors.verticalCenter: parent.verticalCenter; Accessible.name: I18n.t("编辑"); onClicked: overrides.edit(ov.index) }
                    NextboxSwitch { checked: !ov.modelData.disabled; anchors.verticalCenter: parent.verticalCenter; onToggled: on => { var l = overrides.copy(); l[ov.index].disabled = !on; overrides.save(l) } }
                    NextboxButton { kind: "ghost"; small: true; icon: "trash"; anchors.verticalCenter: parent.verticalCenter; Accessible.name: I18n.t("删除"); onClicked: { var l = overrides.copy(); l.splice(ov.index, 1); overrides.save(l) } }
                }
            }
            NextboxSettingRow {
                id: fakeRow
                shown: overrides.list.some(o => !!o.from)
                label: I18n.t("订阅的复写不拦 FakeIP")
                hint: I18n.t("开着 FakeIP 时，订阅带来、直连查询的复写不使用，域名交给节点解析")
                last: true
                KeySwitch { key: "fakeOverSubDns" }
            }
        }
        NextboxDialog {
            id: ovDialog
            property int index: -1
            title: index >= 0 ? I18n.t("编辑 DNS 复写") : I18n.t("添加 DNS 复写")
            confirmText: index >= 0 ? I18n.t("保存") : I18n.t("添加")
            confirmEnabled: ovDomains.text.trim() !== "" && (ovKind.value === "server" ? ovServer.text.trim() !== "" : ovIps.text.trim() !== "")
            NextboxText { text: I18n.t("域名（多个用逗号分隔）"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
            NextboxTextField { id: ovDomains; width: parent.width; mono: true; placeholder: "corp.example.com" }
            NextboxSegmented {
                id: ovKind
                width: 260
                value: "server"
                options: [{ value: "server", label: I18n.t("指定 DNS 服务器") }, { value: "ips", label: I18n.t("固定 IP") }]
                onChosen: v => value = v
            }
            Row {
                visible: ovKind.value === "server"
                width: parent.width; spacing: 8
                NextboxTextField { id: ovServer; width: parent.width - ovPick.width - 8; mono: true; placeholder: I18n.t("10.0.0.53 或 https://dns.example.com/dns-query") }
                NextboxButton { id: ovPick; icon: "edit"; text: I18n.t("选协议"); onClicked: dnsEditor.ask(I18n.t("DNS 服务器"), ovServer.text, "", false, function (a) { ovServer.text = a }) }
            }
            NextboxText { visible: ovKind.value === "server"; width: parent.width; wrapMode: Text.Wrap; text: I18n.t("填 rcode://success 表示这些域名不解析（等于拦截）"); color: Theme.text3; font.pixelSize: Theme.fsFaint }
            Row {
                visible: ovKind.value === "server"
                spacing: 8
                NextboxSwitch { id: ovProxy; property bool on: false; checked: on; onToggled: v => on = v }
                NextboxText { text: I18n.t("经代理查询"); anchors.verticalCenter: parent.verticalCenter }
                NextboxText { text: I18n.t("机场提供的解锁 DNS 一般需要打开"); anchors.verticalCenter: parent.verticalCenter; color: Theme.text3; font.pixelSize: Theme.fsFaint }
            }
            NextboxTextField { id: ovIps; visible: ovKind.value === "ips"; width: parent.width; mono: true; placeholder: "192.0.2.10, 2001:db8::10" }
            onConfirmed: {
                var split = t => t.split(/[,\s]+/).map(x => x.trim()).filter(x => x)
                var item = { domains: split(ovDomains.text) }
                if (ovKind.value === "server") { item.server = ovServer.text.trim(); if (ovProxy.on) item.viaProxy = true }
                else item.ips = split(ovIps.text)
                var at = index
                var put = function () {
                    var l = overrides.copy()
                    if (at >= 0) { if (l[at].disabled) item.disabled = true; if (l[at].from) item.from = l[at].from; l[at] = item } else l.push(item)
                    overrides.save(l)
                    ovDialog.close()
                }
                // an address the core cannot use is said here, not when connecting
                if (AppInfo.mock || !item.server) { put(); return }
                Api.checkDNSServer(item.server).then(function (why) { if (why) Session.fail(I18n.t("这个 DNS 地址不能用：") + why); else put() }, function () { put() })
            }
        }
    }

    // 订阅专属 DNS: the DNS a subscription names (read when it is added or
    // updated) is used for its own nodes; each subscription has a switch, and
    // a DNS of one's own can be typed in with 编辑.
    NextboxCard {
        id: subDns
        title: I18n.t("订阅专属 DNS")
        width: parent.width; height: implicitHeight
        readonly property var subs: AppInfo.mock ? subDns.sample : Session.groupList.filter(g => !!g.url)
        property var sample: []
        function filled(d) { return !!(d && (d.remote || d.resolver)) }
        // nothing set and not switched off: the server it names resolves its node names by itself
        function auto(g) { return !filled(g.dns) && !g.noSubDns && filled(g.suggestedDns) }
        function addrs(d) { return [d.remote ? I18n.tf("远程 {0}", d.remote) : "", d.resolver ? I18n.tf("节点域名 {0}", d.resolver) : ""].filter(x => x) }
        function status(g) {
            if (filled(g.dns)) {
                var lines = addrs(g.dns)
                if (g.suggestedDns && g.suggestedDns.remote && !g.dns.remote) lines.push(I18n.tf("订阅提供的远程 {0} 未使用", g.suggestedDns.remote))
                return { text: g.clash && (g.clash.subDns || g.clash.subRemote) ? I18n.t("使用订阅自带的 DNS") : I18n.t("手动设置"), lines: lines, on: true }
            }
            if (auto(g)) return { text: I18n.t("自动使用订阅自带的 DNS 解析节点"), lines: [I18n.tf("节点域名 {0}", g.suggestedDns.resolver || g.suggestedDns.remote || "")], on: true }
            if (filled(g.suggestedDns)) return { text: I18n.t("订阅提供了 DNS，未使用"), lines: addrs(g.suggestedDns), on: false }
            return { text: I18n.t("订阅没有提供，使用全局 DNS"), lines: [], on: false }
        }
        function edit(g) {
            subDnsDialog.group = g
            sdRemote.text = g.dns && g.dns.remote ? g.dns.remote : ""
            sdResolver.text = g.dns && g.dns.resolver ? g.dns.resolver : ""
            subDnsDialog.open()
        }
        function toggle(g, on) {
            if (on && !filled(g.suggestedDns)) { edit(g); return }
            Api.useSubscriptionDNS(g.id, on).catch(Session.fail)
        }
        Column {
            width: parent.width
            NextboxText { width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; bottomPadding: 6; color: Theme.text3; font.pixelSize: Theme.fsSmall; text: I18n.t("订阅自带的 DNS，仅用于其节点；机场的私有 DNS 填这里") }
            NextboxText { visible: subDns.subs.length === 0; text: I18n.t("还没有添加订阅"); color: Theme.text3; bottomPadding: 4 }
            Repeater {
                model: subDns.subs
                NextboxSettingRow {
                    id: sd
                    required property var modelData
                    required property int index
                    readonly property var st: subDns.status(modelData)
                    label: Session.groupName(modelData)
                    hint: sd.st.text + (sd.st.lines.length ? "\n" + sd.st.lines.join(" · ") : "")
                    last: index === subDns.subs.length - 1
                    NextboxButton { kind: "ghost"; small: true; text: I18n.t("编辑"); anchors.verticalCenter: parent.verticalCenter; onClicked: subDns.edit(sd.modelData) }
                    NextboxSwitch {
                        visible: subDns.filled(sd.modelData.dns) || subDns.filled(sd.modelData.suggestedDns)
                        anchors.verticalCenter: parent.verticalCenter
                        checked: sd.st.on
                        Accessible.name: Session.groupName(sd.modelData)
                        onToggled: on => subDns.toggle(sd.modelData, on)
                    }
                }
            }
        }
        NextboxDialog {
            id: subDnsDialog
            property var group: null
            width: 480
            title: group ? I18n.tf("订阅专属 DNS：{0}", Session.groupName(group)) : ""
            confirmText: I18n.t("保存")
            onConfirmed: { var g = group; close(); Api.setGroupDNS(g.id, sdRemote.text.trim(), sdResolver.text.trim()).then(function () { Session.notice(I18n.t("已保存"), "success") }, Session.fail) }
            NextboxText { text: I18n.t("专属远程 DNS（留空用全局的远程 DNS）"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
            NextboxTextField { id: sdRemote; width: parent.width; mono: true; placeholder: "https://dns.example.com/dns-query" }
            NextboxText { text: I18n.t("节点域名解析 DNS（留空用直连 DNS）"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
            NextboxTextField { id: sdResolver; width: parent.width; mono: true; placeholder: "10.0.0.53" }
            NextboxText { width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; color: Theme.text3; font.pixelSize: Theme.fsFaint; text: I18n.t("只用于这个订阅的节点：连接它的节点时代替远程 DNS，并用来解析它的节点地址。手动设置后，更新订阅不会再覆盖。") }
        }
    }

    NextboxCard {
        title: I18n.t("查询路径")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsSmall; bottomPadding: 6; text: I18n.t("按当前设置，一次 DNS 查询自上而下经过这些步骤，命中的那一步决定由谁回答。") }
            NextboxReveal {
                shown: !!dnsRoot.pathError
                width: parent.width
                NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.bad; text: dnsRoot.pathError || "" }
            }
            Repeater {
                model: dnsRoot.path
                Item {
                    id: ps
                    required property var modelData
                    required property int index
                    readonly property var t: dnsRoot.stepText(modelData)
                    width: parent.width; height: 32
                    Rectangle { x: 6; y: index === 0 ? 16 : 0; width: 2; height: index === dnsRoot.path.length - 1 ? 16 - y : 32 - y; color: Theme.line }
                    Rectangle { x: 2; anchors.verticalCenter: parent.verticalCenter; width: 10; height: 10; radius: 5; color: Theme.cardSolid; border.width: 2.5; border.color: ps.modelData.server === "block" ? Theme.bad : ps.modelData.server === "direct" || ps.modelData.server === "hosts" ? Theme.good : Theme.accent }
                    NextboxText { x: 24; width: parent.width * 0.5 - 30; anchors.verticalCenter: parent.verticalCenter; text: ps.t.what }
                    NextboxText { x: parent.width * 0.5; width: parent.width * 0.5; anchors.verticalCenter: parent.verticalCenter; text: ps.t.who; color: Theme.text2; font.pixelSize: Theme.fsSmall }
                }
            }
        }
    }
}
