import QtQuick
import NextBox

Column {
    spacing: 14
    // for the probes: the block under 开机自启, open
    function probe(what) { if (what === "autostart") Session.patch({ autoStart: true }) }
    NextboxCard {
        title: I18n.t("启动")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow { label: I18n.t("开机自启"); hint: I18n.t("登录 Windows 后自动启动 NextBox"); last: !!Session.settings.autoStart; KeySwitch { key: "autoStart" } }
            AutoStartRow {}
            NextboxSettingRow {
                sub: true; shown: !!Session.settings.autoStart
                label: I18n.t("启动后"); hint: I18n.t("由 Windows 启动时窗口怎么出现")
                NextboxSegmented {
                    width: Theme.controlWidth
                    value: Session.settings.autoStartShow ? "show" : "tray"
                    options: [{ value: "tray", label: I18n.t("留在托盘") }, { value: "show", label: I18n.t("显示窗口") }]
                    onChosen: v => Session.patch({ autoStartShow: v === "show" })
                }
            }
            NextboxSettingRow { sub: true; shown: !!Session.settings.autoStart; label: I18n.t("启动后自动连接"); hint: I18n.t("由 Windows 启动时直接连接上次的节点"); KeySwitch { key: "autoStartConnect"; enabled: !!Session.settings.autoStart } }
            NextboxSettingRow { label: I18n.t("打开时自动连接"); hint: I18n.t("手动打开 NextBox 时连接上次的节点"); last: true; KeySwitch { key: "connectOnStart" } }
        }
    }
    NextboxCard {
        title: I18n.t("语言")
        width: parent.width; height: implicitHeight
        NextboxSettingRow {
            label: I18n.t("界面语言"); hint: I18n.t("内核给出的提示和错误信息也使用这种语言"); last: true
            KeySelect { key: "language"; options: [{ value: "zh-CN", label: I18n.t("简体中文") }, { value: "zh-TW", label: I18n.t("繁體中文") }, { value: "en", label: "English" }] }
        }
    }
    NextboxCard {
        title: I18n.t("窗口与更新")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow { label: I18n.t("关闭窗口时留在托盘"); hint: I18n.t("关闭后连接保持，从托盘图标重新打开"); KeySwitch { key: "closeToTray" } }
            NextboxSettingRow {
                label: I18n.t("检查更新"); hint: I18n.t("每天向 GitHub 查询一次新版本"); last: true
                KeySelect { key: "updateMode"; options: [{ value: "", label: I18n.t("自动检查") }, { value: "off", label: I18n.t("不检查") }] }
            }
        }
    }
}
