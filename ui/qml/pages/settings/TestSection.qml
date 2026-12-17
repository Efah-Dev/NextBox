import QtQuick
import NextBox

Column {
    spacing: 14
    NextboxCard {
        title: I18n.t("延迟测试")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow {
                label: I18n.t("测试方式"); hint: I18n.t("URL 测试经节点访问测试地址，结果接近真实使用；TCP 只测到服务器的握手")
                KeySelect { key: "testMode"; width: 130; options: [{ value: "url", label: I18n.t("URL 测试") }, { value: "tcp", label: I18n.t("TCP 握手") }] }
            }
            NextboxSettingRow { label: I18n.t("测试地址"); KeyField { key: "testUrl"; width: 300; mono: true } }
            NextboxSettingRow { label: I18n.t("超时（毫秒）"); KeyField { key: "testTimeout"; width: 96; mono: true; number: true; min: 500; max: 60000 } }
            NextboxSettingRow { label: I18n.t("同时测试的节点数"); KeyField { key: "testConcurrency"; width: 96; mono: true; number: true; min: 1; max: 64 } }
            NextboxSettingRow {
                label: I18n.t("节点地区")
                hint: Session.settings.countrySource === "server" ? I18n.t("依据服务器 IP（本地查询）") : I18n.t("依据落地 IP（URL 测试时检测）")
                NextboxSegmented { width: 200; value: Session.settings.countrySource === "server" ? "server" : "exit"; options: [{ value: "exit", label: I18n.t("落地 IP") }, { value: "server", label: I18n.t("服务器 IP") }]; onChosen: v => Session.patch({ countrySource: v, countryNoticeShown: true }) }
            }
            NextboxSettingRow {
                label: I18n.t("测延迟后的排序"); last: true
                hint: { var v = Session.settings.sortAfterTest; return v === "default" ? I18n.t("恢复订阅中的原始顺序") : v === "latency" ? I18n.t("按延迟从低到高排列") : v === "none" ? I18n.t("保持当前顺序") : I18n.t("尚未选择，首次测试时询问") }
                NextboxSegmented { noneOk: true; value: Session.settings.sortAfterTest || ""; options: [{ value: "default", label: I18n.t("默认顺序") }, { value: "latency", label: I18n.t("按延迟") }, { value: "none", label: I18n.t("当前顺序") }]; onChosen: v => Session.patch({ sortAfterTest: v }) }
            }
        }
    }
    NextboxCard {
        title: I18n.t("下载测速")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow { label: I18n.t("单个节点时长"); hint: I18n.t("每个节点下载到这个时间就停止，按下载期间的平均速度计") + " · " + I18n.t("1–60 秒，默认 10 秒"); KeyField { key: "speedTestSeconds"; width: 96; mono: true; number: true; zeroBlank: true; placeholder: "10"; min: 1; max: 60 } }
            NextboxSettingRow { label: I18n.t("单个节点流量上限"); hint: I18n.t("先到时长或流量上限的一方为准") + " · " + I18n.t("MB，默认 50"); KeyField { key: "speedTestMb"; width: 96; mono: true; number: true; zeroBlank: true; placeholder: "50"; min: 1; max: 1024 } }
            NextboxSettingRow { label: I18n.t("测速文件"); hint: I18n.t("留空使用 Cloudflare 的测速文件，大小按流量上限生成"); last: true; KeyField { key: "speedTestUrl"; width: 300; mono: true; placeholder: "https://speed.cloudflare.com/__down" } }
        }
    }
    NextboxCard {
        title: I18n.t("订阅")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow { label: I18n.t("自动更新订阅"); KeySwitch { key: "subAutoUpdate" } }
            NextboxSettingRow { label: I18n.t("更新间隔（小时）"); KeyField { key: "subUpdateHours"; width: 96; mono: true; number: true; min: 1; max: 720; enabled: !!Session.settings.subAutoUpdate } }
            NextboxSettingRow {
                label: I18n.t("下载方式"); hint: I18n.t("「自动」在已连接时先走代理，失败后改为直连")
                NextboxSelect { width: 130; value: Session.settings.subFetch || (Session.settings.subUpdateByProxy ? "proxy" : ""); onChosen: v => Session.patch({ subFetch: v, subUpdateByProxy: v === "proxy" }); options: [{ value: "", label: I18n.t("自动") }, { value: "direct", label: I18n.t("直连") }, { value: "proxy", label: I18n.t("走代理") }] }
            }
            NextboxSettingRow { label: "User-Agent"; hint: I18n.t("部分订阅按它决定返回的格式"); last: true; KeyField { key: "subUserAgent"; width: 300; mono: true } }
        }
    }
}
