.pragma library

// Brightness of the light theme and depth of the dark theme (设置 → 外观):
// each level moves the surfaces and the text between fixed end points, in
// OKLab, so the interface only gets lighter or darker and keeps its tint.
// The same figures as the web interface's theme.ts.

var LIGHT_DEFAULT = 20
var DARK_DEFAULT = 60

function hex(h) { return [1, 3, 5].map(function (i) { return parseInt(h.slice(i, i + 2), 16) }) }
function pal(p) { var o = {}; for (var k in p) o[k] = hex(p[k]); return o }

var lightWhite = pal({ base: "#fcfdfe", card: "#ffffff", panel: "#ffffff", line: "#dfe5ee", inputBg: "#ffffff", inputBorder: "#cfd9e8", text: "#18222f", text2: "#566579", text3: "#8f9cb0" })
var lightBright = pal({ base: "#f4f6fa", card: "#ffffff", panel: "#ffffff", line: "#e3e9f2", inputBg: "#ffffff", inputBorder: "#d5dfee", text: "#1d2a3b", text2: "#5a6a80", text3: "#95a2b5" })
var lightDim = pal({ base: "#c3c8d1", card: "#dde1e7", panel: "#d6dae1", line: "#c3cad5", inputBg: "#e4e7ec", inputBorder: "#b3bccb", text: "#0f1826", text2: "#45536a", text3: "#6f7b8f" })
var darkSoft = pal({ base: "#272d39", card: "#323a4a", panel: "#323a4a", line: "#404a5e", inputBg: "#2b3241", inputBorder: "#4a556c", text: "#e9edf4", text2: "#aab5c7", text3: "#7c889d" })
var darkClassic = pal({ base: "#121722", card: "#1b2230", panel: "#1b2230", line: "#2a3344", inputBg: "#151b27", inputBorder: "#313b4e", text: "#e3e9f3", text2: "#9eabbf", text3: "#66738a" })
var darkBlack = pal({ base: "#000000", card: "#000000", panel: "#000000", line: "#1a1d24", inputBg: "#000000", inputBorder: "#262a33", text: "#d9dfe8", text2: "#929daf", text3: "#5a6475" })

function clamp(v, lo, hi) { return Math.max(lo, Math.min(hi, v)) }
function mix(a, b, t) {
    var out = {}
    for (var k in a) out[k] = a[k].map(function (v, i) { return clamp(Math.round(v + (b[k][i] - v) * t), 0, 255) })
    return out
}
function lin(v) { v /= 255; return v <= 0.04045 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4) }
function gam(v) { return 255 * (v <= 0.0031308 ? 12.92 * v : 1.055 * Math.pow(v, 1 / 2.4) - 0.055) }
function toLab(c) {
    var r = lin(c[0]), g = lin(c[1]), b = lin(c[2])
    var l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b)
    var m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b)
    var s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b)
    return [0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s, 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s, 0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s]
}
function fromLab(c) {
    var l = Math.pow(c[0] + 0.3963377774 * c[1] + 0.2158037573 * c[2], 3)
    var m = Math.pow(c[0] - 0.1055613458 * c[1] - 0.0638541728 * c[2], 3)
    var s = Math.pow(c[0] - 0.0894841775 * c[1] - 1.291485548 * c[2], 3)
    return [4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s, -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s, -0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s]
        .map(function (v) { return clamp(Math.round(gam(clamp(v, 0, 1))), 0, 255) })
}
// each colour of the classic palette moves to the lightness of the same
// colour in `end`, a share t of the way; its colourfulness shrinks only as
// it nears white or black
function shade(classic, end, t) {
    var out = {}
    for (var k in classic) {
        var lab = toLab(classic[k]), L0 = lab[0]
        var L = clamp(L0 + (toLab(end[k])[0] - L0) * t, 0, 1)
        var f = L >= L0 ? (L0 >= 1 ? 0 : (1 - L) / (1 - L0)) : L0 <= 0 ? 0 : L / L0
        out[k] = fromLab([L, lab[1] * f, lab[2] * f])
    }
    return out
}
var lightDeep = mix(lightBright, lightDim, 1.55)
var darkLight = mix(darkClassic, darkSoft, 1.55)

// The palette for a theme and level as "#rrggbb" strings; null for the
// stock colours.
function palette(dark, level) {
    level = clamp(level || 0, 0, 100)
    var p
    if (!dark) {
        if (level === LIGHT_DEFAULT) return null
        p = level < LIGHT_DEFAULT ? shade(lightBright, lightWhite, 1 - level / LIGHT_DEFAULT) : shade(lightBright, lightDeep, (level - LIGHT_DEFAULT) / (100 - LIGHT_DEFAULT))
    } else {
        if (level === DARK_DEFAULT) return null
        p = level < DARK_DEFAULT ? shade(darkClassic, darkLight, 1 - level / DARK_DEFAULT) : shade(darkClassic, darkBlack, (level - DARK_DEFAULT) / (100 - DARK_DEFAULT))
    }
    var out = {}
    for (var k in p) out[k] = "#" + p[k].map(function (v) { return (v < 16 ? "0" : "") + v.toString(16) }).join("")
    return out
}
