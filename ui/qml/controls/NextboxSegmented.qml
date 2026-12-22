import QtQuick
import NextBox

// A few choices side by side; a raised thumb springs to the chosen one.
// options: [{ value, label }]
Item {
    id: root
    property var options: []
    property string value
    signal chosen(string value)

    // noneOk: a value that is none of the options leaves all of them unmarked
    property bool noneOk: false
    readonly property int found: options.findIndex(o => o.value === value)
    readonly property int index: Math.max(0, found)
    readonly property real cell: (width - 4) / Math.max(1, options.length)

    implicitHeight: 32
    implicitWidth: 240
    Accessible.role: Accessible.PageTabList

    Rectangle {
        anchors.fill: parent
        radius: 9
        color: Theme.fill
        border.width: 1
        border.color: Theme.stroke
    }
    Rectangle {
        id: thumb
        y: 2
        opacity: !root.noneOk || root.found >= 0 ? 1 : 0
        visible: opacity > 0
        Behavior on opacity { NumberAnimation { duration: Motion.fast } }
        x: 2 + root.index * root.cell
        width: root.cell
        height: parent.height - 4
        radius: 7
        color: Theme.thumb
        border.width: 1
        border.color: Theme.stroke
        Rectangle { z: -1; anchors.fill: parent; anchors.topMargin: 1; anchors.bottomMargin: -1; radius: 7; color: Qt.rgba(17 / 255, 40 / 255, 80 / 255, 0.10) }
        Behavior on x { NumberAnimation { duration: Motion.spring; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeSpring } }
    }
    Row {
        x: 2
        y: 2
        Repeater {
            model: root.options
            Item {
                id: cell
                required property var modelData
                required property int index
                readonly property bool active: index === root.index && (!root.noneOk || root.found >= 0)
                width: root.cell
                height: root.height - 4
                activeFocusOnTab: true
                Keys.onSpacePressed: root.chosen(modelData.value)
                Accessible.role: Accessible.RadioButton
                Accessible.name: modelData.label
                Accessible.checked: active
                HoverHandler { id: hover }
                TapHandler { onTapped: root.chosen(cell.modelData.value) }
                NextboxText {
                    anchors.centerIn: parent
                    width: Math.min(implicitWidth, parent.width - 12)
                    text: cell.modelData.label
                    color: cell.active || hover.hovered ? Theme.text : Theme.text2
                    font.weight: cell.active ? Font.Bold : Font.Medium
                    Behavior on color { ColorAnimation { duration: Motion.fast } }
                }
            }
        }
    }
}
