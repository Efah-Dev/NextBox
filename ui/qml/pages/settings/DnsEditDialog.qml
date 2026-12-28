import QtQuick
import NextBox

// A DNS server, by its parts (3.1): how it is asked, where it is, and the
// common ones to pick from. What is saved stays one line, the address as it
// always was ("1.1.1.1", "tls://…", "https://…/dns-query"), so a whole
// address can still be pasted into the server box.
//
// ask(title, address, placeholder, mayBeEmpty, then): then gets the address.
NextboxDialog {
    id: root
    property var then: null
    property bool mayBeEmpty: false
    property string proto: "udp"
    width: 460
    confirmText: I18n.t("保存")
    confirmEnabled: mayBeEmpty || server.text.trim() !== ""

    readonly property var protos: [
        { value: "udp", label: "UDP", scheme: "" }, { value: "tcp", label: "TCP", scheme: "tcp://" },
        { value: "tls", label: "DoT", scheme: "tls://" }, { value: "quic", label: "DoQ", scheme: "quic://" },
        { value: "https", label: "DoH", scheme: "https://" }, { value: "h3", label: "DoH3", scheme: "h3://" }
    ]
    // the common servers: their address, the name the encrypted ones are asked
    // by where the certificate does not hold the address, and how they answer
    readonly property var common: [
        { name: "Cloudflare", ip: "1.1.1.1", has: ["udp", "tcp", "tls", "https", "h3"] },
        { name: "Google", ip: "8.8.8.8", has: ["udp", "tcp", "tls", "https", "h3"] },
        { name: I18n.t("阿里"), ip: "223.5.5.5", has: ["udp", "tcp", "tls", "quic", "https", "h3"] },
        { name: I18n.t("腾讯"), ip: "119.29.29.29", secure: "1.12.12.12", has: ["udp", "tcp", "tls", "https"] },
        { name: "Quad9", ip: "9.9.9.9", has: ["udp", "tcp", "tls", "https"] },
        { name: "AdGuard", ip: "94.140.14.14", secure: "dns.adguard-dns.com", has: ["udp", "tcp", "tls", "quic", "https", "h3"] }
    ]
    readonly property bool web: proto === "https" || proto === "h3"
    // the address in its parts: the scheme chosen and the rest as typed
    function take(addr) {
        addr = String(addr || "").trim()
        var m = /^([a-z0-9]+):\/\/(.*)$/i.exec(addr)
        var p = m ? protos.find(x => x.scheme === m[1].toLowerCase() + "://") : null
        if (m && !p) { proto = "udp"; server.text = addr; return }      // rcode://…, dhcp://…: kept as written
        proto = p ? p.value : "udp"
        server.text = m ? m[2] : addr
    }
    function address() {
        var s = server.text.trim()
        if (s === "" || /^[a-z0-9]+:\/\//i.test(s) || s === "local") return s    // a whole address pasted in
        var p = protos.find(x => x.value === proto)
        if (web && s.indexOf("/") < 0) s += "/dns-query"
        return p.scheme + s
    }
    function choose(c) { server.text = proto === "udp" || proto === "tcp" ? c.ip : c.secure || c.ip }
    function ask(heading, addr, hint, empty, run) {
        title = heading; mayBeEmpty = !!empty; then = run
        server.placeholder = hint || ""
        take(addr)
        open()
        server.input.forceActiveFocus()
    }
    onConfirmed: {
        var a = address(), run = then
        if (a === "" || AppInfo.mock) { close(); if (run) run(a); return }
        // an address the core cannot use is said here, not when connecting
        Api.checkDNSServer(a).then(function (why) { if (why) Session.fail(I18n.t("这个 DNS 地址不能用：") + why); else { root.close(); if (run) run(a) } },
            function () { root.close(); if (run) run(a) })
    }

    NextboxText { text: I18n.t("协议"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
    NextboxSegmented {
        width: parent.width
        value: root.proto
        options: root.protos
        onChosen: v => {
            // a path belongs to DoH: gone with it, and back with it
            if (!(v === "https" || v === "h3")) server.text = server.text.replace(/\/.*$/, "")
            root.proto = v
        }
    }
    NextboxText { text: I18n.t("服务器"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
    NextboxTextField { id: server; width: parent.width; mono: true; suffix: root.web && text.indexOf("/") < 0 && text.trim() !== "" ? "/dns-query" : "" }
    NextboxText { text: I18n.t("常用"); color: Theme.text2; font.pixelSize: Theme.fsSmall }
    Flow {
        width: parent.width
        spacing: 8
        Repeater {
            model: root.common
            NextboxButton {
                required property var modelData
                small: true
                text: modelData.name
                enabled: modelData.has.indexOf(root.proto) >= 0
                opacity: enabled ? 1 : 0.4
                onClicked: root.choose(modelData)
            }
        }
    }
    NextboxText {
        width: parent.width; wrapMode: Text.WrapAnywhere; color: Theme.text3; font.pixelSize: Theme.fsFaint
        text: root.address() === "" ? (root.mayBeEmpty ? I18n.t("留空自动选择") : "") : I18n.t("保存为：") + root.address()
    }
}
