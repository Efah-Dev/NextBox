import QtQuick
import NextBox

// The rule sets a rule names (网站分类 or IP 归属地): each as a chip that can
// be taken off, 选择… to tick them in the list of all there are, and room to
// type a name (Enter, a comma or a space ends it). A name there is no rule set
// of is red, and `bad` says so: such a rule would match nothing.
//
// kind: "geosite" or "geoip". values: the names. changed(values) when they
// change here; pick() when 选择… is pressed (the one who has the picker opens it).
Item {
    id: root
    property string kind: "geosite"
    property var values: []
    signal changed(var values)
    signal pick()
    readonly property var unknown: values.filter(v => !RuleSets.has(kind, v))
    readonly property bool bad: unknown.length > 0
    readonly property alias input: typed

    function add(text) {
        var names = String(text).split(/[\s,，;；]+/).map(RuleSets.tidy).filter(n => n !== "")
        var out = values.slice(), any = false
        names.forEach(function (n) { if (out.indexOf(n) < 0) { out.push(n); any = true } })
        if (any) changed(out)
    }
    function remove(name) { changed(values.filter(v => v !== name)) }

    implicitHeight: box.height + 6 + note.height
    height: implicitHeight

    Rectangle {
        id: box
        width: parent.width
        height: Math.max(70, flow.height + 16)
        radius: Theme.radiusSm
        color: Theme.inputBg
        border.width: 1
        border.color: typed.activeFocus ? Theme.accent : Theme.inputBorder
        Behavior on border.color { ColorAnimation { duration: Motion.fast } }
        // (a click anywhere in the box goes on typing)
        TapHandler { onTapped: typed.forceActiveFocus() }
        Flow {
            id: flow
            x: 8; y: 8
            width: parent.width - 16
            spacing: 6
            Repeater {
                model: root.values
                Rectangle {
                    id: chip
                    required property string modelData
                    readonly property bool known: RuleSets.has(root.kind, modelData)
                    readonly property color ink: known ? Theme.accent : Theme.bad
                    width: Math.min(flow.width, chipName.implicitWidth + 34); height: 24; radius: 12
                    color: known ? Theme.accentSoft : Theme.mix(Theme.bad, Theme.cardSolid, 0.14)
                    border.width: known ? 0 : 1
                    border.color: Theme.bad
                    NextboxText { id: chipName; x: 10; width: parent.width - 34; anchors.verticalCenter: parent.verticalCenter; text: chip.modelData; color: chip.ink; font.family: Theme.mono; font.pixelSize: Theme.fsSmall; font.weight: Font.Bold }
                    NextboxPressable {
                        anchors { right: parent.right; rightMargin: 4; verticalCenter: parent.verticalCenter }
                        width: 18; height: 18
                        activeFocusOnTab: false
                        Accessible.name: I18n.tf("去掉 {0}", chip.modelData)
                        onClicked: root.remove(chip.modelData)
                        NextboxIcon { anchors.centerIn: parent; name: "close"; size: 10; stroke: 2.4; color: parent.hovered ? Theme.text : chip.ink }
                    }
                }
            }
            // 选择…: the list of all there are
            NextboxPressable {
                id: choose
                width: chooseRow.width + 22; height: 24
                Accessible.name: I18n.t("选择…")
                onClicked: root.pick()
                Rectangle {
                    anchors.fill: parent; radius: 12
                    color: Theme.fade(Theme.accent, choose.hovered ? 0.10 : 0)
                    border.width: 1; border.color: Theme.accentLine
                    Behavior on color { ColorAnimation { duration: Motion.fast } }
                }
                Row {
                    id: chooseRow
                    anchors.centerIn: parent
                    spacing: 4
                    NextboxIcon { anchors.verticalCenter: parent.verticalCenter; name: "plus"; size: 12; color: Theme.accent }
                    NextboxText { text: I18n.t("选择…"); color: Theme.accent; font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold }
                }
            }
            TextInput {
                id: typed
                width: Math.max(90, Math.min(flow.width, contentWidth + 16))
                height: 24
                verticalAlignment: TextInput.AlignVCenter
                clip: true
                selectByMouse: true
                color: Theme.text
                selectionColor: Theme.accentSoft2
                selectedTextColor: Theme.text
                font.family: Theme.mono
                font.pixelSize: Theme.fsSmall
                Accessible.name: I18n.t("直接打名称")
                onAccepted: { if (text.trim() !== "") { root.add(text); text = "" } }
                onTextEdited: if (/[\s,，;；]$/.test(text)) { root.add(text); text = "" }
                onActiveFocusChanged: if (!activeFocus && text.trim() !== "") { root.add(text); text = "" }
                Keys.onPressed: event => { if (event.key === Qt.Key_Backspace && text === "" && root.values.length) { root.remove(root.values[root.values.length - 1]); event.accepted = true } }
            }
        }
    }
    NextboxText {
        id: note
        anchors.top: box.bottom; anchors.topMargin: 6
        width: parent.width; wrapMode: Text.Wrap
        color: root.bad ? Theme.bad : Theme.text3; font.pixelSize: Theme.fsFaint
        text: root.bad ? (root.kind === "geoip" ? I18n.tf("没有这个 IP 归属地：{0}", root.unknown.join("、")) : I18n.tf("没有这个分类：{0}", root.unknown.join("、")))
                       : I18n.t("也可以直接打名称再按回车；清单里没有的名称会标红。")
    }
}
