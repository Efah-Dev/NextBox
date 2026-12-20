import QtQuick
import QtQuick.Controls.Basic
import QtQuick.Effects
import NextBox

// The one dialog: a title, the content, and the buttons at the lower right
// (the main one last). Esc cancels, Enter confirms.
Popup {
    id: root
    property string title
    property string confirmText: I18n.t("确定")
    property string cancelText: I18n.t("取消")
    property bool danger: false          // the main button deletes something
    property bool confirmEnabled: true
    property bool busy: false
    default property alias content: body.data
    // what stands at the left of the buttons' line (a quiet button such as 忽略这个版本)
    property alias footLeft: footLeftRow.data
    signal confirmed()
    // the other button: it closes the dialog unless cancelCloses is off
    signal rejected()
    property bool cancelCloses: true

    parent: Overlay.overlay
    anchors.centerIn: parent
    width: 440
    modal: true
    dim: true
    padding: 0
    closePolicy: busy ? Popup.NoAutoClose : Popup.CloseOnEscape
    Overlay.modal: Rectangle { color: Qt.rgba(10 / 255, 20 / 255, 40 / 255, 0.35); Behavior on opacity { NumberAnimation { duration: Motion.base } } }
    // a dialog holds forms and long texts: about a third as clear as a menu, so what is behind it does not read through
    background: NextboxGlass { radius: 18; shadowBlur: 36; shadowY: 16; tint: 1 - (1 - Theme.glassPane) * 0.25 }
    enter: Transition {
        ParallelAnimation {
            NumberAnimation { property: "opacity"; from: 0; to: 1; duration: Motion.appear; easing.type: Easing.OutCubic }
            NumberAnimation { property: "scale"; from: 0.95; to: 1; duration: Motion.arrive; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeArrive }
        }
    }
    exit: Transition {
        ParallelAnimation {
            NumberAnimation { property: "opacity"; to: 0; duration: Motion.fast; easing.type: Easing.InQuad }
            NumberAnimation { property: "scale"; to: 0.97; duration: Motion.fast; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeAccel }
        }
    }

    contentItem: Column {
        padding: 20
        bottomPadding: 0
        spacing: 14
        Item {
            width: root.width - 40
            height: 24
            NextboxText { anchors { left: parent.left; right: closeButton.left; rightMargin: 8; verticalCenter: parent.verticalCenter } text: root.title; font.pixelSize: 16; font.weight: Font.Bold }
            NextboxPressable {
                id: closeButton
                anchors { right: parent.right; rightMargin: -6; verticalCenter: parent.verticalCenter }
                width: 28; height: 28
                enabled: !root.busy
                activeFocusOnTab: false
                Accessible.name: I18n.t("关闭")
                // like Esc: where the second button means something of its own (cancelCloses off), this only closes
                onClicked: { if (root.cancelCloses) root.rejected(); root.close() }
                Rectangle { anchors.fill: parent; radius: Theme.radiusSm; color: parent.hovered ? Theme.hover : Theme.fade(Theme.hover, 0); Behavior on color { ColorAnimation { duration: Motion.fast } } }
                NextboxIcon { anchors.centerIn: parent; name: "close"; size: 14; color: parent.hovered ? Theme.text : Theme.text3 }
            }
        }
        Flickable {
            acceptedButtons: Qt.NoButton     // the wheel, the touchpad and the bar scroll; a press and drag with the mouse does not
            ScrollBar.vertical: NextboxScrollBar {}
            id: bodyFlick
            width: root.width - 40
            height: Math.min(body.height, Math.max(160, (root.parent ? root.parent.height : 640) - 168))
            contentHeight: body.height
            clip: body.height > height
            boundsBehavior: Flickable.StopAtBounds
            // room for the scroll bar while there is one
            Column { id: body; width: bodyFlick.width - (bodyFlick.clip ? 14 : 0); spacing: 10 }
            // the edge the content goes on behind
            Rectangle { visible: bodyFlick.clip && !bodyFlick.atYEnd; parent: bodyFlick; anchors.bottom: parent.bottom; width: parent.width; height: 1; color: Theme.line }
        }
        // The buttons, on a shade of their own across the dialog's foot (as in
        // NextBox 2): a quiet one may stand at the left, the answer is at the right.
        Item {
            x: -20
            width: root.width
            height: 60
            Rectangle {
                anchors.fill: parent
                // opaque: the buttons never stand on what shows through the glass
                color: Theme.mix(Theme.text, Theme.cardSolid, Theme.dark ? 0.06 : 0.035)
                bottomLeftRadius: 18; bottomRightRadius: 18
            }
            Rectangle { width: parent.width; height: 1; color: Theme.line }
            Row {
                id: footLeftRow
                anchors { left: parent.left; leftMargin: 20; verticalCenter: parent.verticalCenter }
                spacing: 8
            }
            Row {
                anchors { right: parent.right; rightMargin: 20; verticalCenter: parent.verticalCenter }
                spacing: 8
                // no second button where there is nothing to say no to (cancelText "")
                NextboxButton { visible: root.cancelText !== ""; text: root.cancelText; enabled: !root.busy; onClicked: { root.rejected(); if (root.cancelCloses) root.close() } }
                NextboxButton {
                    kind: "primary"
                    text: root.busy ? I18n.t("请稍候…") : root.confirmText
                    enabled: root.confirmEnabled && !root.busy
                    onClicked: root.confirmed()
                }
            }
        }
    }
    Shortcut { sequences: ["Return", "Enter"]; enabled: root.opened && root.confirmEnabled && !root.busy; onActivated: root.confirmed() }
}
