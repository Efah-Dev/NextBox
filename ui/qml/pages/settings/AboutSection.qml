import QtQuick
import NextBox

// 关于: what this is and where to find it, the versions of NextBox and of
// the core with what the last check found, where its files are, and the
// components it is made of.
Column {
    id: root
    spacing: 14
    property var core: null
    property var update: null
    property bool checking: false
    Component.onCompleted: if (!AppInfo.mock) Api.getCoreInfo().then(i => core = i, function () {})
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
    readonly property var versions: [
        { name: "NextBox", what: I18n.t("客户端"), current: AppInfo.version, channel: "beta", status: status(update ? update.app : null), latest: update ? update.app.latest : "", url: update ? update.app.url : "", own: true },
        { name: I18n.t("内核进程"), what: "NextBox.exe", current: AppInfo.mock ? I18n.t("模拟数据") : Core.connected ? Core.version : I18n.t("未连接"), channel: "", status: "", latest: "", url: "", own: false },
        // the proxy core comes with NextBox and is updated with it: its own version, and the sing-box it is based on
        { name: "NextBox-core", what: I18n.t("代理内核"), current: core && core.found ? (core.edition ? core.edition + " · sing-box " + core.version : "sing-box " + core.version) : core ? "" : "…", channel: "",
          status: "", latest: "", url: "", own: false },
        { name: "Qt", what: I18n.t("界面框架"), current: AppInfo.qtVersion, channel: "", status: "", latest: "", url: "", own: false }
    ]
    readonly property var coreTags: core && core.tags ? String(core.tags).split(",").map(s => s.trim()).filter(s => s) : []
    readonly property var runtime: [
        { label: I18n.t("数据目录"), value: Session.dataDir, open: "data" },
        { label: I18n.t("内核位置"), value: Session.corePath, open: "core" },
        { label: I18n.t("运行权限"), value: Session.elevated ? I18n.t("管理员") : I18n.t("普通用户"), open: "" },
        { label: I18n.t("服务模式"), value: Session.serviceReady ? I18n.t("已安装，可用于 TUN 模式") : I18n.t("未安装"), open: "" }
    ]
    readonly property var parts: [
        { name: "NextBox-core", what: I18n.t("代理内核"), license: "GPL-3.0", url: "https://github.com/Efah-Dev/NextBox-core" },
        { name: "sing-box", what: I18n.t("内核源自"), license: "GPL-3.0", url: "https://github.com/SagerNet/sing-box" },
        { name: "Xray-core", what: I18n.t("VLESS 加密、XHTTP"), license: "MPL-2.0", url: "https://github.com/XTLS/Xray-core" },
        { name: "mieru", what: I18n.t("Mieru 协议"), license: "GPL-3.0", url: "https://github.com/enfein/mieru" },
        { name: "NekoBox for PC", what: I18n.t("原项目"), license: "GPL-3.0", url: "https://github.com/MatsuriDayo/nekoray" },
        { name: "Qt", what: I18n.t("界面框架"), license: "LGPL-3.0", url: "https://www.qt.io/" },
        { name: "sing-geosite / sing-geoip", what: I18n.t("规则集"), license: I18n.t("见上游仓库"), url: "https://github.com/SagerNet/sing-geosite" },
        { name: "Twemoji", what: I18n.t("地区旗帜"), license: "CC-BY-4.0", url: "https://github.com/twitter/twemoji" },
        { name: "go-winio", what: I18n.t("命名管道"), license: "MIT", url: "https://github.com/microsoft/go-winio" }
    ]

    // ---- what it is
    NextboxCard {
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            spacing: 14
            Item {
                width: parent.width
                height: Math.max(54, who.height)
                Rectangle {
                    id: logo
                    width: 54; height: 54; radius: 15
                    color: Theme.white
                    border.width: 1
                    border.color: Theme.accentLine
                    Image { anchors.centerIn: parent; width: 34; height: 34; sourceSize: Qt.size(68, 68); source: "qrc:/qt/qml/NextBox/assets/paw.svg" }
                }
                Column {
                    id: who
                    anchors { left: logo.right; leftMargin: 14; right: checkButton.left; rightMargin: 12 }
                    spacing: 6
                    Row {
                        spacing: 8
                        NextboxText { text: "NextBox"; font.pixelSize: 20; font.weight: Font.Bold }
                        NextboxBadge { anchors.verticalCenter: parent.verticalCenter; text: "v" + AppInfo.version }
                    }
                    NextboxText { width: parent.width; wrapMode: Text.Wrap; color: Theme.text3; text: I18n.t("基于 NekoBox for PC（nekoray）修改而来的代理客户端，内核采用 sing-box。") }
                    Flow {
                        width: parent.width
                        spacing: 6
                        Repeater {
                            model: root.links
                            NextboxPressable {
                                id: chip
                                required property var modelData
                                width: chipRow.implicitWidth + 18; height: 26
                                pressScale: 0.97
                                Accessible.role: Accessible.Link
                                Accessible.name: modelData.label
                                Accessible.description: modelData.url
                                onClicked: Api.openURL(chip.modelData.url)
                                Rectangle { anchors.fill: parent; radius: 13; color: chip.hovered ? Theme.accentSoft : Theme.fill; Behavior on color { ColorAnimation { duration: Motion.fast } } }
                                Row {
                                    id: chipRow
                                    anchors.centerIn: parent
                                    spacing: 5
                                    NextboxIcon { anchors.verticalCenter: parent.verticalCenter; name: chip.modelData.icon; size: 13; color: chip.hovered ? Theme.accent : Theme.text2 }
                                    NextboxText { text: chip.modelData.label; color: chip.hovered ? Theme.accent : Theme.text2; font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold }
                                }
                            }
                        }
                    }
                }
                NextboxButton {
                    id: checkButton
                    anchors.right: parent.right
                    kind: "primary"; icon: "refresh"
                    enabled: !root.checking
                    text: root.checking ? I18n.t("正在检查…") : I18n.t("检查更新")
                    onClicked: root.check()
                }
            }
            Rectangle { width: parent.width; height: 1; color: Theme.line }
            Item {
                width: parent.width; height: 30
                Row {
                    anchors.verticalCenter: parent.verticalCenter
                    spacing: 10
                    NextboxText { text: I18n.t("自动检查更新") }
                    NextboxText { anchors.baseline: parent.children[0].baseline; text: I18n.t("每天检查一次，有新版本时询问是否下载"); color: Theme.text3; font.pixelSize: Theme.fsFaint }
                }
                NextboxSwitch {
                    anchors { right: parent.right; verticalCenter: parent.verticalCenter }
                    checked: Session.settings.updateMode !== "off"
                    Accessible.name: I18n.t("自动检查更新")
                    onToggled: on => Session.patch({ updateMode: on ? "" : "off" })
                }
            }
        }
    }

    // ---- versions, and where its files are
    Row {
        width: parent.width
        spacing: 14
        NextboxCard {
            title: I18n.t("版本")
            width: (parent.width - 14) / 2; height: Math.max(implicitHeight, placeCard.implicitHeight)
            index: 1
            Column {
                width: parent.width
                Repeater {
                    model: root.versions
                    Item {
                        id: ver
                        required property var modelData
                        required property int index
                        width: parent.width; height: 44
                        Column {
                            anchors.verticalCenter: parent.verticalCenter
                            NextboxText { text: ver.modelData.name; font.weight: Theme.semiBold }
                            NextboxText { text: ver.modelData.what; color: Theme.text3; font.pixelSize: Theme.fsFaint }
                        }
                        Column {
                            anchors { right: parent.right; verticalCenter: parent.verticalCenter }
                            spacing: 2
                            Row {
                                anchors.right: parent.right
                                spacing: 6
                                NextboxText { text: ver.modelData.current || I18n.t("未找到"); font.family: Theme.monoFor(text); font.pixelSize: Theme.fsSmall }
                                NextboxBadge { visible: ver.modelData.channel !== ""; anchors.verticalCenter: parent.verticalCenter; text: ver.modelData.channel; tone: ver.modelData.channel === "stable" ? "plain" : "mid" }
                            }
                            NextboxText {
                                anchors.right: parent.right
                                visible: text !== ""
                                font.pixelSize: Theme.fsFaint
                                font.underline: ver.modelData.status === "new" && newHover.hovered
                                color: ver.modelData.status === "new" ? Theme.accent : ver.modelData.status === "latest" ? Theme.good : ver.modelData.status === "failed" ? Theme.mid : Theme.text3
                                text: ver.modelData.status === "new" ? I18n.tf("发现新版本 {0}", ver.modelData.latest) + " ›" : ver.modelData.status === "latest" ? "✓ " + I18n.t("已是最新版本")
                                    : ver.modelData.status === "failed" ? I18n.t("未能获取最新版本") : (ver.modelData.own || ver.modelData.name === "sing-box") && ver.modelData.current ? I18n.t("尚未检查") : ""
                                HoverHandler { id: newHover; enabled: ver.modelData.status === "new"; cursorShape: Qt.PointingHandCursor }
                                TapHandler { enabled: ver.modelData.status === "new"; onTapped: { if (ver.modelData.own) Session.updateWanted(); else Api.openURL(ver.modelData.url) } }
                            }
                        }
                        Rectangle { visible: ver.index > 0; width: parent.width; height: 1; color: Theme.line }
                    }
                }
                Item {
                    visible: !!root.core && !!root.core.environment
                    width: parent.width; height: visible ? 36 : 0
                    Rectangle { width: parent.width; height: 1; color: Theme.line }
                    NextboxText { anchors.verticalCenter: parent.verticalCenter; text: I18n.t("构建环境"); font.weight: Theme.semiBold }
                    NextboxText { anchors { right: parent.right; verticalCenter: parent.verticalCenter } width: parent.width - 90; horizontalAlignment: Text.AlignRight; text: root.core ? root.core.environment || "" : ""; color: Theme.text3; font.family: Theme.mono; font.pixelSize: Theme.fsFaint }
                }
                Flow {
                    visible: root.coreTags.length > 0
                    width: parent.width
                    topPadding: 6
                    spacing: 4
                    Repeater {
                        model: root.coreTags
                        Rectangle {
                            required property string modelData
                            width: tagText.implicitWidth + 10; height: 18; radius: 5
                            color: Theme.fill
                            NextboxText { id: tagText; anchors.centerIn: parent; text: parent.modelData; color: Theme.text3; font.family: Theme.mono; font.pixelSize: 10 }
                        }
                    }
                }
            }
        }
        NextboxCard {
            id: placeCard
            title: I18n.t("运行环境")
            width: (parent.width - 14) / 2; height: Math.max(implicitHeight, parent.children[0].implicitHeight)
            index: 2
            Column {
                width: parent.width
                Repeater {
                    model: root.runtime
                    Item {
                        id: env
                        required property var modelData
                        required property int index
                        width: parent.width; height: 44
                        Rectangle { visible: env.index > 0; width: parent.width; height: 1; color: Theme.line }
                        NextboxText { id: envLabel; anchors.verticalCenter: parent.verticalCenter; text: env.modelData.label; font.weight: Theme.semiBold }
                        NextboxText {
                            anchors { left: envLabel.right; leftMargin: 12; right: envOpen.visible ? envOpen.left : parent.right; rightMargin: envOpen.visible ? 4 : 0; verticalCenter: parent.verticalCenter }
                            horizontalAlignment: Text.AlignRight
                            elide: Text.ElideMiddle
                            text: env.modelData.value || "—"
                            color: Theme.text2
                            font.family: env.modelData.open ? Theme.monoFor(text) : Theme.font; font.pixelSize: Theme.fsSmall
                        }
                        NextboxButton {
                            id: envOpen
                            visible: env.modelData.open !== ""
                            anchors { right: parent.right; verticalCenter: parent.verticalCenter }
                            kind: "ghost"; small: true; icon: "folder"; iconSize: 14
                            Accessible.name: I18n.t("打开文件夹")
                            onClicked: { if (env.modelData.open === "data") Session.openDataDir(); else Api.openCoreDir().catch(Session.fail) }
                        }
                    }
                }
            }
        }
    }

    // ---- what it is made of
    NextboxCard {
        title: I18n.t("组件与许可")
        width: parent.width; height: implicitHeight
        index: 3
        Column {
            width: parent.width
            spacing: 10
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
                            NextboxText { width: parent.width; text: part.modelData.name; font.weight: Theme.semiBold }
                            NextboxText { width: parent.width; text: part.modelData.what; color: Theme.text3; font.pixelSize: Theme.fsFaint }
                        }
                        NextboxBadge { id: lic; anchors { right: parent.right; rightMargin: 12; verticalCenter: parent.verticalCenter } text: part.modelData.license; tone: "plain" }
                    }
                }
            }
            NextboxText {
                width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; color: Theme.text3; font.pixelSize: Theme.fsFaint
                text: I18n.t("NextBox 以 GPL-3.0-or-later 协议开源。所用第三方组件的许可证见程序目录里的 THIRD_PARTY_NOTICES.md。")
            }
        }
    }
}
