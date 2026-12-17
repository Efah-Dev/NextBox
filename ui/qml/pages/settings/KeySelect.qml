import QtQuick
import NextBox

// A choice bound to one setting: saved when chosen.
NextboxSelect {
    property string key
    value: Session.settings[key] === undefined ? "" : Session.settings[key]
    onChosen: v => { var c = {}; c[key] = v; Session.patch(c) }
}
