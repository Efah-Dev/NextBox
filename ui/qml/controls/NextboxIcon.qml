import QtQuick
import QtQuick.Shapes
import NextBox
import "../Icons.js" as Icons

// A line icon by name (Icons.js), drawn at any size in the given colour.
Item {
    id: root
    property string name
    property real size: 16
    property color color: Theme.text
    property real stroke: 2
    // filled with a colour (a star that is on); lines only by default
    property color fill: "transparent"

    implicitWidth: size
    implicitHeight: size

    Shape {
        width: 24
        height: 24
        scale: root.size / 24
        transformOrigin: Item.TopLeft
        preferredRendererType: Theme.xNoCurve ? Shape.GeometryRenderer : Shape.CurveRenderer
        ShapePath {
            strokeColor: root.color
            strokeWidth: root.stroke
            fillColor: root.fill
            capStyle: ShapePath.RoundCap
            joinStyle: ShapePath.RoundJoin
            PathSvg { path: Icons.paths[root.name] ?? "" }
        }
    }
}
