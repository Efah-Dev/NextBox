import QtQuick
import NextBox

// Several lines bound to one setting (a list of domains or IP ranges, one a
// line): saved when the field is left.
NextboxTextArea {
    id: area
    property string key
    function stored() { return Session.settings[key] === undefined ? "" : String(Session.settings[key]) }
    function show() { if (!input.activeFocus) text = stored() }
    function save() { if (text !== stored()) { var c = {}; c[key] = text; Session.patch(c) } }
    Component.onCompleted: show()
    Connections { target: Session; function onSettingsChanged() { area.show() } }
    Connections { target: area.input; function onActiveFocusChanged() { if (!area.input.activeFocus) area.save() } }
}
