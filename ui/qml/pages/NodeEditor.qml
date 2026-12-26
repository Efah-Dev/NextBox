import QtQuick
import NextBox

// 编辑节点 / 新建节点: a form made from what each protocol has (the fields of
// 2.7), or the whole outbound as JSON. The form writes into `ob`, a sing-box
// outbound without its tag.
NextboxDialog {
    id: root
    property var profile: null
    property var ob: ({})              // the outbound being edited
    property string mode: "form"       // "form" or "json"
    // which of the two is shown: it follows mode, a moment later while the dialog is
    // open (the form goes, then the JSON comes, and the dialog eases to its height)
    property string shownMode: "form"
    onModeChanged: swap(function () { root.shownMode = root.mode })
    property int rev: 0                // bumped when ob changes, so the fields read it again
    property string nic: ""            // the adapter it connects from
    property var nics: []
    property bool reveal: false        // passwords and keys shown

    readonly property bool creating: !!profile && !profile.id
    title: creating ? I18n.t("新建节点") : I18n.t("编辑节点")
    confirmText: I18n.t("保存")
    width: 580
    // (an OpenVPN node with several servers has them in a list of its own)
    confirmEnabled: mode === "json" || String(ob.server || "").trim() !== "" || (!!ob.servers && ob.servers.length > 0)

    // ---- what each protocol has. kind: "" (text), "number", "select", "list" (comma separated), "switch", "headers"
    readonly property var types: ["vless", "vmess", "trojan", "shadowsocks", "hysteria2", "tuic", "anytls", "naive", "mieru", "juicity", "trusttunnel", "masque-client", "socks", "http"]
    readonly property var tlsTypes: ["vmess", "vless", "trojan", "http", "hysteria2", "tuic", "anytls", "shadowtls", "naive", "juicity", "trusttunnel", "masque-client"]
    // protocols that are always over TLS: no switch for it
    readonly property var alwaysTls: ["hysteria2", "tuic", "anytls", "naive", "juicity", "trusttunnel", "masque-client"]
    readonly property var transportTypes: ["vmess", "vless", "trojan"]
    readonly property var secret: ["password", "uuid", "private_key", "pre_shared_key", "obfs.password", "tls.reality.public_key", "cloudflare.private_key"]
    readonly property var protocolFields: ({
        shadowsocks: [
            { key: "method", label: I18n.t("加密方式"), kind: "select", options: ["2022-blake3-aes-128-gcm", "2022-blake3-aes-256-gcm", "2022-blake3-chacha20-poly1305", "aes-128-gcm", "aes-256-gcm", "chacha20-ietf-poly1305", "xchacha20-ietf-poly1305", "none"] },
            { key: "password", label: I18n.t("密码") },
            { key: "plugin", label: I18n.t("插件"), kind: "select", options: ["", "obfs-local", "v2ray-plugin"] },
            { key: "plugin_opts", label: I18n.t("插件参数"), hint: "obfs=http;obfs-host=example.com", when: "plugin" }
        ],
        vmess: [
            { key: "uuid", label: "UUID" },
            { key: "security", label: I18n.t("加密"), kind: "select", options: ["auto", "aes-128-gcm", "chacha20-poly1305", "none", "zero"] },
            { key: "alter_id", label: "Alter ID", kind: "number" }
        ],
        vless: [
            { key: "uuid", label: "UUID" },
            { key: "flow", label: "Flow", kind: "select", options: ["", "xtls-rprx-vision"] },
            { key: "encryption", label: I18n.t("VLESS 加密"), hint: "mlkem768x25519plus.native.0rtt.…" },
            { key: "packet_encoding", label: I18n.t("UDP 封装"), kind: "select", options: ["", "xudp", "packetaddr"] }
        ],
        trojan: [{ key: "password", label: I18n.t("密码") }],
        hysteria2: [
            { key: "password", label: I18n.t("密码") },
            { key: "up_mbps", label: I18n.t("上行 Mbps"), kind: "number", hint: I18n.t("留空使用 BBR") },
            { key: "down_mbps", label: I18n.t("下行 Mbps"), kind: "number", hint: I18n.t("留空使用 BBR") },
            { key: "obfs.type", label: I18n.t("混淆"), kind: "select", options: ["", "salamander"] },
            { key: "obfs.password", label: I18n.t("混淆密码"), when: "obfs.type" },
            { key: "server_ports", label: I18n.t("端口跳跃"), kind: "list", hint: "20000:30000, 40000:50000" }
        ],
        tuic: [
            { key: "uuid", label: "UUID" },
            { key: "password", label: I18n.t("密码") },
            { key: "congestion_control", label: I18n.t("拥塞控制"), kind: "select", options: ["bbr", "cubic", "new_reno"] },
            { key: "udp_relay_mode", label: I18n.t("UDP 中继"), kind: "select", options: ["native", "quic"] }
        ],
        anytls: [{ key: "password", label: I18n.t("密码") }],
        mieru: [
            { key: "username", label: I18n.t("用户名") },
            { key: "password", label: I18n.t("密码") },
            { key: "transport", label: I18n.t("传输协议"), kind: "select", options: ["", "udp"], none: "TCP" },
            { key: "multiplexing", label: I18n.t("多路复用"), kind: "select", options: ["", "off", "low", "middle", "high"], none: I18n.t("默认") },
            { key: "handshake_mode", label: I18n.t("握手方式"), kind: "select", options: ["", "standard", "no_wait"], none: I18n.t("默认") },
            { key: "mtu", label: "MTU", kind: "number", hint: "1400" }
        ],
        juicity: [
            { key: "uuid", label: "UUID" },
            { key: "password", label: I18n.t("密码") },
            { key: "congestion_control", label: I18n.t("拥塞控制"), kind: "select", options: ["", "cubic", "new_reno"], none: "bbr" },
            { key: "pinned_certchain_sha256", label: I18n.t("证书链指纹"), hint: I18n.t("可留空；填写后只按指纹信任服务器") }
        ],
        // (made from a .ovpn file: what is asked of the user is the login; the rest is in the JSON)
        "openvpn-client": [
            { key: "username", label: I18n.t("用户名") },
            { key: "password", label: I18n.t("密码") }
        ],
        "masque-client": [
            { key: "username", label: I18n.t("用户名") },
            { key: "password", label: I18n.t("密码") },
            { key: "address", label: I18n.t("本机地址"), kind: "list", hint: "172.16.0.2/32" },
            { key: "version", label: I18n.t("HTTP 版本"), kind: "number", hint: "3" },
            { key: "cloudflare.private_key", label: I18n.t("WARP 设备私钥"), when: "cloudflare" },
            { key: "cloudflare.public_key", label: I18n.t("WARP 端点公钥"), when: "cloudflare" }
        ],
        trusttunnel: [
            { key: "username", label: I18n.t("用户名") },
            { key: "password", label: I18n.t("密码") },
            { key: "upstream_protocol", label: I18n.t("连接方式"), kind: "select", options: ["", "http3", "auto"], none: "http2" }
        ],
        naive: [
            { key: "username", label: I18n.t("用户名") },
            { key: "password", label: I18n.t("密码") },
            { key: "quic", label: I18n.t("使用 HTTP/3 (QUIC)"), kind: "switch" },
            { key: "extra_headers", label: I18n.t("额外请求头"), kind: "headers", hint: I18n.t("每行一个，例如 X-Client: nextbox") }
        ],
        socks: [
            { key: "version", label: I18n.t("版本"), kind: "select", options: ["5", "4a", "4"] },
            { key: "username", label: I18n.t("用户名") },
            { key: "password", label: I18n.t("密码") }
        ],
        // 合并连接 (over TLS, HTTP/2): every connection goes through one connection to the node; off is
        // "version": 1, a connection each (a switch that is on when its key is not the value `off`)
        http: [{ key: "username", label: I18n.t("用户名") }, { key: "password", label: I18n.t("密码") },
               { key: "version", label: I18n.t("合并连接"), kind: "switch", off: 1, when: "tls.enabled" }]
    })
    readonly property var tlsFields: [
        { key: "tls.enabled", label: I18n.t("启用 TLS"), kind: "switch" },
        { key: "tls.server_name", label: "SNI", when: "tls.enabled" },
        { key: "tls.insecure", label: I18n.t("跳过证书验证"), kind: "switch", when: "tls.enabled" },
        { key: "tls.alpn", label: "ALPN", kind: "list", hint: "h2, http/1.1", when: "tls.enabled" },
        { key: "tls.utls.fingerprint", label: I18n.t("uTLS 指纹"), kind: "select", options: ["", "chrome", "firefox", "edge", "safari", "ios", "android", "random", "randomized"], when: "tls.enabled" },
        { key: "tls.reality.public_key", label: I18n.t("Reality 公钥"), when: "tls.enabled" },
        { key: "tls.reality.short_id", label: "Reality Short ID", when: "tls.reality.public_key" }
    ]
    readonly property var transportFields: [
        { key: "transport.type", label: I18n.t("传输方式"), kind: "select", options: ["", "ws", "grpc", "http", "httpupgrade", "xhttp", "quic"] },
        { key: "transport.path", label: I18n.t("路径"), tr: ["ws", "http", "httpupgrade", "xhttp"] },
        { key: "transport.headers.Host", label: "Host", tr: ["ws"] },
        { key: "transport.host", label: "Host", tr: ["httpupgrade", "xhttp"] },
        { key: "transport.mode", label: I18n.t("XHTTP 模式"), kind: "select", options: ["", "packet-up", "stream-up", "stream-one"], none: I18n.t("自动"), tr: ["xhttp"] },
        { key: "transport.host", label: I18n.t("Host 列表"), kind: "list", tr: ["http"] },
        { key: "transport.service_name", label: I18n.t("gRPC 服务名"), tr: ["grpc"] },
        { key: "transport.max_early_data", label: I18n.t("0-RTT 长度"), kind: "number", tr: ["ws"] }
    ]
    // the sections of the form for the protocol being edited, each with the fields that apply now
    readonly property var sections: {
        rev
        var typ = ob.type || "", list = [{ title: I18n.t("服务器"), fields: [{ key: "server", label: I18n.t("地址") }, { key: "server_port", label: I18n.t("端口"), kind: "number" }] }]
        if (protocolFields[typ]) list.push({ title: I18n.t("协议"), fields: protocolFields[typ] })
        if (transportTypes.indexOf(typ) >= 0) list.push({ title: I18n.t("传输"), fields: transportFields })
        if (tlsTypes.indexOf(typ) >= 0) {
            // protocols that are always over TLS have no switch for it, and show its fields at once
            var always = alwaysTls.indexOf(typ) >= 0
            var fields = typ === "naive" ? tlsFields.slice(1, 2) : always ? tlsFields.slice(1) : tlsFields
            list.push({ title: "TLS", fields: always ? fields.map(f => Object.assign({}, f, { when: f.key === "tls.reality.short_id" ? f.when : "" })) : fields })
        }
        return list.map(s => ({ title: s.title, fields: s.fields.filter(f => (!f.when || !!root.get(f.when)) && (!f.tr || f.tr.indexOf(root.get("transport.type") || "") >= 0)) }))
    }

    function begin() {
        mode = "form"
        reveal = false
        rev++
        open()
        if (!AppInfo.mock) Api.networkInterfaces().then(l => root.nics = l || [], function () { root.nics = [] })
    }
    function edit(p) {
        profile = p
        ob = JSON.parse(JSON.stringify(p.outbound || {}))
        name.text = p.name
        nic = p.interface || ""
        begin()
    }
    function create() {
        profile = { id: 0, groupId: Session.currentGroupId, name: "", type: "vless", latency: 0, upload: 0, download: 0 }
        ob = { type: "vless", server: "", server_port: 443 }
        name.text = ""
        nic = ""
        begin()
        name.input.forceActiveFocus()
    }
    // another protocol: the server stays, the rest starts again
    function retype(t) {
        var next = { type: t, server: ob.server || "", server_port: ob.server_port || 443 }
        if (alwaysTls.indexOf(t) >= 0) next.tls = t === "tuic" ? { enabled: true, alpn: ["h3"] } : { enabled: true }
        if (t === "mieru") { next.server_port = ob.server_port || 2012 }
        if (t === "trojan") next.tls = { enabled: true }
        ob = next
        rev++
    }

    // "tls.reality.public_key" in ob
    function get(path) {
        var v = ob, parts = path.split(".")
        for (var i = 0; i < parts.length; i++) { if (v === null || typeof v !== "object") return undefined; v = v[parts[i]] }
        return v
    }
    // sets a value; an empty one removes the key, and the objects that are left empty with it
    function set(path, value) {
        var keys = path.split("."), empty = value === "" || value === undefined || value === null || (Array.isArray(value) && !value.length)
        var parents = [ob], cur = ob
        for (var i = 0; i < keys.length - 1; i++) {
            if (cur[keys[i]] === undefined || cur[keys[i]] === null || typeof cur[keys[i]] !== "object") { if (empty) return; cur[keys[i]] = {} }
            cur = cur[keys[i]]
            parents.push(cur)
        }
        var last = keys[keys.length - 1]
        if (empty) delete cur[last]; else cur[last] = value
        for (var j = keys.length - 2; j >= 0; j--) {
            var obj = parents[j + 1], n = Object.keys(obj).length
            if (n === 0 || (n === 1 && obj.enabled !== undefined && j > 0)) delete parents[j][keys[j]]
            else break
        }
    }
    function shown(f) {
        var v = get(f.key)
        if (f.kind === "list") return Array.isArray(v) ? v.join(", ") : v === undefined ? "" : String(v)
        if (f.kind === "headers") return v && typeof v === "object" ? Object.keys(v).map(k => k + ": " + v[k]).join("\n") : ""
        return v === undefined || v === null ? "" : String(v)
    }
    function put(f, raw) {
        var v = raw
        if (f.kind === "number") v = raw === "" ? "" : Number(raw)
        else if (f.kind === "list") v = String(raw).split(",").map(s => s.trim()).filter(s => s)
        else if (f.kind === "switch") v = f.off !== undefined ? (raw ? "" : f.off) : (raw ? true : "")
        else if (f.kind === "headers") {
            var h = {}
            String(raw).split(/\r?\n/).forEach(function (line) { var i = line.indexOf(":"); if (i > 0 && line.slice(0, i).trim()) h[line.slice(0, i).trim()] = line.slice(i + 1).trim() })
            v = Object.keys(h).length ? h : ""
        } else v = String(raw).trim()
        if (f.kind === "number" && isNaN(v)) return
        var had = !!get(f.key)
        set(f.key, v)
        if (f.key.indexOf("tls.utls.") === 0 && ob.tls && ob.tls.utls) ob.tls.utls.enabled = true
        if (f.key.indexOf("tls.reality.") === 0 && ob.tls && ob.tls.reality) ob.tls.reality.enabled = true
        if (f.key.indexOf("tls.") === 0 && f.key !== "tls.enabled" && ob.tls && v !== "") ob.tls.enabled = true
        // what decides which fields show: the form is laid out again
        // (a text field only when it starts or stops having a value: reading it back while it is typed in would drop a trailing space)
        if (f.kind === "select" || f.kind === "switch" || (f.key === "tls.reality.public_key" && had !== !!get(f.key))) rev++
    }
    function toJSON() { json.text = JSON.stringify(ob, null, 2); jsonError = "" }
    property string jsonError
    function fromJSON() {
        try {
            var v = JSON.parse(json.text)
            if (typeof v !== "object" || !v || !v.type) throw new Error(I18n.t("需要一个包含 type 字段的出站对象"))
            delete v.tag
            ob = v
            jsonError = ""
            rev++
            return true
        } catch (e) { jsonError = e.message; return false }
    }

    // ---- name and protocol
    Row {
        width: parent.width
        spacing: 10
        Column {
            width: (parent.width - 10) / 2
            spacing: 6
            NextboxText { text: I18n.t("名称"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
            NextboxTextField { id: name; width: parent.width; placeholder: I18n.t("节点名称") }
        }
        Column {
            width: (parent.width - 10) / 2
            spacing: 6
            NextboxText { text: I18n.t("协议"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
            NextboxSelect {
                width: parent.width
                enabled: root.mode !== "json"
                opacity: enabled ? 1 : 0.5
                value: root.ob.type || ""
                options: root.types.map(t => ({ value: t, label: Session.typeNames[t] || t })).concat(root.ob.type && root.types.indexOf(root.ob.type) < 0 ? [{ value: root.ob.type, label: Session.typeNames[root.ob.type] || root.ob.type }] : [])
                onChosen: v => { if (v !== root.ob.type) root.retype(v) }
            }
        }
    }
    Item {
        width: parent.width; height: Theme.control
        NextboxSegmented {
            width: 220
            value: root.mode
            options: [{ value: "form", label: I18n.t("表单") }, { value: "json", label: I18n.t("完整 JSON") }]
            onChosen: v => {
                if (v === root.mode) return
                if (v === "json") { root.toJSON(); root.mode = "json" }
                else if (root.fromJSON()) root.mode = "form"
            }
        }
        Row {
            opacity: root.mode === "form" ? 1 : 0
            visible: opacity > 0
            Behavior on opacity { NumberAnimation { duration: Motion.fast } }
            anchors { right: parent.right; verticalCenter: parent.verticalCenter }
            spacing: 8
            NextboxText { anchors.verticalCenter: parent.verticalCenter; text: I18n.t("显示密码和密钥"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
            NextboxSwitch { checked: root.reveal; Accessible.name: I18n.t("显示密码和密钥"); onToggled: on => root.reveal = on }
        }
    }

    // ---- the form
    Column {
        id: form
        visible: root.shownMode === "form"
        width: parent.width
        spacing: 12
        // what the node's parameters make risky, as it was saved (store.Risks): why, and what can be done
        Repeater {
            model: !Session.settings.hideRisk && root.profile && root.profile.risk ? root.profile.risk : []
            Rectangle {
                id: riskNote
                required property string modelData
                readonly property bool plain: modelData === "plain"
                readonly property color ink: plain ? Theme.bad : Theme.mid
                width: form.width
                height: riskRow.implicitHeight + 20
                radius: Theme.radiusSm
                color: Theme.fade(ink, 0.12)
                Row {
                    id: riskRow
                    x: 12; y: 10; width: parent.width - 24
                    spacing: 10
                    NextboxIcon { name: "warn"; size: 18; color: riskNote.ink }
                    Column {
                        width: parent.width - 28
                        spacing: 2
                        NextboxText {
                            width: parent.width; wrapMode: Text.Wrap; font.weight: Font.Bold
                            text: riskNote.plain ? I18n.t("流量未加密") : riskNote.modelData === "insecure" ? I18n.t("已跳过证书验证") : I18n.t("加密方式过时")
                        }
                        NextboxText {
                            width: parent.width; wrapMode: Text.Wrap; color: Theme.text2; font.pixelSize: Theme.fsSmall
                            text: riskNote.plain ? I18n.t("内容可能被他人看到，建议只在可信网络中使用。")
                                : riskNote.modelData === "insecure" ? I18n.t("可能连到假冒的服务器。自建节点建议关闭“跳过证书验证”。")
                                : I18n.t("这种加密已不安全，自建节点建议换用 aes-128-gcm 等。")
                        }
                    }
                }
            }
        }
        NextboxText { visible: !root.protocolFields[root.ob.type || ""]; width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; text: I18n.t("此协议没有表单，请使用“完整 JSON”编辑。") }
        Repeater {
            model: root.sections
            Column {
                id: section
                required property var modelData
                width: form.width
                spacing: 6
                NextboxText { text: section.modelData.title; font.weight: Font.Bold }
                Flow {
                    width: parent.width
                    spacing: 10
                    Repeater {
                        model: section.modelData.fields
                        Column {
                            id: field
                            required property var modelData
                            readonly property string kind: modelData.kind || ""
                            width: kind === "headers" ? form.width : (form.width - 10) / 2
                            spacing: 6
                            NextboxText { visible: field.kind !== "switch"; text: field.modelData.label; color: Theme.text2; font.pixelSize: Theme.fsSmall }
                            NextboxTextField {
                                visible: field.kind === "" || field.kind === "number" || field.kind === "list"
                                width: parent.width
                                mono: field.kind !== "number"
                                password: root.secret.indexOf(field.modelData.key) >= 0 && !root.reveal
                                placeholder: field.modelData.hint || ""
                                text: { root.rev; return root.shown(field.modelData) }
                                onEdited: t => root.put(field.modelData, t)
                            }
                            NextboxSelect {
                                visible: field.kind === "select"
                                width: parent.width
                                value: { root.rev; return root.shown(field.modelData) }
                                options: (field.modelData.options || []).map(o => ({ value: o, label: o || field.modelData.none || I18n.t("无") })).concat(field.kind === "select" && root.shown(field.modelData) && (field.modelData.options || []).indexOf(root.shown(field.modelData)) < 0 ? [{ value: root.shown(field.modelData), label: root.shown(field.modelData) }] : [])
                                onChosen: v => root.put(field.modelData, v)
                            }
                            Row {
                                visible: field.kind === "switch"
                                height: Theme.control + 17
                                spacing: 8
                                NextboxSwitch { anchors.bottom: parent.bottom; anchors.bottomMargin: 4; checked: { root.rev; return field.modelData.off !== undefined ? root.get(field.modelData.key) != field.modelData.off : !!root.get(field.modelData.key) } Accessible.name: field.modelData.label; onToggled: on => root.put(field.modelData, on) }
                                NextboxText { anchors.bottom: parent.bottom; anchors.bottomMargin: 9; text: field.modelData.label }
                            }
                            NextboxTextArea {
                                visible: field.kind === "headers"
                                width: parent.width; implicitHeight: 62
                                placeholder: field.modelData.hint || ""
                                Component.onCompleted: text = root.shown(field.modelData)
                                onTextChanged: if (field.kind === "headers" && input.activeFocus) root.put(field.modelData, text)
                            }
                        }
                    }
                }
            }
        }
        // ---- the adapter it connects from
        Column {
            width: parent.width
            spacing: 3
            NextboxText { text: I18n.t("出站网卡"); font.weight: Font.Bold }
            NextboxSelect {
                width: (form.width - 10) / 2
                value: root.nic
                options: [{ value: "", label: I18n.t("自动（系统默认网卡）") }]
                    .concat(root.nics.map(n => ({ value: n.name, label: n.name + (n.addrs && n.addrs.length ? " · " + n.addrs[0] : "") })))
                    .concat(root.nic && !root.nics.some(n => n.name === root.nic) ? [{ value: root.nic, label: I18n.tf("{0}（现在不在线）", root.nic) }] : [])
                onChosen: v => root.nic = v
            }
            NextboxText { width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; color: Theme.text3; font.pixelSize: Theme.fsFaint; text: I18n.t("多块网卡（如电信和移动两条宽带）时，指定这个节点从哪块网卡出去。只在开着 TUN 时需要。") }
        }
    }

    // ---- the whole outbound
    Column {
        visible: root.shownMode === "json"
        width: parent.width
        spacing: 6
        NextboxTextArea { id: json; width: parent.width; height: 300 }
        NextboxReveal {
            id: jsonTrouble
            // (what it said stays while it closes)
            property string said: ""
            readonly property string says: root.jsonError
            onSaysChanged: if (says !== "") said = says
            shown: root.jsonError !== ""
            width: parent.width; gap: 6
            NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.bad; font.pixelSize: Theme.fsSmall; text: "⚠ " + jsonTrouble.said }
        }
        NextboxText { width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; color: Theme.text3; font.pixelSize: Theme.fsFaint; text: I18n.t("这里是 sing-box 出站对象（不含 tag），可使用 sing-box 支持的任何字段。") }
    }
    NextboxText { visible: !!root.profile && !root.profile.own && Session.groupList.some(g => g.id === root.profile.groupId && !!g.url); width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsFaint; text: I18n.t("订阅里的节点在下次更新订阅时会被订阅的内容覆盖。") }

    onConfirmed: {
        if (mode === "json" && !fromJSON()) return
        var out = JSON.parse(JSON.stringify(ob))
        // (mieru's transport is a word, not an object)
        if (out.transport && typeof out.transport === "object" && !out.transport.type) delete out.transport
        busy = true
        Api.saveProfile(Object.assign({}, profile, { name: name.text.trim(), outbound: out, type: out.type || profile.type, interface: nic }))
           .then(function () { root.busy = false; root.close(); Session.notice(I18n.t("已保存"), "success") }, function (e) { root.busy = false; Session.fail(e) })
    }
}
