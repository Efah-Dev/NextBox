import QtQuick
import NextBox

// 分组代理 in the settings: the same groups as on the 节点 page, to make,
// change and remove them where the routing rules that use them are.
Column {
    spacing: 14
    Component.onCompleted: Session.loadPolicies()
    NextboxCard {
        title: I18n.t("分组代理")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            spacing: 12
            NextboxText {
                width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.3; color: Theme.text3; font.pixelSize: Theme.fsSmall
                text: I18n.t("用一组节点连接，自动或手动选择其中的节点") + I18n.t("。分流规则的去向也可以选分组代理：不同的网站走不同的一组节点。")
            }
            PolicyPanel { width: parent.width; height: Math.max(360, Math.min(620, 150 + Session.policies.length * 150)) }
        }
    }
}
