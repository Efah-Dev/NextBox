import QtQuick
import NextBox

// A text that says how something stands (测试中 → 123 ms, 检测中… → the
// result, 请稍候): when it changes, the old one goes and the new one comes,
// instead of one being replaced by the other in a frame. Give it `value` and
// `tone`, not `text` and `color`: both change together, at the moment the
// text is not seen. The two never lie on top of each other (see Motion), and
// the whole change takes Motion.base.
//
// live: off while a view hands the row it stands in to another entry; the
// text of the new entry is then simply there.
NextboxText {
    id: root
    property string value
    property color tone: Theme.text
    property bool live: true
    // (text and colour are set, not bound: bound, they would have changed before the change is seen here)
    property bool ready: false
    Component.onCompleted: { ready = true; take() }

    function take() { if (text !== value) text = value; if (color !== tone) color = tone }
    function takeTone() { if (!swap.running) color = tone }
    function settle() { swap.stop(); opacity = 1; take() }
    onValueChanged: {
        if (!ready || text === value) return
        if (!live || !visible || text === "" || value === "" || Motion.reduced) settle()
        else if (!swap.running) swap.start()     // one on its way takes the newest text when it gets there
    }
    // (a value that came while the text before it was already on its way in: it is next)
    function follow() { if (ready && !swap.running && text !== value) { if (!live || !visible || value === "" || Motion.reduced) settle(); else swap.start() } }
    // (later: when the text changes in the same moment, the colour waits for it)
    onToneChanged: if (ready) Qt.callLater(root.takeTone)
    onLiveChanged: if (ready && !live) settle()
    onVisibleChanged: if (ready && !visible) settle()

    SequentialAnimation {
        id: swap
        NumberAnimation { target: root; property: "opacity"; to: 0; duration: Motion.press; easing.type: Easing.InQuad }
        ScriptAction { script: root.take() }
        NumberAnimation { target: root; property: "opacity"; to: 1; duration: Motion.fast; easing.type: Easing.OutCubic }
        onFinished: Qt.callLater(root.follow)
    }
}
