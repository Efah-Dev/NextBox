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
    background: NextboxGlass { radius: 18; shadowBlur: 36; shadowY: 16 }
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
        spacing: 14
        NextboxText { width: root.width - 40; text: root.title; font.pixelSize: 16; font.weight: Font.Bold }
        Flickable {
            id: bodyFlick
            width: root.width - 40
            height: Math.min(body.height, Math.max(160, (root.parent ? root.parent.height : 640) - 168))
            contentHeight: body.height
            clip: body.height > height
            boundsBehavior: Flickable.StopAtBounds
            Column { id: body; width: bodyFlick.width; spacing: 10 }
            // the edge the content goes on behind
            Rectangle { visible: bodyFlick.clip && !bodyFlick.atYEnd; parent: bodyFlick; anchors.bottom: parent.bottom; width: parent.width; height: 1; color: Theme.line }
        }
        Row {
            anchors.right: parent.right
            anchors.rightMargin: 20
            spacing: 8
            topPadding: 4
            NextboxButton { text: root.cancelText; enabled: !root.busy; onClicked: { root.rejected(); if (root.cancelCloses) root.close() } }
            NextboxButton {
                kind: "primary"
                text: root.busy ? I18n.t("请稍候…") : root.confirmText
                enabled: root.confirmEnabled && !root.busy
                onClicked: root.confirmed()
            }
        }
    }
    Shortcut { sequences: ["Return", "Enter"]; enabled: root.opened && root.confirmEnabled && !root.busy; onActivated: root.confirmed() }
}
