import QtQuick
import NextBox

// 备份与安全: the backup files (export, import, the daily copies on this
// computer, WebDAV), sending to and from a phone, and how the node list is
// kept on disk.
Column {
    id: root
    spacing: 14
    function probe(what) { for (var i = 0; i < children.length; i++) if (children[i].probe) children[i].probe(what) }
    BackupSection { width: parent.width }
    SecuritySection { width: parent.width }
}
