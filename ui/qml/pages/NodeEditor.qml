import QtQuick
import NextBox

// 编辑节点: the fields of a node as a form, or its sing-box outbound as JSON
// for what the form does not show. Both edit the same outbound.
NextboxDialog {
    id: root
    property var profile: null
    property var ob: ({})              // the outbound being edited
    property string mode: "form"       // "form" or "json"
    property int rev: 0                // bumped when ob changes, so the fields read it again

    readonly property bool creating: !!profile && !profile.id
    title: creating ? I18n.t("新建节点") : I18n.t("编辑节点")
    readonly property var types: ["vless", "vmess", "trojan", "shadowsocks", "hysteria2", "tuic", "anytls", "socks", "http", "naive", "ssh"]
    function create() {
        profile = { id: 0, groupId: Session.currentGroupId, name: "", type: "vless" }
        ob = { type: "vless", server: "", server_port: 443 }
        name.text = ""
        mode = "form"
        rev++
        open()
        name.input.forceActiveFocus()
    }
    // another protocol for the node being made: what both have is kept
    function retype(t) {
        var next = { type: t, server: ob.server || "", server_port: ob.server_port || 443 }
        if (ob.tls && hasTLSFor(t)) next.tls = ob.tls
        ob = next
        rev++
    }
    function hasTLSFor(t) { return ["vless", "vmess", "trojan", "hysteria2", "hysteria", "tuic", "anytls", "http", "naive", "shadowtls"].indexOf(t) >= 0 }
    confirmText: I18n.t("保存")
    width: 580
    confirmEnabled: name.text.trim() !== ""

    function edit(p) {
        profile = p
        ob = JSON.parse(JSON.stringify(p.outbound || {}))
        name.text = p.name
        mode = "form"
        rev++
        open()
    }

    // "tls.reality.public_key" in ob
    function get(path) {
        var v = ob, parts = path.split(".")
        for (var i = 0; i < parts.length; i++) { if (v === null || typeof v !== "object") return undefined; v = v[parts[i]] }
        return v
    }
    function set(path, value) {
        var parts = path.split("."), o = ob
        for (var i = 0; i < parts.length - 1; i++) { if (typeof o[parts[i]] !== "object" || o[parts[i]] === null) o[parts[i]] = {}; o = o[parts[i]] }
        if (value === "" || value === undefined) delete o[parts[parts.length - 1]]
        else o[parts[parts.length - 1]] = value
    }

    readonly property var labels: ({
        server: I18n.t("服务器地址"), server_port: I18n.t("端口"), uuid: "UUID", password: I18n.t("密码"), method: I18n.t("加密方式"), username: I18n.t("用户名"), flow: I18n.t("流控（flow）"),
        security: I18n.t("加密方式"), alter_id: "Alter ID", congestion_control: I18n.t("拥塞控制"), up_mbps: I18n.t("上行（Mbps）"), down_mbps: I18n.t("下行（Mbps）"), network: I18n.t("网络（tcp / udp）"),
        version: I18n.t("版本"), private_key: I18n.t("私钥"), peer_public_key: I18n.t("对端公钥"), pre_shared_key: I18n.t("预共享密钥"), mtu: "MTU", server_ports: I18n.t("端口范围"), packet_encoding: I18n.t("UDP 封装"),
        udp_relay_mode: I18n.t("UDP 转发方式"), plugin: I18n.t("插件"), plugin_opts: I18n.t("插件参数"), hop_interval: I18n.t("端口跳跃间隔"), detour: I18n.t("前置出站")
    })
    readonly property var numeric: ["server_port", "alter_id", "up_mbps", "down_mbps", "mtu", "version"]
    readonly property var secret: ["password", "uuid", "private_key", "pre_shared_key"]
    // what a node of this type may have: shown even when this one has none yet
    readonly property var byType: ({
        vless: ["uuid", "flow"], vmess: ["uuid", "security", "alter_id"], trojan: ["password"], shadowsocks: ["method", "password"],
        hysteria2: ["password", "up_mbps", "down_mbps"], hysteria: ["up_mbps", "down_mbps"], tuic: ["uuid", "password", "congestion_control"],
        anytls: ["password"], socks: ["username", "password"], http: ["username", "password"], naive: ["username", "password"], ssh: ["username", "password"]
    })
    readonly property bool hasTLS: ["vless", "vmess", "trojan", "hysteria2", "hysteria", "tuic", "anytls", "http", "naive", "shadowtls"].indexOf(ob.type) >= 0
    readonly property bool hasTransport: ["vless", "vmess", "trojan"].indexOf(ob.type) >= 0
    // server, port, the type's own fields, then every other plain value the node has
    readonly property var fields: {
        rev
        var keys = ["server", "server_port"].concat(byType[ob.type] || [])
        for (var k in ob) {
            var v = ob[k]
            if (k === "type" || k === "tag" || keys.indexOf(k) >= 0 || v === null || typeof v === "object" || typeof v === "boolean") continue
            keys.push(k)
        }
        return keys
    }

    component Field: Column {
        property string path
        property string label
        property bool number: false
        property bool hide: false
        property bool list: false          // a list of words, written with commas
        width: (form.width - 12) / 2
        spacing: 3
        NextboxText { text: parent.label; color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxTextField {
            width: parent.width
            mono: true
            password: parent.hide && !reveal.on
            text: { root.rev; var v = root.get(parent.path); return v === undefined ? "" : Array.isArray(v) ? v.join(", ") : String(v) }
            onEdited: t => {
                var p = parent
                if (p.list) root.set(p.path, t.trim() ? t.split(",").map(s => s.trim()).filter(s => s) : "")
                else if (p.number) { var n = parseInt(t); root.set(p.path, isNaN(n) ? "" : n) }
                else root.set(p.path, t.trim())
            }
        }
    }
    component Tick: Row {
        property string path
        property string label
        width: (form.width - 12) / 2
        height: 52
        spacing: 8
        NextboxSwitch {
            anchors.verticalCenter: parent.verticalCenter
            checked: { root.rev; return root.get(parent.path) === true }
            onToggled: on => { root.set(parent.path, on ? true : ""); root.rev++ }
        }
        NextboxText { anchors.verticalCenter: parent.verticalCenter; text: parent.label }
    }

    // a new node: its protocol first, the fields below follow it
    Column {
        visible: root.creating
        width: parent.width
        spacing: 3
        NextboxText { text: I18n.t("协议"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
        NextboxSelect { width: 220; value: root.ob.type || "vless"; options: root.types.map(t => ({ value: t, label: Session.typeNames[t] || t })); onChosen: v => root.retype(v) }
    }
    Row {
        width: parent.width
        spacing: 10
        Column {
            width: parent.width - 200
            spacing: 3
            NextboxText { text: I18n.t("名称"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
            NextboxTextField { id: name; width: parent.width }
        }
        Column {
            width: 190
            spacing: 3
            NextboxText { text: I18n.t("编辑方式"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
            NextboxSegmented {
                width: parent.width
                value: root.mode
                options: [{ value: "form", label: I18n.t("表单") }, { value: "json", label: "JSON" }]
                onChosen: v => {
                    if (v === root.mode) return
                    if (v === "json") json.text = JSON.stringify(root.ob, null, 2)
                    else { try { root.ob = JSON.parse(json.text) } catch (e) { Session.notice(I18n.t("JSON 有错误：") + e.message, "error"); return } root.rev++ }
                    root.mode = v
                }
            }
        }
    }

    Flickable {
        visible: root.mode === "form"
        width: parent.width
        height: Math.min(360, form.height)
        contentHeight: form.height
        clip: true
        boundsBehavior: Flickable.StopAtBounds
        Column {
            id: form
            width: parent.width
            spacing: 10
            Row {
                spacing: 8
                NextboxBadge { text: Session.typeNames[root.ob.type] || root.ob.type || ""; anchors.verticalCenter: parent.verticalCenter }
                NextboxSwitch { id: reveal; property bool on: false; checked: on; onToggled: v => on = v; anchors.verticalCenter: parent.verticalCenter }
                NextboxText { text: I18n.t("显示密码和密钥"); color: Theme.text2; font.pixelSize: Theme.fsSmall; anchors.verticalCenter: parent.verticalCenter }
            }
            Flow {
                width: parent.width; spacing: 12
                Repeater {
                    model: root.fields
                    Field {
                        required property string modelData
                        path: modelData
                        label: root.labels[modelData] || modelData
                        number: root.numeric.indexOf(modelData) >= 0
                        hide: root.secret.indexOf(modelData) >= 0
                    }
                }
            }
            NextboxText { visible: root.hasTLS; text: "TLS"; font.weight: Font.Bold; topPadding: 4 }
            Flow {
                visible: root.hasTLS
                width: parent.width; spacing: 12
                Tick { path: "tls.enabled"; label: I18n.t("启用 TLS") }
                Tick { path: "tls.insecure"; label: I18n.t("不验证证书（不安全）") }
                Field { path: "tls.server_name"; label: "SNI" }
                Field { path: "tls.alpn"; label: I18n.t("ALPN（逗号分隔）"); list: true }
                Field { path: "tls.utls.fingerprint"; label: I18n.t("uTLS 指纹") }
                Field { path: "tls.reality.public_key"; label: I18n.t("Reality 公钥"); hide: true }
                Field { path: "tls.reality.short_id"; label: "Reality Short ID" }
            }
            NextboxText { visible: root.hasTransport; text: I18n.t("传输"); font.weight: Font.Bold; topPadding: 4 }
            Flow {
                visible: root.hasTransport
                width: parent.width; spacing: 12
                Column {
                    width: (form.width - 12) / 2; spacing: 3
                    NextboxText { text: I18n.t("方式"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
                    NextboxSelect {
                        width: parent.width
                        value: { root.rev; return root.get("transport.type") || "" }
                        options: [{ value: "", label: I18n.t("TCP（无）") }, { value: "ws", label: "WebSocket" }, { value: "grpc", label: "gRPC" }, { value: "http", label: "HTTP/2" }, { value: "httpupgrade", label: "HTTPUpgrade" }]
                        onChosen: v => { if (v) root.set("transport.type", v); else delete root.ob.transport; root.rev++ }
                    }
                }
                Field { visible: { root.rev; return ["ws", "http", "httpupgrade"].indexOf(root.get("transport.type")) >= 0 } path: "transport.path"; label: I18n.t("路径") }
                Field { visible: { root.rev; return root.get("transport.type") === "ws" } path: "transport.headers.Host"; label: "Host" }
                Field { visible: { root.rev; return ["http", "httpupgrade"].indexOf(root.get("transport.type")) >= 0 } path: "transport.host"; label: "Host"; list: root.get("transport.type") === "http" }
                Field { visible: { root.rev; return root.get("transport.type") === "grpc" } path: "transport.service_name"; label: "Service Name" }
            }
            Item { width: 1; height: 2 }
        }
    }
    NextboxTextArea { id: json; visible: root.mode === "json"; width: parent.width; height: 320 }
    NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsFaint; text: I18n.t("订阅里的节点在下次更新订阅时会被订阅的内容覆盖。") }

    onConfirmed: {
        if (mode === "json") { try { ob = JSON.parse(json.text) } catch (e) { Session.notice(I18n.t("JSON 有错误：") + e.message, "error"); return } }
        // an empty TLS or transport object is no setting
        var out = JSON.parse(JSON.stringify(ob))
        if (out.tls && Object.keys(out.tls).length === 0) delete out.tls
        if (out.transport && !out.transport.type) delete out.transport
        Api.saveProfile(Object.assign({}, profile, { name: name.text.trim(), outbound: out, type: out.type || profile.type })).then(() => close(), Session.fail)
    }
}
