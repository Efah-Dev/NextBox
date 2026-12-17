import QtQuick
import NextBox

// A page the prototype does not include yet.
Item {
    property bool entrance: true
    property string title
    Column {
        anchors.centerIn: parent
        spacing: 12
        NextboxIcon { anchors.horizontalCenter: parent.horizontalCenter; name: "layers"; size: 40; color: Theme.text3; opacity: 0.5 }
        NextboxText { anchors.horizontalCenter: parent.horizontalCenter; text: I18n.t("原型暂未包含此页"); color: Theme.text3 }
    }
}
