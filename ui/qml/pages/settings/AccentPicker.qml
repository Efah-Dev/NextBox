import QtQuick
import NextBox

// 主题色 (frontend/src/views/settings/AccentPicker.vue): one colour — the
// presets, the last colours of one's own, and the colour panel — or two: the
// preset pairs, or a main and a second colour of one's own, which can be
// exchanged. A colour follows in the whole interface while it is dragged and
// is saved when the drag ends.
Column {
    id: root
    width: parent ? parent.width : 0

    readonly property var presets: ["#F472B6", "#1370F3", "#0EA5E9", "#10B981", "#8B5CF6", "#F97316", "#E5484D", "#475569"]
    // two-colour presets: main, second
    readonly property var pairs: [["#F472B6", "#60A5FA"], ["#8B5CF6", "#34D399"], ["#F97316", "#6366F1"], ["#F43F5E", "#22D3EE"], ["#0EA5E9", "#A3E635"], ["#EC4899", "#FACC15"]]
    readonly property string main: String(Session.settings.accentColor || "#F472B6")
    readonly property string second: String(Session.settings.accentColor2 || "#60A5FA")
    readonly property bool duo: Session.settings.themeStyle === "duo"
    readonly property var recent: Session.settings.recentColors || []
    function same(a, b) { return String(a).toLowerCase() === String(b).toLowerCase() }
    function isPreset(c) { return presets.some(p => same(p, c)) }
    function isPair(a, b) { return pairs.some(p => same(p[0], a) && same(p[1], b)) }

    // the colour in the panel: "", "main" or "second"
    property string editing: ""
    // two colours of one's own: the chips for the main and the second are shown
    property bool customOpen: duo && !isPair(main, second)
    onDuoChanged: { editing = ""; customOpen = duo && !isPair(main, second) }

    function close() {
        if (editing === "") return
        if (!duo && !isPreset(main)) {
            var c = main.toUpperCase()
            Session.patch({ recentColors: [c].concat(recent.filter(x => String(x).toUpperCase() !== c)).slice(0, 4) })
        }
        editing = ""
    }

    component Swatch: NextboxPressable {
        id: sw
        property color first
        property color other: first
        property bool on: false
        property string tip
        width: 26; height: 26
        pressScale: 0.9
        Accessible.name: tip
        // the ring of the chosen one
        Rectangle {
            anchors.centerIn: parent
            width: 26; height: 26; radius: 13
            color: "transparent"
            border.width: 2
            border.color: sw.first
            opacity: sw.on ? 1 : 0
            scale: sw.on ? 1 : 0.8
            Behavior on opacity { NumberAnimation { duration: Motion.fast } }
            Behavior on scale { NumberAnimation { duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeBounce } }
        }
        Rectangle {
            anchors.centerIn: parent
            width: sw.on ? 16 : sw.hovered ? 24 : 22
            height: width; radius: width / 2
            rotation: 45
            gradient: Gradient {
                orientation: Gradient.Horizontal
                GradientStop { position: 0; color: sw.first }
                GradientStop { position: 0.499; color: sw.first }
                GradientStop { position: 0.501; color: sw.other }
                GradientStop { position: 1; color: sw.other }
            }
            Behavior on width { NumberAnimation { duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeBounce } }
        }
    }
    component Pill: NextboxPressable {
        id: pill
        property bool on: false
        property string text
        property color dot: "transparent"
        property bool wheel: false
        width: pillRow.width + 20; height: 26
        pressScale: 0.96
        Accessible.name: text
        Rectangle {
            anchors.fill: parent; radius: 13
            color: pill.on ? Theme.accentSoft2 : pill.hovered ? Theme.fillHover : Theme.fill
            Behavior on color { ColorAnimation { duration: Motion.fast } }
        }
        Row {
            id: pillRow
            anchors.centerIn: parent
            spacing: 6
            Rectangle {
                visible: pill.wheel
                width: 16; height: 16; radius: 8; anchors.verticalCenter: parent.verticalCenter
                gradient: Gradient {
                    orientation: Gradient.Horizontal
                    GradientStop { position: 0; color: "#ff5f6d" }
                    GradientStop { position: 0.33; color: "#ffc371" }
                    GradientStop { position: 0.66; color: "#47d7ac" }
                    GradientStop { position: 1; color: "#5b8def" }
                }
            }
            Rectangle { visible: !pill.wheel; width: 16; height: 16; radius: 5; color: pill.dot; anchors.verticalCenter: parent.verticalCenter }
            NextboxText {
                text: pill.text; font.pixelSize: Theme.fsSmall; anchors.verticalCenter: parent.verticalCenter
                color: pill.on ? Theme.accent : Theme.text
                Behavior on color { ColorAnimation { duration: Motion.fast } }
            }
        }
    }

    NextboxSettingRow {
        label: I18n.t("主题色"); hint: I18n.t("标题栏、主要按钮和选中状态的颜色")
        Row {
            visible: !root.duo
            spacing: 6
            Repeater {
                model: root.presets
                Swatch { required property string modelData; first: modelData; tip: modelData; on: root.same(root.main, modelData); onClicked: { root.editing = ""; Session.patch({ accentColor: modelData }) } }
            }
            Rectangle { visible: root.recent.length > 0; width: 1; height: 18; color: Theme.line; anchors.verticalCenter: parent.verticalCenter }
            Repeater {
                model: root.recent
                Swatch { required property string modelData; first: modelData; tip: I18n.t("最近使用") + " " + modelData; on: root.same(root.main, modelData); onClicked: { root.editing = ""; Session.patch({ accentColor: modelData }) } }
            }
            Pill {
                wheel: true; text: I18n.t("自定义")
                on: root.editing === "main" || (!root.isPreset(root.main) && !root.recent.some(r => root.same(r, root.main)))
                onClicked: root.editing !== "" ? root.close() : root.editing = "main"
            }
        }
        Row {
            visible: root.duo
            spacing: 6
            Repeater {
                model: root.pairs
                Swatch {
                    required property var modelData
                    first: modelData[0]; other: modelData[1]; tip: modelData.join(" × ")
                    on: !root.customOpen && root.same(root.main, modelData[0]) && root.same(root.second, modelData[1])
                    onClicked: { root.editing = ""; root.customOpen = false; Session.patch({ accentColor: modelData[0], accentColor2: modelData[1] }) }
                }
            }
            Pill { wheel: true; text: I18n.t("自定义"); on: root.customOpen; onClicked: { root.customOpen = !root.customOpen; if (!root.customOpen) root.editing = "" } }
        }
    }
    NextboxSettingRow {
        shown: root.duo && root.customOpen
        label: I18n.t("自定义双色"); hint: I18n.t("标题栏和主要按钮从主色渐变到副色")
        Pill { text: I18n.t("主色"); dot: root.main; on: root.editing === "main"; onClicked: root.editing = root.editing === "main" ? "" : "main" }
        NextboxButton { small: true; icon: "swap"; Accessible.name: I18n.t("对调主色和副色"); onClicked: Session.patch({ accentColor: root.second, accentColor2: root.main }) }
        Pill { text: I18n.t("副色"); dot: root.second; on: root.editing === "second"; onClicked: root.editing = root.editing === "second" ? "" : "second" }
    }
    // the colour panel opens below the row it belongs to
    Item {
        id: panelRow
        property real reveal: root.editing !== "" ? 1 : 0
        Behavior on reveal { NumberAnimation { duration: Motion.morph; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeDecel } }
        width: parent.width
        height: (panel.implicitHeight + 14) * reveal
        visible: reveal > 0
        opacity: reveal
        clip: reveal < 1
        ColorPanel {
            id: panel
            anchors.right: parent.right
            width: Math.min(460, parent.width)
            value: root.editing === "second" ? root.second : root.main
            onMoved: hex => { if (root.editing === "second") Theme.accentSecond = hex; else Theme.accent = hex }
            onSettled: hex => Session.patch(root.editing === "second" ? { accentColor2: hex } : { accentColor: hex })
            onDone: root.close()
        }
    }
    NextboxSettingRow {
        label: I18n.t("双色"); hint: I18n.t("标题栏和主要按钮从主题色渐变到第二种颜色"); last: true
        NextboxSwitch {
            checked: root.duo
            onToggled: on => Session.patch({ themeStyle: on ? "duo" : "", accentColor2: Session.settings.accentColor2 || "#60A5FA" })
        }
    }
}
