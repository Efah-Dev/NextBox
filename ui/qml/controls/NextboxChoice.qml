import QtQuick
import NextBox

// A few options one below the other, one of them chosen; each may have a
// line about it. For a choice that needs more words than a segmented
// control has room for.
Column {
    id: root
    property var options: []      // [{ value, label, hint }]
    property string value
    signal chosen(string value)
    spacing: 6
    Repeater {
        model: root.options
        Rectangle {
            id: opt
            required property var modelData
            readonly property bool on: modelData.value === root.value
            width: root.width
            height: body.height + 20
            radius: Theme.radiusSm
            color: Theme.fill
            // the pointer's tint and the chosen one's are layers that fade (see NextboxTint)
            NextboxTint { radius: opt.radius; color: Theme.hover; shown: hover.hovered && !opt.on }
            NextboxTint { radius: opt.radius; color: Theme.accentSoft; border.width: 1; border.color: Theme.accentLine; shown: opt.on }
            Accessible.role: Accessible.RadioButton
            Accessible.name: modelData.label
            Accessible.checked: on
            HoverHandler { id: hover; cursorShape: Qt.PointingHandCursor }
            TapHandler { onTapped: root.chosen(opt.modelData.value) }
            Rectangle {
                x: 12; anchors.verticalCenter: parent.verticalCenter
                width: 16; height: 16; radius: 8
                color: "transparent"
                border.width: opt.on ? 5 : 1.5
                border.color: opt.on ? Theme.accent : Theme.text3
                Behavior on border.width { NumberAnimation { duration: Motion.fast; easing.type: Easing.OutCubic } }
                Behavior on border.color { ColorAnimation { duration: Motion.fast } }
            }
            Column {
                id: body
                x: 38; y: 10
                width: parent.width - 50
                spacing: 2
                NextboxText { width: parent.width; text: opt.modelData.label; wrapMode: Text.Wrap; font.weight: opt.on ? Theme.semiBold : Font.Medium }
                NextboxText { visible: !!opt.modelData.hint; width: parent.width; text: opt.modelData.hint || ""; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsFaint }
            }
        }
    }
}
