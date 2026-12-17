import QtQuick
import NextBox

Column {
    id: dnsRoot
    spacing: 14
    property var path: []
    property string pathError
    readonly property string defaultDirect: "https://223.5.5.5/dns-query"
    property bool customDns: false
    readonly property string directMode: { var d = Session.settings.directDns || ""; return customDns ? "custom" : !d || d === defaultDirect ? "doh" : d === "local" ? "local" : "custom" }
    function probe(what) {
        if (what !== "hits") return
        Session.settings = Object.assign({}, Session.settings, { dnsOverrides: [{ domains: ["corp.example.com"], server: "10.0.0.53" }, { domains: ["node.example.net"], ips: ["203.0.113.7"] }] })
        overrides.hits = [{ count: 0, names: [] }, { count: 3, names: ["hk.node.example.net", "jp.node.example.net"] }]
    }
    function loadPath() { if (!AppInfo.mock) Api.dnsPath(Session.settings).then(function (p) { path = p; pathError = "" }, function (e) { path = []; pathError = e.message }) }
    Component.onCompleted: loadPath()
    Connections { target: Session; function onSettingsChanged() { dnsRoot.loadPath() } }
    function stepText(s) {
        var who = ({ direct: I18n.t("直连 DNS"), remote: I18n.t("代理 DNS"), fakeip: "FakeIP", block: I18n.t("拦截"), hosts: I18n.t("固定地址"), override: I18n.t("指定的 DNS"), smart: I18n.t("先问直连 DNS，是大陆地址就用它，否则继续") })[s.server] || s.server
        var what = ({ hosts: I18n.t("域名覆盖里有固定地址的域名"), override: I18n.t("域名覆盖：") + (s.values || []).slice(0, 3).join(", "), "fakeip-exclude": I18n.t("不使用 FakeIP 的域名"), smart: I18n.t("其余域名"), fakeip: I18n.t("其余域名的地址查询"), final: I18n.t("其余查询"), node: I18n.t("节点的服务器地址") })[s.kind]
        if (s.kind === "entry") what = s.source === "ads" ? I18n.t("屏蔽广告") : s.source === "scene" ? I18n.t("场景：") + (({ cn: I18n.t("绕过中国大陆"), ai: I18n.t("AI 服务"), media: I18n.t("流媒体"), games: I18n.t("游戏下载直连") })[s.scene] || s.scene) : I18n.t("第 ") + (s.index + 1) + I18n.t(" 步规则")
        return { what: what || s.kind, who: who + (s.addr ? " " + s.addr : "") + (s.proxy ? I18n.t("（经代理）") : "") + (s.sub ? I18n.t(" · 订阅自带") : "") }
    }
    NextboxCard {
        title: "DNS"
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow { label: I18n.t("代理 DNS"); hint: I18n.t("解析经过代理访问的域名，查询本身也走代理"); KeyField { key: "remoteDns"; width: 300; mono: true } }
            NextboxSettingRow {
                label: I18n.t("直连 DNS")
                hint: dnsRoot.directMode === "doh" ? I18n.t("解析直连的域名和节点的服务器地址。加密 DNS（阿里 DNS）：有的宽带会拦截普通 DNS 查询")
                    : dnsRoot.directMode === "local" ? I18n.t("使用 Windows 的 DNS：公司、学校内网需要内网域名时选它") : I18n.t("解析直连的域名和节点的服务器地址")
                NextboxSegmented {
                    width: 280
                    value: dnsRoot.directMode
                    options: [{ value: "doh", label: I18n.t("加密 DNS") }, { value: "local", label: I18n.t("系统 DNS") }, { value: "custom", label: I18n.t("自定义") }]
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
                KeyField { key: "directDns"; width: 300; mono: true; placeholder: dnsRoot.defaultDirect }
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
        actions: NextboxButton { kind: "primary"; small: true; icon: "plus"; text: I18n.t("添加"); onClicked: { ovDomains.text = ""; ovServer.text = ""; ovIps.text = ""; ovKind.value = "server"; ovProxy.checked = false; ovDialog.open() } }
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
                    hint: (modelData.ips && modelData.ips.length ? I18n.t("固定地址 ") + modelData.ips.join(", ") : "DNS " + modelData.server + (modelData.viaProxy ? I18n.t("（经代理查询）") : "")) + (modelData.from ? I18n.t(" · 来自订阅") : "")
                          + (overrides.hits[index] && overrides.hits[index].count ? " · " + I18n.tf("含 {0} 个节点", overrides.hits[index].count) + "（" + I18n.t("也用来解析这些节点的服务器地址：") + " " + (overrides.hits[index].names || []).join("、") + (overrides.hits[index].count > (overrides.hits[index].names || []).length ? I18n.t(" 等") : "") + "）" : "")
                    last: index === overrides.list.length - 1
                    NextboxSwitch { checked: !ov.modelData.disabled; anchors.verticalCenter: parent.verticalCenter; onToggled: on => { var l = overrides.copy(); l[ov.index].disabled = !on; overrides.save(l) } }
                    NextboxButton { kind: "ghost"; small: true; icon: "trash"; anchors.verticalCenter: parent.verticalCenter; Accessible.name: I18n.t("删除"); onClicked: { var l = overrides.copy(); l.splice(ov.index, 1); overrides.save(l) } }
                }
            }
        }
        NextboxDialog {
            id: ovDialog
            title: I18n.t("添加域名覆盖")
            confirmText: I18n.t("添加")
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
            NextboxTextField { id: ovServer; visible: ovKind.value === "server"; width: parent.width; mono: true; placeholder: I18n.t("10.0.0.53 或 https://dns.example.com/dns-query") }
            Row {
                visible: ovKind.value === "server"
                spacing: 8
                NextboxSwitch { id: ovProxy; property bool on: false; checked: on; onToggled: v => on = v }
                NextboxText { text: I18n.t("经代理查询"); anchors.verticalCenter: parent.verticalCenter }
            }
            NextboxTextField { id: ovIps; visible: ovKind.value === "ips"; width: parent.width; mono: true; placeholder: "192.0.2.10, 2001:db8::10" }
            onConfirmed: {
                var split = t => t.split(/[,\s]+/).map(x => x.trim()).filter(x => x)
                var item = { domains: split(ovDomains.text) }
                if (ovKind.value === "server") { item.server = ovServer.text.trim(); if (ovProxy.on) item.viaProxy = true }
                else item.ips = split(ovIps.text)
                var l = overrides.copy(); l.push(item); overrides.save(l)
                close()
            }
        }
    }

    NextboxCard {
        title: I18n.t("查询路径")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsSmall; bottomPadding: 6; text: I18n.t("按当前设置，一次 DNS 查询自上而下经过这些步骤，命中的那一步决定由谁回答。") }
            NextboxText { visible: dnsRoot.pathError; width: parent.width; wrapMode: Text.Wrap; color: Theme.bad; text: dnsRoot.pathError }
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
