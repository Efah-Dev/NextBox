import QtQuick
import NextBox

// The colour panel of 主题色 (frontend/src/views/settings/ColorPanel.vue):
// a square for saturation and brightness, a bar for the hue, the HEX value,
// and a check that white text stays readable on the colour. The colour
// follows while it is dragged (moved); it is kept when the drag ends or a
// HEX value is typed (settled).
Rectangle {
    id: root
    property string value: "#F472B6"
    signal moved(string hex)
    signal settled(string hex)
    signal done()

    implicitWidth: 460
    implicitHeight: 14 + 150 + 12 + 12 + 14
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
    onValueChanged: if (String(value).toUpperCase() !== currentHex) { load(value); hexField.text = currentHex }
    Component.onCompleted: { load(value); hexField.text = currentHex }

    // white text on the colour (buttons, badges) needs a contrast of about 3
    function lin(x) { return x <= 0.03928 ? x / 12.92 : Math.pow((x + 0.055) / 1.055, 2.4) }
    function contrastOf(c) { return 1.05 / (0.2126 * lin(c.r) + 0.7152 * lin(c.g) + 0.0722 * lin(c.b) + 0.05) }
    readonly property real contrast: contrastOf(current)
    function darken() {
        var s = Math.max(sat, 0.55), v = val
        while (v > 0.2 && contrastOf(Qt.hsva(hue / 360, s, v, 1)) < 3.2) v -= 0.02
        sat = s; val = v
        hexField.text = currentHex
        settled(currentHex)
    }
    function drag() { hexField.text = currentHex; moved(currentHex) }

    component Knob: Rectangle {
        width: 14; height: 14; radius: 7
        border.width: 2; border.color: "#ffffff"
        Rectangle { z: -1; anchors.fill: parent; anchors.margins: -1; radius: 8; color: "transparent"; border.width: 1; border.color: Qt.rgba(0, 0, 0, 0.25) }
    }

    Item {
        id: pad
        x: 14; y: 14
        width: parent.width - 14 - 14 - 184 - 14
        height: 174
        Rectangle {
            id: sv
            width: parent.width; height: 150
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
                onReleased: root.settled(root.currentHex)
            }
        }
        Rectangle {
            id: hueBar
            y: 162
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
                onReleased: root.settled(root.currentHex)
            }
        }
    }

    // The right side, as tall as the square and the bar beside it: the value
    // at the top, what the colour looks like in use, whether white text reads
    // on it, and the two buttons in one line along the bottom.
    Item {
        id: side
        anchors { left: pad.right; leftMargin: 14; right: parent.right; rightMargin: 14; top: pad.top; bottom: pad.bottom }
        Column {
            width: parent.width
            spacing: 10
            Row {
                width: parent.width
                spacing: 8
                Rectangle { width: 32; height: 32; radius: 8; color: root.current; border.width: 1; border.color: Theme.line }
                NextboxTextField {
                    id: hexField
                    width: parent.width - 40
                    mono: true
                    Accessible.name: I18n.t("HEX 颜色值")
                    onEdited: t => { if (root.load(t)) { root.moved(root.currentHex); root.settled(root.currentHex) } }
                    onCommitted: root.done()
                }
            }
            // what the colour looks like in use
            Rectangle {
                width: parent.width; height: 44
                radius: 8
                color: Theme.cardSolid
                border.width: 1; border.color: Theme.line
                Row {
                    anchors.centerIn: parent
                    spacing: 10
                    Rectangle {
                        width: 50; height: 24; radius: 7; color: root.current; anchors.verticalCenter: parent.verticalCenter
                        NextboxText { anchors.centerIn: parent; text: I18n.t("连接"); color: "#ffffff"; font.pixelSize: Theme.fsSmall; font.weight: Font.Bold }
                    }
                    Rectangle {
                        width: tag.width + 14; height: 20; radius: 10; anchors.verticalCenter: parent.verticalCenter
                        color: Theme.mix(root.current, Theme.cardSolid, 0.14)
                        NextboxText { id: tag; anchors.centerIn: parent; text: "VLESS"; color: root.current; font.pixelSize: Theme.fsFaint; font.weight: Font.Bold }
                    }
                    Rectangle {
                        width: 30; height: 17; radius: 9; color: root.current; anchors.verticalCenter: parent.verticalCenter
                        Rectangle { x: 15; y: 2; width: 13; height: 13; radius: 7; color: "#ffffff" }
                    }
                }
            }
            Row {
                width: parent.width
                spacing: 6
                NextboxIcon { id: mark; y: 2; name: root.contrast >= 3 ? "check" : "warn"; size: 13; color: root.contrast >= 3 ? Theme.good : Theme.mid }
                NextboxText {
                    width: parent.width - mark.width - 6
                    text: root.contrast >= 3 ? I18n.t("文字清晰可读") : I18n.t("颜色偏浅，按钮上的白字会看不清")
                    color: root.contrast >= 3 ? Theme.good : Theme.text2
                    font.pixelSize: Theme.fsFaint
                    wrapMode: Text.Wrap
                    maximumLineCount: 2
                    lineHeight: 1.2
                }
            }
        }
        NextboxButton {
            visible: root.contrast < 3
            anchors { left: parent.left; bottom: parent.bottom }
            small: true
            text: I18n.t("自动加深")
            onClicked: root.darken()
        }
        NextboxButton {
            anchors { right: parent.right; bottom: parent.bottom }
            kind: "primary"
            small: true
            text: I18n.t("完成")
            onClicked: root.done()
        }
    }
}
