import QtQuick
import QtQuick.Controls.Basic
import NextBox
import "../Format.js" as Format
import "../Places.js" as Places

// 分组代理: groups of nodes that pick one of their members by themselves
// (the fastest, the first that works) or by hand. A group can be used for
// the connection instead of a single node, or be the target of routing rules.
Item {
    id: root
    function probe(what) { if (what === "edit") { editor.edit(null); editor.setMode("speed") } }
    readonly property var modes: [
        { value: "select", label: I18n.t("手动选择") }, { value: "auto", label: I18n.t("自动选延迟最低") },
        { value: "fallback", label: I18n.t("故障转移") }, { value: "speed", label: I18n.t("自动选下载最快") }
    ]
    function modeLabel(m) { var o = modes.find(x => x.value === m); return o ? o.label : m }
    function matchText(p) {
        var scope = p.groupId ? "「" + (Session.groupName(Session.groupList.find(g => g.id === p.groupId) || { name: I18n.t("已删除的分组") })) + I18n.t("」里") : I18n.t("全部分组里")
        if (p.match === "country") return scope + I18n.t("位于") + Places.name(p.country, Session.language) + I18n.t("的节点")
        if (p.match === "keyword") return scope + I18n.t("名称包含「") + p.keyword + I18n.t("」的节点")
        return I18n.t("手动选定的节点")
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
            model: Session.policies
            Rectangle {
                id: card
                required property var modelData
                readonly property bool used: Session.selectedPolicy === modelData.id
                property bool open: false
                width: parent.width
                height: head.height + (open ? members.height + 8 : 0)
                radius: Theme.radius
                color: Theme.card
                border.width: 1
                border.color: used ? Theme.accent : Theme.cardBorder
                clip: true
                Behavior on height { NumberAnimation { duration: Motion.slow; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut } }

                Item {
                    id: head
                    width: parent.width; height: 62
                    TapHandler { onTapped: card.open = !card.open }
                    NextboxIcon { id: twist; x: 14; anchors.verticalCenter: parent.verticalCenter; name: "chevron"; size: 13; color: Theme.text3; rotation: card.open ? 90 : 0; Behavior on rotation { NumberAnimation { duration: Motion.base } } }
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
                            readonly property var nowNode: card.modelData.nodes.find(n => n.id === card.modelData.now || (card.modelData.mode === "select" && n.id === card.modelData.selected))
                            text: (nowNode ? I18n.t("现在走 ") + Session.bareName(nowNode.name) + (nowNode.latency > 0 ? " · " + nowNode.latency + " ms" : "") + " · " : "") + root.matchText(card.modelData) + " · " + card.modelData.nodes.length + I18n.t(" 个")
                            color: Theme.text3; font.pixelSize: Theme.fsSmall
                        }
                    }
                    Row {
                        id: buttons
                        anchors { right: parent.right; rightMargin: 12; verticalCenter: parent.verticalCenter }
                        spacing: 6
                        NextboxButton { small: true; kind: card.used ? "normal" : "primary"; text: card.used ? I18n.t("停止使用") : I18n.t("用它连接"); enabled: card.modelData.nodes.length > 0; onClicked: Session.usePolicy(card.used ? 0 : card.modelData.id) }
                        NextboxButton { small: true; icon: "zap"; enabled: card.modelData.nodes.length > 0 && !Session.testing; Accessible.name: I18n.t("测这一组的延迟"); onClicked: { card.open = true; Session.testNodes(card.modelData.nodes.map(n => n.id), false) } }
                        NextboxButton { small: true; icon: "edit"; Accessible.name: I18n.t("编辑"); onClicked: editor.edit(card.modelData) }
                        NextboxButton { small: true; icon: "trash"; kind: "danger"; Accessible.name: I18n.t("删除"); onClicked: { removeDialog.target = card.modelData; removeDialog.open() } }
                    }
                }
                Column {
                    id: members
                    y: head.height
                    x: 12; width: parent.width - 24
                    Rectangle { width: parent.width; height: 1; color: Theme.line }
                    Repeater {
                        model: card.open ? card.modelData.nodes : []
                        Item {
                            id: member
                            required property var modelData
                            readonly property bool now: card.modelData.now === modelData.id || (card.modelData.mode === "select" && card.modelData.selected === modelData.id)
                            readonly property bool pinned: card.modelData.pinned === modelData.id
                            width: members.width; height: 34
                            HoverHandler { id: mh }
                            Rectangle { anchors.fill: parent; radius: Theme.radiusSm; color: member.now ? Theme.accentSoft : mh.hovered ? Theme.hover : "transparent" }
                            NextboxFlag { id: mf; x: 8; code: member.modelData.country || Places.guess(member.modelData.name); size: 14; anchors.verticalCenter: parent.verticalCenter }
                            NextboxText { anchors { left: mf.right; leftMargin: 8; right: mright.left; rightMargin: 8; verticalCenter: parent.verticalCenter } text: Session.bareName(member.modelData.name); font.weight: member.now ? Font.Bold : Font.Medium }
                            Row {
                                id: mright
                                anchors { right: parent.right; rightMargin: 8; verticalCenter: parent.verticalCenter }
                                spacing: 8
                                NextboxBadge { visible: member.pinned; text: I18n.t("已固定"); anchors.verticalCenter: parent.verticalCenter }
                                NextboxBadge { visible: member.now && !member.pinned; text: I18n.t("使用中"); tone: "good"; anchors.verticalCenter: parent.verticalCenter }
                                NextboxText { anchors.verticalCenter: parent.verticalCenter; text: Format.latency(member.modelData.latency); color: Theme.latencyColor(member.modelData.latency); font.family: Theme.mono; font.pixelSize: Theme.fsSmall }
                                NextboxButton {
                                    visible: mh.hovered
                                    small: true
                                    text: card.modelData.mode === "select" ? I18n.t("选用") : member.pinned ? I18n.t("取消固定") : I18n.t("固定用它")
                                    onClicked: (card.modelData.mode === "select" ? Api.selectPolicyNode(card.modelData.id, member.modelData.id)
                                                : Api.pinPolicyNode(card.modelData.id, member.pinned ? 0 : member.modelData.id)).then(Session.loadPolicies, Session.fail)
                                }
                            }
                        }
                    }
                    NextboxText { visible: card.open && card.modelData.nodes.length === 0; text: I18n.t("现在没有符合条件的节点"); color: Theme.text3; topPadding: 8 }
                }
            }
        }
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
        readonly property var countries: {
            var n = {}
            inScope.forEach(function (p) { if (p.flag) n[p.flag] = (n[p.flag] || 0) + 1 })
            return Object.keys(n).map(c => ({ code: c, count: n[c] })).sort((x, y) => y.count - x.count)
        }
        readonly property var keywords: keywordText.toLowerCase().split(/[\s,，|]+/).filter(k => k)
        readonly property var matched: {
            if (match === "manual") { var by = {}; (all || []).forEach(p => by[p.id] = p); return picked.map(id => by[id]).filter(p => p) }
            return inScope.filter(p => match === "country" ? !!countryCode && p.flag === countryCode : keywords.some(k => p.name.toLowerCase().indexOf(k) >= 0))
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
            var q = search.trim().toLowerCase()
            return ordered(inScope.filter(p => !q || p.name.toLowerCase().indexOf(q) >= 0)).slice(0, 400)
        }
        // the name follows what was chosen until one is typed
        function suggest() {
            if (policy || nameTyped) return
            var how = mode === "auto" ? I18n.t("自动") : mode === "speed" ? I18n.t("下载最快") : mode === "fallback" ? I18n.t("按顺序") : I18n.t("手选")
            name.text = match === "country" && countryCode ? Places.name(countryCode, Session.language) + " " + how : match === "keyword" && keywordText.trim() ? keywordText.trim() + " " + how : ""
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
            sortKey = ""
            all = null
            loadAll()
            picked = p && p.members ? p.members.slice() : []
            customEvery = intervals.indexOf(interval) < 0
            timeField.text = ""
            open()
        }
        title: policy ? I18n.t("编辑分组代理") : I18n.t("新建分组代理")
        confirmText: I18n.t("保存")
        width: 580
        confirmEnabled: name.text.trim() !== "" && (match === "country" ? /^[A-Za-z]{2}$/.test(countryCode) : match === "keyword" ? keywordText.trim() !== "" : picked.length > 0)

        NextboxText { text: I18n.t("名称"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxTextField { id: name; width: parent.width; placeholder: I18n.t("例如：日本 自动"); onEdited: t => editor.nameTyped = t.trim() !== "" }
        NextboxText { text: I18n.t("节点来源"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxSegmented {
            width: parent.width
            value: editor.match
            options: [{ value: "country", label: I18n.t("按地区") }, { value: "keyword", label: I18n.t("按名称关键词") }, { value: "manual", label: I18n.t("手动选定") }]
            onChosen: v => { editor.match = v; editor.suggest() }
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
            NextboxTextField { id: keyword; visible: editor.match === "keyword"; width: 230; placeholder: I18n.t("例如：IPLC 洛杉矶"); onEdited: t => { editor.keywordText = t; editor.suggest() } }
            NextboxSelect {
                width: 200
                value: editor.scope
                options: [{ value: 0, label: I18n.t("全部分组") }].concat(Session.groupList.map(g => ({ value: g.id, label: Session.groupName(g) })))
                onChosen: v => editor.scope = v
            }
        }
        NextboxText {
            visible: editor.match !== "manual"
            width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsFaint
            text: editor.match === "keyword" ? I18n.t("空格分隔，包含任意一个即匹配") + " · " + I18n.t("订阅更新后自动包含新节点") : I18n.t("订阅更新后自动包含新节点")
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
                    NextboxTextField { visible: editor.match === "manual"; width: 130; small: true; placeholder: I18n.t("搜索"); onEdited: t => editor.search = t }
                    NextboxButton { small: true; icon: "zap"; text: Session.testing ? I18n.t("停止测试") : I18n.t("测延迟"); enabled: editor.listed.length > 0; Accessible.description: I18n.t("测列出节点的延迟"); onClicked: { if (Session.testing) Api.stopTest(); else { var ids = editor.listed.map(p => p.id); editor.startWait("latency", ids); Session.testNodes(ids, false) } } }
                    NextboxButton { small: true; icon: "download"; text: Session.speedTesting ? I18n.t("停止测速") : I18n.t("测下载"); enabled: editor.listed.length > 0; Accessible.description: I18n.t("测列出节点的下载速度"); onClicked: { if (Session.speedTesting) Api.stopTest(); else { var ids = editor.listed.map(p => p.id); editor.startWait("speed", ids); Api.testSpeed(ids).catch(Session.fail) } } }
                    NextboxButton { small: true; kind: editor.sortKey === "latency" ? "normal" : "ghost"; icon: editor.sortKey === "latency" ? "sort-asc" : "sort"; Accessible.name: I18n.t("按延迟排序"); onClicked: editor.sortKey = editor.sortKey === "latency" ? "" : "latency" }
                    NextboxButton { small: true; kind: editor.sortKey === "speed" ? "normal" : "ghost"; icon: editor.sortKey === "speed" ? "sort-desc" : "gauge"; Accessible.name: I18n.t("按下载排序"); onClicked: editor.sortKey = editor.sortKey === "speed" ? "" : "speed" }
                }
            }
            // how far the test is
            Item {
                visible: editor.waitingNow && editor.waitTotal > 0
                width: parent.width; height: 30
                NextboxText { text: editor.waitKind === "speed" ? I18n.t("正在测下载速度") : I18n.t("正在测延迟"); font.weight: Font.Bold; font.pixelSize: Theme.fsSmall }
                NextboxText { anchors.right: parent.right; text: (editor.waitTotal - editor.waitLeft) + " / " + editor.waitTotal; color: Theme.text3; font.pixelSize: Theme.fsSmall; tabular: true }
                Rectangle {
                    y: 22; width: parent.width; height: 5; radius: 2.5; color: Theme.line
                    Rectangle {
                        width: parent.width * (editor.waitTotal > 0 ? (editor.waitTotal - editor.waitLeft) / editor.waitTotal : 0); height: 5; radius: 2.5; color: Theme.accent
                        Behavior on width { NumberAnimation { duration: 200 * Motion.k } }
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
                    model: editor.listed
                    boundsBehavior: Flickable.StopAtBounds
                    delegate: Item {
                        id: pick
                        required property var modelData
                        readonly property bool manual: editor.match === "manual"
                        readonly property bool on: editor.picked.indexOf(modelData.id) >= 0
                        readonly property double speed: { editor.rev; var r = Session.speeds[modelData.id]; return r ? (r.speed > 0 ? r.speed : -1) : 0 }
                        width: memberView.width; height: 30
                        HoverHandler { id: pickHover; enabled: pick.manual }
                        TapHandler { enabled: pick.manual; onTapped: { var l = editor.picked.slice(), i = l.indexOf(pick.modelData.id); if (i >= 0) l.splice(i, 1); else l.push(pick.modelData.id); editor.picked = l } }
                        Rectangle { anchors.fill: parent; radius: 6; color: pick.manual && pick.on ? Theme.accentSoft : pickHover.hovered ? Theme.hover : "transparent" }
                        Rectangle {
                            visible: pick.manual
                            x: 6; width: 16; height: 16; radius: 5; anchors.verticalCenter: parent.verticalCenter
                            color: pick.on ? Theme.accent : "transparent"; border.width: pick.on ? 0 : 1.5; border.color: Theme.text3
                            NextboxIcon { visible: pick.on; anchors.centerIn: parent; name: "check"; size: 11; stroke: 3; color: Theme.white }
                        }
                        NextboxFlag { id: pickFlag; x: pick.manual ? 30 : 8; anchors.verticalCenter: parent.verticalCenter; code: pick.modelData.flag || ""; size: 14 }
                        NextboxText { anchors { left: pickFlag.right; leftMargin: 8; right: pickNote.left; rightMargin: 8; verticalCenter: parent.verticalCenter } text: pick.modelData.shown || pick.modelData.name }
                        readonly property bool waits: editor.waitingNow && !!editor.waiting[modelData.id]
                        Row {
                            visible: pick.waits
                            anchors { right: parent.right; rightMargin: 8; verticalCenter: parent.verticalCenter }
                            spacing: 6
                            NextboxIcon {
                                anchors.verticalCenter: parent.verticalCenter
                                name: "refresh"; size: 12; color: Theme.accent
                                RotationAnimator on rotation { running: pick.waits; from: 0; to: 360; duration: 900; loops: Animation.Infinite }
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
            Api.savePolicy(p).then(function () { close(); Session.loadPolicies() }, Session.fail)
        }
    }
}
