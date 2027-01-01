import QtQuick
import NextBox

// 订阅: when and how subscriptions are downloaded, and what an update does
// with what it brings. (3.1.1: a section of its own, out of 订阅与测试.)
Column {
    id: subRoot
    spacing: 14
    readonly property var updateHours: [{ value: 1, label: I18n.tf("每 {0} 小时", 1) }, { value: 6, label: I18n.tf("每 {0} 小时", 6) }, { value: 12, label: I18n.tf("每 {0} 小时", 12) }, { value: 24, label: I18n.t("每天") }, { value: 72, label: I18n.tf("每 {0} 天", 3) }, { value: 168, label: I18n.tf("每 {0} 天", 7) }]
    NextboxCard {
        title: I18n.t("订阅")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow {
                label: I18n.t("自动更新订阅"); hint: I18n.t("NextBox 运行期间在后台更新")
                NextboxSelect {
                    id: hoursSelect
                    // (it fades in and out with the switch: a NextboxPressable eases its opacity)
                    opacity: Session.settings.subAutoUpdate ? 1 : 0
                    visible: opacity > 0
                    width: Theme.controlWidth
                    value: Session.settings.subUpdateHours || 24
                    options: subRoot.updateHours.concat(subRoot.updateHours.some(h => h.value === (Session.settings.subUpdateHours || 24)) ? [] : [{ value: Session.settings.subUpdateHours, label: I18n.tf("每 {0} 小时", Session.settings.subUpdateHours) }])
                    onChosen: v => Session.patch({ subUpdateHours: v })
                }
                KeySwitch { key: "subAutoUpdate"; anchors.verticalCenter: parent.verticalCenter }
            }
            // (these two were folded away under 高级 once: the User-Agent is asked for often enough to be in sight)
            NextboxSettingRow {
                label: I18n.t("下载方式"); hint: I18n.t("「自动」在已连接时先走代理，失败后改为直连")
                NextboxSelect { width: Theme.controlWidth; value: Session.settings.subFetch || (Session.settings.subUpdateByProxy ? "proxy" : ""); onChosen: v => Session.patch({ subFetch: v, subUpdateByProxy: v === "proxy" }); options: [{ value: "", label: I18n.t("自动") }, { value: "direct", label: I18n.t("直连") }, { value: "proxy", label: I18n.t("走代理") }] }
            }
            NextboxSettingRow {
                label: I18n.t("更新订阅时去掉重复节点"); hint: I18n.t("协议和连接参数完全相同的只留第一个，名称不同也算重复")
                NextboxSwitch { checked: !Session.settings.keepDuplicates; Accessible.name: I18n.t("更新订阅时去掉重复节点"); onToggled: on => Session.patch({ keepDuplicates: !on }) }
            }
            NextboxSettingRow { label: I18n.t("订阅 User-Agent"); hint: I18n.t("部分订阅按它决定返回的格式") + " · " + I18n.t("留空恢复默认；单个订阅可在订阅设置里另填"); last: true; KeyField { key: "subUserAgent"; width: 300; mono: true } }
        }
    }
}
