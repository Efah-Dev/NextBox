import QtQuick
import QtQuick.Shapes
import NextBox

// A dashed rule, as wide as it is made: one line drawn in dashes of 4 with
// gaps of 4. (It was a small rectangle for every dash behind a clip, some
// ninety to a rule, on every row of the settings.)
Shape {
    id: root
    height: 1
    preferredRendererType: Shape.GeometryRenderer
    ShapePath {
        strokeColor: Theme.line; strokeWidth: 1; fillColor: "transparent"
        strokeStyle: ShapePath.DashLine; dashPattern: [4, 4]
        capStyle: ShapePath.FlatCap
        startX: 0; startY: 0.5
        PathLine { x: root.width; y: 0.5 }
    }
}
