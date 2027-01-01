import QtQuick
import NextBox

// Messages at the lower right of the window: what an action did, or why it
// failed. The newest is the lowest and pushes the others up; each leaves by
// itself (an error and one with a button stay longer), by its ✕ or by a click
// on it, and none leaves while the pointer rests on one of them.
//
// kind: "info", "success", "error", or "warn" (amber: something went on
// without a part of it, and can be put right). A message may carry one or two
// buttons of its own: { action, actionText, action2, action2Text }; pressed,
// `acted` says which.
//
// A failure is shown as what failed with, underneath, why and what can be
// done (internal/errtext says it for the calls of the core; a text that only
// has "…：…" is parted here). It has 报告问题, and 重试 when the same call
// may work a second time.
Item {
    id: root
    width: 360
    // room for the four it shows at most. Nothing of this item takes the
    // pointer from the page below: only the messages themselves do.
    height: 480

    // 报告问题 on an error message
    signal report(string what)
    // An action offered for the next message of success (查看 for the nodes an
    // import left out): the message about the import gets it as a button. When
    // no message follows, the offer becomes a message of its own.
    signal acted(string what)
    // 重试: the call that failed ({ method, params }), to be made again
    signal again(var call)
    property string offered: ""
    property string offeredText: ""
    // (a second offer while one waits: the first becomes a message of its own at once)
    function offer(what, text) {
        if (offered && offered !== what) push({ title: offeredText, kind: "info", action: offered })
        offered = what; offeredText = text; offerAlone.restart()
    }
    Timer { id: offerAlone; interval: 1500; onTriggered: if (root.offered) { var w = root.offered; root.offered = ""; root.push({ title: root.offeredText, kind: "info", action: w }) } }

    function show(text, kind) {
        var act = ""
        if (offered && kind === "success") { act = offered; offered = ""; offerAlone.stop() }
        var o = { title: String(text), kind: kind || "info", action: act, raw: String(text) }
        // "what failed：why" in one text
        if (o.kind === "error") {
            var i = o.title.indexOf("：")
            // (3.1.1) "what failed。which one：why" (an import that found nothing usable): the first
            // sentence is what failed, and the rest, however long the name in it, is read under it
            // (a long text only: a short one of two sentences stays as it was)
            var dot = o.title.indexOf("。"), stop = 1
            if (dot < 0) { dot = o.title.indexOf(". "); stop = 2 }
            if (o.title.length > 48 && dot > 0 && dot <= 40 && dot + stop < o.title.length && (i < 0 || dot < i)) { o.detail = o.title.slice(dot + stop).trim(); o.title = o.title.slice(0, dot) }
            else if (i > 0 && i <= 24 && i < o.title.length - 1) { o.detail = o.title.slice(i + 1).trim(); o.title = o.title.slice(0, i) }
        }
        push(o)
    }
    // a failure the core explained: { text, title, detail, call }
    function fail(what) {
        push({ title: what.title || what.text, detail: what.detail || "", kind: "error", raw: what.text, call: what.call || null })
    }

    property int serial: 0
    property var calls: ({})   // by uid: the call a 重试 makes again
    property int resting: 0    // messages under the pointer
    function push(o) {
        serial += 1
        if (o.call) calls[serial] = o.call
        var long = o.kind === "error" || o.kind === "warn" || !!o.action
        list.insert(0, { uid: serial, title: o.title || "", detail: o.detail || "", raw: o.raw || o.title || "", kind: o.kind, action: o.action || "", actionText: o.actionText || "",
                         action2: o.action2 || "", action2Text: o.action2Text || "", retry: !!o.call, left: o.kind === "warn" ? 12000 : long ? 8000 : 3500 })
        while (list.count > 4) drop(list.count - 1)
    }
    function drop(i) { delete calls[list.get(i).uid]; list.remove(i) }
    function dismiss(uid) {
        for (var i = 0; i < list.count; i++) if (list.get(i).uid === uid) { drop(i); return }
    }

    ListModel { id: list }
    Timer {
        interval: 250; repeat: true; running: list.count > 0 && root.resting <= 0
        onTriggered: {
            for (var i = list.count - 1; i >= 0; i--) {
                var left = list.get(i).left - interval
                if (left <= 0) root.drop(i)
                else list.setProperty(i, "left", left)
            }
        }
    }

    ListView {
        id: view
        anchors.fill: parent
        model: list
        interactive: false
        verticalLayoutDirection: ListView.BottomToTop
        spacing: 10
        add: Transition {
            ParallelAnimation {
                NumberAnimation { property: "opacity"; from: 0; to: 1; duration: Motion.appear; easing.type: Easing.OutCubic }
                NumberAnimation { property: "x"; from: 28; to: 0; duration: Motion.arrive; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeArrive }
            }
        }
        remove: Transition {
            ParallelAnimation {
                NumberAnimation { property: "opacity"; to: 0; duration: Motion.leave; easing.type: Easing.InQuad }
                NumberAnimation { property: "x"; to: 28; duration: Motion.leave; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeAccel }
            }
        }
        // the others make room, or close up; one whose arrival this cuts short still ends in place
        displaced: Transition {
            NumberAnimation { properties: "y"; duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut }
            NumberAnimation { property: "opacity"; to: 1; duration: Motion.fast }
            NumberAnimation { property: "x"; to: 0; duration: Motion.fast }
        }

        delegate: Item {
            id: toast
            required property int uid
            required property string title
            required property string detail
            required property string raw
            required property string kind
            required property string action
            required property string actionText
            required property string action2
            required property string action2Text
            required property bool retry
            readonly property color tone: kind === "error" ? Theme.bad : kind === "success" ? Theme.good : kind === "warn" ? Theme.mid : Theme.accent
            width: view.width
            height: Math.max(52, body.height + 24)

            NextboxGlass { anchors.fill: parent; radius: Theme.radius + 2; shadowBlur: 26; shadowY: 8; frosted: true }
            HoverHandler { id: over; onHoveredChanged: root.resting += hovered ? 1 : -1 }
            Component.onDestruction: if (over.hovered) root.resting -= 1
            // a click on the message takes it away (its buttons take their own clicks)
            TapHandler {
                onTapped: (point) => {
                    var p = point.position
                    if (actions.visible && p.y >= body.y + actions.y - 4 && p.x >= body.x && p.x <= body.x + actions.width + 4) return
                    if (p.x >= closer.x - 4 && p.y <= closer.y + closer.height + 4) return
                    root.dismiss(toast.uid)
                }
            }

            Rectangle {
                x: 14; y: 12
                width: 28; height: 28; radius: 14
                color: Theme.fade(toast.tone, Theme.dark ? 0.20 : 0.13)
                NextboxIcon {
                    anchors.centerIn: parent
                    name: toast.kind === "error" ? "close" : toast.kind === "success" ? "check" : toast.kind === "warn" ? "warn" : "info"
                    size: 15; stroke: 2.4
                    color: toast.tone
                }
            }
            Column {
                id: body
                x: 54; y: 12
                width: parent.width - x - 40
                NextboxText {
                    width: parent.width
                    // one line stands level with the disc beside it
                    topPadding: 5; bottomPadding: 5
                    text: toast.title
                    font.weight: Font.Bold
                    wrapMode: Text.Wrap
                    // (3.1.1: an import that found nothing says which node and why; that is read whole)
                    maximumLineCount: 6
                    elide: Text.ElideRight
                }
                NextboxText {
                    visible: toast.detail !== ""
                    width: parent.width
                    bottomPadding: 3
                    text: toast.detail
                    color: Theme.text2
                    font.pixelSize: Theme.fsSmall
                    wrapMode: Text.Wrap
                    maximumLineCount: 10
                    elide: Text.ElideRight
                }
                Item { visible: actions.visible; width: 1; height: 7 }
                Row {
                    id: actions
                    visible: toast.kind === "error" || toast.action !== ""
                    spacing: 8
                    bottomPadding: 2
                    NextboxButton {
                        visible: toast.retry
                        small: true; kind: "soft"
                        text: I18n.t("重试")
                        // (first what it does, then away with it: nothing of a message that is gone may still be asked for)
                        onClicked: { var c = root.calls[toast.uid], id = toast.uid; if (c) root.again(c); root.dismiss(id) }
                    }
                    NextboxButton {
                        visible: toast.action !== ""
                        small: true; kind: "soft"
                        text: toast.actionText !== "" ? toast.actionText : I18n.t("查看")
                        onClicked: { var w = toast.action, id = toast.uid; root.acted(w); root.dismiss(id) }
                    }
                    NextboxButton {
                        visible: toast.action2 !== ""
                        small: true
                        text: toast.action2Text
                        onClicked: { var w = toast.action2, id = toast.uid; root.acted(w); root.dismiss(id) }
                    }
                    NextboxButton {
                        visible: toast.kind === "error"
                        small: true
                        text: I18n.t("报告问题")
                        // the message goes along: the report window shows what went wrong
                        onClicked: { var what = toast.raw, id = toast.uid; root.report(what); root.dismiss(id) }
                    }
                }
            }
            NextboxButton {
                id: closer
                anchors { right: parent.right; rightMargin: 8; top: parent.top; topMargin: 10 }
                width: 24; height: 24
                kind: "ghost"
                icon: "close"; iconSize: 13
                textColor: Theme.text3
                Accessible.name: I18n.t("关闭")
                onClicked: root.dismiss(toast.uid)
            }
        }
    }
}
