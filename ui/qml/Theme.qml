pragma Singleton
import QtQuick
import "Palette.js" as Palette

// The design tokens: every colour, size and font the interface uses. The
// values are those NextBox 2.7 had. Pages and
// controls read them from here and define none of their own.
QtObject {
    id: theme

    // ---- what the user chooses (设置 → 外观)
    property bool dark: false
    property color accent: "#f472b6"
    property bool duo: true
    property color accentSecond: "#6ea8fe"
    // brightness of the light theme (20 = as designed) and depth of the dark one (60)
    property int lightLevel: 20
    property int darkLevel: 60
    // a background picture: its file address, how solid the cards are over it
    // (30..100) and how far it is blurred (0, 8 or 24)
    property url background: ""
    property int glass: 78
    property int backgroundBlur: 8
    readonly property bool hasBackground: background != ""
    // Mica behind the window (Windows 11): the window paints no background of its own
    property bool mica: false
    // cards, menus and dialogs of clear glass (设置 → 外观); off: opaque
    property bool glassOn: true
    // how clear the glass is (设置 → 外观 → 透明度): 1 nearly solid … 100 clear; 0 = not chosen, shown as 45
    property int glassLevel: 0
    readonly property int glassShown: glassLevel > 0 ? Math.min(100, glassLevel) : 45
    // the tint of a pane (menus, dialogs, messages): never so thin that the text on it is hard to read
    readonly property real glassPane: !glassOn ? 1 : Math.max(0.5, 0.96 - glassShown * 0.0044 - (dark ? 0.04 : 0))
    // the tint of a glass card without a background picture (0.22 at 45, as before)
    readonly property real glassCard: glassShown <= 45 ? 0.60 - 0.38 * (glassShown - 1) / 44 : 0.22 - 0.14 * (glassShown - 45) / 55
    // the window's scene, which glass panes show through (Main.qml sets it)
    property Item backdrop: null
    readonly property var xp: Qt.application.arguments
    readonly property bool xNoGlow: xp.indexOf("--x-noglow") >= 0
    readonly property bool xNoShadow: xp.indexOf("--x-noshadow") >= 0
    readonly property bool xNoCurve: xp.indexOf("--x-nocurve") >= 0
    readonly property bool xNoWarm: xp.indexOf("--x-nowarm") >= 0      // measuring: a page alone, the others are not made in the background
    readonly property bool seeThrough: mica && !hasBackground && WindowFrame.micaSupported
    readonly property var pal: Palette.palette(dark, dark ? darkLevel : lightLevel)

    // ---- helpers
    // mix(a, b, share): CSS color-mix(in srgb, a share, b)
    function mix(a, b, share) {
        return Qt.rgba(a.r * share + b.r * (1 - share), a.g * share + b.g * (1 - share),
                       a.b * share + b.b * (1 - share), a.a * share + b.a * (1 - share))
    }
    // fade(c, share): CSS color-mix(in srgb, c share, transparent)
    function fade(c, share) {
        return Qt.rgba(c.r, c.g, c.b, c.a * share)
    }
    readonly property color white: "#ffffff"
    readonly property color black: "#000000"

    // ---- surfaces and text
    // cardSolid: what dialogs and menus are made of; card: the cards of the
    // pages, see-through over a background picture
    readonly property color cardSolid: pal ? pal.card : dark ? "#1b2230" : "#ffffff"
    readonly property color card: hasBackground ? fade(cardSolid, glass / 100) : cardSolid
    readonly property color bg: hasBackground || seeThrough ? "transparent" : dark ? (pal ? pal.base : "#121722") : mix(accent, Qt.color(pal ? pal.base : "#f4f6fa"), 0.06)
    // the window's own colour where nothing may show through (the lock screen)
    readonly property color bgSolid: dark ? (pal ? pal.base : "#121722") : mix(accent, Qt.color(pal ? pal.base : "#f4f6fa"), 0.06)
    readonly property color bgDeco1: fade(accent, dark ? 0.14 : 0.12)
    readonly property color bgDeco2: dark ? fade(Qt.color("#6d5cff"), 0.10) : duo ? fade(accent2, 0.14) : fade(accent, 0.09)
    readonly property color panel: seeThrough ? fade(cardSolid, dark ? 0.45 : 0.55) : hasBackground ? fade(cardSolid, Math.min(100, glass + 8) / 100) : fade(pal ? Qt.color(pal.panel) : dark ? Qt.color("#1b2230") : white, dark ? 0.88 : 0.86)
    readonly property color cardBorder: dark ? Qt.rgba(1, 1, 1, 0.05) : Qt.rgba(19 / 255, 60 / 255, 130 / 255, 0.07)
    readonly property color text: pal ? pal.text : dark ? "#e3e9f3" : "#1d2a3b"
    readonly property color text2: pal ? pal.text2 : dark ? "#9eabbf" : "#5a6a80"
    readonly property color text3: pal ? pal.text3 : dark ? "#66738a" : "#95a2b5"
    readonly property color line: pal ? pal.line : dark ? "#2a3344" : "#e3e9f2"
    readonly property color inputBg: pal ? pal.inputBg : dark ? "#151b27" : "#ffffff"
    readonly property color inputBorder: pal ? pal.inputBorder : dark ? "#313b4e" : "#d5dfee"

    // ---- the accent and what is derived from it
    readonly property color accent2: duo ? accentSecond : mix(accent, white, 0.80)
    readonly property color accentSoft: mix(accent, cardSolid, dark ? 0.16 : 0.10)
    readonly property color accentSoft2: mix(accent, cardSolid, dark ? 0.26 : 0.18)
    // glass (cards of the home page, the title bar)
    readonly property color glassTop: dark ? mix(white, cardSolid, 0.10) : white
    readonly property color glassRim: dark ? Qt.rgba(1, 1, 1, 0.13) : Qt.rgba(1, 1, 1, 0.92)
    readonly property color glassShade: dark ? "#000000" : Qt.rgba(17 / 255, 52 / 255, 110 / 255, 1)
    readonly property color glassShadow: dark ? Qt.rgba(0, 0, 0, 0.34) : Qt.rgba(17 / 255, 52 / 255, 110 / 255, 0.10)
    readonly property color accentLine: mix(accent, cardSolid, dark ? 0.45 : 0.35)
    readonly property color btnAccent: mix(accent, black, 0.86)
    readonly property color btnAccent2: duo ? mix(accent2, black, 0.86) : btnAccent
    readonly property color launch2: duo ? accent2 : mix(accent, white, 0.72)
    readonly property color chartUp: duo ? accent2 : "#22b07d"
    readonly property color tabActive: mix(accent, black, 0.80)

    // ---- controls: a neutral fill with a darker bottom edge
    readonly property color hover: dark ? Qt.rgba(1, 1, 1, 0.05) : fade(text, 0.06)
    readonly property color fill: dark ? Qt.rgba(1, 1, 1, 0.055) : mix(text, cardSolid, 0.03)
    readonly property color fillHover: dark ? Qt.rgba(1, 1, 1, 0.085) : mix(text, cardSolid, 0.065)
    readonly property color fillPress: dark ? Qt.rgba(1, 1, 1, 0.035) : mix(text, cardSolid, 0.10)
    readonly property color stroke: dark ? Qt.rgba(1, 1, 1, 0.07) : Qt.rgba(17 / 255, 40 / 255, 80 / 255, 0.10)
    readonly property color strokeBottom: dark ? Qt.rgba(0, 0, 0, 0.35) : Qt.rgba(17 / 255, 40 / 255, 80 / 255, 0.17)
    readonly property color thumb: dark ? mix(white, cardSolid, 0.09) : cardSolid

    // ---- meaning
    readonly property color good: "#17a35a"
    readonly property color mid: "#d99a06"
    readonly property color slow: "#e46d16"
    readonly property color bad: "#e5484d"

    // ---- shadows (colour, vertical offset, blur)
    readonly property color shadowColor: dark ? Qt.rgba(0, 0, 0, 0.30) : Qt.rgba(17 / 255, 52 / 255, 110 / 255, 0.07)
    readonly property color shadowHoverColor: dark ? Qt.rgba(0, 0, 0, 0.35) : Qt.rgba(17 / 255, 52 / 255, 110 / 255, 0.10)

    // ---- sizes
    readonly property int radius: 12        // cards, dialogs
    readonly property int radiusSm: 8       // controls
    readonly property int titleBar: 50
    readonly property int sideWidth: 264
    readonly property int control: 32
    // the controls of the settings are one column: this wide, against the right edge of their card
    readonly property int controlWidth: 220
    readonly property int controlSm: 26
    // spacing: multiples of 2 up to 24, as the 2.7.0 layout uses them
    readonly property int s2: 2
    readonly property int s4: 4
    readonly property int s6: 6
    readonly property int s8: 8
    readonly property int s10: 10
    readonly property int s12: 12
    readonly property int s14: 14
    readonly property int s16: 16
    readonly property int s18: 18
    readonly property int s20: 20
    readonly property int s24: 24

    // ---- type
    readonly property string font: AppInfo.uiFamily
    // One typeface everywhere. "mono" was a second, monospace one for addresses and figures; on
    // Windows it came out as Cascadia Mono or Consolas, thinner than the rest of the text. The
    // interface's font has digits of one width, so columns of numbers line up without it.
    readonly property string mono: font
    // The family for a text that is usually an address or a figure but can be a
    // sentence ("检测中…", an error): the monospace font has no Chinese, and
    // Windows then draws it with whatever font it falls back to, thin and unlike
    // the rest. Chinese gets the interface's own font.
    function monoFor(text) { return font }
    // Semi-bold text. Not Font.DemiBold (600): for exactly that weight Qt finds no face of the
    // system's Noto Sans SC and thickens a lighter one artificially, on top of the weight the
    // variable font is already given: the letters come out 15 % heavier, wider and smeared.
    // One less is matched without that; NextboxText reads it as 600.
    readonly property int semiBold: 599
    readonly property int fsFaint: 11
    readonly property int fsSmall: 12
    readonly property int fsBody: 13
    readonly property int fsTitle: 14
    readonly property int fsHero: 15
    readonly property int fsLaunch: 18
    readonly property int fsFigure: 22

    function latencyColor(ms) {
        if (ms < 0) return bad
        if (ms === 0) return text3
        if (ms < 300) return good
        if (ms < 800) return mid
        return slow
    }
}
