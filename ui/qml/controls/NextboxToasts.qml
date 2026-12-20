import QtQuick
import QtQuick.Effects
import NextBox

// Messages at the lower right of the window: what an action did, or why it
// failed. They leave by themselves; an error stays longer.
Item {
    id: root
    width: 320
    height: column.height

    // 报告问题 on an error message
    signal report(string what)
    // An action offered for the next message of success (查看 for the nodes an
    // import left out): the message about the import gets it as a button. When
    // no message follows, the offer becomes a message of its own.
    signal acted(string what)
    property string offered: ""
    property string offeredText: ""
    function offer(what, text) { offered = what; offeredText = text; offerAlone.restart() }
    Timer { id: offerAlone; interval: 1500; onTriggered: if (root.offered) { var w = root.offered; root.offered = ""; list.append({ text: root.offeredText, kind: "info", born: Date.now(), action: w }) } }
    function show(text, kind) {
        var act = ""
        if (offered && kind === "success") { act = offered; offered = ""; offerAlone.stop() }
        list.append({ text: text, kind: kind || "info", born: Date.now(), action: act })
        if (list.count > 4) list.remove(0)
    }

    ListModel { id: list }
    Timer {
        interval: 500; repeat: true; running: list.count > 0
        onTriggered: {
            for (var i = list.count - 1; i >= 0; i--) {
                var item = list.get(i)
                if (Date.now() - item.born > (item.kind === "error" || item.action ? 8000 : 3500)) list.remove(i)
            }
        }
    }

    Column {
        id: column
        width: parent.width
        spacing: 8
        move: Transition { NumberAnimation { properties: "y"; duration: Motion.slow; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut } }
        add: Transition {
            ParallelAnimation {
                NumberAnimation { property: "opacity"; from: 0; to: 1; duration: Motion.appear; easing.type: Easing.OutCubic }
                NumberAnimation { property: "x"; from: 24; to: 0; duration: Motion.arrive; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeArrive }
            }
        }
        Repeater {
            model: list
            Item {
                id: toast
                required property string text
                required property string kind
                required property string action
                required property int index
                width: column.width
                height: label.implicitHeight + (kind === "error" || action ? 38 : 22)
                NextboxGlass { anchors.fill: parent; radius: Theme.radius + 2; shadowBlur: 20; shadowY: 6; rim: toast.kind === "error" ? Theme.fade(Theme.bad, 0.55) : (Theme.dark ? Qt.rgba(1, 1, 1, 0.16) : Qt.rgba(1, 1, 1, 0.85)) }
                Rectangle {
                    x: 12; anchors.verticalCenter: parent.verticalCenter
                    width: 8; height: 8; radius: 4
                    color: toast.kind === "error" ? Theme.bad : toast.kind === "success" ? Theme.good : Theme.accent
                }
                NextboxText {
                    id: label
                    x: 30; y: 11
                    width: parent.width - 44
                    text: toast.text
                    wrapMode: Text.Wrap
                    maximumLineCount: 4
                }
                // a click on the toast takes it away; one on the link at its foot belongs to the link
                TapHandler {
                    onTapped: (point) => {
                        if ((toast.kind === "error" || toast.action !== "") && point.position.y > toast.height - 28 && point.position.x > toast.width - 96) return
                        list.remove(toast.index)
                    }
                }
                NextboxText {
                    visible: toast.action !== ""
                    anchors { right: parent.right; rightMargin: 12; bottom: parent.bottom; bottomMargin: 6 }
                    text: I18n.t("查看")
                    color: Theme.accent
                    font.pixelSize: Theme.fsFaint; font.weight: Font.Bold
                    font.underline: actHover.hovered
                    Accessible.role: Accessible.Button; Accessible.name: text
                    HoverHandler { id: actHover; cursorShape: Qt.PointingHandCursor }
                    TapHandler { onTapped: { var w = toast.action; list.remove(toast.index); root.acted(w) } }
                }
                NextboxText {
                    visible: toast.kind === "error"
                    anchors { right: parent.right; rightMargin: 12; bottom: parent.bottom; bottomMargin: 6 }
                    text: I18n.t("报告问题")
                    color: reportHover.hovered ? Theme.accent : Theme.text3
                    font.pixelSize: Theme.fsFaint
                    font.underline: reportHover.hovered
                    Accessible.role: Accessible.Button; Accessible.name: text
                    HoverHandler { id: reportHover; cursorShape: Qt.PointingHandCursor }
                    // the message goes along: the report window shows what went wrong
                    TapHandler { onTapped: { var what = toast.text; list.remove(toast.index); root.report(what) } }
                }
            }
        }
    }
}
