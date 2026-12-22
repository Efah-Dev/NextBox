import QtQuick
import NextBox

// A one-line text field. `committed` fires when the text is done with (Enter
// or leaving the field), which is when settings are saved.
Rectangle {
    id: root
    property alias text: input.text
    property string placeholder
    property bool small: false
    property bool mono: false
    property bool password: false
    // the unit of a number, shown at the end of the field
    property string suffix
    property alias validator: input.validator
    property alias inputMethodHints: input.inputMethodHints
    readonly property alias input: input
    signal committed(string text)
    signal edited(string text)

    implicitWidth: 200
    implicitHeight: small ? Theme.controlSm : Theme.control
    radius: Theme.radiusSm
    color: Theme.inputBg
    border.width: 1
    border.color: input.activeFocus ? Theme.accent : Theme.inputBorder
    Behavior on border.color { ColorAnimation { duration: Motion.fast } }

    // the focus ring
    Rectangle {
        anchors.fill: parent; anchors.margins: -3
        radius: parent.radius + 3
        color: "transparent"
        border.width: 3
        border.color: Theme.accentSoft2
        opacity: input.activeFocus ? 1 : 0
        visible: opacity > 0
        Behavior on opacity { NumberAnimation { duration: Motion.fast; easing.type: Easing.OutCubic } }
        z: -1
    }
    TextInput {
        id: input
        anchors { fill: parent; leftMargin: 10; rightMargin: root.suffix ? unit.width + 16 : 10 }
        verticalAlignment: TextInput.AlignVCenter
        clip: true
        selectByMouse: true
        color: Theme.text
        selectionColor: Theme.accentSoft2
        selectedTextColor: Theme.text
        font.family: root.mono ? Theme.mono : Theme.font
        font.pixelSize: root.small ? Theme.fsSmall : Theme.fsBody
        font.weight: Font.Medium
        echoMode: root.password ? TextInput.Password : TextInput.Normal
        property string before
        onActiveFocusChanged: if (activeFocus) before = text; else if (text !== before) root.committed(text)
        onAccepted: { if (text !== before) { before = text; root.committed(text) } }
        onTextEdited: root.edited(text)
    }
    NextboxText {
        id: unit
        visible: root.suffix !== ""
        anchors { right: parent.right; rightMargin: 10; verticalCenter: parent.verticalCenter }
        text: root.suffix
        color: Theme.text3
        font.pixelSize: Theme.fsSmall
    }
    NextboxText {
        anchors { left: parent.left; leftMargin: 10; right: parent.right; rightMargin: input.anchors.rightMargin; verticalCenter: parent.verticalCenter }
        visible: !input.text && !input.preeditText
        text: root.placeholder
        color: Theme.text3
        font.pixelSize: input.font.pixelSize
        font.family: input.font.family
    }
}
