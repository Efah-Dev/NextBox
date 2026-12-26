import QtQuick
import QtQuick.Controls.Basic
import NextBox
import "../Format.js" as Format
import "../Places.js" as Places
import "../Keyed.js" as Keyed

// 分组代理: groups of nodes that pick one of their members by themselves
// (the fastest, the first that works) or by hand. A group can be used for
// the connection instead of a single node, or be the target of routing rules.
Item {
    id: root
    // a group was saved in the editor (new or changed): the group as the core keeps it
    signal saved(var policy)
    // the editor for a new group, from elsewhere (分流规则 → 去向 → 新建分组代理…)
    function create(startMode) { editor.edit(null, startMode || "auto") }
    function probe(what) {
        if (what === "edit") { editor.edit(null); editor.setMode("speed") }
        // the two kinds of 节点来源 that came later: by words (with the regions among them), and a whole group
        else if (what === "keyword") { editor.edit(null); editor.match = "keyword"; keyword.text = "jp,香港 iepl"; editor.keywordText = keyword.text; editor.suggest() }
        else if (what === "all") { editor.edit(null); editor.match = "all"; editor.scope = 1; editor.suggest() }
        // a group whose members are picked by hand; manual:<words> with that typed into the search of the nodes
        else if (what === "manual") editor.edit(null, "select")
        else if (what.indexOf("manual:") === 0) { editor.edit(null, "select"); editor.search = what.slice(7); memberSearch.text = editor.search }
        else if (what === "test") probeLater.start()
        else if (what === "drag") { probe("cards"); owner = 0; Session.testing = false; probeDrag.start() }
        else if (what === "cards") {
            var n = (id, name, country, latency) => ({ id: id, name: name, country: country, latency: latency, type: "vless" })
            Session.policies = [
                { id: 1, name: "日本 IEPL", mode: "auto", match: "country", country: "JP", groupId: 0, interval: 10, now: 11, selected: 0, pinned: 0, rules: 2, nodes: [n(11, "Tokyo 01 IEPL", "JP", 62), n(12, "日本 东京 02", "JP", 71), n(13, "大阪 03", "JP", 80), n(14, "东京 家宽 04", "JP", -1)] },
                { id: 2, name: "香港 下载最快", mode: "speed", match: "country", country: "HK", groupId: 0, now: 0, selected: 0, pinned: 21, rules: 0, nodes: [n(21, "HK 移动优化 05", "HK", 41), n(22, "香港 IEPL 06", "HK", 48)] },
                { id: 3, name: "常用 手选", mode: "select", match: "manual", groupId: 0, now: 0, selected: 0, pinned: 0, rules: 0, nodes: [n(31, "Los Angeles 01", "US", 160), n(32, "SG-Premium 03", "SG", 58)] }]
            Session.selectedPolicy = 1
            Session.speeds = { 11: { id: 11, speed: 12582912 }, 12: { id: 12, speed: 8808038 }, 13: { id: 13, speed: 0, error: "HTTP 403", reason: "http:403" }, 21: { id: 21, speed: 22334668 }, 22: { id: 22, speed: 18874368 } }
            Session.speedRev++
            setOpen(2, true); setOpen(3, true); setSort(1, "latency")
            Session.testTotal = 6; Session.testDone = 4; Session.testing = true
            owner = 1; ownerKind = "latency"
        }
    }
    readonly property var modes: [
        { value: "select", label: I18n.t("手动选择") }, { value: "auto", label: I18n.t("自动选延迟最低") },
        { value: "fallback", label: I18n.t("故障转移") }, { value: "speed", label: I18n.t("自动选下载最快") }
    ]
    function modeLabel(m) { var o = modes.find(x => x.value === m); return o ? o.label : m }
    function matchText(p) {
        var scope = p.groupId ? "「" + (Session.groupName(Session.groupList.find(g => g.id === p.groupId) || { name: I18n.t("已删除的分组") })) + I18n.t("」里") : I18n.t("全部分组里")
        if (p.match === "country") return scope + I18n.t("位于") + Places.name(p.country, Session.language) + I18n.t("的节点")
        if (p.match === "keyword") return scope + I18n.t("名称包含「") + p.keyword + I18n.t("」的节点")
        if (p.match === "all") return scope + I18n.t("的全部节点")
        return I18n.t("手动选定的节点")
    }

    // the third card dragged to where the first one is, by the same calls the grip makes
    Timer { id: probeDrag; interval: 700; onTriggered: { root.dragStart(Session.policies[2], 2); later2.start() } }
    Timer { id: later2; interval: 500; onTriggered: { var top = root.mapToItem(null, 0, 0); root.dragMove(top.x + 300, top.y + 70) } }
    Timer { id: probeLater; interval: 1500; onTriggered: if (Session.policies.length) root.testLatency(Session.policies[0]) }
    // ---- The cards are kept. Session.policies is a new list whenever one group
    // changes; a card made anew each time lost the pointer on it, and a group
    // moved to another place was simply there. The cards are a model of the
    // groups' ids (cardIds), changed to match the list (Keyed.js); a card finds
    // its group by its id (policyById). A group that moved glides to its place.
    ListModel { id: cardIds }
    property var cardOrder: []
    property var policyById: ({})
    readonly property var noPolicy: ({ id: 0, name: "", mode: "select", match: "manual", groupId: 0, now: 0, selected: 0, pinned: 0, rules: 0, nodes: [] })
    readonly property var noNode: ({ id: 0, name: "", country: "", latency: 0, type: "" })
    property bool reordering: false
    Timer { id: reordered; interval: Motion.base + 60; onTriggered: root.reordering = false }
    function syncCards() {
        var ix = Keyed.index(Session.policies), before = cardOrder.join(" ")
        // first the cards whose group is gone (while their group is still known), then
        // the groups as they are now, then the new cards and the new order
        Keyed.drop(cardIds, cardOrder, ix.keys)
        var kept = cardOrder.join(" ")
        policyById = ix.map
        var moved = kept !== "" && kept !== ix.keys.filter(function (k) { return cardOrder.indexOf(k) >= 0 }).join(" ")
        if (moved) { reordering = true; reordered.restart() }
        Keyed.place(cardIds, cardOrder, ix.keys)
    }
    Component.onCompleted: syncCards()
    // ---- what a card remembers. The list of groups is replaced whenever one of them
    // changes (a test result, a member picked, the connection), and the cards with it:
    // what a card knew by itself (open or closed) was lost each time.
    property var opened: ({})           // group id → open or closed, once it was changed by hand
    function isOpen(id, used) { var v = opened[id]; return v === undefined ? used : v }   // the group in use starts open
    function setOpen(id, on) { var m = Object.assign({}, opened); m[id] = on; opened = m }
    property var sorts: ({})            // group id → "latency" | "speed": the order its members are shown in
    function setSort(id, by) { var m = Object.assign({}, sorts); m[id] = by; sorts = m }
    readonly property int most: 60      // the most members a card lists
    readonly property int perNode: Session.settings.speedTestMb || 100

    // results as they come in: the list itself is only read again when the test is over
    property var lat: ({})
    property int rev: 0
    function latencyOf(n) { rev; var v = lat[n.id]; return v === undefined ? n.latency : v }
    function speedOf(id) { Session.speedRev; var r = Session.speeds[id]; return r ? (r.speed > 0 ? r.speed : -1) : 0 }
    function ordered(nodes, by) {
        rev; Session.speedRev
        if (!by) return nodes
        var l = nodes.slice()
        if (by === "latency") l.sort((x, y) => (latencyOf(x) > 0 ? latencyOf(x) : 1e9) - (latencyOf(y) > 0 ? latencyOf(y) : 1e9))
        else l.sort((x, y) => Math.max(0, speedOf(y.id)) - Math.max(0, speedOf(x.id)))
        return l
    }
    // one test at a time, whoever started it; owner is the card that did (0: somewhere else)
    readonly property bool busy: Session.testing || Session.speedTesting
    property double owner: 0
    property string ownerKind: ""
    onBusyChanged: if (!busy) { owner = 0; ownerKind = ""; Session.loadPolicies() }
    Connections {
        target: Session
        function onNodeResult(id, latency) { root.lat[id] = latency; root.rev++ }
        function onPoliciesChanged() { root.lat = ({}); root.rev++; root.syncCards() }
    }
    function testLatency(p) {
        if (busy || !p.nodes.length) return
        owner = p.id; ownerKind = "latency"; setOpen(p.id, true)
        // (not as a whole group: the order of the subscriptions these nodes are in stays as it is)
        Session.testNodes(p.nodes.map(n => n.id), false)
    }
    function testSpeed(p) {
        if (busy || !p.nodes.length) return
        askSpeed(p.nodes.map(n => n.id), function (ids) { root.owner = p.id; root.ownerKind = "speed"; root.setOpen(p.id, true); Api.testSpeed(ids).catch(Session.fail) })
    }
    // a download test of ids: started at once with a word on the traffic, asked first above 1 GB
    function askSpeed(ids, go) {
        if (!ids.length) return
        var mb = ids.length * perNode
        if (mb > 1024) { speedAsk.ids = ids; speedAsk.go = go; speedAsk.mb = mb; speedAsk.open(); return }
        Session.notice(I18n.tf("测 {0} 个节点的下载速度，最多用 {1} MB 流量", ids.length, mb), "info")
        go(ids)
    }
    // a click on a member: use it (a hand-picked group), or hold the group at it and let go again
    function pick(p, id, pinned) {
        var done = p.mode === "select" ? Api.selectPolicyNode(p.id, id) : Api.pinPolicyNode(p.id, pinned ? 0 : id)
        done.then(Session.loadPolicies, Session.fail)
    }

    // ---- the order of the groups: a card is dragged by its grip, or moved from its menu.
    // While one is dragged every card is closed, so each is one row of the same height
    // and the place it would go to follows from where the pointer is.
    property double dragId: 0           // the group being dragged; 0 = none
    property string dragName: ""
    property int dragFrom: -1
    property int dragTo: -1
    property Item listItem: null        // what the cards lie in
    property real firstY: 0             // where the first card starts in it
    readonly property real step: 72     // a closed card and the gap after it
    property real ghostY: 0             // the dragged card and the line where it would go, in this panel
    property real lineY: 0
    function dragStart(p, index) { dragId = p.id; dragName = p.name; dragFrom = index; dragTo = index }
    function dragMove(sceneX, sceneY) {
        if (!dragId || !listItem) return
        var y = listItem.mapFromItem(null, sceneX, sceneY).y
        dragTo = Math.max(0, Math.min(Session.policies.length - 1, Math.round((y - firstY - 31) / step)))
        ghostY = root.mapFromItem(null, sceneX, sceneY).y - 31
        var edge = firstY + (dragTo + (dragTo > dragFrom ? 1 : 0)) * step - 6
        lineY = root.mapFromItem(listItem, 0, edge).y
    }
    function dragEnd() {
        var id = dragId, from = dragFrom, to = dragTo
        dragId = 0; dragFrom = -1; dragTo = -1
        if (id && to >= 0 && to !== from) move(id, to)
    }
    function move(id, to) { if (!AppInfo.mock) Api.movePolicy(id, to).then(Session.loadPolicies, Session.fail) }
    Item {
        z: 5
        anchors.fill: parent
        visible: root.dragId !== 0
        // where it would go
        Rectangle {
            x: 0; y: root.lineY; width: parent.width; height: 3; radius: 1.5; color: Theme.accent
            opacity: root.dragTo !== root.dragFrom ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Motion.fast } }
            Behavior on y { enabled: root.dragId !== 0; NumberAnimation { duration: Motion.fast; easing.type: Easing.OutCubic } }
        }
        // the card under the pointer
        Rectangle {
            x: 6; y: root.ghostY; width: parent.width - 6; height: 62
            radius: Theme.radius
            color: Theme.cardSolid
            border.width: 1.5; border.color: Theme.accent
            opacity: 0.94
            NextboxIcon { x: 10; anchors.verticalCenter: parent.verticalCenter; name: "grip"; size: 14; color: Theme.accent }
            NextboxText { x: 36; anchors.verticalCenter: parent.verticalCenter; text: root.dragName; font.weight: Font.Bold; font.pixelSize: Theme.fsTitle }
        }
    }

    Item {
        id: bar
        width: parent.width
        height: Theme.control
        NextboxText { anchors.verticalCenter: parent.verticalCenter; text: Session.policies.length + I18n.t(" 个分组代理"); font.weight: Font.Bold; font.pixelSize: Theme.fsTitle }
        Row {
            anchors.right: parent.right
            spacing: 8
            NextboxButton { visible: Session.selectedPolicy !== 0; text: I18n.t("改回使用单个节点"); onClicked: Session.usePolicy(0) }
            NextboxButton { kind: "primary"; icon: "plus"; text: I18n.t("新建分组代理"); onClicked: editor.edit(null) }
        }
    }

    NextboxScroll {
        anchors { left: parent.left; right: parent.right; top: bar.bottom; topMargin: 12; bottom: parent.bottom }
        spacing: 10
        // (only while the order changes: a card that opens also moves the ones below it, and those must follow it at once)
        move: root.reordering ? cardMove : null
        Transition { id: cardMove; NumberAnimation { properties: "y"; duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut } }
        Item {
            visible: Session.policies.length === 0
            width: parent.width
            height: emptyBlock.height + 40
            Column {
                id: emptyBlock
                y: 28
                width: parent.width
                spacing: 20
                Column {
                    width: parent.width
                    spacing: 8
                    Rectangle {
                        anchors.horizontalCenter: parent.horizontalCenter
                        width: 56; height: 56; radius: 16; color: Theme.accentSoft
                        NextboxIcon { anchors.centerIn: parent; name: "layers"; size: 28; color: Theme.accent }
                    }
                    NextboxText { anchors.horizontalCenter: parent.horizontalCenter; text: I18n.t("把几个节点编成一组，让它自己挑"); font.weight: Font.Bold; font.pixelSize: Theme.fsTitle }
                    NextboxText {
                        anchors.horizontalCenter: parent.horizontalCenter
                        width: Math.min(parent.width, 460); horizontalAlignment: Text.AlignHCenter; wrapMode: Text.Wrap; color: Theme.text3
                        text: I18n.t("一组节点可以代替单个节点用来连接，也可以当分流规则的去向。选一种开始：")
                    }
                }
                Row {
                    id: starters
                    width: parent.width
                    spacing: 12
                    Repeater {
                        model: [
                            { mode: "auto", icon: "zap", title: I18n.t("延迟最低"), text: I18n.t("定时测延迟，自动用最快的那个节点。") },
                            { mode: "fallback", icon: "swap", title: I18n.t("故障转移"), text: I18n.t("按顺序用第一个能连上的，坏了自动换下一个。") },
                            { mode: "select", icon: "check", title: I18n.t("手动指定"), text: I18n.t("把常用节点收在一起，自己点选用哪个。") }
                        ]
                        NextboxPressable {
                            id: starter
                            required property var modelData
                            width: (starters.width - 24) / 3
                            height: starterBody.height + 32
                            Accessible.name: modelData.title
                            onClicked: editor.edit(null, modelData.mode)
                            Rectangle {
                                anchors.fill: parent; radius: Theme.radius
                                color: Theme.card; border.width: 1
                                border.color: starter.hovered ? Theme.accent : Theme.cardBorder
                                Behavior on border.color { ColorAnimation { duration: Motion.fast } }
                            }
                            Column {
                                id: starterBody
                                x: 16; y: 16; width: parent.width - 32; spacing: 8
                                Rectangle {
                                    width: 40; height: 40; radius: 10; color: Theme.accentSoft
                                    NextboxIcon { anchors.centerIn: parent; name: starter.modelData.icon; size: 20; color: Theme.accent }
                                }
                                NextboxText { text: starter.modelData.title; font.weight: Font.Bold }
                                NextboxText { width: parent.width; height: 36; wrapMode: Text.Wrap; maximumLineCount: 2; color: Theme.text3; font.pixelSize: Theme.fsSmall; text: starter.modelData.text }
                                NextboxText { text: I18n.t("用这个新建") + " ›"; color: Theme.accent; font.weight: Font.Bold; font.pixelSize: Theme.fsSmall }
                            }
                        }
                    }
                }
            }
        }
        Repeater {
            model: cardIds
            Rectangle {
                id: card
                required property string uid
                readonly property var modelData: root.policyById[uid] || root.noPolicy
                required property int index
                readonly property double pid: modelData.id
                readonly property bool used: Session.selectedPolicy === pid
                readonly property bool open: root.dragId === 0 && root.isOpen(pid, used)
                // Closing, the card keeps what is in it until it has closed (it does
                // not shrink around nothing): bodyOn follows open, late on the way out.
                property bool bodyOn: false
                onOpenChanged: { if (open) { closed.stop(); bodyOn = true } else closed.restart() }
                Timer { id: closed; interval: Motion.base; onTriggered: if (!card.open) card.bodyOn = false }
                function place() { if (index === 0) { root.listItem = parent; root.firstY = y } }
                Component.onCompleted: { bodyOn = open; place() }
                onYChanged: place()
                onIndexChanged: place()
                opacity: root.dragId === pid ? 0.4 : 1
                Behavior on opacity { NumberAnimation { duration: Motion.fast } }
                readonly property bool auto: modelData.mode !== "select"
                // an automatic group held at one member (固定): its tests go on, it does not switch
                readonly property bool hasPin: auto && !!modelData.pinned && modelData.nodes.some(n => n.id === modelData.pinned)
                // the member in use: the fixed one, the one the core has picked, the one chosen by
                // hand; a hand-picked group nobody chose in yet uses its first member
                readonly property double nowId: {
                    var id = hasPin ? modelData.pinned : (modelData.now || (auto ? 0 : modelData.selected))
                    if (!id && !auto && modelData.nodes.length) id = modelData.nodes[0].id
                    return id || 0
                }
                readonly property var nowNode: modelData.nodes.find(n => n.id === nowId) || null
                // this card started the test that runs
                readonly property bool mine: root.owner === pid && root.busy
                readonly property string sortBy: root.sorts[pid] || ""
                readonly property var shown: root.ordered(modelData.nodes, sortBy).slice(0, root.most)
                width: parent.width
                height: head.height + (open ? body.height + 8 : 0)
                radius: Theme.radius
                color: Theme.card
                border.width: 1
                border.color: used ? Theme.accent : Theme.cardBorder
                Behavior on border.color { ColorAnimation { duration: Motion.fast } }
                clip: true
                Behavior on height { NumberAnimation { duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut } }

                Item {
                    id: head
                    width: parent.width; height: 62
                    TapHandler { onTapped: root.setOpen(card.pid, !card.open) }
                    // the grip: press and drag to put the group somewhere else in the list
                    Item {
                        id: grip
                        visible: Session.policies.length > 1
                        x: 2; width: 22; height: parent.height
                        Accessible.role: Accessible.Button
                        Accessible.name: I18n.t("拖动调整顺序")
                        NextboxIcon { anchors.centerIn: parent; name: "grip"; size: 14; color: gripHover.hovered || gripDrag.active ? Theme.accent : Theme.text3; Behavior on color { ColorAnimation { duration: Motion.fast } } }
                        HoverHandler { id: gripHover; cursorShape: gripDrag.active ? Qt.ClosedHandCursor : Qt.OpenHandCursor }
                        DragHandler {
                            id: gripDrag
                            target: null
                            dragThreshold: 3
                            onActiveChanged: {
                                if (active) { root.dragStart(card.modelData, card.index); root.dragMove(centroid.scenePosition.x, centroid.scenePosition.y) }
                                else root.dragEnd()
                            }
                            onCentroidChanged: if (active) root.dragMove(centroid.scenePosition.x, centroid.scenePosition.y)
                        }
                    }
                    NextboxIcon { id: twist; x: grip.visible ? 28 : 14; anchors.verticalCenter: parent.verticalCenter; name: "chevron"; size: 13; color: Theme.text3; rotation: card.open ? 90 : 0; Behavior on rotation { NumberAnimation { duration: Motion.base } } }
                    Column {
                        anchors { left: twist.right; leftMargin: 10; right: buttons.left; rightMargin: 10; verticalCenter: parent.verticalCenter }
                        spacing: 2
                        Row {
                            spacing: 8
                            NextboxText { text: card.modelData.name; font.weight: Font.Bold; font.pixelSize: Theme.fsTitle }
                            NextboxBadge { text: root.modeLabel(card.modelData.mode); tone: "plain"; anchors.verticalCenter: parent.verticalCenter }
                            NextboxBadge { visible: card.used; text: I18n.t("连接正在使用"); anchors.verticalCenter: parent.verticalCenter }
                            NextboxBadge { visible: card.modelData.rules > 0; text: card.modelData.rules + I18n.t(" 条规则使用"); tone: "plain"; anchors.verticalCenter: parent.verticalCenter }
                        }
                        NextboxText {
                            width: parent.width
                            readonly property int nowLatency: card.nowNode ? root.latencyOf(card.nowNode) : 0
                            text: (card.hasPin && card.nowNode ? I18n.t("已固定 ") + Session.bareName(card.nowNode.name) + I18n.t(" · 测试照常进行，但不自动切换")
                                   : (card.nowNode ? I18n.t("现在走 ") + Session.bareName(card.nowNode.name) + (nowLatency > 0 ? " · " + nowLatency + " ms" : "") + " · " : "") + root.matchText(card.modelData))
                            color: Theme.text3; font.pixelSize: Theme.fsSmall
                        }
                    }
                    Row {
                        id: buttons
                        anchors { right: parent.right; rightMargin: 12; verticalCenter: parent.verticalCenter }
                        spacing: 6
                        // back to choosing by itself, here and not only on the member's row
                        NextboxButton { visible: card.hasPin; small: true; text: I18n.t("恢复自动"); onClicked: Api.pinPolicyNode(card.pid, 0).then(Session.loadPolicies, Session.fail) }
                        NextboxButton { small: true; kind: card.used ? "normal" : "primary"; text: card.used ? I18n.t("停止使用") : I18n.t("用它连接"); enabled: card.modelData.nodes.length > 0; onClicked: Session.usePolicy(card.used ? 0 : card.pid) }
                        NextboxButton { small: true; icon: "edit"; Accessible.name: I18n.t("编辑"); onClicked: editor.edit(card.modelData) }
                        NextboxButton { id: moreButton; small: true; icon: "more"; Accessible.name: I18n.t("更多"); onClicked: { cardMenu.target = card.modelData; cardMenu.at = card.index; cardMenu.openAt(moreButton, moreButton.width - cardMenu.width, moreButton.height + 4) } }
                    }
                }
                Column {
                    id: body
                    y: head.height
                    x: 12; width: parent.width - 24
                    // (it fades with the card's opening and closing)
                    opacity: card.open ? 1 : 0
                    Behavior on opacity { NumberAnimation { duration: card.open ? Motion.base : Motion.fast } }
                    Rectangle { width: parent.width; height: 1; color: Theme.line }
                    // the tests of this group and the order its members are shown in
                    Item {
                        visible: card.bodyOn
                        width: parent.width; height: 44
                        NextboxText {
                            anchors.verticalCenter: parent.verticalCenter
                            text: card.modelData.nodes.length + I18n.t(" 个节点") + (card.modelData.nodes.length > root.most ? I18n.tf("，显示前 {0} 个", root.most) : "")
                            color: Theme.text3; font.pixelSize: Theme.fsSmall
                        }
                        Row {
                            anchors { right: parent.right; verticalCenter: parent.verticalCenter }
                            spacing: 6
                            NextboxButton {
                                readonly property bool running: card.mine && root.ownerKind === "latency"
                                small: true; kind: running ? "primary" : "normal"; icon: running ? "close" : "zap"
                                text: running ? I18n.t("停止") + " · " + Session.testDone + " / " + Session.testTotal : I18n.t("测延迟")
                                enabled: running || (!root.busy && card.modelData.nodes.length > 0)
                                Accessible.description: root.busy && !running ? I18n.t("另一个测试正在进行") : I18n.t("测这一组节点的延迟")
                                onClicked: running ? Api.stopTest() : root.testLatency(card.modelData)
                            }
                            NextboxButton {
                                readonly property bool running: card.mine && root.ownerKind === "speed"
                                small: true; kind: running ? "primary" : "normal"; icon: running ? "close" : "download"
                                text: running ? I18n.t("停止") + " · " + Session.speedDone + " / " + Session.speedTotal : I18n.t("测下载")
                                enabled: running || (!root.busy && card.modelData.nodes.length > 0)
                                Accessible.description: root.busy && !running ? I18n.t("另一个测试正在进行") : I18n.t("测这一组节点的下载速度")
                                onClicked: running ? Api.stopTest() : root.testSpeed(card.modelData)
                            }
                            NextboxButton { small: true; kind: card.sortBy === "latency" ? "normal" : "ghost"; icon: card.sortBy === "latency" ? "sort-asc" : "sort"; text: I18n.t("按延迟"); Accessible.description: I18n.t("只改变这张卡片里的显示顺序"); onClicked: root.setSort(card.pid, card.sortBy === "latency" ? "" : "latency") }
                            NextboxButton { small: true; kind: card.sortBy === "speed" ? "normal" : "ghost"; icon: card.sortBy === "speed" ? "sort-desc" : "gauge"; text: I18n.t("按下载"); Accessible.description: I18n.t("只改变这张卡片里的显示顺序"); onClicked: root.setSort(card.pid, card.sortBy === "speed" ? "" : "speed") }
                        }
                    }
                    // how far this card's test is
                    Rectangle {
                        visible: card.bodyOn && card.mine
                        width: parent.width; height: 3; radius: 1.5; color: Theme.line
                        Rectangle {
                            readonly property real part: root.ownerKind === "speed" ? (Session.speedTotal ? Session.speedDone / Session.speedTotal : 0) : (Session.testTotal ? Session.testDone / Session.testTotal : 0)
                            width: parent.width * part; height: 3; radius: 1.5; color: Theme.accent
                            Behavior on width { NumberAnimation { duration: Motion.base } }
                        }
                    }
                    Item { visible: card.bodyOn; width: 1; height: 4 }
                    Repeater {
                        // (as many rows as there are members, each finding its member by its place:
                        // the rows stay when the list is read again, and so does the pointer's tint)
                        model: card.bodyOn ? card.shown.length : 0
                        Item {
                            id: member
                            required property int index
                            readonly property var modelData: card.shown[index] || root.noNode
                            readonly property bool now: card.nowId === modelData.id
                            readonly property bool pinned: card.hasPin && card.modelData.pinned === modelData.id
                            readonly property int latency: root.latencyOf(modelData)
                            readonly property double speed: root.speedOf(modelData.id)
                            width: body.width; height: 34
                            Accessible.role: Accessible.Button
                            Accessible.name: Session.bareName(modelData.name)
                            // the whole row: use this member (a hand-picked group), or hold the group at it and let go again
                            HoverHandler { id: mh; cursorShape: Qt.PointingHandCursor }
                            TapHandler { onTapped: root.pick(card.modelData, member.modelData.id, member.pinned) }
                            NextboxTip {
                                visible: mh.hovered
                                text: !card.auto ? (member.now ? I18n.t("正在使用这个节点") : I18n.t("使用这个节点"))
                                    : member.pinned ? I18n.t("已固定，点一下恢复自动选择") : I18n.t("固定使用这个节点（测试照常进行，但不自动切换）")
                            }
                            NextboxTint { radius: Theme.radiusSm; color: Theme.hover; shown: mh.hovered && !member.now }
                            NextboxTint { radius: Theme.radiusSm; color: Theme.accentSoft; shown: member.now }
                            NextboxIcon { visible: member.pinned; x: 8; anchors.verticalCenter: parent.verticalCenter; name: "pin"; size: 14; color: Theme.accent }
                            NextboxFlag { id: mf; visible: !member.pinned; x: 8; code: member.modelData.country || Places.guess(member.modelData.name); size: 14; anchors.verticalCenter: parent.verticalCenter }
                            NextboxText {
                                anchors { left: parent.left; leftMargin: 30; right: mright.left; rightMargin: 8; verticalCenter: parent.verticalCenter }
                                text: Session.bareName(member.modelData.name)
                                color: member.now ? Theme.accent : Theme.text
                                Behavior on color { ColorAnimation { duration: Motion.fast } }
                                font.weight: member.now ? Font.Bold : Font.Medium
                            }
                            Row {
                                id: mright
                                anchors { right: parent.right; rightMargin: 8; verticalCenter: parent.verticalCenter }
                                spacing: 8
                                NextboxBadge { visible: member.pinned; text: I18n.t("已固定"); anchors.verticalCenter: parent.verticalCenter }
                                NextboxBadge { visible: member.now && !member.pinned; text: I18n.t("使用中"); tone: "good"; anchors.verticalCenter: parent.verticalCenter }
                                // the download speed (or, failed, why in a word) and the latency, each in its own column
                                NextboxText {
                                    width: 96; horizontalAlignment: Text.AlignRight; anchors.verticalCenter: parent.verticalCenter
                                    text: member.speed > 0 ? "↓ " + Format.speed(member.speed) : member.speed < 0 ? (Session.speedWhy(member.modelData.id) || I18n.t("失败")) : "—"
                                    color: member.speed < 0 ? Theme.bad : member.speed > 0 ? Theme.text2 : Theme.text3
                                    font.family: Theme.monoFor(text); font.pixelSize: Theme.fsSmall; font.weight: member.speed > 0 ? Theme.semiBold : Font.Medium
                                }
                                NextboxText {
                                    width: 64; horizontalAlignment: Text.AlignRight; anchors.verticalCenter: parent.verticalCenter
                                    text: Format.latency(member.latency); color: Theme.latencyColor(member.latency)
                                    font.family: Theme.monoFor(text); font.pixelSize: Theme.fsSmall
                                }
                            }
                        }
                    }
                    NextboxText { visible: card.bodyOn && card.modelData.nodes.length === 0; text: I18n.t("现在没有符合条件的节点"); color: Theme.text3; topPadding: 8 }
                }
            }
        }
    }

    // what 「⋯」 on a card offers
    NextboxMenu {
        id: cardMenu
        property var target: null
        property int at: 0
        readonly property int last: Session.policies.length - 1
        items: [
            { label: I18n.t("移到最前"), icon: "up", disabled: at <= 0, run: () => root.move(cardMenu.target.id, 0) },
            { label: I18n.t("上移"), icon: "up", disabled: at <= 0, run: () => root.move(cardMenu.target.id, cardMenu.at - 1) },
            { label: I18n.t("下移"), icon: "down", disabled: at >= last, run: () => root.move(cardMenu.target.id, cardMenu.at + 1) },
            { separator: true },
            { label: I18n.t("删除分组代理"), icon: "trash", danger: true, run: () => { removeDialog.target = cardMenu.target; removeDialog.open() } }
        ]
    }

    // a download test uses traffic: how much at most is said before a large one starts
    NextboxDialog {
        id: speedAsk
        property var ids: []
        property var go: null
        property int mb: 0
        title: I18n.t("测下载速度")
        confirmText: I18n.t("开始测试")
        NextboxText { width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.3; color: Theme.text2; text: I18n.tf("要测 {0} 个节点，最多会用 {1} 流量（每个节点最多 {2} MB，大小在「设置 → 订阅与测试」里改）。", speedAsk.ids.length, speedAsk.mb >= 1024 ? (speedAsk.mb / 1024).toFixed(1) + " GB" : speedAsk.mb + " MB", root.perNode) }
        onConfirmed: { var f = go, l = ids; close(); if (f) f(l) }
    }

    NextboxDialog {
        id: removeDialog
        property var target: null
        title: target ? I18n.t("删除分组代理「") + target.name + "」？" : ""
        confirmText: I18n.t("删除")
        NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text2; text: I18n.t("指向它的分流规则会改为使用当前节点。节点本身不会被删除。") }
        onConfirmed: { Api.deletePolicy(target.id).then(Session.loadPolicies, Session.fail); close() }
    }

    NextboxDialog {
        id: editor
        property var policy: null
        property string match: "country"
        property string mode: "auto"
        property double scope: 0
        property var picked: []
        // every node of every group, to show which ones the group gets and to pick from
        property var all: null
        property int rev: 0
        // the test started from here: which nodes it has no result for yet, and of how many
        property var waiting: ({})
        property int waitTotal: 0
        property string waitKind: ""          // "latency" or "speed"
        readonly property int waitLeft: Object.keys(waiting).length
        readonly property bool waitingNow: waitKind === "latency" ? Session.testing : waitKind === "speed" ? Session.speedTesting : false
        function startWait(kind, ids) { var w = {}; ids.forEach(function (i) { w[i] = true }); waiting = w; waitTotal = ids.length; waitKind = kind; sortKey = "" }
        function got(kind, id) {
            if (waitKind !== kind || !waiting[id]) return
            var w = Object.assign({}, waiting); delete w[id]; waiting = w
            // all in: the fastest first
            if (Object.keys(w).length === 0) sortKey = kind
        }
        property string search: ""
        property string sortKey: ""
        property string countryCode: ""
        property string keywordText: ""
        property bool nameTyped: false
        readonly property var inScope: (all || []).filter(p => p.type !== "chain" && !p.info && (!scope || p.groupId === scope))
        // Picked by hand, a chain proxy can be a member too (the core takes it as one);
        // not one with a hop that is gone, which the core would leave out.
        readonly property var pickable: (all || []).filter(p => !p.info && p.special !== 3 && (!scope || p.groupId === scope))
        readonly property var countries: {
            var n = {}
            inScope.forEach(function (p) { if (p.flag) n[p.flag] = (n[p.flag] || 0) + 1 })
            return Object.keys(n).map(c => ({ code: c, count: n[c] })).sort((x, y) => y.count - x.count)
        }
        // The nodes the group would hold. Picked by hand: the picked ones. By a
        // condition: what the core finds for the group as it stands in the editor
        // (Api.previewPolicy), asked a moment after the last change, so that the list
        // here is the list the group will have (the rule for words is the core's:
        // a comma for any, a space for all, a region by its code or name).
        property var previewed: []
        property int previewNo: 0
        readonly property string previewKey: match === "manual" ? "" : [match, scope, countryCode, keywordText.trim(), all === null ? 0 : all.length].join("\u0001")
        onPreviewKeyChanged: if (previewKey !== "") previewSoon.restart()
        property Timer previewSoon: Timer { interval: 250; onTriggered: editor.preview() }
        function draft() {
            return { id: policy ? policy.id : 0, name: name.text.trim() || "-", match: match, mode: mode, groupId: match === "manual" ? 0 : scope,
                     country: match === "country" ? countryCode.toUpperCase() : "", keyword: match === "keyword" ? keywordText.trim() : "", members: [] }
        }
        function preview() {
            if (match === "manual" || !visible) return
            var by = {}; (all || []).forEach(p => by[p.id] = p)
            if (AppInfo.mock) {
                // (the sample interface has no core: the same rule, from Search.js)
                previewed = match === "all" ? (all || []).filter(p => !p.info && p.groupId === scope) : match === "country" ? inScope.filter(p => !!countryCode && p.flag === countryCode) : keywordText.trim() ? Search.filter(inScope, keywordText) : []
                return
            }
            if ((match === "all" && !scope) || (match === "country" && !countryCode) || (match === "keyword" && !keywordText.trim())) { previewed = []; return }
            var no = ++previewNo
            Api.previewPolicy(draft()).then(function (list) {
                if (no !== editor.previewNo) return
                // (the node as the editor knows it where it does: its test results arrive there)
                editor.previewed = (list || []).map(m => by[m.id] || { id: m.id, name: m.name, shown: Session.bareName(m.name), type: m.type, latency: m.latency, flag: m.country || "" })
            }, function () { if (no === editor.previewNo) editor.previewed = [] })
        }
        readonly property var matched: {
            if (match === "manual") { var by = {}; (all || []).forEach(p => by[p.id] = p); return picked.map(id => by[id]).filter(p => p) }
            return previewed
        }
        function ordered(list) {
            rev
            if (!sortKey) return list
            var l = list.slice()
            if (sortKey === "latency") l.sort((x, y) => (x.latency > 0 ? x.latency : 1e9) - (y.latency > 0 ? y.latency : 1e9))
            else l.sort((x, y) => ((Session.speeds[y.id] || {}).speed || 0) - ((Session.speeds[x.id] || {}).speed || 0))
            return l
        }
        readonly property var listed: {
            if (match !== "manual") return ordered(matched).slice(0, 100)
            // looked for as on the node page: a comma between words for any of them, a space for all (Search.js)
            return ordered(Search.filter(pickable, search)).slice(0, 400)
        }
        // the name follows what was chosen until one is typed
        function suggest() {
            if (policy || nameTyped) return
            var how = mode === "auto" ? I18n.t("自动") : mode === "speed" ? I18n.t("下载最快") : mode === "fallback" ? I18n.t("按顺序") : I18n.t("手选")
            var whole = match === "all" ? Session.groupList.find(g => g.id === scope) : null
            name.text = match === "country" && countryCode ? Places.name(countryCode, Session.language) + " " + how : match === "keyword" && keywordText.trim() ? keywordText.trim() + " " + how
                : whole ? Session.groupName(whole) + " " + how : ""
        }
        Connections {
            target: Session
            enabled: editor.opened
            function onNodeResult(id, latency) { var p = (editor.all || []).find(x => x.id === id); if (p) { p.latency = latency; editor.rev++ } editor.got("latency", id) }
            function onNodeSpeed(id) { editor.rev++; editor.got("speed", id) }
            function onTestingChanged() { if (!Session.testing && editor.waitKind === "latency") editor.waiting = ({}) }
            function onSpeedTestingChanged() { if (!Session.speedTesting && editor.waitKind === "speed") editor.waiting = ({}) }
        }
        function loadAll() {
            if (AppInfo.mock) {
                all = [["Hong Kong 01", "HK", 48], ["Hong Kong 02", "HK", 55], ["Tokyo 01", "JP", 62], ["Tokyo 02", "JP", 71], ["Osaka 01", "JP", 80], ["Singapore 02", "SG", 85], ["Los Angeles 01", "US", 160]]
                    .map((n, i) => ({ id: i + 1, groupId: 1, name: n[0], shown: n[0], type: "vless", flag: n[1], latency: n[2] }))
                    .concat([{ id: 8, groupId: 1, name: "Hong Kong 01 → Los Angeles 01", shown: "Hong Kong 01 → Los Angeles 01", type: "chain", flag: "US", latency: 212, special: 1 }])
                if (!countryCode && countries.length) countryCode = countries[0].code
                return
            }
            Api.getProfiles(0).then(function (list) {
                list.forEach(Session.dress)
                editor.all = list
                if (!editor.countryCode && editor.countries.length) { editor.countryCode = editor.countries[0].code; country.text = editor.countryCode; editor.suggest() }
            }, function () { editor.all = [] })
        }
        // when its nodes are tested: every so many minutes, or at times of the day
        property string schedule: ""
        property int interval: 10
        property var times: []
        property int speedTop: 5
        // (a group that chooses by itself) not the nodes with a security hint
        property bool skipRisky: false
        readonly property var intervals: mode === "speed" ? [30, 60, 120, 180, 360, 720] : [1, 3, 5, 10, 15, 30, 60]
        readonly property int minEvery: mode === "speed" ? 30 : 1
        property bool customEvery: false
        function setMode(m) {
            // 下载最快 tests at 21:00 each day unless told otherwise: a download test uses traffic
            if (m === "speed" && mode !== "speed" && schedule !== "daily") { schedule = "daily"; if (!times.length) times = ["21:00"] }
            mode = m
            suggest()
            interval = Math.max(minEvery, interval)
            customEvery = intervals.indexOf(interval) < 0
        }
        function addTime(v) {
            var m = /^(\d{1,2})[:：](\d{2})$/.exec(v.trim())
            if (!m || +m[1] > 23 || +m[2] > 59) { Session.notice(I18n.t("时间写成 21:00 这样"), "error"); return false }
            var t = (m[1].length < 2 ? "0" : "") + m[1] + ":" + m[2]
            if (times.indexOf(t) < 0) times = times.concat([t]).sort()
            return true
        }
        function edit(p, startMode) {
            policy = p
            schedule = p && p.schedule === "daily" ? "daily" : ""
            interval = Math.max(p && p.mode === "speed" ? 30 : 1, p && p.interval ? p.interval : 10)
            times = p && p.times ? p.times.slice() : []
            speedTop = p && p.speedTop ? p.speedTop : 5
            skipRisky = !!(p && p.skipRisky)
            name.text = p ? p.name : ""
            match = p ? p.match : "country"
            mode = p ? p.mode : startMode || "auto"
            if (!p && startMode === "select") match = "manual"
            scope = p && p.groupId ? p.groupId : 0
            country.text = p && p.country ? p.country : ""
            keyword.text = p && p.keyword ? p.keyword : ""
            countryCode = country.text
            keywordText = keyword.text
            nameTyped = !!p
            search = ""
            memberSearch.text = ""
            sortKey = ""
            all = null
            previewed = []
            loadAll()
            picked = p && p.members ? p.members.slice() : []
            customEvery = intervals.indexOf(interval) < 0
            timeField.text = ""
            open()
        }
        title: policy ? I18n.t("编辑分组代理") : I18n.t("新建分组代理")
        confirmText: I18n.t("保存")
        width: 580
        confirmEnabled: name.text.trim() !== "" && (match === "country" ? /^[A-Za-z]{2}$/.test(countryCode) : match === "keyword" ? keywordText.trim() !== "" : match === "all" ? scope !== 0 : picked.length > 0)

        NextboxText { text: I18n.t("名称"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxTextField { id: name; width: parent.width; placeholder: I18n.t("例如：日本 自动"); onEdited: t => editor.nameTyped = t.trim() !== "" }
        NextboxText { text: I18n.t("节点来源"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxSegmented {
            width: parent.width
            value: editor.match
            options: [{ value: "country", label: I18n.t("按地区") }, { value: "keyword", label: I18n.t("按名称关键词") }, { value: "all", label: I18n.t("整个分组") }, { value: "manual", label: I18n.t("手动选定") }]
            // (a whole group is one group: the open one unless another was chosen)
            onChosen: v => { if (v === "all" && !editor.scope) editor.scope = Session.groupList.some(g => g.id === Session.currentGroupId) ? Session.currentGroupId : (Session.groupList.length ? Session.groupList[0].id : AppInfo.mock ? 1 : 0); editor.match = v; editor.suggest() }
        }
        // ---- which nodes: a region or words in the name (new nodes of the subscriptions join by themselves), or picked by hand
        Row {
            width: parent.width
            spacing: 8
            NextboxSelect {
                visible: editor.match === "country"
                width: 230
                value: editor.countryCode
                options: editor.countries.map(c => ({ value: c.code, label: Places.name(c.code, Session.language) + " · " + c.count })).concat(editor.countryCode && !editor.countries.some(c => c.code === editor.countryCode) ? [{ value: editor.countryCode, label: Places.name(editor.countryCode, Session.language) + " · 0" }] : [])
                onChosen: v => { editor.countryCode = v; country.text = v; editor.suggest() }
            }
            NextboxTextField { id: country; visible: false; width: 90; mono: true }
            NextboxTextField { id: keyword; visible: editor.match === "keyword"; width: 230; placeholder: I18n.t("例如：IPLC,洛杉矶"); onEdited: t => { editor.keywordText = t; editor.suggest() } }
            NextboxText { visible: editor.match === "all"; anchors.verticalCenter: parent.verticalCenter; text: I18n.t("范围"); color: Theme.text2 }
            NextboxSelect {
                width: editor.match === "all" ? 260 : 200
                value: editor.scope
                // (整个分组 is one group; the other kinds may look through all of them)
                readonly property var groups: AppInfo.mock ? [{ value: 1, label: I18n.t("示例订阅") }, { value: 2, label: I18n.t("手动添加") }] : Session.groupList.map(g => ({ value: g.id, label: Session.groupName(g) }))
                options: (editor.match === "all" ? [] : [{ value: 0, label: I18n.t("全部分组") }]).concat(groups)
                onChosen: v => { editor.scope = v; editor.suggest() }
            }
        }
        NextboxText {
            visible: editor.match !== "manual"
            width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsFaint
            text: editor.match === "keyword" ? I18n.t("多个词用逗号隔开表示任意一个；一个词里的空格表示同时满足；可以写地区，如 JP、日本") + " · " + I18n.t("订阅更新后自动包含新节点")
                : editor.match === "all" ? I18n.t("这个分组里的每一个节点") + " · " + I18n.t("订阅更新后自动包含新节点") : I18n.t("订阅更新后自动包含新节点")
        }
        // ---- the nodes it has now (or the ones to pick from), with their results
        Column {
            width: parent.width
            spacing: 6
            Item {
                width: parent.width; height: Theme.controlSm
                Row {
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 8
                    NextboxText { text: editor.match === "manual" ? I18n.t("挑选节点") : I18n.t("包含的节点"); font.weight: Font.Bold }
                    NextboxText { anchors.baseline: parent.children[0].baseline; text: I18n.tf("{0} 个", editor.matched.length); color: Theme.text3; font.pixelSize: Theme.fsSmall }
                }
                Row {
                    anchors { right: parent.right; verticalCenter: parent.verticalCenter }
                    spacing: 6
                    NextboxTextField { id: memberSearch; visible: editor.match === "manual"; width: 130; small: true; placeholder: I18n.t("搜索"); onEdited: t => editor.search = t }
                    // (with 手动选定 the list shows every node there is to choose from: the test is of the ticked ones)
                    NextboxButton { small: true; icon: "zap"; text: Session.testing ? I18n.t("停止测试") : editor.match === "manual" ? I18n.t("测已选的延迟") : I18n.t("测延迟"); enabled: Session.testing || (editor.matched.length > 0 && !Session.speedTesting); Accessible.description: I18n.t("测这个分组包含的节点的延迟"); onClicked: { if (Session.testing) Api.stopTest(); else { var ids = editor.matched.map(p => p.id); editor.startWait("latency", ids); Session.testNodes(ids, false) } } }
                    NextboxButton { small: true; icon: "download"; text: Session.speedTesting ? I18n.t("停止测速") : editor.match === "manual" ? I18n.t("测已选的下载") : I18n.t("测下载"); enabled: Session.speedTesting || (editor.matched.length > 0 && !Session.testing); Accessible.description: I18n.t("测这个分组包含的节点的下载速度"); onClicked: { if (Session.speedTesting) Api.stopTest(); else root.askSpeed(editor.matched.map(p => p.id), function (ids) { editor.startWait("speed", ids); Api.testSpeed(ids).catch(Session.fail) }) } }
                    NextboxButton { small: true; kind: editor.sortKey === "latency" ? "normal" : "ghost"; icon: editor.sortKey === "latency" ? "sort-asc" : "sort"; Accessible.name: I18n.t("按延迟排序"); onClicked: editor.sortKey = editor.sortKey === "latency" ? "" : "latency" }
                    NextboxButton { small: true; kind: editor.sortKey === "speed" ? "normal" : "ghost"; icon: editor.sortKey === "speed" ? "sort-desc" : "gauge"; Accessible.name: I18n.t("按下载排序"); onClicked: editor.sortKey = editor.sortKey === "speed" ? "" : "speed" }
                }
            }
            // how far the test is
            NextboxReveal {
                shown: editor.waitingNow && editor.waitTotal > 0
                width: parent.width; contentHeight: 30; gap: 6
                NextboxText { text: editor.waitKind === "speed" ? I18n.t("正在测下载速度") : I18n.t("正在测延迟"); font.weight: Font.Bold; font.pixelSize: Theme.fsSmall }
                NextboxText { anchors.right: parent.right; text: (editor.waitTotal - editor.waitLeft) + " / " + editor.waitTotal; color: Theme.text3; font.pixelSize: Theme.fsSmall; tabular: true }
                Rectangle {
                    y: 22; width: parent.width; height: 5; radius: 2.5; color: Theme.line
                    Rectangle {
                        width: parent.width * (editor.waitTotal > 0 ? (editor.waitTotal - editor.waitLeft) / editor.waitTotal : 0); height: 5; radius: 2.5; color: Theme.accent
                        Behavior on width { NumberAnimation { duration: Motion.base } }
                    }
                }
            }
            Rectangle {
                width: parent.width; height: 168
                radius: Theme.radiusSm; color: Theme.inputBg; border.width: 1; border.color: Theme.inputBorder
                NextboxText { visible: editor.listed.length === 0; anchors.centerIn: parent; text: editor.all === null ? I18n.t("正在读取…") : I18n.t("现在没有符合条件的节点"); color: Theme.text3 }
                ListView {
                    acceptedButtons: Qt.NoButton     // the wheel, the touchpad and the bar scroll; a press and drag with the mouse does not
                    ScrollBar.vertical: NextboxScrollBar {}
                    id: memberView
                    anchors { fill: parent; margins: 4 }
                    clip: true
                    // (as many rows as there are nodes, each finding its node by its place: the rows
                    // stay when a tick or a result changes the list, so a tick can be seen to come)
                    model: editor.listed.length
                    boundsBehavior: Flickable.StopAtBounds
                    delegate: Item {
                        id: pick
                        required property int index
                        readonly property var modelData: editor.listed[index] || root.noNode
                        readonly property bool manual: editor.match === "manual"
                        readonly property bool on: editor.picked.indexOf(modelData.id) >= 0
                        readonly property double speed: { editor.rev; var r = Session.speeds[modelData.id]; return r ? (r.speed > 0 ? r.speed : -1) : 0 }
                        width: memberView.width; height: 30
                        HoverHandler { id: pickHover; enabled: pick.manual }
                        TapHandler { enabled: pick.manual; onTapped: { var l = editor.picked.slice(), i = l.indexOf(pick.modelData.id); if (i >= 0) l.splice(i, 1); else l.push(pick.modelData.id); editor.picked = l } }
                        NextboxTint { radius: 6; color: Theme.hover; shown: pickHover.hovered && !(pick.manual && pick.on) }
                        NextboxTint { radius: 6; color: Theme.accentSoft; shown: pick.manual && pick.on }
                        NextboxTick { visible: pick.manual; x: 6; anchors.verticalCenter: parent.verticalCenter; checked: pick.on }
                        NextboxFlag { id: pickFlag; x: pick.manual ? 30 : 8; anchors.verticalCenter: parent.verticalCenter; code: pick.modelData.flag || ""; size: 14 }
                        NextboxText { anchors { left: pickFlag.right; leftMargin: 8; right: chainMark.visible ? chainMark.left : pickNote.left; rightMargin: 8; verticalCenter: parent.verticalCenter } text: pick.modelData.shown || pick.modelData.name }
                        // a chain proxy among the nodes: said, as the node list says it
                        NextboxBadge { id: chainMark; visible: pick.modelData.type === "chain"; anchors { right: pick.waits ? waitNote.left : pickNote.left; rightMargin: 8; verticalCenter: parent.verticalCenter } text: I18n.t("链式") }
                        readonly property bool waits: editor.waitingNow && !!editor.waiting[modelData.id]
                        Row {
                            id: waitNote
                            visible: pick.waits
                            anchors { right: parent.right; rightMargin: 8; verticalCenter: parent.verticalCenter }
                            spacing: 6
                            NextboxIcon {
                                anchors.verticalCenter: parent.verticalCenter
                                name: "refresh"; size: 12; color: Theme.accent
                                RotationAnimator on rotation { running: pick.waits; from: 0; to: 360; duration: 900 * Motion.scale; loops: Animation.Infinite }   // (a sign of work going on: it also turns with the system's animations off)
                            }
                            NextboxText { text: I18n.t("测试中"); color: Theme.accent; font.pixelSize: Theme.fsSmall; font.weight: Font.Bold }
                        }
                        Row {
                            id: pickNote
                            visible: !pick.waits
                            anchors { right: parent.right; rightMargin: 8; verticalCenter: parent.verticalCenter }
                            spacing: 10
                            NextboxText { visible: pick.speed !== 0; text: pick.speed > 0 ? "↓ " + Format.speed(pick.speed) : I18n.t("失败"); color: pick.speed > 0 ? Theme.text2 : Theme.bad; font.family: Theme.monoFor(text); font.pixelSize: Theme.fsFaint }
                            NextboxText { text: { editor.rev; return pick.modelData.latency > 0 ? pick.modelData.latency + " ms" : pick.modelData.latency < 0 ? I18n.t("超时") : "" } color: Theme.latencyColor(pick.modelData.latency); font.family: Theme.monoFor(text); font.pixelSize: Theme.fsFaint; font.weight: Theme.semiBold }
                        }
                    }
                }
            }
            NextboxText { visible: editor.match !== "manual" && editor.matched.length > 100; text: I18n.t("最多使用前 100 个节点"); color: Theme.text3; font.pixelSize: Theme.fsFaint }
        }
        NextboxText { text: I18n.t("选用方式"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxSelect { width: parent.width; value: editor.mode; options: root.modes; onChosen: v => editor.setMode(v) }
        NextboxText {
            width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; color: Theme.text3; font.pixelSize: Theme.fsFaint
            text: editor.mode === "auto" ? I18n.t("连接期间按设定的时间测试组内所有节点的延迟，使用最快的一个；延迟相差 50 ms 以内不切换，当前节点不可用时立即换用其他节点。")
                : editor.mode === "speed" ? I18n.t("按设定的时间测试下载速度，使用下载最快的节点。测下载会用掉一些流量，建议每天测一两次。")
                : editor.mode === "fallback" ? I18n.t("按设定的时间测试，使用排在最前、可用的节点；前面的节点恢复后自动换回去。适合主线路加备用线路（同 Clash 的 fallback）。")
                : I18n.t("始终使用你选定的节点，可以在分组代理卡片、节点页或托盘菜单里随时切换。")
        }
        // ---- 测试时间 (not for a group whose node is picked by hand)
        Column {
            visible: editor.mode !== "select"
            width: parent.width
            spacing: 6
            NextboxText { text: I18n.t("测试时间"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
            Row {
                spacing: 8
                NextboxSegmented { width: 190; value: editor.schedule; options: [{ value: "", label: I18n.t("按间隔") }, { value: "daily", label: I18n.t("每天定时") }]; onChosen: v => { editor.schedule = v; if (v === "daily" && !editor.times.length) editor.times = ["21:00"] } }
                NextboxSelect {
                    visible: editor.schedule !== "daily"
                    width: 120
                    value: editor.customEvery ? "custom" : String(editor.interval)
                    options: editor.intervals.map(m => ({ value: String(m), label: I18n.tf("{0} 分钟", m) })).concat([{ value: "custom", label: I18n.t("自定义") }])
                    onChosen: v => { editor.customEvery = v === "custom"; if (v !== "custom") editor.interval = Number(v) }
                }
                NextboxTextField {
                    visible: editor.schedule !== "daily" && editor.customEvery
                    width: 76; mono: true
                    text: String(editor.interval)
                    onCommitted: t => { var n = Math.round(Number(t)) || 10; editor.interval = Math.max(editor.minEvery, Math.min(1440, n)); text = String(editor.interval) }
                }
                NextboxText { visible: editor.schedule !== "daily" && editor.customEvery; anchors.verticalCenter: parent.verticalCenter; text: I18n.t("分钟"); color: Theme.text3 }
            }
            Flow {
                visible: editor.schedule === "daily"
                width: parent.width
                spacing: 6
                Repeater {
                    model: editor.times
                    Rectangle {
                        id: timeChip
                        required property string modelData
                        width: timeRow.implicitWidth + 16; height: Theme.controlSm; radius: 8
                        color: Theme.accentSoft
                        Row {
                            id: timeRow
                            anchors.centerIn: parent
                            spacing: 6
                            NextboxText { text: timeChip.modelData; color: Theme.accent; font.family: Theme.mono; font.weight: Theme.semiBold }
                            NextboxPressable {
                                anchors.verticalCenter: parent.verticalCenter
                                width: 14; height: 14
                                Accessible.name: I18n.t("删除")
                                onClicked: editor.times = editor.times.filter(x => x !== timeChip.modelData)
                                NextboxIcon { anchors.centerIn: parent; name: "close"; size: 10; color: Theme.accent }
                            }
                        }
                    }
                }
                NextboxTextField { id: timeField; width: 76; small: true; mono: true; placeholder: "21:00"; onCommitted: t => { if (t.trim() && editor.addTime(t)) text = "" } }
                NextboxButton { small: true; icon: "plus"; text: I18n.t("添加时间"); onClicked: { if (timeField.text.trim() && editor.addTime(timeField.text)) timeField.text = "" } }
            }
            NextboxText {
                width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; color: Theme.text3; font.pixelSize: Theme.fsFaint
                text: I18n.t("按间隔：连接期间每隔一段时间测试一次。每天定时：每天到了这些时间测试一次；那时没有连接就跳过，电脑睡眠时醒来后补测。")
            }
        }
        // ---- 跳过有安全提示的节点 (a group that chooses by itself)
        Item {
            visible: editor.mode !== "select"
            width: parent.width; height: Math.max(skipText.height, skipSwitch.height)
            Column {
                id: skipText
                anchors { left: parent.left; right: skipSwitch.left; rightMargin: 12; verticalCenter: parent.verticalCenter }
                spacing: 2
                NextboxText { text: I18n.t("跳过有安全提示的节点") }
                NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsFaint; text: I18n.t("未加密、跳过证书验证或加密方式过时的节点") }
            }
            NextboxSwitch { id: skipSwitch; anchors { right: parent.right; verticalCenter: parent.verticalCenter } checked: editor.skipRisky; onToggled: on => editor.skipRisky = on }
        }
        // ---- 测下载: the nodes with the lowest latency get a download test
        Column {
            visible: editor.mode === "speed"
            width: parent.width
            spacing: 6
            NextboxText { text: I18n.t("测下载"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
            Row {
                spacing: 8
                NextboxText { anchors.verticalCenter: parent.verticalCenter; text: I18n.t("延迟最低的前") }
                NextboxSelect { width: 90; value: editor.speedTop; options: [3, 5, 8, 10].map(n => ({ value: n, label: I18n.tf("{0} 个", n) })); onChosen: v => editor.speedTop = v }
            }
            NextboxText {
                width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; color: Theme.text3; font.pixelSize: Theme.fsFaint
                text: I18n.t("先测全部节点的延迟，再对延迟最低的几个测下载速度，用最快的一个。新节点要比正在用的快 20% 以上才切换；正在用的节点不可用时立即换掉。") + " "
                      + I18n.tf("每次最多用 {0} MB 流量（{1} 个 × {2} MB，大小在「设置 → 测速」里改）", editor.speedTop * (Session.settings.speedTestMb || 100), editor.speedTop, Session.settings.speedTestMb || 100)
            }
        }
        onConfirmed: {
            var p = Object.assign({}, policy || {}, { name: name.text.trim(), match: match, mode: mode })
            // the view's own fields are not part of what is saved
            delete p.nodes; delete p.now; delete p.rules
            p.country = match === "country" ? countryCode.toUpperCase() : ""
            p.keyword = match === "keyword" ? keywordText.trim() : ""
            p.members = match === "manual" ? picked : []
            p.groupId = match === "manual" ? 0 : scope
            p.schedule = mode === "select" ? "" : schedule
            p.interval = mode === "select" || schedule === "daily" ? 0 : Math.max(minEvery, interval)
            p.times = mode !== "select" && schedule === "daily" ? times : []
            p.speedTop = mode === "speed" ? speedTop : 0
            p.skipRisky = mode !== "select" && skipRisky
            if (AppInfo.mock) {
                // (the sample interface keeps it itself, so that what follows a save can be seen)
                var made = Object.assign({ id: 900 + Session.policies.length, now: 0, selected: 0, pinned: 0, rules: 0 }, p, { nodes: matched.slice(0, 60).map(n => ({ id: n.id, name: n.name, country: n.flag || "", latency: n.latency || 0, type: n.type || "" })) })
                Session.policies = Session.policies.filter(x => x.id !== made.id).concat([made])
                close(); root.saved(made); return
            }
            Api.savePolicy(p).then(function (kept) { close(); Session.loadPolicies(); root.saved(kept || p) }, Session.fail)
        }
    }
}
