import QtQuick
import NextBox

// TUN 排除网段: the ranges that stay out of the TUN — the list of them with
// where each came from, a field for one more, and the networks of this
// computer's adapters to pick from. They are kept as the lines of
// Settings.tunExclude, one range a line; what follows a "#" on a line says
// where it came from.
NextboxReveal {
    id: root
    grow: Motion.morph
    width: parent ? parent.width : 0
    contentHeight: col.height + 14

    readonly property string text: Session.settings.tunExclude || ""
    property var badLines: []
    property var adapters: null
    property string fieldError: ""
    readonly property var rows: {
        var out = []
        text.split("\n").forEach(function (raw, i) {
            var cut = raw.indexOf("#"), net = (cut >= 0 ? raw.slice(0, cut) : raw).trim()
            if (!net) return
            out.push({ line: i, net: net, from: cut >= 0 ? raw.slice(cut + 1).trim() : "", bad: root.badLines.indexOf(i + 1) >= 0 })
        })
        return out
    }
    onTextChanged: check()
    onShownChanged: if (shown && adapters === null) load()
    Component.onCompleted: { check(); if (shown) load() }
    function check() {
        if (AppInfo.mock || !text.trim()) { badLines = []; return }
        Api.checkCIDRs(text).then(b => badLines = b || [], function () { badLines = [] })
    }
    function load() {
        if (AppInfo.mock) {
            adapters = [{ name: "以太网", networks: ["192.168.1.0/24", "2408:8352:5e03:d4cf::/64", "2408:8352:5e03:d4cf:cc51:9a2e:77b1:1e04/128"] },
                        { name: "VMware Network Adapter VMnet1", networks: ["192.168.154.0/24"] }, { name: "Tailscale", networks: ["100.64.0.0/10"] }]
            return
        }
        Api.listAdapters().then(a => adapters = a || [], function () { adapters = [] })
    }
    function has(net) { return rows.some(r => r.net.toLowerCase() === String(net).toLowerCase()) }
    function add(net, from) {
        var t = text.replace(/\s+$/, ""), line = from ? net + " # " + from : net
        Session.patch({ tunExclude: t ? t + "\n" + line : line })
    }
    function removeLine(i) {
        var lines = text.split("\n")
        lines.splice(i, 1)
        Session.patch({ tunExclude: lines.join("\n").replace(/\s+$/, "") })
    }
    function removeNet(net) { var r = rows.find(x => x.net.toLowerCase() === String(net).toLowerCase()); if (r) removeLine(r.line) }
    // the field: one range or address, checked before it is added
    function addTyped() {
        var v = field.text.trim()
        if (!v) return
        if (has(v)) { fieldError = I18n.t("这个网段已经在列表里了"); return }
        function ok() { root.fieldError = ""; root.add(v, ""); field.text = "" }
        if (AppInfo.mock) { /^[0-9a-fA-F:.]+(\/\d{1,3})?$/.test(v) ? ok() : fieldError = I18n.t("不是有效的 IP 段或 IP"); return }
        Api.checkCIDRs(v).then(function (b) { if (b && b.length) root.fieldError = I18n.t("不是有效的 IP 段或 IP"); else ok() }, Session.fail)
    }

    Column {
        id: col
        width: parent.width
        spacing: 10
        // what is kept out now
        Rectangle {
            width: parent.width
            height: listCol.height
            radius: Theme.radiusSm
            color: "transparent"
            border.width: 1; border.color: Theme.line
            Column {
                id: listCol
                width: parent.width
                Rectangle {
                    width: parent.width; height: 34
                    // (one piece with round upper corners: two overlapping ones of this half-clear shade show a band)
                    topLeftRadius: Theme.radiusSm; topRightRadius: Theme.radiusSm
                    bottomLeftRadius: root.rows.length > 0 ? 0 : Theme.radiusSm; bottomRightRadius: root.rows.length > 0 ? 0 : Theme.radiusSm
                    color: Theme.fill
                    NextboxText { id: countText; x: 12; anchors.verticalCenter: parent.verticalCenter; width: listCol.netWidth; text: root.rows.length ? I18n.tf("已排除 {0} 个网段", root.rows.length) : I18n.t("还没有排除任何网段"); color: Theme.text3; font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold }
                    NextboxText { visible: root.rows.length > 0; x: 12 + listCol.netWidth + 12; anchors.verticalCenter: parent.verticalCenter; text: I18n.t("来自"); color: Theme.text3; font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold }
                }
                readonly property real netWidth: Math.min(250, Math.round(width * 0.42))
                Repeater {
                    model: root.rows
                    Item {
                        id: row
                        required property var modelData
                        width: listCol.width; height: 38
                        Rectangle { width: parent.width; height: 1; color: Theme.line }
                        HoverHandler { id: rowHover }
                        NextboxText {
                            id: netText
                            x: 12; anchors.verticalCenter: parent.verticalCenter
                            width: listCol.netWidth
                            text: row.modelData.net
                            elide: Text.ElideMiddle
                            font.weight: Theme.semiBold
                            color: row.modelData.bad ? Theme.bad : Theme.text
                        }
                        NextboxTip { visible: rowHover.hovered && netText.truncated; text: row.modelData.net }
                        NextboxText {
                            anchors { left: netText.right; leftMargin: 12; right: del.left; rightMargin: 8; verticalCenter: parent.verticalCenter }
                            text: row.modelData.bad ? I18n.t("不是有效的 IP 段或 IP，已忽略") : row.modelData.from || I18n.t("手动添加")
                            color: row.modelData.bad ? Theme.bad : Theme.text3
                            font.pixelSize: Theme.fsSmall
                            elide: Text.ElideRight
                        }
                        NextboxButton { id: del; anchors { right: parent.right; rightMargin: 4; verticalCenter: parent.verticalCenter } small: true; kind: "ghost"; icon: "close"; Accessible.name: I18n.tf("移除 {0}", row.modelData.net); onClicked: root.removeLine(row.modelData.line) }
                    }
                }
            }
        }
        // one more, typed
        Column {
            width: parent.width
            spacing: 4
            Row {
                spacing: 8
                NextboxTextField {
                    id: field
                    width: Math.min(320, col.width - addButton.width - 8)
                    placeholder: I18n.t("输入 IP 段或 IP，例如 100.64.0.0/10")
                    onEdited: root.fieldError = ""
                    onCommitted: root.addTyped()
                }
                NextboxButton { id: addButton; icon: "plus"; text: I18n.t("添加"); onClicked: root.addTyped() }
            }
            NextboxReveal {
                id: fieldTrouble
                // (what it said stays while it closes)
                property string said: ""
                readonly property string says: root.fieldError
                onSaysChanged: if (says !== "") said = says
                shown: root.fieldError !== ""
                NextboxText { text: fieldTrouble.said; color: Theme.bad; font.pixelSize: Theme.fsFaint }
            }
        }
        // the networks of this computer's adapters
        Rectangle {
            width: parent.width
            height: adaptCol.height
            radius: Theme.radiusSm
            color: "transparent"
            border.width: 1; border.color: Theme.line
            Column {
                id: adaptCol
                width: parent.width
                Rectangle {
                    width: parent.width; height: 34
                    topLeftRadius: Theme.radiusSm; topRightRadius: Theme.radiusSm
                    color: Theme.fill
                    NextboxText { x: 12; anchors.verticalCenter: parent.verticalCenter; width: parent.width - 52; elide: Text.ElideRight; text: I18n.t("从网卡添加 · 点一下加入，再点一下移除"); color: Theme.text3; font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold }
                    NextboxButton { anchors { right: parent.right; rightMargin: 4; verticalCenter: parent.verticalCenter } small: true; kind: "ghost"; icon: "refresh"; Accessible.name: I18n.t("重新读取网卡"); onClicked: { root.adapters = null; root.load() } }
                }
                NextboxText { visible: root.adapters === null; x: 12; height: 36; verticalAlignment: Text.AlignVCenter; text: I18n.t("正在读取网卡…"); color: Theme.text3; font.pixelSize: Theme.fsSmall }
                NextboxText { visible: root.adapters !== null && root.adapters.length === 0; x: 12; height: 36; verticalAlignment: Text.AlignVCenter; text: I18n.t("没有找到其他网卡"); color: Theme.text3; font.pixelSize: Theme.fsSmall }
                Repeater {
                    model: root.adapters || []
                    Item {
                        id: ad
                        required property var modelData
                        width: adaptCol.width
                        height: adBody.height + 16
                        Rectangle { width: parent.width; height: 1; color: Theme.line }
                        Column {
                            id: adBody
                            x: 12; y: 8
                            width: parent.width - 24
                            spacing: 6
                            NextboxText { width: parent.width; elide: Text.ElideRight; text: ad.modelData.name; color: Theme.text3; font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold }
                            Flow {
                                width: parent.width
                                spacing: 6
                                Repeater {
                                    model: ad.modelData.networks || []
                                    NextboxPressable {
                                        id: chip
                                        required property string modelData
                                        readonly property bool on: root.has(modelData)
                                        width: Math.min(250, adBody.width, chipText.implicitWidth + 40)
                                        height: 28
                                        pressScale: 0.97
                                        Accessible.role: Accessible.CheckBox
                                        Accessible.name: modelData
                                        Accessible.checked: on
                                        onClicked: on ? root.removeNet(modelData) : root.add(modelData, ad.modelData.name)
                                        Rectangle {
                                            anchors.fill: parent
                                            radius: Theme.radiusSm
                                            // (the pointer's tint and the chosen one's are layers that fade, see NextboxTint)
                                            color: Theme.fade(Theme.fillHover, 0)
                                            border.width: 1
                                            border.color: Theme.inputBorder
                                            NextboxTint { radius: Theme.radiusSm; color: Theme.fillHover; shown: chip.hovered && !chip.on }
                                            NextboxTint { radius: Theme.radiusSm; color: Theme.accentSoft; shown: chip.on }
                                        }
                                        NextboxText {
                                            id: chipText
                                            anchors { left: parent.left; leftMargin: 10; right: chipIcon.left; rightMargin: 6; verticalCenter: parent.verticalCenter }
                                            text: chip.modelData
                                            elide: Text.ElideMiddle
                                            font.pixelSize: Theme.fsBody
                                            font.weight: chip.on ? Theme.semiBold : Font.Medium
                                            color: chip.on ? Theme.accent : Theme.text
                                            Behavior on color { ColorAnimation { duration: Motion.fast } }
                                        }
                                        NextboxIcon { id: chipIcon; anchors { right: parent.right; rightMargin: 8; verticalCenter: parent.verticalCenter } name: chip.on ? "check" : "plus"; size: 13; color: chip.on ? Theme.accent : Theme.text3 }
                                        NextboxTip { visible: chip.hovered && chipText.truncated; text: chip.modelData }
                                    }
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}
