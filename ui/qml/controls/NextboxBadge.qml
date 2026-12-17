import QtQuick
import NextBox

// A small label in a pill. tone: "accent", "plain", "good", "mid", "bad", "none".
Rectangle {
    id: root
    property string text
    property string tone: "accent"
    property bool struck: false
    readonly property color ink: tone === "good" ? Theme.good : tone === "mid" ? Theme.mid : tone === "bad" ? Theme.bad
                                 : tone === "plain" ? Theme.text2 : tone === "none" ? Theme.text3 : Theme.accent

    implicitHeight: 20
    implicitWidth: label.implicitWidth + 14
    radius: height / 2
    color: tone === "good" ? Theme.mix(Theme.good, Theme.card, 0.13)
         : tone === "mid" ? Theme.mix(Theme.mid, Theme.card, 0.14)
         : tone === "bad" ? Theme.mix(Theme.bad, Theme.card, 0.10)
         : tone === "plain" || tone === "none" ? Theme.hover : Theme.accentSoft

    NextboxText {
        id: label
        anchors.centerIn: parent
        width: Math.min(implicitWidth, root.width - 14)
        text: root.text
        color: root.ink
        font.pixelSize: Theme.fsFaint
        font.weight: tone === "accent" ? Theme.semiBold : Font.Bold
        font.strikeout: root.struck
    }
}
