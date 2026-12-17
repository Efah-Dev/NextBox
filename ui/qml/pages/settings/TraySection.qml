import QtQuick
import NextBox

// 托盘菜单: which parts the menu shows. Without a choice, all of them.
Column {
    id: root
    spacing: 14
    readonly property var parts: [
        { id: "quick", label: I18n.t("系统代理与 TUN 开关"), hint: "" },
        { id: "mode", label: I18n.t("路由模式"), hint: "" },
        { id: "speed", label: I18n.t("实时速度"), hint: I18n.t("连接时显示") },
        { id: "traffic", label: I18n.t("本次连接流量"), hint: I18n.t("连接时显示") },
        { id: "nodes", label: I18n.t("订阅与节点"), hint: I18n.t("每个分组一行，点开后选择节点") },
        { id: "policies", label: I18n.t("分组代理"), hint: I18n.t("选择用哪个分组代理连接") },
        { id: "latency", label: I18n.t("显示延迟"), hint: "" },
        { id: "restart", label: I18n.t("重启 NextBox"), hint: I18n.t("连接没有断开时，重启后自动重新连接") }
    ]
    function shown(id) { return Session.trayShows(id) }
    function set(id, on) {
        var list = parts.map(p => p.id).filter(p => p === id ? on : shown(p))
        Session.patch({ trayItems: list })
    }

    function groupShown(id) { return (Session.settings.trayHiddenGroups || []).indexOf(id) < 0 }
    function showGroup(id, on) {
        var hide = (Session.settings.trayHiddenGroups || []).filter(g => g !== id && Session.groupList.some(x => x.id === g))
        if (!on) hide.push(id)
        Session.patch({ trayHiddenGroups: hide })
    }
    NextboxCard {
        title: I18n.t("托盘菜单显示的内容")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow { label: I18n.t("连接状态与开关"); hint: I18n.t("始终显示"); NextboxSwitch { checked: true; enabled: false } }
            Repeater {
                model: root.parts
                NextboxSettingRow {
                    required property var modelData
                    required property int index
                    label: modelData.label
                    hint: modelData.hint
                    last: index === root.parts.length - 1
                    NextboxSwitch { checked: root.shown(modelData.id); Accessible.name: modelData.label; onToggled: on => root.set(modelData.id, on) }
                }
            }
        }
    }
    NextboxCard {
        title: I18n.t("托盘菜单显示的分组")
        visible: Session.groupList.length > 1
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxText { width: parent.width; bottomPadding: 4; text: I18n.t("不勾的分组不出现在托盘菜单里"); color: Theme.text3; font.pixelSize: Theme.fsFaint }
            Repeater {
                model: Session.groupList
                NextboxSettingRow {
                    required property var modelData
                    required property int index
                    label: Session.groupName(modelData)
                    hint: modelData.url ? I18n.t("订阅") : ""
                    last: index === Session.groupList.length - 1
                    NextboxSwitch { checked: root.groupShown(modelData.id); Accessible.name: Session.groupName(modelData); onToggled: on => root.showGroup(modelData.id, on) }
                }
            }
        }
    }
}
