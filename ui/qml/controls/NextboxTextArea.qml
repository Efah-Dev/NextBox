import QtQuick
import QtQuick.Controls.Basic
import NextBox

// Several lines of text (pasted links, lists of addresses).
Rectangle {
    id: root
    property alias text: input.text
    property string placeholder
    readonly property alias input: input

    implicitWidth: 300
    implicitHeight: 110
    radius: Theme.radiusSm
    color: Theme.inputBg
    border.width: 1
    border.color: input.activeFocus ? Theme.accent : Theme.inputBorder
    Behavior on border.color { ColorAnimation { duration: Motion.fast } }

    // the focus ring, as a text field has it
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
    Flickable {
        acceptedButtons: Qt.NoButton     // the wheel, the touchpad and the bar scroll; a press and drag with the mouse does not
        ScrollBar.vertical: NextboxScrollBar {}
        id: flick
        anchors { fill: parent; margins: 8 }
        clip: true
        contentHeight: input.contentHeight
        boundsBehavior: Flickable.StopAtBounds
        function follow(r) { if (contentY > r.y) contentY = r.y; else if (contentY + height < r.y + r.height) contentY = r.y + r.height - height }
        TextEdit {
            id: input
            width: flick.width
            height: Math.max(flick.height, contentHeight)     // the whole box takes the click, not only the lines that hold text
            wrapMode: TextEdit.WrapAnywhere
            selectByMouse: true
            color: Theme.text
            selectionColor: Theme.accentSoft2
            selectedTextColor: Theme.text
            font.family: Theme.mono
            font.pixelSize: Theme.fsSmall
            onCursorRectangleChanged: flick.follow(cursorRectangle)
        }
    }
    NextboxText {
        x: 8; y: 8; width: parent.width - 16
        visible: !input.text && !input.preeditText
        text: root.placeholder
        color: Theme.text3
        font.pixelSize: Theme.fsSmall
        wrapMode: Text.Wrap
    }
}
