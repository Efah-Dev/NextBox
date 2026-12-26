import QtQuick
import NextBox

// 隐私说明: what NextBox keeps, where it connects by itself, what stays on the
// computer. Shown once, the first time this version starts (Main.qml), and
// from 设置 → 关于 whenever asked for. It tells, it does not ask: one button,
// and closing it any other way (Esc, the cross) means the same.
//
// Short on purpose (3.0.6): one plain sentence a point. A sentence that
// begins with what it is about (检查更新：…) has that part in bold.
NextboxDialog {
    id: root
    width: 640
    title: I18n.t("隐私说明")
    confirmText: I18n.t("我知道了")
    cancelText: ""
    onConfirmed: close()
    // (the keys are its own while it is open: Esc closes a popup that has the focus)
    focus: true
    footLeft: NextboxText {
        anchors.verticalCenter: parent ? parent.verticalCenter : undefined
        text: I18n.t("可在「设置 → 关于」再次查看")
        color: Theme.text3; font.pixelSize: Theme.fsSmall
    }

    readonly property var sections: [
        { icon: "folder", title: I18n.t("你的数据"), lines: [
            { text: I18n.t("节点、订阅和设置只保存在这台电脑上。") },
            { text: I18n.t("NextBox 没有账号，没有服务器，不收集任何数据。") },
            { text: I18n.t("没有统计和广告。崩溃报告和诊断包不会自动发送。") },
            { text: I18n.t("备份和局域网分享只在你操作时进行。") },
            { text: I18n.t("只在你导入时读取剪贴板。") }] },
        { icon: "nodes", title: I18n.t("会联网的地方"), lines: [
            { lead: I18n.t("检查更新："), text: I18n.t("每天向 GitHub 查询一次，可以关闭。") },
            { lead: I18n.t("更新订阅："), text: I18n.t("访问你添加的订阅地址。") },
            { lead: I18n.t("测速和落地检测："), text: I18n.t("通过节点访问 Google、Cloudflare、ipinfo.io 和 ip.sb。") },
            { lead: I18n.t("解锁检测："), text: I18n.t("访问 Netflix、ChatGPT 等网站，只在你点的时候。") },
            { lead: I18n.t("规则数据："), text: I18n.t("从 jsDelivr 或 GitHub 下载。") },
            { lead: I18n.t("DNS："), text: I18n.t("默认用阿里、Cloudflare 和 Google，可以改。") },
            { lead: I18n.t("断流检测："), text: I18n.t("直连访问一次华为、vivo 或苹果的检测地址，可以关闭。") },
            { lead: I18n.t("WARP："), text: I18n.t("添加 WARP 节点时向 Cloudflare 注册一个设备。") }] },
        { icon: "backup", title: I18n.t("留在这台电脑上的"), lines: [
            { text: I18n.t("日志默认不保存。打开「记录日志到文件」后保留 7 天，里面有访问过的域名。") },
            { text: I18n.t("内核缓存里有访问过的域名。") },
            { text: I18n.t("断流记录最多 20 条，保留 7 天。") },
            { text: I18n.t("每天一份自动备份，可以关闭。") }] },
        { icon: "link", title: I18n.t("节点服务商"), lines: [
            { text: I18n.t("流量经过你添加的节点，服务商能看到什么由他们决定。") }] }
    ]

    // One sentence, or several that belong together. With a part in bold at its
    // beginning: that part is a text of its own lying over the beginning of the
    // first line, and the sentence starts after as many (unbreakable) spaces as
    // it is wide. (Bold inside one text is not to be had: the weight is an axis
    // of the font set for the text as a whole, see NextboxText.)
    component Lines: Item {
        id: para
        property string lead
        property string text
        readonly property int skip: lead === "" ? 0 : Math.ceil((head.implicitWidth + 1) / Math.max(1, tenSpaces.implicitWidth / 10))
        implicitHeight: body.implicitHeight
        height: implicitHeight
        NextboxText { id: tenSpaces; visible: false; text: "\u00a0\u00a0\u00a0\u00a0\u00a0\u00a0\u00a0\u00a0\u00a0\u00a0" }
        NextboxText {
            id: body
            width: parent.width
            wrapMode: Text.Wrap; lineHeight: 1.4
            color: Theme.text2
            text: "\u00a0".repeat(para.skip) + para.text
            Accessible.name: para.lead + para.text
        }
        NextboxText { id: head; visible: para.lead !== ""; text: para.lead; lineHeight: 1.4; color: Theme.text; font.weight: Font.Bold; Accessible.ignored: true }
    }

    Repeater {
        model: root.sections
        Item {
            id: section
            required property var modelData
            required property int index
            width: parent.width
            height: sectionBody.y + sectionBody.height + (index < root.sections.length - 1 ? 6 : 2)
            Rectangle {
                id: tile
                y: 4; width: 28; height: 28; radius: 8
                color: Theme.accentSoft
                NextboxIcon { anchors.centerIn: parent; name: section.modelData.icon; size: 16; color: Theme.accent }
            }
            NextboxText {
                anchors { left: tile.right; leftMargin: 12; right: parent.right; verticalCenter: tile.verticalCenter }
                text: section.modelData.title
                font.pixelSize: Theme.fsTitle; font.weight: Font.Bold
            }
            Column {
                id: sectionBody
                x: 40; y: 40
                width: parent.width - 40
                spacing: 6
                Repeater {
                    model: section.modelData.lines
                    Lines {
                        required property var modelData
                        width: sectionBody.width
                        lead: modelData.lead || ""
                        text: modelData.text
                    }
                }
            }
        }
    }
}
