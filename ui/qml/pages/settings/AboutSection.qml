import QtQuick
import NextBox

// 关于: what this is, its version and whether there is a newer one; the
// parts it runs as (the program, the proxy core, the service) with their
// versions and state; where to find it; where its files are and what it is
// made of.
Column {
    id: root
    spacing: 14
    property var core: null
    property var update: null
    property bool checking: false
    property var service: null
    Component.onCompleted: {
        if (AppInfo.mock) { core = { found: true, version: "1.15.0-beta.1", edition: "1.0.0", environment: "go1.26 windows/amd64" }; service = { installed: true, running: true, usable: true, version: AppInfo.version }; return }
        Api.getCoreInfo().then(i => core = i, function () {})
        Api.getServiceInfo().then(i => service = i, function () {})
    }
    function probe(what) { if (what === "licenses") licenseDialog.open(); else if (what === "privacy") Session.privacyWanted() }
    function check() {
        checking = true
        Api.checkUpdate().then(function (u) { checking = false; update = u; if (u.app.hasUpdate) { Session.updateInfo = u.app; Session.updateWanted() } }, function (e) { checking = false; Session.fail(e) })
    }
    function status(item) { return !item ? "" : item.hasUpdate ? "new" : item.latest ? "latest" : "failed" }

    readonly property var links: [
        { label: I18n.t("官网"), url: "https://nextbox.efah.dev/", icon: "globe" },
        { label: "GitHub", url: "https://github.com/Efah-Dev/NextBox", icon: "link" },
        { label: I18n.t("Telegram 频道"), url: "https://t.me/nextboxofficial", icon: "send" },
        { label: I18n.t("问题反馈"), url: "https://github.com/Efah-Dev/NextBox/issues", icon: "info" },
        { label: I18n.t("更新日志"), url: "https://github.com/Efah-Dev/NextBox/releases", icon: "logs" }
    ]
    // the state of the last check, in one line
    readonly property string checkState: !update ? "" : status(update.app)
    readonly property string coreLine: !core ? "" : !core.found ? I18n.t("没有找到代理内核") : core.edition ? I18n.tf("内核 NextBox-core {0}（基于 sing-box {1}）", core.edition, core.version) : I18n.tf("内核 sing-box {0}", core.version)
    readonly property var components: [
        { name: "NextBox", what: I18n.t("主程序"), version: AppInfo.version,
          state: checkState === "new" ? I18n.tf("有新版本 {0}", update.app.latest) : checkState === "latest" ? I18n.t("最新") : checkState === "failed" ? I18n.t("未能检查") : "",
          tone: checkState === "new" ? "accent" : checkState === "latest" ? "good" : checkState === "failed" ? "mid" : "" },
        { name: "NextBox-core", what: I18n.t("代理内核，随 NextBox 一起更新"), version: core && core.found ? (core.edition || core.version) : "",
          state: !core ? "" : core.found ? I18n.t("已就绪") : I18n.t("未找到"), tone: !core ? "" : core.found ? "good" : "bad" },
        { name: I18n.t("NextBox 服务"), what: I18n.t("TUN 模式用的系统服务"), version: service && service.installed ? service.version || "" : "",
          state: !service ? "" : !service.installed ? I18n.t("未安装") : service.problem === "outdated" ? I18n.t("需要更新") : service.problem === "stopped" ? I18n.t("没有运行") : service.problem ? I18n.t("不可用") : I18n.t("运行中"),
          tone: !service || !service.installed ? "" : service.problem ? "mid" : "good" }
    ]
    function ink(tone) { return tone === "good" ? Theme.good : tone === "bad" ? Theme.bad : tone === "mid" ? Theme.mid : tone === "accent" ? Theme.accent : Theme.text3 }
    // (the same projects as the README's 致谢: the core and its protocols, the
    // rule data, what the interface and the program are made with, the origin)
    readonly property var parts: [
        { name: "NextBox-core", what: I18n.t("代理内核"), license: "GPL-3.0", url: "https://github.com/Efah-Dev/NextBox-core" },
        { name: "sing-box", what: I18n.t("内核源自"), license: "GPL-3.0", url: "https://github.com/SagerNet/sing-box" },
        { name: "Xray-core", what: I18n.t("VLESS 加密、XHTTP"), license: "MPL-2.0", url: "https://github.com/XTLS/Xray-core" },
        { name: "mieru", what: I18n.t("Mieru 协议"), license: "GPL-3.0", url: "https://github.com/enfein/mieru" },
        { name: "Juicity", what: I18n.t("Juicity 协议"), license: I18n.t("协议参考"), url: "https://github.com/juicity/juicity" },
        { name: "TrustTunnel", what: I18n.t("TrustTunnel 协议"), license: I18n.t("协议参考"), url: "https://github.com/TrustTunnel/TrustTunnel" },
        { name: "cronet-go", what: "NaiveProxy", license: "GPL-3.0", url: "https://github.com/SagerNet/cronet-go" },
        { name: "usque", what: "WARP MASQUE", license: I18n.t("协议参考"), url: "https://github.com/Diniboy1123/usque" },
        { name: "sing-geosite / sing-geoip", what: I18n.t("规则集"), license: I18n.t("见上游仓库"), url: "https://github.com/SagerNet/sing-geosite" },
        { name: "anti-AD", what: I18n.t("广告规则"), license: I18n.t("见上游仓库"), url: "https://github.com/privacy-protection-tools/anti-ad.github.io" },
        { name: "AdRules", what: I18n.t("广告规则"), license: I18n.t("见上游仓库"), url: "https://github.com/Cats-Team/AdRules" },
        { name: "217heidai/adblockfilters", what: I18n.t("广告规则"), license: I18n.t("见上游仓库"), url: "https://github.com/217heidai/adblockfilters" },
        { name: I18n.t("秋风广告规则"), what: I18n.t("广告规则"), license: I18n.t("见上游仓库"), url: "https://github.com/TG-Twilight/AWAvenue-Ads-Rule" },
        { name: "Qt", what: I18n.t("界面框架"), license: "LGPL-3.0", url: "https://www.qt.io/" },
        { name: "Twemoji", what: I18n.t("地区旗帜"), license: "CC-BY-4.0", url: "https://github.com/twitter/twemoji" },
        { name: "Noto Sans SC", what: I18n.t("界面字体"), license: "OFL-1.1", url: "https://github.com/notofonts/noto-cjk" },
        { name: "OpenCC", what: I18n.t("繁体中文转换"), license: "Apache-2.0", url: "https://github.com/BYVoid/OpenCC" },
        { name: "fyne systray", what: I18n.t("托盘图标"), license: "Apache-2.0", url: "https://github.com/fyne-io/systray" },
        { name: "go-winio", what: I18n.t("命名管道"), license: "MIT", url: "https://github.com/microsoft/go-winio" },
        { name: "NekoBox for PC", what: I18n.t("原项目"), license: "GPL-3.0", url: "https://github.com/MatsuriDayo/nekoray" }
    ]

    // ---- what it is, and whether there is a newer one
    NextboxCard {
        width: parent.width; height: implicitHeight
        Item {
            width: parent.width
            height: Math.max(64, who.height, side.height)
            Rectangle {
                id: logo
                width: 64; height: 64; radius: 18
                anchors.verticalCenter: parent.verticalCenter
                color: Theme.white
                border.width: 1
                border.color: Theme.accentLine
                Image { anchors.centerIn: parent; width: 40; height: 40; sourceSize: Qt.size(80, 80); source: "qrc:/qt/qml/NextBox/assets/paw.svg" }
            }
            Column {
                id: who
                anchors { left: logo.right; leftMargin: 16; right: side.left; rightMargin: 12; verticalCenter: parent.verticalCenter }
                spacing: 4
                Row {
                    spacing: 8
                    NextboxText { text: "NextBox"; font.pixelSize: 20; font.weight: Font.Bold }
                    NextboxText { anchors.baseline: parent.children[0].baseline; text: AppInfo.version; color: Theme.text3; font.pixelSize: Theme.fsTitle; font.weight: Theme.semiBold }
                }
                NextboxText { width: parent.width; elide: Text.ElideRight; color: Theme.text3; font.pixelSize: Theme.fsSmall; text: root.coreLine; visible: text !== "" }
                NextboxText {
                    id: stateLine
                    width: parent.width; wrapMode: Text.Wrap
                    font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold
                    font.underline: root.checkState === "new" && stateHover.hovered
                    color: root.checking ? Theme.text3 : root.ink(root.checkState === "new" ? "accent" : root.checkState === "latest" ? "good" : root.checkState === "failed" ? "mid" : "")
                    text: root.checking ? I18n.t("正在检查…") : root.checkState === "new" ? I18n.tf("发现新版本 {0}", root.update.app.latest) + " ›" : root.checkState === "latest" ? I18n.t("已是最新版本")
                        : root.checkState === "failed" ? I18n.t("未能获取最新版本") : Session.settings.updateMode === "off" ? I18n.t("没有开启自动检查，可以手动检查更新") : I18n.t("每天自动检查一次，有新版本时询问是否下载")
                    HoverHandler { id: stateHover; enabled: root.checkState === "new"; cursorShape: Qt.PointingHandCursor }
                    TapHandler { enabled: root.checkState === "new"; onTapped: Session.updateWanted() }
                }
            }
            Column {
                id: side
                anchors { right: parent.right; verticalCenter: parent.verticalCenter }
                spacing: 10
                NextboxButton {
                    anchors.right: parent.right
                    kind: "primary"; icon: "refresh"
                    enabled: !root.checking
                    text: root.checking ? I18n.t("正在检查…") : I18n.t("检查更新")
                    onClicked: root.check()
                }
                Row {
                    anchors.right: parent.right
                    spacing: 8
                    NextboxText { anchors.verticalCenter: parent.verticalCenter; text: I18n.t("自动检查"); color: Theme.text3; font.pixelSize: Theme.fsSmall }
                    NextboxSwitch {
                        checked: Session.settings.updateMode !== "off"
                        Accessible.name: I18n.t("自动检查更新")
                        onToggled: on => Session.patch({ updateMode: on ? "" : "off" })
                    }
                }
            }
        }
    }

    // ---- the parts it runs as
    NextboxCard {
        title: I18n.t("组件")
        width: parent.width; height: implicitHeight
        index: 1
        Column {
            width: parent.width
            Repeater {
                model: root.components
                Item {
                    id: comp
                    required property var modelData
                    required property int index
                    width: parent.width; height: 44
                    NextboxDashes { visible: comp.index > 0; width: parent.width }
                    NextboxText { id: compName; anchors.verticalCenter: parent.verticalCenter; width: 150; elide: Text.ElideRight; text: comp.modelData.name; font.weight: Theme.semiBold }
                    NextboxText { anchors { left: compName.right; leftMargin: 8; right: compVersion.left; rightMargin: 12; verticalCenter: parent.verticalCenter } elide: Text.ElideRight; text: comp.modelData.what; color: Theme.text3; font.pixelSize: Theme.fsSmall }
                    NextboxText { id: compVersion; anchors { right: compState.left; rightMargin: 12; verticalCenter: parent.verticalCenter } text: comp.modelData.version || "—"; font.weight: Theme.semiBold }
                    NextboxText { id: compState; anchors { right: parent.right; verticalCenter: parent.verticalCenter } width: 96; horizontalAlignment: Text.AlignRight; elide: Text.ElideRight; text: comp.modelData.state; color: root.ink(comp.modelData.tone); font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold }
                }
            }
        }
    }

    // ---- where to find it
    NextboxCard {
        title: I18n.t("链接")
        width: parent.width; height: implicitHeight
        index: 2
        Row {
            id: linkRow
            width: parent.width
            spacing: 10
            Repeater {
                model: root.links
                NextboxPressable {
                    id: link
                    required property var modelData
                    width: (linkRow.width - 10 * (root.links.length - 1)) / root.links.length; height: 40
                    pressScale: 0.98
                    Accessible.role: Accessible.Link
                    Accessible.name: modelData.label
                    Accessible.description: modelData.url
                    onClicked: Api.openURL(link.modelData.url)
                    Rectangle { anchors.fill: parent; radius: Theme.radiusSm + 2; color: link.hovered ? Theme.accentSoft : Theme.cardSolid; border.width: 1; border.color: link.hovered ? Theme.accentLine : Theme.inputBorder; Behavior on color { ColorAnimation { duration: Motion.fast } } Behavior on border.color { ColorAnimation { duration: Motion.fast } } }
                    Row {
                        anchors.centerIn: parent
                        spacing: 6
                        NextboxIcon { anchors.verticalCenter: parent.verticalCenter; name: link.modelData.icon; size: 14; color: link.hovered ? Theme.accent : Theme.text2; Behavior on color { ColorAnimation { duration: Motion.fast } } }
                        NextboxText { width: Math.min(implicitWidth, link.width - 36); elide: Text.ElideRight; text: link.modelData.label; color: link.hovered ? Theme.accent : Theme.text; font.weight: Theme.semiBold }
                    }
                }
            }
        }
    }

    // ---- where its files are, and what it is made of
    NextboxCard {
        title: I18n.t("运行环境")
        width: parent.width; height: implicitHeight
        index: 3
        Column {
            width: parent.width
            NextboxSettingRow {
                label: I18n.t("数据目录"); hint: Session.dataDir || "—"
                NextboxButton { icon: "folder"; text: I18n.t("打开"); onClicked: Session.openDataDir() }
            }
            NextboxSettingRow {
                label: I18n.t("内核位置"); hint: Session.corePath || "—"
                NextboxButton { icon: "folder"; text: I18n.t("打开"); onClicked: Api.openCoreDir().catch(Session.fail) }
            }
            NextboxSettingRow {
                label: I18n.t("运行权限")
                hint: (Session.elevated ? I18n.t("管理员") : I18n.t("普通用户")) + " · " + (Session.serviceReady ? I18n.t("TUN 模式通过 NextBox 服务运行") : Session.elevated ? I18n.t("TUN 模式由本程序直接运行") : I18n.t("TUN 模式需要先安装 NextBox 服务，或以管理员身份运行"))
            }
            NextboxSettingRow {
                label: I18n.t("隐私说明")
                hint: I18n.t("数据放在哪，会联网的地方")
                NextboxButton { text: I18n.t("查看"); onClicked: Session.privacyWanted() }
            }
            NextboxSettingRow {
                label: I18n.t("开源许可"); last: true
                hint: I18n.t("NextBox 以 GPL-3.0-or-later 协议开源；用到的第三方组件见列表")
                NextboxButton { text: I18n.t("查看"); onClicked: licenseDialog.open() }
            }
        }
    }

    NextboxDialog {
        id: licenseDialog
        width: 600
        title: I18n.t("组件与许可")
        confirmText: I18n.t("关闭")
        cancelText: ""
        onConfirmed: close()
        Grid {
            id: partGrid
            width: parent.width
            columns: 2
            columnSpacing: 10
            rowSpacing: 8
            Repeater {
                model: root.parts
                NextboxPressable {
                    id: part
                    required property var modelData
                    width: (partGrid.width - 10) / 2; height: 46
                    pressScale: 0.99
                    Accessible.role: Accessible.Link
                    Accessible.name: modelData.name
                    Accessible.description: modelData.url
                    onClicked: Api.openURL(part.modelData.url)
                    Rectangle { anchors.fill: parent; radius: Theme.radiusSm; color: part.hovered ? Theme.accentSoft : Theme.fill; Behavior on color { ColorAnimation { duration: Motion.fast } } }
                    Column {
                        x: 12; anchors.verticalCenter: parent.verticalCenter
                        width: parent.width - 24 - lic.width - 8
                        NextboxText { width: parent.width; elide: Text.ElideRight; text: part.modelData.name; font.weight: Theme.semiBold }
                        NextboxText { width: parent.width; elide: Text.ElideRight; text: part.modelData.what; color: Theme.text3; font.pixelSize: Theme.fsFaint }
                    }
                    NextboxBadge { id: lic; anchors { right: parent.right; rightMargin: 12; verticalCenter: parent.verticalCenter } text: part.modelData.license; tone: "plain" }
                }
            }
        }
        NextboxText {
            width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; color: Theme.text3; font.pixelSize: Theme.fsFaint
            text: I18n.t("NextBox 以 GPL-3.0-or-later 协议开源。所用第三方组件的许可证见程序目录里的 THIRD_PARTY_NOTICES.md。") + (root.core && root.core.environment ? "\n" + I18n.t("构建环境") + "  Qt " + AppInfo.qtVersion + " · " + root.core.environment : "")
        }
    }
}
