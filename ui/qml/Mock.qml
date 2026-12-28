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

    // (two of the user's own, and one a subscription brought)
    property var schemes: [{ id: 0, name: "默认", from: 0, active: false, steps: 9, rules: 2 }, { id: 1, name: "只代理指定程序", from: 0, active: false, steps: 8, rules: 1 }, { id: 2, name: "机场 A", from: 5, active: true, steps: 9, rules: 2 }]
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
        { step: "NextBox 的检测", tag: "", exit: "US_Reality_01", code: "US", direct: false, bytes: 34.9 * 1024 }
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
    // sample log lines: the levels, and where a connection went
    // what the stall monitor keeps (internal/stall), for the pages that show it
    readonly property var stallRecord: ({
        id: "20261220-211408", start: 1797772448, end: 1797772490, seconds: 42, dur: "42 秒", verdict: "node", label: "节点无响应",
        text: "直连正常，别的节点也正常，只有当前节点连不上。可以换个节点，或者联系机场。", pending: 14, snapshot: false,
        info: { app: "3.0.0", core: "NextBox-core 1.0.0", os: "Windows 11 build 26100", mode: "TUN 模式", route: "规则分流", nodeType: "vless · reality", nodeName: "Los Angeles 01", network: "", since: 1797760900 },
        probes: "2222112122100000000000000111111111".split("").map((s, i) => ({ at: 1797772388 + i * 4, s: +s })),
        checks: [
            { kind: "core", ok: true, ms: 4, label: "内核控制接口", result: "有回应 · 4 ms" },
            { kind: "direct", ok: true, ms: 38, label: "不走代理，直接探测", result: "正常 · 38 ms" },
            { kind: "node", ok: false, label: "当前节点（新开一条连接）", result: "不通", err: "超时" },
            { kind: "other", ok: true, ms: 211, label: "换一个节点", result: "正常 · 211 ms" },
            { kind: "dns", ok: true, ms: 21, label: "域名解析", result: "正常 · 21 ms" },
            { kind: "path", ok: false, label: "对照结束时经过代理", result: "不通", err: "超时" }
        ],
        notes: [],
        logs: [
            "21:14:02 INFO outbound/vless[<name-1>]: outbound connection to ●●●.com:443",
            "21:14:08 [GUI] 断流监控：14 条连接一直没有收到数据，开始探测",
            "21:14:11 [GUI] 断流监控：探测 #1 失败：超时",
            "21:14:12 ERROR connection: open connection to ●●●.com:443 using outbound/vless[<name-1>]: dial tcp <node-1>:443: i/o timeout",
            "21:14:15 [GUI] 断流监控：探测 #2 失败：超时",
            "21:14:19 [GUI] 断流监控：探测 #3 失败：超时",
            "21:14:19 [GUI] 断流监控：记为断流，开始对照",
            "21:14:25 [GUI] 断流监控：对照：不走代理，直接探测 · 正常 · 38 ms",
            "21:14:25 [GUI] 断流监控：对照：换一个节点 · 正常 · 211 ms",
            "21:14:50 [GUI] 断流监控：已恢复，断流 42 秒"
        ]
    })
    readonly property var stalls: [
        { id: "20261220-223140", start: 1797777100, end: 1797777225, seconds: 125, dur: "2 分 05 秒", verdict: "core", label: "内核无响应", text: "内核没有回应控制接口。这多半是程序的问题，请反馈给我们。已经存下内核当时的运行快照。" },
        { id: "20261220-211408", start: 1797772448, end: 1797772490, seconds: 42, dur: "42 秒", verdict: "node", label: "节点无响应", text: "直连正常，别的节点也正常，只有当前节点连不上。可以换个节点，或者联系机场。" },
        { id: "20261219-090217", start: 1797642137, end: 1797642153, seconds: 16, dur: "16 秒", verdict: "net", label: "本地网络", text: "不走代理也连不上：是这台设备的网络断了，和节点、NextBox 都没有关系。" },
        { id: "20261218-234010", start: 1797608410, end: 1797608441, seconds: 31, dur: "31 秒", verdict: "dns", label: "DNS 解析", text: "节点是通的，域名解析却没有回应：多半是 DNS 设置的问题。" }
    ]
    readonly property var logs: [
        "20:41:02 [GUI] 已连接：Tokyo 01",
        "+0800 2026-12-20 20:41:02 INFO outbound/vless[Tokyo 01]: outbound connection to www.youtube.com:443",
        "+0800 2026-12-20 20:41:02 INFO outbound/direct[direct]: outbound connection to mmbiz.qpic.cn:443",
        "+0800 2026-12-20 20:41:03 INFO router: rejected connection to ads.example.net:443",
        "+0800 2026-12-20 20:41:05 WARN outbound/hysteria2[Los Angeles 02]: connection to api.example.org:443 is slow: handshake took 2.8s",
        "+0800 2026-12-20 20:41:09 ERROR outbound/vless[Tokyo 01]: connection to rr3.googlevideo.com:443 failed: i/o timeout",
        "20:41:10 [GUI] 已切换到节点 Hong Kong 02",
        "+0800 2026-12-20 20:41:12 INFO outbound/vmess[Hong Kong 02]: outbound connection to github.com:443",
        "+0800 2026-12-20 20:41:15 WARN dns: lookup example.com: timeout, using the next server",
        "20:41:20 [GUI] 更新订阅失败：示例订阅（HTTP 502）"
    ]
}
