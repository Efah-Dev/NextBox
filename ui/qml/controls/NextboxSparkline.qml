import QtQuick
import QtQuick.Shapes
import NextBox

// The traffic of the last minute: download as a filled line, upload dashed.
Item {
    id: root
    property var up: []
    property var down: []
    readonly property int samples: 60
    readonly property real peak: Math.max(1024, Math.max.apply(null, up.concat(down, [0]))) * 1.15

    implicitHeight: 66

    function path(values, close) {
        var pts = values.slice(-samples)
        if (pts.length < 2 || width <= 0) return ""
        var step = width / (samples - 1), offset = (samples - pts.length) * step, h = height
        var x0 = offset, y0 = h - pts[0] / peak * h
        var d = "M" + x0.toFixed(1) + "," + y0.toFixed(1)
        for (var i = 1; i < pts.length; i++) {
            var x1 = offset + i * step, y1 = h - pts[i] / peak * h, cx = (x0 + x1) / 2
            d += " C" + cx.toFixed(1) + "," + y0.toFixed(1) + " " + cx.toFixed(1) + "," + y1.toFixed(1) + " " + x1.toFixed(1) + "," + y1.toFixed(1)
            x0 = x1; y0 = y1
        }
        if (close) d += " L" + width.toFixed(1) + "," + h + " L" + offset.toFixed(1) + "," + h + " Z"
        return d
    }

    Repeater {
        model: 3
        Shape {
            required property int index
            y: Math.round(root.height / 4 * (index + 1))
            ShapePath {
                strokeColor: Theme.line
                strokeWidth: 1
                strokeStyle: ShapePath.DashLine
                dashPattern: [3, 4]
                startX: 0; startY: 0
                PathLine { x: root.width; y: 0 }
            }
        }
    }
    Shape {
        anchors.fill: parent
        preferredRendererType: Theme.xNoCurve ? Shape.GeometryRenderer : Shape.CurveRenderer
        ShapePath {
            strokeColor: "transparent"
            fillGradient: LinearGradient {
                x1: 0; y1: 0; x2: 0; y2: root.height
                GradientStop { position: 0; color: Theme.fade(Theme.accent, 0.28) }
                GradientStop { position: 1; color: Theme.fade(Theme.accent, 0) }
            }
            PathSvg { path: root.path(root.down, true) }
        }
        ShapePath {
            strokeColor: Theme.accent
            strokeWidth: 2
            fillColor: "transparent"
            joinStyle: ShapePath.RoundJoin
            PathSvg { path: root.path(root.down, false) }
        }
        ShapePath {
            strokeColor: Theme.chartUp
            strokeWidth: 2
            fillColor: "transparent"
            strokeStyle: ShapePath.DashLine
            dashPattern: [2.5, 1.5]
            joinStyle: ShapePath.RoundJoin
            PathSvg { path: root.path(root.up, false) }
        }
    }
}
