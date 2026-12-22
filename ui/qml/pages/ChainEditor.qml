import QtQuick
import QtQuick.Controls.Basic
import NextBox
import "../Keyed.js" as Keyed
import "../Places.js" as Places

// 链式代理: traffic leaves through several nodes in a row, the entry first.
// The hops are picked from any group and stay references, so a node that is
// edited later is used as it is then.
NextboxDialog {
    id: root
    property double chainId: 0
    property var hops: []                 // node ids, the entry first
    property var all: []                  // every node of every group, for the names and the picker
    property var missingNames: ({})       // names of hops that are gone (from the chain itself)
    property var result: null             // the last test: { latency, error, exit }
    property bool testing: false
    property bool nameTyped: false
    property double saveGroup: 0          // -1 = a new group named 链式代理
    readonly property int min: 2
    readonly property int max: 8
    readonly property var manualGroups: Session.groupList.filter(g => !g.url)

    title: chainId ? I18n.t("编辑链式代理") : I18n.t("新建链式代理")
    confirmText: I18n.t("保存")
    width: 600
    confirmEnabled: name.text.trim() !== "" && problem === ""

    function load(after) {
        if (AppInfo.mock) {
            all = [["Hong Kong 01", "vless", "HK", 48], ["Tokyo 01", "hysteria2", "JP", 62], ["Singapore 02", "trojan", "SG", 85], ["Los Angeles 01", "http", "US", 160], ["Frankfurt 01", "tuic", "DE", 230], ["Seoul 01", "vmess", "KR", 71]]
                .map((n, i) => ({ id: i + 1, groupId: 1, name: n[0], shown: n[0], type: n[1], flag: n[2], latency: n[3], outbound: {} }))
            after()
            return
        }
        Api.getProfiles(0).then(function (list) { list.forEach(Session.dress); root.all = list; after() }, function () { root.all = Session.profiles; after() })
    }
    function byId(id) { return all.find(p => p.id === id) || null }
    function groupOf(p) { var g = p ? Session.groupList.find(x => x.id === p.groupId) : null; return g ? Session.groupName(g) : "" }
    function begin(group) {
        result = null
        picking = false
        replaceAt = -1
        var current = Session.groupList.find(g => g.id === Session.currentGroupId)
        saveGroup = group || (current && !current.url ? current.id : manualGroups.length ? manualGroups[0].id : -1)
        open()
    }
    function create(ids) {
        chainId = 0
        hops = ids.slice()
        missingNames = ({})
        nameTyped = false
        name.text = ""
        load(function () { root.rename(); root.begin(0); if (!ids.length) root.openPicker(-1) })
    }
    function edit(p) {
        chainId = p.id
        hops = p.chain ? p.chain.slice() : (p.members || []).map(m => m.id)
        var gone = {}
        ;(p.members || []).forEach(function (m) { if (m.missing) gone[m.id] = m.name })
        missingNames = gone
        nameTyped = true
        name.text = p.name
        load(function () { root.begin(p.groupId) })
    }
    // the default name follows the route until one is typed
    function rename() {
        if (nameTyped) return
        var first = byId(hops[0]), last = byId(hops[hops.length - 1])
        name.text = first && last && hops.length >= min ? Session.bareName(first.name) + " → " + Session.bareName(last.name) : ""
    }
    function changed(list) { hops = list; result = null; rename() }
    function move(i, by) { var l = hops.slice(), j = i + by; if (j < 0 || j >= l.length) return; var t = l[i]; l[i] = l[j]; l[j] = t; changed(l) }

    // ---- checks
    readonly property var rows: hops.map(function (id, i) {
        var p = root.byId(id)
        return { id: id, i: i, p: p, name: p ? p.shown || p.name : root.missingNames[id] || "#" + id, role: i === 0 ? I18n.t("入口") : i === root.hops.length - 1 ? I18n.t("落地") : I18n.t("中转"),
                 type: p ? Session.typeNames[p.type] || p.type : "", group: root.groupOf(p), flag: p ? p.flag || "" : "", last: i === root.hops.length - 1 }
    })
    readonly property var missing: rows.filter(r => !r.p).map(r => r.i + 1)
    // The rows of the hops are kept (Keyed.js): a hop moved up or down glides to
    // its place, a new one comes in. A row is known by its node and shows what
    // rows says of its place.
    ListModel { id: hopIds }
    property var hopOrder: []
    readonly property var noHop: ({ id: 0, i: 0, p: null, name: "", role: "", type: "", group: "", flag: "", last: false })
    function syncHops() {
        var keys = Keyed.index(hops.map(function (id) { return { id: id } })).keys
        Keyed.drop(hopIds, hopOrder, keys)
        Keyed.place(hopIds, hopOrder, keys)
    }
    onHopsChanged: syncHops()
    Component.onCompleted: syncHops()
    function noUDP(p) { return p.type === "http" || (p.type === "socks" && String((p.outbound || {}).version || "5") !== "5") }
    readonly property var warnings: {
        var out = []
        rows.forEach(function (r, i) {
            if (!r.p) return
            if (["hysteria2", "hysteria", "tuic", "wireguard"].indexOf(r.p.type) >= 0) {
                var blocker = root.rows.slice(0, i).find(b => b.p && root.noUDP(b.p))
                if (blocker) out.push(I18n.tf("第 {0} 跳 {1}（{2}）基于 UDP，但第 {3} 跳 {4} 是 {5} 代理，不能转发 UDP，这条链路会连不上。把它放到 {4} 前面，或换一个节点。",
                                              i + 1, r.p.name, r.type, blocker.i + 1, blocker.p.name, blocker.type))
            }
            if ((r.p.outbound || {}).detour) out.push(I18n.tf("“{0}”自己设置了 detour，在链路里会被忽略。", r.p.name))
        })
        return out
    }
    readonly property string problem: missing.length ? I18n.tf("第 {0} 跳的节点已不存在，请替换或移除", missing.join("、"))
                                    : hops.length < min ? I18n.tf("至少需要 {0} 个节点", min) : saveGroup === 0 ? I18n.t("请选择保存到哪个分组") : ""

    // ---- the picker: nodes of any group, added at the end or put in place of a hop
    property bool picking: false
    // which of the two the dialog shows, the hops or the picker: it follows picking, a moment
    // later while the dialog is open (the one goes, then the other comes, the height eases)
    property bool pickView: false
    onPickingChanged: swap(function () { root.pickView = root.picking })
    property int replaceAt: -1
    property double pickGroup: 0
    property string pickQuery: ""
    property var pickList: []
    function openPicker(at) {
        replaceAt = at
        pickList = []
        pickQuery = ""
        pickSearch.text = ""
        var lastHop = byId(hops[hops.length - 1])
        pickGroup = lastHop ? lastHop.groupId : Session.currentGroupId
        picking = true
    }
    // for the probes: the picker with something typed into its search
    function probeFind(text) { pickQuery = text; pickSearch.text = text }
    function inChain(id) { return hops.indexOf(id) >= 0 && hops[replaceAt] !== id }
    readonly property var candidates: {
        // a search looks through every group, as on the node page (Search.js); without one, the nodes of the group shown
        var terms = Search.terms(pickQuery)
        return all.filter(function (p) {
            if (p.type === "chain" || p.info || p.id === root.chainId) return false
            if (terms.length) return Search.matches(terms, Search.hay(p))
            return !root.pickGroup || p.groupId === root.pickGroup
        }).slice(0, 300)
    }
    function pick(id) {
        if (inChain(id)) return
        if (replaceAt >= 0) { var l = hops.slice(); l[replaceAt] = id; picking = false; changed(l); return }
        var list = pickList.slice(), i = list.indexOf(id)
        if (i >= 0) list.splice(i, 1)
        else if (hops.length + list.length >= max) { Session.notice(I18n.tf("已达到 {0} 个节点的上限", max), "error"); return }
        else list.push(id)
        pickList = list
    }
    function addPicked() { var l = hops.concat(pickList); picking = false; changed(l) }

    // ---- name and where it is kept
    Row {
        width: parent.width
        spacing: 10
        Column {
            width: parent.width - 220
            spacing: 3
            NextboxText { text: I18n.t("名称"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
            NextboxTextField { id: name; width: parent.width; placeholder: I18n.t("例如：机场 → 自建 JP"); onEdited: t => root.nameTyped = t.trim() !== "" }
        }
        Column {
            width: 210
            spacing: 3
            NextboxText { text: I18n.t("保存到分组"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
            NextboxSelect {
                width: parent.width
                value: root.saveGroup
                options: root.manualGroups.map(g => ({ value: g.id, label: Session.groupName(g) })).concat(root.manualGroups.some(g => g.name === I18n.t("链式代理")) ? [] : [{ value: -1, label: I18n.t("新建“链式代理”分组") }])
                onChosen: v => root.saveGroup = v
            }
        }
    }

    // ---- the hops
    Column {
        visible: !root.pickView
        width: parent.width
        spacing: 6
        // (while the dialog is open: a hop that changes its place glides there, what is below a new one makes room)
        move: root.opened ? hopMove : null
        add: root.opened ? hopAdd : null
        Transition { id: hopMove; NumberAnimation { properties: "y"; duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut } }
        Transition { id: hopAdd; NumberAnimation { property: "opacity"; from: 0; to: 1; duration: Motion.appear; easing.type: Easing.OutCubic } }
        NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsFaint; text: I18n.t("节点顺序：拖动或用箭头调整，第一个是入口，最后一个是落地") }
        Repeater {
            model: hopIds
            Rectangle {
                id: hop
                required property string uid
                required property int index
                readonly property var modelData: root.rows[index] || root.noHop
                width: parent.width; height: 44; radius: Theme.radiusSm
                color: Theme.fill
                border.width: 1
                border.color: modelData.p ? Theme.stroke : Theme.bad
                Rectangle {
                    id: order
                    x: 10; anchors.verticalCenter: parent.verticalCenter
                    width: 22; height: 22; radius: 11
                    color: Theme.accentSoft2
                    NextboxText { anchors.centerIn: parent; text: hop.modelData.i + 1; color: Theme.accent; font.pixelSize: Theme.fsFaint; font.weight: Font.Bold }
                }
                Column {
                    anchors { left: order.right; leftMargin: 10; right: hopTools.left; rightMargin: 8; verticalCenter: parent.verticalCenter }
                    spacing: 1
                    Row {
                        width: parent.width
                        spacing: 6
                        NextboxFlag { visible: !!hop.modelData.p; anchors.verticalCenter: parent.verticalCenter; code: hop.modelData.flag; size: 14 }
                        NextboxText {
                            width: Math.min(implicitWidth, parent.width - 120)
                            text: hop.modelData.p ? Session.bareName(hop.modelData.name) : I18n.t("节点已不存在")
                            color: hop.modelData.p ? Theme.text : Theme.bad
                            font.weight: Theme.semiBold
                        }
                        NextboxBadge { anchors.verticalCenter: parent.verticalCenter; text: hop.modelData.p ? hop.modelData.role : I18n.t("已失效"); tone: hop.modelData.p ? "accent" : "bad" }
                    }
                    NextboxText {
                        width: parent.width
                        text: hop.modelData.p ? [hop.modelData.type, hop.modelData.group].filter(x => x).join(" · ") : I18n.t("可能被删除，或订阅更新后改了名字")
                        color: Theme.text3; font.pixelSize: Theme.fsFaint
                    }
                }
                Row {
                    id: hopTools
                    anchors { right: parent.right; rightMargin: 6; verticalCenter: parent.verticalCenter }
                    NextboxButton { kind: "ghost"; small: true; icon: "swap"; iconSize: 14; Accessible.name: I18n.t("替换"); onClicked: root.openPicker(hop.modelData.i) }
                    NextboxButton { kind: "ghost"; small: true; icon: "up"; iconSize: 14; enabled: hop.modelData.i > 0; Accessible.name: I18n.t("上移"); onClicked: root.move(hop.modelData.i, -1) }
                    NextboxButton { kind: "ghost"; small: true; icon: "down"; iconSize: 14; enabled: !hop.modelData.last; Accessible.name: I18n.t("下移"); onClicked: root.move(hop.modelData.i, 1) }
                    NextboxButton { kind: "danger"; small: true; icon: "close"; iconSize: 14; Accessible.name: I18n.t("移除"); onClicked: { var l = root.hops.slice(); l.splice(hop.modelData.i, 1); root.changed(l) } }
                }
            }
        }
        // the place the next hop goes to
        Rectangle {
            visible: root.hops.length < root.max
            width: parent.width; height: 38; radius: Theme.radiusSm
            color: "transparent"
            border.width: 1
            border.color: addHover.hovered ? Theme.accent : Theme.stroke
            Behavior on border.color { ColorAnimation { duration: Motion.fast } }
            Row {
                anchors.centerIn: parent
                spacing: 6
                NextboxIcon { anchors.verticalCenter: parent.verticalCenter; name: "plus"; size: 14; color: addHover.hovered ? Theme.accent : Theme.text2; Behavior on color { ColorAnimation { duration: Motion.fast } } }
                NextboxText { text: root.hops.length ? I18n.t("添加节点") : I18n.t("添加节点到链路"); color: addHover.hovered ? Theme.accent : Theme.text2; Behavior on color { ColorAnimation { duration: Motion.fast } } }
            }
            HoverHandler { id: addHover; cursorShape: Qt.PointingHandCursor }
            TapHandler { onTapped: root.openPicker(-1) }
        }
        NextboxText { visible: root.hops.length >= root.max; text: I18n.tf("已达到 {0} 个节点的上限", root.max); color: Theme.text3; font.pixelSize: Theme.fsFaint }
    }

    // ---- the picker, in place of the hops while it is open
    Column {
        visible: root.pickView
        width: parent.width
        spacing: 8
        Item {
            width: parent.width; height: Theme.control
            NextboxText { anchors.verticalCenter: parent.verticalCenter; text: root.replaceAt >= 0 ? I18n.tf("替换第 {0} 跳", root.replaceAt + 1) : I18n.t("添加节点到链路"); font.weight: Font.Bold }
            NextboxText { anchors { right: parent.right; verticalCenter: parent.verticalCenter } text: root.replaceAt >= 0 ? I18n.t("选一个节点替换这一跳") : I18n.t("按勾选顺序加到链路末尾"); color: Theme.text3; font.pixelSize: Theme.fsFaint }
        }
        Row {
            width: parent.width
            spacing: 8
            NextboxSelect {
                width: 200
                value: root.pickGroup
                options: [{ value: 0, label: I18n.t("全部分组") }].concat(Session.groupList.map(g => ({ value: g.id, label: Session.groupName(g) })))
                onChosen: v => root.pickGroup = v
            }
            NextboxTextField { id: pickSearch; width: parent.width - 208; placeholder: I18n.t("搜索所有分组的节点，也可以搜地区，例如“香港”"); onEdited: t => root.pickQuery = t }
        }
        Rectangle {
            width: parent.width; height: 230
            radius: Theme.radiusSm
            color: Theme.inputBg
            border.width: 1
            border.color: Theme.inputBorder
            NextboxText {
                visible: root.candidates.length === 0
                anchors.centerIn: parent
                text: root.pickQuery.trim() ? I18n.tf("没有匹配“{0}”的节点", root.pickQuery.trim()) : I18n.t("这个分组还没有节点")
                color: Theme.text3
            }
            ListView {
                acceptedButtons: Qt.NoButton     // the wheel, the touchpad and the bar scroll; a press and drag with the mouse does not
                ScrollBar.vertical: NextboxScrollBar {}
                id: pickView
                anchors { fill: parent; margins: 4 }
                clip: true
                boundsBehavior: Flickable.StopAtBounds
                model: root.candidates
                delegate: Item {
                    id: cand
                    required property var modelData
                    readonly property bool used: root.inChain(modelData.id)
                    readonly property int order: root.pickList.indexOf(modelData.id)
                    width: pickView.width; height: 32
                    opacity: used ? 0.5 : 1
                    HoverHandler { id: candHover; enabled: !cand.used }
                    TapHandler { enabled: !cand.used; onTapped: root.pick(cand.modelData.id) }
                    NextboxTint { radius: 6; color: Theme.hover; shown: candHover.hovered && cand.order < 0 }
                    NextboxTint { radius: 6; color: Theme.accentSoft; shown: cand.order >= 0 }
                    // (the figure it showed stays while the tick fades away)
                    property int place: 1
                    onOrderChanged: if (order >= 0) place = order + 1
                    Component.onCompleted: if (order >= 0) place = order + 1
                    NextboxTick { visible: root.replaceAt < 0; x: 8; anchors.verticalCenter: parent.verticalCenter; size: 18; checked: cand.order >= 0; label: String(cand.place) }
                    NextboxFlag { id: candFlag; x: root.replaceAt < 0 ? 34 : 10; anchors.verticalCenter: parent.verticalCenter; code: cand.modelData.flag || ""; size: 14 }
                    NextboxText {
                        anchors { left: candFlag.right; leftMargin: 8; right: candNote.left; rightMargin: 8; verticalCenter: parent.verticalCenter }
                        text: cand.modelData.shown || cand.modelData.name
                    }
                    NextboxText {
                        id: candNote
                        anchors { right: parent.right; rightMargin: 10; verticalCenter: parent.verticalCenter }
                        text: cand.used ? I18n.t("已在链路中") : (Session.typeNames[cand.modelData.type] || cand.modelData.type) + (cand.modelData.latency > 0 ? " · " + cand.modelData.latency + " ms" : "")
                        color: Theme.text3; font.pixelSize: Theme.fsFaint
                    }
                }
            }
        }
        Row {
            anchors.right: parent.right
            spacing: 8
            NextboxText { visible: root.replaceAt < 0; anchors.verticalCenter: parent.verticalCenter; text: I18n.tf("最多选 {0} 个节点", root.max - root.hops.length); color: Theme.text3; font.pixelSize: Theme.fsFaint }
            NextboxButton { text: I18n.t("取消"); onClicked: root.picking = false }
            NextboxButton { visible: root.replaceAt < 0; kind: "primary"; enabled: root.pickList.length > 0; text: root.pickList.length ? I18n.tf("添加 {0} 个节点", root.pickList.length) : I18n.t("添加"); onClicked: root.addPicked() }
        }
    }

    // ---- what is wrong with it, and how it does
    Repeater {
        model: root.pickView ? [] : root.warnings
        NextboxText { required property string modelData; width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; color: Theme.mid; font.pixelSize: Theme.fsSmall; text: "⚠ " + modelData }
    }
    NextboxText { visible: !root.pickView && root.problem !== "" && root.hops.length > 0; width: parent.width; wrapMode: Text.Wrap; color: Theme.bad; font.pixelSize: Theme.fsSmall; text: root.problem }
    Row {
        visible: !root.pickView
        spacing: 10
        NextboxButton {
            icon: "zap"
            text: root.testing ? I18n.t("测试中…") : I18n.t("测试链路")
            enabled: !root.testing && root.hops.length >= root.min && root.missing.length === 0
            onClicked: {
                root.testing = true
                root.result = null
                Api.testChain(root.hops.slice()).then(function (r) { root.testing = false; root.result = r }, function (e) { root.testing = false; root.result = { latency: -1, error: e.message } })
            }
        }
        NextboxText {
            visible: !!root.result
            anchors.verticalCenter: parent.verticalCenter
            text: root.result ? I18n.t("端到端延迟") + "  " + (root.result.latency > 0 ? root.result.latency + " ms" : I18n.t("失败")) : ""
            color: root.result && root.result.latency > 0 ? Theme.latencyColor(root.result.latency) : Theme.bad
            font.weight: Theme.semiBold
        }
    }
    NextboxText { visible: !root.pickView && !!root.result && root.result.latency <= 0 && !!root.result.error; width: parent.width; wrapMode: Text.Wrap; color: Theme.bad; font.pixelSize: Theme.fsSmall; text: root.result ? root.result.error || "" : "" }
    NextboxText { visible: !root.pickView; width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; color: Theme.text3; font.pixelSize: Theme.fsFaint; text: I18n.t("网站看到的是落地节点的 IP。每多一跳，延迟会增加这一跳到下一跳的往返时间。") }

    onConfirmed: {
        var send = function (group) {
            var input = { id: root.chainId, groupId: group, name: name.text.trim(), chain: root.hops.slice() }
            if (root.result && root.result.latency > 0) { input.latency = root.result.latency; if (root.result.exit) input.exit = root.result.exit }
            Api.saveChain(input).then(function () { root.busy = false; root.close(); Session.notice(root.chainId ? I18n.t("已保存") : I18n.t("链式代理已创建"), "success") }, function (e) { root.busy = false; Session.fail(e) })
        }
        busy = true
        if (saveGroup === -1) Api.addGroup(I18n.t("链式代理")).then(g => send(g.id), function (e) { root.busy = false; Session.fail(e) })
        else send(saveGroup)
    }
}
