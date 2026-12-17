import QtQuick
import NextBox

// Ctrl+Shift+D: what the renderer and the process are doing, and switches
// for inspecting motion and layout. Not part of the normal interface.
Rectangle {
    id: root
    property string page
    property bool bounds: false
    property int trayMs: -1

    width: 248
    height: col.height + 20
    radius: 10
    color: Qt.rgba(16 / 255, 20 / 255, 30 / 255, 0.92)
    onVisibleChanged: AppInfo.setSampling(visible)
    Component.onCompleted: AppInfo.setSampling(visible)

    component Line: Item {
        property string label
        property string value
        property color ink: "#dfe7f3"
        width: 224; height: 19
        Text { text: parent.label; color: "#9fb0c8"; font.family: Theme.mono; font.pixelSize: 11; anchors.verticalCenter: parent.verticalCenter }
        Text { text: parent.value; color: parent.ink; font.family: Theme.mono; font.pixelSize: 11; anchors { right: parent.right; verticalCenter: parent.verticalCenter } }
    }
    component Toggle: Rectangle {
        property string label
        property bool on
        signal tapped()
        width: t.implicitWidth + 12; height: 20; radius: 4
        color: on ? "#f472b6" : "transparent"
        border.width: 1; border.color: on ? "#f472b6" : Qt.rgba(1, 1, 1, 0.25)
        Text { id: t; anchors.centerIn: parent; text: parent.label; color: parent.on ? "#fff" : "#dfe7f3"; font.family: Theme.font; font.pixelSize: 11 }
        TapHandler { onTapped: parent.tapped() }
    }

    Column {
        id: col
        x: 12; y: 10
        Line { label: "NextBox " + AppInfo.version; value: "Qt " + AppInfo.qtVersion; ink: "#f9a8d4" }
        Line { label: I18n.t("帧时间 p95 / 平均"); value: AppInfo.frameP95.toFixed(1) + " / " + AppInfo.frameAvg.toFixed(1) + " ms"; ink: AppInfo.frameP95 > 17 ? "#fbbf24" : "#4ade80" }
        Line { label: I18n.t("每秒帧数"); value: AppInfo.fps + " / " + Math.round(AppInfo.refreshHz) + " Hz" }
        Line { label: I18n.t("主屏 / 缩放"); value: Math.round(AppInfo.primaryHz) + " Hz / " + Screen.devicePixelRatio.toFixed(2) + "×" }
        Line { label: I18n.t("掉帧"); value: AppInfo.dropped + " / " + AppInfo.sampledFrames }
        Line { label: I18n.t("界面进程 私有 / 工作集"); value: AppInfo.privateMb.toFixed(0) + " / " + AppInfo.workingSetMb.toFixed(0) + " MB" }
        Line { label: I18n.t("首帧"); value: AppInfo.firstFrameMs + " ms" }
        Line { label: I18n.t("渲染"); value: AppInfo.graphicsApi }
        Line { label: I18n.t("文字"); value: AppInfo.textRendering }
        Line { label: I18n.t("当前页"); value: root.page }
        Line { label: I18n.t("内核"); value: AppInfo.mock ? I18n.t("模拟数据") : Core.connected ? I18n.t("已连接 ") + Core.version : I18n.t("未连接") }
        Line { visible: !AppInfo.mock; label: I18n.t("最近调用"); value: Core.lastCall ? Core.lastCall + " " + Core.lastCallMs + " ms" : "—" }
        Line { label: I18n.t("托盘菜单打开"); value: root.trayMs < 0 ? "—" : root.trayMs + " ms" }
        Item { width: 1; height: 6 }
        Row {
            spacing: 5
            Toggle { label: I18n.t("慢放 ×4"); on: Motion.scale > 1; onTapped: Motion.scale = Motion.scale > 1 ? 1 : 4 }
            Toggle { label: I18n.t("边框"); on: root.bounds; onTapped: root.bounds = !root.bounds }
            Toggle { label: I18n.t("深色"); on: Theme.dark; onTapped: Theme.dark = !Theme.dark }
            Toggle { label: I18n.t("双色"); on: Theme.duo; onTapped: Theme.duo = !Theme.duo }
        }
    }
}
