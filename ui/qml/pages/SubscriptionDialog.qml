import QtQuick
import NextBox

// 订阅设置: its name and links (3.0.6: one or several, with the date of the
// day in them where the file has a new name every day), what an update keeps,
// what is taken from a Clash subscription besides the nodes, and the DNS used
// for this subscription's nodes.
NextboxDialog {
    id: root
    property var group: null
    property var clash: null              // ClashInfo, when the subscription is a Clash one
    property var opt: ({ groups: false, rules: false, dns: false, subDns: false })

    title: I18n.t("订阅设置")
    confirmText: I18n.t("保存")
    width: 540
    confirmEnabled: name.text.trim() !== "" && typed().length > 0
    // the links were changed: the page updates the subscription
    signal relinked(var group)
    // ---- its links, one a row (a model, so that typing in a row leaves the rows alone)
    property ListModel links: ListModel {}
    function typed() { var out = []; for (var i = 0; i < links.count; i++) { var u = links.get(i).url.trim(); if (u !== "" && out.indexOf(u) < 0) out.push(u) } return out }
    // how the last update went for a link as it was saved ("38 个", or why it failed)
    function stateOf(i) {
        var st = group && group.linkState ? group.linkState[i] : null
        var saved = group ? [group.url].concat(group.moreUrls || []) : []
        if (!st || i >= links.count || links.get(i).url.trim() !== saved[i]) return null
        return st
    }
    // the address the first link with a date in it is read from today
    property string today: ""
    property Timer askToday: Timer { interval: 300; onTriggered: {
        var dated = root.typed().find(u => /\{(yyyy|yy|mm|m|dd|d)\}/.test(u))
        if (!dated || AppInfo.mock) { root.today = ""; return }
        Api.subscriptionLinkToday(dated).then(function (t) { root.today = t || "" }, function () { root.today = "" })
    } }
    property bool keepWorking: false

    function edit(g) {
        group = g
        name.text = g.name
        links.clear()
        var all = [g.url || ""].concat(g.moreUrls || [])
        for (var i = 0; i < all.length; i++) links.append({ url: all[i] })
        keepWorking = !!g.keepWorking
        today = ""
        askToday.restart()
        ua.set(g.userAgent || "")
        through.show(g)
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
    NextboxText { text: I18n.t("订阅链接"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
    Column {
        width: parent.width
        spacing: 6
        Repeater {
            model: root.links
            Item {
                id: linkRow
                required property int index
                required property string url
                readonly property var st: root.stateOf(index)
                // (3.1.1) the last update read this link in part ({ sources, failed }): said under it
                readonly property var part: st && st.partial ? st.partial : null
                width: parent.width; height: linkField.height + (part ? partNote.height + 4 : 0)
                NextboxTextField {
                    id: linkField
                    // (the same width in every row, whatever stands beside it)
                    width: parent.width - (root.group && root.group.linkState ? 72 : 0) - (linkDrop.visible ? linkDrop.width + 6 : 0)
                    mono: true
                    text: linkRow.url
                    placeholder: "https://"
                    onEdited: t => { root.links.setProperty(linkRow.index, "url", t); root.askToday.restart() }
                }
                NextboxText {
                    id: linkState
                    visible: !!linkRow.st
                    anchors { left: linkField.right; leftMargin: 8; verticalCenter: linkField.verticalCenter }
                    width: 64; elide: Text.ElideRight
                    text: !linkRow.st ? "" : linkRow.st.error ? linkRow.st.error : I18n.tf("{0} 个", linkRow.st.nodes)
                    color: linkRow.st && linkRow.st.error ? Theme.bad : linkRow.part ? Theme.mid : Theme.text3
                    font.pixelSize: Theme.fsSmall
                }
                NextboxPressable {
                    id: linkDrop
                    visible: root.links.count > 1
                    anchors { right: parent.right; verticalCenter: linkField.verticalCenter }
                    width: 26; height: 26
                    Accessible.name: I18n.t("删除这条链接")
                    onClicked: { root.links.remove(linkRow.index); root.askToday.restart() }
                    NextboxIcon { anchors.centerIn: parent; name: "close"; size: 12; color: parent.hovered ? Theme.bad : Theme.text3 }
                }
                NextboxText {
                    id: partNote
                    visible: !!linkRow.part
                    y: linkField.height + 4
                    width: parent.width; wrapMode: Text.Wrap
                    color: Theme.mid; font.pixelSize: Theme.fsFaint
                    text: linkRow.part ? I18n.tf("只读到一部分：{0} 个来源里有 {1} 个没下载到，它原来的节点先留着", linkRow.part.sources, linkRow.part.failed) : ""
                }
            }
        }
        NextboxButton { small: true; icon: "plus"; text: I18n.t("添加链接"); onClicked: root.links.append({ url: "" }) }
        NextboxText {
            width: parent.width; wrapMode: Text.WrapAnywhere; color: Theme.text3; font.pixelSize: Theme.fsFaint
            text: I18n.t("日期可以写 {yyyy} {mm} {dd}。") + (root.today ? " " + I18n.tf("今天读取：{0}", root.today) : "")
        }
    }
    NextboxText { text: I18n.t("更新订阅时"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
    NextboxSegmented {
        width: parent.width
        value: root.keepWorking ? "keep" : ""
        options: [{ value: "", label: I18n.t("与订阅一致") }, { value: "keep", label: I18n.t("保留仍可用的节点") }]
        onChosen: v => root.keepWorking = v === "keep"
    }
    NextboxText {
        width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsFaint
        text: root.keepWorking ? I18n.t("订阅里没有、但上次测试通过的节点留下") : I18n.t("订阅里没有的节点会删除")
    }
    ThroughRows { id: through; width: parent.width; picker: throughPicker }
    NodePickDialog { id: throughPicker }
    NextboxText { text: "User-Agent"; color: Theme.text2; font.pixelSize: Theme.fsSmall }
    UaField { id: ua; width: parent.width }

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
            NextboxText { text: I18n.t("远程 DNS"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
            NextboxTextField { id: remote; width: parent.width; mono: true } }
        Column { width: (parent.width - 10) / 2; spacing: 3
            NextboxText { text: I18n.t("解析节点地址的 DNS"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
            NextboxTextField { id: resolver; width: parent.width; mono: true } }
    }

    onConfirmed: {
        busy = true
        var g = group
        var all = typed()
        var changed = all.join("\n") !== [g.url].concat(g.moreUrls || []).join("\n")
        Api.editGroup(Object.assign({}, g, { name: name.text.trim(), url: all[0], moreUrls: all.slice(1), keepWorking: keepWorking, userAgent: ua.value.trim(), front: through.front, landing: through.landing }))
            .then(function () {
                var had = g.dns || {}
                if ((had.remote || "") !== remote.text.trim() || (had.resolver || "") !== resolver.text.trim()) return Api.setGroupDNS(g.id, remote.text.trim(), resolver.text.trim())
            })
            .then(function () { if (clash) return Api.applyClash(g.id, opt) })
            .then(function (m) { busy = false; close(); Session.notice(m || I18n.t("订阅设置已保存"), "success"); if (changed) root.relinked(g) }, function (e) { busy = false; Session.fail(e) })
    }
}
