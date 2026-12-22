import QtQuick
import NextBox

// 隐私说明: what NextBox keeps, what it connects to by itself, what it does
// not do, what stays on the computer. Shown once, the first time this version
// starts (Main.qml), and from 设置 → 关于 whenever asked for. It tells, it
// does not ask: one button, and closing it any other way (Esc, the cross)
// means the same.
//
// The text is the one agreed for both NextBox programs; here the sentences
// that are true of Windows. A sentence that begins with what it is about
// (检查更新：…) has that part in bold.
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
        text: I18n.t("以后可以在「设置 → 关于 → 隐私说明」里再看")
        color: Theme.text3; font.pixelSize: Theme.fsSmall
    }

    readonly property var sections: [
        { icon: "folder", title: I18n.t("你的数据放在哪"), lines: [
            { text: I18n.t("节点、订阅、规则和设置只保存在这台电脑上，在程序文件夹的 config 里。NextBox 没有账号，项目也没有自己的服务器。") },
            { text: I18n.t("只有你自己操作时它们才会离开设备：导出备份、WebDAV 备份、局域网分享。") },
            { text: I18n.t("备份设了密码才会加密。WebDAV 上的备份文件名里带有设备名。") },
            { text: I18n.t("可以在「设置 → 备份与安全」里给节点和订阅加密。") }] },
        { icon: "nodes", title: I18n.t("NextBox 自己会联网做什么"), lines: [
            { lead: I18n.t("检查更新："), text: I18n.t("每天向 GitHub 查询一次新版本，请求里只有程序名。可以关闭；下载和安装都要你同意。") },
            { lead: I18n.t("更新订阅："), text: I18n.t("访问你添加的订阅地址，只发送 User-Agent。机场能看到你的 IP（已连接时是节点的出口 IP）和访问时间。自动更新可以关闭。") },
            { lead: I18n.t("落地检测："), text: I18n.t("连接后通过正在用的节点访问 Cloudflare、ipinfo.io 和 ip.sb，查询出口 IP、地区和运营商。它们看到的是节点的出口 IP。") },
            { lead: I18n.t("测延迟、测速、解锁检测："), text: I18n.t("通过被测的节点访问测试地址（Google、Cloudflare）以及 Netflix、ChatGPT 等网站。解锁检测只在你点的时候进行。") },
            { lead: I18n.t("规则数据："), text: I18n.t("需要时从 jsDelivr 或 GitHub 下载规则集和 IP 库。") },
            { lead: I18n.t("DNS："), text: I18n.t("默认直连 DNS 是阿里（223.5.5.5），远程 DNS 是 Cloudflare（1.1.1.1），备用是 Google（8.8.8.8），都可以改。直连 DNS 的服务商能看到你的 IP 和查询的域名。") },
            { lead: I18n.t("断流检测："), text: I18n.t("判定断流时，会不经过节点、直接访问一次华为、vivo 或苹果的联网检测地址，确认本机网络是否正常。可以关闭。") },
            { lead: I18n.t("WARP："), text: I18n.t("只有你添加 WARP 节点时，才向 Cloudflare 注册一个新设备，用的是随机生成的密钥，不含这台设备的信息。") },
            { lead: I18n.t("局域网分享："), text: I18n.t("只在同一个网络里进行，不经过任何服务器。分享的那几分钟里，同一网络的设备能看到这台设备的名称。") }] },
        { icon: "shield", title: I18n.t("NextBox 不做什么"), lines: [
            { text: I18n.t("不收集、不上传你的浏览记录、节点、订阅或任何统计数据。程序里没有统计、广告和崩溃上报组件。") },
            { text: I18n.t("崩溃报告、问题报告和诊断包都不会自动发送：它们在本机生成并打码，是否发给别人由你决定。") },
            { text: I18n.t("只在你按下「从剪贴板导入」或粘贴时读取剪贴板。") }] },
        { icon: "backup", title: I18n.t("这台设备上会留下什么"), lines: [
            { text: I18n.t("日志默认只在内存里，退出就没有了。打开「记录日志到文件」后会存到本机，里面有访问过的域名，默认保留 7 天。") },
            { text: I18n.t("内核的缓存文件里有访问过的域名和它们的临时地址的对应关系（FakeIP 需要）。") },
            { text: I18n.t("断流记录保留最近 20 条、最多 7 天，只在本机。") },
            { text: I18n.t("每天在本机留一份自动备份（保留 7 份），可以关闭。") }] },
        { icon: "link", title: I18n.t("你的节点服务商"), lines: [
            { text: I18n.t("你的流量经过你自己添加的节点。节点的服务商能看到什么、记录什么，由他们决定，NextBox 管不到。") }] }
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

    NextboxText {
        width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.4; color: Theme.text2
        text: I18n.t("NextBox 是一个开源的本地工具。下面是它实际会做的事，没有省略。")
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
