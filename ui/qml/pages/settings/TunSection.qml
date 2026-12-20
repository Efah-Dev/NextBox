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
    Component.onCompleted: if (!AppInfo.mock) refresh(); else service = { installed: true, running: true, usable: true, canInstall: true, problem: "", version: "3.0.0", dir: "C:\\Program Files\\NextBox Service" }
    function run(call, done) {
        working = true
        call.then(function (i) { working = false; service = i; Session.notice(done, "success") }, function (e) { working = false; refresh(); Session.fail(e) })
    }

    function probe(what) { if (what === "adapters" || what === "exclude") { advanced = true; if (what === "exclude" && AppInfo.mock) Session.patch({ tunExclude: "100.64.0.0/10\n192.168.154.0/24 # VMware Network Adapter VMnet1\n2408:8352:5e03:d4cf::/64 # 以太网" }) } }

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
                label: I18n.t("高级"); hint: I18n.t("严格路由、MTU、FakeIP、排除网段"); last: !root.advanced
                NextboxButton { kind: "ghost"; small: true; text: root.advanced ? I18n.t("收起") : I18n.t("展开"); Accessible.name: I18n.t("高级"); onClicked: root.advanced = !root.advanced }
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
                label: I18n.t("TUN 排除网段"); hint: I18n.t("这些网段不进 TUN，走系统自己的路由。用 Tailscale、ZeroTier 等组网软件时，把它们的网段加进来")
                last: true
            }
            TunExcludeBox { shown: root.advanced }
        }
    }
    NextboxCard {
        title: I18n.t("服务模式")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow {
                label: I18n.t("NextBox 服务")
                hint: I18n.t("安装后 TUN 模式不再需要以管理员身份运行。安装和卸载各需要一次管理员授权。")
                last: true
            }
            // the state, where it is installed, and what can be done: one block, as 开机自启 has it
            Rectangle {
                id: serviceBox
                readonly property var s: root.service
                readonly property bool fine: !!s && s.installed && s.usable && !s.problem
                width: parent.width
                height: serviceCol.height + 8
                radius: Theme.radiusSm
                color: "transparent"
                border.width: 1
                border.color: Theme.line
                Column {
                    id: serviceCol
                    x: 14; y: 4
                    width: parent.width - 28
                    Item {
                        width: parent.width; height: 44
                        Row {
                            anchors.verticalCenter: parent.verticalCenter
                            spacing: 8
                            Rectangle {
                                width: 8; height: 8; radius: 4; anchors.verticalCenter: parent.verticalCenter
                                color: !serviceBox.s || !serviceBox.s.installed ? Theme.text3 : serviceBox.fine ? Theme.good : Theme.mid
                                Behavior on color { ColorAnimation { duration: Motion.base } }
                            }
                            NextboxText {
                                font.weight: Theme.semiBold
                                text: {
                                    var s = serviceBox.s
                                    if (!s) return I18n.t("正在查询…")
                                    if (!s.installed) return I18n.t("未安装")
                                    if (s.problem === "stopped") return I18n.t("已安装，没有运行")
                                    if (s.problem === "notAllowed") return I18n.t("由另一个 Windows 账户安装")
                                    if (s.older) return I18n.t("已安装的是旧版本 NextBox 的服务")
                                    if (s.problem === "outdated") return I18n.t("已安装，版本与当前程序不一致")
                                    if (s.problem === "error") return I18n.t("无法连接：") + s.detail
                                    return I18n.t("已安装，运行中")
                                }
                            }
                        }
                        Row {
                            visible: !!serviceBox.s && serviceBox.s.installed && !!serviceBox.s.version
                            anchors { right: parent.right; verticalCenter: parent.verticalCenter }
                            spacing: 6
                            NextboxText { text: I18n.t("版本"); color: Theme.text3; font.pixelSize: Theme.fsFaint }
                            NextboxText { text: serviceBox.s ? serviceBox.s.version || "" : ""; color: Theme.text2; font.pixelSize: Theme.fsFaint; tabular: true }
                        }
                    }
                    Rectangle { width: parent.width; height: 1; color: Theme.line }
                    Item {
                        width: parent.width; height: 40
                        NextboxText { id: whereLabel; anchors.verticalCenter: parent.verticalCenter; width: 88; text: I18n.t("安装位置"); color: Theme.text3; font.pixelSize: Theme.fsSmall }
                        NextboxText {
                            anchors { left: whereLabel.right; right: parent.right; verticalCenter: parent.verticalCenter }
                            text: serviceBox.s && serviceBox.s.dir ? serviceBox.s.dir : "—"
                            color: serviceBox.s && serviceBox.s.installed ? Theme.text : Theme.text3
                            font.pixelSize: Theme.fsSmall; elide: Text.ElideMiddle
                        }
                    }
                    Rectangle { width: parent.width; height: 1; color: Theme.line }
                    Item {
                        width: parent.width; height: 52
                        NextboxText {
                            anchors { left: parent.left; right: serviceButtons.left; rightMargin: 12; verticalCenter: parent.verticalCenter }
                            wrapMode: Text.Wrap; maximumLineCount: 2
                            color: Theme.text3; font.pixelSize: Theme.fsFaint
                            text: !serviceBox.s ? "" : !serviceBox.s.canInstall ? I18n.t("程序目录的 core 文件夹里缺少 NextBoxService.exe")
                                : serviceBox.s.older ? I18n.t("它不能运行这个版本的内核：更新后 TUN 模式才能通过服务使用。")
                                : serviceBox.s.problem === "outdated" ? I18n.t("更新后服务和程序是同一个版本。")
                                : serviceBox.s.installed ? I18n.t("TUN 模式通过它运行，NextBox 不需要管理员身份。") : I18n.t("安装只需要授权一次。")
                        }
                        Row {
                            id: serviceButtons
                            anchors { right: parent.right; verticalCenter: parent.verticalCenter }
                            spacing: 8
                            NextboxButton {
                                id: removeButton
                                visible: !!serviceBox.s && serviceBox.s.installed
                                onVisibleChanged: if (visible) removeIn.restart()
                                NumberAnimation { id: removeIn; target: removeButton; property: "opacity"; from: 0; to: 1; duration: Motion.slow }
                                enabled: !root.working
                                text: I18n.t("卸载服务")
                                onClicked: uninstallAsk.open()
                            }
                            NextboxButton {
                                kind: serviceBox.fine ? "normal" : "primary"
                                enabled: !root.working && !!serviceBox.s && serviceBox.s.canInstall
                                text: root.working ? I18n.t("请稍候…") : serviceBox.s && serviceBox.s.installed ? (serviceBox.s.problem === "outdated" ? I18n.t("更新服务") : serviceBox.s.problem === "notAllowed" ? I18n.t("允许当前账户使用") : I18n.t("重新安装")) : I18n.t("安装服务")
                                onClicked: root.run(Api.installService(), I18n.t("NextBox 服务已安装"))
                            }
                        }
                    }
                }
            }
            Item { width: 1; height: 6 }
        }
    }
}
