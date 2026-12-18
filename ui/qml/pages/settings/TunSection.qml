import QtQuick
import NextBox

Column {
    id: root
    spacing: 14
    property var service: null
    property bool working: false
    property bool advanced: false
    function unfold() { advanced = true }
    function refresh() { Api.getServiceInfo().then(i => service = i, function () {}) }
    Component.onCompleted: if (!AppInfo.mock) refresh()
    function run(call, done) {
        working = true
        call.then(function (i) { working = false; service = i; Session.notice(done, "success") }, function (e) { working = false; refresh(); Session.fail(e) })
    }

    // ---- the IP ranges kept out of the TUN: which lines are not ranges, and
    // the networks of the other adapters (Tailscale, ZeroTier) to add
    property var badLines: []
    property var adapters: null
    property bool adaptersOpen: false
    readonly property string excluded: Session.settings.tunExclude || ""
    readonly property var adapterRows: {
        var rows = []
        ;(adapters || []).forEach(a => (a.networks || []).forEach(n => rows.push({ name: a.name, net: n })))
        return rows
    }
    onExcludedChanged: checkRanges()
    function checkRanges() {
        if (AppInfo.mock || !excluded.trim()) { badLines = []; return }
        Api.checkCIDRs(excluded).then(b => badLines = b || [], function () { badLines = [] })
    }
    function listed(net) { return excluded.split("\n").some(l => l.split("#")[0].trim().toLowerCase() === String(net).toLowerCase()) }
    function toggleAdapters() {
        adaptersOpen = !adaptersOpen
        if (adaptersOpen && !AppInfo.mock) Api.listAdapters().then(a => adapters = a || [], function () { adapters = [] })
        else if (adaptersOpen) adapters = [{ name: "Tailscale", networks: ["100.64.0.0/10"] }, { name: "ZeroTier One", networks: ["10.147.17.0/24"] }]
    }
    function probe(what) { if (what === "adapters") toggleAdapters() }
    function addRange(net) {
        var text = excluded.replace(/\s+$/, "")
        Session.patch({ tunExclude: text ? text + "\n" + net : net })
    }

    NextboxDialog {
        id: uninstallAsk
        danger: true
        title: I18n.t("卸载 NextBox 服务")
        confirmText: I18n.t("卸载")
        onConfirmed: { close(); root.run(Api.uninstallService(), I18n.t("已卸载 NextBox 服务")) }
        NextboxText { width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.3; color: Theme.text2; text: I18n.t("会停止并删除服务。之后使用 TUN 模式需要以管理员身份运行 NextBox，或重新安装服务。") }
    }
    NextboxCard {
        title: I18n.t("TUN 模式")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            // without the service and without administrator rights the TUN cannot start
            NextboxSettingRow {
                shown: !Session.elevated && !Session.serviceReady && !AppInfo.mock
                label: I18n.t("TUN 模式需要管理员权限"); hint: I18n.t("请安装下面的 NextBox 服务（推荐，只授权一次），或以管理员身份运行")
                NextboxButton { text: I18n.t("以管理员身份重启"); onClicked: Api.restartAsAdmin().catch(Session.fail) }
            }
            NextboxSettingRow { label: I18n.t("启用 TUN 模式"); hint: I18n.t("接管所有程序的流量，包括不遵循系统代理的程序。需要管理员权限或已安装的服务"); KeySwitch { key: "tunEnabled" } }
            // what few people change is folded away; a search for one of these opens it (unfold)
            NextboxSettingRow {
                label: I18n.t("高级"); hint: I18n.t("网络栈、严格路由、MTU、FakeIP、排除网段"); last: !root.advanced
                NextboxButton { kind: "ghost"; small: true; text: root.advanced ? I18n.t("收起") : I18n.t("展开"); Accessible.name: I18n.t("高级"); onClicked: root.advanced = !root.advanced }
            }
            NextboxSettingRow {
                shown: root.advanced
                label: I18n.t("网络栈"); hint: I18n.t("Mixed 兼容性最好；System 性能更高")
                KeySelect { key: "tunStack"; width: Theme.controlWidth; options: [{ value: "mixed", label: "Mixed" }, { value: "system", label: "System" }, { value: "gvisor", label: "gVisor" }] }
            }
            NextboxSettingRow { shown: root.advanced; label: I18n.t("严格路由"); hint: I18n.t("阻止流量绕过 TUN，可避免 DNS 泄漏；个别程序可能受影响"); KeySwitch { key: "tunStrictRoute" } }
            NextboxSettingRow { shown: root.advanced; label: "MTU"; KeyField { key: "tunMtu"; width: Theme.controlWidth; mono: true; number: true; min: 576; max: 65535 } }
            NextboxSettingRow { shown: root.advanced; label: "FakeIP"; hint: I18n.t("域名先得到一个虚拟地址，连接时再解析，响应更快"); KeySwitch { key: "tunFakeIp" } }
            NextboxSettingRow {
                shown: root.advanced && !!Session.settings.tunFakeIp
                label: I18n.t("FakeIP 排除列表")
                hint: I18n.t("这些域名（含子域名）始终得到真实地址，每行一个。局域网名称和 Windows 的联网检测已经在内")
                KeyArea { key: "fakeIpExclude"; width: 300; implicitHeight: 96 }
            }
            NextboxSettingRow {
                shown: root.advanced
                label: I18n.t("TUN 排除网段"); hint: I18n.t("这些网段绕过 TUN，走系统路由") + "\n" + I18n.t("用 Tailscale、ZeroTier 等组网软件时，把它们的网段加进来")
                last: true
                Column {
                    spacing: 8
                    KeyArea { id: exclude; key: "tunExclude"; width: 300; implicitHeight: 84; placeholder: I18n.t("每行一个 IP 段或 IP，例如 Tailscale 的 100.64.0.0/10") }
                    NextboxText {
                        visible: root.badLines.length > 0
                        width: 300; wrapMode: Text.Wrap; color: Theme.bad; font.pixelSize: Theme.fsFaint
                        text: I18n.tf("第 {0} 行不是有效的 IP 段或 IP，已忽略", root.badLines.join("、"))
                    }
                    NextboxButton { small: true; icon: "plus"; iconAfter: root.adaptersOpen ? "up" : "down"; text: I18n.t("从网卡添加"); onClicked: root.toggleAdapters() }
                    Column {
                        id: adapterList
                        width: 300
                        spacing: 4
                        visible: root.adaptersOpen
                        NextboxText { visible: root.adapters === null; text: I18n.t("正在读取网卡…"); color: Theme.text3; font.pixelSize: Theme.fsFaint }
                        NextboxText { visible: root.adapters !== null && root.adapterRows.length === 0; text: I18n.t("没有找到其他网卡"); color: Theme.text3; font.pixelSize: Theme.fsFaint }
                        Repeater {
                            model: root.adapterRows
                            Item {
                                required property var modelData
                                width: adapterList.width; height: 28
                                NextboxText { id: an; anchors.verticalCenter: parent.verticalCenter; width: 110; text: modelData.name; font.pixelSize: Theme.fsSmall }
                                NextboxText { anchors { left: an.right; leftMargin: 8; verticalCenter: parent.verticalCenter } text: modelData.net; color: Theme.text3; font.pixelSize: Theme.fsSmall; font.family: Theme.mono }
                                NextboxText { visible: root.listed(modelData.net); anchors { right: parent.right; verticalCenter: parent.verticalCenter } text: I18n.t("已添加"); color: Theme.good; font.pixelSize: Theme.fsFaint }
                                NextboxButton { visible: !root.listed(modelData.net); anchors { right: parent.right; verticalCenter: parent.verticalCenter } small: true; text: I18n.t("添加"); onClicked: root.addRange(modelData.net) }
                            }
                        }
                    }
                }
            }
        }
    }
    NextboxCard {
        title: I18n.t("服务模式")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow {
                label: I18n.t("NextBox 服务")
                hint: I18n.t("安装后 TUN 模式不再需要以管理员身份运行。安装和卸载各需要一次管理员授权。测试版使用自己的服务，与正式版的互不影响")
                last: true
                Column {
                    spacing: 8
                    Row {
                        spacing: 8
                        Rectangle {
                            width: 8; height: 8; radius: 4; anchors.verticalCenter: parent.verticalCenter
                            color: !root.service || !root.service.installed ? Theme.text3 : root.service.usable && !root.service.problem ? Theme.good : Theme.mid
                        }
                        NextboxText {
                            text: {
                                var s = root.service
                                if (!s) return I18n.t("正在查询…")
                                if (!s.installed) return I18n.t("未安装")
                                if (s.problem === "stopped") return I18n.t("已安装，没有运行")
                                if (s.problem === "notAllowed") return I18n.t("由另一个 Windows 账户安装")
                                if (s.problem === "outdated") return I18n.t("已安装，版本与当前程序不一致")
                                if (s.problem === "error") return I18n.t("无法连接：") + s.detail
                                return I18n.t("已安装，运行中") + (s.version ? "（" + s.version + "）" : "")
                            }
                        }
                    }
                    Row {
                        spacing: 8
                        NextboxButton {
                            kind: "primary"
                            enabled: !root.working && !!root.service && root.service.canInstall
                            text: root.working ? I18n.t("请稍候…") : root.service && root.service.installed ? (root.service.problem === "outdated" ? I18n.t("更新服务") : root.service.problem === "notAllowed" ? I18n.t("允许当前账户使用") : I18n.t("重新安装")) : I18n.t("安装服务")
                            onClicked: root.run(Api.installService(), I18n.t("NextBox 服务已安装"))
                        }
                        NextboxButton {
                            visible: !!root.service && root.service.installed
                            enabled: !root.working
                            text: I18n.t("卸载服务")
                            onClicked: uninstallAsk.open()
                        }
                    }
                    NextboxText { visible: !!root.service && !root.service.canInstall; text: I18n.t("程序目录的 core 文件夹里缺少 NextBoxService.exe"); color: Theme.text3; font.pixelSize: Theme.fsFaint }
                }
            }
        }
    }
}
