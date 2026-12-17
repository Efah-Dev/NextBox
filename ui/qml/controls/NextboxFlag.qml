import QtQuick
import NextBox

// A country flag, or a faint globe when the country is not known. The
// drawings are in assets/flags (tools/gen-flags.mjs), one per country code.
Item {
    id: root
    property string code
    property real size: 16
    readonly property bool known: /^[A-Za-z]{2}$/.test(code) && flag.status !== Image.Error

    implicitWidth: size * 1.3
    implicitHeight: size

    Image {
        id: flag
        anchors.centerIn: parent
        width: root.size
        height: root.size * 0.75
        // drawn at the size shown, for every screen scale
        sourceSize: Qt.size(width, height)
        source: /^[A-Za-z]{2}$/.test(root.code) ? "qrc:/qt/qml/NextBox/assets/flags/" + root.code.toUpperCase() + ".svg" : ""
        visible: root.known
        asynchronous: false
    }
    NextboxIcon {
        visible: !root.known
        anchors.centerIn: parent
        name: "nodes"
        size: root.size * 0.95
        stroke: 1.8
        color: Theme.text3
        opacity: 0.6
    }
}
