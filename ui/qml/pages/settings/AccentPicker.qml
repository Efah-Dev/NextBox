import QtQuick
import NextBox

// 主题色: one colour or two (样式), the presets first, and 自定义 for a colour
// of one's own (or a pair), which opens the editor below. The interface
// follows a colour while it is being changed there; it is kept with 应用.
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

    // the editor for colours of one's own
    property bool editing: false
    readonly property bool own: duo ? !isPair(main, second) : !isPreset(main) && !recent.some(r => same(r, main))
    onDuoChanged: if (editing) cancelEdit()
    function openEditor() { panel.duo = duo; panel.open(main, second, "main"); editing = true }
    function cancelEdit() {
        Theme.accent = main
        Theme.accentSecond = second
        editing = false
    }
    function applyEdit(m, s2) {
        var change = { accentColor: m }
        if (duo) change.accentColor2 = s2
        else if (!isPreset(m)) change.recentColors = [m].concat(recent.filter(x => String(x).toUpperCase() !== m)).slice(0, 4)
        Session.patch(change)
        editing = false
    }

    // a pair of colours: a pill that runs from the one to the other
    component Pair: NextboxPressable {
        id: pr
        property color first
        property color other
        property bool on: false
        width: 44; height: 26
        pressScale: 0.92
        Rectangle {
            anchors.centerIn: parent
            width: 44; height: 26; radius: 13
            color: "transparent"
            border.width: 2
            border.color: Theme.text
            opacity: pr.on ? 1 : 0
            Behavior on opacity { NumberAnimation { duration: Motion.fast } }
        }
        Rectangle {
            anchors.centerIn: parent
            width: pr.on ? 36 : pr.hovered ? 44 : 42
            height: pr.on ? 18 : pr.hovered ? 26 : 24
            radius: height / 2
            gradient: Gradient {
                orientation: Gradient.Horizontal
                GradientStop { position: 0; color: pr.first }
                GradientStop { position: 1; color: pr.other }
            }
            Behavior on width { NumberAnimation { duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeBounce } }
            Behavior on height { NumberAnimation { duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeBounce } }
        }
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
        label: I18n.t("主题色"); hint: I18n.t("标题栏、主要按钮和选中状态的颜色；双色从第一色渐变到第二色")
        NextboxSegmented {
            width: Theme.controlWidth
            value: root.duo ? "duo" : "one"
            options: [{ value: "one", label: I18n.t("单色") }, { value: "duo", label: I18n.t("双色") }]
            onChosen: v => Session.patch({ themeStyle: v === "duo" ? "duo" : "", accentColor2: Session.settings.accentColor2 || "#60A5FA" })
        }
    }
    NextboxSettingRow {
        label: I18n.t("预设"); last: !root.editing
        Row {
            id: onePresets
            visible: !root.duo
            spacing: 6
            onVisibleChanged: if (visible) oneIn.restart()
            NumberAnimation { id: oneIn; target: onePresets; property: "opacity"; from: 0; to: 1; duration: Motion.slow }
            Repeater {
                model: root.presets
                Swatch { required property string modelData; first: modelData; tip: modelData; on: !root.editing && root.same(root.main, modelData); onClicked: { if (root.editing) root.cancelEdit(); Session.patch({ accentColor: modelData }) } }
            }
            Rectangle { visible: root.recent.length > 0; width: 1; height: 18; color: Theme.line; anchors.verticalCenter: parent.verticalCenter }
            Repeater {
                model: root.recent
                Swatch { required property string modelData; first: modelData; tip: I18n.t("最近使用") + " " + modelData; on: !root.editing && root.same(root.main, modelData); onClicked: { if (root.editing) root.cancelEdit(); Session.patch({ accentColor: modelData }) } }
            }
        }
        Row {
            id: duoPresets
            visible: root.duo
            spacing: 8
            onVisibleChanged: if (visible) duoIn.restart()
            NumberAnimation { id: duoIn; target: duoPresets; property: "opacity"; from: 0; to: 1; duration: Motion.slow }
            Repeater {
                model: root.pairs
                Pair {
                    required property var modelData
                    first: modelData[0]; other: modelData[1]
                    Accessible.name: modelData.join(" × ")
                    on: !root.editing && root.same(root.main, modelData[0]) && root.same(root.second, modelData[1])
                    onClicked: { if (root.editing) root.cancelEdit(); Session.patch({ accentColor: modelData[0], accentColor2: modelData[1] }) }
                }
            }
        }
        Pill { anchors.verticalCenter: parent.verticalCenter; wheel: true; text: I18n.t("自定义"); on: root.editing || root.own; onClicked: root.editing ? root.cancelEdit() : root.openEditor() }
    }
    // the editor opens below the presets
    Item {
        id: panelRow
        property real reveal: root.editing ? 1 : 0
        Behavior on reveal { NumberAnimation { duration: Motion.morph; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeDecel } }
        width: parent.width
        height: (panel.implicitHeight + 14) * reveal
        visible: reveal > 0
        opacity: reveal
        clip: reveal < 1
        ColorPanel {
            id: panel
            width: parent.width
            onPreview: (m, s2) => { Theme.accent = m; if (root.duo) Theme.accentSecond = s2 }
            onApply: (m, s2) => root.applyEdit(m, s2)
            onCancel: root.cancelEdit()
        }
    }
}
