import QtQuick
import NextBox

Column {
    id: root
    spacing: 14
    function probe(what) { if (what === "palette") picker.openEditor(); else if (what === "duo") Session.patch({ themeStyle: "duo", accentColor: "#F472B6", accentColor2: "#60A5FA" }); else if (what === "duo-palette") { Session.patch({ themeStyle: "duo", accentColor: "#F472B6", accentColor2: "#60A5FA" }); Qt.callLater(picker.openEditor) } }

    NextboxCard {
        title: I18n.t("主题")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow {
                label: I18n.t("明暗"); hint: I18n.t("「跟随系统」随 Windows 的应用模式切换")
                NextboxSegmented {
                    width: Theme.controlWidth
                    value: Session.settings.theme || "auto"
                    options: [{ value: "auto", label: I18n.t("跟随系统") }, { value: "light", label: I18n.t("浅色") }, { value: "dark", label: I18n.t("深色") }]
                    onChosen: v => Session.patch({ theme: v })
                }
            }
            AccentPicker { id: picker }
        }
    }

    // 界面大小: everything larger or smaller. Qt takes the size when the interface starts,
    // so a change opens the interface again; the core is another process and the connection stays.
    NextboxCard {
        id: sizeCard
        title: I18n.t("界面大小")
        width: parent.width; height: implicitHeight
        readonly property var steps: [90, 100, 110, 125, 150]
        readonly property bool waits: AppInfo.uiScaleWanted !== AppInfo.uiScale
        Column {
            width: parent.width
            NextboxSettingRow {
                label: I18n.t("界面大小"); last: !sizeCard.waits && AppInfo.uiScaleMax >= 150
                hint: I18n.t("文字、图标和间距一起放大或缩小，在 Windows 自己的缩放之上再调") + " · Ctrl + / − / 0"
                NextboxSegmented {
                    width: 300
                    value: String(AppInfo.uiScaleWanted)
                    options: sizeCard.steps.filter(s => s <= 100 || s <= AppInfo.uiScaleMax).map(s => ({ value: String(s), label: s + "%" }))
                    onChosen: v => AppInfo.wantUiScale(Number(v))
                }
            }
            NextboxText {
                visible: AppInfo.uiScaleMax < 150
                width: parent.width; bottomPadding: 10
                wrapMode: Text.Wrap; color: Theme.text3; font.pixelSize: Theme.fsFaint
                text: I18n.tf("这块屏幕最多放得下 {0}%，更大的没有列出。", AppInfo.uiScaleMax)
            }
            Rectangle {
                visible: sizeCard.waits
                width: parent.width; height: 52
                radius: Theme.radiusSm; color: Theme.accentSoft
                NextboxIcon { id: sizeIcon; x: 14; anchors.verticalCenter: parent.verticalCenter; name: "refresh"; size: 16; color: Theme.accent }
                NextboxText {
                    anchors { left: sizeIcon.right; leftMargin: 10; right: sizeButtons.left; rightMargin: 10; verticalCenter: parent.verticalCenter }
                    text: I18n.tf("改成 {0}% 需要重新打开窗口，大约一秒。连接不会断。", AppInfo.uiScaleWanted)
                    wrapMode: Text.Wrap; maximumLineCount: 2
                }
                Row {
                    id: sizeButtons
                    anchors { right: parent.right; rightMargin: 10; verticalCenter: parent.verticalCenter }
                    spacing: 8
                    NextboxButton { small: true; text: I18n.t("先不改"); onClicked: AppInfo.wantUiScale(AppInfo.uiScale) }
                    NextboxButton { small: true; kind: "primary"; text: I18n.t("现在应用"); onClicked: Window.window.reopenHere() }
                }
            }
            Item { visible: sizeCard.waits; width: 1; height: 10 }
        }
    }

    NextboxCard {
        title: I18n.t("材质")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow {
                label: I18n.t("透明玻璃"); hint: I18n.t("首页卡片、菜单和对话框为透明玻璃，能看到它们后面的内容；关闭后都不透明")
                last: !WindowFrame.micaSupported && !Theme.glassOn
                NextboxSwitch { checked: !Session.settings.solidUI; onToggled: on => Session.patch({ solidUI: !on }) }
            }
            NextboxSettingRow {
                shown: Theme.glassOn
                sub: true
                label: I18n.t("透明度"); hint: I18n.t("越往右越透明；文字看不清时往左拉")
                last: !WindowFrame.micaSupported
                NextboxText { text: I18n.t("实"); color: Theme.text3; font.pixelSize: Theme.fsSmall; anchors.verticalCenter: parent.verticalCenter }
                NextboxSlider {
                    width: Theme.controlWidth - 44; from: 1; to: 100; anchors.verticalCenter: parent.verticalCenter
                    value: Theme.glassShown
                    onMoved: v => Theme.glassLevel = v
                    onReleased: v => Session.patch({ glassLevel: Math.round(v) })
                }
                NextboxText { text: I18n.t("透"); color: Theme.text3; font.pixelSize: Theme.fsSmall; anchors.verticalCenter: parent.verticalCenter }
                NextboxText { text: Theme.glassShown + "%"; width: 40; horizontalAlignment: Text.AlignRight; color: Theme.text3; font.family: Theme.mono; anchors.verticalCenter: parent.verticalCenter }
            }
            NextboxSettingRow {
                shown: WindowFrame.micaSupported
                label: "Mica"; hint: I18n.t("窗口背景透出桌面壁纸的颜色（Windows 11）。设置了背景图片时不生效"); last: true
                KeySwitch { key: "mica" }
            }
        }
    }
    NextboxCard {
        title: I18n.t("明暗深浅")
        width: parent.width; height: implicitHeight
        actions: NextboxButton { kind: "ghost"; small: true; text: I18n.t("恢复默认"); enabled: Theme.lightLevel !== 20 || Theme.darkLevel !== 60; onClicked: Session.patch({ lightLevel: 20, darkLevel: 60 }) }
        Column {
            width: parent.width
            NextboxSettingRow {
                label: I18n.t("浅色主题的亮度"); hint: I18n.t("向左更白，向右更暗；默认 20")
                NextboxBadge { anchors.verticalCenter: parent.verticalCenter; tone: "plain"; text: Theme.lightLevel <= 6 ? I18n.t("最亮") : Theme.lightLevel < 16 ? I18n.t("更亮") : Theme.lightLevel <= 24 ? I18n.t("标准") : Theme.lightLevel < 70 ? I18n.t("偏暗") : I18n.t("深灰") }
                NextboxSlider {
                    width: Theme.controlWidth; anchors.verticalCenter: parent.verticalCenter
                    value: Theme.lightLevel
                    onMoved: v => Theme.lightLevel = v
                    onReleased: v => Session.patch({ lightLevel: v })
                }
                NextboxText { text: Theme.lightLevel; width: 30; color: Theme.text3; font.family: Theme.mono; anchors.verticalCenter: parent.verticalCenter }
            }
            NextboxSettingRow {
                label: I18n.t("深色主题的深度"); hint: I18n.t("向左更浅，向右更黑，100 为纯黑；默认 60"); last: true
                NextboxBadge { anchors.verticalCenter: parent.verticalCenter; tone: "plain"; text: Theme.darkLevel <= 20 ? I18n.t("柔和") : Theme.darkLevel < 55 ? I18n.t("偏浅") : Theme.darkLevel <= 65 ? I18n.t("标准") : Theme.darkLevel < 92 ? I18n.t("更深") : I18n.t("纯黑") }
                NextboxSlider {
                    width: Theme.controlWidth; anchors.verticalCenter: parent.verticalCenter
                    value: Theme.darkLevel
                    onMoved: v => Theme.darkLevel = v
                    onReleased: v => Session.patch({ darkLevel: v })
                }
                NextboxText { text: Theme.darkLevel; width: 30; color: Theme.text3; font.family: Theme.mono; anchors.verticalCenter: parent.verticalCenter }
            }
        }
    }
    NextboxCard {
        title: I18n.t("背景图片")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow {
                label: I18n.t("图片"); hint: I18n.t("铺在窗口底部，页面上的卡片变为半透明。支持 PNG、JPG、WebP、GIF、BMP，30 MB 以内")
                NextboxButton { kind: "primary"; icon: "upload"; text: Theme.hasBackground ? I18n.t("更换图片") : I18n.t("选择图片"); onClicked: root.pickPicture() }
                NextboxButton { visible: Theme.hasBackground; text: I18n.t("移除"); onClicked: { Session.patch({ background: "" }); Api.clearBackground() } }
            }
            NextboxSettingRow {
                shown: Theme.hasBackground
                label: I18n.t("卡片的不透明度"); hint: I18n.t("越低越能看到图片，文字也越难读")
                NextboxSlider {
                    width: Theme.controlWidth; from: 30; to: 100; anchors.verticalCenter: parent.verticalCenter
                    value: Theme.glass
                    onMoved: v => Theme.glass = v
                    onReleased: v => Session.patch({ backgroundOpacity: v })
                }
                NextboxText { text: Theme.glass + "%"; width: 40; color: Theme.text3; font.family: Theme.mono; anchors.verticalCenter: parent.verticalCenter }
            }
            NextboxSettingRow {
                shown: Theme.hasBackground
                label: I18n.t("图片模糊"); last: true
                NextboxSegmented {
                    width: Theme.controlWidth
                    value: Session.settings.backgroundBlur || "light"
                    options: [{ value: "none", label: I18n.t("不模糊") }, { value: "light", label: I18n.t("轻度") }, { value: "strong", label: I18n.t("重度") }]
                    onChosen: v => Session.patch({ backgroundBlur: v === "light" ? "" : v })
                }
            }
        }
    }
    function pickPicture() {
        var files = AppInfo.pickFiles(I18n.t("选择背景图片"), I18n.t("图片") + " (*.png *.jpg *.jpeg *.webp *.gif *.bmp)|*.png;*.jpg;*.jpeg;*.webp;*.gif;*.bmp", false)
        if (files.length) Api.setBackgroundFrom(files[0]).then(name => Session.patch({ background: name }), Session.fail)
    }

    // how the node list shows its nodes ((3.1.1) these two were in 订阅与测试)
    NextboxCard {
        title: I18n.t("节点列表")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow {
                label: I18n.t("节点安全提示")
                hint: I18n.t("标记未加密、跳过证书验证的节点")
                NextboxSwitch { checked: !Session.settings.hideRisk; onToggled: on => Session.patch({ hideRisk: !on }) }
            }
            NextboxSettingRow {
                label: I18n.t("隐藏服务器地址"); last: true
                hint: I18n.t("节点列表和首页不显示地址，编辑节点时照常显示")
                KeySwitch { key: "hideServer" }
            }
        }
    }
}
