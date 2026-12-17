import QtQuick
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
        else if (what === "import") { importText.text = "vless://…"; importDialog.open() }
        else if (what === "policies") { view = "policies"; Session.loadPolicies() }
        else if (what === "edit" && Session.profiles.length) editNode(Session.profiles[0].id)
        else if (what === "chain" && Session.profiles.length > 1) chainEditor.create([Session.profiles[0].id, Session.profiles[1].id])
        else if (what === "select") { nodes.toggleChecked(0); nodes.toggleChecked(2) }
        else if (what === "grid") Session.patch({ nodeView: "grid" })
        else if (what === "list") Session.patch({ nodeView: "list" })
        else if (what === "menu") moreMenu.openAt(root, 520, 110)
        else if (what === "unlock") { unlockDialog.sample = [{ name: "Netflix", text: I18n.t("可用") + " · US", kind: "good" }, { name: "Disney+", text: I18n.t("不可用"), kind: "bad" }, { name: "YouTube Premium", text: I18n.t("可用") + " · JP", kind: "good" }, { name: "ChatGPT", text: I18n.t("部分可用"), kind: "mid" }, { name: "Gemini", text: I18n.t("检测失败"), kind: "none" }]; unlockDialog.open() }
        else if (what === "dup") { dupDialog.sets = [{ keep: { name: "香港 01 IEPL", groupId: 1 }, drop: [{ name: "HK-01", groupId: 2 }, { name: "Hong Kong 1 (copy)", groupId: 2 }], running: true }, { keep: { name: "日本 03", groupId: 2 }, drop: [{ name: "JP 03 | Tokyo", groupId: 1 }] }]; dupDialog.open() }
        else if (what === "dead") { deadDialog.info = { count: 12, names: ["美国 01", "美国 02", "德国 01", "新加坡 05", "台湾 02"], untested: 3 }; deadDialog.gid = 1; deadDialog.open() }
        else if (what === "nic") { nicDialog.ids = [1, 2, 3]; nicDialog.list = [{ name: "以太网", addrs: ["192.168.1.20"] }, { name: "WLAN", addrs: ["192.168.31.8", "240e:3b0::1"] }]; nicDialog.nic = "WLAN"; nicDialog.open() }
        else if (what === "confirm") confirm.ask(I18n.t("删除节点「Tokyo 01」？"), I18n.t("删除后无法恢复。"), I18n.t("删除"), function () {})
    }

    readonly property bool grid: Session.settings.nodeView === "grid"
    readonly property var group: Session.groupList.find(g => g.id === Session.currentGroupId) || null
    function shownProfiles() {
        var q = query.trim().toLowerCase()
        if (!q) return Session.profiles
        return Session.profiles.filter(p => p.name.toLowerCase().indexOf(q) >= 0 || String(p.type).toLowerCase().indexOf(q) >= 0
                                            || String((p.outbound || {}).server || "").toLowerCase().indexOf(q) >= 0)
    }
    function reload() { nodes.setProfiles(shownProfiles(), Session.selectedNode); nodes.setSpeeds(Object.values(Session.speeds)) }
    onQueryChanged: if (!AppInfo.mock) reload()

    NodeModel {
        id: nodes
        Component.onCompleted: { if (AppInfo.mock) fill(1000); else { root.reload(); Session.loadSpeeds() } }
    }
    Connections {
        target: Session
        enabled: !AppInfo.mock
        function onProfilesChanged() { root.reload() }
        function onSelectedNodeChanged() { nodes.setSelectedId(Session.selectedNode) }
        function onNodeLatency(id, latency) { nodes.setLatency(id, latency) }
        function onNodeSpeed(id, speed) { nodes.setSpeed(id, speed) }
        function onNodeBusy(id, busy) { nodes.setBusy(id, busy) }
        function onSpeedsLoaded() { nodes.setSpeeds(Object.values(Session.speeds)) }
        function onNodeUnlock(id) { nodeMenu.rev++ }
    }

    // ------------------------------------------------------------ groups
    Rectangle {
        id: side
        width: Theme.sideWidth
        height: parent.height
        color: Theme.panel
        Rectangle { anchors.right: parent.right; width: 1; height: parent.height; color: Theme.cardBorder }

        NextboxText { id: sideTitle; x: 20; y: 18; text: I18n.t("分组"); color: Theme.text3; font.pixelSize: Theme.fsSmall; font.weight: Font.DemiBold }
        ListView {
            id: groupView
            anchors { left: parent.left; right: parent.right; top: sideTitle.bottom; topMargin: 8; bottom: policyEntry.top; bottomMargin: 8; leftMargin: 16; rightMargin: 16 }
            clip: true
            spacing: 2
            boundsBehavior: Flickable.StopAtBounds
            model: AppInfo.mock ? [{ id: 1, name: I18n.t("示例订阅"), url: "x", updatedAt: 0 }, { id: 2, name: I18n.t("手动添加"), url: "" }] : Session.groupList
            delegate: Item {
                id: group
                required property var modelData
                readonly property bool active: root.view === "nodes" && (AppInfo.mock ? modelData.id === 1 : modelData.id === Session.currentGroupId)
                width: groupView.width
                height: 38
                HoverHandler { id: groupHover }
                TapHandler { onTapped: { root.view = "nodes"; Session.openGroup(group.modelData.id) } }
                TapHandler {
                    acceptedButtons: Qt.RightButton
                    onTapped: ev => { groupMenu.target = group.modelData; groupMenu.openAt(group, ev.position.x, ev.position.y) }
                }
                Rectangle { anchors.fill: parent; radius: Theme.radiusSm; color: group.active ? Theme.accentSoft : groupHover.hovered ? Theme.hover : "transparent" }
                Rectangle { visible: group.active; y: 10; width: 3; height: 18; radius: 2; color: Theme.accent }
                NextboxIcon { id: gi; x: 12; anchors.verticalCenter: parent.verticalCenter; name: group.modelData.url ? "rss" : "folder"; size: 16; color: group.active ? Theme.accent : Theme.text2 }
                // its last update left nodes out
                Rectangle { visible: !!group.modelData.skipped; x: gi.x + 12; y: 8; width: 7; height: 7; radius: 4; color: Theme.mid; border.width: 1; border.color: Theme.panel }
                NextboxText {
                    anchors { left: gi.right; leftMargin: 10; right: count.left; rightMargin: 6; verticalCenter: parent.verticalCenter }
                    text: AppInfo.mock ? group.modelData.name : Session.groupName(group.modelData)
                    color: group.active ? Theme.accent : Theme.text2
                    font.weight: group.active ? Font.DemiBold : Font.Medium
                }
                NextboxText { id: count; anchors { right: parent.right; rightMargin: 12; verticalCenter: parent.verticalCenter } text: group.active ? Session.profiles.length || nodes.count : ""; color: Theme.text3; font.pixelSize: Theme.fsFaint }
            }
        }
        // 分组代理, below the groups
        Item {
            id: policyEntry
            anchors { left: parent.left; right: parent.right; bottom: sideButtons.top; bottomMargin: 12; leftMargin: 16; rightMargin: 16 }
            height: 47
            readonly property bool active: root.view === "policies"
            Rectangle { width: parent.width; height: 1; color: Theme.line }
            Item {
                y: 9; width: parent.width; height: 38
                HoverHandler { id: policyHover }
                TapHandler { onTapped: { root.view = "policies"; Session.loadPolicies() } }
                Rectangle { anchors.fill: parent; radius: Theme.radiusSm; color: policyEntry.active ? Theme.accentSoft : policyHover.hovered ? Theme.hover : "transparent" }
                Rectangle { visible: policyEntry.active; y: 10; width: 3; height: 18; radius: 2; color: Theme.accent }
                NextboxIcon { id: pi; x: 12; anchors.verticalCenter: parent.verticalCenter; name: "layers"; size: 16; color: policyEntry.active ? Theme.accent : Theme.text2 }
                NextboxText { anchors { left: pi.right; leftMargin: 10; verticalCenter: parent.verticalCenter } text: I18n.t("分组代理"); color: policyEntry.active ? Theme.accent : Theme.text2; font.weight: policyEntry.active ? Font.DemiBold : Font.Medium }
                NextboxBadge { visible: Session.selectedPolicy !== 0; anchors { right: pcount.left; rightMargin: 6; verticalCenter: parent.verticalCenter } text: I18n.t("使用中") }
                NextboxText { id: pcount; anchors { right: parent.right; rightMargin: 12; verticalCenter: parent.verticalCenter } text: Session.policyCount || ""; color: Theme.text3; font.pixelSize: Theme.fsFaint }
            }
        }
        Column {
            id: sideButtons
            anchors { left: parent.left; right: parent.right; bottom: parent.bottom; margins: 16 }
            spacing: 8
            NextboxButton { width: parent.width; kind: "primary"; icon: "rss"; text: I18n.t("添加订阅"); onClicked: { subName.text = ""; subUrl.text = ""; subDialog.open(); subUrl.input.forceActiveFocus() } }
            NextboxButton { width: parent.width; icon: "plus"; text: I18n.t("新建分组"); onClicked: { groupName.text = ""; groupUrl.text = ""; groupUA.text = ""; groupDialog.rename = null; groupDialog.open(); groupName.input.forceActiveFocus() } }
        }
    }

    NextboxMenu {
        id: groupMenu
        property var target: null
        items: [
            { label: I18n.t("更新订阅"), icon: "refresh", disabled: !target || !target.url, run: () => root.updateGroup(groupMenu.target) },
            { label: target && target.url ? I18n.t("订阅设置") : I18n.t("重命名"), icon: "edit", disabled: !target || !!target.default, run: () => root.editGroup(groupMenu.target) },
            { label: I18n.t("删除失效节点"), icon: "eraser", run: () => deadDialog.ask(groupMenu.target.id) },
            { label: I18n.t("上移"), icon: "up", run: () => root.moveGroup(groupMenu.target, -1) },
            { label: I18n.t("下移"), icon: "down", run: () => root.moveGroup(groupMenu.target, 1) },
            { separator: true },
            { label: I18n.t("删除分组"), icon: "trash", danger: true, run: () => { root.deleteGroup(groupMenu.target) } }
        ]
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
    // a row dragged by its handle to another place
    property int dragFrom: -1
    property int dragTo: -1
    function dropRow() {
        var from = dragFrom, to = dragTo
        dragFrom = -1; dragTo = -1
        if (from < 0 || to < 0 || to === from || to === from + 1) return
        var ids = Session.profiles.map(p => p.id), moved = ids.splice(from, 1)[0]
        ids.splice(to > from ? to - 1 : to, 0, moved)
        Api.reorderProfiles(Session.currentGroupId, ids).catch(Session.fail)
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

    PolicyPanel {
        visible: root.view === "policies"
        anchors { left: side.right; right: parent.right; top: parent.top; bottom: parent.bottom; leftMargin: 20; rightMargin: 10; topMargin: 18; bottomMargin: 8 }
    }

    // ------------------------------------------------------------ nodes
    Item {
        visible: root.view === "nodes"
        anchors { left: side.right; right: parent.right; top: parent.top; bottom: parent.bottom; leftMargin: 20; rightMargin: 20; topMargin: 18; bottomMargin: 16 }

        Item {
            id: bar
            width: parent.width
            height: Theme.control
            Row {
                spacing: 8
                NextboxText { anchors.verticalCenter: parent.verticalCenter; text: nodes.count + I18n.t(" 个节点"); font.weight: Font.Bold; font.pixelSize: Theme.fsTitle; rightPadding: 8 }
                NextboxButton {
                    kind: "primary"
                    icon: "zap"
                    text: Session.testing ? I18n.t("停止测试") : I18n.t("测延迟")
                    enabled: nodes.count > 0
                    onClicked: AppInfo.mock ? nodes.retest() : Session.testGroup()
                }
                NextboxButton { icon: "clipboard"; text: I18n.t("导入"); onClicked: { importText.text = AppInfo.clipboardText(); importDialog.open() } }
                NextboxButton { visible: !!(root.group && root.group.url); icon: "refresh"; text: I18n.t("更新订阅"); onClicked: root.updateGroup(root.group) }
                // what the last update of this subscription left out
                NextboxBadge {
                    visible: !!(root.group && root.group.skipped)
                    anchors.verticalCenter: parent.verticalCenter
                    tone: "mid"
                    text: root.group && root.group.skipped ? I18n.tf("{0} 个未导入", root.group.skipped.count) : ""
                    Accessible.role: Accessible.Button; Accessible.name: text
                    Accessible.description: I18n.tf("上次更新有 {0} 个节点没有导入，点击查看原因", root.group && root.group.skipped ? root.group.skipped.count : 0)
                    HoverHandler { cursorShape: Qt.PointingHandCursor }
                    TapHandler { onTapped: Session.showSkipped(root.group.skipped) }
                }
                NextboxButton { icon: "more"; onClicked: moreMenu.openAt(this, 0, height + 4) }
            }
            // list or cards
            NextboxSegmented {
                anchors { right: search.left; rightMargin: 8 }
                width: 96
                value: root.grid ? "grid" : "list"
                options: [{ value: "list", label: I18n.t("列表") }, { value: "grid", label: I18n.t("卡片") }]
                onChosen: v => Session.patch({ nodeView: v })
            }
            NextboxTextField {
                id: search
                anchors.right: parent.right
                width: 190
                placeholder: I18n.t("搜索名称、协议、地址")
                onEdited: t => root.query = t
            }
        }
        NextboxMenu {
            id: moreMenu
            items: [
                { label: I18n.t("按延迟排序"), icon: "sort-asc", run: () => Api.sortGroup(Session.currentGroupId, "latency", "asc").catch(Session.fail) },
                { label: I18n.t("按名称排序"), icon: "sort", run: () => Api.sortGroup(Session.currentGroupId, "name", "asc").catch(Session.fail) },
                { label: I18n.t("恢复原来的顺序"), run: () => Api.sortGroup(Session.currentGroupId, "", "").catch(Session.fail) },
                { label: I18n.t("添加 WARP 节点"), icon: "cloud", run: () => { Session.notice(I18n.t("正在向 Cloudflare 注册 WARP 设备…"), "info"); Api.addWarp().then(p => Session.notice(I18n.t("已添加 ") + p.name, "success"), Session.fail) } },
                { separator: true },
                { label: I18n.t("复制全部节点的链接"), icon: "copy", run: () => root.copyLinks(Session.profiles.map(p => p.id)) },
                { label: Session.speedTesting ? I18n.t("停止测试") : I18n.t("测下载速度"), icon: "gauge", run: () => { if (Session.speedTesting) Api.stopTest(); else Api.testSpeed(Session.profiles.map(p => p.id)).catch(Session.fail) } },
                { label: I18n.t("解锁检测"), icon: "globe", run: () => Api.checkUnlock(Session.profiles.map(p => p.id)).catch(Session.fail) },
                { label: I18n.t("测试设置…"), icon: "settings", run: () => { Session.settingsSection = "test"; Session.goPage("settings") } },
                { separator: true },
                { label: I18n.t("清除延迟结果"), icon: "eraser", run: () => Api.clearResults(Session.profiles.map(p => p.id), true, false).catch(Session.fail) },
                { label: I18n.t("清除测速结果"), icon: "eraser", run: () => Api.clearResults(Session.profiles.map(p => p.id), false, true).catch(Session.fail) },
                { separator: true },
                { label: I18n.t("从文件导入…"), icon: "upload", run: () => root.pickFiles() },
                { label: I18n.t("删除重复节点"), icon: "layers", run: () => dupDialog.ask() },
                { label: I18n.t("删除失效节点"), icon: "trash", danger: true, run: () => deadDialog.ask(Session.currentGroupId) }
            ]
        }

        // usage and expiry of a subscription
        NextboxText {
            id: usage
            anchors { top: bar.bottom; topMargin: 8 }
            visible: text !== ""
            color: Theme.text3
            font.pixelSize: Theme.fsSmall
            text: {
                var g = root.group
                if (!g || !g.url) return ""
                var parts = []
                if (g.usage && g.usage.total > 0) parts.push(I18n.t("已用 ") + Format.bytes(g.usage.upload + g.usage.download) + " / " + Format.bytes(g.usage.total))
                if (g.usage && g.usage.expire > 0) parts.push(I18n.t("到期 ") + new Date(g.usage.expire * 1000).toLocaleDateString(Qt.locale("zh_CN"), "yyyy-MM-dd"))
                if (g.updatedAt) parts.push(I18n.t("更新于 ") + Session.ago(g.updatedAt))
                return parts.join(" · ")
            }
        }

        ListView {
            id: list
            visible: !root.grid
            anchors { left: parent.left; right: parent.right; top: usage.visible ? usage.bottom : bar.bottom; topMargin: usage.visible ? 8 : 12; bottom: selectionBar.visible ? selectionBar.top : parent.bottom; bottomMargin: selectionBar.visible ? 10 : 0 }
            clip: true
            model: nodes
            spacing: 6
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
                width: list.width
                height: 46
                HoverHandler { id: rowHover }
                TapHandler {
                    // Ctrl ticks a row, Shift the rows up to it; with rows ticked, a plain click ticks too
                    onTapped: (ev) => {
                        if (ev.modifiers & Qt.ShiftModifier) nodes.checkRange(row.index)
                        else if ((ev.modifiers & Qt.ControlModifier) || nodes.checkedCount > 0) nodes.toggleChecked(row.index)
                        else if (AppInfo.mock) nodes.selected = row.index
                        else Session.selectNode(row.nodeId)
                    }
                }
                TapHandler {
                    acceptedButtons: Qt.RightButton
                    onTapped: ev => { nodeMenu.id = row.nodeId; nodeMenu.name = row.name; nodeMenu.openAt(row, ev.position.x, ev.position.y) }
                }
                Rectangle {
                    anchors.fill: parent
                    radius: Theme.radiusSm + 2
                    opacity: root.dragFrom === row.index ? 0.5 : 1
                    color: row.checked ? Theme.accentSoft2 : row.selected ? Theme.accentSoft : Theme.card
                    border.width: 1
                    border.color: row.selected || row.checked ? Theme.accent : rowHover.hovered ? Theme.accentLine : Theme.cardBorder
                }
                // the tick of a chosen row takes the flag's place
                Rectangle {
                    visible: row.checked
                    x: 15; width: 18; height: 18; radius: 5; color: Theme.accent
                    anchors.verticalCenter: parent.verticalCenter
                    NextboxIcon { anchors.centerIn: parent; name: "check"; size: 12; stroke: 3; color: Theme.white }
                }
                NextboxFlag { id: flag; x: 14; opacity: row.checked ? 0 : 1; code: row.country; size: 16; anchors.verticalCenter: parent.verticalCenter }
                NextboxText { id: nm; anchors { left: flag.right; leftMargin: 10; verticalCenter: parent.verticalCenter } width: Math.min(260, row.width * 0.34); text: row.name; font.weight: Font.Bold }
                NextboxBadge { id: ty; anchors { left: nm.right; leftMargin: 10; verticalCenter: parent.verticalCenter } text: row.type; tone: "plain" }
                NextboxText { anchors { left: ty.right; leftMargin: 14; right: spd.left; rightMargin: 14; verticalCenter: parent.verticalCenter } text: row.server + (row.nic ? "  ·  " + I18n.tf("从网卡 {0} 连接", row.nic) : ""); color: Theme.text3; font.family: Theme.monoFor(text); font.pixelSize: Theme.fsSmall }
                // the download speed, when the node has one; its place stays when the group has any
                NextboxText {
                    id: spd
                    anchors { right: lat.left; rightMargin: 16; verticalCenter: parent.verticalCenter }
                    horizontalAlignment: Text.AlignRight
                    text: row.busy === 2 && row.speed <= 0 ? I18n.t("测速中") : row.speed > 0 ? Format.speed(row.speed) : row.speed < 0 ? I18n.t("测速失败") : ""
                    color: row.busy === 2 ? Theme.accent : row.speed > 0 ? Theme.text2 : Theme.text3
                    font.family: Theme.monoFor(text); font.pixelSize: Theme.fsSmall; font.weight: row.speed > 0 ? Font.DemiBold : Font.Normal
                }
                // drag by the handle to move the row (not while searching: the list is then a part of the group)
                Item {
                    id: grip
                    visible: (rowHover.hovered || gripDrag.active) && !root.query && !AppInfo.mock && nodes.checkedCount === 0
                    anchors { right: parent.right; rightMargin: 4; verticalCenter: parent.verticalCenter }
                    width: 14; height: 30
                    Accessible.name: I18n.t("拖动排序")
                    Column { anchors.centerIn: parent; spacing: 3; Repeater { model: 3; Row { spacing: 3; Repeater { model: 2; Rectangle { width: 2.5; height: 2.5; radius: 1.25; color: Theme.text3 } } } } }
                    HoverHandler { cursorShape: Qt.SizeVerCursor }
                    DragHandler {
                        id: gripDrag
                        target: null
                        xAxis.enabled: false
                        onActiveChanged: { if (active) root.dragFrom = row.index; else root.dropRow() }
                        onCentroidChanged: if (active) {
                            var y = grip.mapToItem(list.contentItem, 0, centroid.position.y).y
                            root.dragTo = Math.max(0, Math.min(nodes.count, Math.round(y / (row.height + list.spacing))))
                        }
                    }
                }
                NextboxText {
                    id: lat
                    anchors { right: parent.right; rightMargin: 22; verticalCenter: parent.verticalCenter }
                    text: row.busy === 1 ? I18n.t("测试中") : Format.latency(row.latency)
                    color: row.busy === 1 ? Theme.accent : Theme.latencyColor(row.latency)
                    font.family: Theme.mono; font.pixelSize: Theme.fsSmall; font.weight: row.latency ? Font.DemiBold : Font.Normal
                }
            }

            Column {
                visible: nodes.count === 0
                anchors.centerIn: parent
                spacing: 10
                NextboxIcon { anchors.horizontalCenter: parent.horizontalCenter; name: "nodes"; size: 36; color: Theme.text3; opacity: 0.5 }
                NextboxText { anchors.horizontalCenter: parent.horizontalCenter; text: root.query ? I18n.t("没有符合搜索的节点") : I18n.t("这个分组还没有节点"); color: Theme.text3 }
                NextboxText { visible: !root.query; anchors.horizontalCenter: parent.horizontalCenter; text: I18n.t("点「导入」粘贴节点链接，或在左侧添加订阅"); color: Theme.text3; font.pixelSize: Theme.fsSmall }
            }

            Rectangle {
                visible: root.dragFrom >= 0 && root.dragTo >= 0
                parent: list.contentItem
                z: 5
                y: root.dragTo * 52 - 4
                width: list.width; height: 2; radius: 1
                color: Theme.accent
            }

            NumberAnimation { id: flick; target: list; property: "contentY"; from: 0; to: 30000; duration: 3000; easing.type: Easing.InOutSine }
        }

        // the same nodes as cards
        GridView {
            id: cards
            visible: root.grid
            anchors { left: parent.left; right: parent.right; top: list.anchors.top; topMargin: list.anchors.topMargin; bottom: list.anchors.bottom; bottomMargin: list.anchors.bottomMargin }
            clip: true
            model: nodes
            boundsBehavior: Flickable.StopAtBounds
            readonly property int columns: Math.max(2, Math.floor(width / 210))
            cellWidth: Math.floor(width / columns)
            cellHeight: 84
            reuseItems: true
            delegate: Item {
                id: cell
                required property int index
                required property double nodeId
                required property string name
                required property string type
                required property int latency
                required property string country
                required property bool selected
                required property bool checked
                required property double speed
                required property int busy
                width: cards.cellWidth
                height: cards.cellHeight
                HoverHandler { id: cellHover }
                TapHandler {
                    onTapped: (ev) => {
                        if (ev.modifiers & Qt.ShiftModifier) nodes.checkRange(cell.index)
                        else if ((ev.modifiers & Qt.ControlModifier) || nodes.checkedCount > 0) nodes.toggleChecked(cell.index)
                        else if (AppInfo.mock) nodes.selected = cell.index
                        else Session.selectNode(cell.nodeId)
                    }
                }
                TapHandler {
                    acceptedButtons: Qt.RightButton
                    onTapped: ev => { nodeMenu.id = cell.nodeId; nodeMenu.name = cell.name; nodeMenu.openAt(cell, ev.position.x, ev.position.y) }
                }
                Rectangle {
                    anchors { fill: parent; rightMargin: 8; bottomMargin: 8 }
                    radius: Theme.radius
                    color: cell.checked ? Theme.accentSoft2 : cell.selected ? Theme.accentSoft : Theme.card
                    border.width: 1
                    border.color: cell.selected || cell.checked ? Theme.accent : cellHover.hovered ? Theme.accentLine : Theme.cardBorder
                    Rectangle {
                        visible: cell.checked
                        x: 12; y: 13; width: 18; height: 18; radius: 5; color: Theme.accent
                        NextboxIcon { anchors.centerIn: parent; name: "check"; size: 12; stroke: 3; color: Theme.white }
                    }
                    NextboxFlag { id: cflag; x: 12; y: 14; opacity: cell.checked ? 0 : 1; code: cell.country; size: 16 }
                    NextboxText { anchors { left: cflag.right; leftMargin: 8; right: parent.right; rightMargin: 12; verticalCenter: cflag.verticalCenter } text: cell.name; font.weight: Font.Bold }
                    NextboxBadge { x: 12; anchors { bottom: parent.bottom; bottomMargin: 12 } text: cell.type; tone: "plain" }
                    NextboxText {
                        anchors { right: parent.right; rightMargin: 12; bottom: parent.bottom; bottomMargin: 13 }
                        text: cell.busy === 1 ? I18n.t("测试中") : cell.busy === 2 ? I18n.t("测速中") : (cell.speed > 0 ? Format.speed(cell.speed) + "  ·  " : "") + Format.latency(cell.latency)
                        color: cell.busy ? Theme.accent : Theme.latencyColor(cell.latency)
                        font.family: Theme.mono; font.pixelSize: Theme.fsSmall; font.weight: cell.latency ? Font.DemiBold : Font.Normal
                    }
                }
            }
        }

        // what can be done with the ticked rows
        Rectangle {
            id: selectionBar
            visible: nodes.checkedCount > 0
            anchors { left: parent.left; right: parent.right; bottom: parent.bottom }
            height: 46
            radius: Theme.radius
            color: Theme.card
            border.width: 1
            border.color: Theme.accentLine
            NextboxText { x: 16; anchors.verticalCenter: parent.verticalCenter; text: I18n.t("已选 ") + nodes.checkedCount + I18n.t(" 个"); font.weight: Font.Bold }
            Row {
                anchors { right: parent.right; rightMargin: 10; verticalCenter: parent.verticalCenter }
                spacing: 8
                NextboxButton { small: true; text: I18n.t("全选"); onClicked: nodes.checkAll() }
                NextboxButton { small: true; icon: "zap"; text: I18n.t("测延迟"); onClicked: Session.testNodes(nodes.checkedIds(), false) }
                NextboxButton { small: true; icon: "gauge"; text: I18n.t("测速"); onClicked: Api.testSpeed(nodes.checkedIds()).catch(Session.fail) }
                NextboxButton { small: true; icon: "copy"; text: I18n.t("复制链接"); onClicked: root.copyLinks(nodes.checkedIds()) }
                NextboxButton { small: true; icon: "ethernet"; text: I18n.t("出站网卡"); onClicked: nicDialog.ask(nodes.checkedIds()) }
                NextboxButton { small: true; icon: "route"; text: I18n.t("组成链式代理"); enabled: nodes.checkedCount >= 2; onClicked: { chainEditor.create(nodes.checkedIds()); nodes.clearChecked() } }
                NextboxButton {
                    small: true; icon: "trash"; text: I18n.t("删除"); kind: "danger"
                    onClicked: { var ids = nodes.checkedIds(); root.askDelete(ids, I18n.t("删除选中的 ") + ids.length + I18n.t(" 个节点？"), I18n.t("删除后无法恢复。"), () => { nodes.clearChecked(); return Api.deleteProfiles(ids) }) }
                }
                NextboxButton { small: true; kind: "ghost"; text: I18n.t("取消"); onClicked: nodes.clearChecked() }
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
        // its services were checked before: the menu opens the results
        property int rev: 0
        readonly property bool checked: { rev; var p = Session.profiles.find(x => x.id === id); return !!(p && p.unlockAt) }
        items: [
            { label: I18n.t("使用这个节点"), icon: "check", run: () => Session.selectNode(nodeMenu.id) },
            { label: I18n.t("测延迟"), icon: "zap", run: () => Session.testNodes([nodeMenu.id], false) },
            { label: I18n.t("测速"), icon: "gauge", run: () => Api.testSpeed([nodeMenu.id]).catch(Session.fail) },
            { label: nodeMenu.checked ? I18n.t("解锁结果…") : I18n.t("检测解锁"), icon: "globe", run: () => { if (nodeMenu.checked) unlockDialog.show(nodeMenu.id); else unlockDialog.check(nodeMenu.id) } },
            { separator: true },
            { label: I18n.t("编辑"), icon: "edit", run: () => root.editNode(nodeMenu.id) },
            { label: I18n.t("复制链接"), icon: "copy", run: () => root.copyLinks([nodeMenu.id]) },
            { label: I18n.t("出站网卡"), icon: "ethernet", run: () => nicDialog.ask([nodeMenu.id]) },
            { label: I18n.t("多选"), icon: "list", run: () => { var i = root.shownProfiles().findIndex(p => p.id === nodeMenu.id); if (i >= 0) nodes.toggleChecked(i) } },
            { separator: true },
            { label: I18n.t("删除"), icon: "trash", danger: true, run: () => root.askDelete([nodeMenu.id], I18n.t("删除节点「") + nodeMenu.name + "」？", "", () => Api.deleteProfiles([nodeMenu.id])) }
        ]
    }
    function copyLinks(ids) {
        Api.exportLinks(ids).then(function (text) {
            AppInfo.setClipboardText(text)
            Session.notice(I18n.t("已复制 ") + text.split("\n").filter(l => l).length + I18n.t(" 条链接"), "success")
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
    // Ctrl+V anywhere on the page imports what the clipboard holds (a text field keeps its own paste)
    Shortcut { sequences: [StandardKey.Paste]; enabled: root.visible && root.view === "nodes" && !AppInfo.mock; onActivated: Session.importClipboard(AppInfo.clipboardText()) }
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
                    NextboxText { anchors.verticalCenter: parent.verticalCenter; text: svc.modelData.name; font.weight: Font.DemiBold }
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
