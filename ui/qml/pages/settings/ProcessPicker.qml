import QtQuick
import QtQuick.Controls.Basic
import NextBox

// 选择程序, for the rules that match by program: the programs running now,
// ticked, or a program file picked with 浏览. Rules match the file name.
NextboxDialog {
    id: root
    // the names the rule holds already
    property var have: []
    property var list: null
    property var picked: []
    property string query: ""
    signal chosen(var names)

    function ask(names) {
        have = names.map(n => n.toLowerCase())
        picked = []
        query = ""
        search.text = ""
        open()
        load()
    }
    function load() {
        list = null
        if (AppInfo.mock) { list = [{ name: "chrome.exe", path: "C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe" }, { name: "Telegram.exe", path: "D:\\Apps\\Telegram\\Telegram.exe" }, { name: "steam.exe", path: "C:\\Program Files (x86)\\Steam\\steam.exe" }, { name: "Code.exe", path: "" }]; return }
        Api.runningPrograms().then(l => root.list = l || [], function (e) { root.list = []; Session.fail(e) })
    }
    function toggle(name) {
        var p = picked.slice(), i = p.indexOf(name)
        if (i >= 0) p.splice(i, 1); else p.push(name)
        picked = p
    }
    readonly property var shown: {
        var q = query.trim().toLowerCase()
        return (list || []).filter(p => !q || p.name.toLowerCase().indexOf(q) >= 0 || (p.path || "").toLowerCase().indexOf(q) >= 0)
    }

    width: 520
    title: I18n.t("选择程序")
    confirmText: picked.length ? I18n.tf("添加 {0} 个", picked.length) : I18n.t("添加")
    confirmEnabled: picked.length > 0
    onConfirmed: { var names = picked; close(); chosen(names) }

    NextboxText { width: parent.width; wrapMode: Text.Wrap; lineHeight: 1.25; color: Theme.text2; font.pixelSize: Theme.fsSmall; text: I18n.t("勾选正在运行的程序；不在运行的程序可以点「浏览」选择它的 .exe 文件。规则按程序文件名匹配。") }
    Row {
        width: parent.width
        spacing: 8
        NextboxTextField { id: search; width: parent.width - browse.width - again.width - 16; placeholder: I18n.t("搜索程序名或路径"); onEdited: t => root.query = t }
        NextboxButton { id: again; icon: "refresh"; Accessible.name: I18n.t("重新读取正在运行的程序"); onClicked: root.load() }
        NextboxButton {
            id: browse
            text: I18n.t("浏览…")
            // the file is chosen here, in the interface: the core, which this asked before, has
            // no window to show a dialog in and answered with a line meant for the log
            onClicked: {
                var files = AppInfo.pickFiles(I18n.t("选择程序"), I18n.t("程序") + " (*.exe)|*.exe", false)
                if (!files || !files.length) return
                var name = String(files[0]).replace(/^.*[\\/]/, "")
                if (name && root.picked.indexOf(name) < 0 && root.have.indexOf(name.toLowerCase()) < 0) root.picked = root.picked.concat([name])
            }
        }
    }
    Rectangle {
        width: parent.width; height: 240
        radius: Theme.radiusSm; color: Theme.fill; clip: true
        NextboxText { visible: root.list === null; anchors.centerIn: parent; text: I18n.t("正在读取…"); color: Theme.text3 }
        NextboxText { visible: root.list !== null && root.shown.length === 0; anchors.centerIn: parent; text: I18n.t("没有找到程序"); color: Theme.text3 }
        ListView {
            acceptedButtons: Qt.NoButton     // the wheel, the touchpad and the bar scroll; a press and drag with the mouse does not
            ScrollBar.vertical: NextboxScrollBar {}
            id: view
            anchors { fill: parent; margins: 6 }
            clip: true
            boundsBehavior: Flickable.StopAtBounds
            model: root.shown
            delegate: Item {
                id: item
                required property var modelData
                readonly property bool had: root.have.indexOf(modelData.name.toLowerCase()) >= 0
                readonly property bool on: root.picked.indexOf(modelData.name) >= 0
                width: view.width; height: 40
                Accessible.role: Accessible.CheckBox; Accessible.name: modelData.name; Accessible.checked: on
                HoverHandler { id: hover; cursorShape: item.had ? Qt.ArrowCursor : Qt.PointingHandCursor }
                TapHandler { enabled: !item.had; onTapped: root.toggle(item.modelData.name) }
                Rectangle { anchors.fill: parent; radius: Theme.radiusSm; color: item.on ? Theme.accentSoft : hover.hovered && !item.had ? Theme.hover : "transparent" }
                Rectangle {
                    id: box
                    x: 8; anchors.verticalCenter: parent.verticalCenter
                    width: 18; height: 18; radius: 5
                    color: item.on || item.had ? Theme.accent : "transparent"
                    opacity: item.had ? 0.45 : 1
                    border.width: item.on || item.had ? 0 : 1.5
                    border.color: Theme.text3
                    NextboxIcon { visible: item.on || item.had; anchors.centerIn: parent; name: "check"; size: 12; stroke: 3; color: Theme.white }
                }
                Column {
                    anchors { left: box.right; leftMargin: 10; right: note.left; rightMargin: 8; verticalCenter: parent.verticalCenter }
                    NextboxText { width: parent.width; text: item.modelData.name; font.weight: Theme.semiBold; opacity: item.had ? 0.6 : 1 }
                    NextboxText { visible: !!item.modelData.path; width: parent.width; text: item.modelData.path || ""; color: Theme.text3; font.pixelSize: Theme.fsFaint; elide: Text.ElideMiddle }
                }
                NextboxText { id: note; anchors { right: parent.right; rightMargin: 8; verticalCenter: parent.verticalCenter } text: item.had ? I18n.t("已在规则里") : ""; color: Theme.text3; font.pixelSize: Theme.fsFaint }
            }
        }
    }
    NextboxText {
        visible: root.picked.length > 0
        width: parent.width; wrapMode: Text.Wrap; color: Theme.text2; font.pixelSize: Theme.fsSmall
        text: I18n.t("已选择：") + root.picked.join("、")
    }
}
