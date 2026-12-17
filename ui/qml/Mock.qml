pragma Singleton
import QtQuick

// Stand-in for the core while the prototype has none: the state the pages
// read, with figures that move. Addresses are documentation ranges.
QtObject {
    id: mock

    property bool running: true
    property bool busy: false
    property string proxyMode: "system"
    property string routeMode: "rule"
    property double startedAt: Date.now() - (1 * 3600 + 28 * 60 + 17) * 1000
    property double now: Date.now()

    property var node: ({ name: "US_Reality_01", type: "VLESS", latency: 167, server: "203.0.113.81:8443", country: "US" })
    property var quick: ({ tun: false, allowLan: false, blockAds: true, autoStart: true, logToFile: false })
    function setQuick(key, on) { var q = Object.assign({}, quick); q[key] = on; quick = q }

    property real down: 0
    property real up: 0
    property var history: []
    property real totalDown: 146 * 1048576
    property real totalUp: 33.7 * 1048576
    property int connections: 4
    property string listen: "127.0.0.1:2030"

    property var exit: ({ ip: "203.0.113.81", country: "US", asn: 64500, org: "Example Cloud Services", latency: 167 })
    property var services: [
        { name: "Netflix", text: "可用 · US", kind: "good" },
        { name: "Disney+", text: "可用", kind: "good" },
        { name: "YouTube Premium", text: "可用 · US", kind: "good" },
        { name: "ChatGPT", text: "可用 · US", kind: "good" },
        { name: "Gemini", text: "可用", kind: "good" },
        { name: "TikTok", text: "可用 · US", kind: "good" }
    ]
    property string checkedAgo: "5 天前检测"

    property real routeProxy: 139 * 1048576
    property real routeDirect: 25.1 * 1048576
    property var steps: [
        { step: "其余流量", tag: "", exit: "US_Reality_01", code: "US", direct: false, bytes: 139 * 1048576 },
        { step: "绕过中国大陆", tag: "场景", exit: "直连", code: "", direct: true, bytes: 25.1 * 1048576 },
        { step: "inbound=probe-in", tag: "", exit: "US_Reality_01", code: "US", direct: false, bytes: 34.9 * 1024 }
    ]

    // the tray menu: subscriptions with their nodes, policy groups
    property bool systemProxy: true
    property int selectedNode: 1
    property bool trayFolded: false
    property var groups: [
        { id: 1, name: "示例订阅", count: 8, nodes: [
            { id: 1, name: "US_Reality_01", country: "US", latency: 167 }, { id: 2, name: "Tokyo 01", country: "JP", latency: 48 },
            { id: 3, name: "Hong Kong 01", country: "HK", latency: 62 }, { id: 4, name: "Singapore 01", country: "SG", latency: 91 },
            { id: 5, name: "Taipei 01", country: "TW", latency: 355 }, { id: 6, name: "Seoul 01", country: "KR", latency: 76 },
            { id: 7, name: "Frankfurt 01", country: "DE", latency: 812 }, { id: 8, name: "London 01", country: "GB", latency: -1 }
        ] },
        { id: 2, name: "备用订阅", count: 3, nodes: [
            { id: 11, name: "Los Angeles 02", country: "US", latency: 201 }, { id: 12, name: "Tokyo 05", country: "JP", latency: 55 },
            { id: 13, name: "Osaka 01", country: "JP", latency: 0 }
        ] }
    ]
    property int policyCount: 2

    function toggle() {
        if (busy) return
        busy = true
        connectTimer.start()
    }

    property Timer connectTimer: Timer {
        interval: 900
        onTriggered: {
            mock.running = !mock.running
            mock.busy = false
            if (mock.running) mock.startedAt = Date.now()
            else { mock.down = 0; mock.up = 0 }
        }
    }
    property Timer tick: Timer {
        interval: 1000
        repeat: true
        running: true
        triggeredOnStart: true
        onTriggered: {
            mock.now = Date.now()
            var burst = mock.running && Math.random() < 0.22
            mock.down = burst ? (0.4 + Math.random() * 5.6) * 1048576 : mock.running ? Math.random() * 30000 : 0
            mock.up = burst ? (40 + Math.random() * 400) * 1024 : mock.running ? Math.random() * 9000 : 0
            mock.totalDown += mock.down
            mock.totalUp += mock.up
            mock.routeProxy += mock.down * 0.85
            mock.routeDirect += mock.down * 0.15
            var h = mock.history.slice(-59)
            h.push({ up: mock.up, down: mock.down })
            mock.history = h
        }
    }
    Component.onCompleted: {
        var h = []
        for (var i = 0; i < 60; i++) {
            var burst = Math.random() < 0.14
            h.push({ down: burst ? Math.random() * 6e6 : Math.random() * 20000, up: burst ? Math.random() * 4e5 : Math.random() * 6000 })
        }
        history = h
    }
}
