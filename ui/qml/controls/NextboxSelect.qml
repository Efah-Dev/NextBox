import QtQuick
import NextBox

// A choice from a list: the box shows the chosen one, the list opens below.
// options: [{ value, label }]. A longer list can be told apart into sections
// and say more about its entries: { section: "…" } is a heading, { separator:
// true } a line; an option may have `hint` (a second, smaller line), `icon`
// and `accent` (it does something else than choosing: 新建…). A list with
// icons marks the chosen entry by a tint and a tick at its right end; a plain
// one, as ever, by a tick before it.
NextboxPressable {
    id: root
    property var options: []
    property var value
    property bool small: false
    signal chosen(var value)

    readonly property var current: options.find(o => o.section === undefined && !o.separator && o.value === value)
    readonly property bool rich: options.some(o => !!o.icon)
    implicitWidth: 170
    implicitHeight: small ? Theme.controlSm : Theme.control
    pressScale: 1
    Accessible.role: Accessible.ComboBox
    Accessible.name: current ? current.label : ""
    onClicked: open()
    // (also for the probes, and for whoever wants the list open without a click)
    function open() { list.active = true; list.item.openUnder(root, 4) }
    // The list is made when it is first opened: a page full of selects held a
    // closed menu for each, at about half a megabyte apiece.
    readonly property bool listOpen: list.item !== null && list.item.opened

    Rectangle {
        anchors.fill: parent
        radius: Theme.radiusSm
        color: Theme.inputBg
        border.width: 1
        border.color: root.listOpen ? Theme.accent : root.hovered ? Theme.mix(Theme.accent, Theme.inputBorder, 0.35) : Theme.inputBorder
        Behavior on border.color { ColorAnimation { duration: Motion.fast } }
    }
    NextboxText {
        anchors { left: parent.left; leftMargin: 10; right: arrow.left; rightMargin: 6; verticalCenter: parent.verticalCenter }
        text: root.current ? root.current.label : ""
        font.pixelSize: root.small ? Theme.fsSmall : Theme.fsBody
    }
    NextboxIcon {
        id: arrow
        anchors { right: parent.right; rightMargin: 8; verticalCenter: parent.verticalCenter }
        name: "chevron"; size: 12; color: root.listOpen ? Theme.accent : Theme.text3
        rotation: root.listOpen ? 270 : 90
        Behavior on rotation { NumberAnimation { duration: Motion.base; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut } }
        Behavior on color { ColorAnimation { duration: Motion.fast } }
    }
    Loader {
        id: list
        active: false
        sourceComponent: NextboxMenu {
        minWidth: root.width
        items: root.options.map(o => o.section !== undefined ? { title: true, label: o.section } : o.separator ? { separator: true }
            : root.rich ? { label: o.label, hint: o.hint || "", icon: o.icon || "", accent: !!o.accent, checked: o.value === root.value, run: () => root.chosen(o.value) }
            : { label: o.label, hint: o.hint || "", icon: o.value === root.value ? "check" : "", run: () => root.chosen(o.value) })
        }
    }
}
