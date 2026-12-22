import QtQuick
import QtQuick.Controls.Basic
import QtCore
import NextBox
import "../Format.js" as Format

// 节点: the groups and subscriptions on the left, the nodes of the open one
// on the right. The list creates rows only for what is on screen. With
// --mock it lists 1000 made-up nodes, to measure scrolling.
Item {
    id: root
    property bool entrance: true
    property string query: ""
    // "nodes": the open group's nodes; "policies": the policy groups
    property string view: "nodes"
    function scrollForProbe() { flick.start() }
    // for the probes: open what a click would
    function probe(what) {
        if (what === "subdns") subSettings.edit({ id: 1, name: "示例订阅", url: "https://example.com/sub", suggestedDns: { remote: "https://dns.example.com/dns-query", resolver: "223.5.5.5" } })
        else if (what === "sub") subDialog.open()
        else if (what.indexOf("search:") === 0) query = what.slice(7)
        else if (what === "import") { importText.text = "vless://…"; importDialog.open() }
        else if (what === "policies") { view = "policies"; Session.loadPolicies() }
        else if (what === "policyedit") { view = "policies"; policyPanel.probe("edit") }
        else if (what === "policycards") { view = "policies"; policyPanel.probe("cards") }
        else if (what === "policydrag") { view = "policies"; policyPanel.probe("drag") }
        else if (what === "policytest") { view = "policies"; Session.loadPolicies(); policyPanel.probe("test") }
        else if (what === "edit" && Session.profiles.length) editNode(Session.profiles[0].id)
        else if (what === "chain") chainEditor.create(AppInfo.mock ? [4, 2, 5] : Session.profiles.slice(0, 2).map(p => p.id))
        else if (what === "chainpick") chainEditor.create([])
        else if (what === "select") { nodes.toggleChecked(0); nodes.toggleChecked(2) }
        else if (what === "grid") Session.patch({ nodeView: "grid" })
        else if (what === "list") Session.patch({ nodeView: "list" })
        else if (what === "menu") moreMenu.openAt(root, 820, 70)
        else if (what === "tests") testMenu.openAt(root, 640, 70)
        else if (what === "add") addMenu.openAt(root, 560, 70)
        else if (what === "sort") sortMenu.openAt(root, 760, 70)
        else if (what === "picking") { root.picking = true; nodes.toggleChecked(1); nodes.toggleChecked(3) }
        else if (what === "nodemenu") { nodeMenu.id = 2; nodeMenu.name = "Hong Kong 01"; nodeMenu.host = "node2.example.net"; nodeMenu.openAt(root, 520, 200) }
        else if (what === "task") { Session.testKind = "url"; Session.testTotal = 1000; Session.testDone = 372; Session.testNames = ({ 5: "Taipei 01" }); Session.testCurrent = 5; Session.testActive = 16; Session.testGroup = ""; Session.testing = true; nodes.setBusy(5, 1); nodes.setBusy(6, 3); nodes.setBusy(7, 3) }
        else if (what === "newnode") nodeEditor.create()
        // sample nodes (documentation addresses) into the open group, for trying the list against a real core
        else if (what === "seedgroup") Api.addGroup("Sample B").catch(Session.fail)
        else if (what === "seed") Session.importNodes(["vless://11111111-2222-3333-4444-555555555555@hk01.example.net:443?security=reality&pbk=SbVKOEMjK0sIlbwg4akyBg5mL5KZwwB-ed4eEE7YnRc&sid=abcd1234&sni=www.example.com&fp=chrome&type=tcp&flow=xtls-rprx-vision#Hong%20Kong%2001",
                                                       "trojan://sample@jp01.example.net:443?type=ws&path=%2Fws&host=jp01.example.net&sni=jp01.example.net#Tokyo%2001",
                                                       "hysteria2://sample@sg01.example.net:443?sni=sg01.example.net#Singapore%2001",
                                                       "ss://YWVzLTI1Ni1nY206c2FtcGxl@us01.example.net:8388#Los%20Angeles%2001"].join("\n"))
        else if (what.indexOf("find:") === 0) { root.query = what.slice(5); search.text = root.query }
        else if (what === "editnode") nodeEditor.edit({ id: 5, groupId: 1, name: "Tokyo 01", type: "hysteria2", interface: "", outbound: { type: "hysteria2", server: "tokyo01.example.net", server_port: 443, password: "sample", obfs: { type: "salamander", password: "sample" }, tls: { enabled: true, server_name: "tokyo01.example.net", alpn: ["h3"] } } })
        else if (what === "editxhttp") nodeEditor.edit({ id: 7, groupId: 1, name: "Osaka 02", type: "vless", interface: "", outbound: { type: "vless", server: "osaka02.example.net", server_port: 443, uuid: "11111111-2222-3333-4444-555555555555", packet_encoding: "xudp", tls: { enabled: true, server_name: "cdn.example.net", utls: { enabled: true, fingerprint: "chrome" } }, transport: { type: "xhttp", host: "cdn.example.net", path: "/assets" } } })
        else if (what === "editmieru") nodeEditor.edit({ id: 8, groupId: 1, name: "Seoul 03", type: "mieru", interface: "", outbound: { type: "mieru", server: "seoul03.example.net", server_port: 2012, username: "sample", password: "sample-password", multiplexing: "high" } })
        else if (what === "editjuicity") nodeEditor.edit({ id: 9, groupId: 1, name: "Tokyo 05", type: "juicity", interface: "", outbound: { type: "juicity", server: "tokyo05.example.net", server_port: 443, uuid: "11111111-2222-3333-4444-555555555555", password: "sample-password", tls: { enabled: true, server_name: "tokyo05.example.net" } } })
        else if (what === "editwarp") nodeEditor.edit({ id: 11, groupId: 1, name: "WARP MASQUE 1218-101", type: "masque-client", interface: "", outbound: { type: "masque-client", server: "162.159.198.1", server_port: 443, cloudflare: { private_key: "c2FtcGxlLWRldmljZS1rZXk=", public_key: "c2FtcGxlLWVuZHBvaW50LWtleQ==" }, address: ["172.16.0.2/32", "2606:4700:110:8a36::1/128"], mtu: 1280 } })
        else if (what === "edittrusttunnel") nodeEditor.edit({ id: 10, groupId: 1, name: "Frankfurt 02", type: "trusttunnel", interface: "", outbound: { type: "trusttunnel", server: "frankfurt02.example.net", server_port: 443, username: "sample", password: "sample-password", upstream_protocol: "http3", tls: { enabled: true, server_name: "frankfurt02.example.net" } } })
        else if (what === "editnaive") nodeEditor.edit({ id: 6, groupId: 1, name: "Seoul 01", type: "naive", interface: "", outbound: { type: "naive", server: "seoul01.example.net", server_port: 443, username: "user", password: "sample", extra_headers: { "X-Client": "nextbox" }, tls: { enabled: true } } })
        else if (what === "unlock") { unlockDialog.sample = [{ name: "Netflix", text: I18n.t("可用") + " · US", kind: "good" }, { name: "Disney+", text: I18n.t("不可用"), kind: "bad" }, { name: "YouTube Premium", text: I18n.t("可用") + " · JP", kind: "good" }, { name: "ChatGPT", text: I18n.t("部分可用"), kind: "mid" }, { name: "Gemini", text: I18n.t("检测失败"), kind: "none" }]; unlockDialog.open() }
        else if (what === "dup") { dupDialog.sets = [{ keep: { name: "香港 01 IEPL", groupId: 1 }, drop: [{ name: "HK-01", groupId: 2 }, { name: "Hong Kong 1 (copy)", groupId: 2 }], running: true }, { keep: { name: "日本 03", groupId: 2 }, drop: [{ name: "JP 03 | Tokyo", groupId: 1 }] }]; dupDialog.open() }
        else if (what === "dead") { deadDialog.info = { count: 12, names: ["美国 01", "美国 02", "德国 01", "新加坡 05", "台湾 02"], untested: 3 }; deadDialog.gid = 1; deadDialog.open() }
        else if (what === "nic") { nicDialog.ids = [1, 2, 3]; nicDialog.list = [{ name: "以太网", addrs: ["192.168.1.20"] }, { name: "WLAN", addrs: ["192.168.31.8", "240e:3b0::1"] }]; nicDialog.nic = "WLAN"; nicDialog.open() }
        else if (what === "confirm") confirm.ask(I18n.t("删除节点「Tokyo 01」？"), I18n.t("删除后无法恢复。"), I18n.t("删除"), function () {})
    }

    readonly property bool grid: Session.settings.nodeView === "grid"
    // 0 = the list, 1 = the cards; in between while one view gives way to the other
    property real gridShown: grid ? 1 : 0
    Behavior on gridShown { NumberAnimation { duration: Motion.slow; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut } }
    readonly property var group: Session.groupList.find(g => g.id === Session.currentGroupId) || null
    // The search: a comma (also ， ; ； |) between words means any of them, a
    // space all of them. "JP,SG,TW,HK" is the nodes of four regions,
    // "香港 IEPL" the ones with both words. A word is looked for in the name,
    // the protocol, the server and the region (its code and its names, so
    // "JP" finds a node that only says 东京, or says nothing but has the flag).
    readonly property var terms: query.split(/[,，;；|]+/).map(t => t.trim().toLowerCase().split(/\s+/).filter(w => w !== "")).filter(t => t.length > 0)
    // one of several terms looked at alone (a click on its count); -1 = all of them
    property int onlyTerm: -1
    // (the list is filled again here and not when the text changes: at that moment the
    // terms are still the ones of the text before)
    onTermsChanged: { onlyTerm = -1; if (!AppInfo.mock) reload() }
    function hay(p) {
        var code = p.flag || ""
        return [p.name, p.type, (p.outbound || {}).server || "", code, code ? Places.name(code, "zh-CN") : "", code ? Places.name(code, "en") : ""].join(" ").toLowerCase()
    }
    function termMatches(term, h) { return term.every(w => h.indexOf(w) >= 0) }
    function shownProfiles() {
        if (terms.length === 0) return Session.profiles
        var use = onlyTerm >= 0 && onlyTerm < terms.length ? [terms[onlyTerm]] : terms
        return Session.profiles.filter(p => { var h = hay(p); return use.some(t => termMatches(t, h)) })
    }
    // how many nodes each term finds, for the counts beside the search summary
    readonly property var termCounts: {
        if (terms.length < 2) return []
        var hs = Session.profiles.map(hay)
        // shown as typed (the search itself does not mind the case)
        var typed = query.split(/[,，;；|]+/).map(t => t.trim().replace(/\s+/g, " ")).filter(t => t !== "")
        return terms.map((t, i) => ({ text: typed[i] || t.join(" "), count: hs.filter(h => termMatches(t, h)).length }))
    }
    onOnlyTermChanged: if (!AppInfo.mock) reload()
    function reload() { nodes.setProfiles(shownProfiles(), Session.selectedNode); nodes.setSpeeds(Object.values(Session.speeds)) }
    onQueryChanged: keepQuery()
    // What was searched for in each group stays, also when NextBox is closed
    // (a file in the data folder, not the registry), until it is cleared.
    Loader {
        id: kept
        active: Session.dataDir !== "" && !AppInfo.mock
        sourceComponent: Component {
            Settings {
                location: "file:///" + Session.dataDir.replace(/\\/g, "/") + "/ui.ini"
                category: "nodes"
                property string queries: "{}"
            }
        }
        onLoaded: root.takeQuery()
    }
    function savedQueries() { try { return kept.item ? JSON.parse(kept.item.queries) || {} : {} } catch (e) { return {} } }
    property bool taking: false
    function takeQuery() {
        taking = true
        query = savedQueries()[String(Session.currentGroupId)] || ""
        search.text = query
        taking = false
    }
    function keepQuery() {
        if (taking || !kept.item) return
        var all = savedQueries(), key = String(Session.currentGroupId)
        if (query.trim()) all[key] = query; else delete all[key]
        kept.item.queries = JSON.stringify(all)
    }
    Connections { target: Session; function onCurrentGroupIdChanged() { root.takeQuery() } }

    NodeModel {
        id: nodes
        Component.onCompleted: { if (AppInfo.mock) fill(1000); else { root.reload(); Session.loadSpeeds() } }
    }
    Connections {
        target: Session
        enabled: !AppInfo.mock
        function onProfilesChanged() { root.reload() }
        function onSelectedNodeChanged() { nodes.setSelectedId(Session.selectedNode) }
        function onNodeResult(id, latency, kind, note) { nodes.setResult(id, latency, kind, note) }
        function onNodeSpeed(id, speed) { nodes.setSpeed(id, speed) }
        function onNodeBusy(id, busy) { nodes.setBusy(id, busy) }
        function onSpeedsLoaded() { nodes.setSpeeds(Object.values(Session.speeds)) }
        function onNodeUnlock(id) { nodeMenu.rev++ }
    }

    // ------------------------------------------------------------ groups
    // what the open subscription says about its traffic (the card at the lower left)
    // (the card shows the last figures while it fades away: usageShown)
    property var usageKept: null
    onUsageChanged: if (usage) usageKept = usage
    readonly property var usageShown: usage || usageKept
    readonly property var usage: {
        var g = AppInfo.mock ? { usage: { upload: 4.7e9, download: 40e9, total: 200e9, expire: 1804896000 }, updatedAt: 1, usageAt: 0 } : group
        var u = g ? g.usage : null
        if (!u || (!u.total && !u.upload && !u.download && !u.expire)) return null
        var used = (u.upload || 0) + (u.download || 0)
        return { used: used, total: u.total || 0, percent: u.total > 0 ? Math.min(100, used / u.total * 100) : 0,
                 expire: u.expire > 0 ? Qt.formatDate(new Date(u.expire * 1000), "yyyy/M/d") : "",
                 // the subscription stopped sending it: the figures are from an older update
                 stale: (g.usageAt || 0) > 0 && (g.updatedAt || 0) - g.usageAt > 3600 ? Session.ago(g.usageAt) : "" }
    }
    Rectangle {
        id: side
        width: Theme.sideWidth
        height: parent.height
        color: Theme.panel
        Rectangle { anchors.right: parent.right; width: 1; height: parent.height; color: Theme.cardBorder }

        NextboxText { id: sideTitle; x: 20; y: 18; text: I18n.t("分组"); color: Theme.text3; font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold }
        ListView {
            acceptedButtons: Qt.NoButton     // the wheel, the touchpad and the bar scroll; a press and drag with the mouse does not
            ScrollBar.vertical: NextboxScrollBar {}
            id: groupView
            anchors { left: parent.left; right: parent.right; top: sideTitle.bottom; topMargin: 8; leftMargin: 16; rightMargin: 16 }
            // as tall as its groups, as long as 分组代理, the traffic card and the buttons below keep their room
            height: Math.min(contentHeight, Math.max(38, side.height - y - policyEntry.height - (usageCard.visible ? usageCard.height + 12 : 0) - sideButtons.height - 44))
            clip: true
            spacing: 2
            boundsBehavior: Flickable.StopAtBounds
            model: AppInfo.mock ? [{ id: 1, name: I18n.t("示例订阅"), url: "x", updatedAt: 0 }, { id: 2, name: I18n.t("手动添加"), url: "" }] : Session.groupList
            Rectangle {
                readonly property bool on: root.groupFrom >= 0 && root.groupTo >= 0
                opacity: on ? 1 : 0
                visible: opacity > 0
                Behavior on opacity { NumberAnimation { duration: Motion.fast } }
                parent: groupView.contentItem
                z: 5
                y: Math.max(0, root.groupTo) * 40 - 2
                // it glides from one gap to the next while a group is dragged, and is simply there when one is taken up
                Behavior on y { enabled: opacity === 1; NumberAnimation { duration: Motion.fast; easing.type: Easing.OutCubic } }
                width: groupView.width; height: 2; radius: 1
                color: Theme.accent
            }
            delegate: Item {
                id: group
                required property var modelData
                readonly property bool active: root.view === "nodes" && (AppInfo.mock ? modelData.id === 1 : modelData.id === Session.currentGroupId)
                width: groupView.width
                height: 38
                required property int index
                HoverHandler { id: groupHover }
                TapHandler { onTapped: { root.view = "nodes"; root.stopPicking(); Session.openGroup(group.modelData.id) } }
                DragHandler {
                    target: null
                    xAxis.enabled: false
                    enabled: !AppInfo.mock && Session.groupList.length > 1
                    onActiveChanged: { if (active) root.groupFrom = group.index; else root.dropGroup() }
                    onCentroidChanged: if (active) {
                        var y = group.mapToItem(groupView.contentItem, 0, centroid.position.y).y
                        root.groupTo = Math.max(0, Math.min(Session.groupList.length, Math.round(y / (group.height + groupView.spacing))))
                    }
                }
                opacity: root.groupFrom === index ? 0.5 : 1
                Behavior on opacity { NumberAnimation { duration: Motion.fast } }
                TapHandler {
                    acceptedButtons: Qt.RightButton
                    onTapped: ev => { groupMenu.target = group.modelData; groupMenu.openAt(group, ev.position.x, ev.position.y) }
                }
                NextboxTint { radius: Theme.radiusSm; color: Theme.hover; shown: groupHover.hovered && !group.active }
                NextboxTint { radius: Theme.radiusSm; color: Theme.accentSoft; shown: group.active }
                Mark { shown: group.active }
                NextboxIcon { id: gi; x: 12; anchors.verticalCenter: parent.verticalCenter; name: group.modelData.url ? "rss" : "folder"; size: 16; color: group.active ? Theme.accent : Theme.text2; Behavior on color { ColorAnimation { duration: Motion.fast } } }
                NextboxText {
                    anchors { left: gi.right; leftMargin: 10; right: tail.left; rightMargin: 6; verticalCenter: parent.verticalCenter }
                    text: AppInfo.mock ? group.modelData.name : Session.groupName(group.modelData)
                    color: group.active ? Theme.accent : Theme.text2
                    font.weight: group.active ? Theme.semiBold : Font.Medium
                    Behavior on color { ColorAnimation { duration: Motion.fast } }
                }
                // what its last update left out, then how many nodes it has
                Row {
                    id: tail
                    anchors { right: parent.right; rightMargin: 10; verticalCenter: parent.verticalCenter }
                    spacing: 6
                    NextboxBadge {
                        visible: !!group.modelData.skipped
                        tone: "mid"
                        text: group.modelData.skipped ? I18n.tf("{0} 个未导入", group.modelData.skipped.count) : ""
                        Accessible.role: Accessible.Button; Accessible.name: text
                        Accessible.description: I18n.tf("上次更新有 {0} 个节点没有导入，点击查看原因", group.modelData.skipped ? group.modelData.skipped.count : 0)
                        HoverHandler { cursorShape: Qt.PointingHandCursor }
                        TapHandler { onTapped: Session.showSkipped(group.modelData.skipped) }
                    }
                    NextboxText { anchors.verticalCenter: parent.verticalCenter; text: group.active ? Session.profiles.length || nodes.count : ""; color: Theme.text3; font.pixelSize: Theme.fsFaint }
                }
            }
        }
        // 分组代理, under the groups
        Item {
            id: policyEntry
            anchors { left: parent.left; right: parent.right; top: groupView.bottom; topMargin: 6; leftMargin: 16; rightMargin: 16 }
            height: 70
            readonly property bool active: root.view === "policies"
            NextboxText { x: 4; y: 8; text: I18n.t("分组代理"); color: Theme.text3; font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold }
            Item {
                y: 32; width: parent.width; height: 38
                HoverHandler { id: policyHover }
                TapHandler { onTapped: { root.view = "policies"; Session.loadPolicies() } }
                NextboxTint { radius: Theme.radiusSm; color: Theme.hover; shown: policyHover.hovered && !policyEntry.active }
                NextboxTint { radius: Theme.radiusSm; color: Theme.accentSoft; shown: policyEntry.active }
                Mark { shown: policyEntry.active }
                NextboxIcon { id: pi; x: 12; anchors.verticalCenter: parent.verticalCenter; name: "layers"; size: 16; color: policyEntry.active ? Theme.accent : Theme.text2; Behavior on color { ColorAnimation { duration: Motion.fast } } }
                NextboxText { anchors { left: pi.right; leftMargin: 10; verticalCenter: parent.verticalCenter } text: I18n.t("分组代理"); color: policyEntry.active ? Theme.accent : Theme.text2; font.weight: policyEntry.active ? Theme.semiBold : Font.Medium; Behavior on color { ColorAnimation { duration: Motion.fast } } }
                // the connection uses a policy group
                Rectangle { visible: Session.selectedPolicy !== 0; anchors { right: pcount.left; rightMargin: 8; verticalCenter: parent.verticalCenter } width: 7; height: 7; radius: 4; color: Theme.good; Accessible.name: I18n.t("正在使用") }
                NextboxText { id: pcount; anchors { right: parent.right; rightMargin: 12; verticalCenter: parent.verticalCenter } text: Session.policyCount || ""; color: Theme.text3; font.pixelSize: Theme.fsFaint }
            }
        }
        // the traffic of the open subscription
        Rectangle {
            id: usageCard
            opacity: !!root.usage && root.view === "nodes" ? 1 : 0
            visible: opacity > 0
            Behavior on opacity { NumberAnimation { duration: !!root.usage && root.view === "nodes" ? Motion.appear : Motion.leave } }
            anchors { left: parent.left; right: parent.right; bottom: sideButtons.top; bottomMargin: 12; leftMargin: 16; rightMargin: 16 }
            height: usageCol.height + 24
            radius: Theme.radius
            color: Theme.card
            border.width: 1
            border.color: Theme.cardBorder
            Column {
                id: usageCol
                x: 12; y: 12
                width: parent.width - 24
                spacing: 7
                Item {
                    width: parent.width; height: 18
                    NextboxText { anchors.verticalCenter: parent.verticalCenter; text: I18n.t("已用流量"); color: Theme.text3; font.pixelSize: Theme.fsSmall }
                    Row {
                        anchors { right: parent.right; verticalCenter: parent.verticalCenter }
                        spacing: 5
                        NextboxText { text: root.usageShown ? Format.bytes(root.usageShown.used) : ""; font.weight: Font.Bold }
                        NextboxText { anchors.baseline: parent.children[0].baseline; text: root.usageShown ? "/ " + (root.usageShown.total ? Format.bytes(root.usageShown.total) : "∞") : ""; color: Theme.text3; font.pixelSize: Theme.fsSmall }
                    }
                }
                Rectangle {
                    width: parent.width; height: 5; radius: 3; color: Theme.fill
                    Rectangle { width: Math.max(root.usageShown && root.usageShown.percent > 0 ? 5 : 0, parent.width * (root.usageShown ? root.usageShown.percent : 0) / 100); height: parent.height; radius: 3; color: Theme.accent; Behavior on width { enabled: usageCard.opacity === 1; NumberAnimation { duration: Motion.slow; easing.type: Easing.OutCubic } } }
                }
                NextboxText { visible: !!root.usageShown && root.usageShown.expire !== ""; text: root.usageShown ? I18n.tf("到期：{0}", root.usageShown.expire) : ""; color: Theme.text3; font.pixelSize: Theme.fsSmall }
                NextboxText { visible: !!root.usageShown && root.usageShown.stale !== ""; width: parent.width; text: root.usageShown ? I18n.tf("流量信息来自 {0}", root.usageShown.stale) : ""; color: Theme.text3; font.pixelSize: Theme.fsFaint }
            }
        }
        // side by side, each half the width; one above the other when the
        // labels need more than that (in English they do)
        Item {
            id: sideButtons
            anchors { left: parent.left; right: parent.right; bottom: parent.bottom; margins: 16 }
            readonly property bool stacked: Math.max(newGroup.implicitWidth, addSub.implicitWidth) > (width - 8) / 2
            height: stacked ? newGroup.height + 8 + addSub.height : newGroup.height
            NextboxButton { id: newGroup; width: sideButtons.stacked ? parent.width : (parent.width - 8) / 2; icon: "plus"; text: I18n.t("新建分组"); onClicked: { groupName.text = ""; groupUrl.text = ""; groupUA.text = ""; groupDialog.rename = null; groupDialog.open(); groupName.input.forceActiveFocus() } }
            NextboxButton { id: addSub; x: sideButtons.stacked ? 0 : newGroup.width + 8; y: sideButtons.stacked ? newGroup.height + 8 : 0; width: newGroup.width; kind: "primary"; icon: "rss"; text: I18n.t("添加订阅"); onClicked: { subName.text = ""; subUrl.text = ""; subDialog.open(); subUrl.input.forceActiveFocus() } }
        }
    }

    NextboxMenu {
        id: groupMenu
        property var target: null
        readonly property bool sub: !!(target && target.url)
        items: (sub ? [{ label: I18n.t("更新订阅"), icon: "refresh", run: () => root.updateGroup(groupMenu.target) }] : []).concat([
            { label: I18n.t("编辑分组"), icon: "edit", disabled: !target || !!target.default, run: () => root.editGroup(groupMenu.target) }
        ]).concat(sub ? [{ label: I18n.t("复制订阅链接"), icon: "link", run: () => { AppInfo.setClipboardText(groupMenu.target.url); Session.notice(I18n.t("已复制"), "success") } }] : []).concat([
            { label: I18n.t("上移"), icon: "up", run: () => root.moveGroup(groupMenu.target, -1) },
            { label: I18n.t("下移"), icon: "down", run: () => root.moveGroup(groupMenu.target, 1) },
            { separator: true },
            { label: I18n.t("删除失效节点"), icon: "trash", danger: true, run: () => deadDialog.ask(groupMenu.target.id) },
            { label: I18n.t("删除分组"), icon: "trash", danger: true, disabled: !target || !!target.default, run: () => root.deleteGroup(groupMenu.target) }
        ])
    }
    function editGroup(g) {
        if (g.url) { subSettings.edit(g); return }
        groupDialog.rename = g
        groupName.text = g.name
        groupUrl.text = g.url || ""
        groupUA.text = g.userAgent || ""
        groupDialog.open()
        groupName.input.forceActiveFocus()
    }
    function moveGroup(g, by) {
        var ids = Session.groupList.map(x => x.id), i = ids.indexOf(g.id), j = i + by
        if (i < 0 || j < 0 || j >= ids.length) return
        ids[i] = ids[j]; ids[j] = g.id
        Api.reorderGroups(ids).catch(Session.fail)
    }
    // a group dragged to another place
    property int groupFrom: -1
    property int groupTo: -1
    function dropGroup() {
        var from = groupFrom, to = groupTo
        groupFrom = -1; groupTo = -1
        if (from < 0 || to < 0 || to === from || to === from + 1) return
        var ids = Session.groupList.map(g => g.id), moved = ids.splice(from, 1)[0]
        ids.splice(to > from ? to - 1 : to, 0, moved)
        Api.reorderGroups(ids).catch(Session.fail)
    }
    // ---- A row of the list, or a card, dragged to another place. It is lifted
    // out (a picture of it follows the pointer), the others step aside as it
    // passes, and the tinted gap is where it lands. Not while searching,
    // choosing or sorted by a column: the list is then not the group's own order.
    readonly property bool canDrag: !root.query && !root.picked && !root.sortBy && nodes.count > 1 && root.view === "nodes"
    readonly property int rowHeight: 46
    property int dragFrom: -1       // the row lifted
    property int dragAt: -1         // the row it would become
    property bool dragGrid: false   // lifted from the cards, not from the list
    property real dragX: 0          // the lifted picture's corner, in its view
    property real dragY: 0
    property real grabX: 0          // where in the row the pointer holds it
    property real grabY: 0
    property real pointerX: 0
    property real pointerY: 0
    property bool lifting: false    // its picture is being taken
    property bool justLifted: false // the press that lifted a row does not also choose it
    property var dragShot: null
    readonly property var dragView: dragGrid ? cards : list
    // where the gap is, in the view's content
    readonly property point dragSlot: dragAt < 0 ? Qt.point(0, 0)
        : dragGrid ? Qt.point((dragAt % cards.columns) * cards.cellWidth, Math.floor(dragAt / cards.columns) * cards.cellHeight) : Qt.point(0, dragAt * rowHeight)
    function lift(grid, x, y) {
        if (!canDrag || dragFrom >= 0 || lifting) return
        var view = grid ? cards : list
        var i = view.indexAt(x + view.contentX, y + view.contentY), it = i >= 0 ? view.itemAtIndex(i) : null
        if (!it) return
        var at = it.mapToItem(view, 0, 0)
        dragGrid = grid
        grabX = x - at.x; grabY = y - at.y
        pointerX = x; pointerY = y
        lifting = true; justLifted = true
        var ok = it.shot.grabToImage(function (r) {
            if (!root.lifting) return                  // let go before the picture was there
            root.lifting = false
            if (i >= nodes.count) return               // the list changed meanwhile
            root.dragShot = r
            root.dragFrom = i; root.dragAt = i
            root.place()
        })
        if (!ok) lifting = false
    }
    function dragTo(x, y) { pointerX = x; pointerY = y; if (dragFrom >= 0 && !landing.running) place() }
    function place() {
        var view = dragView, n = nodes.count
        if (dragGrid) {
            dragX = Math.max(0, Math.min(view.width - view.cellWidth, pointerX - grabX))
            dragY = Math.max(0, Math.min(view.height - view.cellHeight, pointerY - grabY))
            var col = Math.max(0, Math.min(view.columns - 1, Math.round(dragX / view.cellWidth)))
            var line = Math.max(0, Math.round((dragY + view.contentY) / view.cellHeight))
            dragAt = Math.max(0, Math.min(n - 1, line * view.columns + col))
        } else {
            dragX = 0
            dragY = Math.max(0, Math.min(view.height - rowHeight, pointerY - grabY))
            dragAt = Math.max(0, Math.min(n - 1, Math.round((dragY + view.contentY) / rowHeight)))
        }
    }
    // let go: the picture settles into the gap, then the list is the new order
    function dropRow() {
        if (lifting) { lifting = false; justLifted = false; return }
        if (dragFrom < 0 || landing.running) return
        landing.toX = dragSlot.x - dragView.contentX; landing.toY = dragSlot.y - dragView.contentY
        landing.restart()
    }
    function landed() {
        var from = dragFrom, at = dragAt
        dragFrom = -1; dragAt = -1; dragShot = null; justLifted = false
        if (from < 0 || at < 0 || at === from || from >= nodes.count || at >= nodes.count) return
        var ids = []
        for (var i = 0; i < nodes.count; i++) ids.push(nodes.idAt(i))
        ids.splice(at, 0, ids.splice(from, 1)[0])
        nodes.move(from, at)     // shown at once; the core's list follows and says the same
        if (!AppInfo.mock) Api.reorderProfiles(Session.currentGroupId, ids).catch(Session.fail)
    }
    ParallelAnimation {
        id: landing
        property real toX: 0
        property real toY: 0
        NumberAnimation { target: root; property: "dragX"; to: landing.toX; duration: Motion.fast; easing.type: Easing.OutCubic }
        NumberAnimation { target: root; property: "dragY"; to: landing.toY; duration: Motion.fast; easing.type: Easing.OutCubic }
        onFinished: root.landed()
    }
    // near the upper or lower edge the view scrolls under the lifted row
    Timer {
        interval: 16; repeat: true
        running: root.dragFrom >= 0 && !landing.running
        onTriggered: {
            var view = root.dragView, edge = 34, h = root.dragGrid ? view.cellHeight : root.rowHeight
            var above = root.dragY, below = view.height - (root.dragY + h)
            var by = above < edge ? -(edge - above) / 3 : below < edge ? (edge - below) / 3 : 0
            if (!by) return
            var y = Math.max(0, Math.min(Math.max(0, view.contentHeight - view.height), view.contentY + by))
            if (y !== view.contentY) { view.contentY = y; root.place() }
        }
    }
    // A press that stays lifts the row under it; a drag lifts it at once. One
    // pair of these per view (the rows come and go as the view scrolls, so the
    // drag cannot belong to one of them).
    component Lift: Item {
        id: liftBox
        property Item view
        property bool can: true
        signal lifted(real x, real y)   // where, in the view
        signal moved(real x, real y)
        signal dropped()
        TapHandler {
            enabled: liftBox.can
            longPressThreshold: 0.2
            onLongPressed: { var p = liftBox.mapToItem(liftBox.view, point.position.x, point.position.y); liftBox.lifted(p.x, p.y) }
            onPressedChanged: if (!pressed && !lifter.active) liftBox.dropped()
        }
        DragHandler {
            id: lifter
            target: null
            enabled: liftBox.can
            dragThreshold: 5
            onActiveChanged: {
                if (!active) { liftBox.dropped(); return }
                var p = liftBox.mapToItem(liftBox.view, centroid.pressPosition.x, centroid.pressPosition.y)
                liftBox.lifted(p.x, p.y)
            }
            onCentroidChanged: if (active) { var p = liftBox.mapToItem(liftBox.view, centroid.position.x, centroid.position.y); liftBox.moved(p.x, p.y) }
        }
    }
    // (The tints of the rows and cards, of the node in use, a ticked one and
    // the one under the pointer, are NextboxTint: layers that only fade.)
    // the bar at the left of the open entry of the side list: it grows out of its middle
    component Mark: Rectangle {
        property bool shown: false
        y: 10; width: 3; height: 18; radius: 2
        color: Theme.accent
        opacity: shown ? 1 : 0
        scale: shown ? 1 : 0.4
        visible: opacity > 0
        Behavior on opacity { NumberAnimation { duration: Motion.fast } }
        Behavior on scale { NumberAnimation { duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut } }
    }
    // the picture of a lifted row or card, framed and with a shadow: it floats over the view
    component Lifted: Item {
        id: liftedBox
        property var shot: null
        property real inset: 0      // how far the frame stands inside the picture's sides
        NextboxGlass { anchors.fill: parent; radius: Theme.radiusSm + 2; shadowBlur: 26; shadowY: 9; tint: 1 }
        Rectangle { anchors.fill: parent; radius: Theme.radiusSm + 2; color: Theme.cardSolid; border.width: 1.5; border.color: Theme.accent }
        Item {
            anchors { fill: parent; margins: 1.5 }
            clip: true
            Image { x: -liftedBox.inset - 1.5; y: -1.5; source: liftedBox.shot ? liftedBox.shot.url : ""; width: liftedBox.width + 2 * liftedBox.inset; height: liftedBox.height; cache: false }
        }
    }
    // Deleting nodes that chain proxies pass through breaks those: said first.
    function askDelete(ids, question, more, run) {
        var ask = function (warn) { confirm.ask(question, [more, warn].filter(x => x).join("\n\n"), I18n.t("删除"), run) }
        if (AppInfo.mock || !ids.length) { ask(""); return }
        Api.chainsUsing(ids).then(function (names) {
            if (!names || !names.length) { ask(""); return }
            var list = names.slice(0, 5).join("、") + (names.length > 5 ? I18n.t(" 等") : "")
            ask(ids.length === 1 ? I18n.tf("⚠ 它是 {0} 个链式代理的成员：{1}。删除后这些链式代理会失效。", names.length, list)
                                 : I18n.tf("⚠ 其中有节点是 {0} 个链式代理的成员：{1}。删除后这些链式代理会失效。", names.length, list))
        }, function () { ask("") })
    }
    function deleteGroup(g) {
        var go = ids => askDelete(ids, I18n.t("删除分组「") + Session.groupName(g) + "」？", I18n.t("分组里的节点会一起删除，无法恢复。"), () => Api.deleteGroup(g.id))
        if (AppInfo.mock) go([]); else Api.getProfiles(g.id).then(list => go(list.map(p => p.id)), function () { go([]) })
    }
    function pickFiles() {
        var files = AppInfo.pickFiles(I18n.t("从文件导入…"), I18n.t("节点与配置") + " (*.txt *.yaml *.yml *.json *.conf)|*.txt;*.yaml;*.yml;*.json;*.conf|" + I18n.t("所有文件") + " (*.*)|*.*", true)
        if (files.length) Session.importFiles(files)
    }
    function updateGroup(g) {
        Session.notice(I18n.t("正在更新订阅「") + Session.groupName(g) + "」…", "info")
        Session.tracked(Api.updateSubscription(g.id)).then(m => Session.notice(m, "success"), Session.fail)
    }

    // (the nodes and the policy groups give way to each other: the one goes, then the other comes)
    NextboxReveal {
        along: ""; slide: 8; grow: Motion.arrive; wait: Motion.handover
        shown: root.view === "policies"
        anchors { left: side.right; right: parent.right; top: parent.top; bottom: parent.bottom; leftMargin: 20; rightMargin: 10; topMargin: 18; bottomMargin: 8 }
        PolicyPanel { id: policyPanel; anchors.fill: parent }
    }

    // ------------------------------------------------------------ nodes
    // Several nodes are being chosen (多选节点, or a Ctrl / Shift click): the
    // toolbar then acts on the chosen ones and a click ticks a row.
    property bool picking: false
    readonly property bool picked: picking || nodes.checkedCount > 0
    function stopPicking() { picking = false; nodes.clearChecked() }
    readonly property bool testing: Session.testing || Session.speedTesting
    readonly property var speedLimits: ({ secs: Session.settings.speedTestSeconds || 10, mb: Session.settings.speedTestMb || 100 })
    // ---- sorting: by a column, a click on the same again turns it round
    readonly property var sortKeys: [{ key: "name", label: I18n.t("名称") }, { key: "type", label: I18n.t("协议") }, { key: "latency", label: I18n.t("延迟") }, { key: "region", label: I18n.t("地区") }, { key: "speed", label: I18n.t("下载速度") }]
    readonly property string sortBy: group && group.sortDir ? group.sortBy || "" : ""
    readonly property string sortDir: group ? group.sortDir || "" : ""
    readonly property var activeSort: sortKeys.find(k => k.key === sortBy) || null
    function sortIcon(dir) { return dir === "asc" ? "sort-asc" : dir === "desc" ? "sort-desc" : "sort" }
    function chooseSort(key) {
        if (AppInfo.mock || !group) return
        var off = sortBy === key
        Api.sortGroup(group.id, off ? "" : key, off ? "" : key === "speed" ? "desc" : "asc").catch(Session.fail)
    }
    function flipSort() { if (!AppInfo.mock && group && sortBy) Api.sortGroup(group.id, sortBy, sortDir === "asc" ? "desc" : "asc").catch(Session.fail) }
    function headerSort(key) { if (sortBy === key) flipSort(); else chooseSort(key) }
    // ---- tests
    function testAll() { if (AppInfo.mock) nodes.retest(); else Session.testNodes(root.shownProfiles().filter(p => !p.info).map(p => p.id), root.terms.length === 0) }   // what a search shows is not the whole group
    function testSpeed(ids) { if (ids.length) Api.testSpeed(ids).catch(Session.fail) }
    function speedTestable(list) { return list.filter(p => !p.info && p.special !== 3).map(p => p.id) }
    function chosen() { return nodes.checkedIds() }
    function chosenProfiles() { var ids = chosen(); return Session.profiles.filter(p => ids.indexOf(p.id) >= 0) }
    // protocols over UDP, chains and nodes reached through another one cannot be measured by a TCP handshake
    function urlOnly(p) {
        var ob = p.outbound || {}
        return ["hysteria", "hysteria2", "tuic", "wireguard", "masque-client", "chain"].indexOf(p.type) >= 0 || (p.type === "naive" && ob.quic === true) || !!ob.nextbox_via || (ob.transport && ob.transport.type === "quic") || Session.overUDP(p.type, ob)
    }
    function testOne(id, other) {
        if (AppInfo.mock) return
        if (Session.testing) { Session.notice(I18n.t("正在测试，请稍候"), "error"); return }
        var p = Session.profiles.find(x => x.id === id)
        if (!p) return
        var mode = Session.settings.testMode || "url"
        if (urlOnly(p)) mode = "url"; else if (other) mode = mode === "tcp" ? "url" : "tcp"
        Api.testLatency([id], mode, "").catch(Session.fail)
    }
    function boltTitle(id) {
        var p = Session.profiles.find(x => x.id === id)
        if (p && urlOnly(p)) return p.type === "chain" ? I18n.t("URL 测试（链式代理要测整条链路）") : I18n.t("URL 测延迟（基于 UDP 的协议无法用 TCP 测试）")
        return (Session.settings.testMode || "url") === "tcp" ? I18n.t("TCP 测延迟：只测服务器端口能否连上。按住 Shift 点击改用 URL 测延迟") : I18n.t("URL 测延迟：经节点请求测试地址。按住 Shift 点击改用 TCP 测延迟")
    }
    function clearResults(ids, latency, speed) { if (ids.length) Api.clearResults(ids, latency, speed).catch(Session.fail) }
    readonly property string testNote: {
        var s = Session.settings, sec = Math.round((s.testTimeout || 5000) / 100) / 10
        if (Session.testKind === "tcp") return I18n.tf("直连节点服务器 · 超时 {0} 秒 · 并发 {1}", sec, s.testConcurrency || 1)
        var host = String(s.testUrl || "").replace(/^[a-z]+:\/\//i, "").split("/")[0]
        return I18n.tf("测试地址 {0} · 超时 {1} 秒 · 并发 {2}", host, sec, s.testConcurrency || 1)
    }
    // ---- one node
    function usable(special) { return special !== 2 && special !== 3 }
    function selectRow(id, special, name) {
        if (special === 2) { Session.notice(I18n.tf("“{0}”是订阅里的信息条目，不是节点", name), "error"); return false }
        if (special === 3) { Session.notice(I18n.tf("链式代理“{0}”有一跳已不存在，请编辑后再使用", name), "error"); return false }
        if (id !== Session.selectedNode || Session.selectedPolicy !== 0) Session.selectNode(id)
        return true
    }
    function selectAndConnect(id, special, name) {
        if (picked || !selectRow(id, special, name)) return
        if (!Session.running && !Session.busy) Session.toggle()
    }
    property double copiedId: 0
    Timer { id: copiedBack; interval: 1500; onTriggered: root.copiedId = 0 }
    function copyServer(id, host) {
        if (!host) return
        AppInfo.setClipboardText(host)
        copiedId = id
        copiedBack.restart()
        Session.notice(I18n.tf("已复制 {0}", host), "success")
    }
    function newNode() { nodeEditor.create() }
    function newChain() { chainEditor.create([]) }
    function addWarp() {
        Session.notice(I18n.t("正在向 Cloudflare 注册 WARP 设备…"), "info")
        Api.addWarp().then(p => Session.notice(I18n.tf("已生成 WARP 节点：{0}", p.name), "success"), Session.fail)
    }
    // the same device twice: over HTTP/3, and over HTTP/2 for networks without UDP
    function addWarpMasque() {
        Session.notice(I18n.t("正在向 Cloudflare 注册 WARP 设备…"), "info")
        Api.addWarpMASQUE().then(p => Session.notice(I18n.tf("已生成 WARP MASQUE 节点：{0} 及其 HTTP/2 版本", p.name), "success"), Session.fail)
    }
    function deleteChosen(ids) {
        askDelete(ids, I18n.t("删除节点"), I18n.tf("要删除选中的 {0} 个节点吗？", ids.length), () => { root.stopPicking(); return Api.deleteProfiles(ids) })
    }
    function startPicking() { picking = true }
    Shortcut { sequence: "Esc"; enabled: root.visible && root.picked && root.view === "nodes"; onActivated: root.stopPicking() }

    NextboxMenu {
        id: addMenu
        items: [
            { label: I18n.t("从剪贴板导入"), hint: "Ctrl+V", icon: "clipboard", run: () => { importText.text = AppInfo.clipboardText(); importDialog.open() } },
            { label: I18n.t("从文件导入…"), icon: "upload", run: () => root.pickFiles() },
            { separator: true },
            { label: I18n.t("新建节点"), hint: I18n.t("手动填写一个节点"), icon: "edit", run: () => root.newNode() },
            { label: I18n.t("新建链式代理"), hint: I18n.t("让流量依次经过多个节点"), icon: "route", run: () => root.newChain() },
            { separator: true },
            { label: I18n.t("生成 WARP 节点"), hint: I18n.t("Cloudflare 免费的 WireGuard 落地节点"), icon: "cloud", run: () => root.addWarp() },
            { label: I18n.t("生成 WARP 节点（MASQUE）"), hint: I18n.t("同一台设备的 HTTP/3 与 HTTP/2 两个节点"), icon: "cloud", run: () => root.addWarpMasque() }
        ]
    }
    NextboxMenu {
        id: testMenu
        readonly property string latencyHint: I18n.tf("当前设置 {0} 请求", (Session.settings.testMode || "url") === "tcp" ? "TCP" : "URL")
        readonly property string speedHint: I18n.tf("当前设置 {0} 秒 / {1} MB", root.speedLimits.secs, root.speedLimits.mb)
        items: (root.picked ? [
            { label: I18n.t("测选中节点的延迟"), hint: latencyHint, icon: "zap", disabled: root.testing, run: () => Session.testNodes(root.chosen(), false) },
            { label: I18n.t("测选中节点的下载速度"), hint: speedHint, icon: "download", disabled: root.testing, run: () => root.testSpeed(root.speedTestable(root.chosenProfiles())) },
            { label: I18n.t("检测选中节点的解锁"), hint: I18n.t("Netflix、ChatGPT 等能不能用"), icon: "globe", disabled: root.testing, run: () => Api.checkUnlock(root.chosen()).catch(Session.fail) },
            { separator: true },
            { label: I18n.t("清除选中节点的延迟结果"), icon: "eraser", disabled: root.testing, run: () => root.clearResults(root.chosen(), true, false) },
            { label: I18n.t("清除选中节点的测速结果"), icon: "eraser", disabled: root.testing, run: () => root.clearResults(root.chosen(), false, true) }
        ] : [
            { label: I18n.t("测延迟"), hint: latencyHint, icon: "zap", disabled: root.testing, run: () => root.testAll() },
            { label: I18n.t("测下载速度"), hint: speedHint, icon: "download", disabled: root.testing, run: () => root.testSpeed(root.speedTestable(root.shownProfiles())) },
            { label: I18n.t("检测解锁"), hint: I18n.t("Netflix、ChatGPT 等能不能用"), icon: "globe", disabled: root.testing, run: () => Api.checkUnlock(root.shownProfiles().filter(p => !p.info).map(p => p.id)).catch(Session.fail) },
            { separator: true },
            { label: I18n.t("清除延迟结果"), hint: I18n.t("清除当前分组的延迟结果"), icon: "eraser", disabled: root.testing, run: () => root.clearResults(Session.profiles.map(p => p.id), true, false) },
            { label: I18n.t("清除测速结果"), hint: I18n.t("清除当前分组的测速结果"), icon: "eraser", disabled: root.testing, run: () => root.clearResults(Session.profiles.map(p => p.id), false, true) }
        ]).concat([{ separator: true }, { label: I18n.t("测试设置…"), icon: "settings", run: () => { Session.settingsSection = "test"; Session.goPage("settings") } }])
    }
    NextboxMenu {
        id: sortMenu
        items: root.sortKeys.map(k => ({ label: k.label, icon: root.sortBy === k.key ? "check" : "sort", hint: root.sortBy === k.key ? I18n.t("再点一次关闭排序") : "", run: () => root.chooseSort(k.key) }))
    }
    NextboxMenu {
        id: moreMenu
        items: [
            { label: I18n.t("多选节点"), icon: "check", disabled: nodes.count === 0, run: () => root.startPicking() },
            { label: I18n.t("编辑分组"), icon: "edit", disabled: !root.group || !!root.group.default, run: () => root.editGroup(root.group) },
            { label: I18n.t("从文件导入…"), icon: "upload", run: () => root.pickFiles() },
            { label: I18n.t("复制全部节点的链接"), icon: "link", disabled: nodes.count === 0, run: () => root.copyLinks(Session.profiles.map(p => p.id)) },
            { separator: true },
            { label: I18n.t("删除重复节点"), icon: "trash", danger: true, run: () => dupDialog.ask() },
            { label: I18n.t("删除失效节点"), icon: "trash", danger: true, run: () => deadDialog.ask(Session.currentGroupId) },
            { label: I18n.t("删除分组"), icon: "trash", danger: true, disabled: !root.group || !!root.group.default, run: () => root.deleteGroup(root.group) }
        ]
    }

    // what a node's test gave: how it was measured, the figure, and the download speed below it
    component Result: Column {
        id: result
        property int latency
        property string kind
        property string note
        property double speed
        property int busy
        property bool wide: false          // on a card: one line
        property bool showLatency: true
        property bool showSpeed: true
        // a failed download test: why, in a word, and the whole message for the tip
        property string why: ""
        property string whyFull: ""
        // off while the view hands the row to another node
        property bool live: true
        spacing: 1
        Row {
            visible: showLatency
            spacing: 5
            Rectangle {
                visible: latency !== 0 && kind !== "" && busy !== 1 && busy !== 3
                anchors.verticalCenter: parent.verticalCenter
                width: kindText.implicitWidth + 8; height: 14; radius: 4
                color: Theme.hover
                Accessible.name: kind === "TCP" ? I18n.t("TCP 测延迟：只说明服务器端口能连上") : I18n.t("URL 测延迟：通过节点访问测试地址")
                NextboxText { id: kindText; anchors.centerIn: parent; text: kind; color: Theme.text3; font.pixelSize: 9; font.weight: Font.Bold; font.family: Theme.mono }
            }
            NextboxSwapText {
                live: result.live
                value: busy === 1 ? I18n.t("测试中") : busy === 3 ? I18n.t("等待中") : latency > 0 ? latency + " ms" : latency < 0 ? (note === I18n.t("解析失败") ? note : I18n.t("超时")) : I18n.t("未测试")
                tone: busy === 1 ? Theme.accent : busy === 3 ? Theme.text3 : Theme.latencyColor(latency)
                font.family: Theme.monoFor(text); font.pixelSize: Theme.fsSmall; font.weight: latency !== 0 && busy !== 3 ? Font.Bold : Font.Normal
            }
        }
        NextboxSwapText {
            live: result.live
            visible: showSpeed && value !== ""
            value: busy === 4 ? I18n.t("等待中") : busy === 2 && speed <= 0 ? I18n.t("测速中") : speed > 0 ? (showLatency ? "↓ " : "") + Format.speed(speed) : speed < 0 ? (why !== "" ? why : I18n.t("失败")) : showLatency ? "" : "—"
            tone: busy === 2 ? Theme.accent : speed < 0 ? Theme.bad : busy === 4 ? Theme.text3 : Theme.text2
            font.family: Theme.monoFor(text); font.pixelSize: showLatency ? Theme.fsFaint : Theme.fsSmall; font.weight: speed > 0 ? Theme.semiBold : Font.Medium
            HoverHandler { id: whyHover; enabled: speed < 0 && whyFull !== "" }
            NextboxTip { visible: whyHover.hovered; text: whyFull }
        }
    }
    // A button of the toolbar that is there in one state only (nodes chosen, a
    // test running): it opens and closes, and the row closes up after it.
    component Tool: NextboxReveal { along: "width"; gap: 8 }
    // the small label of what a node adds to its protocol, or of its adapter
    component Chip: Rectangle {
        id: chip
        property string text
        property string icon
        implicitWidth: chipRow.implicitWidth + 12
        implicitHeight: 20
        radius: 6
        color: "transparent"
        border.width: 1
        border.color: Theme.line
        Row {
            id: chipRow
            anchors.centerIn: parent
            spacing: 3
            NextboxIcon { visible: chip.icon !== ""; anchors.verticalCenter: parent.verticalCenter; name: chip.icon || "ethernet"; size: 11; color: Theme.text2 }
            NextboxText { text: chip.text; color: Theme.text2; font.pixelSize: Theme.fsFaint; font.weight: Theme.semiBold }
        }
    }
    // the protocol of a node, or what it is instead of one
    component Kind: NextboxBadge {
        property int special
        property string type
        text: special === 3 ? I18n.t("失效") : special === 2 ? I18n.t("信息") : special === 1 ? I18n.t("链式") : type
        tone: special === 3 ? "bad" : special === 2 ? "plain" : "accent"
    }

    NextboxReveal {
    along: ""; slide: 8; grow: Motion.arrive; wait: Motion.handover
    shown: root.view === "nodes"
    anchors { left: side.right; right: parent.right; top: parent.top; bottom: parent.bottom; leftMargin: 24; rightMargin: 24; topMargin: 20; bottomMargin: 20 }
    Item {
        id: main
        anchors.fill: parent
        readonly property bool narrow: list.width < 700
        readonly property real nameX: 44
        readonly property real typeW: 108
        readonly property real transW: narrow ? 0 : 96
        readonly property real latW: 88
        readonly property real speedW: 92
        readonly property real flex: Math.max(200, list.width - nameX - typeW - transW - latW - speedW)
        readonly property real nameW: Math.round(flex * 0.54)
        readonly property real typeX: nameX + nameW
        readonly property real transX: typeX + typeW
        readonly property real serverX: transX + transW
        readonly property real serverW: flex - nameW
        readonly property real latX: serverX + serverW
        readonly property real speedX: latX + latW
        // with little room the buttons keep their icons only
        readonly property bool tight: width < 750 || (root.picked && width < 900)

        // ---- title, search and what can be done with the group
        Item {
            id: bar
            width: parent.width
            height: 40
            Column {
                id: barTitle
                anchors.verticalCenter: parent.verticalCenter
                width: Math.min(implicitWidth, 190)
                spacing: 1
                NextboxText {
                    width: Math.min(implicitWidth, 190)
                    text: root.picked ? I18n.tf("已选 {0} 个", nodes.checkedCount) : AppInfo.mock ? I18n.t("示例订阅") : root.group ? Session.groupName(root.group) : ""
                    color: root.picked ? Theme.accent : Theme.text
                    font.pixelSize: 17; font.weight: Font.Bold
                }
                NextboxText {
                    visible: !root.picked && !!root.group && !!root.group.updatedAt
                    text: root.group && root.group.updatedAt ? I18n.tf("更新于 {0}", Format.shortTime(root.group.updatedAt)) : ""
                    color: Theme.text3; font.pixelSize: Theme.fsFaint
                }
            }
            Row {
                id: tools
                anchors { right: parent.right; verticalCenter: parent.verticalCenter }
                spacing: 8
                NextboxTextField {
                    id: search
                    width: Math.max(110, Math.min(170, bar.width - barTitle.width - tools.rest - 24))
                    placeholder: I18n.t("搜索节点")
                    onEdited: t => root.query = t
                    // kept until cleared: said, with the way to clear it
                    NextboxPressable {
                        visible: root.query !== ""
                        anchors { right: parent.right; rightMargin: 6; verticalCenter: parent.verticalCenter }
                        width: 18; height: 18
                        Accessible.name: I18n.t("清除")
                        Accessible.description: I18n.t("关闭软件后仍然保留，点 ✕ 清除")
                        onClicked: { root.query = ""; search.text = "" }
                        NextboxIcon { anchors.centerIn: parent; name: "close"; size: 11; color: parent.hovered ? Theme.text : Theme.text3 }
                    }
                    NextboxBadge { visible: root.query.trim() !== "" && search.width > 150; anchors { right: parent.right; rightMargin: 28; verticalCenter: parent.verticalCenter } tone: "plain"; text: I18n.t("已保存") }
                }
                // ---- order: a click turns an order round, or opens the choices when there is none
                NextboxButton {
                    id: sortButton
                    icon: root.sortIcon(root.sortBy ? root.sortDir : "")
                    text: main.tight ? "" : root.activeSort ? root.activeSort.label : I18n.t("排序")
                    textColor: root.activeSort ? Theme.accent : Theme.text
                    Accessible.name: I18n.t("排序")
                    Accessible.description: root.activeSort ? I18n.t("点击切换升降序，右键换排序方式") : ""
                    onClicked: { if (root.activeSort) root.flipSort(); else sortMenu.openAt(this, 0, height + 4) }
                    TapHandler { acceptedButtons: Qt.RightButton; onTapped: sortMenu.openAt(sortButton, 0, sortButton.height + 4) }
                }
                // ---- list or cards
                Rectangle {
                    width: 64; height: Theme.control
                    radius: 9
                    color: Theme.fill
                    border.width: 1
                    border.color: Theme.stroke
                    Accessible.role: Accessible.PageTabList
                    Accessible.name: I18n.t("视图")
                    Rectangle {
                        x: root.grid ? 32 : 2; y: 2
                        width: 30; height: parent.height - 4
                        radius: 7
                        color: Theme.thumb
                        border.width: 1
                        border.color: Theme.stroke
                        Behavior on x { NumberAnimation { duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeSpring } }
                    }
                    Repeater {
                        model: [{ value: "list", icon: "list", label: I18n.t("列表") }, { value: "grid", icon: "grid", label: I18n.t("网格") }]
                        Item {
                            id: viewPick
                            required property var modelData
                            required property int index
                            x: 2 + index * 30; y: 2
                            width: 30; height: parent.height - 4
                            Accessible.role: Accessible.PageTab; Accessible.name: modelData.label
                            NextboxIcon { anchors.centerIn: parent; name: viewPick.modelData.icon; size: 15; color: (root.grid ? "grid" : "list") === viewPick.modelData.value ? Theme.text : Theme.text3; Behavior on color { ColorAnimation { duration: Motion.fast } } }
                            HoverHandler { cursorShape: Qt.PointingHandCursor }
                            TapHandler { onTapped: Session.patch({ nodeView: viewPick.modelData.value }) }
                        }
                    }
                }
                // (the two are one place: the one fades into the other)
                Item {
                    width: moreButton.width; height: moreButton.height
                    NextboxButton { id: moreButton; opacity: root.picked ? 0 : 1; visible: opacity > 0; icon: "more"; Accessible.name: I18n.t("更多"); onClicked: moreMenu.openAt(this, width - moreMenu.width, height + 4) }
                    NextboxButton { opacity: root.picked ? 1 : 0; visible: opacity > 0; icon: "close"; Accessible.name: I18n.t("退出多选（Esc）"); onClicked: root.stopPicking() }
                }
                Rectangle { visible: !main.tight; width: 1; height: 20; anchors.verticalCenter: parent.verticalCenter; color: Theme.line }
                // ---- nothing chosen: the group
                Tool { shown: !root.picked && !!(root.group && root.group.url); NextboxButton { icon: "refresh"; text: main.tight ? "" : I18n.t("更新"); Accessible.name: I18n.t("更新订阅"); onClicked: root.updateGroup(root.group) } }
                Tool { shown: !root.picked; NextboxButton { icon: "plus"; text: main.tight ? "" : I18n.t("添加"); Accessible.name: I18n.t("添加节点"); onClicked: addMenu.openAt(this, 0, height + 4) } }
                // ---- nodes chosen
                Tool { shown: root.picked; NextboxButton { enabled: nodes.checkedCount > 0; icon: "link"; text: main.tight ? "" : I18n.t("复制分享链接"); Accessible.name: I18n.t("复制分享链接"); onClicked: root.copyLinks(root.chosen()) } }
                Tool { shown: root.picked; NextboxButton { enabled: nodes.checkedCount > 0; icon: "ethernet"; text: main.tight ? "" : I18n.t("网卡"); Accessible.name: I18n.t("出站网卡"); onClicked: nicDialog.ask(root.chosen()) } }
                Tool { shown: root.picked; NextboxButton { enabled: nodes.checkedCount > 0; kind: "danger"; icon: "trash"; text: main.tight ? "" : I18n.t("删除"); Accessible.name: I18n.t("删除"); onClicked: root.deleteChosen(root.chosen()) } }
                // ---- the test, or the way to stop it
                Tool { shown: root.testing; NextboxButton { kind: "danger"; icon: "close"; text: I18n.t("停止测试"); onClicked: Api.stopTest() } }
                Tool {
                  shown: !root.testing
                  Row {
                    spacing: 1
                    NextboxButton {
                        kind: "primary"; icon: "zap"
                        enabled: root.picked ? nodes.checkedCount > 0 : nodes.count > 0
                        text: root.picked && !main.tight ? I18n.tf("测选中的 {0} 个", nodes.checkedCount) : I18n.t("测延迟")
                        Accessible.description: (Session.settings.testMode || "url") === "tcp" ? I18n.t("TCP 测延迟 · 可在设置里改") : I18n.t("URL 测延迟 · 可在设置里改")
                        onClicked: root.picked ? Session.testNodes(root.chosen(), false) : root.testAll()
                    }
                    NextboxButton { kind: "primary"; width: 28; icon: "down"; iconSize: 13; Accessible.name: I18n.t("更多测试"); onClicked: testMenu.openAt(this, width - testMenu.width, height + 4) }
                  }
                }
                // what the buttons take, without the search field: the field gets the rest
                readonly property real rest: { var w = 0; for (var i = 1; i < children.length; i++) if (children[i].visible) w += children[i].width + spacing; return w }
            }
        }

        // ---- the test that is running
        Column {
            id: tasks
            anchors { top: bar.bottom; topMargin: 8 }
            width: parent.width
            // (each brings its own room below it, which opens and closes with it)
            spacing: 0
            // what the search found, and with several words how many each
            NextboxReveal {
                shown: root.terms.length > 0 && !AppInfo.mock
                width: parent.width; contentHeight: 26; pad: 8
                NextboxText {
                    id: foundText
                    anchors.verticalCenter: parent.verticalCenter
                    text: I18n.tf("找到 {0} 个 · 共 {1} 个", nodes.count, Session.profiles.length)
                    color: Theme.text2; font.pixelSize: Theme.fsSmall
                }
                Row {
                    anchors { right: parent.right; verticalCenter: parent.verticalCenter }
                    spacing: 6
                    Repeater {
                        model: root.termCounts
                        Rectangle {
                            id: termChip
                            required property var modelData
                            required property int index
                            readonly property bool on: root.onlyTerm === index
                            width: chipRow.width + 18; height: 24; radius: 12
                            color: Theme.accentSoft
                            NextboxTint { radius: 12; color: Theme.hover; shown: chipHover.hovered && !termChip.on }
                            NextboxTint { radius: 12; color: Theme.accent; shown: termChip.on }
                            Row {
                                id: chipRow
                                anchors.centerIn: parent
                                spacing: 6
                                NextboxText { text: termChip.modelData.text; color: termChip.on ? Theme.white : Theme.accent; font.pixelSize: Theme.fsFaint; font.weight: Font.Bold; Behavior on color { ColorAnimation { duration: Motion.fast } } }
                                NextboxText { text: termChip.modelData.count; color: termChip.on ? Theme.white : Theme.text3; font.pixelSize: Theme.fsFaint; Behavior on color { ColorAnimation { duration: Motion.fast } } }
                            }
                            Accessible.role: Accessible.Button
                            Accessible.name: I18n.tf("只看“{0}”", termChip.modelData.text)
                            HoverHandler { id: chipHover; cursorShape: Qt.PointingHandCursor }
                            TapHandler { onTapped: root.onlyTerm = termChip.on ? -1 : termChip.index }
                        }
                    }
                }
            }
            NextboxTaskStrip {
                pad: 8
                shown: Session.testing
                icon: Session.testKind === "tcp" ? "gauge" : "zap"
                title: Session.testKind === "tcp" ? I18n.t("TCP 测延迟") : I18n.t("URL 测延迟")
                count: Session.testDone + " / " + Session.testTotal
                now: Session.testingText(Session.testNames, Session.testCurrent, Session.testGroup, Session.testActive) || (Session.testKind === "url" && !Session.testDone ? I18n.t("正在启动测试内核…") : "")
                note: root.testNote
                percent: Session.testTotal ? Session.testDone / Session.testTotal : 0
            }
            NextboxTaskStrip {
                pad: 8
                shown: Session.speedTesting
                icon: "download"
                title: I18n.t("下载测速")
                count: Session.speedDone + " / " + Session.speedTotal
                now: Session.speedCurrent ? Session.testingText(Session.speedNames, Session.speedCurrent, Session.speedGroup, 0) : (Session.speedGroup ? Session.speedGroup + " · " : "") + I18n.t("正在启动测试内核…")
                note: I18n.tf("每个节点最多 {0} 秒 / {1} MB · 一次一个节点", root.speedLimits.secs, root.speedLimits.mb)
                percent: Session.speedTotal ? Session.speedDone / Session.speedTotal : 0
            }
        }

        // ---- the headings of the list: a click orders by that column
        Rectangle {
            id: table
            visible: head.visible
            opacity: 1 - root.gridShown
            anchors { left: parent.left; right: parent.right; top: head.top; bottom: parent.bottom }
            radius: Theme.radius
            color: Theme.card
            border.width: 1; border.color: Theme.cardBorder
        }
        Item {
            id: head
            visible: root.gridShown < 1 && nodes.count > 0
            opacity: 1 - root.gridShown
            // (4 below the toolbar's 8 with nothing in between; what is in between brings its own 8)
            anchors { top: tasks.bottom; topMargin: Math.max(0, 4 - tasks.height / 2) }
            x: 1; width: parent.width - 2
            height: visible ? 36 : 0
            Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: Theme.line }
            // every row ticked, or none
            NextboxTick {
                opacity: root.picked ? 1 : 0
                visible: opacity > 0
                Behavior on opacity { NumberAnimation { duration: Motion.fast } }
                x: 15; anchors.verticalCenter: parent.verticalCenter
                readonly property bool all: nodes.count > 0 && nodes.checkedCount === nodes.count
                checked: all
                partial: nodes.checkedCount > 0
                Accessible.role: Accessible.CheckBox; Accessible.name: all ? I18n.t("取消全选") : I18n.t("全选")
                HoverHandler { cursorShape: Qt.PointingHandCursor }
                TapHandler { onTapped: { if (parent.all) nodes.clearChecked(); else nodes.checkAll() } }
            }
            Repeater {
                // each heading starts, or for figures ends, where its column's content does
                model: [{ key: "name", label: I18n.t("名称"), x: main.nameX - 1, w: main.nameW - 12, mid: false, show: true }, { key: "type", label: I18n.t("协议"), x: main.typeX - 1, w: main.typeW - 12, mid: false, show: true },
                        { key: "", label: I18n.t("传输"), x: main.transX - 1, w: main.transW - 12, mid: false, show: !main.narrow },
                        { key: "", label: I18n.t("服务器"), x: main.serverX - 1, w: main.serverW - 12, mid: false, show: true },
                        { key: "latency", label: I18n.t("延迟"), x: main.latX - 1, w: main.latW - 12, mid: true, show: true },
                        { key: root.sortKeys.some(k => k.key === "speed") ? "speed" : "", label: I18n.t("速度"), x: main.speedX - 1, w: main.speedW - 16, mid: true, show: true }]
                Item {
                    id: col
                    required property var modelData
                    visible: modelData.show
                    x: modelData.x; width: Math.max(0, modelData.w); height: head.height
                    Row {
                        x: col.modelData.mid ? parent.width - width : 0
                        layoutDirection: col.modelData.mid ? Qt.RightToLeft : Qt.LeftToRight
                        anchors.verticalCenter: parent.verticalCenter
                        spacing: 4
                        NextboxText { text: col.modelData.label; color: root.sortBy === col.modelData.key && col.modelData.key ? Theme.accent : Theme.text3; font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold }
                        NextboxIcon { visible: !!col.modelData.key && (colHover.hovered || root.sortBy === col.modelData.key); anchors.verticalCenter: parent.verticalCenter; name: root.sortIcon(root.sortBy === col.modelData.key ? root.sortDir : ""); size: 12; color: root.sortBy === col.modelData.key ? Theme.accent : Theme.text3 }
                    }
                    HoverHandler { id: colHover; enabled: !!col.modelData.key; cursorShape: Qt.PointingHandCursor }
                    TapHandler { enabled: !!col.modelData.key; onTapped: root.headerSort(col.modelData.key) }
                    TapHandler { acceptedButtons: Qt.RightButton; onTapped: ev => sortMenu.openAt(col, ev.position.x, ev.position.y) }
                }
            }
        }

        ListView {
            acceptedButtons: Qt.NoButton     // the wheel, the touchpad and the bar scroll; a press and drag with the mouse does not
            ScrollBar.vertical: NextboxScrollBar {}
            id: list
            visible: root.gridShown < 1
            opacity: 1 - root.gridShown
            // the list sinks a little as the cards come up, and the other way round
            transform: Translate { y: 10 * root.gridShown }
            anchors { left: parent.left; right: parent.right; top: head.bottom; bottom: parent.bottom; leftMargin: 1; rightMargin: 1; bottomMargin: 6 }
            clip: true
            model: nodes
            spacing: 0
            boundsBehavior: Flickable.StopAtBounds
            cacheBuffer: 240
            reuseItems: true

            delegate: Item {
                id: row
                required property int index
                required property double nodeId
                required property string name
                required property string type
                required property string server
                required property int latency
                required property string country
                required property bool selected
                required property bool checked
                required property double speed
                required property int busy
                required property string nic
                required property double traffic
                required property string transport
                required property string kind
                required property string note
                required property int special
                required property string route
                required property string host
                readonly property bool on: selected && Session.selectedPolicy === 0
                width: list.width
                height: root.rowHeight
                // what a lifted row's picture is taken of: the row without its tint
                readonly property Item shot: rowBody
                // A view gives a row that scrolled away to another node: what it
                // showed for the old one must not fade or slide into the new one.
                property bool live: true
                ListView.onPooled: live = false
                ListView.onReused: Qt.callLater(function () { row.live = true })
                // lifted: the gap is in its place. The rows between its old place and the gap move by one.
                readonly property bool lifted: root.dragFrom === index && !root.dragGrid
                readonly property real aside: root.dragFrom < 0 || root.dragGrid || lifted ? 0
                    : (root.dragFrom < index && index <= root.dragAt) ? -root.rowHeight
                    : (root.dragAt <= index && index < root.dragFrom) ? root.rowHeight : 0
                property real asideNow: aside
                Behavior on asideNow { enabled: root.dragFrom >= 0 && row.live; NumberAnimation { duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut } }
                transform: Translate { y: row.asideNow }
                opacity: lifted ? 0 : 1
                HoverHandler { id: rowHover }
                TapHandler {
                    id: rowTap
                    // Ctrl ticks a row, Shift the rows up to it; while rows are being chosen, a plain click ticks too
                    onTapped: (ev) => {
                        if (root.justLifted) { root.justLifted = false; return }
                        if (ev.modifiers & Qt.ShiftModifier) nodes.checkRange(row.index)
                        else if ((ev.modifiers & Qt.ControlModifier) || root.picked) nodes.toggleChecked(row.index)
                        else if (AppInfo.mock) nodes.selected = row.index
                        else root.selectRow(row.nodeId, row.special, row.name)
                    }
                    onDoubleTapped: if (!AppInfo.mock) root.selectAndConnect(row.nodeId, row.special, row.name)
                }
                TapHandler {
                    acceptedButtons: Qt.RightButton
                    onTapped: ev => { if (root.picked && !row.checked) nodes.toggleChecked(row.index); nodeMenu.id = row.nodeId; nodeMenu.name = row.name; nodeMenu.special = row.special; nodeMenu.host = row.host; nodeMenu.openAt(row, ev.position.x, ev.position.y) }
                }
                // A row of the table: no frame of its own, a line under it. The node
                // in use and the ticked ones are tinted, and so is the row under the
                // pointer, darker while it is pressed (see Tint).
                NextboxTint { live: row.live; color: Theme.hover; shown: rowHover.hovered && !row.on && !row.checked && root.dragFrom < 0 }
                NextboxTint { live: row.live; color: Theme.hover; shown: rowTap.pressed && !row.on && !row.checked }
                NextboxTint { live: row.live; color: Theme.accentSoft; shown: row.on && !row.checked; strength: row.special === 2 ? 0.7 : 1 }
                NextboxTint { live: row.live; color: Theme.accentSoft2; shown: row.checked }
                Rectangle { anchors.bottom: parent.bottom; width: parent.width; height: 1; color: Theme.line }
                Item {
                    id: rowBody
                    anchors.fill: parent
                    // the node in use, or a tick while nodes are being chosen
                    Rectangle {
                        x: 15; anchors.verticalCenter: parent.verticalCenter
                        width: 16; height: 16
                        radius: root.picked ? 5 : 8
                        color: root.picked && row.checked ? Theme.accent : Theme.fade(Theme.accent, 0)
                        border.width: root.picked ? (row.checked ? 0 : 1.5) : row.on ? 5 : 1.5
                        border.color: (root.picked ? row.checked : row.on) ? Theme.accent : Theme.text3
                        Behavior on border.width { enabled: row.live; NumberAnimation { duration: Motion.fast; easing.type: Easing.OutCubic } }
                        Behavior on border.color { enabled: row.live; ColorAnimation { duration: Motion.fast } }
                        Behavior on color { enabled: row.live; ColorAnimation { duration: Motion.fast } }
                        Behavior on radius { enabled: row.live; NumberAnimation { duration: Motion.fast } }
                        opacity: row.special === 2 && !root.picked ? 0.35 : 1
                        NextboxIcon { visible: root.picked && row.checked; anchors.centerIn: parent; name: "check"; size: 11; stroke: 3; color: Theme.white }
                    }
                    // ---- name, with the traffic that went through it
                    Row {
                        x: main.nameX; width: main.nameW - 12; height: parent.height
                        spacing: 8
                        clip: true
                        NextboxFlag { id: flag; anchors.verticalCenter: parent.verticalCenter; code: row.country; size: 16 }
                        NextboxText {
                            anchors.verticalCenter: parent.verticalCenter
                            width: Math.min(implicitWidth, parent.width - flag.width - 8 - (used.visible ? used.implicitWidth + 8 : 0))
                            text: row.name
                            color: row.on ? Theme.accent : Theme.text
                            Behavior on color { enabled: row.live; ColorAnimation { duration: Motion.fast } }
                            font.weight: Font.Bold
                        }
                        NextboxText { id: used; visible: row.traffic > 0 && main.nameW >= 240; anchors.verticalCenter: parent.verticalCenter; text: Format.bytes(row.traffic); color: Theme.text3; font.pixelSize: Theme.fsFaint }
                    }
                    // ---- protocol
                    Kind { x: main.typeX; anchors.verticalCenter: parent.verticalCenter; width: Math.min(implicitWidth, main.typeW - 12); special: row.special; type: row.type }
                    // ---- what it adds to the protocol: a column of its own while the window has the room
                    Item {
                        visible: !main.narrow && row.special !== 1 && row.special !== 3
                        x: main.transX; width: main.transW - 12; height: parent.height
                        clip: true
                        Chip { visible: row.transport !== ""; anchors.verticalCenter: parent.verticalCenter; text: row.transport }
                        NextboxText { visible: row.transport === ""; anchors.verticalCenter: parent.verticalCenter; text: "—"; color: Theme.text3 }
                    }
                    // ---- server: what it adds to the protocol, its adapter, the address; a chain shows its hops
                    NextboxText {
                        visible: row.special === 1 || row.special === 3
                        x: main.narrow ? main.serverX : main.transX; width: main.serverX + main.serverW - 12 - x; anchors.verticalCenter: parent.verticalCenter
                        text: row.route
                        color: row.special === 3 ? Theme.bad : Theme.text2
                        font.pixelSize: Theme.fsSmall
                    }
                    Row {
                        visible: row.special !== 1 && row.special !== 3
                        x: main.serverX; width: main.serverW - 12; height: parent.height
                        spacing: 6
                        clip: true
                        Chip { id: nicChip; visible: row.nic !== ""; anchors.verticalCenter: parent.verticalCenter; text: row.nic; icon: "ethernet"; Accessible.name: I18n.tf("从网卡 {0} 连接", row.nic) }
                        NextboxText {
                            anchors.verticalCenter: parent.verticalCenter
                            width: Math.max(30, parent.width - (nicChip.visible ? nicChip.width + 6 : 0) - (copyHost.visible ? 28 : 0))
                            text: row.server
                            color: Theme.text3
                            font.family: Theme.mono; font.pixelSize: Theme.fsSmall
                        }
                        NextboxPressable {
                            id: copyHost
                            readonly property bool copied: root.copiedId === row.nodeId
                            // (it fades in and out: a NextboxPressable eases its opacity)
                            opacity: row.host !== "" && (rowHover.hovered || copied) ? 1 : 0
                            visible: opacity > 0
                            anchors.verticalCenter: parent.verticalCenter
                            width: 22; height: 22
                            Accessible.name: I18n.t("复制地址")
                            onClicked: root.copyServer(row.nodeId, row.host)
                            // copied: the tick takes the icon's place for a moment
                            NextboxIcon {
                                anchors.centerIn: parent; name: "copy"; size: 13; color: parent.hovered ? Theme.accent : Theme.text3
                                opacity: copyHost.copied ? 0 : 1
                                Behavior on opacity { enabled: row.live; NumberAnimation { duration: Motion.fast } }
                                Behavior on color { ColorAnimation { duration: Motion.fast } }
                            }
                            NextboxIcon {
                                anchors.centerIn: parent; name: "check"; size: 13; color: Theme.good
                                opacity: copyHost.copied ? 1 : 0
                                visible: opacity > 0
                                scale: copyHost.copied ? 1 : 0.5
                                Behavior on opacity { enabled: row.live; NumberAnimation { duration: Motion.fast } }
                                Behavior on scale { enabled: row.live; NumberAnimation { duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeBounce } }
                            }
                        }
                    }
                    // ---- latency and download speed
                    Result {
                        live: row.live
                        x: main.latX + main.latW - 12 - width; anchors.verticalCenter: parent.verticalCenter
                        showSpeed: false
                        latency: row.latency; kind: row.kind; note: row.note; speed: row.speed; busy: row.busy
                    }
                    Result {
                        live: row.live
                        x: main.speedX + main.speedW - 16 - width; anchors.verticalCenter: parent.verticalCenter
                        showLatency: false
                        latency: row.latency; kind: row.kind; note: row.note; speed: row.speed; busy: row.busy
                        why: row.speed < 0 ? Session.speedWhy(row.nodeId) : ""; whyFull: row.speed < 0 ? Session.speedError(row.nodeId) : ""
                    }
                }
                // (what can be done with a node is in its menu: a right click on the row)
            }

            // the gap a lifted row leaves, where it would land
            Rectangle {
                parent: list.contentItem
                visible: root.dragFrom >= 0 && !root.dragGrid
                x: 6; y: root.dragSlot.y + 3
                width: list.width - 12; height: root.rowHeight - 6
                radius: Theme.radiusSm
                color: Theme.accentSoft
                border.width: 1.5; border.color: Theme.accentLine
                Behavior on y { enabled: root.dragFrom >= 0; NumberAnimation { duration: Motion.fast; easing.type: Easing.OutCubic } }
            }

            NumberAnimation { id: flick; target: list; property: "contentY"; from: 0; to: 30000; duration: 3000; easing.type: Easing.InOutSine }
        }
        Lift { anchors.fill: list; view: list; visible: list.visible; can: root.canDrag; onLifted: (x, y) => root.lift(false, x, y); onMoved: (x, y) => root.dragTo(x, y); onDropped: root.dropRow() }
        Lifted {
            visible: root.dragFrom >= 0 && !root.dragGrid
            z: 20
            x: list.x + 6; y: list.y + root.dragY
            width: list.width - 12; height: root.rowHeight
            inset: 6
            shot: root.dragShot
        }

        // the same nodes as cards
        GridView {
            acceptedButtons: Qt.NoButton     // the wheel, the touchpad and the bar scroll; a press and drag with the mouse does not
            ScrollBar.vertical: NextboxScrollBar {}
            id: cards
            visible: root.gridShown > 0
            opacity: root.gridShown
            transform: Translate { y: 10 * (1 - root.gridShown) }
            anchors { left: parent.left; right: parent.right; top: tasks.bottom; topMargin: Math.max(0, 6 - tasks.height * 0.75); bottom: parent.bottom }
            clip: true
            model: nodes
            boundsBehavior: Flickable.StopAtBounds
            readonly property int columns: Math.max(2, Math.floor(width / 204))
            cellWidth: Math.floor((width - 4) / columns)
            cellHeight: 98
            reuseItems: true
            delegate: Item {
                id: cell
                required property int index
                required property double nodeId
                required property string name
                required property string type
                required property string server
                required property int latency
                required property string country
                required property bool selected
                required property bool checked
                required property double speed
                required property int busy
                required property string transport
                required property string kind
                required property string note
                required property int special
                required property string route
                required property string host
                readonly property bool on: selected && Session.selectedPolicy === 0
                width: cards.cellWidth
                height: cards.cellHeight
                readonly property Item shot: face
                property bool live: true
                GridView.onPooled: live = false
                GridView.onReused: Qt.callLater(function () { cell.live = true })
                // lifted: the gap is in its place. The cards between its old place and the gap move on by one.
                readonly property bool lifted: root.dragFrom === index && root.dragGrid
                readonly property int asideTo: root.dragFrom < 0 || !root.dragGrid || lifted ? index
                    : (root.dragFrom < index && index <= root.dragAt) ? index - 1
                    : (root.dragAt <= index && index < root.dragFrom) ? index + 1 : index
                property real asideX: ((asideTo % cards.columns) - (index % cards.columns)) * cards.cellWidth
                property real asideY: (Math.floor(asideTo / cards.columns) - Math.floor(index / cards.columns)) * cards.cellHeight
                Behavior on asideX { enabled: root.dragFrom >= 0 && cell.live; NumberAnimation { duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut } }
                Behavior on asideY { enabled: root.dragFrom >= 0 && cell.live; NumberAnimation { duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut } }
                transform: Translate { x: cell.asideX; y: cell.asideY }
                opacity: lifted ? 0 : 1
                HoverHandler { id: cellHover }
                TapHandler {
                    onTapped: (ev) => {
                        if (root.justLifted) { root.justLifted = false; return }
                        if (ev.modifiers & Qt.ShiftModifier) nodes.checkRange(cell.index)
                        else if ((ev.modifiers & Qt.ControlModifier) || root.picked) nodes.toggleChecked(cell.index)
                        else if (AppInfo.mock) nodes.selected = cell.index
                        else root.selectRow(cell.nodeId, cell.special, cell.name)
                    }
                    onDoubleTapped: if (!AppInfo.mock) root.selectAndConnect(cell.nodeId, cell.special, cell.name)
                }
                TapHandler {
                    acceptedButtons: Qt.RightButton
                    onTapped: ev => { if (root.picked && !cell.checked) nodes.toggleChecked(cell.index); nodeMenu.id = cell.nodeId; nodeMenu.name = cell.name; nodeMenu.special = cell.special; nodeMenu.host = cell.host; nodeMenu.openAt(cell, ev.position.x, ev.position.y) }
                }
                Rectangle {
                    id: face
                    anchors { fill: parent; rightMargin: 8; bottomMargin: 8 }
                    radius: Theme.radiusSm + 2
                    opacity: cell.special === 2 ? 0.7 : 1
                    color: Theme.card
                    border.width: 1
                    border.color: cellHover.hovered ? Theme.accentLine : Theme.cardBorder
                    Behavior on border.color { enabled: cell.live; ColorAnimation { duration: Motion.fast } }
                    // the node in use and the ticked ones: a tint and a line of the accent, faded in
                    NextboxTint { live: cell.live; radius: parent.radius; color: Theme.accentSoft; border.width: 1; border.color: Theme.accent; shown: cell.on && !cell.checked }
                    NextboxTint { live: cell.live; radius: parent.radius; color: Theme.accentSoft2; border.width: 1; border.color: Theme.accent; shown: cell.checked }
                    // the tick of a chosen card takes the flag's place
                    NextboxTick {
                        live: cell.live
                        opacity: root.picked ? 1 : 0
                        visible: opacity > 0
                        Behavior on opacity { enabled: cell.live; NumberAnimation { duration: Motion.fast } }
                        x: 12; y: 12
                        checked: cell.checked
                    }
                    NextboxFlag {
                        id: cflag; x: 11; y: 12; code: cell.country; size: 16
                        opacity: root.picked ? 0 : 1
                        visible: opacity > 0
                        Behavior on opacity { enabled: cell.live; NumberAnimation { duration: Motion.fast } }
                    }
                    NextboxText { x: 40; y: 10; width: parent.width - 52; text: cell.name; color: cell.on ? Theme.accent : Theme.text; font.weight: Font.Bold; Behavior on color { enabled: cell.live; ColorAnimation { duration: Motion.fast } } }
                    Row {
                        x: 12; y: 34; width: parent.width - 24; height: 20
                        spacing: 6
                        clip: true
                        Chip { id: ctr; visible: cell.transport !== "" && cell.special !== 1 && cell.special !== 3; anchors.verticalCenter: parent.verticalCenter; text: cell.transport }
                        NextboxText {
                            anchors.verticalCenter: parent.verticalCenter
                            width: parent.width - (ctr.visible ? ctr.width + 6 : 0)
                            text: cell.special === 1 || cell.special === 3 ? cell.route : cell.server
                            color: cell.special === 3 ? Theme.bad : Theme.text3
                            font.family: Theme.monoFor(text); font.pixelSize: Theme.fsFaint
                        }
                    }
                    Kind { x: 12; anchors { bottom: parent.bottom; bottomMargin: 10 } width: Math.min(implicitWidth, Math.max(40, parent.width - 30 - cellResult.width)); special: cell.special; type: cell.type }
                    // the download speed, then how the latency was measured and the latency
                    Row {
                        id: cellResult
                        anchors { right: parent.right; rightMargin: 12; bottom: parent.bottom; bottomMargin: 12 }
                        spacing: 6
                        NextboxText {
                            visible: text !== ""
                            anchors.verticalCenter: parent.verticalCenter
                            text: cell.busy === 4 ? I18n.t("等待中") : cell.busy === 2 && cell.speed <= 0 ? I18n.t("测速中") : cell.speed > 0 ? "↓ " + Format.speed(cell.speed) : cell.speed < 0 ? (Session.speedWhy(cell.nodeId) || I18n.t("失败")) : ""
                            color: cell.busy === 2 ? Theme.accent : cell.speed < 0 ? Theme.bad : Theme.text2
                            font.family: Theme.monoFor(text); font.pixelSize: Theme.fsFaint; font.weight: cell.speed > 0 ? Theme.semiBold : Font.Normal
                        }
                        Result { live: cell.live; anchors.verticalCenter: parent.verticalCenter; latency: cell.latency; kind: cell.kind; note: cell.note; speed: 0; busy: cell.busy === 1 || cell.busy === 3 ? cell.busy : 0 }
                    }
                }
            }

            // the gap a lifted card leaves, where it would land
            Rectangle {
                parent: cards.contentItem
                visible: root.dragFrom >= 0 && root.dragGrid
                x: root.dragSlot.x; y: root.dragSlot.y
                width: cards.cellWidth - 8; height: cards.cellHeight - 8
                radius: Theme.radiusSm + 2
                color: Theme.accentSoft
                border.width: 1.5; border.color: Theme.accentLine
                Behavior on x { enabled: root.dragFrom >= 0; NumberAnimation { duration: Motion.fast; easing.type: Easing.OutCubic } }
                Behavior on y { enabled: root.dragFrom >= 0; NumberAnimation { duration: Motion.fast; easing.type: Easing.OutCubic } }
            }
        }
        Lift { anchors.fill: cards; view: cards; visible: cards.visible; can: root.canDrag; onLifted: (x, y) => root.lift(true, x, y); onMoved: (x, y) => root.dragTo(x, y); onDropped: root.dropRow() }
        Lifted {
            visible: root.dragFrom >= 0 && root.dragGrid
            z: 20
            x: cards.x + root.dragX; y: cards.y + root.dragY
            width: cards.cellWidth - 8; height: cards.cellHeight - 8
            shot: root.dragShot
        }

        // ---- nothing to show
        Column {
            visible: nodes.count === 0
            anchors.centerIn: parent
            spacing: 12
            NextboxIcon { anchors.horizontalCenter: parent.horizontalCenter; name: "nodes"; size: 40; stroke: 1.5; color: Theme.text3; opacity: 0.6 }
            NextboxText { anchors.horizontalCenter: parent.horizontalCenter; text: root.query ? I18n.tf("没有匹配“{0}”的节点", root.query) : I18n.t("这个分组还没有节点"); color: Theme.text3 }
            Row {
                visible: !root.query
                anchors.horizontalCenter: parent.horizontalCenter
                spacing: 8
                NextboxButton { icon: "clipboard"; text: I18n.t("从剪贴板导入"); onClicked: Session.importClipboard(AppInfo.clipboardText()) }
                NextboxButton { kind: "primary"; icon: "rss"; text: I18n.t("添加订阅"); onClicked: { subName.text = ""; subUrl.text = ""; subDialog.open(); subUrl.input.forceActiveFocus() } }
            }
        }
    }
    }

    function editNode(id) {
        Api.getProfile(id).then(function (p) { if (p.type === "chain") chainEditor.edit(p); else nodeEditor.edit(p) }, Session.fail)
    }

    NextboxMenu {
        id: nodeMenu
        property double id: 0
        property string name
        property int special: 0
        property string host
        // its services were checked before: the menu opens the results
        property int rev: 0
        readonly property bool checked: { rev; var p = Session.profiles.find(x => x.id === id); return !!(p && p.unlockAt) }
        readonly property bool chain: special === 1 || special === 3
        items: root.picked ? [
            { title: true, label: I18n.tf("选中的 {0} 个节点", nodes.checkedCount) },
            { label: I18n.t("测延迟"), icon: "zap", disabled: root.testing, run: () => Session.testNodes(root.chosen(), false) },
            { label: I18n.t("测下载速度"), icon: "download", disabled: root.testing, run: () => root.testSpeed(root.speedTestable(root.chosenProfiles())) },
            { label: I18n.t("复制分享链接"), icon: "link", run: () => root.copyLinks(root.chosen()) },
            { label: I18n.t("出站网卡"), icon: "ethernet", run: () => nicDialog.ask(root.chosen()) },
            { label: I18n.t("组成链式代理"), icon: "route", disabled: nodes.checkedCount < 2, run: () => { chainEditor.create(root.chosen()); root.stopPicking() } },
            { separator: true },
            { label: I18n.t("删除"), icon: "trash", danger: true, run: () => root.deleteChosen(root.chosen()) }
        ] : [
            { title: true, label: nodeMenu.name },
            { label: I18n.t("使用这个节点"), icon: "check", disabled: nodeMenu.id === Session.selectedNode && Session.selectedPolicy === 0, run: () => root.selectRow(nodeMenu.id, nodeMenu.special, nodeMenu.name) },
            { label: I18n.t("测延迟"), icon: "zap", disabled: root.testing, run: () => root.testOne(nodeMenu.id, false) },
            { label: I18n.t("测下载速度"), icon: "download", disabled: root.testing, run: () => root.testSpeed([nodeMenu.id]) },
            { label: nodeMenu.checked ? I18n.t("解锁结果…") : I18n.t("检测解锁"), icon: "globe", disabled: Session.unlockRunning && !nodeMenu.checked, run: () => { if (nodeMenu.checked) unlockDialog.show(nodeMenu.id); else unlockDialog.check(nodeMenu.id) } },
            { separator: true },
            { label: I18n.t("编辑"), icon: "edit", run: () => root.editNode(nodeMenu.id) },
            { label: I18n.t("复制分享链接"), icon: "link", disabled: nodeMenu.chain, run: () => root.copyLinks([nodeMenu.id]) },
            { label: I18n.t("复制地址"), icon: "copy", hint: nodeMenu.chain ? "" : nodeMenu.host, disabled: nodeMenu.chain || !nodeMenu.host, run: () => root.copyServer(nodeMenu.id, nodeMenu.host) },
            { label: I18n.t("出站网卡"), icon: "ethernet", run: () => nicDialog.ask([nodeMenu.id]) },
            { separator: true },
            { label: I18n.t("删除"), icon: "trash", danger: true, run: () => root.askDelete([nodeMenu.id], I18n.t("删除节点"), I18n.tf("确定删除“{0}”吗？", nodeMenu.name), () => Api.deleteProfiles([nodeMenu.id])) }
        ]
    }
    // Copies the share links of some nodes; those without one are left out, and said so.
    function copyLinks(ids) {
        var list = Session.profiles.filter(p => ids.indexOf(p.id) >= 0)
        var plain = list.filter(p => p.type !== "chain")
        var chains = list.length - plain.length
        if (!plain.length) { Session.notice(I18n.t("链式代理没有分享链接"), "error"); return }
        Api.exportLinks(plain.map(p => p.id)).then(function (text) {
            if (!text) return
            AppInfo.setClipboardText(text)
            var copied = text.split("\n").filter(l => l).length
            var msg = I18n.tf("已复制 {0} 个节点的链接", copied)
            if (chains) msg += I18n.tf("（跳过 {0} 个链式代理，它们没有分享链接）", chains)
            if (copied < plain.length) msg += I18n.tf("（跳过 {0} 个没有分享链接格式的节点）", plain.length - copied)
            Session.notice(msg, "success")
        }, Session.fail)
    }

    // ------------------------------------------------------------ dialogs
    NextboxDialog {
        id: subDialog
        title: I18n.t("添加订阅")
        confirmText: I18n.t("添加")
        confirmEnabled: subUrl.text.trim() !== ""
        NextboxText { text: I18n.t("订阅地址"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxTextField { id: subUrl; width: parent.width; mono: true; placeholder: "https://…" }
        NextboxText { text: I18n.t("名称（可不填，留空时使用订阅自带的名称）"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxTextField { id: subName; width: parent.width }
        onConfirmed: {
            busy = true
            Session.tracked(Api.addSubscriptionAuto(subUrl.text.trim(), subName.text.trim())).then(function (r) {
                busy = false
                if (r.needName) { Session.notice(I18n.t("这个订阅没有自带名称，请填写名称后再添加"), "info"); subName.input.forceActiveFocus(); return }
                close()
                Session.notice(r.message || I18n.t("订阅已添加"), "success")
                Session.nodesAdded()
            }, function (e) { busy = false; Session.fail(e) })
        }
    }
    NextboxDialog {
        id: groupDialog
        property var rename: null
        readonly property bool sub: !!(rename && rename.url)
        title: sub ? I18n.t("订阅设置") : rename ? I18n.t("重命名分组") : I18n.t("新建分组")
        confirmEnabled: groupName.text.trim() !== "" && (!sub || groupUrl.text.trim() !== "")
        NextboxText { visible: groupDialog.sub; text: I18n.t("名称"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxTextField { id: groupName; width: parent.width; placeholder: I18n.t("分组名称") }
        NextboxText { visible: groupDialog.sub; text: I18n.t("订阅地址"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxTextField { id: groupUrl; visible: groupDialog.sub; width: parent.width; mono: true }
        NextboxText { visible: groupDialog.sub; text: I18n.t("User-Agent（留空使用设置里的）"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxTextField { id: groupUA; visible: groupDialog.sub; width: parent.width; mono: true }
        onConfirmed: {
            var done = () => close()
            if (rename) Api.editGroup(Object.assign({}, rename, { name: groupName.text.trim() }, sub ? { url: groupUrl.text.trim(), userAgent: groupUA.text.trim() } : {})).then(done, Session.fail)
            else Api.addGroup(groupName.text.trim()).then(done, Session.fail)
        }
    }
    NextboxDialog {
        id: importDialog
        title: I18n.t("导入节点")
        confirmText: I18n.t("导入")
        confirmEnabled: importText.text.trim() !== ""
        width: 520
        NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text2; font.pixelSize: Theme.fsSmall; text: I18n.t("粘贴节点链接（每行一条）、订阅地址，或 Clash、sing-box 配置的内容。已填入剪贴板里的文字。") }
        NextboxTextArea { id: importText; width: parent.width; height: 170 }
        cancelText: I18n.t("取消")
        onConfirmed: { var t = importText.text; close(); Session.importClipboard(t) }
        NextboxButton { small: true; icon: "upload"; text: I18n.t("从文件导入…"); onClicked: { importDialog.close(); root.pickFiles() } }
    }
    DupDialog { id: dupDialog }
    // 解锁检测 of one node: every service with its result
    NextboxDialog {
        id: unlockDialog
        property double nodeId: 0
        property int rev: 0     // a result arrived: the rows are read again
        readonly property var node: { rev; return Session.profiles.find(p => p.id === nodeId) || null }
        readonly property bool checking: Session.unlockRunning && Session.unlockIds.indexOf(nodeId) >= 0
        // each row complete, so that the rows need nothing from the dialog (a row's
        // binding through the dialog's id found it undefined while the row was made)
        readonly property var rows: {
            rev
            var list = AppInfo.mock ? sample : Session.unlockOf(node)
            var waiting = checking && !(node && node.unlockAt)
            return list.map(function (s, i) { return { name: s.name, kind: s.kind, waiting: waiting, last: i === list.length - 1, shown: waiting ? I18n.t("检测中") : s.kind === "none" && s.text === I18n.t("未检测") ? "—" : s.text } })
        }
        property var sample: []
        function show(id) { nodeId = id; rev++; open() }
        function check(id) { show(id); Api.checkUnlock([id]).catch(Session.fail) }
        Connections { target: Session; function onNodeUnlock(id) { if (id === 0 || id === unlockDialog.nodeId) unlockDialog.rev++ } }
        width: 420
        title: I18n.tf("{0} · 解锁检测", node ? Session.bareName(node.name) : AppInfo.mock ? "Tokyo 01" : "")
        cancelText: checking ? I18n.t("检测中…") : I18n.t("重新检测")
        cancelCloses: false
        onRejected: if (!Session.unlockRunning && nodeId) Api.checkUnlock([nodeId]).catch(Session.fail)
        confirmText: I18n.t("好的")
        onConfirmed: close()
        Column {
            width: parent.width
            Repeater {
                model: unlockDialog.rows
                Item {
                    id: svc
                    required property var modelData
                    required property int index
                    readonly property bool waiting: modelData.waiting
                    readonly property color ink: waiting ? Theme.text2 : modelData.kind === "good" ? Theme.good : modelData.kind === "mid" ? Theme.mid : modelData.kind === "bad" ? Theme.bad : Theme.text2
                    width: parent.width; height: 36
                    NextboxText { anchors.verticalCenter: parent.verticalCenter; text: svc.modelData.name; font.weight: Theme.semiBold }
                    Rectangle {
                        anchors { right: parent.right; verticalCenter: parent.verticalCenter }
                        width: chip.implicitWidth + 18; height: 22; radius: 11
                        color: svc.modelData.kind === "none" || svc.waiting ? Theme.hover : Theme.mix(svc.ink, Theme.cardSolid, 0.13)
                        NextboxText {
                            id: chip
                            anchors.centerIn: parent
                            text: svc.modelData.shown
                            color: svc.ink
                            font.pixelSize: Theme.fsFaint; font.weight: Font.Bold
                        }
                    }
                    Rectangle { visible: !svc.modelData.last; anchors.bottom: parent.bottom; width: parent.width; height: 1; color: Theme.line }
                }
            }
        }
        NextboxText {
            width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsFaint
            text: unlockDialog.node && unlockDialog.node.unlockAt ? I18n.tf("{0}检测 · 结果仅供参考，服务会调整检测方式", Session.ago(unlockDialog.node.unlockAt)) : I18n.t("还没有检测过")
        }
    }
    // 删除失效节点: how many go, and for a subscription whether an update may bring them back
    NextboxDialog {
        id: deadDialog
        property double gid: 0
        property var info: null
        property string pick: "delete"
        readonly property bool sub: { var g = Session.groupList.find(x => x.id === gid); return !!(g && g.url) }
        function ask(g) {
            Api.deadNodes(g).then(function (d) {
                if (!d.count) { Session.notice(d.untested ? I18n.tf("没有测试失败的节点；还有 {0} 个节点没测过，建议先测一遍", d.untested) : I18n.t("没有测试失败的节点"), "info"); return }
                deadDialog.gid = g; deadDialog.info = d; deadDialog.pick = "delete"; deadDialog.open()
            }, Session.fail)
        }
        width: 480
        danger: true
        title: I18n.t("删除失效节点")
        confirmText: info ? I18n.tf("删除 {0} 个", info.count) : ""
        onConfirmed: {
            var g = gid, ex = sub && pick === "exclude"
            close()
            Api.deleteDeadNodes(g, ex).then(n => Session.notice(I18n.tf("已删除 {0} 个节点", n), "success"), Session.fail)
        }
        NextboxText { width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.3; text: deadDialog.info ? I18n.tf("将删除 {0} 个最近测试失败的节点：{1}", deadDialog.info.count, deadDialog.info.names.join("、") + (deadDialog.info.count > deadDialog.info.names.length ? I18n.t(" 等") : "")) : "" }
        NextboxText { visible: !!deadDialog.info && deadDialog.info.untested > 0; width: parent.width; wrapMode: Text.Wrap; color: Theme.mid; text: deadDialog.info ? I18n.tf("还有 {0} 个节点没测过，建议先测一遍。", deadDialog.info.untested) : "" }
        NextboxChoice {
            visible: deadDialog.sub
            width: parent.width
            value: deadDialog.pick
            options: [{ value: "delete", label: I18n.t("只删除（更新订阅后会回来）") }, { value: "exclude", label: I18n.t("删除，更新订阅后也不再导入") }]
            onChosen: v => deadDialog.pick = v
        }
    }
    // 出站网卡: the adapter the chosen nodes connect from
    NextboxDialog {
        id: nicDialog
        property var ids: []
        property var list: []
        property string nic: ""
        function ask(chosen) {
            ids = chosen
            var set = Session.profiles.filter(p => chosen.indexOf(p.id) >= 0).map(p => p.interface || "")
            nic = set.length && set.every(x => x === set[0]) ? set[0] : ""
            open()
            Api.networkInterfaces().then(l => nicDialog.list = l || [], function () { nicDialog.list = [] })
        }
        width: 460
        title: I18n.t("出站网卡")
        confirmText: I18n.t("应用")
        onConfirmed: {
            var name = nic
            Api.setNodesInterface(ids, name).then(function () { nicDialog.close(); nodes.clearChecked(); Session.notice(name ? I18n.tf("已绑定到 {0}", name) : I18n.t("已改回自动"), "success") }, Session.fail)
        }
        NextboxText { width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.3; color: Theme.text2; text: I18n.tf("选中的 {0} 个节点都从这块网卡连接。只在开着 TUN 时需要：系统代理模式下，连接本来就按系统路由表选网卡。", nicDialog.ids.length) }
        NextboxSelect {
            width: parent.width
            value: nicDialog.nic
            options: [{ value: "", label: I18n.t("自动（系统默认网卡）") }]
                .concat(nicDialog.list.map(n => ({ value: n.name, label: n.name + (n.addrs && n.addrs.length ? " · " + n.addrs.slice(0, 2).join(" · ") : "") })))
                .concat(nicDialog.nic && !nicDialog.list.some(n => n.name === nicDialog.nic) ? [{ value: nicDialog.nic, label: I18n.tf("{0}（现在不在线）", nicDialog.nic) }] : [])
            onChosen: v => nicDialog.nic = v
        }
    }
    NodeEditor { id: nodeEditor }
    ChainEditor { id: chainEditor }
    SubscriptionDialog { id: subSettings }
    NextboxDialog {
        id: confirm
        property var action: null
        property string detail
        function ask(question, more, button, run) { title = question; detail = more; confirmText = button; action = run; open() }
        danger: true
        NextboxText { visible: confirm.detail; width: parent.width; wrapMode: Text.Wrap; color: Theme.text2; text: confirm.detail }
        onConfirmed: {
            var r = action()
            close()
            if (r && r.catch) r.catch(Session.fail)
        }
    }
}
