import QtQuick
import NextBox

// 订阅设置: its address and name, what is taken from a Clash subscription
// besides the nodes, and the DNS used for this subscription's nodes.
NextboxDialog {
    id: root
    property var group: null
    property var clash: null              // ClashInfo, when the subscription is a Clash one
    property var opt: ({ groups: false, rules: false, dns: false, subDns: false })

    title: I18n.t("订阅设置")
    confirmText: I18n.t("保存")
    width: 540
    confirmEnabled: name.text.trim() !== "" && url.text.trim() !== ""

    function edit(g) {
        group = g
        name.text = g.name
        url.text = g.url || ""
        ua.text = g.userAgent || ""
        remote.text = g.dns && g.dns.remote ? g.dns.remote : ""
        resolver.text = g.dns && g.dns.resolver ? g.dns.resolver : ""
        clash = null
        opt = Object.assign({ groups: false, rules: false, dns: false, subDns: false }, g.clash || {})
        Api.clashPreview(g.id, false).then(function (info) { clash = info; if (info && info.current) opt = Object.assign({}, opt, info.current) }, function () {})
        open()
    }
    function flip(key, on) { var o = Object.assign({}, opt); o[key] = on; opt = o }

    component Option: Row {
        id: option
        property string key
        property string label
        property string detail
        width: parent.width
        spacing: 10
        NextboxSwitch { anchors.verticalCenter: parent.verticalCenter; checked: !!root.opt[option.key]; onToggled: on => root.flip(option.key, on) }
        Column {
            width: parent.width - 56
            NextboxText { text: option.label }
            NextboxText { width: parent.width; wrapMode: Text.Wrap; text: option.detail; color: Theme.text3; font.pixelSize: Theme.fsFaint }
        }
    }

    NextboxText { text: I18n.t("名称"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
    NextboxTextField { id: name; width: parent.width }
    NextboxText { text: I18n.t("订阅地址"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
    NextboxTextField { id: url; width: parent.width; mono: true }
    NextboxText { text: I18n.t("User-Agent（留空使用设置里的）"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
    NextboxTextField { id: ua; width: parent.width; mono: true }

    NextboxText { visible: !!root.clash; text: I18n.t("Clash 订阅里的其他内容"); font.weight: Font.Bold; topPadding: 4 }
    Column {
        visible: !!root.clash
        width: parent.width
        spacing: 8
        Option { visible: !!root.clash && root.clash.preview.groups.length > 0; key: "groups"; label: I18n.t("代理组 → 分组代理"); detail: root.clash ? root.clash.preview.groups.length + I18n.t(" 个：") + root.clash.preview.groups.slice(0, 4).join("、") + (root.clash.preview.groups.length > 4 ? I18n.t(" 等") : "") : "" }
        Option { visible: !!root.clash && root.clash.preview.rules > 0; key: "rules"; label: I18n.t("规则 → 规则集"); detail: root.clash ? I18n.t("可转换 ") + root.clash.preview.rules + " / " + root.clash.preview.ruleTotal + I18n.t(" 条，合成 ") + root.clash.preview.sets + I18n.t(" 个规则集") : "" }
        Option { visible: !!root.clash && root.clash.preview.dns > 0; key: "dns"; label: I18n.t("DNS 策略和 hosts → 域名覆盖"); detail: root.clash ? root.clash.preview.dns + I18n.t(" 条") : "" }
        Option { visible: !!root.clash && !!root.clash.preview.subDns; key: "subDns"; label: I18n.t("使用订阅自带的 DNS 解析它的节点"); detail: I18n.t("只影响这个订阅的节点地址怎么解析") }
        NextboxText { visible: !!root.clash && root.clash.preview.skipped.length > 0; width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsFaint; text: root.clash ? I18n.t("无法转换的规则 ") + root.clash.preview.skipped.length + I18n.t(" 条，例如：") + root.clash.preview.skipped.slice(0, 2).join("；") : "" }
    }

    // the DNS the subscription names itself: used for its own nodes unless switched off
    Item {
        id: own
        readonly property var offered: root.group && root.group.suggestedDns && (root.group.suggestedDns.remote || root.group.suggestedDns.resolver) ? root.group.suggestedDns : null
        readonly property bool byHand: remote.text.trim() !== "" || resolver.text.trim() !== ""
        visible: !!offered
        width: parent.width
        height: visible ? Math.max(ownText.height, ownSwitch.height) + 6 : 0
        Column {
            id: ownText
            anchors.verticalCenter: parent.verticalCenter
            width: parent.width - ownSwitch.width - 16
            spacing: 2
            NextboxText { text: I18n.t("使用订阅自带的 DNS"); font.weight: Font.Bold }
            NextboxText {
                width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsFaint
                text: !own.offered ? "" : [own.offered.remote ? I18n.tf("远程 {0}", own.offered.remote) : "", own.offered.resolver ? I18n.tf("节点域名 {0}", own.offered.resolver) : ""].filter(x => x).join(" · ")
                      + (own.byHand ? " · " + I18n.t("订阅提供了 DNS，未使用") : "")
            }
        }
        NextboxSwitch {
            id: ownSwitch
            anchors { right: parent.right; verticalCenter: parent.verticalCenter }
            enabled: !own.byHand
            checked: !!root.group && !root.group.noSubDns && !own.byHand
            Accessible.name: I18n.t("使用订阅自带的 DNS")
            onToggled: on => Api.useSubscriptionDNS(root.group.id, on).then(function () { root.group = Object.assign({}, root.group, { noSubDns: !on }) }, Session.fail)
        }
    }
    NextboxText { text: I18n.t("这个订阅专用的 DNS（留空使用全局设置）"); font.weight: Font.Bold; topPadding: 4 }
    Row {
        width: parent.width; spacing: 10
        Column { width: (parent.width - 10) / 2; spacing: 3
            NextboxText { text: I18n.t("代理 DNS"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
            NextboxTextField { id: remote; width: parent.width; mono: true } }
        Column { width: (parent.width - 10) / 2; spacing: 3
            NextboxText { text: I18n.t("解析节点地址的 DNS"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
            NextboxTextField { id: resolver; width: parent.width; mono: true } }
    }

    onConfirmed: {
        busy = true
        var g = group
        Api.editGroup(Object.assign({}, g, { name: name.text.trim(), url: url.text.trim(), userAgent: ua.text.trim() }))
            .then(function () {
                var had = g.dns || {}
                if ((had.remote || "") !== remote.text.trim() || (had.resolver || "") !== resolver.text.trim()) return Api.setGroupDNS(g.id, remote.text.trim(), resolver.text.trim())
            })
            .then(function () { if (clash) return Api.applyClash(g.id, opt) })
            .then(function (m) { busy = false; close(); Session.notice(m || I18n.t("订阅设置已保存"), "success") }, function (e) { busy = false; Session.fail(e) })
    }
}
