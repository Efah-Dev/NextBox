import QtQuick
import NextBox

// Text in the interface: the body size and colour unless told otherwise.
Text {
    color: Theme.text
    font.family: Theme.font
    font.pixelSize: Theme.fsBody
    font.weight: Font.Medium
    font.hintingPreference: Font.PreferNoHinting
    // The weight is given to the variable font as its axis value: left to the
    // font matching, in-between weights (500, 600) came out as the thinnest one.
    //
    // The value is the weight times a factor that depends on how light the
    // text's colour is. NextBox 2 drew its text with Chromium, which thickens
    // the strokes of light text so that it does not look thinner than dark
    // text; Qt does not. Measured against Edge at 100, 125, 150 and 200 %
    // (the same lines, the ink of each compared): dark text agrees at 0.97,
    // the grey of hints needs 1.2, white text 1.25. In steps of 20, so that
    // a colour that changes gradually does not ask for a new weight each frame.
    function thicken(l) {
        if (l <= 0.16) return 0.97
        if (l <= 0.45) return 0.97 + (l - 0.16) / 0.29 * 0.06
        if (l <= 0.63) return 1.03 + (l - 0.45) / 0.18 * 0.17
        if (l <= 0.90) return 1.20 + (l - 0.63) / 0.27 * 0.05
        return 1.25
    }
    // (The colour is read here, when it has changed, and not in a binding of
    // its own: a binding that reads `color` made Qt evaluate the colour's
    // binding, and those it depends on, while the text was still being
    // created, before they could see the ids around them, and they failed.
    // For the same reason nothing is read before the text is complete: the
    // font changes several times while it is being made, and each change
    // came here.)
    property bool made: false
    function fitWeight() {
        if (!made) return
        var luma = 0.299 * color.r + 0.587 * color.g + 0.114 * color.b
        var asked = font.weight === Theme.semiBold ? 600 : font.weight
        var w = Math.min(900, Math.round(asked * thicken(luma) * AppInfo.weightScale / 20) * 20)
        if (font.variableAxes.wght !== w) font.variableAxes = { "wght": w }
    }
    onFontChanged: fitWeight()
    onColorChanged: fitWeight()
    Component.onCompleted: { made = true; fitWeight() }
    elide: Text.ElideRight
    textFormat: Text.PlainText
    // figures keep their width as they change
    property bool tabular: false
    font.features: tabular ? ({ "tnum": 1 }) : ({})
}
