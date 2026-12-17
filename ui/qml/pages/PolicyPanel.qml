import QtQuick
import NextBox
import "../Format.js" as Format
import "../Places.js" as Places

// 分组代理: groups of nodes that pick one of their members by themselves
// (the fastest, the first that works) or by hand. A group can be used for
// the connection instead of a single node, or be the target of routing rules.
Item {
    id: root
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
        NextboxText {
            visible: Session.policies.length === 0
            width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; lineHeight: 1.5
            text: I18n.t("还没有分组代理。\n分组代理把一批节点合在一起，按延迟、可用性或下载速度自动选用其中一个，也可以手动指定。它既能代替单个节点用于连接，也能作为分流规则的去向。")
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
                        NextboxText { width: parent.width; text: root.matchText(card.modelData) + " · " + card.modelData.nodes.length + I18n.t(" 个"); color: Theme.text3; font.pixelSize: Theme.fsSmall }
                    }
                    Row {
                        id: buttons
                        anchors { right: parent.right; rightMargin: 12; verticalCenter: parent.verticalCenter }
                        spacing: 6
                        NextboxButton { small: true; kind: card.used ? "normal" : "primary"; text: card.used ? I18n.t("停止使用") : I18n.t("用它连接"); enabled: card.modelData.nodes.length > 0; onClicked: Session.usePolicy(card.used ? 0 : card.modelData.id) }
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
        function edit(p) {
            policy = p
            name.text = p ? p.name : ""
            match = p ? p.match : "country"
            mode = p ? p.mode : "auto"
            scope = p && p.groupId ? p.groupId : 0
            country.text = p && p.country ? p.country : ""
            keyword.text = p && p.keyword ? p.keyword : ""
            picked = p && p.members ? p.members.slice() : []
            open()
        }
        title: policy ? I18n.t("编辑分组代理") : I18n.t("新建分组代理")
        confirmText: I18n.t("保存")
        width: 520
        confirmEnabled: name.text.trim() !== "" && (match === "country" ? /^[A-Za-z]{2}$/.test(country.text.trim()) : match === "keyword" ? keyword.text.trim() !== "" : picked.length > 0)

        NextboxText { text: I18n.t("名称"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxTextField { id: name; width: parent.width }
        NextboxText { text: I18n.t("成员"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxSegmented {
            width: parent.width
            value: editor.match
            options: [{ value: "country", label: I18n.t("按地区") }, { value: "keyword", label: I18n.t("按名称关键词") }, { value: "manual", label: I18n.t("手动选定") }]
            onChosen: v => editor.match = v
        }
        Row {
            visible: editor.match === "country"
            spacing: 8
            NextboxTextField { id: country; width: 90; mono: true; placeholder: "JP" }
            NextboxText { anchors.verticalCenter: parent.verticalCenter; color: Theme.text3; font.pixelSize: Theme.fsSmall
                          text: /^[A-Za-z]{2}$/.test(country.text.trim()) ? Places.name(country.text.trim().toUpperCase(), Session.language) : I18n.t("两位国家或地区代码，例如 JP、US、HK") }
        }
        NextboxTextField { id: keyword; visible: editor.match === "keyword"; width: parent.width; placeholder: I18n.t("例如 IPLC、专线、Premium") }
        Column {
            visible: editor.match === "manual"
            width: parent.width
            spacing: 4
            NextboxText { text: I18n.t("从当前打开的分组里勾选（已选 ") + editor.picked.length + I18n.t(" 个）"); color: Theme.text3; font.pixelSize: Theme.fsSmall }
            Rectangle {
                width: parent.width; height: 150; radius: Theme.radiusSm; color: Theme.inputBg; border.width: 1; border.color: Theme.inputBorder
                ListView {
                    anchors { fill: parent; margins: 4 }
                    clip: true
                    model: Session.profiles
                    boundsBehavior: Flickable.StopAtBounds
                    delegate: Item {
                        id: pick
                        required property var modelData
                        readonly property bool on: editor.picked.indexOf(modelData.id) >= 0
                        width: ListView.view.width; height: 28
                        TapHandler { onTapped: { var l = editor.picked.slice(), i = l.indexOf(pick.modelData.id); if (i >= 0) l.splice(i, 1); else l.push(pick.modelData.id); editor.picked = l } }
                        Rectangle { x: 6; width: 16; height: 16; radius: 5; anchors.verticalCenter: parent.verticalCenter; color: pick.on ? Theme.accent : Theme.card; border.width: pick.on ? 0 : 2; border.color: Theme.inputBorder
                                    NextboxIcon { visible: pick.on; anchors.centerIn: parent; name: "check"; size: 11; stroke: 3; color: Theme.white } }
                        NextboxText { x: 30; width: parent.width - 36; anchors.verticalCenter: parent.verticalCenter; text: pick.modelData.shown || pick.modelData.name }
                    }
                }
            }
        }
        Row {
            visible: editor.match !== "manual"
            spacing: 8
            NextboxText { text: I18n.t("范围"); color: Theme.text2; font.pixelSize: Theme.fsSmall; anchors.verticalCenter: parent.verticalCenter }
            NextboxSelect {
                width: 220
                value: editor.scope
                options: [{ value: 0, label: I18n.t("全部分组") }].concat(Session.groupList.map(g => ({ value: g.id, label: Session.groupName(g) })))
                onChosen: v => editor.scope = v
            }
        }
        NextboxText { text: I18n.t("选用方式"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxSelect { width: parent.width; value: editor.mode; options: root.modes; onChosen: v => editor.mode = v }
        onConfirmed: {
            var p = Object.assign({}, policy || {}, { name: name.text.trim(), match: match, mode: mode })
            // the view's own fields are not part of what is saved
            delete p.nodes; delete p.now; delete p.rules
            p.country = match === "country" ? country.text.trim().toUpperCase() : ""
            p.keyword = match === "keyword" ? keyword.text.trim() : ""
            p.members = match === "manual" ? picked : []
            p.groupId = match === "manual" ? 0 : scope
            Api.savePolicy(p).then(function () { close(); Session.loadPolicies() }, Session.fail)
        }
    }
}
