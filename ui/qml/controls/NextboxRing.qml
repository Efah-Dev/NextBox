import QtQuick
import QtQuick.Shapes
import NextBox

// A ring showing one share of a whole (分流去向: the part through the proxy).
Item {
    id: root
    property real share: 0          // 0..100
    property bool idle: false
    property string caption
    property real shown: idle ? 0 : share
    Behavior on shown { NumberAnimation { duration: Motion.slow; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut } }

    readonly property real unit: width / 42
    implicitWidth: 96
    implicitHeight: width

    Shape {
        anchors.fill: parent
        preferredRendererType: Theme.xNoCurve ? Shape.GeometryRenderer : Shape.CurveRenderer
        ShapePath {
            strokeColor: root.idle ? Theme.line : Theme.mix(Theme.good, Theme.card, 0.70)
            strokeWidth: 5.5 * root.unit
            fillColor: "transparent"
            PathAngleArc { centerX: root.width / 2; centerY: root.height / 2; radiusX: 15.915 * root.unit; radiusY: radiusX; startAngle: 0; sweepAngle: 360 }
        }
        ShapePath {
            strokeColor: root.shown > 0 ? Theme.accent : "transparent"
            strokeWidth: 5.5 * root.unit
            fillColor: "transparent"
            capStyle: ShapePath.RoundCap
            PathAngleArc { centerX: root.width / 2; centerY: root.height / 2; radiusX: 15.915 * root.unit; radiusY: radiusX; startAngle: -90; sweepAngle: Math.max(0.01, root.shown * 3.6) }
        }
    }
    Column {
        anchors.centerIn: parent
        anchors.verticalCenterOffset: root.unit * 1.2
        spacing: -root.unit * 0.6
        NextboxText {
            anchors.horizontalCenter: parent.horizontalCenter
            text: root.idle ? "—" : Math.round(root.share) + "%"
            font.pixelSize: Math.max(9, 8 * root.unit)
            font.weight: Font.ExtraBold
        }
        NextboxText {
            anchors.horizontalCenter: parent.horizontalCenter
            text: root.caption
            color: Theme.text3
            font.pixelSize: Math.max(8, 4.2 * root.unit)
        }
    }
}
