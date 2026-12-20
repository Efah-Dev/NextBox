import QtQuick
import NextBox

// The editor of 主题色 for a colour of one's own (or two): a square for
// saturation and brightness and a bar for the hue on the left; on the right
// which of the two colours is being changed, its HEX value, what the choice
// looks like in use, and whether white text stays readable on it. The whole
// interface follows while a colour is dragged (preview); nothing is kept
// until 应用, and 取消 puts back what was there.
Rectangle {
    id: root
    property bool duo: false
    // which colour the square and the bar change: "main" or "second"
    property string which: "main"
    property string draftMain: "#F472B6"
    property string draftSecond: "#60A5FA"
    signal preview(string main, string second)
    signal apply(string main, string second)
    signal cancel()

    implicitWidth: 460
    implicitHeight: 14 + side.implicitHeight + 14
    radius: 10
    color: Theme.fill
    border.width: 1
    border.color: Theme.line

    property real hue: 330
    property real sat: 0.53
    property real val: 0.96
    readonly property color current: Qt.hsva(hue / 360, sat, val, 1)
    readonly property string currentHex: hexOf(current)
    function two(x) { var t = Math.round(x * 255).toString(16); return t.length < 2 ? "0" + t : t }
    function hexOf(c) { return ("#" + two(c.r) + two(c.g) + two(c.b)).toUpperCase() }
    function load(hex) {
        if (!/^#?[0-9a-fA-F]{6}$/.test(String(hex).trim())) return false
        var c = Qt.color(hex.charAt(0) === "#" ? hex : "#" + hex)
        if (c.hsvHue >= 0) hue = c.hsvHue * 360
        sat = c.hsvSaturation
        val = c.hsvValue
        return true
    }
    // the editor opens on these colours
    function open(main, second, pick) {
        draftMain = String(main).toUpperCase()
        draftSecond = String(second).toUpperCase()
        which = duo && pick === "second" ? "second" : "main"
        load(which === "second" ? draftSecond : draftMain)
        hexField.text = currentHex
    }
    function choose(w) {
        which = w
        load(w === "second" ? draftSecond : draftMain)
        hexField.text = currentHex
    }
    // the colour in the square goes into the one being changed, and the interface follows
    function take() {
        if (which === "second") draftSecond = currentHex; else draftMain = currentHex
        preview(draftMain, draftSecond)
    }
    function drag() { hexField.text = currentHex; take() }

    // white text on the colour (buttons, badges) needs a contrast of about 3
    function lin(x) { return x <= 0.03928 ? x / 12.92 : Math.pow((x + 0.055) / 1.055, 2.4) }
    function contrastOf(c) { return 1.05 / (0.2126 * lin(c.r) + 0.7152 * lin(c.g) + 0.0722 * lin(c.b) + 0.05) }
    readonly property real contrast: duo ? Math.min(contrastOf(Qt.color(draftMain)), contrastOf(Qt.color(draftSecond))) : contrastOf(Qt.color(draftMain))
    function darker(hex) {
        var c = Qt.color(hex)
        if (contrastOf(c) >= 3) return hex
        var h = c.hsvHue >= 0 ? c.hsvHue : 0, s = Math.max(c.hsvSaturation, 0.55), v = c.hsvValue
        while (v > 0.2 && contrastOf(Qt.hsva(h, s, v, 1)) < 3.2) v -= 0.02
        return hexOf(Qt.hsva(h, s, v, 1))
    }
    function darken() {
        draftMain = darker(draftMain)
        if (duo) draftSecond = darker(draftSecond)
        load(which === "second" ? draftSecond : draftMain)
        hexField.text = currentHex
        preview(draftMain, draftSecond)
    }

    component Knob: Rectangle {
        width: 14; height: 14; radius: 7
        border.width: 2; border.color: "#ffffff"
        Rectangle { z: -1; anchors.fill: parent; anchors.margins: -1; radius: 8; color: "transparent"; border.width: 1; border.color: Qt.rgba(0, 0, 0, 0.25) }
    }

    Item {
        id: pad
        x: 14; y: 14
        width: Math.min(300, Math.round((parent.width - 42) * 0.46))
        height: side.implicitHeight
        Rectangle {
            id: sv
            width: parent.width; height: parent.height - 24
            radius: 8
            gradient: Gradient {
                orientation: Gradient.Horizontal
                GradientStop { position: 0; color: "#ffffff" }
                GradientStop { position: 1; color: Qt.hsva(root.hue / 360, 1, 1, 1) }
            }
            Accessible.role: Accessible.Slider
            Accessible.name: I18n.t("饱和度与亮度")
            Rectangle {
                anchors.fill: parent
                radius: 8
                gradient: Gradient {
                    GradientStop { position: 0; color: Qt.rgba(0, 0, 0, 0) }
                    GradientStop { position: 1; color: "#000000" }
                }
            }
            Knob { x: root.sat * sv.width - 7; y: (1 - root.val) * sv.height - 7; color: root.current }
            MouseArea {
                anchors.fill: parent
                anchors.margins: -6
                preventStealing: true
                function take(m) {
                    root.sat = Math.min(1, Math.max(0, (m.x - 6) / sv.width))
                    root.val = 1 - Math.min(1, Math.max(0, (m.y - 6) / sv.height))
                    root.drag()
                }
                onPressed: m => take(m)
                onPositionChanged: m => take(m)
            }
        }
        Rectangle {
            id: hueBar
            y: parent.height - 12
            width: parent.width; height: 12
            radius: 6
            gradient: Gradient {
                orientation: Gradient.Horizontal
                GradientStop { position: 0; color: "#ff0000" }
                GradientStop { position: 0.1667; color: "#ffff00" }
                GradientStop { position: 0.3333; color: "#00ff00" }
                GradientStop { position: 0.5; color: "#00ffff" }
                GradientStop { position: 0.6667; color: "#0000ff" }
                GradientStop { position: 0.8333; color: "#ff00ff" }
                GradientStop { position: 1; color: "#ff0000" }
            }
            Accessible.role: Accessible.Slider
            Accessible.name: I18n.t("色相")
            Knob { x: root.hue / 360 * hueBar.width - 7; y: -1; color: Qt.hsva(root.hue / 360, 1, 1, 1) }
            MouseArea {
                anchors.fill: parent
                anchors.margins: -8
                preventStealing: true
                function take(m) { root.hue = Math.min(359.9, Math.max(0, (m.x - 8) / hueBar.width * 359.9)); root.drag() }
                onPressed: m => take(m)
                onPositionChanged: m => take(m)
            }
        }
    }

    Column {
        id: side
        anchors { left: pad.right; leftMargin: 20; right: parent.right; rightMargin: 14 }
        y: 14
        spacing: 10
        // which colour, and its value
        Item {
            width: parent.width; height: Theme.control
            NextboxSegmented {
                visible: root.duo
                width: 150
                value: root.which
                options: [{ value: "main", label: I18n.t("第一色") }, { value: "second", label: I18n.t("第二色") }]
                onChosen: v => root.choose(v)
            }
            Rectangle { visible: !root.duo; width: Theme.control; height: Theme.control; radius: 8; color: root.current; border.width: 1; border.color: Theme.line }
            NextboxTextField {
                id: hexField
                anchors.right: parent.right
                width: 110
                mono: true
                Accessible.name: I18n.t("HEX 颜色值")
                onEdited: t => { if (root.load(t)) root.take() }
                onCommitted: root.apply(root.draftMain, root.draftSecond)
            }
        }
        // what the choice looks like in use
        Rectangle {
            width: parent.width; height: looks.height + 24
            radius: 8
            color: Theme.cardSolid
            border.width: 1; border.color: Theme.line
            Column {
                id: looks
                x: 12; y: 12
                width: parent.width - 24
                spacing: 10
                NextboxText { text: I18n.t("预览"); color: Theme.text3; font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold }
                Rectangle {
                    width: parent.width; height: 26; radius: 8
                    gradient: Gradient {
                        orientation: Gradient.Horizontal
                        GradientStop { position: 0; color: root.draftMain }
                        GradientStop { position: 1; color: root.duo ? root.draftSecond : root.draftMain }
                    }
                }
                Row {
                    spacing: 10
                    Rectangle {
                        width: 54; height: 26; radius: 7; anchors.verticalCenter: parent.verticalCenter
                        gradient: Gradient {
                            orientation: Gradient.Horizontal
                            GradientStop { position: 0; color: root.draftMain }
                            GradientStop { position: 1; color: root.duo ? root.draftSecond : root.draftMain }
                        }
                        NextboxText { anchors.centerIn: parent; text: I18n.t("连接"); color: "#ffffff"; font.pixelSize: Theme.fsSmall; font.weight: Font.Bold }
                    }
                    Rectangle {
                        width: tag.width + 14; height: 20; radius: 10; anchors.verticalCenter: parent.verticalCenter
                        color: Theme.mix(root.draftMain, Theme.cardSolid, 0.14)
                        NextboxText { id: tag; anchors.centerIn: parent; text: "VLESS"; color: root.draftMain; font.pixelSize: Theme.fsFaint; font.weight: Font.Bold }
                    }
                    Rectangle {
                        width: 30; height: 17; radius: 9; color: root.draftMain; anchors.verticalCenter: parent.verticalCenter
                        Rectangle { x: 15; y: 2; width: 13; height: 13; radius: 7; color: "#ffffff" }
                    }
                    NextboxText { text: I18n.t("选中的文字"); color: root.draftMain; font.weight: Theme.semiBold; anchors.verticalCenter: parent.verticalCenter }
                }
            }
        }
        // whether white text reads on it
        Item {
            width: parent.width
            height: Math.max(Theme.controlSm, note.height)
            NextboxIcon { id: mark; anchors.verticalCenter: parent.verticalCenter; name: root.contrast >= 3 ? "check" : "warn"; size: 14; color: root.contrast >= 3 ? Theme.good : Theme.mid }
            NextboxText {
                id: note
                anchors { left: mark.right; leftMargin: 6; right: deepen.visible ? deepen.left : parent.right; rightMargin: deepen.visible ? 8 : 0; verticalCenter: parent.verticalCenter }
                text: root.contrast >= 3 ? I18n.t("文字清晰可读") : I18n.t("颜色偏浅，按钮上的白字会看不清")
                color: root.contrast >= 3 ? Theme.good : Theme.mid
                font.pixelSize: Theme.fsSmall
                wrapMode: Text.Wrap
                lineHeight: 1.2
            }
            NextboxButton { id: deepen; visible: root.contrast < 3; anchors { right: parent.right; verticalCenter: parent.verticalCenter } small: true; text: I18n.t("自动加深"); onClicked: root.darken() }
        }
        Row {
            anchors.right: parent.right
            spacing: 8
            NextboxButton { small: true; text: I18n.t("取消"); onClicked: root.cancel() }
            NextboxButton { small: true; kind: "primary"; text: I18n.t("应用"); onClicked: root.apply(root.draftMain, root.draftSecond) }
        }
    }
}
