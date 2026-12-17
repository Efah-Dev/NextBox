import QtQuick
import NextBox

// A switch bound to one setting (its JSON name): saved when switched.
NextboxSwitch {
    property string key
    checked: !!Session.settings[key]
    onToggled: on => { var c = {}; c[key] = on; Session.patch(c) }
}
