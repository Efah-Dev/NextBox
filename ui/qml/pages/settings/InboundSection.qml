import QtQuick
import NextBox

Column {
    spacing: 14
    NextboxCard {
        title: I18n.t("代理端口")
        width: parent.width; height: implicitHeight
        Column {
            width: parent.width
            NextboxSettingRow { label: I18n.t("监听地址"); hint: I18n.t("只供本机使用时保持 127.0.0.1"); KeyField { key: "listenAddress"; width: Theme.controlWidth; mono: true } }
            NextboxSettingRow { label: I18n.t("混合端口"); hint: I18n.t("HTTP 和 SOCKS5 共用这一个端口"); KeyField { key: "mixedPort"; width: Theme.controlWidth; mono: true; number: true; min: 1; max: 65535 } }
            NextboxSettingRow { label: I18n.t("允许局域网连接"); hint: I18n.t("同一网络里的其他设备可以把这台电脑当作代理"); KeySwitch { key: "allowLan" } }
            NextboxSettingRow { label: I18n.t("设为系统代理"); hint: I18n.t("连接后让遵循 Windows 代理设置的程序经过 NextBox"); last: true; KeySwitch { key: "systemProxy" } }
        }
    }
}
