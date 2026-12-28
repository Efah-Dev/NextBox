import QtQuick
import NextBox
import "../Format.js" as Format

// 分流去向: how much of this connection's traffic went through the proxy, and
// the routing steps that carried the most. Two blocks: the share (a figure, a
// bar split in two, the two amounts under their ends) and the steps (one line
// each: the step, where it sent the traffic, how much). Only whole rows show.
NextboxCard {
    id: root
    glass: true
    title: I18n.t("分流去向", "title")
    signal openRules()
    actions: NextboxText { text: I18n.t("本次连接"); color: Theme.text3; font.pixelSize: Theme.fsSmall }

    readonly property real h: bodyHeight
    readonly property real gap: Math.max(10, Math.min(20, h * 0.06))
    readonly property real stepH: Math.max(28, Math.min(36, Window.height * 0.036))
    readonly property real total: Session.running ? Session.routeProxy + Session.routeDirect : 0
    readonly property real share: total ? Session.routeProxy / total : 0
    readonly property var steps: Session.running ? Session.steps : []
    readonly property bool showSteps: h > 118
    // the figure grows with the card, so that a tall one is not half empty
    readonly property real figure: Math.max(20, Math.min(34, h * 0.13))
    readonly property real barH: Math.max(8, Math.min(12, h * 0.045))
    // the two amounts stand beside the figure where there is room, under the bar where there is not
    readonly property bool wide: body.width >= 330
    readonly property real topH: figure + 6 + barH + (wide ? 0 : 6 + 16)
    readonly property int fit: Math.max(1, Math.floor((h - topH - gap - 9 + 2) / (stepH + 2)))
    readonly property color directColor: Theme.mix(Theme.good, Theme.cardSolid, 0.78)

    // one of the two amounts: a mark in its colour, its name, how much
    component Amount: Row {
        property string label
        property color tint
        property real bytes
        spacing: 6
        Rectangle { width: 8; height: 8; radius: 2.5; color: root.total ? parent.tint : Theme.fade(Theme.text3, 0.4); anchors.verticalCenter: parent.verticalCenter }
        NextboxText { text: parent.label; color: Theme.text2; font.pixelSize: Theme.fsSmall; anchors.verticalCenter: parent.verticalCenter }
        NextboxText {
            text: root.total ? Format.bytes(parent.bytes) : "—"
            font.family: Theme.mono; font.pixelSize: Theme.fsSmall; font.weight: Font.Bold; tabular: true
            color: root.total ? Theme.text : Theme.text3
            anchors.verticalCenter: parent.verticalCenter
        }
    }

    Column {
        width: parent.width
        anchors.verticalCenter: parent.verticalCenter
        spacing: root.gap

        // ---- the share
        Column {
            width: parent.width
            spacing: 6
            Item {
                width: parent.width
                height: root.figure
                Row {
                    anchors.bottom: parent.bottom
                    spacing: 7
                    NextboxText {
                        id: pct
                        text: root.total ? Math.round(root.share * 100) + "%" : "—"
                        color: root.total ? Theme.text : Theme.text3
                        font.pixelSize: root.figure * 0.92; font.weight: Font.Bold
                        tabular: true
                    }
                    NextboxText { anchors.baseline: pct.baseline; text: I18n.t("走代理"); color: Theme.text3; font.pixelSize: Theme.fsSmall }
                }
                Row {
                    visible: root.wide
                    anchors { right: parent.right; bottom: parent.bottom; bottomMargin: 2 }
                    spacing: 16
                    Amount { label: I18n.t("代理"); tint: Theme.accent; bytes: Session.routeProxy }
                    Amount { label: I18n.t("直连"); tint: root.directColor; bytes: Session.routeDirect }
                }
            }
            // the bar: the proxy's part from the left, the direct part from the right
            Item {
                id: bar
                width: parent.width
                height: root.barH
                property real shown: root.share
                Behavior on shown { NumberAnimation { duration: Motion.slow; easing.type: Easing.BezierSpline; easing.bezierCurve: Motion.easeOut } }
                Rectangle { anchors.fill: parent; radius: height / 2; color: Theme.fade(Theme.text, Theme.dark ? 0.08 : 0.06) }
                Rectangle {
                    visible: root.total > 0 && bar.shown > 0.004
                    width: Math.max(height, (parent.width - 3) * bar.shown)
                    height: parent.height; radius: height / 2
                    color: Theme.accent
                }
                Rectangle {
                    visible: root.total > 0 && bar.shown < 0.996
                    anchors.right: parent.right
                    width: Math.max(height, (parent.width - 3) * (1 - bar.shown))
                    height: parent.height; radius: height / 2
                    color: root.directColor
                }
            }
            Item {
                visible: !root.wide
                width: parent.width
                height: 16
                Amount { label: I18n.t("代理"); tint: Theme.accent; bytes: Session.routeProxy }
                Amount { anchors.right: parent.right; label: I18n.t("直连"); tint: root.directColor; bytes: Session.routeDirect }
            }
        }

        // ---- the steps
        Column {
            visible: root.showSteps
            width: parent.width
            Rectangle { width: parent.width; height: 1; color: Theme.line }
            Item { width: 1; height: 8 }
            Column {
                width: parent.width
                spacing: 2
                Repeater {
                    model: root.steps.slice(0, root.fit)
                    NextboxPressable {
                        id: step
                        required property var modelData
                        width: parent.width
                        height: root.stepH
                        pressScale: 0.99
                        Accessible.name: modelData.step
                        onClicked: root.openRules()
                        Rectangle { anchors.fill: parent; radius: Theme.radiusSm; color: Theme.fade(Theme.text, step.hovered ? (Theme.dark ? 0.07 : 0.045) : 0); Behavior on color { ColorAnimation { duration: Motion.fast } } }
                        // the step, with what kind it is in small before it
                        NextboxText {
                            id: kind
                            x: 6
                            visible: !!step.modelData.tag
                            anchors.verticalCenter: parent.verticalCenter
                            text: step.modelData.tag || ""
                            color: Theme.text3
                            font.pixelSize: Theme.fsFaint; font.weight: Theme.semiBold
                        }
                        NextboxText {
                            anchors { left: kind.visible ? kind.right : parent.left; leftMargin: kind.visible ? 7 : 6; right: to.left; rightMargin: 10; verticalCenter: parent.verticalCenter }
                            text: step.modelData.step
                            font.pixelSize: Theme.fsSmall
                        }
                        // where it sent the traffic: a column of its own, so the amounts line up
                        Row {
                            id: to
                            anchors { right: amount.left; rightMargin: 10; verticalCenter: parent.verticalCenter }
                            spacing: 5
                            NextboxFlag { visible: !step.modelData.direct && !!step.modelData.code; code: step.modelData.code || ""; size: 13; anchors.verticalCenter: parent.verticalCenter }
                            NextboxText {
                                text: step.modelData.exit
                                width: Math.min(implicitWidth, step.width * 0.38)
                                color: step.modelData.direct ? Theme.good : Theme.accent
                                font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold
                                anchors.verticalCenter: parent.verticalCenter
                            }
                        }
                        NextboxText {
                            id: amount
                            anchors { right: parent.right; rightMargin: 6; verticalCenter: parent.verticalCenter }
                            width: 62
                            horizontalAlignment: Text.AlignRight
                            text: Format.bytes(step.modelData.bytes)
                            color: Theme.text2
                            font.family: Theme.mono; font.pixelSize: Theme.fsSmall; font.weight: Theme.semiBold; tabular: true
                        }
                    }
                }
                // nothing to list yet
                Item {
                    visible: !root.steps.length
                    width: parent.width
                    height: 32
                    NextboxText {
                        anchors { left: parent.left; leftMargin: 6; right: rules.left; rightMargin: 8; verticalCenter: parent.verticalCenter }
                        text: !Session.running ? I18n.t("连接后显示用得最多的分流步骤") : Session.routeMode === "rule" ? I18n.t("还没有流量")
                            : Session.routeMode === "global" ? I18n.t("全局代理：全部流量经当前节点") : I18n.t("全部直连：不经过代理")
                        color: Theme.text3
                        font.pixelSize: Theme.fsSmall
                    }
                    NextboxButton { id: rules; anchors { right: parent.right; verticalCenter: parent.verticalCenter } kind: "ghost"; small: true; text: I18n.t("分流规则"); iconAfter: "chevron"; onClicked: root.openRules() }
                }
            }
        }
    }
}
