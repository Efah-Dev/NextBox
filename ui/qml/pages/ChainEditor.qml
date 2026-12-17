import QtQuick
import NextBox

// 链式代理: traffic passes the hops from top to bottom and leaves from the
// last one. The hops can be reordered, removed, added from the open group,
// and the chain tested before it is saved.
NextboxDialog {
    id: root
    property double chainId: 0
    property var hops: []                 // [{ id, name, missing }]
    property var result: null             // the last test: { latency, error }
    property bool testing: false

    title: chainId ? I18n.t("编辑链式代理") : I18n.t("新建链式代理")
    confirmText: I18n.t("保存")
    width: 520
    confirmEnabled: name.text.trim() !== "" && hops.length >= 2 && !hops.some(h => h.missing)

    function create(ids) {
        chainId = 0
        name.text = ""
        hops = ids.map(function (id) { var p = Session.profiles.find(x => x.id === id); return { id: id, name: p ? p.name : "#" + id } })
        result = null
        open()
    }
    function edit(p) {
        chainId = p.id
        name.text = p.name
        hops = (p.members || []).map(m => ({ id: m.id, name: m.name, missing: !!m.missing }))
        result = null
        open()
    }
    function move(i, by) { var l = hops.slice(), j = i + by; if (j < 0 || j >= l.length) return; var t = l[i]; l[i] = l[j]; l[j] = t; hops = l; result = null }

    NextboxText { text: I18n.t("名称"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
    NextboxTextField { id: name; width: parent.width }
    NextboxText { text: I18n.t("经过的节点（自上而下，从最后一个离开）"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
    Column {
        width: parent.width
        spacing: 4
        Repeater {
            model: root.hops
            Rectangle {
                id: hop
                required property var modelData
                required property int index
                width: parent.width; height: 36; radius: Theme.radiusSm
                color: Theme.fill; border.width: 1; border.color: modelData.missing ? Theme.bad : Theme.stroke
                NextboxText { x: 10; anchors.verticalCenter: parent.verticalCenter; text: (hop.index + 1) + "."; color: Theme.text3; font.family: Theme.mono }
                NextboxText { x: 34; width: parent.width - 150; anchors.verticalCenter: parent.verticalCenter; text: Session.bareName(hop.modelData.name) + (hop.modelData.missing ? I18n.t("（已不存在）") : ""); color: hop.modelData.missing ? Theme.bad : Theme.text }
                Row {
                    anchors { right: parent.right; rightMargin: 6; verticalCenter: parent.verticalCenter }
                    NextboxButton { kind: "ghost"; small: true; icon: "up"; enabled: hop.index > 0; Accessible.name: I18n.t("上移"); onClicked: root.move(hop.index, -1) }
                    NextboxButton { kind: "ghost"; small: true; icon: "down"; enabled: hop.index < root.hops.length - 1; Accessible.name: I18n.t("下移"); onClicked: root.move(hop.index, 1) }
                    NextboxButton { kind: "ghost"; small: true; icon: "close"; Accessible.name: I18n.t("移除"); onClicked: { var l = root.hops.slice(); l.splice(hop.index, 1); root.hops = l; root.result = null } }
                }
            }
        }
    }
    Row {
        spacing: 8
        NextboxSelect {
            width: 250
            value: 0
            options: [{ value: 0, label: I18n.t("从当前分组添加节点…") }].concat(Session.profiles.filter(p => p.type !== "chain" && p.id !== root.chainId && !root.hops.some(h => h.id === p.id)).map(p => ({ value: p.id, label: p.shown || p.name })))
            onChosen: v => { if (!v) return; var p = Session.profiles.find(x => x.id === v); root.hops = root.hops.concat([{ id: v, name: p.name }]); root.result = null }
        }
        NextboxButton {
            icon: "zap"
            text: root.testing ? I18n.t("正在测试…") : I18n.t("测试这条链")
            enabled: !root.testing && root.hops.length >= 2
            onClicked: {
                root.testing = true
                Api.testChain(root.hops.map(h => h.id)).then(function (r) { root.testing = false; root.result = r }, function (e) { root.testing = false; root.result = { latency: -1, error: e.message } })
            }
        }
        NextboxText {
            visible: !!root.result
            anchors.verticalCenter: parent.verticalCenter
            text: root.result ? (root.result.latency > 0 ? root.result.latency + " ms" : I18n.t("失败")) : ""
            color: root.result && root.result.latency > 0 ? Theme.latencyColor(root.result.latency) : Theme.bad
            font.family: Theme.mono; font.weight: Font.DemiBold
        }
    }
    NextboxText { visible: !!root.result && root.result.latency <= 0 && !!root.result.error; width: parent.width; wrapMode: Text.Wrap; color: Theme.bad; font.pixelSize: Theme.fsSmall; text: root.result ? root.result.error || "" : "" }
    NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsFaint; text: I18n.t("链式代理保存在手动分组里；订阅分组在更新时会整体替换。") }

    onConfirmed: {
        var input = { id: chainId, groupId: Session.currentGroupId, name: name.text.trim(), chain: hops.map(h => h.id) }
        if (result && result.latency > 0) { input.latency = result.latency; if (result.exit) input.exit = result.exit }
        Api.saveChain(input).then(function () { close(); Session.notice(chainId ? I18n.t("链式代理已保存") : I18n.t("链式代理已创建"), "success") }, Session.fail)
    }
}
