import QtQuick
import NextBox

// 开机自启, checked against what Windows will really do: how NextBox is
// registered, what is wrong with it and the fix for it, and what happened
// the last time Windows started it (or should have).
Item {
    id: root
    property var status: null
    property bool fixing: false
    property int seq: 0
    readonly property bool on: !!Session.settings.autoStart
    readonly property bool open: on && !!status
    // the things the answer depends on: asked again a moment after they change
    readonly property string depends: String(on) + !!Session.settings.tunEnabled + Session.serviceReady

    function check() {
        if (AppInfo.mock) return
        var n = ++seq
        Api.getAutoStartStatus().then(function (s) { if (n === root.seq) root.status = s }, function () {})
    }
    function fix() {
        fixing = true
        Api.repairAutoStart().then(function (s) { root.fixing = false; root.status = s }, function (e) { root.fixing = false; Session.fail(e); root.check() })
    }
    Timer { id: later; interval: 900; onTriggered: root.check() }
    onDependsChanged: later.restart()
    onOnChanged: status = null
    Component.onCompleted: check()
    Connections { target: Application; function onStateChanged() { if (Application.state === Qt.ApplicationActive) root.check() } }

    readonly property var problem: {
        var s = status
        if (!s || s.ok) return null
        if (s.method === "service" && s.problem)
            return { title: I18n.t("NextBox 服务没有登记开机启动"), text: s.problem === "moved" ? I18n.tf("服务记录的是别的位置的程序：{0}", s.detail || "") : I18n.t("服务里没有当前账户的开机启动记录。"), fix: I18n.t("重新登记") }
        switch (s.problem) {
        case "missing": return { title: I18n.t("没有加入 Windows 启动项"), text: I18n.t("启动项被删除了（安全软件或优化工具常会这样做）。"), fix: I18n.t("重新添加") }
        case "moved": return { title: I18n.t("启动项指向别的位置"), text: I18n.tf("NextBox 被移动过，启动项还在启动旧位置的程序：{0}", s.detail || ""), fix: I18n.t("改为当前位置") }
        case "disabled": return { title: I18n.t("已被 Windows 禁用"), text: I18n.t("在任务管理器或“设置 → 应用 → 启动”里被关闭了，开机时会跳过 NextBox。"), fix: I18n.t("重新启用") }
        case "tun": return {
            title: I18n.t("开机后 TUN 模式无法启动"),
            text: Session.elevated
                ? I18n.t("TUN 模式需要管理员权限，普通启动项拿不到。改用计划任务以管理员身份启动即可；也可以在「TUN 模式」里安装 NextBox 服务，以后都不需要管理员身份。")
                : I18n.t("TUN 模式需要管理员权限，普通启动项拿不到。推荐在「TUN 模式」里安装 NextBox 服务（只授权一次）；或先“以管理员身份重启”，再点修复。"),
            fix: I18n.t("改用计划任务") }
        case "user": return { title: I18n.t("计划任务属于另一个账户"), text: I18n.tf("它只在 {0} 登录时运行，用现在这个账户登录时不会启动 NextBox。", s.detail || ""), fix: I18n.t("改为当前账户") }
        }
        return { title: I18n.t("未生效"), text: s.detail || "", fix: I18n.t("重新添加") }
    }
    readonly property string how: {
        if (!status) return ""
        if (status.method === "service") return I18n.t("登录 Windows 时由 NextBox 服务启动，不依赖启动项，任务管理器里也关不掉")
        if (status.method === "task") return I18n.t("通过计划任务以管理员身份启动")
        return I18n.t("通过注册表启动项启动")
    }
    readonly property string place: {
        if (!status) return ""
        if (status.location === "temp") return I18n.t("NextBox 在临时文件夹里运行（可能是直接从压缩包里打开的），重启后这个文件夹可能就没了。请先解压到一个固定的文件夹，再从那里打开 NextBox。")
        if (status.location === "removable") return I18n.t("NextBox 放在 U 盘或移动硬盘上，开机时没插上就无法启动。建议放到电脑自己的硬盘里。")
        return ""
    }
    function when(at) {
        var d = new Date(at * 1000), hm = Qt.formatTime(d, "HH:mm")
        var day = new Date(); day.setHours(0, 0, 0, 0)
        var that = new Date(d); that.setHours(0, 0, 0, 0)
        var diff = Math.round((day.getTime() - that.getTime()) / 86400000)
        if (diff === 0) return I18n.tf("今天 {0}", hm)
        if (diff === 1) return I18n.tf("昨天 {0}", hm)
        return Qt.formatDate(d, "MM-dd") + " " + hm
    }
    readonly property var last: {
        var r = status && status.records && status.records.length ? status.records[0] : null
        if (!r) return null
        var at = when(r.at)
        switch (r.result) {
        case "connected": return { at: at, tone: "good", text: I18n.t("已自动连接"), note: "" }
        case "failed": return { at: at, tone: "bad", text: I18n.t("自动连接失败"), note: r.detail || "" }
        case "locked": return { at: at, tone: "mid", text: I18n.t("等待输入启动密码"), note: I18n.t("输入密码后才会连接") }
        case "noNode": return { at: at, tone: "mid", text: I18n.t("没有自动连接"), note: I18n.t("还没有选择节点") }
        case "started": return { at: at, tone: "good", text: I18n.t("已启动"), note: r.detail || "" }
        case "missed": return { at: at, tone: "bad", text: I18n.t("没有启动"), note: I18n.t("可能被安全软件拦截了：在 360、火绒、电脑管家等软件的“启动项管理”里允许 NextBox") }
        }
        return { at: at, tone: "", text: r.result, note: "" }
    }
    function ink(tone) { return tone === "good" ? Theme.good : tone === "bad" ? Theme.bad : tone === "mid" ? Theme.mid : Theme.text2 }

    width: parent ? parent.width : 0
    property real reveal: open ? 1 : 0
    Behavior on reveal { NumberAnimation { duration: Motion.morph; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeDecel } }
    implicitHeight: (box.height + 12) * reveal
    visible: reveal > 0
    opacity: reveal
    clip: reveal < 1

    Rectangle {
        id: box
        width: parent.width
        height: col.height + 22
        radius: Theme.radiusSm
        color: Theme.fill
        Column {
            id: col
            x: 14; y: 11
            width: parent.width - 28
            spacing: 6
            Item {
                width: parent.width
                height: Math.max(head.height, fixes.height)
                Row {
                    id: head
                    anchors.verticalCenter: parent.verticalCenter
                    width: parent.width - fixes.width - 12
                    spacing: 8
                    Rectangle { width: 8; height: 8; radius: 4; anchors.verticalCenter: parent.verticalCenter; color: root.problem ? Theme.bad : Theme.good }
                    NextboxText {
                        width: parent.width - 16
                        font.weight: Theme.semiBold
                        wrapMode: Text.Wrap
                        text: root.problem ? root.problem.title : !root.status ? "" : root.status.method === "service" ? I18n.t("由 NextBox 服务启动") : I18n.t("已加入 Windows 启动项")
                    }
                }
                Row {
                    id: fixes
                    anchors { right: parent.right; verticalCenter: parent.verticalCenter }
                    spacing: 8
                    visible: !!root.problem
                    NextboxButton {
                        small: true
                        visible: !!root.problem && !!root.status && root.status.problem === "tun" && !Session.elevated
                        text: I18n.t("以管理员身份重启")
                        onClicked: Api.restartAsAdmin().catch(Session.fail)
                    }
                    NextboxButton { small: true; kind: "primary"; enabled: !root.fixing; text: root.fixing ? I18n.t("正在修复…") : root.problem ? root.problem.fix : ""; onClicked: root.fix() }
                }
            }
            NextboxText { width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; color: Theme.text3; font.pixelSize: Theme.fsFaint; text: root.problem ? root.problem.text : root.how; visible: text !== "" }
            NextboxText { width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; color: Theme.mid; font.pixelSize: Theme.fsFaint; text: root.place; visible: text !== "" }
            Row {
                visible: !!root.last
                width: parent.width
                spacing: 8
                NextboxText { text: I18n.t("上次开机"); color: Theme.text3; font.pixelSize: Theme.fsFaint }
                NextboxText { text: root.last ? root.last.at : ""; color: Theme.text2; font.pixelSize: Theme.fsFaint; font.family: Theme.mono }
                NextboxText { text: root.last ? root.last.text : ""; color: root.ink(root.last ? root.last.tone : ""); font.pixelSize: Theme.fsFaint; font.weight: Theme.semiBold }
                NextboxText { width: Math.max(0, parent.width - x); text: root.last ? root.last.note : ""; color: Theme.text3; font.pixelSize: Theme.fsFaint; elide: Text.ElideRight }
            }
        }
    }
}
