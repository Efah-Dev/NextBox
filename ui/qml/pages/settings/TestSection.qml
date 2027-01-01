import QtQuick
import NextBox

Column {
    id: testRoot
    spacing: 14
    property bool customUrl: false
    property bool advanced: false
    property bool advancedSub: false
    function unfold() { advanced = true; advancedSub = true }
    readonly property var urls: [{ value: "https://www.gstatic.com/generate_204", label: I18n.t("gstatic（推荐）") }, { value: "https://www.google.com/generate_204", label: "Google" }, { value: "https://cp.cloudflare.com/generate_204", label: "Cloudflare" }]
    readonly property var updateHours: [{ value: 1, label: I18n.tf("每 {0} 小时", 1) }, { value: 6, label: I18n.tf("每 {0} 小时", 6) }, { value: 12, label: I18n.tf("每 {0} 小时", 12) }, { value: 24, label: I18n.t("每天") }, { value: 72, label: I18n.tf("每 {0} 天", 3) }, { value: 168, label: I18n.tf("每 {0} 天", 7) }]
    NextboxCard {
        title: I18n.t("延迟测试")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow {
                label: I18n.t("测试方式"); hint: I18n.t("URL 测试经节点访问测试地址，结果接近真实使用；TCP 只测到服务器的握手")
                KeySelect { key: "testMode"; width: Theme.controlWidth; options: [{ value: "url", label: I18n.t("URL 测试") }, { value: "tcp", label: I18n.t("TCP 握手") }] }
            }
            NextboxSettingRow {
                label: I18n.t("测试地址"); hint: I18n.t("经 Cloudflare 中转的节点（Workers、优选 IP）打不开 Cloudflare 自己的网站，用这个地址会全部超时")
                NextboxSelect {
                    width: Theme.controlWidth
                    value: testRoot.customUrl || !testRoot.urls.some(u => u.value === Session.settings.testUrl) ? "custom" : Session.settings.testUrl
                    options: testRoot.urls.concat([{ value: "custom", label: I18n.t("自定义") }])
                    onChosen: v => { testRoot.customUrl = v === "custom"; if (v !== "custom") Session.patch({ testUrl: v }) }
                }
            }
            NextboxSettingRow {
                shown: testRoot.customUrl || (!!Session.settings.testUrl && !testRoot.urls.some(u => u.value === Session.settings.testUrl))
                label: I18n.t("或输入自定义地址")
                KeyField { key: "testUrl"; width: 300; mono: true }
            }
            NextboxSettingRow {
                label: I18n.t("节点地区")
                hint: Session.settings.countrySource === "server" ? I18n.t("依据服务器 IP（本地查询）") : I18n.t("依据落地 IP（URL 测试时检测）")
                NextboxSegmented { width: Theme.controlWidth; value: Session.settings.countrySource === "server" ? "server" : "exit"; options: [{ value: "exit", label: I18n.t("落地 IP") }, { value: "server", label: I18n.t("服务器 IP") }]; onChosen: v => Session.patch({ countrySource: v, countryNoticeShown: true }) }
            }
            NextboxSettingRow {
                label: I18n.t("测延迟后的排序")
                hint: { var v = Session.settings.sortAfterTest; return (v === "default" ? I18n.t("恢复订阅中的原始顺序") : v === "latency" ? I18n.t("按延迟从低到高排列") : v === "none" ? I18n.t("保持当前顺序") : I18n.t("尚未选择，首次测试时询问")) + I18n.t("；已排序的分组保持原排序") }
                NextboxSegmented { noneOk: true; value: Session.settings.sortAfterTest || ""; options: [{ value: "default", label: I18n.t("默认顺序", "seg") }, { value: "latency", label: I18n.t("按延迟") }, { value: "none", label: I18n.t("当前顺序", "seg") }]; onChosen: v => Session.patch({ sortAfterTest: v }) }
            }
            NextboxSettingRow {
                label: I18n.t("节点安全提示")
                hint: I18n.t("标记未加密、跳过证书验证的节点")
                NextboxSwitch { checked: !Session.settings.hideRisk; onToggled: on => Session.patch({ hideRisk: !on }) }
            }
            NextboxSettingRow {
                label: I18n.t("隐藏服务器地址")
                hint: I18n.t("节点列表和首页不显示地址，编辑节点时照常显示")
                KeySwitch { key: "hideServer" }
            }
            // what few people change is folded away; a search for one of these opens it (unfold)
            NextboxSettingRow {
                label: I18n.t("高级"); hint: I18n.t("超时、同时测试的节点数"); last: !testRoot.advanced
                NextboxButton { kind: "ghost"; small: true; text: testRoot.advanced ? I18n.t("收起") : I18n.t("展开"); Accessible.name: I18n.t("高级"); onClicked: testRoot.advanced = !testRoot.advanced }
            }
            NextboxSettingRow { shown: testRoot.advanced; label: I18n.t("超时"); KeyField { suffix: I18n.t("毫秒"); key: "testTimeout"; width: Theme.controlWidth; mono: true; number: true; min: 500; max: 60000 } }
            NextboxSettingRow { shown: testRoot.advanced; last: true; label: I18n.t("同时测试的节点数"); KeyField { key: "testConcurrency"; width: Theme.controlWidth; mono: true; number: true; min: 1; max: 64 } }
        }
    }
    NextboxCard {
        title: I18n.t("下载测速")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow { label: I18n.t("单个节点时长"); hint: I18n.t("每个节点下载到这个时间就停止，按下载期间的平均速度计") + " · " + I18n.t("1–60 秒，默认 10 秒"); KeyField { suffix: I18n.t("秒"); key: "speedTestSeconds"; width: Theme.controlWidth; mono: true; number: true; zeroBlank: true; placeholder: "10"; min: 1; max: 60 } }
            NextboxSettingRow { label: I18n.t("单个节点流量上限"); hint: I18n.t("先到时长或流量上限的一方为准") + " · " + I18n.t("MB，默认 100"); KeyField { suffix: "MB"; key: "speedTestMb"; width: Theme.controlWidth; mono: true; number: true; zeroBlank: true; placeholder: "50"; min: 1; max: 1024 } }
            NextboxSettingRow {
                label: I18n.t("测速文件"); hint: I18n.t("节点对一个地址限速时，换另一个"); last: true
                Row {
                    spacing: 8
                    // (3.1.1) two files to choose from, each the other's fallback; or an address of one's own
                    NextboxSelect {
                        id: speedFile
                        readonly property string second: "https://cachefly.cachefly.net/100mb.test"
                        readonly property string now: Session.settings.speedTestUrl || ""
                        property bool typing: false
                        width: value === "own" ? 110 : Theme.controlWidth
                        value: typing || (now !== "" && now !== second) ? "own" : now
                        options: [{ value: "", label: "Cloudflare" }, { value: second, label: "CacheFly" }, { value: "own", label: I18n.t("自己填") }]
                        onChosen: v => { if (v === "own") { typing = true; return } typing = false; Session.patch({ speedTestUrl: v }) }
                    }
                    KeyField { visible: speedFile.value === "own"; key: "speedTestUrl"; width: 250; mono: true; placeholder: "https://…" }
                }
            }
        }
    }
    NextboxCard {
        title: I18n.t("出口 IP")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow {
                label: I18n.t("查哪一种地址"); hint: I18n.t("节点列表里「查出口 IP」问的地址"); last: true
                KeySelect { key: "exitFamily"; width: Theme.controlWidth; options: [{ value: "", label: I18n.t("自动") }, { value: "4", label: I18n.t("只查 IPv4") }, { value: "6", label: I18n.t("只查 IPv6") }] }
            }
        }
    }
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
                    options: testRoot.updateHours.concat(testRoot.updateHours.some(h => h.value === (Session.settings.subUpdateHours || 24)) ? [] : [{ value: Session.settings.subUpdateHours, label: I18n.tf("每 {0} 小时", Session.settings.subUpdateHours) }])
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
